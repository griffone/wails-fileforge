package doc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"

	docengine "fileforge-desktop/internal/doc/engine"
	"fileforge-desktop/internal/models"
	pdfengine "fileforge-desktop/internal/pdf/engine"
)

const toMarkdownHTMLFixture = `<!doctype html>
<html><head><title>Tool fixture</title></head>
<body>
  <h1>Heading</h1>
  <p>Text with a <a href="https://example.com">link</a>.</p>
  <ul><li>One</li><li>Two</li></ul>
</body></html>`

func writeToMarkdownHTML(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(toMarkdownHTMLFixture), 0o644); err != nil {
		t.Fatalf("write html: %v", err)
	}

	return path
}

func emptyPDF(t *testing.T, pages int) []byte {
	t.Helper()

	pdf := gofpdf.New("P", "mm", "A4", "")
	for page := 0; page < pages; page++ {
		pdf.AddPage()
	}
	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		t.Fatalf("render pdf: %v", err)
	}

	return buffer.Bytes()
}

func TestToMarkdownPlanDefaults(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")

	plan, planErr := NewToMarkdownTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{htmlPath},
	})
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if got := filepath.Ext(plan.Outputs[0].OutputPath); got != ".md" {
		t.Errorf("output extension = %q, want .md", got)
	}

	effective := plan.EffectiveOptions
	if effective["extractImages"] != true || effective["headingStyle"] != "atx" ||
		effective["tableStyle"] != "pipe" || effective["frontMatter"] != false ||
		effective["ocrScannedPdf"] != false || effective["writeReport"] != false ||
		effective["maxPages"] != docengine.DefaultMaxPages {
		t.Errorf("effective options = %+v", effective)
	}

	if !strings.Contains(strings.Join(plan.Warnings, " "), "_assets") {
		t.Errorf("plan warnings = %v, want the asset warning", plan.Warnings)
	}
}

func TestToMarkdownPlanRejectsInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")

	tests := []struct {
		name    string
		request models.JobRequest
		code    string
	}{
		{
			name:    "heading style",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{htmlPath}, Options: map[string]any{"headingStyle": "underlined"}},
			code:    docengine.MarkdownCodeOptionInvalid,
		},
		{
			name:    "table style",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{htmlPath}, Options: map[string]any{"tableStyle": "grid"}},
			code:    docengine.MarkdownCodeOptionInvalid,
		},
		{
			name:    "max pages above cap",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{htmlPath}, Options: map[string]any{"maxPages": 5000}},
			code:    docengine.MarkdownCodeOptionInvalid,
		},
		{
			name:    "extract images type",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{htmlPath}, Options: map[string]any{"extractImages": "yes"}},
			code:    docengine.MarkdownCodeOptionInvalid,
		},
		{
			name:    "mode",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "many", InputPaths: []string{htmlPath}},
			code:    "DOC_TO_MARKDOWN_MODE_INVALID",
		},
		{
			name:    "unsupported extension",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{filepath.Join(dir, "page.rtf")}},
			code:    docengine.MarkdownCodeInputNotFound,
		},
		{
			name:    "explicit output extension",
			request: models.JobRequest{ToolID: ToolIDDocToMarkdown, Mode: "single", InputPaths: []string{htmlPath}, Options: map[string]any{"outputPath": filepath.Join(dir, "page.pdf")}},
			code:    docengine.MarkdownCodeOutputInvalid,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, planErr := NewToMarkdownTool().Plan(context.Background(), test.request)
			if planErr == nil || planErr.DetailCode != test.code {
				t.Fatalf("error = %+v, want detail code %s", planErr, test.code)
			}
		})
	}
}

func TestToMarkdownPlanWarnsWhenOCRIsEnabled(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")

	plan, planErr := NewToMarkdownTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{htmlPath},
		Options:    map[string]any{"ocrScannedPdf": true},
	})
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "OCR") {
		t.Errorf("warnings = %v, want the OCR warning", plan.Warnings)
	}
}

func TestToMarkdownPlanAdjustsCollidingOutput(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")
	if err := os.WriteFile(filepath.Join(dir, "page.md"), []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}

	plan, planErr := NewToMarkdownTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{htmlPath},
	})
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if got := filepath.Base(plan.Outputs[0].OutputPath); got != "page-2.md" {
		t.Errorf("output = %q, want page-2.md", got)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Warnings) == 0 {
		t.Errorf("adjusted = %v, warnings = %v", plan.Outputs[0].Adjusted, plan.Warnings)
	}
}

func TestToMarkdownExecuteWritesReport(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")
	outputDir := t.TempDir()

	item, execErr := NewToMarkdownTool().ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{htmlPath},
		OutputDir:  outputDir,
		Options:    map[string]any{"writeReport": true},
	})
	if execErr != nil {
		t.Fatalf("execute: %+v", execErr)
	}
	if !item.Success || item.OutputCount != 2 {
		t.Fatalf("item = %+v", item)
	}

	reportPath := item.Outputs[1]
	if filepath.Base(reportPath) != "page.report.json" {
		t.Errorf("report path = %q", reportPath)
	}
	payload, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var report docengine.MarkdownReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.SourceFormat != docengine.MarkdownFormatHTML {
		t.Errorf("sourceFormat = %q", report.SourceFormat)
	}

	counts, ok := item.Details["counts"].(map[string]any)
	if !ok {
		t.Fatalf("details counts = %#v", item.Details["counts"])
	}
	if counts["headings"] != 1 || counts["lists"] != 1 {
		t.Errorf("details counts = %v", counts)
	}
	if item.Details["sourceFormat"] != docengine.MarkdownFormatHTML {
		t.Errorf("details sourceFormat = %v", item.Details["sourceFormat"])
	}
}

func TestToMarkdownBatchPartialFailure(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "good.html")
	brokenPath := filepath.Join(dir, "broken.docx")
	if err := os.WriteFile(brokenPath, []byte("not a docx"), 0o644); err != nil {
		t.Fatalf("write broken docx: %v", err)
	}

	items, execErr := NewToMarkdownTool().ExecuteBatch(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "batch",
		InputPaths: []string{htmlPath, brokenPath},
		OutputDir:  t.TempDir(),
	}, nil)
	if execErr == nil {
		t.Fatal("expected a batch error for the broken input")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Errorf("first item failed: %+v", items[0].Error)
	}
	if items[1].Success || items[1].Error == nil {
		t.Fatalf("second item = %+v, want a failure", items[1])
	}
	if items[1].Error.DetailCode != docengine.MarkdownCodeInputInvalid {
		t.Errorf("second detail = %q", items[1].Error.DetailCode)
	}
}

func TestToMarkdownBatchKeepsPlanOrder(t *testing.T) {
	dir := t.TempDir()
	first := writeToMarkdownHTML(t, dir, "first.html")
	second := writeToMarkdownHTML(t, dir, "second.html")

	items, execErr := NewToMarkdownTool().ExecuteBatch(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "batch",
		InputPaths: []string{second, first},
		OutputDir:  t.TempDir(),
	}, nil)
	if execErr != nil {
		t.Fatalf("execute: %+v", execErr)
	}
	if len(items) != 2 || items[0].InputPath != second || items[1].InputPath != first {
		t.Fatalf("items = %+v", items)
	}
}

func TestToMarkdownPlanRejectsPDFAbovePageCap(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "two.pdf")
	if err := os.WriteFile(pdfPath, emptyPDF(t, 2), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	_, planErr := NewToMarkdownTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{pdfPath},
		Options:    map[string]any{"maxPages": 1},
	})
	if planErr == nil || planErr.DetailCode != docengine.MarkdownCodeMaxPages {
		t.Fatalf("error = %+v, want %s", planErr, docengine.MarkdownCodeMaxPages)
	}
}

func TestToMarkdownExecuteMissingPDFToText(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "one.pdf")
	if err := os.WriteFile(pdfPath, emptyPDF(t, 1), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	converter := &docengine.MarkdownConverter{
		LookPath: func(string) (string, error) {
			return "", os.ErrNotExist
		},
	}
	item, execErr := NewToMarkdownToolWithConverter(converter).ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{pdfPath},
		OutputDir:  t.TempDir(),
	})
	if execErr == nil || execErr.DetailCode != docengine.MarkdownCodePDFToTextMissing {
		t.Fatalf("error = %+v, want %s", execErr, docengine.MarkdownCodePDFToTextMissing)
	}
	if item.Success {
		t.Errorf("item = %+v, want a failure", item)
	}
}

func TestToMarkdownExecuteOCRDependencyMissing(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "one.pdf")
	if err := os.WriteFile(pdfPath, emptyPDF(t, 1), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	requireTool(t, "pdftotext")

	converter := &docengine.MarkdownConverter{
		OCRCapabilities: func(context.Context) pdfengine.OCRCapabilities {
			return pdfengine.OCRCapabilities{}
		},
	}
	_, execErr := NewToMarkdownToolWithConverter(converter).ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{pdfPath},
		OutputDir:  t.TempDir(),
		Options:    map[string]any{"ocrScannedPdf": true},
	})
	if execErr == nil || execErr.DetailCode != docengine.MarkdownCodeOCRDependency {
		t.Fatalf("error = %+v, want %s", execErr, docengine.MarkdownCodeOCRDependency)
	}
}

func requireTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func TestToMarkdownPlanHonorsExplicitOutputPath(t *testing.T) {
	dir := t.TempDir()
	htmlPath := writeToMarkdownHTML(t, dir, "page.html")
	explicit := filepath.Join(t.TempDir(), "chosen.md")

	plan, planErr := NewToMarkdownTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDDocToMarkdown,
		Mode:       "single",
		InputPaths: []string{htmlPath},
		Options:    map[string]any{"outputPath": explicit},
	})
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if plan.Outputs[0].OutputPath != explicit {
		t.Errorf("output = %q, want %q", plan.Outputs[0].OutputPath, explicit)
	}
	if plan.Outputs[0].Adjusted {
		t.Errorf("an explicit output path was reported as adjusted")
	}
}
