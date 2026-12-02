package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/anonymize"
	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/toolchain"
	"fileforge-desktop/internal/video/engine"
)

const (
	ToolIDVideoAnonymize = "tool.video.anonymize"

	videoAnonymizeOutputSuffix = "_anon"
	videoAnonymizeOutputFormat = "mp4"
)

// VideoAnonymizeRuntimeMissingReason and VideoAnonymizeModelMissingReason are
// the user-facing degraded states.
const (
	VideoAnonymizeRuntimeMissingReason = "The face detection pack is not installed. Open Settings and run Install / repair."
	VideoAnonymizeModelMissingReason   = "The face detection model is not installed or is incomplete. Open Settings and run Install / repair."
)

// VideoAnonymizeTool blurs or mosaics faces across a video. The ffmpeg probe and
// the Python runner are injectable so tests can drive the exact contract.
type VideoAnonymizeTool struct {
	probe  engine.RuntimeProbe
	runner engine.CommandRunner
	python anonymize.PythonRunner
}

// videoAnonymizeRuntime is the resolved managed pack.
type videoAnonymizeRuntime struct {
	PythonPath string
	ModelPath  string
	Model      string
}

// videoAnonymizeRequest is the parsed, normalized request.
type videoAnonymizeRequest struct {
	inputPath  string
	outputDir  string
	outputPath string
	options    anonymize.VideoOptions
}

// resolveVideoAnonymizeRuntime is a package variable so tests can simulate a
// missing pack.
var resolveVideoAnonymizeRuntime = func() (videoAnonymizeRuntime, *anonymize.Error) {
	dataDir, err := toolchain.DataDir()
	if err != nil {
		return videoAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: VideoAnonymizeRuntimeMissingReason,
			Cause:   err,
		}
	}

	return resolveVideoAnonymizeRuntimeAt(dataDir)
}

// runVideoAnonymize is the engine entry point used by the tool.
var runVideoAnonymize = anonymize.AnonymizeVideo

// probeAnonymizeVideoMetadata and probeVideoRotation are seams for tests.
var probeAnonymizeVideoMetadata = inspect.ProbeVideoMetadata
var probeVideoRotation = defaultVideoRotation

func NewVideoAnonymizeTool() *VideoAnonymizeTool {
	return &VideoAnonymizeTool{}
}

func NewVideoAnonymizeToolWithDeps(probe engine.RuntimeProbe, runner engine.CommandRunner, python anonymize.PythonRunner) *VideoAnonymizeTool {
	return &VideoAnonymizeTool{probe: probe, runner: runner, python: python}
}

func (t *VideoAnonymizeTool) ID() string {
	return ToolIDVideoAnonymize
}

func (t *VideoAnonymizeTool) Capability() string {
	return ToolIDVideoAnonymize
}

func (t *VideoAnonymizeTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Video Anonymize",
		Description:      "Blur or mosaic detected faces across a video locally and keep the audio track",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"mp4", "mov", "mkv"},
		OutputExtensions: []string{videoAnonymizeOutputFormat},
		RuntimeDeps:      []string{"ffmpeg", "ffprobe", "onnx-face-model"},
		ResourceClass:    "external",
		MaxWorkers:       1,
		Tags:             []string{"video", "privacy", "face", "blur", "anonymize"},
	}
}

func (t *VideoAnonymizeTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: err.Error()}
	}
	if _, runtimeErr := resolveVideoAnonymizeRuntime(); runtimeErr != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: runtimeErr.Message}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *VideoAnonymizeTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves the output and the source limits without running ffmpeg more
// than the metadata probe. A source beyond the slice limits is rejected with an
// actionable plan error.
func (t *VideoAnonymizeTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := checkVideoRuntime(ctx, t.probe); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	parsed, parseErr := parseVideoAnonymizeRequest(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	runtime, runtimeErr := resolveVideoAnonymizeRuntime()
	if runtimeErr != nil {
		return planFailure(plan, videoAnonymizeEngineJobError(runtimeErr, nil))
	}
	_ = runtime

	metadata, ok := probeAnonymizeVideoMetadata(ctx, parsed.inputPath)
	if !ok {
		return planFailure(plan, models.NewCanonicalJobError(
			anonymize.CodeInvalidInput,
			fmt.Sprintf("Could not read the video metadata of %s.", filepath.Base(parsed.inputPath)),
			map[string]any{"inputPath": parsed.inputPath},
		))
	}

	width, height := metadata.Width, metadata.Height
	if rotation := probeVideoRotation(ctx, parsed.inputPath); absMod(rotation, 180) == 90 {
		width, height = height, width
	}

	source := anonymize.VideoRequest{
		InputPath:       parsed.inputPath,
		DurationSeconds: metadata.DurationSeconds,
		Width:           width,
		Height:          height,
		FrameRate:       metadata.FrameRate,
		HasAudio:        metadata.AudioCodec != "",
	}
	if capErr := anonymize.ValidateVideoCaps(source); capErr != nil {
		return planFailure(plan, videoAnonymizeEngineJobError(capErr, map[string]any{"inputPath": parsed.inputPath}))
	}

	targetDir := parsed.outputDir
	if targetDir == "" {
		targetDir = filepath.Dir(parsed.inputPath)
	}
	targetDir = filepath.Clean(targetDir)
	if dirErr := validateRembgOutputDirForVideo(targetDir); dirErr != nil {
		return planFailure(plan, dirErr)
	}

	var planned models.PlannedOutput
	if parsed.outputPath != "" {
		planned = models.PlannedOutput{
			InputPath:  parsed.inputPath,
			OutputPath: filepath.Clean(parsed.outputPath),
			OutputKind: "file",
		}
		if _, statErr := os.Stat(planned.OutputPath); statErr == nil {
			planned.Exists = true
		}
		if !strings.EqualFold(filepath.Ext(planned.OutputPath), "."+videoAnonymizeOutputFormat) {
			return planFailure(plan, models.NewCanonicalJobError(
				anonymize.CodeOutputInvalid,
				"The output path must use the .mp4 extension.",
				map[string]any{"outputPath": planned.OutputPath},
			))
		}
	} else {
		used := reserveInputPaths([]string{parsed.inputPath})
		planned = planAutoVideoOutput(parsed.inputPath, targetDir, videoAnonymizeOutputSuffix, videoAnonymizeOutputFormat, used)
	}

	plan.Success = true
	plan.Message = "Ready to anonymize faces in 1 video."
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = []string{
		fmt.Sprintf("Detection runs every %d frames, so a face that appears between samples can be missed.", parsed.options.FrameStep),
	}
	plan.EffectiveOptions = map[string]any{
		"frameStep":       parsed.options.FrameStep,
		"method":          parsed.options.Method,
		"strength":        parsed.options.Strength,
		"scoreThreshold":  parsed.options.ScoreThreshold,
		"expand":          parsed.options.Expand,
		"durationSeconds": metadata.DurationSeconds,
		"width":           width,
		"height":          height,
		"frameRate":       metadata.FrameRate,
		"hasAudio":        metadata.AudioCodec != "",
	}

	return plan, nil
}

func (t *VideoAnonymizeTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *VideoAnonymizeTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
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
		jobErr = &models.JobError{Code: "EXECUTION_ERROR", Message: "video anonymization returned no result"}
	}

	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

func (t *VideoAnonymizeTool) ExecuteBatch(_ context.Context, _ models.JobRequest, _ func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return nil, models.NewCanonicalJobError(
		anonymize.CodeInvalidInput,
		"Process one video at a time; the pipeline decodes every frame.",
		nil,
	)
}

// ExecutePlan anonymizes exactly the planned output. The source metadata comes
// from the plan, so a retry never re-derives different limits.
func (t *VideoAnonymizeTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if len(plan.Outputs) != 1 {
		return nil, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "Choose one video to process.", nil)
	}
	planned := plan.Outputs[0]

	runtime, runtimeErr := resolveVideoAnonymizeRuntime()
	if runtimeErr != nil {
		jobErr := videoAnonymizeEngineJobError(runtimeErr, nil)
		return []models.JobResultItem{videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr)}, jobErr
	}

	options := anonymize.VideoOptions{
		FrameStep:      intOption(plan.EffectiveOptions, "frameStep", 3),
		Method:         optionString(plan.EffectiveOptions, "method"),
		Strength:       intOption(plan.EffectiveOptions, "strength", 50),
		ScoreThreshold: floatOption(plan.EffectiveOptions, "scoreThreshold", 0.6),
		Expand:         floatOption(plan.EffectiveOptions, "expand", 0.15),
	}

	source := anonymize.VideoRequest{
		InputPath:       planned.InputPath,
		OutputPath:      planned.OutputPath,
		DurationSeconds: floatOption(plan.EffectiveOptions, "durationSeconds", 0),
		Width:           intOption(plan.EffectiveOptions, "width", 0),
		Height:          intOption(plan.EffectiveOptions, "height", 0),
		FrameRate:       floatOption(plan.EffectiveOptions, "frameRate", 0),
		HasAudio:        boolOption(plan.EffectiveOptions, "hasAudio"),
	}

	outcome, execErr := runVideoAnonymize(
		ctx,
		t.python,
		runtime.PythonPath,
		runtime.ModelPath,
		"",
		source,
		options,
		func(percent int, message string) {
			if onProgress == nil {
				return
			}
			onProgress(models.JobProgress{
				Current: percent,
				Total:   100,
				Stage:   models.JobStatusRunning,
				Message: message,
			})
		},
	)
	if execErr != nil {
		jobErr := videoAnonymizeErrorToJobError(ctx, execErr, planned.InputPath, planned.OutputPath)
		return []models.JobResultItem{videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr)}, jobErr
	}

	item := models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  outcome.OutputPath,
		Outputs:     []string{outcome.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     videoAnonymizeResultMessage(*outcome),
		Details: map[string]any{
			"frames":          outcome.Frames,
			"sampledFrames":   outcome.SampledFrames,
			"faces":           outcome.Faces,
			"durationSeconds": outcome.DurationSeconds,
			"method":          options.Method,
		},
	}

	return []models.JobResultItem{item}, nil
}

func parseVideoAnonymizeRequest(req models.JobRequest) (videoAnonymizeRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" {
		return videoAnonymizeRequest{}, models.NewCanonicalJobError(
			anonymize.CodeInvalidInput,
			"Process one video at a time; the pipeline decodes every frame.",
			nil,
		)
	}
	if len(req.InputPaths) != 1 {
		return videoAnonymizeRequest{}, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "exactly 1 input video is required", nil)
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return videoAnonymizeRequest{}, models.NewCanonicalJobError(anonymize.CodeInvalidInput, "inputPath is required", nil)
	}

	options, optionErr := parseVideoAnonymizeOptions(req.Options)
	if optionErr != nil {
		return videoAnonymizeRequest{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}

	return videoAnonymizeRequest{
		inputPath:  inputPath,
		outputDir:  outputDir,
		outputPath: optionString(req.Options, "outputPath"),
		options:    options,
	}, nil
}

func parseVideoAnonymizeOptions(options map[string]any) (anonymize.VideoOptions, *models.JobError) {
	frameStep, stepErr := videoOptionInt(options, "frameStep", engine.ErrorCodeVideoValidation)
	if stepErr != nil {
		return anonymize.VideoOptions{}, stepErr
	}
	method, _ := options["method"].(string)
	strength, strengthErr := videoOptionInt(options, "strength", engine.ErrorCodeVideoValidation)
	if strengthErr != nil {
		return anonymize.VideoOptions{}, strengthErr
	}
	scoreThreshold, _, thresholdErr := videoOptionFloat(options, "scoreThreshold", engine.ErrorCodeVideoValidation)
	if thresholdErr != nil {
		return anonymize.VideoOptions{}, thresholdErr
	}
	expand, expandSupplied, expandErr := videoOptionFloat(options, "expand", engine.ErrorCodeVideoValidation)
	if expandErr != nil {
		return anonymize.VideoOptions{}, expandErr
	}
	if !expandSupplied {
		expand = 0.15
	}

	normalized, normalizeErr := anonymize.NormalizeVideoOptions(anonymize.VideoOptions{
		FrameStep:      frameStep,
		Method:         method,
		Strength:       strength,
		ScoreThreshold: scoreThreshold,
		Expand:         expand,
	})
	if normalizeErr != nil {
		return anonymize.VideoOptions{}, videoAnonymizeEngineJobError(normalizeErr, nil)
	}

	return normalized, nil
}

// resolveVideoAnonymizeRuntimeAt resolves the managed pack inside one data
// directory. It only stats files; it never starts Python.
func resolveVideoAnonymizeRuntimeAt(dataDir string) (videoAnonymizeRuntime, *anonymize.Error) {
	pythonPath, pythonOK := toolchain.ManagedAnonymizePythonPath(dataDir)
	if !pythonOK {
		return videoAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: VideoAnonymizeRuntimeMissingReason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	spec := toolchain.DefaultFaceModelSpec()
	modelPath, modelOK := toolchain.ManagedAnonymizeModelPath(dataDir)
	if !modelOK {
		return videoAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeModelUnavailable,
			Message: VideoAnonymizeModelMissingReason,
			Details: map[string]any{"model": spec.FileName, "modelPath": modelPath},
		}
	}

	if ready, reason := toolchain.ManagedAnonymizeRuntimeState(dataDir); !ready {
		return videoAnonymizeRuntime{}, &anonymize.Error{
			Code:    anonymize.CodeRuntimeUnavailable,
			Message: reason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	return videoAnonymizeRuntime{PythonPath: pythonPath, ModelPath: modelPath, Model: spec.FileName}, nil
}

// validateRembgOutputDirForVideo proves the destination folder is usable.
func validateRembgOutputDirForVideo(dir string) *models.JobError {
	info, err := os.Stat(dir)
	if err != nil {
		return models.NewCanonicalJobError(
			anonymize.CodeOutputInvalid,
			fmt.Sprintf("The output folder does not exist: %s", dir),
			map[string]any{"outputDir": dir},
		)
	}
	if !info.IsDir() {
		return models.NewCanonicalJobError(
			anonymize.CodeOutputInvalid,
			fmt.Sprintf("%s is not a folder.", dir),
			map[string]any{"outputDir": dir},
		)
	}

	probe, probeErr := os.CreateTemp(dir, ".fileforge-video-anonymize-writecheck-*.tmp")
	if probeErr != nil {
		return models.NewCanonicalJobError(
			anonymize.CodeOutputInvalid,
			fmt.Sprintf("The output folder is not writable: %s", dir),
			map[string]any{"outputDir": dir},
		)
	}
	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)

	return nil
}

func videoAnonymizeResultMessage(outcome anonymize.VideoOutcome) string {
	if outcome.Faces == 0 {
		return fmt.Sprintf(
			"No faces detected in %d sampled frames (%d frames re-encoded, %.1f s).",
			outcome.SampledFrames, outcome.Frames, outcome.DurationSeconds,
		)
	}

	word := "faces"
	if outcome.Faces == 1 {
		word = "face"
	}

	return fmt.Sprintf(
		"%d frames, %d sampled, up to %d %s, %.1f s",
		outcome.Frames, outcome.SampledFrames, outcome.Faces, word, outcome.DurationSeconds,
	)
}

// videoAnonymizeErrorToJobError maps engine and process failures to canonical
// job errors, keeping cancellation distinct.
func videoAnonymizeErrorToJobError(ctx context.Context, err error, inputPath, outputPath string) *models.JobError {
	if err == nil {
		return nil
	}

	var anonymizeErr *anonymize.Error
	if errors.As(err, &anonymizeErr) {
		return videoAnonymizeEngineJobError(anonymizeErr, map[string]any{
			"inputPath":  inputPath,
			"outputPath": outputPath,
		})
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		cause := context.Canceled
		if ctx != nil && ctx.Err() != nil {
			cause = ctx.Err()
		}

		return models.NewCanonicalJobError(anonymize.CodeCancelled, fmt.Sprintf("anonymization was canceled: %v", cause), nil)
	}

	return models.NewCanonicalJobError(anonymize.CodeProcessFailed, "Could not anonymize the video.", map[string]any{
		"inputPath":  inputPath,
		"outputPath": outputPath,
		"error":      err.Error(),
	})
}

func videoAnonymizeEngineJobError(anonymizeErr *anonymize.Error, extraDetails map[string]any) *models.JobError {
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
		anonymize.CodeOutputExists,
		anonymize.CodeLimitExceeded:
		return models.NewJobError(models.ErrorCodeValidationInvalidInput, anonymizeErr.Code, anonymizeErr.Message, details)
	default:
		return models.NewJobError(models.ErrorCodeExecIOTransient, anonymizeErr.Code, anonymizeErr.Message, details)
	}
}

// probeRotationResponse mirrors the ffprobe JSON shape used for rotation.
type probeRotationResponse struct {
	Streams []struct {
		Tags struct {
			Rotate string `json:"rotate"`
		} `json:"tags"`
		SideDataList []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
}

// defaultVideoRotation reads the display-matrix rotation of the first video
// stream. A missing or unreadable value is 0.
func defaultVideoRotation(ctx context.Context, path string) int {
	output, err := execx.CommandContext(
		ctx,
		"ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream_side_data=rotation:stream_tags=rotate",
		"-of", "json",
		path,
	).Output()
	if err != nil {
		return 0
	}

	var parsed probeRotationResponse
	if err := json.Unmarshal(output, &parsed); err != nil || len(parsed.Streams) == 0 {
		return 0
	}
	stream := parsed.Streams[0]
	for _, sideData := range stream.SideDataList {
		if sideData.Rotation != 0 {
			return int(math.Round(sideData.Rotation))
		}
	}
	if value, parseErr := strconv.Atoi(strings.TrimSpace(stream.Tags.Rotate)); parseErr == nil {
		return value
	}

	return 0
}

func absMod(value, modulus int) int {
	if modulus <= 0 {
		return 0
	}
	remainder := value % modulus
	if remainder < 0 {
		remainder = -remainder
	}

	return remainder
}

func intOption(options map[string]any, key string, fallback int) int {
	if options == nil {
		return fallback
	}
	switch value := options[key].(type) {
	case float64:
		return int(value)
	case float32:
		return int(value)
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	default:
		return fallback
	}
}

func floatOption(options map[string]any, key string, fallback float64) float64 {
	if options == nil {
		return fallback
	}
	switch value := options[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int32:
		return float64(value)
	case int64:
		return float64(value)
	default:
		return fallback
	}
}

func boolOption(options map[string]any, key string) bool {
	if options == nil {
		return false
	}
	switch value := options[key].(type) {
	case bool:
		return value
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		return err == nil && parsed
	default:
		return false
	}
}
