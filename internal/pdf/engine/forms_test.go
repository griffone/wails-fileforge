package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/primitives"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// writeFormFixturePDF creates a one-page AcroForm with one field of each type
// the forms tool supports: text, checkbox, radio, combo and list.
func writeFormFixturePDF(t *testing.T, path string) {
	t.Helper()

	dir := t.TempDir()
	source := `{"pages":{"1":{"content":{
		"text":[{"value":"FORM FIXTURE","pos":[40,780],"font":{"name":"Helvetica","size":14}}],
		"textfield":[{"id":"name","value":"Alice","pos":[40,700],"width":200,"height":20,"font":{"name":"Helvetica","size":12}}],
		"checkbox":[{"id":"agree","value":true,"pos":[40,660],"width":14}],
		"radiobuttongroup":[{"id":"color","value":"red","pos":[40,620],"width":150,"buttons":{"values":["red","blue"],"label":{"value":"%s","pos":"right","width":60,"font":{"name":"Helvetica","size":10}}}}],
		"combobox":[{"id":"city","value":"Paris","options":["Paris","Rome"],"pos":[40,570],"width":150,"height":20,"font":{"name":"Helvetica","size":12}}],
		"listbox":[{"id":"tags","multi":true,"options":["alpha","beta","gamma"],"pos":[40,480],"width":120,"height":50,"font":{"name":"Helvetica","size":12}}]
	}}}}`

	jsonPath := filepath.Join(dir, "form.json")
	if err := os.WriteFile(jsonPath, []byte(source), 0o644); err != nil {
		t.Fatalf("write form json: %v", err)
	}
	if err := api.CreateFile(context.Background(), "", jsonPath, path, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create form pdf: %v", err)
	}
}

func TestListFormFieldsReportsEveryType(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	fields, listErr := ListFormFields(context.Background(), input)
	if listErr != nil {
		t.Fatalf("list: %v", listErr)
	}
	if len(fields) != 5 {
		t.Fatalf("fields = %d, want 5: %+v", len(fields), fields)
	}

	byName := FormFieldByName(fields)
	if byName["name"].Type != FormFieldTypeText || byName["name"].Value != "Alice" {
		t.Fatalf("text field = %+v", byName["name"])
	}
	if byName["agree"].Type != FormFieldTypeCheckbox || byName["agree"].Value != true {
		t.Fatalf("checkbox field = %+v", byName["agree"])
	}
	if byName["color"].Type != FormFieldTypeRadio || byName["color"].Value != "red" {
		t.Fatalf("radio field = %+v", byName["color"])
	}
	if got, want := byName["color"].Options, []string{"red", "blue"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("radio options = %v, want %v", got, want)
	}
	if byName["city"].Type != FormFieldTypeCombo || byName["city"].Value != "Paris" {
		t.Fatalf("combo field = %+v", byName["city"])
	}
	if byName["tags"].Type != FormFieldTypeList {
		t.Fatalf("list field = %+v", byName["tags"])
	}
	if byName["name"].Required || byName["name"].ReadOnly {
		t.Fatalf("plain field flags = %+v", byName["name"])
	}
}

func TestListFormFieldsReadsRequiredAndReadOnlyFlags(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	setFormFieldFlags(t, input, "name", primitives.FieldRequired|primitives.FieldReadOnly)

	fields, listErr := ListFormFields(context.Background(), input)
	if listErr != nil {
		t.Fatalf("list: %v", listErr)
	}
	field := FormFieldByName(fields)["name"]
	if !field.Required || !field.ReadOnly {
		t.Fatalf("flags = %+v, want required and read-only", field)
	}
}

// setFormFieldFlags rewrites one terminal field's /Ff entry. pdfcpu's create
// JSON cannot express the required bit, so the test sets it directly.
func setFormFieldFlags(t *testing.T, path, name string, flags primitives.FieldFlags) {
	t.Helper()

	ctx, err := api.ReadContextFile(context.Background(), path)
	if err != nil {
		t.Fatalf("read context: %v", err)
	}
	fieldsObj, ok := ctx.Form.Find("Fields")
	if !ok {
		t.Fatal("fixture has no form fields")
	}
	fields, err := ctx.DereferenceArray(fieldsObj)
	if err != nil {
		t.Fatalf("dereference fields: %v", err)
	}
	found := false
	for _, entry := range fields {
		ref, ok := entry.(types.IndirectRef)
		if !ok {
			continue
		}
		dict, err := ctx.DereferenceDict(ref)
		if err != nil {
			continue
		}
		fieldName, _, err := ctx.DereferenceStringEntry(dict, "T")
		if err != nil || fieldName == nil || *fieldName != name {
			continue
		}
		dict["Ff"] = types.Integer(flags)
		found = true
	}
	if !found {
		t.Fatalf("field %q not found", name)
	}
	if err := api.WriteContextFile(context.Background(), ctx, path); err != nil {
		t.Fatalf("write context: %v", err)
	}
}

func TestFillFormFieldsWritesEverySupportedType(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	outcome, fillErr := FillFormFields(context.Background(), input, output, map[string]any{
		"name":  "Bob",
		"agree": false,
		"color": "blue",
		"city":  "Rome",
		"tags":  []any{"beta", "gamma"},
	}, false)
	if fillErr != nil {
		t.Fatalf("fill: %v", fillErr)
	}
	if len(outcome.FilledFields) != 5 {
		t.Fatalf("filled = %v", outcome.FilledFields)
	}

	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	byName := FormFieldByName(fields)
	if byName["name"].Value != "Bob" {
		t.Fatalf("name = %v", byName["name"].Value)
	}
	if byName["agree"].Value != false {
		t.Fatalf("agree = %v", byName["agree"].Value)
	}
	if byName["color"].Value != "blue" {
		t.Fatalf("color = %v", byName["color"].Value)
	}
	if byName["city"].Value != "Rome" {
		t.Fatalf("city = %v", byName["city"].Value)
	}
	if got := byName["tags"].Value; fmt.Sprint(got) != "[beta gamma]" {
		t.Fatalf("tags = %v", got)
	}
}

func TestFillFormFieldsRejectsUnknownFieldAndTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	cases := []struct {
		name   string
		values map[string]any
		code   string
		field  string
	}{
		{name: "unknown", values: map[string]any{"nope": "x"}, code: ErrorCodeFormsUnknownField, field: "nope"},
		{name: "checkbox text", values: map[string]any{"agree": "maybe"}, code: ErrorCodeFormsTypeMismatch, field: "agree"},
		{name: "radio value", values: map[string]any{"color": "green"}, code: ErrorCodeFormsValueInvalid, field: "color"},
		{name: "combo type", values: map[string]any{"city": true}, code: ErrorCodeFormsTypeMismatch, field: "city"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			output := filepath.Join(dir, testCase.name+"_filled.pdf")
			_, fillErr := FillFormFields(context.Background(), input, output, testCase.values, false)
			if fillErr == nil || fillErr.Code != testCase.code {
				t.Fatalf("error = %+v, want %s", fillErr, testCase.code)
			}
			if _, field, _ := strings.Cut(fillErr.Message, `"`); !strings.Contains(field, testCase.field) {
				t.Fatalf("message %q does not name %q", fillErr.Message, testCase.field)
			}
			if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
				t.Fatalf("an invalid fill wrote %s", output)
			}
		})
	}
}

func TestFormJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	sidecar := filepath.Join(dir, "form_form.json")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	if err := ExportFormJSON(context.Background(), input, sidecar); err != nil {
		t.Fatalf("export: %v", err)
	}
	raw, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var group map[string]any
	if err := json.Unmarshal(raw, &group); err != nil {
		t.Fatalf("sidecar is not JSON: %v", err)
	}
	if _, ok := group["forms"]; !ok {
		t.Fatalf("sidecar has no forms key: %s", raw)
	}

	values, parseErr := ParseFormJSON(string(raw))
	if parseErr != nil {
		t.Fatalf("parse: %v", parseErr)
	}
	if values["name"] != "Alice" {
		t.Fatalf("round-trip name = %v", values["name"])
	}
	if _, fillErr := FillFormFields(context.Background(), input, output, values, false); fillErr != nil {
		t.Fatalf("fill from round-trip json: %v", fillErr)
	}
}

func TestLockFormFieldsMakesEveryFieldReadOnly(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_locked.pdf")
	writeFormFixturePDF(t, input)

	outcome, lockErr := LockFormFields(context.Background(), input, output)
	if lockErr != nil {
		t.Fatalf("lock: %v", lockErr)
	}
	if outcome.LockedCount != 5 {
		t.Fatalf("locked = %d, want 5", outcome.LockedCount)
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

func TestFillFormFieldsCanLockInTheSamePass(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	if _, fillErr := FillFormFields(context.Background(), input, output, map[string]any{"name": "Carol"}, true); fillErr != nil {
		t.Fatalf("fill: %v", fillErr)
	}
	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	for _, field := range fields {
		if !field.ReadOnly {
			t.Fatalf("field %q is still editable after fill+lock", field.Name)
		}
	}
}

func TestFormsRejectEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeFormFixturePDF(t, plain)

	conf := model.NewAESConfiguration("secret", "secret", 256)
	if err := api.EncryptFile(context.Background(), plain, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	_, listErr := ListFormFields(context.Background(), encrypted)
	if listErr == nil || listErr.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("list error = %+v, want %s", listErr, ErrorCodeProtectedInputPDF)
	}
}

func TestDecodeFormValuesCSV(t *testing.T) {
	positional := "name,agree,city\nAlice,true,Paris\nBob,false,Rome\n"
	table, csvErr := DecodeFormValuesCSV(positional)
	if csvErr != nil {
		t.Fatalf("positional csv: %v", csvErr)
	}
	if table.HasFileColumn || len(table.Rows) != 2 {
		t.Fatalf("positional table = %+v", table)
	}
	if table.Rows[0].Values["name"] != "Alice" || table.Rows[1].Values["city"] != "Rome" {
		t.Fatalf("positional values = %+v", table.Rows)
	}

	withFile := "file,name\n/tmp/a.pdf,Alice\n/tmp/b.pdf,\n"
	table, csvErr = DecodeFormValuesCSV(withFile)
	if csvErr != nil {
		t.Fatalf("file csv: %v", csvErr)
	}
	if !table.HasFileColumn || len(table.Rows) != 2 {
		t.Fatalf("file table = %+v", table)
	}
	if _, present := table.Rows[1].Values["name"]; present {
		t.Fatalf("an empty cell must leave the field untouched: %+v", table.Rows[1].Values)
	}

	if _, csvErr := DecodeFormValuesCSV("name\n"); csvErr == nil {
		t.Fatal("expected an error for a CSV without data rows")
	}
	if _, csvErr := DecodeFormValuesCSV(""); csvErr == nil {
		t.Fatal("expected an error for an empty CSV")
	}
}

func writeBlankPagesPDF(t *testing.T, path string, pages int) {
	t.Helper()

	dir := t.TempDir()
	parts := make([]string, 0, 3)
	remaining := pages
	for index := 0; remaining > 0; index++ {
		chunk := remaining
		if chunk > 1000 {
			chunk = 1000
		}
		var builder strings.Builder
		builder.WriteString(`{"pages":{`)
		for page := 1; page <= chunk; page++ {
			if page > 1 {
				builder.WriteString(",")
			}
			fmt.Fprintf(&builder, `"%d":{"content":{}}`, page)
		}
		builder.WriteString("}}")

		jsonPath := filepath.Join(dir, fmt.Sprintf("pages-%d.json", index))
		if err := os.WriteFile(jsonPath, []byte(builder.String()), 0o644); err != nil {
			t.Fatalf("write pages json: %v", err)
		}
		part := filepath.Join(dir, fmt.Sprintf("pages-%d.pdf", index))
		if err := api.CreateFile(context.Background(), "", jsonPath, part, model.NewDefaultConfiguration()); err != nil {
			t.Fatalf("create pages pdf: %v", err)
		}
		parts = append(parts, part)
		remaining -= chunk
	}

	if len(parts) == 1 {
		if err := os.Rename(parts[0], path); err != nil {
			t.Fatalf("move pages pdf: %v", err)
		}
		return
	}
	if err := api.MergeCreateFile(context.Background(), parts, path, false, nil); err != nil {
		t.Fatalf("merge pages pdf: %v", err)
	}
}

func TestFormPageLimitIsEnforced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.pdf")
	writeBlankPagesPDF(t, path, FormMaxPageCount+1)

	_, listErr := ListFormFields(context.Background(), path)
	if listErr == nil || listErr.Code != ErrorCodeFormsPageLimit {
		t.Fatalf("error = %+v, want %s", listErr, ErrorCodeFormsPageLimit)
	}
}

func TestFormFieldLimitIsEnforced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "many.pdf")

	var builder strings.Builder
	builder.WriteString(`{"pages":{"1":{"content":{"textfield":[`)
	for index := 0; index <= FormMaxFieldCount; index++ {
		if index > 0 {
			builder.WriteString(",")
		}
		fmt.Fprintf(&builder,
			`{"id":"f%d","pos":[10,%d],"width":10,"height":10,"font":{"name":"Helvetica","size":6}}`,
			index, 20+(index%700))
	}
	builder.WriteString(`]}}}}`)

	jsonPath := filepath.Join(dir, "many.json")
	if err := os.WriteFile(jsonPath, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write many json: %v", err)
	}
	if err := api.CreateFile(context.Background(), "", jsonPath, path, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create many-field pdf: %v", err)
	}

	_, listErr := ListFormFields(context.Background(), path)
	if listErr == nil || listErr.Code != ErrorCodeFormsFieldLimit {
		t.Fatalf("error = %+v, want %s", listErr, ErrorCodeFormsFieldLimit)
	}
}
