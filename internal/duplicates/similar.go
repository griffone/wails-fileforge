package duplicates

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/execx"
)

const (
	// progressCompareEvery throttles pair-comparison progress. A 5,000-image
	// scan scores 12.5M pairs; emitting each one would flood the event bus.
	progressCompareEvery = 25_000
	// videoFrameTimeout bounds the one ffmpeg pass per video so a corrupt
	// container cannot hang a scan.
	videoFrameTimeout = 45 * time.Second
)

// hashEntry is one successfully hashed candidate.
type hashEntry struct {
	path       string
	size       int64
	hash       uint64
	frames     []uint64
	timestamps []float64
}

// byteBudget reserves source bytes before a candidate is hashed. Reserving
// before the read keeps the cap honest even when workers run concurrently.
type byteBudget struct {
	limit int64
	used  int64
}

// reserve reports whether size fits in the remaining budget and, when it does,
// consumes it. A zero or negative limit disables the budget.
func (b *byteBudget) reserve(size int64) bool {
	if b == nil || b.limit <= 0 {
		return true
	}
	if size > b.limit-b.used {
		return false
	}
	b.used += size

	return true
}

// scanSimilar hashes thumbnails and groups the pairs under the threshold.
func scanSimilar(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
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

	candidates := similarityCandidates(files, plan, &result.Warnings)

	entries, hashed, bytesHashed, hashWarnings, err := hashCandidatesForSimilarity(ctx, plan, candidates, emit)
	result.Totals.FilesHashed = hashed
	result.Totals.BytesHashed = bytesHashed
	result.Warnings = append(result.Warnings, hashWarnings...)
	if err != nil {
		sortWarnings(result.Warnings)
		return result, err
	}

	if len(entries) < 2 {
		result.Totals.Groups = 0
		sortWarnings(result.Warnings)
		emit(models.JobProgress{
			Current: result.Totals.FilesScanned,
			Total:   result.Totals.FilesScanned,
			Stage:   StageDone,
			Message: resultMessage(result),
		})

		return result, nil
	}

	result.SimilarGroups, result.Totals.Comparisons, err = groupSimilarEntries(ctx, entries, plan.maxDistance, emit)
	if err != nil {
		sortWarnings(result.Warnings)
		return result, err
	}

	result.Totals.Groups = len(result.SimilarGroups)
	for _, group := range result.SimilarGroups {
		result.Totals.WastedBytes += group.WastedBytes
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

// similarityCandidates sorts the walk result, warns when the run cap truncated
// it, and keeps the truncated list deterministic.
func similarityCandidates(files []fileCandidate, plan scanPlan, warnings *[]models.DuplicateScanWarning) []fileCandidate {
	candidates := append([]fileCandidate(nil), files...)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].path < candidates[j].path
	})

	limit := candidateCap(plan.mode)
	if limit > 0 && len(candidates) > limit {
		*warnings = append(*warnings, models.DuplicateScanWarning{
			Message: fmt.Sprintf(
				"only the first %d of %d %s candidates were compared; the run cap keeps the pairwise cost bounded",
				limit, len(candidates), similarityKindLabel(plan.mode),
			),
		})
		candidates = candidates[:limit]
	}

	return candidates
}

func similarityKindLabel(mode string) string {
	if mode == models.ScanModeSimilarVideos {
		return "video"
	}

	return "image"
}

// hashCandidatesForSimilarity hashes every candidate with the image or video
// strategy. Results are returned in candidate order so the group ordering never
// depends on which worker won a race.
func hashCandidatesForSimilarity(
	ctx context.Context,
	plan scanPlan,
	candidates []fileCandidate,
	emit func(models.JobProgress),
) ([]hashEntry, int, int64, []models.DuplicateScanWarning, error) {
	if len(candidates) == 0 {
		return []hashEntry{}, 0, 0, []models.DuplicateScanWarning{}, nil
	}

	if plan.mode == models.ScanModeSimilarVideos {
		if err := ensureMediaRuntime(); err != nil {
			return []hashEntry{}, 0, 0, []models.DuplicateScanWarning{{
				Message: "ffmpeg and ffprobe were not found: video similarity cannot run until the media pack is installed",
			}}, nil
		}
	}

	emit(models.JobProgress{
		Stage:   StageHashing,
		Total:   len(candidates),
		Message: fmt.Sprintf("Hashing %d candidate files", len(candidates)),
	})

	workers := plan.workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(candidates) {
		workers = len(candidates)
	}

	var (
		mu           sync.Mutex
		emitMu       sync.Mutex
		warnings     = make([]models.DuplicateScanWarning, 0)
		results      = make([]*hashEntry, len(candidates))
		hashed       int
		bytesUsed    int64
		budgetWarned bool
		budget       = &byteBudget{limit: MaxHashedBytes}
		ffmpegDir    string
	)

	emitSerial := func(progress models.JobProgress) {
		emitMu.Lock()
		defer emitMu.Unlock()
		emit(progress)
	}

	if plan.mode == models.ScanModeSimilarVideos {
		tempDir, tempErr := os.MkdirTemp("", "fileforge-similar-*")
		if tempErr != nil {
			return nil, 0, 0, nil, fmt.Errorf("duplicates: create temporary folder: %w", tempErr)
		}
		ffmpegDir = tempDir
		defer func() {
			_ = os.RemoveAll(ffmpegDir)
		}()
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
				candidate := candidates[index]

				if plan.mode == models.ScanModeSimilarImages && candidate.size > MaxProbeImageBytes {
					mu.Lock()
					warnings = append(warnings, models.DuplicateScanWarning{
						Path:    candidate.path,
						Message: fmt.Sprintf("the image is %s; images above %s are not hashed", formatBytes(candidate.size), formatBytes(MaxProbeImageBytes)),
					})
					mu.Unlock()

					continue
				}

				mu.Lock()
				reserved := budget.reserve(candidate.size)
				warnBudget := !reserved && !budgetWarned
				if !reserved {
					budgetWarned = true
				}
				mu.Unlock()
				if !reserved {
					if warnBudget {
						mu.Lock()
						warnings = append(warnings, models.DuplicateScanWarning{
							Message: fmt.Sprintf("the %s byte budget stopped hashing before the run finished", formatBytes(MaxHashedBytes)),
						})
						mu.Unlock()
					}

					return
				}

				entry, itemWarnings := hashSimilarCandidate(ctx, plan.mode, candidate, ffmpegDir, index)
				mu.Lock()
				hashed++
				bytesUsed += candidate.size
				warnings = append(warnings, itemWarnings...)
				if entry != nil {
					results[index] = entry
				}
				current := hashed
				mu.Unlock()

				emitSerial(models.JobProgress{
					Current: current,
					Total:   len(candidates),
					Stage:   StageHashing,
					Message: fmt.Sprintf("Hashed %d of %d files", current, len(candidates)),
				})
			}
		}()
	}

	dispatched := 0
	for index := range candidates {
		select {
		case jobs <- index:
			dispatched++
		case <-ctx.Done():
			close(jobs)
			group.Wait()

			return collectSimilarEntries(results), dispatched, bytesUsed, warnings, ctx.Err()
		}
	}
	close(jobs)
	group.Wait()

	if err := ctx.Err(); err != nil {
		return collectSimilarEntries(results), dispatched, bytesUsed, warnings, err
	}

	return collectSimilarEntries(results), hashed, bytesUsed, warnings, nil
}

func collectSimilarEntries(results []*hashEntry) []hashEntry {
	entries := make([]hashEntry, 0, len(results))
	for _, result := range results {
		if result != nil {
			entries = append(entries, *result)
		}
	}

	return entries
}

// hashSimilarCandidate hashes one image or one video. A failure is a warning,
// never a scan failure: one unreadable file must not hide the rest.
func hashSimilarCandidate(
	ctx context.Context,
	mode string,
	candidate fileCandidate,
	ffmpegDir string,
	index int,
) (*hashEntry, []models.DuplicateScanWarning) {
	if mode == models.ScanModeSimilarVideos {
		return hashVideoCandidate(ctx, candidate, ffmpegDir, index)
	}

	data, err := os.ReadFile(candidate.path)
	if err != nil {
		return nil, []models.DuplicateScanWarning{{
			Path:    candidate.path,
			Message: fmt.Sprintf("could not read image: %v", err),
		}}
	}

	hash, err := dHashImage(data)
	if err != nil {
		return nil, []models.DuplicateScanWarning{{
			Path:    candidate.path,
			Message: fmt.Sprintf("could not hash image: %v", err),
		}}
	}

	return &hashEntry{path: candidate.path, size: candidate.size, hash: hash}, nil
}

// hashVideoCandidate probes the duration and hashes eight evenly spaced frames
// in one ffmpeg pass.
func hashVideoCandidate(ctx context.Context, candidate fileCandidate, tempDir string, index int) (*hashEntry, []models.DuplicateScanWarning) {
	metadata, ok := inspect.ProbeVideoMetadata(ctx, candidate.path)
	if !ok || metadata.DurationSeconds <= 0 {
		return nil, []models.DuplicateScanWarning{{
			Path:    candidate.path,
			Message: "could not read the video duration; the file was skipped",
		}}
	}

	frames, timestamps, err := sampleVideoFrames(ctx, candidate.path, metadata.DurationSeconds, tempDir, index)
	if err != nil {
		return nil, []models.DuplicateScanWarning{{
			Path:    candidate.path,
			Message: fmt.Sprintf("could not sample frames: %v", err),
		}}
	}

	return &hashEntry{
		path:       candidate.path,
		size:       candidate.size,
		hash:       frames[0],
		frames:     frames,
		timestamps: timestamps,
	}, nil
}

// sampleVideoFrames decodes exactly VideoFrameSamples frames into a 9x8 gray
// buffer each, so no image library and no temp image files are involved.
func sampleVideoFrames(ctx context.Context, path string, durationSeconds float64, tempDir string, index int) ([]uint64, []float64, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, nil, errors.New("ffmpeg was not found")
	}

	outputPath := filepath.Join(tempDir, fmt.Sprintf("frames-%05d.gray", index))
	fps := float64(VideoFrameSamples) / durationSeconds
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-i", path,
		"-vf", fmt.Sprintf("fps=%.9f,scale=%d:%d:flags=bilinear", fps, dHashWidth, dHashHeight),
		"-frames:v", fmt.Sprint(VideoFrameSamples),
		"-f", "rawvideo", "-pix_fmt", "gray", "-y", outputPath,
	}

	if _, runErr := execx.Run(ctx, execx.Command{
		Path:    ffmpegPath,
		Args:    args,
		Timeout: videoFrameTimeout,
	}); runErr != nil {
		return nil, nil, runErr
	}

	data, readErr := os.ReadFile(outputPath)
	if readErr != nil {
		return nil, nil, readErr
	}
	_ = os.Remove(outputPath)

	frameSize := dHashWidth * dHashHeight
	if len(data) != VideoFrameSamples*frameSize {
		return nil, nil, fmt.Errorf("expected %d bytes of frames, got %d", VideoFrameSamples*frameSize, len(data))
	}

	frames := make([]uint64, VideoFrameSamples)
	timestamps := make([]float64, VideoFrameSamples)
	for sample := 0; sample < VideoFrameSamples; sample++ {
		frames[sample] = dHashGrayFrame(data[sample*frameSize : (sample+1)*frameSize])
		timestamps[sample] = (float64(sample) + 0.5) * durationSeconds / float64(VideoFrameSamples)
	}

	return frames, timestamps, nil
}

// dHashGrayFrame hashes one raw 9x8 grayscale frame.
func dHashGrayFrame(data []byte) uint64 {
	var hash uint64
	for y := 0; y < dHashHeight; y++ {
		for x := 0; x < dHashWidth-1; x++ {
			if data[y*dHashWidth+x] > data[y*dHashWidth+x+1] {
				hash |= 1 << uint(y*(dHashWidth-1)+x)
			}
		}
	}

	return hash
}

// ensureMediaRuntime reports whether ffmpeg and ffprobe are on PATH.
func ensureMediaRuntime() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return err
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return err
	}

	return nil
}

// videoDistance is the best (lowest) Hamming distance over the sampled frame
// pairs, plus the two timestamps that produced it.
func videoDistance(left, right hashEntry) (int, float64, float64) {
	best := dHashBits + 1
	var leftTime, rightTime float64
	for leftIndex, leftHash := range left.frames {
		for rightIndex, rightHash := range right.frames {
			distance := hammingDistance(leftHash, rightHash)
			if distance < best {
				best = distance
				leftTime = left.timestamps[leftIndex]
				rightTime = right.timestamps[rightIndex]
			}
		}
	}

	return best, leftTime, rightTime
}

// entryDistance is the distance between two hashed candidates, with the matched
// timestamps for videos.
func entryDistance(left, right hashEntry) (int, *float64, *float64) {
	if len(left.frames) > 0 && len(right.frames) > 0 {
		distance, leftTime, rightTime := videoDistance(left, right)

		return distance, &leftTime, &rightTime
	}

	return hammingDistance(left.hash, right.hash), nil, nil
}

// unionFind is a small deterministic disjoint-set over hash entries.
type unionFind struct {
	parent []int
	rank   []int
}

func newUnionFind(size int) *unionFind {
	parent := make([]int, size)
	rank := make([]int, size)
	for index := range parent {
		parent[index] = index
	}

	return &unionFind{parent: parent, rank: rank}
}

func (u *unionFind) find(index int) int {
	for u.parent[index] != index {
		u.parent[index] = u.parent[u.parent[index]]
		index = u.parent[index]
	}

	return index
}

func (u *unionFind) union(left, right int) {
	leftRoot := u.find(left)
	rightRoot := u.find(right)
	if leftRoot == rightRoot {
		return
	}
	if u.rank[leftRoot] < u.rank[rightRoot] {
		leftRoot, rightRoot = rightRoot, leftRoot
	}
	u.parent[rightRoot] = leftRoot
	if u.rank[leftRoot] == u.rank[rightRoot] {
		u.rank[leftRoot]++
	}
}

// groupSimilarEntries scores every pair, unions the pairs under the threshold
// and builds deterministic groups: members by distance then path, groups by
// count desc then representative path.
func groupSimilarEntries(
	ctx context.Context,
	entries []hashEntry,
	maxDistance int,
	emit func(models.JobProgress),
) ([]models.DuplicateScanSimilarGroup, int64, error) {
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].path < entries[j].path
	})

	totalPairs := worstCaseComparisons(len(entries))
	groups := newUnionFind(len(entries))
	var comparisons int64

	emit(models.JobProgress{
		Stage:   StageComparing,
		Total:   int(totalPairs),
		Message: fmt.Sprintf("Comparing %d file pairs", totalPairs),
	})

	for left := 0; left < len(entries); left++ {
		for right := left + 1; right < len(entries); right++ {
			comparisons++
			distance, _, _ := entryDistance(entries[left], entries[right])
			if distance <= maxDistance {
				groups.union(left, right)
			}
			if comparisons%progressCompareEvery == 0 {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return []models.DuplicateScanSimilarGroup{}, comparisons, ctxErr
				}
				emit(models.JobProgress{
					Current: int(comparisons),
					Total:   int(totalPairs),
					Stage:   StageComparing,
					Message: fmt.Sprintf("Compared %d of %d pairs", comparisons, totalPairs),
				})
			}
		}
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return []models.DuplicateScanSimilarGroup{}, comparisons, ctxErr
	}

	byRoot := make(map[int][]int)
	for index := range entries {
		root := groups.find(index)
		byRoot[root] = append(byRoot[root], index)
	}

	built := make([]models.DuplicateScanSimilarGroup, 0, len(byRoot))
	for _, indexes := range byRoot {
		if len(indexes) < 2 {
			continue
		}
		built = append(built, buildSimilarGroup(entries, indexes))
	}

	sort.Slice(built, func(i, j int) bool {
		if built[i].Count != built[j].Count {
			return built[i].Count > built[j].Count
		}

		return built[i].Representative < built[j].Representative
	})

	return built, comparisons, nil
}

// buildSimilarGroup picks the largest member as representative and reports each
// member's distance to it.
func buildSimilarGroup(entries []hashEntry, indexes []int) models.DuplicateScanSimilarGroup {
	members := make([]models.DuplicateScanSimilarMember, 0, len(indexes))
	var (
		representativeIndex = indexes[0]
		totalBytes          int64
	)

	for _, index := range indexes {
		entry := entries[index]
		totalBytes += entry.size
		if entry.size > entries[representativeIndex].size ||
			(entry.size == entries[representativeIndex].size && entry.path < entries[representativeIndex].path) {
			representativeIndex = index
		}
	}

	representative := entries[representativeIndex]
	for _, index := range indexes {
		entry := entries[index]
		distance := 0
		var frameA, frameB *float64
		if index != representativeIndex {
			distance, frameA, frameB = entryDistance(representative, entry)
		}
		members = append(members, models.DuplicateScanSimilarMember{
			Path:      entry.path,
			SizeBytes: entry.size,
			Distance:  distance,
			FrameA:    frameA,
			FrameB:    frameB,
		})
	}

	sort.Slice(members, func(i, j int) bool {
		if members[i].Distance != members[j].Distance {
			return members[i].Distance < members[j].Distance
		}

		return members[i].Path < members[j].Path
	})

	group := models.DuplicateScanSimilarGroup{
		Hash:                    dHashHex(representative.hash),
		Representative:          representative.path,
		RepresentativeSizeBytes: representative.size,
		Count:                   len(members),
		WastedBytes:             totalBytes - representative.size,
		Members:                 members,
	}
	for _, member := range members {
		if member.Distance > group.MaxDistance {
			group.MaxDistance = member.Distance
		}
	}

	return group
}
