package audio

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/audio/engine"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	ToolIDAudioChapters = "tool.audio.chapters"

	chapterOutputKindFile = "file"
	chapterDirSuffix      = "_chapters"
	chapterStage          = "audio.chapters"

	chapterCutStrategyCopy     = "stream-copy"
	chapterCutStrategyReencode = "re-encode"
)

// Chapter probing and silence detection are package variables so plan tests can
// describe a source without running ffmpeg.
var (
	probeAudioChapters   = engine.ProbeChapters
	detectAudioSilences  = engine.DetectSilences
	probeAudioFileOutput = engine.ProbeAudioFile
)

// ChaptersTool splits an audio file into chapter files by silence, fixed
// interval, or embedded chapter metadata.
type ChaptersTool struct {
	probe    engine.RuntimeProbe
	runner   ffmpegex.CommandRunner
	encoders *engine.EncoderProbe
}

func NewChaptersTool() *ChaptersTool {
	return NewChaptersToolWithDeps(nil, nil, nil)
}

func NewChaptersToolWithDeps(probe engine.RuntimeProbe, runner ffmpegex.CommandRunner, encoders *engine.EncoderProbe) *ChaptersTool {
	return &ChaptersTool{probe: probe, runner: runner, encoders: encoders}
}

func (t *ChaptersTool) ID() string {
	return ToolIDAudioChapters
}

func (t *ChaptersTool) Capability() string {
	return ToolIDAudioChapters
}

func (t *ChaptersTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Audio Chapters",
		Description:      "Split an audio file into chapters by detected silence, a fixed interval, or embedded chapter marks",
		Domain:           "audio",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  engine.AudioInputExtensions(),
		OutputExtensions: chapterOutputExtensions(),
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "audio",
		MaxWorkers:       1,
		Tags:             []string{"audio", "chapters", "split", "silence", "ffmpeg"},
	}
}

func (t *ChaptersTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	return audioRuntimeState(ctx, t.probe, t.encoders)
}

func (t *ChaptersTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

// chapterOptions is the validated option set shared by plan and execute.
type chapterOptions struct {
	Mode        string
	NoiseDB     float64
	MinSilence  float64
	MinChapter  float64
	Minutes     float64
	PadIndex    int
	Naming      string
	Format      string
	CutStrategy string
}

func resolveChapterOptions(options map[string]any) (chapterOptions, *models.JobError) {
	resolved := chapterOptions{
		Mode:        engine.ChapterModeSilence,
		NoiseDB:     engine.DefaultNoiseDB,
		MinSilence:  engine.DefaultMinSilence,
		MinChapter:  engine.DefaultMinChapter,
		Minutes:     engine.DefaultFixedMinutes,
		PadIndex:    engine.DefaultChapterPad,
		Naming:      engine.DefaultChapterNaming,
		Format:      engine.FormatKeep,
		CutStrategy: chapterCutStrategyCopy,
	}

	if mode := optionString(options, "mode"); mode != "" {
		switch mode {
		case engine.ChapterModeSilence, engine.ChapterModeFixed, engine.ChapterModeMetadata:
			resolved.Mode = mode
		default:
			return resolved, &models.JobError{
				Code:    engine.ErrorCodeChapterModeInvalid,
				Message: "mode must be silence, fixed or metadata",
			}
		}
	}

	noise, supplied, noiseErr := audioOptionFloat(options, "noiseDb", engine.ErrorCodeChapterOptionInvalid)
	if noiseErr != nil {
		return resolved, noiseErr
	}
	if supplied {
		if noise < -100 || noise > 0 {
			return resolved, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: "noiseDb must be between -100 and 0"}
		}
		resolved.NoiseDB = noise
	}

	minSilence, supplied, minSilenceErr := audioOptionFloat(options, "minSilence", engine.ErrorCodeChapterOptionInvalid)
	if minSilenceErr != nil {
		return resolved, minSilenceErr
	}
	if supplied {
		if minSilence <= 0 || minSilence > 60 {
			return resolved, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: "minSilence must be between 0 and 60 seconds"}
		}
		resolved.MinSilence = minSilence
	}

	minChapter, supplied, minChapterErr := audioOptionFloat(options, "minChapter", engine.ErrorCodeChapterOptionInvalid)
	if minChapterErr != nil {
		return resolved, minChapterErr
	}
	if supplied {
		if minChapter < 0 || minChapter > 3600 {
			return resolved, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: "minChapter must be between 0 and 3600 seconds"}
		}
		resolved.MinChapter = minChapter
	}

	minutes, supplied, minutesErr := audioOptionFloat(options, "minutes", engine.ErrorCodeChapterOptionInvalid)
	if minutesErr != nil {
		return resolved, minutesErr
	}
	if supplied {
		if minutes <= 0 || minutes > 24*60 {
			return resolved, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: "minutes must be between 0 and 1440"}
		}
		resolved.Minutes = minutes
	}

	padIndex, padErr := chapterIntOption(options, "padIndex")
	if padErr != nil {
		return resolved, padErr
	}
	if padIndex != nil {
		if *padIndex < 0 || *padIndex > 6 {
			return resolved, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: "padIndex must be between 0 and 6"}
		}
		resolved.PadIndex = *padIndex
	}

	if naming := optionString(options, "naming"); naming != "" {
		resolved.Naming = naming
	}
	if namingErr := engine.ValidateChapterTemplate(resolved.Naming); namingErr != nil {
		return resolved, &models.JobError{Code: namingErr.Code, Message: namingErr.Message}
	}

	if format := optionString(options, "format"); format != "" {
		resolved.Format = strings.ToLower(format)
	}
	if resolved.Format != engine.FormatKeep {
		if _, formatErr := engine.FormatByName(resolved.Format); formatErr != nil {
			return resolved, &models.JobError{Code: formatErr.Code, Message: formatErr.Message}
		}
		resolved.CutStrategy = chapterCutStrategyReencode
	}

	return resolved, nil
}

// chapterIntOption returns nil when the option is absent so callers can keep
// the documented default.
func chapterIntOption(options map[string]any, key string) (*int, *models.JobError) {
	if !audioOptionSupplied(options, key) {
		return nil, nil
	}

	if floatValue, isFloat := options[key].(float64); isFloat && floatValue != float64(int(floatValue)) {
		return nil, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: fmt.Sprintf("options.%s must be an integer", key)}
	}

	switch value := options[key].(type) {
	case int:
		return &value, nil
	case int32:
		converted := int(value)
		return &converted, nil
	case int64:
		converted := int(value)
		return &converted, nil
	case float64:
		converted := int(value)
		return &converted, nil
	case float32:
		converted := int(value)
		return &converted, nil
	default:
		return nil, &models.JobError{Code: engine.ErrorCodeChapterOptionInvalid, Message: fmt.Sprintf("options.%s must be numeric", key)}
	}
}

func chapterOutputExtensions() []string {
	extensions := engine.AudioInputExtensions()
	for _, name := range engine.SupportedFormatNames() {
		found := false
		for _, existing := range extensions {
			if existing == name {
				found = true
				break
			}
		}
		if !found {
			extensions = append(extensions, name)
		}
	}

	return extensions
}

// Plan resolves one collision-safe <stem>_chapters directory and one output per
// chapter. The chapter list is computed here once and stored in the plan, so
// execution cuts exactly the boundaries the preview showed.
func (t *ChaptersTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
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

	options, optionsErr := resolveChapterOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, optionsErr)
	}
	if options.Format != engine.FormatKeep {
		format, _ := engine.FormatByName(options.Format)
		if runtimeErr := checkAudioRuntime(ctx, t.probe, t.encoders, format); runtimeErr != nil {
			return planFailure(plan, runtimeErr)
		}
	}

	used := reserveInputPaths(req.InputPaths)
	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	ranges := make([]map[string]any, 0)
	sources := make(map[string]any)
	warnings := make([]string, 0)
	totalChapters := 0

	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "inputPaths must not contain empty values"})
		}
		if inputErr := validateAudioInputExtension(inputPath, false); inputErr != nil {
			return planFailure(plan, inputErr)
		}

		duration, ok := probeAudioSourceDuration(ctx, inputPath)
		if !ok || duration <= 0 {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeChapterDurationUnavailable,
				Message: fmt.Sprintf("the duration of %s could not be read", filepath.Base(inputPath)),
			})
		}
		if duration > engine.MaxChapterDurationSeconds {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code: engine.ErrorCodeChapterDurationLimit,
				Message: fmt.Sprintf(
					"%s is %.1f hours long; chapter splitting is capped at %d hours per file",
					filepath.Base(inputPath), duration/3600, engine.MaxChapterDurationSeconds/3600,
				),
			})
		}

		segments, segmentErr := resolveChapterSegments(ctx, inputPath, duration, options)
		if segmentErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, segmentErr)
		}
		if len(segments) > engine.MaxChapters {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code: engine.ErrorCodeChapterCountLimit,
				Message: fmt.Sprintf(
					"%s would produce %d chapters; the cap is %d. Increase minChapter or use a longer fixed interval.",
					filepath.Base(inputPath), len(segments), engine.MaxChapters,
				),
			})
		}

		baseDir := strings.TrimSpace(req.OutputDir)
		if baseDir == "" {
			baseDir = filepath.Dir(inputPath)
		}
		baseDir = filepath.Clean(baseDir)

		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if strings.TrimSpace(stem) == "" {
			stem = "audio"
		}
		directory, adjusted := outputplan.UniqueDirPath(baseDir, stem+chapterDirSuffix, used)
		if adjusted {
			warnings = append(warnings, fmt.Sprintf("%s%s already exists. Saving to %s.", stem, chapterDirSuffix, filepath.Base(directory)))
		}
		sources[directory] = duration

		extension := engine.ExtensionOf(inputPath)
		if options.Format != engine.FormatKeep {
			extension = options.Format
		}

		for _, segment := range segments {
			base, nameErr := engine.RenderChapterName(options.Naming, stem, segment.Index, options.PadIndex)
			if nameErr != nil {
				plan.Outputs = outputs
				return planFailure(plan, &models.JobError{Code: nameErr.Code, Message: nameErr.Message})
			}
			outputPath, nameAdjusted := outputplan.UniqueFilePath(directory, base, extension, used)
			planned := models.PlannedOutput{
				InputPath:   inputPath,
				OutputPath:  outputPath,
				OutputKind:  chapterOutputKindFile,
				OutputCount: 1,
			}
			if nameAdjusted {
				planned.Adjusted = true
				planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s already exists. Saving as %s.", base+"."+extension, filepath.Base(outputPath)))
			}

			outputs = append(outputs, planned)
			ranges = append(ranges, map[string]any{
				"path":      outputPath,
				"input":     inputPath,
				"directory": directory,
				"index":     segment.Index,
				"start":     segment.StartSeconds,
				"end":       segment.EndSeconds,
				"duration":  segment.Duration(),
				"title":     segment.Title,
			})
			warnings = append(warnings, planned.Warnings...)
		}
		totalChapters += len(segments)
	}

	if options.CutStrategy == chapterCutStrategyCopy {
		warnings = append(warnings, "Stream copy cuts land on the nearest keyframe, so a boundary can move by a fraction of a second. Choose an output format to force frame-accurate re-encoding.")
	} else {
		warnings = append(warnings, fmt.Sprintf("A format change forces a re-encode to %s; chapters no longer copy the source stream.", options.Format))
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to split %d %s into %d chapters.", len(req.InputPaths), pluralize("file", len(req.InputPaths)), totalChapters)
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"mode":           options.Mode,
		"noiseDb":        options.NoiseDB,
		"minSilence":     options.MinSilence,
		"minChapter":     options.MinChapter,
		"minutes":        options.Minutes,
		"padIndex":       options.PadIndex,
		"naming":         options.Naming,
		"format":         options.Format,
		"chapterCount":   totalChapters,
		"cutStrategy":    options.CutStrategy,
		"chapterRanges":  ranges,
		"chapterSources": sources,
	}

	return plan, nil
}

// resolveChapterSegments applies the chosen detection mode.
func resolveChapterSegments(ctx context.Context, inputPath string, duration float64, options chapterOptions) ([]engine.ChapterSegment, *models.JobError) {
	switch options.Mode {
	case engine.ChapterModeFixed:
		return engine.FixedSegments(duration, options.Minutes, options.MinChapter), nil
	case engine.ChapterModeMetadata:
		marks, probeErr := probeAudioChapters(ctx, inputPath)
		if probeErr != nil {
			return nil, mapAudioError(probeErr)
		}
		segments := engine.SegmentsFromChapterMarks(marks, duration)
		if len(segments) == 0 {
			return nil, &models.JobError{
				Code:    engine.ErrorCodeChapterNoMetadata,
				Message: fmt.Sprintf("%s has no embedded chapter marks; use silence or fixed mode", filepath.Base(inputPath)),
			}
		}
		return segments, nil
	default:
		silences, detectErr := detectAudioSilences(ctx, inputPath, options.NoiseDB, options.MinSilence, engine.MaxSilenceDetections)
		if detectErr != nil {
			return nil, mapAudioError(detectErr)
		}
		segments := engine.SegmentsFromSilences(silences, duration, options.MinChapter)
		if len(silences) == 0 || len(segments) == 0 {
			return nil, &models.JobError{
				Code: engine.ErrorCodeChapterNoneFound,
				Message: fmt.Sprintf(
					"no usable silences were found in %s at %s dB lasting at least %s s. Lower minSilence, raise noiseDb, or use fixed mode.",
					filepath.Base(inputPath), strconv.FormatFloat(options.NoiseDB, 'f', -1, 64), strconv.FormatFloat(options.MinSilence, 'f', -1, 64),
				),
			}
		}
		return segments, nil
	}
}

func (t *ChaptersTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *ChaptersTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return audioPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	for _, item := range items {
		if item.Details != nil && item.Details["chapterCount"] != nil {
			return item, execErr
		}
	}
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = &models.JobError{Code: "EXECUTION_ERROR", Message: "chapter splitting returned no result"}
	}

	return audioPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

func (t *ChaptersTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan cuts exactly the chapter outputs stored in the plan. A per-item
// failure is isolated; the first error drives the job state and retry policy.
func (t *ChaptersTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	ranges := chapterRangesByPath(plan)
	sources := chapterSources(plan)
	format := optionString(plan.EffectiveOptions, "format")
	if format == "" {
		format = engine.FormatKeep
	}
	cutStrategy := optionString(plan.EffectiveOptions, "cutStrategy")

	items := make([]models.JobResultItem, 0, len(plan.Outputs)+1)
	total := len(plan.Outputs)
	var firstErr *models.JobError

	groupSuccess := make(map[string]bool)
	groupDurations := make(map[string]float64)
	groupOrder := make([]string, 0)

	for index, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			return items, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		default:
		}

		rangeInfo, ok := ranges[planned.OutputPath]
		if !ok {
			jobErr := &models.JobError{
				Code:    engine.ErrorCodeChapterPlanMismatch,
				Message: fmt.Sprintf("planned chapter is missing its range: %s", planned.OutputPath),
			}
			if firstErr == nil {
				firstErr = jobErr
			}
			items = append(items, audioPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			continue
		}

		directory := stringDetail(rangeInfo, "directory")
		if _, seen := groupSuccess[directory]; !seen {
			groupOrder = append(groupOrder, directory)
			groupSuccess[directory] = true
		}

		var itemProgress func(float64, string)
		if onProgress != nil {
			itemProgress = func(percent float64, _ string) {
				overall := overallBatchPercent(index, total, percent)
				onProgress(models.JobProgress{
					Current: overall,
					Total:   jobProgressTotal,
					Stage:   chapterStage,
					Message: audioProgressMessage(chapterStage, index, total, overall),
				})
			}
		}

		start := floatDetail(rangeInfo, "start")
		end := floatDetail(rangeInfo, "end")
		cutErr := engine.CutChapter(ctx, t.probe, t.runner, engine.ChapterCutRequest{
			InputPath:    planned.InputPath,
			OutputPath:   planned.OutputPath,
			StartSeconds: start,
			EndSeconds:   end,
			Format:       format,
		}, itemProgress)
		if cutErr != nil {
			jobErr := mapAudioError(cutErr)
			if firstErr == nil {
				firstErr = jobErr
			}
			groupSuccess[directory] = false
			items = append(items, audioPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			continue
		}

		probed, ok := probeAudioFileOutput(ctx, planned.OutputPath)
		if !ok {
			jobErr := &models.JobError{
				Code:    engine.ErrorCodeChapterVerifyFailed,
				Message: fmt.Sprintf("%s did not probe as a playable audio file", filepath.Base(planned.OutputPath)),
			}
			if firstErr == nil {
				firstErr = jobErr
			}
			groupSuccess[directory] = false
			items = append(items, audioPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			continue
		}
		groupDurations[directory] += probed.DurationSeconds

		items = append(items, models.JobResultItem{
			InputPath:   planned.InputPath,
			OutputPath:  planned.OutputPath,
			Outputs:     []string{planned.OutputPath},
			OutputCount: 1,
			Success:     true,
			Message:     fmt.Sprintf("Chapter %d written.", intDetail(rangeInfo, "index")),
			Details: map[string]any{
				"chapterIndex": intDetail(rangeInfo, "index"),
				"start":        start,
				"end":          end,
				"duration":     end - start,
				"title":        stringDetail(rangeInfo, "title"),
				"codec":        probed.Codec,
			},
		})
	}

	items = append(items, chapterSummaries(groupOrder, groupSuccess, groupDurations, sources, ranges, plan.Outputs, cutStrategy)...)

	return items, firstErr
}

// chapterSummaries appends one entry per input directory that finished cleanly.
// The entry carries the count and the advisory duration delta. A retry plan
// holds only the failed chapters, so a partial directory is skipped instead of
// reporting an incomplete count as the whole split.
func chapterSummaries(order []string, success map[string]bool, durations, sources map[string]float64, ranges map[string]map[string]any, outputs []models.PlannedOutput, cutStrategy string) []models.JobResultItem {
	plannedPerDir := make(map[string]int)
	for _, output := range outputs {
		plannedPerDir[filepath.Dir(output.OutputPath)]++
	}

	summaries := make([]models.JobResultItem, 0, len(order))
	for _, directory := range order {
		if !success[directory] {
			continue
		}

		chapterPaths := make([]string, 0)
		fullCount := 0
		inputPath := ""
		for _, output := range outputs {
			if filepath.Dir(output.OutputPath) == directory {
				chapterPaths = append(chapterPaths, output.OutputPath)
			}
		}
		for _, rangeInfo := range ranges {
			if stringDetail(rangeInfo, "directory") != directory {
				continue
			}
			fullCount++
			if inputPath == "" {
				inputPath = stringDetail(rangeInfo, "input")
			}
		}
		if fullCount == 0 || plannedPerDir[directory] != fullCount || len(chapterPaths) != fullCount {
			continue
		}

		sourceDuration := sources[directory]
		delta := durations[directory] - sourceDuration
		details := map[string]any{
			"chapterCount":         fullCount,
			"totalDurationSeconds": durations[directory],
			"durationDeltaSeconds": delta,
			"cutStrategy":          cutStrategy,
		}
		if sourceDuration > 0 {
			details["sourceDurationSeconds"] = sourceDuration
		}

		summaries = append(summaries, models.JobResultItem{
			InputPath:   inputPath,
			OutputPath:  directory,
			Outputs:     chapterPaths,
			OutputCount: fullCount,
			Success:     true,
			Message:     fmt.Sprintf("Split into %d chapters.", fullCount),
			Details:     details,
		})
	}

	return summaries
}

func chapterRangesByPath(plan models.PlanJobResponse) map[string]map[string]any {
	byPath := make(map[string]map[string]any)
	for _, raw := range chapterRanges(plan) {
		if path := stringDetail(raw, "path"); path != "" {
			byPath[path] = raw
		}
	}

	return byPath
}

func chapterRanges(plan models.PlanJobResponse) []map[string]any {
	switch typed := plan.EffectiveOptions["chapterRanges"].(type) {
	case []map[string]any:
		return typed
	case []any:
		ranges := make([]map[string]any, 0, len(typed))
		for _, entry := range typed {
			if mapped, ok := entry.(map[string]any); ok {
				ranges = append(ranges, mapped)
			}
		}
		return ranges
	default:
		return nil
	}
}

func chapterSources(plan models.PlanJobResponse) map[string]float64 {
	sources := make(map[string]float64)
	switch typed := plan.EffectiveOptions["chapterSources"].(type) {
	case map[string]any:
		for directory, value := range typed {
			switch number := value.(type) {
			case float64:
				sources[directory] = number
			case int:
				sources[directory] = float64(number)
			}
		}
	case map[string]float64:
		for directory, value := range typed {
			sources[directory] = value
		}
	}

	return sources
}

func stringDetail(details map[string]any, key string) string {
	if details == nil {
		return ""
	}
	if value, ok := details[key].(string); ok {
		return value
	}

	return ""
}

func floatDetail(details map[string]any, key string) float64 {
	if details == nil {
		return 0
	}
	switch value := details[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	default:
		return 0
	}
}

func intDetail(details map[string]any, key string) int {
	if details == nil {
		return 0
	}
	switch value := details[key].(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}
