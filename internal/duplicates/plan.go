package duplicates

import (
	"fmt"
	"os/exec"
	"strings"

	"fileforge-desktop/internal/models"
)

const (
	// MaxScanFiles is the walk cap for the non-exact modes. The exact scanner
	// keeps its own, lower default because hashing full contents is expensive.
	MaxScanFiles = 500_000
	// MaxSimilarImageCandidates and MaxSimilarVideoCandidates bound the O(n^2)
	// pairwise comparison. They are applied after the walk, so a folder larger
	// than the cap still produces a deterministic subset and a warning.
	MaxSimilarImageCandidates = 5_000
	MaxSimilarVideoCandidates = 500
	// MaxHashedBytes is the byte budget of one similarity run. It counts the
	// source bytes of every hashed candidate; for videos it is the container
	// size, a conservative proxy for decode work.
	MaxHashedBytes int64 = 20 << 30
	// MaxProbeImageBytes bounds reading one image for a decode probe. A larger
	// file is reported with its own reason instead of being called corrupt.
	MaxProbeImageBytes int64 = 256 << 20
	// VideoFrameSamples is how many timestamps a similar-videos run hashes.
	VideoFrameSamples = 8
	// DefaultBigFilesLimit is the default top-N of the bigFiles report.
	DefaultBigFilesLimit = 100
	// MaxBigFilesLimit bounds a caller-supplied top-N.
	MaxBigFilesLimit = 10_000

	// StageComparing is emitted while similarity pairs are scored.
	StageComparing = "comparing"
	// StageProbing is emitted while broken files are decoded.
	StageProbing = "probing"
)

// parseMode validates the requested mode and applies the exact default.
func parseMode(raw string) (string, error) {
	mode := strings.TrimSpace(raw)
	switch mode {
	case "":
		return models.ScanModeExact, nil
	case models.ScanModeExact,
		models.ScanModeSimilarImages,
		models.ScanModeSimilarVideos,
		models.ScanModeBigFiles,
		models.ScanModeBrokenFiles:
		return mode, nil
	default:
		return "", fmt.Errorf("duplicates: unknown scan mode %q", raw)
	}
}

// resolveMaxDistance validates the Hamming threshold.
func resolveMaxDistance(value *int) (int, error) {
	if value == nil {
		return DefaultMaxDistance, nil
	}
	if *value < 0 || *value > MaxDistanceLimit {
		return 0, fmt.Errorf("duplicates: maxDistance must be between 0 and %d", MaxDistanceLimit)
	}

	return *value, nil
}

// resolveBigFilesLimit validates the top-N of the bigFiles report.
func resolveBigFilesLimit(value int) (int, []models.DuplicateScanWarning) {
	if value <= 0 {
		return DefaultBigFilesLimit, nil
	}
	if value > MaxBigFilesLimit {
		return MaxBigFilesLimit, []models.DuplicateScanWarning{{
			Message: fmt.Sprintf("big-file limit reduced to %d files", MaxBigFilesLimit),
		}}
	}

	return value, nil
}

// defaultMaxFiles is the walk cap a mode uses when the request names none.
func defaultMaxFiles(mode string) int {
	if mode == models.ScanModeExact {
		return DefaultMaxFiles
	}

	return MaxScanFiles
}

// defaultMinSize is the smallest file a mode keeps when the request names no
// minimum. Exact skipping tiny files avoids pointless hashing; a broken-files
// scan must see empty files, because an empty file is a finding.
func defaultMinSize(mode string) int64 {
	if mode == models.ScanModeExact {
		return DefaultMinSizeBytes
	}

	return 0
}

// candidateCap is the per-run candidate bound of a similarity mode.
func candidateCap(mode string) int {
	switch mode {
	case models.ScanModeSimilarImages:
		return MaxSimilarImageCandidates
	case models.ScanModeSimilarVideos:
		return MaxSimilarVideoCandidates
	default:
		return 0
	}
}

// worstCaseComparisons is n*(n-1)/2, the number of pairs a similarity mode
// scores when every candidate is kept.
func worstCaseComparisons(n int) int64 {
	if n < 2 {
		return 0
	}

	return int64(n) * int64(n-1) / 2
}

// isSimilarityMode reports whether a mode hashes thumbnails and groups pairs.
func isSimilarityMode(mode string) bool {
	return mode == models.ScanModeSimilarImages || mode == models.ScanModeSimilarVideos
}

// Plan validates a request without walking a folder. The service exposes it so
// the form can show the effective limits and the O(n^2) cost before a run.
func Plan(request models.DuplicateScanRequest) models.DuplicateScanPlanResponse {
	plan := models.DuplicateScanPlanResponse{
		Mode:     models.ScanModeExact,
		Warnings: []string{},
	}

	prepared, err := prepareRequest(request)
	if err != nil {
		plan.Message = err.Error()

		return plan
	}

	plan.Success = true
	plan.Mode = prepared.mode
	plan.Message = fmt.Sprintf("Ready to run a %s scan.", prepared.mode)
	plan.Caps = models.DuplicateScanCaps{
		MaxFiles:           prepared.maxFiles,
		MaxCandidates:      candidateCap(prepared.mode),
		FrameSamples:       0,
		MaxDistance:        prepared.maxDistance,
		BigFilesLimit:      prepared.bigFilesLimit,
		MaxHashedBytes:     MaxHashedBytes,
		MaxProbeImageBytes: MaxProbeImageBytes,
	}

	for _, warning := range prepared.warnings {
		plan.Warnings = append(plan.Warnings, warning.Message)
	}

	switch prepared.mode {
	case models.ScanModeSimilarImages:
		plan.Caps.FrameSamples = 1
		plan.Comparisons = worstCaseComparisons(MaxSimilarImageCandidates)
		plan.Warnings = append(plan.Warnings,
			fmt.Sprintf("Images are capped at %d per run.", MaxSimilarImageCandidates),
			fmt.Sprintf(
				"Every pair of candidates is compared: up to %d comparisons at the cap, so a large folder takes time.",
				worstCaseComparisons(MaxSimilarImageCandidates),
			),
			fmt.Sprintf("Hashing stops at %s of source bytes.", formatBytes(MaxHashedBytes)),
		)
	case models.ScanModeSimilarVideos:
		plan.Caps.FrameSamples = VideoFrameSamples
		plan.Comparisons = worstCaseComparisons(MaxSimilarVideoCandidates)
		plan.Warnings = append(plan.Warnings,
			fmt.Sprintf("Videos are capped at %d per run.", MaxSimilarVideoCandidates),
			fmt.Sprintf(
				"Each video is sampled at %d timestamps and every pair of videos is compared: up to %d comparisons at the cap.",
				VideoFrameSamples, worstCaseComparisons(MaxSimilarVideoCandidates),
			),
			fmt.Sprintf("Hashing stops at %s of source bytes.", formatBytes(MaxHashedBytes)),
		)
	case models.ScanModeBigFiles:
		plan.Warnings = append(plan.Warnings,
			fmt.Sprintf("The report lists the largest %d files; folder totals cover every scanned file.", prepared.bigFilesLimit),
		)
	case models.ScanModeBrokenFiles:
		plan.Warnings = append(plan.Warnings,
			"Every candidate is decoded: images through libvips, PDFs through pdfcpu and media through ffprobe.",
		)
	case models.ScanModeExact:
		plan.Warnings = append(plan.Warnings, "Exact mode hashes full contents and writes nothing.")
	}

	if isSimilarityMode(prepared.mode) {
		if prepared.maxDistance > DefaultMaxDistance {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(
				"A threshold of %d bits is high for dHash and will group unrelated pictures; review every group.",
				prepared.maxDistance,
			))
		}
		if _, lookupErr := exec.LookPath("ffprobe"); lookupErr != nil && prepared.mode == models.ScanModeSimilarVideos {
			plan.Warnings = append(plan.Warnings, "ffprobe was not found: video similarity cannot run until the media pack is installed.")
		}
	}

	return plan
}
