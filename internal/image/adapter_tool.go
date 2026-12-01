package image

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/utils"
)

const (
	ToolIDImageConvert = "tool.image.convert"

	imageDefaultFormat  = "webp"
	imageFallbackFormat = "png"
	imageOutputKindFile = "file"
	// imageAutoFormat keeps each input's own format. The UI sends it as
	// options.format; "original" is accepted as an alias.
	imageAutoFormat = "auto"
)

var imageInputExtensions = []string{"jpg", "jpeg", "png", "gif", "webp", "bmp", "tiff", "tif"}

// extendedImageInputExtensions is the static read set for the format-reach
// tools (convert, resize, compress). The other image tools keep the base list
// until their own coverage is verified. Every extension here is advertised in
// the manifest; the runtime probe decides whether a chip is usable.
var extendedImageInputExtensions = append(append([]string{}, imageInputExtensions...), "heic", "heif", "avif")

type ImageToolAdapter struct {
	converter *ImageConverter
	// convertSingle is the conversion seam. Production always points at
	// converter.ConvertSingle; tests replace it to drive completion order.
	convertSingle func(ctx context.Context, inputPath, outputPath, format string, options map[string]any) error
}

func NewImageToolAdapter(converter *ImageConverter) *ImageToolAdapter {
	if converter == nil {
		converter = NewImageConverter()
	}

	return &ImageToolAdapter{converter: converter, convertSingle: converter.ConvertSingle}
}

func (t *ImageToolAdapter) ID() string {
	return ToolIDImageConvert
}

func (t *ImageToolAdapter) Capability() string {
	return "tool.image.convert"
}

func (t *ImageToolAdapter) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Image Converter",
		Description:      "Image conversion tool exposed through the job engine",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  append([]string(nil), extendedImageInputExtensions...),
		OutputExtensions: t.converter.SupportedFormats(),
		RuntimeDeps:      []string{"libvips"},
		Tags:             []string{"image", "convert"},
	}
}

func (t *ImageToolAdapter) RuntimeState(_ context.Context) models.ToolRuntimeState {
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
			Reason:  "This libvips build is missing: " + strings.Join(missing, ", ") + ". JPEG, PNG, WebP, GIF and TIFF still work. Rebuild with libheif and an AV1 encoder, or check Settings → Tools & Models.",
		}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ImageToolAdapter) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves every output path for the request without converting anything.
func (t *ImageToolAdapter) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if len(req.InputPaths) == 0 {
		return planFailure(plan, models.NewCanonicalJobError("IMAGE_INPUT_REQUIRED", "Choose at least one image to convert.", nil))
	}

	if req.Mode != "single" && req.Mode != "batch" {
		return planFailure(plan, models.NewCanonicalJobError("IMAGE_MODE_INVALID", "mode must be single or batch", nil))
	}

	if req.Mode == "single" && len(req.InputPaths) != 1 {
		return planFailure(plan, models.NewCanonicalJobError("IMAGE_SINGLE_INPUT_COUNT", "single mode requires exactly one input path", nil))
	}

	if _, _, backgroundErr := backgroundOption(req.Options); backgroundErr != nil {
		return planFailure(plan, models.NewCanonicalJobError("IMAGE_BACKGROUND_INVALID", backgroundErr.Error(), nil))
	}

	requestedFormat, autoFormat := t.resolveRequestedFormat(req.Options)
	if !autoFormat {
		if supportErr := CheckOutputFormatSupport(requestedFormat); supportErr != nil {
			return planFailure(plan, supportErr)
		}
		if err := t.converter.validateOutputFormat(requestedFormat); err != nil {
			return planFailure(plan, models.NewCanonicalJobError("IMAGE_FORMAT_INVALID", err.Error(), nil))
		}
	}

	outputDir, explicitOutput := t.planDestinations(req)

	// Reserve every input path so an automatically derived output can never
	// overwrite a different input of the same batch.
	used := make(map[string]struct{}, len(req.InputPaths))
	for _, inputPath := range req.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	warnings := make([]string, 0)
	for index, inputPath := range req.InputPaths {
		extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(inputPath), "."))
		if supportErr := CheckInputFormatSupport(extension); supportErr != nil {
			return planFailure(plan, supportErr)
		}

		allowExplicit := req.Mode == "single" && index == 0
		outputFormat := t.inputOutputFormat(inputPath, requestedFormat, autoFormat)
		if autoFormat {
			if warning := autoFormatFallbackWarning(extension, outputFormat); warning != "" {
				warnings = append(warnings, fmt.Sprintf("%s: %s", filepath.Base(inputPath), warning))
			}
		}
		planned, planErr := t.planOutput(inputPath, outputDir, explicitOutput, outputFormat, allowExplicit, used)
		if planErr != nil {
			if planned.OutputPath != "" {
				outputs = append(outputs, planned)
				plan.Outputs = outputs
			}
			return planFailure(plan, planErr)
		}
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = imagePlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = t.effectiveOptions(req.Options, requestedFormat, autoFormat)

	return plan, nil
}

// ExecuteSingle keeps the legacy single-executor contract by resolving the plan
// first and then running that exact plan, so it cannot drift from ExecutePlan.
func (t *ImageToolAdapter) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req.InputPaths)

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return imageFailureItem(inputPath, plannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError("IMAGE_SINGLE_EXECUTION", "conversion returned no result", nil)
	}

	return imageFailureItem(inputPath, plannedOutputPath(plan), jobErr), jobErr
}

// ExecuteBatch plans the whole request once and then executes exactly that
// plan. It never re-resolves output paths from the request.
func (t *ImageToolAdapter) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan converts exactly the outputs resolved by Plan. It never re-plans
// or re-derives output paths from req.Options, so a reduced retry plan only
// processes the failed items. Results keep plan order.
func (t *ImageToolAdapter) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError("IMAGE_INPUT_REQUIRED", "Choose at least one image to convert.", nil)
	}

	// Resolve every per-item format before any worker starts. Auto keeps each
	// planned input's own format; an explicit effective format still wins.
	plannedItems := make([]plannedConvertItem, total)
	for index, planned := range plan.Outputs {
		inputPath := planned.InputPath
		if strings.TrimSpace(inputPath) == "" && index < len(req.InputPaths) {
			inputPath = req.InputPaths[index]
		}

		format := plannedOutputFormat(planned, plan.EffectiveOptions)
		if format == "" || format == imageAutoFormat {
			format = t.inputOutputFormat(inputPath, imageAutoFormat, true)
		}

		plannedItems[index] = plannedConvertItem{
			inputPath: inputPath,
			format:    format,
			planned:   planned,
		}
	}

	detailCode := "IMAGE_BATCH_ITEM"
	cancelCode := "IMAGE_BATCH_CANCELLED"
	if req.Mode == "single" {
		detailCode = "IMAGE_SINGLE_EXECUTION"
		cancelCode = "IMAGE_SINGLE_EXECUTION"
	}

	items := make([]models.JobResultItem, total)
	completed := make([]bool, total)
	progress := newParallelProgress(total, onProgress)

	runErr := utils.ParallelForIndex(ctx, total, utils.ParallelWorkerCount(), func(ctx context.Context, index int) error {
		item := plannedItems[index]
		items[index] = t.executePlannedOutput(ctx, item.inputPath, item.planned, item.format, detailCode, req.Options)
		completed[index] = true
		progress.itemCompleted()

		return nil
	})

	if batchRunCancelled(ctx, runErr) {
		return collectCompletedItems(items, completed), models.NewCanonicalJobError(cancelCode, batchCancellationCause(ctx, runErr).Error(), nil)
	}

	return items, firstFailedItemError(items)
}

// plannedConvertItem is one planned conversion resolved for parallel execution.
type plannedConvertItem struct {
	inputPath string
	format    string
	planned   models.PlannedOutput
}

// executePlannedOutput runs one already-planned conversion. It never touches
// the planning set, so it is safe to run concurrently.
func (t *ImageToolAdapter) executePlannedOutput(ctx context.Context, inputPath string, planned models.PlannedOutput, format, detailCode string, options map[string]any) models.JobResultItem {
	if err := t.convertSingle(ctx, inputPath, planned.OutputPath, format, options); err != nil {
		jobErr := models.NewCanonicalJobError(detailCode, err.Error(), map[string]any{"inputPath": inputPath})
		return imageFailureItem(inputPath, planned.OutputPath, jobErr)
	}

	return models.JobResultItem{
		InputPath:   inputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     "conversion successful",
	}
}

// planDestinations returns the fallback output directory and the explicit
// output path from the request options.
func (t *ImageToolAdapter) planDestinations(req models.JobRequest) (string, string) {
	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}

	explicitOutput := ""
	if req.Mode == "single" {
		explicitOutput = convertOptionString(req.Options, "outputPath")
	}

	return outputDir, explicitOutput
}

// planOutput resolves one input into one planned output file. It never writes.
func (t *ImageToolAdapter) planOutput(inputPath, outputDir, explicitOutput, format string, allowExplicit bool, used map[string]struct{}) (models.PlannedOutput, *models.JobError) {
	planned := models.PlannedOutput{
		InputPath:  inputPath,
		OutputKind: imageOutputKindFile,
	}

	input := strings.TrimSpace(inputPath)
	if input == "" {
		return planned, models.NewCanonicalJobError("IMAGE_INPUT_NOT_FOUND", "Choose an image to convert.", nil)
	}

	info, err := os.Stat(input)
	if err != nil {
		return planned, imageInputAccessError(input, err)
	}

	if info.IsDir() {
		return planned, models.NewCanonicalJobError(
			"IMAGE_INPUT_UNSUPPORTED",
			fmt.Sprintf("%s is a folder, not an image.", filepath.Base(input)),
			map[string]any{"inputPath": input},
		)
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(input), "."))
	if !t.supportsInputExtension(extension) {
		return planned, models.NewCanonicalJobError(
			"IMAGE_INPUT_UNSUPPORTED",
			fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(input), strings.Join(imageInputExtensions, ", ")),
			map[string]any{"inputPath": input, "extension": extension},
		)
	}

	if allowExplicit && explicitOutput != "" {
		return t.planExplicitOutput(input, explicitOutput, planned)
	}

	targetDir := strings.TrimSpace(outputDir)
	if targetDir == "" {
		targetDir = filepath.Dir(input)
	}
	targetDir = filepath.Clean(targetDir)

	if dirErr := ensureOutputDirectory(targetDir); dirErr != nil {
		return planned, dirErr
	}

	stem := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	if strings.TrimSpace(stem) == "" {
		stem = "image"
	}

	base := stem
	sameAsInput := fsx.SameFile(filepath.Join(targetDir, fmt.Sprintf("%s.%s", stem, format)), input)
	if sameAsInput {
		base = stem + "-converted"
	}

	outputPath, adjusted := outputplan.UniqueFilePath(targetDir, base, format, used)
	planned.OutputPath = outputPath

	if sameAsInput {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("Saving as %s to keep the original image.", filepath.Base(outputPath)))
	} else if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s already exists. Saving as %s.", fmt.Sprintf("%s.%s", stem, format), filepath.Base(outputPath)))
	}

	return planned, nil
}

func (t *ImageToolAdapter) planExplicitOutput(inputPath, explicitOutput string, planned models.PlannedOutput) (models.PlannedOutput, *models.JobError) {
	outputPath := filepath.Clean(strings.TrimSpace(explicitOutput))
	planned.OutputPath = outputPath

	if fsx.SameFile(inputPath, outputPath) {
		return planned, models.NewCanonicalJobError(
			"IMAGE_OUTPUT_SAME_AS_INPUT",
			fmt.Sprintf("%s is the input file. Choose a different name.", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)
	}

	if info, err := os.Stat(outputPath); err == nil {
		planned.Exists = true
		if info.IsDir() {
			return planned, models.NewCanonicalJobError(
				"IMAGE_OUTPUT_DIR_INVALID",
				fmt.Sprintf("%s is a folder, not a file.", filepath.Base(outputPath)),
				map[string]any{"outputPath": outputPath},
			)
		}
		return planned, models.NewCanonicalJobError(
			"IMAGE_OUTPUT_EXISTS",
			fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)
	} else if !errors.Is(err, os.ErrNotExist) {
		return planned, models.NewCanonicalJobError(
			"IMAGE_OUTPUT_DIR_INVALID",
			fmt.Sprintf("%s cannot be accessed. Choose another location.", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)
	}

	if dirErr := ensureOutputDirectory(filepath.Dir(outputPath)); dirErr != nil {
		return planned, dirErr
	}

	return planned, nil
}

// resolveRequestedFormat returns the normalized output format plus whether the
// request asks to keep every input's own format.
func (t *ImageToolAdapter) resolveRequestedFormat(options map[string]any) (string, bool) {
	format := normalizeFormatName(convertOptionString(options, "format"))
	if format == "" {
		return imageDefaultFormat, false
	}

	if format == imageAutoFormat || format == "original" {
		return imageAutoFormat, true
	}

	return format, false
}

// inputOutputFormat resolves the encoder for one input. Explicit formats pass
// through untouched; auto keeps the source format when the converter can write
// it and falls back to PNG otherwise (BMP has no bimg encoder, for example).
func (t *ImageToolAdapter) inputOutputFormat(inputPath, requestedFormat string, autoFormat bool) string {
	if !autoFormat {
		return requestedFormat
	}

	if format, ok := t.converter.sourceFormat(inputPath); ok {
		if format == "avif" && !CanWriteAVIF() {
			return imageFallbackFormat
		}
		return format
	}

	return imageFallbackFormat
}

func (t *ImageToolAdapter) supportsInputExtension(extension string) bool {
	normalized := strings.ToLower(strings.TrimSpace(extension))
	for _, supported := range extendedImageInputExtensions {
		if supported == normalized {
			return true
		}
	}
	return false
}

// effectiveOptions reports the normalized request. In auto mode the effective
// format stays "auto" because each output carries its own per-input format.
func (t *ImageToolAdapter) effectiveOptions(options map[string]any, requestedFormat string, autoFormat bool) map[string]any {
	effective := map[string]any{"format": requestedFormat}
	if autoFormat {
		effective["format"] = imageAutoFormat
	}

	// longestEdge constrains only the larger side, so width/height are left
	// out of the effective options when it is also supplied.
	if longestEdge, ok := numericOption(options, "longestEdge"); ok && longestEdge > 0 {
		effective["longestEdge"] = longestEdge
	} else {
		for _, key := range []string{"width", "height"} {
			if value, ok := numericOption(options, key); ok && value > 0 {
				effective[key] = value
			}
		}
	}

	if value, ok := numericOption(options, "quality"); ok {
		effective["quality"] = value
	}

	if normalizeFormatName(requestedFormat) == "avif" && !autoFormat {
		effective["avifQuality"] = avifQualityOption(options)
		effective["avifSpeed"] = avifSpeedOption(options)
	}

	if value, ok := numericOption(options, "rotate"); ok {
		effective["rotate"] = value
	}

	for _, key := range []string{"stripMetadata", "flipH", "flipV"} {
		if value, ok := boolOption(options, key); ok {
			effective[key] = value
		}
	}

	// Report the normalized #rrggbb form so callers see exactly what the
	// converter applies when flattening transparency.
	if background, ok, err := backgroundOption(options); err == nil && ok {
		effective["background"] = fmt.Sprintf("#%02x%02x%02x", background.R, background.G, background.B)
	}

	return effective
}

func planFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Error = jobErr
	if jobErr != nil && jobErr.Message != "" {
		plan.Message = jobErr.Message
	}
	return plan, jobErr
}

func imagePlanMessage(count int) string {
	if count == 1 {
		return "Ready to convert 1 image."
	}
	return fmt.Sprintf("Ready to convert %d images.", count)
}

func imageInputAccessError(inputPath string, err error) *models.JobError {
	if errors.Is(err, os.ErrNotExist) {
		return models.NewCanonicalJobError(
			"IMAGE_INPUT_NOT_FOUND",
			fmt.Sprintf("%s was not found.", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	return models.NewCanonicalJobError(
		"IMAGE_INPUT_NOT_FOUND",
		fmt.Sprintf("%s cannot be read.", filepath.Base(inputPath)),
		map[string]any{"inputPath": inputPath},
	)
}

func ensureOutputDirectory(dir string) *models.JobError {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return models.NewCanonicalJobError(
				"IMAGE_OUTPUT_DIR_INVALID",
				fmt.Sprintf("The output folder does not exist: %s", dir),
				map[string]any{"outputDir": dir},
			)
		}
		return models.NewCanonicalJobError(
			"IMAGE_OUTPUT_DIR_INVALID",
			fmt.Sprintf("The output folder cannot be used: %s", dir),
			map[string]any{"outputDir": dir},
		)
	}

	if !info.IsDir() {
		return models.NewCanonicalJobError(
			"IMAGE_OUTPUT_DIR_INVALID",
			fmt.Sprintf("%s is not a folder.", dir),
			map[string]any{"outputDir": dir},
		)
	}

	return nil
}

func imageFailureItem(inputPath, outputPath string, jobErr *models.JobError) models.JobResultItem {
	item := models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
	if outputPath != "" {
		item.Outputs = []string{outputPath}
		item.OutputCount = 1
	}

	return item
}

// parallelProgress serializes completion progress for a parallel batch. The
// atomic counter numbers finished items; the mutex keeps the callback order
// monotonic too, so callers never observe "processed 2/3" before "processed
// 1/3" even when two workers finish at the same time.
type parallelProgress struct {
	total      int
	onProgress func(models.JobProgress)
	completed  atomic.Int64
	mu         sync.Mutex
}

func newParallelProgress(total int, onProgress func(models.JobProgress)) *parallelProgress {
	if onProgress == nil {
		return nil
	}

	return &parallelProgress{total: total, onProgress: onProgress}
}

// itemCompleted counts one finished item and emits its progress event.
func (p *parallelProgress) itemCompleted() {
	if p == nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	current := int(p.completed.Add(1))
	p.onProgress(models.JobProgress{
		Current: current,
		Total:   p.total,
		Stage:   models.JobStatusRunning,
		Message: fmt.Sprintf("processed %d/%d", current, p.total),
	})
}

// collectCompletedItems returns the results written by index in input order,
// dropping entries whose worker never ran (for example after cancellation).
// Each completed flag is written by the goroutine that owns its index, so the
// read after the workers join is race-free.
func collectCompletedItems(items []models.JobResultItem, completed []bool) []models.JobResultItem {
	collected := make([]models.JobResultItem, 0, len(items))
	for index, item := range items {
		if completed[index] {
			collected = append(collected, item)
		}
	}

	return collected
}

// firstFailedItemError returns the error of the first failed item in input
// order, matching the sequential loop semantics.
func firstFailedItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}

// batchCancellationCause returns the context error when the batch context was
// cancelled, otherwise the helper error.
func batchCancellationCause(ctx context.Context, runErr error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}

	return runErr
}

// batchRunCancelled reports whether a parallel batch must return its
// cancellation error after the workers join.
func batchRunCancelled(ctx context.Context, runErr error) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}

	return errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded)
}

func plannedOutputPath(plan models.PlanJobResponse) string {
	if len(plan.Outputs) == 0 {
		return ""
	}
	return plan.Outputs[0].OutputPath
}

func firstInputPath(inputPaths []string) string {
	if len(inputPaths) == 0 {
		return ""
	}
	return inputPaths[0]
}

func convertOptionString(options map[string]any, key string) string {
	if options == nil {
		return ""
	}

	value, ok := options[key].(string)
	if !ok {
		return ""
	}

	return strings.TrimSpace(value)
}

func numericOption(options map[string]any, key string) (int, bool) {
	if options == nil {
		return 0, false
	}

	switch value := options[key].(type) {
	case int:
		return value, true
	case int32:
		return int(value), true
	case int64:
		return int(value), true
	case float32:
		return int(value), true
	case float64:
		return int(value), true
	default:
		return 0, false
	}
}

// boolOption reads a boolean option that may arrive as a JSON bool or, from
// older callers, as a textual representation.
func boolOption(options map[string]any, key string) (bool, bool) {
	if options == nil {
		return false, false
	}

	switch value := options[key].(type) {
	case bool:
		return value, true
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return false, false
		}
		return parsed, true
	default:
		return false, false
	}
}

// boolOptionValue is boolOption for callers that do not need to know whether
// the option was supplied.
func boolOptionValue(options map[string]any, key string) bool {
	value, _ := boolOption(options, key)
	return value
}

// optionSupplied reports whether a request option was provided with a value.
func optionSupplied(options map[string]any, key string) bool {
	if options == nil {
		return false
	}

	value, ok := options[key]
	return ok && value != nil
}

// autoFormatFallbackWarning explains the only auto-format changes that matter
// for the new decode-only inputs.
func autoFormatFallbackWarning(extension, outputFormat string) string {
	switch extension {
	case "heic", "heif":
		if outputFormat != extension {
			return fmt.Sprintf("HEIC/HEIF is decode-only; saving as %s. No HEVC encoder is bundled.", strings.ToUpper(outputFormat))
		}
	case "avif":
		if outputFormat != "avif" {
			return fmt.Sprintf("AVIF output is unavailable in this libvips build; saving as %s.", strings.ToUpper(outputFormat))
		}
	}

	return ""
}

// avifQualityOption returns the documented default when the option is absent
// and rejects an out-of-range value.
func avifQualityOption(options map[string]any) int {
	value, ok := numericOption(options, "avifQuality")
	if !ok {
		return AVIFDefaultQuality
	}
	if value < AVIFMinQuality {
		return AVIFMinQuality
	}
	if value > AVIFMaxQuality {
		return AVIFMaxQuality
	}

	return value
}

// avifSpeedOption returns the documented default when the option is absent and
// rejects an out-of-range value.
func avifSpeedOption(options map[string]any) int {
	value, ok := numericOption(options, "avifSpeed")
	if !ok {
		return AVIFDefaultSpeed
	}
	if value < AVIFMinSpeed {
		return AVIFMinSpeed
	}
	if value > AVIFMaxSpeed {
		return AVIFMaxSpeed
	}

	return value
}
