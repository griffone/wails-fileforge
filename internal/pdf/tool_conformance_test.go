package pdf

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func writeConformanceTestPDF(t *testing.T, path string) {
	t.Helper()

	pngPath := filepath.Join(t.TempDir(), "page.png")
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 120, A: 255})
		}
	}
	file, err := os.Create(pngPath)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
	if err := api.ImportImagesFile(context.Background(), []string{pngPath}, path, nil, nil); err != nil {
		t.Fatalf("import images into pdf: %v", err)
	}
}

func conformanceRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFConformance,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:])
}

func TestConformanceManifest(t *testing.T) {
	tool := NewConformanceTool()
	manifest := tool.Manifest()

	if manifest.ToolID != ToolIDPDFConformance || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "json" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
}

func TestConformancePlanWritesOneJSONReportPerInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewConformanceTool()
	plan, err := tool.Plan(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
		"mode":    "readiness",
	}))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if got, want := plan.Outputs[0].OutputPath, filepath.Join(dir, "doc_conformance.json"); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if plan.EffectiveOptions["profile"] != "pdfa-2b" || plan.EffectiveOptions["mode"] != "readiness" {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("planning must not write the report")
	}
}

func TestConformancePlanRejectsInvalidProfile(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewConformanceTool()
	_, err := tool.Plan(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-9",
	}))
	if err == nil || err.DetailCode != engine.ErrorCodeConformanceProfileInvalid {
		t.Fatalf("error = %+v, want %s", err, engine.ErrorCodeConformanceProfileInvalid)
	}

	if _, err := tool.Plan(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": 2,
	})); err == nil || err.DetailCode != engine.ErrorCodeConformanceProfileInvalid {
		t.Fatalf("non-string profile error = %+v, want %s", err, engine.ErrorCodeConformanceProfileInvalid)
	}

	if _, err := tool.Plan(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"mode": false,
	})); err == nil || err.DetailCode != engine.ErrorCodeConformanceModeInvalid {
		t.Fatalf("non-string mode error = %+v, want %s", err, engine.ErrorCodeConformanceModeInvalid)
	}
}

func TestConformancePlanRequiresVeraPDFForAuthoritativeMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)
	t.Setenv("PATH", t.TempDir())

	tool := NewConformanceTool()
	_, err := tool.Plan(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
		"mode":    "authoritative",
	}))
	if err == nil || err.DetailCode != engine.ErrorCodeConformanceEngineRequired {
		t.Fatalf("error = %+v, want %s", err, engine.ErrorCodeConformanceEngineRequired)
	}
	if !strings.Contains(err.Message, "veraPDF") || !strings.Contains(err.Message, "Java 8-21") {
		t.Fatalf("the dependency error must carry install guidance: %q", err.Message)
	}
}

func TestConformanceExecuteSingleWritesReportWithoutRewritingInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)
	before := fileSHA256(t, input)

	tool := NewConformanceTool()
	item, err := tool.ExecuteSingle(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
		"mode":    "readiness",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input PDF changed: %s -> %s", before, after)
	}

	payload, readErr := os.ReadFile(item.OutputPath)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var report engine.ConformanceReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Profile != "pdfa-2b" || report.Mode != "readiness" || report.Authoritative {
		t.Fatalf("unexpected report identity: %+v", report)
	}
	if report.Summary.Fail == 0 {
		t.Fatalf("a plain PDF must fail readiness: %+v", report.Summary)
	}

	if item.Details["profile"] != "pdfa-2b" || item.Details["authoritative"] != false {
		t.Fatalf("details = %+v", item.Details)
	}
	if item.Details["ready"] != false {
		t.Fatalf("details must report the failing verdict: %+v", item.Details)
	}
	if _, ok := item.Details["summary"].(map[string]any); !ok {
		t.Fatalf("details summary = %T, want map[string]any", item.Details["summary"])
	}
}

func TestConformancePartialBatchKeepsGoodAndFailsBad(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	bad := filepath.Join(dir, "bad.pdf")
	writeConformanceTestPDF(t, good)
	if err := os.WriteFile(bad, []byte("this is not a PDF"), 0o644); err != nil {
		t.Fatalf("write bad PDF: %v", err)
	}

	tool := NewConformanceTool()
	items, err := tool.ExecuteBatch(context.Background(), conformanceRequest([]string{good, bad}, "batch", map[string]any{
		"profile": "pdfa-2b",
		"mode":    "readiness",
	}), nil)
	if err == nil || err.DetailCode != engine.ErrorCodeConformanceFailed {
		t.Fatalf("batch error = %+v, want %s", err, engine.ErrorCodeConformanceFailed)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("good item failed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != engine.ErrorCodeInvalidInputPDF {
		t.Fatalf("bad item = %+v, want a typed invalid-input failure", items[1])
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("good report missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("bad report must not exist, stat = %v", statErr)
	}
	fileErrors, ok := err.Details["fileErrors"].([]map[string]any)
	if !ok || len(fileErrors) != 1 {
		t.Fatalf("fileErrors = %#v", err.Details["fileErrors"])
	}
}

func TestConformanceAuthoritativeExecutionUsesVeraPDF(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake verapdf script is POSIX")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)
	before := fileSHA256(t, input)

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create bin dir: %v", err)
	}
	script := `#!/bin/sh
cat <<'JSON'
{"report":{"jobs":[{"itemDetails":{"name":"doc.pdf"},"validationResult":[{"isCompliant":true,"profileName":"PDF/A-2b validation profile","statement":"PDF file is compliant","jobEndStatus":"normal","details":{"passedRules":108,"failedRules":0,"passedChecks":14462,"failedChecks":0,"ruleSummaries":[]}}]}]}}
JSON
exit 0
`
	if err := os.WriteFile(filepath.Join(binDir, "verapdf"), []byte(script), 0o755); err != nil {
		t.Fatalf("write fake verapdf: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	tool := NewConformanceTool()
	item, err := tool.ExecuteSingle(context.Background(), conformanceRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
		"mode":    "authoritative",
	}))
	if err != nil {
		t.Fatalf("execute authoritative: %v", err)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	if item.Details["authoritative"] != true {
		t.Fatalf("details = %+v, want authoritative", item.Details)
	}
	if item.Details["ready"] != true {
		t.Fatalf("details = %+v, want the authoritative verdict to win", item.Details)
	}
	if !strings.Contains(item.Message, "veraPDF") || !strings.Contains(item.Message, "compliance") {
		t.Fatalf("message = %q, want the authoritative verdict", item.Message)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input PDF changed: %s -> %s", before, after)
	}

	payload, readErr := os.ReadFile(item.OutputPath)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var report engine.ConformanceReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if !report.Authoritative || report.Mode != "authoritative" {
		t.Fatalf("report = %+v, want an authoritative report", report)
	}
}
