// HTML to canonical document conversion.
//
// The converter walks the DOM and builds the same canonical model the editor
// uses, so HTML, EPUB and DOCX all export through one Markdown renderer. It
// keeps the elements a Markdown reader expects (headings, paragraphs, lists,
// links, images, tables, blockquotes and pre/code) and records a warning for
// everything it cannot represent instead of dropping it silently.
package engine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"fileforge-desktop/internal/document"
	"fileforge-desktop/internal/platform/mimetype"
)

// htmlBlockTags are the elements that start a block. An img is block-level in
// the model, so it flushes any inline run before it appears.
var htmlBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"dd": true, "details": true, "dialog": true, "div": true, "dl": true,
	"dt": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hgroup": true,
	"hr": true, "li": true, "main": true, "nav": true, "ol": true,
	"p": true, "pre": true, "section": true, "summary": true,
	"table": true, "ul": true,
}

// htmlSkipTags are elements whose text is never content.
var htmlSkipTags = map[string]bool{
	"audio": true, "base": true, "button": true, "canvas": true, "embed": true,
	"head": true, "iframe": true, "input": true, "link": true, "map": true,
	"meta": true, "noscript": true, "object": true, "option": true,
	"script": true, "select": true, "source": true, "style": true,
	"svg": true, "template": true, "textarea": true, "title": true,
	"track": true, "video": true,
}

const (
	// htmlMaxDepth leaves room below the model's own depth limit for the block
	// wrappers a cell, list item or blockquote adds.
	htmlMaxDepth = 40
	// htmlMaxImageBytes matches the model's embedded image limit.
	htmlMaxImageBytes = document.MaxImageBytes
)

// htmlImageLoader returns image bytes for a source reference. reason explains a
// nil result and becomes a warning.
type htmlImageLoader func(src string) (data []byte, reason string)

// htmlDocument parses an HTML file into a canonical document.
func htmlDocument(data []byte, baseDir string) (*document.Document, []string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}

	builder := newHTMLModelBuilder(newFileImageLoader(baseDir))
	body := findElement(root, "body")
	if body == nil {
		body = root
	}

	doc := &document.Document{
		Version:  document.CurrentVersion,
		Settings: document.Settings{Title: cleanTitle(findTitle(root))},
		Content:  document.Node{Type: "doc", Content: builder.blocksOf(body, 0)},
	}
	if err := doc.Validate(); err != nil {
		return nil, builder.warnings, err
	}

	return doc, builder.warnings, nil
}

func findElement(root *html.Node, tag string) *html.Node {
	if root.Type == html.ElementNode && root.Data == tag {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findElement(child, tag); found != nil {
			return found
		}
	}

	return nil
}

func findTitle(root *html.Node) string {
	title := findElement(root, "title")
	if title == nil {
		return ""
	}

	return strings.TrimSpace(textContent(title))
}

// textContent returns the raw text of a subtree with whitespace collapsed.
func textContent(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)

	return strings.Join(strings.Fields(builder.String()), " ")
}

type htmlModelBuilder struct {
	loadImage htmlImageLoader
	warnings  []string
	warned    map[string]bool
}

func newHTMLModelBuilder(loadImage htmlImageLoader) *htmlModelBuilder {
	return &htmlModelBuilder{loadImage: loadImage, warned: make(map[string]bool)}
}

func (b *htmlModelBuilder) warn(message string) {
	if b.warned[message] {
		return
	}
	b.warned[message] = true
	b.warnings = append(b.warnings, message)
}

// blocksOf builds the block nodes of one container. Inline runs become
// paragraphs, and an image inside an inline run splits the paragraph so the
// image keeps its own block.
func (b *htmlModelBuilder) blocksOf(container *html.Node, depth int) []document.Node {
	if depth > htmlMaxDepth {
		b.warn("Content nested deeper than the document model supports was dropped.")
		return nil
	}

	nodes := make([]document.Node, 0, 4)
	inline := make([]document.Node, 0, 4)

	flush := func() {
		trimmed := trimInline(inline)
		inline = nil
		if len(trimmed) == 0 {
			return
		}
		nodes = append(nodes, document.Node{Type: "paragraph", Content: trimmed})
	}
	emit := func(entry document.Node) {
		if entry.Type == "image" {
			flush()
			nodes = append(nodes, entry)
			return
		}
		inline = appendInlineNode(inline, entry)
	}

	for child := container.FirstChild; child != nil; child = child.NextSibling {
		switch child.Type {
		case html.TextNode:
			emit(document.Node{Type: "text", Text: collapseInlineSpace(child.Data)})
		case html.ElementNode:
			tag := strings.ToLower(child.Data)
			if htmlSkipTags[tag] {
				continue
			}
			if htmlBlockTags[tag] {
				flush()
				nodes = append(nodes, b.block(child, depth+1)...)
				continue
			}
			b.walkInline(child, nil, depth+1, emit)
		}
	}
	flush()

	return nodes
}

func (b *htmlModelBuilder) block(node *html.Node, depth int) []document.Node {
	tag := strings.ToLower(node.Data)

	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(tag[1] - '0')
		if level > document.MaxHeadingLevel {
			b.warn(fmt.Sprintf("Heading levels deeper than %d were flattened to level %d.", document.MaxHeadingLevel, document.MaxHeadingLevel))
			level = document.MaxHeadingLevel
		}
		return b.textBlocks(node, depth, func(content []document.Node) document.Node {
			return document.Node{
				Type:    "heading",
				Attrs:   map[string]any{"level": level},
				Content: content,
			}
		})

	case "p":
		return b.textBlocks(node, depth, func(content []document.Node) document.Node {
			return document.Node{Type: "paragraph", Content: content}
		})

	case "figcaption":
		return b.textBlocks(node, depth, func(content []document.Node) document.Node {
			return document.Node{Type: "paragraph", Attrs: map[string]any{"style": "caption"}, Content: content}
		})

	case "ul", "ol":
		return b.list(node, depth)

	case "li":
		content := b.blocksOf(node, depth+1)
		if len(content) == 0 {
			content = []document.Node{{Type: "paragraph"}}
		}
		return content

	case "dt", "summary":
		content := b.blocksOf(node, depth+1)
		if len(content) > 0 && content[0].Type == "paragraph" {
			content[0].Content = boldInline(content[0].Content)
		}
		return content

	case "dd":
		return b.blocksOf(node, depth+1)

	case "blockquote":
		inner := b.blocksOf(node, depth+1)
		if len(inner) == 0 {
			return nil
		}
		return []document.Node{{Type: "blockquote", Content: inner}}

	case "pre":
		return b.preformatted(node)

	case "table":
		return b.table(node, depth)

	case "hr":
		return []document.Node{{Type: "horizontalRule"}}

	case "img":
		if image, ok := b.imageNode(node); ok {
			return []document.Node{image}
		}
		return nil

	default:
		return b.blocksOf(node, depth+1)
	}
}

// textBlocks converts an element whose content is inline into blocks. An image
// inside the run flushes the current paragraph, so `text <img> more` becomes
// paragraph, image, paragraph in document order.
func (b *htmlModelBuilder) textBlocks(node *html.Node, depth int, makeBlock func([]document.Node) document.Node) []document.Node {
	blocks := make([]document.Node, 0, 2)
	inline := make([]document.Node, 0, 4)

	flush := func() {
		trimmed := trimInline(inline)
		inline = nil
		if len(trimmed) == 0 {
			return
		}
		blocks = append(blocks, makeBlock(trimmed))
	}

	b.walkInline(node, nil, depth, func(entry document.Node) {
		if entry.Type == "image" {
			flush()
			blocks = append(blocks, entry)
			return
		}
		inline = appendInlineNode(inline, entry)
	})
	flush()

	return blocks
}

// walkInline emits the inline content of a container in order. Text, hard
// breaks and images are the only entries; marks are carried as parameters.
func (b *htmlModelBuilder) walkInline(container *html.Node, marks []document.Mark, depth int, emit func(document.Node)) {
	if depth > htmlMaxDepth {
		b.warn("Content nested deeper than the document model supports was dropped.")
		return
	}

	for child := container.FirstChild; child != nil; child = child.NextSibling {
		switch child.Type {
		case html.TextNode:
			if text := collapseInlineSpace(child.Data); text != "" {
				emit(document.Node{Type: "text", Text: text, Marks: marks})
			}
		case html.ElementNode:
			b.walkInlineElement(child, marks, depth+1, emit)
		}
	}
}

func (b *htmlModelBuilder) walkInlineElement(node *html.Node, marks []document.Mark, depth int, emit func(document.Node)) {
	tag := strings.ToLower(node.Data)
	if htmlSkipTags[tag] {
		return
	}

	switch tag {
	case "br":
		emit(document.Node{Type: "hardBreak"})
	case "img":
		if image, ok := b.imageNode(node); ok {
			emit(image)
		}
	case "code", "kbd", "samp", "tt":
		emit(document.Node{
			Type:  "text",
			Text:  strings.ReplaceAll(textContent(node), "\n", " "),
			Marks: appendMark(marks, document.Mark{Type: "code"}),
		})
	case "strong", "b":
		b.walkInline(node, appendMark(marks, document.Mark{Type: "bold"}), depth, emit)
	case "em", "i", "cite", "dfn", "var":
		b.walkInline(node, appendMark(marks, document.Mark{Type: "italic"}), depth, emit)
	case "u", "ins":
		b.walkInline(node, appendMark(marks, document.Mark{Type: "underline"}), depth, emit)
	case "s", "strike", "del":
		b.walkInline(node, appendMark(marks, document.Mark{Type: "strike"}), depth, emit)
	case "a":
		href := strings.TrimSpace(attrValue(node, "href"))
		if href == "" || !validHTMLHref(href) {
			b.warn("A link with an unsupported destination was kept as plain text.")
			b.walkInline(node, marks, depth, emit)
			return
		}
		if findElement(node, "img") != nil {
			b.warn("A link around an image was dropped because a Markdown image cannot also be a link.")
		}
		b.walkInline(node, appendMark(marks, document.Mark{
			Type:  "link",
			Attrs: map[string]any{"href": href},
		}), depth, emit)
	default:
		if htmlBlockTags[tag] {
			b.warn("A block element inside inline content was flattened into text.")
		}
		b.walkInline(node, marks, depth, emit)
	}
}

func (b *htmlModelBuilder) list(node *html.Node, depth int) []document.Node {
	listType := "bulletList"
	attrs := map[string]any{}
	if strings.EqualFold(node.Data, "ol") {
		listType = "orderedList"
		if start := attrValue(node, "start"); start != "" {
			if value, err := strconv.Atoi(strings.TrimSpace(start)); err == nil && value >= 1 {
				attrs["start"] = value
			}
		}
	}

	items := make([]document.Node, 0, 4)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || !strings.EqualFold(child.Data, "li") {
			continue
		}
		content := b.blocksOf(child, depth+1)
		if len(content) == 0 {
			content = []document.Node{{Type: "paragraph"}}
		}
		items = append(items, document.Node{Type: "listItem", Content: content})
	}
	if len(items) == 0 {
		return nil
	}

	list := document.Node{Type: listType, Content: items}
	if len(attrs) > 0 {
		list.Attrs = attrs
	}

	return []document.Node{list}
}

func (b *htmlModelBuilder) preformatted(node *html.Node) []document.Node {
	language := ""
	if code := findElement(node, "code"); code != nil {
		language = codeLanguage(attrValue(code, "class"))
	}

	content := strings.ReplaceAll(textContentPreserve(node), "\r\n", "\n")
	content = strings.TrimSuffix(content, "\n")

	block := document.Node{Type: "codeBlock", Content: []document.Node{{Type: "text", Text: content}}}
	if language != "" {
		block.Attrs = map[string]any{"language": language}
	}

	return []document.Node{block}
}

// codeLanguage reads "language-go" or "lang-go" from a class attribute.
func codeLanguage(class string) string {
	for _, value := range strings.Fields(class) {
		for _, prefix := range []string{"language-", "lang-"} {
			if strings.HasPrefix(value, prefix) {
				candidate := strings.TrimPrefix(value, prefix)
				if candidate != "" && !strings.ContainsAny(candidate, " \t\r\n`") {
					return candidate
				}
			}
		}
	}

	return ""
}

// textContentPreserve returns the text of a subtree without collapsing the
// whitespace inside it, which is what a code block needs.
func textContentPreserve(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)

	return builder.String()
}

func (b *htmlModelBuilder) table(node *html.Node, depth int) []document.Node {
	rows := collectTableRows(node)
	if len(rows) == 0 {
		return nil
	}

	tableRows := make([]document.Node, 0, len(rows))
	for _, row := range rows {
		cells := make([]document.Node, 0, 4)
		for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != html.ElementNode {
				continue
			}
			cellTag := strings.ToLower(cell.Data)
			if cellTag != "td" && cellTag != "th" {
				continue
			}
			cells = append(cells, b.tableCell(cell, depth+1))
		}
		if len(cells) == 0 {
			continue
		}
		tableRows = append(tableRows, document.Node{Type: "tableRow", Content: cells})
	}
	if len(tableRows) == 0 {
		return nil
	}

	return []document.Node{{Type: "table", Content: tableRows}}
}

func collectTableRows(table *html.Node) []*html.Node {
	rows := make([]*html.Node, 0, 4)
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode {
				continue
			}
			switch strings.ToLower(child.Data) {
			case "tr":
				rows = append(rows, child)
				continue
			case "table":
				continue
			}
			walk(child)
		}
	}
	walk(table)

	return rows
}

func (b *htmlModelBuilder) tableCell(cell *html.Node, depth int) document.Node {
	content := b.blocksOf(cell, depth)
	if hasTableNode(content) {
		b.warn("Nested tables were dropped because the document model cannot nest a table inside a cell.")
		content = dropTableNodes(content)
	}
	if len(content) == 0 {
		content = []document.Node{{Type: "paragraph"}}
	}

	attrs := map[string]any{}
	if span := spanAttribute(cell, "colspan", b); span > 1 {
		attrs["colspan"] = span
	}
	if span := spanAttribute(cell, "rowspan", b); span > 1 {
		attrs["rowspan"] = span
	}
	if alignment := cellAlignment(cell); alignment != "" {
		attrs["alignment"] = alignment
	}

	cellType := "tableCell"
	if strings.EqualFold(cell.Data, "th") {
		cellType = "tableHeader"
	}
	node := document.Node{Type: cellType, Content: content}
	if len(attrs) > 0 {
		node.Attrs = attrs
	}

	return node
}

func hasTableNode(nodes []document.Node) bool {
	for _, node := range nodes {
		if node.Type == "table" {
			return true
		}
	}

	return false
}

func dropTableNodes(nodes []document.Node) []document.Node {
	kept := nodes[:0]
	for _, node := range nodes {
		if node.Type == "table" {
			continue
		}
		kept = append(kept, node)
	}

	return kept
}

func spanAttribute(node *html.Node, name string, builder *htmlModelBuilder) int {
	raw := strings.TrimSpace(attrValue(node, name))
	if raw == "" {
		return 1
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		builder.warn(fmt.Sprintf("A table cell %s value was ignored because it is not a number.", name))
		return 1
	}
	if value < document.MinSpan {
		return document.MinSpan
	}
	if value > document.MaxSpan {
		builder.warn(fmt.Sprintf("Table spans larger than %d were reduced to %d.", document.MaxSpan, document.MaxSpan))
		return document.MaxSpan
	}

	return value
}

func cellAlignment(cell *html.Node) string {
	if align := strings.ToLower(strings.TrimSpace(attrValue(cell, "align"))); align == "left" || align == "center" || align == "right" {
		return align
	}
	style := strings.ToLower(attrValue(cell, "style"))
	index := strings.Index(style, "text-align")
	if index < 0 {
		return ""
	}
	rest := style[index+len("text-align"):]
	rest = strings.TrimLeft(rest, ": ")
	for _, candidate := range []string{"left", "center", "right"} {
		if strings.HasPrefix(rest, candidate) {
			return candidate
		}
	}

	return ""
}

func (b *htmlModelBuilder) imageNode(node *html.Node) (document.Node, bool) {
	src := strings.TrimSpace(attrValue(node, "src"))
	if src == "" {
		b.warn("An image without a src attribute was dropped.")
		return document.Node{}, false
	}
	if strings.HasPrefix(src, "data:") {
		if !supportedHTMLImageDataURL(src) {
			b.warn("An embedded image in an unsupported format was dropped.")
			return document.Node{}, false
		}
	} else {
		data, reason := b.loadImage(src)
		if data == nil {
			if reason != "" {
				b.warn(reason)
			}
			return document.Node{}, false
		}
		if len(data) >= htmlMaxImageBytes {
			b.warn(fmt.Sprintf("An image larger than %d MB was dropped.", htmlMaxImageBytes>>20))
			return document.Node{}, false
		}
		mime := sniffImageMIME(data)
		if mime == "" {
			b.warn("An image in an unsupported format was dropped.")
			return document.Node{}, false
		}
		src = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}

	attrs := map[string]any{"src": src}
	if alt := strings.TrimSpace(attrValue(node, "alt")); alt != "" {
		attrs["alt"] = alt
	}
	if title := strings.TrimSpace(attrValue(node, "title")); title != "" {
		attrs["title"] = title
	}
	if width := imageWidth(node); width > 0 {
		attrs["width"] = width
	}

	return document.Node{Type: "image", Attrs: attrs}, true
}

func imageWidth(node *html.Node) int {
	raw := strings.TrimSpace(attrValue(node, "width"))
	raw = strings.TrimSuffix(raw, "px")
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0
	}

	return value
}

func supportedHTMLImageDataURL(src string) bool {
	comma := strings.IndexByte(src, ',')
	if comma < 0 {
		return false
	}
	meta := strings.ToLower(src[len("data:"):comma])
	for _, mime := range []string{"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp"} {
		if meta == mime+";base64" {
			return true
		}
	}

	return false
}

func sniffImageMIME(data []byte) string {
	mime := mimetype.Detect(data)
	if semicolon := strings.IndexByte(mime, ';'); semicolon >= 0 {
		mime = mime[:semicolon]
	}
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return mime
	default:
		return ""
	}
}

// newFileImageLoader reads images relative to the HTML file. A path that leaves
// the document folder, a remote URL and a missing file are refused with a
// reason instead of making the conversion fail.
func newFileImageLoader(baseDir string) htmlImageLoader {
	return func(src string) ([]byte, string) {
		if isRemoteReference(src) {
			return nil, "A remote image was not downloaded (no network call); the image was dropped."
		}
		if hasScheme(src) {
			return nil, "An image with an unsupported URL scheme was dropped."
		}

		relative := filepath.FromSlash(stripReferenceSuffix(src))
		target := filepath.Clean(filepath.Join(baseDir, relative))
		rel, err := filepath.Rel(baseDir, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, "An image outside the document folder was dropped."
		}

		info, err := os.Stat(target)
		if err != nil || info.IsDir() {
			return nil, fmt.Sprintf("The image %q was not found and was dropped.", src)
		}
		if info.Size() >= htmlMaxImageBytes {
			return nil, fmt.Sprintf("An image larger than %d MB was dropped.", htmlMaxImageBytes>>20)
		}

		data, err := os.ReadFile(target)
		if err != nil {
			return nil, fmt.Sprintf("The image %q could not be read and was dropped.", src)
		}

		return data, ""
	}
}

func stripReferenceSuffix(src string) string {
	if index := strings.IndexAny(src, "?#"); index >= 0 {
		src = src[:index]
	}

	return src
}

func isRemoteReference(src string) bool {
	lower := strings.ToLower(src)

	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(src, "//")
}

func hasScheme(src string) bool {
	colon := strings.IndexByte(src, ':')
	if colon <= 0 {
		return false
	}
	for index, r := range src[:colon] {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case index > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'):
		default:
			return false
		}
	}

	return true
}

func validHTMLHref(href string) bool {
	if strings.ContainsAny(href, " \t\r\n") {
		return false
	}
	lower := strings.ToLower(href)
	for _, prefix := range []string{"javascript:", "vbscript:", "data:"} {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	for _, r := range href {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}

	return true
}

func attrValue(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}

	return ""
}

// collapseInlineSpace collapses whitespace runs to one space. A run at the
// start or the end of the node is preserved as one space, and a node that is
// only whitespace becomes one space, so adjacent inline elements never fuse.
func collapseInlineSpace(raw string) string {
	if raw == "" {
		return ""
	}

	var builder strings.Builder
	pendingSpace := false
	wroteNonSpace := false

	for _, r := range raw {
		if unicode.IsSpace(r) {
			pendingSpace = true
			continue
		}
		if pendingSpace {
			builder.WriteByte(' ')
		}
		pendingSpace = false
		builder.WriteRune(r)
		wroteNonSpace = true
	}

	if pendingSpace {
		builder.WriteByte(' ')
	}
	if !wroteNonSpace {
		return " "
	}

	return builder.String()
}

func appendInlineNode(nodes []document.Node, entry document.Node) []document.Node {
	if entry.Type == "text" {
		return appendInlineText(nodes, entry.Text, entry.Marks)
	}

	return append(nodes, entry)
}

func appendInlineText(nodes []document.Node, text string, marks []document.Mark) []document.Node {
	if text == "" {
		return nodes
	}
	if len(nodes) > 0 {
		last := &nodes[len(nodes)-1]
		if last.Type == "text" && sameMarks(last.Marks, marks) {
			last.Text += text
			return nodes
		}
	}

	return append(nodes, document.Node{Type: "text", Text: text, Marks: marks})
}

func sameMarks(left, right []document.Mark) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].Type != right[index].Type {
			return false
		}
		leftHref, _, _ := stringAttrValue(left[index].Attrs, "href")
		rightHref, _, _ := stringAttrValue(right[index].Attrs, "href")
		if leftHref != rightHref {
			return false
		}
	}

	return true
}

// appendMark adds a mark unless the same type is already active.
func appendMark(marks []document.Mark, mark document.Mark) []document.Mark {
	for _, existing := range marks {
		if existing.Type == mark.Type {
			return marks
		}
	}
	next := make([]document.Mark, len(marks), len(marks)+1)
	copy(next, marks)
	next = append(next, mark)

	return next
}

func trimInline(nodes []document.Node) []document.Node {
	for len(nodes) > 0 {
		first := &nodes[0]
		if first.Type != "text" {
			break
		}
		first.Text = strings.TrimLeftFunc(first.Text, unicode.IsSpace)
		if first.Text != "" {
			break
		}
		nodes = nodes[1:]
	}
	for len(nodes) > 0 {
		last := &nodes[len(nodes)-1]
		if last.Type != "text" {
			break
		}
		last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace)
		if last.Text != "" {
			break
		}
		nodes = nodes[:len(nodes)-1]
	}

	return nodes
}

func boldInline(nodes []document.Node) []document.Node {
	for index := range nodes {
		if nodes[index].Type == "text" {
			nodes[index].Marks = appendMark(nodes[index].Marks, document.Mark{Type: "bold"})
		}
	}

	return nodes
}
