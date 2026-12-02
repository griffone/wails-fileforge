package duplicates

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

func TestBigFilesReportsTopNWithFolderRollup(t *testing.T) {
	directory := t.TempDir()
	little := filepath.Join(directory, "a", "little.bin")
	medium := filepath.Join(directory, "a", "medium.bin")
	large := filepath.Join(directory, "b", "large.bin")
	huge := filepath.Join(directory, "b", "huge.bin")
	tiny := filepath.Join(directory, "tiny.bin")

	testutil.WriteFile(t, little, bytes.Repeat([]byte("l"), 1_000))
	testutil.WriteFile(t, medium, bytes.Repeat([]byte("m"), 2_000))
	testutil.WriteFile(t, large, bytes.Repeat([]byte("L"), 3_000))
	testutil.WriteFile(t, huge, bytes.Repeat([]byte("H"), 4_000))
	testutil.WriteFile(t, tiny, []byte("t"))

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories:   []string{directory},
		Mode:          models.ScanModeBigFiles,
		BigFilesLimit: 3,
		MinSizeBytes:  0,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.BigFiles) != 3 {
		t.Fatalf("big files = %d, want the top 3: %+v", len(result.BigFiles), result.BigFiles)
	}
	got := []string{result.BigFiles[0].Path, result.BigFiles[1].Path, result.BigFiles[2].Path}
	want := []string{huge, large, medium}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("top files = %v, want %v", got, want)
	}
	if result.BigFiles[0].Directory != filepath.Dir(huge) {
		t.Fatalf("first directory = %s, want %s", result.BigFiles[0].Directory, filepath.Dir(huge))
	}
	if result.Totals.FilesScanned != 5 {
		t.Fatalf("files scanned = %d, want 5", result.Totals.FilesScanned)
	}
	if result.Totals.BytesScanned != 10_001 {
		t.Fatalf("bytes scanned = %d, want 10001", result.Totals.BytesScanned)
	}

	rollups := make(map[string]models.DuplicateScanFolderRollup, len(result.FolderRollup))
	for _, rollup := range result.FolderRollup {
		rollups[rollup.Directory] = rollup
	}
	if rollups[filepath.Join(directory, "b")].SizeBytes != 7_000 {
		t.Fatalf("folder b bytes = %d, want 7000", rollups[filepath.Join(directory, "b")].SizeBytes)
	}
	if rollups[filepath.Join(directory, "a")].Files != 2 {
		t.Fatalf("folder a files = %d, want 2", rollups[filepath.Join(directory, "a")].Files)
	}
	if len(result.FolderRollup) != 3 {
		t.Fatalf("rollups = %+v, want three folders", result.FolderRollup)
	}
	if result.FolderRollup[0].SizeBytes < result.FolderRollup[1].SizeBytes {
		t.Fatalf("rollups are not sorted by size: %+v", result.FolderRollup)
	}
}

func TestBigFilesIsDeterministicAndReadOnly(t *testing.T) {
	directory := t.TempDir()
	for index := 0; index < 4; index++ {
		testutil.WriteFile(t, filepath.Join(directory, fmt.Sprintf("file-%d.bin", index)), bytes.Repeat([]byte("x"), 100*(index+1)))
	}

	before := snapshotTree(t, directory)
	first, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeBigFiles), nil)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	second, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeBigFiles), nil)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	assertSnapshotUnchanged(t, before, snapshotTree(t, directory))

	if marshalResult(t, first) != marshalResult(t, second) {
		t.Fatalf("big-file reports differ between runs")
	}
	if first.Totals.BytesScanned != 1_000 {
		t.Fatalf("bytes scanned = %d, want 1000", first.Totals.BytesScanned)
	}
}

func TestBrokenFilesReportsTypedReasons(t *testing.T) {
	directory := t.TempDir()

	validImage := filepath.Join(directory, "valid.png")
	writePNG(t, validImage, 40, 40)

	validPDF := filepath.Join(directory, "valid.pdf")
	writePDF(t, validPDF)

	truncatedPNG := filepath.Join(directory, "truncated.png")
	writeTruncatedPNG(t, truncatedPNG)

	invalidPDF := filepath.Join(directory, "invalid.pdf")
	testutil.WriteFile(t, invalidPDF, []byte("%PDF-1.4\nthis is not a PDF body"))

	empty := filepath.Join(directory, "empty.png")
	testutil.WriteFile(t, empty, nil)

	ignored := filepath.Join(directory, "notes.txt")
	testutil.WriteFile(t, ignored, []byte("not probed"))

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories:  []string{directory},
		Mode:         models.ScanModeBrokenFiles,
		MinSizeBytes: 0,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	byPath := make(map[string]models.DuplicateScanBrokenFile, len(result.BrokenFiles))
	for _, broken := range result.BrokenFiles {
		byPath[broken.Path] = broken
	}

	if broken, found := byPath[validImage]; found {
		t.Fatalf("valid image reported as broken: %+v", broken)
	}
	if broken, found := byPath[validPDF]; found {
		t.Fatalf("valid PDF reported as broken: %+v", broken)
	}
	if broken, found := byPath[ignored]; found {
		t.Fatalf("unknown extension was probed: %+v", broken)
	}

	if got := byPath[truncatedPNG].Reason; got != models.BrokenReasonImageDecode {
		t.Fatalf("truncated PNG reason = %q, want %q (%+v)", got, models.BrokenReasonImageDecode, byPath[truncatedPNG])
	}
	if byPath[truncatedPNG].Message == "" || strings.Contains(strings.ToLower(byPath[truncatedPNG].Message), "corrupt") {
		t.Fatalf("truncated PNG message = %q, want a concrete decode error", byPath[truncatedPNG].Message)
	}
	if got := byPath[invalidPDF].Reason; got != models.BrokenReasonPDFInvalid {
		t.Fatalf("invalid PDF reason = %q, want %q (%+v)", got, models.BrokenReasonPDFInvalid, byPath[invalidPDF])
	}
	if got := byPath[empty].Reason; got != models.BrokenReasonEmptyFile {
		t.Fatalf("empty file reason = %q, want %q", got, models.BrokenReasonEmptyFile)
	}
	if len(result.BrokenFiles) != 3 {
		t.Fatalf("broken files = %+v, want exactly the truncated image, invalid PDF and empty file", result.BrokenFiles)
	}
	if result.Totals.FilesProbed != 5 {
		t.Fatalf("files probed = %d, want 5 (the txt file is skipped)", result.Totals.FilesProbed)
	}
	if result.Totals.FilesScanned != 6 {
		t.Fatalf("files scanned = %d, want 6", result.Totals.FilesScanned)
	}
}

func TestBrokenFilesIsDeterministicAndReadOnly(t *testing.T) {
	directory := t.TempDir()
	writePNG(t, filepath.Join(directory, "b.png"), 30, 30)
	writePNG(t, filepath.Join(directory, "a.png"), 20, 20)
	testutil.WriteFile(t, filepath.Join(directory, "c.pdf"), []byte("%PDF-1.4 broken"))

	before := snapshotTree(t, directory)
	first, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeBrokenFiles), nil)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	second, err := Scan(context.Background(), sampleRequest(directory, models.ScanModeBrokenFiles), nil)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	assertSnapshotUnchanged(t, before, snapshotTree(t, directory))
	if marshalResult(t, first) != marshalResult(t, second) {
		t.Fatalf("broken-file reports differ between runs")
	}
	if len(first.BrokenFiles) != 1 || first.BrokenFiles[0].Path != filepath.Join(directory, "c.pdf") {
		t.Fatalf("broken files = %+v, want only c.pdf", first.BrokenFiles)
	}
}

func TestBrokenFilesWarnsWhenMediaRuntimeIsMissing(t *testing.T) {
	// The warning path is exercised by the real environment only when ffprobe
	// is absent; the helper decision is pure, so test it directly.
	if needsMediaProbe([]fileCandidate{{path: "a.png"}, {path: "b.pdf"}}) {
		t.Fatal("images and PDFs must not require the media runtime")
	}
	if !needsMediaProbe([]fileCandidate{{path: "a.mp4"}}) {
		t.Fatal("a video must require the media runtime")
	}
	if !needsMediaProbe([]fileCandidate{{path: "a.flac"}}) {
		t.Fatal("an audio file must require the media runtime")
	}
}

func writePNG(t *testing.T, path string, width, height int) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 6), G: uint8(y * 6), B: 120, A: 255})
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	testutil.WriteFile(t, path, buffer.Bytes())
}

func writeTruncatedPNG(t *testing.T, path string) {
	t.Helper()

	full := filepath.Join(t.TempDir(), "full.png")
	writePNG(t, full, 200, 200)
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatalf("read full PNG: %v", err)
	}
	testutil.WriteFile(t, path, data[:len(data)*3/5])
}

func writePDF(t *testing.T, path string) {
	t.Helper()

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "pt",
		Size:    gofpdf.SizeType{Wd: 200, Ht: 200},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.AddPage()
	pdf.SetFillColor(30, 60, 200)
	pdf.Rect(0, 0, 200, 200, "F")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatalf("write PDF fixture: %v", err)
	}
}
