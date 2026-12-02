package video

import (
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/video/engine"
)

func contactSheetPlanTool() *ContactSheetTool {
	return NewContactSheetToolWithDeps(stubRuntimeProbe{}, nil)
}

func writeTestSheet(t *testing.T, path string, width, height int, pngFormat bool) error {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if pngFormat {
		return png.Encode(file, img)
	}

	return jpeg.Encode(file, img, &jpeg.Options{Quality: 85})
}

func sheetWritingRunner(t *testing.T, width, height int, pngFormat bool) *stubCommandRunner {
	t.Helper()

	return &stubCommandRunner{run: func(_ string, args []string) error {
		if len(args) == 0 {
			return nil
		}

		return writeTestSheet(t, args[len(args)-1], width, height, pngFormat)
	}}
}

func TestContactSheetPlanGridMath(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 60, 1920, 1080)

	plan, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if want := filepath.Join(dir, "clip_contact.jpg"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}

	effective := plan.EffectiveOptions
	if effective["rows"] != 4 || effective["cols"] != 4 {
		t.Fatalf("grid = %#v", effective)
	}
	if effective["thumbWidth"] != 320 || effective["thumbHeight"] != 180 {
		t.Fatalf("thumbnail = %#v", effective)
	}
	if effective["sheetWidth"] != 1280 || effective["sheetHeight"] != 720 {
		t.Fatalf("sheet = %#v", effective)
	}
	if effective["tileCount"] != 16 {
		t.Fatalf("tileCount = %#v", effective["tileCount"])
	}
	wantRate := 16.0 / 60.0
	if rate, _ := effective["sampleFPS"].(float64); math.Abs(rate-wantRate) > 1e-9 {
		t.Fatalf("sampleFPS = %#v, want %f", effective["sampleFPS"], wantRate)
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "does not label tiles") {
		t.Fatalf("warnings must state the label limitation: %v", plan.Warnings)
	}
}

func TestContactSheetPlanIntervalSamplingWarnsAboutEmptyCells(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 20, 1920, 1080)

	plan, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, map[string]any{
		"interval": 5,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if plan.EffectiveOptions["sampleFPS"] != 0.2 {
		t.Fatalf("sampleFPS = %#v, want 0.2", plan.EffectiveOptions["sampleFPS"])
	}
	if plan.EffectiveOptions["sampleCount"] != 5 {
		t.Fatalf("sampleCount = %#v, want 5", plan.EffectiveOptions["sampleCount"])
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "fills only 5 of 16 tiles") {
		t.Fatalf("missing empty-cell warning: %v", plan.Warnings)
	}
}

func TestContactSheetPlanRejectsOutOfRangeControls(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 20, 1920, 1080)

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "rows zero", options: map[string]any{"rows": 0}, code: engine.ErrorCodeVideoContactSheetGridInvalid},
		{name: "cols nine", options: map[string]any{"cols": 9}, code: engine.ErrorCodeVideoContactSheetGridInvalid},
		{name: "thumb narrow", options: map[string]any{"thumbWidth": 79}, code: engine.ErrorCodeVideoContactSheetWidthInvalid},
		{name: "negative interval", options: map[string]any{"interval": -1}, code: engine.ErrorCodeVideoContactSheetIntervalInvalid},
		{name: "quality high", options: map[string]any{"quality": 101}, code: engine.ErrorCodeVideoContactSheetQualityInvalid},
		{name: "bad format", options: map[string]any{"format": "webp"}, code: engine.ErrorCodeVideoContactSheetFormatInvalid},
	}

	for _, testCase := range cases {
		_, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, testCase.options))
		if planErr == nil || planErr.Code != testCase.code {
			t.Fatalf("%s: expected %s, got %#v", testCase.name, testCase.code, planErr)
		}
	}
}

func TestContactSheetPlanPNGOutputWarnsQualityIsIgnored(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 20, 1920, 1080)

	plan, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, map[string]any{
		"format":  "png",
		"quality": 50,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !strings.HasSuffix(plan.Outputs[0].OutputPath, "_contact.png") {
		t.Fatalf("output = %q", plan.Outputs[0].OutputPath)
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "PNG is lossless") {
		t.Fatalf("missing PNG warning: %v", plan.Warnings)
	}
}

func TestContactSheetPlanRejectsAnUnreadableInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadataFailure(t)

	_, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeVideoContactSheetInputInvalid {
		t.Fatalf("expected VIDEO_CONTACT_SHEET_INPUT_INVALID, got %#v", planErr)
	}
}

func TestContactSheetPlanIsASingleJobTool(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one.mp4")
	second := filepath.Join(dir, "two.mp4")
	writeVideoFixture(t, first)
	writeVideoFixture(t, second)
	stubVideoMetadata(t, 20, 1920, 1080)

	_, batchErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "batch", []string{first, second}, nil))
	if batchErr == nil {
		t.Fatal("batch mode must be rejected")
	}
	_, twoErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{first, second}, nil))
	if twoErr == nil {
		t.Fatal("two inputs in single mode must be rejected")
	}
}

func TestContactSheetExecutePlanVerifiesAReadableSheet(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 60, 1920, 1080)

	tool := NewContactSheetToolWithDeps(stubRuntimeProbe{}, sheetWritingRunner(t, 1280, 720, false))
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %#v", items)
	}
	if items[0].Details["width"] != 1280 || items[0].Details["height"] != 720 || items[0].Details["tileCount"] != 16 {
		t.Fatalf("details = %#v", items[0].Details)
	}
}

func TestContactSheetDimensionMismatchIsAdvisory(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 60, 1920, 1080)

	tool := NewContactSheetToolWithDeps(stubRuntimeProbe{}, sheetWritingRunner(t, 640, 360, false))
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !items[0].Success {
		t.Fatalf("a dimension mismatch must stay advisory: %#v", items[0])
	}
	advisory, _ := items[0].Details["dimensionsAdvisory"].(string)
	if !strings.Contains(advisory, "expected 1280x720") {
		t.Fatalf("advisory = %q", advisory)
	}
}

func TestContactSheetExecutePlanFailsAnUnreadableSheet(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 60, 1920, 1080)

	runner := &stubCommandRunner{run: func(_ string, args []string) error {
		if len(args) == 0 {
			return nil
		}

		return os.WriteFile(args[len(args)-1], []byte("not an image"), 0o644)
	}}
	tool := NewContactSheetToolWithDeps(stubRuntimeProbe{}, runner)
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	_, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil), plan, nil)
	if execErr == nil || execErr.Code != engine.ErrorCodeVideoContactSheetVerifyFailed {
		t.Fatalf("expected VIDEO_CONTACT_SHEET_VERIFY_FAILED, got %#v", execErr)
	}
}

func TestContactSheetPlanRejectsAnEmptyClip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubVideoMetadata(t, 0, 1920, 1080)

	_, planErr := contactSheetPlanTool().Plan(context.Background(), videoToolRequest(ToolIDVideoContactSheet, "single", []string{input}, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeVideoContactSheetInputInvalid {
		t.Fatalf("expected VIDEO_CONTACT_SHEET_INPUT_INVALID, got %#v", planErr)
	}
}
