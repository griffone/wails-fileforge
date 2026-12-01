package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/document"
	"fileforge-desktop/internal/models"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// fakeDocumentDialogs records the dialog calls and returns the scripted answer.
// A nil error with an empty path means the user cancelled.
type fakeDocumentDialogs struct {
	openPath string
	openErr  error
	savePath string
	saveErr  error

	openCalls   int
	saveCalls   int
	openTitle   string
	openFilters []application.FileFilter
	saveTitle   string
	saveDefault string
	saveFilters []application.FileFilter
}

func (f *fakeDocumentDialogs) open(title string, filters []application.FileFilter) (string, error) {
	f.openCalls++
	f.openTitle = title
	f.openFilters = filters

	return f.openPath, f.openErr
}

func (f *fakeDocumentDialogs) save(title, defaultFilename string, filters []application.FileFilter) (string, error) {
	f.saveCalls++
	f.saveTitle = title
	f.saveDefault = defaultFilename
	f.saveFilters = filters

	return f.savePath, f.saveErr
}

func newDocumentServiceForTest(dialogs *fakeDocumentDialogs) *DocumentService {
	return newDocumentService(documentServiceDeps{openFile: dialogs.open, saveFile: dialogs.save})
}

// documentFixture returns a valid document with a heading and a paragraph.
func documentFixture(title string) string {
	settings := "{}"
	if title != "" {
		settings = fmt.Sprintf(`{"title":%q}`, title)
	}

	return fmt.Sprintf(
		`{"version":1,"settings":%s,"content":{"type":"doc","content":[`+
			`{"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"Title"}]},`+
			`{"type":"paragraph","content":[{"type":"text","text":"Hello"}]}]}}`,
		settings,
	)
}

// imageDocumentFixture returns a valid document that embeds one PNG.
func imageDocumentFixture(t *testing.T) string {
	t.Helper()

	src := "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t, 2, 2))

	return fmt.Sprintf(
		`{"version":1,"settings":{"title":"Plan"},"content":{"type":"doc","content":[`+
			`{"type":"paragraph","content":[{"type":"text","text":"Hello"}]},`+
			`{"type":"image","attrs":{"src":%q,"alt":"chart"}}]}}`,
		src,
	)
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()

	var buffer bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	return buffer.Bytes()
}

func testJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	var buffer bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	return buffer.Bytes()
}

// testWebP builds the smallest byte sequence net/http sniffs as WebP. The
// standard library cannot decode it, which is exactly the case under test.
func testWebP() []byte {
	header := []byte{'R', 'I', 'F', 'F', 0x24, 0, 0, 0}
	header = append(header, []byte("WEBPVP8 ")...)

	return append(header, make([]byte, 16)...)
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}

func TestDocumentServiceOpenDocument(t *testing.T) {
	t.Run("opens and normalizes settings", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "plan.ffdoc")
		writeTestFile(t, path, []byte(documentFixture("")))

		dialogs := &fakeDocumentDialogs{openPath: path}
		response := newDocumentServiceForTest(dialogs).OpenDocument()

		if !response.Success || response.Canceled {
			t.Fatalf("expected a successful open, got %+v", response)
		}
		if response.Path != path {
			t.Fatalf("expected path %q, got %q", path, response.Path)
		}
		if dialogs.openCalls != 1 {
			t.Fatalf("expected one dialog call, got %d", dialogs.openCalls)
		}
		pattern := dialogs.openFilters[0].Pattern
		if pattern != "*.ffdoc" {
			t.Fatalf("expected a .ffdoc filter, got %q", pattern)
		}
		if len(dialogs.openFilters) < 2 || dialogs.openFilters[1].Pattern != "*.json" {
			t.Fatalf("expected a .json filter, got %+v", dialogs.openFilters)
		}

		var normalized struct {
			Version  int `json:"version"`
			Settings struct {
				PageSize   string  `json:"pageSize"`
				FontSizePT float64 `json:"fontSizePT"`
			} `json:"settings"`
		}
		if err := json.Unmarshal([]byte(response.Content), &normalized); err != nil {
			t.Fatalf("normalized content is not JSON: %v", err)
		}
		if normalized.Version != document.CurrentVersion {
			t.Fatalf("expected version %d, got %d", document.CurrentVersion, normalized.Version)
		}
		if normalized.Settings.PageSize != document.DefaultPageSize {
			t.Fatalf("expected normalized page size %q, got %q", document.DefaultPageSize, normalized.Settings.PageSize)
		}
		if normalized.Settings.FontSizePT != document.DefaultFontSizePT {
			t.Fatalf("expected normalized font size %v, got %v", document.DefaultFontSizePT, normalized.Settings.FontSizePT)
		}
	})

	t.Run("rejects a malformed file without leaking the parser error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "broken.ffdoc")
		writeTestFile(t, path, []byte(`{"version":1,`))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).OpenDocument()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if response.Message == "" {
			t.Fatal("expected a user-facing message")
		}
		if strings.Contains(response.Message, "parse json") {
			t.Fatalf("message leaked the Go error: %q", response.Message)
		}
	})

	t.Run("rejects an oversized file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "huge.ffdoc")
		writeTestFile(t, path, make([]byte, documentReadLimitBytes+1))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).OpenDocument()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if !strings.Contains(response.Message, "20.0 MB") {
			t.Fatalf("expected the limit in the message, got %q", response.Message)
		}
	})

	t.Run("returns canceled when the dialog is dismissed", func(t *testing.T) {
		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: ""}).OpenDocument()

		if !response.Canceled || response.Success {
			t.Fatalf("expected a cancellation, got %+v", response)
		}
		if response.Message == "" || strings.Contains(response.Message, "error") {
			t.Fatalf("expected a neutral message, got %q", response.Message)
		}
	})
}

func TestDocumentServiceImportMarkdown(t *testing.T) {
	t.Run("imports a markdown file and reports warnings", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "notes.md")
		writeTestFile(t, path, []byte("# Notes\n\n![remote](https://example.com/a.png)\n"))

		dialogs := &fakeDocumentDialogs{openPath: path}
		response := newDocumentServiceForTest(dialogs).ImportMarkdown()

		if !response.Success || response.Canceled {
			t.Fatalf("expected a successful import, got %+v", response)
		}
		if response.Path != path {
			t.Fatalf("expected path %q, got %q", path, response.Path)
		}
		if dialogs.openCalls != 1 {
			t.Fatalf("expected one dialog call, got %d", dialogs.openCalls)
		}
		if pattern := dialogs.openFilters[0].Pattern; pattern != "*.md;*.markdown" {
			t.Fatalf("expected a markdown filter, got %q", pattern)
		}
		if len(response.Warnings) != 1 || !strings.Contains(response.Warnings[0], "Remote image") {
			t.Fatalf("warnings = %v, want the remote image warning", response.Warnings)
		}
		if !strings.Contains(response.Message, "1 warning") {
			t.Fatalf("message = %q, want the warning count", response.Message)
		}

		doc, err := document.Parse([]byte(response.Content))
		if err != nil {
			t.Fatalf("content is not a normalized document: %v", err)
		}
		if doc.Settings.PageSize != document.DefaultPageSize {
			t.Errorf("pageSize = %q, want %q", doc.Settings.PageSize, document.DefaultPageSize)
		}
		if doc.Settings.Title != "Notes" {
			t.Errorf("title = %q, want Notes", doc.Settings.Title)
		}
	})

	t.Run("returns canceled when the dialog is dismissed", func(t *testing.T) {
		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: ""}).ImportMarkdown()

		if !response.Canceled || response.Success {
			t.Fatalf("expected a cancellation, got %+v", response)
		}
		if response.Message == "" || strings.Contains(response.Message, "error") {
			t.Fatalf("expected a neutral message, got %q", response.Message)
		}
	})

	t.Run("rejects an oversized file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "huge.md")
		writeTestFile(t, path, make([]byte, documentReadLimitBytes+1))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).ImportMarkdown()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if !strings.Contains(response.Message, "20.0 MB") {
			t.Fatalf("expected the limit in the message, got %q", response.Message)
		}
	})

	t.Run("rejects a missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "gone.md")
		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).ImportMarkdown()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if response.Message == "" {
			t.Fatal("expected a user-facing message")
		}
	})
}

func TestDocumentServiceImportDOCX(t *testing.T) {
	t.Run("imports a docx file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "plan.docx")

		original, err := document.Parse([]byte(documentFixture("Plan")))
		if err != nil {
			t.Fatalf("parse fixture: %v", err)
		}
		exported, err := original.DOCX()
		if err != nil {
			t.Fatalf("docx export: %v", err)
		}
		writeTestFile(t, path, exported)

		dialogs := &fakeDocumentDialogs{openPath: path}
		response := newDocumentServiceForTest(dialogs).ImportDOCX()

		if !response.Success || response.Canceled {
			t.Fatalf("expected a successful import, got %+v", response)
		}
		if pattern := dialogs.openFilters[0].Pattern; pattern != "*.docx" {
			t.Fatalf("expected a docx filter, got %q", pattern)
		}
		if len(response.Warnings) != 0 {
			t.Errorf("warnings = %v, want none", response.Warnings)
		}

		imported, err := document.Parse([]byte(response.Content))
		if err != nil {
			t.Fatalf("content is not a normalized document: %v", err)
		}
		if imported.Settings.Title != "Plan" {
			t.Errorf("title = %q, want Plan", imported.Settings.Title)
		}
	})

	t.Run("rejects a malformed file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "broken.docx")
		writeTestFile(t, path, []byte("not a docx package"))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).ImportDOCX()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if response.Message == "" {
			t.Fatal("expected a user-facing message")
		}
		if strings.Contains(response.Message, "zip") || strings.Contains(response.Message, "package") {
			t.Fatalf("message leaked the Go error: %q", response.Message)
		}
	})
}

func TestDocumentServiceSaveDocument(t *testing.T) {
	t.Run("saves to the path returned by the dialog", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "chosen.ffdoc")
		dialogs := &fakeDocumentDialogs{savePath: target}

		response := newDocumentServiceForTest(dialogs).SaveDocument(models.DocumentSaveRequest{Content: documentFixture("My Plan")})

		if !response.Success || response.Canceled {
			t.Fatalf("expected a successful save, got %+v", response)
		}
		if response.Path != target || !filepath.IsAbs(response.Path) {
			t.Fatalf("expected absolute path %q, got %q", target, response.Path)
		}
		if dialogs.saveCalls != 1 {
			t.Fatalf("expected one save dialog, got %d", dialogs.saveCalls)
		}
		if dialogs.saveDefault != "My Plan.ffdoc" {
			t.Fatalf("expected the title default name, got %q", dialogs.saveDefault)
		}
		if len(dialogs.saveFilters) != 1 || dialogs.saveFilters[0].Pattern != "*.ffdoc" {
			t.Fatalf("expected a .ffdoc filter, got %+v", dialogs.saveFilters)
		}

		if _, err := document.Parse(readTestFile(t, target)); err != nil {
			t.Fatalf("written document does not parse: %v", err)
		}
	})

	t.Run("derives a safe dialog name from the title", func(t *testing.T) {
		dialogs := &fakeDocumentDialogs{savePath: filepath.Join(t.TempDir(), "out.ffdoc")}

		newDocumentServiceForTest(dialogs).SaveDocument(models.DocumentSaveRequest{Content: documentFixture(`Q1/Q2: "Plan"`)})

		if dialogs.saveDefault != "Q1 Q2 Plan.ffdoc" {
			t.Fatalf("unexpected default name %q", dialogs.saveDefault)
		}
	})

	t.Run("saves to an explicit path and creates nested directories", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "nested", "deeper", "notes")
		dialogs := &fakeDocumentDialogs{savePath: filepath.Join(dir, "unused.ffdoc")}

		response := newDocumentServiceForTest(dialogs).SaveDocument(models.DocumentSaveRequest{
			Content: documentFixture("Plan"),
			Path:    target,
		})

		if !response.Success {
			t.Fatalf("expected a successful save, got %+v", response)
		}
		if dialogs.saveCalls != 0 {
			t.Fatalf("expected no dialog for an explicit path, got %d", dialogs.saveCalls)
		}
		if response.Path != target+documentExtension {
			t.Fatalf("expected .ffdoc appended, got %q", response.Path)
		}
		if _, err := os.Stat(target + documentExtension); err != nil {
			t.Fatalf("expected the nested file: %v", err)
		}
	})

	t.Run("appends the extension when it is missing", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "notes")

		response := newDocumentServiceForTest(&fakeDocumentDialogs{}).SaveDocument(models.DocumentSaveRequest{
			Content: documentFixture("Plan"),
			Path:    target,
		})

		if !response.Success {
			t.Fatalf("expected a successful save, got %+v", response)
		}
		if _, err := os.Stat(target + documentExtension); err != nil {
			t.Fatalf("expected notes.ffdoc: %v", err)
		}
	})

	t.Run("replaces a different extension", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "notes.txt")

		response := newDocumentServiceForTest(&fakeDocumentDialogs{}).SaveDocument(models.DocumentSaveRequest{
			Content: documentFixture("Plan"),
			Path:    target,
		})

		if !response.Success {
			t.Fatalf("expected a successful save, got %+v", response)
		}
		if _, err := os.Stat(filepath.Join(dir, "notes"+documentExtension)); err != nil {
			t.Fatalf("expected notes.ffdoc: %v", err)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("expected no notes.txt, got %v", err)
		}
		if response.Path != filepath.Join(dir, "notes"+documentExtension) {
			t.Fatalf("unexpected response path %q", response.Path)
		}
	})

	t.Run("rejects invalid content and writes nothing", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "bad.ffdoc")
		dialogs := &fakeDocumentDialogs{savePath: filepath.Join(dir, "dialog.ffdoc")}

		response := newDocumentServiceForTest(dialogs).SaveDocument(models.DocumentSaveRequest{
			Content: `{"version":1,"content":{"type":"doc","content":[{"type":"nope"}]}}`,
			Path:    target,
		})

		if response.Success || response.Canceled {
			t.Fatalf("expected a validation failure, got %+v", response)
		}
		if dialogs.saveCalls != 0 {
			t.Fatalf("expected no dialog for invalid content, got %d", dialogs.saveCalls)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("expected no file, got %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected an empty directory, got %d entries", len(entries))
		}
	})

	t.Run("rewrites an existing file without leaving temporary files", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "plan.ffdoc")
		writeTestFile(t, target, []byte("stale contents"))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{}).SaveDocument(models.DocumentSaveRequest{
			Content: documentFixture("Plan"),
			Path:    target,
		})

		if !response.Success {
			t.Fatalf("expected a successful save, got %+v", response)
		}
		if _, err := document.Parse(readTestFile(t, target)); err != nil {
			t.Fatalf("rewritten document does not parse: %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir: %v", err)
		}
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".fileforge-") {
				t.Fatalf("temporary file left behind: %s", entry.Name())
			}
		}
	})

	t.Run("returns canceled when the dialog is dismissed", func(t *testing.T) {
		dir := t.TempDir()

		response := newDocumentServiceForTest(&fakeDocumentDialogs{savePath: ""}).SaveDocument(models.DocumentSaveRequest{Content: documentFixture("Plan")})

		if !response.Canceled || response.Success {
			t.Fatalf("expected a cancellation, got %+v", response)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected no files, got %d entries", len(entries))
		}
	})
}

func TestDocumentServiceExportDocument(t *testing.T) {
	cases := []struct {
		name      string
		format    string
		extension string
		assert    func(t *testing.T, data []byte)
	}{
		{
			name:      "markdown",
			format:    "md",
			extension: ".md",
			assert: func(t *testing.T, data []byte) {
				t.Helper()
				if !strings.Contains(string(data), "Title") || !strings.Contains(string(data), "Hello") {
					t.Fatalf("unexpected markdown %q", string(data))
				}
			},
		},
		{
			name:      "docx",
			format:    "docx",
			extension: ".docx",
			assert: func(t *testing.T, data []byte) {
				t.Helper()
				if !bytes.HasPrefix(data, []byte("PK")) {
					t.Fatalf("expected a ZIP header, got %q", data[:min(4, len(data))])
				}
			},
		},
		{
			name:      "pdf",
			format:    "pdf",
			extension: ".pdf",
			assert: func(t *testing.T, data []byte) {
				t.Helper()
				if !bytes.HasPrefix(data, []byte("%PDF")) {
					t.Fatalf("expected a PDF header, got %q", data[:min(4, len(data))])
				}
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "out"+testCase.extension)
			dialogs := &fakeDocumentDialogs{savePath: filepath.Join(dir, "unused"+testCase.extension)}

			response := newDocumentServiceForTest(dialogs).ExportDocument(models.DocumentExportRequest{
				Content:    documentFixture("Plan"),
				Format:     testCase.format,
				OutputPath: target,
			})

			if !response.Success || response.Canceled {
				t.Fatalf("expected a successful export, got %+v", response)
			}
			if dialogs.saveCalls != 0 {
				t.Fatalf("expected no dialog for an explicit path, got %d", dialogs.saveCalls)
			}
			if response.Path != target || !filepath.IsAbs(response.Path) {
				t.Fatalf("expected absolute path %q, got %q", target, response.Path)
			}
			if response.AssetsDir != "" {
				t.Fatalf("expected no assets directory, got %q", response.AssetsDir)
			}

			testCase.assert(t, readTestFile(t, target))
		})
	}

	t.Run("markdown with images writes the assets directory", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "doc.md")

		response := newDocumentServiceForTest(&fakeDocumentDialogs{}).ExportDocument(models.DocumentExportRequest{
			Content:    imageDocumentFixture(t),
			Format:     "md",
			OutputPath: target,
		})

		if !response.Success {
			t.Fatalf("expected a successful export, got %+v", response)
		}

		expectedAssets := filepath.Join(dir, "doc_assets")
		if response.AssetsDir != expectedAssets {
			t.Fatalf("expected assets dir %q, got %q", expectedAssets, response.AssetsDir)
		}
		if _, err := os.Stat(filepath.Join(expectedAssets, "image-1.png")); err != nil {
			t.Fatalf("expected the image asset: %v", err)
		}
		markdown := string(readTestFile(t, target))
		if !strings.Contains(markdown, "doc_assets/image-1.png") {
			t.Fatalf("expected the asset reference, got %q", markdown)
		}
	})

	t.Run("uses the title as the default export name", func(t *testing.T) {
		dir := t.TempDir()
		dialogs := &fakeDocumentDialogs{savePath: filepath.Join(dir, "from-dialog.pdf")}

		response := newDocumentServiceForTest(dialogs).ExportDocument(models.DocumentExportRequest{
			Content: documentFixture("Plan"),
			Format:  "pdf",
		})

		if !response.Success {
			t.Fatalf("expected a successful export, got %+v", response)
		}
		if dialogs.saveDefault != "Plan.pdf" {
			t.Fatalf("expected the title default name, got %q", dialogs.saveDefault)
		}
		if len(dialogs.saveFilters) != 1 || dialogs.saveFilters[0].Pattern != "*.pdf" {
			t.Fatalf("expected a .pdf filter, got %+v", dialogs.saveFilters)
		}
	})

	t.Run("rejects an unknown format", func(t *testing.T) {
		dir := t.TempDir()
		dialogs := &fakeDocumentDialogs{savePath: filepath.Join(dir, "out.txt")}

		response := newDocumentServiceForTest(dialogs).ExportDocument(models.DocumentExportRequest{
			Content: documentFixture("Plan"),
			Format:  "odt",
		})

		if response.Success || response.Canceled {
			t.Fatalf("expected a validation failure, got %+v", response)
		}
		for _, allowed := range []string{"md", "docx", "pdf"} {
			if !strings.Contains(response.Message, allowed) {
				t.Fatalf("expected %q in the message, got %q", allowed, response.Message)
			}
		}
		if dialogs.saveCalls != 0 {
			t.Fatalf("expected no dialog, got %d", dialogs.saveCalls)
		}
	})

	t.Run("rejects a mismatched extension", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "out.txt")

		response := newDocumentServiceForTest(&fakeDocumentDialogs{}).ExportDocument(models.DocumentExportRequest{
			Content:    documentFixture("Plan"),
			Format:     "pdf",
			OutputPath: target,
		})

		if response.Success || response.Canceled {
			t.Fatalf("expected a validation failure, got %+v", response)
		}
		if !strings.Contains(response.Message, ".pdf") {
			t.Fatalf("expected the expected extension in the message, got %q", response.Message)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("expected no export, got %v", err)
		}
	})

	t.Run("returns canceled when the dialog is dismissed", func(t *testing.T) {
		response := newDocumentServiceForTest(&fakeDocumentDialogs{savePath: ""}).ExportDocument(models.DocumentExportRequest{
			Content: documentFixture("Plan"),
			Format:  "md",
		})

		if !response.Canceled || response.Success {
			t.Fatalf("expected a cancellation, got %+v", response)
		}
	})
}

func TestDocumentServicePickImage(t *testing.T) {
	t.Run("accepts png with dimensions", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "chart.png")
		data := testPNG(t, 3, 2)
		writeTestFile(t, path, data)

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).PickImage()

		if !response.Success || response.Canceled {
			t.Fatalf("expected a successful pick, got %+v", response)
		}
		if response.MimeType != "image/png" {
			t.Fatalf("expected image/png, got %q", response.MimeType)
		}
		if response.Width != 3 || response.Height != 2 {
			t.Fatalf("expected 3x2, got %dx%d", response.Width, response.Height)
		}
		if response.Name != "chart.png" {
			t.Fatalf("expected the file name, got %q", response.Name)
		}
		if response.SizeBytes != int64(len(data)) {
			t.Fatalf("expected %d bytes, got %d", len(data), response.SizeBytes)
		}
		if !strings.HasPrefix(response.DataURL, "data:image/png;base64,") {
			t.Fatalf("unexpected data URL prefix %q", response.DataURL)
		}
	})

	t.Run("accepts jpeg with dimensions", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "photo.jpg")
		writeTestFile(t, path, testJPEG(t, 4, 3))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).PickImage()

		if !response.Success {
			t.Fatalf("expected a successful pick, got %+v", response)
		}
		if response.MimeType != "image/jpeg" {
			t.Fatalf("expected image/jpeg, got %q", response.MimeType)
		}
		if response.Width != 4 || response.Height != 3 {
			t.Fatalf("expected 4x3, got %dx%d", response.Width, response.Height)
		}
		if !strings.HasPrefix(response.DataURL, "data:image/jpeg;base64,") {
			t.Fatalf("unexpected data URL prefix %q", response.DataURL)
		}
	})

	t.Run("accepts webp without dimensions", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "shot.webp")
		writeTestFile(t, path, testWebP())

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).PickImage()

		if !response.Success {
			t.Fatalf("expected a successful pick, got %+v", response)
		}
		if response.MimeType != "image/webp" {
			t.Fatalf("expected image/webp, got %q", response.MimeType)
		}
		if response.Width != 0 || response.Height != 0 {
			t.Fatalf("expected unknown dimensions, got %dx%d", response.Width, response.Height)
		}
	})

	t.Run("rejects an oversized image with its measured size", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "huge.png")
		writeTestFile(t, path, make([]byte, documentImageLimitBytes+1<<20))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).PickImage()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if !strings.Contains(response.Message, "11.0 MB") {
			t.Fatalf("expected the measured size, got %q", response.Message)
		}
		if !strings.Contains(response.Message, "10.0 MB") {
			t.Fatalf("expected the limit, got %q", response.Message)
		}
	})

	t.Run("rejects a file that is not an image", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "notes.txt")
		writeTestFile(t, path, []byte("just some text"))

		response := newDocumentServiceForTest(&fakeDocumentDialogs{openPath: path}).PickImage()

		if response.Success || response.Canceled {
			t.Fatalf("expected a failure, got %+v", response)
		}
		if !strings.Contains(response.Message, "PNG") {
			t.Fatalf("expected the accepted formats in the message, got %q", response.Message)
		}
	})

	t.Run("returns canceled when the dialog is dismissed", func(t *testing.T) {
		dialogs := &fakeDocumentDialogs{openPath: ""}

		response := newDocumentServiceForTest(dialogs).PickImage()

		if !response.Canceled || response.Success {
			t.Fatalf("expected a cancellation, got %+v", response)
		}
		if len(dialogs.openFilters) != 1 {
			t.Fatalf("expected one filter, got %+v", dialogs.openFilters)
		}
		pattern := dialogs.openFilters[0].Pattern
		for _, extension := range []string{"*.png", "*.jpg", "*.jpeg", "*.gif", "*.webp"} {
			if !strings.Contains(pattern, extension) {
				t.Fatalf("expected %q in the filter pattern %q", extension, pattern)
			}
		}
	})
}
