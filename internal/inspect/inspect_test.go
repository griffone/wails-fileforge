package inspect

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/h2non/bimg"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func writeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}

	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func writeTestWebP(t *testing.T, path string, width, height int) {
	t.Helper()

	pngPath := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, pngPath, width, height)

	content, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatalf("read webp source png: %v", err)
	}

	converted, err := bimg.NewImage(content).Convert(bimg.WEBP)
	if err != nil {
		if !bimg.IsTypeSupportedSave(bimg.WEBP) {
			t.Skipf("this libvips build cannot save WebP: %v", err)
		}
		t.Fatalf("convert webp fixture: %v", err)
	}
	if err := os.WriteFile(path, converted, 0o644); err != nil {
		t.Fatalf("write webp fixture: %v", err)
	}
}

func writeTestPDF(t *testing.T, path string, pageCount int) {
	t.Helper()

	pngPaths := make([]string, 0, pageCount)
	for page := 0; page < pageCount; page++ {
		pngPath := filepath.Join(t.TempDir(), fmt.Sprintf("page-%d.png", page+1))
		writeTestPNG(t, pngPath, 32, 24)
		pngPaths = append(pngPaths, pngPath)
	}

	if err := api.ImportImagesFile(context.Background(), pngPaths, path, nil, nil); err != nil {
		t.Fatalf("import images into pdf: %v", err)
	}
}

func TestInspectFileImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	writeTestPNG(t, path, 4, 3)

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected image to exist")
	}
	if info.Error != "" {
		t.Fatalf("expected no error, got %q", info.Error)
	}
	if info.Kind != "image" {
		t.Fatalf("expected image kind, got %q", info.Kind)
	}
	if info.Name != "photo.png" {
		t.Fatalf("expected name photo.png, got %q", info.Name)
	}
	if info.Directory != dir {
		t.Fatalf("expected directory %q, got %q", dir, info.Directory)
	}
	if info.Extension != "png" {
		t.Fatalf("expected extension png, got %q", info.Extension)
	}
	if info.Width != 4 || info.Height != 3 {
		t.Fatalf("expected 4x3 dimensions, got %dx%d", info.Width, info.Height)
	}
	if info.SizeBytes <= 0 {
		t.Fatal("expected a positive file size")
	}
	if info.ModifiedAt <= 0 {
		t.Fatal("expected a modification timestamp")
	}
	if info.MimeType != "image/png" {
		t.Fatalf("expected image/png, got %q", info.MimeType)
	}
}

func TestInspectFilePDFPageDims(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, path, 3)

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected PDF to exist")
	}
	if info.Error != "" {
		t.Fatalf("expected no error, got %q", info.Error)
	}
	if info.Kind != "pdf" {
		t.Fatalf("expected pdf kind, got %q", info.Kind)
	}
	if info.PageCount != 3 {
		t.Fatalf("expected 3 pages, got %d", info.PageCount)
	}
	if info.PageWidthPoints <= 0 || info.PageHeightPoints <= 0 {
		t.Fatalf("expected positive page dimensions, got %fx%f", info.PageWidthPoints, info.PageHeightPoints)
	}
}

func TestInspectFileInvalidPDFStaysTolerant(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.pdf")
	if err := os.WriteFile(path, []byte("this is not a pdf document"), 0o644); err != nil {
		t.Fatalf("write broken pdf: %v", err)
	}

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected broken PDF to exist")
	}
	if info.Error != "" {
		t.Fatalf("expected inspection to stay tolerant, got %q", info.Error)
	}
	if info.PageCount != 0 || info.PageWidthPoints != 0 || info.PageHeightPoints != 0 {
		t.Fatalf("expected no PDF metadata for a broken file, got %+v", info)
	}
}

func TestInspectFileDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("# Title\n"), 0o644); err != nil {
		t.Fatalf("write markdown: %v", err)
	}

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected document to exist")
	}
	if info.Kind != "document" {
		t.Fatalf("expected document kind, got %q", info.Kind)
	}
	if !strings.HasPrefix(info.MimeType, "text/markdown") {
		t.Fatalf("expected a markdown mime type, got %q", info.MimeType)
	}
	if info.Width != 0 || info.Height != 0 || info.PageCount != 0 {
		t.Fatal("expected no image or pdf metadata for a document")
	}
}

func TestInspectFileMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.png")

	info := InspectFile(path)
	if info.Exists {
		t.Fatal("expected missing file to report Exists=false")
	}
	if info.Error == "" {
		t.Fatal("expected an error reason for the missing file")
	}
	if info.Name != "missing.png" {
		t.Fatalf("expected name missing.png, got %q", info.Name)
	}
}

func TestInspectFileVideoToleratesMissingMetadata(t *testing.T) {
	original := videoMetadataCommand
	t.Cleanup(func() {
		videoMetadataCommand = original
	})
	videoMetadataCommand = func(context.Context, string) ([]byte, error) {
		return nil, errors.New("ffprobe not found")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(path, []byte("not a real video"), 0o644); err != nil {
		t.Fatalf("write fake video: %v", err)
	}

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected fake video to exist")
	}
	if info.Kind != "video" {
		t.Fatalf("expected video kind, got %q", info.Kind)
	}
	if info.Error != "" {
		t.Fatalf("expected inspection to stay tolerant, got %q", info.Error)
	}
	if info.DurationSeconds != 0 || info.Width != 0 || info.Height != 0 || info.VideoCodec != "" || info.AudioCodec != "" {
		t.Fatalf("expected no video metadata for a fake video, got %+v", info)
	}
}

func TestInspectFileVideoSetsMetadata(t *testing.T) {
	original := videoMetadataCommand
	t.Cleanup(func() {
		videoMetadataCommand = original
	})
	videoMetadataCommand = func(context.Context, string) ([]byte, error) {
		return []byte(`{
			"streams": [
				{"codec_type": "video", "codec_name": "h264", "width": 1920, "height": 1080},
				{"codec_type": "audio", "codec_name": "aac"}
			],
			"format": {"duration": "9.75"}
		}`), nil
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write fake video: %v", err)
	}

	info := InspectFile(path)
	if info.DurationSeconds != 9.75 {
		t.Fatalf("expected 9.75 seconds, got %v", info.DurationSeconds)
	}
	if info.Width != 1920 || info.Height != 1080 {
		t.Fatalf("expected 1920x1080, got %dx%d", info.Width, info.Height)
	}
	if info.VideoCodec != "h264" || info.AudioCodec != "aac" {
		t.Fatalf("expected h264/aac codecs, got %q/%q", info.VideoCodec, info.AudioCodec)
	}
}

func TestProbeVideoDurationParsesFFprobeOutput(t *testing.T) {
	original := videoDurationCommand
	t.Cleanup(func() {
		videoDurationCommand = original
	})

	videoDurationCommand = func(context.Context, string) ([]byte, error) {
		return []byte("12.5\n"), nil
	}

	duration, ok := ProbeVideoDuration(context.Background(), "/videos/clip.mp4")
	if !ok {
		t.Fatal("expected duration to be parsed")
	}
	if duration != 12.5 {
		t.Fatalf("expected 12.5 seconds, got %v", duration)
	}
}

func TestProbeVideoDurationIsTolerant(t *testing.T) {
	original := videoDurationCommand
	t.Cleanup(func() {
		videoDurationCommand = original
	})

	cases := []struct {
		name   string
		output []byte
		err    error
	}{
		{name: "missing ffprobe", err: errors.New("executable file not found")},
		{name: "empty output", output: []byte("\n")},
		{name: "not a number", output: []byte("N/A\n")},
		{name: "zero duration", output: []byte("0\n")},
		{name: "negative duration", output: []byte("-1\n")},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			videoDurationCommand = func(context.Context, string) ([]byte, error) {
				return testCase.output, testCase.err
			}

			if duration, ok := ProbeVideoDuration(context.Background(), "/videos/clip.mp4"); ok {
				t.Fatalf("expected no duration, got %v", duration)
			}
		})
	}

	videoDurationCommand = original
	if _, ok := ProbeVideoDuration(context.Background(), "  "); ok {
		t.Fatal("expected empty path to report no duration")
	}
}

func TestProbeVideoMetadataParsesFFprobeJSON(t *testing.T) {
	original := videoMetadataCommand
	t.Cleanup(func() {
		videoMetadataCommand = original
	})

	videoMetadataCommand = func(context.Context, string) ([]byte, error) {
		return []byte(`{
			"streams": [
				{"codec_type": "audio", "codec_name": "opus"},
				{"codec_type": "video", "codec_name": "vp9", "width": 160, "height": 120},
				{"codec_type": "audio", "codec_name": "aac"},
				{"codec_type": "video", "codec_name": "h264", "width": 640, "height": 480}
			],
			"format": {"duration": "12.5"}
		}`), nil
	}

	metadata, ok := ProbeVideoMetadata(context.Background(), "/videos/clip.webm")
	if !ok {
		t.Fatal("expected the metadata to parse")
	}
	if metadata.DurationSeconds != 12.5 {
		t.Fatalf("expected 12.5 seconds, got %v", metadata.DurationSeconds)
	}
	if metadata.Width != 160 || metadata.Height != 120 {
		t.Fatalf("expected the first video stream dimensions 160x120, got %dx%d", metadata.Width, metadata.Height)
	}
	if metadata.VideoCodec != "vp9" {
		t.Fatalf("expected the first video codec vp9, got %q", metadata.VideoCodec)
	}
	if metadata.AudioCodec != "opus" {
		t.Fatalf("expected the first audio codec opus, got %q", metadata.AudioCodec)
	}
}

func TestProbeVideoMetadataToleratesPartialAndBrokenOutput(t *testing.T) {
	original := videoMetadataCommand
	t.Cleanup(func() {
		videoMetadataCommand = original
	})

	t.Run("video stream without duration", func(t *testing.T) {
		videoMetadataCommand = func(context.Context, string) ([]byte, error) {
			return []byte(`{"streams": [{"codec_type": "video", "codec_name": "h264"}], "format": {}}`), nil
		}

		metadata, ok := ProbeVideoMetadata(context.Background(), "/videos/clip.mp4")
		if !ok {
			t.Fatal("expected a video stream to be enough")
		}
		if metadata.DurationSeconds != 0 || metadata.VideoCodec != "h264" {
			t.Fatalf("unexpected metadata: %+v", metadata)
		}
	})

	t.Run("duration without streams", func(t *testing.T) {
		videoMetadataCommand = func(context.Context, string) ([]byte, error) {
			return []byte(`{"streams": [], "format": {"duration": "3.25"}}`), nil
		}

		metadata, ok := ProbeVideoMetadata(context.Background(), "/videos/clip.mp4")
		if !ok {
			t.Fatal("expected a duration to be enough")
		}
		if metadata.DurationSeconds != 3.25 || metadata.VideoCodec != "" || metadata.AudioCodec != "" {
			t.Fatalf("unexpected metadata: %+v", metadata)
		}
	})

	cases := []struct {
		name   string
		output []byte
		err    error
	}{
		{name: "missing ffprobe", err: errors.New("executable file not found")},
		{name: "invalid json", output: []byte("not json")},
		{name: "empty payload", output: []byte(`{"streams": [], "format": {}}`)},
		{name: "zero duration", output: []byte(`{"streams": [], "format": {"duration": "0"}}`)},
		{name: "invalid duration", output: []byte(`{"streams": [], "format": {"duration": "N/A"}}`)},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			videoMetadataCommand = func(context.Context, string) ([]byte, error) {
				return testCase.output, testCase.err
			}

			if metadata, ok := ProbeVideoMetadata(context.Background(), "/videos/clip.mp4"); ok {
				t.Fatalf("expected no metadata, got %+v", metadata)
			}
		})
	}

	videoMetadataCommand = original
	if _, ok := ProbeVideoMetadata(context.Background(), "  "); ok {
		t.Fatal("expected an empty path to report no metadata")
	}
}

func TestProbeVideoMetadataParsesFrameRate(t *testing.T) {
	original := videoMetadataCommand
	t.Cleanup(func() {
		videoMetadataCommand = original
	})

	tests := []struct {
		name     string
		stream   string
		wantRate float64
	}{
		{name: "r_frame_rate", stream: `{"codec_type":"video","codec_name":"h264","r_frame_rate":"30000/1001","avg_frame_rate":"30/1"}`, wantRate: 30000.0 / 1001.0},
		{name: "falls back to avg_frame_rate", stream: `{"codec_type":"video","codec_name":"h264","r_frame_rate":"0/0","avg_frame_rate":"25/1"}`, wantRate: 25},
		{name: "both zero", stream: `{"codec_type":"video","codec_name":"h264","r_frame_rate":"0/0","avg_frame_rate":"0/0"}`, wantRate: 0},
		{name: "malformed", stream: `{"codec_type":"video","codec_name":"h264","r_frame_rate":"n/a","avg_frame_rate":"also-n/a"}`, wantRate: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			videoMetadataCommand = func(context.Context, string) ([]byte, error) {
				return []byte(`{"streams": [` + tt.stream + `], "format": {"duration": "5"}}`), nil
			}

			metadata, ok := ProbeVideoMetadata(context.Background(), "/videos/clip.mp4")
			if !ok {
				t.Fatal("expected the metadata to parse")
			}
			if metadata.FrameRate != tt.wantRate {
				t.Fatalf("frame rate = %v, want %v", metadata.FrameRate, tt.wantRate)
			}
		})
	}
}

func TestInspectFilesKeepsBatchAlive(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "photo.png")
	textPath := filepath.Join(dir, "notes.txt")
	missingPath := filepath.Join(dir, "missing.png")
	writeTestPNG(t, pngPath, 2, 2)
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write text file: %v", err)
	}

	files := InspectFiles([]string{pngPath, textPath, missingPath, ""})
	if len(files) != 4 {
		t.Fatalf("expected 4 results, got %d", len(files))
	}
	if files[0].Kind != "image" || !files[0].Exists {
		t.Fatalf("expected first result to be an existing image, got %+v", files[0])
	}
	if files[1].Kind != "document" || !files[1].Exists {
		t.Fatalf("expected second result to be an existing document file, got %+v", files[1])
	}
	if files[2].Exists || files[2].Error == "" {
		t.Fatalf("expected third result to report a missing file, got %+v", files[2])
	}
	if files[3].Error == "" {
		t.Fatal("expected empty path to report an error")
	}
}

func TestInspectFileWebPDimensions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.webp")
	writeTestWebP(t, path, 12, 7)

	info := InspectFile(path)
	if !info.Exists {
		t.Fatal("expected the WebP to exist")
	}
	if info.Error != "" {
		t.Fatalf("expected no error, got %q", info.Error)
	}
	if info.Kind != "image" {
		t.Fatalf("expected image kind, got %q", info.Kind)
	}
	if info.MimeType != "image/webp" {
		t.Fatalf("expected image/webp, got %q", info.MimeType)
	}
	if info.Width != 12 || info.Height != 7 {
		t.Fatalf("expected 12x7 dimensions, got %dx%d", info.Width, info.Height)
	}
}

func TestInspectFileClassifiesZipAndHTML(t *testing.T) {
	dir := t.TempDir()

	zipPath := filepath.Join(dir, "bundle.zip")
	zipFile, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip fixture: %v", err)
	}
	zipWriter := zip.NewWriter(zipFile)
	entry, err := zipWriter.Create("readme.txt")
	if err != nil {
		_ = zipFile.Close()
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := entry.Write([]byte("bundle")); err != nil {
		_ = zipFile.Close()
		t.Fatalf("write zip entry: %v", err)
	}
	if err := zipWriter.Close(); err != nil {
		_ = zipFile.Close()
		t.Fatalf("close zip writer: %v", err)
	}
	if err := zipFile.Close(); err != nil {
		t.Fatalf("close zip fixture: %v", err)
	}

	htmlPath := filepath.Join(dir, "srcset.html")
	if err := os.WriteFile(htmlPath, []byte("<!doctype html><p>snippet</p>"), 0o644); err != nil {
		t.Fatalf("write html fixture: %v", err)
	}

	zipInfo := InspectFile(zipPath)
	if zipInfo.Kind != "archive" {
		t.Fatalf("expected archive kind, got %q", zipInfo.Kind)
	}
	if zipInfo.MimeType != "application/zip" {
		t.Fatalf("expected application/zip, got %q", zipInfo.MimeType)
	}
	if !zipInfo.Exists || zipInfo.SizeBytes <= 0 {
		t.Fatalf("expected a readable zip, got %+v", zipInfo)
	}

	htmlInfo := InspectFile(htmlPath)
	if htmlInfo.Kind != "document" {
		t.Fatalf("expected document kind, got %q", htmlInfo.Kind)
	}
	if htmlInfo.MimeType != "text/html" {
		t.Fatalf("expected text/html, got %q", htmlInfo.MimeType)
	}
}

func TestInspectFileTXTIsDocument(t *testing.T) {
	dir := t.TempDir()

	textPath := filepath.Join(dir, "report_clean.txt")
	if err := os.WriteFile(textPath, []byte("Recognized text"), 0o644); err != nil {
		t.Fatalf("write txt fixture: %v", err)
	}

	info := InspectFile(textPath)
	if info.Kind != "document" {
		t.Fatalf("expected document kind, got %q", info.Kind)
	}
	if info.MimeType != "text/plain" {
		t.Fatalf("expected text/plain, got %q", info.MimeType)
	}
	if !info.Exists || info.SizeBytes <= 0 {
		t.Fatalf("expected a readable txt file, got %+v", info)
	}
}

func TestInspectFileSubtitlesAreDocuments(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name     string
		content  string
		wantMime string
	}{
		{name: "movie.srt", content: "1\n00:00:00,000 --> 00:00:02,000\nHello\n", wantMime: "application/x-subrip"},
		{name: "movie.vtt", content: "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nHello\n", wantMime: "text/vtt"},
	}

	for _, testCase := range cases {
		path := filepath.Join(dir, testCase.name)
		if err := os.WriteFile(path, []byte(testCase.content), 0o644); err != nil {
			t.Fatalf("write subtitle fixture %s: %v", path, err)
		}

		info := InspectFile(path)
		if info.Kind != "document" {
			t.Fatalf("%s: expected document kind, got %q", testCase.name, info.Kind)
		}
		if info.MimeType != testCase.wantMime {
			t.Fatalf("%s: expected %q, got %q", testCase.name, testCase.wantMime, info.MimeType)
		}
		if !info.Exists || info.SizeBytes <= 0 {
			t.Fatalf("%s: expected a readable subtitle file, got %+v", testCase.name, info)
		}
	}
}

func TestKindAndMIMEForHEIFAndAVIF(t *testing.T) {
	for _, extension := range []string{"heic", "heif", "avif"} {
		if kind := kindFromExtension(extension); kind != kindImage {
			t.Fatalf("%s kind = %q, want image", extension, kind)
		}
		if !supportsImageConfig(extension) {
			t.Fatalf("%s must use the image config path", extension)
		}
	}
	if got := mimeTypeFor("heic", kindImage); got != "image/heic" {
		t.Fatalf("heic mime = %q", got)
	}
	if got := mimeTypeFor("heif", kindImage); got != "image/heif" {
		t.Fatalf("heif mime = %q", got)
	}
	if got := mimeTypeFor("avif", kindImage); got != "image/avif" {
		t.Fatalf("avif mime = %q", got)
	}
}

func TestInspectAVIFDimensions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.avif")

	source := image.NewNRGBA(image.Rect(0, 0, 32, 18))
	source.Set(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode source: %v", err)
	}
	encoded, err := bimg.NewImage(buffer.Bytes()).Process(bimg.Options{Type: bimg.AVIF, Quality: 50, Speed: 8})
	if err != nil {
		t.Skipf("this libvips build cannot write AVIF: %v", err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatalf("write avif: %v", err)
	}

	info := InspectFile(path)
	if !info.Exists || info.Kind != kindImage || info.Width != 32 || info.Height != 18 {
		t.Fatalf("info = %+v", info)
	}
}
