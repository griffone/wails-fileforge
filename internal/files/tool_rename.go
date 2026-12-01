package files

import (
	"context"
	"fmt"
	"math"
	"strings"

	"fileforge-desktop/internal/models"
)

// RenameTool renames files in place from a template.
type RenameTool struct{}

func NewRenameTool() *RenameTool {
	return &RenameTool{}
}

func (t *RenameTool) ID() string {
	return ToolIDFilesRename
}

func (t *RenameTool) Capability() string {
	return ToolIDFilesRename
}

func (t *RenameTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:      t.ID(),
		Name:        "Batch Rename",
		Description: "Rename files with a template, counters and metadata tokens",
		Domain:      "files",
		Capability:  t.Capability(),
		Version:     "1.0",
		// Any regular file can be renamed, so no extension filter is declared.
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{"*"},
		RuntimeDeps:      []string{},
		Tags:             []string{"rename", "files", "template", "counter", "batch"},
		ResourceClass:    "io",
	}
}

func (t *RenameTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *RenameTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves every rendered name and refuses unsafe renames. A failed plan
// still carries the full preview in EffectiveOptions, so the page can show the
// colliding names instead of only an error message.
func (t *RenameTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	request, parseErr := parseRenameRequest(req)
	if parseErr != nil {
		return renamePlanFailure(models.PlanJobResponse{Outputs: []models.PlannedOutput{}}, nil, parseErr)
	}

	plan, planErr := buildRenamePlan(request.inputPaths, request.options)

	if planErr == nil && request.options.confirmPlan != "" && request.options.confirmPlan != plan.Hash {
		planErr = renameError(
			ErrorCodeRenamePlanStale,
			"The files or settings changed since the preview; review and confirm again.",
			map[string]any{"expected": plan.Hash, "provided": request.options.confirmPlan},
		)
	}

	effective := renameEffectiveOptions(plan)
	response := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}
	if planErr != nil {
		return renamePlanFailure(response, effective, renameJobError(planErr))
	}

	outputs := make([]models.PlannedOutput, 0, len(plan.Entries))
	warnings := make([]string, 0)
	changed := 0
	for _, entry := range plan.Entries {
		for _, warning := range entry.Warnings {
			warnings = append(warnings, fmt.Sprintf("%s: %s", entry.SourceName, warning))
		}
		if !entry.Changed || entry.Problem != nil {
			continue
		}
		changed++

		planned := models.PlannedOutput{
			InputPath: entry.Source,
			// A rename produces no new artifact: it moves the file. The target
			// name travels in the effective options, so no planned output can
			// ever point at a file path that must not be written (R2).
			OutputKind: renameOutputKindFile,
		}
		for _, warning := range entry.Warnings {
			planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s: %s", entry.SourceName, warning))
		}
		outputs = append(outputs, planned)
	}

	response.Success = true
	response.Message = renamePlanMessage(changed)
	response.Outputs = outputs
	response.Warnings = warnings
	response.EffectiveOptions = effective

	return response, nil
}

// ExecutePlan renames exactly the planned files. It requires the confirmation
// hash the preview produced, so an unconfirmed, edited or stale plan is refused
// before a single file moves.
func (t *RenameTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	provided := optionString(req.Options, renameOptionConfirmPlan)
	expected := stringField(plan.EffectiveOptions, renameOptionConfirmPlan)

	if provided == "" {
		return nil, models.NewCanonicalJobError(
			ErrorCodeRenamePlanNotConfirmed,
			"Review the rename preview and confirm it before running.",
			nil,
		)
	}
	if expected == "" || provided != expected {
		return nil, models.NewCanonicalJobError(
			ErrorCodeRenamePlanStale,
			"The files or settings changed since the preview; review and confirm again.",
			map[string]any{"expected": expected, "provided": provided},
		)
	}

	if len(plan.Outputs) == 0 {
		return nil, models.NewCanonicalJobError(
			ErrorCodeRenameInputRequired,
			"Nothing to rename: every file already has the rendered name.",
			nil,
		)
	}

	entries := renameEntriesFromEffective(plan.EffectiveOptions)

	return executeRenamePlan(ctx, plan.Outputs, entries, onProgress)
}

// renameRequest is one parsed request before any file is read.
type renameRequest struct {
	inputPaths []string
	options    renameOptions
}

func parseRenameRequest(req models.JobRequest) (renameRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return renameRequest{}, renameJobError(renameError(ErrorCodeRenameOptionInvalid, "mode must be single or batch", nil))
	}
	if len(req.InputPaths) == 0 {
		return renameRequest{}, renameJobError(renameError(ErrorCodeRenameInputRequired, "Choose at least one file to rename.", nil))
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return renameRequest{}, renameJobError(renameError(ErrorCodeRenameInputRequired, "single mode requires exactly one file", nil))
	}
	if strings.TrimSpace(req.OutputDir) != "" || optionString(req.Options, "outputDir") != "" {
		return renameRequest{}, renameJobError(renameError(
			ErrorCodeRenameOptionInvalid,
			"Rename works in place; it cannot move files to another folder.",
			nil,
		))
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return renameRequest{}, renameJobError(renameError(ErrorCodeRenameInputRequired, "inputPaths contains an empty entry", nil))
		}
		inputPaths = append(inputPaths, trimmed)
	}

	options, optionErr := renameOptionsFromRequest(req.Options)
	if optionErr != nil {
		return renameRequest{}, optionErr
	}

	return renameRequest{inputPaths: inputPaths, options: options}, nil
}

func renameOptionsFromRequest(raw map[string]any) (renameOptions, *models.JobError) {
	options := renameOptions{
		template:    optionString(raw, renameOptionTemplate),
		start:       renameDefaultStart,
		step:        renameDefaultStep,
		pad:         renameDefaultPad,
		caseMode:    renameCaseKeep,
		normalize:   renameNormalizeNFC,
		confirmPlan: optionString(raw, renameOptionConfirmPlan),
	}

	if options.template == "" {
		return renameOptions{}, renameJobError(renameError(ErrorCodeRenameTemplateRequired, "options.template is required", nil))
	}

	if rawScope := optionString(raw, renameOptionScope); rawScope != "" && !strings.EqualFold(rawScope, renameScopeFiles) {
		return renameOptions{}, renameJobError(renameError(
			ErrorCodeRenameOptionInvalid,
			"scope supports files only; renaming folders is not available yet",
			map[string]any{"scope": rawScope},
		))
	}

	if value, present, err := renameOptionalInt(raw, renameOptionStart, ErrorCodeRenameCounterInvalid); err != nil {
		return renameOptions{}, err
	} else if present {
		options.start = value
	}
	if value, present, err := renameOptionalInt(raw, renameOptionStep, ErrorCodeRenameCounterInvalid); err != nil {
		return renameOptions{}, err
	} else if present {
		options.step = value
	}
	if value, present, err := renameOptionalInt(raw, renameOptionPad, ErrorCodeRenameCounterInvalid); err != nil {
		return renameOptions{}, err
	} else if present {
		options.pad = value
	}

	if options.start < 0 || options.start > renameMaxCounter {
		return renameOptions{}, renameJobError(renameError(
			ErrorCodeRenameCounterInvalid,
			fmt.Sprintf("start must be between 0 and %d", renameMaxCounter),
			map[string]any{"start": options.start},
		))
	}
	if options.step < 1 || options.step > renameMaxCounter {
		return renameOptions{}, renameJobError(renameError(
			ErrorCodeRenameCounterInvalid,
			fmt.Sprintf("step must be between 1 and %d", renameMaxCounter),
			map[string]any{"step": options.step},
		))
	}
	if options.pad < 1 || options.pad > renameMaxPad {
		return renameOptions{}, renameJobError(renameError(
			ErrorCodeRenameCounterInvalid,
			fmt.Sprintf("pad must be between 1 and %d", renameMaxPad),
			map[string]any{"pad": options.pad},
		))
	}

	if rawCase := optionString(raw, renameOptionCase); rawCase != "" {
		switch strings.ToLower(rawCase) {
		case renameCaseKeep:
			options.caseMode = renameCaseKeep
		case renameCaseLower:
			options.caseMode = renameCaseLower
		case renameCaseUpper:
			options.caseMode = renameCaseUpper
		default:
			return renameOptions{}, renameJobError(renameError(
				ErrorCodeRenameCaseInvalid,
				"case must be keep, lower or upper",
				map[string]any{"case": rawCase},
			))
		}
	}

	if rawNormalize := optionString(raw, renameOptionNormalize); rawNormalize != "" {
		switch strings.ToUpper(rawNormalize) {
		case renameNormalizeNFC:
			options.normalize = renameNormalizeNFC
		case renameNormalizeNFD:
			options.normalize = renameNormalizeNFD
		case strings.ToUpper(renameNormalizeNone):
			options.normalize = renameNormalizeNone
		default:
			return renameOptions{}, renameJobError(renameError(
				ErrorCodeRenameNormalizeInvalid,
				"normalize must be NFC, NFD or none",
				map[string]any{"normalize": rawNormalize},
			))
		}
	}

	return options, nil
}

// renameOptionalInt reads an optional whole-number option and rejects
// fractions and wrong types instead of coercing them.
func renameOptionalInt(raw map[string]any, key, code string) (int, bool, *models.JobError) {
	value, exists := raw[key]
	if !exists || value == nil {
		return 0, false, nil
	}

	switch typed := value.(type) {
	case int:
		return typed, true, nil
	case int32:
		return int(typed), true, nil
	case int64:
		return int(typed), true, nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return 0, true, renameJobError(renameError(code, fmt.Sprintf("options.%s must be a whole number", key), nil))
		}
		return int(typed), true, nil
	default:
		return 0, true, renameJobError(renameError(code, fmt.Sprintf("options.%s must be a number", key), nil))
	}
}

func renamePlanMessage(count int) string {
	if count == 1 {
		return "Ready to rename 1 file."
	}

	return fmt.Sprintf("Ready to rename %d files.", count)
}

// renamePlanFailure returns a failed plan that still carries the preview, so
// the page can list the offending names next to the error.
func renamePlanFailure(plan models.PlanJobResponse, effective map[string]any, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr
	if effective != nil {
		plan.EffectiveOptions = effective
	}

	return plan, jobErr
}

// renameOutputKindFile keeps the shared "file" output kind for the plan entry.
const renameOutputKindFile = "file"
