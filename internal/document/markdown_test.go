package document

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var updateGolden = flag.Bool("update", false, "update golden files")

// goldenDir is resolved once, from the package directory, so a test that changes
// its working directory to a temporary asset directory can still read goldens.
var goldenDir = func() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return filepath.Join(dir, "testdata")
}()

func TestMarkdownGolden(t *testing.T) {
	tests := []struct {
		name   string
		doc    *Document
		assets bool
	}{
		{
			name: "headings_and_marks",
			doc: emptyDoc(
				heading(1, "Overview"),
				heading(2, "Details"),
				heading(3, "Fine print"),
				para(
					txt("Bold", Mark{Type: "bold"}), txt(" and "),
					txt("italic", Mark{Type: "italic"}), txt(" and "),
					txt("strike", Mark{Type: "strike"}), txt(" and "),
					txt("underline", Mark{Type: "underline"}), txt(" and "),
					txt("inline code", Mark{Type: "code"}), txt("."),
				),
				para(
					txt("Highlighted", Mark{Type: "highlight", Attrs: map[string]any{"color": "#fff3a3"}}),
					txt(" and "),
					txt("colored", Mark{Type: "textStyle", Attrs: map[string]any{"color": "#c0392b"}}),
					txt(" text keeps its words."),
				),
				para(
					txt("See "),
					txt("the docs", Mark{Type: "link", Attrs: map[string]any{"href": "https://example.com/docs"}}),
					txt("."),
				),
				para(txt("Backtick code: "), txt("a`b", Mark{Type: "code"})),
				para(txt("Padded code: "), txt("`x`", Mark{Type: "code"})),
				para(txt("Bold and italic together: "), txt("both", Mark{Type: "italic"}, Mark{Type: "bold"})),
			),
		},
		{
			name: "lists",
			doc: emptyDoc(
				para(txt("Bullets:")),
				bulletList(
					listItem(para(txt("one"))),
					listItem(
						para(txt("two")),
						orderedList(3,
							listItem(para(txt("nested a"))),
							listItem(para(txt("nested b"))),
						),
					),
				),
				orderedList(3,
					listItem(para(txt("third"))),
					listItem(para(txt("fourth"))),
				),
				taskList(
					taskItem(true, para(txt("done"))),
					taskItem(false, para(txt("pending"))),
				),
				bulletList(
					listItem(para(txt("first paragraph")), para(txt("second paragraph"))),
					listItem(para(txt("wrapped"), Node{Type: "hardBreak"}, txt("line"))),
				),
			),
		},
		{
			name: "blockquote",
			doc: emptyDoc(
				Node{Type: "blockquote", Content: []Node{
					para(txt("First quoted paragraph.")),
					para(txt("Second quoted paragraph.")),
					Node{Type: "blockquote", Content: []Node{para(txt("Inner quote."))}},
				}},
			),
		},
		{
			name: "code_block",
			doc: emptyDoc(
				para(txt("Go:")),
				Node{
					Type:    "codeBlock",
					Attrs:   map[string]any{"language": "go"},
					Content: []Node{txt("package main\n\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n")},
				},
				para(txt("Plain:")),
				Node{Type: "codeBlock", Content: []Node{txt("a ``` fence inside")}},
			),
		},
		{
			name: "table",
			doc: emptyDoc(
				Node{Type: "table", Content: []Node{
					row(
						cell("tableHeader", map[string]any{"alignment": "left"}, para(txt("Name"))),
						cell("tableHeader", map[string]any{"alignment": "center"}, para(txt("Notes"))),
						cell("tableHeader", map[string]any{"alignment": "right"}, para(txt("Qty"))),
					),
					row(
						cell("tableCell", nil, para(txt("Widget | deluxe"))),
						cell("tableCell", map[string]any{"colspan": 2}, para(txt("spans"))),
					),
					row(
						cell("tableCell", map[string]any{"rowspan": 2}, para(txt("Tall"))),
						cell("tableCell", nil, para(txt("one"))),
						cell("tableCell", nil, para(txt("two"))),
					),
					row(
						cell("tableCell", nil, para(txt("three"))),
						cell("tableCell", nil, para(txt("four"))),
					),
					row(
						cell("tableCell", map[string]any{"colspan": 2}, para(txt("merged"))),
						cell("tableCell", nil, para(txt("z"))),
					),
				}},
			),
		},
		{
			name: "images_inline",
			doc: emptyDoc(
				para(txt("Inline assets:")),
				Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "Blue square"}},
				Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL}},
				Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "Alt [with] brackets\nand a line break"}},
			),
		},
		{
			name:   "images_assets",
			assets: true,
			doc: emptyDoc(
				para(txt("Written to disk:")),
				Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "Blue square"}},
				Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL}},
			),
		},
		{
			name: "hard_breaks",
			doc: emptyDoc(
				para(
					txt("Line one"),
					Node{Type: "hardBreak"},
					txt("Line two"),
					Node{Type: "hardBreak"},
					txt("Line three"),
				),
			),
		},
		{
			name: "escaping",
			doc: emptyDoc(
				para(txt("Backslash \\ backtick ` star * underscore _ brackets [ ] tilde ~.")),
				para(txt("HTML <b>start</b> and math 5 < 6 and a < b.")),
				para(txt("# not a heading")),
				para(txt("1. not a list")),
				para(txt("- not a bullet")),
				para(txt("> not a quote")),
				para(txt("---")),
				para(txt("===")),
				para(txt("Above"), Node{Type: "hardBreak"}, txt("---")),
				para(txt("  indented start")),
				para(
					txt("Escaped link "),
					txt("[label]", Mark{Type: "link", Attrs: map[string]any{"href": "https://example.com/a_(b)"}}),
				),
				Node{Type: "table", Content: []Node{
					row(
						cell("tableHeader", nil, para(txt("A | B"))),
						cell("tableHeader", nil, para(txt("C"))),
					),
					row(
						cell("tableCell", nil, para(txt("x | y"))),
						cell("tableCell", nil, para(txt("z"))),
					),
				}},
			),
		},
		{
			name: "structure",
			doc: emptyDoc(
				para(txt("Above the rule.")),
				Node{Type: "horizontalRule"},
				para(txt("Before the break.")),
				Node{Type: "pageBreak"},
				para(txt("After the break.")),
				para(),
				Node{Type: "blockquote"},
				bulletList(listItem(para())),
			),
		},
		{
			name: "section_numbering",
			doc: withSectionNumbering(emptyDoc(
				heading(1, "Introduction"),
				heading(2, "Background"),
				heading(3, "History"),
				heading(3, "Scope"),
				heading(2, "Goals"),
				para(txt("Body text.")),
				heading(1, "Method"),
				heading(2, "Data"),
				heading(3, "Sources"),
			)),
		},
		{
			name: "footnotes",
			doc: emptyDoc(
				heading(1, "Footnotes"),
				Node{Type: "heading", Attrs: map[string]any{"level": 2}, Content: []Node{
					txt("Note in a heading"), txt(" here", footnote("Heading note.")),
				}},
				para(
					txt("First reference"), txt(" note", footnote("Third note.")),
					txt(" and a second"), txt(" note", footnote("First note.")),
					txt(" and a third"), txt(" note", footnote("Second note.")),
					txt(" plus a repeat"), txt(" again", footnote("First note.")),
					txt("."),
				),
				para(
					txt("Bold note: "),
					txt("bold", Mark{Type: "bold"}, footnote("Uses *stars* and [brackets].")),
				),
			),
		},
		{
			name: "named_styles",
			doc: emptyDoc(
				styledParagraph("lead", txt("A lead paragraph keeps its words.")),
				styledParagraph("normal", txt("A normal paragraph.")),
				styledParagraph("caption", txt("Figure 1: A caption.")),
				styledParagraph("caption", txt("Costs * rise and [brackets] stay.")),
				styledParagraph("lead", txt("Second lead with "), txt("bold", Mark{Type: "bold"}), txt(" inside.")),
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := MarkdownOptions{}
			if tt.assets {
				t.Chdir(t.TempDir())
				opts.AssetsDir = "assets"
			}

			got, err := tt.doc.Markdown(opts)
			if err != nil {
				t.Fatalf("markdown export: %v", err)
			}

			assertNoUnexpectedWhitespace(t, got)
			assertGolden(t, tt.name+".md", got)
		})
	}
}

func withSectionNumbering(doc *Document) *Document {
	doc.Settings.SectionNumbering = true
	return doc
}

func footnote(text string) Mark {
	return Mark{Type: "footnote", Attrs: map[string]any{"text": text}}
}

func styledParagraph(style string, children ...Node) Node {
	return Node{Type: "paragraph", Attrs: map[string]any{"style": style}, Content: children}
}

func TestMarkdownImageAssets(t *testing.T) {
	assetsDir := filepath.Join(t.TempDir(), "assets")
	doc := emptyDoc(
		Node{Type: "image", Attrs: map[string]any{"src": "data:image/png;base64,YQ==", "alt": "PNG"}},
		Node{Type: "image", Attrs: map[string]any{"src": "data:image/jpeg;base64,Yg==", "alt": "JPEG"}},
		Node{Type: "image", Attrs: map[string]any{"src": "data:image/gif;base64,Yw==", "alt": "GIF"}},
		Node{Type: "image", Attrs: map[string]any{"src": "data:image/webp;base64,ZA==", "alt": "WebP"}},
	)

	output, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}

	wantFiles := []struct {
		name    string
		content string
	}{
		{name: "image-1.png", content: "a"},
		{name: "image-2.jpg", content: "b"},
		{name: "image-3.gif", content: "c"},
		{name: "image-4.webp", content: "d"},
	}
	for _, want := range wantFiles {
		path := filepath.Join(assetsDir, want.name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", want.name, err)
		}
		if string(data) != want.content {
			t.Errorf("%s = %q, want %q", want.name, data, want.content)
		}
	}

	for _, want := range []string{
		"![PNG](assets/image-1.png)",
		"![JPEG](assets/image-2.jpg)",
		"![GIF](assets/image-3.gif)",
		"![WebP](assets/image-4.webp)",
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("markdown is missing %q:\n%s", want, output)
		}
	}

	// Exporting again rewrites the same names with the same bytes.
	second, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir})
	if err != nil {
		t.Fatalf("second markdown export: %v", err)
	}
	if !bytes.Equal(output, second) {
		t.Errorf("second export differs from the first")
	}
}

func TestMarkdownImageAssetsWriteExactBytes(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "pixel.png"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	assetsDir := filepath.Join(t.TempDir(), "assets")
	doc := emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "Blue square"}})
	if _, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir}); err != nil {
		t.Fatalf("markdown export: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(assetsDir, "image-1.png"))
	if err != nil {
		t.Fatalf("read written image: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("written image differs from testdata/pixel.png")
	}
}

func TestMarkdownKeepsDataURLWithoutAssetsDir(t *testing.T) {
	doc := emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "Blue square"}})
	output, err := doc.Markdown(MarkdownOptions{})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}
	if !strings.Contains(string(output), pixelDataURL) {
		t.Errorf("markdown does not keep the data URL inline:\n%s", output)
	}
}

func TestMarkdownDropsColourOnlyMarks(t *testing.T) {
	doc := emptyDoc(para(
		txt("tinted", Mark{Type: "textStyle", Attrs: map[string]any{"color": "#c0392b"}}),
		txt(" and "),
		txt("marked", Mark{Type: "highlight", Attrs: map[string]any{"color": "#fff3a3"}}),
	))

	output, err := doc.Markdown(MarkdownOptions{})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}
	if got := strings.TrimSpace(string(output)); got != "tinted and marked" {
		t.Errorf("markdown = %q, want the plain text", got)
	}
}

func TestMarkdownEmptyDocument(t *testing.T) {
	output, err := emptyDoc().Markdown(MarkdownOptions{})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}
	if len(output) != 0 {
		t.Errorf("empty document exported %q, want no bytes", output)
	}
}

func TestMarkdownRejectsInvalidDocument(t *testing.T) {
	doc := emptyDoc(Node{Type: "mystery"})
	if _, err := doc.Markdown(MarkdownOptions{}); err == nil {
		t.Fatal("expected a validation error, got nil")
	} else if !strings.Contains(err.Error(), `unsupported node type "mystery"`) {
		t.Fatalf("error = %q", err)
	}
}

func TestMarkdownIsDeterministic(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	first, err := doc.Markdown(MarkdownOptions{})
	if err != nil {
		t.Fatalf("first export: %v", err)
	}
	second, err := doc.Markdown(MarkdownOptions{})
	if err != nil {
		t.Fatalf("second export: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("two exports of the same document differ")
	}

	assetsDir := filepath.Join(t.TempDir(), "assets")
	firstAssets, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir})
	if err != nil {
		t.Fatalf("first asset export: %v", err)
	}
	secondAssets, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir})
	if err != nil {
		t.Fatalf("second asset export: %v", err)
	}
	if !bytes.Equal(firstAssets, secondAssets) {
		t.Fatal("two asset exports of the same document differ")
	}
}

func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()

	path := filepath.Join(goldenDir, name)
	if *updateGolden {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", name, err)
		}
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run `go test ./internal/document -update`)", name, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("golden mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, want, got)
	}
}

// assertNoUnexpectedWhitespace enforces the exporter contract: no line ends in
// whitespace, except the two spaces that encode a hard break.
func assertNoUnexpectedWhitespace(t *testing.T, output []byte) {
	t.Helper()

	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	for index, line := range lines {
		if !strings.HasSuffix(line, " ") {
			if strings.HasSuffix(line, "\t") {
				t.Errorf("line %d ends in a tab: %q", index+1, line)
			}
			continue
		}

		trimmed := strings.TrimRight(line, " ")
		switch trailing := len(line) - len(trimmed); trailing {
		case 2:
			// A hard break.
		default:
			t.Errorf("line %d ends in %d spaces, want 2 for a hard break: %q", index+1, trailing, line)
		}
	}
}

func TestMarkdownContentHashAssetsDedupe(t *testing.T) {
	assetsDir := filepath.Join(t.TempDir(), "assets")
	doc := emptyDoc(
		Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "first"}},
		para(txt("Between the images.")),
		Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "alt": "second"}},
	)

	output, err := doc.Markdown(MarkdownOptions{AssetsDir: assetsDir, ContentHashNames: true})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}

	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("read assets dir: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, len(entries))
		for index, entry := range entries {
			names[index] = entry.Name()
		}
		t.Fatalf("asset files = %v, want exactly one deduped file", names)
	}
	name := entries[0].Name()
	if !regexpMarkdownHashAsset.MatchString(name) {
		t.Errorf("asset name %q is not image-<hash>.<ext>", name)
	}
	if strings.Count(string(output), "assets/"+name) != 2 {
		t.Errorf("both images should point at assets/%s:\n%s", name, output)
	}
}

var regexpMarkdownHashAsset = regexp.MustCompile(`^image-[0-9a-f]{12}\.(png|jpg|gif|webp)$`)

func TestMarkdownHTMLTableKeepsMergedCells(t *testing.T) {
	doc := emptyDoc(
		tableWithCells(
			row(
				cell("tableHeader", nil, para(txt("Metric"))),
				cell("tableHeader", map[string]any{"alignment": "right"}, para(txt("Value"))),
			),
			row(
				cell("tableCell", map[string]any{"rowspan": 2}, para(txt("Revenue"))),
				cell("tableCell", map[string]any{"alignment": "right"}, para(txt("Bold", Mark{Type: "bold"}))),
			),
			row(
				cell("tableCell", map[string]any{"colspan": 2}, para(txt("Total"))),
			),
		),
	)

	output, err := doc.Markdown(MarkdownOptions{TableStyle: MarkdownTableStyleHTML})
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}

	text := string(output)
	for _, want := range []string{
		"<table>",
		"<thead>",
		`<th>Metric</th>`,
		`<th align="right">Value</th>`,
		`<td rowspan="2">Revenue</td>`,
		`<td align="right"><strong>Bold</strong></td>`,
		`<td colspan="2">Total</td>`,
		"</table>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("HTML table is missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "| Metric |") {
		t.Errorf("HTML table style still emitted a pipe table:\n%s", text)
	}
}

func TestMarkdownPipeStyleIsDefault(t *testing.T) {
	doc := emptyDoc(tableWithCells(
		row(cell("tableHeader", nil, para(txt("A"))), cell("tableHeader", nil, para(txt("B")))),
		row(cell("tableCell", nil, para(txt("1"))), cell("tableCell", nil, para(txt("2")))),
	))

	for _, style := range []string{"", "pipe"} {
		output, err := doc.Markdown(MarkdownOptions{TableStyle: style})
		if err != nil {
			t.Fatalf("markdown export (%q): %v", style, err)
		}
		if !strings.Contains(string(output), "| A | B |") {
			t.Errorf("style %q did not emit a pipe table:\n%s", style, output)
		}
	}
}
