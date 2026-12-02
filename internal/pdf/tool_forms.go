package pdf

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFForms lists, fills and locks AcroForm fields.
	ToolIDPDFForms = "tool.pdf.forms"

	formsOutputSuffixList = "_form"
	formsOutputSuffixFill = "_filled"
	formsOutputSuffixLock = "_locked"

	formsOutputExtensionPDF  = "pdf"
	formsOutputExtensionJSON = "json"

	formsOptionMode     = "mode"
	formsOptionValues   = "values"
	formsOptionFormData = "formData"
	formsOptionCSVPath  = "csvPath"
	formsOptionCSVData  = "csvData"
	formsOptionLock     = "lock"
	formsModeList       = "list"
	formsModeFill       = "fill"
	formsModeLock       = "lock"
	formsSuccessList    = "PDF form fields listed"
	formsSuccessFill    = "PDF form filled"
	formsSuccessLock    = "PDF form fields locked"
)

// FormsTool reads, fills and locks AcroForm fields without changing the page
// count or geometry.
type FormsTool struct{}

func NewFormsTool() *FormsTool {
	return &FormsTool{}
}

func (t *FormsTool) ID() string {
	return ToolIDPDFForms
}

func (t *FormsTool) Capability() string {
	return ToolIDPDFForms
}

func (t *FormsTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Forms",
		Description:      "List, fill and lock AcroForm fields, including batch CSV values",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf", "json"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "forms", "acroform", "fill", "lock", "csv"},
		ResourceClass:    "cpu",
	}
}

func (t *FormsTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *FormsTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one output per input. list writes <stem>_form.json, fill writes
// <stem>_filled.pdf and lock writes <stem>_locked.pdf. Values are validated
// against the real field list in single mode; in a batch a bad row is reported
// as a warning and fails only its own item, so the rest of the batch survives.
func (t *FormsTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := formReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	csvTable, csvErr := formCSVFromRequest(req, parsed.ToolMode)
	if csvErr != nil {
		return planFailure(plan, csvErr)
	}
	if csvErr == nil && csvTable != nil {
		if shapeErr := validateFormCSVShape(*csvTable, parsed.InputPaths); shapeErr != nil {
			return planFailure(plan, shapeErr)
		}
	}

	commonValues, valuesErr := formValuesFromRequest(req, parsed.ToolMode)
	if valuesErr != nil {
		return planFailure(plan, valuesErr)
	}
	if parsed.ToolMode == formsModeFill && len(commonValues) == 0 && csvTable == nil {
		return planFailure(plan, pageOpRequestError(engine.ErrorCodeFormsValueInvalid, "fill mode needs values, formData or a CSV"))
	}

	warnings := make([]string, 0)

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
			warnings = append(warnings, fmt.Sprintf("%s could not be read; it will fail on its own.", filepath.Base(inputPath)))
			continue
		}
		if pageCount > engine.FormMaxPageCount {
			return planFailure(plan, mapPageOpError(&engine.PageOpError{
				Code:    engine.ErrorCodeFormsPageLimit,
				Message: fmt.Sprintf("%s has %d pages; forms are limited to %d pages", filepath.Base(inputPath), pageCount, engine.FormMaxPageCount),
				Details: map[string]any{"pageCount": pageCount, "limit": engine.FormMaxPageCount},
			}))
		}

		fields, fieldErr := engine.ListFormFields(context.Background(), inputPath)
		if fieldErr != nil {
			if fieldErr.Code == engine.ErrorCodeProtectedInputPDF {
				return planFailure(plan, mapPageOpError(fieldErr))
			}
			if fieldErr.Code == engine.ErrorCodeFormsFieldLimit || fieldErr.Code == engine.ErrorCodeInvalidInputPDF {
				return planFailure(plan, mapPageOpError(fieldErr))
			}
			// No fields is fatal for every mode: list has nothing to export,
			// fill and lock have nothing to act on.
			return planFailure(plan, mapPageOpError(fieldErr))
		}

		if parsed.ToolMode == formsModeFill || parsed.ToolMode == formsModeLock {
			values, resolveErr := resolveFormValuesForInput(inputPath, parsed.InputPaths, commonValues, csvTable)
			if resolveErr != nil {
				return planFailure(plan, resolveErr)
			}
			if parsed.ToolMode == formsModeFill {
				if _, validateErr := engine.ValidateFormValues(fields, values); validateErr != nil {
					if len(parsed.InputPaths) == 1 {
						return planFailure(plan, mapPageOpError(validateErr))
					}
					warnings = append(warnings, fmt.Sprintf("%s: %s", filepath.Base(inputPath), validateErr.Message))
				}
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
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		planned := planFormOutput(inputPath, filepath.Clean(targetDir), parsed.ToolMode, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = formsPlanMessage(parsed.ToolMode, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = formEffectiveOptions(parsed)

	return plan, nil
}

// planFormOutput resolves one collision-safe output with the extension the mode
// writes. The base name is suffix-adjusted by outputplan, never the extension.
func planFormOutput(inputPath, dir, mode string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}

	suffix := formsOutputSuffixList
	extension := formsOutputExtensionJSON
	switch mode {
	case formsModeFill:
		suffix = formsOutputSuffixFill
		extension = formsOutputExtensionPDF
	case formsModeLock:
		suffix = formsOutputSuffixLock
		extension = formsOutputExtensionPDF
	}

	base := stem + suffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, extension, used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.%s already exists. Saving as %s.", base, extension, filepath.Base(outputPath)))
	}

	return planned
}

func (t *FormsTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := formReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeFormsMissingResult, "forms execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *FormsTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := formReqFields(req)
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

// ExecutePlan writes exactly the planned outputs. Each item carries the field
// list or the written values in Details so the page renders results without
// re-reading the file.
func (t *FormsTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := formReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	csvTable, _ := formCSVFromRequest(req, parsed.ToolMode)
	commonValues, _ := formValuesFromRequest(req, parsed.ToolMode)

	items := make([]models.JobResultItem, len(plan.Outputs))
	itemErrors := make([]*models.JobError, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	progress := newPDFBatchProgress(len(plan.Outputs), onProgress)
	inputPaths := make([]string, 0, len(plan.Outputs))
	for _, planned := range plan.Outputs {
		inputPaths = append(inputPaths, planned.InputPath)
	}

	runErr := utils.ParallelForIndex(ctx, len(plan.Outputs), pdfBatchWorkerCount(), func(ctx context.Context, i int) error {
		planned := plan.Outputs[i]
		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		details, jobErr := t.executeFormPlanned(ctx, parsed.ToolMode, parsed.Lock, planned, inputPaths, commonValues, csvTable)
		if jobErr != nil {
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = formsSuccessMessage(parsed.ToolMode)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = details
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeFormsFailed, "batch form operation failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeFormsFailed, "one or more files failed in the batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

func (t *FormsTool) executeFormPlanned(ctx context.Context, mode string, lock bool, planned models.PlannedOutput, inputPaths []string, commonValues map[string]any, csvTable *engine.FormCSVTable) (map[string]any, *models.JobError) {
	switch mode {
	case formsModeList:
		if err := engine.ExportFormJSON(ctx, planned.InputPath, planned.OutputPath); err != nil {
			return nil, mapPageOpError(err)
		}
		fields, listErr := engine.ListFormFields(ctx, planned.InputPath)
		if listErr != nil {
			return nil, mapPageOpError(listErr)
		}
		return map[string]any{
			"fields":     fields,
			"fieldCount": len(fields),
			"sidecar":    planned.OutputPath,
		}, nil
	case formsModeFill:
		values, resolveErr := resolveFormValuesForInput(planned.InputPath, inputPaths, commonValues, csvTable)
		if resolveErr != nil {
			return nil, resolveErr
		}
		outcome, fillErr := engine.FillFormFields(ctx, planned.InputPath, planned.OutputPath, values, lock)
		if fillErr != nil {
			return nil, mapPageOpError(fillErr)
		}
		return map[string]any{
			"fieldCount":   len(outcome.Fields),
			"filledFields": outcome.FilledFields,
			"filledCount":  len(outcome.FilledFields),
			"locked":       lock,
		}, nil
	case formsModeLock:
		outcome, lockErr := engine.LockFormFields(ctx, planned.InputPath, planned.OutputPath)
		if lockErr != nil {
			return nil, mapPageOpError(lockErr)
		}
		return map[string]any{
			"fieldCount":  len(outcome.Fields),
			"lockedCount": outcome.LockedCount,
			"locked":      true,
		}, nil
	default:
		return nil, pageOpRequestError(engine.ErrorCodeFormsModeInvalid, "mode must be list, fill or lock")
	}
}

type formRequestFields struct {
	pageOpRequestFields
	Mode     string
	ToolMode string
	Lock     bool
}

func formReqFields(req models.JobRequest) (formRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return formRequestFields{}, parseErr
	}

	toolMode := strings.ToLower(strings.TrimSpace(optionString(req.Options, formsOptionMode)))
	if toolMode == "" {
		toolMode = formsModeList
	}
	switch toolMode {
	case formsModeList, formsModeFill, formsModeLock:
	default:
		return formRequestFields{}, pageOpRequestError(engine.ErrorCodeFormsModeInvalid, "options.mode must be list, fill or lock")
	}

	lock, _, lockErr := nupBoolOption(req.Options, formsOptionLock)
	if lockErr != nil {
		return formRequestFields{}, lockErr
	}
	if lock && toolMode != formsModeFill {
		return formRequestFields{}, pageOpRequestError(engine.ErrorCodeFormsModeInvalid, "options.lock is only valid with mode fill")
	}

	return formRequestFields{
		pageOpRequestFields: base,
		Mode:                base.Mode,
		ToolMode:            toolMode,
		Lock:                lock,
	}, nil
}

func formValuesFromRequest(req models.JobRequest, toolMode string) (map[string]any, *models.JobError) {
	if toolMode != formsModeFill {
		return nil, nil
	}

	values := make(map[string]any)
	if raw, ok := req.Options[formsOptionFormData]; ok && raw != nil {
		text, isText := raw.(string)
		if !isText {
			return nil, pageOpRequestError(engine.ErrorCodeValidation, "options.formData must be a JSON string")
		}
		parsed, parseErr := engine.ParseFormJSON(text)
		if parseErr != nil {
			return nil, mapPageOpError(parseErr)
		}
		values = engine.MergeFormValues(values, parsed)
	}

	if raw, ok := req.Options[formsOptionValues]; ok && raw != nil {
		switch typed := raw.(type) {
		case map[string]any:
			values = engine.MergeFormValues(values, typed)
		case string:
			var decoded map[string]any
			if err := json.Unmarshal([]byte(typed), &decoded); err != nil {
				return nil, pageOpRequestError(engine.ErrorCodeValidation, "options.values must be an object")
			}
			values = engine.MergeFormValues(values, decoded)
		default:
			return nil, pageOpRequestError(engine.ErrorCodeValidation, "options.values must be an object")
		}
	}

	return values, nil
}

func formCSVFromRequest(req models.JobRequest, toolMode string) (*engine.FormCSVTable, *models.JobError) {
	if toolMode != formsModeFill {
		return nil, nil
	}

	rawData := ""
	if raw, ok := req.Options[formsOptionCSVData]; ok && raw != nil {
		text, isText := raw.(string)
		if !isText {
			return nil, pageOpRequestError(engine.ErrorCodeValidation, "options.csvData must be a string")
		}
		rawData = text
	}
	if rawData == "" {
		if path := strings.TrimSpace(optionString(req.Options, formsOptionCSVPath)); path != "" {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, pageOpRequestError(engine.ErrorCodeFormsCSVInvalid, fmt.Sprintf("the CSV file could not be read: %s", filepath.Base(path)))
			}
			rawData = string(data)
		}
	}
	if rawData == "" {
		return nil, nil
	}

	table, parseErr := engine.DecodeFormValuesCSV(rawData)
	if parseErr != nil {
		return nil, mapPageOpError(parseErr)
	}

	return &table, nil
}

func validateFormCSVShape(table engine.FormCSVTable, inputPaths []string) *models.JobError {
	if !table.HasFileColumn {
		if len(table.Rows) != len(inputPaths) {
			return pageOpRequestError(engine.ErrorCodeFormsCSVInputMismatch,
				fmt.Sprintf("the CSV has %d data rows for %d inputs; use one row per input or add a leading file column", len(table.Rows), len(inputPaths)))
		}
		return nil
	}

	used := make(map[string]struct{}, len(table.Rows))
	for _, row := range table.Rows {
		key := formCSVRowKey(row.Input)
		if _, duplicate := used[key]; duplicate {
			return pageOpRequestError(engine.ErrorCodeFormsCSVInputMismatch, fmt.Sprintf("the CSV names %s more than once", row.Input))
		}
		used[key] = struct{}{}
	}

	for _, inputPath := range inputPaths {
		if _, ok := used[formCSVRowKey(inputPath)]; !ok {
			if _, byName := used[formCSVRowKey(filepath.Base(inputPath))]; !byName {
				return pageOpRequestError(engine.ErrorCodeFormsCSVInputMismatch, fmt.Sprintf("the CSV has no row for %s", filepath.Base(inputPath)))
			}
		}
	}

	return nil
}

func resolveFormValuesForInput(inputPath string, inputPaths []string, commonValues map[string]any, table *engine.FormCSVTable) (map[string]any, *models.JobError) {
	values := make(map[string]any, len(commonValues))
	for key, value := range commonValues {
		values[key] = value
	}

	if table == nil {
		return values, nil
	}

	var rowValues map[string]any
	if table.HasFileColumn {
		key := formCSVRowKey(inputPath)
		nameKey := formCSVRowKey(filepath.Base(inputPath))
		for _, row := range table.Rows {
			rowKey := formCSVRowKey(row.Input)
			if rowKey == key || rowKey == nameKey {
				rowValues = row.Values
				break
			}
		}
	} else {
		for index, path := range inputPaths {
			if path == inputPath && index < len(table.Rows) {
				rowValues = table.Rows[index].Values
				break
			}
		}
	}

	if rowValues == nil {
		return values, nil
	}

	return engine.MergeFormValues(values, rowValues), nil
}

func formCSVRowKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	return strings.ToLower(filepath.Clean(trimmed))
}

func formEffectiveOptions(parsed formRequestFields) map[string]any {
	effective := map[string]any{
		formsOptionMode: parsed.ToolMode,
	}
	if parsed.ToolMode == formsModeFill {
		effective[formsOptionLock] = parsed.Lock
	}

	return effective
}

func formsPlanMessage(mode string, count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	switch mode {
	case formsModeFill:
		return fmt.Sprintf("Ready to fill %s.", noun)
	case formsModeLock:
		return fmt.Sprintf("Ready to lock the fields of %s.", noun)
	default:
		return fmt.Sprintf("Ready to list the fields of %s.", noun)
	}
}

func formsSuccessMessage(mode string) string {
	switch mode {
	case formsModeFill:
		return formsSuccessFill
	case formsModeLock:
		return formsSuccessLock
	default:
		return formsSuccessList
	}
}
