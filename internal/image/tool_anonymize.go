package image

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/anonymize"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/toolchain"
)

const (
	ToolIDImageAnonymize = "tool.image.anonymize"

	imageAnonymizeOutputSuffix = "_anon"

	// imageAnonymizeMaxImages bounds one batch. The bridge runs once for the
	// whole batch, so this is a memory and expectation cap, not an argv limit.
	imageAnonymizeMaxImages = 500
)

// ImageAnonymizeRuntimeMissingReason and ImageAnonymizeModelMissingReason are
// the user-facing degraded states. Both point at the managed installer.
const (
	ImageAnonymizeRuntimeMissingReason = "The face detection pack is not installed. Open Settings and run Install / repair."
	ImageAnonymizeModelMissingReason   = "The face detection model is not installed or is incomplete. Open Settings and run Install / repair."
)

// AnonymizeTool blurs or mosaics detected faces in images. The Python runner is
// injectable so tests can drive the exact process contract without a model.
type AnonymizeTool struct {
	runner anonymize.PythonRunner
}

// imageAnonymizeRuntime is the resolved managed pack.
type imageAnonymizeRuntime struct {
	PythonPath string
	ModelPath  string
	Model      string
}

// imageAnonymizeRequest is the parsed, normalized request.
type imageAnonymizeRequest struct {
	mode       string
	inputPaths []string
	outputDir  string
	options    anonymize.ImageOptions
}

// preparedImageAnonymize is one resolved input/output pair plus the runtime and
// options captured at planning time.
type preparedImageAnonymize struct {
	inputPath  string
	outputPath string
	runtime    imageAnonymizeRuntime
	options    anonymize.ImageOptions
}

// resolveImageAnonymizeRuntime is a package variable so tests can simulate a
// missing pack without touching the real application data directory.
var resolveImageAnonymizeRuntime = func() (imageAnonymizeRuntime, *anonymize.Error) {
	dataDir, err := toolchain.DataDir()
	if err != nil {
		return imageAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: ImageAnonymizeRuntimeMissingReason,
			Cause:   err,
		}
	}

	return resolveImageAnonymizeRuntimeAt(dataDir)
}

// runImageAnonymize is the engine entry point used by the tool.
var runImageAnonymize = anonymize.AnonymizeImages

func NewAnonymizeTool() *AnonymizeTool {
	return &AnonymizeTool{}
}

// NewAnonymizeToolWithRunner injects the process runner. nil keeps the real
// exec-based runner used in production.
func NewAnonymizeToolWithRunner(runner anonymize.PythonRunner) *AnonymizeTool {
	return &AnonymizeTool{runner: runner}
}

func (t *AnonymizeTool) ID() string {
	return ToolIDImageAnonymize
}

func (t *AnonymizeTool) Capability() string {
	return ToolIDImageAnonymize
}

func (t *AnonymizeTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Anonymize Faces",
		Description:      "Blur or mosaic detected faces in images locally with a pinned ONNX model",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"jpg", "jpeg", "png", "webp", "tiff", "tif"},
		OutputExtensions: []string{"jpg", "jpeg", "png", "webp", "tiff", "tif"},
		RuntimeDeps:      []string{"onnx-face-model"},
		Tags:             []string{"image", "privacy", "face", "blur", "anonymize"},
	}
}

func (t *AnonymizeTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	if _, runtimeErr := resolveImageAnonymizeRuntime(); runtimeErr != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: runtimeErr.Message}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *AnonymizeTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

func (t *AnonymizeTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	parsed, parseErr := parseImageAnonymizeRequest(req)
	if parseErr != nil {
		plan, _ := planFailure(models.PlanJobResponse{Outputs: []models.PlannedOutput{}}, parseErr)
		return plan, parseErr
	}

	plan, _, planErr := t.planParsed(ctx, parsed)
	return plan, planErr
}

// planParsed resolves the runtime once per job and builds every planned output
// plus the executor input.
func (t *AnonymizeTool) planParsed(_ context.Context, parsed imageAnonymizeRequest) (models.PlanJobResponse, []preparedImageAnonymize, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	runtime, runtimeErr := resolveImageAnonymizeRuntime()
	if runtimeErr != nil {
		jobErr := imageAnonymizeEngineJobError(runtimeErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	targetDirs := make([]string, len(parsed.inputPaths))
	validatedDirs := make(map[string]struct{}, len(parsed.inputPaths))
	for index, inputPath := range parsed.inputPaths {
		if inputErr := anonymize.ValidateImageInput(inputPath); inputErr != nil {
			jobErr := imageAnonymizeEngineJobError(inputErr, map[string]any{"inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}

		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}
		targetDir = filepath.Clean(targetDir)
		targetDirs[index] = targetDir

		if _, checked := validatedDirs[targetDir]; checked {
			continue
		}
		validatedDirs[targetDir] = struct{}{}
		if dirErr := validateRembgOutputDir(targetDir); dirErr != nil {
			jobErr := imageAnonymizeEngineJobError(&anonymize.Error{
				Code:    anonymize.CodeOutputInvalid,
				Message: dirErr.Message,
				Cause:   dirErr.Cause,
			}, map[string]any{"outputDir": targetDir, "inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}
	}

	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths))
	prepared := make([]preparedImageAnonymize, 0, len(parsed.inputPaths))
	warnings := make([]string, 0, len(parsed.inputPaths))

	for index, inputPath := range parsed.inputPaths {
		extension := anonymize.OutputExtension(parsed.options.Format, inputPath)
		base := imageAnonymizeOutputBaseName(inputPath)
		outputPath, adjusted := outputplan.UniqueFilePath(targetDirs[index], base, extension, used)

		output := models.PlannedOutput{
			InputPath:   inputPath,
			OutputPath:  outputPath,
			OutputKind:  imageOutputKindFile,
			OutputCount: 1,
		}
		if adjusted {
			output.Adjusted = true
			output.Warnings = append(output.Warnings, fmt.Sprintf(
				"%s is already in use. Saving as %s.",
				base+"."+extension,
				filepath.Base(outputPath),
			))
		}

		outputs = append(outputs, output)
		warnings = append(warnings, output.Warnings...)
		prepared = append(prepared, preparedImageAnonymize{
			inputPath:  inputPath,
			outputPath: outputPath,
			runtime:    runtime,
			options:    parsed.options,
		})
	}

	plan.Success = true
	plan.Message = imageAnonymizePlanMessage(len(prepared))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"method":         parsed.options.Method,
		"strength":       parsed.options.Strength,
		"scoreThreshold": parsed.options.ScoreThreshold,
		"expand":         parsed.options.Expand,
		"format":         plannedAnonymizeFormat(parsed.options.Format),
	}

	return plan, prepared, nil
}

func (t *AnonymizeTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *AnonymizeTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req.InputPaths)

	parsed, parseErr := parseImageAnonymizeRequest(req)
	if parseErr != nil {
		return imageFailureItem(inputPath, "", parseErr), parseErr
	}

	plan, prepared, planErr := t.planParsed(ctx, parsed)
	if planErr != nil {
		return imageFailureItem(inputPath, plannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.executePrepared(ctx, req.Mode, prepared, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError("IMAGE_ANONYMIZE_EXECUTION", "anonymization returned no result", nil)
	}

	return imageFailureItem(inputPath, plannedOutputPath(plan), jobErr), jobErr
}

func (t *AnonymizeTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := parseImageAnonymizeRequest(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.mode != "batch" {
		return nil, models.NewCanonicalJobError("IMAGE_ANONYMIZE_MODE_INVALID", "mode must be batch", nil)
	}

	plan, prepared, planErr := t.planParsed(ctx, parsed)
	if planErr != nil {
		return nil, planErr
	}
	_ = plan

	return t.executePrepared(ctx, req.Mode, prepared, onProgress)
}

// ExecutePlan anonymizes exactly the outputs resolved by Plan. The runtime is
// resolved once and the bridge runs once for the whole plan, so a reduced retry
// plan only processes the failed items.
func (t *AnonymizeTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := parseImageAnonymizeRequest(req)
	if parseErr != nil {
		return nil, parseErr
	}

	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "Choose at least one image to process.", nil)
	}

	runtime, runtimeErr := resolveImageAnonymizeRuntime()
	if runtimeErr != nil {
		return nil, imageAnonymizeEngineJobError(runtimeErr, nil)
	}

	options := parsed.options
	if value, ok := plan.EffectiveOptions["method"].(string); ok {
		options.Method = value
	}
	if value, ok := plan.EffectiveOptions["strength"].(float64); ok {
		options.Strength = int(value)
	}
	if value, ok := plan.EffectiveOptions["scoreThreshold"].(float64); ok {
		options.ScoreThreshold = value
	}
	if value, ok := plan.EffectiveOptions["expand"].(float64); ok {
		options.Expand = value
	}
	if value, ok := plan.EffectiveOptions["format"].(string); ok {
		options.Format = normalizePlannedAnonymizeFormat(value)
	}

	prepared := make([]preparedImageAnonymize, total)
	for index, planned := range plan.Outputs {
		prepared[index] = preparedImageAnonymize{
			inputPath:  planned.InputPath,
			outputPath: planned.OutputPath,
			runtime:    runtime,
			options:    options,
		}
	}

	return t.executePrepared(ctx, req.Mode, prepared, onProgress)
}

// executePrepared runs one bridge process for the prepared items and maps its
// outcomes, progress, cancellation and per-item failures.
func (t *AnonymizeTool) executePrepared(ctx context.Context, mode string, prepared []preparedImageAnonymize, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if len(prepared) == 0 {
		return nil, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "Choose at least one image to process.", nil)
	}

	items := make([]anonymize.ImageItem, len(prepared))
	for index, item := range prepared {
		items[index] = anonymize.ImageItem{InputPath: item.inputPath, OutputPath: item.outputPath}
	}

	outcomes, execErr := runImageAnonymize(
		ctx,
		t.runner,
		prepared[0].runtime.PythonPath,
		prepared[0].runtime.ModelPath,
		"",
		items,
		prepared[0].options,
		func(current, total int) {
			if onProgress == nil {
				return
			}
			onProgress(models.JobProgress{
				Current: current,
				Total:   total,
				Stage:   models.JobStatusRunning,
				Message: fmt.Sprintf("processed %d/%d", current, total),
			})
		},
	)

	if imageAnonymizeIsCancellation(execErr) {
		cancelled := imageAnonymizeCancelledJobError(ctx, execErr)
		results := make([]models.JobResultItem, 0, len(prepared))
		for _, item := range prepared {
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, cancelled))
		}

		return results, cancelled
	}

	outcomeByPath := make(map[string]anonymize.ImageOutcome, len(outcomes))
	for _, outcome := range outcomes {
		outcomeByPath[rembgPathKey(outcome.OutputPath)] = outcome
	}

	failures := make(map[int]anonymize.ItemFailure)
	var engineErr *anonymize.Error
	if execErr != nil {
		errors.As(execErr, &engineErr)
	}
	var failureDetails map[string]any
	if engineErr != nil {
		failureDetails = engineErr.Details
		for _, failure := range engineErr.Failures {
			failures[failure.Index] = failure
		}
	}

	results := make([]models.JobResultItem, 0, len(prepared))
	var firstErr *models.JobError
	for index, item := range prepared {
		if failure, failed := failures[index]; failed {
			jobErr := imageAnonymizeFailureJobError(failure, item.inputPath, item.outputPath, failureDetails)
			if firstErr == nil {
				firstErr = jobErr
			}
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
			continue
		}

		if outcome, ok := outcomeByPath[rembgPathKey(item.outputPath)]; ok {
			results = append(results, imageAnonymizeSuccessItem(item, outcome))
			continue
		}

		jobErr := imageAnonymizeEngineJobError(&anonymize.Error{
			Code:    anonymize.CodeProcessFailed,
			Message: fmt.Sprintf("The face detection engine produced no result for %s.", filepath.Base(item.inputPath)),
			Cause:   execErr,
		}, map[string]any{"inputPath": item.inputPath, "outputPath": item.outputPath})
		if firstErr == nil {
			firstErr = jobErr
		}
		results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
	}

	return results, firstErr
}

func parseImageAnonymizeRequest(req models.JobRequest) (imageAnonymizeRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return imageAnonymizeRequest{}, models.NewCanonicalJobError("IMAGE_ANONYMIZE_MODE_INVALID", "mode must be single or batch", nil)
	}
	if len(req.InputPaths) == 0 {
		return imageAnonymizeRequest{}, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "Choose at least one image to process.", nil)
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return imageAnonymizeRequest{}, models.NewCanonicalJobError("IMAGE_ANONYMIZE_SINGLE_INPUT_INVALID", "single mode requires exactly one input", nil)
	}
	if len(req.InputPaths) > imageAnonymizeMaxImages {
		return imageAnonymizeRequest{}, models.NewCanonicalJobError(
			anonymize.CodeInvalidInput,
			fmt.Sprintf("Process at most %d images at a time.", imageAnonymizeMaxImages),
			map[string]any{"count": len(req.InputPaths), "maxImages": imageAnonymizeMaxImages},
		)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return imageAnonymizeRequest{}, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "inputPaths contains empty item", nil)
		}
		inputPaths = append(inputPaths, trimmed)
	}

	options, optionErr := parseImageAnonymizeOptions(req.Options)
	if optionErr != nil {
		return imageAnonymizeRequest{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}

	return imageAnonymizeRequest{
		mode:       mode,
		inputPaths: inputPaths,
		outputDir:  outputDir,
		options:    options,
	}, nil
}

// parseImageAnonymizeOptions validates the shared option surface. Omitted
// values select the documented defaults.
func parseImageAnonymizeOptions(options map[string]any) (anonymize.ImageOptions, *models.JobError) {
	method, _ := options["method"].(string)
	strength, strengthErr := anonymizeOptionInt(options, "strength")
	if strengthErr != nil {
		return anonymize.ImageOptions{}, strengthErr
	}
	scoreThreshold, thresholdErr := anonymizeOptionFloat(options, "scoreThreshold")
	if thresholdErr != nil {
		return anonymize.ImageOptions{}, thresholdErr
	}
	expand, expandErr := anonymizeOptionFloat(options, "expand")
	if expandErr != nil {
		return anonymize.ImageOptions{}, expandErr
	}
	if !optionSupplied(options, "expand") {
		expand = 0.15
	}
	format, _ := options["format"].(string)

	normalized, normalizeErr := anonymize.NormalizeImageOptions(anonymize.ImageOptions{
		Method:         method,
		Strength:       strength,
		ScoreThreshold: scoreThreshold,
		Expand:         expand,
		Format:         format,
	})
	if normalizeErr != nil {
		return anonymize.ImageOptions{}, imageAnonymizeEngineJobError(normalizeErr, nil)
	}

	return normalized, nil
}

func anonymizeOptionInt(options map[string]any, key string) (int, *models.JobError) {
	if !optionSupplied(options, key) {
		return 0, nil
	}

	switch value := options[key].(type) {
	case float64:
		return int(value), nil
	case float32:
		return int(value), nil
	case int:
		return value, nil
	case int32:
		return int(value), nil
	case int64:
		return int(value), nil
	default:
		return 0, models.NewCanonicalJobError(anonymize.CodeInvalidOption, fmt.Sprintf("options.%s must be numeric", key), nil)
	}
}

func anonymizeOptionFloat(options map[string]any, key string) (float64, *models.JobError) {
	if !optionSupplied(options, key) {
		return 0, nil
	}

	switch value := options[key].(type) {
	case float64:
		return value, nil
	case float32:
		return float64(value), nil
	case int:
		return float64(value), nil
	case int32:
		return float64(value), nil
	case int64:
		return float64(value), nil
	default:
		return 0, models.NewCanonicalJobError(anonymize.CodeInvalidOption, fmt.Sprintf("options.%s must be numeric", key), nil)
	}
}

// resolveImageAnonymizeRuntimeAt resolves the managed pack inside one data
// directory. It only stats files; it never starts Python.
func resolveImageAnonymizeRuntimeAt(dataDir string) (imageAnonymizeRuntime, *anonymize.Error) {
	pythonPath, pythonOK := toolchain.ManagedAnonymizePythonPath(dataDir)
	if !pythonOK {
		return imageAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: ImageAnonymizeRuntimeMissingReason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	spec := toolchain.DefaultFaceModelSpec()
	modelPath, modelOK := toolchain.ManagedAnonymizeModelPath(dataDir)
	if !modelOK {
		return imageAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeModelUnavailable,
			Message: ImageAnonymizeModelMissingReason,
			Details: map[string]any{"model": spec.FileName, "modelPath": modelPath},
		}
	}

	if ready, reason := toolchain.ManagedAnonymizeRuntimeState(dataDir); !ready {
		return imageAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: reason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	return imageAnonymizeRuntime{
		PythonPath: pythonPath,
		ModelPath:  modelPath,
		Model:      spec.FileName,
	}, nil
}

func imageAnonymizeOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "image"
	}

	return stem + imageAnonymizeOutputSuffix
}

func imageAnonymizePlanMessage(count int) string {
	if count == 1 {
		return "Ready to anonymize faces in 1 image."
	}

	return fmt.Sprintf("Ready to anonymize faces in %d images.", count)
}

func plannedAnonymizeFormat(format string) string {
	if strings.TrimSpace(format) == "" {
		return "keep"
	}

	return format
}

func normalizePlannedAnonymizeFormat(value string) string {
	if strings.TrimSpace(value) == "keep" {
		return ""
	}

	return value
}

func imageAnonymizeSuccessItem(item preparedImageAnonymize, outcome anonymize.ImageOutcome) models.JobResultItem {
	return models.JobResultItem{
		InputPath:   item.inputPath,
		OutputPath:  outcome.OutputPath,
		Outputs:     []string{outcome.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     imageAnonymizeResultMessage(outcome),
		Details: map[string]any{
			"faces":  outcome.Faces,
			"width":  outcome.Width,
			"height": outcome.Height,
			"method": outcome.Method,
		},
	}
}

// imageAnonymizeResultMessage reports exactly what was produced. It never
// claims the output is anonymous.
func imageAnonymizeResultMessage(outcome anonymize.ImageOutcome) string {
	if outcome.Faces == 0 {
		return fmt.Sprintf("No faces detected; the image was saved unchanged (%d×%d).", outcome.Width, outcome.Height)
	}

	verb := "blurred"
	if outcome.Method == anonymize.MethodMosaic {
		verb = "mosaicked"
	}

	return fmt.Sprintf("%d %s %s, %d×%d", outcome.Faces, imageAnonymizeFaceWord(outcome.Faces), verb, outcome.Width, outcome.Height)
}

func imageAnonymizeFaceWord(count int) string {
	if count == 1 {
		return "face"
	}

	return "faces"
}

// imageAnonymizeEngineJobError maps a typed engine failure to a canonical job
// error. The engine message stays user-facing; the raw cause only reaches
// Details.
func imageAnonymizeEngineJobError(anonymizeErr *anonymize.Error, extraDetails map[string]any) *models.JobError {
	if anonymizeErr == nil {
		return nil
	}

	details := make(map[string]any, len(extraDetails)+2)
	for key, value := range extraDetails {
		details[key] = value
	}
	for key, value := range anonymizeErr.Details {
		details[key] = value
	}
	if anonymizeErr.Cause != nil {
		details["error"] = anonymizeErr.Cause.Error()
	}

	switch anonymizeErr.Code {
	case anonymize.CodeRuntimeUnavailable, anonymize.CodeModelUnavailable:
		return models.NewJobError(models.ErrorCodeRuntimeDepMissing, anonymizeErr.Code, anonymizeErr.Message, details)
	case anonymize.CodeInputUnsupported:
		return models.NewJobError(models.ErrorCodeUnsupportedFormat, anonymizeErr.Code, anonymizeErr.Message, details)
	case anonymize.CodeCancelled:
		return models.NewJobError(models.ErrorCodeCancelledByUser, anonymizeErr.Code, anonymizeErr.Message, details)
	case anonymize.CodeInvalidInput,
		anonymize.CodeInputNotFound,
		anonymize.CodeInvalidOption,
		anonymize.CodeOutputInvalid,
		anonymize.CodeOutputExists:
		return models.NewJobError(models.ErrorCodeValidationInvalidInput, anonymizeErr.Code, anonymizeErr.Message, details)
	default:
		return models.NewJobError(models.ErrorCodeExecIOTransient, anonymizeErr.Code, anonymizeErr.Message, details)
	}
}

func imageAnonymizeFailureJobError(failure anonymize.ItemFailure, inputPath, outputPath string, extraDetails map[string]any) *models.JobError {
	if strings.TrimSpace(inputPath) == "" {
		inputPath = failure.InputPath
	}
	if strings.TrimSpace(outputPath) == "" {
		outputPath = failure.OutputPath
	}

	details := make(map[string]any, len(extraDetails)+3)
	for key, value := range extraDetails {
		details[key] = value
	}
	details["index"] = failure.Index
	details["inputPath"] = inputPath
	details["outputPath"] = outputPath
	if failure.Cause != nil {
		details["error"] = failure.Cause.Error()
	}

	return imageAnonymizeEngineJobError(&anonymize.Error{
		Code:    failure.Code,
		Message: failure.Message,
	}, details)
}

func imageAnonymizeIsCancellation(execErr error) bool {
	if execErr == nil {
		return false
	}

	var anonymizeErr *anonymize.Error
	if errors.As(execErr, &anonymizeErr) && anonymizeErr.Code == anonymize.CodeCancelled {
		return true
	}

	return errors.Is(execErr, context.Canceled) || errors.Is(execErr, context.DeadlineExceeded)
}

func imageAnonymizeCancelledJobError(ctx context.Context, execErr error) *models.JobError {
	var cause error = context.Canceled
	if ctx != nil && ctx.Err() != nil {
		cause = ctx.Err()
	}

	var details map[string]any
	var anonymizeErr *anonymize.Error
	if errors.As(execErr, &anonymizeErr) {
		if len(anonymizeErr.Details) > 0 {
			details = make(map[string]any, len(anonymizeErr.Details))
			for key, value := range anonymizeErr.Details {
				details[key] = value
			}
		}
		if cause == context.Canceled && anonymizeErr.Cause != nil {
			cause = anonymizeErr.Cause
		}
	}

	message := fmt.Errorf(OperationCancelledMsg, cause).Error()

	return models.NewCanonicalJobError(anonymize.CodeCancelled, message, details)
}
