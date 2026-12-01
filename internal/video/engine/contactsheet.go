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

// Contact sheet export samples frames evenly (or at a fixed interval), scales
// them to one thumbnail size and tiles them into a single image. `-frames:v 1`
// is part of the contract: without it, a clip longer than the grid produces a
// second page.

const (
	ErrorCodeVideoContactSheetValidation      = "VIDEO_CONTACT_SHEET_VALIDATION_ERROR"
	ErrorCodeVideoContactSheetInputInvalid    = "VIDEO_CONTACT_SHEET_INPUT_INVALID"
	ErrorCodeVideoContactSheetGridInvalid     = "VIDEO_CONTACT_SHEET_GRID_INVALID"
	ErrorCodeVideoContactSheetTileLimit       = "VIDEO_CONTACT_SHEET_TILE_LIMIT"
	ErrorCodeVideoContactSheetWidthInvalid    = "VIDEO_CONTACT_SHEET_WIDTH_INVALID"
	ErrorCodeVideoContactSheetIntervalInvalid = "VIDEO_CONTACT_SHEET_INTERVAL_INVALID"
	ErrorCodeVideoContactSheetFormatInvalid   = "VIDEO_CONTACT_SHEET_FORMAT_INVALID"
	ErrorCodeVideoContactSheetQualityInvalid  = "VIDEO_CONTACT_SHEET_QUALITY_INVALID"
	ErrorCodeVideoContactSheetOutputExists    = "VIDEO_CONTACT_SHEET_OUTPUT_EXISTS"
	ErrorCodeVideoContactSheetOutputCollides  = "VIDEO_CONTACT_SHEET_OUTPUT_COLLIDES_INPUT"
	ErrorCodeVideoContactSheetOutputDirNotDir = "VIDEO_CONTACT_SHEET_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeVideoContactSheetOutputDirNotFnd = "VIDEO_CONTACT_SHEET_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeVideoContactSheetOutputNotWrit   = "VIDEO_CONTACT_SHEET_OUTPUT_DIR_NOT_WRITABLE"
	ErrorCodeVideoContactSheetInputOpenFailed = "VIDEO_CONTACT_SHEET_INPUT_OPEN_FAILED"
	ErrorCodeVideoContactSheetOutputWrite     = "VIDEO_CONTACT_SHEET_OUTPUT_WRITE_FAILED"
	ErrorCodeVideoContactSheetExecutionFailed = "VIDEO_CONTACT_SHEET_EXECUTION_FAILED"
	ErrorCodeVideoContactSheetVerifyFailed    = "VIDEO_CONTACT_SHEET_VERIFY_FAILED"

	ContactSheetFormatJPEG           = "jpeg"
	ContactSheetFormatPNG            = "png"
	ContactSheetMinRows              = 1
	ContactSheetMaxRows              = 8
	ContactSheetMinCols              = 1
	ContactSheetMaxCols              = 8
	ContactSheetMaxTiles             = 64
	ContactSheetMinThumbWidth        = 80
	ContactSheetMaxThumbWidth        = 1280
	ContactSheetDefaultRows          = 4
	ContactSheetDefaultCols          = 4
	ContactSheetDefaultThumbWidth    = 320
	ContactSheetDefaultQuality       = 90
	ContactSheetMinQuality           = 1
	ContactSheetMaxQuality           = 100
	ContactSheetJPEGBestQualityValue = 2
	ContactSheetJPEGWorstQuality     = 31
)

// ContactSheetRequest is one confirmed contact-sheet export.
type ContactSheetRequest struct {
	InputPath   string
	OutputPath  string
	Rows        int
	Cols        int
	ThumbWidth  int
	ThumbHeight int
	// SampleFPS is the fps-filter rate. Even sampling sets tiles/duration;
	// a fixed interval sets 1/interval.
	SampleFPS float64
	Format    string
	Quality   int
}

// NormalizeContactSheetFormat applies the default and lowercases the option.
func NormalizeContactSheetFormat(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return ContactSheetFormatJPEG
	}

	return trimmed
}

// ContactSheetExtension maps the logical format to the file extension used by
// outputplan.
func ContactSheetExtension(format string) string {
	if NormalizeContactSheetFormat(format) == ContactSheetFormatPNG {
		return "png"
	}

	return "jpg"
}

// ValidateContactSheetRequest rejects a request before ffmpeg runs.
func ValidateContactSheetRequest(req ContactSheetRequest) *VideoError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &VideoError{Code: ErrorCodeVideoContactSheetValidation, Message: "inputPath is required"}
	}

	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return &VideoError{Code: ErrorCodeVideoContactSheetValidation, Message: "outputPath is required"}
	}

	format := NormalizeContactSheetFormat(req.Format)
	if format != ContactSheetFormatJPEG && format != ContactSheetFormatPNG {
		return &VideoError{Code: ErrorCodeVideoContactSheetFormatInvalid, Message: "format must be jpeg or png"}
	}

	outputExt := strings.ToLower(strings.TrimPrefix(filepath.Ext(outputPath), "."))
	switch format {
	case ContactSheetFormatJPEG:
		if outputExt != "jpg" && outputExt != "jpeg" {
			return &VideoError{Code: ErrorCodeVideoContactSheetFormatInvalid, Message: "jpeg output must end in .jpg"}
		}
	case ContactSheetFormatPNG:
		if outputExt != "png" {
			return &VideoError{Code: ErrorCodeVideoContactSheetFormatInvalid, Message: "png output must end in .png"}
		}
	}

	if req.Rows < ContactSheetMinRows || req.Rows > ContactSheetMaxRows {
		return &VideoError{Code: ErrorCodeVideoContactSheetGridInvalid, Message: fmt.Sprintf("rows must be between %d and %d", ContactSheetMinRows, ContactSheetMaxRows)}
	}
	if req.Cols < ContactSheetMinCols || req.Cols > ContactSheetMaxCols {
		return &VideoError{Code: ErrorCodeVideoContactSheetGridInvalid, Message: fmt.Sprintf("cols must be between %d and %d", ContactSheetMinCols, ContactSheetMaxCols)}
	}
	if req.Rows*req.Cols > ContactSheetMaxTiles {
		return &VideoError{Code: ErrorCodeVideoContactSheetTileLimit, Message: fmt.Sprintf("a contact sheet can hold at most %d tiles", ContactSheetMaxTiles)}
	}
	if req.ThumbWidth < ContactSheetMinThumbWidth || req.ThumbWidth > ContactSheetMaxThumbWidth {
		return &VideoError{Code: ErrorCodeVideoContactSheetWidthInvalid, Message: fmt.Sprintf("thumbWidth must be between %d and %d", ContactSheetMinThumbWidth, ContactSheetMaxThumbWidth)}
	}
	if req.ThumbHeight < 1 {
		return &VideoError{Code: ErrorCodeVideoContactSheetWidthInvalid, Message: "thumbHeight must be greater than 0"}
	}
	if req.SampleFPS <= 0 || math.IsNaN(req.SampleFPS) || math.IsInf(req.SampleFPS, 0) {
		return &VideoError{Code: ErrorCodeVideoContactSheetIntervalInvalid, Message: "the sampling rate must be greater than 0"}
	}
	if req.Quality < ContactSheetMinQuality || req.Quality > ContactSheetMaxQuality {
		return &VideoError{Code: ErrorCodeVideoContactSheetQualityInvalid, Message: fmt.Sprintf("quality must be between %d and %d", ContactSheetMinQuality, ContactSheetMaxQuality)}
	}

	if fsx.HostPathKey(inputPath) == fsx.HostPathKey(outputPath) {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputCollides, Message: "outputPath collides with inputPath"}
	}

	if dirErr := validateContactSheetOutputDir(outputPath); dirErr != nil {
		return dirErr
	}

	if _, err := os.Stat(outputPath); err == nil {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputExists, Message: fmt.Sprintf("output already exists: %s", outputPath)}
	} else if !errors.Is(err, os.ErrNotExist) {
		return &VideoError{Code: ErrorCodeVideoContactSheetValidation, Message: fmt.Sprintf("output path is not accessible: %s", outputPath), Cause: err}
	}

	if _, err := os.Stat(inputPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoContactSheetValidation, Message: fmt.Sprintf("input does not exist: %s", inputPath), Cause: err}
		}

		return &VideoError{Code: ErrorCodeVideoContactSheetValidation, Message: fmt.Sprintf("input is not accessible: %s", inputPath), Cause: err}
	}

	return nil
}

// BuildContactSheetArgs assembles the ffmpeg argv as a slice.
func BuildContactSheetArgs(req ContactSheetRequest) ([]string, *VideoError) {
	if err := ValidateContactSheetRequest(req); err != nil {
		return nil, err
	}

	args := withFFmpegGlobalArgs([]string{
		"-y",
		"-i", strings.TrimSpace(req.InputPath),
		"-vf", buildContactSheetFilter(req),
		"-frames:v", "1",
	})
	if NormalizeContactSheetFormat(req.Format) == ContactSheetFormatJPEG {
		args = append(args, "-q:v", strconv.Itoa(contactSheetJPEGQuality(req.Quality)))
	}
	args = append(args, strings.TrimSpace(req.OutputPath))

	return args, nil
}

// buildContactSheetFilter samples frames with fps, scales each one to the exact
// planned thumbnail box, and tiles them. An explicit height keeps the sheet
// dimensions honest instead of depending on ffmpeg's aspect rounding.
func buildContactSheetFilter(req ContactSheetRequest) string {
	return fmt.Sprintf(
		"fps=%.6f,scale=%d:%d:flags=lanczos,tile=%dx%d",
		req.SampleFPS,
		req.ThumbWidth,
		req.ThumbHeight,
		req.Cols,
		req.Rows,
	)
}

// contactSheetJPEGQuality maps 1..100 (higher is better) to ffmpeg's mjpeg
// qscale where 2 is best and 31 is worst.
func contactSheetJPEGQuality(quality int) int {
	if quality < ContactSheetMinQuality {
		quality = ContactSheetMinQuality
	}
	if quality > ContactSheetMaxQuality {
		quality = ContactSheetMaxQuality
	}
	span := ContactSheetJPEGWorstQuality - ContactSheetJPEGBestQualityValue
	mapped := ContactSheetJPEGWorstQuality - int(math.Round(float64(quality-ContactSheetMinQuality)*float64(span)/float64(ContactSheetMaxQuality-ContactSheetMinQuality)))
	if mapped < ContactSheetJPEGBestQualityValue {
		return ContactSheetJPEGBestQualityValue
	}
	if mapped > ContactSheetJPEGWorstQuality {
		return ContactSheetJPEGWorstQuality
	}

	return mapped
}

// GenerateContactSheet runs one confirmed export into a temporary sibling, then
// publishes it atomically. A failure or a cancellation removes the temporary
// file.
func GenerateContactSheet(ctx context.Context, probe RuntimeProbe, runner CommandRunner, req ContactSheetRequest, durationSeconds float64, onProgress func(ImageExportProgressEvent)) *VideoError {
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
		onProgress(ImageExportProgressEvent{Percent: 5, Stage: "contact_sheet.prepare", Message: "Preparing the contact sheet"})
	}

	if validationErr := ValidateContactSheetRequest(req); validationErr != nil {
		return validationErr
	}

	tempPath, tempErr := tempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputWrite, Message: "contact sheet output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			removeTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildContactSheetArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	runErr := runFFmpegWithProgress(ctx, runner, args, durationSeconds, func(percent float64, message string) {
		if onProgress == nil {
			return
		}
		mapped := 10 + (85 * clampPercent(percent) / 100.0)
		onProgress(ImageExportProgressEvent{Percent: clampPercent(mapped), Stage: "contact_sheet.render", Message: strings.TrimSpace(message)})
	})
	if runErr != nil {
		return mapContactSheetExecutionError(runErr)
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapContactSheetExecutionError(ctxErr)
	}

	if publishErr := publishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputWrite, Message: "contact sheet output could not be published", Cause: publishErr}
	}
	published = true

	if onProgress != nil {
		onProgress(ImageExportProgressEvent{Percent: 100, Stage: "contact_sheet.done", Message: "Contact sheet completed"})
	}

	return nil
}

func mapContactSheetExecutionError(err error) *VideoError {
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return &VideoError{Code: "CANCELED", Message: "contact sheet export canceled", Cause: err}
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "not found"):
		return &VideoError{Code: ErrorCodeVideoContactSheetInputOpenFailed, Message: "ffmpeg could not read the input video", Cause: err}
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left"):
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputWrite, Message: "ffmpeg could not write the contact sheet", Cause: err}
	default:
		return &VideoError{Code: ErrorCodeVideoContactSheetExecutionFailed, Message: "ffmpeg contact sheet export failed", Cause: err}
	}
}

func validateContactSheetOutputDir(outputPath string) *VideoError {
	dir := filepath.Dir(strings.TrimSpace(outputPath))
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoContactSheetOutputDirNotFnd, Message: fmt.Sprintf("output directory does not exist: %s", dir), Cause: err}
		}

		return &VideoError{Code: ErrorCodeVideoContactSheetOutputNotWrit, Message: fmt.Sprintf("output directory is not accessible: %s", dir), Cause: err}
	}
	if !info.IsDir() {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputDirNotDir, Message: fmt.Sprintf("output path parent is not a directory: %s", dir)}
	}

	probe, err := os.CreateTemp(dir, ".fileforge-contact-writecheck-*.tmp")
	if err != nil {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: err}
	}
	probePath := probe.Name()
	if closeErr := probe.Close(); closeErr != nil {
		_ = os.Remove(probePath)
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: closeErr}
	}
	if removeErr := os.Remove(probePath); removeErr != nil {
		return &VideoError{Code: ErrorCodeVideoContactSheetOutputNotWrit, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: removeErr}
	}

	return nil
}
