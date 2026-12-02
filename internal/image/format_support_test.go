package image

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"fileforge-desktop/internal/models"

	"github.com/h2non/bimg"
)

func stubFormatSupport(t *testing.T, support FormatSupport) {
	t.Helper()

	restore := resetFormatSupportForTests(func() FormatSupport { return support })
	t.Cleanup(restore)
}

func TestFormatSupportProbeIsCached(t *testing.T) {
	var calls atomic.Int32
	restore := resetFormatSupportForTests(func() FormatSupport {
		calls.Add(1)
		return FormatSupport{ReadHEIF: true, ReadAVIF: true, WriteAVIF: true}
	})
	defer restore()

	first := ImageFormatSupport()
	second := ImageFormatSupport()

	if calls.Load() != 1 {
		t.Fatalf("probe calls = %d, want 1", calls.Load())
	}
	if !first.ReadHEIF || !first.ReadAVIF || !first.WriteAVIF || first != second {
		t.Fatalf("support = %#v / %#v", first, second)
	}
}

func TestManifestStaysStaticWhenProbeSaysNo(t *testing.T) {
	stubFormatSupport(t, FormatSupport{})

	convertManifest := NewImageToolAdapter(nil).Manifest()
	if !containsAll(convertManifest.InputExtensions, "heic", "heif", "avif") {
		t.Fatalf("convert inputs = %v", convertManifest.InputExtensions)
	}
	if !containsAll(convertManifest.OutputExtensions, "avif") {
		t.Fatalf("convert outputs = %v", convertManifest.OutputExtensions)
	}

	resizeManifest := NewResizeTool().Manifest()
	if !containsAll(resizeManifest.InputExtensions, "heic", "heif", "avif") {
		t.Fatalf("resize inputs = %v", resizeManifest.InputExtensions)
	}
	if !containsAll(resizeManifest.OutputExtensions, "avif") {
		t.Fatalf("resize outputs = %v", resizeManifest.OutputExtensions)
	}

	compressManifest := NewCompressTool().Manifest()
	if !containsAll(compressManifest.InputExtensions, "heic", "heif", "avif") {
		t.Fatalf("compress inputs = %v", compressManifest.InputExtensions)
	}
	if !containsAll(compressManifest.OutputExtensions, "avif") {
		t.Fatalf("compress outputs = %v", compressManifest.OutputExtensions)
	}
}

func TestRuntimeStateReportsMissingCodecs(t *testing.T) {
	stubFormatSupport(t, FormatSupport{})

	for name, state := range map[string]string{
		"convert":  NewImageToolAdapter(nil).RuntimeState(context.Background()).Reason,
		"resize":   NewResizeTool().RuntimeState(context.Background()).Reason,
		"compress": NewCompressTool().RuntimeState(context.Background()).Reason,
	} {
		if !strings.Contains(state, "libheif") || !strings.Contains(state, "AV1") {
			t.Fatalf("%s reason = %q", name, state)
		}
	}
}

func TestPlanRefusesUnsupportedAndDecodeOnlyFormats(t *testing.T) {
	stubFormatSupport(t, FormatSupport{})

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "photo.png")
	writePlanPNG(t, pngPath, 32, 24)
	heicPath := filepath.Join(dir, "photo.heic")
	if err := os.WriteFile(heicPath, []byte("not really heic"), 0o644); err != nil {
		t.Fatalf("write heic: %v", err)
	}

	request := func(path string, options map[string]any) models.JobRequest {
		return models.JobRequest{Mode: "single", ToolID: "tool.image.convert", InputPaths: []string{path}, Options: options}
	}
	convert := NewImageToolAdapter(nil)
	resize := NewResizeTool()
	compress := NewCompressTool()

	cases := []struct {
		name   string
		run    func() *models.JobError
		format string
	}{
		{
			name: "convert avif output",
			run: func() *models.JobError {
				_, err := convert.Plan(context.Background(), request(pngPath, map[string]any{"format": "avif"}))
				return err
			},
			format: "avif",
		},
		{
			name: "convert heic output",
			run: func() *models.JobError {
				_, err := convert.Plan(context.Background(), request(pngPath, map[string]any{"format": "heic"}))
				return err
			},
			format: "heic",
		},
		{
			name: "convert heic input",
			run: func() *models.JobError {
				_, err := convert.Plan(context.Background(), request(heicPath, map[string]any{"format": "png"}))
				return err
			},
			format: "heic",
		},
		{
			name: "resize avif output",
			run: func() *models.JobError {
				_, err := resize.Plan(context.Background(), request(pngPath, map[string]any{
					"mode": "longestEdge", "longestEdge": float64(16), "format": "avif",
				}))
				return err
			},
			format: "avif",
		},
		{
			name: "resize heic output",
			run: func() *models.JobError {
				_, err := resize.Plan(context.Background(), request(pngPath, map[string]any{
					"mode": "longestEdge", "longestEdge": float64(16), "format": "heic",
				}))
				return err
			},
			format: "heic",
		},
		{
			name: "compress avif output",
			run: func() *models.JobError {
				_, err := compress.Plan(context.Background(), request(pngPath, map[string]any{
					"targetSizeBytes": float64(4096), "format": "avif",
				}))
				return err
			},
			format: "avif",
		},
		{
			name: "compress heic output",
			run: func() *models.JobError {
				_, err := compress.Plan(context.Background(), request(pngPath, map[string]any{
					"targetSizeBytes": float64(4096), "format": "heic",
				}))
				return err
			},
			format: "heic",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			jobErr := testCase.run()
			if jobErr == nil || jobErr.DetailCode != "IMAGE_FORMAT_UNSUPPORTED" {
				t.Fatalf("expected IMAGE_FORMAT_UNSUPPORTED, got %#v", jobErr)
			}
			if jobErr.Details["format"] != testCase.format {
				t.Fatalf("details = %#v", jobErr.Details)
			}
			if !strings.Contains(jobErr.Message, "Settings → Tools & Models") {
				t.Fatalf("message = %q", jobErr.Message)
			}
		})
	}
}

func TestEmbeddedAVIFSampleIsValid(t *testing.T) {
	if !CanReadAVIF() {
		t.Skip("this libvips build has no AV1 decoder")
	}
	if !canDecodeTinyAVIF() {
		t.Fatal("the embedded AVIF probe sample no longer decodes")
	}
}

func TestAVIFRoundTripKeepsDimensionsAndAlpha(t *testing.T) {
	if !CanWriteAVIF() {
		t.Skip("this libvips build has no AVIF encoder")
	}
	if !CanReadAVIF() {
		t.Fatal("an AVIF encoder implies an AVIF decoder; the probe disagrees")
	}

	source := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			alpha := uint8(255)
			if x < 10 {
				alpha = 0
			}
			source.Set(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 8), B: 120, A: alpha})
		}
	}
	var input bytes.Buffer
	if err := png.Encode(&input, source); err != nil {
		t.Fatalf("encode source: %v", err)
	}

	output, err := NewImageConverter().Convert(input.Bytes(), map[string]any{
		"format":      "avif",
		"avifQuality": float64(60),
		"avifSpeed":   float64(8),
	})
	if err != nil {
		t.Fatalf("convert to avif: %v", err)
	}

	metadata, metaErr := bimg.Metadata(output)
	if metaErr != nil {
		t.Fatalf("read avif: %v", metaErr)
	}
	if metadata.Size.Width != 40 || metadata.Size.Height != 20 {
		t.Fatalf("size = %dx%d", metadata.Size.Width, metadata.Size.Height)
	}
	if !metadata.Alpha {
		t.Fatal("AVIF lost the alpha channel")
	}
}

func TestAVIFStripsEXIFByDefault(t *testing.T) {
	if !CanWriteAVIF() {
		t.Skip("this libvips build has no AVIF encoder")
	}

	source := injectCompressEXIFOrientation(t, encodeCompressNoiseJPEG(t, 24, 16, 90))
	output, err := NewImageConverter().Convert(source, map[string]any{
		"format":      "avif",
		"avifQuality": float64(60),
		"avifSpeed":   float64(8),
	})
	if err != nil {
		t.Fatalf("convert to avif: %v", err)
	}

	metadata, metaErr := bimg.Metadata(output)
	if metaErr != nil {
		t.Fatalf("read avif: %v", metaErr)
	}
	if metadata.Orientation == 6 {
		t.Fatal("AVIF kept the EXIF orientation tag; EXIF must be stripped by default")
	}
	if metadata.EXIF.Datetime != "" || metadata.EXIF.Make != "" {
		t.Fatalf("AVIF kept EXIF: %#v", metadata.EXIF)
	}
}

func containsAll(values []string, wanted ...string) bool {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	for _, want := range wanted {
		if _, ok := set[want]; !ok {
			return false
		}
	}

	return true
}

func TestCompressAutoWarnsWhenDecodeOnlyInputFallsBack(t *testing.T) {
	stubFormatSupport(t, FormatSupport{ReadHEIF: true, ReadAVIF: true, WriteAVIF: false})

	dir := t.TempDir()
	heicPath := filepath.Join(dir, "photo.heic")
	avifPath := filepath.Join(dir, "photo.avif")
	for _, path := range []string{heicPath, avifPath} {
		if err := os.WriteFile(path, []byte("not really an image"), 0o644); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}

	tool := NewCompressTool()
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "heic input", input: heicPath, want: "decode-only"},
		{name: "avif input without encoder", input: avifPath, want: "AVIF output is unavailable"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plan, planErr := tool.Plan(context.Background(), models.JobRequest{
				Mode:       "single",
				ToolID:     "tool.image.compress",
				InputPaths: []string{testCase.input},
				Options:    map[string]any{"targetSizeBytes": float64(4096)},
			})
			if planErr != nil {
				t.Fatalf("plan failed: %v", planErr)
			}

			joined := strings.Join(plan.Warnings, " | ")
			if !strings.Contains(joined, testCase.want) {
				t.Fatalf("warnings = %v, want one containing %q", plan.Warnings, testCase.want)
			}
		})
	}
}

func TestCompressAVIFEffectiveOptionsUseAVIFDefaults(t *testing.T) {
	stubFormatSupport(t, FormatSupport{ReadHEIF: true, ReadAVIF: true, WriteAVIF: true})

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "photo.png")
	writePlanPNG(t, pngPath, 32, 24)
	avifPath := filepath.Join(dir, "photo.avif")
	if err := os.WriteFile(avifPath, []byte("not really an image"), 0o644); err != nil {
		t.Fatalf("write avif fixture: %v", err)
	}

	tool := NewCompressTool()
	explicitPlan, explicitErr := tool.Plan(context.Background(), models.JobRequest{
		Mode:       "single",
		ToolID:     "tool.image.compress",
		InputPaths: []string{pngPath},
		Options:    map[string]any{"targetSizeBytes": float64(4096), "format": "avif"},
	})
	if explicitErr != nil {
		t.Fatalf("explicit avif plan failed: %v", explicitErr)
	}
	if got := explicitPlan.EffectiveOptions["avifQuality"]; got != AVIFDefaultQuality {
		t.Fatalf("avifQuality = %v, want %d", got, AVIFDefaultQuality)
	}
	if got := explicitPlan.EffectiveOptions["avifSpeed"]; got != AVIFDefaultSpeed {
		t.Fatalf("avifSpeed = %v, want %d", got, AVIFDefaultSpeed)
	}

	autoPlan, autoErr := tool.Plan(context.Background(), models.JobRequest{
		Mode:       "single",
		ToolID:     "tool.image.compress",
		InputPaths: []string{avifPath},
		Options:    map[string]any{"targetSizeBytes": float64(4096)},
	})
	if autoErr != nil {
		t.Fatalf("auto avif plan failed: %v", autoErr)
	}
	if got := autoPlan.EffectiveOptions["format"]; got != "avif" {
		t.Fatalf("auto format = %v, want avif", got)
	}
	if got := autoPlan.EffectiveOptions["avifQuality"]; got != AVIFDefaultQuality {
		t.Fatalf("auto avifQuality = %v, want %d", got, AVIFDefaultQuality)
	}

	suppliedPlan, suppliedErr := tool.Plan(context.Background(), models.JobRequest{
		Mode:       "single",
		ToolID:     "tool.image.compress",
		InputPaths: []string{pngPath},
		Options: map[string]any{
			"targetSizeBytes": float64(4096),
			"format":          "avif",
			"avifQuality":     float64(45),
			"avifSpeed":       float64(8),
		},
	})
	if suppliedErr != nil {
		t.Fatalf("supplied avif plan failed: %v", suppliedErr)
	}
	if got := suppliedPlan.EffectiveOptions["avifQuality"]; got != int64(45) && got != 45 {
		t.Fatalf("supplied avifQuality = %v, want 45", got)
	}
	if got := suppliedPlan.EffectiveOptions["avifSpeed"]; got != 8 {
		t.Fatalf("supplied avifSpeed = %v, want 8", got)
	}
}

func TestAVIFQualityZeroEncodesAtTheFloor(t *testing.T) {
	if !CanWriteAVIF() {
		t.Skip("this libvips build has no AVIF encoder")
	}

	input := encodeCompressNoiseJPEG(t, 64, 48, 90)
	output, outcome, err := CompressToTarget(input, CompressOptions{
		TargetSizeBytes: 1 << 20,
		Format:          "avif",
		Quality:         0,
		AVIFSpeed:       8,
		StripMetadata:   true,
	})
	if err != nil {
		t.Fatalf("compress to avif with quality 0: %v", err)
	}
	if len(output) == 0 {
		t.Fatal("expected AVIF bytes")
	}
	if outcome.Quality < AVIFMinEncodeQuality {
		t.Fatalf("outcome quality = %d, want at least %d", outcome.Quality, AVIFMinEncodeQuality)
	}
	if meta, metaErr := bimg.Metadata(output); metaErr != nil || meta.Size.Width != 64 || meta.Size.Height != 48 {
		t.Fatalf("output meta = %+v, err = %v", meta.Size, metaErr)
	}
}
