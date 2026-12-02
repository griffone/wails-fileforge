package anonymize

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/toolchain"
)

// TestModelAnonymizesFixtureVideo is the opt-in end-to-end video check. It uses
// the real model on a clip you own; detection is otherwise stubbed.
func TestModelAnonymizesFixtureVideo(t *testing.T) {
	fixture := os.Getenv("FILEFORGE_FACE_VIDEO_FIXTURE")
	if fixture == "" {
		t.Skip("set FILEFORGE_FACE_VIDEO_FIXTURE to a short clip to run the real model")
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture is not readable: %v", err)
	}

	pythonPath := os.Getenv("FILEFORGE_FACE_PYTHON")
	modelPath := os.Getenv("FILEFORGE_FACE_MODEL")
	if pythonPath == "" || modelPath == "" {
		dataDir, err := toolchain.DataDir()
		if err != nil {
			t.Skipf("managed data directory is unavailable: %v", err)
		}
		if pythonPath == "" {
			path, ok := toolchain.ManagedAnonymizePythonPath(dataDir)
			if !ok {
				t.Skip("the managed ONNX interpreter is not installed")
			}
			pythonPath = path
		}
		if modelPath == "" {
			path, ok := toolchain.ManagedAnonymizeModelPath(dataDir)
			if !ok {
				t.Skip("the pinned face detection model is not installed")
			}
			modelPath = path
		}
	}

	metadata, ok := inspect.ProbeVideoMetadata(context.Background(), fixture)
	if !ok {
		t.Fatalf("could not probe the fixture")
	}

	outputPath := filepath.Join(t.TempDir(), "fixture_anon.mp4")
	outcome, err := AnonymizeVideo(context.Background(), nil, pythonPath, modelPath, "", VideoRequest{
		InputPath:       fixture,
		OutputPath:      outputPath,
		DurationSeconds: metadata.DurationSeconds,
		Width:           metadata.Width,
		Height:          metadata.Height,
		FrameRate:       metadata.FrameRate,
		HasAudio:        metadata.AudioCodec != "",
	}, VideoOptions{FrameStep: 3, Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6, Expand: 0.15}, nil)
	if err != nil {
		t.Fatalf("AnonymizeVideo: %v", err)
	}
	if outcome.Frames == 0 || outcome.SampledFrames == 0 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if info, err := os.Stat(outputPath); err != nil || info.Size() == 0 {
		t.Fatalf("output was not written: %v", err)
	}
}
