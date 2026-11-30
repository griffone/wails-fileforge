package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	docx "github.com/mmonterroca/docxgo/v2"
	"github.com/mmonterroca/docxgo/v2/domain"
)

func TestImportDOCXReimportsExportedDocument(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	original, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	exported, err := original.DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}

	imported, warnings, err := ImportDOCX(exported)
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}

	if imported.Settings.Title != "Quarterly report" {
		t.Errorf("title = %q, want Quarterly report", imported.Settings.Title)
	}
	if imported.Settings.PageSize != "letter" {
		t.Errorf("pageSize = %q, want letter", imported.Settings.PageSize)
	}
	if imported.Settings.Orientation != "landscape" {
		t.Errorf("orientation = %q, want landscape", imported.Settings.Orientation)
	}
	wantMargins := Margins{Top: 18, Right: 14, Bottom: 16, Left: 12}
	if imported.Settings.MarginsMM != wantMargins {
		t.Errorf("margins = %+v, want %+v", imported.Settings.MarginsMM, wantMargins)
	}

	headings := findNodes(imported.Content, "heading")
	if len(headings) < 3 {
		t.Fatalf("headings = %d, want at least 3", len(headings))
	}
	for index, want := range []int{1, 2, 3} {
		if got := headingLevel(headings[index]); got != want {
			t.Errorf("heading %d level = %d, want %d", index, got, want)
		}
	}
	if got := collectText(headings[0]); got != "Quarterly report" {
		t.Errorf("first heading = %q", got)
	}

	// The mark paragraph keeps its bold, italic, underline, strike and colour.
	marks := map[string]string{}
	for _, node := range findNodes(imported.Content, "text") {
		for _, mark := range node.Marks {
			marks[mark.Type] = node.Text
		}
	}
	for _, want := range []string{"bold", "italic", "underline", "strike", "textStyle"} {
		if _, ok := marks[want]; !ok {
			t.Errorf("missing %q mark (marks = %v)", want, marks)
		}
	}

	table := findNode(imported.Content, "table")
	if table == nil {
		t.Fatal("missing table")
	}
	if len(table.Content) != 4 {
		t.Errorf("table rows = %d, want 4", len(table.Content))
	}
	cellTexts := []string{}
	for _, row := range table.Content {
		for _, cell := range row.Content {
			cellTexts = append(cellTexts, strings.TrimSpace(collectText(cell)))
		}
	}
	for _, want := range []string{"Metric", "Value", "Revenue", "12", "18", "Total"} {
		if !containsString(cellTexts, want) {
			t.Errorf("table cells %v are missing %q", cellTexts, want)
		}
	}

	// The rowspan=2 and colspan=2 merges survive the round trip.
	merged := table.Content[1].Content[0]
	if rowspan, _, _ := intAttr(merged.Attrs, "rowspan"); rowspan != 2 {
		t.Errorf("Revenue rowspan = %d, want 2", rowspan)
	}
	total := table.Content[3].Content[0]
	if colspan, _, _ := intAttr(total.Attrs, "colspan"); colspan != 2 {
		t.Errorf("Total colspan = %d, want 2", colspan)
	}

	image := findNode(imported.Content, "image")
	if image == nil {
		t.Fatal("missing image")
	}
	if src, _, _ := stringAttr(image.Attrs, "src"); !strings.HasPrefix(src, "data:image/png;base64,") {
		t.Errorf("image src = %q, want a png data URL", src)
	}
	if width, _, _ := intAttr(image.Attrs, "width"); width != 120 {
		t.Errorf("image width = %d, want 120", width)
	}

	if !hasWarning(warnings, "Lists and numbering") {
		t.Errorf("warnings = %v, want a list warning", warnings)
	}
	if !hasWarning(warnings, "Headers") || !hasWarning(warnings, "Footers") {
		t.Errorf("warnings = %v, want header and footer warnings", warnings)
	}
}

func TestImportDOCXMinimalDocument(t *testing.T) {
	source := docx.NewDocument()

	title, err := source.AddParagraph()
	if err != nil {
		t.Fatalf("add title: %v", err)
	}
	if err := title.SetStyle(domain.StyleIDTitle); err != nil {
		t.Fatalf("title style: %v", err)
	}
	titleRun, err := title.AddRun()
	if err != nil {
		t.Fatalf("title run: %v", err)
	}
	if err := titleRun.SetText("My Report"); err != nil {
		t.Fatalf("title text: %v", err)
	}

	for _, text := range []string{"First paragraph.", "Second paragraph."} {
		paragraph, err := source.AddParagraph()
		if err != nil {
			t.Fatalf("add paragraph: %v", err)
		}
		if err := paragraph.SetStyle("FancyStyle"); err != nil {
			t.Fatalf("custom style: %v", err)
		}
		run, err := paragraph.AddRun()
		if err != nil {
			t.Fatalf("add run: %v", err)
		}
		if err := run.SetText(text); err != nil {
			t.Fatalf("run text: %v", err)
		}
	}

	var buffer bytes.Buffer
	if _, err := source.WriteTo(&buffer); err != nil {
		t.Fatalf("write docx: %v", err)
	}

	imported, warnings, err := ImportDOCX(buffer.Bytes())
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}

	heading := findNode(imported.Content, "heading")
	if heading == nil {
		t.Fatal("missing heading")
	}
	if level := headingLevel(*heading); level != 1 {
		t.Errorf("title heading level = %d, want 1", level)
	}
	if got := collectText(*heading); got != "My Report" {
		t.Errorf("title heading = %q", got)
	}
	if !hasWarning(warnings, "Title style") {
		t.Errorf("warnings = %v, want a Title style warning", warnings)
	}

	var paragraphs []string
	for _, paragraph := range findNodes(imported.Content, "paragraph") {
		paragraphs = append(paragraphs, collectText(paragraph))
	}
	if !containsString(paragraphs, "First paragraph.") || !containsString(paragraphs, "Second paragraph.") {
		t.Errorf("paragraphs = %v", paragraphs)
	}

	// A repeated custom style is reported once, not once per paragraph.
	styleWarnings := 0
	for _, warning := range warnings {
		if strings.Contains(warning, "FancyStyle") {
			styleWarnings++
		}
	}
	if styleWarnings != 1 {
		t.Errorf("FancyStyle warnings = %d, want 1 (warnings = %v)", styleWarnings, warnings)
	}
}

func collectText(node Node) string {
	var builder strings.Builder
	var walk func(Node)
	walk = func(current Node) {
		if current.Type == "text" {
			builder.WriteString(current.Text)
		}
		if current.Type == "hardBreak" {
			builder.WriteByte(' ')
		}
		for _, child := range current.Content {
			walk(child)
		}
	}
	walk(node)

	return strings.TrimSpace(builder.String())
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
