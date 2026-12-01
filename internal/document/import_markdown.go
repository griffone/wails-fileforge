// Markdown import for the canonical document model.
//
// The importer is the mirror of the Markdown exporter: it parses GitHub
// flavoured Markdown with goldmark and walks the syntax tree into model nodes,
// so a document exported as Markdown and read back keeps its headings, marks,
// lists, tables, code, footnotes and inline images.
//
// What Markdown cannot represent, and therefore cannot be imported:
//   - a page break is only recognised as the exporter's own
//     "<!-- page-break -->" comment; any other HTML block or inline tag is
//     dropped with a warning;
//   - highlight and textStyle colours have no Markdown syntax, so imported
//     text keeps its words but loses its colour;
//   - heading alignment and named paragraph styles other than a caption (which
//     the exporter writes as an italic line) do not survive;
//   - merged table cells are read back as a plain grid, because a GFM table has
//     no colspan or rowspan;
//   - an image that is not inline becomes a block image: Markdown allows an
//     image in the middle of a paragraph, the model only allows it as a block;
//   - remote images are never downloaded, and relative paths resolve against
//     ImportOptions.BaseDir. Missing files and unsupported formats are dropped;
//   - links are accepted only for http, https, mailto and relative targets;
//     any other scheme is dropped and the label is kept as plain text.
package document

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// ImportOptions configures an importer.
type ImportOptions struct {
	// BaseDir resolves relative image paths. Empty means the current working
	// directory.
	BaseDir string
}

// ImportMarkdown parses Markdown into the canonical document model. The
// returned warnings describe everything the import could not represent, in
// reading order; they never abort the import.
func ImportMarkdown(data []byte, opts ImportOptions) (*Document, []string, error) {
	parser := goldmark.New(goldmark.WithExtensions(
		extension.GFM,
		extension.Footnote,
		extension.TaskList,
		extension.Table,
	))
	root := parser.Parser().Parse(text.NewReader(data))

	importer := &markdownImporter{
		source:        data,
		baseDir:       strings.TrimSpace(opts.BaseDir),
		footnoteTexts: make(map[int]string),
	}
	importer.collectFootnotes(root)

	content, err := importer.blocks(root)
	if err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import markdown: %w", err)
	}

	settings := Settings{}.Normalized()
	if title := strings.TrimSpace(importer.title); title != "" {
		settings.Title = title
	}

	doc := &Document{
		Version:  CurrentVersion,
		Settings: settings,
		Content:  Node{Type: "doc", Content: content},
	}
	if err := doc.Validate(); err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import markdown: %w", err)
	}

	return doc, importer.warnings, nil
}

type markdownImporter struct {
	source  []byte
	baseDir string

	title         string
	footnoteTexts map[int]string

	warnings []string
	warned   map[string]bool
}

func (i *markdownImporter) warn(message string) {
	if i.warned == nil {
		i.warned = make(map[string]bool)
	}
	if i.warned[message] {
		return
	}
	i.warned[message] = true
	i.warnings = append(i.warnings, message)
}

// collectFootnotes records the text of every footnote definition. Footnote
// references look the text up by index; identical definitions keep one text,
// matching the exporters' deduplication by text.
func (i *markdownImporter) collectFootnotes(root ast.Node) {
	for list := root.FirstChild(); list != nil; list = list.NextSibling() {
		footnotes, ok := list.(*extast.FootnoteList)
		if !ok {
			continue
		}
		for item := footnotes.FirstChild(); item != nil; item = item.NextSibling() {
			note, ok := item.(*extast.Footnote)
			if !ok {
				continue
			}
			content := i.footnoteText(note)
			if content == "" {
				i.warn("An empty footnote definition was dropped.")
				continue
			}
			i.footnoteTexts[note.Index] = content
		}
	}
}

// footnoteText flattens a footnote definition to one line. The model's footnote
// mark is text-only and rejects control characters, so block and line breaks
// become spaces.
func (i *markdownImporter) footnoteText(note *extast.Footnote) string {
	var parts []string
	for block := note.FirstChild(); block != nil; block = block.NextSibling() {
		if content := strings.TrimSpace(i.plainText(block)); content != "" {
			parts = append(parts, content)
		}
	}

	content := strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	if utf8.RuneCountInString(content) > maxFootnoteTextRunes {
		i.warn(fmt.Sprintf("A footnote was shortened to %d characters.", maxFootnoteTextRunes))
		content = string([]rune(content)[:maxFootnoteTextRunes])
	}

	return content
}

// plainText returns the text of any subtree without marks, skips footnote
// backlinks and image alt text, and turns line breaks into spaces.
func (i *markdownImporter) plainText(node ast.Node) string {
	var builder strings.Builder
	_ = ast.Walk(node, func(current ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch value := current.(type) {
		case *ast.Text:
			builder.WriteString(i.resolveText(value))
			if value.HardLineBreak() || value.SoftLineBreak() {
				builder.WriteByte(' ')
			}
		case *ast.String:
			builder.Write(value.Value)
		case *ast.CodeSpan:
			builder.WriteString(i.codeSpanText(value))

			return ast.WalkSkipChildren, nil
		case *ast.Image:
			// Keep walking so the alt text is part of plain text.
		case *extast.FootnoteBacklink:
			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	return builder.String()
}

// resolveText unescapes a Text segment the way goldmark's renderers do, but
// without HTML escaping, so the imported text is exactly what the reader sees.
func (i *markdownImporter) resolveText(node *ast.Text) string {
	value := node.Segment.Value(i.source)
	value = util.UnescapePunctuations(value)
	value = util.ResolveNumericReferences(value)
	value = util.ResolveEntityNames(value)

	return string(value)
}

func (i *markdownImporter) codeSpanText(node *ast.CodeSpan) string {
	var builder strings.Builder
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		segment, ok := child.(*ast.Text)
		if !ok {
			continue
		}
		value := segment.Segment.Value(i.source)
		if bytes.HasSuffix(value, []byte("\n")) {
			builder.Write(value[:len(value)-1])
			builder.WriteByte(' ')
			continue
		}
		builder.Write(value)
	}

	return builder.String()
}

func (i *markdownImporter) blocks(parent ast.Node) ([]Node, error) {
	var nodes []Node
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		produced, err := i.block(child)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, produced...)
	}

	return nodes, nil
}

func (i *markdownImporter) block(node ast.Node) ([]Node, error) {
	switch value := node.(type) {
	case *ast.Heading:
		return i.heading(value)
	case *ast.Paragraph:
		return i.paragraph(value)
	case *ast.TextBlock:
		// A tight list item holds its text in a TextBlock instead of a
		// Paragraph. The model has no such distinction.
		return i.paragraph(value)
	case *ast.Blockquote:
		return i.blockquote(value)
	case *ast.List:
		return i.list(value)
	case *ast.FencedCodeBlock:
		return i.codeBlock(value, value.Language(i.source)), nil
	case *ast.CodeBlock:
		return i.codeBlock(value, nil), nil
	case *ast.ThematicBreak:
		return []Node{{Type: "horizontalRule"}}, nil
	case *ast.HTMLBlock:
		return i.htmlBlock(value), nil
	case *extast.Table:
		return i.table(value)
	case *extast.FootnoteList:
		return nil, nil
	default:
		i.warn(fmt.Sprintf("An unsupported Markdown block (%s) was dropped.", node.Kind().String()))

		return nil, nil
	}
}

func (i *markdownImporter) heading(node *ast.Heading) ([]Node, error) {
	level := node.Level
	if level > MaxHeadingLevel {
		i.warn(fmt.Sprintf("Heading level %d was clamped to %d.", level, MaxHeadingLevel))
		level = MaxHeadingLevel
	}

	builder := i.newInlineBuilder()
	builder.walk(node, nil)
	if len(builder.images) > 0 {
		i.warn("Images inside headings are not supported and were dropped.")
	}
	if len(builder.nodes) == 0 {
		return nil, nil
	}

	if node.Level == 1 && i.title == "" {
		i.title = plainTextOf(builder.nodes)
	}

	return []Node{{
		Type:    "heading",
		Attrs:   map[string]any{"level": level},
		Content: builder.nodes,
	}}, nil
}

func (i *markdownImporter) paragraph(node ast.Node) ([]Node, error) {
	builder := i.newInlineBuilder()
	builder.walk(node, nil)

	var nodes []Node
	if len(builder.nodes) > 0 {
		nodes = append(nodes, Node{Type: "paragraph", Content: builder.nodes})
	}
	// The model has no inline image, so an image inside a paragraph becomes a
	// block image that follows the text.
	nodes = append(nodes, builder.images...)

	return nodes, nil
}

func (i *markdownImporter) blockquote(node *ast.Blockquote) ([]Node, error) {
	content, err := i.blocks(node)
	if err != nil {
		return nil, err
	}

	return []Node{{Type: "blockquote", Content: content}}, nil
}

func (i *markdownImporter) list(node *ast.List) ([]Node, error) {
	baseType := "bulletList"
	if node.IsOrdered() {
		baseType = "orderedList"
	}

	// GFM lets a single list mix task items with plain items, while the model
	// keeps a task list and a bullet list apart. Consecutive items of the same
	// kind stay in one list; a change starts a new one, so a mixed source list
	// round-trips to the lists the exporter wrote.
	var lists []Node
	var current *Node

	itemIndex := 0
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		item, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}

		checked, hasCheckbox := taskItemChecked(item)
		task := hasCheckbox && !node.IsOrdered()

		listType := baseType
		if task {
			listType = "taskList"
		}
		if current == nil || current.Type != listType {
			attrs := map[string]any{}
			if baseType == "orderedList" {
				start := node.Start + itemIndex
				if start > 1 {
					attrs["start"] = start
				}
			}
			lists = append(lists, Node{Type: listType, Attrs: attrs})
			current = &lists[len(lists)-1]
		}

		itemType := "listItem"
		itemAttrs := map[string]any{}
		if task {
			itemType = "taskItem"
			itemAttrs["checked"] = checked
		}

		content, err := i.blocks(item)
		if err != nil {
			return nil, err
		}
		current.Content = append(current.Content, Node{Type: itemType, Attrs: itemAttrs, Content: content})
		itemIndex++
	}

	return lists, nil
}

func taskItemChecked(item *ast.ListItem) (bool, bool) {
	block := item.FirstChild()
	if block == nil || (block.Kind() != ast.KindTextBlock && block.Kind() != ast.KindParagraph) {
		return false, false
	}

	inline := block.FirstChild()
	if inline == nil {
		return false, false
	}
	box, ok := inline.(*extast.TaskCheckBox)
	if !ok {
		return false, false
	}

	return box.IsChecked, true
}

func (i *markdownImporter) codeBlock(node ast.Node, language []byte) []Node {
	attrs := map[string]any{}
	if codeLanguage := strings.TrimSpace(string(language)); codeLanguage != "" {
		if validCodeLanguage(codeLanguage) {
			attrs["language"] = codeLanguage
		} else {
			i.warn(fmt.Sprintf("The code block language %q is not supported and was dropped.", codeLanguage))
		}
	}

	content := i.blockText(node)
	code := Node{Type: "codeBlock", Attrs: attrs}
	if content != "" {
		code.Content = []Node{{Type: "text", Text: content}}
	}

	return []Node{code}
}

// blockText joins the source lines of a code or HTML block. Code line segments
// include their line endings, so the reconstructed text keeps the trailing
// newline the exporter expects.
func (i *markdownImporter) blockText(node ast.Node) string {
	var builder strings.Builder
	lines := node.Lines()
	for index := 0; index < lines.Len(); index++ {
		segment := lines.At(index)
		builder.Write(segment.Value(i.source))
	}

	return builder.String()
}

// table converts a GFM table. Goldmark applies the separator alignment to
// every cell of a column, so the alignment attribute is set per cell and the
// exporter recovers the column alignment from the first present value.
func (i *markdownImporter) table(node *extast.Table) ([]Node, error) {
	var rows []Node
	for rowNode := node.FirstChild(); rowNode != nil; rowNode = rowNode.NextSibling() {
		cellType := "tableCell"
		switch rowNode.(type) {
		case *extast.TableHeader:
			cellType = "tableHeader"
		case *extast.TableRow:
		default:
			continue
		}

		var cells []Node
		for cellNode := rowNode.FirstChild(); cellNode != nil; cellNode = cellNode.NextSibling() {
			cell, ok := cellNode.(*extast.TableCell)
			if !ok {
				continue
			}

			builder := i.newInlineBuilder()
			builder.walk(cell, nil)

			attrs := map[string]any{}
			if alignment := alignmentName(cell.Alignment); alignment != "" {
				attrs["alignment"] = alignment
			}

			var content []Node
			if len(builder.nodes) > 0 {
				content = append(content, Node{Type: "paragraph", Content: builder.nodes})
			}
			content = append(content, builder.images...)

			cells = append(cells, Node{Type: cellType, Attrs: attrs, Content: content})
		}
		if len(cells) == 0 {
			continue
		}

		rows = append(rows, Node{Type: "tableRow", Content: cells})
	}

	if len(rows) == 0 {
		return nil, nil
	}

	return []Node{{Type: "table", Content: rows}}, nil
}

func alignmentName(alignment extast.Alignment) string {
	switch alignment {
	case extast.AlignLeft:
		return "left"
	case extast.AlignRight:
		return "right"
	case extast.AlignCenter:
		return "center"
	default:
		return ""
	}
}

func (i *markdownImporter) htmlBlock(node *ast.HTMLBlock) []Node {
	content := i.blockText(node)
	if node.HasClosure() {
		segment := node.ClosureLine
		content += string(segment.Value(i.source))
	}

	// The Markdown exporter writes a page break as this exact comment. Any
	// other HTML block has no model equivalent and is dropped.
	if strings.TrimSpace(content) == pageBreakMarkdown {
		return []Node{{Type: "pageBreak"}}
	}

	i.warn(fmt.Sprintf("HTML block %s was dropped.", quoteSnippet(content)))

	return nil
}

type markdownInlineBuilder struct {
	importer *markdownImporter
	nodes    []Node
	images   []Node

	// underline tracks the exporter's <u>...</u> form, the only inline HTML
	// the importer understands. Goldmark delivers the opening and closing
	// tags as sibling RawHTML nodes, so the depth lives on the builder.
	underline int
}

func (i *markdownImporter) newInlineBuilder() *markdownInlineBuilder {
	return &markdownInlineBuilder{importer: i}
}

func (b *markdownInlineBuilder) walk(parent ast.Node, marks []Mark) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		b.node(child, marks)
	}
}

func (b *markdownInlineBuilder) node(node ast.Node, marks []Mark) {
	if b.underline > 0 {
		marks = withMark(marks, Mark{Type: "underline"})
	}

	switch value := node.(type) {
	case *ast.Text:
		text := b.importer.resolveText(value)
		if value.SoftLineBreak() {
			text += "\n"
		}
		b.nodes = appendTextNode(b.nodes, text, marks)
		if value.HardLineBreak() {
			b.nodes = append(b.nodes, Node{Type: "hardBreak"})
		}

	case *ast.String:
		b.nodes = appendTextNode(b.nodes, string(value.Value), marks)

	case *ast.Emphasis:
		mark := Mark{Type: "italic"}
		if value.Level == 2 {
			mark = Mark{Type: "bold"}
		}
		b.walk(value, appendMark(marks, mark))

	case *extast.Strikethrough:
		b.walk(value, appendMark(marks, Mark{Type: "strike"}))

	case *ast.CodeSpan:
		b.nodes = appendTextNode(b.nodes, b.importer.codeSpanText(value), appendMark(marks, Mark{Type: "code"}))

	case *ast.Link:
		href := string(value.Destination)
		if b.importer.acceptLink(href) {
			b.walk(value, appendMark(marks, Mark{Type: "link", Attrs: map[string]any{"href": href}}))
			return
		}
		b.walk(value, marks)

	case *ast.AutoLink:
		href := string(value.URL(b.importer.source))
		if value.AutoLinkType == ast.AutoLinkEmail {
			href = "mailto:" + href
		}
		label := string(value.Label(b.importer.source))
		if b.importer.acceptLink(href) {
			b.nodes = appendTextNode(b.nodes, label, appendMark(marks, Mark{Type: "link", Attrs: map[string]any{"href": href}}))
			return
		}
		b.nodes = appendTextNode(b.nodes, label, marks)

	case *ast.Image:
		b.image(value, marks)

	case *ast.RawHTML:
		b.rawHTML(value, marks)

	case *extast.TaskCheckBox:
		// The list importer turns the checkbox into a task item.

	case *extast.FootnoteLink:
		b.footnote(value)

	case *extast.FootnoteBacklink:
		// Only present inside a footnote definition, which is flattened.

	default:
		if text := node.Text(b.importer.source); len(text) > 0 {
			b.nodes = appendTextNode(b.nodes, string(text), marks)
			return
		}
		b.importer.warn(fmt.Sprintf("An unsupported Markdown inline node (%s) was dropped.", node.Kind().String()))
	}
}

func appendMark(marks []Mark, mark Mark) []Mark {
	extended := make([]Mark, len(marks), len(marks)+1)
	copy(extended, marks)
	extended = append(extended, mark)

	return extended
}

// withMark adds a mark unless an identical type is already present. It keeps
// the underline state from being applied twice when an underlined span
// contains emphasis.
func withMark(marks []Mark, mark Mark) []Mark {
	if containsMark(marks, mark.Type) {
		return marks
	}

	return appendMark(marks, mark)
}

// rawHTML keeps the exporter's <u> underline form and drops any other inline
// HTML with a warning.
func (b *markdownInlineBuilder) rawHTML(node *ast.RawHTML, _ []Mark) {
	raw := strings.ToLower(strings.TrimSpace(b.importer.rawHTMLText(node)))
	switch raw {
	case "<u>":
		b.underline++
	case "</u>":
		if b.underline > 0 {
			b.underline--
		}
	default:
		b.importer.warn(fmt.Sprintf("Inline HTML %s was dropped.", quoteSnippet(raw)))
	}
}

func (i *markdownImporter) rawHTMLText(node *ast.RawHTML) string {
	var builder strings.Builder
	for index := 0; index < node.Segments.Len(); index++ {
		segment := node.Segments.At(index)
		builder.Write(segment.Value(i.source))
	}

	return builder.String()
}

func (b *markdownInlineBuilder) image(node *ast.Image, marks []Mark) {
	if len(marks) > 0 {
		b.importer.warn("Marks on an image were dropped.")
	}

	src, ok := b.importer.imageSource(string(node.Destination))
	if !ok {
		return
	}

	attrs := map[string]any{"src": src}
	if alt := strings.TrimSpace(b.importer.plainText(node)); alt != "" {
		attrs["alt"] = alt
	}
	if title := strings.TrimSpace(string(node.Title)); title != "" {
		attrs["title"] = title
	}

	b.images = append(b.images, Node{Type: "image", Attrs: attrs})
}

func (b *markdownInlineBuilder) footnote(node *extast.FootnoteLink) {
	content, ok := b.importer.footnoteTexts[node.Index]
	if !ok || content == "" {
		b.importer.warn("A footnote reference without a definition was dropped.")
		return
	}

	mark := Mark{Type: "footnote", Attrs: map[string]any{"text": content}}
	// TipTap attaches a footnote to the text immediately before the
	// reference. The exporters read the mark from a text node, so the mark
	// goes on the preceding text node, or on an empty one at the start of a
	// block.
	if len(b.nodes) > 0 && b.nodes[len(b.nodes)-1].Type == "text" && !containsMark(b.nodes[len(b.nodes)-1].Marks, "footnote") {
		last := &b.nodes[len(b.nodes)-1]
		last.Marks = appendMark(last.Marks, mark)
		return
	}

	b.nodes = append(b.nodes, Node{Type: "text", Marks: []Mark{mark}})
}

// acceptLink keeps http, https, mailto and relative destinations. The model
// rejects script and data URLs, so any other scheme is warned about and its
// label is kept as plain text.
func (i *markdownImporter) acceptLink(href string) bool {
	href = strings.TrimSpace(href)
	if href == "" {
		i.warn("A link with an empty destination was imported as plain text.")
		return false
	}

	colon := strings.IndexByte(href, ':')
	if colon <= 0 || !isScheme(href[:colon]) {
		return true
	}

	switch strings.ToLower(href[:colon]) {
	case "http", "https", "mailto":
		return true
	default:
		i.warn(fmt.Sprintf("The link %s uses an unsupported scheme and was imported as plain text.", quoteSnippet(href)))
		return false
	}
}

// imageSource resolves an image destination to a model data URL. Data URLs are
// validated in place, relative paths are read from BaseDir, and remote or
// unsupported images are dropped with a warning.
func (i *markdownImporter) imageSource(destination string) (string, bool) {
	destination = strings.TrimSpace(destination)
	if destination == "" {
		i.warn("An image with an empty destination was dropped.")
		return "", false
	}

	if strings.HasPrefix(strings.ToLower(destination), "data:") {
		return i.validateDataURL(destination)
	}

	lower := strings.ToLower(destination)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "//") {
		i.warn(fmt.Sprintf("Remote image %s was not downloaded and was dropped.", quoteSnippet(destination)))
		return "", false
	}
	if colon := strings.IndexByte(destination, ':'); colon > 0 && isScheme(destination[:colon]) {
		i.warn(fmt.Sprintf("Image %s uses an unsupported scheme and was dropped.", quoteSnippet(destination)))
		return "", false
	}

	path := destination
	if unescaped, err := url.PathUnescape(destination); err == nil {
		path = unescaped
	}
	if cut := strings.IndexAny(path, "?#"); cut >= 0 {
		path = path[:cut]
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(i.baseDir, filepath.FromSlash(path))
	}
	path = filepath.Clean(path)

	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		i.warn(fmt.Sprintf("Image file %s was not found and was dropped.", quoteSnippet(path)))
		return "", false
	}
	if info.Size() >= MaxImageBytes {
		i.warn(fmt.Sprintf("Image file %s exceeds the %d byte limit and was dropped.", quoteSnippet(path), MaxImageBytes))
		return "", false
	}

	data, err := os.ReadFile(path)
	if err != nil {
		i.warn(fmt.Sprintf("Image file %s could not be read and was dropped.", quoteSnippet(path)))
		return "", false
	}

	src, ok := imageDataURL(data)
	if !ok {
		i.warn(fmt.Sprintf("Image file %s is not a PNG, JPEG, GIF or WebP image and was dropped.", quoteSnippet(path)))
		return "", false
	}

	return src, true
}

func (i *markdownImporter) validateDataURL(src string) (string, bool) {
	if _, payload, err := splitDataURL(src); err != nil {
		i.warn(fmt.Sprintf("The data URL %s is not a supported image and was dropped.", quoteSnippet(src)))
		return "", false
	} else if data, err := decodeBase64(payload); err != nil || len(data) == 0 || len(data) >= MaxImageBytes {
		i.warn("An image data URL was invalid or too large and was dropped.")
		return "", false
	}

	return src, true
}
