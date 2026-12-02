package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFEinvoice inspects the Factur-X or ZUGFeRD invoice XML embedded
	// in a PDF and reports structural and arithmetic findings.
	ToolIDPDFEinvoice = "tool.pdf.einvoice"

	einvoiceOutputSuffix = "_invoice"
)

// EinvoiceTool writes a JSON inspection report next to each input PDF. It is
// read-only: the input PDF is never rewritten, and a failed arithmetic check is
// still a successful inspection whose verdict lives in the report.
type EinvoiceTool struct{}

func NewEinvoiceTool() *EinvoiceTool {
	return &EinvoiceTool{}
}

func (t *EinvoiceTool) ID() string {
	return ToolIDPDFEinvoice
}

func (t *EinvoiceTool) Capability() string {
	return ToolIDPDFEinvoice
}

func (t *EinvoiceTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "E-Invoice Inspector",
		Description:      "Inspect Factur-X and ZUGFeRD invoice data, profile and arithmetic in a PDF",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"json"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "einvoice", "factur-x", "zugferd", "cii", "en16931"},
		ResourceClass:    "cpu",
	}
}

func (t *EinvoiceTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *EinvoiceTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one `<stem>_invoice.json` per input.
func (t *EinvoiceTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := einvoiceReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	for _, inputPath := range parsed.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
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

		planned := planEinvoiceOutput(inputPath, filepath.Clean(targetDir), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = einvoicePlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{}

	return plan, nil
}

func planEinvoiceOutput(inputPath, dir string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}
	base := stem + einvoiceOutputSuffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, "json", used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.json already exists. Saving as %s.", base, filepath.Base(outputPath)))
	}

	return planned
}

func (t *EinvoiceTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := einvoiceReqFields(req)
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
		// In single mode the per-item code is the truthful one: a missing or
		// malformed invoice is deterministic, while the batch wrapper is not.
		if !items[0].Success && items[0].Error != nil {
			return items[0], items[0].Error
		}
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeEinvoiceFailed, "e-invoice inspection returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *EinvoiceTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := einvoiceReqFields(req)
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

// ExecutePlan runs exactly the planned outputs. A file with a failed check is a
// successful inspection: item.Success reports whether the report was produced.
func (t *EinvoiceTool) ExecutePlan(ctx context.Context, _ models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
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

		report, analyzeErr := engine.AnalyzeEinvoice(ctx, planned.InputPath)
		if analyzeErr != nil {
			jobErr := mapPageOpError(analyzeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if writeErr := engine.WriteEinvoiceReport(planned.OutputPath, report); writeErr != nil {
			jobErr := mapPageOpError(writeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if verifyErr := engine.VerifyEinvoiceReport(planned.OutputPath, report.FileName); verifyErr != nil {
			_ = os.Remove(planned.OutputPath)
			jobErr := mapPageOpError(verifyErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = einvoiceSuccessMessage(report)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = einvoiceDetails(report, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeEinvoiceFailed, "batch e-invoice inspection failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeEinvoiceFailed, "one or more files failed in the e-invoice batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

// einvoiceReqFields reuses the page-op request shape and rejects every option
// this read-only tool does not read. outputDir is removed by the shared parser;
// anything left is a client mistake, not a value to ignore.
func einvoiceReqFields(req models.JobRequest) (pageOpRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return pageOpRequestFields{}, parseErr
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return pageOpRequestFields{}, pageOpRequestError(engine.ErrorCodeValidation, fmt.Sprintf("unknown option(s): %s; this tool reads no options", strings.Join(unknown, ", ")))
	}

	return base, nil
}

func einvoiceDetails(report engine.EinvoiceReport, reportPath string) map[string]any {
	return map[string]any{
		"profile":        report.Profile,
		"profileUrn":     report.ProfileURN,
		"attachmentName": report.AttachmentName,
		"reportPath":     reportPath,
		"pdfa3":          report.PDFA3,
		"valid":          report.Summary.Fail == 0,
		"summary": map[string]any{
			"pass": report.Summary.Pass,
			"fail": report.Summary.Fail,
			"warn": report.Summary.Warn,
		},
		"invoice": report.Invoice,
		"checks":  report.Checks,
		"note":    report.Note,
	}
}

func einvoicePlanMessage(count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	return fmt.Sprintf("Ready to inspect %s for embedded Factur-X or ZUGFeRD invoice data.", noun)
}

func einvoiceSuccessMessage(report engine.EinvoiceReport) string {
	name := strings.TrimSpace(report.Invoice.Number)
	if name == "" {
		name = "the embedded invoice"
	}
	if report.Summary.Fail == 0 {
		return fmt.Sprintf("%s (%s) inspected; %d check(s) passed, %d warning(s); not a certification", name, einvoiceProfileLabel(report.Profile), report.Summary.Pass, report.Summary.Warn)
	}

	return fmt.Sprintf("%s (%s) inspected; %d check(s) failed; report written (not a certification)", name, einvoiceProfileLabel(report.Profile), report.Summary.Fail)
}

func einvoiceProfileLabel(profile string) string {
	switch profile {
	case engine.EinvoiceProfileMinimum:
		return "MINIMUM"
	case engine.EinvoiceProfileBasicWL:
		return "BASIC WL"
	case engine.EinvoiceProfileBasic:
		return "BASIC"
	case engine.EinvoiceProfileEN16931:
		return "EN 16931"
	case engine.EinvoiceProfileExtended:
		return "EXTENDED"
	default:
		return profile
	}
}
