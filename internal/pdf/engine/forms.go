package engine

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/form"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/primitives"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PDF forms: list AcroForm fields, fill them from validated values and lock
// them read-only. pdfcpu reads and writes the field tree; the planner validates
// the requested field names and value types against the real field list before
// anything is written, and every fill is read back field by field.
//
// pdfcpu has no AcroForm flatten (issue #1321): locking fields is the honest
// "make them read-only" operation. Visual flattening is a separate Ghostscript
// pass in flatten.go.

const (
	// FormMaxPageCount bounds one form document. It matches the other PDF tools.
	FormMaxPageCount = 2000
	// FormMaxFieldCount bounds how many fields a single document may expose.
	FormMaxFieldCount = 5000

	// FormFieldTypeText covers pdfcpu's text and date fields. pdfcpu reports a
	// date field as a text field with a format; the UI edits both as text.
	FormFieldTypeText     = "text"
	FormFieldTypeCheckbox = "checkbox"
	FormFieldTypeRadio    = "radio"
	FormFieldTypeCombo    = "combo"
	FormFieldTypeList     = "list"

	// FormFillUnchangedMarker is the documented CSV cell that leaves a field
	// untouched. An empty cell means the same thing.
	FormFillUnchangedMarker = "-"
)

const (
	ErrorCodeFormsModeInvalid      = "PDF_FORMS_MODE_INVALID"
	ErrorCodeFormsNoFields         = "PDF_FORMS_NO_FIELDS"
	ErrorCodeFormsFieldLimit       = "PDF_FORMS_FIELD_LIMIT"
	ErrorCodeFormsPageLimit        = "PDF_FORMS_PAGE_LIMIT"
	ErrorCodeFormsUnknownField     = "PDF_FORMS_UNKNOWN_FIELD"
	ErrorCodeFormsTypeMismatch     = "PDF_FORMS_TYPE_MISMATCH"
	ErrorCodeFormsValueInvalid     = "PDF_FORMS_VALUE_INVALID"
	ErrorCodeFormsDataInvalid      = "PDF_FORMS_DATA_INVALID"
	ErrorCodeFormsDuplicateField   = "PDF_FORMS_DUPLICATE_FIELD"
	ErrorCodeFormsLockFailed       = "PDF_FORMS_LOCK_FAILED"
	ErrorCodeFormsFailed           = "PDF_FORMS_FAILED"
	ErrorCodeFormsVerifyFailed     = "PDF_FORMS_VERIFY_FAILED"
	ErrorCodeFormsMissingResult    = "PDF_FORMS_EXECUTION_MISSING_RESULT"
	ErrorCodeFormsCSVInvalid       = "PDF_FORMS_CSV_INVALID"
	ErrorCodeFormsCSVInputMismatch = "PDF_FORMS_CSV_INPUT_MISMATCH"
)

// FormField is one AcroForm field as the UI and the plan JSON see it. Value is
// a string for text, radio, combo and list fields, a bool for a checkbox, and
// []string when a list box allows multiple selections.
type FormField struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Value    any      `json:"value"`
	Options  []string `json:"options,omitempty"`
	Required bool     `json:"required"`
	ReadOnly bool     `json:"readOnly"`
	Locked   bool     `json:"locked"`
	Page     int      `json:"page,omitempty"`
	Pages    []int    `json:"pages,omitempty"`
}

// FormFill is one validated fill request: field name to value plus whether the
// fields become read-only afterwards.
type FormFill struct {
	Values map[string]any
	Lock   bool
}

// FormFillOutcome reports what a fill or lock pass actually wrote.
type FormFillOutcome struct {
	Fields       []FormField
	FilledFields []string
	LockedCount  int
}

// ListFormFields reads every AcroForm field of inputPath. A document without a
// form is a typed error: the forms tool has nothing to show.
func ListFormFields(ctx context.Context, inputPath string) ([]FormField, *PageOpError) {
	if err := ctx.Err(); err != nil {
		return nil, pageOpCanceled("list form fields canceled", err)
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return nil, countErr
	}
	if pageCount > FormMaxPageCount {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsPageLimit,
			Message: fmt.Sprintf("%s has %d pages; forms are limited to %d pages", filepath.Base(inputPath), pageCount, FormMaxPageCount),
			Details: map[string]any{"pageCount": pageCount, "limit": FormMaxPageCount},
		}
	}

	fields, readErr := readPDFCPUFormFields(ctx, inputPath)
	if readErr != nil {
		return nil, readErr
	}
	if len(fields) > FormMaxFieldCount {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsFieldLimit,
			Message: fmt.Sprintf("%s has %d form fields; forms are limited to %d fields", filepath.Base(inputPath), len(fields), FormMaxFieldCount),
			Details: map[string]any{"fieldCount": len(fields), "limit": FormMaxFieldCount},
		}
	}
	if len(fields) == 0 {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsNoFields,
			Message: fmt.Sprintf("%s has no AcroForm fields", filepath.Base(inputPath)),
		}
	}

	flags := readFormFieldFlags(ctx, inputPath)
	result := make([]FormField, 0, len(fields))
	for _, field := range fields {
		info := flags[field.Name]
		result = append(result, projectFormField(field, info))
	}

	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Page != result[j].Page {
			return result[i].Page < result[j].Page
		}
		return result[i].Name < result[j].Name
	})

	return result, nil
}

func readPDFCPUFormFields(ctx context.Context, inputPath string) ([]form.Field, *PageOpError) {
	file, err := os.Open(inputPath)
	if err != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}
	defer func() { _ = file.Close() }()

	fields, readErr := api.FormFields(pdfCPUContext(ctx), file, newPDFCPUConfig())
	if readErr != nil {
		if pageOpErrorIsProtected(readErr) {
			return nil, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
				Cause:   readErr,
			}
		}
		message := strings.ToLower(readErr.Error())
		if strings.Contains(message, "no form fields") || strings.Contains(message, "no form available") {
			return nil, nil
		}
		return nil, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the form fields of %s could not be read", filepath.Base(inputPath)),
			Cause:   readErr,
		}
	}

	return fields, nil
}

func projectFormField(field form.Field, flags formFieldFlags) FormField {
	projected := FormField{
		Name:     formFieldName(field),
		Page:     firstFieldPage(field.Pages),
		Pages:    append([]int(nil), field.Pages...),
		Required: flags.Required,
		ReadOnly: flags.ReadOnly || field.Locked,
		Locked:   field.Locked,
	}

	switch field.Typ {
	case form.FTCheckBox:
		projected.Type = FormFieldTypeCheckbox
		projected.Value = field.V == "Yes"
	case form.FTRadioButtonGroup:
		projected.Type = FormFieldTypeRadio
		projected.Value = field.V
		projected.Options = splitFormOptions(field.Opts)
	case form.FTComboBox:
		projected.Type = FormFieldTypeCombo
		projected.Value = field.V
		projected.Options = splitFormOptions(field.Opts)
	case form.FTListBox:
		projected.Type = FormFieldTypeList
		projected.Options = splitFormOptions(field.Opts)
		values := splitFormOptions(field.V)
		if len(values) <= 1 {
			projected.Value = field.V
		} else {
			projected.Value = values
		}
	default:
		projected.Type = FormFieldTypeText
		projected.Value = field.V
	}

	return projected
}

func formFieldName(field form.Field) string {
	if name := strings.TrimSpace(field.Name); name != "" {
		return name
	}
	if name := strings.TrimSpace(field.AltName); name != "" {
		return name
	}

	return strings.TrimSpace(field.ID)
}

func firstFieldPage(pages []int) int {
	if len(pages) == 0 {
		return 0
	}

	return pages[0]
}

// splitFormOptions decodes pdfcpu's comma-joined field option list. pdfcpu joins
// options with "," when it lists fields; an option that contains a comma is not
// representable in that list and is documented as a limitation.
func splitFormOptions(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	parts := strings.Split(trimmed, ",")
	options := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		options = append(options, value)
	}

	return options
}

// fillFormFields writes the requested values into a copy of inputPath. The
// values are validated against the real field list first; any mismatch is a
// typed error naming the field, never a partial write.
func FillFormFields(ctx context.Context, inputPath, outputPath string, values map[string]any, lock bool) (FormFillOutcome, *PageOpError) {
	outcome := FormFillOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("fill form canceled", err)
	}

	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	fields, listErr := ListFormFields(ctx, inputPath)
	if listErr != nil {
		return outcome, listErr
	}

	requested, assignErr := buildFormAssignments(fields, values)
	if assignErr != nil {
		return outcome, assignErr
	}
	if len(requested) == 0 {
		return outcome, &PageOpError{
			Code:    ErrorCodeFormsValueInvalid,
			Message: "no form values were supplied",
		}
	}

	// Locking is a property of every field in the output, not only of the
	// values the request changed. Filling a locked form therefore writes every
	// field back with its current value plus the read-only flag, in one pass.
	assignments := requested
	if lock {
		assignments = appendMissingFieldAssignments(fields, requested)
	}

	formData := assignmentsToForm(assignments, lock)
	if writeErr := writeFilledForm(ctx, inputPath, outputPath, formData); writeErr != nil {
		return outcome, writeErr
	}

	verified, verifyErr := verifyFilledForm(ctx, outputPath, assignments)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}

	filled := make([]string, 0, len(requested))
	for _, assignment := range requested {
		filled = append(filled, assignment.field.Name)
	}
	sort.Strings(filled)

	outcome.Fields = verified
	outcome.FilledFields = filled
	if lock {
		outcome.LockedCount = len(verified)
	}

	return outcome, nil
}

// LockFormFields marks every field of inputPath read-only in outputPath.
func LockFormFields(ctx context.Context, inputPath, outputPath string) (FormFillOutcome, *PageOpError) {
	outcome := FormFillOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("lock form canceled", err)
	}

	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	fields, listErr := ListFormFields(ctx, inputPath)
	if listErr != nil {
		return outcome, listErr
	}

	// An empty selection means every field to pdfcpu.
	if err := api.LockFormFieldsFile(pdfCPUContext(ctx), inputPath, outputPath, nil, newPDFCPUConfig()); err != nil {
		_ = os.Remove(outputPath)
		if pageOpErrorIsProtected(err) {
			return outcome, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
				Cause:   err,
			}
		}
		return outcome, &PageOpError{
			Code:    ErrorCodeFormsLockFailed,
			Message: fmt.Sprintf("failed to lock the form fields of %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	verified, verifyErr := ListFormFields(ctx, outputPath)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeFormsVerifyFailed,
			Message: fmt.Sprintf("the locked form could not be read back: %s", filepath.Base(outputPath)),
			Cause:   verifyErr,
		}
	}

	for _, field := range verified {
		if !field.ReadOnly {
			_ = os.Remove(outputPath)
			return outcome, &PageOpError{
				Code:    ErrorCodeFormsVerifyFailed,
				Message: fmt.Sprintf("field %q is still editable after locking", field.Name),
				Details: map[string]any{"field": field.Name, "fieldCount": len(fields)},
			}
		}
	}

	outcome.Fields = verified
	outcome.LockedCount = len(verified)

	return outcome, nil
}

// ExportFormJSON writes pdfcpu's form JSON for inputPath. The shape is the one
// api.FillFormFile and the pdfcpu CLI read, so the sidecar round-trips.
func ExportFormJSON(ctx context.Context, inputPath, outputPath string) *PageOpError {
	if outputPath == "" {
		return &PageOpError{Code: ErrorCodeValidation, Message: "outputPath is required"}
	}
	if inputPath == "" {
		return &PageOpError{Code: ErrorCodeValidation, Message: "inputPath is required"}
	}
	if filepath.Clean(inputPath) == filepath.Clean(outputPath) {
		return &PageOpError{Code: ErrorCodeOutputCollidesInput, Message: "the form sidecar collides with the input PDF"}
	}

	file, err := os.Open(inputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}
	defer func() { _ = file.Close() }()

	output, err := os.Create(outputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("the form sidecar could not be created: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}

	writeErr := api.ExportFormJSON(pdfCPUContext(ctx), file, output, inputPath, newPDFCPUConfig())
	closeErr := output.Close()
	if writeErr != nil {
		_ = os.Remove(outputPath)
		return &PageOpError{
			Code:    ErrorCodeFormsFailed,
			Message: fmt.Sprintf("the form fields of %s could not be exported", filepath.Base(inputPath)),
			Cause:   writeErr,
		}
	}
	if closeErr != nil {
		_ = os.Remove(outputPath)
		return &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("the form sidecar could not be written: %s", filepath.Base(outputPath)),
			Cause:   closeErr,
		}
	}

	if info, statErr := os.Stat(outputPath); statErr != nil || info.Size() == 0 {
		_ = os.Remove(outputPath)
		return &PageOpError{
			Code:    ErrorCodeFormsFailed,
			Message: fmt.Sprintf("the form sidecar is empty: %s", filepath.Base(outputPath)),
		}
	}

	return nil
}

// ParseFormJSON decodes a pdfcpu form JSON document into per-field values. Only
// the first form is used, mirroring api.FillForm. Unknown keys are rejected so a
// typo cannot be silently ignored.
func ParseFormJSON(raw string) (map[string]any, *PageOpError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, &PageOpError{Code: ErrorCodeFormsDataInvalid, Message: "formData is empty"}
	}

	var group form.FormGroup
	if err := json.Unmarshal([]byte(trimmed), &group); err != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsDataInvalid,
			Message: "formData is not a pdfcpu form JSON document",
			Cause:   err,
		}
	}
	if len(group.Forms) == 0 {
		return nil, &PageOpError{Code: ErrorCodeFormsDataInvalid, Message: "formData has no forms"}
	}

	data := group.Forms[0]
	values := make(map[string]any)
	add := func(name, id string, value any) *PageOpError {
		key := strings.TrimSpace(name)
		if key == "" {
			key = strings.TrimSpace(id)
		}
		if key == "" {
			return &PageOpError{Code: ErrorCodeFormsDataInvalid, Message: "formData has a field without a name"}
		}
		if _, exists := values[key]; exists {
			return &PageOpError{
				Code:    ErrorCodeFormsDuplicateField,
				Message: fmt.Sprintf("formData lists field %q more than once", key),
			}
		}
		values[key] = value
		return nil
	}

	for _, field := range data.TextFields {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Value); err != nil {
			return nil, err
		}
	}
	for _, field := range data.DateFields {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Value); err != nil {
			return nil, err
		}
	}
	for _, field := range data.CheckBoxes {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Value); err != nil {
			return nil, err
		}
	}
	for _, field := range data.RadioButtonGroups {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Value); err != nil {
			return nil, err
		}
	}
	for _, field := range data.ComboBoxes {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Value); err != nil {
			return nil, err
		}
	}
	for _, field := range data.ListBoxes {
		if field == nil {
			continue
		}
		if err := add(field.Name, field.ID, field.Values); err != nil {
			return nil, err
		}
	}

	return values, nil
}

// MergeFormValues overlays values on top of base; the explicit values win.
func MergeFormValues(base, values map[string]any) map[string]any {
	if len(base) == 0 {
		return values
	}
	if len(values) == 0 {
		return base
	}

	merged := make(map[string]any, len(base)+len(values))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range values {
		merged[key] = value
	}

	return merged
}

type formAssignment struct {
	field FormField
	kind  string
	text  string
	flag  bool
	list  []string
}

func buildFormAssignments(fields []FormField, values map[string]any) ([]formAssignment, *PageOpError) {
	byName := make(map[string]FormField, len(fields))
	for _, field := range fields {
		byName[field.Name] = field
	}

	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)

	assignments := make([]formAssignment, 0, len(names))
	for _, name := range names {
		field, ok := byName[name]
		if !ok {
			return nil, unknownFormFieldError(name, byName)
		}

		assignment, valueErr := coerceFormValue(field, values[name])
		if valueErr != nil {
			return nil, valueErr
		}
		assignments = append(assignments, assignment)
	}

	return assignments, nil
}

// appendMissingFieldAssignments adds one assignment per field that is not
// already in assignments, carrying its current value. The result is the full
// field set a lock pass must write.
func appendMissingFieldAssignments(fields []FormField, assignments []formAssignment) []formAssignment {
	present := make(map[string]struct{}, len(assignments))
	for _, assignment := range assignments {
		present[assignment.field.Name] = struct{}{}
	}

	result := append([]formAssignment(nil), assignments...)
	for _, field := range fields {
		if _, ok := present[field.Name]; ok {
			continue
		}
		result = append(result, formAssignmentFromField(field))
	}

	return result
}

func formAssignmentFromField(field FormField) formAssignment {
	assignment := formAssignment{field: field}
	switch field.Type {
	case FormFieldTypeCheckbox:
		assignment.kind = FormFieldTypeCheckbox
		assignment.flag, _ = field.Value.(bool)
	case FormFieldTypeRadio:
		assignment.kind = FormFieldTypeRadio
		assignment.text, _ = field.Value.(string)
	case FormFieldTypeCombo:
		assignment.kind = FormFieldTypeCombo
		assignment.text, _ = field.Value.(string)
	case FormFieldTypeList:
		assignment.kind = FormFieldTypeList
		switch value := field.Value.(type) {
		case []string:
			assignment.list = append([]string(nil), value...)
		case string:
			if value != "" {
				assignment.list = []string{value}
			}
		}
	default:
		assignment.kind = FormFieldTypeText
		assignment.text, _ = field.Value.(string)
	}

	return assignment
}

func unknownFormFieldError(name string, known map[string]FormField) *PageOpError {
	available := make([]string, 0, len(known))
	for key := range known {
		available = append(available, key)
	}
	sort.Strings(available)

	const maxListed = 12
	listed := available
	suffix := ""
	if len(listed) > maxListed {
		listed = listed[:maxListed]
		suffix = ", ..."
	}

	return &PageOpError{
		Code:    ErrorCodeFormsUnknownField,
		Message: fmt.Sprintf("form field %q does not exist; available fields: %s%s", name, strings.Join(listed, ", "), suffix),
		Details: map[string]any{"field": name, "available": available},
	}
}

func coerceFormValue(field FormField, raw any) (formAssignment, *PageOpError) {
	assignment := formAssignment{field: field}

	switch field.Type {
	case FormFieldTypeCheckbox:
		flag, ok := coerceFormBool(raw)
		if !ok {
			return assignment, formTypeMismatchError(field, "true or false")
		}
		assignment.kind = FormFieldTypeCheckbox
		assignment.flag = flag
	case FormFieldTypeRadio:
		text, ok := coerceFormText(raw)
		if !ok {
			return assignment, formTypeMismatchError(field, "one of its options")
		}
		if text != "" && len(field.Options) > 0 && !containsFold(field.Options, text) {
			return assignment, &PageOpError{
				Code:    ErrorCodeFormsValueInvalid,
				Message: fmt.Sprintf("field %q does not offer %q; options: %s", field.Name, text, strings.Join(field.Options, ", ")),
				Details: map[string]any{"field": field.Name, "value": text, "options": field.Options},
			}
		}
		assignment.kind = FormFieldTypeRadio
		assignment.text = text
	case FormFieldTypeCombo:
		text, ok := coerceFormText(raw)
		if !ok {
			return assignment, formTypeMismatchError(field, "text")
		}
		assignment.kind = FormFieldTypeCombo
		assignment.text = text
	case FormFieldTypeList:
		list, ok := coerceFormList(raw)
		if !ok {
			return assignment, formTypeMismatchError(field, "text or a list of text values")
		}
		if len(field.Options) > 0 {
			for _, value := range list {
				if !containsFold(field.Options, value) {
					return assignment, &PageOpError{
						Code:    ErrorCodeFormsValueInvalid,
						Message: fmt.Sprintf("field %q does not offer %q; options: %s", field.Name, value, strings.Join(field.Options, ", ")),
						Details: map[string]any{"field": field.Name, "value": value, "options": field.Options},
					}
				}
			}
		}
		assignment.kind = FormFieldTypeList
		assignment.list = list
	default:
		text, ok := coerceFormText(raw)
		if !ok {
			return assignment, formTypeMismatchError(field, "text")
		}
		assignment.kind = FormFieldTypeText
		assignment.text = text
	}

	return assignment, nil
}

func formTypeMismatchError(field FormField, expected string) *PageOpError {
	return &PageOpError{
		Code:    ErrorCodeFormsTypeMismatch,
		Message: fmt.Sprintf("field %q is a %s field and expects %s", field.Name, field.Type, expected),
		Details: map[string]any{"field": field.Name, "type": field.Type, "expected": expected},
	}
}

func coerceFormText(raw any) (string, bool) {
	switch value := raw.(type) {
	case string:
		return value, true
	case json.Number:
		return value.String(), true
	case float64:
		return trimFloat(value), true
	case int:
		return fmt.Sprint(value), true
	case int64:
		return fmt.Sprint(value), true
	case bool:
		return "", false
	default:
		return "", false
	}
}

func trimFloat(value float64) string {
	if value == float64(int64(value)) {
		return fmt.Sprint(int64(value))
	}

	return fmt.Sprint(value)
}

func coerceFormBool(raw any) (bool, bool) {
	switch value := raw.(type) {
	case bool:
		return value, true
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "yes", "1", "x", "on":
			return true, true
		case "false", "no", "0", "off", "":
			return false, true
		}
	}

	return false, false
}

func coerceFormList(raw any) ([]string, bool) {
	switch value := raw.(type) {
	case string:
		if strings.TrimSpace(value) == "" {
			return nil, true
		}
		return []string{value}, true
	case []string:
		return append([]string(nil), value...), true
	case []any:
		values := make([]string, 0, len(value))
		for _, entry := range value {
			text, ok := coerceFormText(entry)
			if !ok {
				return nil, false
			}
			values = append(values, text)
		}
		return values, true
	case nil:
		return nil, true
	}

	return nil, false
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(want)) {
			return true
		}
	}

	return false
}

func assignmentsToForm(assignments []formAssignment, lock bool) form.Form {
	formData := form.Form{}
	for _, assignment := range assignments {
		locked := assignment.field.ReadOnly || lock
		switch assignment.kind {
		case FormFieldTypeCheckbox:
			formData.CheckBoxes = append(formData.CheckBoxes, &form.CheckBox{
				ID:     assignment.field.Name,
				Name:   assignment.field.Name,
				Value:  assignment.flag,
				Locked: locked,
			})
		case FormFieldTypeRadio:
			formData.RadioButtonGroups = append(formData.RadioButtonGroups, &form.RadioButtonGroup{
				ID:      assignment.field.Name,
				Name:    assignment.field.Name,
				Options: assignment.field.Options,
				Value:   assignment.text,
				Locked:  locked,
			})
		case FormFieldTypeCombo:
			formData.ComboBoxes = append(formData.ComboBoxes, &form.ComboBox{
				ID:      assignment.field.Name,
				Name:    assignment.field.Name,
				Options: assignment.field.Options,
				Value:   assignment.text,
				Locked:  locked,
			})
		case FormFieldTypeList:
			formData.ListBoxes = append(formData.ListBoxes, &form.ListBox{
				ID:      assignment.field.Name,
				Name:    assignment.field.Name,
				Options: assignment.field.Options,
				Values:  assignment.list,
				Locked:  locked,
			})
		default:
			formData.TextFields = append(formData.TextFields, &form.TextField{
				ID:     assignment.field.Name,
				Name:   assignment.field.Name,
				Value:  assignment.text,
				Locked: locked,
			})
		}
	}

	return formData
}

func writeFilledForm(ctx context.Context, inputPath, outputPath string, formData form.Form) *PageOpError {
	payload, err := json.Marshal(form.FormGroup{
		Header: form.Header{Source: filepath.Base(inputPath), Version: "pdfcpu"},
		Forms:  []form.Form{formData},
	})
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeFormsDataInvalid,
			Message: "the form values could not be encoded",
			Cause:   err,
		}
	}

	dir := filepath.Dir(outputPath)
	temp, err := os.CreateTemp(dir, ".fileforge-form-*.json")
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("a temporary form file could not be created next to %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()

	if _, err := temp.Write(payload); err != nil {
		_ = temp.Close()
		return &PageOpError{
			Code:    ErrorCodeFormsFailed,
			Message: "the form values could not be staged",
			Cause:   err,
		}
	}
	if err := temp.Close(); err != nil {
		return &PageOpError{
			Code:    ErrorCodeFormsFailed,
			Message: "the form values could not be staged",
			Cause:   err,
		}
	}

	if err := api.FillFormFile(pdfCPUContext(ctx), inputPath, tempPath, outputPath, newPDFCPUConfig()); err != nil {
		if errors.Is(err, api.ErrNoFormFieldsAffected) {
			// pdfcpu reports a fill that changed nothing as an error and removes
			// its staged output. The values already match, so copy the source
			// and let verification prove every requested value held.
			if copyErr := copyPDFFile(inputPath, outputPath); copyErr != nil {
				return copyErr
			}
			return nil
		}
		_ = os.Remove(outputPath)
		if pageOpErrorIsProtected(err) {
			return &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
				Cause:   err,
			}
		}
		return &PageOpError{
			Code:    ErrorCodeFormsFailed,
			Message: fmt.Sprintf("failed to fill the form fields of %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return nil
}

func copyPDFFile(inputPath, outputPath string) *PageOpError {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output PDF could not be written: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}

	return nil
}

func verifyFilledForm(ctx context.Context, outputPath string, assignments []formAssignment) ([]FormField, *PageOpError) {
	fields, listErr := ListFormFields(ctx, outputPath)
	if listErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsVerifyFailed,
			Message: fmt.Sprintf("the filled form could not be read back: %s", filepath.Base(outputPath)),
			Cause:   listErr,
		}
	}

	byName := make(map[string]FormField, len(fields))
	for _, field := range fields {
		byName[field.Name] = field
	}

	for _, assignment := range assignments {
		actual, ok := byName[assignment.field.Name]
		if !ok {
			return nil, &PageOpError{
				Code:    ErrorCodeFormsVerifyFailed,
				Message: fmt.Sprintf("field %q disappeared from the filled PDF", assignment.field.Name),
				Details: map[string]any{"field": assignment.field.Name},
			}
		}
		if !formValueMatches(assignment, actual) {
			return nil, &PageOpError{
				Code:    ErrorCodeFormsVerifyFailed,
				Message: fmt.Sprintf("field %q did not keep the requested value", assignment.field.Name),
				Details: map[string]any{
					"field":    assignment.field.Name,
					"expected": formAssignmentValue(assignment),
					"actual":   actual.Value,
				},
			}
		}
	}

	return fields, nil
}

func formValueMatches(assignment formAssignment, field FormField) bool {
	switch assignment.kind {
	case FormFieldTypeCheckbox:
		value, ok := field.Value.(bool)
		return ok && value == assignment.flag
	case FormFieldTypeList:
		if len(assignment.list) == 0 {
			return formListValueEmpty(field.Value)
		}
		values, ok := field.Value.([]string)
		if !ok {
			text, isText := field.Value.(string)
			if isText {
				values = []string{text}
			} else {
				return false
			}
		}
		if len(values) != len(assignment.list) {
			return false
		}
		for index, value := range assignment.list {
			if !strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(values[index])) {
				return false
			}
		}
		return true
	default:
		value, ok := field.Value.(string)
		return ok && value == assignment.text
	}
}

func formListValueEmpty(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []string:
		if len(typed) == 0 {
			return true
		}
		for _, entry := range typed {
			if strings.TrimSpace(entry) != "" {
				return false
			}
		}
		return true
	}

	return false
}

func formAssignmentValue(assignment formAssignment) any {
	switch assignment.kind {
	case FormFieldTypeCheckbox:
		return assignment.flag
	case FormFieldTypeList:
		return assignment.list
	default:
		return assignment.text
	}
}

type formFieldFlags struct {
	Required bool
	ReadOnly bool
}

// readFormFieldFlags walks the AcroForm field tree and reads the /Ff required
// and read-only bits per fully qualified field name. pdfcpu's public field list
// does not expose these two flags, so the tool reads them directly. The walk is
// best effort: an error leaves the flags false instead of failing a list.
func readFormFieldFlags(ctx context.Context, inputPath string) map[string]formFieldFlags {
	flags := make(map[string]formFieldFlags)

	readCtx, err := api.ReadContextFile(pdfCPUContext(ctx), inputPath)
	if err != nil || readCtx == nil {
		return flags
	}
	if len(readCtx.Form) == 0 {
		return flags
	}

	fieldsObj, found := readCtx.Form.Find("Fields")
	if !found {
		return flags
	}
	fields, err := readCtx.DereferenceArray(fieldsObj)
	if err != nil {
		return flags
	}

	visited := make(map[int]struct{})
	for _, entry := range fields {
		ref, ok := entry.(types.IndirectRef)
		if !ok {
			continue
		}
		walkFormFieldDicts(readCtx, ref, "", visited, flags)
	}

	return flags
}

func walkFormFieldDicts(ctx *model.Context, ref types.IndirectRef, prefix string, visited map[int]struct{}, flags map[string]formFieldFlags) {
	objectNumber := ref.ObjectNumber.Value()
	if _, seen := visited[objectNumber]; seen {
		return
	}
	visited[objectNumber] = struct{}{}

	dict, err := ctx.DereferenceDict(ref)
	if err != nil || len(dict) == 0 {
		return
	}

	name := prefix
	if partial, _, nameErr := ctx.DereferenceStringEntry(dict, "T"); nameErr == nil && partial != nil {
		if trimmed := strings.TrimSpace(*partial); trimmed != "" {
			if name == "" {
				name = trimmed
			} else {
				name += "." + trimmed
			}
		}
	}

	ff, ffErr := inheritedFormFlags(ctx, dict, 0)
	if ffErr == nil && ff != nil && name != "" {
		value := primitives.FieldFlags(ff.Value())
		current := flags[name]
		if value&primitives.FieldRequired > 0 {
			current.Required = true
		}
		if value&primitives.FieldReadOnly > 0 {
			current.ReadOnly = true
		}
		flags[name] = current
	}

	if kidsObj, found := dict.Find("Kids"); found {
		kids, kidErr := ctx.DereferenceArray(kidsObj)
		if kidErr == nil {
			for _, kid := range kids {
				kidRef, ok := kid.(types.IndirectRef)
				if !ok {
					continue
				}
				walkFormFieldDicts(ctx, kidRef, name, visited, flags)
			}
		}
	}
}

func inheritedFormFlags(ctx *model.Context, dict types.Dict, depth int) (*types.Integer, error) {
	if depth > 32 {
		return nil, fmt.Errorf("form field inheritance is too deep")
	}

	ff, _, err := ctx.DereferenceIntegerEntry(dict, "Ff")
	if err != nil {
		return nil, err
	}
	if ff != nil {
		return ff, nil
	}

	parent := dict.IndirectRefEntry("Parent")
	if parent == nil {
		return nil, nil
	}
	parentDict, err := ctx.DereferenceDict(*parent)
	if err != nil {
		return nil, err
	}

	return inheritedFormFlags(ctx, parentDict, depth+1)
}

// FormValueIsEmpty reports whether a CSV cell leaves a field untouched.
func FormValueIsEmpty(raw string) bool {
	trimmed := strings.TrimSpace(raw)

	return trimmed == "" || trimmed == FormFillUnchangedMarker
}

// DecodeCSVFormValues turns one parsed CSV row into the values map for one input.
// Empty cells and "-" leave the field untouched.
func DecodeCSVFormValues(headers []string, row []string) (map[string]any, *PageOpError) {
	if len(row) > len(headers) {
		return nil, &PageOpError{
			Code:    ErrorCodeFormsCSVInvalid,
			Message: fmt.Sprintf("a CSV row has %d cells but the header has %d columns", len(row), len(headers)),
		}
	}

	values := make(map[string]any)
	for index, header := range headers {
		if index >= len(row) {
			break
		}
		cell := row[index]
		if FormValueIsEmpty(cell) {
			continue
		}
		values[header] = cell
	}

	return values, nil
}

// DecodeFormValuesCSV decodes a whole CSV document into one values map per
// record. The header row names the fields. An optional leading `file` or
// `input` column selects the input by base name or absolute path; without it,
// record N applies to input N in request order.
func DecodeFormValuesCSV(raw string) (FormCSVTable, *PageOpError) {
	table := FormCSVTable{}

	records, err := parseCSVRecords(raw)
	if err != nil {
		return table, &PageOpError{
			Code:    ErrorCodeFormsCSVInvalid,
			Message: "the CSV form data is not valid",
			Cause:   err,
		}
	}
	if len(records) == 0 {
		return table, &PageOpError{Code: ErrorCodeFormsCSVInvalid, Message: "the CSV form data is empty"}
	}

	header := records[0]
	if len(header) == 0 {
		return table, &PageOpError{Code: ErrorCodeFormsCSVInvalid, Message: "the CSV form data has no header row"}
	}

	fileColumn := -1
	fieldStart := 0
	first := strings.ToLower(strings.TrimSpace(header[0]))
	if first == "file" || first == "input" || first == "filename" {
		fileColumn = 0
		fieldStart = 1
	}

	headers := make([]string, 0, len(header)-fieldStart)
	seen := make(map[string]struct{}, len(header)-fieldStart)
	for index := fieldStart; index < len(header); index++ {
		name := strings.TrimSpace(header[index])
		if name == "" {
			return table, &PageOpError{
				Code:    ErrorCodeFormsCSVInvalid,
				Message: fmt.Sprintf("CSV column %d has an empty field name", index+1),
			}
		}
		if _, duplicate := seen[name]; duplicate {
			return table, &PageOpError{
				Code:    ErrorCodeFormsCSVInvalid,
				Message: fmt.Sprintf("CSV field %q appears more than once", name),
			}
		}
		seen[name] = struct{}{}
		headers = append(headers, name)
	}
	if len(headers) == 0 {
		return table, &PageOpError{Code: ErrorCodeFormsCSVInvalid, Message: "the CSV form data has no field columns"}
	}

	table.HasFileColumn = fileColumn >= 0
	table.Headers = headers

	for index, record := range records[1:] {
		values, cellErr := DecodeCSVFormValues(header[fieldStart:], record[fieldStart:])
		if cellErr != nil {
			return table, cellErr
		}

		row := FormCSVRow{Values: values}
		if table.HasFileColumn {
			if len(record) == 0 || strings.TrimSpace(record[0]) == "" {
				return table, &PageOpError{
					Code:    ErrorCodeFormsCSVInputMismatch,
					Message: fmt.Sprintf("CSV row %d has no file name", index+2),
				}
			}
			row.Input = strings.TrimSpace(record[0])
		}
		table.Rows = append(table.Rows, row)
	}

	if len(table.Rows) == 0 {
		return table, &PageOpError{Code: ErrorCodeFormsCSVInvalid, Message: "the CSV form data has no data rows"}
	}

	return table, nil
}

// FormCSVTable is one decoded CSV form document.
type FormCSVTable struct {
	Headers       []string
	HasFileColumn bool
	Rows          []FormCSVRow
}

// FormCSVRow is one CSV record: either an explicit input selector or a
// positional record.
type FormCSVRow struct {
	Input  string
	Values map[string]any
}

// ParseCSVRecords splits raw CSV into records, tolerating CRLF and quoting.
func parseCSVRecords(raw string) ([][]string, error) {
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	return records, nil
}

// FormFieldByName indexes a field list by name.
func FormFieldByName(fields []FormField) map[string]FormField {
	index := make(map[string]FormField, len(fields))
	for _, field := range fields {
		index[field.Name] = field
	}

	return index
}

// ValidateFormValues validates the requested values against the real field
// list and returns how many fields would be written.
func ValidateFormValues(fields []FormField, values map[string]any) (int, *PageOpError) {
	assignments, err := buildFormAssignments(fields, values)
	if err != nil {
		return 0, err
	}

	return len(assignments), nil
}
