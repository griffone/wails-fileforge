// Markdown export for the canonical document model.
//
// Output is deterministic: the same document always produces the same bytes.
// Only a single trailing newline is emitted, and no line ends in whitespace
// except the two spaces that mark a hard break.
//
// Approximations, because GFM cannot express them:
//   - highlight and textStyle marks keep their text but lose their colour;
//   - a page break becomes the HTML comment <!-- page-break -->;
//   - paragraph and heading alignment are dropped;
//   - merged table cells (colspan/rowspan) are expanded into an empty-cell grid;
//   - the first table row is always the GFM header row;
//   - one block per table cell, joined with <br>;
//   - adjacent lists of the same kind may merge into one list when the Markdown
//     is read again, because GFM has no separator between lists;
//   - document settings do not affect Markdown, except section numbering.
//
// Settings deliberately ignored by this exporter:
//   - the table of contents: Markdown has no page numbers, so a generated TOC
//     would be a fake. A real TOC belongs to the DOCX and PDF exporters;
//   - the cover page: a cover is a page layout concept. Markdown starts with
//     the document body.
//
// Section numbering (Settings.SectionNumbering) prefixes each heading with its
// computed number: "1." for level 1, "1.1" for level 2 and "1.1.1" for level 3.
//
// Named paragraph styles map to Markdown as follows:
//   - "lead" has no Markdown equivalent, so the paragraph is written as-is and
//     only keeps its paragraph separation;
//   - "caption" becomes *text* on its own line, the closest Markdown convention
//     for a caption.
//
// Footnotes become [^n] at the reference position plus a definitions block at
// the end of the document, numbered in first-appearance reading order. Identical
// footnote texts share one number.
//
// Images are embedded as data URLs unless MarkdownOptions.AssetsDir is set, in
// which case each image is written to <AssetsDir>/image-<n>.<ext> and linked as
// <base(AssetsDir)>/image-<n>.<ext>. The link assumes the exported .md sits next
// to AssetsDir; pass the Markdown directory itself, or ".", to place images
// beside the document.
//
// MarkdownOptions.ContentHashNames changes the asset name to
// image-<sha256[:12]>.<ext> and dedupes identical images, so the same picture
// embedded twice is written once. MarkdownOptions.TableStyle "html" renders
// every table as a raw HTML table instead of a GFM pipe table; that is the only
// way to keep cells with more than one block or merged cells readable.

package document

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"fileforge-desktop/internal/platform/fsx"
)

// MarkdownTableStyleHTML renders tables as raw HTML blocks.
const MarkdownTableStyleHTML = "html"

const (
	pageBreakMarkdown = "<!-- page-break -->"
	assetMode         = 0o644
)

// MarkdownOptions configures the Markdown exporter.
type MarkdownOptions struct {
	// AssetsDir is where embedded images are written. Empty keeps every image
	// as an inline data URL, so the Markdown stays self-contained.
	AssetsDir string
	// ContentHashNames names every asset image-<sha256[:12]>.<ext> and writes
	// an image only once even when the document embeds it several times.
	ContentHashNames bool
	// TableStyle is "" or "pipe" for a GFM pipe table, and
	// MarkdownTableStyleHTML for a raw HTML table.
	TableStyle string
}

// Markdown exports the document as GitHub-flavoured Markdown. The document is
// validated first, so an unsupported node can never be silently skipped.
func (d *Document) Markdown(opts MarkdownOptions) ([]byte, error) {
	if d == nil {
		return nil, errors.New("document: nil document")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}

	renderer := &markdownRenderer{
		assetsDir:      strings.TrimSpace(opts.AssetsDir),
		hashAssets:     opts.ContentHashNames,
		tableStyle:     strings.ToLower(strings.TrimSpace(opts.TableStyle)),
		numberSections: d.Settings.SectionNumbering,
	}
	if renderer.numberSections {
		renderer.sectionNumbers = sectionNumberList{numbers: NumberHeadings(d)}
	}
	body, err := renderer.blocks(d.Content.Content, "", false)
	if err != nil {
		return nil, err
	}
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return []byte{}, nil
	}

	if definitions := renderer.footnoteDefinitions(); definitions != "" {
		body += "\n\n" + definitions
	}

	return []byte(body + "\n"), nil
}

type markdownRenderer struct {
	assetsDir      string
	hashAssets     bool
	tableStyle     string
	assetCount     int
	assetNames     map[string]string
	numberSections bool
	sectionNumbers sectionNumberList
	footnotes      []string
	footnoteNumber map[string]int
}

type blockPart struct {
	text string
	node Node
}

func (r *markdownRenderer) blocks(nodes []Node, indent string, inTable bool) (string, error) {
	parts, err := r.blockParts(nodes, inTable)
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return "", nil
	}

	texts := make([]string, len(parts))
	for index, part := range parts {
		texts[index] = indentLines(part.text, indent)
	}

	return strings.Join(texts, "\n\n"), nil
}

func (r *markdownRenderer) blockParts(nodes []Node, inTable bool) ([]blockPart, error) {
	parts := make([]blockPart, 0, len(nodes))
	for _, node := range nodes {
		text, err := r.block(node, inTable)
		if err != nil {
			return nil, err
		}

		// Drop the hard-break spaces of a block-final break and any other
		// trailing whitespace: Markdown never needs it.
		text = strings.Trim(text, "\n")
		text = strings.TrimRight(text, " \t")
		if text == "" {
			continue
		}

		parts = append(parts, blockPart{text: text, node: node})
	}

	return parts, nil
}

func (r *markdownRenderer) block(node Node, inTable bool) (string, error) {
	switch node.Type {
	case "paragraph":
		text, err := r.inline(node.Content, inTable, true)
		if err != nil {
			return "", err
		}
		// Named styles: "lead" has no Markdown equivalent and keeps the plain
		// text; "caption" becomes an italic line, the closest convention.
		if style, _, _ := stringAttr(node.Attrs, "style"); strings.EqualFold(strings.TrimSpace(style), "caption") && text != "" {
			return "*" + text + "*", nil
		}
		return text, nil

	case "heading":
		level := headingLevel(node)
		text, err := r.inline(node.Content, inTable, false)
		if err != nil {
			return "", err
		}
		if r.numberSections {
			if number, ok := r.sectionNumbers.next(); ok {
				text = number + " " + text
			}
		}
		return strings.Repeat("#", level) + " " + text, nil

	case "bulletList", "orderedList", "taskList":
		return r.list(node, inTable)

	case "blockquote":
		return r.blockquote(node, inTable)

	case "codeBlock":
		return r.codeBlock(node)

	case "horizontalRule":
		return "---", nil

	case "pageBreak":
		return pageBreakMarkdown, nil

	case "image":
		return r.image(node)

	case "table":
		if r.tableStyle == MarkdownTableStyleHTML {
			return r.htmlTable(node)
		}
		return r.table(node)

	default:
		return "", fmt.Errorf("document: cannot export node type %q to markdown", node.Type)
	}
}

func (r *markdownRenderer) list(node Node, inTable bool) (string, error) {
	start := 1
	if node.Type == "orderedList" {
		start = orderedListStart(node)
	}

	var builder strings.Builder
	for index, item := range node.Content {
		if index > 0 {
			builder.WriteByte('\n')
		}

		marker := listMarker(node, item, start+index)
		parts, err := r.blockParts(item.Content, inTable)
		if err != nil {
			return "", err
		}
		if len(parts) == 0 {
			builder.WriteString(strings.TrimRight(marker, " "))
			continue
		}

		continuation := strings.Repeat(" ", len(marker))
		builder.WriteString(marker)
		builder.WriteString(indentAfterFirstLine(parts[0].text, continuation))
		for partIndex := 1; partIndex < len(parts); partIndex++ {
			// A list directly after a paragraph stays tight, so nested lists
			// read the way a person would write them. Anything else, including
			// an ordered list that cannot interrupt a paragraph, needs a blank
			// line to stay a separate block.
			nested := parts[partIndex].node
			if isListBlock(nested.Type) && !isListBlock(parts[partIndex-1].node.Type) && canInterruptParagraph(nested) {
				builder.WriteByte('\n')
			} else {
				builder.WriteString("\n\n")
			}
			builder.WriteString(indentLines(parts[partIndex].text, continuation))
		}
	}

	return builder.String(), nil
}

func listMarker(list, item Node, number int) string {
	switch {
	case list.Type == "orderedList":
		return fmt.Sprintf("%d. ", number)
	case item.Type == "taskItem":
		if checked, _, _ := boolAttr(item.Attrs, "checked"); checked {
			return "- [x] "
		}
		return "- [ ] "
	default:
		return "- "
	}
}

// canInterruptParagraph reports whether a list can directly follow a paragraph
// without a blank line. CommonMark only lets ordered lists starting at 1 do it.
func canInterruptParagraph(node Node) bool {
	if node.Type != "orderedList" {
		return true
	}
	return orderedListStart(node) == 1
}

func isListBlock(nodeType string) bool {
	switch nodeType {
	case "bulletList", "orderedList", "taskList":
		return true
	default:
		return false
	}
}

func (r *markdownRenderer) blockquote(node Node, inTable bool) (string, error) {
	inner, err := r.blocks(node.Content, "", inTable)
	if err != nil {
		return "", err
	}
	if inner == "" {
		return ">", nil
	}

	lines := strings.Split(inner, "\n")
	for index, line := range lines {
		if line == "" {
			lines[index] = ">"
			continue
		}
		lines[index] = "> " + line
	}

	return strings.Join(lines, "\n"), nil
}

func (r *markdownRenderer) codeBlock(node Node) (string, error) {
	var code strings.Builder
	for _, child := range node.Content {
		if child.Type != "text" {
			return "", fmt.Errorf("document: code block content must be text, got %q", child.Type)
		}
		code.WriteString(child.Text)
	}

	content := code.String()
	fence := strings.Repeat("`", max(3, maxBacktickRun(content)+1))
	language, _, _ := stringAttr(node.Attrs, "language")

	var builder strings.Builder
	builder.WriteString(fence)
	builder.WriteString(language)
	builder.WriteByte('\n')
	builder.WriteString(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		builder.WriteByte('\n')
	}
	builder.WriteString(fence)

	return builder.String(), nil
}

func maxBacktickRun(content string) int {
	longest, current := 0, 0
	for _, r := range content {
		if r == '`' {
			current++
			if current > longest {
				longest = current
			}
			continue
		}
		current = 0
	}
	return longest
}

func (r *markdownRenderer) image(node Node) (string, error) {
	src, _, _ := stringAttr(node.Attrs, "src")
	alt, _, _ := stringAttr(node.Attrs, "alt")

	if r.assetsDir == "" {
		return "![" + escapeAltText(alt) + "](" + src + ")", nil
	}

	mime, payload, err := splitDataURL(src)
	if err != nil {
		return "", fmt.Errorf("document: image src %v", err)
	}
	data, err := decodeBase64(payload)
	if err != nil {
		return "", fmt.Errorf("document: image src is not valid base64: %w", err)
	}

	extension := imageExtension(mime)
	name, err := r.writeAsset(data, extension)
	if err != nil {
		return "", err
	}

	link := path.Join(filepath.ToSlash(filepath.Base(r.assetsDir)), name)
	return "![" + escapeAltText(alt) + "](" + link + ")", nil
}

// writeAsset writes one image asset and returns its file name. With
// ContentHashNames the name comes from the bytes and an identical image is
// written only once, so repeated embeds share one file.
func (r *markdownRenderer) writeAsset(data []byte, extension string) (string, error) {
	if !r.hashAssets {
		r.assetCount++
		name := fmt.Sprintf("image-%d.%s", r.assetCount, extension)
		if err := fsx.WriteAtomic(filepath.Join(r.assetsDir, name), data, assetMode); err != nil {
			return "", fmt.Errorf("document: write image asset: %w", err)
		}
		return name, nil
	}

	sum := sha256.Sum256(data)
	name := "image-" + hex.EncodeToString(sum[:6]) + "." + extension
	if r.assetNames == nil {
		r.assetNames = make(map[string]string)
	}
	if existing, ok := r.assetNames[name]; ok {
		return existing, nil
	}
	if err := fsx.WriteAtomic(filepath.Join(r.assetsDir, name), data, assetMode); err != nil {
		return "", fmt.Errorf("document: write image asset: %w", err)
	}
	r.assetNames[name] = name

	return name, nil
}

func imageExtension(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	default:
		// splitDataURL already rejected everything else.
		return "bin"
	}
}

func escapeAltText(alt string) string {
	var builder strings.Builder
	for _, r := range alt {
		switch r {
		case '\\', '[', ']':
			builder.WriteByte('\\')
			builder.WriteRune(r)
		case '\n', '\r', '\t':
			builder.WriteByte(' ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func (r *markdownRenderer) table(node Node) (string, error) {
	rows := node.Content
	width := 0
	for _, row := range rows {
		columns := 0
		for _, cell := range row.Content {
			columns += colspan(cell)
		}
		if columns > width {
			width = columns
		}
	}
	if width == 0 {
		return "", nil
	}

	carry := make([]int, width)
	alignment := make([]string, width)
	grid := make([][]string, 0, len(rows))

	for _, row := range rows {
		carried := append([]int(nil), carry...)
		line := make([]string, width)
		column := 0

		for _, cell := range row.Content {
			for column < width && carry[column] > 0 {
				column++
			}
			if column >= width {
				break
			}

			text, err := r.cellText(cell)
			if err != nil {
				return "", err
			}
			line[column] = text

			span := colspan(cell)
			rowspan := rowspan(cell)
			cellAlignment, _, _ := stringAttr(cell.Attrs, "alignment")
			for offset := 0; offset < span && column+offset < width; offset++ {
				if alignment[column+offset] == "" {
					alignment[column+offset] = cellAlignment
				}
				if rowspan > 1 {
					carry[column+offset] = rowspan - 1
				}
			}
			column += span
		}

		grid = append(grid, line)
		for index := range carry {
			if carried[index] > 0 {
				carry[index]--
			}
		}
	}

	var builder strings.Builder
	builder.WriteString(tableLine(grid[0]))
	builder.WriteByte('\n')
	builder.WriteString(separatorLine(alignment))
	for _, line := range grid[1:] {
		builder.WriteByte('\n')
		builder.WriteString(tableLine(line))
	}

	return builder.String(), nil
}

func (r *markdownRenderer) cellText(cell Node) (string, error) {
	text, err := r.blocks(cell.Content, "", true)
	if err != nil {
		return "", err
	}

	lines := strings.Split(text, "\n")
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts = append(parts, line)
	}

	return strings.Join(parts, "<br>"), nil
}

func tableLine(cells []string) string {
	return "| " + strings.Join(cells, " | ") + " |"
}

func separatorLine(alignment []string) string {
	cells := make([]string, len(alignment))
	for index, value := range alignment {
		switch value {
		case "center":
			cells[index] = ":---:"
		case "right":
			cells[index] = "---:"
		default:
			cells[index] = "---"
		}
	}
	return tableLine(cells)
}

// htmlTable renders a GFM table as a raw HTML table. It is the only table form
// that can carry merged cells, per-cell blocks and alignment without loss.
func (r *markdownRenderer) htmlTable(node Node) (string, error) {
	var builder strings.Builder
	builder.WriteString("<table>\n")

	for rowIndex, row := range node.Content {
		switch rowIndex {
		case 0:
			builder.WriteString("<thead>\n")
		case 1:
			builder.WriteString("<tbody>\n")
		}

		builder.WriteString("<tr>")
		cellTag := "td"
		if rowIndex == 0 {
			cellTag = "th"
		}
		for _, cell := range row.Content {
			content, err := r.htmlCell(cell)
			if err != nil {
				return "", err
			}
			builder.WriteString("<" + cellTag)
			if span := colspan(cell); span > 1 {
				builder.WriteString(fmt.Sprintf(` colspan="%d"`, span))
			}
			if span := rowspan(cell); span > 1 {
				builder.WriteString(fmt.Sprintf(` rowspan="%d"`, span))
			}
			if alignment, _, _ := stringAttr(cell.Attrs, "alignment"); alignment != "" {
				builder.WriteString(` align="` + alignment + `"`)
			}
			builder.WriteString(">" + content + "</" + cellTag + ">")
		}
		builder.WriteString("</tr>\n")

		switch rowIndex {
		case 0:
			builder.WriteString("</thead>\n")
		default:
			if rowIndex == len(node.Content)-1 {
				builder.WriteString("</tbody>\n")
			}
		}
	}

	builder.WriteString("</table>")
	return builder.String(), nil
}

func (r *markdownRenderer) htmlCell(cell Node) (string, error) {
	parts := make([]string, 0, len(cell.Content))
	for _, block := range cell.Content {
		rendered, err := r.htmlBlock(block)
		if err != nil {
			return "", err
		}
		rendered = strings.TrimSpace(rendered)
		if rendered != "" {
			parts = append(parts, rendered)
		}
	}

	return strings.Join(parts, "<br>"), nil
}

func (r *markdownRenderer) htmlBlock(node Node) (string, error) {
	switch node.Type {
	case "paragraph":
		return r.htmlInline(node.Content)
	case "heading":
		inner, err := r.htmlInline(node.Content)
		if err != nil {
			return "", err
		}
		return "<strong>" + inner + "</strong>", nil
	case "codeBlock":
		content := ""
		for _, child := range node.Content {
			content += child.Text
		}
		return "<pre><code>" + html.EscapeString(content) + "</code></pre>", nil
	case "blockquote":
		inner, err := r.htmlCell(node)
		if err != nil {
			return "", err
		}
		return "<blockquote>" + inner + "</blockquote>", nil
	case "horizontalRule":
		return "<hr>", nil
	case "pageBreak":
		return "", nil
	case "image":
		src, _, _ := stringAttr(node.Attrs, "src")
		alt, _, _ := stringAttr(node.Attrs, "alt")
		return `<img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(alt) + `">`, nil
	case "bulletList", "orderedList", "taskList":
		tag := "ul"
		if node.Type == "orderedList" {
			tag = "ol"
		}
		var builder strings.Builder
		builder.WriteString("<" + tag + ">")
		for _, item := range node.Content {
			inner, err := r.htmlCell(item)
			if err != nil {
				return "", err
			}
			builder.WriteString("<li>" + inner + "</li>")
		}
		builder.WriteString("</" + tag + ">")
		return builder.String(), nil
	default:
		return "", fmt.Errorf("document: cannot render node type %q as an HTML table cell", node.Type)
	}
}

func (r *markdownRenderer) htmlInline(nodes []Node) (string, error) {
	var builder strings.Builder
	for _, node := range nodes {
		switch node.Type {
		case "text":
			rendered := html.EscapeString(node.Text)
			rendered = strings.ReplaceAll(rendered, "\n", "<br>")
			for index := len(node.Marks) - 1; index >= 0; index-- {
				rendered = htmlWrapMark(node.Marks[index], rendered)
			}
			builder.WriteString(rendered)
		case "hardBreak":
			builder.WriteString("<br>")
		default:
			return "", fmt.Errorf("document: cannot render inline node type %q as HTML", node.Type)
		}
	}

	return builder.String(), nil
}

func htmlWrapMark(mark Mark, text string) string {
	if text == "" {
		return ""
	}

	switch mark.Type {
	case "bold":
		return "<strong>" + text + "</strong>"
	case "italic":
		return "<em>" + text + "</em>"
	case "strike":
		return "<del>" + text + "</del>"
	case "underline":
		return "<u>" + text + "</u>"
	case "code":
		return "<code>" + text + "</code>"
	case "link":
		href, _, _ := stringAttr(mark.Attrs, "href")
		return `<a href="` + html.EscapeString(href) + `">` + text + "</a>"
	default:
		return text
	}
}

func colspan(cell Node) int {
	if value, present, err := intAttr(cell.Attrs, "colspan"); err == nil && present && value >= MinSpan {
		return value
	}
	return 1
}

func rowspan(cell Node) int {
	if value, present, err := intAttr(cell.Attrs, "rowspan"); err == nil && present && value >= MinSpan {
		return value
	}
	return 1
}

func headingLevel(node Node) int {
	if value, present, err := intAttr(node.Attrs, "level"); err == nil && present && value >= 1 && value <= MaxHeadingLevel {
		return value
	}
	return 1
}

func orderedListStart(node Node) int {
	if value, present, err := intAttr(node.Attrs, "start"); err == nil && present && value >= 1 {
		return value
	}
	return 1
}

type inlineState struct {
	atLineStart bool
}

func (r *markdownRenderer) inline(nodes []Node, inTable, atLineStart bool) (string, error) {
	state := &inlineState{atLineStart: atLineStart}

	var builder strings.Builder
	for _, node := range nodes {
		switch node.Type {
		case "text":
			builder.WriteString(r.text(node, inTable, state))
		case "hardBreak":
			if inTable {
				builder.WriteString("<br>")
				state.atLineStart = false
				continue
			}
			builder.WriteString("  \n")
			state.atLineStart = true
		default:
			return "", fmt.Errorf("document: cannot export inline node type %q to markdown", node.Type)
		}
	}

	return builder.String(), nil
}

func (r *markdownRenderer) text(node Node, inTable bool, state *inlineState) string {
	if node.Text == "" {
		return ""
	}

	marks := orderedMarks(node.Marks)

	var footnote *Mark
	if containsMark(marks, "footnote") {
		withoutFootnote := make([]Mark, 0, len(marks))
		for index := range marks {
			if marks[index].Type == "footnote" {
				note := marks[index]
				footnote = &note
				continue
			}
			withoutFootnote = append(withoutFootnote, marks[index])
		}
		marks = withoutFootnote
	}

	codeMarked := containsMark(marks, "code")

	rendered := node.Text
	if !codeMarked {
		rendered = escapeInlineText(node.Text, inTable, state)
	} else {
		// Code spans are literal and never escaped; the span fence grows to
		// fit any backticks the content already has.
		state.atLineStart = false
	}

	// Apply the innermost mark first so the fixed priority order becomes the
	// nesting order: link > bold > italic > strike > underline > code.
	for index := len(marks) - 1; index >= 0; index-- {
		rendered = wrapMark(marks[index], rendered)
	}

	if footnote != nil {
		rendered += r.footnoteRef(*footnote)
	}

	return rendered
}

// footnoteRef records a footnote and returns its [^n] reference. Footnotes are
// numbered in first-appearance reading order; identical texts share a number.
func (r *markdownRenderer) footnoteRef(mark Mark) string {
	text, _, _ := stringAttr(mark.Attrs, "text")
	text = strings.TrimSpace(text)
	if r.footnoteNumber == nil {
		r.footnoteNumber = make(map[string]int)
	}

	number, ok := r.footnoteNumber[text]
	if !ok {
		r.footnotes = append(r.footnotes, text)
		number = len(r.footnotes)
		r.footnoteNumber[text] = number
	}

	return "[^" + strconv.Itoa(number) + "]"
}

// footnoteDefinitions renders the trailing [^n]: text block, or "" when the
// document has no footnotes.
func (r *markdownRenderer) footnoteDefinitions() string {
	if len(r.footnotes) == 0 {
		return ""
	}

	lines := make([]string, len(r.footnotes))
	for index, text := range r.footnotes {
		state := &inlineState{atLineStart: true}
		lines[index] = "[^" + strconv.Itoa(index+1) + "]: " + escapeInlineText(text, false, state)
	}

	return strings.Join(lines, "\n")
}

var markPriority = map[string]int{
	"link":      0,
	"bold":      1,
	"italic":    2,
	"strike":    3,
	"underline": 4,
	"code":      5,
	"highlight": 6,
	"textStyle": 7,
	"footnote":  8,
}

// orderedMarks returns the marks in a fixed nesting order, independent of the
// order TipTap wrote them in, so the output is deterministic.
func orderedMarks(marks []Mark) []Mark {
	if len(marks) == 0 {
		return nil
	}

	ordered := make([]Mark, len(marks))
	copy(ordered, marks)
	sort.SliceStable(ordered, func(i, j int) bool {
		return markPriority[ordered[i].Type] < markPriority[ordered[j].Type]
	})

	return ordered
}

func containsMark(marks []Mark, markType string) bool {
	for _, mark := range marks {
		if mark.Type == markType {
			return true
		}
	}
	return false
}

func wrapMark(mark Mark, text string) string {
	if text == "" {
		return ""
	}

	switch mark.Type {
	case "bold":
		return "**" + text + "**"
	case "italic":
		return "*" + text + "*"
	case "strike":
		return "~~" + text + "~~"
	case "underline":
		return "<u>" + text + "</u>"
	case "code":
		return codeSpan(text)
	case "link":
		href, _, _ := stringAttr(mark.Attrs, "href")
		return "[" + text + "](" + linkDestination(href) + ")"
	default:
		// highlight and textStyle only carry a colour, which Markdown cannot
		// express. The text is preserved.
		return text
	}
}

func codeSpan(content string) string {
	fence := strings.Repeat("`", maxBacktickRun(content)+1)
	pad := ""
	if strings.HasPrefix(content, "`") || strings.HasSuffix(content, "`") ||
		strings.HasPrefix(content, " ") || strings.HasSuffix(content, " ") {
		pad = " "
	}
	return fence + pad + content + pad + fence
}

func linkDestination(href string) string {
	if strings.ContainsAny(href, "()<>") {
		return "<" + href + ">"
	}
	return href
}

func escapeInlineText(text string, inTable bool, state *inlineState) string {
	var builder strings.Builder
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if index > 0 {
			builder.WriteByte('\n')
			state.atLineStart = true
		}
		escapeInlineLine(&builder, line, inTable, state)
		if line != "" {
			state.atLineStart = false
		}
	}
	return builder.String()
}

func escapeInlineLine(builder *strings.Builder, line string, inTable bool, state *inlineState) {
	runes := []rune(line)
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		atStart := state.atLineStart && index == 0

		switch r {
		case '\\', '`', '*', '_', '[', ']', '~':
			builder.WriteByte('\\')
			builder.WriteRune(r)
			continue
		case '|':
			if inTable {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		case '<':
			// Escape only where "**<**" would start an HTML tag or comment.
			if startsHTML(runes[index+1:]) {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		case '#', '>':
			if atStart {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		case '-', '+', '=':
			if atStart && startsBlockMarker(runes[index:]) {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		case ' ':
			// A line that starts with spaces would become an indented code
			// block, or lose the space when re-rendered.
			if atStart {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
			continue
		}

		// A line starting with "1." or "1)" would become an ordered list item.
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
}

func startsHTML(rest []rune) bool {
	if len(rest) == 0 {
		return true
	}
	first := rest[0]
	return unicode.IsLetter(first) || first == '/' || first == '!' || first == '?'
}

// startsBlockMarker reports whether a line starting with these runes would open
// a list item, a thematic break or a setext heading.
func startsBlockMarker(rest []rune) bool {
	if len(rest) == 0 {
		return false
	}

	switch rest[0] {
	case '-', '+':
		if len(rest) == 1 || rest[1] == ' ' || rest[1] == '\t' {
			return true
		}
	}

	switch rest[0] {
	case '-', '=':
		for _, r := range rest {
			if r != rest[0] {
				return false
			}
		}
		return true
	}

	return false
}

func indentLines(text, indent string) string {
	if indent == "" {
		return text
	}

	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if line != "" {
			lines[index] = indent + line
		}
	}
	return strings.Join(lines, "\n")
}

func indentAfterFirstLine(text, indent string) string {
	lines := strings.Split(text, "\n")
	for index := 1; index < len(lines); index++ {
		if lines[index] != "" {
			lines[index] = indent + lines[index]
		}
	}
	return strings.Join(lines, "\n")
}
