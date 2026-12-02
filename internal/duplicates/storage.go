package duplicates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // register the GIF decoder for strict probe checks
	_ "image/jpeg" // register the JPEG decoder for strict probe checks
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/execx"
)

const (
	// progressProbeEvery throttles broken-file progress events.
	progressProbeEvery = 32
	// mediaProbeTimeout bounds one ffprobe command.
	mediaProbeTimeout = 20 * time.Second
	// brokenMessageLimit keeps an underlying error one short line in the UI.
	brokenMessageLimit = 240
)

// scanBigFiles reports the largest files and a folder rollup over every scanned
// file. It reads sizes only; no file content is opened.
func scanBigFiles(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)

	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})
	files, walkWarnings, err := walkFiles(ctx, plan, emit)
	result.Warnings = append(result.Warnings, walkWarnings...)
	result.Totals.FilesScanned = len(files)
	if err != nil {
		sortWarnings(result.Warnings)
		return result, err
	}

	result.BigFiles = largestFiles(files, plan.bigFilesLimit)
	result.FolderRollup = folderRollup(files)
	result.Totals.BytesScanned = sumScannedBytes(files)

	sortWarnings(result.Warnings)
	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// largestFiles returns the top limit files by size. Ties break on path so the
// report is deterministic across runs and worker counts.
func largestFiles(files []fileCandidate, limit int) []models.DuplicateScanBigFile {
	if limit <= 0 || len(files) == 0 {
		return []models.DuplicateScanBigFile{}
	}

	sorted := append([]fileCandidate(nil), files...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].size != sorted[j].size {
			return sorted[i].size > sorted[j].size
		}

		return sorted[i].path < sorted[j].path
	})
	if len(sorted) > limit {
		sorted = sorted[:limit]
	}

	big := make([]models.DuplicateScanBigFile, 0, len(sorted))
	for _, file := range sorted {
		big = append(big, models.DuplicateScanBigFile{
			Path:      file.path,
			Directory: filepath.Dir(file.path),
			SizeBytes: file.size,
		})
	}

	return big
}

// folderRollup sums every scanned file per directory, largest total first.
func folderRollup(files []fileCandidate) []models.DuplicateScanFolderRollup {
	byDirectory := make(map[string]*models.DuplicateScanFolderRollup, len(files)/4)
	for _, file := range files {
		directory := filepath.Dir(file.path)
		rollup, found := byDirectory[directory]
		if !found {
			rollup = &models.DuplicateScanFolderRollup{Directory: directory}
			byDirectory[directory] = rollup
		}
		rollup.Files++
		rollup.SizeBytes += file.size
	}

	rollups := make([]models.DuplicateScanFolderRollup, 0, len(byDirectory))
	for _, rollup := range byDirectory {
		rollups = append(rollups, *rollup)
	}
	sort.Slice(rollups, func(i, j int) bool {
		if rollups[i].SizeBytes != rollups[j].SizeBytes {
			return rollups[i].SizeBytes > rollups[j].SizeBytes
		}

		return rollups[i].Directory < rollups[j].Directory
	})

	return rollups
}

// scanBroken decodes every candidate with a kind-specific probe and reports a
// typed reason per failure. Unknown extensions are skipped, never guessed.
func scanBroken(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)

	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})
	files, walkWarnings, err := walkFiles(ctx, plan, emit)
	result.Warnings = append(result.Warnings, walkWarnings...)
	result.Totals.FilesScanned = len(files)
	result.Totals.BytesScanned = sumScannedBytes(files)
	if err != nil {
		sortWarnings(result.Warnings)
		return result, err
	}

	mediaAvailable := true
	if needsMediaProbe(files) {
		if runtimeErr := ensureMediaRuntime(); runtimeErr != nil {
			mediaAvailable = false
			result.Warnings = append(result.Warnings, models.DuplicateScanWarning{
				Message: "ffmpeg and ffprobe were not found: video and audio files were skipped instead of being called broken",
			})
		}
	}

	result.BrokenFiles, result.Totals.FilesProbed, err = probeBrokenFiles(ctx, plan, files, mediaAvailable, emit)
	if err != nil {
		sortWarnings(result.Warnings)
		return result, err
	}

	sortWarnings(result.Warnings)
	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// needsMediaProbe reports whether any candidate needs ffprobe, so a folder of
// images and PDFs never demands the media pack.
func needsMediaProbe(files []fileCandidate) bool {
	for _, file := range files {
		switch kindOfPath(file.path) {
		case kindVideo, kindAudio:
			return true
		}
	}

	return false
}

// probeBrokenFiles decodes candidates in a bounded worker pool. Results are
// ordered by path afterwards, so concurrency never changes the report.
func probeBrokenFiles(
	ctx context.Context,
	plan scanPlan,
	files []fileCandidate,
	mediaAvailable bool,
	emit func(models.JobProgress),
) ([]models.DuplicateScanBrokenFile, int, error) {
	probeable := make([]fileCandidate, 0, len(files))
	for _, file := range files {
		kind := kindOfPath(file.path)
		if kind == kindOther {
			continue
		}
		if (kind == kindVideo || kind == kindAudio) && !mediaAvailable {
			continue
		}
		probeable = append(probeable, file)
	}

	if len(probeable) == 0 {
		return []models.DuplicateScanBrokenFile{}, 0, nil
	}

	emit(models.JobProgress{
		Stage:   StageProbing,
		Total:   len(probeable),
		Message: fmt.Sprintf("Probing %d files", len(probeable)),
	})

	workers := plan.workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(probeable) {
		workers = len(probeable)
	}

	var (
		mu      sync.Mutex
		emitMu  sync.Mutex
		results = make([]*models.DuplicateScanBrokenFile, len(probeable))
		probed  int
	)

	emitSerial := func(progress models.JobProgress) {
		emitMu.Lock()
		defer emitMu.Unlock()
		emit(progress)
	}

	jobs := make(chan int)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}

				broken := probeFile(ctx, probeable[index])
				mu.Lock()
				probed++
				if broken != nil {
					results[index] = broken
				}
				current := probed
				mu.Unlock()

				if current%progressProbeEvery == 0 || current == len(probeable) {
					emitSerial(models.JobProgress{
						Current: current,
						Total:   len(probeable),
						Stage:   StageProbing,
						Message: fmt.Sprintf("Probed %d of %d files", current, len(probeable)),
					})
				}
			}
		}()
	}

	for index := range probeable {
		select {
		case jobs <- index:
		case <-ctx.Done():
			close(jobs)
			group.Wait()

			return collectBrokenFiles(results), probed, ctx.Err()
		}
	}
	close(jobs)
	group.Wait()

	if err := ctx.Err(); err != nil {
		return collectBrokenFiles(results), probed, err
	}

	return collectBrokenFiles(results), probed, nil
}

func collectBrokenFiles(results []*models.DuplicateScanBrokenFile) []models.DuplicateScanBrokenFile {
	broken := make([]models.DuplicateScanBrokenFile, 0)
	for _, result := range results {
		if result != nil {
			broken = append(broken, *result)
		}
	}
	sort.Slice(broken, func(i, j int) bool {
		return broken[i].Path < broken[j].Path
	})

	return broken
}

// probeFile returns nil when the file decodes cleanly.
func probeFile(ctx context.Context, file fileCandidate) *models.DuplicateScanBrokenFile {
	kind := kindOfPath(file.path)
	broken := func(reason, message string) *models.DuplicateScanBrokenFile {
		return &models.DuplicateScanBrokenFile{
			Path:      file.path,
			Kind:      kind,
			SizeBytes: file.size,
			Reason:    reason,
			Message:   trimBrokenMessage(message),
		}
	}

	if file.size == 0 {
		return broken(reasonEmptyFile, "the file is 0 bytes")
	}

	switch kind {
	case kindImage:
		return probeImage(file, broken)
	case kindPDF:
		return probePDF(ctx, file, broken)
	case kindVideo, kindAudio:
		return probeMedia(ctx, file, broken)
	default:
		return nil
	}
}

func probeImage(file fileCandidate, broken func(string, string) *models.DuplicateScanBrokenFile) *models.DuplicateScanBrokenFile {
	if file.size > MaxProbeImageBytes {
		return broken(reasonImageTooLarge, fmt.Sprintf(
			"the image is %s; images above %s are not probed",
			formatBytes(file.size), formatBytes(MaxProbeImageBytes),
		))
	}

	data, err := os.ReadFile(file.path)
	if err != nil {
		return broken(reasonUnreadable, err.Error())
	}

	// bimg/libvips handles every format we ship, including HEIC and AVIF. For
	// the formats the standard library knows, a strict decode adds the
	// truncation check libvips is allowed to tolerate.
	if isStrictImageExtension(file.path) {
		if _, _, decodeErr := image.Decode(bytes.NewReader(data)); decodeErr != nil {
			return broken(reasonImageDecode, decodeErr.Error())
		}
	}

	if _, err := dHashImage(data); err != nil {
		return broken(reasonImageDecode, err.Error())
	}

	return nil
}

func isStrictImageExtension(path string) bool {
	switch extensionOf(path) {
	case "png", "jpg", "jpeg", "gif":
		return true
	default:
		return false
	}
}

func probePDF(ctx context.Context, file fileCandidate, broken func(string, string) *models.DuplicateScanBrokenFile) *models.DuplicateScanBrokenFile {
	if err := api.ValidateFile(ctx, file.path, nil, nil); err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "password") || strings.Contains(lower, "encrypt") {
			return broken(reasonPDFEncrypted, err.Error())
		}

		return broken(reasonPDFInvalid, err.Error())
	}

	return nil
}

// probeMedia asks ffprobe for the streams. A malformed container is a reason
// plus the bounded stderr, never a bare "corrupt".
func probeMedia(ctx context.Context, file fileCandidate, broken func(string, string) *models.DuplicateScanBrokenFile) *models.DuplicateScanBrokenFile {
	ffprobePath, err := exec.LookPath("ffprobe")
	if err != nil {
		return broken(reasonRuntimeUnavailable, "ffprobe was not found")
	}

	var stdout strings.Builder
	result, runErr := execx.Run(ctx, execx.Command{
		Path:    ffprobePath,
		Args:    []string{"-v", "error", "-show_entries", "stream=codec_type,codec_name", "-of", "json", file.path},
		Timeout: mediaProbeTimeout,
		Stdout: func(line string) {
			stdout.WriteString(line)
			stdout.WriteByte('\n')
		},
	})
	if runErr != nil {
		if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return broken(reasonProbeTimeout, "ffprobe did not answer in time")
		}

		message := strings.TrimSpace(result.Stderr)
		if message == "" {
			message = runErr.Error()
		}

		return broken(reasonMediaProbe, message)
	}

	var parsed mediaProbeOutput
	if err := json.Unmarshal([]byte(stdout.String()), &parsed); err != nil {
		return broken(reasonMediaProbe, err.Error())
	}
	if len(parsed.Streams) == 0 {
		return broken(reasonMediaNoStream, "the container has no readable stream")
	}

	return nil
}

// mediaProbeOutput is the subset of ffprobe JSON the probe needs.
type mediaProbeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
	} `json:"streams"`
}

// trimBrokenMessage keeps one bounded line for the report.
func trimBrokenMessage(message string) string {
	trimmed := strings.Join(strings.Fields(message), " ")
	if len(trimmed) <= brokenMessageLimit {
		return trimmed
	}

	return trimmed[:brokenMessageLimit-1] + "…"
}
