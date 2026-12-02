package duplicates

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestDHashIsStableForTheSameBytes(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "pattern.png")
	writePatternPNG(t, path, 320, 240, 0)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	first, err := dHashImage(data)
	if err != nil {
		t.Fatalf("first hash: %v", err)
	}
	second, err := dHashImage(data)
	if err != nil {
		t.Fatalf("second hash: %v", err)
	}
	if first != second {
		t.Fatalf("hash is not deterministic: %016x vs %016x", first, second)
	}
	if first == 0 {
		t.Fatal("pattern hash is zero; the fixture has no horizontal structure")
	}
	if dHashHex(first) == "" || len(dHashHex(first)) != 16 {
		t.Fatalf("hash hex = %q, want 16 characters", dHashHex(first))
	}
}

func TestDHashResizedRecompressedCopyIsClose(t *testing.T) {
	directory := t.TempDir()
	original := filepath.Join(directory, "original.png")
	copyPath := filepath.Join(directory, "resized.jpg")
	writePatternPNG(t, original, 480, 360, 0)
	reencodeImage(t, original, copyPath, 240, 180, 70)

	originalData, err := os.ReadFile(original)
	if err != nil {
		t.Fatalf("read original: %v", err)
	}
	copyData, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatalf("read copy: %v", err)
	}

	originalHash, err := dHashImage(originalData)
	if err != nil {
		t.Fatalf("hash original: %v", err)
	}
	copyHash, err := dHashImage(copyData)
	if err != nil {
		t.Fatalf("hash copy: %v", err)
	}

	distance := hammingDistance(originalHash, copyHash)
	t.Logf("resized/recompressed distance: %d bits", distance)
	if distance > DefaultMaxDistance {
		t.Fatalf("distance = %d, want <= the default %d", distance, DefaultMaxDistance)
	}
}

func TestDHashUnrelatedGradientIsFar(t *testing.T) {
	directory := t.TempDir()
	pattern := filepath.Join(directory, "pattern.png")
	gradient := filepath.Join(directory, "gradient.png")
	writePatternPNG(t, pattern, 320, 240, 0)
	writePatternPNG(t, gradient, 320, 240, 2)

	patternData, err := os.ReadFile(pattern)
	if err != nil {
		t.Fatalf("read pattern: %v", err)
	}
	gradientData, err := os.ReadFile(gradient)
	if err != nil {
		t.Fatalf("read gradient: %v", err)
	}

	patternHash, err := dHashImage(patternData)
	if err != nil {
		t.Fatalf("hash pattern: %v", err)
	}
	gradientHash, err := dHashImage(gradientData)
	if err != nil {
		t.Fatalf("hash gradient: %v", err)
	}

	distance := hammingDistance(patternHash, gradientHash)
	t.Logf("unrelated gradient distance: %d bits", distance)
	if distance <= DefaultMaxDistance {
		t.Fatalf("distance = %d, want > the default %d", distance, DefaultMaxDistance)
	}
}

func TestDHashRejectsEmptyInput(t *testing.T) {
	if _, err := dHashImage(nil); err == nil {
		t.Fatal("expected an error for empty data")
	}
	if _, err := dHashImage([]byte("not an image")); err == nil {
		t.Fatal("expected an error for non-image data")
	}
}

func TestDHashGrayFrameUsesHorizontalDifferences(t *testing.T) {
	frame := make([]byte, dHashWidth*dHashHeight)
	for y := 0; y < dHashHeight; y++ {
		for x := 0; x < dHashWidth; x++ {
			// Every row rises left to right: the comparison is always false, so
			// the hash stays zero.
			frame[y*dHashWidth+x] = byte(x * 10)
		}
	}
	if hash := dHashGrayFrame(frame); hash != 0 {
		t.Fatalf("rising frame hash = %016x, want 0", hash)
	}

	// A single falling pair in the first row sets exactly one bit.
	frame[0] = 255
	frame[1] = 0
	if hash := dHashGrayFrame(frame); hash != 1 {
		t.Fatalf("falling frame hash = %016x, want 1", hash)
	}
}

func TestByteBudgetStopsAtTheLimit(t *testing.T) {
	budget := &byteBudget{limit: 100}
	if !budget.reserve(60) {
		t.Fatal("first reservation should fit")
	}
	if budget.reserve(50) {
		t.Fatal("second reservation must not fit")
	}
	if budget.used != 60 {
		t.Fatalf("used = %d, want 60", budget.used)
	}

	unlimited := &byteBudget{limit: 0}
	if !unlimited.reserve(1 << 40) {
		t.Fatal("a zero limit must disable the budget")
	}
}

func TestSimilarityCandidatesTruncateDeterministically(t *testing.T) {
	files := make([]fileCandidate, 0, MaxSimilarImageCandidates+1)
	base := t.TempDir()
	for index := 0; index <= MaxSimilarImageCandidates; index++ {
		files = append(files, fileCandidate{
			path: filepath.Join(base, fmt.Sprintf("photo-%05d.png", index)),
			size: 1024,
		})
	}

	warnings := []models.DuplicateScanWarning{}
	got := similarityCandidates(files, scanPlan{mode: models.ScanModeSimilarImages}, &warnings)

	if len(got) != MaxSimilarImageCandidates {
		t.Fatalf("candidates = %d, want the cap of %d", len(got), MaxSimilarImageCandidates)
	}
	if got[0].path != files[0].path {
		t.Fatalf("first candidate = %s, want %s", got[0].path, files[0].path)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %+v, want one cap warning", warnings)
	}
	assertPathsSorted(t, candidatePaths(got))

	// A second pass over the same input must keep the same subset.
	again := similarityCandidates(files, scanPlan{mode: models.ScanModeSimilarImages}, &[]models.DuplicateScanWarning{})
	if marshalCandidates(got) != marshalCandidates(again) {
		t.Fatal("candidate truncation is not deterministic")
	}
}

func candidatePaths(files []fileCandidate) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.path)
	}

	return paths
}

func marshalCandidates(files []fileCandidate) string {
	value := ""
	for _, file := range files {
		value += file.path + "|"
	}

	return value
}
