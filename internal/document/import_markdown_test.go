package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportMarkdownRoundTrip proves the importer mirrors the Markdown
// exporter: every golden that the model can represent is read back and
// exported to exactly the same bytes.
func TestImportMarkdownRoundTrip(t *testing.T) {
	fixtures := []string{
		"headings_and_marks",
		"lists",
		"blockquote",
		"code_block",
		"table",
		"images_inline",
		"hard_breaks",
		"named_styles",
		"footnotes",
		"structure",
		"section_numbering",
	}

	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(goldenDir, name+".md"))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}

			doc, _, err := ImportMarkdown(source, ImportOptions{BaseDir: goldenDir})
			if err != nil {
				t.Fatalf("import markdown: %v", err)
			}

			output, err := doc.Markdown(MarkdownOptions{})
			if err != nil {
				t.Fatalf("markdown export: %v", err)
			}
			if !bytes.Equal(output, source) {
				t.Fatalf("round trip changed the markdown\n--- want ---\n%s\n--- got ---\n%s", source, output)
			}
		})
	}
}

func TestImportMarkdownStructure(t *testing.T) {
	t.Run("headings and marks", func(t *testing.T) {
		source := "# Overview\n\n#### Too deep\n\n" +
			"**bold** *italic* ~~strike~~ `code` [link](https://example.com/docs)\n"
		doc, warnings, err := ImportMarkdown([]byte(source), ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}

		if doc.Settings.Title != "Overview" {
			t.Errorf("title = %q, want the first heading", doc.Settings.Title)
		}

		headings := findNodes(doc.Content, "heading")
		if len(headings) != 2 {
			t.Fatalf("headings = %d, want 2", len(headings))
		}
		if level := headingLevel(headings[0]); level != 1 {
			t.Errorf("first heading level = %d, want 1", level)
		}
		if level := headingLevel(headings[1]); level != MaxHeadingLevel {
			t.Errorf("clamped heading level = %d, want %d", level, MaxHeadingLevel)
		}
		if !hasWarning(warnings, "clamped") {
			t.Errorf("warnings = %v, want a clamp warning", warnings)
		}

		paragraph := findNode(doc.Content, "paragraph")
		if paragraph == nil {
			t.Fatal("missing paragraph")
		}
		marks := map[string]string{}
		for _, node := range paragraph.Content {
			for _, mark := range node.Marks {
				marks[mark.Type] = node.Text
			}
		}
		if marks["bold"] != "bold" || marks["italic"] != "italic" ||
			marks["strike"] != "strike" || marks["code"] != "code" {
			t.Errorf("marks = %v, want bold, italic, strike and code", marks)
		}
		link, _, _ := stringAttr(findMarkByName(*paragraph, "link").Attrs, "href")
		if link != "https://example.com/docs" {
			t.Errorf("link = %q", link)
		}
	})

	t.Run("lists keep nesting and start", func(t *testing.T) {
		nestedSource := "- one\n- two\n\n  3. nested a\n  4. nested b\n"
		doc, _, err := ImportMarkdown([]byte(nestedSource), ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}

		list := findNode(doc.Content, "bulletList")
		if list == nil {
			t.Fatal("missing bullet list")
		}
		nested := findNode(*list, "orderedList")
		if nested == nil {
			t.Fatal("missing nested ordered list")
		}
		if start, _, _ := intAttr(nested.Attrs, "start"); start != 3 {
			t.Errorf("nested ordered list start = %d, want 3", start)
		}

		taskSource := "- [x] done\n- [ ] pending\n"
		taskDoc, _, err := ImportMarkdown([]byte(taskSource), ImportOptions{})
		if err != nil {
			t.Fatalf("import task markdown: %v", err)
		}
		tasks := findNodes(taskDoc.Content, "taskItem")
		if len(tasks) != 2 {
			t.Fatalf("task items = %d, want 2", len(tasks))
		}
		for index, want := range []bool{true, false} {
			checked, _, _ := boolAttr(tasks[index].Attrs, "checked")
			if checked != want {
				t.Errorf("task item %d checked = %v, want %v", index, checked, want)
			}
		}
	})

	t.Run("tables keep alignment", func(t *testing.T) {
		source := "| Name | Qty | Notes |\n| :--- | ---: | :---: |\n| Widget | 12 | ok |\n"
		doc, _, err := ImportMarkdown([]byte(source), ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}

		table := findNode(doc.Content, "table")
		if table == nil {
			t.Fatal("missing table")
		}
		// Goldmark applies the separator alignment to every cell, so the
		// header row carries the three column alignments.
		want := []string{"left", "right", "center"}
		for index, cell := range table.Content[0].Content {
			alignment, _, _ := stringAttr(cell.Attrs, "alignment")
			if alignment != want[index] {
				t.Errorf("cell %d alignment = %q, want %q", index, alignment, want[index])
			}
		}
		if got := plainTextOf(table.Content[1].Content[0].Content[0].Content); got != "Widget" {
			t.Errorf("first body cell = %q, want Widget", got)
		}
	})

	t.Run("code keeps its language", func(t *testing.T) {
		source := "```go\nfunc main() {}\n```\n"
		doc, _, err := ImportMarkdown([]byte(source), ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}

		code := findNode(doc.Content, "codeBlock")
		if code == nil {
			t.Fatal("missing code block")
		}
		if language, _, _ := stringAttr(code.Attrs, "language"); language != "go" {
			t.Errorf("language = %q, want go", language)
		}
		if got := code.Content[0].Text; got != "func main() {}\n" {
			t.Errorf("code = %q", got)
		}
	})

	t.Run("footnotes attach to the preceding text", func(t *testing.T) {
		source := "First note[^1] and a repeat[^1].\n\n[^1]: The *note* text.\n"
		doc, _, err := ImportMarkdown([]byte(source), ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}

		paragraph := findNode(doc.Content, "paragraph")
		if paragraph == nil {
			t.Fatal("missing paragraph")
		}
		var notes []string
		for _, node := range paragraph.Content {
			for _, mark := range node.Marks {
				if mark.Type != "footnote" {
					continue
				}
				text, _, _ := stringAttr(mark.Attrs, "text")
				notes = append(notes, text)
			}
		}
		if len(notes) != 2 {
			t.Fatalf("footnote marks = %d, want 2", len(notes))
		}
		if notes[0] != "The note text." || notes[1] != "The note text." {
			t.Errorf("footnote texts = %v", notes)
		}
	})

	t.Run("relative images embed as data URLs", func(t *testing.T) {
		dir := t.TempDir()
		source, err := os.ReadFile(filepath.Join(goldenDir, "pixel.png"))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "assets", "chart.png"), source, 0o644); err != nil {
			t.Fatalf("write image: %v", err)
		}

		doc, warnings, err := ImportMarkdown([]byte("![Blue square](assets/chart.png)\n"), ImportOptions{BaseDir: dir})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}

		image := findNode(doc.Content, "image")
		if image == nil {
			t.Fatal("missing image")
		}
		if src, _, _ := stringAttr(image.Attrs, "src"); src != pixelDataURL {
			t.Errorf("image src = %q, want the pixel data URL", src)
		}
		if alt, _, _ := stringAttr(image.Attrs, "alt"); alt != "Blue square" {
			t.Errorf("image alt = %q", alt)
		}
	})

	t.Run("empty markdown is a valid empty document", func(t *testing.T) {
		doc, warnings, err := ImportMarkdown(nil, ImportOptions{})
		if err != nil {
			t.Fatalf("import markdown: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}
		if len(doc.Content.Content) != 0 {
			t.Errorf("content = %v, want empty", doc.Content.Content)
		}
	})
}

func TestImportMarkdownWarnings(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "remote image",
			source: "![remote](https://example.com/a.png)\n",
			want:   "Remote image",
		},
		{
			name:   "missing image",
			source: "![missing](nope.png)\n",
			want:   "was not found",
		},
		{
			name:   "unsupported image type",
			source: "![bad](bad.bin)\n",
			want:   "was not found",
		},
		{
			name:   "html block",
			source: "<div>\nraw\n</div>\n",
			want:   "HTML block",
		},
		{
			name:   "inline html",
			source: "Text with <b>tags</b>.\n",
			want:   "Inline HTML",
		},
		{
			name:   "unsafe link",
			source: "[danger](javascript:alert(1))\n",
			want:   "unsupported scheme",
		},
		{
			name:   "deep heading",
			source: "##### Level five\n",
			want:   "clamped",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, warnings, err := ImportMarkdown([]byte(tt.source), ImportOptions{BaseDir: dir})
			if err != nil {
				t.Fatalf("import markdown: %v", err)
			}
			if !hasWarning(warnings, tt.want) {
				t.Fatalf("warnings = %v, want one containing %q", warnings, tt.want)
			}
		})
	}
}

func hasWarning(warnings []string, fragment string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, fragment) {
			return true
		}
	}

	return false
}

func findNodes(node Node, nodeType string) []Node {
	var found []Node
	var walk func(Node)
	walk = func(current Node) {
		if current.Type == nodeType {
			found = append(found, current)
		}
		for _, child := range current.Content {
			walk(child)
		}
	}
	walk(node)

	return found
}

func findMarkByName(node Node, markType string) Mark {
	for _, mark := range node.Marks {
		if mark.Type == markType {
			return mark
		}
	}
	for _, child := range node.Content {
		if found := findMarkByName(child, markType); found.Type != "" {
			return found
		}
	}

	return Mark{}
}
