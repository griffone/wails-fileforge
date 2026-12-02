package pdf

import (
	"context"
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
	// ToolIDPDFConformance checks PDF/A and PDF/UA readiness and, when veraPDF
	// is installed, runs the authoritative validator.
	ToolIDPDFConformance = "tool.pdf.conformance"

	conformanceOutputSuffix = "_conformance"

	conformanceOptionProfile = "profile"
	conformanceOptionMode    = "mode"

	// conformanceDefaultProfile is the most useful archival target and the one
	// most tools in the app produce.
	conformanceDefaultProfile = engine.ConformanceProfilePDFA2B
)

// ConformanceTool writes a JSON conformance report next to each input PDF. It
// never rewrites the input. The built-in result is a readiness check, not a
// certificate; only veraPDF's authoritative mode is a standard validation run.
type ConformanceTool struct{}

func NewConformanceTool() *ConformanceTool {
	return &ConformanceTool{}
}

func (t *ConformanceTool) ID() string {
	return ToolIDPDFConformance
}

func (t *ConformanceTool) Capability() string {
	return ToolIDPDFConformance
}

func (t *ConformanceTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Conformance",
		Description:      "Check PDF/A and PDF/UA readiness, or validate against a profile with veraPDF",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"json"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "pdfa", "pdfua", "conformance", "accessibility", "verapdf"},
		ResourceClass:    "cpu",
	}
}

func (t *ConformanceTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ConformanceTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one `<stem>_conformance.json` per input. In authoritative mode
// a missing veraPDF binary is a typed dependency error before anything runs.
func (t *ConformanceTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := conformanceReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	if parsed.ToolMode == engine.ConformanceModeAuthoritative {
		if _, found := engine.VeraPDFPath(); !found {
			return planFailure(plan, mapPageOpError(&engine.PageOpError{
				Code:    engine.ErrorCodeConformanceEngineRequired,
				Message: "authoritative PDF/A and PDF/UA validation needs the veraPDF CLI; " + engine.ConformanceEngineInstallGuidance,
				Details: map[string]any{"engine": "verapdf", "guidance": engine.ConformanceEngineInstallGuidance},
			}))
		}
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

		planned := planConformanceOutput(inputPath, filepath.Clean(targetDir), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = conformancePlanMessage(parsed.ToolMode, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = conformanceEffectiveOptions(parsed)

	return plan, nil
}

func planConformanceOutput(inputPath, dir string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}
	base := stem + conformanceOutputSuffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, "json", used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.json already exists. Saving as %s.", base, filepath.Base(outputPath)))
	}

	return planned
}

func (t *ConformanceTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := conformanceReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeConformanceFailed, "conformance execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *ConformanceTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := conformanceReqFields(req)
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

// ExecutePlan runs exactly the planned outputs. A non-compliant PDF is still a
// successful inspection: item.Success reports whether the report was produced,
// and the verdict is in the report and Details.
func (t *ConformanceTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := conformanceReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	parsed = plannedConformanceOptions(plan, parsed)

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

		report, analyzeErr := engine.AnalyzeConformance(ctx, planned.InputPath, parsed.Profile, parsed.ToolMode)
		if analyzeErr != nil {
			jobErr := mapPageOpError(analyzeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if writeErr := engine.WriteConformanceReport(planned.OutputPath, report); writeErr != nil {
			jobErr := mapPageOpError(writeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if verifyErr := engine.VerifyConformanceReport(planned.OutputPath, parsed.Profile, parsed.ToolMode); verifyErr != nil {
			_ = os.Remove(planned.OutputPath)
			jobErr := mapPageOpError(verifyErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = conformanceSuccessMessage(report)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = conformanceDetails(report, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeConformanceFailed, "batch conformance check failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeConformanceFailed, "one or more files failed in the conformance batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type conformanceRequestFields struct {
	pageOpRequestFields
	Profile  string
	ToolMode string
}

func conformanceReqFields(req models.JobRequest) (conformanceRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return conformanceRequestFields{}, parseErr
	}

	profile, profileErr := conformanceStringOption(req.Options, conformanceOptionProfile, engine.ErrorCodeConformanceProfileInvalid)
	if profileErr != nil {
		return conformanceRequestFields{}, profileErr
	}
	profile = strings.ToLower(profile)
	if profile == "" {
		profile = conformanceDefaultProfile
	}
	mode, modeErr := conformanceStringOption(req.Options, conformanceOptionMode, engine.ErrorCodeConformanceModeInvalid)
	if modeErr != nil {
		return conformanceRequestFields{}, modeErr
	}
	mode = strings.ToLower(mode)
	if mode == "" {
		mode = engine.ConformanceModeReadiness
	}
	if optionErr := engine.ValidateConformanceOptions(profile, mode); optionErr != nil {
		return conformanceRequestFields{}, mapPageOpError(optionErr)
	}

	return conformanceRequestFields{
		pageOpRequestFields: base,
		Profile:             profile,
		ToolMode:            mode,
	}, nil
}

// conformanceStringOption rejects a non-string value instead of silently
// falling back to the default. A missing or null option is still the default.
func conformanceStringOption(options map[string]any, key, code string) (string, *models.JobError) {
	if options == nil {
		return "", nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", pageOpRequestError(code, fmt.Sprintf("options.%s must be a string", key))
	}

	return strings.TrimSpace(value), nil
}

// plannedConformanceOptions prefers the plan's resolved values so a retried
// subset cannot drift from the request that produced it.
func plannedConformanceOptions(plan models.PlanJobResponse, parsed conformanceRequestFields) conformanceRequestFields {
	if plan.EffectiveOptions == nil {
		return parsed
	}
	if profile := strings.ToLower(strings.TrimSpace(optionString(plan.EffectiveOptions, conformanceOptionProfile))); profile != "" {
		parsed.Profile = profile
	}
	if mode := strings.ToLower(strings.TrimSpace(optionString(plan.EffectiveOptions, conformanceOptionMode))); mode != "" {
		parsed.ToolMode = mode
	}

	return parsed
}

func conformanceEffectiveOptions(parsed conformanceRequestFields) map[string]any {
	return map[string]any{
		conformanceOptionProfile: parsed.Profile,
		conformanceOptionMode:    parsed.ToolMode,
	}
}

func conformanceDetails(report engine.ConformanceReport, reportPath string) map[string]any {
	return map[string]any{
		"profile":       report.Profile,
		"mode":          report.Mode,
		"authoritative": report.Authoritative,
		"reportPath":    reportPath,
		"ready":         conformanceReady(report),
		"summary": map[string]any{
			"pass":    report.Summary.Pass,
			"fail":    report.Summary.Fail,
			"warn":    report.Summary.Warn,
			"unknown": report.Summary.Unknown,
		},
		"checks":      report.Checks,
		"failedRules": report.FailedRules,
	}
}

// conformanceReady follows the authoritative verdict when veraPDF ran, because
// readiness checks remain informational context in that mode. Without veraPDF,
// any failed readiness check means the file is not ready.
func conformanceReady(report engine.ConformanceReport) bool {
	if !report.Authoritative {
		return report.Summary.Fail == 0
	}
	for _, check := range report.Checks {
		if check.ID == "authoritative-validation" {
			return check.Status == engine.ConformanceStatusPass
		}
	}

	return len(report.FailedRules) == 0
}

func conformancePlanMessage(mode string, count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}
	if mode == engine.ConformanceModeAuthoritative {
		return fmt.Sprintf("Ready to validate %s with veraPDF.", noun)
	}

	return fmt.Sprintf("Ready to check %s for PDF/A or PDF/UA readiness.", noun)
}

func conformanceSuccessMessage(report engine.ConformanceReport) string {
	if report.Authoritative {
		if conformanceReady(report) {
			return fmt.Sprintf("veraPDF reports compliance with %s", conformanceProfileLabel(report.Profile))
		}
		if len(report.FailedRules) == 0 {
			return fmt.Sprintf("veraPDF did not report compliance with %s and listed no failed rules", conformanceProfileLabel(report.Profile))
		}
		return fmt.Sprintf("veraPDF reports %d failed rule(s) for %s", len(report.FailedRules), conformanceProfileLabel(report.Profile))
	}

	if report.Summary.Fail == 0 {
		return fmt.Sprintf("%s readiness report written; this is not a certificate", conformanceProfileLabel(report.Profile))
	}
	return fmt.Sprintf("%s readiness found %d failing check(s); report written (not a certificate)", conformanceProfileLabel(report.Profile), report.Summary.Fail)
}

func conformanceProfileLabel(profile string) string {
	if resolved, ok := engine.ResolveConformanceProfile(profile); ok {
		return resolved.Label
	}

	return profile
}
