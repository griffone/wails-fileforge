package duplicates

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/h2non/bimg"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

// writePatternPNG writes a deterministic picture built from nine vertical
// luminance stripes. dHash compares each pixel with its right neighbour, so an
// alternating stripe pattern produces a strong, resize-resistant hash; a
// smooth ramp produces the opposite and stands in for an unrelated picture.
func writePatternPNG(t *testing.T, path string, width, height, variant int) {
	t.Helper()

	var stripes [9]uint8
	switch variant {
	case 0:
		stripes = [9]uint8{240, 30, 240, 30, 240, 30, 240, 30, 240}
	case 1:
		// One stripe loses its brightness: eight bits differ from variant 0.
		stripes = [9]uint8{240, 30, 240, 30, 240, 30, 30, 30, 240}
	default:
		for index := range stripes {
			stripes[index] = uint8(index * 255 / 8)
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			level := stripes[x*9/width]
			img.SetRGBA(x, y, color.RGBA{R: level, G: level, B: level, A: 255})
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode fixture %s: %v", path, err)
	}
	testutil.WriteFile(t, path, buffer.Bytes())
}

// reencodeImage resizes and recompresses a PNG through bimg, producing the
// "same picture, different bytes" fixture a similarity scan must group.
func reencodeImage(t *testing.T, source, target string, width, height, quality int) {
	t.Helper()

	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read source image: %v", err)
	}

	processed, err := bimg.NewImage(data).Process(bimg.Options{
		Width:   width,
		Height:  height,
		Force:   true,
		Type:    bimg.JPEG,
		Quality: quality,
	})
	if err != nil {
		t.Fatalf("resize fixture: %v", err)
	}
	testutil.WriteFile(t, target, processed)
}

// fsSnapshot maps a relative path to its size, mode and content digest.
type fsSnapshot map[string]string

// snapshotTree records every file under root, including mtimes are excluded on
// purpose: reading a file must not change its mtime, but a coarse filesystem
// clock can make that assertion flaky. Content, size and mode are enough to
// prove nothing was created, moved or deleted.
func snapshotTree(t *testing.T, root string) fsSnapshot {
	t.Helper()

	snapshot := make(fsSnapshot)
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			relative, relativeErr := filepath.Rel(root, path)
			if relativeErr != nil {
				return relativeErr
			}
			if relative != "." {
				snapshot[relative+"/"] = "dir"
			}

			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		digest := sha256.Sum256(data)
		relative, relativeErr := filepath.Rel(root, path)
		if relativeErr != nil {
			return relativeErr
		}
		snapshot[relative] = info.Mode().String() + ":" + hex.EncodeToString(digest[:])

		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}

	return snapshot
}

func assertSnapshotUnchanged(t *testing.T, before, after fsSnapshot) {
	t.Helper()

	if len(before) != len(after) {
		t.Fatalf("filesystem changed: before %d entries, after %d", len(before), len(after))
	}
	for path, state := range before {
		if after[path] != state {
			t.Fatalf("filesystem changed at %s: before %q, after %q", path, state, after[path])
		}
	}
}

// marshalResult is the determinism comparison: two runs must serialize the
// same way, including warning order.
func marshalResult(t *testing.T, result Result) string {
	t.Helper()

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}

	return string(data)
}

func defaultScanMaxDistance() *int {
	value := DefaultMaxDistance

	return &value
}

func threshold(value int) *int {
	return &value
}

// writeSortedFiles asserts the sorted output contract.
func assertPathsSorted(t *testing.T, paths []string) {
	t.Helper()

	if !sort.StringsAreSorted(paths) {
		t.Fatalf("paths are not sorted: %v", paths)
	}
}

func sampleRequest(directory, mode string) models.DuplicateScanRequest {
	return models.DuplicateScanRequest{
		Directories:  []string{directory},
		Mode:         mode,
		MinSizeBytes: 0,
	}
}
