package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/color"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// writeAnnotatedFormFixture adds one sticky-note annotation to the form
// fixture so an annotations pass has something real to flatten.
func writeAnnotatedFormFixture(t *testing.T, path string) {
	t.Helper()

	base := filepath.Join(t.TempDir(), "base.pdf")
	writeFormFixturePDF(t, base)

	annotation := model.NewTextAnnotation(
		*types.NewRectangle(20, 20, 80, 60),
		0,
		"Review note",
		"note-1",
		"",
		0,
		&color.Gray,
		"Reviewer",
		nil,
		nil,
		"",
		"",
		0,
		0,
		2,
		false,
		"Comment",
	)
	if err := api.AddAnnotationsFile(context.Background(), base, path, nil, annotation, model.NewDefaultConfiguration(), false); err != nil {
		t.Fatalf("add annotation: %v", err)
	}
}

func TestFlattenLockMakesFieldsReadOnly(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_flat.pdf")
	writeFormFixturePDF(t, input)

	outcome, flattenErr := FlattenPDF(context.Background(), input, output, FlattenOptions{Mode: FlattenModeLock})
	if flattenErr != nil {
		t.Fatalf("flatten lock: %v", flattenErr)
	}
	if outcome.Method != FlattenMethodLock || outcome.Visual {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.AnnotationCount == 0 && outcome.FieldCount != 5 {
		t.Fatalf("field count = %d, want 5", outcome.FieldCount)
	}

	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	for _, field := range fields {
		if !field.ReadOnly {
			t.Fatalf("field %q is still editable", field.Name)
		}
	}
}

func TestFlattenAnnotationsRemovesAnnotationObjects(t *testing.T) {
	if _, found := ResolveGhostscriptPath(); !found {
		t.Skip("Ghostscript is not installed")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "annotated.pdf")
	output := filepath.Join(dir, "annotated_flat.pdf")
	writeAnnotatedFormFixture(t, input)

	before, countErr := countPDFAnnotations(context.Background(), input)
	if countErr != nil {
		t.Fatalf("count input annotations: %v", countErr)
	}
	if before == 0 {
		t.Fatal("the fixture has no annotations")
	}

	outcome, flattenErr := FlattenPDF(context.Background(), input, output, FlattenOptions{Mode: FlattenModeAnnotations})
	if flattenErr != nil {
		t.Fatalf("flatten annotations: %v", flattenErr)
	}
	if outcome.Method != FlattenMethodGhostscript || !outcome.Visual {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.AnnotationCount != 0 {
		t.Fatalf("annotation count = %d, want 0", outcome.AnnotationCount)
	}
	if !outcome.ContentDigestChanged {
		t.Fatal("the visual flatten did not report a page content change")
	}
	if outcome.PageCount != 1 {
		t.Fatalf("page count = %d, want 1", outcome.PageCount)
	}
}

func TestFlattenBothLocksThenFlattens(t *testing.T) {
	if _, found := ResolveGhostscriptPath(); !found {
		t.Skip("Ghostscript is not installed")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "annotated.pdf")
	output := filepath.Join(dir, "annotated_flat.pdf")
	writeAnnotatedFormFixture(t, input)

	outcome, flattenErr := FlattenPDF(context.Background(), input, output, FlattenOptions{Mode: FlattenModeBoth})
	if flattenErr != nil {
		t.Fatalf("flatten both: %v", flattenErr)
	}
	if outcome.Method != FlattenMethodLockThenFlatten {
		t.Fatalf("method = %q", outcome.Method)
	}
	if outcome.AnnotationCount != 0 {
		t.Fatalf("annotation count = %d, want 0", outcome.AnnotationCount)
	}
	if !outcome.ContentDigestChanged {
		t.Fatal("the visual flatten did not report a page content change")
	}
	if outcome.FieldCount != 0 {
		t.Fatalf("field count = %d, want 0 after the print flatten", outcome.FieldCount)
	}
	if !outcome.ContentDigestChanged {
		t.Fatal("the both pass did not report a page content change")
	}

	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
}

func TestFlattenRequiresGhostscript(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	original := GhostscriptLookPath
	GhostscriptLookPath = func() bool { return false }
	t.Cleanup(func() { GhostscriptLookPath = original })

	_, flattenErr := FlattenPDF(context.Background(), input, filepath.Join(dir, "out.pdf"), FlattenOptions{Mode: FlattenModeAnnotations})
	if flattenErr == nil || flattenErr.Code != ErrorCodeFlattenGhostscriptMissing {
		t.Fatalf("error = %+v, want %s", flattenErr, ErrorCodeFlattenGhostscriptMissing)
	}
}

func TestFlattenRejectsUnknownMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	_, flattenErr := FlattenPDF(context.Background(), input, filepath.Join(dir, "out.pdf"), FlattenOptions{Mode: "raster"})
	if flattenErr == nil || flattenErr.Code != ErrorCodeFlattenModeInvalid {
		t.Fatalf("error = %+v, want %s", flattenErr, ErrorCodeFlattenModeInvalid)
	}
}
