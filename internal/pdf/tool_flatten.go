package pdf

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFFlatten locks form fields and/or flattens annotations visually.
	ToolIDPDFFlatten = "tool.pdf.flatten"

	flattenOutputSuffix = "_flattened"

	flattenOptionMode = "mode"
)

// FlattenTool offers the two honest flattening operations PDFs allow here:
// locking form fields read-only, and a Ghostscript print flatten that draws
// annotation appearances into the page and removes the annotation objects.
type FlattenTool struct{}

func NewFlattenTool() *FlattenTool {
	return &FlattenTool{}
}

func (t *FlattenTool) ID() string {
	return ToolIDPDFFlatten
}

func (t *FlattenTool) Capability() string {
	return ToolIDPDFFlatten
}

func (t *FlattenTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Flatten",
		Description:      "Lock form fields read-only or visually flatten annotations into the page",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "flatten", "lock", "annotations", "forms"},
		ResourceClass:    "cpu",
	}
}

func (t *FlattenTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *FlattenTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves `<stem>_flattened.pdf` and, for lock, proves the input has form
// fields. Annotation modes need Ghostscript; a missing binary is a typed
// dependency error before anything is written.
func (t *FlattenTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := flattenReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	if parsed.Options.Mode != engine.FlattenModeLock && !engine.GhostscriptLookPath() {
		return planFailure(plan, mapPageOpError(&engine.PageOpError{
			Code:    engine.ErrorCodeFlattenGhostscriptMissing,
			Message: "Ghostscript is required for the annotations and both modes; install ghostscript and try again",
		}))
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
		if pageCount > engine.FlattenMaxPageCount {
			return planFailure(plan, mapPageOpError(&engine.PageOpError{
				Code:    engine.ErrorCodeFlattenPageLimit,
				Message: fmt.Sprintf("%s has %d pages; flatten is limited to %d pages", filepath.Base(inputPath), pageCount, engine.FlattenMaxPageCount),
				Details: map[string]any{"pageCount": pageCount, "limit": engine.FlattenMaxPageCount},
			}))
		}
		if parsed.Options.Mode == engine.FlattenModeLock {
			if _, listErr := engine.ListFormFields(ctx, inputPath); listErr != nil {
				return planFailure(plan, mapPageOpError(listErr))
			}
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

		planned := planFlattenOutput(inputPath, filepath.Clean(targetDir), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	if parsed.Options.Mode != engine.FlattenModeLock {
		warnings = append(warnings, "Ghostscript redraws the page: annotation appearances become page content and annotation objects are removed. This is a visual/print flatten, not an Acrobat AcroForm flatten.")
	}

	plan.Success = true
	plan.Message = flattenPlanMessage(parsed.Options.Mode, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{flattenOptionMode: parsed.Options.Mode}

	return plan, nil
}

func planFlattenOutput(inputPath, dir string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}
	base := stem + flattenOutputSuffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, "pdf", used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.pdf already exists. Saving as %s.", base, filepath.Base(outputPath)))
	}

	return planned
}

func (t *FlattenTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := flattenReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeFlattenMissingResult, "flatten execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *FlattenTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := flattenReqFields(req)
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

// ExecutePlan flattens exactly the planned outputs and reports the method and
// the measured annotation/field counts in Details.
func (t *FlattenTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := flattenReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	items := make([]models.JobResultItem, len(plan.Outputs))
	itemErrors := make([]*models.JobError, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	progress := newPDFBatchProgress(len(plan.Outputs), onProgress)

	runErr := utils.ParallelForIndex(ctx, len(plan.Outputs), pdfBatchWorkerCount(), func(ctx context.Context, i int) error {
		planned := plan.Outputs[i]
		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		outcome, flattenErr := engine.FlattenPDF(ctx, planned.InputPath, planned.OutputPath, parsed.Options)
		if flattenErr != nil {
			jobErr := mapPageOpError(flattenErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = flattenSuccessMessage(parsed.Options.Mode)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = map[string]any{
				"pageCount":            outcome.PageCount,
				"annotationCount":      outcome.AnnotationCount,
				"fieldCount":           outcome.FieldCount,
				"method":               outcome.Method,
				"visual":               outcome.Visual,
				"contentDigestChanged": outcome.ContentDigestChanged,
			}
		}

		items[i] = item
		completed[i] = true
		progress.itemCompleted()

		return nil
	})

	if runErr != nil {
		if ctx.Err() != nil {
			return completedPDFBatchItems(items, completed), &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeFlattenFailed, "batch flatten operation failed", map[string]any{"cause": runErr.Error()})
	}

	fileErrors := make([]map[string]any, 0)
	for i, jobErr := range itemErrors {
		if jobErr == nil {
			continue
		}
		fileErrors = append(fileErrors, map[string]any{
			"path":    plan.Outputs[i].InputPath,
			"code":    jobErr.DetailCode,
			"message": jobErr.Message,
		})
	}
	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(engine.ErrorCodeFlattenFailed, "one or more files failed in the batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type flattenRequestFields struct {
	pageOpRequestFields
	Mode    string
	Options engine.FlattenOptions
}

func flattenReqFields(req models.JobRequest) (flattenRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return flattenRequestFields{}, parseErr
	}

	mode := strings.ToLower(strings.TrimSpace(optionString(req.Options, flattenOptionMode)))
	if mode == "" {
		mode = engine.FlattenModeLock
	}
	options := engine.FlattenOptions{Mode: mode}
	if optionErr := engine.ValidateFlattenOptions(options); optionErr != nil {
		return flattenRequestFields{}, mapPageOpError(optionErr)
	}

	return flattenRequestFields{
		pageOpRequestFields: base,
		Mode:                base.Mode,
		Options:             options,
	}, nil
}

func flattenPlanMessage(mode string, count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	switch mode {
	case engine.FlattenModeAnnotations:
		return fmt.Sprintf("Ready to visually flatten the annotations of %s.", noun)
	case engine.FlattenModeBoth:
		return fmt.Sprintf("Ready to lock and visually flatten %s.", noun)
	default:
		return fmt.Sprintf("Ready to lock the form fields of %s.", noun)
	}
}

func flattenSuccessMessage(mode string) string {
	switch mode {
	case engine.FlattenModeAnnotations:
		return "PDF annotations flattened"
	case engine.FlattenModeBoth:
		return "PDF fields locked and annotations flattened"
	default:
		return "PDF form fields locked"
	}
}
