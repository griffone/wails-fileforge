package recipes

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/tools"
)

func newScanToPDFTestService(t *testing.T, ocr tools.Tool) (*Service, *jobhistory.Store, *eventRecorder) {
	t.Helper()

	return newTestServiceWith(t, func(reg *registry.Registry) {
		mustRegisterTool(t, reg, pdf.NewImagesToPDFTool())
		mustRegisterTool(t, reg, ocr)
	})
}

func TestPlanScanToPDFCombinesImages(t *testing.T) {
	service, _, _ := newScanToPDFTestService(t, pdf.NewOCRTool())

	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "page-1.png"),
		filepath.Join(dir, "page-2.png"),
		filepath.Join(dir, "page-3.png"),
	}
	for _, input := range inputs {
		writeRecipePNG(t, input, 800, 1000, false)
	}

	plan := service.Plan(models.RecipeRequest{
		RecipeID:   RecipeIDScanToPDF,
		InputPaths: inputs,
	})
	if !plan.Success {
		t.Fatalf("expected a successful plan, got %+v", plan.Error)
	}
	if plan.Recipe == nil || plan.Recipe.ID != RecipeIDScanToPDF {
		t.Fatalf("expected the Scan to PDF recipe, got %+v", plan.Recipe)
	}
	if len(plan.Recipe.Steps) != 3 {
		t.Fatalf("expected three steps, got %+v", plan.Recipe.Steps)
	}
	if plan.Recipe.Steps[0].ToolID != pdf.ToolIDPDFImages {
		t.Fatalf("expected the images step, got %+v", plan.Recipe.Steps[0])
	}
	if plan.Recipe.Steps[1].ToolID != pdf.ToolIDPDFOCR {
		t.Fatalf("expected the OCR step, got %+v", plan.Recipe.Steps[1])
	}
	if plan.Recipe.Steps[2].ToolID != "" {
		t.Fatalf("expected a tool-less verify step, got %+v", plan.Recipe.Steps[2])
	}

	want := filepath.Join(dir, "page-1_scan.pdf")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != want {
		t.Fatalf("expected one output %q, got %+v", want, plan.Outputs)
	}
	if plan.OutputDir != dir {
		t.Fatalf("expected the output folder to default to %q, got %q", dir, plan.OutputDir)
	}
	if !warningsContain(plan.Warnings, "one page") {
		t.Fatalf("expected the one-page-per-image note, got %+v", plan.Warnings)
	}
}

func TestPlanScanToPDFOrientationAndCollision(t *testing.T) {
	service, _, _ := newScanToPDFTestService(t, pdf.NewOCRTool())

	dir := t.TempDir()
	input := filepath.Join(dir, "wide.png")
	writeRecipePNG(t, input, 1400, 900, false)

	plan := service.Plan(models.RecipeRequest{
		RecipeID:   RecipeIDScanToPDF,
		InputPaths: []string{input},
	})
	if !plan.Success {
		t.Fatalf("expected a successful plan, got %+v", plan.Error)
	}

	want := filepath.Join(dir, "wide_scan.pdf")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("expected %q, got %+v", want, plan.Outputs)
	}
	if err := os.WriteFile(want, []byte("%PDF-1.7 existing"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}

	collision := service.Plan(models.RecipeRequest{
		RecipeID:   RecipeIDScanToPDF,
		InputPaths: []string{input},
	})
	if !collision.Success {
		t.Fatalf("expected the collision-safe plan to succeed, got %+v", collision.Error)
	}
	wantCollision := filepath.Join(dir, "wide_scan-2.pdf")
	if collision.Outputs[0].OutputPath != wantCollision {
		t.Fatalf("expected %q, got %+v", wantCollision, collision.Outputs)
	}
	if !warningsContain(collision.Warnings, "already exists") {
		t.Fatalf("expected an already-exists warning, got %+v", collision.Warnings)
	}
}

func TestPlanScanToPDFRejectsInvalidRequests(t *testing.T) {
	service, _, _ := newScanToPDFTestService(t, pdf.NewOCRTool())

	dir := t.TempDir()
	valid := filepath.Join(dir, "page.png")
	writeRecipePNG(t, valid, 400, 500, false)
	unsupported := filepath.Join(dir, "page.webp")
	if err := os.WriteFile(unsupported, []byte("not a png"), 0o644); err != nil {
		t.Fatalf("write unsupported fixture: %v", err)
	}

	cases := []struct {
		name       string
		request    models.RecipeRequest
		wantDetail string
	}{
		{
			name:       "no images",
			request:    models.RecipeRequest{RecipeID: RecipeIDScanToPDF},
			wantDetail: "RECIPE_INVALID_INPUT",
		},
		{
			name:       "unsupported image",
			request:    models.RecipeRequest{RecipeID: RecipeIDScanToPDF, InputPaths: []string{unsupported}},
			wantDetail: "RECIPE_SCAN_UNSUPPORTED_IMAGE",
		},
		{
			name:       "missing image",
			request:    models.RecipeRequest{RecipeID: RecipeIDScanToPDF, InputPaths: []string{filepath.Join(dir, "missing.png")}},
			wantDetail: "RECIPE_INPUT_MISSING",
		},
		{
			name:       "duplicate image",
			request:    models.RecipeRequest{RecipeID: RecipeIDScanToPDF, InputPaths: []string{valid, valid}},
			wantDetail: "RECIPE_INVALID_INPUT",
		},
		{
			name: "unknown page size",
			request: models.RecipeRequest{
				RecipeID:   RecipeIDScanToPDF,
				InputPaths: []string{valid},
				Options:    map[string]any{scanToPDFOptionPageSize: "a3"},
			},
			wantDetail: "RECIPE_OPTION_INVALID_VALUE",
		},
		{
			name: "unknown orientation",
			request: models.RecipeRequest{
				RecipeID:   RecipeIDScanToPDF,
				InputPaths: []string{valid},
				Options:    map[string]any{scanToPDFOptionOrientation: "diagonal"},
			},
			wantDetail: "RECIPE_OPTION_INVALID_VALUE",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plan := service.Plan(testCase.request)
			if plan.Success {
				t.Fatalf("expected the plan to fail, got %+v", plan)
			}
			if plan.Error == nil || plan.Error.DetailCode != testCase.wantDetail {
				t.Fatalf("expected detail %q, got %+v", testCase.wantDetail, plan.Error)
			}
			if plan.Message == "" {
				t.Fatal("expected a human readable plan message")
			}
		})
	}
}

func TestPlanScanToPDFReportsMissingOCRAsRuntimeDependency(t *testing.T) {
	unavailable := pdf.NewOCRToolWithDeps(nil, func(context.Context) engine.OCRCapabilities {
		return engine.OCRCapabilities{}
	})
	service, _, _ := newScanToPDFTestService(t, unavailable)

	dir := t.TempDir()
	input := filepath.Join(dir, "page.png")
	writeRecipePNG(t, input, 400, 500, false)

	plan := service.Plan(models.RecipeRequest{
		RecipeID:   RecipeIDScanToPDF,
		InputPaths: []string{input},
	})
	if plan.Success {
		t.Fatalf("expected the plan to fail, got %+v", plan)
	}
	if plan.Error == nil || plan.Error.Code != models.ErrorCodeRuntimeDepMissing {
		t.Fatalf("expected RUNTIME_DEP_MISSING, got %+v", plan.Error)
	}
}

func TestRunScanToPDFProducesSearchablePages(t *testing.T) {
	capabilities := requireCleanScanRuntime(t)
	service, history, _ := newScanToPDFTestService(t, pdf.NewOCRTool())

	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "scan-a.png"),
		filepath.Join(dir, "scan-b.png"),
	}
	for _, input := range inputs {
		writeRecipePNG(t, input, 700, 900, false)
	}

	run := service.Run(context.Background(), models.RecipeRequest{
		RecipeID:   RecipeIDScanToPDF,
		InputPaths: inputs,
	})
	if !run.Success {
		t.Fatalf("expected the recipe to be submitted, got %+v", run)
	}

	result := waitForRecipeTerminal(t, service, run.JobID)
	if result.Status != models.JobStatusSuccess {
		t.Fatalf("expected success, got %q (%s) error=%+v", result.Status, result.Message, result.Error)
	}

	output := filepath.Join(dir, "scan-a_scan.pdf")
	if len(result.Outputs) != 1 || result.Outputs[0] != output {
		t.Fatalf("expected output %q, got %+v", output, result.Outputs)
	}
	pages, err := api.PageCountFile(context.Background(), output)
	if err != nil {
		t.Fatalf("read page count: %v", err)
	}
	if pages != len(inputs) {
		t.Fatalf("expected %d pages, got %d", len(inputs), pages)
	}
	if result.Verification == nil || !result.Verification.Success {
		t.Fatalf("expected a passing verification, got %+v", result.Verification)
	}
	check := scanToPDFCheckByKey(*result.Verification, scanToPDFPageCountCheck)
	if check == nil || !check.Passed {
		t.Fatalf("expected a passing page count check, got %+v", check)
	}
	if len(result.Steps) != 3 || result.Steps[scanToPDFStepIndexOCR].Status != recipeStepStatusSuccess {
		t.Fatalf("expected the OCR step to succeed, got %+v", result.Steps)
	}
	if capabilities.PDFToText {
		text, available := engine.ExtractPDFText(context.Background(), nil, output)
		if available && engine.CountTextCharacters(text) > 0 {
			t.Logf("recognized %d characters with language %q", engine.CountTextCharacters(text), capabilities.RecommendedLanguage)
		}
	}

	entries := history.List()
	if len(entries) != 1 || entries[0].ToolID != scanToPDFHistoryToolID {
		t.Fatalf("expected one scan history entry, got %+v", entries)
	}
}

func scanToPDFCheckByKey(report models.VerificationReport, key string) *models.VerificationCheck {
	for index := range report.Outputs {
		for checkIndex := range report.Outputs[index].Checks {
			if report.Outputs[index].Checks[checkIndex].Key == key {
				return &report.Outputs[index].Checks[checkIndex]
			}
		}
	}

	return nil
}
