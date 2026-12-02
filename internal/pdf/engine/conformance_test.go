package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func conformanceGhostscript(t *testing.T) string {
	t.Helper()

	path, err := exec.LookPath("gs")
	if err != nil {
		t.Skip("Ghostscript (gs) is not installed")
	}

	return path
}

// writeConformancePDFAFixture converts input into a PDF/A file with Ghostscript.
// Ghostscript only writes an OutputIntent when it runs through PDFA_def.ps with
// an ICC profile it can read, so the helper stages both files in a temp dir.
func writeConformancePDFAFixture(t *testing.T, gsPath, inputPath, outputPath string, part int) {
	t.Helper()

	defPath, iccPath := findGhostscriptPDFAFiles(t, gsPath)
	stage := t.TempDir()
	stagedDef := filepath.Join(stage, "PDFA_def.ps")
	stagedICC := filepath.Join(stage, "srgb.icc")
	copyConformanceFile(t, defPath, stagedDef)
	copyConformanceFile(t, iccPath, stagedICC)

	args := []string{
		"-dNOSAFER", // the test fixture needs PDFA_def.ps to read the staged ICC
		"-dBATCH", "-dNOPAUSE",
		"-sDEVICE=pdfwrite",
		fmt.Sprintf("-dPDFA=%d", part),
		"-dPDFACompatibilityPolicy=1",
		"-sColorConversionStrategy=RGB",
		"-sProcessColorModel=DeviceRGB",
		"-sOutputFile=" + outputPath,
		stagedDef,
		inputPath,
	}
	command := exec.Command(gsPath, args...)
	command.Dir = stage
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("ghostscript PDF/A fixture: %v\n%s", err, output)
	}
}

// findGhostscriptPDFAFiles locates the stock PDFA_def.ps and an sRGB ICC
// profile in the Ghostscript installation. Skip the test when the build does
// not ship them.
func findGhostscriptPDFAFiles(t *testing.T, gsPath string) (string, string) {
	t.Helper()

	help, err := exec.Command(gsPath, "-h").CombinedOutput()
	if err != nil {
		t.Skipf("ghostscript -h failed: %v", err)
	}

	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(help), "\n") {
		for _, field := range strings.Split(line, ":") {
			dir := strings.TrimSpace(field)
			if dir == "" {
				continue
			}
			if _, duplicate := seen[dir]; duplicate {
				continue
			}
			seen[dir] = struct{}{}

			def := filepath.Join(dir, "PDFA_def.ps")
			if _, statErr := os.Stat(def); statErr != nil {
				continue
			}
			for _, icc := range []string{
				filepath.Join(filepath.Dir(dir), "iccprofiles", "srgb.icc"),
				filepath.Join(dir, "srgb.icc"),
				filepath.Join(dir, "..", "iccprofiles", "srgb.icc"),
			} {
				if _, statErr := os.Stat(icc); statErr == nil {
					return def, icc
				}
			}
			if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", "srgb.icc")); len(matches) > 0 {
				return def, matches[0]
			}
		}
	}

	t.Skip("Ghostscript has no PDFA_def.ps and srgb.icc to build a PDF/A fixture")

	return "", ""
}

func copyConformanceFile(t *testing.T, source, destination string) {
	t.Helper()

	payload, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read %s: %v", source, err)
	}
	if err := os.WriteFile(destination, payload, 0o644); err != nil {
		t.Fatalf("write %s: %v", destination, err)
	}
}

// writeConformanceFontPDF writes a valid PDF that uses the non-embedded
// Base-14 Helvetica font.
func writeConformanceFontPDF(t *testing.T, path string) {
	t.Helper()

	content := "BT /F1 24 Tf 100 700 Td (Conformance fixture) Tj ET"
	var builder strings.Builder
	builder.WriteString("%PDF-1.4\n")
	offsets := make([]int, 6)
	addObject := func(index int, body string) {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index, body)
	}
	addObject(1, "<< /Type /Catalog /Pages 2 0 R >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	addObject(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	addObject(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	xrefOffset := builder.Len()
	builder.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for index := 1; index < 6; index++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[index])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)

	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write font PDF: %v", err)
	}
}

// writeConformanceTaggedPDF writes a minimal tagged PDF with one Figure. When
// alt is empty the figure has no /Alt entry.
func writeConformanceTaggedPDF(t *testing.T, path, alt string) {
	t.Helper()

	figure := "<< /Type /StructElem /S /Figure /P 6 0 R"
	if alt != "" {
		figure += " /Alt (" + alt + ")"
	}
	figure += " >>"

	var builder strings.Builder
	builder.WriteString("%PDF-1.7\n")
	offsets := make([]int, 8)
	addObject := func(index int, body string) {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index, body)
	}
	addObject(1, "<< /Type /Catalog /Pages 2 0 R /StructTreeRoot 6 0 R /MarkInfo << /Marked true >> /Lang (en-US) >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Contents 4 0 R /StructParents 0 >>")
	addObject(4, "<< /Length 0 >>\nstream\n\nendstream")
	addObject(6, "<< /Type /StructTreeRoot /K [7 0 R] >>")
	addObject(7, figure)

	xrefOffset := builder.Len()
	builder.WriteString("xref\n0 8\n0000000000 65535 f \n")
	for index := 1; index < 8; index++ {
		if offsets[index] == 0 {
			builder.WriteString("0000000000 65535 f \n")
			continue
		}
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[index])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size 8 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)

	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		t.Fatalf("write tagged PDF: %v", err)
	}
}

func conformanceCheck(t *testing.T, report ConformanceReport, id string) ConformanceCheck {
	t.Helper()

	for _, check := range report.Checks {
		if check.ID == id {
			return check
		}
	}
	t.Fatalf("report has no check %q: %+v", id, report.Checks)

	return ConformanceCheck{}
}

func sha256File(t *testing.T, path string) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:])
}

func TestConformanceRejectsUnknownProfileAndMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, input)

	if _, err := AnalyzeConformance(context.Background(), input, "pdfa-9", ConformanceModeReadiness); err == nil || err.Code != ErrorCodeConformanceProfileInvalid {
		t.Fatalf("profile error = %+v, want %s", err, ErrorCodeConformanceProfileInvalid)
	}
	if _, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, "certify"); err == nil || err.Code != ErrorCodeConformanceModeInvalid {
		t.Fatalf("mode error = %+v, want %s", err, ErrorCodeConformanceModeInvalid)
	}
}

func TestConformancePlainPDFFailsReadiness(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	writeTestPDF(t, input)

	report, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if report.Authoritative {
		t.Fatal("readiness mode must not mark the report authoritative")
	}
	if report.Mode != ConformanceModeReadiness || report.Profile != ConformanceProfilePDFA2B {
		t.Fatalf("unexpected report identity: %+v", report)
	}
	if report.FileName != "plain.pdf" {
		t.Fatalf("fileName = %q", report.FileName)
	}
	if check := conformanceCheck(t, report, "xmp-identification"); check.Status != ConformanceStatusFail {
		t.Fatalf("xmp check = %+v, want fail", check)
	}
	if check := conformanceCheck(t, report, "output-intent"); check.Status != ConformanceStatusFail {
		t.Fatalf("output intent check = %+v, want fail", check)
	}
	if report.Summary.Fail < 2 {
		t.Fatalf("summary = %+v, want at least two failures", report.Summary)
	}
	if report.FailedRules == nil || len(report.FailedRules) != 0 {
		t.Fatalf("readiness failedRules = %+v, want an empty slice", report.FailedRules)
	}
}

func TestConformancePDFA2BFixturePassesReadiness(t *testing.T) {
	gsPath := conformanceGhostscript(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	pdfa := filepath.Join(dir, "archive.pdf")
	writeTestPDF(t, plain)
	writeConformancePDFAFixture(t, gsPath, plain, pdfa, 2)

	report, err := AnalyzeConformance(context.Background(), pdfa, ConformanceProfilePDFA2B, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if check := conformanceCheck(t, report, "xmp-identification"); check.Status != ConformanceStatusPass {
		t.Fatalf("xmp check = %+v, want pass", check)
	}
	if check := conformanceCheck(t, report, "output-intent"); check.Status != ConformanceStatusPass {
		t.Fatalf("output intent check = %+v, want pass", check)
	}
	if check := conformanceCheck(t, report, "fonts-embedded"); check.Status != ConformanceStatusPass {
		t.Fatalf("font check = %+v, want pass", check)
	}
	if report.Summary.Fail != 0 {
		t.Fatalf("summary = %+v, want no failures", report.Summary)
	}
}

func TestConformanceDetectsPDFAIDMismatch(t *testing.T) {
	gsPath := conformanceGhostscript(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	pdfa1 := filepath.Join(dir, "archive1.pdf")
	writeTestPDF(t, plain)
	writeConformancePDFAFixture(t, gsPath, plain, pdfa1, 1)

	report, err := AnalyzeConformance(context.Background(), pdfa1, ConformanceProfilePDFA2B, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := conformanceCheck(t, report, "xmp-identification")
	if check.Status != ConformanceStatusFail || !strings.Contains(check.Reason, "instead of 2") {
		t.Fatalf("xmp check = %+v, want a part mismatch", check)
	}
}

func TestConformanceDetectsNonEmbeddedFonts(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "helvetica.pdf")
	writeConformanceFontPDF(t, input)

	report, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := conformanceCheck(t, report, "fonts-embedded")
	if check.Status != ConformanceStatusFail {
		t.Fatalf("font check = %+v, want fail", check)
	}
	if !strings.Contains(check.Reason, "Helvetica") {
		t.Fatalf("font reason = %q, want the font name", check.Reason)
	}
}

func TestConformancePDFUAFlagsMissingUAIdentifierAndTagging(t *testing.T) {
	gsPath := conformanceGhostscript(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	pdfa := filepath.Join(dir, "archive.pdf")
	writeTestPDF(t, plain)
	writeConformancePDFAFixture(t, gsPath, plain, pdfa, 2)

	report, err := AnalyzeConformance(context.Background(), pdfa, ConformanceProfilePDFUA1, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if check := conformanceCheck(t, report, "xmp-identification"); check.Status != ConformanceStatusFail || !strings.Contains(check.Reason, "pdfuaid:part") {
		t.Fatalf("xmp check = %+v, want a PDF/UA identifier failure", check)
	}
	if check := conformanceCheck(t, report, "tagged-structure"); check.Status != ConformanceStatusFail {
		t.Fatalf("tagging check = %+v, want fail", check)
	}
	if check := conformanceCheck(t, report, "language"); check.Status != ConformanceStatusFail {
		t.Fatalf("language check = %+v, want fail", check)
	}
	if check := conformanceCheck(t, report, "figure-alt-text"); check.Status != ConformanceStatusUnknown {
		t.Fatalf("figure check = %+v, want unknown for an untagged file", check)
	}
}

func TestConformanceCountsFiguresWithoutAlt(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-alt.pdf")
	withAlt := filepath.Join(dir, "with-alt.pdf")
	writeConformanceTaggedPDF(t, missing, "")
	writeConformanceTaggedPDF(t, withAlt, "A described figure")

	report, err := AnalyzeConformance(context.Background(), missing, ConformanceProfilePDFUA1, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze missing alt: %v", err)
	}
	if check := conformanceCheck(t, report, "tagged-structure"); check.Status != ConformanceStatusPass {
		t.Fatalf("tagging check = %+v, want pass", check)
	}
	if check := conformanceCheck(t, report, "language"); check.Status != ConformanceStatusPass {
		t.Fatalf("language check = %+v, want pass", check)
	}
	figureCheck := conformanceCheck(t, report, "figure-alt-text")
	if figureCheck.Status != ConformanceStatusFail || !strings.Contains(figureCheck.Reason, "1 of 1") {
		t.Fatalf("figure check = %+v, want one missing /Alt", figureCheck)
	}

	report, err = AnalyzeConformance(context.Background(), withAlt, ConformanceProfilePDFUA1, ConformanceModeReadiness)
	if err != nil {
		t.Fatalf("analyze with alt: %v", err)
	}
	figureCheck = conformanceCheck(t, report, "figure-alt-text")
	if figureCheck.Status != ConformanceStatusPass || !strings.Contains(figureCheck.Reason, "1 tagged figure") {
		t.Fatalf("figure check = %+v, want a passing tagged figure", figureCheck)
	}
}

func TestConformanceRejectsEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeTestPDF(t, plain)

	conf := model.NewAESConfiguration("secret", "secret", 256)
	if err := api.EncryptFile(context.Background(), plain, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	_, err := AnalyzeConformance(context.Background(), encrypted, ConformanceProfilePDFA2B, ConformanceModeReadiness)
	if err == nil || err.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeProtectedInputPDF)
	}
}

func TestConformanceAuthoritativeParsesVeraPDFReport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake verapdf script is POSIX")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create bin dir: %v", err)
	}
	script := `#!/bin/sh
cat <<'JSON'
{"report":{"jobs":[{"itemDetails":{"name":"doc.pdf"},"validationResult":[{"compliant":false,"profileName":"PDF/A-2b validation profile","statement":"PDF file is not compliant","jobEndStatus":"normal","details":{"passedRules":100,"failedRules":1,"passedChecks":500,"failedChecks":2,"ruleSummaries":[{"specification":"ISO 19005-2:2011","clause":"6.1.2","testNumber":1,"status":"failed","failedChecks":2,"description":"The document catalog shall contain an output intent.","checks":[{"status":"failed","location":"/Pages/Page","context":"page 1","errorMessage":"no output intent"}]}]}}]}]}}
JSON
exit 1
`
	scriptPath := filepath.Join(binDir, "verapdf")
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake verapdf: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	report, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, ConformanceModeAuthoritative)
	if err != nil {
		t.Fatalf("analyze authoritative: %v", err)
	}
	if !report.Authoritative || report.Mode != ConformanceModeAuthoritative {
		t.Fatalf("report is not authoritative: %+v", report)
	}
	if len(report.FailedRules) != 1 {
		t.Fatalf("failed rules = %+v, want 1", report.FailedRules)
	}
	rule := report.FailedRules[0]
	if rule.RuleID != "6.1.2-1" || rule.Context != "page 1" || rule.FailedChecks != 2 {
		t.Fatalf("mapped rule = %+v", rule)
	}
	if check := conformanceCheck(t, report, "authoritative-validation"); check.Status != ConformanceStatusFail {
		t.Fatalf("authoritative check = %+v, want fail", check)
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
}

func TestConformanceAuthoritativeRequiresEngine(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, input)
	t.Setenv("PATH", t.TempDir())

	_, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, ConformanceModeAuthoritative)
	if err == nil || err.Code != ErrorCodeConformanceEngineRequired {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeConformanceEngineRequired)
	}
	if !strings.Contains(err.Message, "Java 8-21") || !strings.Contains(err.Message, "veraPDF") {
		t.Fatalf("guidance is incomplete: %q", err.Message)
	}
}

func TestConformanceAuthoritativeCrashIsEngineFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake verapdf script is POSIX")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, input)

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create bin dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "verapdf"), []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
		t.Fatalf("write fake verapdf: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := AnalyzeConformance(context.Background(), input, ConformanceProfilePDFA2B, ConformanceModeAuthoritative)
	if err == nil || err.Code != ErrorCodeConformanceEngineFailed {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeConformanceEngineFailed)
	}
}
