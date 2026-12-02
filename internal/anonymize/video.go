package anonymize

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	videoTempDirPattern = "fileforge-anonymize-video-*"

	// Caps for this slice. They are enforced at plan time with an actionable
	// error, not discovered after an hour of encoding.
	MaxVideoDurationSeconds = 10 * 60
	MaxVideoFrameRate       = 60
	MaxVideoWidth           = 1920
	MaxVideoHeight          = 1080
	MaxVideoPixels          = 1920 * 1080

	videoEncoderPreset = "medium"
	videoEncoderCRF    = "20"

	ffmpegStderrTailLines = 80
	ffmpegStderrTailBytes = 16 * 1024
)

// VideoOptions describes one video anonymisation pass.
type VideoOptions struct {
	FrameStep      int
	Method         string
	Strength       int
	ScoreThreshold float64
	Expand         float64
}

// VideoRequest is the resolved source description. Width and Height are the
// display dimensions (after EXIF/rotation), which is what ffmpeg autorotate
// produces for the raw passes.
type VideoRequest struct {
	InputPath       string
	OutputPath      string
	DurationSeconds float64
	Width           int
	Height          int
	FrameRate       float64
	HasAudio        bool
}

// VideoOutcome reports one published video and what the detector found.
type VideoOutcome struct {
	OutputPath      string
	Frames          int
	SampledFrames   int
	Faces           int
	DurationSeconds float64
}

// NormalizeVideoOptions validates one video pass.
func NormalizeVideoOptions(opts VideoOptions) (VideoOptions, *Error) {
	normalized := opts

	method, err := NormalizeMethod(opts.Method)
	if err != nil {
		return VideoOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.method must be blur or mosaic",
			Details: map[string]any{"method": opts.Method},
		}
	}
	normalized.Method = method

	if opts.FrameStep == 0 {
		normalized.FrameStep = 3
	}
	if normalized.FrameStep < 1 || normalized.FrameStep > 10 {
		return VideoOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.frameStep must be between 1 and 10",
			Details: map[string]any{"frameStep": opts.FrameStep},
		}
	}

	if opts.Strength == 0 {
		normalized.Strength = 50
	}
	if normalized.Strength < 1 || normalized.Strength > 100 {
		return VideoOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.strength must be between 1 and 100",
			Details: map[string]any{"strength": opts.Strength},
		}
	}

	if opts.ScoreThreshold == 0 {
		normalized.ScoreThreshold = 0.6
	}
	if normalized.ScoreThreshold < 0.1 || normalized.ScoreThreshold > 0.99 {
		return VideoOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.scoreThreshold must be between 0.1 and 0.99",
			Details: map[string]any{"scoreThreshold": opts.ScoreThreshold},
		}
	}

	if normalized.Expand < 0 || normalized.Expand > 0.5 {
		return VideoOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.expand must be between 0 and 0.5",
			Details: map[string]any{"expand": opts.Expand},
		}
	}

	return normalized, nil
}

// ValidateVideoCaps rejects a source this slice cannot handle. It returns a
// typed plan error naming the limit so the UI can explain it.
func ValidateVideoCaps(req VideoRequest) *Error {
	if req.DurationSeconds <= 0 {
		return &Error{
			Code:    CodeInvalidInput,
			Message: "the video duration could not be read",
			Details: map[string]any{"inputPath": req.InputPath},
		}
	}
	if req.FrameRate <= 0 {
		return &Error{
			Code:    CodeInvalidInput,
			Message: "the video frame rate could not be read",
			Details: map[string]any{"inputPath": req.InputPath},
		}
	}
	if req.DurationSeconds > MaxVideoDurationSeconds {
		return &Error{
			Code: CodeLimitExceeded,
			Message: fmt.Sprintf(
				"The video is %.1f s long. This version supports up to %d minutes.",
				req.DurationSeconds, MaxVideoDurationSeconds/60,
			),
			Details: map[string]any{"durationSeconds": req.DurationSeconds, "maxDurationSeconds": MaxVideoDurationSeconds},
		}
	}
	if req.FrameRate > MaxVideoFrameRate {
		return &Error{
			Code: CodeLimitExceeded,
			Message: fmt.Sprintf(
				"The video runs at %.1f fps. This version supports up to %d fps.",
				req.FrameRate, MaxVideoFrameRate,
			),
			Details: map[string]any{"frameRate": req.FrameRate, "maxFrameRate": MaxVideoFrameRate},
		}
	}
	if req.Width <= 0 || req.Height <= 0 {
		return &Error{
			Code:    CodeInvalidInput,
			Message: "the video dimensions could not be read",
			Details: map[string]any{"inputPath": req.InputPath},
		}
	}
	// Orientation-agnostic: a portrait phone video is 1080×1920, which is the
	// same budget as landscape 1920×1080. Compare the long and short sides, not
	// width and height, and keep the pixel cap.
	longSide, shortSide := req.Width, req.Height
	if shortSide > longSide {
		longSide, shortSide = shortSide, longSide
	}
	if longSide > MaxVideoWidth || shortSide > MaxVideoHeight || req.Width*req.Height > MaxVideoPixels {
		return &Error{
			Code: CodeLimitExceeded,
			Message: fmt.Sprintf(
				"The video is %d×%d. This version supports up to 1920×1080, or 1080×1920 for portrait video.",
				req.Width, req.Height,
			),
			Details: map[string]any{"width": req.Width, "height": req.Height},
		}
	}

	return nil
}

// AnonymizeVideo runs the two passes: a downscaled detection pass that samples
// every FrameStep frames, then a full-resolution pass that interpolates boxes,
// blurs each frame and pipes it to an H.264 encoder that copies the audio
// stream unchanged.
func AnonymizeVideo(
	ctx context.Context,
	runner PythonRunner,
	pythonPath, modelPath, workingDir string,
	req VideoRequest,
	opts VideoOptions,
	onProgress func(percent int, message string),
) (*VideoOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, newCancelled(ctx.Err())
	}
	if runner == nil {
		runner = &ExecPythonRunner{}
	}

	normalized, optionErr := NormalizeVideoOptions(opts)
	if optionErr != nil {
		return nil, optionErr
	}
	if capErr := ValidateVideoCaps(req); capErr != nil {
		return nil, capErr
	}

	resolvedPython, pythonErr := validatePythonPath(pythonPath)
	if pythonErr != nil {
		return nil, pythonErr
	}
	resolvedModel, modelErr := validateModelPath(modelPath)
	if modelErr != nil {
		return nil, modelErr
	}

	if inputErr := validateVideoInput(req.InputPath); inputErr != nil {
		return nil, inputErr
	}
	if strings.TrimSpace(req.OutputPath) == "" {
		return nil, &Error{Code: CodeOutputInvalid, Message: "outputPath is required"}
	}
	if !strings.EqualFold(filepath.Ext(req.OutputPath), ".mp4") {
		return nil, &Error{Code: CodeOutputInvalid, Message: "outputPath must use the .mp4 extension"}
	}
	if _, err := os.Stat(req.OutputPath); err == nil {
		return nil, &Error{
			Code:    CodeOutputExists,
			Message: fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(req.OutputPath)),
		}
	}

	workspace, err := os.MkdirTemp(strings.TrimSpace(workingDir), videoTempDirPattern)
	if err != nil {
		return nil, &Error{Code: CodeProcessFailed, Message: "could not create the video workspace", Cause: err}
	}
	defer func() {
		_ = os.RemoveAll(workspace)
	}()

	bridgePath := filepath.Join(workspace, bridgeFileName)
	if writeErr := os.WriteFile(bridgePath, bridgeSource, 0o644); writeErr != nil {
		return nil, &Error{Code: CodeProcessFailed, Message: "could not write the anonymization bridge", Cause: writeErr}
	}

	detectWidth, detectHeight := detectionDimensions(req.Width, req.Height)

	report := func(percent int, message string) {
		if onProgress == nil {
			return
		}
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
		onProgress(percent, message)
	}
	report(0, "detecting faces")

	samples, sampledFrames, maxFaces, err := detectVideoFrames(
		ctx, runner, workspace, resolvedPython, resolvedModel, bridgePath, req, normalized, detectWidth, detectHeight,
		func(sample int, totalSamples int) {
			percent := 0
			if totalSamples > 0 {
				percent = int(float64(sample) / float64(totalSamples) * 10)
			}
			report(percent, fmt.Sprintf("detected %d/%d sampled frames", sample, totalSamples))
		},
	)
	if err != nil {
		return nil, err
	}
	report(10, "encoding video")

	tempOutput, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return nil, &Error{Code: CodeOutputInvalid, Message: "could not reserve the output file", Cause: tempErr}
	}
	defer ffmpegex.RemoveTempOutput(tempOutput)

	frames, encodeErr := encodeAnonymizedVideo(ctx, req, normalized, samples, tempOutput, func(frame, total int) {
		percent := 10
		if total > 0 {
			percent = 10 + int(float64(frame)/float64(total)*90)
		}
		report(percent, fmt.Sprintf("encoded %d/%d frames", frame, total))
	})
	if encodeErr != nil {
		ffmpegex.RemoveTempOutput(tempOutput)
		return nil, encodeErr
	}

	if verifyErr := verifyVideoOutput(ctx, req, tempOutput); verifyErr != nil {
		ffmpegex.RemoveTempOutput(tempOutput)
		return nil, verifyErr
	}

	if publishErr := ffmpegex.PublishOutput(tempOutput, req.OutputPath); publishErr != nil {
		return nil, &Error{
			Code:    CodePublishFailed,
			Message: fmt.Sprintf("Could not save %s.", filepath.Base(req.OutputPath)),
			Cause:   publishErr,
		}
	}

	report(100, "done")

	return &VideoOutcome{
		OutputPath:      req.OutputPath,
		Frames:          frames,
		SampledFrames:   sampledFrames,
		Faces:           maxFaces,
		DurationSeconds: req.DurationSeconds,
	}, nil
}

// detectionFilter only scales. Decimation belongs to the bridge alone: it must
// receive every frame so it can report true source frame indices. When ffmpeg
// also selected every Nth frame, the bridge skipped again (effective N²) and
// every emitted index was off by a factor of N, so boxes landed on the wrong
// moments of the video.
func detectionFilter(width, height int) string {
	return fmt.Sprintf("scale=%d:%d", width, height)
}

// detectVideoFrames decodes the sampled, downscaled frames and streams them to
// the Python bridge, which emits one detection event per sample.
func detectVideoFrames(
	ctx context.Context,
	runner PythonRunner,
	workspace, pythonPath, modelPath, bridgePath string,
	req VideoRequest,
	opts VideoOptions,
	detectWidth, detectHeight int,
	onSample func(sample, total int),
) (map[int][]Detection, int, int, error) {
	decoder := exec.CommandContext(
		ctx,
		"ffmpeg",
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-i", req.InputPath,
		"-vf", detectionFilter(detectWidth, detectHeight),
		"-fps_mode", "passthrough",
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-",
	)
	reader, writer := io.Pipe()
	decoder.Stdout = writer
	stderrTail := &tailBuffer{maxBytes: ffmpegStderrTailBytes}
	decoder.Stderr = stderrTail

	if startErr := decoder.Start(); startErr != nil {
		_ = reader.Close()
		_ = writer.Close()

		return nil, 0, 0, &Error{
			Code:    CodeRuntimeUnavailable,
			Message: "ffmpeg could not start for face detection",
			Cause:   startErr,
		}
	}

	var decoderErr error
	decoderDone := make(chan struct{})
	go func() {
		defer close(decoderDone)
		decoderErr = decoder.Wait()
		_ = writer.CloseWithError(decoderErr)
	}()

	samples := make(map[int][]Detection)
	sampledFrames := 0
	maxFaces := 0
	expectedSamples := estimatedSamples(req, opts.FrameStep)

	onLine := func(rawLine string) {
		event, ok := parseBridgeEvent(rawLine)
		if !ok {
			return
		}
		switch event.Event {
		case "detections":
			frameIndex := event.Index
			if frameIndex < 0 {
				return
			}
			candidates := parseCandidates(event.Candidates)
			detections := Decode(candidates, DecodeOptions{
				ScoreThreshold: opts.ScoreThreshold,
				ScaleX:         event.ScaleX,
				ScaleY:         event.ScaleY,
			})
			samples[frameIndex] = detections
			sampledFrames++
			if len(detections) > maxFaces {
				maxFaces = len(detections)
			}
			if onSample != nil {
				onSample(sampledFrames, expectedSamples)
			}
		}
	}

	args := []string{
		bridgePath,
		"--model", modelPath,
		"--mode", "frames",
		"--width", strconv.Itoa(detectWidth),
		"--height", strconv.Itoa(detectHeight),
		"--frame-step", strconv.Itoa(opts.FrameStep),
		"--score-floor", fmt.Sprintf("%.4f", scoreFloor(opts.ScoreThreshold)),
		"--threads", strconv.Itoa(threadCount()),
	}
	runErr := runner.RunPython(ctx, workspace, pythonPath, args, childEnv(pythonPath), reader, onLine)
	_ = reader.Close()
	<-decoderDone

	if cancelledBy, cancelled := cancellationCause(ctx, runErr); cancelled {
		return nil, 0, 0, newCancelled(cancelledBy)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, 0, 0, newCancelled(ctxErr)
	}
	if runErr != nil || decoderErr != nil {
		cause := runErr
		if cause == nil {
			cause = decoderErr
		}
		details := map[string]any{"inputPath": req.InputPath}
		if tail := tailText(stderrTail); tail != "" {
			details["stderr"] = tail
		}

		return nil, 0, 0, &Error{
			Code:    CodeProcessFailed,
			Message: "The face detection pass failed.",
			Details: details,
			Cause:   cause,
		}
	}
	if sampledFrames == 0 {
		return nil, 0, 0, &Error{
			Code:    CodeProcessFailed,
			Message: "The face detection pass produced no samples.",
			Details: map[string]any{"inputPath": req.InputPath},
		}
	}

	return samples, sampledFrames, maxFaces, nil
}

// encodeAnonymizedVideo decodes every frame at full resolution, applies the
// interpolated boxes and writes the frame to the encoder. The decoder and the
// encoder are two ffmpeg processes connected through Go, so the blur is
// computed per frame without an intermediate file.
func encodeAnonymizedVideo(
	ctx context.Context,
	req VideoRequest,
	opts VideoOptions,
	samples map[int][]Detection,
	tempOutput string,
	onFrame func(frame, total int),
) (int, error) {
	frameSize := req.Width * req.Height * 3
	total := estimatedFrames(req)

	decoder := exec.CommandContext(
		ctx,
		"ffmpeg",
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-i", req.InputPath,
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-",
	)
	decodeOut, pipeErr := decoder.StdoutPipe()
	if pipeErr != nil {
		return 0, &Error{Code: CodeProcessFailed, Message: "could not open the ffmpeg decoder pipe", Cause: pipeErr}
	}
	decodeTail := &tailBuffer{maxBytes: ffmpegStderrTailBytes}
	decoder.Stderr = decodeTail
	if startErr := decoder.Start(); startErr != nil {
		return 0, &Error{Code: CodeRuntimeUnavailable, Message: "ffmpeg could not start for decoding", Cause: startErr}
	}

	encoderArgs := []string{
		"-hide_banner", "-loglevel", "error", "-nostats", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-s", fmt.Sprintf("%dx%d", req.Width, req.Height),
		"-r", formatFrameRate(req.FrameRate),
		"-i", "pipe:0",
		"-i", req.InputPath,
		"-map", "0:v:0", "-map", "1:a:0?",
		"-c:v", "libx264", "-preset", videoEncoderPreset, "-crf", videoEncoderCRF,
		"-pix_fmt", "yuv420p",
		"-c:a", "copy",
		"-movflags", "+faststart",
		tempOutput,
	}
	encoder := exec.CommandContext(ctx, "ffmpeg", encoderArgs...)
	encodeIn, encodeErr := encoder.StdinPipe()
	if encodeErr != nil {
		_ = decoder.Process.Kill()
		return 0, &Error{Code: CodeProcessFailed, Message: "could not open the ffmpeg encoder pipe", Cause: encodeErr}
	}
	encodeTail := &tailBuffer{maxBytes: ffmpegStderrTailBytes}
	encoder.Stderr = encodeTail
	if startErr := encoder.Start(); startErr != nil {
		_ = decoder.Process.Kill()
		return 0, &Error{Code: CodeRuntimeUnavailable, Message: "ffmpeg could not start for encoding", Cause: startErr}
	}

	sampleIndexes := make([]int, 0, len(samples))
	for index := range samples {
		sampleIndexes = append(sampleIndexes, index)
	}
	sort.Ints(sampleIndexes)

	frameBuffer := make([]byte, frameSize)
	frames := 0
	var ioErr error
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			ioErr = ctxErr
			break
		}
		if _, readErr := io.ReadFull(decodeOut, frameBuffer); readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			ioErr = readErr
			break
		}

		for _, detection := range interpolateDetections(samples, sampleIndexes, frames) {
			rect := RectFor(detection, opts.Expand, req.Width, req.Height)
			if rect.Empty() {
				continue
			}
			minDim := detection.W
			if detection.H < minDim {
				minDim = detection.H
			}
			ApplyToRGB(frameBuffer, req.Width, req.Height, rect, minDim, opts.Method, opts.Strength)
		}

		if _, writeErr := encodeIn.Write(frameBuffer); writeErr != nil {
			ioErr = writeErr
			break
		}
		frames++
		if onFrame != nil {
			onFrame(frames, total)
		}
	}

	_ = encodeIn.Close()
	_ = decodeOut.Close()
	decodeWaitErr := decoder.Wait()
	encodeWaitErr := encoder.Wait()

	if cancelledBy, cancelled := cancellationCause(ctx, ioErr); cancelled {
		return frames, newCancelled(cancelledBy)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return frames, newCancelled(ctxErr)
	}
	if ioErr != nil || decodeWaitErr != nil || encodeWaitErr != nil {
		cause := ioErr
		if cause == nil {
			cause = decodeWaitErr
		}
		if cause == nil {
			cause = encodeWaitErr
		}
		details := map[string]any{"inputPath": req.InputPath}
		if tail := tailText(decodeTail); tail != "" {
			details["decodeStderr"] = tail
		}
		if tail := tailText(encodeTail); tail != "" {
			details["encodeStderr"] = tail
		}

		return frames, &Error{
			Code:    CodeProcessFailed,
			Message: "The video encode failed.",
			Details: details,
			Cause:   cause,
		}
	}
	if frames == 0 {
		return 0, &Error{Code: CodeProcessFailed, Message: "The video decode produced no frames."}
	}

	return frames, nil
}

// verifyVideoOutput checks the duration and confirms the audio stream survived
// the re-encode. A failed probe is not a failure by itself.
func verifyVideoOutput(ctx context.Context, req VideoRequest, outputPath string) *Error {
	metadata, ok := inspect.ProbeVideoMetadata(ctx, outputPath)
	if !ok {
		return nil
	}

	tolerance := math.Max(0.5, req.DurationSeconds*0.02)
	if metadata.DurationSeconds > 0 && math.Abs(metadata.DurationSeconds-req.DurationSeconds) > tolerance {
		return &Error{
			Code: CodeVerifyFailed,
			Message: fmt.Sprintf(
				"The output duration (%.2f s) does not match the source (%.2f s).",
				metadata.DurationSeconds, req.DurationSeconds,
			),
			Details: map[string]any{"outputDuration": metadata.DurationSeconds, "sourceDuration": req.DurationSeconds},
		}
	}
	if req.HasAudio && metadata.AudioCodec == "" {
		return &Error{
			Code:    CodeVerifyFailed,
			Message: "The source audio track is missing from the output.",
			Details: map[string]any{"outputPath": outputPath},
		}
	}

	return nil
}

// interpolateDetections returns the boxes for one frame. Samples are matched by
// IoU and boxes move linearly between them; an unmatched box holds its previous
// position instead of jumping.
func interpolateDetections(samples map[int][]Detection, indexes []int, frame int) []Detection {
	if len(indexes) == 0 {
		return nil
	}
	if exact, ok := samples[frame]; ok {
		return exact
	}

	position := sort.SearchInts(indexes, frame)
	if position < len(indexes) && indexes[position] == frame {
		return samples[indexes[position]]
	}
	if position == 0 {
		return samples[indexes[0]]
	}

	previousIndex := indexes[position-1]
	previous := samples[previousIndex]
	if position >= len(indexes) {
		return previous
	}

	nextIndex := indexes[position]
	next := samples[nextIndex]
	span := nextIndex - previousIndex
	if span <= 0 {
		return previous
	}
	ratio := float64(frame-previousIndex) / float64(span)

	matched := make([]bool, len(next))
	result := make([]Detection, 0, len(previous))
	for _, box := range previous {
		bestIndex := -1
		bestIoU := 0.1
		for candidateIndex, candidate := range next {
			if matched[candidateIndex] {
				continue
			}
			overlap := intersectionOverUnion(box, candidate)
			if overlap > bestIoU {
				bestIoU = overlap
				bestIndex = candidateIndex
			}
		}
		if bestIndex < 0 {
			result = append(result, box)
			continue
		}

		matched[bestIndex] = true
		target := next[bestIndex]
		result = append(result, Detection{
			X:     box.X + (target.X-box.X)*ratio,
			Y:     box.Y + (target.Y-box.Y)*ratio,
			W:     box.W + (target.W-box.W)*ratio,
			H:     box.H + (target.H-box.H)*ratio,
			Score: box.Score,
		})
	}

	return result
}

// detectionDimensions fits the source into the detection budget, keeps the
// aspect ratio, and forces even dimensions so the rawvideo frame size is exact.
func detectionDimensions(width, height int) (int, int) {
	if width <= 0 || height <= 0 {
		return 2, 2
	}
	scale := 1.0
	if width > videoDetectMaxSide || height > videoDetectMaxSide {
		scale = float64(videoDetectMaxSide) / float64(max(width, height))
	}

	detectWidth := evenDimension(int(math.Round(float64(width) * scale)))
	detectHeight := evenDimension(int(math.Round(float64(height) * scale)))

	return detectWidth, detectHeight
}

func evenDimension(value int) int {
	if value < 2 {
		return 2
	}
	if value%2 != 0 {
		return value - 1
	}

	return value
}

func estimatedFrames(req VideoRequest) int {
	if req.FrameRate <= 0 || req.DurationSeconds <= 0 {
		return 1
	}
	frames := int(math.Round(req.DurationSeconds * req.FrameRate))
	if frames < 1 {
		return 1
	}

	return frames
}

func estimatedSamples(req VideoRequest, frameStep int) int {
	frames := estimatedFrames(req)
	if frameStep < 1 {
		frameStep = 1
	}
	samples := frames / frameStep
	if samples < 1 {
		samples = 1
	}

	return samples
}

func formatFrameRate(rate float64) string {
	return strconv.FormatFloat(rate, 'f', 3, 64)
}

func validateVideoInput(inputPath string) *Error {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return &Error{Code: CodeInvalidInput, Message: "inputPath is required"}
	}

	info, err := os.Stat(trimmed)
	if err != nil {
		message := fmt.Sprintf("%s cannot be read.", filepath.Base(trimmed))
		if errors.Is(err, os.ErrNotExist) {
			message = fmt.Sprintf("%s was not found.", filepath.Base(trimmed))
		}

		return &Error{Code: CodeInputNotFound, Message: message, Details: map[string]any{"inputPath": trimmed}, Cause: err}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return &Error{Code: CodeInputUnsupported, Message: fmt.Sprintf("%s is not a regular video file.", filepath.Base(trimmed)), Details: map[string]any{"inputPath": trimmed}}
	}

	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(trimmed), ".")) {
	case "mp4", "mov", "mkv":
	default:
		return &Error{
			Code:    CodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a supported video. Use mp4, mov or mkv.", filepath.Base(trimmed)),
			Details: map[string]any{"inputPath": trimmed},
		}
	}

	return nil
}

// tailBuffer keeps the last maxBytes written, for a bounded stderr tail.
type tailBuffer struct {
	mu       sync.Mutex
	buffer   bytes.Buffer
	maxBytes int
}

func (t *tailBuffer) Write(payload []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.buffer.Write(payload)
	if t.maxBytes > 0 && t.buffer.Len() > t.maxBytes {
		overflow := t.buffer.Len() - t.maxBytes
		trimmed := t.buffer.Bytes()[overflow:]
		kept := make([]byte, len(trimmed))
		copy(kept, trimmed)
		t.buffer.Reset()
		t.buffer.Write(kept)
	}

	return len(payload), nil
}

func tailText(buffer *tailBuffer) string {
	if buffer == nil {
		return ""
	}
	buffer.mu.Lock()
	defer buffer.mu.Unlock()

	return strings.TrimSpace(buffer.buffer.String())
}
