package automation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/execx"
)

// Content condition caps. They are exported only inside the package: the UI
// mirrors them, the backend is the authority.
const (
	maxContentConditionRunes = 2000
	maxContentConditions     = 3
	maxOCRConditionPages     = 20
	ocrConditionDPI          = 300
	contentTempDirPattern    = "fileforge-automation-ocr-*"
	contentPDFTextBinary     = "pdftotext"
	contentOCRBinary         = "tesseract"
	contentPDFRasterBinary   = "pdftoppm"
)

// contentRunner runs one external binary. Its method set matches the command
// runners used by the document engines.
type contentRunner interface {
	Output(ctx context.Context, name string, args []string) ([]byte, error)
}

// execContentRunner runs real binaries with exec.CommandContext.
type execContentRunner struct{}

func (execContentRunner) Output(ctx context.Context, name string, args []string) ([]byte, error) {
	return execx.CommandContext(ctx, name, args...).CombinedOutput()
}

// contentEvaluator decides whether one accepted file satisfies a rule's content
// and size conditions. Binaries and the runner are injectable so tests can
// simulate a machine without poppler or tesseract.
type contentEvaluator struct {
	lookPath func(string) (string, error)
	runner   contentRunner
}

func defaultContentEvaluator() contentEvaluator {
	return contentEvaluator{
		lookPath: exec.LookPath,
		runner:   execContentRunner{},
	}
}

func (e contentEvaluator) resolveLookPath() func(string) (string, error) {
	if e.lookPath == nil {
		return exec.LookPath
	}

	return e.lookPath
}

func (e contentEvaluator) resolveRunner() contentRunner {
	if e.runner == nil {
		return execContentRunner{}
	}

	return e.runner
}

func (e contentEvaluator) available(binary string) bool {
	_, err := e.resolveLookPath()(binary)

	return err == nil
}

// hasContentConditions reports whether a rule filters by content or size.
func hasContentConditions(rule models.AutomationRule) bool {
	return len(rule.DocumentTextContains) > 0 ||
		len(rule.OCRTextContains) > 0 ||
		rule.MinSizeBytes > 0 ||
		rule.MaxSizeBytes > 0
}

// missingContentDependencies lists the binaries an active condition needs. OCR
// on PDFs needs pdftoppm too, so a rule that can receive PDFs requires it.
func (e contentEvaluator) missingContentDependencies(rule models.AutomationRule) []string {
	missing := make([]string, 0, 3)
	if len(rule.DocumentTextContains) > 0 && !e.available(contentPDFTextBinary) {
		missing = append(missing, contentPDFTextBinary)
	}
	if len(rule.OCRTextContains) > 0 {
		if !e.available(contentOCRBinary) {
			missing = append(missing, contentOCRBinary)
		}
		if ruleMayReceivePDF(rule) && !e.available(contentPDFRasterBinary) {
			missing = append(missing, contentPDFRasterBinary)
		}
	}

	return missing
}

// missingRuleDependencies lists the binaries a rule needs to be enabled. It
// combines the content-condition dependencies with the recipe dependencies the
// automation layer knows about: the Clean scan and Scan to PDF recipes both run
// the local tesseract pipeline.
func (s *Service) missingRuleDependencies(rule models.AutomationRule) (contentMissing, recipeMissing []string) {
	contentMissing = s.content.missingContentDependencies(rule)
	if rule.Action != models.AutomationActionRecipe {
		return contentMissing, nil
	}
	if rule.RecipeID != recipeIDCleanScan && rule.RecipeID != recipeIDScanToPDF {
		return contentMissing, nil
	}

	for _, binary := range []string{contentOCRBinary, contentPDFRasterBinary} {
		if s.content.available(binary) {
			continue
		}
		recipeMissing = append(recipeMissing, binary)
	}

	return contentMissing, recipeMissing
}

// dependencyErrorFor builds the typed error that blocks enabling a rule. A
// missing recipe dependency names the recipe pipeline; a content dependency
// keeps the condition wording.
func dependencyErrorFor(contentMissing, recipeMissing []string) *models.JobError {
	if len(recipeMissing) == 0 {
		return dependencyError(contentMissing)
	}

	names := make([]string, 0, len(contentMissing)+len(recipeMissing))
	seen := make(map[string]struct{}, len(contentMissing)+len(recipeMissing))
	for _, binary := range append(append([]string{}, contentMissing...), recipeMissing...) {
		if _, exists := seen[binary]; exists {
			continue
		}
		seen[binary] = struct{}{}
		names = append(names, binary)
	}

	return models.NewCanonicalJobError(
		"AUTOMATION_DEPENDENCY_MISSING",
		fmt.Sprintf(
			"This rule needs %s to run its recipe, but it is not installed. Install it from Settings → Tools & Models before enabling the rule.",
			strings.Join(names, " and "),
		),
		map[string]any{"binaries": names},
	)
}

// ruleMayReceivePDF reports whether a rule can ever see a PDF. An organize rule
// with no extensions accepts every file, so it is included.
func ruleMayReceivePDF(rule models.AutomationRule) bool {
	if len(rule.Extensions) == 0 {
		return rule.Action == models.AutomationActionOrganize
	}
	for _, extension := range rule.Extensions {
		if normalizeExtension(extension) == "pdf" {
			return true
		}
	}

	return false
}

// dependencyError builds the typed error every missing content dependency
// reports. It is a RUNTIME_DEP_MISSING canonical error, never a silent
// no-match.
func dependencyError(binaries []string) *models.JobError {
	names := strings.Join(binaries, " and ")
	message := fmt.Sprintf(
		"This rule needs %s for its content conditions, but it is not installed. Install it from Settings → Tools & Models or remove the condition.",
		names,
	)

	return models.NewCanonicalJobError(
		"AUTOMATION_DEPENDENCY_MISSING",
		message,
		map[string]any{"binaries": binaries},
	)
}

// evaluate applies the conditions in cost order: path filters already ran, so
// size is checked first, then the cheap PDF text layer, then OCR.
//
// A condition that does not apply to a file (a PNG with a document text
// condition, a file with no text layer) is a no-match. Only a missing binary
// referenced by an active condition is an error.
func (e contentEvaluator) evaluate(
	ctx context.Context,
	rule models.AutomationRule,
	path string,
	info os.FileInfo,
) (bool, *models.JobError) {
	if err := ctx.Err(); err != nil {
		return false, nil
	}
	if info == nil {
		return false, nil
	}

	size := info.Size()
	if rule.MinSizeBytes > 0 && size < rule.MinSizeBytes {
		return false, nil
	}
	if rule.MaxSizeBytes > 0 && size > rule.MaxSizeBytes {
		return false, nil
	}

	extension := normalizeExtension(filepath.Ext(path))

	if len(rule.DocumentTextContains) > 0 {
		// The condition is PDF-only. Any other file simply does not match.
		if extension != "pdf" {
			return false, nil
		}
		if !e.available(contentPDFTextBinary) {
			return false, dependencyError([]string{contentPDFTextBinary})
		}
		text, ok := e.documentText(ctx, path)
		if !ok {
			return false, nil
		}
		if !containsAllFold(text, rule.DocumentTextContains) {
			return false, nil
		}
	}

	if len(rule.OCRTextContains) > 0 {
		text, ok, jobErr := e.ocrText(ctx, path, extension)
		if jobErr != nil {
			return false, jobErr
		}
		if !ok {
			return false, nil
		}
		if !containsAllFold(text, rule.OCRTextContains) {
			return false, nil
		}
	}

	return true, nil
}

// documentText reads a PDF text layer with pdftotext. A command failure means
// the condition cannot be evaluated and is reported as no text, not an error.
func (e contentEvaluator) documentText(ctx context.Context, path string) (string, bool) {
	output, err := e.resolveRunner().Output(ctx, contentPDFTextBinary, []string{
		"-layout", "-enc", "UTF-8", path, "-",
	})
	if err != nil {
		return "", false
	}

	return string(output), true
}

// ocrText recognizes a PDF or image with tesseract. PDFs are rasterized first,
// and at most maxOCRConditionPages pages are read. An unsupported file type, a
// failed command or unreadable output are no-match outcomes.
func (e contentEvaluator) ocrText(
	ctx context.Context,
	path string,
	extension string,
) (string, bool, *models.JobError) {
	if extension != "pdf" && !ocrImageExtension(extension) {
		return "", false, nil
	}
	if !e.available(contentOCRBinary) {
		return "", false, dependencyError([]string{contentOCRBinary})
	}

	language, languageErr := e.ocrLanguage(ctx)
	if languageErr != nil {
		return "", false, languageErr
	}

	if extension != "pdf" {
		tempDir, err := os.MkdirTemp("", contentTempDirPattern)
		if err != nil {
			return "", false, nil
		}
		defer func() { _ = os.RemoveAll(tempDir) }()

		text, ok := e.ocrImage(ctx, path, language, tempDir, "image")

		return text, ok, nil
	}

	if !e.available(contentPDFRasterBinary) {
		return "", false, dependencyError([]string{contentPDFRasterBinary})
	}

	tempDir, err := os.MkdirTemp("", contentTempDirPattern)
	if err != nil {
		return "", false, nil
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	prefix := filepath.Join(tempDir, "page")
	_, rasterErr := e.resolveRunner().Output(ctx, contentPDFRasterBinary, []string{
		"-r", strconv.Itoa(ocrConditionDPI),
		"-png",
		"-f", "1",
		"-l", strconv.Itoa(maxOCRConditionPages),
		path,
		prefix,
	})
	if rasterErr != nil {
		return "", false, nil
	}

	images, collectErr := collectOCRPageImages(tempDir)
	if collectErr != nil || len(images) == 0 {
		return "", false, nil
	}
	if len(images) > maxOCRConditionPages {
		images = images[:maxOCRConditionPages]
	}

	texts := make([]string, 0, len(images))
	for index, image := range images {
		if err := ctx.Err(); err != nil {
			return "", false, nil
		}
		text, ok := e.ocrImage(ctx, image, language, tempDir, fmt.Sprintf("text-%d", index+1))
		if !ok {
			return "", false, nil
		}
		texts = append(texts, text)
	}

	return strings.Join(texts, "\f"), true, nil
}

// ocrLanguage asks tesseract which languages are installed and picks eng, then
// spa, then the first one. Missing language data is a dependency problem, not a
// no-match: OCR cannot run at all.
func (e contentEvaluator) ocrLanguage(ctx context.Context) (string, *models.JobError) {
	output, err := e.resolveRunner().Output(ctx, contentOCRBinary, []string{"--list-langs"})
	if err != nil {
		return "", dependencyError([]string{contentOCRBinary + " language data"})
	}

	languages := parseOCRLanguages(string(output))
	if len(languages) == 0 {
		return "", dependencyError([]string{contentOCRBinary + " language data"})
	}
	for _, preferred := range []string{"eng", "spa"} {
		for _, installed := range languages {
			if installed == preferred {
				return preferred, nil
			}
		}
	}

	return languages[0], nil
}

// ocrImage recognizes one image. Tesseract writes its text next to the base
// path, which always lives in the caller's temporary directory, never next to
// the watched source.
func (e contentEvaluator) ocrImage(
	ctx context.Context,
	imagePath string,
	language string,
	tempDir string,
	name string,
) (string, bool) {
	base := filepath.Join(tempDir, name)
	_, err := e.resolveRunner().Output(ctx, contentOCRBinary, []string{
		imagePath,
		base,
		"-l", language,
		"--dpi", strconv.Itoa(ocrConditionDPI),
		"txt",
	})
	if err != nil {
		return "", false
	}

	data, err := os.ReadFile(base + ".txt")
	if err != nil {
		return "", false
	}

	return string(data), true
}

// parseOCRLanguages reads `tesseract --list-langs`: the header is skipped, osd
// is excluded (script detection, not a language), and the list is deduped and
// sorted.
func parseOCRLanguages(payload string) []string {
	languages := make([]string, 0, 8)
	seen := make(map[string]struct{}, 8)
	for _, line := range strings.Split(payload, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasSuffix(trimmed, ":") || strings.Contains(strings.ToLower(trimmed), "available languages") {
			continue
		}
		if trimmed == "osd" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		languages = append(languages, trimmed)
	}
	sort.Strings(languages)

	return languages
}

// collectOCRPageImages returns the rasterized pages in page order. pdftoppm
// names them page-1.png, page-01.png and so on, so the number is parsed instead
// of sorting the names lexically.
func collectOCRPageImages(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	type pageImage struct {
		path   string
		number int
	}
	images := make([]pageImage, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "page-") || !strings.EqualFold(filepath.Ext(name), ".png") {
			continue
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(name, "page-"), filepath.Ext(name))
		number, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			continue
		}
		images = append(images, pageImage{path: filepath.Join(dir, name), number: number})
	}
	sort.Slice(images, func(left, right int) bool { return images[left].number < images[right].number })

	paths := make([]string, len(images))
	for index, image := range images {
		paths[index] = image.path
	}

	return paths, nil
}

func ocrImageExtension(extension string) bool {
	switch extension {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "tif", "tiff":
		return true
	default:
		return false
	}
}

func containsAllFold(text string, needles []string) bool {
	haystack := strings.ToLower(text)
	for _, needle := range needles {
		if !strings.Contains(haystack, strings.ToLower(needle)) {
			return false
		}
	}

	return true
}

// normalizeContentConditions trims, dedupes and validates the content fields.
// Invalid caps and size bounds are rejected at save time so a rule that can
// never behave as written is visible before it is enabled.
func normalizeContentConditions(rule models.AutomationRule) (models.AutomationRule, *models.JobError) {
	documentText, jobErr := normalizeConditionEntries(rule.DocumentTextContains, "document text")
	if jobErr != nil {
		return rule, jobErr
	}
	ocrText, jobErr := normalizeConditionEntries(rule.OCRTextContains, "OCR text")
	if jobErr != nil {
		return rule, jobErr
	}

	if rule.MinSizeBytes < 0 || rule.MaxSizeBytes < 0 {
		return rule, automationError(
			"AUTOMATION_RULE_SIZE_INVALID",
			"File size conditions cannot be negative.",
		)
	}
	if rule.MinSizeBytes > 0 && rule.MaxSizeBytes > 0 && rule.MinSizeBytes > rule.MaxSizeBytes {
		return rule, automationError(
			"AUTOMATION_RULE_SIZE_INVALID",
			"The minimum file size cannot be larger than the maximum file size.",
		)
	}

	rule.DocumentTextContains = documentText
	rule.OCRTextContains = ocrText

	return rule, nil
}

// normalizeConditionEntries enforces the per-kind caps: at most three entries,
// each at most 2,000 characters. Empty entries are dropped and duplicates are
// removed case-insensitively while keeping the first spelling.
func normalizeConditionEntries(values []string, label string) ([]string, *models.JobError) {
	normalized := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		condition := strings.TrimSpace(value)
		if condition == "" {
			continue
		}
		if utf8.RuneCountInString(condition) > maxContentConditionRunes {
			return nil, automationError(
				"AUTOMATION_RULE_CONDITION_TOO_LONG",
				fmt.Sprintf(
					"Each %s condition can have at most %d characters.",
					label,
					maxContentConditionRunes,
				),
			)
		}
		key := strings.ToLower(condition)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, condition)
	}

	if len(normalized) > maxContentConditions {
		return nil, automationError(
			"AUTOMATION_RULE_CONDITION_LIMIT",
			fmt.Sprintf(
				"A rule can have at most %d %s conditions.",
				maxContentConditions,
				label,
			),
		)
	}

	return normalized, nil
}
