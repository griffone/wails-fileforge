package image

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
	"fileforge-desktop/internal/verify"

	"github.com/h2non/bimg"
)

// Batch resize fixtures are generated per test: small images keep the suite
// fast and every dimension is asserted explicitly.

func resizeTestRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDImageResize,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func resizePlan(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, planErr := NewResizeTool().Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("plan not successful: %s", plan.Message)
	}

	return plan
}

func resizeExecute(t *testing.T, req models.JobRequest, plan models.PlanJobResponse) ([]models.JobResultItem, *models.JobError) {
	t.Helper()

	return NewResizeTool().ExecutePlan(context.Background(), req, plan, nil)
}

func resizeImageSize(t *testing.T, path string) (int, int) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	metadata, metaErr := bimg.Metadata(data)
	if metaErr != nil {
		t.Fatalf("read metadata of %s: %v", filepath.Base(path), metaErr)
	}

	return metadata.Size.Width, metadata.Size.Height
}

func assertResizeSize(t *testing.T, path string, wantWidth, wantHeight int) {
	t.Helper()

	width, height := resizeImageSize(t, path)
	if width != wantWidth || height != wantHeight {
		t.Fatalf("%s is %dx%d, want %dx%d", filepath.Base(path), width, height, wantWidth, wantHeight)
	}
}

func TestResizeManifest(t *testing.T) {
	manifest := NewResizeTool().Manifest()

	if manifest.ToolID != ToolIDImageResize || manifest.Domain != "image" {
		t.Fatalf("manifest identity = %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("the resize tool must support single and batch jobs")
	}
	if strings.Join(manifest.RuntimeDeps, ",") != "libvips" {
		t.Fatalf("runtime deps = %v, want libvips", manifest.RuntimeDeps)
	}
}

func TestResizeDimensionsLongestEdge(t *testing.T) {
	tests := []struct {
		name         string
		sourceWidth  int
		sourceHeight int
		longestEdge  int
		allowUpscale bool
		wantWidth    int
		wantHeight   int
		wantResample bool
		wantUpscale  bool
		wantAxis     string
	}{
		{name: "landscape", sourceWidth: 4000, sourceHeight: 3000, longestEdge: 1920, wantWidth: 1920, wantHeight: 1440, wantResample: true, wantAxis: resizeAxisWidth},
		{name: "portrait", sourceWidth: 3000, sourceHeight: 4000, longestEdge: 1920, wantWidth: 1440, wantHeight: 1920, wantResample: true, wantAxis: resizeAxisHeight},
		{name: "square", sourceWidth: 1000, sourceHeight: 1000, longestEdge: 400, wantWidth: 400, wantHeight: 400, wantResample: true, wantAxis: resizeAxisWidth},
		{name: "panorama", sourceWidth: 5000, sourceHeight: 1000, longestEdge: 400, wantWidth: 400, wantHeight: 80, wantResample: true, wantAxis: resizeAxisWidth},
		{name: "already below target", sourceWidth: 800, sourceHeight: 600, longestEdge: 1920, wantWidth: 800, wantHeight: 600},
		{name: "exactly at target", sourceWidth: 1920, sourceHeight: 1080, longestEdge: 1920, wantWidth: 1920, wantHeight: 1080},
		{name: "upscale allowed", sourceWidth: 800, sourceHeight: 600, longestEdge: 1920, allowUpscale: true, wantWidth: 1920, wantHeight: 1440, wantResample: true, wantUpscale: true, wantAxis: resizeAxisWidth},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options, normalizeErr := NormalizeResizeOptions(ResizeOptions{
				Mode:         ResizeModeLongestEdge,
				LongestEdge:  tt.longestEdge,
				AllowUpscale: tt.allowUpscale,
			})
			if normalizeErr != nil {
				t.Fatalf("normalize: %s", normalizeErr.Message)
			}

			plan, err := ResizeDimensions(tt.sourceWidth, tt.sourceHeight, options)
			if err != nil {
				t.Fatalf("dimensions: %s", err.Message)
			}
			if plan.Width != tt.wantWidth || plan.Height != tt.wantHeight {
				t.Fatalf("size = %dx%d, want %dx%d", plan.Width, plan.Height, tt.wantWidth, tt.wantHeight)
			}
			if plan.Resample != tt.wantResample || plan.Upscale != tt.wantUpscale {
				t.Fatalf("resample/upscale = %v/%v, want %v/%v", plan.Resample, plan.Upscale, tt.wantResample, tt.wantUpscale)
			}
			if tt.wantAxis != "" && plan.Axis != tt.wantAxis {
				t.Fatalf("axis = %q, want %q", plan.Axis, tt.wantAxis)
			}
		})
	}
}

func TestResizeDimensionsPercent(t *testing.T) {
	tests := []struct {
		name         string
		sourceWidth  int
		sourceHeight int
		percent      int
		allowUpscale bool
		wantWidth    int
		wantHeight   int
		wantResample bool
	}{
		{name: "half", sourceWidth: 1000, sourceHeight: 500, percent: 50, wantWidth: 500, wantHeight: 250, wantResample: true},
		{name: "rounding", sourceWidth: 333, sourceHeight: 111, percent: 50, wantWidth: 167, wantHeight: 56, wantResample: true},
		{name: "full", sourceWidth: 100, sourceHeight: 100, percent: 100, wantWidth: 100, wantHeight: 100},
		{name: "upscale refused", sourceWidth: 200, sourceHeight: 100, percent: 200, wantWidth: 200, wantHeight: 100},
		{name: "upscale allowed", sourceWidth: 200, sourceHeight: 100, percent: 200, allowUpscale: true, wantWidth: 400, wantHeight: 200, wantResample: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options, normalizeErr := NormalizeResizeOptions(ResizeOptions{
				Mode:         ResizeModePercent,
				Percent:      tt.percent,
				AllowUpscale: tt.allowUpscale,
			})
			if normalizeErr != nil {
				t.Fatalf("normalize: %s", normalizeErr.Message)
			}

			plan, err := ResizeDimensions(tt.sourceWidth, tt.sourceHeight, options)
			if err != nil {
				t.Fatalf("dimensions: %s", err.Message)
			}
			if plan.Width != tt.wantWidth || plan.Height != tt.wantHeight {
				t.Fatalf("size = %dx%d, want %dx%d", plan.Width, plan.Height, tt.wantWidth, tt.wantHeight)
			}
			if plan.Resample != tt.wantResample {
				t.Fatalf("resample = %v, want %v", plan.Resample, tt.wantResample)
			}
		})
	}
}

func TestResizeDimensionsExactFit(t *testing.T) {
	tests := []struct {
		name         string
		sourceWidth  int
		sourceHeight int
		boxWidth     int
		boxHeight    int
		fit          string
		allowUpscale bool
		wantWidth    int
		wantHeight   int
		wantResample bool
	}{
		{name: "contain width limited", sourceWidth: 1000, sourceHeight: 500, boxWidth: 800, boxHeight: 600, fit: ResizeFitContain, wantWidth: 800, wantHeight: 400, wantResample: true},
		{name: "contain height limited", sourceWidth: 500, sourceHeight: 1000, boxWidth: 800, boxHeight: 600, fit: ResizeFitContain, wantWidth: 300, wantHeight: 600, wantResample: true},
		{name: "contain odd aspect", sourceWidth: 1000, sourceHeight: 333, boxWidth: 500, boxHeight: 500, fit: ResizeFitContain, wantWidth: 500, wantHeight: 167, wantResample: true},
		{name: "contain upscale refused", sourceWidth: 100, sourceHeight: 100, boxWidth: 800, boxHeight: 600, fit: ResizeFitContain, wantWidth: 100, wantHeight: 100},
		{name: "contain upscale allowed", sourceWidth: 100, sourceHeight: 100, boxWidth: 800, boxHeight: 600, fit: ResizeFitContain, allowUpscale: true, wantWidth: 600, wantHeight: 600, wantResample: true},
		{name: "cover downsizes", sourceWidth: 2000, sourceHeight: 1000, boxWidth: 800, boxHeight: 600, fit: ResizeFitCover, wantWidth: 800, wantHeight: 600, wantResample: true},
		{name: "cover upscale refused", sourceWidth: 1000, sourceHeight: 500, boxWidth: 800, boxHeight: 600, fit: ResizeFitCover, wantWidth: 1000, wantHeight: 500},
		{name: "cover upscale allowed", sourceWidth: 1000, sourceHeight: 500, boxWidth: 800, boxHeight: 600, fit: ResizeFitCover, allowUpscale: true, wantWidth: 800, wantHeight: 600, wantResample: true},
		{name: "stretch upscale refused", sourceWidth: 1000, sourceHeight: 500, boxWidth: 800, boxHeight: 600, fit: ResizeFitStretch, wantWidth: 1000, wantHeight: 500},
		{name: "stretch upscale allowed", sourceWidth: 1000, sourceHeight: 500, boxWidth: 800, boxHeight: 600, fit: ResizeFitStretch, allowUpscale: true, wantWidth: 800, wantHeight: 600, wantResample: true},
		{name: "stretch downsizes", sourceWidth: 4000, sourceHeight: 2000, boxWidth: 800, boxHeight: 600, fit: ResizeFitStretch, wantWidth: 800, wantHeight: 600, wantResample: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options, normalizeErr := NormalizeResizeOptions(ResizeOptions{
				Mode:         ResizeModeExact,
				Width:        tt.boxWidth,
				Height:       tt.boxHeight,
				Fit:          tt.fit,
				AllowUpscale: tt.allowUpscale,
			})
			if normalizeErr != nil {
				t.Fatalf("normalize: %s", normalizeErr.Message)
			}

			plan, err := ResizeDimensions(tt.sourceWidth, tt.sourceHeight, options)
			if err != nil {
				t.Fatalf("dimensions: %s", err.Message)
			}
			if plan.Width != tt.wantWidth || plan.Height != tt.wantHeight {
				t.Fatalf("size = %dx%d, want %dx%d", plan.Width, plan.Height, tt.wantWidth, tt.wantHeight)
			}
			if plan.Resample != tt.wantResample {
				t.Fatalf("resample = %v, want %v", plan.Resample, tt.wantResample)
			}
		})
	}
}

func TestResizeDimensionsEnforcesLimits(t *testing.T) {
	percentOptions, normalizeErr := NormalizeResizeOptions(ResizeOptions{
		Mode:         ResizeModePercent,
		Percent:      ResizeMaxPercent,
		AllowUpscale: true,
	})
	if normalizeErr != nil {
		t.Fatalf("normalize percent: %s", normalizeErr.Message)
	}
	if _, err := ResizeDimensions(10000, 5000, percentOptions); err == nil || err.Code != ErrorCodeResizeSideLimit {
		t.Fatalf("percent 400%% of 10000px must hit the side limit, got %+v", err)
	}

	exactOptions, normalizeErr := NormalizeResizeOptions(ResizeOptions{
		Mode:   ResizeModeExact,
		Width:  ResizeMaxSide,
		Height: ResizeMaxSide,
		Fit:    ResizeFitStretch,
	})
	if normalizeErr != nil {
		t.Fatalf("normalize exact: %s", normalizeErr.Message)
	}
	if _, err := ResizeDimensions(40000, 40000, exactOptions); err == nil || err.Code != ErrorCodeResizePixelLimit {
		t.Fatalf("20000x20000 must hit the pixel limit, got %+v", err)
	}
}

func TestResizeOptionValidation(t *testing.T) {
	tests := []struct {
		name     string
		options  ResizeOptions
		wantCode string
	}{
		{name: "unknown mode", options: ResizeOptions{Mode: "shrink"}, wantCode: ErrorCodeResizeModeInvalid},
		{name: "longest edge too small", options: ResizeOptions{Mode: ResizeModeLongestEdge, LongestEdge: 8}, wantCode: ErrorCodeResizeLongestEdgeBad},
		{name: "longest edge too large", options: ResizeOptions{Mode: ResizeModeLongestEdge, LongestEdge: 20001}, wantCode: ErrorCodeResizeLongestEdgeBad},
		{name: "percent zero", options: ResizeOptions{Mode: ResizeModePercent, Percent: -1}, wantCode: ErrorCodeResizePercentBad},
		{name: "percent too large", options: ResizeOptions{Mode: ResizeModePercent, Percent: 401}, wantCode: ErrorCodeResizePercentBad},
		{name: "exact without width", options: ResizeOptions{Mode: ResizeModeExact, Height: 100}, wantCode: ErrorCodeResizeWidthBad},
		{name: "exact without height", options: ResizeOptions{Mode: ResizeModeExact, Width: 100}, wantCode: ErrorCodeResizeHeightBad},
		{name: "exact width above the side limit", options: ResizeOptions{Mode: ResizeModeExact, Width: 20001, Height: 100}, wantCode: ErrorCodeResizeSideLimit},
		{name: "unknown fit", options: ResizeOptions{Mode: ResizeModeExact, Width: 10, Height: 10, Fit: "squish"}, wantCode: ErrorCodeResizeFitInvalid},
		{name: "unknown format", options: ResizeOptions{Mode: ResizeModeLongestEdge, Format: "bmp"}, wantCode: ErrorCodeResizeFormatInvalid},
		{name: "quality out of range", options: ResizeOptions{Mode: ResizeModeLongestEdge, Quality: 101}, wantCode: ErrorCodeResizeQualityInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NormalizeResizeOptions(tt.options)
			if err == nil {
				t.Fatal("expected the options to be rejected")
			}
			if err.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q (%s)", err.Code, tt.wantCode, err.Message)
			}
		})
	}
}

func TestResizeToolPlanResolvesSizesAndNames(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 400, 300, false)

	plan := resizePlan(t, resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 200,
	}))

	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want 1", len(plan.Outputs))
	}
	if want := filepath.Join(dir, "photo_resized.png"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if plan.Message != "Ready to resize 1 image." {
		t.Fatalf("message = %q", plan.Message)
	}

	planned := resizePlannedImagesFromEffective(plan.EffectiveOptions)
	entry, found := planned[resizeOutputKey(input, plan.Outputs[0].OutputPath)]
	if !found {
		t.Fatalf("planned image missing from effective options: %v", plan.EffectiveOptions)
	}
	if entry.width != 200 || entry.height != 150 || !entry.resample {
		t.Fatalf("planned size = %+v, want 200x150 resampled", entry)
	}
}

func TestResizeToolPlanWarnsWhenNothingChanges(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "small.png")
	writeMetaPNG(t, input, 320, 200, false)

	plan := resizePlan(t, resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 1920,
	}))

	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "already at or below the target") {
		t.Fatalf("warnings = %v, want the no-upscale warning", plan.Warnings)
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "nothing will be resampled") {
		t.Fatalf("warnings = %v, want the whole-plan warning", plan.Warnings)
	}

	planned := resizePlannedImagesFromEffective(plan.EffectiveOptions)
	entry := planned[resizeOutputKey(input, plan.Outputs[0].OutputPath)]
	if entry.resample || entry.width != 320 || entry.height != 200 {
		t.Fatalf("planned entry = %+v, want a 320x200 passthrough", entry)
	}
}

func TestResizeToolPassthroughCopiesBytes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.jpg")
	writeMetaJPEG(t, input, 400, 300, 0)
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 1920,
	})
	plan := resizePlan(t, req)
	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	output, readErr := os.ReadFile(plan.Outputs[0].OutputPath)
	if readErr != nil {
		t.Fatalf("read output: %v", readErr)
	}
	if !bytes.Equal(output, original) {
		t.Fatal("a passthrough must copy the original bytes without re-encoding")
	}
	assertResizeSize(t, plan.Outputs[0].OutputPath, 400, 300)
}

func TestResizeToolPassthroughConvertsFormatWithoutResampling(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "small.png")
	writeMetaPNG(t, input, 320, 200, false)

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 1920,
		"format":      "jpeg",
	})
	plan := resizePlan(t, req)
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "converted without resampling") {
		t.Fatalf("warnings = %v, want the converted-without-resampling warning", plan.Warnings)
	}

	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	assertResizeSize(t, plan.Outputs[0].OutputPath, 320, 200)

	data, err := os.ReadFile(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if format := normalizeFormatName(bimg.DetermineImageTypeName(data)); format != "jpeg" {
		t.Fatalf("output format = %q, want jpeg", format)
	}
}

func TestResizeToolExecutesLongestEdge(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 400, 300, false)

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 200,
	})
	plan := resizePlan(t, req)
	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["width"] != 200 || items[0].Details["height"] != 150 {
		t.Fatalf("details = %+v", items[0].Details)
	}

	output := plan.Outputs[0].OutputPath
	assertResizeSize(t, output, 200, 150)

	report := verify.VerifyPaths([]string{output})
	if !report.Success {
		t.Fatalf("verification failed: %s", report.Message)
	}
}

func TestResizeToolExactFits(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 400, 200, false)

	tests := []struct {
		name  string
		fit   string
		wantW int
		wantH int
	}{
		{name: "contain", fit: ResizeFitContain, wantW: 100, wantH: 50},
		{name: "cover", fit: ResizeFitCover, wantW: 100, wantH: 100},
		{name: "stretch", fit: ResizeFitStretch, wantW: 100, wantH: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := resizeTestRequest("single", []string{input}, map[string]any{
				"mode":   ResizeModeExact,
				"width":  100,
				"height": 100,
				"fit":    tt.fit,
			})
			plan := resizePlan(t, req)
			items, execErr := resizeExecute(t, req, plan)
			if execErr != nil {
				t.Fatalf("execute failed: %s", execErr.Message)
			}
			if len(items) != 1 || !items[0].Success {
				t.Fatalf("items = %+v", items)
			}
			assertResizeSize(t, plan.Outputs[0].OutputPath, tt.wantW, tt.wantH)
		})
	}
}

func TestResizeToolFormatConversion(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 300, 150, false)

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 100,
		"format":      "jpeg",
		"quality":     70,
	})
	plan := resizePlan(t, req)
	if filepath.Ext(plan.Outputs[0].OutputPath) != ".jpg" {
		t.Fatalf("output = %q, want a .jpg path", plan.Outputs[0].OutputPath)
	}

	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	assertResizeSize(t, plan.Outputs[0].OutputPath, 100, 50)

	data, err := os.ReadFile(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if format := normalizeFormatName(bimg.DetermineImageTypeName(data)); format != "jpeg" {
		t.Fatalf("output format = %q, want jpeg", format)
	}
}

func TestResizeToolMetadataModes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "tagged.jpg")
	writeMetaJPEG(t, input, 200, 120, 0)
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	tagged := withMetaEXIFOrientation(t, original, 1)
	if err := os.WriteFile(input, tagged, 0o644); err != nil {
		t.Fatalf("write tagged input: %v", err)
	}

	meta, metaErr := bimg.NewImage(tagged).Metadata()
	if metaErr != nil || meta.Orientation != 1 {
		t.Skipf("libvips build does not report the injected EXIF orientation (orientation=%d err=%v)", meta.Orientation, metaErr)
	}

	for _, tc := range []struct {
		name       string
		metadata   string
		wantOrient int
	}{
		{name: "strip", metadata: ResizeMetadataStrip, wantOrient: 0},
		{name: "preserve", metadata: ResizeMetadataPreserve, wantOrient: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := resizeTestRequest("single", []string{input}, map[string]any{
				"mode":        ResizeModeLongestEdge,
				"longestEdge": 100,
				"format":      "jpeg",
				"metadata":    tc.metadata,
			})
			plan := resizePlan(t, req)
			if _, execErr := resizeExecute(t, req, plan); execErr != nil {
				t.Fatalf("execute failed: %s", execErr.Message)
			}
			assertResizeSize(t, plan.Outputs[0].OutputPath, 100, 60)

			output, readErr := os.ReadFile(plan.Outputs[0].OutputPath)
			if readErr != nil {
				t.Fatalf("read output: %v", readErr)
			}
			outputMeta, outputErr := bimg.NewImage(output).Metadata()
			if outputErr != nil {
				t.Fatalf("read output metadata: %v", outputErr)
			}
			if outputMeta.Orientation != tc.wantOrient {
				t.Fatalf("orientation = %d, want %d", outputMeta.Orientation, tc.wantOrient)
			}
		})
	}
}

func TestResizeToolEXIFRotatedInputUsesVisualDimensions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "rotated.jpg")
	writeMetaJPEG(t, input, 120, 80, 6)

	// The fixture stores 120x80 with Orientation=6, so the visual axes are
	// 80x120 and every planned size must follow them.
	meta, metaErr := readPlanImageMeta(input)
	if metaErr != nil || meta.Width != 80 || meta.Height != 120 {
		t.Skipf("libvips build does not apply the EXIF orientation (meta=%+v err=%v)", meta, metaErr)
	}

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 40,
	})
	plan := resizePlan(t, req)
	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	// Visual 80x120 scaled to 40 on the longest edge: 27x40.
	assertResizeSize(t, plan.Outputs[0].OutputPath, 27, 40)
}

func TestResizeToolAnimatedGIFWarnsAndTakesTheFirstFrame(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "animated.gif")
	writeMetaGIF(t, input, 3, 60, 40)

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 30,
	})
	plan := resizePlan(t, req)
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "only the first frame") {
		t.Fatalf("warnings = %v, want the animated warning", plan.Warnings)
	}

	items, execErr := resizeExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	assertResizeSize(t, plan.Outputs[0].OutputPath, 30, 20)
}

func TestResizeToolInputLimit(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 100, 100, false)

	inputs := make([]string, 0, resizeMaxInputs+1)
	for index := 0; index <= resizeMaxInputs; index++ {
		inputs = append(inputs, input)
	}

	_, planErr := NewResizeTool().Plan(context.Background(), resizeTestRequest("batch", inputs, map[string]any{"mode": ResizeModeLongestEdge}))
	if planErr == nil || planErr.DetailCode != ErrorCodeResizeInputLimit {
		t.Fatalf("plan error = %+v, want %s", planErr, ErrorCodeResizeInputLimit)
	}
}

func TestResizeToolPlaceholderForBrokenInput(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.png")
	writeMetaPNG(t, good, 200, 100, false)
	broken := filepath.Join(dir, "broken.png")
	if err := os.WriteFile(broken, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write broken fixture: %v", err)
	}

	req := resizeTestRequest("batch", []string{good, broken}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 100,
	})
	plan := resizePlan(t, req)
	testutil.AssertPlannedOutputsDoNotCollideWithInputs(t, plan, req.InputPaths)

	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %d, want one image plus one placeholder", len(plan.Outputs))
	}
	if plan.Outputs[1].OutputPath != "" {
		t.Fatalf("placeholder output = %q, want an empty path", plan.Outputs[1].OutputPath)
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "reported as failed") {
		t.Fatalf("warnings = %v, want the unreadable-input warning", plan.Warnings)
	}

	items, execErr := resizeExecute(t, req, plan)
	if execErr == nil {
		t.Fatal("a broken input must fail the batch")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("the readable image must succeed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != ErrorCodeResizeInputNotFound {
		t.Fatalf("broken item = %+v, want %s", items[1], ErrorCodeResizeInputNotFound)
	}
	assertResizeSize(t, plan.Outputs[0].OutputPath, 100, 50)
}

func TestResizeToolRetrySubset(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	second := filepath.Join(dir, "second.png")
	third := filepath.Join(dir, "third.png")
	writeMetaPNG(t, first, 200, 100, false)
	writeMetaPNG(t, second, 200, 100, false)
	writeMetaPNG(t, third, 200, 100, false)

	req := resizeTestRequest("batch", []string{first, second, third}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 50,
	})
	plan := resizePlan(t, req)

	retryPlan := plan
	retryPlan.Outputs = plan.Outputs[1:2]

	items, execErr := resizeExecute(t, req, retryPlan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || items[0].InputPath != second {
		t.Fatalf("items = %+v, want only the planned second image", items)
	}

	for index, output := range plan.Outputs {
		_, err := os.Stat(output.OutputPath)
		switch index {
		case 1:
			if err != nil {
				t.Fatalf("planned output is missing: %v", err)
			}
		default:
			if !os.IsNotExist(err) {
				t.Fatalf("unplanned output %d must not be written", index)
			}
		}
	}
}

func TestResizeToolProgressAndCancellation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 200, 100, false)

	req := resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 100,
	})
	plan := resizePlan(t, req)

	seen := make([]models.JobProgress, 0, 1)
	if _, execErr := NewResizeTool().ExecutePlan(context.Background(), req, plan, func(progress models.JobProgress) {
		seen = append(seen, progress)
	}); execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(seen) != 1 || seen[0].Current != 1 || seen[0].Total != 1 {
		t.Fatalf("progress = %+v, want one completed item", seen)
	}

	cancelledPlan := resizePlan(t, req)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr := NewResizeTool().ExecutePlan(ctx, req, cancelledPlan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeResizeCancelled {
		t.Fatalf("exec error = %+v, want %s", execErr, ErrorCodeResizeCancelled)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v, want none after cancellation", items)
	}
	if _, err := os.Stat(cancelledPlan.Outputs[0].OutputPath); !os.IsNotExist(err) {
		t.Fatal("a cancelled resize must not leave an output file")
	}
}

func TestResizeToolCollisionSafeNames(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 200, 100, false)
	if err := os.WriteFile(filepath.Join(dir, "photo_resized.png"), []byte("existing"), 0o644); err != nil {
		t.Fatalf("create colliding output: %v", err)
	}

	plan := resizePlan(t, resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 100,
	}))

	if want := filepath.Join(dir, "photo_resized-2.png"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted {
		t.Fatal("a suffixed output must be reported as adjusted")
	}
}

func TestResizeToolRejectsInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(text, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	tests := []struct {
		name     string
		req      models.JobRequest
		wantCode string
	}{
		{
			name:     "missing input",
			req:      resizeTestRequest("single", []string{filepath.Join(dir, "absent.png")}, map[string]any{"mode": ResizeModeLongestEdge}),
			wantCode: ErrorCodeResizeInputNotFound,
		},
		{
			name:     "unsupported extension",
			req:      resizeTestRequest("single", []string{text}, map[string]any{"mode": ResizeModeLongestEdge}),
			wantCode: ErrorCodeResizeInputUnsupported,
		},
		{
			name:     "single mode with two inputs",
			req:      resizeTestRequest("single", []string{text, text}, map[string]any{"mode": ResizeModeLongestEdge}),
			wantCode: ErrorCodeResizeInputRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, planErr := NewResizeTool().Plan(context.Background(), tt.req)
			if planErr == nil || planErr.DetailCode != tt.wantCode {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.wantCode)
			}
		})
	}
}

func TestResizeToolFractionalOptionRejected(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetaPNG(t, input, 100, 100, false)

	_, planErr := NewResizeTool().Plan(context.Background(), resizeTestRequest("single", []string{input}, map[string]any{
		"mode":        ResizeModeLongestEdge,
		"longestEdge": 100.5,
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeResizeLongestEdgeBad {
		t.Fatalf("plan error = %+v, want %s", planErr, ErrorCodeResizeLongestEdgeBad)
	}
}

func TestResizeExtension(t *testing.T) {
	tests := map[string]string{
		"jpeg": "jpg",
		"jpg":  "jpg",
		"png":  "png",
		"webp": "webp",
		"gif":  "gif",
	}
	for format, want := range tests {
		if got := ResizeExtension(format); got != want {
			t.Fatalf("ResizeExtension(%q) = %q, want %q", format, got, want)
		}
	}
}
