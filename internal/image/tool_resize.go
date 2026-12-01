package image

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDImageResize resizes images to a preset, a percentage or an exact size.
	ToolIDImageResize = "tool.image.resize"

	resizeOutputSuffix = "_resized"
	resizeMaxInputs    = 500

	resizeOptionMode         = "mode"
	resizeOptionLongestEdge  = "longestEdge"
	resizeOptionWidth        = "width"
	resizeOptionHeight       = "height"
	resizeOptionPercent      = "percent"
	resizeOptionFit          = "fit"
	resizeOptionAllowUpscale = "allowUpscale"
	resizeOptionFormat       = "format"
	resizeOptionQuality      = "quality"
	resizeOptionMetadata     = "metadata"
	resizeOptionOutputDir    = "outputDir"

	// resizeOptionPlannedImages carries the resolved size of every planned
	// output, so a retry subset never has to re-derive dimensions from the
	// request or from a file that may have changed.
	resizeOptionPlannedImages = "plannedImages"
)

// ResizeTool resizes images in single or batch mode.
type ResizeTool struct{}

func NewResizeTool() *ResizeTool {
	return &ResizeTool{}
}

func (t *ResizeTool) ID() string {
	return ToolIDImageResize
}

func (t *ResizeTool) Capability() string {
	return ToolIDImageResize
}

func (t *ResizeTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Image Resizer",
		Description:      "Resize images to a preset, a percentage or an exact size",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  append([]string(nil), extendedImageInputExtensions...),
		OutputExtensions: []string{"png", "jpg", "webp", "avif"},
		RuntimeDeps:      []string{"libvips"},
		Tags:             []string{"image", "resize", "scale", "presets"},
		ResourceClass:    "cpu",
	}
}

func (t *ResizeTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	support := ImageFormatSupport()
	missing := make([]string, 0, 3)
	if !support.ReadHEIF {
		missing = append(missing, "HEIC/HEIF read (libheif)")
	}
	if !support.ReadAVIF {
		missing = append(missing, "AVIF read (libheif/libavif)")
	}
	if !support.WriteAVIF {
		missing = append(missing, "AVIF write (AV1 encoder)")
	}
	if len(missing) > 0 {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  "This libvips build is missing: " + strings.Join(missing, ", ") + ". PNG, JPEG and WebP still work. Rebuild with libheif and an AV1 encoder, or check Settings → Tools & Models.",
		}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ResizeTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// resizeRequest is one parsed request before any file is planned.
type resizeRequest struct {
	mode       string
	inputPaths []string
	outputDir  string
	options    ResizeOptions
}

// resizePlannedImage is the resolved size of one planned output.
type resizePlannedImage struct {
	inputPath    string
	outputPath   string
	sourceWidth  int
	sourceHeight int
	width        int
	height       int
	resample     bool
	upscale      bool
	format       string
	axis         string
}

// Plan resolves every output name and size up front. An image that cannot be
// read is planned as a placeholder with no output path (so no run can ever
// write over the input) and fails per item at execution.
func (t *ResizeTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := parseResizeRequest(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	if parsed.outputDir != "" {
		if dirErr := ensureOutputDirectory(parsed.outputDir); dirErr != nil {
			return planFailure(plan, models.NewCanonicalJobError(
				ErrorCodeResizeOutputDirInvalid,
				dirErr.Message,
				dirErr.Details,
			))
		}
	}

	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths))
	warnings := make([]string, 0)
	plannedImages := make([]map[string]any, 0, len(parsed.inputPaths))
	qualityIgnored := false
	resampled := 0

	for _, inputPath := range parsed.inputPaths {
		meta, metaErr := readPlanImageMeta(inputPath)
		if metaErr != nil {
			placeholder := models.PlannedOutput{
				InputPath:  inputPath,
				OutputKind: imageOutputKindFile,
				// A placeholder promises no artifact: it names no output path so
				// no later writer can ever point at the input file (R2).
				Warnings: []string{fmt.Sprintf(
					"%s could not be read while planning; it will be reported as failed.",
					filepath.Base(inputPath),
				)},
			}
			outputs = append(outputs, placeholder)
			warnings = append(warnings, placeholder.Warnings...)
			continue
		}

		outputFormat, fallback, formatErr := ResolveResizeOutputFormat(meta.Format, parsed.options.Format)
		if formatErr != nil {
			return planFailure(plan, resizeJobError(formatErr))
		}

		options := parsed.options
		options.Format = outputFormat
		imagePlan, dimensionErr := ResizeDimensions(meta.Width, meta.Height, options)
		if dimensionErr != nil {
			return planFailure(plan, resizeJobError(dimensionErr))
		}
		imagePlan.OutputFormat = outputFormat

		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}
		base := resizeOutputBaseName(inputPath)
		extension := ResizeExtension(outputFormat)
		outputPath, adjusted := outputplan.UniqueFilePath(filepath.Clean(targetDir), base, extension, used)

		planned := models.PlannedOutput{
			InputPath:   inputPath,
			OutputPath:  outputPath,
			OutputKind:  imageOutputKindFile,
			OutputCount: 1,
		}
		if adjusted {
			planned.Adjusted = true
			planned.Warnings = append(planned.Warnings, fmt.Sprintf(
				"%s.%s already exists. Saving as %s.",
				base, extension, filepath.Base(outputPath),
			))
		}

		if meta.Frames > 1 {
			planned.Warnings = append(planned.Warnings, fmt.Sprintf(
				"%s: animated input, only the first frame is resized.",
				filepath.Base(inputPath),
			))
		}
		if fallback {
			planned.Warnings = append(planned.Warnings, fmt.Sprintf(
				"%s: the %s format cannot be written, saving as PNG.",
				filepath.Base(inputPath), strings.ToUpper(meta.Format),
			))
		}
		if !imagePlan.Resample {
			if imagePlan.OutputFormat == normalizeFormatName(meta.Format) {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s is already at or below the target (%dx%d); copied unchanged without resampling.",
					filepath.Base(inputPath), imagePlan.Width, imagePlan.Height,
				))
			} else {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s is already at or below the target (%dx%d); converted without resampling.",
					filepath.Base(inputPath), imagePlan.Width, imagePlan.Height,
				))
			}
		} else {
			resampled++
			if imagePlan.Upscale {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s is upscaled from %dx%d to %dx%d.",
					filepath.Base(inputPath), imagePlan.SourceWidth, imagePlan.SourceHeight, imagePlan.Width, imagePlan.Height,
				))
			}
		}
		if outputFormat == ResizeFormatPNG && parsed.options.Quality != ResizeDefaultQuality {
			qualityIgnored = true
		}

		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
		plannedImages = append(plannedImages, map[string]any{
			"inputPath":    inputPath,
			"outputPath":   outputPath,
			"sourceWidth":  imagePlan.SourceWidth,
			"sourceHeight": imagePlan.SourceHeight,
			"width":        imagePlan.Width,
			"height":       imagePlan.Height,
			"resample":     imagePlan.Resample,
			"upscale":      imagePlan.Upscale,
			"format":       outputFormat,
			"axis":         imagePlan.Axis,
		})
	}

	if resampled == 0 && len(plannedImages) > 0 {
		warnings = append(warnings, "Every image already fits the target; nothing will be resampled.")
	}
	if qualityIgnored {
		warnings = append(warnings, "Quality applies to JPEG and WebP; PNG ignores it.")
	}

	plan.Success = true
	plan.Message = resizePlanMessage(len(plannedImages))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = resizeEffectiveOptions(parsed, plannedImages)

	return plan, nil
}

// ExecutePlan resizes exactly the outputs resolved by Plan, with per-item
// results and parallel workers. It never re-plans.
func (t *ResizeTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	options := resizeOptionsFromEffective(plan.EffectiveOptions)
	plannedImages := resizePlannedImagesFromEffective(plan.EffectiveOptions)

	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError(ErrorCodeResizeInputRequired, "Choose at least one image to resize.", nil)
	}

	items := make([]models.JobResultItem, total)
	completed := make([]bool, total)
	progress := newParallelProgress(total, onProgress)

	runErr := utils.ParallelForIndex(ctx, total, utils.ParallelWorkerCount(), func(ctx context.Context, index int) error {
		planned := plan.Outputs[index]
		imagePlan, found := plannedImages[resizeOutputKey(planned.InputPath, planned.OutputPath)]

		if !found {
			items[index] = resizePlaceholderItem(planned)
			completed[index] = true
			progress.itemCompleted()
			return nil
		}

		resizePlan := ResizePlan{
			SourceWidth:  imagePlan.sourceWidth,
			SourceHeight: imagePlan.sourceHeight,
			Width:        imagePlan.width,
			Height:       imagePlan.height,
			Resample:     imagePlan.resample,
			Upscale:      imagePlan.upscale,
			OutputFormat: imagePlan.format,
			Axis:         imagePlan.axis,
		}

		execErr := ResizeImageToPath(ctx, planned.InputPath, planned.OutputPath, resizePlan, options)
		if execErr != nil {
			items[index] = imageFailureItem(planned.InputPath, planned.OutputPath, resizeExecutionJobError(ctx, execErr))
		} else {
			items[index] = models.JobResultItem{
				InputPath:   planned.InputPath,
				OutputPath:  planned.OutputPath,
				Outputs:     []string{planned.OutputPath},
				OutputCount: 1,
				Success:     true,
				Message:     resizeSuccessMessage(resizePlan),
				Details: map[string]any{
					"sourceWidth":  resizePlan.SourceWidth,
					"sourceHeight": resizePlan.SourceHeight,
					"width":        resizePlan.Width,
					"height":       resizePlan.Height,
					"format":       resizePlan.OutputFormat,
					"resampled":    resizePlan.Resample,
					"upscaled":     resizePlan.Upscale,
				},
			}
		}
		completed[index] = true
		progress.itemCompleted()

		return nil
	})

	if batchRunCancelled(ctx, runErr) {
		return collectCompletedItems(items, completed), models.NewCanonicalJobError(
			ErrorCodeResizeCancelled,
			"Resize was cancelled.",
			nil,
		)
	}

	return items, firstFailedItemError(items)
}

// resizePlaceholderItem reports an input the plan could not read. A file that
// became readable since planning cannot be executed against the stored plan,
// so it asks for a new plan instead of guessing dimensions.
func resizePlaceholderItem(planned models.PlannedOutput) models.JobResultItem {
	if _, err := readPlanImageMeta(planned.InputPath); err != nil {
		return imageFailureItem(planned.InputPath, "", models.NewCanonicalJobError(
			ErrorCodeResizeInputNotFound,
			fmt.Sprintf("%s could not be read.", filepath.Base(planned.InputPath)),
			map[string]any{"inputPath": planned.InputPath},
		))
	}

	return imageFailureItem(planned.InputPath, "", models.NewCanonicalJobError(
		ErrorCodeResizePlanMismatch,
		fmt.Sprintf("%s can be read now but the plan has no dimensions for it; plan the job again.", filepath.Base(planned.InputPath)),
		map[string]any{"inputPath": planned.InputPath},
	))
}

func resizeOutputKey(inputPath, outputPath string) string {
	return inputPath + "\x00" + outputPath
}

func resizeExecutionJobError(ctx context.Context, err *ResizeError) *models.JobError {
	if err == nil {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		return models.NewCanonicalJobError(ErrorCodeResizeCancelled, fmt.Errorf(OperationCancelledMsg, ctx.Err()).Error(), nil)
	}
	if err.Code == ErrorCodeResizeCancelled {
		return models.NewCanonicalJobError(ErrorCodeResizeCancelled, err.Message, err.Details)
	}

	return models.NewCanonicalJobError(err.Code, err.Message, resizeErrorDetails(err))
}

func resizeErrorDetails(err *ResizeError) map[string]any {
	details := make(map[string]any, len(err.Details)+1)
	for key, value := range err.Details {
		details[key] = value
	}
	if err.Cause != nil {
		reason := strings.TrimSpace(err.Cause.Error())
		if runes := []rune(reason); len(runes) > 200 {
			reason = string(runes[:200]) + "..."
		}
		details["reason"] = reason
	}

	return details
}

func resizeJobError(err *ResizeError) *models.JobError {
	if err == nil {
		return nil
	}

	return models.NewCanonicalJobError(err.Code, err.Message, resizeErrorDetails(err))
}

func resizeSuccessMessage(plan ResizePlan) string {
	if !plan.Resample {
		return fmt.Sprintf("%dx%d, no resampling needed", plan.Width, plan.Height)
	}

	return fmt.Sprintf("%dx%d → %dx%d", plan.SourceWidth, plan.SourceHeight, plan.Width, plan.Height)
}

// parseResizeRequest validates the request shape and every option before any
// file is read.
func parseResizeRequest(req models.JobRequest) (resizeRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return resizeRequest{}, models.NewCanonicalJobError(ErrorCodeResizeModeInvalid, "mode must be single or batch", nil)
	}
	if len(req.InputPaths) == 0 {
		return resizeRequest{}, models.NewCanonicalJobError(ErrorCodeResizeInputRequired, "Choose at least one image to resize.", nil)
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return resizeRequest{}, models.NewCanonicalJobError(ErrorCodeResizeInputRequired, "single mode requires exactly one input", nil)
	}
	if len(req.InputPaths) > resizeMaxInputs {
		return resizeRequest{}, models.NewCanonicalJobError(
			ErrorCodeResizeInputLimit,
			fmt.Sprintf("At most %d images can be resized per job.", resizeMaxInputs),
			map[string]any{"count": len(req.InputPaths), "limit": resizeMaxInputs},
		)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return resizeRequest{}, models.NewCanonicalJobError(ErrorCodeResizeInputRequired, "inputPaths contains an empty entry", nil)
		}
		if inputErr := validateResizeInputPath(trimmed); inputErr != nil {
			return resizeRequest{}, inputErr
		}
		inputPaths = append(inputPaths, trimmed)
	}

	options, optionErr := resizeOptionsFromRequest(req.Options)
	if optionErr != nil {
		return resizeRequest{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, resizeOptionOutputDir)
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return resizeRequest{
		mode:       mode,
		inputPaths: inputPaths,
		outputDir:  outputDir,
		options:    options,
	}, nil
}

func resizeOptionsFromRequest(raw map[string]any) (ResizeOptions, *models.JobError) {
	options := ResizeOptions{
		Mode:          convertOptionString(raw, resizeOptionMode),
		Fit:           convertOptionString(raw, resizeOptionFit),
		Format:        convertOptionString(raw, resizeOptionFormat),
		Quality:       ResizeDefaultQuality,
		AVIFQuality:   AVIFDefaultQuality,
		AVIFSpeed:     AVIFDefaultSpeed,
		AllowUpscale:  false,
		StripMetadata: true,
	}

	if supportErr := CheckOutputFormatSupport(options.Format); supportErr != nil {
		return ResizeOptions{}, supportErr
	}

	for _, field := range []struct {
		key  string
		code string
		set  func(int)
	}{
		{key: resizeOptionLongestEdge, code: ErrorCodeResizeLongestEdgeBad, set: func(value int) { options.LongestEdge = value }},
		{key: resizeOptionWidth, code: ErrorCodeResizeWidthBad, set: func(value int) { options.Width = value }},
		{key: resizeOptionHeight, code: ErrorCodeResizeHeightBad, set: func(value int) { options.Height = value }},
		{key: resizeOptionPercent, code: ErrorCodeResizePercentBad, set: func(value int) { options.Percent = value }},
		{key: resizeOptionQuality, code: ErrorCodeResizeQualityInvalid, set: func(value int) { options.Quality = value }},
		{key: "avifQuality", code: ErrorCodeResizeQualityInvalid, set: func(value int) { options.AVIFQuality = value }},
		{key: "avifSpeed", code: ErrorCodeResizeQualityInvalid, set: func(value int) { options.AVIFSpeed = value }},
	} {
		value, supplied, valueErr := resizeOptionalInt(raw, field.key, field.code)
		if valueErr != nil {
			return ResizeOptions{}, valueErr
		}
		if supplied {
			field.set(value)
		}
	}

	if optionSupplied(raw, resizeOptionAllowUpscale) {
		value, ok := boolOption(raw, resizeOptionAllowUpscale)
		if !ok {
			return ResizeOptions{}, models.NewCanonicalJobError(ErrorCodeResizeOptionInvalid, "options.allowUpscale must be a boolean", nil)
		}
		options.AllowUpscale = value
	}

	if optionSupplied(raw, resizeOptionMetadata) {
		switch strings.ToLower(convertOptionString(raw, resizeOptionMetadata)) {
		case ResizeMetadataStrip:
			options.StripMetadata = true
		case ResizeMetadataPreserve:
			options.StripMetadata = false
		default:
			return ResizeOptions{}, models.NewCanonicalJobError(
				ErrorCodeResizeMetadataInvalid,
				"options.metadata must be strip or preserve",
				nil,
			)
		}
	}

	normalized, normalizeErr := NormalizeResizeOptions(options)
	if normalizeErr != nil {
		return ResizeOptions{}, resizeJobError(normalizeErr)
	}

	return normalized, nil
}

// resizeOptionalInt reads an optional integer option and rejects fractions and
// wrong types instead of coercing them.
func resizeOptionalInt(raw map[string]any, key, code string) (int, bool, *models.JobError) {
	if !optionSupplied(raw, key) {
		return 0, false, nil
	}

	if floatValue, isFloat := raw[key].(float64); isFloat && floatValue != math.Trunc(floatValue) {
		return 0, true, models.NewCanonicalJobError(code, fmt.Sprintf("options.%s must be a whole number", key), nil)
	}

	value, ok := numericOption(raw, key)
	if !ok {
		return 0, true, models.NewCanonicalJobError(code, fmt.Sprintf("options.%s must be a number", key), nil)
	}

	return value, true, nil
}

func validateResizeInputPath(inputPath string) *models.JobError {
	info, statErr := os.Stat(inputPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return models.NewCanonicalJobError(
				ErrorCodeResizeInputNotFound,
				fmt.Sprintf("%s was not found.", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		return models.NewCanonicalJobError(
			ErrorCodeResizeInputNotFound,
			fmt.Sprintf("%s cannot be read.", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if info.IsDir() {
		return models.NewCanonicalJobError(
			ErrorCodeResizeInputUnsupported,
			fmt.Sprintf("%s is a folder, not an image.", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(inputPath), "."))
	if supportErr := CheckInputFormatSupport(extension); supportErr != nil {
		return supportErr
	}
	if !compressSupportsInputExtension(extension) {
		return models.NewCanonicalJobError(
			ErrorCodeResizeInputUnsupported,
			fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(inputPath), strings.Join(extendedImageInputExtensions, ", ")),
			map[string]any{"inputPath": inputPath, "extension": extension},
		)
	}

	return nil
}

func resizeOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" || stem == "." {
		stem = "image"
	}

	return stem + resizeOutputSuffix
}

func resizePlanMessage(count int) string {
	if count == 1 {
		return "Ready to resize 1 image."
	}
	if count == 0 {
		return "No images could be planned; the selected files will be reported as failed."
	}

	return fmt.Sprintf("Ready to resize %d images.", count)
}

func resizeEffectiveOptions(parsed resizeRequest, plannedImages []map[string]any) map[string]any {
	effective := map[string]any{
		resizeOptionMode:          parsed.options.Mode,
		resizeOptionFit:           parsed.options.Fit,
		resizeOptionAllowUpscale:  parsed.options.AllowUpscale,
		resizeOptionFormat:        parsed.options.Format,
		resizeOptionQuality:       parsed.options.Quality,
		resizeOptionMetadata:      ResizeMetadataStrip,
		resizeOptionPlannedImages: plannedImages,
	}
	if normalizeFormatName(parsed.options.Format) == ResizeFormatAVIF {
		effective["avifQuality"] = parsed.options.AVIFQuality
		effective["avifSpeed"] = parsed.options.AVIFSpeed
	}
	if !parsed.options.StripMetadata {
		effective[resizeOptionMetadata] = ResizeMetadataPreserve
	}
	switch parsed.options.Mode {
	case ResizeModeLongestEdge:
		effective[resizeOptionLongestEdge] = parsed.options.LongestEdge
	case ResizeModePercent:
		effective[resizeOptionPercent] = parsed.options.Percent
	case ResizeModeExact:
		effective[resizeOptionWidth] = parsed.options.Width
		effective[resizeOptionHeight] = parsed.options.Height
	}
	if parsed.outputDir != "" {
		effective[resizeOptionOutputDir] = parsed.outputDir
	}

	return effective
}

// resizeOptionsFromEffective rebuilds the normalized options from the plan. The
// plan is the contract, so a retry subset uses exactly what was promised.
func resizeOptionsFromEffective(effective map[string]any) ResizeOptions {
	options := ResizeOptions{
		Mode:          convertOptionString(effective, resizeOptionMode),
		Fit:           convertOptionString(effective, resizeOptionFit),
		Format:        convertOptionString(effective, resizeOptionFormat),
		Quality:       ResizeDefaultQuality,
		AllowUpscale:  boolOptionValue(effective, resizeOptionAllowUpscale),
		StripMetadata: convertOptionString(effective, resizeOptionMetadata) != ResizeMetadataPreserve,
	}
	if value, ok := numericOption(effective, resizeOptionLongestEdge); ok {
		options.LongestEdge = value
	}
	if value, ok := numericOption(effective, resizeOptionWidth); ok {
		options.Width = value
	}
	if value, ok := numericOption(effective, resizeOptionHeight); ok {
		options.Height = value
	}
	if value, ok := numericOption(effective, resizeOptionPercent); ok {
		options.Percent = value
	}
	if value, ok := numericOption(effective, resizeOptionQuality); ok {
		options.Quality = value
	}

	return options
}

// resizePlannedImagesFromEffective reads the per-output size map. Values survive
// as ints for a live job and as floats after a JSON round-trip.
func resizePlannedImagesFromEffective(effective map[string]any) map[string]resizePlannedImage {
	planned := make(map[string]resizePlannedImage)
	raw, exists := effective[resizeOptionPlannedImages]
	if !exists || raw == nil {
		return planned
	}

	var entries []any
	switch typed := raw.(type) {
	case []map[string]any:
		entries = make([]any, 0, len(typed))
		for _, entry := range typed {
			entries = append(entries, entry)
		}
	case []any:
		entries = typed
	default:
		return planned
	}

	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		inputPath, inputOK := entry["inputPath"].(string)
		outputPath, outputOK := entry["outputPath"].(string)
		if !inputOK || !outputOK || inputPath == "" || outputPath == "" {
			continue
		}
		format, _ := entry["format"].(string)
		axis, _ := entry["axis"].(string)
		planned[resizeOutputKey(inputPath, outputPath)] = resizePlannedImage{
			inputPath:    inputPath,
			outputPath:   outputPath,
			sourceWidth:  resizeEffectiveInt(entry["sourceWidth"]),
			sourceHeight: resizeEffectiveInt(entry["sourceHeight"]),
			width:        resizeEffectiveInt(entry["width"]),
			height:       resizeEffectiveInt(entry["height"]),
			resample:     resizeEffectiveBool(entry["resample"]),
			upscale:      resizeEffectiveBool(entry["upscale"]),
			format:       format,
			axis:         axis,
		}
	}

	return planned
}

func resizeEffectiveInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	default:
		return 0
	}
}

func resizeEffectiveBool(value any) bool {
	flag, _ := value.(bool)

	return flag
}
