package video

import (
	"context"
	"image"
	"image/color/palette"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/video/engine"
)

func stubVideoMetadata(t *testing.T, duration float64, width, height int) {
	t.Helper()

	original := probeVideoMetadata
	t.Cleanup(func() { probeVideoMetadata = original })
	probeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
		return inspect.VideoMetadata{DurationSeconds: duration, Width: width, Height: height}, true
	}
}

func stubVideoMetadataFailure(t *testing.T) {
	t.Helper()

	original := probeVideoMetadata
	t.Cleanup(func() { probeVideoMetadata = original })
	probeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
		return inspect.VideoMetadata{}, false
	}
}

func stubGIFOutputDuration(t *testing.T, duration float64, ok bool) {
	t.Helper()

	original := probeVideoDuration
	t.Cleanup(func() { probeVideoDuration = original })
	probeVideoDuration = func(context.Context, string) (float64, bool) {
		return duration, ok
	}
}

func writeTestGIF(t *testing.T, path string, width, height int) error {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	img := image.NewPaletted(image.Rect(0, 0, width, height), palette.Plan9)

	return gif.Encode(file, img, nil)
}

func gifWritingRunner(t *testing.T, width, height int) *stubCommandRunner {
	t.Helper()

	return &stubCommandRunner{run: func(_ string, args []string) error {
		if len(args) == 0 {
			return nil
		}

		return writeTestGIF(t, args[len(args)-1], width, height)
	}}
}

func gifPlanTool() *GIFTool {
	return NewGIFToolWithDeps(stubRuntimeProbe{}, nil)
}

func gifPlanOptions(duration float64) map[string]any {
	return map[string]any{"duration": duration}
}

func TestGIFPlanDefaultsAndExpectedSize(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)

	plan, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if want := filepath.Join(dir, "clip_clip.gif"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}

	effective := plan.EffectiveOptions
	if effective["fps"] != engine.GIFDefaultFPS || effective["width"] != engine.GIFDefaultWidth {
		t.Fatalf("defaults = %#v", effective)
	}
	if effective["dither"] != engine.GIFDitherSierra24A || effective["loop"] != 0 {
		t.Fatalf("dither/loop = %#v", effective)
	}
	if effective["expectedWidth"] != 480 || effective["expectedHeight"] != 270 {
		t.Fatalf("expected size = %#v", effective)
	}
	wantEstimate := int64(math.Round(480 * 270 * 12 * 10 * engine.GIFEstimatedBytesPerPixelPerFrame))
	if effective["estimatedBytes"] != wantEstimate {
		t.Fatalf("estimatedBytes = %#v, want %d", effective["estimatedBytes"], wantEstimate)
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "always re-encodes") {
		t.Fatalf("warnings must state the re-encode: %v", plan.Warnings)
	}
}

func TestGIFPlanClampsClipToTheSourceDuration(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 12, 1920, 1080)

	plan, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, map[string]any{
		"start":    8,
		"duration": 10,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if plan.EffectiveOptions["duration"] != 4.0 {
		t.Fatalf("duration = %#v, want the remaining 4 s", plan.EffectiveOptions["duration"])
	}
}

func TestGIFPlanRejectsOutOfRangeFPSAndWidth(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "fps low", options: map[string]any{"duration": 5, "fps": 4}, code: engine.ErrorCodeVideoGIFFPSInvalid},
		{name: "fps high", options: map[string]any{"duration": 5, "fps": 31}, code: engine.ErrorCodeVideoGIFFPSInvalid},
		{name: "width low", options: map[string]any{"duration": 5, "width": 159}, code: engine.ErrorCodeVideoGIFWidthInvalid},
		{name: "width high", options: map[string]any{"duration": 5, "width": 1281}, code: engine.ErrorCodeVideoGIFWidthInvalid},
		{name: "duration missing", options: map[string]any{}, code: engine.ErrorCodeVideoGIFTimeRangeInvalid},
		{name: "bad dither", options: map[string]any{"duration": 5, "dither": "atkinson"}, code: engine.ErrorCodeVideoGIFDitherInvalid},
		{name: "negative loop", options: map[string]any{"duration": 5, "loop": -1}, code: engine.ErrorCodeVideoGIFLoopInvalid},
	}

	for _, testCase := range cases {
		_, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, testCase.options))
		if planErr == nil || planErr.Code != testCase.code {
			t.Fatalf("%s: expected %s, got %#v", testCase.name, testCase.code, planErr)
		}
	}
}

func TestGIFPlanRejectsDurationOverTheHardCap(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 300, 1920, 1080)

	_, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(121)))
	if planErr == nil || planErr.Code != engine.ErrorCodeVideoGIFDurationLimit {
		t.Fatalf("expected VIDEO_GIF_DURATION_LIMIT, got %#v", planErr)
	}
}

func TestGIFPlanWarnsAndEstimatesAboveThirtySeconds(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 60, 1920, 1080)

	plan, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(45)))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	joined := strings.Join(plan.Warnings, " ")
	if !strings.Contains(joined, "estimated around") {
		t.Fatalf("long clip warning missing: %v", plan.Warnings)
	}
	if plan.EffectiveOptions["estimatedBytes"] == nil {
		t.Fatal("the plan must expose the estimated size")
	}
}

func TestGIFPlanRejectsAnUnreadableOrStillInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)

	stubVideoMetadataFailure(t)
	_, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(5)))
	if planErr == nil || planErr.Code != engine.ErrorCodeVideoGIFInputInvalid {
		t.Fatalf("expected VIDEO_GIF_INPUT_INVALID, got %#v", planErr)
	}

	stubVideoMetadata(t, 0, 1920, 1080)
	_, stillErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(5)))
	if stillErr == nil || stillErr.Code != engine.ErrorCodeVideoGIFInputInvalid {
		t.Fatalf("a still image must be rejected, got %#v", stillErr)
	}
}

func TestGIFPlanIsASingleJobTool(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one.mp4")
	second := filepath.Join(dir, "two.mp4")
	writeVideoFixture(t, first)
	writeVideoFixture(t, second)
	stubVideoMetadata(t, 10, 1920, 1080)

	_, batchErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "batch", []string{first, second}, gifPlanOptions(5)))
	if batchErr == nil {
		t.Fatal("batch mode must be rejected")
	}
	_, twoErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{first, second}, gifPlanOptions(5)))
	if twoErr == nil {
		t.Fatal("two inputs in single mode must be rejected")
	}
}

func TestGIFExecutePlanWritesAndVerifiesTheClip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)
	stubGIFOutputDuration(t, 10, true)

	tool := NewGIFToolWithDeps(stubRuntimeProbe{}, gifWritingRunner(t, 480, 270))
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %#v", items)
	}
	if items[0].Details["width"] != 480 || items[0].Details["height"] != 270 {
		t.Fatalf("details = %#v", items[0].Details)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
}

func TestGIFExecutePlanFailsOnWrongDimensions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)

	tool := NewGIFToolWithDeps(stubRuntimeProbe{}, gifWritingRunner(t, 320, 180))
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)), plan, nil)
	if execErr == nil || execErr.Code != engine.ErrorCodeVideoGIFVerifyFailed {
		t.Fatalf("expected VIDEO_GIF_VERIFY_FAILED, got %#v", execErr)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %#v", items)
	}
}

func TestGIFDurationMismatchIsAnAdvisoryWarning(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)
	stubGIFOutputDuration(t, 14, true)

	tool := NewGIFToolWithDeps(stubRuntimeProbe{}, gifWritingRunner(t, 480, 270))
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, gifPlanOptions(10)), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !items[0].Success {
		t.Fatalf("a duration mismatch must not fail the item: %#v", items[0])
	}
	advisory, _ := items[0].Details["durationAdvisory"].(string)
	if !strings.Contains(advisory, "duration is") {
		t.Fatalf("advisory = %q", advisory)
	}
}

func TestGIFPlanSupportsAllDithers(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 10, 1920, 1080)

	for _, dither := range []string{engine.GIFDitherSierra24A, engine.GIFDitherBayer, engine.GIFDitherNone} {
		plan, planErr := gifPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoGIF, "single", []string{input}, map[string]any{
			"duration": 5,
			"dither":   dither,
		}))
		if planErr != nil {
			t.Fatalf("%s: %v", dither, planErr)
		}
		if plan.EffectiveOptions["dither"] != dither {
			t.Fatalf("%s: effective %#v", dither, plan.EffectiveOptions)
		}
	}
}
