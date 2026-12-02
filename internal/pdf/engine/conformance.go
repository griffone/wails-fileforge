package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/platform/fsx"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PDF/A and PDF/UA conformance inspection.
//
// The built-in mode is a readiness check, never a certificate: it reads the
// document catalog and the XMP identification packet, and it says "unknown"
// whenever pdfcpu cannot answer a question. Authoritative validation is only
// performed by a detected veraPDF CLI; this package never downloads or embeds
// one.

const (
	ConformanceProfilePDFA1B = "pdfa-1b"
	ConformanceProfilePDFA2B = "pdfa-2b"
	ConformanceProfilePDFA3B = "pdfa-3b"
	ConformanceProfilePDFA4  = "pdfa-4"
	ConformanceProfilePDFUA1 = "pdfua-1"

	ConformanceModeReadiness     = "readiness"
	ConformanceModeAuthoritative = "authoritative"

	ConformanceStatusPass    = "pass"
	ConformanceStatusFail    = "fail"
	ConformanceStatusWarn    = "warn"
	ConformanceStatusUnknown = "unknown"

	ErrorCodeConformanceProfileInvalid    = "CONFORMANCE_PROFILE_INVALID"
	ErrorCodeConformanceModeInvalid       = "CONFORMANCE_MODE_INVALID"
	ErrorCodeConformanceEngineRequired    = "CONFORMANCE_ENGINE_REQUIRED"
	ErrorCodeConformanceEngineFailed      = "CONFORMANCE_ENGINE_FAILED"
	ErrorCodeConformanceFailed            = "CONFORMANCE_FAILED"
	ErrorCodeConformanceReportWriteFailed = "CONFORMANCE_REPORT_WRITE_FAILED"
	ErrorCodeConformanceVerifyFailed      = "CONFORMANCE_VERIFY_FAILED"
)

const (
	// conformanceMaxStructureNodes bounds the best-effort structure-tree walk so
	// a cyclic or adversarial document cannot hang the inspection.
	conformanceMaxStructureNodes = 100000
	// conformanceMaxFailedRules bounds the failed-rule list in the report.
	conformanceMaxFailedRules = 1000
	// conformanceEngineTimeout bounds one veraPDF run. veraPDF is a Java CLI and
	// a large document can take a while; the job engine can still cancel it.
	conformanceEngineTimeout = 3 * time.Minute
)

// ConformanceEngineInstallGuidance is the one sentence the tool returns when
// authoritative mode is requested without veraPDF.
const ConformanceEngineInstallGuidance = "Install Java 8-21 and the veraPDF CLI, make `verapdf` available on PATH, then retry: verapdf -f <flavour> --format json <file>"

// ConformanceCheck is one readiness or validation check in the report.
type ConformanceCheck struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// ConformanceFailedRule maps one veraPDF failed rule and its first failing
// check to the report.
type ConformanceFailedRule struct {
	RuleID        string `json:"ruleId"`
	Description   string `json:"description"`
	Specification string `json:"specification,omitempty"`
	Clause        string `json:"clause,omitempty"`
	TestNumber    int    `json:"testNumber,omitempty"`
	FailedChecks  int    `json:"failedChecks"`
	Location      string `json:"location,omitempty"`
	Context       string `json:"context,omitempty"`
	ErrorMessage  string `json:"errorMessage,omitempty"`
}

// ConformanceSummary counts the checks by status.
type ConformanceSummary struct {
	Pass    int `json:"pass"`
	Fail    int `json:"fail"`
	Warn    int `json:"warn"`
	Unknown int `json:"unknown"`
}

// ConformanceReport is the JSON document written next to the input PDF.
// The input PDF is never rewritten.
type ConformanceReport struct {
	Profile       string                  `json:"profile"`
	Mode          string                  `json:"mode"`
	Authoritative bool                    `json:"authoritative"`
	FileName      string                  `json:"fileName"`
	Checks        []ConformanceCheck      `json:"checks"`
	FailedRules   []ConformanceFailedRule `json:"failedRules"`
	Summary       ConformanceSummary      `json:"summary"`
}

type ConformanceProfile struct {
	ID          string
	Label       string
	Flavour     string
	PDFAPart    string
	Conformance string
	PDFUA       bool
}

var conformanceProfiles = []ConformanceProfile{
	{ID: ConformanceProfilePDFA1B, Label: "PDF/A-1b", Flavour: "1b", PDFAPart: "1", Conformance: "B"},
	{ID: ConformanceProfilePDFA2B, Label: "PDF/A-2b", Flavour: "2b", PDFAPart: "2", Conformance: "B"},
	{ID: ConformanceProfilePDFA3B, Label: "PDF/A-3b", Flavour: "3b", PDFAPart: "3", Conformance: "B"},
	{ID: ConformanceProfilePDFA4, Label: "PDF/A-4", Flavour: "4", PDFAPart: "4"},
	{ID: ConformanceProfilePDFUA1, Label: "PDF/UA-1", Flavour: "ua1", PDFUA: true},
}

// ResolveConformanceProfile returns the known profile or false.
func ResolveConformanceProfile(id string) (ConformanceProfile, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(id))
	for _, profile := range conformanceProfiles {
		if profile.ID == trimmed {
			return profile, true
		}
	}

	return ConformanceProfile{}, false
}

// ConformanceProfiles returns the supported profile IDs, in report order.
func ConformanceProfiles() []string {
	ids := make([]string, 0, len(conformanceProfiles))
	for _, profile := range conformanceProfiles {
		ids = append(ids, profile.ID)
	}

	return ids
}

// ValidateConformanceOptions validates the profile and mode without touching
// the filesystem.
func ValidateConformanceOptions(profileID, mode string) *PageOpError {
	if _, ok := ResolveConformanceProfile(profileID); !ok {
		return &PageOpError{
			Code:    ErrorCodeConformanceProfileInvalid,
			Message: fmt.Sprintf("unknown conformance profile %q; use one of %s", strings.TrimSpace(profileID), strings.Join(ConformanceProfiles(), ", ")),
			Details: map[string]any{"profiles": ConformanceProfiles()},
		}
	}

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ConformanceModeReadiness, ConformanceModeAuthoritative:
		return nil
	default:
		return &PageOpError{
			Code:    ErrorCodeConformanceModeInvalid,
			Message: "mode must be readiness or authoritative",
		}
	}
}

// VeraPDFPath resolves a veraPDF CLI on PATH. It never downloads anything.
func VeraPDFPath() (string, bool) {
	for _, name := range []string{"verapdf", "verapdf.bat"} {
		path, err := exec.LookPath(name)
		if err == nil && strings.TrimSpace(path) != "" {
			return path, true
		}
	}

	return "", false
}

// AnalyzeConformance builds the readiness report and, in authoritative mode,
// runs veraPDF and maps its failed rules.
func AnalyzeConformance(ctx context.Context, inputPath, profileID, mode string) (ConformanceReport, *PageOpError) {
	profile, ok := ResolveConformanceProfile(profileID)
	if !ok {
		return ConformanceReport{}, &PageOpError{
			Code:    ErrorCodeConformanceProfileInvalid,
			Message: fmt.Sprintf("unknown conformance profile %q", strings.TrimSpace(profileID)),
		}
	}
	if optionErr := ValidateConformanceOptions(profileID, mode); optionErr != nil {
		return ConformanceReport{}, optionErr
	}

	report, analyzeErr := buildReadinessReport(ctx, inputPath, profile)
	if analyzeErr != nil {
		return ConformanceReport{}, analyzeErr
	}

	if strings.ToLower(strings.TrimSpace(mode)) != ConformanceModeAuthoritative {
		return report, nil
	}

	enginePath, found := VeraPDFPath()
	if !found {
		return ConformanceReport{}, &PageOpError{
			Code:    ErrorCodeConformanceEngineRequired,
			Message: "authoritative PDF/A and PDF/UA validation needs the veraPDF CLI; " + ConformanceEngineInstallGuidance,
			Details: map[string]any{"engine": "verapdf", "guidance": ConformanceEngineInstallGuidance},
		}
	}

	failedRules, validationCheck, engineErr := runVeraPDF(ctx, enginePath, inputPath, profile)
	if engineErr != nil {
		return ConformanceReport{}, engineErr
	}

	report.Authoritative = true
	report.FailedRules = failedRules
	report.Checks = append(report.Checks, validationCheck)

	return finalizeConformanceReport(report), nil
}

// buildReadinessReport inspects the input without external binaries.
func buildReadinessReport(ctx context.Context, inputPath string, profile ConformanceProfile) (ConformanceReport, *PageOpError) {
	report := ConformanceReport{
		Profile:     profile.ID,
		Mode:        ConformanceModeReadiness,
		FileName:    filepath.Base(inputPath),
		Checks:      []ConformanceCheck{},
		FailedRules: []ConformanceFailedRule{},
	}

	file, err := os.Open(strings.TrimSpace(inputPath))
	if err != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   err,
		}
	}
	defer func() { _ = file.Close() }()

	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	pdfCtx, readErr := api.ReadContext(pdfCPUContext(ctx), file, conf)
	if readErr != nil {
		if pageOpErrorIsProtected(readErr) {
			return report, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it before checking conformance", filepath.Base(strings.TrimSpace(inputPath))),
				Cause:   readErr,
			}
		}
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the PDF structure of %s could not be read", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   readErr,
		}
	}

	catalog, catErr := pdfCtx.Catalog()
	if catErr != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the document catalog of %s could not be read", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   catErr,
		}
	}

	xmp, xmpProblem := readCatalogXMP(pdfCtx, catalog)
	report.Checks = append(report.Checks, identificationCheck(profile, xmp, xmpProblem))
	report.Checks = append(report.Checks, outputIntentCheck(pdfCtx, catalog, profile))
	report.Checks = append(report.Checks, fontEmbeddingCheck(ctx, inputPath))
	report.Checks = append(report.Checks, ConformanceCheck{
		ID:     "encryption",
		Label:  "Not encrypted",
		Status: ConformanceStatusPass,
		Reason: "the PDF opened without a password, so it is not encrypted",
	})
	report.Checks = append(report.Checks, taggedStructureCheck(pdfCtx, catalog, profile))
	report.Checks = append(report.Checks, languageCheck(pdfCtx, catalog, profile))
	report.Checks = append(report.Checks, figureAltTextCheck(pdfCtx, catalog, profile))

	return finalizeConformanceReport(report), nil
}

func finalizeConformanceReport(report ConformanceReport) ConformanceReport {
	if report.Checks == nil {
		report.Checks = []ConformanceCheck{}
	}
	if report.FailedRules == nil {
		report.FailedRules = []ConformanceFailedRule{}
	}
	if report.Authoritative && report.Mode == ConformanceModeReadiness {
		report.Mode = ConformanceModeAuthoritative
	}

	summary := ConformanceSummary{}
	for _, check := range report.Checks {
		switch check.Status {
		case ConformanceStatusPass:
			summary.Pass++
		case ConformanceStatusFail:
			summary.Fail++
		case ConformanceStatusWarn:
			summary.Warn++
		default:
			summary.Unknown++
		}
	}
	report.Summary = summary

	return report
}

// readCatalogXMP decodes the catalog Metadata stream. The second result is a
// human reason when no XMP text can be inspected.
func readCatalogXMP(pdfCtx *model.Context, catalog types.Dict) (string, string) {
	raw, found := catalog["Metadata"]
	if !found || raw == nil {
		return "", "the document has no XMP metadata stream"
	}
	stream, _, err := pdfCtx.DereferenceStreamDict(raw)
	if err != nil || stream == nil {
		return "", "the catalog Metadata stream could not be resolved"
	}
	if err := pdfCtx.DecodeStream(stream); err != nil {
		return "", "the catalog Metadata stream could not be decoded"
	}
	if strings.TrimSpace(string(stream.Content)) == "" {
		return "", "the catalog Metadata stream is empty"
	}

	return string(stream.Content), ""
}

var (
	conformanceAttrPart        = regexp.MustCompile(`(?i)pdfaid:part\s*=\s*["']\s*([0-9]+)\s*["']`)
	conformanceAttrConformance = regexp.MustCompile(`(?i)pdfaid:conformance\s*=\s*["']\s*([A-Za-z])\s*["']`)
	conformanceElementPart     = regexp.MustCompile(`(?is)<pdfaid:part>\s*([0-9]+)\s*</pdfaid:part>`)
	conformanceElementConf     = regexp.MustCompile(`(?is)<pdfaid:conformance>\s*([A-Za-z])\s*</pdfaid:conformance>`)
	conformanceUAAttrPart      = regexp.MustCompile(`(?i)pdfuaid:part\s*=\s*["']\s*([0-9]+)\s*["']`)
	conformanceUAElementPart   = regexp.MustCompile(`(?is)<pdfuaid:part>\s*([0-9]+)\s*</pdfuaid:part>`)
)

func identificationCheck(profile ConformanceProfile, xmp, problem string) ConformanceCheck {
	check := ConformanceCheck{ID: "xmp-identification", Label: "XMP conformance identifier"}
	if strings.TrimSpace(xmp) == "" {
		check.Status = ConformanceStatusFail
		if strings.TrimSpace(problem) != "" {
			check.Reason = problem + ", so the file declares no conformance"
		} else {
			check.Reason = "the document has no XMP metadata, so it declares no conformance"
		}
		return check
	}

	if profile.PDFUA {
		part := firstMatch(conformanceUAElementPart, xmp)
		if part == "" {
			part = firstMatch(conformanceUAAttrPart, xmp)
		}
		switch {
		case part == "":
			check.Status = ConformanceStatusFail
			check.Reason = "the XMP metadata has no pdfuaid:part, so it does not claim PDF/UA-1"
		case part != "1":
			check.Status = ConformanceStatusFail
			check.Reason = fmt.Sprintf("the XMP metadata declares pdfuaid:part=%s instead of 1", part)
		default:
			check.Status = ConformanceStatusPass
			check.Reason = "the XMP metadata declares pdfuaid:part=1"
		}
		return check
	}

	part := firstMatch(conformanceElementPart, xmp)
	if part == "" {
		part = firstMatch(conformanceAttrPart, xmp)
	}
	conformance := firstMatch(conformanceElementConf, xmp)
	if conformance == "" {
		conformance = firstMatch(conformanceAttrConformance, xmp)
	}

	switch {
	case part == "":
		check.Status = ConformanceStatusFail
		check.Reason = fmt.Sprintf("the XMP metadata has no pdfaid:part, so it does not claim %s", profile.Label)
	case part != profile.PDFAPart:
		check.Status = ConformanceStatusFail
		check.Reason = fmt.Sprintf("the XMP metadata declares PDF/A part %s instead of %s", part, profile.PDFAPart)
	case profile.Conformance != "" && !strings.EqualFold(conformance, profile.Conformance):
		check.Status = ConformanceStatusFail
		check.Reason = fmt.Sprintf("the XMP metadata declares conformance %q instead of %q", strings.ToUpper(conformance), profile.Conformance)
	case profile.ID == ConformanceProfilePDFA4 && strings.EqualFold(conformance, "E"):
		check.Status = ConformanceStatusWarn
		check.Reason = "the XMP metadata declares PDF/A-4e; the selected profile is base PDF/A-4"
	case profile.ID == ConformanceProfilePDFA4 && strings.EqualFold(conformance, "F"):
		check.Status = ConformanceStatusWarn
		check.Reason = "the XMP metadata declares PDF/A-4f; the selected profile is base PDF/A-4"
	default:
		check.Status = ConformanceStatusPass
		if profile.Conformance == "" {
			check.Reason = "the XMP metadata declares pdfaid:part=4"
		} else {
			check.Reason = fmt.Sprintf("the XMP metadata declares PDF/A-%s%s", profile.PDFAPart, profile.Conformance)
		}
	}

	return check
}

func firstMatch(pattern *regexp.Regexp, text string) string {
	match := pattern.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}

	return strings.TrimSpace(match[1])
}

func outputIntentCheck(pdfCtx *model.Context, catalog types.Dict, profile ConformanceProfile) ConformanceCheck {
	check := ConformanceCheck{ID: "output-intent", Label: "Output intent with ICC profile"}
	intents, reason := conformanceOutputIntents(pdfCtx, catalog)
	if len(intents) == 0 {
		if profile.PDFUA {
			check.Status = ConformanceStatusWarn
			check.Reason = "PDF/UA-1 does not require an output intent; " + reason
			return check
		}
		check.Status = ConformanceStatusFail
		check.Reason = reason
		return check
	}

	for index, intent := range intents {
		profileStream, found := intent["DestOutputProfile"]
		if !found || profileStream == nil {
			continue
		}
		stream, _, err := pdfCtx.DereferenceStreamDict(profileStream)
		if err != nil || stream == nil {
			continue
		}
		if len(stream.Raw) == 0 && len(stream.Content) == 0 {
			continue
		}
		if len(intents) > 1 {
			check.Reason = fmt.Sprintf("output intent %d of %d carries an embedded ICC profile", index+1, len(intents))
		} else {
			check.Reason = "the catalog output intent carries an embedded ICC profile"
		}
		check.Status = ConformanceStatusPass
		return check
	}

	if profile.PDFUA {
		check.Status = ConformanceStatusWarn
		check.Reason = "PDF/UA-1 does not require an output intent, and the present intent has no readable ICC profile"
		return check
	}
	check.Status = ConformanceStatusFail
	check.Reason = "the catalog output intent has no readable embedded ICC profile"

	return check
}

// conformanceOutputIntents dereferences the catalog OutputIntents array to a
// list of dictionaries; a missing or malformed entry becomes a reason.
func conformanceOutputIntents(pdfCtx *model.Context, catalog types.Dict) ([]types.Dict, string) {
	raw, found := catalog["OutputIntents"]
	if !found || raw == nil {
		return nil, "the catalog has no OutputIntents array"
	}
	resolved, err := pdfCtx.Dereference(raw)
	if err != nil {
		return nil, "the catalog OutputIntents entry could not be resolved"
	}
	array, ok := resolved.(types.Array)
	if !ok {
		return nil, "the catalog OutputIntents entry is not an array"
	}

	intents := make([]types.Dict, 0, len(array))
	for _, entry := range array {
		item, err := pdfCtx.Dereference(entry)
		if err != nil || item == nil {
			continue
		}
		if dict, ok := item.(types.Dict); ok {
			intents = append(intents, dict)
		}
	}
	if len(intents) == 0 {
		return nil, "the catalog OutputIntents array has no readable output intent"
	}

	return intents, ""
}

func fontEmbeddingCheck(ctx context.Context, inputPath string) ConformanceCheck {
	check := ConformanceCheck{ID: "fonts-embedded", Label: "Fonts embedded"}
	file, err := os.Open(inputPath)
	if err != nil {
		check.Status = ConformanceStatusUnknown
		check.Reason = "pdfcpu could not open the PDF to enumerate its fonts"
		return check
	}
	defer func() { _ = file.Close() }()

	info, infoErr := api.PDFInfo(pdfCPUContext(ctx), file, filepath.Base(inputPath), nil, true, nil)
	if infoErr != nil {
		check.Status = ConformanceStatusUnknown
		check.Reason = "pdfcpu could not enumerate the document fonts, so embedding cannot be proven"
		return check
	}
	if len(info.Fonts) == 0 {
		check.Status = ConformanceStatusPass
		check.Reason = "the document uses no fonts"
		return check
	}

	missing := make([]string, 0)
	for _, font := range info.Fonts {
		if font.Embedded {
			continue
		}
		name := strings.TrimSpace(font.Name)
		if name == "" {
			name = "unnamed font"
		}
		missing = append(missing, name)
	}
	if len(missing) == 0 {
		check.Status = ConformanceStatusPass
		check.Reason = fmt.Sprintf("all %d font(s) are embedded", len(info.Fonts))
		return check
	}

	sort.Strings(missing)
	check.Status = ConformanceStatusFail
	check.Reason = fmt.Sprintf("%d of %d font(s) are not embedded: %s", len(missing), len(info.Fonts), strings.Join(missing, ", "))
	return check
}

func taggedStructureCheck(pdfCtx *model.Context, catalog types.Dict, profile ConformanceProfile) ConformanceCheck {
	check := ConformanceCheck{ID: "tagged-structure", Label: "StructTreeRoot and MarkInfo/Marked"}
	missing := make([]string, 0)

	if _, err := pdfCtx.DereferenceDictEntry(catalog, "StructTreeRoot"); err != nil {
		missing = append(missing, "StructTreeRoot")
	}
	markInfoRaw, err := pdfCtx.DereferenceDictEntry(catalog, "MarkInfo")
	if err != nil {
		missing = append(missing, "MarkInfo")
	} else if markInfo, dictErr := pdfCtx.DereferenceDict(markInfoRaw); dictErr != nil {
		missing = append(missing, "MarkInfo")
	} else if !dictBoolEntry(markInfo, "Marked") {
		missing = append(missing, "MarkInfo/Marked=true")
	}

	if len(missing) == 0 {
		check.Status = ConformanceStatusPass
		check.Reason = "the catalog has a structure tree and MarkInfo/Marked is true"
		return check
	}

	check.Reason = "missing " + strings.Join(missing, ", ")
	if profile.PDFUA {
		check.Status = ConformanceStatusFail
	} else {
		check.Status = ConformanceStatusWarn
		check.Reason += "; tagging is not required by this PDF/A profile but is needed for accessibility"
	}
	return check
}

func languageCheck(pdfCtx *model.Context, catalog types.Dict, profile ConformanceProfile) ConformanceCheck {
	check := ConformanceCheck{ID: "language", Label: "Document language (/Lang)"}
	raw, found := catalog["Lang"]
	if !found || raw == nil {
		check.Reason = "the catalog has no /Lang entry"
	} else {
		resolved, err := pdfCtx.Dereference(raw)
		if err == nil && strings.TrimSpace(literalString(resolved)) != "" {
			check.Status = ConformanceStatusPass
			check.Reason = fmt.Sprintf("the catalog declares /Lang=%s", strings.TrimSpace(literalString(resolved)))
			return check
		}
		check.Reason = "the catalog /Lang entry is empty or unreadable"
	}

	if profile.PDFUA {
		check.Status = ConformanceStatusFail
	} else {
		check.Status = ConformanceStatusWarn
		check.Reason += "; not required at this PDF/A level, but a declared language is needed for accessibility"
	}
	return check
}

func literalString(obj types.Object) string {
	switch value := obj.(type) {
	case types.StringLiteral:
		return string(value)
	case types.HexLiteral:
		return string(value)
	default:
		return ""
	}
}

func dictBoolEntry(dict types.Dict, key string) bool {
	raw, found := dict[key]
	if !found || raw == nil {
		return false
	}
	switch value := raw.(type) {
	case types.Boolean:
		return bool(value)
	default:
		return false
	}
}

type conformanceNode struct {
	dict     types.Dict
	objNr    int
	genNr    int
	isFigure bool
}

func figureAltTextCheck(pdfCtx *model.Context, catalog types.Dict, profile ConformanceProfile) ConformanceCheck {
	check := ConformanceCheck{ID: "figure-alt-text", Label: "Tagged figures with /Alt"}

	raw, found := catalog["StructTreeRoot"]
	if !found || raw == nil {
		check.Status = ConformanceStatusUnknown
		check.Reason = "the document is not tagged, so tagged figures and their /Alt text could not be checked"
		return check
	}
	root, err := pdfCtx.DereferenceDict(raw)
	if err != nil || root == nil {
		check.Status = ConformanceStatusUnknown
		check.Reason = "the structure tree root could not be read, so figure alt text could not be checked"
		return check
	}

	figures, missing, ok := walkStructureFigures(pdfCtx, root)
	if !ok {
		check.Status = ConformanceStatusUnknown
		check.Reason = "the structure tree could not be walked completely, so figure alt text cannot be proven"
		return check
	}

	limit := "Best effort: only structure elements with /S /Figure are counted; figures drawn inside form XObjects or untagged content are not visible to this check."
	if missing == 0 {
		check.Status = ConformanceStatusPass
		check.Reason = fmt.Sprintf("%d tagged figure(s) checked, all have /Alt. %s", figures, limit)
		return check
	}

	if profile.PDFUA {
		check.Status = ConformanceStatusFail
	} else {
		check.Status = ConformanceStatusWarn
	}
	check.Reason = fmt.Sprintf("%d of %d tagged figure(s) have no /Alt text. %s", missing, figures, limit)
	return check
}

// walkStructureFigures traverses K recursively, dereferencing indirect entries.
// It returns the tagged figure count, how many lack /Alt, and whether the whole
// tree was readable.
func walkStructureFigures(pdfCtx *model.Context, root types.Dict) (int, int, bool) {
	figures := 0
	missing := 0
	visited := make(map[string]struct{})
	queue := []types.Object{root}
	ok := true
	nodes := 0

	for len(queue) > 0 {
		nodes++
		if nodes > conformanceMaxStructureNodes {
			return figures, missing, false
		}

		current := queue[0]
		queue = queue[1:]
		if current == nil {
			continue
		}
		if ref, isRef := current.(types.IndirectRef); isRef {
			key := fmt.Sprintf("%d-%d", ref.ObjectNumber.Value(), ref.GenerationNumber.Value())
			if _, seen := visited[key]; seen {
				continue
			}
			visited[key] = struct{}{}
		}
		resolved, err := pdfCtx.Dereference(current)
		if err != nil {
			ok = false
			continue
		}
		if resolved == nil {
			continue
		}

		switch value := resolved.(type) {
		case types.Array:
			for _, child := range value {
				queue = append(queue, child)
			}
			continue
		case types.Dict:
			kind := nameEntry(value, "S")
			if strings.EqualFold(kind, "Figure") {
				figures++
				if strings.TrimSpace(dictTextEntry(pdfCtx, value, "Alt")) == "" {
					missing++
				}
			}
			if kids, found := value["K"]; found && kids != nil {
				queue = append(queue, kids)
			}
		}
	}

	return figures, missing, ok
}

func nameEntry(dict types.Dict, key string) string {
	raw, found := dict[key]
	if !found || raw == nil {
		return ""
	}
	switch value := raw.(type) {
	case types.Name:
		return string(value)
	default:
		return ""
	}
}

func dictTextEntry(pdfCtx *model.Context, dict types.Dict, key string) string {
	raw, found := dict[key]
	if !found || raw == nil {
		return ""
	}
	resolved, err := pdfCtx.Dereference(raw)
	if err != nil {
		return ""
	}

	return literalString(resolved)
}

// WriteConformanceReport publishes the JSON report atomically.
func WriteConformanceReport(outputPath string, report ConformanceReport) *PageOpError {
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeConformanceReportWriteFailed,
			Message: "the conformance report could not be encoded",
			Cause:   err,
		}
	}
	payload = append(payload, '\n')

	if err := fsx.WriteAtomic(outputPath, payload, 0o644); err != nil {
		return &PageOpError{
			Code:    ErrorCodeConformanceReportWriteFailed,
			Message: fmt.Sprintf("the conformance report could not be written: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}

	return nil
}

// VerifyConformanceReport reads the written report back and proves it describes
// the requested run.
func VerifyConformanceReport(outputPath, profile, mode string) *PageOpError {
	payload, err := os.ReadFile(outputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeConformanceVerifyFailed,
			Message: fmt.Sprintf("the conformance report could not be read back: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	var decoded ConformanceReport
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return &PageOpError{
			Code:    ErrorCodeConformanceVerifyFailed,
			Message: "the written conformance report is not valid JSON",
			Cause:   err,
		}
	}
	if decoded.Profile != profile || decoded.Mode != mode {
		return &PageOpError{
			Code:    ErrorCodeConformanceVerifyFailed,
			Message: "the written conformance report does not match the requested profile and mode",
		}
	}
	if len(decoded.Checks) == 0 || !utf8.Valid(payload) {
		return &PageOpError{
			Code:    ErrorCodeConformanceVerifyFailed,
			Message: "the written conformance report has no checks",
		}
	}

	return nil
}

// veraPDF report shapes. veraPDF serialises the machine-readable model with
// Jackson, so the JSON keys are bean properties: `compliant`, `jobEndStatus`,
// `ruleSummaries`, `checks`. The aliases keep older and newer releases
// readable without guessing.

type veraPDFEnvelope struct {
	Report veraPDFBody `json:"report"`
	veraPDFBody
}

type veraPDFBody struct {
	Jobs []veraPDFJob `json:"jobs"`
}

type veraPDFJob struct {
	ItemDetails      veraPDFItem         `json:"itemDetails"`
	Item             veraPDFItem         `json:"item"`
	ValidationResult []veraPDFValidation `json:"validationResult"`
}

type veraPDFItem struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type veraPDFValidation struct {
	Compliant    *bool          `json:"compliant"`
	IsCompliant  *bool          `json:"isCompliant"`
	ProfileName  string         `json:"profileName"`
	Statement    string         `json:"statement"`
	JobEndStatus string         `json:"jobEndStatus"`
	Details      veraPDFDetails `json:"details"`
}

func (v veraPDFValidation) compliant() bool {
	if v.Compliant != nil {
		return *v.Compliant
	}
	if v.IsCompliant != nil {
		return *v.IsCompliant
	}

	return false
}

type veraPDFDetails struct {
	PassedRules   int           `json:"passedRules"`
	FailedRules   int           `json:"failedRules"`
	PassedChecks  int           `json:"passedChecks"`
	FailedChecks  int           `json:"failedChecks"`
	RuleSummaries []veraPDFRule `json:"ruleSummaries"`
	Rules         []veraPDFRule `json:"rules"`
}

func (d veraPDFDetails) rules() []veraPDFRule {
	if len(d.RuleSummaries) > 0 {
		return d.RuleSummaries
	}

	return d.Rules
}

type veraPDFRule struct {
	Specification string         `json:"specification"`
	Clause        string         `json:"clause"`
	TestNumber    int            `json:"testNumber"`
	Status        string         `json:"status"`
	FailedChecks  int            `json:"failedChecks"`
	Description   string         `json:"description"`
	Checks        []veraPDFCheck `json:"checks"`
	Check         []veraPDFCheck `json:"check"`
}

func (r veraPDFRule) checks() []veraPDFCheck {
	if len(r.Checks) > 0 {
		return r.Checks
	}

	return r.Check
}

type veraPDFCheck struct {
	Status       string `json:"status"`
	Location     string `json:"location"`
	Context      string `json:"context"`
	ErrorMessage string `json:"errorMessage"`
}

// runVeraPDF executes the documented command and maps the JSON report. Exit
// code 1 means "not compliant" and is expected; a start failure, a timeout or
// an unreadable report is an engine failure, never a conformance failure.
func runVeraPDF(ctx context.Context, enginePath, inputPath string, profile ConformanceProfile) ([]ConformanceFailedRule, ConformanceCheck, *PageOpError) {
	check := ConformanceCheck{ID: "authoritative-validation", Label: "Authoritative validation (veraPDF)"}

	var stdout strings.Builder
	_, runErr := execx.Run(ctx, execx.Command{
		Path:    enginePath,
		Args:    []string{"-f", profile.Flavour, "--format", "json", strings.TrimSpace(inputPath)},
		Timeout: conformanceEngineTimeout,
		Stdout: func(line string) {
			stdout.WriteString(line)
			stdout.WriteByte('\n')
		},
	})
	if ctx.Err() != nil {
		return nil, check, &PageOpError{Code: "CANCELED", Message: ctx.Err().Error()}
	}
	if runErr != nil {
		var execErr *execx.Error
		exitCode := -1
		if errors.As(runErr, &execErr) {
			exitCode = execErr.ExitCode
		}
		if errors.Is(runErr, context.DeadlineExceeded) {
			return nil, check, &PageOpError{
				Code:    ErrorCodeConformanceEngineFailed,
				Message: "veraPDF timed out before finishing; authoritative validation did not run to completion",
				Cause:   runErr,
			}
		}
		if exitCode != 0 && exitCode != 1 {
			return nil, check, &PageOpError{
				Code:    ErrorCodeConformanceEngineFailed,
				Message: "veraPDF failed to run; check that Java 8-21 and the veraPDF CLI are installed correctly",
				Cause:   runErr,
				Details: map[string]any{"exitCode": exitCode},
			}
		}
	}

	failedRules, compliant, parseErr := parseVeraPDFReport([]byte(stdout.String()))
	if parseErr != nil {
		return nil, check, &PageOpError{
			Code:    ErrorCodeConformanceEngineFailed,
			Message: "veraPDF did not return a readable JSON validation report",
			Cause:   parseErr,
		}
	}

	if compliant {
		check.Status = ConformanceStatusPass
		check.Reason = fmt.Sprintf("veraPDF validated the file against %s and found no failed rules", profile.Label)
	} else {
		check.Status = ConformanceStatusFail
		check.Reason = fmt.Sprintf("veraPDF validated the file against %s and reported %d failed rule(s)", profile.Label, len(failedRules))
	}

	return failedRules, check, nil
}

func parseVeraPDFReport(payload []byte) ([]ConformanceFailedRule, bool, error) {
	var envelope veraPDFEnvelope
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, false, err
	}
	body := envelope.Report
	if len(body.Jobs) == 0 {
		body = envelope.veraPDFBody
	}
	if len(body.Jobs) == 0 {
		return nil, false, errors.New("verapdf: report has no jobs")
	}
	if len(body.Jobs[0].ValidationResult) == 0 {
		return nil, false, errors.New("verapdf: report has no validation result")
	}

	validation := body.Jobs[0].ValidationResult[0]
	rules := validation.Details.rules()
	failed := make([]ConformanceFailedRule, 0, len(rules))
	for _, rule := range rules {
		if strings.EqualFold(strings.TrimSpace(rule.Status), "passed") {
			continue
		}
		entry := ConformanceFailedRule{
			RuleID:        ruleID(rule),
			Description:   strings.TrimSpace(rule.Description),
			Specification: strings.TrimSpace(rule.Specification),
			Clause:        strings.TrimSpace(rule.Clause),
			TestNumber:    rule.TestNumber,
			FailedChecks:  rule.FailedChecks,
		}
		checks := rule.checks()
		if len(checks) > 0 {
			entry.Location = strings.TrimSpace(checks[0].Location)
			entry.Context = strings.TrimSpace(checks[0].Context)
			entry.ErrorMessage = strings.TrimSpace(checks[0].ErrorMessage)
		}
		if entry.FailedChecks == 0 {
			entry.FailedChecks = 1
		}
		failed = append(failed, entry)
		if len(failed) >= conformanceMaxFailedRules {
			break
		}
	}
	sort.Slice(failed, func(i, j int) bool {
		return failed[i].RuleID < failed[j].RuleID
	})

	return failed, validation.compliant(), nil
}

func ruleID(rule veraPDFRule) string {
	clause := strings.TrimSpace(rule.Clause)
	if clause == "" {
		return strconv.Itoa(rule.TestNumber)
	}
	if rule.TestNumber <= 0 {
		return clause
	}

	return fmt.Sprintf("%s-%d", clause, rule.TestNumber)
}
