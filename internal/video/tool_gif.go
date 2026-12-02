package video

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

const (
	ToolIDVideoGIF = "tool.video.gif"

	videoGIFOutputSuffix = "_clip"
	videoGIFExtension    = "gif"
)

// GIFTool exports a clip as an animated GIF. GIF cannot be stream-copied, so the
// plan says so instead of implying a lossless conversion.
type GIFTool struct {
	probe  engine.RuntimeProbe
	runner engine.CommandRunner
}

func NewGIFTool() *GIFTool {
	return &GIFTool{}
}

func NewGIFToolWithDeps(probe engine.RuntimeProbe, runner engine.CommandRunner) *GIFTool {
	return &GIFTool{probe: probe, runner: runner}
}

func (t *GIFTool) ID() string {
	return ToolIDVideoGIF
}

func (t *GIFTool) Capability() string {
	return ToolIDVideoGIF
}

func (t *GIFTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "GIF Export",
		Description:      "Export a clip as an animated GIF with a two-pass palette",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"mp4", "mov", "mkv", "webm"},
		OutputExtensions: []string{"gif"},
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "external",
		MaxWorkers:       1,
		Tags:             []string{"video", "gif", "animation", "clip", "ffmpeg"},
	}
}

func (t *GIFTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: err.Error()}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *GIFTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves the GIF destination, the effective clip length and the expected
// image size without running ffmpeg. The 120 s cap and the fps/width ranges are
// plan errors, never silent clamps.
func (t *GIFTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := checkVideoRuntime(ctx, t.probe); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	if strings.TrimSpace(req.Mode) != "single" {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoGIFValidation, Message: "mode must be single"})
	}
	if len(req.InputPaths) != 1 {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoGIFValidation, Message: "exactly 1 input video is required"})
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoGIFValidation, Message: "inputPaths must not contain empty values"})
	}

	options, optionsErr := resolveGIFOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, optionsErr)
	}

	metadata, metadataOK := probeVideoMetadata(ctx, inputPath)
	if !metadataOK || metadata.Width <= 0 || metadata.Height <= 0 || metadata.DurationSeconds <= 0 {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeVideoGIFInputInvalid,
			Message: "the input is not a readable video clip with a known duration and frame size",
		})
	}

	if options.start >= metadata.DurationSeconds {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeVideoGIFTimeRangeInvalid,
			Message: fmt.Sprintf("start must be before the video duration (%.2f s)", metadata.DurationSeconds),
		})
	}

	effectiveDuration := options.duration
	if remaining := metadata.DurationSeconds - options.start; effectiveDuration > remaining {
		effectiveDuration = remaining
	}
	if effectiveDuration <= 0 {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoGIFTimeRangeInvalid, Message: "the requested clip is empty"})
	}

	expectedWidth := options.width
	expectedHeight := gifScaledHeight(expectedWidth, metadata.Width, metadata.Height)

	used := reserveInputPaths(req.InputPaths)
	planned := planAutoVideoOutput(inputPath, strings.TrimSpace(req.OutputDir), videoGIFOutputSuffix, videoGIFExtension, used)
	validationErr := engine.ValidateGIFRequest(engine.GIFRequest{
		InputPath:  planned.InputPath,
		OutputPath: planned.OutputPath,
		Start:      options.start,
		Duration:   effectiveDuration,
		FPS:        options.fps,
		Width:      options.width,
		Dither:     options.dither,
		Loop:       options.loop,
	})
	if validationErr != nil {
		return planFailure(plan, mapVideoError(validationErr))
	}

	warnings := append([]string(nil), planned.Warnings...)
	warnings = append(warnings, "GIF always re-encodes: the clip is rebuilt from decoded frames, so a stream copy is impossible and quality is lossy.")
	estimatedBytes := estimateGIFBytes(expectedWidth, expectedHeight, options.fps, effectiveDuration)
	if effectiveDuration > engine.GIFLongClipWarningSeconds {
		warnings = append(warnings, fmt.Sprintf(
			"This clip is %.1f s. At %d px and %d fps the GIF is estimated around %s; shorten the clip or lower fps/width to keep it small.",
			effectiveDuration,
			expectedWidth,
			options.fps,
			formatEstimatedBytes(estimatedBytes),
		))
	}

	plan.Success = true
	plan.Message = "Ready to export 1 GIF."
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"start":          options.start,
		"duration":       effectiveDuration,
		"fps":            options.fps,
		"width":          options.width,
		"dither":         options.dither,
		"loop":           options.loop,
		"expectedWidth":  expectedWidth,
		"expectedHeight": expectedHeight,
		"estimatedBytes": estimatedBytes,
		"sourceDuration": metadata.DurationSeconds,
	}

	return plan, nil
}

func (t *GIFTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *GIFTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = &models.JobError{Code: "EXECUTION_ERROR", Message: "GIF export returned no result"}
	}

	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan exports exactly the single planned GIF.
func (t *GIFTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	items := make([]models.JobResultItem, 0, len(plan.Outputs))

	for _, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			return items, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		default:
		}

		gifReq := gifRequestFromPlan(planned, plan.EffectiveOptions)
		runErr := engine.GenerateGIF(ctx, t.probe, t.runner, gifReq, func(evt engine.ImageExportProgressEvent) {
			if onProgress == nil {
				return
			}
			total := jobProgressTotal
			current := jobProgressPercent(evt.Percent)
			message := strings.TrimSpace(evt.Message)
			if message == "" {
				message = evt.Stage
			}
			stage := strings.TrimSpace(evt.Stage)
			if stage == "" {
				stage = jobs.StatusRunning
			}
			onProgress(models.JobProgress{Current: current, Total: total, Stage: stage, Message: message})
		})
		if runErr != nil {
			jobErr := mapVideoError(runErr)
			return append(items, videoPlanFailureItem(gifReq.InputPath, gifReq.OutputPath, jobErr)), jobErr
		}

		expectedWidth, _ := planIntOption(plan.EffectiveOptions, "expectedWidth")
		expectedHeight, _ := planIntOption(plan.EffectiveOptions, "expectedHeight")
		duration, _ := planFloatOption(plan.EffectiveOptions, "duration")
		fps, _ := planIntOption(plan.EffectiveOptions, "fps")
		warning, verifyErr := verifyGIFOutput(ctx, gifReq.OutputPath, expectedWidth, expectedHeight, duration, fps)
		if verifyErr != nil {
			jobErr := mapVideoError(verifyErr)
			return append(items, videoPlanFailureItem(gifReq.InputPath, gifReq.OutputPath, jobErr)), jobErr
		}

		item := models.JobResultItem{
			InputPath:   gifReq.InputPath,
			OutputPath:  gifReq.OutputPath,
			Outputs:     []string{gifReq.OutputPath},
			OutputCount: 1,
			Success:     true,
			Message:     fmt.Sprintf("%.2f s GIF at %dx%d, %d fps", duration, expectedWidth, expectedHeight, fps),
			Details: map[string]any{
				"width":           expectedWidth,
				"height":          expectedHeight,
				"durationSeconds": duration,
				"fps":             fps,
				"lossless":        false,
			},
		}
		if warning != "" {
			item.Details["durationAdvisory"] = warning
		}
		items = append(items, item)

		if onProgress != nil {
			onProgress(models.JobProgress{Current: jobProgressTotal, Total: jobProgressTotal, Stage: "gif.done", Message: item.Message})
		}
	}

	return items, nil
}

type gifOptions struct {
	start    float64
	duration float64
	fps      int
	width    int
	dither   string
	loop     int
}

func resolveGIFOptions(options map[string]any) (gifOptions, *models.JobError) {
	resolved := gifOptions{
		fps:    engine.GIFDefaultFPS,
		width:  engine.GIFDefaultWidth,
		dither: engine.GIFDitherSierra24A,
		loop:   0,
	}

	start, present, startErr := videoOptionFloat(options, "start", engine.ErrorCodeVideoGIFValidation)
	if startErr != nil {
		return gifOptions{}, startErr
	}
	if present {
		if start < 0 {
			return gifOptions{}, &models.JobError{Code: engine.ErrorCodeVideoGIFTimeRangeInvalid, Message: "start must be >= 0"}
		}
		resolved.start = start
	}

	duration, present, durationErr := videoOptionFloat(options, "duration", engine.ErrorCodeVideoGIFValidation)
	if durationErr != nil {
		return gifOptions{}, durationErr
	}
	if !present || duration <= 0 {
		return gifOptions{}, &models.JobError{Code: engine.ErrorCodeVideoGIFTimeRangeInvalid, Message: "options.duration is required and must be greater than 0"}
	}
	if duration > engine.GIFMaxDurationSeconds {
		return gifOptions{}, &models.JobError{
			Code:    engine.ErrorCodeVideoGIFDurationLimit,
			Message: fmt.Sprintf("duration must be at most %.0f s", engine.GIFMaxDurationSeconds),
			Details: map[string]any{"duration": duration, "maxDuration": engine.GIFMaxDurationSeconds},
		}
	}
	resolved.duration = duration

	fps, fpsErr := videoOptionInt(options, "fps", engine.ErrorCodeVideoGIFFPSInvalid)
	if fpsErr != nil {
		return gifOptions{}, fpsErr
	}
	if videoOptionSupplied(options, "fps") {
		if fps < engine.GIFMinFPS || fps > engine.GIFMaxFPS {
			return gifOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoGIFFPSInvalid,
				Message: fmt.Sprintf("fps must be between %d and %d", engine.GIFMinFPS, engine.GIFMaxFPS),
				Details: map[string]any{"fps": fps, "min": engine.GIFMinFPS, "max": engine.GIFMaxFPS},
			}
		}
		resolved.fps = fps
	}

	width, widthErr := videoOptionInt(options, "width", engine.ErrorCodeVideoGIFWidthInvalid)
	if widthErr != nil {
		return gifOptions{}, widthErr
	}
	if videoOptionSupplied(options, "width") {
		if width < engine.GIFMinWidth || width > engine.GIFMaxWidth {
			return gifOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoGIFWidthInvalid,
				Message: fmt.Sprintf("width must be between %d and %d", engine.GIFMinWidth, engine.GIFMaxWidth),
				Details: map[string]any{"width": width, "min": engine.GIFMinWidth, "max": engine.GIFMaxWidth},
			}
		}
		resolved.width = width
	}

	if dither := strings.ToLower(optionString(options, "dither")); dither != "" {
		switch dither {
		case engine.GIFDitherSierra24A, engine.GIFDitherBayer, engine.GIFDitherNone:
			resolved.dither = dither
		default:
			return gifOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoGIFDitherInvalid,
				Message: "dither must be sierra2_4a, bayer or none",
				Details: map[string]any{"dither": dither},
			}
		}
	}

	loop, loopErr := videoOptionInt(options, "loop", engine.ErrorCodeVideoGIFLoopInvalid)
	if loopErr != nil {
		return gifOptions{}, loopErr
	}
	if videoOptionSupplied(options, "loop") {
		if loop < 0 || loop > 65535 {
			return gifOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoGIFLoopInvalid,
				Message: "loop must be between 0 (forever) and 65535",
				Details: map[string]any{"loop": loop},
			}
		}
		resolved.loop = loop
	}

	return resolved, nil
}

func gifRequestFromPlan(planned models.PlannedOutput, effective map[string]any) engine.GIFRequest {
	start, _ := planFloatOption(effective, "start")
	duration, _ := planFloatOption(effective, "duration")
	fps, _ := planIntOption(effective, "fps")
	width, _ := planIntOption(effective, "width")

	return engine.GIFRequest{
		InputPath:  planned.InputPath,
		OutputPath: planned.OutputPath,
		Start:      start,
		Duration:   duration,
		FPS:        fps,
		Width:      width,
		Dither:     planStringOption(effective, "dither"),
		Loop:       planIntOptionDefault(effective, "loop", 0),
	}
}

// verifyGIFOutput reads the written GIF back. The width must match and the
// aspect-ratio height is allowed one pixel because ffmpeg rounds to an even
// number. The duration check is advisory: container timing is not a guarantee,
// so a mismatch is reported as a warning on the item, not a failure.
func verifyGIFOutput(ctx context.Context, outputPath string, expectedWidth, expectedHeight int, expectedDuration float64, fps int) (string, *engine.VideoError) {
	info := inspect.InspectFile(outputPath)
	if !info.Exists || info.Width <= 0 || info.Height <= 0 {
		return "", &engine.VideoError{
			Code:    engine.ErrorCodeVideoGIFVerifyFailed,
			Message: fmt.Sprintf("%s is not a readable GIF", filepath.Base(strings.TrimSpace(outputPath))),
		}
	}

	if info.Width != expectedWidth || absInt(info.Height-expectedHeight) > 1 {
		return "", &engine.VideoError{
			Code: engine.ErrorCodeVideoGIFVerifyFailed,
			Message: fmt.Sprintf(
				"%s is %dx%d, but %dx%d was planned",
				filepath.Base(strings.TrimSpace(outputPath)),
				info.Width,
				info.Height,
				expectedWidth,
				expectedHeight,
			),
		}
	}

	if expectedDuration <= 0 || fps <= 0 {
		return "", nil
	}
	actual, ok := probeVideoDuration(ctx, outputPath)
	if !ok || actual <= 0 {
		return "", nil
	}
	tolerance := (1.0 / float64(fps)) + 0.1
	if math.Abs(actual-expectedDuration) > tolerance {
		return fmt.Sprintf("GIF duration is %.2f s; the plan expected %.2f s (±%.2f s)", actual, expectedDuration, tolerance), nil
	}

	return "", nil
}

// gifScaledHeight mirrors scale=W:-2: it keeps the aspect ratio and rounds the
// height to an even number. The result is a plan expectation, not a hard ffmpeg
// contract, which is why verification allows one pixel.
func gifScaledHeight(width, sourceWidth, sourceHeight int) int {
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return 2
	}

	height := int(math.Round(float64(width) * float64(sourceHeight) / float64(sourceWidth)))
	if height < 2 {
		height = 2
	}
	if height%2 != 0 {
		height++
	}

	return height
}

func estimateGIFBytes(width, height, fps int, durationSeconds float64) int64 {
	if width <= 0 || height <= 0 || fps <= 0 || durationSeconds <= 0 {
		return 0
	}

	pixels := float64(width) * float64(height) * float64(fps) * durationSeconds
	estimated := int64(math.Round(pixels * engine.GIFEstimatedBytesPerPixelPerFrame))
	if estimated < 1024 {
		return 1024
	}

	return estimated
}

func formatEstimatedBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func planStringOption(options map[string]any, key string) string {
	if options == nil {
		return ""
	}

	value, _ := options[key].(string)

	return strings.TrimSpace(value)
}

func planFloatOption(options map[string]any, key string) (float64, bool) {
	if options == nil {
		return 0, false
	}

	switch value := options[key].(type) {
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int32:
		return float64(value), true
	case int64:
		return float64(value), true
	default:
		return 0, false
	}
}

func planIntOption(options map[string]any, key string) (int, bool) {
	if options == nil {
		return 0, false
	}

	switch value := options[key].(type) {
	case float64:
		return int(math.Round(value)), true
	case float32:
		return int(math.Round(float64(value))), true
	case int:
		return value, true
	case int32:
		return int(value), true
	case int64:
		return int(value), true
	default:
		return 0, false
	}
}

func planIntOptionDefault(options map[string]any, key string, fallback int) int {
	if value, ok := planIntOption(options, key); ok {
		return value
	}

	return fallback
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}

	return value
}
