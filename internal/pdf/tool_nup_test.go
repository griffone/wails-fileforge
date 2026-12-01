package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func writeNUpToolFixture(t *testing.T, path string, pages int) {
	t.Helper()

	var b strings.Builder
	b.WriteString(`{"pages":{`)
	for i := 1; i <= pages; i++ {
		if i > 1 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"%d":{"content":{}}`, i)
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

func nupToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFNUp,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestNUpPlanResolvesOutputsAndDefaults(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "report.pdf")
	writeNUpToolFixture(t, in, 5)

	tool := NewNUpTool()
	plan, planErr := tool.Plan(context.Background(), nupToolRequest("single", []string{in}, map[string]any{}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "report_nup.pdf")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if plan.EffectiveOptions["perSheet"] != 2 {
		t.Fatalf("perSheet = %v", plan.EffectiveOptions["perSheet"])
	}
	if plan.EffectiveOptions["paper"] != "A4" {
		t.Fatalf("paper = %v", plan.EffectiveOptions["paper"])
	}
	if plan.EffectiveOptions["orientation"] != "portrait" {
		t.Fatalf("orientation = %v", plan.EffectiveOptions["orientation"])
	}
	if plan.EffectiveOptions["booklet"] != false {
		t.Fatalf("booklet = %v", plan.EffectiveOptions["booklet"])
	}
}

func TestNUpExecuteGridAndBooklet(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "report.pdf")
	writeNUpToolFixture(t, in, 5)

	tool := NewNUpTool()
	cases := []struct {
		name    string
		options map[string]any
		want    int
	}{
		{name: "2-up", options: map[string]any{"perSheet": float64(2)}, want: 3},
		{name: "4-up", options: map[string]any{"perSheet": float64(4), "border": true}, want: 2},
		{name: "booklet", options: map[string]any{"perSheet": float64(2), "booklet": true, "binding": "short"}, want: 4},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := nupToolRequest("single", []string{in}, testCase.options)
			plan, planErr := tool.Plan(context.Background(), request)
			if planErr != nil {
				t.Fatalf("plan: %v", planErr)
			}
			item, execErr := tool.ExecuteSingle(context.Background(), request)
			if execErr != nil {
				t.Fatalf("execute: %v", execErr)
			}
			if !item.Success {
				t.Fatalf("item failed: %s", item.Message)
			}
			count, countErr := api.PageCountFile(context.Background(), plan.Outputs[0].OutputPath)
			if countErr != nil || count != testCase.want {
				t.Fatalf("output pages = %d, err = %v, want %d", count, countErr, testCase.want)
			}
		})
	}
}

func TestNUpBatchImposesEveryInput(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.pdf")
	second := filepath.Join(dir, "b.pdf")
	writeNUpToolFixture(t, first, 3)
	writeNUpToolFixture(t, second, 8)

	tool := NewNUpTool()
	request := nupToolRequest("batch", []string{first, second}, map[string]any{"perSheet": float64(4)})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 2 || !items[0].Success || !items[1].Success {
		t.Fatalf("items = %+v", items)
	}
	wantPages := []int{1, 2}
	for index := range items {
		count, _ := api.PageCountFile(context.Background(), plan.Outputs[index].OutputPath)
		if count != wantPages[index] {
			t.Fatalf("output %d pages = %d, want %d", index, count, wantPages[index])
		}
	}
}

func TestNUpPlanRejectsInvalidRequests(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "doc.pdf")
	writeNUpToolFixture(t, in, 2)

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "perSheet", options: map[string]any{"perSheet": float64(5)}, code: engine.ErrorCodeNUpPerSheetInvalid},
		{name: "booklet perSheet", options: map[string]any{"perSheet": float64(16), "booklet": true}, code: engine.ErrorCodeNUpPerSheetInvalid},
		{name: "paper", options: map[string]any{"paper": "Legal"}, code: engine.ErrorCodeNUpPaperInvalid},
		{name: "orientation", options: map[string]any{"orientation": "diagonal"}, code: engine.ErrorCodeNUpOrientationInvalid},
		{name: "binding", options: map[string]any{"binding": "top"}, code: engine.ErrorCodeNUpBindingInvalid},
	}

	tool := NewNUpTool()
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), nupToolRequest("single", []string{in}, testCase.options))
			if planErr == nil || planErr.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", planErr, testCase.code)
			}
		})
	}
}

func TestNUpPlanRejectsEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeNUpToolFixture(t, plain, 2)

	conf := model.NewDefaultConfiguration()
	conf.UserPW = "secret"
	conf.OwnerPW = "secret"
	if err := api.EncryptFile(context.Background(), plain, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	tool := NewNUpTool()
	_, planErr := tool.Plan(context.Background(), nupToolRequest("single", []string{encrypted}, map[string]any{}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeProtectedInputPDF {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeProtectedInputPDF)
	}
}

func TestNUpPlanRejectsPageOverLimit(t *testing.T) {
	dir := t.TempDir()
	parts := make([]string, 0, 3)
	remaining := engine.NUpPageLimit + 1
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

	tool := NewNUpTool()
	_, planErr := tool.Plan(context.Background(), nupToolRequest("single", []string{large}, map[string]any{}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeNUpPageLimit {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeNUpPageLimit)
	}
}

func TestNUpExecuteRejectsWrongMode(t *testing.T) {
	tool := NewNUpTool()
	request := nupToolRequest("single", []string{"/tmp/does-not-matter.pdf"}, map[string]any{})
	if _, err := tool.ExecuteBatch(context.Background(), request, nil); err == nil {
		t.Fatal("expected batch execution to reject single mode")
	}

	batchRequest := nupToolRequest("batch", []string{"/tmp/does-not-matter.pdf"}, map[string]any{})
	if _, err := tool.ExecuteSingle(context.Background(), batchRequest); err == nil {
		t.Fatal("expected single execution to reject batch mode")
	}
}
