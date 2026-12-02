package anonymize

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/toolchain"
)

// TestModelDetectsFixtureFaces is the opt-in integration check. Point
// FILEFORGE_FACE_FIXTURE at a photo you own; no fixture ships with the
// repository because committing photos of people is not acceptable.
func TestModelDetectsFixtureFaces(t *testing.T) {
	fixture := os.Getenv("FILEFORGE_FACE_FIXTURE")
	if fixture == "" {
		t.Skip("set FILEFORGE_FACE_FIXTURE to a photo with faces to run the real model")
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

	outputPath := filepath.Join(t.TempDir(), "fixture_anon.png")
	outcomes, err := AnonymizeImages(context.Background(), nil, pythonPath, modelPath, "", []ImageItem{
		{InputPath: fixture, OutputPath: outputPath},
	}, ImageOptions{Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6, Expand: 0.15, Format: "png"}, nil)
	if err != nil {
		t.Fatalf("AnonymizeImages: %v", err)
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %d, want 1", len(outcomes))
	}
	if outcomes[0].Faces == 0 {
		t.Fatal("the real model detected no face in the fixture")
	}
	if info, err := os.Stat(outputPath); err != nil || info.Size() == 0 {
		t.Fatalf("output was not written: %v", err)
	}
}
