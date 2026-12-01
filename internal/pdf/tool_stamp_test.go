package pdf

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func writeStampToolFixture(t *testing.T, path string, pages int) {
	t.Helper()

	var b strings.Builder
	b.WriteString(`{"pages":{`)
	for i := 1; i <= pages; i++ {
		if i > 1 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"%d":{"content":{"text":[{"value":"SOURCE-%02d","pos":[40,760],"font":{"name":"Helvetica","size":18}}]}}`, i, i)
	}
	b.WriteString(`}}`)

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	defer func() { _ = f.Close() }()
	if err := api.Create(context.Background(), nil, strings.NewReader(b.String()), f, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create fixture pdf: %v", err)
	}
}

func stampToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFStamp,
		InputPaths: inputs,
		Options:    options,
	}
}

func requirePDFText(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func pdfPageText(t *testing.T, path string, page int) string {
	t.Helper()
	cmd := exec.Command("pdftotext", "-f", fmt.Sprint(page), "-l", fmt.Sprint(page), "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}

	return string(out)
}

func TestStampPlanResolvesOutputsAndEchoesOptions(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "report.pdf")
	writeStampToolFixture(t, in, 3)

	tool := NewStampTool()
	plan, planErr := tool.Plan(context.Background(), stampToolRequest("single", []string{in}, map[string]any{
		"mode":     "pageNumbers",
		"anchor":   "bc",
		"fontSize": float64(12),
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want 1", len(plan.Outputs))
	}
	wantPath := filepath.Join(dir, "report_stamped.pdf")
	if plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, wantPath)
	}
	if plan.EffectiveOptions["mode"] != "pageNumbers" {
		t.Fatalf("effective mode = %v", plan.EffectiveOptions["mode"])
	}
	if plan.EffectiveOptions["textFormat"] != "%p" {
		t.Fatalf("effective textFormat = %v", plan.EffectiveOptions["textFormat"])
	}
}

func TestStampBatesAcrossInputsIsContinuous(t *testing.T) {
	requirePDFText(t, "pdftotext")
	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "case-a.pdf"),
		filepath.Join(dir, "case-b.pdf"),
		filepath.Join(dir, "case-c.pdf"),
	}
	for index, input := range inputs {
		writeStampToolFixture(t, input, index+2) // 2, 3, 4 pages
	}

	tool := NewStampTool()
	request := stampToolRequest("batch", inputs, map[string]any{
		"mode":        "bates",
		"prefix":      "ABC",
		"padding":     float64(6),
		"separator":   "-",
		"startNumber": float64(1),
		"anchor":      "br",
		"fontSize":    float64(10),
	})

	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr != nil {
		t.Fatalf("execute: %v (%+v)", execErr, execErr.Details)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	for index, item := range items {
		if !item.Success {
			t.Fatalf("item %d failed: %s", index, item.Message)
		}
	}

	expected := 1
	for index := range inputs {
		output := plan.Outputs[index].OutputPath
		pages := index + 2
		for page := 1; page <= pages; page++ {
			want := fmt.Sprintf("ABC-%06d", expected)
			if text := pdfPageText(t, output, page); !strings.Contains(text, want) {
				t.Fatalf("%s page %d text %q does not contain %q", filepath.Base(output), page, text, want)
			}
			expected++
		}
	}
	if expected != 10 {
		t.Fatalf("last number + 1 = %d, want 10", expected)
	}
}

func TestStampBatesPrefixSuffixAndSeparator(t *testing.T) {
	requirePDFText(t, "pdftotext")
	dir := t.TempDir()
	in := filepath.Join(dir, "case.pdf")
	writeStampToolFixture(t, in, 2)

	tool := NewStampTool()
	request := stampToolRequest("single", []string{in}, map[string]any{
		"mode":        "bates",
		"prefix":      "CASE",
		"suffix":      "X",
		"separator":   "_",
		"padding":     float64(4),
		"startNumber": float64(12),
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if _, execErr := tool.ExecuteSingle(context.Background(), request); execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	output := plan.Outputs[0].OutputPath
	if text := pdfPageText(t, output, 1); !strings.Contains(text, "CASE_0012_X") {
		t.Fatalf("page 1 text %q lacks the first Bates number", text)
	}
	if text := pdfPageText(t, output, 2); !strings.Contains(text, "CASE_0013_X") {
		t.Fatalf("page 2 text %q lacks the second Bates number", text)
	}
}

func TestStampBatchKeepsPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	bad := filepath.Join(dir, "bad.pdf")
	writeStampToolFixture(t, good, 2)
	if err := os.WriteFile(bad, []byte("not a pdf"), 0o644); err != nil {
		t.Fatalf("write bad pdf: %v", err)
	}

	tool := NewStampTool()
	request := stampToolRequest("batch", []string{good, bad}, map[string]any{
		"mode":   "pageNumbers",
		"anchor": "bc",
	})

	if _, planErr := tool.Plan(context.Background(), request); planErr != nil {
		t.Fatalf("plan should stay alive for an unreadable input: %v", planErr)
	}
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr == nil {
		t.Fatal("expected the batch aggregate error")
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("items = %+v", items)
	}
}

func TestStampPlanRejectsInvalidRequests(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "doc.pdf")
	writeStampToolFixture(t, in, 2)

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "missing mode", options: map[string]any{}, code: engine.ErrorCodeStampModeInvalid},
		{name: "bad anchor", options: map[string]any{"mode": "pageNumbers", "anchor": "middle"}, code: engine.ErrorCodeStampAnchorInvalid},
		{name: "bad font", options: map[string]any{"mode": "pageNumbers", "fontSize": float64(2)}, code: engine.ErrorCodeStampFontSizeInvalid},
		{name: "bad selection", options: map[string]any{"mode": "pageNumbers", "pageSelection": "5"}, code: engine.ErrorCodeStampPageSelectionBounds},
		{name: "bad padding", options: map[string]any{"mode": "bates", "padding": float64(0)}, code: engine.ErrorCodeStampPaddingInvalid},
		{name: "missing image", options: map[string]any{"mode": "imageStamp"}, code: engine.ErrorCodeStampImageRequired},
		{name: "bad placement", options: map[string]any{"mode": "watermark", "text": "x", "placement": "sideways"}, code: engine.ErrorCodeStampFormatInvalid},
	}

	tool := NewStampTool()
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), stampToolRequest("single", []string{in}, testCase.options))
			if planErr == nil || planErr.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", planErr, testCase.code)
			}
		})
	}
}

func TestStampPlanRejectsEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeStampToolFixture(t, plain, 1)

	conf := model.NewDefaultConfiguration()
	conf.UserPW = "secret"
	conf.OwnerPW = "secret"
	if err := api.EncryptFile(context.Background(), plain, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	tool := NewStampTool()
	_, planErr := tool.Plan(context.Background(), stampToolRequest("single", []string{encrypted}, map[string]any{"mode": "pageNumbers"}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeProtectedInputPDF {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeProtectedInputPDF)
	}
}

func TestStampPlanRejectsPageOverLimit(t *testing.T) {
	dir := t.TempDir()
	parts := make([]string, 0, 3)
	remaining := engine.StampMaxPageCount + 1
	for index := 0; remaining > 0; index++ {
		chunk := remaining
		if chunk > 1000 {
			chunk = 1000
		}
		path := filepath.Join(dir, fmt.Sprintf("chunk-%d.pdf", index))
		var b strings.Builder
		b.WriteString(`{"pages":{`)
		for page := 1; page <= chunk; page++ {
			if page > 1 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `"%d":{"content":{}}`, page)
		}
		b.WriteString(`}}`)
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("create chunk: %v", err)
		}
		createErr := api.Create(context.Background(), nil, strings.NewReader(b.String()), f, model.NewDefaultConfiguration())
		_ = f.Close()
		if createErr != nil {
			t.Fatalf("create chunk pdf: %v", createErr)
		}
		parts = append(parts, path)
		remaining -= chunk
	}
	large := filepath.Join(dir, "large.pdf")
	if err := api.MergeCreateFile(context.Background(), parts, large, false, nil); err != nil {
		t.Fatalf("merge large: %v", err)
	}

	tool := NewStampTool()
	_, planErr := tool.Plan(context.Background(), stampToolRequest("single", []string{large}, map[string]any{"mode": "pageNumbers"}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeStampPageLimit {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeStampPageLimit)
	}
}

func TestStampExecuteRejectsWrongMode(t *testing.T) {
	tool := NewStampTool()
	request := stampToolRequest("single", []string{"/tmp/does-not-matter.pdf"}, map[string]any{"mode": "pageNumbers"})
	if _, err := tool.ExecuteBatch(context.Background(), request, nil); err == nil {
		t.Fatal("expected batch execution to reject single mode")
	}

	batchRequest := stampToolRequest("batch", []string{"/tmp/does-not-matter.pdf"}, map[string]any{"mode": "pageNumbers"})
	if _, err := tool.ExecuteSingle(context.Background(), batchRequest); err == nil {
		t.Fatal("expected single execution to reject batch mode")
	}
}
