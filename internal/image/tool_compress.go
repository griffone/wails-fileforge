package image

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/utils"

	"github.com/h2non/bimg"
)

const ToolIDImageCompress = "tool.image.compress"

const compressAnimatedWarning = "animated input: only the first frame is compressed"

const compressPNGQualityWarning = "quality applies to JPEG, WebP and AVIF; PNG uses palette quantisation"

type CompressTool struct{}

type compressRequest struct {
	mode            string
	inputPaths      []string
	outputPath      string
	outputDir       string
	targetSizeBytes int64
	format          string
	allowDownscale  bool
	maxDimension    int
	quality         int
	avifQuality     int
	hasAVIFQuality  bool
	stripMetadata   bool
	avifSpeed       int
	backgroundHex   string
}

type preparedCompress struct {
	inputPath       string
	outputPath      string
	outputFmt       string
	targetSizeBytes int64
	allowDownscale  bool
	maxDimension    int
	quality         int
	stripMetadata   bool
	avifSpeed       int
	background      *bimg.Color
}

// compressExecution carries the encoder result plus the original size needed
// for the user-facing size report.
type compressExecution struct {
	inputBytes int64
	outcome    CompressOutcome
}

func NewCompressTool() *CompressTool {
	return &CompressTool{}
}

func (t *CompressTool) ID() string {
	return ToolIDImageCompress
}

func (t *CompressTool) Capability() string {
	return ToolIDImageCompress
}

func (t *CompressTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Image Compressor",
		Description:      "Compress images to a target file size with quality search and optional downscaling",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  append([]string(nil), extendedImageInputExtensions...),
		OutputExtensions: []string{"jpeg", "png", "webp", "avif"},
		RuntimeDeps:      []string{"libvips"},
		Tags:             []string{"image", "compress", "target-size"},
	}
}

func (t *CompressTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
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
			Reason:  "This libvips build is missing: " + strings.Join(missing, ", ") + ". JPEG, PNG and WebP still work. Rebuild with libheif and an AV1 encoder, or check Settings → Tools & Models.",
		}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *CompressTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one collision-safe <stem>_compressed.<ext> destination per
// input and validates the compression options without encoding anything. An
// explicit options.outputPath keeps the single request contract: it must differ
// from the input and the target must not exist yet.
func (t *CompressTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	parsed, parseErr := parseCompressRequest(req)
	if parseErr != nil {
		return planFailure(models.PlanJobResponse{Outputs: []models.PlannedOutput{}}, parseErr)
	}

	return planParsedCompressRequest(parsed)
}

func planParsedCompressRequest(parsed compressRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	formats := make([]string, 0, len(parsed.inputPaths))
	inputWarnings := make([]string, 0)
	for _, inputPath := range parsed.inputPaths {
		if inputErr := validateCompressInputPath(inputPath); inputErr != nil {
			return planFailure(plan, inputErr)
		}
		outputFormat := resolveCompressOutputFormat(inputPath, parsed.format)
		formats = append(formats, outputFormat)
		if parsed.format == imageAutoFormat {
			extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(inputPath), "."))
			if warning := autoFormatFallbackWarning(extension, outputFormat); warning != "" {
				inputWarnings = append(inputWarnings, fmt.Sprintf("%s: %s", filepath.Base(inputPath), warning))
			}
		}

		if compressInputFrameCount(inputPath) > 1 {
			inputWarnings = append(inputWarnings, fmt.Sprintf("%s: %s", filepath.Base(inputPath), compressAnimatedWarning))
		}
	}

	optionWarnings := make([]string, 0, 1)
	if parsed.quality > 0 && compressFormatsUsePNG(formats) {
		optionWarnings = append(optionWarnings, compressPNGQualityWarning)
	}

	// Reserve every input path so an auto-derived output can never overwrite a
	// different input of the same batch.
	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	if parsed.mode == "single" {
		planned, planErr := planSingleCompressOutput(parsed, formats[0], used)
		if planErr != nil {
			if planned.OutputPath != "" {
				plan.Outputs = []models.PlannedOutput{planned}
			}
			return planFailure(plan, planErr)
		}

		plan.Success = true
		plan.Message = compressPlanMessage(1)
		plan.Outputs = []models.PlannedOutput{planned}
		plan.Warnings = append(append([]string{}, planned.Warnings...), inputWarnings...)
		plan.Warnings = append(plan.Warnings, optionWarnings...)
		plan.EffectiveOptions = compressEffectiveOptions(parsed, formats)

		return plan, nil
	}

	if parsed.outputDir != "" {
		if dirErr := validateCompressOutputDir(parsed.outputDir); dirErr != nil {
			return planFailure(plan, dirErr)
		}
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths))
	warnings := make([]string, 0, len(parsed.inputPaths))
	for index, inputPath := range parsed.inputPaths {
		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		planned := planAutoCompressOutput(inputPath, filepath.Clean(targetDir), formats[index], used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = compressPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = append(warnings, inputWarnings...)
	plan.Warnings = append(plan.Warnings, optionWarnings...)
	plan.EffectiveOptions = compressEffectiveOptions(parsed, formats)

	return plan, nil
}

// ExecuteSingle implements tools.SingleExecutor by delegating to the progress
// variant with a no-op callback.
func (t *CompressTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

// ExecuteSingleWithProgress resolves the plan once and executes exactly that
// plan, reporting stage level progress for the one-item job.
func (t *CompressTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req.InputPaths)

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return imageFailureItem(inputPath, plannedOutputPath(plan), planErr), planErr
	}

	if onProgress != nil {
		onProgress(models.JobProgress{Current: 0, Total: 1, Stage: models.JobStatusRunning, Message: "compressing 1/1"})
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError("IMAGE_COMPRESS_EXECUTION", "compression returned no result", nil)
	}

	return imageFailureItem(inputPath, plannedOutputPath(plan), jobErr), jobErr
}

// ExecuteBatch plans the whole request once and then executes exactly that
// plan. It never re-resolves output paths from the request.
func (t *CompressTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return nil, models.NewCanonicalJobError("IMAGE_COMPRESS_MODE_INVALID", "mode must be single or batch", nil)
	}
	if mode != "batch" {
		return nil, models.NewCanonicalJobError("IMAGE_COMPRESS_MODE_INVALID", "mode must be batch", nil)
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan compresses exactly the outputs resolved by Plan. Options come from
// the plan's effective values, so a reduced retry plan only processes the
// failed items. Results keep plan order.
func (t *CompressTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(plan.Outputs)

	// Resolve every prepared item sequentially; execution is what runs in
	// parallel.
	preparedItems := make([]preparedCompress, total)
	for index, planned := range plan.Outputs {
		preparedItems[index] = preparedCompressFromPlan(planned, plan.EffectiveOptions)
	}

	detailCode := "IMAGE_COMPRESS_BATCH_ITEM"
	if req.Mode == "single" {
		detailCode = "IMAGE_COMPRESS_EXECUTION"
	}

	items := make([]models.JobResultItem, total)
	completed := make([]bool, total)
	progress := newParallelProgress(total, onProgress)

	runErr := utils.ParallelForIndex(ctx, total, utils.ParallelWorkerCount(), func(ctx context.Context, index int) error {
		prepared := preparedItems[index]
		execution, execErr := executeCompressToPath(ctx, prepared)
		if execErr != nil {
			// A cancelled item must not be reported as a retryable batch
			// failure; the post-loop cancellation check returns the canonical
			// cancellation error instead.
			itemErr, _ := compressExecutionError(ctx, detailCode, prepared.inputPath, execErr)
			items[index] = imageFailureItem(prepared.inputPath, prepared.outputPath, itemErr)
		} else {
			items[index] = compressSuccessItem(prepared, execution)
		}
		completed[index] = true
		progress.itemCompleted()

		return nil
	})

	if batchRunCancelled(ctx, runErr) {
		return collectCompletedItems(items, completed), compressCancelledError(ctx)
	}

	return items, firstFailedItemError(items)
}

func parseCompressRequest(req models.JobRequest) (compressRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_MODE_INVALID", "mode must be single or batch", nil)
	}

	if len(req.InputPaths) == 0 {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_INPUT_REQUIRED", "Choose at least one image to compress.", nil)
	}

	if mode == "single" && len(req.InputPaths) != 1 {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_SINGLE_INPUT_COUNT", "single mode requires exactly one input", nil)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_INPUT_REQUIRED", "inputPaths contains empty item", nil)
		}
		inputPaths = append(inputPaths, trimmed)
	}

	targetSizeBytes, targetErr := compressTargetSizeOption(req.Options)
	if targetErr != nil {
		return compressRequest{}, targetErr
	}

	format, formatErr := compressRequestedFormat(req.Options)
	if formatErr != nil {
		return compressRequest{}, formatErr
	}

	allowDownscale := true
	if optionSupplied(req.Options, "allowDownscale") {
		value, ok := boolOption(req.Options, "allowDownscale")
		if !ok {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", "options.allowDownscale must be a boolean", nil)
		}
		allowDownscale = value
	}

	maxDimension, hasMaxDimension, maxErr := compressOptionalInt(req.Options, "maxDimension")
	if maxErr != nil {
		return compressRequest{}, maxErr
	}
	if hasMaxDimension && maxDimension <= 0 {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", "options.maxDimension must be greater than zero", nil)
	}

	quality, hasQuality, qualityErr := compressOptionalInt(req.Options, "quality")
	if qualityErr != nil {
		return compressRequest{}, qualityErr
	}
	avifQuality, hasAVIFQuality, avifQualityErr := compressOptionalInt(req.Options, "avifQuality")
	if avifQualityErr != nil {
		return compressRequest{}, avifQualityErr
	}
	parsedAVIFQuality := AVIFDefaultQuality
	if hasAVIFQuality {
		if avifQuality < AVIFMinQuality || avifQuality > AVIFMaxQuality {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", fmt.Sprintf("options.avifQuality must be between %d and %d", AVIFMinQuality, AVIFMaxQuality), nil)
		}
		parsedAVIFQuality = avifQuality
	}
	if format == "avif" {
		if hasAVIFQuality {
			quality, hasQuality = avifQuality, true
		}
		if !hasQuality {
			quality, hasQuality = AVIFDefaultQuality, true
		}
		if hasQuality && (quality < AVIFMinQuality || quality > AVIFMaxQuality) {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", fmt.Sprintf("options.quality must be between %d and %d for AVIF", AVIFMinQuality, AVIFMaxQuality), nil)
		}
	} else if hasQuality && (quality < 40 || quality > 100) {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", "options.quality must be between 40 and 100", nil)
	}

	avifSpeed := AVIFDefaultSpeed
	if rawSpeed, hasSpeed, speedErr := compressOptionalInt(req.Options, "avifSpeed"); speedErr != nil {
		return compressRequest{}, speedErr
	} else if hasSpeed {
		if rawSpeed < AVIFMinSpeed || rawSpeed > AVIFMaxSpeed {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", fmt.Sprintf("options.avifSpeed must be between %d and %d", AVIFMinSpeed, AVIFMaxSpeed), nil)
		}
		avifSpeed = rawSpeed
	}

	stripMetadata := true
	if optionSupplied(req.Options, "stripMetadata") {
		value, ok := boolOption(req.Options, "stripMetadata")
		if !ok {
			return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", "options.stripMetadata must be a boolean", nil)
		}
		stripMetadata = value
	}

	background, hasBackground, backgroundErr := backgroundOption(req.Options)
	if backgroundErr != nil {
		return compressRequest{}, models.NewCanonicalJobError("IMAGE_COMPRESS_BACKGROUND_INVALID", backgroundErr.Error(), nil)
	}

	var backgroundHex string
	if hasBackground {
		backgroundHex = fmt.Sprintf("#%02x%02x%02x", background.R, background.G, background.B)
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}

	return compressRequest{
		mode:            mode,
		inputPaths:      inputPaths,
		outputPath:      convertOptionString(req.Options, "outputPath"),
		outputDir:       outputDir,
		targetSizeBytes: targetSizeBytes,
		format:          format,
		allowDownscale:  allowDownscale,
		maxDimension:    maxDimension,
		quality:         quality,
		avifQuality:     parsedAVIFQuality,
		hasAVIFQuality:  hasAVIFQuality,
		stripMetadata:   stripMetadata,
		avifSpeed:       avifSpeed,
		backgroundHex:   backgroundHex,
	}, nil
}

// compressTargetSizeOption reads the required positive byte target. The numeric
// surface mirrors internal/pdf/tool_optimize.go: every signed and unsigned
// integer width, json.Number, and float32/float64 only when whole and finite.
func compressTargetSizeOption(options map[string]any) (int64, *models.JobError) {
	if !optionSupplied(options, "targetSizeBytes") {
		return 0, models.NewCanonicalJobError("IMAGE_COMPRESS_TARGET_REQUIRED", "options.targetSizeBytes is required", nil)
	}

	invalid := func() (int64, *models.JobError) {
		return 0, models.NewCanonicalJobError("IMAGE_COMPRESS_TARGET_INVALID", "options.targetSizeBytes must be a whole number of bytes greater than zero", nil)
	}

	switch value := options["targetSizeBytes"].(type) {
	case int:
		if value <= 0 {
			return invalid()
		}
		return int64(value), nil
	case int8:
		if value <= 0 {
			return invalid()
		}
		return int64(value), nil
	case int16:
		if value <= 0 {
			return invalid()
		}
		return int64(value), nil
	case int32:
		if value <= 0 {
			return invalid()
		}
		return int64(value), nil
	case int64:
		if value <= 0 {
			return invalid()
		}
		return value, nil
	case uint:
		if value == 0 {
			return invalid()
		}
		return compressFloatTargetSize(float64(value))
	case uint8:
		if value == 0 {
			return invalid()
		}
		return int64(value), nil
	case uint16:
		if value == 0 {
			return invalid()
		}
		return int64(value), nil
	case uint32:
		if value == 0 {
			return invalid()
		}
		return int64(value), nil
	case uint64:
		return compressFloatTargetSize(float64(value))
	case float32:
		return compressFloatTargetSize(float64(value))
	case float64:
		return compressFloatTargetSize(value)
	case json.Number:
		if integer, err := value.Int64(); err == nil {
			if integer <= 0 {
				return invalid()
			}
			return integer, nil
		}

		parsed, err := value.Float64()
		if err != nil {
			return invalid()
		}
		return compressFloatTargetSize(parsed)
	default:
		return invalid()
	}
}

func compressFloatTargetSize(value float64) (int64, *models.JobError) {
	invalid := func() (int64, *models.JobError) {
		return 0, models.NewCanonicalJobError("IMAGE_COMPRESS_TARGET_INVALID", "options.targetSizeBytes must be a whole number of bytes greater than zero", nil)
	}

	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return invalid()
	}
	if value > float64(math.MaxInt64) {
		return invalid()
	}
	if math.Trunc(value) != value {
		return invalid()
	}

	converted := int64(value)
	if converted <= 0 {
		return invalid()
	}

	return converted, nil
}

func compressRequestedFormat(options map[string]any) (string, *models.JobError) {
	raw, exists := options["format"]
	if !exists || raw == nil {
		return imageAutoFormat, nil
	}

	text, ok := raw.(string)
	if !ok {
		return "", models.NewCanonicalJobError("IMAGE_COMPRESS_FORMAT_INVALID", "format must be auto, jpeg, webp, png or avif", nil)
	}

	format := normalizeFormatName(text)
	switch format {
	case "":
		return imageAutoFormat, nil
	case imageAutoFormat, "original":
		return imageAutoFormat, nil
	case "jpeg", "webp", "png", "avif":
		if supportErr := CheckOutputFormatSupport(format); supportErr != nil {
			return "", supportErr
		}
		return format, nil
	case "heic", "heif":
		return "", CheckOutputFormatSupport(format)
	default:
		return "", models.NewCanonicalJobError("IMAGE_COMPRESS_FORMAT_INVALID", fmt.Sprintf("format must be auto, jpeg, webp, png or avif (got %q)", strings.TrimSpace(text)), nil)
	}
}

// compressOptionalInt reads an optional integer option. Supplied values of the
// wrong type or with a fraction are rejected so a typo never silently changes
// the encoder.
func compressOptionalInt(options map[string]any, key string) (int, bool, *models.JobError) {
	if !optionSupplied(options, key) {
		return 0, false, nil
	}

	if floatValue, isFloat := options[key].(float64); isFloat && floatValue != math.Trunc(floatValue) {
		return 0, true, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", fmt.Sprintf("options.%s must be an integer", key), nil)
	}

	value, ok := numericOption(options, key)
	if !ok {
		return 0, true, models.NewCanonicalJobError("IMAGE_COMPRESS_OPTION_INVALID", fmt.Sprintf("options.%s must be numeric", key), nil)
	}

	return value, true, nil
}

func validateCompressInputPath(inputPath string) *models.JobError {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return models.NewCanonicalJobError("IMAGE_COMPRESS_INPUT_REQUIRED", "inputPath is required", nil)
	}

	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return models.NewCanonicalJobError(
				"IMAGE_COMPRESS_INPUT_NOT_FOUND",
				fmt.Sprintf("%s was not found.", filepath.Base(trimmed)),
				map[string]any{"inputPath": trimmed},
			)
		}

		return models.NewCanonicalJobError(
			"IMAGE_COMPRESS_INPUT_NOT_FOUND",
			fmt.Sprintf("%s cannot be read.", filepath.Base(trimmed)),
			map[string]any{"inputPath": trimmed},
		)
	}

	if info.IsDir() {
		return models.NewCanonicalJobError(
			"IMAGE_COMPRESS_INPUT_UNSUPPORTED",
			fmt.Sprintf("%s is a folder, not an image.", filepath.Base(trimmed)),
			map[string]any{"inputPath": trimmed},
		)
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(trimmed), "."))
	if supportErr := CheckInputFormatSupport(extension); supportErr != nil {
		return supportErr
	}
	if !compressSupportsInputExtension(extension) {
		return models.NewCanonicalJobError(
			"IMAGE_COMPRESS_INPUT_UNSUPPORTED",
			fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(trimmed), strings.Join(extendedImageInputExtensions, ", ")),
			map[string]any{"inputPath": trimmed, "extension": extension},
		)
	}

	return nil
}

func compressSupportsInputExtension(extension string) bool {
	for _, supported := range extendedImageInputExtensions {
		if supported == extension {
			return true
		}
	}

	return false
}

// compressInputFrameCount reports the number of frames bimg would keep for the
// input. bimg v1.1.9 does not expose a page count, so animated GIFs are counted
// structurally from the plan metadata bytes. Other containers report one
// frame without reading the file.
func compressInputFrameCount(inputPath string) int {
	if normalizeFormatName(strings.TrimPrefix(filepath.Ext(inputPath), ".")) != "gif" {
		return 1
	}

	meta, err := readPlanImageMeta(inputPath)
	if err != nil {
		return 1
	}

	return meta.Frames
}

// compressGIFFrameCount walks the GIF block structure and counts image
// descriptors. It never decodes pixels and returns 0 for an unparseable stream.
func compressGIFFrameCount(data []byte) int {
	if len(data) < 13 {
		return 0
	}
	header := string(data[:6])
	if header != "GIF87a" && header != "GIF89a" {
		return 0
	}

	pos := 13
	// The logical screen descriptor flags live in the low 3 bits of the global
	// color table size; a set high bit means the table is present.
	if data[10]&0x80 != 0 {
		pos += 3 * (1 << ((data[10] & 0x07) + 1))
	}

	frames := 0
	for pos < len(data) {
		switch data[pos] {
		case 0x3B: // trailer
			return frames
		case 0x21: // extension introducer plus label
			if pos+2 > len(data) {
				return frames
			}
			next, ok := compressGIFSkipSubBlocks(data, pos+2)
			if !ok {
				return frames
			}
			pos = next
		case 0x2C: // image descriptor
			if pos+10 > len(data) {
				return frames
			}
			frames++

			flags := data[pos+9]
			pos += 10
			if flags&0x80 != 0 {
				pos += 3 * (1 << ((flags & 0x07) + 1))
			}

			// LZW minimum code size, then the image data sub-blocks.
			next, ok := compressGIFSkipSubBlocks(data, pos+1)
			if !ok {
				return frames
			}
			pos = next
		default:
			return frames
		}
	}

	return frames
}

// compressGIFSkipSubBlocks advances past a chain of length-prefixed blocks and
// returns the position after the terminating zero-length block.
func compressGIFSkipSubBlocks(data []byte, pos int) (int, bool) {
	for pos < len(data) {
		size := int(data[pos])
		pos++
		if size == 0 {
			return pos, true
		}
		pos += size
	}

	return pos, false
}

// resolveCompressOutputFormat keeps an explicit format untouched and resolves
// the auto mode per input.
func resolveCompressOutputFormat(inputPath, requested string) string {
	if requested != imageAutoFormat {
		return requested
	}

	return compressAutoFormat(inputPath)
}

// compressAutoFormat keeps JPEG, WebP and PNG as-is. Formats the tool refuses to
// write go to JPEG, or to PNG when the source carries transparency.
func compressAutoFormat(inputPath string) string {
	switch format := normalizeFormatName(strings.TrimPrefix(filepath.Ext(inputPath), ".")); format {
	case "jpeg", "webp", "png":
		return format
	case "avif":
		if CanWriteAVIF() {
			return "avif"
		}
	}
	if compressInputHasAlpha(inputPath) {
		return "png"
	}
	return "jpeg"
}

// compressInputHasAlpha reads just enough metadata to know whether the source
// has an alpha channel. A read failure leaves the format on the fallback path;
// execution reports the real error later.
func compressInputHasAlpha(inputPath string) bool {
	meta, err := readPlanImageMeta(inputPath)
	if err != nil {
		return false
	}

	return meta.Alpha
}

// planSingleCompressOutput resolves the one output of a single request.
func planSingleCompressOutput(parsed compressRequest, outputFmt string, used map[string]struct{}) (models.PlannedOutput, *models.JobError) {
	inputPath := parsed.inputPaths[0]

	if explicitOutput := strings.TrimSpace(parsed.outputPath); explicitOutput != "" {
		return planExplicitCompressOutput(inputPath, explicitOutput, outputFmt)
	}

	targetDir := strings.TrimSpace(parsed.outputDir)
	if targetDir == "" {
		targetDir = filepath.Dir(inputPath)
	}

	return planAutoCompressOutput(inputPath, filepath.Clean(targetDir), outputFmt, used), nil
}

func planExplicitCompressOutput(inputPath, explicitOutput, outputFormat string) (models.PlannedOutput, *models.JobError) {
	planned := models.PlannedOutput{
		InputPath:  inputPath,
		OutputPath: filepath.Clean(strings.TrimSpace(explicitOutput)),
		OutputKind: imageOutputKindFile,
	}

	if !compressOutputExtensionMatches(planned.OutputPath, outputFormat) {
		return planned, models.NewCanonicalJobError(
			"IMAGE_COMPRESS_OUTPUT_EXTENSION_MISMATCH",
			compressOutputExtensionMessage(planned.OutputPath, outputFormat),
			map[string]any{"outputPath": planned.OutputPath, "format": outputFormat},
		)
	}

	if fsx.SameFile(inputPath, planned.OutputPath) {
		return planned, models.NewCanonicalJobError("IMAGE_COMPRESS_OUTPUT_COLLIDES_INPUT", "output path cannot match input path", nil)
	}

	info, statErr := os.Stat(planned.OutputPath)
	switch {
	case statErr == nil:
		planned.Exists = true
		if info.IsDir() {
			return planned, models.NewCanonicalJobError(
				"IMAGE_COMPRESS_OUTPUT_DIR_INVALID",
				fmt.Sprintf("%s is a folder, not a file.", filepath.Base(planned.OutputPath)),
				map[string]any{"outputPath": planned.OutputPath},
			)
		}
		return planned, models.NewCanonicalJobError(
			"IMAGE_COMPRESS_OUTPUT_EXISTS",
			fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(planned.OutputPath)),
			map[string]any{"outputPath": planned.OutputPath},
		)
	case !errors.Is(statErr, os.ErrNotExist):
		return planned, models.NewCanonicalJobError(
			"IMAGE_COMPRESS_OUTPUT_DIR_INVALID",
			fmt.Sprintf("%s cannot be accessed. Choose another location.", filepath.Base(planned.OutputPath)),
			map[string]any{"outputPath": planned.OutputPath},
		)
	}

	return planned, nil
}

// compressOutputExtensionMatches reports whether the explicit output path
// extension agrees with the encoder format. The jpg alias folds into jpeg.
func compressOutputExtensionMatches(outputPath, outputFormat string) bool {
	extension := normalizeFormatName(strings.TrimPrefix(filepath.Ext(outputPath), "."))
	return extension != "" && extension == outputFormat
}

func compressOutputExtensionMessage(outputPath, outputFormat string) string {
	expected := "." + outputFormat
	if outputFormat == "jpeg" {
		expected = ".jpg or .jpeg"
	}

	return fmt.Sprintf("%s does not match the %s output format. Use a %s file.", filepath.Base(outputPath), outputFormat, expected)
}

// planAutoCompressOutput derives a collision-safe name inside dir. It never
// writes.
func planAutoCompressOutput(inputPath, dir, outputFmt string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:  inputPath,
		OutputKind: imageOutputKindFile,
	}

	base := compressOutputBaseName(inputPath)
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, outputFmt, used)
	planned.OutputPath = outputPath

	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s already exists. Saving as %s.", base+"."+outputFmt, filepath.Base(outputPath)))
	}

	return planned
}

func compressOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "image"
	}

	return stem + "_compressed"
}

func validateCompressOutputDir(outputDir string) *models.JobError {
	info, statErr := os.Stat(outputDir)
	if statErr != nil {
		return models.NewCanonicalJobError(
			"IMAGE_COMPRESS_OUTPUT_DIR_INVALID",
			"The output folder cannot be used.",
			map[string]any{"outputDir": outputDir, "error": statErr.Error()},
		)
	}
	if !info.IsDir() {
		return models.NewCanonicalJobError(
			"IMAGE_COMPRESS_OUTPUT_DIR_INVALID",
			fmt.Sprintf("%s is not a folder.", outputDir),
			map[string]any{"outputDir": outputDir},
		)
	}

	return nil
}

func compressPlanMessage(count int) string {
	if count == 1 {
		return "Ready to compress 1 image."
	}

	return fmt.Sprintf("Ready to compress %d images.", count)
}

func compressEffectiveOptions(parsed compressRequest, formats []string) map[string]any {
	effective := map[string]any{
		"targetSizeBytes": parsed.targetSizeBytes,
		"allowDownscale":  parsed.allowDownscale,
		"stripMetadata":   parsed.stripMetadata,
	}

	if parsed.maxDimension > 0 {
		effective["maxDimension"] = parsed.maxDimension
	}
	if parsed.backgroundHex != "" {
		effective["background"] = parsed.backgroundHex
	}
	if format, ok := commonPlannedFormat(formats); ok {
		effective["format"] = format
	}

	// Every output keeps the clamped ceiling so mixed batches execute each item
	// with the requested quality. PNG ignores it and quantises through the
	// palette ladder; the plan warning explains that difference.
	effective["quality"] = compressEffectiveQuality(parsed.quality)
	if commonFormatsInclude(formats, "avif") {
		avifQuality := parsed.avifQuality
		if parsed.format == "avif" {
			// The explicit AVIF path already resolved quality as the ceiling.
			avifQuality = parsed.quality
		}
		effective["avifQuality"] = avifQuality
		effective["avifSpeed"] = parsed.avifSpeed
	}

	return effective
}

// compressEffectiveQuality reports the ceiling the encoder will actually use.
func compressEffectiveQuality(quality int) int {
	if quality <= 0 || quality > compressMaxQuality {
		return compressMaxQuality
	}

	return quality
}

func compressFormatsUsePNG(formats []string) bool {
	for _, format := range formats {
		if format == "png" {
			return true
		}
	}

	return false
}

// preparedCompressFromPlan turns a planned output into executor input without
// resolving any path again.
func preparedCompressFromPlan(planned models.PlannedOutput, effective map[string]any) preparedCompress {
	targetSizeBytes := compressInt64Option(effective, "targetSizeBytes")

	allowDownscale := true
	if value, ok := boolOption(effective, "allowDownscale"); ok {
		allowDownscale = value
	}

	stripMetadata := true
	if value, ok := boolOption(effective, "stripMetadata"); ok {
		stripMetadata = value
	}

	maxDimension, _ := numericOption(effective, "maxDimension")
	quality, _ := numericOption(effective, "quality")
	if plannedOutputFormat(planned, effective) == "avif" {
		if avifQuality, ok := numericOption(effective, "avifQuality"); ok && avifQuality >= AVIFMinQuality && avifQuality <= AVIFMaxQuality {
			quality = avifQuality
		}
	}
	avifSpeed, hasAVIFSpeed := numericOption(effective, "avifSpeed")
	if !hasAVIFSpeed {
		avifSpeed = AVIFDefaultSpeed
	}

	background, hasBackground, _ := backgroundOption(effective)
	var backgroundPtr *bimg.Color
	if hasBackground {
		color := background
		backgroundPtr = &color
	}

	return preparedCompress{
		inputPath:       planned.InputPath,
		outputPath:      planned.OutputPath,
		outputFmt:       plannedOutputFormat(planned, effective),
		targetSizeBytes: targetSizeBytes,
		allowDownscale:  allowDownscale,
		maxDimension:    maxDimension,
		quality:         quality,
		stripMetadata:   stripMetadata,
		avifSpeed:       avifSpeed,
		background:      backgroundPtr,
	}
}

func compressInt64Option(options map[string]any, key string) int64 {
	if options == nil {
		return 0
	}

	switch value := options[key].(type) {
	case int:
		return int64(value)
	case int32:
		return int64(value)
	case int64:
		return value
	case float32:
		return int64(value)
	case float64:
		return int64(value)
	default:
		return 0
	}
}

// compressCancelledError builds the canonical cancellation error. It falls back
// to context.Canceled when the context has no recorded cause.
func compressCancelledError(ctx context.Context) *models.JobError {
	var cause error = context.Canceled
	if ctx != nil && ctx.Err() != nil {
		cause = ctx.Err()
	}

	message := fmt.Errorf(OperationCancelledMsg, cause).Error()
	return models.NewCanonicalJobError("IMAGE_COMPRESS_CANCELLED", message, nil)
}

// compressExecutionError maps a failed execution to a job error. Cancellation
// wins over the generic execution/item code so the job engine reports
// CANCELLED_BY_USER, including when the last batch item is interrupted. The raw
// cause stays in Details while the message remains user-facing.
func compressExecutionError(ctx context.Context, detailCode, inputPath string, execErr error) (*models.JobError, bool) {
	if compressIsCancellation(ctx, execErr) {
		return compressCancelledError(ctx), true
	}

	details := map[string]any{"inputPath": inputPath}
	if execErr != nil {
		details["error"] = execErr.Error()
	}

	return models.NewCanonicalJobError(detailCode, "Could not compress the image.", details), false
}

func compressIsCancellation(ctx context.Context, err error) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}

	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func executeCompressToPath(ctx context.Context, prepared preparedCompress) (compressExecution, error) {
	select {
	case <-ctx.Done():
		return compressExecution{}, fmt.Errorf(OperationCancelledMsg, ctx.Err())
	default:
	}

	input, err := os.ReadFile(prepared.inputPath)
	if err != nil {
		return compressExecution{}, fmt.Errorf("read input failed: %w", err)
	}

	select {
	case <-ctx.Done():
		return compressExecution{}, fmt.Errorf(OperationCancelledMsg, ctx.Err())
	default:
	}

	output, outcome, compressErr := CompressToTargetContext(ctx, input, CompressOptions{
		TargetSizeBytes: prepared.targetSizeBytes,
		Format:          prepared.outputFmt,
		AllowDownscale:  prepared.allowDownscale,
		MaxDimension:    prepared.maxDimension,
		Quality:         prepared.quality,
		AVIFSpeed:       prepared.avifSpeed,
		StripMetadata:   prepared.stripMetadata,
		Background:      prepared.background,
	})
	if compressErr != nil {
		return compressExecution{}, fmt.Errorf("compress failed: %w", compressErr)
	}

	select {
	case <-ctx.Done():
		return compressExecution{}, fmt.Errorf(OperationCancelledMsg, ctx.Err())
	default:
	}

	if mkErr := os.MkdirAll(filepath.Dir(prepared.outputPath), 0o755); mkErr != nil {
		return compressExecution{}, fmt.Errorf("create output dir failed: %w", mkErr)
	}

	if writeErr := os.WriteFile(prepared.outputPath, output, DefaultFilePermissions); writeErr != nil {
		return compressExecution{}, fmt.Errorf("write output failed: %w", writeErr)
	}

	return compressExecution{inputBytes: int64(len(input)), outcome: outcome}, nil
}

func compressSuccessItem(prepared preparedCompress, execution compressExecution) models.JobResultItem {
	return models.JobResultItem{
		InputPath:   prepared.inputPath,
		OutputPath:  prepared.outputPath,
		Outputs:     []string{prepared.outputPath},
		OutputCount: 1,
		Success:     true,
		Message:     compressResultMessage(execution, prepared.targetSizeBytes),
	}
}

// compressResultMessage reports the honest size result: the original and final
// size, the target, and whether the goal was already met, reached or missed.
func compressResultMessage(execution compressExecution, targetSizeBytes int64) string {
	message := fmt.Sprintf(
		"%s → %s (target %s)",
		compressFormatBytes(execution.inputBytes),
		compressFormatBytes(execution.outcome.SizeBytes),
		compressFormatBytes(targetSizeBytes),
	)

	if execution.outcome.AlreadyUnderTarget {
		message += ", already under target"
	}
	if execution.outcome.MetadataPreserved {
		message += ", metadata kept (stripping would exceed the target or grow the file)"
	}
	if !execution.outcome.TargetMet {
		message += ", target not reached (best effort)"
	}

	return message
}

// compressFormatBytes renders a byte count with the largest unit that keeps the
// value below 1024, trimming a trailing zero decimal.
func compressFormatBytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}

	value := float64(size)
	unit := "KB"
	for _, candidate := range []string{"KB", "MB", "GB", "TB"} {
		value /= 1024
		unit = candidate
		if value < 1024 || candidate == "TB" {
			break
		}
	}

	text := fmt.Sprintf("%.1f %s", value, unit)
	return strings.Replace(text, ".0 ", " ", 1)
}

// commonFormatsInclude reports whether any planned output uses format.
func commonFormatsInclude(formats []string, format string) bool {
	for _, candidate := range formats {
		if candidate == format {
			return true
		}
	}

	return false
}
