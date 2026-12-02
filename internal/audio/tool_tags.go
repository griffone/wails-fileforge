package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/audio/engine"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/ffmpegex"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	ToolIDAudioTags = "tool.audio.tags"

	tagOutputKindFile = "file"
	tagReadStage      = "audio.tags.read"
	tagWriteStage     = "audio.tags.write"

	tagModeRead  = "read"
	tagModeWrite = "write"
)

// probeAudioTags is a package variable so plan tests can describe current tags
// without running ffprobe.
var probeAudioTags = engine.ProbeTags

// TagsTool reads text metadata into a JSON sidecar or writes a copy with new
// tags. The input is never modified.
type TagsTool struct {
	probe    engine.RuntimeProbe
	runner   ffmpegex.CommandRunner
	encoders *engine.EncoderProbe
}

func NewTagsTool() *TagsTool {
	return NewTagsToolWithDeps(nil, nil, nil)
}

func NewTagsToolWithDeps(probe engine.RuntimeProbe, runner ffmpegex.CommandRunner, encoders *engine.EncoderProbe) *TagsTool {
	return &TagsTool{probe: probe, runner: runner, encoders: encoders}
}

func (t *TagsTool) ID() string {
	return ToolIDAudioTags
}

func (t *TagsTool) Capability() string {
	return ToolIDAudioTags
}

func (t *TagsTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Audio Tags",
		Description:      "Read audio metadata into a JSON sidecar, or write a copy with edited title, artist, album and related text tags",
		Domain:           "audio",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  engine.TagSupportedExtensions,
		OutputExtensions: append(engine.TagSupportedExtensions, "json"),
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "audio",
		MaxWorkers:       1,
		Tags:             []string{"audio", "tags", "metadata", "mp3", "m4a", "flac", "ogg"},
	}
}

func (t *TagsTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	return audioRuntimeState(ctx, t.probe, t.encoders)
}

func (t *TagsTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *TagsTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := resolveRuntimeProbe(t.probe).Check(ctx); runtimeErr != nil {
		return planFailure(plan, mapAudioError(runtimeErr))
	}

	mode := strings.TrimSpace(req.Mode)
	switch mode {
	case "single":
		if len(req.InputPaths) != 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "exactly 1 input file is required"})
		}
	case "batch":
		if len(req.InputPaths) < 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "at least 1 input file is required"})
		}
	default:
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "mode must be single or batch"})
	}

	inputs := make([]string, 0, len(req.InputPaths))
	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "inputPaths must not contain empty values"})
		}
		if !engine.IsTagSupportedContainer(engine.ExtensionOf(inputPath)) {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeTagsUnsupportedContainer,
				Message: fmt.Sprintf("tags are not editable for .%s; use mp3, m4a, flac, ogg or opus", engine.ExtensionOf(inputPath)),
			})
		}
		inputs = append(inputs, inputPath)
	}
	if len(inputs) > engine.MaxTagFiles {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeTagsInputLimit,
			Message: fmt.Sprintf("one tag job supports at most %d files", engine.MaxTagFiles),
		})
	}

	if tagMode := optionString(req.Options, "mode"); tagMode != "" {
		if tagMode != tagModeRead && tagMode != tagModeWrite {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: "mode must be read or write"})
		}
		mode = tagMode
	} else {
		mode = tagModeRead
	}

	if mode == tagModeWrite {
		return t.planTagWrite(ctx, req, inputs)
	}

	return t.planTagRead(req, inputs)
}

func (t *TagsTool) planTagRead(req models.JobRequest, inputs []string) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	used := reserveInputPaths(inputs)
	outputs := make([]models.PlannedOutput, 0, len(inputs))
	warnings := make([]string, 0)
	for _, inputPath := range inputs {
		baseDir := strings.TrimSpace(req.OutputDir)
		if baseDir == "" {
			baseDir = filepath.Dir(inputPath)
		}
		baseDir = filepath.Clean(baseDir)

		stem := tagStem(inputPath)
		outputPath, adjusted := outputplan.UniqueFilePath(baseDir, stem+"_tags", "json", used)
		planned := models.PlannedOutput{
			InputPath:   inputPath,
			OutputPath:  outputPath,
			OutputKind:  tagOutputKindFile,
			OutputCount: 1,
		}
		if adjusted {
			planned.Adjusted = true
			planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s_tags.json already exists. Saving as %s.", stem, filepath.Base(outputPath)))
		}
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to read tags from %d %s.", len(outputs), pluralize("file", len(outputs)))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"mode":      tagModeRead,
		"fileCount": len(outputs),
	}

	return plan, nil
}

func (t *TagsTool) planTagWrite(ctx context.Context, req models.JobRequest, inputs []string) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	fields, perFile, optionsErr := resolveTagWriteOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, optionsErr)
	}

	used := reserveInputPaths(inputs)
	outputs := make([]models.PlannedOutput, 0, len(inputs))
	writes := make([]map[string]any, 0, len(inputs))
	warnings := make([]string, 0)
	skipped := 0

	for _, inputPath := range inputs {
		requested := fields
		if perFile != nil {
			resolved, ok := perFile[inputPath]
			if !ok {
				resolved, ok = perFile[filepath.Base(inputPath)]
			}
			if !ok {
				plan.Outputs = outputs
				return planFailure(plan, &models.JobError{
					Code:    engine.ErrorCodeTagsImportMissing,
					Message: fmt.Sprintf("the imported tags do not include %s", filepath.Base(inputPath)),
				})
			}
			requested = resolved
		}
		if len(requested) == 0 {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeTagsFieldsRequired, Message: "at least one tag field is required"})
		}

		current, readErr := probeAudioTags(ctx, inputPath)
		if readErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, mappedTagReadError(readErr, inputPath))
		}
		if !tagsDiffer(current, requested) {
			skipped++
			outputs = append(outputs, models.PlannedOutput{
				InputPath:   inputPath,
				OutputPath:  "",
				OutputKind:  tagOutputKindFile,
				OutputCount: 0,
			})
			warnings = append(warnings, fmt.Sprintf("%s already has these values. It will be skipped.", filepath.Base(inputPath)))
			writes = append(writes, map[string]any{
				"input":  inputPath,
				"output": "",
				"fields": requested,
			})
			continue
		}

		baseDir := strings.TrimSpace(req.OutputDir)
		if baseDir == "" {
			baseDir = filepath.Dir(inputPath)
		}
		baseDir = filepath.Clean(baseDir)

		stem := tagStem(inputPath)
		extension := engine.ExtensionOf(inputPath)
		outputPath, adjusted := outputplan.UniqueFilePath(baseDir, stem+"_tagged", extension, used)
		planned := models.PlannedOutput{
			InputPath:   inputPath,
			OutputPath:  outputPath,
			OutputKind:  tagOutputKindFile,
			OutputCount: 1,
		}
		if adjusted {
			planned.Adjusted = true
			planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s_tagged.%s already exists. Saving as %s.", stem, extension, filepath.Base(outputPath)))
		}
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
		writes = append(writes, map[string]any{
			"input":  inputPath,
			"output": outputPath,
			"fields": requested,
		})
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to write tags to %d of %d %s.", len(outputs)-skipped, len(outputs), pluralize("file", len(outputs)))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"mode":      tagModeWrite,
		"fileCount": len(outputs),
		"skipped":   skipped,
		"tagWrites": writes,
	}

	return plan, nil
}

func mappedTagReadError(err *engine.AudioError, inputPath string) *models.JobError {
	mapped := mapAudioError(err)
	if mapped.Code == engine.ErrorCodeExecutionFailed {
		mapped.Code = engine.ErrorCodeTagsReadFailed
		mapped.Message = fmt.Sprintf("the tags of %s could not be read", filepath.Base(inputPath))
	}

	return mapped
}

// resolveTagWriteOptions reads either a batch field map or a per-file import.
func resolveTagWriteOptions(options map[string]any) (map[string]string, map[string]map[string]string, *models.JobError) {
	fields, fieldsErr := normalizeTagFieldMap(options["fields"])
	if fieldsErr != nil {
		return nil, nil, fieldsErr
	}
	perFile, perFileErr := normalizePerFileTagMaps(options["perFile"])
	if perFileErr != nil {
		return nil, nil, perFileErr
	}

	if len(fields) > 0 && len(perFile) > 0 {
		return nil, nil, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: "use fields or perFile, not both"}
	}
	if len(fields) == 0 && len(perFile) == 0 {
		return nil, nil, &models.JobError{Code: engine.ErrorCodeTagsFieldsRequired, Message: "write mode needs fields or perFile"}
	}

	return fields, perFile, nil
}

func normalizeTagFieldMap(raw any) (map[string]string, *models.JobError) {
	if raw == nil {
		return nil, nil
	}

	values, ok := raw.(map[string]any)
	if !ok {
		if typed, stringMap := raw.(map[string]string); stringMap {
			converted := make(map[string]any, len(typed))
			for key, value := range typed {
				converted[key] = value
			}
			values = converted
		} else {
			return nil, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: "fields must be an object of tag names to values"}
		}
	}

	normalized := make(map[string]string, len(values))
	for key, rawValue := range values {
		canonical := engine.NormalizeTagOptionKey(key)
		if canonical == "" {
			return nil, &models.JobError{Code: engine.ErrorCodeTagsFieldInvalid, Message: fmt.Sprintf("unsupported tag field: %s", key)}
		}
		value, ok := rawValue.(string)
		if !ok {
			return nil, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: fmt.Sprintf("%s must be a string", key)}
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if len([]rune(trimmed)) > engine.MaxTagValueLength {
			return nil, &models.JobError{
				Code:    engine.ErrorCodeTagsValueTooLong,
				Message: fmt.Sprintf("%s is longer than %d characters", canonical, engine.MaxTagValueLength),
			}
		}
		normalized[canonical] = trimmed
	}

	return normalized, nil
}

func normalizePerFileTagMaps(raw any) (map[string]map[string]string, *models.JobError) {
	if raw == nil {
		return nil, nil
	}

	entries, ok := raw.(map[string]any)
	if !ok {
		return nil, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: "perFile must be an object keyed by file path or name"}
	}

	normalized := make(map[string]map[string]string, len(entries))
	for fileKey, fieldsRaw := range entries {
		fields, fieldsErr := normalizeTagFieldMap(fieldsRaw)
		if fieldsErr != nil {
			return nil, fieldsErr
		}
		normalized[strings.TrimSpace(fileKey)] = fields
	}

	return normalized, nil
}

func tagsDiffer(current engine.Tags, requested map[string]string) bool {
	for key, want := range requested {
		if !engine.TagValuesEqual(want, current.Value(key)) {
			return true
		}
	}

	return false
}

func tagStem(inputPath string) string {
	stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	if strings.TrimSpace(stem) == "" {
		return "audio"
	}

	return stem
}

func (t *TagsTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *TagsTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	return executeSingleWithPlan(ctx, req, t.Plan, t.ExecutePlan, onProgress)
}

func (t *TagsTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

func (t *TagsTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	mode := optionString(plan.EffectiveOptions, "mode")
	if mode == "" {
		mode = tagModeRead
	}
	if mode == tagModeWrite {
		return t.executeTagWrites(ctx, plan, onProgress)
	}

	return t.executeTagReads(ctx, plan, onProgress)
}

func (t *TagsTool) executeTagReads(ctx context.Context, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return executeAudioPlan(ctx, plan, onProgress, tagReadStage, func(ctx context.Context, planned models.PlannedOutput, itemProgress func(float64, string)) (models.JobResultItem, *models.JobError) {
		tags, readErr := probeAudioTags(ctx, planned.InputPath)
		if readErr != nil {
			return models.JobResultItem{}, mapAudioError(readErr)
		}

		sidecar := tagSidecar{
			Path:      planned.InputPath,
			Container: engine.ExtensionOf(planned.InputPath),
			Tags:      tags,
			CoverArt:  tags.HasCoverArt,
		}
		payload, marshalErr := json.MarshalIndent(sidecar, "", "  ")
		if marshalErr != nil {
			return models.JobResultItem{}, &models.JobError{Code: engine.ErrorCodeTagsReadFailed, Message: "the tag sidecar could not be encoded", Details: map[string]any{"cause": marshalErr.Error()}}
		}
		payload = append(payload, '\n')
		if writeErr := fsx.WriteAtomic(planned.OutputPath, payload, 0o644); writeErr != nil {
			return models.JobResultItem{}, &models.JobError{Code: engine.ErrorCodeTagsReadFailed, Message: "the tag sidecar could not be written", Details: map[string]any{"cause": writeErr.Error()}}
		}

		details := map[string]any{
			"container": sidecar.Container,
			"coverArt":  tags.HasCoverArt,
		}
		for key, value := range tags.Map() {
			details[key] = value
		}
		if year := tagYear(tags.Date); year != "" {
			details["year"] = year
		}

		item := successItem(planned, "Tags read.")
		item.Details = details

		return item, nil
	})
}

func (t *TagsTool) executeTagWrites(ctx context.Context, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	writes := tagWritesByInput(plan)

	return executeAudioPlan(ctx, plan, onProgress, tagWriteStage, func(ctx context.Context, planned models.PlannedOutput, itemProgress func(float64, string)) (models.JobResultItem, *models.JobError) {
		entry, ok := writes[planned.InputPath]
		if !ok {
			return models.JobResultItem{}, &models.JobError{Code: engine.ErrorCodeTagsOptionInvalid, Message: "planned tag write is missing its values"}
		}
		if planned.OutputPath == "" {
			item := models.JobResultItem{
				InputPath:   planned.InputPath,
				OutputPath:  "",
				OutputCount: 0,
				Success:     true,
				Message:     "Tags already match. The file was left untouched.",
				Details:     map[string]any{"changed": false, "skipped": true},
			}
			return item, nil
		}

		values := mapStringString(entry["fields"])
		writeErr := engine.WriteTags(ctx, t.probe, t.runner, engine.TagWriteRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Values:     values,
		}, itemProgress)
		if writeErr != nil {
			return models.JobResultItem{}, mapAudioError(writeErr)
		}

		item := successItem(planned, "Tags written.")
		item.Details = map[string]any{
			"changed":    true,
			"fieldCount": len(values),
			"container":  engine.ExtensionOf(planned.OutputPath),
		}

		return item, nil
	})
}

type tagSidecar struct {
	Path      string      `json:"path"`
	Container string      `json:"container"`
	Tags      engine.Tags `json:"tags"`
	CoverArt  bool        `json:"coverArt"`
}

func tagWritesByInput(plan models.PlanJobResponse) map[string]map[string]any {
	byInput := make(map[string]map[string]any)
	switch typed := plan.EffectiveOptions["tagWrites"].(type) {
	case []map[string]any:
		for _, entry := range typed {
			if input, ok := entry["input"].(string); ok {
				byInput[input] = entry
			}
		}
	case []any:
		for _, raw := range typed {
			if entry, ok := raw.(map[string]any); ok {
				if input, ok := entry["input"].(string); ok {
					byInput[input] = entry
				}
			}
		}
	}

	return byInput
}

func mapStringString(raw any) map[string]string {
	values := make(map[string]string)
	switch typed := raw.(type) {
	case map[string]string:
		for key, value := range typed {
			values[key] = value
		}
	case map[string]any:
		for key, value := range typed {
			if text, ok := value.(string); ok {
				values[key] = text
			}
		}
	}

	return values
}

func tagYear(date string) string {
	trimmed := strings.TrimSpace(date)
	if len(trimmed) >= 4 {
		return trimmed[:4]
	}

	return trimmed
}
