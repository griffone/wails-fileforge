package anonymize

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// stubPythonRunner emits canned bridge lines for a batch without running
// Python. It reads the input list exactly like the real bridge so the test also
// proves the list handoff.
type stubPythonRunner struct {
	lines func(inputPaths []string) []string
}

func (s *stubPythonRunner) RunPython(_ context.Context, _, _ string, args []string, _ []string, _ io.Reader, onLine func(string)) error {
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

func TestAnonymizeImagesNoFacesCopiesInput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, inputPath, 12, 10)
	outputPath := filepath.Join(dir, "photo_anon.png")
	inputBytes, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}

	runtime := testRuntime(t, dir)
	runner := &stubPythonRunner{lines: func(paths []string) []string {
		if len(paths) != 1 {
			t.Fatalf("bridge received %d paths", len(paths))
		}

		return []string{detectionsLine(0, 12, 10, 1, nil), `{"event":"progress","index":0,"total":1}`}
	}}

	outcomes, err := AnonymizeImages(context.Background(), runner, runtime.python, runtime.model, "", []ImageItem{
		{InputPath: inputPath, OutputPath: outputPath},
	}, ImageOptions{Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6}, nil)
	if err != nil {
		t.Fatalf("AnonymizeImages: %v", err)
	}
	if len(outcomes) != 1 || outcomes[0].Faces != 0 {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	if outcomes[0].Width != 12 || outcomes[0].Height != 10 {
		t.Fatalf("dimensions = %dx%d", outcomes[0].Width, outcomes[0].Height)
	}

	outputBytes, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !bytes.Equal(inputBytes, outputBytes) {
		t.Fatal("no-face output is not identical to the input")
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatalf("stat output: %v", err)
	}
	if info.Size() != int64(len(inputBytes)) {
		t.Fatalf("output size = %d, want %d", info.Size(), len(inputBytes))
	}
}

func TestAnonymizeImagesStubbedDetectionTouchesOnlyBox(t *testing.T) {
	t.Parallel()

	for _, method := range []string{MethodBlur, MethodMosaic} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			inputPath := filepath.Join(dir, "photo.png")
			writeTestPNG(t, inputPath, 40, 40)
			outputPath := filepath.Join(dir, "photo_anon.png")

			runtime := testRuntime(t, dir)
			// stride 32, row 1, col 1, unit box -> (16,16)-(48,48), clipped to
			// 40x40 by RectFor.
			runner := &stubPythonRunner{lines: func([]string) []string {
				return []string{detectionsLine(0, 40, 40, 1, [][]float64{
					{32, 1, 1, 0.81, 0.81, 0, 0, 0, 0},
				})}
			}}

			outcomes, err := AnonymizeImages(context.Background(), runner, runtime.python, runtime.model, "", []ImageItem{
				{InputPath: inputPath, OutputPath: outputPath},
			}, ImageOptions{Method: method, Strength: 50, ScoreThreshold: 0.6, Expand: 0}, nil)
			if err != nil {
				t.Fatalf("AnonymizeImages: %v", err)
			}
			if outcomes[0].Faces != 1 {
				t.Fatalf("faces = %d, want 1", outcomes[0].Faces)
			}

			box := Rect{X: 16, Y: 16, Width: 24, Height: 24}
			assertPNGRegion(t, inputPath, outputPath, box)
		})
	}
}

func TestAnonymizeImagesExpandMarginIsApplied(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, inputPath, 40, 40)

	runtime := testRuntime(t, dir)
	runner := &stubPythonRunner{lines: func([]string) []string {
		return []string{detectionsLine(0, 40, 40, 1, [][]float64{
			{32, 1, 1, 0.9, 0.9, 0, 0, 0, 0},
		})}
	}}

	// With expand 0 the top-left corner stays untouched.
	plainOutput := filepath.Join(dir, "plain.png")
	if _, err := AnonymizeImages(context.Background(), runner, runtime.python, runtime.model, "", []ImageItem{
		{InputPath: inputPath, OutputPath: plainOutput},
	}, ImageOptions{Method: MethodBlur, Strength: 100, ScoreThreshold: 0.6, Expand: 0}, nil); err != nil {
		t.Fatalf("plain run: %v", err)
	}
	if pngPixel(t, plainOutput, 2, 2) != pngPixel(t, inputPath, 2, 2) {
		t.Fatal("expand 0 changed a pixel outside the face box")
	}

	// With expand 0.5 the padded box reaches the corner, so it changes.
	expandedOutput := filepath.Join(dir, "expanded.png")
	if _, err := AnonymizeImages(context.Background(), runner, runtime.python, runtime.model, "", []ImageItem{
		{InputPath: inputPath, OutputPath: expandedOutput},
	}, ImageOptions{Method: MethodBlur, Strength: 100, ScoreThreshold: 0.6, Expand: 0.5}, nil); err != nil {
		t.Fatalf("expanded run: %v", err)
	}
	if pngPixel(t, expandedOutput, 2, 2) == pngPixel(t, inputPath, 2, 2) {
		t.Fatal("expand 0.5 did not apply the margin")
	}
}

func TestAnonymizeImagesPartialFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	firstInput := filepath.Join(dir, "one.png")
	secondInput := filepath.Join(dir, "two.png")
	writeTestPNG(t, firstInput, 16, 16)
	writeTestPNG(t, secondInput, 16, 16)

	runtime := testRuntime(t, dir)
	runner := &stubPythonRunner{lines: func([]string) []string {
		return []string{
			detectionsLine(0, 16, 16, 1, nil),
			`{"event":"error","index":1,"message":"decode failed"}`,
		}
	}}

	outcomes, err := AnonymizeImages(context.Background(), runner, runtime.python, runtime.model, "", []ImageItem{
		{InputPath: firstInput, OutputPath: filepath.Join(dir, "one_anon.png")},
		{InputPath: secondInput, OutputPath: filepath.Join(dir, "two_anon.png")},
	}, ImageOptions{Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6}, nil)
	if err == nil {
		t.Fatal("expected a partial failure")
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %d, want 1", len(outcomes))
	}

	var anonymizeErr *Error
	if !errors.As(err, &anonymizeErr) {
		t.Fatalf("error is not typed: %v", err)
	}
	if anonymizeErr.Code != CodeBatchFailed || len(anonymizeErr.Failures) != 1 {
		t.Fatalf("error = %+v", anonymizeErr)
	}
	if anonymizeErr.Failures[0].Index != 1 {
		t.Fatalf("failure index = %d, want 1", anonymizeErr.Failures[0].Index)
	}
}

func TestAnonymizeImagesTypedErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, inputPath, 8, 8)
	outputPath := filepath.Join(dir, "photo_anon.png")

	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := AnonymizeImages(ctx, &stubPythonRunner{}, filepath.Join(dir, "python"), filepath.Join(dir, "model"), "", []ImageItem{
			{InputPath: inputPath, OutputPath: outputPath},
		}, ImageOptions{}, nil)
		assertErrorCode(t, err, CodeCancelled)
	})

	t.Run("model missing", func(t *testing.T) {
		runtime := testRuntime(t, dir)
		_, err := AnonymizeImages(context.Background(), &stubPythonRunner{}, runtime.python, filepath.Join(dir, "missing.onnx"), "", []ImageItem{
			{InputPath: inputPath, OutputPath: outputPath},
		}, ImageOptions{}, nil)
		assertErrorCode(t, err, CodeModelUnavailable)
	})

	t.Run("output exists", func(t *testing.T) {
		runtime := testRuntime(t, dir)
		if err := os.WriteFile(outputPath, []byte("keep me"), 0o644); err != nil {
			t.Fatalf("seed output: %v", err)
		}

		_, err := AnonymizeImages(context.Background(), &stubPythonRunner{}, runtime.python, runtime.model, "", []ImageItem{
			{InputPath: inputPath, OutputPath: outputPath},
		}, ImageOptions{}, nil)
		assertErrorCode(t, err, CodeOutputExists)
	})

	t.Run("unsupported input", func(t *testing.T) {
		runtime := testRuntime(t, dir)
		badInput := filepath.Join(dir, "notes.txt")
		if err := os.WriteFile(badInput, []byte("text"), 0o644); err != nil {
			t.Fatalf("seed input: %v", err)
		}

		_, err := AnonymizeImages(context.Background(), &stubPythonRunner{}, runtime.python, runtime.model, "", []ImageItem{
			{InputPath: badInput, OutputPath: filepath.Join(dir, "notes_anon.png")},
		}, ImageOptions{}, nil)
		assertErrorCode(t, err, CodeInputUnsupported)
	})
}

func TestNormalizeImageOptions(t *testing.T) {
	t.Parallel()

	normalized, err := NormalizeImageOptions(ImageOptions{})
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if normalized.Method != MethodBlur || normalized.Strength != 50 || normalized.ScoreThreshold != 0.6 {
		t.Fatalf("defaults = %+v", normalized)
	}

	invalid := []ImageOptions{
		{Method: "pixelate"},
		{Strength: 101},
		{ScoreThreshold: 1},
		{Expand: 0.6},
		{Format: "gif"},
	}
	for _, options := range invalid {
		if _, err := NormalizeImageOptions(options); err == nil {
			t.Fatalf("expected %+v to be rejected", options)
		}
	}
}

type testRuntimePaths struct {
	python string
	model  string
}

func testRuntime(t *testing.T, dir string) testRuntimePaths {
	t.Helper()

	python := filepath.Join(dir, "python")
	if err := os.WriteFile(python, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write python: %v", err)
	}

	model := filepath.Join(dir, "model.onnx")
	payload := bytes.Repeat([]byte{0x1}, int(minimumModelBytes))
	if err := os.WriteFile(model, payload, 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}

	return testRuntimePaths{python: python, model: model}
}

func detectionsLine(index, sourceWidth, sourceHeight int, scale float64, rows [][]float64) string {
	payload, err := json.Marshal(map[string]any{
		"event":        "detections",
		"index":        index,
		"sourceWidth":  sourceWidth,
		"sourceHeight": sourceHeight,
		"scaleX":       scale,
		"scaleY":       scale,
		"candidates":   rows,
	})
	if err != nil {
		panic(err)
	}

	return string(payload)
}

func writeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8((x*17 + y*31) % 256)
			offset := y*img.Stride + x*4
			img.Pix[offset] = value
			img.Pix[offset+1] = uint8((int(value) + 60) % 256)
			img.Pix[offset+2] = uint8((int(value) + 120) % 256)
			img.Pix[offset+3] = 255
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func TestDetectFacesReturnsSourceBoxes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, inputPath, 200, 200)

	runtime := testRuntime(t, dir)
	// stride 32, row 1, col 1, unit box: centre (48,48) in model space and a
	// 32x32 box, scaled by 2 to source pixels.
	runner := &stubPythonRunner{lines: func([]string) []string {
		return []string{detectionsLine(0, 200, 200, 2, [][]float64{
			{32, 1, 1, 0.81, 0.81, 0, 0, 0, 0},
		})}
	}}

	detection, detectErr := DetectFaces(context.Background(), runner, runtime.python, runtime.model, "", inputPath, 0.6)
	if detectErr != nil {
		t.Fatalf("DetectFaces: %v", detectErr)
	}
	if detection.Width != 200 || detection.Height != 200 {
		t.Fatalf("source dimensions = %dx%d, want 200x200", detection.Width, detection.Height)
	}
	if len(detection.Faces) != 1 {
		t.Fatalf("faces = %+v, want one", detection.Faces)
	}

	face := detection.Faces[0]
	if face.X != 32 || face.Y != 32 || face.W != 64 || face.H != 64 {
		t.Fatalf("face box = %+v, want 32,32 64x64", face)
	}
}

func TestDetectFacesRejectsNoResult(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, inputPath, 40, 40)

	runtime := testRuntime(t, dir)
	runner := &stubPythonRunner{lines: func([]string) []string { return nil }}

	_, detectErr := DetectFaces(context.Background(), runner, runtime.python, runtime.model, "", inputPath, 0.6)
	if detectErr == nil || detectErr.Code != CodeProcessFailed {
		t.Fatalf("error = %+v, want %s", detectErr, CodeProcessFailed)
	}
}

func readNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()

	decoded, err := png.Decode(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(bounds)
	draw.Draw(nrgba, bounds, decoded, bounds.Min, draw.Src)

	return nrgba
}

// assertPNGRegion proves the region changed and every other pixel is identical.
func assertPNGRegion(t *testing.T, inputPath, outputPath string, rect Rect) {
	t.Helper()

	source := readNRGBA(t, inputPath)
	target := readNRGBA(t, outputPath)
	if source.Bounds() != target.Bounds() {
		t.Fatalf("bounds changed: %v -> %v", source.Bounds(), target.Bounds())
	}

	changed := false
	for y := source.Bounds().Min.Y; y < source.Bounds().Max.Y; y++ {
		for x := source.Bounds().Min.X; x < source.Bounds().Max.X; x++ {
			inside := x >= rect.X && x < rect.X+rect.Width && y >= rect.Y && y < rect.Y+rect.Height
			if pixelAt(source, x, y) != pixelAt(target, x, y) {
				if !inside {
					t.Fatalf("pixel %d,%d outside %+v changed", x, y, rect)
				}
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("no pixel inside the box changed")
	}
}

func pngPixel(t *testing.T, path string, x, y int) [4]uint8 {
	t.Helper()

	return pixelAt(readNRGBA(t, path), x, y)
}

func assertErrorCode(t *testing.T, err error, code string) {
	t.Helper()

	var anonymizeErr *Error
	if !errors.As(err, &anonymizeErr) {
		t.Fatalf("error %v is not typed", err)
	}
	if anonymizeErr.Code != code {
		t.Fatalf("error code = %s, want %s (%v)", anonymizeErr.Code, code, err)
	}
}
