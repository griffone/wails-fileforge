package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// execLookPath is a variable so tests can simulate missing binaries.
var execLookPath = exec.LookPath

// cleanTitle strips control characters and clamps a document title to the
// canonical settings limit, so metadata from HTML or an EPUB can never fail
// validation on its own.
func cleanTitle(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	runes := []rune(cleaned)
	if len(runes) > 500 {
		cleaned = string(runes[:500])
	}

	return cleaned
}

// markdownImageLink matches the relative destination of an exported image in a
// raw HTML table cell.
var markdownHTMLImage = regexp.MustCompile(`<img[^>]+src="([^"]+)"`)

func stringAttrValue(attrs map[string]any, key string) (string, bool, error) {
	raw, exists := attrs[key]
	if !exists || raw == nil {
		return "", false, nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", false, fmt.Errorf("attribute %q is not a string", key)
	}

	return value, true, nil
}

// dataURLBytes returns the decoded size of a data URL, or 0 when src is not a
// base64 data URL.
func dataURLBytes(src string) int64 {
	const prefix = "data:"
	if !strings.HasPrefix(src, prefix) {
		return 0
	}
	comma := strings.IndexByte(src, ',')
	if comma < 0 {
		return 0
	}
	payload := src[comma+1:]
	if data, err := base64.StdEncoding.DecodeString(payload); err == nil {
		return int64(len(data))
	}
	if data, err := base64.RawStdEncoding.DecodeString(payload); err == nil {
		return int64(len(data))
	}

	return 0
}

func marshalReport(report MarkdownReport) ([]byte, error) {
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}

	return append(payload, '\n'), nil
}

// applySetextHeadings rewrites ATX level 1 and level 2 headings into setext
// headings. It tracks fenced code blocks so a `# comment` inside code is never
// touched, and leaves quoted or table headings alone (their lines do not start
// with the marker).
func applySetextHeadings(markdown []byte) []byte {
	lines := strings.Split(string(markdown), "\n")
	out := make([]string, 0, len(lines))

	fence := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			out = append(out, line)
			continue
		}

		switch {
		case strings.HasPrefix(line, "## "):
			out = append(out, line[3:], strings.Repeat("-", setextWidth(line[3:])))
			continue
		case strings.HasPrefix(line, "# "):
			out = append(out, line[2:], strings.Repeat("=", setextWidth(line[2:])))
			continue
		}
		out = append(out, line)
	}

	return []byte(strings.Join(out, "\n"))
}

// setextWidth returns a safe underline width: at least three characters and
// never longer than 60, so a very long heading stays readable.
func setextWidth(heading string) int {
	width := len([]rune(heading))
	if width < 3 {
		width = 3
	}
	if width > 60 {
		width = 60
	}

	return width
}

// prependFrontMatter adds a YAML front matter block with the title and the
// source file name.
func prependFrontMatter(markdown []byte, title, source string) []byte {
	if strings.TrimSpace(title) == "" {
		title = strings.TrimSuffix(source, filepath.Ext(source))
	}

	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("title: " + yamlScalar(title) + "\n")
	builder.WriteString("source: " + yamlScalar(source) + "\n")
	// The blank line keeps a Markdown parser from reading the last field and
	// the closing delimiter as a setext heading.
	builder.WriteString("\n---\n\n")
	builder.Write(markdown)

	return []byte(builder.String())
}

// yamlScalar quotes a string as a YAML double-quoted scalar and removes control
// characters that would break the block.
func yamlScalar(value string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)

	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(clean) + `"`
}

// verifyImageLinks proves every relative image destination points at a file
// that exists next to the Markdown. Data URLs need no file.
func verifyImageLinks(markdown []byte, markdownPath string) error {
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM))
	root := parser.Parser().Parse(text.NewReader(markdown))
	baseDir := filepath.Dir(markdownPath)

	var missing []string
	check := func(destination string) {
		destination = strings.TrimSpace(destination)
		if destination == "" || strings.HasPrefix(destination, "data:") {
			return
		}
		if strings.Contains(destination, "://") || strings.HasPrefix(destination, "//") {
			return
		}
		target := filepath.Join(baseDir, filepath.FromSlash(destination))
		info, err := os.Stat(target)
		if err != nil || info.IsDir() {
			missing = append(missing, destination)
		}
	}

	walkErr := ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch typed := node.(type) {
		case *ast.Image:
			check(string(typed.Destination))
		case *ast.HTMLBlock:
			for _, match := range markdownHTMLImage.FindAllSubmatch(typed.Lines().Value(markdown), -1) {
				check(string(match[1]))
			}
		}

		return ast.WalkContinue, nil
	})
	if walkErr != nil {
		return walkErr
	}

	if len(missing) > 0 {
		return fmt.Errorf("the Markdown links %d image(s) that were not written: %s", len(missing), strings.Join(missing, ", "))
	}

	return nil
}

// escapeMarkdownTextLine escapes a plain-text line so the produced Markdown
// shows the text instead of interpreting it as markup.
func escapeMarkdownTextLine(line string, inTable bool) string {
	runes := []rune(line)
	var builder strings.Builder

	for index := 0; index < len(runes); index++ {
		r := runes[index]
		atStart := index == 0

		switch r {
		case '\\', '`', '*', '_', '[', ']', '~', '<':
			builder.WriteByte('\\')
			builder.WriteRune(r)
			continue
		case '|':
			builder.WriteByte('\\')
			builder.WriteRune(r)
			continue
		case '#', '>':
			if atStart {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		case '-', '+':
			if atStart && (index+1 == len(runes) || runes[index+1] == ' ' || runes[index+1] == '\t') {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		}

		if atStart && r >= '0' && r <= '9' {
			end := index
			for end < len(runes) && runes[end] >= '0' && runes[end] <= '9' {
				end++
			}
			if end < len(runes) && (runes[end] == '.' || runes[end] == ')') &&
				(end+1 == len(runes) || runes[end+1] == ' ' || runes[end+1] == '\t') {
				builder.WriteString(string(runes[index:end]))
				builder.WriteByte('\\')
				builder.WriteRune(runes[end])
				index = end
				continue
			}
		}

		builder.WriteRune(r)
	}

	return builder.String()
}

// paragraphFromLines joins pre-formatted text lines into one paragraph. A line
// that is entirely blank is handled by the caller.
func paragraphFromLines(lines []string) string {
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		parts = append(parts, escapeMarkdownTextLine(trimmed, false))
	}

	return strings.Join(parts, " ")
}

// modelTableFromLines builds a GFM pipe table from whitespace-aligned columns.
// It reports false when the block is not a regular grid.
func modelTableFromLines(lines []string) (string, bool) {
	rows := make([][]string, 0, len(lines))
	columns := 0
	for _, line := range lines {
		cells := splitLayoutCells(line)
		if len(cells) < 2 {
			return "", false
		}
		if columns == 0 {
			columns = len(cells)
		}
		if len(cells) != columns {
			return "", false
		}
		rows = append(rows, cells)
	}
	if len(rows) < 2 || columns < 2 {
		return "", false
	}

	var builder strings.Builder
	for index, row := range rows {
		escaped := make([]string, len(row))
		for cellIndex, cell := range row {
			escaped[cellIndex] = escapeMarkdownTextLine(cell, true)
		}
		builder.WriteString("| " + strings.Join(escaped, " | ") + " |")
		if index == 0 {
			builder.WriteString("\n|")
			for range row {
				builder.WriteString(" --- |")
			}
		}
		if index < len(rows)-1 {
			builder.WriteByte('\n')
		}
	}

	return builder.String(), true
}

var layoutColumnPattern = regexp.MustCompile(`\t+|\s{2,}`)

func splitLayoutCells(line string) []string {
	cells := layoutColumnPattern.Split(strings.TrimRight(line, " \t"), -1)
	for index, cell := range cells {
		cells[index] = strings.TrimSpace(cell)
	}

	return cells
}

// layoutColumnLines counts lines that look like they hold more than one column.
func layoutColumnLines(lines []string) int {
	count := 0
	for _, line := range lines {
		if len(splitLayoutCells(line)) >= 2 {
			count++
		}
	}

	return count
}
