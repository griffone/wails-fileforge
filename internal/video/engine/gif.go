package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/fsx"
)

// GIF export is a re-encode by definition: GIF has no inter-frame codec, so a
// stream copy is impossible. The pipeline is the canonical single-graph palette
// chain: fps,scale,split -> palettegen -> paletteuse. The palette is built from
// the frames that actually ship (after fps and scale), which is why both steps
// share the scaled stream.

const (
	ErrorCodeVideoGIFValidation        = "VIDEO_GIF_VALIDATION_ERROR"
	ErrorCodeVideoGIFInputInvalid      = "VIDEO_GIF_INPUT_INVALID"
	ErrorCodeVideoGIFTimeRangeInvalid  = "VIDEO_GIF_TIME_RANGE_INVALID"
	ErrorCodeVideoGIFDurationLimit     = "VIDEO_GIF_DURATION_LIMIT"
	ErrorCodeVideoGIFFPSInvalid        = "VIDEO_GIF_FPS_INVALID"
	ErrorCodeVideoGIFWidthInvalid      = "VIDEO_GIF_WIDTH_INVALID"
	ErrorCodeVideoGIFDitherInvalid     = "VIDEO_GIF_DITHER_INVALID"
	ErrorCodeVideoGIFLoopInvalid       = "VIDEO_GIF_LOOP_INVALID"
	ErrorCodeVideoGIFOutputExists      = "VIDEO_GIF_OUTPUT_EXISTS"
	ErrorCodeVideoGIFOutputCollides    = "VIDEO_GIF_OUTPUT_COLLIDES_INPUT"
	ErrorCodeVideoGIFOutputDirNotFound = "VIDEO_GIF_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeVideoGIFOutputDirNotDir   = "VIDEO_GIF_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeVideoGIFOutputDirNotWrit  = "VIDEO_GIF_OUTPUT_DIR_NOT_WRITABLE"
	ErrorCodeVideoGIFInputOpenFailed   = "VIDEO_GIF_INPUT_OPEN_FAILED"
	ErrorCodeVideoGIFOutputWriteFailed = "VIDEO_GIF_OUTPUT_WRITE_FAILED"
	ErrorCodeVideoGIFExecutionFailed   = "VIDEO_GIF_EXECUTION_FAILED"
	ErrorCodeVideoGIFVerifyFailed      = "VIDEO_GIF_VERIFY_FAILED"
	GIFDitherSierra24A                 = "sierra2_4a"
	GIFDitherBayer                     = "bayer"
	GIFDitherNone                      = "none"
	GIFMaxDurationSeconds              = 120.0
	GIFLongClipWarningSeconds          = 30.0
	GIFMinFPS                          = 5
	GIFMaxFPS                          = 30
	GIFMinWidth                        = 160
	GIFMaxWidth                        = 1280
	GIFDefaultFPS                      = 12
	GIFDefaultWidth                    = 480
	GIFPaletteMaxColors                = 256
	// GIFEstimatedBytesPerPixelPerFrame is the planning heuristic for a
	// dithered GIF: roughly one eighth of the raw RGB bytes, which matches the
	// LZW compression of palette-indexed frames with a dither pattern.
	GIFEstimatedBytesPerPixelPerFrame = 0.12
)

// GIFRequest is one confirmed GIF export.
type GIFRequest struct {
	InputPath  string
	OutputPath string
	Start      float64
	Duration   float64
	FPS        int
	Width      int
	Dither     string
	Loop       int
}

// NormalizeGIFDither applies the default and lowercases the option.
func NormalizeGIFDither(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return GIFDitherSierra24A
	}

	return trimmed
}

// ValidateGIFRequest rejects a request before ffmpeg runs.
func ValidateGIFRequest(req GIFRequest) *VideoError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: "inputPath is required"}
	}

	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: "outputPath is required"}
	}

	if strings.ToLower(strings.TrimPrefix(filepath.Ext(outputPath), ".")) != "gif" {
		return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: "outputPath must end in .gif"}
	}

	if req.Start < 0 || math.IsNaN(req.Start) || math.IsInf(req.Start, 0) {
		return &VideoError{Code: ErrorCodeVideoGIFTimeRangeInvalid, Message: "start must be >= 0"}
	}
	if req.Duration <= 0 || math.IsNaN(req.Duration) || math.IsInf(req.Duration, 0) {
		return &VideoError{Code: ErrorCodeVideoGIFTimeRangeInvalid, Message: "duration must be greater than 0"}
	}
	if req.Duration > GIFMaxDurationSeconds {
		return &VideoError{
			Code:    ErrorCodeVideoGIFDurationLimit,
			Message: fmt.Sprintf("duration must be at most %.0f s", GIFMaxDurationSeconds),
		}
	}

	if req.FPS < GIFMinFPS || req.FPS > GIFMaxFPS {
		return &VideoError{
			Code:    ErrorCodeVideoGIFFPSInvalid,
			Message: fmt.Sprintf("fps must be between %d and %d", GIFMinFPS, GIFMaxFPS),
		}
	}

	if req.Width < GIFMinWidth || req.Width > GIFMaxWidth {
		return &VideoError{
			Code:    ErrorCodeVideoGIFWidthInvalid,
			Message: fmt.Sprintf("width must be between %d and %d", GIFMinWidth, GIFMaxWidth),
		}
	}

	switch NormalizeGIFDither(req.Dither) {
	case GIFDitherSierra24A, GIFDitherBayer, GIFDitherNone:
	default:
		return &VideoError{Code: ErrorCodeVideoGIFDitherInvalid, Message: "dither must be sierra2_4a, bayer or none"}
	}

	if req.Loop < 0 {
		return &VideoError{Code: ErrorCodeVideoGIFLoopInvalid, Message: "loop must be >= 0 (0 loops forever)"}
	}
	if req.Loop > 65535 {
		return &VideoError{Code: ErrorCodeVideoGIFLoopInvalid, Message: "loop must be at most 65535"}
	}

	if fsx.HostPathKey(inputPath) == fsx.HostPathKey(outputPath) {
		return &VideoError{Code: ErrorCodeVideoGIFOutputCollides, Message: "outputPath collides with inputPath"}
	}

	if dirErr := validateGIFOutputDir(outputPath); dirErr != nil {
		return dirErr
	}

	if _, err := os.Stat(outputPath); err == nil {
		return &VideoError{Code: ErrorCodeVideoGIFOutputExists, Message: fmt.Sprintf("output already exists: %s", outputPath)}
	} else if !errors.Is(err, os.ErrNotExist) {
		return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: fmt.Sprintf("output path is not accessible: %s", outputPath), Cause: err}
	}

	if _, err := os.Stat(inputPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: fmt.Sprintf("input does not exist: %s", inputPath), Cause: err}
		}

		return &VideoError{Code: ErrorCodeVideoGIFValidation, Message: fmt.Sprintf("input is not accessible: %s", inputPath), Cause: err}
	}

	return nil
}

// BuildGIFArgs assembles the ffmpeg argv as a slice. The filter graph is one
// argument, never a shell string.
func BuildGIFArgs(req GIFRequest) ([]string, *VideoError) {
	if err := ValidateGIFRequest(req); err != nil {
		return nil, err
	}

	args := withFFmpegGlobalArgs([]string{
		"-y",
		"-ss", fmt.Sprintf("%.3f", req.Start),
		"-t", fmt.Sprintf("%.3f", req.Duration),
		"-i", strings.TrimSpace(req.InputPath),
		"-vf", buildGIFFilter(req),
		"-loop", strconv.Itoa(req.Loop),
		strings.TrimSpace(req.OutputPath),
	})

	return args, nil
}

// buildGIFFilter is the canonical palette graph. stats_mode=diff weights the
// palette toward moving pixels, and diff_mode=rectangle limits dithering to the
// changed area, which keeps the file smaller without touching static regions.
func buildGIFFilter(req GIFRequest) string {
	fps := req.FPS
	if fps <= 0 {
		fps = GIFDefaultFPS
	}
	width := req.Width
	if width <= 0 {
		width = GIFDefaultWidth
	}
	dither := NormalizeGIFDither(req.Dither)

	return fmt.Sprintf(
		"fps=%d,scale=%d:-2:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=%d:stats_mode=diff[p];[s1][p]paletteuse=dither=%s:diff_mode=rectangle",
		fps,
		width,
		GIFPaletteMaxColors,
		dither,
	)
}

// GenerateGIF runs one confirmed export into a temporary sibling, then publishes
// it atomically. A failure or a cancellation removes the temporary file.
func GenerateGIF(ctx context.Context, probe RuntimeProbe, runner CommandRunner, req GIFRequest, onProgress func(ImageExportProgressEvent)) *VideoError {
	if probe == nil {
		probe = NewFFmpegRuntimeProbe()
	}
	if runner == nil {
		runner = &ExecCommandRunner{}
	}
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		var vErr *VideoError
		if errors.As(runtimeErr, &vErr) {
			if vErr.Code == ErrorCodeRuntimeFFmpegNotFound || vErr.Code == ErrorCodeRuntimeFFprobeNotFound {
				return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: "ffmpeg/ffprobe runtime is unavailable", Cause: vErr}
			}
			return vErr
		}

		return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: ErrFFmpegNotFound.Error(), Cause: runtimeErr}
	}

	if onProgress != nil {
		onProgress(ImageExportProgressEvent{Percent: 5, Stage: "gif.prepare", Message: "Preparing the GIF export"})
	}

	if validationErr := ValidateGIFRequest(req); validationErr != nil {
		return validationErr
	}

	tempPath, tempErr := tempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &VideoError{Code: ErrorCodeVideoGIFOutputWriteFailed, Message: "GIF output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			removeTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildGIFArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	runErr := runFFmpegWithProgress(ctx, runner, args, req.Duration, func(percent float64, message string) {
		if onProgress == nil {
			return
		}
		mapped := 10 + (85 * clampPercent(percent) / 100.0)
		onProgress(ImageExportProgressEvent{Percent: clampPercent(mapped), Stage: "gif.encode", Message: strings.TrimSpace(message)})
	})
	if runErr != nil {
		return mapGIFExecutionError(runErr)
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapGIFExecutionError(ctxErr)
	}

	if publishErr := publishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &VideoError{Code: ErrorCodeVideoGIFOutputWriteFailed, Message: "GIF output could not be published", Cause: publishErr}
	}
	published = true

	if onProgress != nil {
		onProgress(ImageExportProgressEvent{Percent: 100, Stage: "gif.done", Message: "GIF export completed"})
	}

	return nil
}

// ImageExportProgressEvent is the progress shape shared by the image-producing
// video exports.
type ImageExportProgressEvent struct {
	Percent float64
	Stage   string
	Message string
}

func mapGIFExecutionError(err error) *VideoError {
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return &VideoError{Code: "CANCELED", Message: "GIF export canceled", Cause: err}
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "not found"):
		return &VideoError{Code: ErrorCodeVideoGIFInputOpenFailed, Message: "ffmpeg could not read the input video", Cause: err}
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left"):
		return &VideoError{Code: ErrorCodeVideoGIFOutputWriteFailed, Message: "ffmpeg could not write the GIF", Cause: err}
	default:
		return &VideoError{Code: ErrorCodeVideoGIFExecutionFailed, Message: "ffmpeg GIF export failed", Cause: err}
	}
}

func validateGIFOutputDir(outputPath string) *VideoError {
	dir := filepath.Dir(strings.TrimSpace(outputPath))
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotFound, Message: fmt.Sprintf("output directory does not exist: %s", dir), Cause: err}
		}

		return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotWrit, Message: fmt.Sprintf("output directory is not accessible: %s", dir), Cause: err}
	}
	if !info.IsDir() {
		return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotDir, Message: fmt.Sprintf("output path parent is not a directory: %s", dir)}
	}

	probe, err := os.CreateTemp(dir, ".fileforge-gif-writecheck-*.tmp")
	if err != nil {
		return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: err}
	}
	probePath := probe.Name()
	if closeErr := probe.Close(); closeErr != nil {
		_ = os.Remove(probePath)
		return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: closeErr}
	}
	if removeErr := os.Remove(probePath); removeErr != nil {
		return &VideoError{Code: ErrorCodeVideoGIFOutputDirNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: removeErr}
	}

	return nil
}
