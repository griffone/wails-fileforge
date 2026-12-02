package video

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/anonymize"
	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
)

type okRuntimeProbe struct{}

func (okRuntimeProbe) Check(context.Context) error { return nil }

func TestVideoAnonymizeToolManifest(t *testing.T) {

	manifest := NewVideoAnonymizeTool().Manifest()
	if manifest.ToolID != ToolIDVideoAnonymize {
		t.Fatalf("tool id = %q", manifest.ToolID)
	}
	if manifest.Domain != "video" {
		t.Fatalf("domain = %q", manifest.Domain)
	}
	if manifest.SupportsBatch {
		t.Fatal("video anonymisation processes one video at a time")
	}
	if len(manifest.InputExtensions) == 0 || len(manifest.OutputExtensions) != 1 {
		t.Fatalf("manifest extensions = %v -> %v", manifest.InputExtensions, manifest.OutputExtensions)
	}
}

func TestVideoAnonymizeToolPlan(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0o644); err != nil {
		t.Fatalf("seed input: %v", err)
	}

	restore := stubVideoAnonymizeDeps(t, dir)
	defer restore()
	probeAnonymizeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
		return inspect.VideoMetadata{
			DurationSeconds: 5,
			Width:           160,
			Height:          120,
			FrameRate:       10,
			AudioCodec:      "aac",
		}, true
	}
	probeVideoRotation = func(context.Context, string) int { return 0 }

	tool := NewVideoAnonymizeToolWithDeps(okRuntimeProbe{}, nil, nil)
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
	if got, want := filepath.Base(plan.Outputs[0].OutputPath), "clip_anon.mp4"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if plan.EffectiveOptions["frameStep"] != 3 {
		t.Fatalf("frameStep = %v", plan.EffectiveOptions["frameStep"])
	}
	if plan.EffectiveOptions["width"] != 160 || plan.EffectiveOptions["height"] != 120 {
		t.Fatalf("dimensions = %v×%v", plan.EffectiveOptions["width"], plan.EffectiveOptions["height"])
	}
	if plan.EffectiveOptions["hasAudio"] != true {
		t.Fatalf("hasAudio = %v", plan.EffectiveOptions["hasAudio"])
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("the plan must state the sampling risk")
	}
}

func TestVideoAnonymizeToolAppliesRotation(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0o644); err != nil {
		t.Fatalf("seed input: %v", err)
	}

	restore := stubVideoAnonymizeDeps(t, dir)
	defer restore()
	probeAnonymizeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
		return inspect.VideoMetadata{DurationSeconds: 5, Width: 160, Height: 120, FrameRate: 10}, true
	}
	probeVideoRotation = func(context.Context, string) int { return 90 }

	tool := NewVideoAnonymizeToolWithDeps(okRuntimeProbe{}, nil, nil)
	plan, jobErr := tool.Plan(context.Background(), models.JobRequest{
		Mode:       "single",
		InputPaths: []string{inputPath},
	})
	if jobErr != nil {
		t.Fatalf("Plan: %v", jobErr)
	}
	if plan.EffectiveOptions["width"] != 120 || plan.EffectiveOptions["height"] != 160 {
		t.Fatalf("rotation was not applied: %v×%v", plan.EffectiveOptions["width"], plan.EffectiveOptions["height"])
	}
}

func TestVideoAnonymizeToolRejectsCaps(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0o644); err != nil {
		t.Fatalf("seed input: %v", err)
	}

	restore := stubVideoAnonymizeDeps(t, dir)
	defer restore()
	probeVideoRotation = func(context.Context, string) int { return 0 }

	cases := map[string]inspect.VideoMetadata{
		"too long":  {DurationSeconds: 601, Width: 160, Height: 120, FrameRate: 10},
		"too large": {DurationSeconds: 5, Width: 3840, Height: 2160, FrameRate: 10},
		"too fast":  {DurationSeconds: 5, Width: 160, Height: 120, FrameRate: 120},
	}

	for name, metadata := range cases {
		metadata := metadata
		t.Run(name, func(t *testing.T) {
			probeAnonymizeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
				return metadata, true
			}

			_, jobErr := NewVideoAnonymizeToolWithDeps(okRuntimeProbe{}, nil, nil).Plan(context.Background(), models.JobRequest{
				Mode:       "single",
				InputPaths: []string{inputPath},
			})
			if jobErr == nil || jobErr.DetailCode != anonymize.CodeLimitExceeded {
				t.Fatalf("job error = %+v", jobErr)
			}
		})
	}
}

func TestVideoAnonymizeToolExecutePlan(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	outputPath := filepath.Join(dir, "clip_anon.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0o644); err != nil {
		t.Fatalf("seed input: %v", err)
	}

	restore := stubVideoAnonymizeDeps(t, dir)
	defer restore()
	originalRun := runVideoAnonymize
	runVideoAnonymize = func(_ context.Context, _ anonymize.PythonRunner, _, _, _ string, _ anonymize.VideoRequest, _ anonymize.VideoOptions, _ func(int, string)) (*anonymize.VideoOutcome, error) {
		return &anonymize.VideoOutcome{
			OutputPath:      outputPath,
			Frames:          150,
			SampledFrames:   50,
			Faces:           2,
			DurationSeconds: 5,
		}, nil
	}
	defer func() {
		runVideoAnonymize = originalRun
	}()

	plan := models.PlanJobResponse{
		Success: true,
		Outputs: []models.PlannedOutput{{InputPath: inputPath, OutputPath: outputPath, OutputKind: "file"}},
		EffectiveOptions: map[string]any{
			"frameStep":       float64(3),
			"method":          "blur",
			"strength":        float64(50),
			"scoreThreshold":  0.6,
			"expand":          0.15,
			"durationSeconds": 5.0,
			"width":           float64(160),
			"height":          float64(120),
			"frameRate":       10.0,
			"hasAudio":        true,
		},
	}

	items, jobErr := NewVideoAnonymizeToolWithDeps(okRuntimeProbe{}, nil, nil).ExecutePlan(
		context.Background(),
		models.JobRequest{Mode: "single", InputPaths: []string{inputPath}},
		plan,
		nil,
	)
	if jobErr != nil {
		t.Fatalf("ExecutePlan: %v", jobErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["frames"] != 150 || items[0].Details["sampledFrames"] != 50 {
		t.Fatalf("details = %+v", items[0].Details)
	}
	if items[0].Details["faces"] != 2 {
		t.Fatalf("faces = %v", items[0].Details["faces"])
	}
	if items[0].Message == "" || items[0].Message == "anonymous" {
		t.Fatalf("message = %q", items[0].Message)
	}
}

func TestVideoAnonymizeToolRejectsBatch(t *testing.T) {

	_, jobErr := NewVideoAnonymizeToolWithDeps(okRuntimeProbe{}, nil, nil).ExecuteBatch(
		context.Background(),
		models.JobRequest{Mode: "batch", InputPaths: []string{"a.mp4", "b.mp4"}},
		nil,
	)
	if jobErr == nil {
		t.Fatal("expected batch mode to be rejected")
	}
}

// stubVideoAnonymizeDeps points the tool at a fake interpreter and model.
func stubVideoAnonymizeDeps(t *testing.T, dir string) func() {
	t.Helper()

	pythonPath := filepath.Join(dir, "python")
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write python: %v", err)
	}
	modelPath := filepath.Join(dir, "model.onnx")
	if err := os.WriteFile(modelPath, make([]byte, 128<<10), 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}

	originalRuntime := resolveVideoAnonymizeRuntime
	originalMetadata := probeAnonymizeVideoMetadata
	originalRotation := probeVideoRotation

	resolveVideoAnonymizeRuntime = func() (videoAnonymizeRuntime, *anonymize.Error) {
		return videoAnonymizeRuntime{PythonPath: pythonPath, ModelPath: modelPath, Model: "test.onnx"}, nil
	}

	return func() {
		resolveVideoAnonymizeRuntime = originalRuntime
		probeAnonymizeVideoMetadata = originalMetadata
		probeVideoRotation = originalRotation
	}
}
