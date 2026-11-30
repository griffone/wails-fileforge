package document

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func requirePDFTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func runPDFTool(t *testing.T, name string, args ...string) string {
	t.Helper()
	command := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, stderr.String())
	}
	return stdout.String()
}

func writePDF(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "document.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	return path
}

func pdfInfoPages(t *testing.T, path string) int {
	t.Helper()
	output := runPDFTool(t, "pdfinfo", path)
	match := regexp.MustCompile(`(?m)^Pages:\s+(\d+)`).FindStringSubmatch(output)
	if match == nil {
		t.Fatalf("pdfinfo output has no page count:\n%s", output)
	}
	pages, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatalf("parse page count: %v", err)
	}
	return pages
}

func pdfInfoPageSize(t *testing.T, path string) (float64, float64) {
	t.Helper()
	output := runPDFTool(t, "pdfinfo", path)
	match := regexp.MustCompile(`Page size:\s+([0-9.]+) x ([0-9.]+) pts`).FindStringSubmatch(output)
	if match == nil {
		t.Fatalf("pdfinfo output has no page size:\n%s", output)
	}
	width, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		t.Fatalf("parse page width: %v", err)
	}
	height, err := strconv.ParseFloat(match[2], 64)
	if err != nil {
		t.Fatalf("parse page height: %v", err)
	}
	return width, height
}

func pdfText(t *testing.T, path string, extra ...string) string {
	t.Helper()
	args := append(append([]string{}, extra...), "-layout", path, "-")
	return runPDFTool(t, "pdftotext", args...)
}

func pdfPageText(t *testing.T, path string, page int) string {
	t.Helper()
	return pdfText(t, path, "-f", strconv.Itoa(page), "-l", strconv.Itoa(page))
}

func assertPDFContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("extracted text is missing %q", want)
		}
	}
}

func assertFontEmbedded(t *testing.T, fonts, needle string) {
	t.Helper()
	for _, line := range strings.Split(fonts, "\n") {
		if !strings.Contains(strings.ToLower(line), strings.ToLower(needle)) {
			continue
		}
		fields := strings.Fields(line)
		// pdffonts ends every row with: emb sub uni object ID.
		if len(fields) >= 5 && strings.EqualFold(fields[len(fields)-5], "yes") {
			return
		}
	}
	t.Errorf("pdffonts does not report %s as an embedded font:\n%s", needle, fonts)
}

func fixtureDocument(t *testing.T) *Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	document, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return document
}

func TestPDFFullFixture(t *testing.T) {
	document := fixtureDocument(t)

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("output does not start with %%PDF: %q", data[:min(len(data), 8)])
	}

	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	path := writePDF(t, data)

	// The fixture forces a page break after its horizontal rule, so the rich
	// content is expected to occupy at least two pages.
	pages := pdfInfoPages(t, path)
	if pages < 2 {
		t.Errorf("page count = %d, want at least 2 (the fixture has a page break)", pages)
	}

	width, height := pdfInfoPageSize(t, path)
	if !near(width, 792, 2) || !near(height, 612, 2) {
		t.Errorf("page size = %.2f x %.2f pts, want Letter landscape 792 x 612", width, height)
	}

	text := pdfText(t, path)
	assertPDFContains(t, text,
		"Quarterly report",
		"Bold",
		"italic",
		"underline",
		"strike",
		"highlighted",
		"colored",
		"link",
		"after the break",
		"First bullet",
		"Second bullet",
		"Nested one",
		"•",
		"3.",
		"Third step",
		"Fourth step",
		"[x]",
		"Done",
		"Pending",
		"Quoted first paragraph.",
		"Quoted second paragraph.",
		"fmt.Println",
		"Metric",
		"Revenue",
		"Total",
	)

	requirePDFTool(t, "pdffonts")
	fonts := runPDFTool(t, "pdffonts", path)
	assertFontEmbedded(t, fonts, "notoserif")
}

// TestPDFFullFixtureA4 fits the full fixture content on one A4 page. The
// committed fixture forces a page break, so the break is dropped here; every
// other block is kept to prove the layout handles the whole document.
func TestPDFFullFixtureA4(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := fixtureDocument(t)
	document.Settings.PageSize = "a4"
	document.Settings.Orientation = "portrait"
	document.Settings.FontFamily = "sans"
	document.Settings.FontSizePT = 11
	document.Settings.LineHeight = 1.5
	document.Settings.MarginsMM = DefaultMargins

	content := make([]Node, 0, len(document.Content.Content))
	for _, node := range document.Content.Content {
		if node.Type == "pageBreak" {
			continue
		}
		content = append(content, node)
	}
	document.Content.Content = content

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	if pages := pdfInfoPages(t, path); pages != 1 {
		t.Errorf("page count = %d, want 1", pages)
	}
	width, height := pdfInfoPageSize(t, path)
	if !near(width, 595.276, 2) || !near(height, 841.89, 2) {
		t.Errorf("page size = %.2f x %.2f pts, want A4 595.28 x 841.89", width, height)
	}

	assertPDFContains(t, pdfText(t, path), "Quarterly report", "First bullet", "fmt.Println", "Revenue", "Total")
}

func TestPDFLongDocumentPaginates(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	paragraphs := make([]Node, 0, 100)
	for index := 1; index <= 100; index++ {
		paragraphs = append(paragraphs, para(txt(fmt.Sprintf(
			"Paragraph %d carries enough words to exercise wrapping and page breaks across the whole document body.", index))))
	}

	document := emptyDoc(paragraphs...)
	document.Settings.Title = "Long document"
	document.Settings.HeaderText = "Long document"
	document.Settings.FooterText = "Page {page} of {pages}"

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	pages := pdfInfoPages(t, path)
	if pages < 2 {
		t.Fatalf("page count = %d, want at least 2", pages)
	}

	text := pdfText(t, path)
	if strings.Contains(text, "{pages}") || strings.Contains(text, "{page}") {
		t.Error("literal placeholders leaked into the extracted text")
	}
	if !regexp.MustCompile(`Page 2 of ` + strconv.Itoa(pages)).MatchString(text) {
		t.Errorf("page 2 footer does not contain real page numbers (want Page 2 of %d)", pages)
	}
}

func TestPDFLetterLandscapePageSize(t *testing.T) {
	requirePDFTool(t, "pdfinfo")

	document := emptyDoc(para(txt("Landscape body")))
	document.Settings.PageSize = "letter"
	document.Settings.Orientation = "landscape"

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	width, height := pdfInfoPageSize(t, writePDF(t, data))
	if !near(width, 792, 2) || !near(height, 612, 2) {
		t.Errorf("page size = %.2f x %.2f pts, want 792 x 612", width, height)
	}
}

func TestPDFUnicodeRoundTrip(t *testing.T) {
	requirePDFTool(t, "pdftotext")

	const text = "áéíóú ñ ü — « ¿? »"
	document := emptyDoc(para(txt(text)))

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	extracted := pdfText(t, writePDF(t, data))
	if !strings.Contains(extracted, text) {
		t.Errorf("extracted text does not round-trip %q:\n%s", text, extracted)
	}
}

func TestPDFRunFormatting(t *testing.T) {
	requirePDFTool(t, "pdftotext")
	requirePDFTool(t, "pdffonts")

	document := emptyDoc(para(
		txt("bold", Mark{Type: "bold"}),
		txt(" "),
		txt("italic", Mark{Type: "italic"}),
		txt(" "),
		txt("underline", Mark{Type: "underline"}),
		txt(" "),
		txt("strike", Mark{Type: "strike"}),
		txt(" "),
		txt("highlight", Mark{Type: "highlight", Attrs: map[string]any{"color": "#fff3a3"}}),
		txt(" "),
		txt("link", Mark{Type: "link", Attrs: map[string]any{"href": "https://example.com/docs"}}),
	))

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)
	assertPDFContains(t, pdfText(t, path), "bold", "italic", "underline", "strike", "highlight", "link")
	assertFontEmbedded(t, runPDFTool(t, "pdffonts", path), "notosans")
}

func TestPDFWordWrappingJustification(t *testing.T) {
	requirePDFTool(t, "pdftotext")

	long := strings.Repeat("word ", 120)
	document := emptyDoc(
		para(txt(long)),
		Node{Type: "paragraph", Attrs: map[string]any{"textAlign": "justify"}, Content: []Node{txt(long)}},
		Node{Type: "paragraph", Attrs: map[string]any{"textAlign": "center"}, Content: []Node{txt("centred line")}},
		Node{Type: "paragraph", Attrs: map[string]any{"textAlign": "right"}, Content: []Node{txt("right line")}},
	)

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	text := pdfText(t, writePDF(t, data))
	assertPDFContains(t, text, "word", "centred line", "right line")
}

func TestPDFFontFamilies(t *testing.T) {
	requirePDFTool(t, "pdftotext")
	requirePDFTool(t, "pdffonts")

	tests := []struct {
		name   string
		family string
		font   string
	}{
		{name: "serif", family: "serif", font: "notoserif"},
		{name: "mono", family: "mono", font: "notosansmono"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document := emptyDoc(
				heading(1, "Family "+tt.family),
				para(txt("The quick brown fox jumps over the lazy dog.")),
				Node{Type: "codeBlock", Content: []Node{txt("fmt.Println(\"family\")")}},
			)
			document.Settings.FontFamily = tt.family

			data, err := document.PDF()
			if err != nil {
				t.Fatalf("pdf export: %v", err)
			}
			path := writePDF(t, data)
			assertPDFContains(t, pdfText(t, path), "Family "+tt.family, "quick brown fox", "fmt.Println")
			assertFontEmbedded(t, runPDFTool(t, "pdffonts", path), tt.font)
		})
	}
}

func TestPDFImageDocument(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	imageURL := generatedPNGDataURL(t)

	textOnly := emptyDoc(para(txt("Image page body")))
	textData, err := textOnly.PDF()
	if err != nil {
		t.Fatalf("text pdf export: %v", err)
	}

	imageDoc := emptyDoc(
		para(txt("Image page body")),
		Node{Type: "image", Attrs: map[string]any{"src": imageURL, "alt": "Generated image", "width": 300}},
	)
	imageData, err := imageDoc.PDF()
	if err != nil {
		t.Fatalf("image pdf export: %v", err)
	}
	if len(imageData) <= len(textData) {
		t.Errorf("image pdf (%d bytes) is not larger than text pdf (%d bytes)", len(imageData), len(textData))
	}

	imagePath := writePDF(t, imageData)
	assertPDFContains(t, pdfText(t, imagePath), "Image page body")

	oversized := emptyDoc(
		para(txt("Image page body")),
		Node{Type: "image", Attrs: map[string]any{"src": imageURL, "width": 5000}},
	)
	oversizedData, err := oversized.PDF()
	if err != nil {
		t.Fatalf("oversized image pdf export: %v", err)
	}
	oversizedPath := writePDF(t, oversizedData)
	if pages := pdfInfoPages(t, oversizedPath); pages != 1 {
		t.Errorf("oversized image page count = %d, want 1", pages)
	}
	if pages := pdfInfoPages(t, imagePath); pages != 1 {
		t.Errorf("image page count = %d, want 1", pages)
	}
}

func generatedPNGDataURL(t *testing.T) string {
	t.Helper()

	canvas := image.NewRGBA(image.Rect(0, 0, 240, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 240; x++ {
			canvas.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8((x + y) / 2), A: 0xFF})
		}
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, canvas); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
}

func TestPDFTableSpansAndRepeatsHeader(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	rows := []Node{row(
		cell("tableHeader", nil, para(txt("Header Alpha"))),
		cell("tableHeader", nil, para(txt("Header Beta"))),
	)}
	rows = append(rows, row(
		cell("tableCell", map[string]any{"colspan": 2}, para(txt("Spanning intro"))),
	))
	for index := 0; index < 60; index++ {
		rows = append(rows, row(
			cell("tableCell", nil, para(txt(fmt.Sprintf("Row %d left", index)))),
			cell("tableCell", nil, para(txt(fmt.Sprintf("Row %d right", index)))),
		))
	}

	document := emptyDoc(tableWithCells(rows...))
	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	pages := pdfInfoPages(t, path)
	if pages < 2 {
		t.Fatalf("page count = %d, want at least 2", pages)
	}

	text := pdfText(t, path)
	assertPDFContains(t, text, "Header Alpha", "Header Beta", "Spanning intro", "Row 0 left", "Row 59 right")

	secondPage := pdfPageText(t, path, 2)
	if !strings.Contains(secondPage, "Header Alpha") || !strings.Contains(secondPage, "Header Beta") {
		t.Errorf("page 2 does not repeat the table header:\n%s", secondPage)
	}
}

func TestPDFBlockquoteAndNestedLists(t *testing.T) {
	requirePDFTool(t, "pdftotext")

	nested := bulletList(
		listItem(para(txt("Inner bullet"))),
	)
	document := emptyDoc(
		Node{Type: "blockquote", Content: []Node{
			para(txt("Quoted paragraph")),
			bulletList(listItem(para(txt("Outer bullet")), nested)),
			orderedList(4, listItem(para(txt("Ordered four")))),
		}},
		para(txt("After the quote")),
	)

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	text := pdfText(t, writePDF(t, data))
	assertPDFContains(t, text, "Quoted paragraph", "Outer bullet", "Inner bullet", "Ordered four", "After the quote")
}

func TestPDFWebPImage(t *testing.T) {
	requirePDFTool(t, "pdfinfo")

	// A 1x1 lossy WebP image; gofpdf cannot embed WebP, so the exporter has
	// to transcode it to PNG first.
	const webpDataURL = "data:image/webp;base64,UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA="

	document := emptyDoc(Node{Type: "image", Attrs: map[string]any{
		"src": webpDataURL,
		"alt": "Tiny webp",
	}})

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	if pages := pdfInfoPages(t, writePDF(t, data)); pages != 1 {
		t.Errorf("webp image page count = %d, want 1", pages)
	}
}

func TestPDFInvalidDocument(t *testing.T) {
	invalid := &Document{
		Version: CurrentVersion,
		Content: Node{Type: "doc", Content: []Node{
			{Type: "heading", Attrs: map[string]any{"level": 9}, Content: []Node{txt("Too deep")}},
		}},
	}

	data, err := invalid.PDF()
	if err == nil {
		t.Fatal("invalid document exported without an error")
	}
	if data != nil {
		t.Errorf("invalid document returned %d bytes, want none", len(data))
	}
}

func TestPDFEmptyDocument(t *testing.T) {
	data, err := emptyDoc().PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("empty document output does not start with %%PDF")
	}

	requirePDFTool(t, "pdfinfo")
	if pages := pdfInfoPages(t, writePDF(t, data)); pages != 1 {
		t.Errorf("empty document page count = %d, want 1", pages)
	}
}

func near(got, want, tolerance float64) bool {
	return got >= want-tolerance && got <= want+tolerance
}
