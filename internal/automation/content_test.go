package automation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jung-kurt/gofpdf"

	"fileforge-desktop/internal/models"
)

type contentCall struct {
	name string
	args []string
}

// fakeContentRunner answers the content binaries without spawning them. The
// PDF text command can echo a file's bytes so a test controls the extracted
// text per input, and pdftoppm can write an arbitrary number of pages so the
// OCR page cap is observable.
type fakeContentRunner struct {
	mu sync.Mutex

	calls     []contentCall
	pdfText   string
	ocrText   string
	pages     int
	languages string
	fail      map[string]error
	readInput bool
}

func (r *fakeContentRunner) Output(_ context.Context, name string, args []string) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, contentCall{name: name, args: append([]string{}, args...)})
	failure := r.fail[name]
	readInput := r.readInput
	pdfText := r.pdfText
	ocrText := r.ocrText
	pages := r.pages
	languages := r.languages
	r.mu.Unlock()

	if failure != nil {
		return nil, failure
	}

	switch name {
	case contentPDFTextBinary:
		if readInput {
			return os.ReadFile(args[len(args)-2])
		}

		return []byte(pdfText), nil
	case contentPDFRasterBinary:
		prefix := args[len(args)-1]
		for page := 1; page <= pages; page++ {
			if err := os.WriteFile(fmt.Sprintf("%s-%d.png", prefix, page), []byte("png"), 0o644); err != nil {
				return nil, err
			}
		}

		return nil, nil
	case contentOCRBinary:
		if len(args) == 1 && args[0] == "--list-langs" {
			return []byte(languages), nil
		}
		base := args[1]

		return nil, os.WriteFile(base+".txt", []byte(ocrText), 0o644)
	default:
		return nil, fmt.Errorf("unexpected command %q", name)
	}
}

func (r *fakeContentRunner) callNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	names := make([]string, len(r.calls))
	for index, call := range r.calls {
		names[index] = call.name
	}

	return names
}

func (r *fakeContentRunner) callsNamed(name string) []contentCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	matched := make([]contentCall, 0, len(r.calls))
	for _, call := range r.calls {
		if call.name == name {
			matched = append(matched, call)
		}
	}

	return matched
}

// recognitionCalls counts tesseract invocations that recognize a page, without
// the language probe.
func (r *fakeContentRunner) recognitionCalls() []contentCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	matched := make([]contentCall, 0, len(r.calls))
	for _, call := range r.calls {
		if call.name != contentOCRBinary {
			continue
		}
		if len(call.args) == 1 && call.args[0] == "--list-langs" {
			continue
		}
		matched = append(matched, call)
	}

	return matched
}

func (r *fakeContentRunner) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.calls)
}

func fakeLookPath(available ...string) func(string) (string, error) {
	set := make(map[string]struct{}, len(available))
	for _, name := range available {
		set[name] = struct{}{}
	}

	return func(name string) (string, error) {
		if _, exists := set[name]; exists {
			return "/fake/" + name, nil
		}

		return "", fmt.Errorf("%s is not installed", name)
	}
}

func newContentEvaluator(runner contentRunner, available ...string) contentEvaluator {
	return contentEvaluator{lookPath: fakeLookPath(available...), runner: runner}
}

func writeContentFile(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func statContentFile(t *testing.T, path string) os.FileInfo {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}

	return info
}

func TestNormalizeContentConditions(t *testing.T) {
	long := strings.Repeat("a", maxContentConditionRunes+1)

	tests := []struct {
		name     string
		rule     models.AutomationRule
		wantCode string
		wantDoc  []string
		wantOCR  []string
	}{
		{
			name: "trims dedupes and drops empty entries",
			rule: models.AutomationRule{
				DocumentTextContains: []string{" Invoice ", "invoice", "", "Total"},
				OCRTextContains:      []string{"Receipt", "receipt"},
			},
			wantDoc: []string{"Invoice", "Total"},
			wantOCR: []string{"Receipt"},
		},
		{
			name: "rejects more than three entries",
			rule: models.AutomationRule{
				DocumentTextContains: []string{"a", "b", "c", "d"},
			},
			wantCode: "AUTOMATION_RULE_CONDITION_LIMIT",
		},
		{
			name: "rejects a condition above the character cap",
			rule: models.AutomationRule{
				OCRTextContains: []string{long},
			},
			wantCode: "AUTOMATION_RULE_CONDITION_TOO_LONG",
		},
		{
			name: "rejects a negative size",
			rule: models.AutomationRule{
				MinSizeBytes: -1,
			},
			wantCode: "AUTOMATION_RULE_SIZE_INVALID",
		},
		{
			name: "rejects a minimum above the maximum",
			rule: models.AutomationRule{
				MinSizeBytes: 2048,
				MaxSizeBytes: 1024,
			},
			wantCode: "AUTOMATION_RULE_SIZE_INVALID",
		},
		{
			name: "accepts equal bounds",
			rule: models.AutomationRule{
				MinSizeBytes: 1024,
				MaxSizeBytes: 1024,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalized, jobErr := normalizeContentConditions(test.rule)
			if test.wantCode != "" {
				if jobErr == nil || jobErr.DetailCode != test.wantCode {
					t.Fatalf("error = %+v, want %s", jobErr, test.wantCode)
				}

				return
			}
			if jobErr != nil {
				t.Fatalf("unexpected error: %+v", jobErr)
			}
			if strings.Join(normalized.DocumentTextContains, "|") != strings.Join(test.wantDoc, "|") {
				t.Fatalf("document text = %+v, want %+v", normalized.DocumentTextContains, test.wantDoc)
			}
			if strings.Join(normalized.OCRTextContains, "|") != strings.Join(test.wantOCR, "|") {
				t.Fatalf("ocr text = %+v, want %+v", normalized.OCRTextContains, test.wantOCR)
			}
		})
	}
}

func TestSaveRuleRejectsInvalidContentConditions(t *testing.T) {
	runner := newFakeRecipeRunner()
	service, _ := newTestService(t, runner, nil)
	watch := t.TempDir()

	response := service.SaveRule(models.AutomationRule{
		Name:                 "Too many",
		WatchDir:             watch,
		RecipeID:             testRecipeID,
		DocumentTextContains: []string{"a", "b", "c", "d"},
	})
	if response.Success {
		t.Fatal("expected the content condition cap to reject the rule")
	}
	if response.Error == nil || response.Error.DetailCode != "AUTOMATION_RULE_CONDITION_LIMIT" {
		t.Fatalf("unexpected error: %+v", response.Error)
	}
}

func TestContentEvaluatorSizeBounds(t *testing.T) {
	dir := t.TempDir()
	path := writeContentFile(t, dir, "note.txt", strings.Repeat("x", 2048))
	info := statContentFile(t, path)

	tests := []struct {
		name string
		rule models.AutomationRule
		want bool
	}{
		{name: "no bounds", rule: models.AutomationRule{}, want: true},
		{name: "inside the range", rule: models.AutomationRule{MinSizeBytes: 1024, MaxSizeBytes: 4096}, want: true},
		{name: "below the minimum", rule: models.AutomationRule{MinSizeBytes: 4096}, want: false},
		{name: "above the maximum", rule: models.AutomationRule{MaxSizeBytes: 1024}, want: false},
		{name: "exact minimum", rule: models.AutomationRule{MinSizeBytes: 2048}, want: true},
		{name: "exact maximum", rule: models.AutomationRule{MaxSizeBytes: 2048}, want: true},
	}

	evaluator := newContentEvaluator(&fakeContentRunner{})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			matched, jobErr := evaluator.evaluate(context.Background(), test.rule, path, info)
			if jobErr != nil {
				t.Fatalf("unexpected error: %+v", jobErr)
			}
			if matched != test.want {
				t.Fatalf("matched = %t, want %t", matched, test.want)
			}
		})
	}
}

func TestContentEvaluatorDocumentText(t *testing.T) {
	dir := t.TempDir()
	pdfPath := writeContentFile(t, dir, "invoice.pdf", "%PDF-fake")
	pngPath := writeContentFile(t, dir, "photo.png", "png")
	pdfInfo := statContentFile(t, pdfPath)
	pngInfo := statContentFile(t, pngPath)

	tests := []struct {
		name       string
		rule       models.AutomationRule
		path       string
		info       os.FileInfo
		pdfText    string
		failText   error
		want       bool
		wantCalled bool
	}{
		{
			name:       "matches case-insensitively",
			rule:       models.AutomationRule{DocumentTextContains: []string{"InVoIcE"}},
			path:       pdfPath,
			info:       pdfInfo,
			pdfText:    "INVOICE 42",
			want:       true,
			wantCalled: true,
		},
		{
			name:       "every entry must match",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice", "42"}},
			path:       pdfPath,
			info:       pdfInfo,
			pdfText:    "INVOICE 42",
			want:       true,
			wantCalled: true,
		},
		{
			name:       "one missing entry is a no-match",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice", "99"}},
			path:       pdfPath,
			info:       pdfInfo,
			pdfText:    "INVOICE 42",
			want:       false,
			wantCalled: true,
		},
		{
			name:       "empty text layer is a no-match",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice"}},
			path:       pdfPath,
			info:       pdfInfo,
			pdfText:    "   ",
			want:       false,
			wantCalled: true,
		},
		{
			name:       "a command failure is a no-match, not an error",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice"}},
			path:       pdfPath,
			info:       pdfInfo,
			failText:   errors.New("pdftotext failed"),
			want:       false,
			wantCalled: true,
		},
		{
			name:       "a non-PDF is a no-match without calling pdftotext",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice"}},
			path:       pngPath,
			info:       pngInfo,
			want:       false,
			wantCalled: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &fakeContentRunner{pdfText: test.pdfText}
			if test.failText != nil {
				runner.fail = map[string]error{contentPDFTextBinary: test.failText}
			}
			evaluator := newContentEvaluator(runner, contentPDFTextBinary)

			matched, jobErr := evaluator.evaluate(context.Background(), test.rule, test.path, test.info)
			if jobErr != nil {
				t.Fatalf("unexpected error: %+v", jobErr)
			}
			if matched != test.want {
				t.Fatalf("matched = %t, want %t", matched, test.want)
			}
			called := len(runner.callsNamed(contentPDFTextBinary)) > 0
			if called != test.wantCalled {
				t.Fatalf("pdftotext called = %t, want %t", called, test.wantCalled)
			}
		})
	}
}

func TestContentEvaluatorMissingDependencies(t *testing.T) {
	dir := t.TempDir()
	pdfPath := writeContentFile(t, dir, "scan.pdf", "%PDF-fake")
	imagePath := writeContentFile(t, dir, "scan.png", "png")

	tests := []struct {
		name       string
		rule       models.AutomationRule
		path       string
		pathInfo   os.FileInfo
		available  []string
		wantBinary string
	}{
		{
			name:       "document text without pdftotext",
			rule:       models.AutomationRule{DocumentTextContains: []string{"invoice"}},
			path:       pdfPath,
			pathInfo:   statContentFile(t, pdfPath),
			wantBinary: contentPDFTextBinary,
		},
		{
			name:       "OCR without tesseract",
			rule:       models.AutomationRule{OCRTextContains: []string{"invoice"}},
			path:       imagePath,
			pathInfo:   statContentFile(t, imagePath),
			wantBinary: contentOCRBinary,
		},
		{
			name:       "OCR on a PDF without pdftoppm",
			rule:       models.AutomationRule{OCRTextContains: []string{"invoice"}},
			path:       pdfPath,
			pathInfo:   statContentFile(t, pdfPath),
			available:  []string{contentOCRBinary},
			wantBinary: contentPDFRasterBinary,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &fakeContentRunner{languages: "eng\n", ocrText: "invoice"}
			evaluator := newContentEvaluator(runner, test.available...)

			matched, jobErr := evaluator.evaluate(context.Background(), test.rule, test.path, test.pathInfo)
			if matched {
				t.Fatal("a missing dependency must not match")
			}
			if jobErr == nil {
				t.Fatal("expected a typed dependency error")
			}
			if jobErr.DetailCode != "AUTOMATION_DEPENDENCY_MISSING" {
				t.Fatalf("detail code = %q, want AUTOMATION_DEPENDENCY_MISSING", jobErr.DetailCode)
			}
			if jobErr.Code != models.ErrorCodeRuntimeDepMissing {
				t.Fatalf("code = %q, want %q", jobErr.Code, models.ErrorCodeRuntimeDepMissing)
			}
			if !strings.Contains(jobErr.Message, test.wantBinary) {
				t.Fatalf("message %q does not name %q", jobErr.Message, test.wantBinary)
			}
		})
	}
}

func TestContentEvaluatorOCROptInAndPageCap(t *testing.T) {
	t.Run("absent OCR conditions never call OCR", func(t *testing.T) {
		dir := t.TempDir()
		path := writeContentFile(t, dir, "scan.png", "png")
		runner := &fakeContentRunner{languages: "eng\n", ocrText: "invoice"}
		evaluator := newContentEvaluator(runner, contentOCRBinary, contentPDFRasterBinary)

		matched, jobErr := evaluator.evaluate(
			context.Background(),
			models.AutomationRule{DocumentTextContains: nil},
			path,
			statContentFile(t, path),
		)
		if jobErr != nil || !matched {
			t.Fatalf("unexpected result: matched=%t error=%+v", matched, jobErr)
		}
		if len(runner.callsNamed(contentOCRBinary)) != 0 {
			t.Fatalf("tesseract must not run without an OCR condition: %+v", runner.callNames())
		}
	})

	t.Run("a PDF rasters at most twenty pages", func(t *testing.T) {
		dir := t.TempDir()
		path := writeContentFile(t, dir, "scan.pdf", "%PDF-fake")
		runner := &fakeContentRunner{
			languages: "eng\n",
			ocrText:   "nothing useful",
			pages:     maxOCRConditionPages + 5,
		}
		evaluator := newContentEvaluator(runner, contentOCRBinary, contentPDFRasterBinary)

		_, jobErr := evaluator.evaluate(
			context.Background(),
			models.AutomationRule{OCRTextContains: []string{"invoice"}},
			path,
			statContentFile(t, path),
		)
		if jobErr != nil {
			t.Fatalf("unexpected error: %+v", jobErr)
		}

		rasterCalls := runner.callsNamed(contentPDFRasterBinary)
		if len(rasterCalls) != 1 {
			t.Fatalf("pdftoppm calls = %d, want 1", len(rasterCalls))
		}
		args := strings.Join(rasterCalls[0].args, " ")
		if !strings.Contains(args, "-f 1 -l 20") {
			t.Fatalf("pdftoppm args = %q, want the 20-page window", args)
		}
		if got := len(runner.recognitionCalls()); got != maxOCRConditionPages {
			t.Fatalf("tesseract page calls = %d, want %d", got, maxOCRConditionPages)
		}
	})

	t.Run("an unsupported file type is a no-match without OCR", func(t *testing.T) {
		dir := t.TempDir()
		path := writeContentFile(t, dir, "letter.docx", "docx")
		runner := &fakeContentRunner{languages: "eng\n", ocrText: "invoice"}
		evaluator := newContentEvaluator(runner, contentOCRBinary, contentPDFRasterBinary)

		matched, jobErr := evaluator.evaluate(
			context.Background(),
			models.AutomationRule{OCRTextContains: []string{"invoice"}},
			path,
			statContentFile(t, path),
		)
		if jobErr != nil || matched {
			t.Fatalf("unexpected result: matched=%t error=%+v", matched, jobErr)
		}
		if len(runner.callsNamed(contentOCRBinary)) != 0 {
			t.Fatalf("tesseract must not run for an unsupported type: %+v", runner.callNames())
		}
	})
}

func TestSetRuleEnabledRejectsMissingContentDependency(t *testing.T) {
	runner := newFakeRecipeRunner()
	service, _ := newTestService(t, runner, nil)
	// No content binary is available.
	service.content = newContentEvaluator(&fakeContentRunner{})

	rule := saveTestRule(t, service, models.AutomationRule{
		Name:                 "Invoices",
		Enabled:              false,
		WatchDir:             t.TempDir(),
		RecipeID:             testRecipeID,
		DocumentTextContains: []string{"invoice"},
	})

	response := service.SetRuleEnabled(rule.ID, true)
	if response.Success {
		t.Fatal("expected enabling to fail without pdftotext")
	}
	if response.Error == nil || response.Error.DetailCode != "AUTOMATION_DEPENDENCY_MISSING" {
		t.Fatalf("unexpected error: %+v", response.Error)
	}
}

func TestWatcherEvaluatesContentConditions(t *testing.T) {
	runner := newFakeRecipeRunner()
	// The fake recipe accepts PDFs so the document condition can be exercised.
	runner.recipes[0].AcceptExtensions = []string{"pdf", "txt"}
	service, _ := newTestService(t, runner, nil)
	content := &fakeContentRunner{readInput: true}
	service.content = newContentEvaluator(content, contentPDFTextBinary)
	service.content.runner = content

	watch := t.TempDir()
	saveTestRule(t, service, models.AutomationRule{
		Name:                 "Invoices",
		Enabled:              true,
		WatchDir:             watch,
		RecipeID:             testRecipeID,
		Extensions:           []string{"pdf"},
		DocumentTextContains: []string{"invoice"},
	})
	startService(t, service)

	miss := writeContentFile(t, watch, "miss.pdf", "receipt only")
	match := writeContentFile(t, watch, "match.pdf", "INVOICE 42")

	waitForRunCount(t, runner, 1, 3*time.Second)
	runs := runner.runsSnapshot()
	if len(runs) != 1 || len(runs[0].InputPaths) != 1 || runs[0].InputPaths[0] != match {
		t.Fatalf("expected only %s to run, got %+v", match, runs)
	}
	if runs[0].InputPaths[0] == miss {
		t.Fatal("the non-matching file must not run")
	}
	assertRunStaysAt(t, runner, 1, 300*time.Millisecond)
}

// TestWatcherContentCombinedWithExtensionsAndPatterns proves the path filters
// run first: the content condition is only consulted for files that already
// matched the extension and the name pattern.
func TestWatcherContentCombinedWithExtensionsAndPatterns(t *testing.T) {
	runner := newFakeRecipeRunner()
	runner.recipes[0].AcceptExtensions = []string{"pdf", "txt"}
	service, _ := newTestService(t, runner, nil)
	content := &fakeContentRunner{readInput: true}
	service.content = newContentEvaluator(content, contentPDFTextBinary)
	service.content.runner = content

	watch := t.TempDir()
	saveTestRule(t, service, models.AutomationRule{
		Name:                 "Invoice subset",
		Enabled:              true,
		WatchDir:             watch,
		RecipeID:             testRecipeID,
		Extensions:           []string{"pdf"},
		Patterns:             []string{"invoice-*"},
		DocumentTextContains: []string{"invoice"},
	})
	startService(t, service)

	writeContentFile(t, watch, "other-1.pdf", "INVOICE content")
	writeContentFile(t, watch, "invoice-2.pdf", "receipt content")
	match := writeContentFile(t, watch, "invoice-1.pdf", "INVOICE content")

	waitForRunCount(t, runner, 1, 3*time.Second)
	runs := runner.runsSnapshot()
	if len(runs) != 1 || len(runs[0].InputPaths) != 1 || runs[0].InputPaths[0] != match {
		t.Fatalf("expected only %s to run, got %+v", match, runs)
	}
	assertRunStaysAt(t, runner, 1, 300*time.Millisecond)
}

func TestWatcherRecordsDependencyErrorInRunLog(t *testing.T) {
	runner := newFakeRecipeRunner()
	runner.recipes[0].AcceptExtensions = []string{"pdf", "txt"}
	service, store := newTestService(t, runner, nil)
	runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
	service.SetRunStore(runs)
	// pdftotext is deliberately absent.
	service.content = newContentEvaluator(&fakeContentRunner{})

	watch := t.TempDir()
	rule := saveTestRule(t, service, models.AutomationRule{
		Name:                 "Invoices",
		Enabled:              true,
		WatchDir:             watch,
		RecipeID:             testRecipeID,
		Extensions:           []string{"pdf"},
		DocumentTextContains: []string{"invoice"},
	})
	startService(t, service)

	writeContentFile(t, watch, "invoice.pdf", "%PDF-fake")

	waitFor(t, 3*time.Second, "the dependency failure to be recorded", func() bool {
		stored, found := store.Get(rule.ID)

		return found && stored.LastStatus == models.JobStatusFailed
	})
	stored, _ := store.Get(rule.ID)
	if !strings.Contains(stored.LastMessage, contentPDFTextBinary) {
		t.Fatalf("last message %q does not name pdftotext", stored.LastMessage)
	}
	if runner.runCount() != 0 {
		t.Fatalf("a dependency failure must not run the recipe, got %d runs", runner.runCount())
	}

	listed := runs.List(10)
	if len(listed) != 1 {
		t.Fatalf("expected one run record, got %+v", listed)
	}
	if listed[0].ErrorCode != "AUTOMATION_DEPENDENCY_MISSING" {
		t.Fatalf("error code = %q, want AUTOMATION_DEPENDENCY_MISSING", listed[0].ErrorCode)
	}
}

func TestPreviewDoesNotReadFileContents(t *testing.T) {
	runner := newFakeRecipeRunner()
	service, _ := newTestService(t, runner, nil)
	content := &fakeContentRunner{pdfText: "invoice"}
	service.content = newContentEvaluator(content, contentPDFTextBinary)
	service.content.runner = content

	watch := t.TempDir()
	target := t.TempDir()
	writeContentFile(t, watch, "invoice.pdf", "%PDF-fake")

	rule := saveTestRule(t, service, models.AutomationRule{
		Name:                 "Sort invoices",
		Action:               models.AutomationActionOrganize,
		WatchDir:             watch,
		TargetDir:            target,
		Extensions:           []string{"pdf"},
		DocumentTextContains: []string{"invoice"},
		Recursive:            false,
	})

	response := service.PreviewOrganize(rule)
	if !response.Success {
		t.Fatalf("preview failed: %s (%+v)", response.Message, response.Error)
	}
	if !response.ContentConditionsDeferred {
		t.Fatal("the preview must report that content conditions were deferred")
	}
	if content.callCount() != 0 {
		t.Fatalf("the preview must not read file contents, got %+v", content.callNames())
	}
	if len(response.Moves) != 1 {
		t.Fatalf("expected the path match to be listed, got %+v", response.Moves)
	}
}

// TestStoreLoadsRulesWithoutContentConditions proves the new fields migrate by
// absence: an older rule loads with none of them and saving it back keeps the
// old JSON shape.
func TestStoreLoadsRulesWithoutContentConditions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, rulesFileName)
	legacy := `[
  {
    "id": "rule_legacy",
    "name": "Legacy",
    "enabled": true,
    "watchDir": "/tmp/watch",
    "recipeId": "recipe.email_pdf",
    "extensions": ["pdf"],
    "createdAt": 1
  }
]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy rules: %v", err)
	}

	store := NewStore(path)
	rule, found := store.Get("rule_legacy")
	if !found {
		t.Fatal("legacy rule was not loaded")
	}
	if len(rule.DocumentTextContains) != 0 || len(rule.OCRTextContains) != 0 || rule.MinSizeBytes != 0 || rule.MaxSizeBytes != 0 {
		t.Fatalf("a legacy rule must load without content conditions: %+v", rule)
	}

	if _, err := store.Save(rule); err != nil {
		t.Fatalf("save legacy rule: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rules: %v", err)
	}
	for _, key := range []string{"documentTextContains", "ocrTextContains", "minSizeBytes", "maxSizeBytes"} {
		if strings.Contains(string(content), key) {
			t.Fatalf("empty content keys must stay omitted, found %q in %s", key, content)
		}
	}
}

// requireContentBinaries skips a real-binary test with a clear reason.
func requireContentBinaries(t *testing.T, names ...string) {
	t.Helper()

	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is not installed; skipping the real content-condition test", name)
		}
	}
}

func requireTesseractLanguage(t *testing.T) {
	t.Helper()

	output, err := exec.Command("tesseract", "--list-langs").CombinedOutput()
	if err != nil {
		t.Skipf("tesseract --list-langs failed; skipping the real OCR test: %v", err)
	}
	if len(parseOCRLanguages(string(output))) == 0 {
		t.Skip("tesseract has no language data installed; skipping the real OCR test")
	}
}

// writeContentTextPDF creates a one-page PDF with a real text layer.
func writeContentTextPDF(t *testing.T, path string, lines ...string) {
	t.Helper()

	document := gofpdf.New("P", "mm", "A4", "")
	document.SetFont("Helvetica", "B", 42)
	document.AddPage()
	for _, line := range lines {
		document.Cell(0, 24, line)
		document.Ln(24)
	}
	if err := document.OutputFileAndClose(path); err != nil {
		t.Fatalf("write text PDF %s: %v", path, err)
	}
}

// rasterizeContentPDF renders the first page to PNG with the real pdftoppm.
func rasterizeContentPDF(t *testing.T, pdfPath, dir string) string {
	t.Helper()

	prefix := filepath.Join(dir, "raster")
	command := exec.Command("pdftoppm", "-r", "300", "-png", "-f", "1", "-l", "1", pdfPath, prefix)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v (%s)", err, output)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read raster dir: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "raster") && strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			return filepath.Join(dir, entry.Name())
		}
	}

	t.Fatalf("pdftoppm produced no PNG in %s", dir)

	return ""
}

// writeContentScannedPDF embeds the rasterized page into a new PDF, so the
// result has no text layer and only OCR can read it.
func writeContentScannedPDF(t *testing.T, path, imagePath string) {
	t.Helper()

	document := gofpdf.New("P", "mm", "A4", "")
	document.AddPage()
	document.Image(imagePath, 0, 0, 210, 0, false, "PNG", 0, "")
	if err := document.OutputFileAndClose(path); err != nil {
		t.Fatalf("write scanned PDF %s: %v", path, err)
	}
}

func TestContentDocumentTextWithRealPDF(t *testing.T) {
	requireContentBinaries(t, "pdftotext")

	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "invoice.pdf")
	writeContentTextPDF(t, pdfPath, "INVOICE", "AUTOMATION 42")

	evaluator := defaultContentEvaluator()
	info := statContentFile(t, pdfPath)

	matched, jobErr := evaluator.evaluate(
		context.Background(),
		models.AutomationRule{DocumentTextContains: []string{"automation", "invoice"}},
		pdfPath,
		info,
	)
	if jobErr != nil {
		t.Fatalf("match evaluation: %+v", jobErr)
	}
	if !matched {
		t.Fatal("expected the real text layer to match case-insensitively")
	}

	matched, jobErr = evaluator.evaluate(
		context.Background(),
		models.AutomationRule{DocumentTextContains: []string{"receipt"}},
		pdfPath,
		info,
	)
	if jobErr != nil || matched {
		t.Fatalf("expected a no-match for an absent word, matched=%t error=%+v", matched, jobErr)
	}
}

func TestContentOCRWithRealScannedPDF(t *testing.T) {
	requireContentBinaries(t, "pdftoppm", "tesseract", "pdftotext")
	requireTesseractLanguage(t)

	dir := t.TempDir()
	textPDF := filepath.Join(dir, "source.pdf")
	writeContentTextPDF(t, textPDF, "INVOICE", "AUTOMATION")
	imagePath := rasterizeContentPDF(t, textPDF, dir)
	scannedPDF := filepath.Join(dir, "scanned.pdf")
	writeContentScannedPDF(t, scannedPDF, imagePath)

	evaluator := defaultContentEvaluator()

	// The scanned PDF has no text layer: a document text condition is a
	// no-match even though the visible words are there.
	matched, jobErr := evaluator.evaluate(
		context.Background(),
		models.AutomationRule{DocumentTextContains: []string{"invoice"}},
		scannedPDF,
		statContentFile(t, scannedPDF),
	)
	if jobErr != nil {
		t.Fatalf("document text on a scan: %+v", jobErr)
	}
	if matched {
		t.Fatal("a scanned PDF must not match a document text condition")
	}

	matched, jobErr = evaluator.evaluate(
		context.Background(),
		models.AutomationRule{OCRTextContains: []string{"invoice", "automation"}},
		scannedPDF,
		statContentFile(t, scannedPDF),
	)
	if jobErr != nil {
		t.Fatalf("OCR on a scanned PDF: %+v", jobErr)
	}
	if !matched {
		t.Fatal("expected the real OCR to read the scanned PDF")
	}

	matched, jobErr = evaluator.evaluate(
		context.Background(),
		models.AutomationRule{OCRTextContains: []string{"invoice"}},
		imagePath,
		statContentFile(t, imagePath),
	)
	if jobErr != nil {
		t.Fatalf("OCR on an image: %+v", jobErr)
	}
	if !matched {
		t.Fatal("expected the real OCR to read the PNG")
	}
}
