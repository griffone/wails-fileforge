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
	ToolIDVideoContactSheet = "tool.video.contact_sheet"

	videoContactSheetOutputSuffix = "_contact"
)

// ContactSheetTool tiles sampled frames from one video into one image. It is a
// single-job tool: one input, one sheet.
type ContactSheetTool struct {
	probe  engine.RuntimeProbe
	runner engine.CommandRunner
}

func NewContactSheetTool() *ContactSheetTool {
	return &ContactSheetTool{}
}

func NewContactSheetToolWithDeps(probe engine.RuntimeProbe, runner engine.CommandRunner) *ContactSheetTool {
	return &ContactSheetTool{probe: probe, runner: runner}
}

func (t *ContactSheetTool) ID() string {
	return ToolIDVideoContactSheet
}

func (t *ContactSheetTool) Capability() string {
	return ToolIDVideoContactSheet
}

func (t *ContactSheetTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Contact Sheet",
		Description:      "Tile frames from a video into a single preview grid",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"mp4", "mov", "mkv", "webm"},
		OutputExtensions: []string{"jpg", "png"},
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "external",
		MaxWorkers:       1,
		Tags:             []string{"video", "contact-sheet", "thumbnail", "tile", "ffmpeg"},
	}
}

func (t *ContactSheetTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: err.Error()}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ContactSheetTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves the grid and the sheet dimensions without running ffmpeg.
// Even sampling uses tiles/duration; an explicit interval uses 1/interval.
func (t *ContactSheetTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := checkVideoRuntime(ctx, t.probe); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	if strings.TrimSpace(req.Mode) != "single" {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoContactSheetValidation, Message: "mode must be single"})
	}
	if len(req.InputPaths) != 1 {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoContactSheetValidation, Message: "exactly 1 input video is required"})
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoContactSheetValidation, Message: "inputPaths must not contain empty values"})
	}

	options, optionsErr := resolveContactSheetOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, optionsErr)
	}

	metadata, metadataOK := probeVideoMetadata(ctx, inputPath)
	if !metadataOK || metadata.Width <= 0 || metadata.Height <= 0 || metadata.DurationSeconds <= 0 {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeVideoContactSheetInputInvalid,
			Message: "the input is not a readable video with a known duration and frame size",
		})
	}

	tiles := options.rows * options.cols
	thumbHeight := contactSheetThumbHeight(options.thumbWidth, metadata.Width, metadata.Height)
	sampleFPS := float64(tiles) / metadata.DurationSeconds
	sampleCount := tiles
	if options.interval > 0 {
		sampleFPS = 1 / options.interval
		sampleCount = int(math.Floor(metadata.DurationSeconds/options.interval)) + 1
		if sampleCount > tiles {
			sampleCount = tiles
		}
	}
	if sampleFPS <= 0 || math.IsNaN(sampleFPS) || math.IsInf(sampleFPS, 0) {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoContactSheetIntervalInvalid, Message: "the sampling interval could not be computed"})
	}

	extension := engine.ContactSheetExtension(options.format)
	used := reserveInputPaths(req.InputPaths)
	planned := planAutoVideoOutput(inputPath, strings.TrimSpace(req.OutputDir), videoContactSheetOutputSuffix, extension, used)

	validationErr := engine.ValidateContactSheetRequest(engine.ContactSheetRequest{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Rows:        options.rows,
		Cols:        options.cols,
		ThumbWidth:  options.thumbWidth,
		ThumbHeight: thumbHeight,
		SampleFPS:   sampleFPS,
		Format:      options.format,
		Quality:     options.quality,
	})
	if validationErr != nil {
		return planFailure(plan, mapVideoError(validationErr))
	}

	warnings := append([]string(nil), planned.Warnings...)
	warnings = append(warnings, "This version does not label tiles with timestamps: ffmpeg drawtext needs a font dependency, so labels are intentionally omitted.")
	if options.interval > 0 && sampleCount < tiles {
		warnings = append(warnings, fmt.Sprintf(
			"A %.2f s interval fills only %d of %d tiles in this %.1f s clip; the remaining cells stay black.",
			options.interval,
			sampleCount,
			tiles,
			metadata.DurationSeconds,
		))
	}
	if engine.NormalizeContactSheetFormat(options.format) == engine.ContactSheetFormatPNG && videoOptionSupplied(req.Options, "quality") {
		warnings = append(warnings, "PNG is lossless; the quality option is ignored.")
	}

	sheetWidth := options.cols * options.thumbWidth
	sheetHeight := options.rows * thumbHeight

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to build one %dx%d contact sheet.", options.cols, options.rows)
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"rows":            options.rows,
		"cols":            options.cols,
		"thumbWidth":      options.thumbWidth,
		"thumbHeight":     thumbHeight,
		"interval":        options.interval,
		"sampleFPS":       sampleFPS,
		"format":          options.format,
		"quality":         options.quality,
		"tileCount":       tiles,
		"sampleCount":     sampleCount,
		"sheetWidth":      sheetWidth,
		"sheetHeight":     sheetHeight,
		"durationSeconds": metadata.DurationSeconds,
	}

	return plan, nil
}

func (t *ContactSheetTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *ContactSheetTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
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
		jobErr = &models.JobError{Code: "EXECUTION_ERROR", Message: "contact sheet export returned no result"}
	}

	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan renders exactly the single planned contact sheet.
func (t *ContactSheetTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	items := make([]models.JobResultItem, 0, len(plan.Outputs))

	for _, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			return items, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		default:
		}

		sheetReq := contactSheetRequestFromPlan(planned, plan.EffectiveOptions)
		durationSeconds, _ := planFloatOption(plan.EffectiveOptions, "durationSeconds")
		runErr := engine.GenerateContactSheet(ctx, t.probe, t.runner, sheetReq, durationSeconds, func(evt engine.ImageExportProgressEvent) {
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
			return append(items, videoPlanFailureItem(sheetReq.InputPath, sheetReq.OutputPath, jobErr)), jobErr
		}

		sheetWidth, _ := planIntOption(plan.EffectiveOptions, "sheetWidth")
		sheetHeight, _ := planIntOption(plan.EffectiveOptions, "sheetHeight")
		tiles, _ := planIntOption(plan.EffectiveOptions, "tileCount")
		warning, verifyErr := verifyContactSheetOutput(sheetReq.OutputPath, sheetWidth, sheetHeight)
		if verifyErr != nil {
			jobErr := mapVideoError(verifyErr)
			return append(items, videoPlanFailureItem(sheetReq.InputPath, sheetReq.OutputPath, jobErr)), jobErr
		}

		item := models.JobResultItem{
			InputPath:   sheetReq.InputPath,
			OutputPath:  sheetReq.OutputPath,
			Outputs:     []string{sheetReq.OutputPath},
			OutputCount: 1,
			Success:     true,
			Message:     fmt.Sprintf("%d-tile contact sheet at %dx%d", tiles, sheetWidth, sheetHeight),
			Details: map[string]any{
				"width":     sheetWidth,
				"height":    sheetHeight,
				"tileCount": tiles,
				"rows":      sheetReq.Rows,
				"cols":      sheetReq.Cols,
			},
		}
		if warning != "" {
			item.Details["dimensionsAdvisory"] = warning
		}
		items = append(items, item)

		if onProgress != nil {
			onProgress(models.JobProgress{Current: jobProgressTotal, Total: jobProgressTotal, Stage: "contact_sheet.done", Message: item.Message})
		}
	}

	return items, nil
}

type contactSheetOptions struct {
	rows       int
	cols       int
	thumbWidth int
	interval   float64
	format     string
	quality    int
}

func resolveContactSheetOptions(options map[string]any) (contactSheetOptions, *models.JobError) {
	resolved := contactSheetOptions{
		rows:       engine.ContactSheetDefaultRows,
		cols:       engine.ContactSheetDefaultCols,
		thumbWidth: engine.ContactSheetDefaultThumbWidth,
		format:     engine.ContactSheetFormatJPEG,
		quality:    engine.ContactSheetDefaultQuality,
	}

	rows, rowsErr := videoOptionInt(options, "rows", engine.ErrorCodeVideoContactSheetGridInvalid)
	if rowsErr != nil {
		return contactSheetOptions{}, rowsErr
	}
	if videoOptionSupplied(options, "rows") {
		if rows < engine.ContactSheetMinRows || rows > engine.ContactSheetMaxRows {
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetGridInvalid,
				Message: fmt.Sprintf("rows must be between %d and %d", engine.ContactSheetMinRows, engine.ContactSheetMaxRows),
				Details: map[string]any{"rows": rows},
			}
		}
		resolved.rows = rows
	}

	cols, colsErr := videoOptionInt(options, "cols", engine.ErrorCodeVideoContactSheetGridInvalid)
	if colsErr != nil {
		return contactSheetOptions{}, colsErr
	}
	if videoOptionSupplied(options, "cols") {
		if cols < engine.ContactSheetMinCols || cols > engine.ContactSheetMaxCols {
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetGridInvalid,
				Message: fmt.Sprintf("cols must be between %d and %d", engine.ContactSheetMinCols, engine.ContactSheetMaxCols),
				Details: map[string]any{"cols": cols},
			}
		}
		resolved.cols = cols
	}
	if resolved.rows*resolved.cols > engine.ContactSheetMaxTiles {
		return contactSheetOptions{}, &models.JobError{
			Code:    engine.ErrorCodeVideoContactSheetTileLimit,
			Message: fmt.Sprintf("a contact sheet can hold at most %d tiles", engine.ContactSheetMaxTiles),
			Details: map[string]any{"tiles": resolved.rows * resolved.cols},
		}
	}

	thumbWidth, widthErr := videoOptionInt(options, "thumbWidth", engine.ErrorCodeVideoContactSheetWidthInvalid)
	if widthErr != nil {
		return contactSheetOptions{}, widthErr
	}
	if videoOptionSupplied(options, "thumbWidth") {
		if thumbWidth < engine.ContactSheetMinThumbWidth || thumbWidth > engine.ContactSheetMaxThumbWidth {
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetWidthInvalid,
				Message: fmt.Sprintf("thumbWidth must be between %d and %d", engine.ContactSheetMinThumbWidth, engine.ContactSheetMaxThumbWidth),
				Details: map[string]any{"thumbWidth": thumbWidth},
			}
		}
		resolved.thumbWidth = thumbWidth
	}

	interval, present, intervalErr := videoOptionFloat(options, "interval", engine.ErrorCodeVideoContactSheetIntervalInvalid)
	if intervalErr != nil {
		return contactSheetOptions{}, intervalErr
	}
	if present {
		if interval < 0 || math.IsNaN(interval) || math.IsInf(interval, 0) {
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetIntervalInvalid,
				Message: "interval must be >= 0 (0 means even sampling)",
				Details: map[string]any{"interval": interval},
			}
		}
		resolved.interval = interval
	}

	if format := strings.ToLower(optionString(options, "format")); format != "" {
		switch format {
		case engine.ContactSheetFormatJPEG, engine.ContactSheetFormatPNG:
			resolved.format = format
		default:
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetFormatInvalid,
				Message: "format must be jpeg or png",
				Details: map[string]any{"format": format},
			}
		}
	}

	quality, qualityErr := videoOptionInt(options, "quality", engine.ErrorCodeVideoContactSheetQualityInvalid)
	if qualityErr != nil {
		return contactSheetOptions{}, qualityErr
	}
	if videoOptionSupplied(options, "quality") {
		if quality < engine.ContactSheetMinQuality || quality > engine.ContactSheetMaxQuality {
			return contactSheetOptions{}, &models.JobError{
				Code:    engine.ErrorCodeVideoContactSheetQualityInvalid,
				Message: fmt.Sprintf("quality must be between %d and %d", engine.ContactSheetMinQuality, engine.ContactSheetMaxQuality),
				Details: map[string]any{"quality": quality},
			}
		}
		resolved.quality = quality
	}

	return resolved, nil
}

func contactSheetRequestFromPlan(planned models.PlannedOutput, effective map[string]any) engine.ContactSheetRequest {
	rows, _ := planIntOption(effective, "rows")
	cols, _ := planIntOption(effective, "cols")
	thumbWidth, _ := planIntOption(effective, "thumbWidth")
	thumbHeight, _ := planIntOption(effective, "thumbHeight")
	sampleFPS, _ := planFloatOption(effective, "sampleFPS")
	quality, _ := planIntOption(effective, "quality")

	return engine.ContactSheetRequest{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Rows:        rows,
		Cols:        cols,
		ThumbWidth:  thumbWidth,
		ThumbHeight: thumbHeight,
		SampleFPS:   sampleFPS,
		Format:      planStringOption(effective, "format"),
		Quality:     quality,
	}
}

// verifyContactSheetOutput proves the sheet is a readable image. The sheet
// dimensions are advisory because ffmpeg may round the scaled tile size, so a
// mismatch is reported as a warning instead of failing an otherwise readable
// sheet.
func verifyContactSheetOutput(outputPath string, expectedWidth, expectedHeight int) (string, *engine.VideoError) {
	info := inspect.InspectFile(outputPath)
	if !info.Exists || info.Width <= 0 || info.Height <= 0 {
		return "", &engine.VideoError{
			Code:    engine.ErrorCodeVideoContactSheetVerifyFailed,
			Message: fmt.Sprintf("%s is not a readable image", filepath.Base(strings.TrimSpace(outputPath))),
		}
	}

	if info.Width != expectedWidth || info.Height != expectedHeight {
		return fmt.Sprintf(
			"contact sheet is %dx%d; the plan expected %dx%d",
			info.Width,
			info.Height,
			expectedWidth,
			expectedHeight,
		), nil
	}

	return "", nil
}

// contactSheetThumbHeight preserves the aspect ratio with a rounded integer
// height. The plan uses the explicit height in the scale filter, so the sheet
// dimensions stay honest.
func contactSheetThumbHeight(thumbWidth, sourceWidth, sourceHeight int) int {
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return 2
	}

	height := int(math.Round(float64(thumbWidth) * float64(sourceHeight) / float64(sourceWidth)))
	if height < 2 {
		height = 2
	}

	return height
}
