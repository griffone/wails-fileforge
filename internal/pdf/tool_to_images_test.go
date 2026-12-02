package pdf

import (
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/testutil"
	"fileforge-desktop/internal/verify"

	"github.com/jung-kurt/gofpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDF → images fixtures are generated in the test temp dir: no binary assets
// are checked in, and every page can carry the exact box the assertions need.

func requirePDFToPPM(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm is not installed")
	}
}

// writeToImagesPDF writes one page per size (in points), each with a filled
// rectangle so the PNG is not blank.
func writeToImagesPDF(t *testing.T, path string, sizes [][2]float64) {
	t.Helper()

	if len(sizes) == 0 {
		t.Fatalf("writeToImagesPDF needs at least one page size")
	}

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "pt",
		Size:    gofpdf.SizeType{Wd: sizes[0][0], Ht: sizes[0][1]},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)

	for index, size := range sizes {
		pdf.AddPageFormat("P", gofpdf.SizeType{Wd: size[0], Ht: size[1]})
		pdf.SetFillColor(20+index*7, 60, 200)
		pdf.Rect(5, 5, size[0]-10, size[1]-10, "F")
	}

	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatalf("write PDF fixture: %v", err)
	}
}

// writeToImagesCropBoxPDF writes a 300x400 pt page with a 100x200 pt crop box.
func writeToImagesCropBoxPDF(t *testing.T, path string) {
	t.Helper()

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "pt",
		Size:    gofpdf.SizeType{Wd: 300, Ht: 400},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.AddPage()
	pdf.SetFillColor(30, 60, 200)
	pdf.Rect(0, 0, 300, 400, "F")
	pdf.SetPageBox("crop", 100, 100, 100, 200)

	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatalf("write crop-box PDF fixture: %v", err)
	}
}

// writeToImagesCMYKPDF writes a minimal uncompressed PDF whose content stream
// fills the page with DeviceCMYK, proving a CMYK document cannot crash the
// renderer or invert silently.
func writeToImagesCMYKPDF(t *testing.T, path string) {
	t.Helper()

	content := "0 1 1 0 k\n0 0 200 100 re\nf\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
	}

	var builder strings.Builder
	builder.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for index, object := range objects {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	xrefOffset := builder.Len()
	fmt.Fprintf(&builder, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset)

	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write CMYK PDF fixture: %v", err)
	}
}

func toImagesTestRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFToImages,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func toImagesPlan(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, planErr := NewPDFToImagesTool().Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("plan not successful: %s", plan.Message)
	}

	return plan
}

func imageSize(t *testing.T, path string) (int, int) {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", filepath.Base(path), err)
	}
	defer func() {
		_ = file.Close()
	}()

	config, _, decodeErr := image.DecodeConfig(file)
	if decodeErr != nil {
		t.Fatalf("decode %s: %v", filepath.Base(path), decodeErr)
	}

	return config.Width, config.Height
}

func assertImageSize(t *testing.T, path string, wantWidth, wantHeight int) {
	t.Helper()

	width, height := imageSize(t, path)
	if width != wantWidth || height != wantHeight {
		t.Fatalf("%s is %dx%d, want %dx%d", filepath.Base(path), width, height, wantWidth, wantHeight)
	}
}

func TestPDFToImagesManifest(t *testing.T) {
	manifest := NewPDFToImagesTool().Manifest()

	if manifest.Domain != "pdf" || manifest.ToolID != ToolIDPDFToImages {
		t.Fatalf("manifest identity = %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("the tool must support single and batch jobs")
	}
	if strings.Join(manifest.RuntimeDeps, ",") != "pdftoppm" {
		t.Fatalf("runtime deps = %v, want pdftoppm", manifest.RuntimeDeps)
	}
	if manifest.MaxWorkers != toImagesWorkerLimit {
		t.Fatalf("max workers = %d, want %d", manifest.MaxWorkers, toImagesWorkerLimit)
	}
}

func TestPDFToImagesPlanFansOutEveryPage(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}, {100, 200}, {100, 200}})

	plan := toImagesPlan(t, toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72}))

	want := []string{
		filepath.Join(dir, "report_page-1.png"),
		filepath.Join(dir, "report_page-2.png"),
		filepath.Join(dir, "report_page-3.png"),
	}
	if len(plan.Outputs) != len(want) {
		t.Fatalf("outputs = %d, want %d", len(plan.Outputs), len(want))
	}
	for index, output := range plan.Outputs {
		if output.OutputPath != want[index] {
			t.Fatalf("output %d = %q, want %q", index, output.OutputPath, want[index])
		}
		if output.InputPath != input {
			t.Fatalf("output %d input = %q", index, output.InputPath)
		}
		if output.OutputKind != toImagesOutputKindFile || output.OutputCount != 1 {
			t.Fatalf("output %d = %+v", index, output)
		}
	}
}

func TestPDFToImagesPlanPadsToThePageCount(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "ten.pdf")
	sizes := make([][2]float64, 0, 10)
	for index := 0; index < 10; index++ {
		sizes = append(sizes, [2]float64{100, 200})
	}
	writeToImagesPDF(t, input, sizes)

	plan := toImagesPlan(t, toImagesTestRequest("single", []string{input}, map[string]any{
		"dpi":   72,
		"pages": "1,3,7",
	}))

	want := []string{
		filepath.Join(dir, "ten_page-01.png"),
		filepath.Join(dir, "ten_page-03.png"),
		filepath.Join(dir, "ten_page-07.png"),
	}
	if len(plan.Outputs) != len(want) {
		t.Fatalf("outputs = %d, want %d", len(plan.Outputs), len(want))
	}
	for index, output := range plan.Outputs {
		if output.OutputPath != want[index] {
			t.Fatalf("output %d = %q, want %q", index, output.OutputPath, want[index])
		}
	}
}

func TestPDFToImagesPlanIsCollisionSafe(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}})

	if err := os.WriteFile(filepath.Join(dir, "report_page-1.png"), []byte("existing"), 0o644); err != nil {
		t.Fatalf("create colliding output: %v", err)
	}

	plan := toImagesPlan(t, toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72}))

	if want := filepath.Join(dir, "report_page-1-2.png"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("adjusted output = %+v", plan.Outputs[0])
	}
}

func TestPDFToImagesPlanRejectsInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}})

	tests := []struct {
		name     string
		options  map[string]any
		wantCode string
	}{
		{name: "dpi below range", options: map[string]any{"dpi": 71}, wantCode: engine.ErrorCodeRenderDPIInvalid},
		{name: "dpi above range", options: map[string]any{"dpi": 601}, wantCode: engine.ErrorCodeRenderDPIInvalid},
		{name: "unknown format", options: map[string]any{"format": "bmp"}, wantCode: engine.ErrorCodeRenderFormatInvalid},
		{name: "quality above range", options: map[string]any{"format": "jpeg", "quality": 101}, wantCode: engine.ErrorCodeRenderQualityInvalid},
		{name: "fractional quality", options: map[string]any{"format": "jpeg", "quality": 0.5}, wantCode: engine.ErrorCodeValidation},
		{name: "unknown color mode", options: map[string]any{"colorMode": "sepia"}, wantCode: engine.ErrorCodeRenderColorModeInvalid},
		{name: "transparent jpeg", options: map[string]any{"format": "jpeg", "transparent": true}, wantCode: engine.ErrorCodeRenderTransparentUnsupported},
		{name: "malformed selection", options: map[string]any{"pages": "1-"}, wantCode: engine.ErrorCodeRenderSelectionInvalid},
		{name: "reversed selection", options: map[string]any{"pages": "3-1"}, wantCode: engine.ErrorCodeRenderSelectionInvalid},
		{name: "overlapping selection", options: map[string]any{"pages": "1-2,2"}, wantCode: engine.ErrorCodeRenderSelectionInvalid},
		{name: "selection beyond the document", options: map[string]any{"pages": "1-9"}, wantCode: engine.ErrorCodeRenderSelectionBounds},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, planErr := NewPDFToImagesTool().Plan(context.Background(), toImagesTestRequest("single", []string{input}, tt.options))
			if planErr == nil {
				t.Fatal("expected the plan to fail")
			}
			if planErr.DetailCode != tt.wantCode {
				t.Fatalf("detail code = %q, want %q (%s)", planErr.DetailCode, tt.wantCode, planErr.Message)
			}
		})
	}
}

func TestPDFToImagesPlanEnforcesThePageLimit(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "many.pdf")
	sizes := make([][2]float64, 0, toImagesMaxPagesPerInput+1)
	for index := 0; index <= toImagesMaxPagesPerInput; index++ {
		sizes = append(sizes, [2]float64{72, 72})
	}
	writeToImagesPDF(t, input, sizes)

	_, planErr := NewPDFToImagesTool().Plan(context.Background(), toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeRenderPageLimit {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeRenderPageLimit)
	}

	// Exactly the cap is accepted (plan only; nothing is rendered).
	accepted := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72, "pages": fmt.Sprintf("1-%d", toImagesMaxPagesPerInput)})
	plan := toImagesPlan(t, accepted)
	if len(plan.Outputs) != toImagesMaxPagesPerInput {
		t.Fatalf("outputs = %d, want %d", len(plan.Outputs), toImagesMaxPagesPerInput)
	}
}

func TestPDFToImagesPlanWarnsAboutLargeEstimates(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a4.pdf")
	sizes := make([][2]float64, 0, 10)
	for index := 0; index < 10; index++ {
		sizes = append(sizes, [2]float64{595.276, 841.89})
	}
	writeToImagesPDF(t, input, sizes)

	plan := toImagesPlan(t, toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 600}))

	warnings := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(warnings, "4 bytes per pixel") || !strings.Contains(warnings, "GB") {
		t.Fatalf("warnings = %v, want a size estimate in GB and bytes-per-pixel", plan.Warnings)
	}
	if plan.EffectiveOptions[toImagesOptionEstimatedBytes].(int64) <= engine.RenderLargeOutputBytes {
		t.Fatalf("estimated bytes = %v, want more than the warning threshold", plan.EffectiveOptions[toImagesOptionEstimatedBytes])
	}
}

func TestPDFToImagesPlanRejectsEncryptedPDF(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	writeToImagesPDF(t, plain, [][2]float64{{100, 200}})

	encrypted := filepath.Join(dir, "locked.pdf")
	config := model.NewDefaultConfiguration()
	config.UserPW = "secret"
	config.OwnerPW = "owner"
	if err := api.EncryptFile(context.Background(), plain, encrypted, config); err != nil {
		t.Fatalf("encrypt fixture: %v", err)
	}

	_, planErr := NewPDFToImagesTool().Plan(context.Background(), toImagesTestRequest("single", []string{encrypted}, map[string]any{"dpi": 72}))
	if planErr == nil {
		t.Fatal("expected an encrypted PDF to fail the plan")
	}
	if planErr.DetailCode != engine.ErrorCodeProtectedInputPDF {
		t.Fatalf("detail code = %q, want %q (%s)", planErr.DetailCode, engine.ErrorCodeProtectedInputPDF, planErr.Message)
	}
}

func TestPDFToImagesPlanDefersBrokenInputs(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	writeToImagesPDF(t, good, [][2]float64{{100, 200}})

	broken := filepath.Join(dir, "broken.pdf")
	if err := os.WriteFile(broken, []byte("this is not a PDF"), 0o644); err != nil {
		t.Fatalf("write broken fixture: %v", err)
	}

	req := toImagesTestRequest("batch", []string{good, broken}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)

	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %d, want one page plus one placeholder", len(plan.Outputs))
	}
	if plan.Outputs[1].OutputPath != "" {
		t.Fatalf("placeholder output = %q, want an empty path", plan.Outputs[1].OutputPath)
	}
	testutil.AssertPlannedOutputsDoNotCollideWithInputs(t, plan, req.InputPaths)

	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr == nil {
		t.Fatal("a broken input must fail the batch")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("the readable PDF must succeed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil {
		t.Fatalf("the broken PDF must fail: %+v", items[1])
	}
	if _, err := os.Stat(filepath.Join(dir, "good_page-1.png")); err != nil {
		t.Fatalf("the successful output was not kept: %v", err)
	}
	if execErr.Details["pagesRendered"] != 1 || execErr.Details["pagesPlanned"] != 1 {
		t.Fatalf("parity details = %v, want 1 rendered of 1 planned", execErr.Details)
	}
}

func TestPDFToImagesPlanNeverReusesAnInputAsOutput(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.pdf")
	original := []byte("this is not a PDF")
	if err := os.WriteFile(broken, original, 0o644); err != nil {
		t.Fatalf("write broken fixture: %v", err)
	}

	req := toImagesTestRequest("single", []string{broken}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	testutil.AssertPlannedOutputsDoNotCollideWithInputs(t, plan, req.InputPaths)

	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want the placeholder", len(plan.Outputs))
	}
	placeholder := plan.Outputs[0]
	if placeholder.OutputPath != "" {
		t.Fatalf("placeholder output path = %q, want empty", placeholder.OutputPath)
	}
	if placeholder.OutputCount != 0 {
		t.Fatalf("placeholder output count = %d, want 0", placeholder.OutputCount)
	}
	if len(placeholder.Warnings) == 0 {
		t.Fatal("the placeholder must warn that the input will be reported as failed")
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "reported as failed") {
		t.Fatalf("plan warnings = %v, want the unreadable-input warning", plan.Warnings)
	}

	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr == nil || len(items) != 1 || items[0].Success {
		t.Fatalf("execution = %+v / %+v, want one failed placeholder item", items, execErr)
	}
	if items[0].Error == nil || items[0].Error.DetailCode != engine.ErrorCodeRenderInputReadFailed {
		t.Fatalf("placeholder error = %+v, want %s", items[0].Error, engine.ErrorCodeRenderInputReadFailed)
	}

	// The input must be byte-identical: a plan placeholder never writes.
	current, readErr := os.ReadFile(broken)
	if readErr != nil {
		t.Fatalf("read input back: %v", readErr)
	}
	if string(current) != string(original) {
		t.Fatal("the unreadable input was modified")
	}
}

func TestPDFToImagesRendersOnePage(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "one.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["page"] != 1 || items[0].Details["dpi"] != 72 {
		t.Fatalf("details = %+v", items[0].Details)
	}

	output := plan.Outputs[0].OutputPath
	expectedWidth, expectedHeight := engine.RenderPageSize(engine.RenderPage{WidthPT: 100, HeightPT: 200}, 72)
	assertImageSize(t, output, expectedWidth, expectedHeight)

	report := verify.VerifyPaths([]string{output})
	if !report.Success {
		t.Fatalf("verification failed: %s", report.Message)
	}
}

func TestPDFToImagesRendersTenPagesInOrder(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "ten.pdf")
	sizes := make([][2]float64, 0, 10)
	for index := 0; index < 10; index++ {
		sizes = append(sizes, [2]float64{float64(100 + index*10), 200})
	}
	writeToImagesPDF(t, input, sizes)

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 10 {
		t.Fatalf("items = %d, want 10", len(items))
	}

	for index, item := range items {
		if !item.Success {
			t.Fatalf("page %d failed: %+v", index+1, item)
		}
		width := float64(100 + index*10)
		wantWidth, wantHeight := engine.RenderPageSize(engine.RenderPage{WidthPT: width, HeightPT: 200}, 72)
		if item.Details["page"] != index+1 {
			t.Fatalf("item %d page = %v", index, item.Details["page"])
		}
		assertImageSize(t, plan.Outputs[index].OutputPath, wantWidth, wantHeight)
	}
}

func TestPDFToImagesRendersSelection(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "seven.pdf")
	sizes := [][2]float64{
		{100, 200}, {110, 200}, {120, 200}, {130, 200},
		{140, 200}, {150, 200}, {160, 200},
	}
	writeToImagesPDF(t, input, sizes)

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72, "pages": "1,3,7"})
	plan := toImagesPlan(t, req)
	if len(plan.Outputs) != 3 {
		t.Fatalf("outputs = %d, want 3", len(plan.Outputs))
	}

	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}

	wantWidths := []float64{100, 120, 160}
	for index, item := range items {
		if !item.Success {
			t.Fatalf("selection item %d failed: %+v", index, item)
		}
		wantWidth, wantHeight := engine.RenderPageSize(engine.RenderPage{WidthPT: wantWidths[index], HeightPT: 200}, 72)
		assertImageSize(t, plan.Outputs[index].OutputPath, wantWidth, wantHeight)
	}
}

func TestPDFToImagesUsesTheCropBox(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "cropped.pdf")
	writeToImagesCropBoxPDF(t, input)

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	// The media box is 300x400 pt; the crop box is 100x200 pt and is what a
	// viewer shows, so the export must follow it.
	assertImageSize(t, plan.Outputs[0].OutputPath, 100, 200)
}

func TestPDFToImagesRotatedPageSwapsDimensions(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "rotated.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}})

	rotated := filepath.Join(dir, "rotated-90.pdf")
	if err := api.RotateFile(context.Background(), input, rotated, 90, nil, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("rotate fixture: %v", err)
	}

	req := toImagesTestRequest("single", []string{rotated}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	// A 100x200 page rotated 90 degrees is visually 200x100.
	assertImageSize(t, plan.Outputs[0].OutputPath, 200, 100)
}

func TestPDFToImagesGrayscaleOutput(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "color.pdf")
	writeToImagesPDF(t, input, [][2]float64{{80, 60}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72, "colorMode": "gray"})
	plan := toImagesPlan(t, req)
	if _, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil); execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}

	file, err := os.Open(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()
	decoded, decodeErr := png.Decode(file)
	if decodeErr != nil {
		t.Fatalf("decode output: %v", decodeErr)
	}

	bounds := decoded.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 7 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 7 {
			r, g, b, _ := decoded.At(x, y).RGBA()
			if r != g || g != b {
				t.Fatalf("pixel (%d,%d) = %d,%d,%d is not gray", x, y, r>>8, g>>8, b>>8)
			}
		}
	}
}

func TestPDFToImagesTransparentPNG(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "box.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 100}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72, "transparent": true})
	plan := toImagesPlan(t, req)
	if _, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil); execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}

	file, err := os.Open(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()
	decoded, decodeErr := png.Decode(file)
	if decodeErr != nil {
		t.Fatalf("decode output: %v", decodeErr)
	}

	bounds := decoded.Bounds()
	_, _, _, cornerAlpha := decoded.At(bounds.Min.X+2, bounds.Min.Y+2).RGBA()
	if cornerAlpha != 0 {
		t.Fatalf("background alpha = %d, want 0", cornerAlpha>>8)
	}

	_, _, _, contentAlpha := decoded.At(bounds.Dx()/2, bounds.Dy()/2).RGBA()
	if contentAlpha == 0 {
		t.Fatal("the filled rectangle must stay opaque")
	}
}

func TestPDFToImagesJPEGQuality(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "page.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 100}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72, "format": "jpeg", "quality": 20})
	plan := toImagesPlan(t, req)
	if filepath.Ext(plan.Outputs[0].OutputPath) != ".jpg" {
		t.Fatalf("jpeg output = %q, want a .jpg path", plan.Outputs[0].OutputPath)
	}
	if _, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil); execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}

	if _, _, err := image.DecodeConfig(mustOpenFile(t, plan.Outputs[0].OutputPath)); err != nil {
		t.Fatalf("jpeg output is not decodable: %v", err)
	}
}

func TestPDFToImagesCMYKPageDoesNotCrash(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "cmyk.pdf")
	writeToImagesCMYKPDF(t, input)

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)
	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	assertImageSize(t, plan.Outputs[0].OutputPath, 200, 100)
}

func TestPDFToImagesExecutesOnlyPlannedOutputs(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "five.pdf")
	sizes := make([][2]float64, 0, 5)
	for index := 0; index < 5; index++ {
		sizes = append(sizes, [2]float64{100, 200})
	}
	writeToImagesPDF(t, input, sizes)

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)

	retryPlan := plan
	retryPlan.Outputs = plan.Outputs[1:3]

	items, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, retryPlan, nil)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	for index, page := range []int{2, 3} {
		if items[index].Details["page"] != page {
			t.Fatalf("item %d page = %v, want %d", index, items[index].Details["page"], page)
		}
	}

	for index, output := range plan.Outputs {
		_, err := os.Stat(output.OutputPath)
		if index == 1 || index == 2 {
			if err != nil {
				t.Fatalf("planned output %d is missing: %v", index, err)
			}
			continue
		}
		if !os.IsNotExist(err) {
			t.Fatalf("unplanned output %d must not be written: %v", index, err)
		}
	}
}

func TestPDFToImagesReportsProgressPerPage(t *testing.T) {
	requirePDFToPPM(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "three.pdf")
	writeToImagesPDF(t, input, [][2]float64{{50, 50}, {50, 50}, {50, 50}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)

	var seen []models.JobProgress
	_, execErr := NewPDFToImagesTool().ExecutePlan(context.Background(), req, plan, func(progress models.JobProgress) {
		seen = append(seen, progress)
	})
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(seen) != 3 {
		t.Fatalf("progress events = %d, want 3", len(seen))
	}
	if last := seen[len(seen)-1]; last.Current != 3 || last.Total != 3 {
		t.Fatalf("last progress = %+v, want 3/3", last)
	}
}

func TestPDFToImagesCancellation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "one.pdf")
	writeToImagesPDF(t, input, [][2]float64{{100, 200}})

	req := toImagesTestRequest("single", []string{input}, map[string]any{"dpi": 72})
	plan := toImagesPlan(t, req)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	items, execErr := NewPDFToImagesTool().ExecutePlan(ctx, req, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("exec error = %+v, want CANCELED", execErr)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v, want none", items)
	}
	if _, err := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(err) {
		t.Fatal("a cancelled job must not leave an output image")
	}
}

func TestPDFToImagesPlanIsDeterministicForBatches(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.pdf")
	second := filepath.Join(dir, "second.pdf")
	writeToImagesPDF(t, first, [][2]float64{{100, 200}, {100, 200}})
	writeToImagesPDF(t, second, [][2]float64{{100, 200}})

	req := toImagesTestRequest("batch", []string{first, second}, map[string]any{"dpi": 72})
	planA := toImagesPlan(t, req)
	planB := toImagesPlan(t, req)

	if len(planA.Outputs) != 3 || len(planB.Outputs) != 3 {
		t.Fatalf("outputs = %d/%d, want 3 each", len(planA.Outputs), len(planB.Outputs))
	}
	for index := range planA.Outputs {
		if planA.Outputs[index].OutputPath != planB.Outputs[index].OutputPath {
			t.Fatalf("plan is not deterministic at %d: %q vs %q", index, planA.Outputs[index].OutputPath, planB.Outputs[index].OutputPath)
		}
	}
	if planA.Outputs[2].InputPath != second {
		t.Fatalf("last output input = %q, want %q", planA.Outputs[2].InputPath, second)
	}
}

func mustOpenFile(t *testing.T, path string) *os.File {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() {
		_ = file.Close()
	})

	return file
}
