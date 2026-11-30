package document

import (
	"encoding/base64"
	"os"
	"path/filepath"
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
			name: "unsupported version",
			doc: func() *Document {
				doc := emptyDoc()
				doc.Version = 2
				return doc
			},
			want: "unsupported document version 2",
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
