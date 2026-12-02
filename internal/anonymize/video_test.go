package anonymize

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"fileforge-desktop/internal/inspect"
)

// frameStubRunner consumes the raw rgb24 stream exactly like the bridge and
// emits one detections event per sampled frame, so the test exercises the ffmpeg
// rawvideo pipe without the real model.
type frameStubRunner struct {
	blockUntilCancel bool
	framesRead       int
}

func (s *frameStubRunner) RunPython(ctx context.Context, _ string, _ string, args []string, _ []string, stdin io.Reader, onLine func(string)) error {
	if s.blockUntilCancel {
		<-ctx.Done()
		return ctx.Err()
	}

	width, height, step, sourceWidth, sourceHeight := frameArgs(args)
	if step < 1 {
		step = 1
	}
	frameSize := width * height * 3
	buffer := make([]byte, frameSize)
	index := 0
	for {
		if _, err := io.ReadFull(stdin, buffer); err != nil {
			break
		}
		// ffmpeg delivers every frame; the bridge alone decides which frames to
		// run inference on, and reports the true source frame index. Decimating
		// in both places multiplied the step and shifted the indices.
		if index%step == 0 {
			payload, _ := json.Marshal(map[string]any{
				"event":        "detections",
				"index":        index,
				"sourceWidth":  sourceWidth,
				"sourceHeight": sourceHeight,
				"scaleX":       float64(sourceWidth) / float64(width),
				"scaleY":       float64(sourceHeight) / float64(height),
				"candidates": [][]float64{
					{32, 1, 1, 0.9, 0.9, 0, 0, 0.6931471805599453, 0.6931471805599453},
				},
			})
			onLine(string(payload))
		}
		index++
	}
	s.framesRead = index

	return nil
}

func frameArgs(args []string) (width, height, step, sourceWidth, sourceHeight int) {
	value := func(key string) int {
		for index := 0; index+1 < len(args); index++ {
			if args[index] == key {
				parsed, _ := strconv.Atoi(args[index+1])
				return parsed
			}
		}
		return 0
	}

	return value("--width"), value("--height"), value("--frame-step"), value("--source-width"), value("--source-height")
}

func TestAnonymizeVideoPipelinePreservesDurationAndAudio(t *testing.T) {
	if testing.Short() {
		t.Skip("video pipeline runs ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	generateTestClip(t, inputPath, 5, 10, 160, 120)

	before := sha256File(t, inputPath)
	runtime := testRuntime(t, dir)
	outputPath := filepath.Join(dir, "clip_anon.mp4")

	runner := &frameStubRunner{}
	outcome, err := AnonymizeVideo(
		context.Background(),
		runner,
		runtime.python,
		runtime.model,
		"",
		VideoRequest{
			InputPath:       inputPath,
			OutputPath:      outputPath,
			DurationSeconds: 5,
			Width:           160,
			Height:          120,
			FrameRate:       10,
			HasAudio:        true,
		},
		VideoOptions{FrameStep: 3, Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6, Expand: 0.1},
		nil,
	)
	if err != nil {
		t.Fatalf("AnonymizeVideo: %v", err)
	}

	if outcome.Frames != 50 {
		t.Fatalf("frames = %d, want 50 (bridge read %d detection frames)", outcome.Frames, runner.framesRead)
	}
	if outcome.SampledFrames != 17 {
		t.Fatalf("sampled frames = %d, want 17", outcome.SampledFrames)
	}
	if outcome.Faces != 1 {
		t.Fatalf("faces = %d, want 1", outcome.Faces)
	}
	if after := sha256File(t, inputPath); after != before {
		t.Fatal("the input video changed")
	}

	metadata, ok := inspect.ProbeVideoMetadata(context.Background(), outputPath)
	if !ok {
		t.Fatal("could not probe the output")
	}
	if metadata.AudioCodec == "" {
		t.Fatal("the audio track was not preserved")
	}
	if metadata.DurationSeconds < 4.5 || metadata.DurationSeconds > 5.5 {
		t.Fatalf("output duration = %.2f s, want about 5", metadata.DurationSeconds)
	}
	if metadata.Width != 160 || metadata.Height != 120 {
		t.Fatalf("output dimensions = %dx%d, want 160x120", metadata.Width, metadata.Height)
	}
	if info, err := os.Stat(outputPath); err != nil || info.Size() == 0 {
		t.Fatalf("output was not written: %v", err)
	}
}

func TestAnonymizeVideoCancellationLeavesNoOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("video pipeline runs ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.mp4")
	generateTestClip(t, inputPath, 5, 10, 160, 120)
	runtime := testRuntime(t, dir)
	outputPath := filepath.Join(dir, "clip_anon.mp4")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := AnonymizeVideo(ctx, &frameStubRunner{blockUntilCancel: true}, runtime.python, runtime.model, "", VideoRequest{
		InputPath:       inputPath,
		OutputPath:      outputPath,
		DurationSeconds: 5,
		Width:           160,
		Height:          120,
		FrameRate:       10,
		HasAudio:        true,
	}, VideoOptions{FrameStep: 3, Method: MethodBlur, Strength: 50, ScoreThreshold: 0.6}, nil)
	assertErrorCode(t, err, CodeCancelled)

	if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("cancellation left a partial output")
	}
}

func TestAnonymizeVideoCaps(t *testing.T) {
	dir := t.TempDir()
	runtime := testRuntime(t, dir)
	inputPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(inputPath, []byte("not a real video"), 0o644); err != nil {
		t.Fatalf("seed input: %v", err)
	}

	base := VideoRequest{
		InputPath:       inputPath,
		OutputPath:      filepath.Join(dir, "clip_anon.mp4"),
		DurationSeconds: 5,
		Width:           160,
		Height:          120,
		FrameRate:       10,
	}

	cases := map[string]struct {
		mutate func(*VideoRequest)
		code   string
	}{
		"too long": {
			mutate: func(req *VideoRequest) { req.DurationSeconds = MaxVideoDurationSeconds + 1 },
			code:   CodeLimitExceeded,
		},
		"too fast": {
			mutate: func(req *VideoRequest) { req.FrameRate = MaxVideoFrameRate + 1 },
			code:   CodeLimitExceeded,
		},
		"too large": {
			mutate: func(req *VideoRequest) { req.Width = 3840; req.Height = 2160 },
			code:   CodeLimitExceeded,
		},
	}

	for name, test := range cases {
		test := test
		t.Run(name, func(t *testing.T) {
			req := base
			test.mutate(&req)

			_, err := AnonymizeVideo(context.Background(), &frameStubRunner{}, runtime.python, runtime.model, "", req, VideoOptions{FrameStep: 3}, nil)
			assertErrorCode(t, err, test.code)
		})
	}
}

func TestValidateVideoCapsAcceptsPortrait(t *testing.T) {
	base := VideoRequest{InputPath: "clip.mp4", DurationSeconds: 5, FrameRate: 30}

	for _, dims := range [][2]int{{1920, 1080}, {1080, 1920}, {720, 1280}, {1280, 720}} {
		req := base
		req.Width, req.Height = dims[0], dims[1]
		if err := ValidateVideoCaps(req); err != nil {
			t.Fatalf("%d×%d rejected: %v", dims[0], dims[1], err)
		}
	}

	req := base
	req.Width, req.Height = 1080, 2160
	if err := ValidateVideoCaps(req); err == nil {
		t.Fatal("1080×2160 must be rejected: it exceeds the 1920 long side")
	}
}

func TestDetectionFilterDoesNotDecimateTwice(t *testing.T) {
	filter := detectionFilter(640, 360)

	if strings.Contains(filter, "select=") {
		t.Fatalf("detection filter must not decimate in ffmpeg, got %q", filter)
	}
	if !strings.Contains(filter, "scale=640:360") {
		t.Fatalf("detection filter must scale to the detection size, got %q", filter)
	}
}

func TestInterpolateDetections(t *testing.T) {
	samples := map[int][]Detection{
		0: {{X: 0, Y: 0, W: 10, H: 10, Score: 0.9}},
		6: {{X: 5, Y: 0, W: 10, H: 10, Score: 0.9}},
	}
	indexes := []int{0, 6}

	middle := interpolateDetections(samples, indexes, 3)
	if len(middle) != 1 {
		t.Fatalf("interpolated %d boxes, want 1", len(middle))
	}
	if middle[0].X != 2.5 {
		t.Fatalf("interpolated X = %v, want 2.5", middle[0].X)
	}

	exact := interpolateDetections(samples, indexes, 6)
	if exact[0].X != 5 {
		t.Fatalf("exact sample X = %v, want 5", exact[0].X)
	}

	after := interpolateDetections(samples, indexes, 9)
	if after[0].X != 5 {
		t.Fatalf("after the last sample X = %v, want 5", after[0].X)
	}

	// Disjoint boxes are different faces; the previous box is held instead of
	// being stretched across the screen.
	disjoint := map[int][]Detection{
		0: {{X: 0, Y: 0, W: 10, H: 10, Score: 0.9}},
		6: {{X: 60, Y: 0, W: 10, H: 10, Score: 0.9}},
	}
	held := interpolateDetections(disjoint, indexes, 3)
	if held[0].X != 0 {
		t.Fatalf("disjoint boxes should hold the previous position, got %v", held[0].X)
	}
}

func generateTestClip(t *testing.T, path string, seconds, fps, width, height int) {
	t.Helper()

	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc=size=%dx%d:rate=%d:duration=%d", width, height, fps, seconds),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=440:duration=%d", seconds),
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest",
		path,
	}
	output, err := exec.Command("ffmpeg", args...).CombinedOutput()
	if err != nil {
		t.Skipf("ffmpeg cannot generate the test clip: %v (%s)", err, bytes.TrimSpace(output))
	}
}

func sha256File(t *testing.T, path string) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:])
}
