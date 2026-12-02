package pdf

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
)

const (
	// ToolIDPDFNUp imposes pages onto larger sheets, with optional booklet
	// imposition and blank padding.
	ToolIDPDFNUp = "tool.pdf.nup"

	nupOutputSuffix = "_nup"

	nupOptionPerSheet    = "perSheet"
	nupOptionPaper       = "paper"
	nupOptionOrientation = "orientation"
	nupOptionBorder      = "border"
	nupOptionBooklet     = "booklet"
	nupOptionBinding     = "binding"
)

// NUpTool applies n-up grid or booklet imposition to PDF pages.
type NUpTool struct{}

func NewNUpTool() *NUpTool {
	return &NUpTool{}
}

func (t *NUpTool) ID() string {
	return ToolIDPDFNUp
}

func (t *NUpTool) Capability() string {
	return ToolIDPDFNUp
}

func (t *NUpTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF N-up",
		Description:      "Place several pages on one sheet or impose a folded booklet",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "n-up", "booklet", "imposition", "pages"},
		ResourceClass:    "cpu",
	}
}

func (t *NUpTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *NUpTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the grid, paper, orientation and page cap, then resolves one
// collision-safe <stem>_nup.pdf per input without writing anything.
func (t *NUpTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := nupReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	if optionErr := engine.ValidateNUpOptions(parsed.Options); optionErr != nil {
		return planFailure(plan, mapPageOpError(optionErr))
	}

	for _, inputPath := range parsed.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}

	for _, inputPath := range parsed.InputPaths {
		pageCount, countErr := engine.PageOpPageCount(inputPath)
		if countErr != nil {
			if countErr.Code == engine.ErrorCodeProtectedInputPDF {
				return planFailure(plan, mapPageOpError(countErr))
			}
			continue
		}
		if pageCount > engine.NUpPageLimit {
			return planFailure(plan, mapPageOpError(&engine.PageOpError{
				Code:    engine.ErrorCodeNUpPageLimit,
				Message: fmt.Sprintf("%s has %d pages; n-up is limited to %d pages", filepath.Base(inputPath), pageCount, engine.NUpPageLimit),
				Details: map[string]any{"pageCount": pageCount, "limit": engine.NUpPageLimit},
			}))
		}
	}

	if parsed.OutputDir != "" {
		if destErr := engine.ValidatePageOpDestination(parsed.OutputDir); destErr != nil {
			return planFailure(plan, mapPageOpError(destErr))
		}
	}

	used := make(map[string]struct{}, len(parsed.InputPaths))
	for _, inputPath := range parsed.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.InputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), nupOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = nupPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = nupEffectiveOptions(parsed.Options)

	return plan, nil
}

func (t *NUpTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := nupReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}

	if parsed.Mode != "single" {
		jobErr := pageOpRequestError(engine.ErrorCodeValidation, "mode must be single")
		return pageOpFailureItem(parsed.InputPath, "", jobErr), jobErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeNUpMissingResult, "n-up execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *NUpTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := nupReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	if parsed.Mode != "batch" {
		return nil, pageOpRequestError(engine.ErrorCodeValidation, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan imposes exactly the planned outputs.
func (t *NUpTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := nupReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	options := parsed.Options
	if len(plan.EffectiveOptions) > 0 {
		if restored, restoreErr := nupOptionsFromEffective(plan.EffectiveOptions); restoreErr == nil {
			options = restored
		}
	}

	return executePageOpFilePlan(ctx, plan, onProgress, engine.ErrorCodeNUpFailed, "PDF n-up successful", func(ctx context.Context, planned models.PlannedOutput) error {
		if err := engine.NUp(ctx, planned.InputPath, planned.OutputPath, options); err != nil {
			return err
		}
		return nil
	})
}

type nupRequestFields struct {
	pageOpRequestFields
	Mode    string
	Options engine.NUpOptions
}

func nupReqFields(req models.JobRequest) (nupRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return nupRequestFields{}, parseErr
	}

	options := engine.NUpOptions{
		PerSheet:    2,
		Paper:       "A4",
		Orientation: engine.NUpOrientationPortrait,
		Border:      false,
		Booklet:     false,
		Binding:     engine.NUpBindingLong,
	}

	if value, present, err := pageOpIntOption(req.Options, nupOptionPerSheet); err != nil {
		return nupRequestFields{}, err
	} else if present {
		options.PerSheet = value
	}
	if value, present, err := nupBoolOption(req.Options, nupOptionBorder); err != nil {
		return nupRequestFields{}, err
	} else if present {
		options.Border = value
	}
	if value, present, err := nupBoolOption(req.Options, nupOptionBooklet); err != nil {
		return nupRequestFields{}, err
	} else if present {
		options.Booklet = value
	}
	if value := optionString(req.Options, nupOptionPaper); value != "" {
		options.Paper = value
	}
	if value := optionString(req.Options, nupOptionOrientation); value != "" {
		options.Orientation = strings.ToLower(value)
	}
	if value := optionString(req.Options, nupOptionBinding); value != "" {
		options.Binding = strings.ToLower(value)
	}

	return nupRequestFields{
		pageOpRequestFields: base,
		Mode:                base.Mode,
		Options:             options,
	}, nil
}

func nupBoolOption(options map[string]any, key string) (bool, bool, *models.JobError) {
	if options == nil {
		return false, false, nil
	}
	raw, ok := options[key]
	if !ok || raw == nil {
		return false, false, nil
	}
	value, isBool := raw.(bool)
	if !isBool {
		return false, true, pageOpRequestError(engine.ErrorCodeValidation, fmt.Sprintf("options.%s must be a boolean", key))
	}

	return value, true, nil
}

func nupOptionsFromEffective(effective map[string]any) (engine.NUpOptions, error) {
	options := engine.NUpOptions{
		PerSheet:    intOption(effective, nupOptionPerSheet),
		Paper:       optionString(effective, nupOptionPaper),
		Orientation: optionString(effective, nupOptionOrientation),
		Binding:     optionString(effective, nupOptionBinding),
	}
	if options.PerSheet == 0 || options.Paper == "" {
		return options, fmt.Errorf("missing effective options")
	}
	if value, ok := effective[nupOptionBorder].(bool); ok {
		options.Border = value
	}
	if value, ok := effective[nupOptionBooklet].(bool); ok {
		options.Booklet = value
	}

	return options, nil
}

func nupEffectiveOptions(options engine.NUpOptions) map[string]any {
	return map[string]any{
		nupOptionPerSheet:    options.PerSheet,
		nupOptionPaper:       options.Paper,
		nupOptionOrientation: options.Orientation,
		nupOptionBorder:      options.Border,
		nupOptionBooklet:     options.Booklet,
		nupOptionBinding:     options.Binding,
	}
}

func nupPlanMessage(count int) string {
	if count == 1 {
		return "Ready to impose 1 PDF."
	}

	return fmt.Sprintf("Ready to impose %d PDFs.", count)
}
