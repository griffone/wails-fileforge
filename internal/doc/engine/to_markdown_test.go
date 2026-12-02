package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fogleman/gg"
	"github.com/jung-kurt/gofpdf"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/image/font/opentype"

	"fileforge-desktop/internal/document"
	"fileforge-desktop/internal/document/fonts"
	pdfengine "fileforge-desktop/internal/pdf/engine"
)

func requireBinary(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func writeTempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}

	return path
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}

// independentCounts parses Markdown with goldmark and counts the same features
// the fidelity report claims, without calling the production counter.
func independentCounts(t *testing.T, source []byte) MarkdownCounts {
	t.Helper()

	parser := goldmark.New(goldmark.WithExtensions(extension.GFM))
	root := parser.Parser().Parse(text.NewReader(source))

	var counts MarkdownCounts
	if err := ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch typed := node.(type) {
		case *ast.Heading:
			counts.Headings++
		case *extast.Table:
			counts.Tables++
		case *ast.Image:
			counts.Images++
		case *ast.Link, *ast.AutoLink:
			counts.Links++
		case *ast.List:
			counts.Lists++
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			counts.CodeBlocks++
		case *ast.HTMLBlock:
			segment := bytes.ToLower(typed.Lines().Value(source))
			counts.Tables += bytes.Count(segment, []byte("<table"))
			counts.Images += bytes.Count(segment, []byte("<img"))
			counts.Links += bytes.Count(segment, []byte("<a "))
		}

		return ast.WalkContinue, nil
	}); err != nil {
		t.Fatalf("walk markdown: %v", err)
	}

	return counts
}

func assertCountsMatch(t *testing.T, report MarkdownCounts, markdown []byte) {
	t.Helper()

	want := independentCounts(t, markdown)
	if report != want {
		t.Errorf("report counts = %+v, parsed Markdown counts = %+v", report, want)
	}
}

func assertImagesResolve(t *testing.T, markdown []byte, markdownPath string) {
	t.Helper()

	parser := goldmark.New(goldmark.WithExtensions(extension.GFM))
	root := parser.Parser().Parse(text.NewReader(markdown))
	baseDir := filepath.Dir(markdownPath)

	check := func(destination string) {
		if destination == "" || strings.HasPrefix(destination, "data:") {
			return
		}
		if strings.Contains(destination, "://") {
			t.Fatalf("image link %q is remote", destination)
		}
		target := filepath.Join(baseDir, filepath.FromSlash(destination))
		info, err := os.Stat(target)
		if err != nil || info.IsDir() {
			t.Fatalf("image link %q does not resolve to a file", destination)
		}
	}

	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if imageNode, ok := node.(*ast.Image); ok {
			check(string(imageNode.Destination))
		}
		return ast.WalkContinue, nil
	})
}

func TestConvertDOCXPreservesStructure(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "document", "testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	doc, err := document.Parse(source)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	docxBytes, err := doc.DOCX()
	if err != nil {
		t.Fatalf("export docx: %v", err)
	}

	inputPath := writeTempFile(t, "report.docx", docxBytes)
	outputPath := filepath.Join(t.TempDir(), "report.md")
	assetsDir := filepath.Join(filepath.Dir(outputPath), "report_assets")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: outputPath,
		AssetsDir:  assetsDir,
		Options:    MarkdownOptions{ExtractImages: true, TableStyle: "pipe"},
	})
	if convErr != nil {
		t.Fatalf("convert: %v (%+v)", convErr, convErr)
	}

	if result.Report.SourceFormat != MarkdownFormatDOCX {
		t.Errorf("sourceFormat = %q", result.Report.SourceFormat)
	}
	if result.Report.Counts.Headings < 3 {
		t.Errorf("headings = %d, want at least 3", result.Report.Counts.Headings)
	}
	if result.Report.Counts.Tables != 1 {
		t.Errorf("tables = %d, want 1", result.Report.Counts.Tables)
	}
	if result.Report.Counts.Images != 1 {
		t.Errorf("images = %d, want 1", result.Report.Counts.Images)
	}
	if result.Report.ImagesWritten != 1 {
		t.Errorf("imagesWritten = %d, want 1", result.Report.ImagesWritten)
	}
	if result.Report.Title != "Quarterly report" {
		t.Errorf("title = %q", result.Report.Title)
	}

	markdown := string(readFile(t, outputPath))
	for _, want := range []string{"**Bold**", "*italic*", "](https://example.com", "Metric", "![Blue square](report_assets/image-"} {
		if !strings.Contains(markdown, want) {
			t.Errorf("markdown is missing %q:\n%s", want, markdown)
		}
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), "Lists and numbering") {
		t.Errorf("warnings = %v, want the lost-list warning", result.Report.Warnings)
	}

	entries, err := os.ReadDir(assetsDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("assets = %v, err = %v, want one image", entries, err)
	}

	assertCountsMatch(t, result.Report.Counts, result.Markdown)
	assertImagesResolve(t, result.Markdown, outputPath)
}

const htmlFixture = `<!doctype html>
<html><head><title>Sample page</title></head>
<body>
  <h1>Document title</h1>
  <p>Intro with <strong>bold</strong>, <em>italic</em>, <code>inline()</code> and
     a <a href="https://example.com/docs">link</a>.</p>
  <h2>Details</h2>
  <ul><li>First bullet</li><li>Second bullet
    <ol start="3"><li>Nested step</li></ol>
  </li></ul>
  <blockquote><p>Quoted words.</p></blockquote>
  <pre><code class="language-go">fmt.Println("hi")</code></pre>
  <table>
    <thead><tr><th>Metric</th><th>Value</th></tr></thead>
    <tbody><tr><td>Revenue</td><td>12</td></tr><tr><td>Cost</td><td>4</td></tr></tbody>
  </table>
  <p><img src="pixel.png" alt="Blue square" width="16"></p>
  <script>var hidden = "do not export";</script>
</body></html>`

func writeHTMLFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	pixel := readFile(t, filepath.Join("..", "..", "document", "testdata", "pixel.png"))
	htmlPath := filepath.Join(dir, "page.html")
	if err := os.WriteFile(htmlPath, []byte(htmlFixture), 0o644); err != nil {
		t.Fatalf("write html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pixel.png"), pixel, 0o644); err != nil {
		t.Fatalf("write pixel: %v", err)
	}

	return htmlPath, dir
}

func TestConvertHTMLPreservesStructure(t *testing.T) {
	htmlPath, dir := writeHTMLFixture(t)
	outputPath := filepath.Join(dir, "page.md")
	assetsDir := filepath.Join(dir, "page_assets")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: outputPath,
		AssetsDir:  assetsDir,
		Options:    MarkdownOptions{ExtractImages: true, HeadingStyle: "atx", TableStyle: "pipe"},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	want := MarkdownCounts{Headings: 2, Tables: 1, Images: 1, Links: 1, Lists: 2, CodeBlocks: 1}
	if result.Report.Counts != want {
		t.Errorf("counts = %+v, want %+v", result.Report.Counts, want)
	}
	if result.Report.Title != "Sample page" {
		t.Errorf("title = %q", result.Report.Title)
	}

	markdown := string(result.Markdown)
	for _, expected := range []string{
		"# Document title",
		"**bold**",
		"*italic*",
		"`inline()`",
		"[link](https://example.com/docs)",
		"- First bullet",
		"> Quoted words.",
		"```go",
		"| Metric | Value |",
		"![Blue square](page_assets/image-",
	} {
		if !strings.Contains(markdown, expected) {
			t.Errorf("markdown is missing %q:\n%s", expected, markdown)
		}
	}
	if strings.Contains(markdown, "do not export") {
		t.Errorf("script content leaked into the Markdown:\n%s", markdown)
	}

	entries, err := os.ReadDir(assetsDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("assets = %v, err = %v", entries, err)
	}

	assertCountsMatch(t, result.Report.Counts, result.Markdown)
	assertImagesResolve(t, result.Markdown, outputPath)
}

func TestConvertHTMLKeepsSpacesAroundInlineMarks(t *testing.T) {
	dir := t.TempDir()
	htmlPath := filepath.Join(dir, "spaces.html")
	content := `<html><body><p>Before <strong>Bold</strong> and <em>italic</em> and <code>x</code> after.</p></body></html>`
	if err := os.WriteFile(htmlPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write html: %v", err)
	}

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: filepath.Join(dir, "spaces.md"),
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	want := "Before **Bold** and *italic* and `x` after."
	if !strings.Contains(string(result.Markdown), want) {
		t.Errorf("markdown = %q, want it to contain %q", result.Markdown, want)
	}
}

func TestCollapseInlineSpace(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: " and ", want: " and "},
		{in: " ", want: " "},
		{in: "\n\t", want: " "},
		{in: "Hello", want: "Hello"},
		{in: "a  b", want: "a b"},
		{in: " a ", want: " a "},
		{in: "", want: ""},
	}

	for _, test := range tests {
		if got := collapseInlineSpace(test.in); got != test.want {
			t.Errorf("collapseInlineSpace(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestConvertHTMLSetextFrontMatterAndHTMLTable(t *testing.T) {
	htmlPath, dir := writeHTMLFixture(t)
	outputPath := filepath.Join(dir, "page.md")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: outputPath,
		Options: MarkdownOptions{
			HeadingStyle: "setext",
			TableStyle:   "html",
			FrontMatter:  true,
		},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	markdown := string(result.Markdown)
	if !strings.HasPrefix(markdown, "---\ntitle: \"Sample page\"\nsource: \"page.html\"\n\n---\n\n") {
		t.Errorf("front matter missing or wrong:\n%s", markdown)
	}
	if !strings.Contains(markdown, "Document title\n==============") {
		t.Errorf("setext heading missing:\n%s", markdown)
	}
	if !strings.Contains(markdown, "<table>") || !strings.Contains(markdown, "<th>Metric</th>") {
		t.Errorf("HTML table missing:\n%s", markdown)
	}
	if result.Report.Counts.Tables != 1 {
		t.Errorf("tables = %d, want 1", result.Report.Counts.Tables)
	}

	assertCountsMatch(t, result.Report.Counts, result.Markdown)
}

func TestConvertHTMLDedupesIdenticalImages(t *testing.T) {
	dir := t.TempDir()
	pixel := readFile(t, filepath.Join("..", "..", "document", "testdata", "pixel.png"))
	html := `<html><body><p><img src="pixel.png" alt="one"></p><p><img src="pixel.png" alt="two"></p></body></html>`
	htmlPath := filepath.Join(dir, "page.html")
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		t.Fatalf("write html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pixel.png"), pixel, 0o644); err != nil {
		t.Fatalf("write pixel: %v", err)
	}

	outputPath := filepath.Join(dir, "page.md")
	assetsDir := filepath.Join(dir, "page_assets")
	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: outputPath,
		AssetsDir:  assetsDir,
		Options:    MarkdownOptions{ExtractImages: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("asset files = %d, want 1 deduped file", len(entries))
	}
	if result.Report.Counts.Images != 2 {
		t.Errorf("images = %d, want two references", result.Report.Counts.Images)
	}
	if result.Report.ImagesWritten != 1 {
		t.Errorf("imagesWritten = %d, want 1", result.Report.ImagesWritten)
	}
}

func TestConvertHTMLAssetLimit(t *testing.T) {
	htmlPath, dir := writeHTMLFixture(t)

	original := assetByteLimit
	assetByteLimit = 8
	defer func() { assetByteLimit = original }()

	_, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: filepath.Join(dir, "page.md"),
		AssetsDir:  filepath.Join(dir, "page_assets"),
		Options:    MarkdownOptions{ExtractImages: true},
	})
	if convErr == nil || convErr.Code != MarkdownCodeAssetLimit {
		t.Fatalf("error = %+v, want %s", convErr, MarkdownCodeAssetLimit)
	}
}

func TestConvertHTMLDropsRemoteImage(t *testing.T) {
	htmlPath, dir := writeHTMLFixture(t)
	remote := `<html><body><p><img src="https://example.com/a.png" alt="remote"></p></body></html>`
	if err := os.WriteFile(htmlPath, []byte(remote), 0o644); err != nil {
		t.Fatalf("write html: %v", err)
	}

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: filepath.Join(dir, "page.md"),
		Options:    MarkdownOptions{ExtractImages: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}
	if result.Report.Counts.Images != 0 {
		t.Errorf("images = %d, want 0", result.Report.Counts.Images)
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), "remote image") {
		t.Errorf("warnings = %v, want a remote image warning", result.Report.Warnings)
	}
}

// buildEPUB writes a small EPUB whose spine order differs from the archive
// order, plus one broken spine entry.
func buildEPUB(t *testing.T) string {
	t.Helper()

	pixel := readFile(t, filepath.Join("..", "..", "document", "testdata", "pixel.png"))
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)

	write := func(name, content string) {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("mimetype", "application/epub+zip")
	write("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`)
	write("OEBPS/content.opf", `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Spine Book</dc:title></metadata>
  <manifest>
    <item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
    <item id="c2" href="text/c2.xhtml" media-type="application/xhtml+xml"/>
    <item id="img" href="images/pixel.png" media-type="image/png"/>
  </manifest>
  <spine>
    <itemref idref="c2"/>
    <itemref idref="missing"/>
    <itemref idref="c1"/>
  </spine>
</package>`)
	write("OEBPS/text/c2.xhtml", `<html><body><h1>Chapter Two</h1><p>Second in the spine.</p><p><img src="../images/pixel.png" alt="Pixel"/></p></body></html>`)
	write("OEBPS/c1.xhtml", `<html><body><h1>Chapter One</h1><p>Third in the spine.</p></body></html>`)

	image, err := archive.Create("OEBPS/images/pixel.png")
	if err != nil {
		t.Fatalf("create image: %v", err)
	}
	if _, err := image.Write(pixel); err != nil {
		t.Fatalf("write image: %v", err)
	}

	if err := archive.Close(); err != nil {
		t.Fatalf("close epub: %v", err)
	}

	path := filepath.Join(t.TempDir(), "book.epub")
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write epub: %v", err)
	}

	return path
}

func TestConvertEPUBFollowsSpineOrder(t *testing.T) {
	epubPath := buildEPUB(t)
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "book.md")
	assetsDir := filepath.Join(dir, "book_assets")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  epubPath,
		OutputPath: outputPath,
		AssetsDir:  assetsDir,
		Options:    MarkdownOptions{ExtractImages: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	markdown := string(result.Markdown)
	two := strings.Index(markdown, "Chapter Two")
	one := strings.Index(markdown, "Chapter One")
	if two < 0 || one < 0 || two > one {
		t.Fatalf("spine order not respected (two=%d, one=%d):\n%s", two, one, markdown)
	}
	if result.Report.Title != "Spine Book" {
		t.Errorf("title = %q", result.Report.Title)
	}
	if result.Report.Counts.Headings != 2 || result.Report.Counts.Images != 1 {
		t.Errorf("counts = %+v", result.Report.Counts)
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), `Spine item "missing"`) {
		t.Errorf("warnings = %v, want the broken spine warning", result.Report.Warnings)
	}

	assertCountsMatch(t, result.Report.Counts, result.Markdown)
	assertImagesResolve(t, result.Markdown, outputPath)
}

func TestConvertEPUBRejectsBrokenPackage(t *testing.T) {
	path := writeTempFile(t, "broken.epub", []byte("not a zip"))

	_, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  path,
		OutputPath: filepath.Join(t.TempDir(), "broken.md"),
	})
	if convErr == nil || convErr.Code != MarkdownCodeEPUBInvalid {
		t.Fatalf("error = %+v, want %s", convErr, MarkdownCodeEPUBInvalid)
	}
}

func textDocumentPDF(t *testing.T) []byte {
	t.Helper()

	doc := &document.Document{
		Version: document.CurrentVersion,
		Content: document.Node{Type: "doc", Content: []document.Node{{
			Type:    "paragraph",
			Content: []document.Node{{Type: "text", Text: "Hello PDF text layer"}},
		}}},
	}
	data, err := doc.PDF()
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}

	return data
}

func scannedPDF(t *testing.T) []byte {
	t.Helper()

	pixelPath := filepath.Join("..", "..", "document", "testdata", "pixel.png")
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.ImageOptions(pixelPath, 10, 10, 100, 0, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		t.Fatalf("render scanned pdf: %v", err)
	}

	return buffer.Bytes()
}

func TestConvertPDFTextLayer(t *testing.T) {
	requireBinary(t, "pdftotext")

	inputPath := writeTempFile(t, "text.pdf", textDocumentPDF(t))
	outputPath := filepath.Join(t.TempDir(), "text.md")
	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Options:    MarkdownOptions{},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	if result.Report.SourceFormat != MarkdownFormatPDF {
		t.Errorf("sourceFormat = %q", result.Report.SourceFormat)
	}
	if result.Report.Pages != 1 {
		t.Errorf("pages = %d, want 1", result.Report.Pages)
	}
	if !strings.Contains(string(result.Markdown), "Hello PDF text layer") {
		t.Errorf("markdown is missing the extracted text:\n%s", result.Markdown)
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), "best effort") {
		t.Errorf("warnings = %v, want the table warning", result.Report.Warnings)
	}

	assertCountsMatch(t, result.Report.Counts, result.Markdown)
}

func TestConvertPDFScannedRefusesOCRByDefault(t *testing.T) {
	requireBinary(t, "pdftotext")

	inputPath := writeTempFile(t, "scan.pdf", scannedPDF(t))
	_, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: filepath.Join(t.TempDir(), "scan.md"),
		Options:    MarkdownOptions{},
	})
	if convErr == nil || convErr.Code != MarkdownCodePDFNoTextLayer {
		t.Fatalf("error = %+v, want %s", convErr, MarkdownCodePDFNoTextLayer)
	}
	if !strings.Contains(convErr.Message, "ocrScannedPdf") {
		t.Errorf("message %q does not name the OCR option", convErr.Message)
	}
}

func TestConvertPDFOCRDependencyMissing(t *testing.T) {
	requireBinary(t, "pdftotext")

	inputPath := writeTempFile(t, "scan.pdf", scannedPDF(t))
	converter := &MarkdownConverter{
		OCRCapabilities: func(context.Context) pdfengine.OCRCapabilities {
			return pdfengine.OCRCapabilities{}
		},
	}

	_, convErr := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: filepath.Join(t.TempDir(), "scan.md"),
		Options:    MarkdownOptions{OCRScannedPDF: true},
	})
	if convErr == nil || convErr.Code != MarkdownCodeOCRDependency {
		t.Fatalf("error = %+v, want %s", convErr, MarkdownCodeOCRDependency)
	}
	if !strings.Contains(convErr.Message, "tesseract") {
		t.Errorf("message %q does not name tesseract", convErr.Message)
	}
}

// fakeOCRRunner answers pdftoppm and tesseract by writing the files the real
// binaries would write, and delegates pdftotext to the real binary.
type fakeOCRRunner struct {
	pages int
	text  string
}

func (r *fakeOCRRunner) Output(ctx context.Context, name string, args []string) ([]byte, error) {
	switch name {
	case "pdftoppm":
		prefix := args[len(args)-1]
		pixel, err := os.ReadFile(filepath.Join("..", "..", "document", "testdata", "pixel.png"))
		if err != nil {
			return nil, err
		}
		for page := 1; page <= r.pages; page++ {
			if err := os.WriteFile(fmt.Sprintf("%s-%d.png", prefix, page), pixel, 0o644); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case "tesseract":
		base := args[1]
		return nil, os.WriteFile(base+".txt", []byte(r.text), 0o644)
	default:
		command := exec.CommandContext(ctx, name, args...)
		return command.CombinedOutput()
	}
}

func TestConvertPDFOCRWithFakeRunner(t *testing.T) {
	requireBinary(t, "pdftotext")

	inputPath := writeTempFile(t, "scan.pdf", scannedPDF(t))
	converter := &MarkdownConverter{
		Runner:   &fakeOCRRunner{pages: 1, text: "Recognized heading\n"},
		LookPath: func(string) (string, error) { return "/fake", nil },
		OCRCapabilities: func(context.Context) pdfengine.OCRCapabilities {
			return pdfengine.OCRCapabilities{
				PDFToPPM:            true,
				Tesseract:           true,
				PDFToText:           true,
				Languages:           []string{"eng"},
				RecommendedLanguage: "eng",
			}
		},
	}

	result, convErr := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: filepath.Join(t.TempDir(), "scan.md"),
		Options:    MarkdownOptions{OCRScannedPDF: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}
	if !strings.Contains(string(result.Markdown), "Recognized heading") {
		t.Errorf("markdown is missing the OCR text:\n%s", result.Markdown)
	}
	if result.Report.OCRPages != 1 {
		t.Errorf("ocrPages = %d, want 1", result.Report.OCRPages)
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), "recognized, not extracted") {
		t.Errorf("warnings = %v, want the OCR warning", result.Report.Warnings)
	}
}

func ocrReady(t *testing.T) pdfengine.OCRCapabilities {
	t.Helper()

	capabilities := pdfengine.DetectCapabilities(context.Background(), nil)
	if !capabilities.PDFToPPM || !capabilities.Tesseract || !capabilities.PDFToText {
		t.Skip("pdftoppm, tesseract and pdftotext are required for a real OCR test")
	}
	if len(capabilities.Languages) == 0 {
		t.Skip("tesseract has no language data installed")
	}

	return capabilities
}

// textImagePNG draws large black text on white so tesseract can read it.
func textImagePNG(t *testing.T, text string) []byte {
	t.Helper()

	fontData, err := fonts.Read("NotoSans-Regular.ttf")
	if err != nil {
		t.Fatalf("read font: %v", err)
	}
	parsed, err := opentype.Parse(fontData)
	if err != nil {
		t.Fatalf("parse font: %v", err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 72, DPI: 72})
	if err != nil {
		t.Fatalf("new face: %v", err)
	}

	context := gg.NewContext(1400, 400)
	context.SetRGB(1, 1, 1)
	context.Clear()
	context.SetRGB(0, 0, 0)
	context.SetFontFace(face)
	context.DrawStringAnchored(text, 700, 200, 0.5, 0.5)

	var buffer bytes.Buffer
	if err := context.EncodePNG(&buffer); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	return buffer.Bytes()
}

func TestConvertPDFRealOCR(t *testing.T) {
	capabilities := ocrReady(t)
	requireBinary(t, "pdftoppm")

	imagePath := writeTempFile(t, "text.png", textImagePNG(t, "HELLO MARKDOWN"))
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.ImageOptions(imagePath, 10, 10, 190, 0, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	inputPath := writeTempFile(t, "scan.pdf", buffer.Bytes())

	converter := &MarkdownConverter{
		OCRCapabilities: func(context.Context) pdfengine.OCRCapabilities { return capabilities },
	}
	result, convErr := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: filepath.Join(t.TempDir(), "scan.md"),
		Options:    MarkdownOptions{OCRScannedPDF: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}
	if !strings.Contains(strings.ToUpper(string(result.Markdown)), "HELLO") {
		t.Errorf("the real OCR run did not find HELLO:\n%s", result.Markdown)
	}
}

func TestConvertTextPreservesUnicodeAndLiterals(t *testing.T) {
	content := "Primera línea: ñandú, café ☕.\n*not italic* and [not a link]\n\nSecond paragraph with 日本.\n"
	inputPath := writeTempFile(t, "notas.txt", []byte(content))
	outputPath := filepath.Join(t.TempDir(), "notas.md")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Options:    MarkdownOptions{FrontMatter: true},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	markdown := string(result.Markdown)
	for _, want := range []string{"ñandú", "café", "☕", "日本", `\*not italic\*`, `\[not a link\]`} {
		if !strings.Contains(markdown, want) {
			t.Errorf("markdown is missing %q:\n%s", want, markdown)
		}
	}
	if !strings.HasPrefix(markdown, "---\ntitle: \"notas\"\nsource: \"notas.txt\"\n\n---\n\n") {
		t.Errorf("front matter missing:\n%s", markdown)
	}
	if result.Report.Counts != (MarkdownCounts{}) {
		t.Errorf("counts = %+v, want an empty report", result.Report.Counts)
	}
	assertCountsMatch(t, result.Report.Counts, result.Markdown)
}

func TestConvertTextUTF16File(t *testing.T) {
	content := []byte{0xFF, 0xFE, 'H', 0x00, 'i', 0x00, ' ', 0x00, 'ñ', 0x00}
	inputPath := writeTempFile(t, "utf16.txt", content)

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  inputPath,
		OutputPath: filepath.Join(t.TempDir(), "utf16.md"),
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}
	if !strings.Contains(string(result.Markdown), "Hi ñ") {
		t.Errorf("markdown = %q", result.Markdown)
	}
	if !strings.Contains(strings.Join(result.Report.Warnings, " "), "UTF-16") {
		t.Errorf("warnings = %v, want a UTF-16 warning", result.Report.Warnings)
	}
}

func TestConvertInputValidation(t *testing.T) {
	converter := NewMarkdownConverter()
	dir := t.TempDir()

	unsupported := writeTempFile(t, "notes.rtf", []byte("hello"))
	if _, err := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  unsupported,
		OutputPath: filepath.Join(dir, "notes.md"),
	}); err == nil || err.Code != MarkdownCodeInputUnsupported {
		t.Errorf("unsupported error = %+v", err)
	}

	if _, err := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  filepath.Join(dir, "missing.txt"),
		OutputPath: filepath.Join(dir, "missing.md"),
	}); err == nil || err.Code != MarkdownCodeInputNotFound {
		t.Errorf("missing error = %+v", err)
	}

	txt := writeTempFile(t, "ok.txt", []byte("hello"))
	if _, err := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  txt,
		OutputPath: filepath.Join(dir, "ok.txt"),
	}); err == nil || err.Code != MarkdownCodeOutputInvalid {
		t.Errorf("collision error = %+v", err)
	}
	if _, err := converter.Convert(context.Background(), MarkdownRequest{
		InputPath:  txt,
		OutputPath: filepath.Join(dir, "ok.pdf"),
	}); err == nil || err.Code != MarkdownCodeOutputInvalid {
		t.Errorf("extension error = %+v", err)
	}
}

func TestConvertInputTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.html")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := file.Truncate(MaxInputBytes + 1); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	_ = file.Close()

	_, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  path,
		OutputPath: filepath.Join(t.TempDir(), "huge.md"),
	})
	if convErr == nil || convErr.Code != MarkdownCodeInputTooLarge {
		t.Fatalf("error = %+v, want %s", convErr, MarkdownCodeInputTooLarge)
	}
}

func TestConvertWritesReportSidecar(t *testing.T) {
	htmlPath, dir := writeHTMLFixture(t)
	reportPath := filepath.Join(dir, "page.report.json")

	result, convErr := NewMarkdownConverter().Convert(context.Background(), MarkdownRequest{
		InputPath:  htmlPath,
		OutputPath: filepath.Join(dir, "page.md"),
		ReportPath: reportPath,
		Options:    MarkdownOptions{},
	})
	if convErr != nil {
		t.Fatalf("convert: %v", convErr)
	}

	var decoded MarkdownReport
	if err := json.Unmarshal(readFile(t, reportPath), &decoded); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if decoded.SourceFormat != MarkdownFormatHTML || decoded.Counts != result.Report.Counts {
		t.Errorf("report = %+v, want %+v", decoded, result.Report)
	}
	if decoded.Warnings == nil {
		t.Error("report warnings should be an empty array, not null")
	}
}

func TestPDFTextToMarkdownBuildsTables(t *testing.T) {
	text := "Metric    Value\nRevenue   12\nCost      4\n\nA normal sentence that wraps\nonto a second line.\n"
	markdown, warnings := pdfTextToMarkdown(text)

	if !strings.Contains(markdown, "| Metric | Value |") {
		t.Errorf("table missing:\n%s", markdown)
	}
	if !strings.Contains(markdown, "A normal sentence that wraps onto a second line.") {
		t.Errorf("paragraph not joined:\n%s", markdown)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestPDFTextToMarkdownWarnsOnColumns(t *testing.T) {
	text := "Left one    Right one\nLeft two    Right two\nLeft three  Right three\nLeft four   Right four\nLeft five   Right five\nLeft six    Right six\n"
	_, warnings := pdfTextToMarkdown(text)

	if !strings.Contains(strings.Join(warnings, " "), "columns") {
		t.Errorf("warnings = %v, want a column warning", warnings)
	}
}

func TestApplySetextHeadingsSkipsCode(t *testing.T) {
	source := []byte("## Title\n\n```sh\n# not a heading\n```\n\n# Another\n")
	output := string(applySetextHeadings(source))

	if !strings.Contains(output, "Title\n-----") {
		t.Errorf("level 2 setext missing:\n%s", output)
	}
	if !strings.Contains(output, "# not a heading") || strings.Contains(output, "not a heading\n=======") {
		t.Errorf("code fence content changed:\n%s", output)
	}
	if !strings.Contains(output, "Another\n=======") {
		t.Errorf("level 1 setext missing:\n%s", output)
	}
}
