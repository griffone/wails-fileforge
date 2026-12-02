package duplicates

import (
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestPlanDefaultsToExact(t *testing.T) {
	directory := t.TempDir()

	plan := Plan(models.DuplicateScanRequest{Directories: []string{directory}})
	if !plan.Success {
		t.Fatalf("plan failed: %s", plan.Message)
	}
	if plan.Mode != models.ScanModeExact {
		t.Fatalf("mode = %q, want exact", plan.Mode)
	}
	if plan.Caps.MaxFiles != DefaultMaxFiles {
		t.Fatalf("max files = %d, want %d", plan.Caps.MaxFiles, DefaultMaxFiles)
	}
	if plan.Comparisons != 0 {
		t.Fatalf("comparisons = %d, want 0 for exact", plan.Comparisons)
	}
}

func TestPlanReportsThresholdAndPairwiseCost(t *testing.T) {
	directory := t.TempDir()

	plan := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarImages,
		MaxDistance: threshold(9),
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s", plan.Message)
	}
	if plan.Caps.MaxDistance != 9 {
		t.Fatalf("max distance = %d, want 9", plan.Caps.MaxDistance)
	}
	if plan.Caps.MaxFiles != MaxScanFiles {
		t.Fatalf("max files = %d, want %d", plan.Caps.MaxFiles, MaxScanFiles)
	}
	if plan.Caps.MaxCandidates != MaxSimilarImageCandidates {
		t.Fatalf("max candidates = %d, want %d", plan.Caps.MaxCandidates, MaxSimilarImageCandidates)
	}
	if plan.Comparisons != worstCaseComparisons(MaxSimilarImageCandidates) {
		t.Fatalf("comparisons = %d, want the worst case", plan.Comparisons)
	}

	joined := strings.Join(plan.Warnings, " | ")
	if !strings.Contains(joined, "capped at 5000") {
		t.Fatalf("warnings = %v, want the image cap", plan.Warnings)
	}
	if !strings.Contains(joined, "high for dHash") {
		t.Fatalf("warnings = %v, want the high-threshold warning", plan.Warnings)
	}

	// Changing the threshold is visible in the plan without any filesystem
	// read, which is what the form shows while the slider moves.
	lower := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarImages,
		MaxDistance: threshold(2),
	})
	if lower.Caps.MaxDistance != 2 {
		t.Fatalf("lower max distance = %d, want 2", lower.Caps.MaxDistance)
	}
	if strings.Contains(strings.Join(lower.Warnings, " | "), "high for dHash") {
		t.Fatalf("lower warnings = %v, do not want the high-threshold warning", lower.Warnings)
	}
}

func TestPlanVideosSampleFrames(t *testing.T) {
	directory := t.TempDir()

	plan := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarVideos,
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s", plan.Message)
	}
	if plan.Caps.FrameSamples != VideoFrameSamples {
		t.Fatalf("frame samples = %d, want %d", plan.Caps.FrameSamples, VideoFrameSamples)
	}
	if plan.Caps.MaxCandidates != MaxSimilarVideoCandidates {
		t.Fatalf("max candidates = %d, want %d", plan.Caps.MaxCandidates, MaxSimilarVideoCandidates)
	}
}

func TestPlanRejectsUnknownModeAndThreshold(t *testing.T) {
	directory := t.TempDir()

	unknown := Plan(models.DuplicateScanRequest{Directories: []string{directory}, Mode: "similar"})
	if unknown.Success {
		t.Fatal("unknown mode was accepted")
	}
	if unknown.Mode != models.ScanModeExact {
		t.Fatalf("failed plan mode = %q, want the exact default", unknown.Mode)
	}

	outOfRange := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarImages,
		MaxDistance: threshold(MaxDistanceLimit + 1),
	})
	if outOfRange.Success {
		t.Fatal("out-of-range threshold was accepted")
	}
}

func TestPlanClampsTheBigFileLimit(t *testing.T) {
	directory := t.TempDir()

	plan := Plan(models.DuplicateScanRequest{
		Directories:   []string{directory},
		Mode:          models.ScanModeBigFiles,
		BigFilesLimit: MaxBigFilesLimit + 10,
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s", plan.Message)
	}
	if plan.Caps.BigFilesLimit != MaxBigFilesLimit {
		t.Fatalf("big-file limit = %d, want %d", plan.Caps.BigFilesLimit, MaxBigFilesLimit)
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("expected a clamp warning")
	}
}
