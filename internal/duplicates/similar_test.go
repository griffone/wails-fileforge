package duplicates

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestSimilarImagesGroupAResizedRecompressedCopy(t *testing.T) {
	directory := t.TempDir()
	original := filepath.Join(directory, "beach.png")
	copyPath := filepath.Join(directory, "beach-small.jpg")
	unrelated := filepath.Join(directory, "gradient.png")

	writePatternPNG(t, original, 480, 360, 0)
	reencodeImage(t, original, copyPath, 240, 180, 70)
	writePatternPNG(t, unrelated, 480, 360, 2)

	result, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeSimilarImages), nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.SimilarGroups) != 1 {
		t.Fatalf("groups = %+v, want exactly one", result.SimilarGroups)
	}
	group := result.SimilarGroups[0]
	if group.Count != 2 {
		t.Fatalf("group count = %d, want 2", group.Count)
	}
	paths := []string{group.Members[0].Path, group.Members[1].Path}
	if strings.Join(paths, "|") == "" || !containsBoth(paths, original, copyPath) {
		t.Fatalf("group members = %v, want the original and the copy", paths)
	}
	if contains(paths, unrelated) {
		t.Fatalf("unrelated gradient was grouped: %v", paths)
	}
	if group.Representative != original {
		t.Fatalf("representative = %s, want the largest file %s", group.Representative, original)
	}
	if group.Members[0].Distance != 0 {
		t.Fatalf("representative distance = %d, want 0", group.Members[0].Distance)
	}
	if group.WastedBytes != fileSize(t, copyPath) {
		t.Fatalf("wasted = %d, want the copy size %d", group.WastedBytes, fileSize(t, copyPath))
	}
	if result.Totals.Groups != 1 {
		t.Fatalf("totals groups = %d, want 1", result.Totals.Groups)
	}
	t.Logf("similar image group: maxDistance=%d members=%+v", group.MaxDistance, group.Members)
}

func TestSimilarImagesThresholdMergesAndSeparatesTheSamePair(t *testing.T) {
	directory := t.TempDir()
	first := filepath.Join(directory, "first.png")
	second := filepath.Join(directory, "second.png")
	writePatternPNG(t, first, 320, 240, 0)
	writePatternPNG(t, second, 320, 240, 1)

	distance := pairDistance(t, first, second)
	t.Logf("known pair distance: %d bits", distance)
	if distance == 0 || distance > MaxDistanceLimit {
		t.Fatalf("fixture distance = %d, want a usable value in 1..%d", distance, MaxDistanceLimit)
	}

	merged, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarImages,
		MaxDistance: threshold(distance),
	}, nil)
	if err != nil {
		t.Fatalf("merged scan: %v", err)
	}
	if len(merged.SimilarGroups) != 1 {
		t.Fatalf("at threshold %d groups = %+v, want one", distance, merged.SimilarGroups)
	}

	separated, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarImages,
		MaxDistance: threshold(distance - 1),
	}, nil)
	if err != nil {
		t.Fatalf("separated scan: %v", err)
	}
	if len(separated.SimilarGroups) != 0 {
		t.Fatalf("at threshold %d groups = %+v, want none", distance-1, separated.SimilarGroups)
	}
}

func TestSimilarScanIsReadOnly(t *testing.T) {
	directory := t.TempDir()
	original := filepath.Join(directory, "photo.png")
	copyPath := filepath.Join(directory, "photo-copy.jpg")
	writePatternPNG(t, original, 320, 240, 0)
	reencodeImage(t, original, copyPath, 160, 120, 60)

	before := snapshotTree(t, directory)
	if _, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeSimilarImages), nil); err != nil {
		t.Fatalf("scan: %v", err)
	}
	assertSnapshotUnchanged(t, before, snapshotTree(t, directory))
}

func TestSimilarImagesAreDeterministic(t *testing.T) {
	directory := t.TempDir()
	for index := 0; index < 3; index++ {
		writePatternPNG(t, filepath.Join(directory, fmt.Sprintf("base-%d.png", index)), 320, 240, 0)
	}
	for index := 0; index < 2; index++ {
		writePatternPNG(t, filepath.Join(directory, fmt.Sprintf("other-%d.png", index)), 320, 240, 1)
	}

	request := sampleRequest(directory, models.ScanModeSimilarImages)
	request.Workers = 4
	first, err := Scan(context.Background(), request, nil)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	request.Workers = 2
	second, err := Scan(context.Background(), request, nil)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}

	if marshalResult(t, first) != marshalResult(t, second) {
		t.Fatalf("similar scans are not deterministic:\nfirst:  %s\nsecond: %s",
			marshalResult(t, first), marshalResult(t, second))
	}
	if len(first.SimilarGroups) != 2 {
		t.Fatalf("groups = %+v, want a base group and an other group", first.SimilarGroups)
	}
	counts := []int{first.SimilarGroups[0].Count, first.SimilarGroups[1].Count}
	if counts[0] != 3 || counts[1] != 2 {
		t.Fatalf("group counts = %v, want [3 2]", counts)
	}
}

func TestSimilarScanRejectsInvalidThreshold(t *testing.T) {
	directory := t.TempDir()
	writePatternPNG(t, filepath.Join(directory, "a.png"), 64, 64, 0)

	for _, value := range []int{-1, MaxDistanceLimit + 1} {
		_, err := Scan(context.Background(), models.DuplicateScanRequest{
			Directories: []string{directory},
			Mode:        models.ScanModeSimilarImages,
			MaxDistance: threshold(value),
		}, nil)
		if err == nil {
			t.Fatalf("maxDistance %d was accepted", value)
		}
	}
}

func TestSimilarVideosFindATrimmedReencodedCopy(t *testing.T) {
	if testing.Short() {
		t.Skip("video similarity runs ffmpeg")
	}
	ffmpegPath, ffprobePath := requireMediaRuntime(t)

	directory := t.TempDir()
	original := filepath.Join(directory, "bars.mp4")
	copyPath := filepath.Join(directory, "bars-trimmed.mp4")
	unrelated := filepath.Join(directory, "different.mp4")

	runFFmpeg(t, ffmpegPath,
		"-f", "lavfi", "-i", "smptebars=size=160x120:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", original,
	)
	runFFmpeg(t, ffmpegPath,
		"-ss", "1", "-i", original, "-t", "3", "-c:v", "libx264", "-crf", "30", "-c:a", "aac", "-y", copyPath,
	)
	runFFmpeg(t, ffmpegPath,
		"-f", "lavfi", "-i", "testsrc2=size=160x120:rate=15",
		"-t", "4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", unrelated,
	)
	if _, err := exec.Command(ffprobePath, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", copyPath).Output(); err != nil {
		t.Fatalf("probe generated clip: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeSimilarVideos,
		MaxDistance: threshold(DefaultMaxDistance),
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.SimilarGroups) != 1 {
		t.Fatalf("groups = %+v, want the original and its trimmed copy in one group", result.SimilarGroups)
	}
	group := result.SimilarGroups[0]
	if group.Count != 2 {
		t.Fatalf("group count = %d, want 2", group.Count)
	}
	if !containsBoth(memberPaths(group), original, copyPath) {
		t.Fatalf("group members = %v, want %s and %s", memberPaths(group), original, copyPath)
	}
	if contains(memberPaths(group), unrelated) {
		t.Fatalf("unrelated clip was grouped: %v", memberPaths(group))
	}
	for _, member := range group.Members {
		if member.Path != group.Representative && member.FrameA == nil {
			t.Fatalf("video member %s carries no matched timestamps", member.Path)
		}
	}
	t.Logf("similar video group: maxDistance=%d members=%+v", group.MaxDistance, group.Members)
}

func TestVideoDistanceUsesTheBestFramePair(t *testing.T) {
	left := hashEntry{
		path:       "/a.mp4",
		frames:     []uint64{0b1111, 0b0000},
		timestamps: []float64{0.5, 1.5},
	}
	right := hashEntry{
		path:       "/b.mp4",
		frames:     []uint64{0b1111, 0b1111},
		timestamps: []float64{0.5, 1.5},
	}

	distance, leftTime, rightTime := videoDistance(left, right)
	if distance != 0 {
		t.Fatalf("distance = %d, want 0 from the best pair", distance)
	}
	if leftTime != 0.5 || rightTime != 0.5 {
		t.Fatalf("matched timestamps = %v/%v, want 0.5/0.5", leftTime, rightTime)
	}
}

func requireMediaRuntime(t *testing.T) (string, string) {
	t.Helper()

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not available")
	}
	ffprobePath, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not available")
	}

	return ffmpegPath, ffprobePath
}

func runFFmpeg(t *testing.T, ffmpegPath string, args ...string) {
	t.Helper()

	command := exec.Command(ffmpegPath, append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"}, args...)...)
	command.Env = os.Environ()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, output)
	}
}

func pairDistance(t *testing.T, left, right string) int {
	t.Helper()

	leftData, err := os.ReadFile(left)
	if err != nil {
		t.Fatalf("read %s: %v", left, err)
	}
	rightData, err := os.ReadFile(right)
	if err != nil {
		t.Fatalf("read %s: %v", right, err)
	}
	leftHash, err := dHashImage(leftData)
	if err != nil {
		t.Fatalf("hash %s: %v", left, err)
	}
	rightHash, err := dHashImage(rightData)
	if err != nil {
		t.Fatalf("hash %s: %v", right, err)
	}

	return hammingDistance(leftHash, rightHash)
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}

	return info.Size()
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}

func containsBoth(values []string, first, second string) bool {
	return contains(values, first) && contains(values, second)
}

func memberPaths(group models.DuplicateScanSimilarGroup) []string {
	paths := make([]string, 0, len(group.Members))
	for _, member := range group.Members {
		paths = append(paths, member.Path)
	}

	return paths
}
