package document

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const pixelDataURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAG0lEQVR4nAAOAPH/BC+B9wAAAAIAAAAAAAADABNgAa5BR9ztAAAAAElFTkSuQmCC"

func TestParseFullTipTapFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	if doc.Version != CurrentVersion {
		t.Errorf("version = %d, want %d", doc.Version, CurrentVersion)
	}
	if doc.Settings.Title != "Quarterly report" {
		t.Errorf("title = %q", doc.Settings.Title)
	}
	if doc.Settings.PageSize != "letter" {
		t.Errorf("pageSize = %q, want letter", doc.Settings.PageSize)
	}
	if doc.Settings.Orientation != "landscape" {
		t.Errorf("orientation = %q, want landscape", doc.Settings.Orientation)
	}
	wantMargins := Margins{Top: 18, Right: 14, Bottom: 16, Left: 12}
	if doc.Settings.MarginsMM != wantMargins {
		t.Errorf("margins = %+v, want %+v", doc.Settings.MarginsMM, wantMargins)
	}
	if doc.Settings.FontFamily != "serif" {
		t.Errorf("fontFamily = %q, want serif", doc.Settings.FontFamily)
	}
	if doc.Settings.FontSizePT != 12 {
		t.Errorf("fontSizePT = %v, want 12", doc.Settings.FontSizePT)
	}
	if doc.Settings.LineHeight != 1.4 {
		t.Errorf("lineHeight = %v, want 1.4", doc.Settings.LineHeight)
	}
	if doc.Settings.FooterText != "Page {page} of {pages} - {title} - {date}" {
		t.Errorf("footerText = %q", doc.Settings.FooterText)
	}

	if doc.Content.Type != "doc" {
		t.Fatalf("root type = %q, want doc", doc.Content.Type)
	}

	nodes := map[string]int{}
	marks := map[string]int{}
	walkNodes(doc.Content, func(node Node) {
		nodes[node.Type]++
		for _, mark := range node.Marks {
			marks[mark.Type]++
		}
	})

	for nodeType := range supportedNodes {
		if nodes[nodeType] == 0 {
			t.Errorf("fixture is missing node type %q", nodeType)
		}
	}
	for markType := range supportedMarks {
		if marks[markType] == 0 {
			t.Errorf("fixture is missing mark type %q", markType)
		}
	}

	image := findNode(doc.Content, "image")
	if image == nil {
		t.Fatal("fixture is missing an image")
	}
	src, _, _ := stringAttr(image.Attrs, "src")
	if !strings.HasPrefix(src, "data:image/png;base64,") {
		t.Errorf("image src = %q, want a png data URL", src)
	}

	table := findNode(doc.Content, "table")
	if table == nil {
		t.Fatal("fixture is missing a table")
	}
	if got := rowspan(table.Content[1].Content[0]); got != 2 {
		t.Errorf("rowspan = %d, want 2", got)
	}
	merged := table.Content[3].Content[0]
	if got := colspan(merged); got != 2 {
		t.Errorf("colspan = %d, want 2", got)
	}
	if alignment, _, _ := stringAttr(merged.Attrs, "alignment"); alignment != "center" {
		t.Errorf("alignment = %q, want center", alignment)
	}
}

func TestParseRejectsUnknownFields(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{
			name: "unknown top level field",
			json: `{"version":1,"content":{"type":"doc"},"extra":true}`,
			want: `unknown field "extra"`,
		},
		{
			name: "unknown node field",
			json: `{"content":{"type":"doc","content":[{"type":"paragraph","foo":1}]}}`,
			want: `unknown field "foo"`,
		},
		{
			name: "unknown settings field",
			json: `{"content":{"type":"doc"},"settings":{"paper":"a4"}}`,
			want: `unknown field "paper"`,
		},
		{
			name: "trailing data",
			json: `{"content":{"type":"doc"}}{}`,
			want: "unexpected data after the document object",
		},
		{
			name: "empty input",
			json: ``,
			want: "parse json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.json))
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseNormalizesDefaults(t *testing.T) {
	doc, err := Parse([]byte(`{"content":{"type":"doc"}}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if doc.Version != CurrentVersion {
		t.Errorf("version = %d, want %d", doc.Version, CurrentVersion)
	}
	want := Settings{
		PageSize:    DefaultPageSize,
		Orientation: DefaultOrientation,
		MarginsMM:   DefaultMargins,
		FontFamily:  DefaultFontFamily,
		FontSizePT:  DefaultFontSizePT,
		LineHeight:  DefaultLineHeight,
		TableOfContents: TOCSettings{
			Title:    DefaultTOCTitle,
			MaxLevel: DefaultTOCMaxLevel,
		},
	}
	if doc.Settings != want {
		t.Errorf("settings = %+v, want %+v", doc.Settings, want)
	}
}

func TestValidateRejections(t *testing.T) {
	tests := []struct {
		name string
		doc  func() *Document
		want string
	}{
		{
			name: "unknown node type names the block",
			doc: func() *Document {
				return emptyDoc(para(Node{Type: "footnote", Content: []Node{txt("note")}}))
			},
			want: `block 1 (content[0].content[0]): unsupported node type "footnote"`,
		},
		{
			name: "unknown mark type",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "superscript"})))
			},
			want: `unsupported mark type "superscript"`,
		},
		{
			name: "heading level above three",
			doc: func() *Document {
				return emptyDoc(Node{Type: "heading", Attrs: map[string]any{"level": 4}, Content: []Node{txt("x")}})
			},
			want: "heading level 4 is not supported (use 1-3)",
		},
		{
			name: "heading level zero",
			doc: func() *Document {
				return emptyDoc(Node{Type: "heading", Attrs: map[string]any{"level": 0}, Content: []Node{txt("x")}})
			},
			want: "heading level 0 is not supported (use 1-3)",
		},
		{
			name: "heading without a level",
			doc: func() *Document {
				return emptyDoc(Node{Type: "heading", Content: []Node{txt("x")}})
			},
			want: "heading requires a level between 1 and 3",
		},
		{
			name: "heading level is not an integer",
			doc: func() *Document {
				return emptyDoc(Node{Type: "heading", Attrs: map[string]any{"level": 1.5}, Content: []Node{txt("x")}})
			},
			want: `heading attribute "level" must be an integer`,
		},
		{
			name: "table cell outside a row",
			doc: func() *Document {
				return emptyDoc(Node{Type: "tableCell", Content: []Node{para(txt("x"))}})
			},
			want: "a table cell must be inside a table row (table > tableRow > tableCell)",
		},
		{
			name: "table row outside a table",
			doc: func() *Document {
				return emptyDoc(Node{Type: "tableRow"})
			},
			want: "a table row must be inside a table (table > tableRow)",
		},
		{
			name: "text outside inline content",
			doc: func() *Document {
				return emptyDoc(Node{Type: "bulletList", Content: []Node{txt("x")}})
			},
			want: "text must be inside a paragraph, heading or table cell",
		},
		{
			name: "hard break outside inline content",
			doc: func() *Document {
				return emptyDoc(Node{Type: "blockquote", Content: []Node{{Type: "hardBreak"}}})
			},
			want: "a hard break must be inside a paragraph, heading or table cell",
		},
		{
			name: "block node inside a paragraph",
			doc: func() *Document {
				return emptyDoc(para(Node{Type: "bulletList"}))
			},
			want: `node type "bulletList" is not allowed inside "paragraph"`,
		},
		{
			name: "marks on a non-text node",
			doc: func() *Document {
				return emptyDoc(Node{Type: "paragraph", Marks: []Mark{{Type: "bold"}}})
			},
			want: `node type "paragraph" cannot carry marks`,
		},
		{
			name: "duplicate mark type",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "bold"}, Mark{Type: "bold"})))
			},
			want: `duplicate mark type "bold"`,
		},
		{
			name: "image with an unsupported mime",
			doc: func() *Document {
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": "data:image/svg+xml;base64,PHN2Zy8+"}})
			},
			want: `uses the unsupported image type "image/svg+xml"`,
		},
		{
			name: "image that is not a data URL",
			doc: func() *Document {
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": "https://example.com/a.png"}})
			},
			want: "must start with data:",
		},
		{
			name: "image with invalid base64",
			doc: func() *Document {
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": "data:image/png;base64,####"}})
			},
			want: "image src is not valid base64",
		},
		{
			name: "image without a source",
			doc: func() *Document {
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"alt": "x"}})
			},
			want: `image requires a "src" data URL`,
		},
		{
			name: "oversized image",
			doc: func() *Document {
				payload := base64.StdEncoding.EncodeToString(make([]byte, MaxImageBytes+1))
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": "data:image/png;base64," + payload}})
			},
			want: "above the 10485760 byte limit",
		},
		{
			name: "image width is negative",
			doc: func() *Document {
				return emptyDoc(Node{Type: "image", Attrs: map[string]any{"src": pixelDataURL, "width": -1}})
			},
			want: `image attribute "width" must be a positive number`,
		},
		{
			name: "nesting depth cap",
			doc: func() *Document {
				node := Node{Type: "paragraph", Content: []Node{txt("deep")}}
				for i := 0; i < MaxDepth+5; i++ {
					node = Node{Type: "blockquote", Content: []Node{node}}
				}
				return emptyDoc(node)
			},
			want: "nesting depth exceeds the limit of 50",
		},
		{
			name: "total text cap",
			doc: func() *Document {
				return emptyDoc(para(txt(strings.Repeat("a", MaxTextRunes+1))))
			},
			want: "total text exceeds the limit of 2000000 runes",
		},
		{
			name: "colspan below one",
			doc: func() *Document {
				return emptyDoc(tableWithCells(row(cell("tableCell", map[string]any{"colspan": 0}, para(txt("x"))))))
			},
			want: "cell colspan must be between 1 and 20, got 0",
		},
		{
			name: "colspan above twenty",
			doc: func() *Document {
				return emptyDoc(tableWithCells(row(cell("tableCell", map[string]any{"colspan": 21}, para(txt("x"))))))
			},
			want: "cell colspan must be between 1 and 20, got 21",
		},
		{
			name: "unsupported cell alignment",
			doc: func() *Document {
				return emptyDoc(tableWithCells(row(cell("tableCell", map[string]any{"alignment": "justify"}, para(txt("x"))))))
			},
			want: `cell alignment "justify" is not supported`,
		},
		{
			name: "empty table",
			doc: func() *Document {
				return emptyDoc(Node{Type: "table"})
			},
			want: "a table must have at least one row",
		},
		{
			name: "row without cells",
			doc: func() *Document {
				return emptyDoc(Node{Type: "table", Content: []Node{{Type: "tableRow"}}})
			},
			want: "table row 0 must have at least one cell",
		},
		{
			name: "table nested in a cell",
			doc: func() *Document {
				inner := Node{Type: "table", Content: []Node{{Type: "tableRow", Content: []Node{cell("tableCell", nil, para(txt("x")))}}}}
				return emptyDoc(tableWithCells(row(cell("tableCell", nil, inner))))
			},
			want: "tables cannot be nested inside a table cell",
		},
		{
			name: "marks inside a code block",
			doc: func() *Document {
				return emptyDoc(Node{Type: "codeBlock", Content: []Node{txt("x", Mark{Type: "bold"})}})
			},
			want: "text inside a code block cannot carry marks",
		},
		{
			name: "code block language with whitespace",
			doc: func() *Document {
				return emptyDoc(Node{Type: "codeBlock", Attrs: map[string]any{"language": "go lang"}, Content: []Node{txt("x")}})
			},
			want: "code block language \"go lang\" must not contain whitespace, backticks or control characters",
		},
		{
			name: "javascript link",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "link", Attrs: map[string]any{"href": "javascript:alert(1)"}})))
			},
			want: `uses the unsupported scheme "javascript"`,
		},
		{
			name: "link without href",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "link"})))
			},
			want: `link mark requires an "href"`,
		},
		{
			name: "ordered list start below one",
			doc: func() *Document {
				return emptyDoc(Node{Type: "orderedList", Attrs: map[string]any{"start": 0}, Content: []Node{listItem(para(txt("x")))}})
			},
			want: "ordered list start must be at least 1, got 0",
		},
		{
			name: "unsupported page size",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.PageSize = "tabloid"
				return doc
			},
			want: `pageSize must be a4, letter or legal, got "tabloid"`,
		},
		{
			name: "unsupported orientation",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Orientation = "diagonal"
				return doc
			},
			want: `orientation must be portrait or landscape, got "diagonal"`,
		},
		{
			name: "negative margin",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.MarginsMM.Top = -1
				return doc
			},
			want: "margins.top must be between 0 and 100 mm",
		},
		{
			name: "unsupported font family",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.FontFamily = "comic"
				return doc
			},
			want: `fontFamily must be sans, serif or mono, got "comic"`,
		},
		{
			name: "font size above the maximum",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.FontSizePT = 100
				return doc
			},
			want: "fontSizePT must be between 6 and 72",
		},
		{
			name: "line height above the maximum",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.LineHeight = 5
				return doc
			},
			want: "lineHeight must be between 0.8 and 3.0",
		},
		{
			name: "unsupported footer placeholder",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.FooterText = "Page {page} of {totalPages}"
				return doc
			},
			want: "unsupported placeholder {totalPages}",
		},
		{
			name: "toc max level above three",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.TableOfContents.MaxLevel = 4
				return doc
			},
			want: "tableOfContents.maxLevel must be between 1 and 3, got 4",
		},
		{
			name: "toc max level below one",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.TableOfContents.MaxLevel = -1
				return doc
			},
			want: "tableOfContents.maxLevel must be between 1 and 3, got -1",
		},
		{
			name: "toc title above the limit",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.TableOfContents.Title = strings.Repeat("a", maxTOCTitleRunes+1)
				return doc
			},
			want: "tableOfContents.title exceeds the limit of 200 characters",
		},
		{
			name: "unsupported template",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Template = "fancy"
				return doc
			},
			want: `template "fancy" is not supported (use minimal, report, academic, letter or an empty value)`,
		},
		{
			name: "cover enabled without a title",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Enabled = true
				return doc
			},
			want: "cover title is required when the cover page is enabled",
		},
		{
			name: "cover enabled with a blank title",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Enabled = true
				doc.Settings.Cover.Title = "   "
				return doc
			},
			want: "cover title is required when the cover page is enabled",
		},
		{
			name: "cover title above the limit",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Title = strings.Repeat("a", maxCoverTitleRunes+1)
				return doc
			},
			want: "cover.title exceeds the limit of 200 characters",
		},
		{
			name: "cover subtitle above the limit",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Subtitle = strings.Repeat("a", maxCoverSubtitleRunes+1)
				return doc
			},
			want: "cover.subtitle exceeds the limit of 300 characters",
		},
		{
			name: "cover author above the limit",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Author = strings.Repeat("a", maxCoverAuthorRunes+1)
				return doc
			},
			want: "cover.author exceeds the limit of 120 characters",
		},
		{
			name: "cover date above the limit",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Settings.Cover.Date = strings.Repeat("a", maxCoverDateRunes+1)
				return doc
			},
			want: "cover.date exceeds the limit of 60 characters",
		},
		{
			name: "unsupported paragraph style",
			doc: func() *Document {
				return emptyDoc(Node{Type: "paragraph", Attrs: map[string]any{"style": "fancy"}, Content: []Node{txt("x")}})
			},
			want: `paragraph style "fancy" is not supported (use normal, lead or caption)`,
		},
		{
			name: "style on a heading",
			doc: func() *Document {
				return emptyDoc(Node{Type: "heading", Attrs: map[string]any{"level": 1, "style": "lead"}, Content: []Node{txt("x")}})
			},
			want: "heading does not take a style",
		},
		{
			name: "footnote without text",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "footnote"})))
			},
			want: `footnote mark requires a "text"`,
		},
		{
			name: "empty footnote text",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "footnote", Attrs: map[string]any{"text": ""}})))
			},
			want: "footnote text must not be empty",
		},
		{
			name: "blank footnote text",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "footnote", Attrs: map[string]any{"text": "   "}})))
			},
			want: "footnote text must not be empty",
		},
		{
			name: "footnote text above the limit",
			doc: func() *Document {
				return emptyDoc(para(txt("x", Mark{Type: "footnote", Attrs: map[string]any{"text": strings.Repeat("n", maxFootnoteTextRunes+1)}})))
			},
			want: "footnote text exceeds the limit of 500 characters",
		},
		{
			name: "footnote inside a code block",
			doc: func() *Document {
				return emptyDoc(Node{Type: "codeBlock", Content: []Node{txt("x", Mark{Type: "footnote", Attrs: map[string]any{"text": "note"}})}})
			},
			want: "text inside a code block cannot carry marks",
		},
		{
			name: "unsupported version",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Version = 3
				return doc
			},
			want: "unsupported document version 3",
		},
		{
			name: "root node is not a doc",
			doc: func() *Document {
				return &Document{Version: CurrentVersion, Content: Node{Type: "paragraph"}}
			},
			want: `root node must have type "doc", got "paragraph"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.doc().Validate()
			if err == nil {
				t.Fatal("expected a validation error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.want)
			}
			if !strings.HasPrefix(err.Error(), "document: ") {
				t.Errorf("error = %q, want the document: prefix", err)
			}
		})
	}
}

func TestValidateAcceptsEmptyDocument(t *testing.T) {
	doc := emptyDoc()
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate empty document: %v", err)
	}
}

func TestValidateRejectsNilDocument(t *testing.T) {
	var doc *Document
	if err := doc.Validate(); err == nil {
		t.Fatal("expected an error for a nil document")
	}
}

func TestParseSurfacesValidationErrors(t *testing.T) {
	_, err := Parse([]byte(`{"content":{"type":"doc","content":[{"type":"heading","attrs":{"level":7}}]}}`))
	if err == nil {
		t.Fatal("expected a validation error from Parse")
	}
	if !strings.Contains(err.Error(), "heading level 7 is not supported") {
		t.Fatalf("error = %q", err)
	}
}

// version1Fixture is a version 1 document that uses the Phase 2 additions:
// a named paragraph style and a footnote. It must load as version 2 without
// changing any content.
const version1Fixture = `{"version":1,
 "content":{"type":"doc","content":[
   {"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"Title"}]},
   {"type":"paragraph","attrs":{"style":"lead"},"content":[
     {"type":"text","text":"Body","marks":[{"type":"footnote","attrs":{"text":"A note."}}]}
   ]}
 ]}}`

func TestParseUpgradesVersion1ToVersion2(t *testing.T) {
	doc, err := Parse([]byte(version1Fixture))
	if err != nil {
		t.Fatalf("parse version 1 fixture: %v", err)
	}

	if CurrentVersion != 2 {
		t.Fatalf("CurrentVersion = %d, want 2", CurrentVersion)
	}
	if doc.Version != CurrentVersion {
		t.Errorf("version = %d, want %d (a v1 document is upgraded on load)", doc.Version, CurrentVersion)
	}
	wantTOC := TOCSettings{Title: DefaultTOCTitle, MaxLevel: DefaultTOCMaxLevel}
	if doc.Settings.TableOfContents != wantTOC {
		t.Errorf("tableOfContents = %+v, want %+v", doc.Settings.TableOfContents, wantTOC)
	}
	if doc.Settings.Cover != (CoverSettings{}) {
		t.Errorf("cover = %+v, want the zero value", doc.Settings.Cover)
	}
	if doc.Settings.Template != "" {
		t.Errorf("template = %q, want empty", doc.Settings.Template)
	}
	if doc.Settings.SectionNumbering {
		t.Error("sectionNumbering = true, want false")
	}
}

func TestParseVersion1RoundTripKeepsContent(t *testing.T) {
	var input struct {
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal([]byte(version1Fixture), &input); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	doc, err := Parse([]byte(version1Fixture))
	if err != nil {
		t.Fatalf("parse version 1 fixture: %v", err)
	}

	encoded, err := json.Marshal(doc.Content)
	if err != nil {
		t.Fatalf("encode content: %v", err)
	}

	var want, got any
	if err := json.Unmarshal(input.Content, &want); err != nil {
		t.Fatalf("decode expected content: %v", err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("decode exported content: %v", err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("content changed across a v1 round trip\n--- want ---\n%s\n--- got ---\n%s", input.Content, encoded)
	}
}

func TestParseRejectsFutureVersion(t *testing.T) {
	_, err := Parse([]byte(`{"version":3,"content":{"type":"doc"}}`))
	if err == nil {
		t.Fatal("expected an error for version 3, got nil")
	}
	for _, want := range []string{"unsupported document version 3", "supports versions 1 to 2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestParseAcceptsVersion2(t *testing.T) {
	doc, err := Parse([]byte(`{"version":2,"content":{"type":"doc"},"settings":{"sectionNumbering":true,"template":"report","tableOfContents":{"enabled":true,"maxLevel":2},"cover":{"enabled":true,"title":"Report"}}}`))
	if err != nil {
		t.Fatalf("parse version 2 document: %v", err)
	}
	if doc.Version != 2 {
		t.Errorf("version = %d, want 2", doc.Version)
	}
	if !doc.Settings.SectionNumbering || doc.Settings.Template != "report" {
		t.Errorf("settings = %+v", doc.Settings)
	}
	if got := doc.Settings.TableOfContents.Title; got != DefaultTOCTitle {
		t.Errorf("tableOfContents.title = %q, want %q", got, DefaultTOCTitle)
	}
	if got := doc.Settings.TableOfContents.MaxLevel; got != 2 {
		t.Errorf("tableOfContents.maxLevel = %d, want 2", got)
	}
}

func TestParseRejectsInvalidPhase2Settings(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{
			name: "future version",
			json: `{"version":3,"content":{"type":"doc"}}`,
			want: "unsupported document version 3",
		},
		{
			name: "toc max level",
			json: `{"version":2,"content":{"type":"doc"},"settings":{"tableOfContents":{"maxLevel":9}}}`,
			want: "tableOfContents.maxLevel must be between 1 and 3, got 9",
		},
		{
			name: "cover without title",
			json: `{"version":2,"content":{"type":"doc"},"settings":{"cover":{"enabled":true}}}`,
			want: "cover title is required when the cover page is enabled",
		},
		{
			name: "template",
			json: `{"version":2,"content":{"type":"doc"},"settings":{"template":"fancy"}}`,
			want: `template "fancy" is not supported`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.json))
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestValidateAcceptsPhase2Settings(t *testing.T) {
	doc := emptyDoc(para(txt("x")))
	doc.Settings.SectionNumbering = true
	doc.Settings.Template = "academic"
	doc.Settings.TableOfContents = TOCSettings{Enabled: true, Title: "Table of contents", MaxLevel: 2}
	doc.Settings.Cover = CoverSettings{Enabled: true, Title: "Cover", Subtitle: "Sub", Author: "Ada", Date: "2026-11-30"}

	if err := doc.Validate(); err != nil {
		t.Fatalf("validate phase 2 settings: %v", err)
	}
}

func walkNodes(node Node, visit func(Node)) {
	visit(node)
	for _, child := range node.Content {
		walkNodes(child, visit)
	}
}

func findNode(node Node, nodeType string) *Node {
	if node.Type == nodeType {
		return &node
	}
	for index := range node.Content {
		if found := findNode(node.Content[index], nodeType); found != nil {
			return found
		}
	}
	return nil
}

func emptyDoc(content ...Node) *Document {
	return &Document{
		Version: CurrentVersion,
		Content: Node{Type: "doc", Content: content},
	}
}

func txt(value string, marks ...Mark) Node {
	return Node{Type: "text", Text: value, Marks: marks}
}

func para(children ...Node) Node {
	return Node{Type: "paragraph", Content: children}
}

func heading(level int, text string) Node {
	return Node{Type: "heading", Attrs: map[string]any{"level": level}, Content: []Node{txt(text)}}
}

func bulletList(items ...Node) Node {
	return Node{Type: "bulletList", Content: items}
}

func orderedList(start int, items ...Node) Node {
	return Node{Type: "orderedList", Attrs: map[string]any{"start": start}, Content: items}
}

func taskList(items ...Node) Node {
	return Node{Type: "taskList", Content: items}
}

func taskItem(checked bool, children ...Node) Node {
	return Node{Type: "taskItem", Attrs: map[string]any{"checked": checked}, Content: children}
}

func listItem(children ...Node) Node {
	return Node{Type: "listItem", Content: children}
}

func row(cells ...Node) Node {
	return Node{Type: "tableRow", Content: cells}
}

func cell(nodeType string, attrs map[string]any, children ...Node) Node {
	return Node{Type: nodeType, Attrs: attrs, Content: children}
}

func tableWithCells(rows ...Node) Node {
	return Node{Type: "table", Content: rows}
}
