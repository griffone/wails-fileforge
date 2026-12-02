package image

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/anonymize"
	"fileforge-desktop/internal/models"
)

// toolStubRunner emits canned bridge lines without running Python.
type toolStubRunner struct {
	lines func(inputPaths []string) []string
}

func (s *toolStubRunner) RunPython(_ context.Context, _, _ string, args []string, _ []string, _ io.Reader, onLine func(string)) error {
	var listPath string
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--input-list" {
			listPath = args[index+1]
		}
	}

	payload, err := os.ReadFile(listPath)
	if err != nil {
		return err
	}
	var paths []string
	if err := json.Unmarshal(payload, &paths); err != nil {
		return err
	}
	for _, line := range s.lines(paths) {
		onLine(line)
	}

	return nil
}

func TestAnonymizeToolManifest(t *testing.T) {

	manifest := NewAnonymizeTool().Manifest()
	if manifest.ToolID != ToolIDImageAnonymize {
		t.Fatalf("tool id = %q", manifest.ToolID)
	}
	if manifest.Domain != "image" {
		t.Fatalf("domain = %q", manifest.Domain)
	}
	if len(manifest.InputExtensions) == 0 {
		t.Fatal("manifest declares no input extensions")
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("manifest must support single and batch")
	}
}

func TestAnonymizeToolPlanDefaults(t *testing.T) {

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeToolTestPNG(t, inputPath, 8, 8)

	restore := stubAnonymizeRuntime(t, dir)
	defer restore()

	tool := NewAnonymizeTool()
	plan, jobErr := tool.Plan(context.Background(), models.JobRequest{
		Mode:       "single",
		InputPaths: []string{inputPath},
		Options:    map[string]any{},
	})
	if jobErr != nil {
		t.Fatalf("Plan: %v", jobErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if got, want := filepath.Base(plan.Outputs[0].OutputPath), "photo_anon.png"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if plan.EffectiveOptions["method"] != anonymize.MethodBlur {
		t.Fatalf("method = %v", plan.EffectiveOptions["method"])
	}
	if plan.EffectiveOptions["strength"] != 50 {
		t.Fatalf("strength = %v", plan.EffectiveOptions["strength"])
	}
	if plan.EffectiveOptions["format"] != "keep" {
		t.Fatalf("format = %v", plan.EffectiveOptions["format"])
	}
}

func TestAnonymizeToolBatchCap(t *testing.T) {

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeToolTestPNG(t, inputPath, 4, 4)

	paths := make([]string, imageAnonymizeMaxImages+1)
	for index := range paths {
		paths[index] = inputPath
	}

	_, jobErr := NewAnonymizeTool().Plan(context.Background(), models.JobRequest{
		Mode:       "batch",
		InputPaths: paths,
	})
	if jobErr == nil {
		t.Fatal("expected the batch cap to reject the plan")
	}
	if jobErr.Code != models.ErrorCodeValidationInvalidInput || jobErr.DetailCode != anonymize.CodeInvalidInput {
		t.Fatalf("job error = %+v", jobErr)
	}
}

func TestAnonymizeToolExecuteNoFaces(t *testing.T) {

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeToolTestPNG(t, inputPath, 10, 6)

	restore := stubAnonymizeRuntime(t, dir)
	defer restore()

	runner := &toolStubRunner{lines: func([]string) []string {
		payload, _ := json.Marshal(map[string]any{
			"event":        "detections",
			"index":        0,
			"sourceWidth":  10,
			"sourceHeight": 6,
			"scaleX":       1,
			"scaleY":       1,
			"candidates":   [][]float64{},
		})

		return []string{string(payload)}
	}}

	tool := NewAnonymizeToolWithRunner(runner)
	item, jobErr := tool.ExecuteSingle(context.Background(), models.JobRequest{
		Mode:       "single",
		InputPaths: []string{inputPath},
		Options:    map[string]any{},
	})
	if jobErr != nil {
		t.Fatalf("ExecuteSingle: %v", jobErr)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	if item.Details["faces"] != 0 {
		t.Fatalf("faces = %v, want 0", item.Details["faces"])
	}
	if item.Message == "" {
		t.Fatal("a no-face success needs a result message")
	}
}

func TestAnonymizeToolExecuteDetectedFace(t *testing.T) {

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeToolTestPNG(t, inputPath, 40, 40)

	restore := stubAnonymizeRuntime(t, dir)
	defer restore()

	runner := &toolStubRunner{lines: func([]string) []string {
		payload, _ := json.Marshal(map[string]any{
			"event":        "detections",
			"index":        0,
			"sourceWidth":  40,
			"sourceHeight": 40,
			"scaleX":       1,
			"scaleY":       1,
			"candidates":   [][]float64{{32, 1, 1, 0.9, 0.9, 0, 0, 0, 0}},
		})

		return []string{string(payload)}
	}}

	tool := NewAnonymizeToolWithRunner(runner)
	item, jobErr := tool.ExecuteSingle(context.Background(), models.JobRequest{
		Mode:       "single",
		InputPaths: []string{inputPath},
		Options:    map[string]any{"method": "mosaic", "strength": 60},
	})
	if jobErr != nil {
		t.Fatalf("ExecuteSingle: %v", jobErr)
	}
	if item.Details["faces"] != 1 {
		t.Fatalf("faces = %v, want 1", item.Details["faces"])
	}
	if item.Details["method"] != anonymize.MethodMosaic {
		t.Fatalf("method = %v", item.Details["method"])
	}
	if item.Details["width"] != 40 || item.Details["height"] != 40 {
		t.Fatalf("dimensions = %v×%v", item.Details["width"], item.Details["height"])
	}
}

func TestAnonymizeToolRejectsInvalidOptions(t *testing.T) {

	cases := map[string]map[string]any{
		"method":         {"method": "pixelate"},
		"strength":       {"strength": 200},
		"scoreThreshold": {"scoreThreshold": 2},
		"expand":         {"expand": 0.9},
		"format":         {"format": "gif"},
	}

	for name, options := range cases {
		options := options
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, jobErr := NewAnonymizeTool().Plan(context.Background(), models.JobRequest{
				Mode:       "single",
				InputPaths: []string{"anything.png"},
				Options:    options,
			})
			if jobErr == nil || jobErr.DetailCode != anonymize.CodeInvalidOption {
				t.Fatalf("job error = %+v", jobErr)
			}
		})
	}
}

func TestAnonymizeToolRuntimeDegraded(t *testing.T) {

	original := resolveImageAnonymizeRuntime
	resolveImageAnonymizeRuntime = func() (imageAnonymizeRuntime, *anonymize.Error) {
		return imageAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: ImageAnonymizeRuntimeMissingReason,
		}
	}
	defer func() {
		resolveImageAnonymizeRuntime = original
	}()

	state := NewAnonymizeTool().RuntimeState(context.Background())
	if state.Healthy || state.Status != "degraded" {
		t.Fatalf("runtime state = %+v", state)
	}
}

// stubAnonymizeRuntime points the tool at a fake interpreter and model inside
// dir, so no real pack is needed.
func stubAnonymizeRuntime(t *testing.T, dir string) func() {
	t.Helper()

	pythonPath := filepath.Join(dir, "python")
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write python: %v", err)
	}
	modelPath := filepath.Join(dir, "model.onnx")
	if err := os.WriteFile(modelPath, bytes.Repeat([]byte{0x1}, 128<<10), 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}

	original := resolveImageAnonymizeRuntime
	resolveImageAnonymizeRuntime = func() (imageAnonymizeRuntime, *anonymize.Error) {
		return imageAnonymizeRuntime{PythonPath: pythonPath, ModelPath: modelPath, Model: "test.onnx"}, nil
	}

	return func() {
		resolveImageAnonymizeRuntime = original
	}
}

func writeToolTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			offset := y*img.Stride + x*4
			img.Pix[offset] = uint8((x*19 + y*7) % 256)
			img.Pix[offset+1] = uint8((x*11 + y*23) % 256)
			img.Pix[offset+2] = uint8((x*3 + y*29) % 256)
			img.Pix[offset+3] = 255
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode input: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
}
