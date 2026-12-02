// DOCX import for the canonical document model.
//
// The importer reads a Word package through docxgo and walks its blocks in
// order. It is deliberately faithful to what WordprocessingML exposes: runs
// keep bold, italic, underline, strike, colour and hyperlinks; images are
// embedded as data URLs; tables keep their rows, cells, colspan and rowspan;
// and the first section supplies page size, orientation and margins.
//
// What a re-import cannot preserve, because docxgo exposes no reading API or
// because the canonical model has no equivalent:
//   - lists and numbering: Word's numbering definitions are not read, so a
//     list item becomes a body paragraph with its glyph text ("•", "1.")
//     kept and a warning is reported;
//   - headers, footers, footnote/endnote content and the TOC field: only the
//     body blocks are read, so their content is dropped with a warning;
//   - multiple sections: only the first section's page setup is read and all
//     body blocks are flattened into one section;
//   - run-level highlight colours: the model's highlight mark carries a hex
//     colour but Word's palette cannot be mapped back exactly, so the
//     highlight is dropped;
//   - paragraph shading, paragraph borders, list indentation and character
//     styles; an exported horizontal rule comes back as an empty paragraph
//     because docxgo does not read paragraph borders;
//   - floating image positioning: an image always becomes an inline block;
//   - revisions, comments, bookmarks, fields other than hyperlinks and
//     content controls.
package document

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	docx "github.com/mmonterroca/docxgo/v2"
	"github.com/mmonterroca/docxgo/v2/domain"
)

const (
	// docxTwipsTolerance accepts a page size that differs from a standard one
	// by less than a millimetre.
	docxTwipsTolerance = 100
	// docxEMUPerPixel converts Word's English Metric Units to CSS pixels at
	// the 96 dpi the model and exporters use.
	docxEMUPerPixel = 9525.0
	// docxMaxStyleWarnings caps the distinct unknown style names reported, so
	// a document that uses hundreds of custom styles cannot flood the UI.
	docxMaxStyleWarnings = 10
)

var (
	docxHyperlinkPattern = regexp.MustCompile(`HYPERLINK\s+"([^"]*)"`)
	docxNoteIDPattern    = regexp.MustCompile(`<w:(?:footnote|endnote)\b[^>]*w:id="(\d+)"`)
)

// docxPageSizes lists the supported page sizes in twips, portrait orientation.
var docxPageSizes = []struct {
	name string
	size domain.PageSize
}{
	{name: "a4", size: domain.PageSizeA4},
	{name: "letter", size: domain.PageSizeLetter},
	{name: "legal", size: domain.PageSizeLegal},
}

// ImportDOCX parses a Word package into the canonical document model. The
// returned warnings describe everything the import could not represent; they
// never abort the import.
func ImportDOCX(data []byte) (*Document, []string, error) {
	source, err := docx.OpenDocumentFromBytes(data)
	if err != nil {
		return nil, nil, fmt.Errorf("document: import docx: %w", err)
	}

	numbering, numberingErr := readDOCXNumbering(source)
	importer := &docxImporter{
		styleWarnings: make(map[string]bool),
		numbering:     numbering,
	}
	if numberingErr != nil {
		importer.warn("The document numbering definitions could not be read; list items were imported as body paragraphs.")
	}
	settings, err := importer.settings(source)
	if err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}
	importer.reportPackageParts(data)

	content, err := importer.blocks(source)
	if err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}

	doc := &Document{
		Version:  CurrentVersion,
		Settings: settings,
		Content:  Node{Type: "doc", Content: content},
	}
	if err := doc.Validate(); err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}

	return doc, importer.warnings, nil
}

type docxImporter struct {
	warnings []string
	warned   map[string]bool

	// numbering maps a Word list instance and level to its number format, so a
	// paragraph that references numbering becomes a real model list instead of
	// a body paragraph. An empty map keeps the style-based fallback.
	numbering docxNumberingDefs

	styleWarnings   map[string]bool
	styleWarningCap bool
}

func (i *docxImporter) warn(message string) {
	if i.warned == nil {
		i.warned = make(map[string]bool)
	}
	if i.warned[message] {
		return
	}
	i.warned[message] = true
	i.warnings = append(i.warnings, message)
}

// settings reads the first section and the document title. A page size that
// does not match a supported one keeps the default and reports a warning.
func (i *docxImporter) settings(source domain.Document) (Settings, error) {
	settings := Settings{}.Normalized()

	if meta := source.Metadata(); meta != nil {
		if title := sanitizeDOCXText(strings.TrimSpace(meta.Title), 500); title != "" {
			settings.Title = title
		}
	}

	section, err := source.DefaultSection()
	if err != nil {
		return settings, fmt.Errorf("default section: %w", err)
	}
	if section == nil {
		return settings, nil
	}

	orientation := "portrait"
	if section.Orientation() == domain.OrientationLandscape {
		orientation = "landscape"
	}
	settings.Orientation = orientation

	if pageSize, ok := docxPageSizeName(section.PageSize()); ok {
		settings.PageSize = pageSize
	} else {
		i.warn(fmt.Sprintf(
			"The DOCX page size (%d x %d twips) is not A4, Letter or Legal; A4 was used.",
			section.PageSize().Width, section.PageSize().Height))
		settings.PageSize = DefaultPageSize
	}

	margins := section.Margins()
	settings.MarginsMM = Margins{
		Top:    docxTwipsToMM(margins.Top),
		Right:  docxTwipsToMM(margins.Right),
		Bottom: docxTwipsToMM(margins.Bottom),
		Left:   docxTwipsToMM(margins.Left),
	}
	settings.MarginsMM, _ = clampDOCXMargins(i, settings.MarginsMM)

	return settings, nil
}

// docxPageSizeName maps a Word page size to a model page size. Word reports the
// dimensions already rotated for a landscape section, so both orientations of
// every supported size are accepted.
func docxPageSizeName(size domain.PageSize) (string, bool) {
	for _, candidate := range docxPageSizes {
		width, height := candidate.size.Width, candidate.size.Height
		if matchesDOCXTwips(size.Width, width) && matchesDOCXTwips(size.Height, height) {
			return candidate.name, true
		}
		if matchesDOCXTwips(size.Width, height) && matchesDOCXTwips(size.Height, width) {
			return candidate.name, true
		}
	}

	return "", false
}

func matchesDOCXTwips(value, want int) bool {
	return value > 0 && want > 0 && absInt(value-want) <= docxTwipsTolerance
}

func docxTwipsToMM(twips int) float64 {
	millimetres := float64(twips) / twipsPerMM

	return math.Round(millimetres*10) / 10
}

func clampDOCXMargins(i *docxImporter, margins Margins) (Margins, bool) {
	clamped := false
	values := []*float64{&margins.Top, &margins.Right, &margins.Bottom, &margins.Left}
	for _, value := range values {
		if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
			*value = 0
			clamped = true
			continue
		}
		if *value > MaxMarginMM {
			*value = MaxMarginMM
			clamped = true
		}
	}
	if clamped {
		i.warn(fmt.Sprintf("Page margins outside 0-%d mm were clamped.", int(MaxMarginMM)))
	}

	return margins, clamped
}

// reportPackageParts warns about content the model cannot read. The package is
// inspected directly because docxgo does not expose headers, footers, notes or
// the numbering definitions.
func (i *docxImporter) reportPackageParts(data []byte) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return
	}

	for _, file := range reader.File {
		name := strings.ToLower(file.Name)
		switch {
		case strings.HasPrefix(name, "word/header") && strings.HasSuffix(name, ".xml"):
			i.warn("Headers are not preserved and were ignored.")
		case strings.HasPrefix(name, "word/footer") && strings.HasSuffix(name, ".xml"):
			i.warn("Footers are not preserved and were ignored.")
		case name == "word/footnotes.xml" || name == "word/endnotes.xml":
			if docxHasRealNotes(file) {
				i.warn("Footnotes and endnotes are flattened; only their reference markers remain.")
			}
		}
	}
}

func docxHasRealNotes(file *zip.File) bool {
	reader, err := file.Open()
	if err != nil {
		return false
	}
	defer reader.Close()

	content, err := io.ReadAll(io.LimitReader(reader, 4<<20))
	if err != nil {
		return false
	}
	for _, match := range docxNoteIDPattern.FindAllSubmatch(content, -1) {
		id, err := strconv.Atoi(string(match[1]))
		if err == nil && id > 0 {
			return true
		}
	}

	return false
}

func (i *docxImporter) blocks(source domain.Document) ([]Node, error) {
	var nodes []Node
	sectionBreaks := 0
	var lists docxListBuilder

	flushLists := func() {
		nodes = append(nodes, lists.flush()...)
	}

	for _, block := range source.Blocks() {
		switch {
		case block.SectionBreak != nil:
			flushLists()
			sectionBreaks++
		case block.Paragraph != nil:
			if i.appendNumberedParagraph(&lists, block.Paragraph) {
				continue
			}
			flushLists()
			nodes = append(nodes, i.paragraph(block.Paragraph)...)
		case block.Table != nil:
			flushLists()
			table, err := i.table(block.Table)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, table...)
		}
	}
	flushLists()

	if len(source.Sections()) > 1 || sectionBreaks > 0 {
		i.warn("Multiple sections were flattened into one.")
	}

	return nodes, nil
}

func (i *docxImporter) paragraph(paragraph domain.Paragraph) []Node {
	styleID := ""
	if named, ok := paragraph.(interface{ StyleName() string }); ok {
		styleID = named.StyleName()
	}

	inlines, images, pageBreak := i.paragraphContent(paragraph)

	if len(inlines) == 0 && len(images) == 0 {
		// A page break is exported as a paragraph with a page-break run, so it
		// is read back as the model's block. Any other empty paragraph stays
		// with its style: docxgo does not hydrate paragraph borders, so an
		// exported horizontal rule cannot be told apart from an empty
		// paragraph.
		if pageBreak {
			return []Node{{Type: "pageBreak"}}
		}

		return i.paragraphBlocks(paragraph, styleID, nil)
	}

	nodes := i.paragraphBlocks(paragraph, styleID, inlines)
	nodes = append(nodes, images...)
	if pageBreak {
		nodes = append(nodes, Node{Type: "pageBreak"})
	}

	return nodes
}

// paragraphContent reads the inline nodes, images and page-break flag of one
// paragraph. It is shared by the body-block path and the list path so both see
// the same marks, images and breaks.
func (i *docxImporter) paragraphContent(paragraph domain.Paragraph) ([]Node, []Node, bool) {
	var inlines []Node
	var images []Node
	pageBreak := false

	for _, run := range paragraph.Runs() {
		marks := i.runMarks(run)
		if text := run.Text(); text != "" {
			inlines = appendTextNode(inlines, text, marks)
		}
		for _, breakType := range run.Breaks() {
			switch breakType {
			case domain.BreakTypeLine:
				inlines = append(inlines, Node{Type: "hardBreak"})
			case domain.BreakTypePage:
				pageBreak = true
			default:
				i.warn("Column breaks were ignored.")
			}
		}
	}

	for _, image := range paragraph.Images() {
		if node, ok := i.image(image); ok {
			images = append(images, node)
		}
	}

	return inlines, images, pageBreak
}

// paragraphBlocks builds the model blocks for a paragraph with content. A quote
// style wraps its paragraph in a blockquote; every other style maps to a
// paragraph or heading.
func (i *docxImporter) paragraphBlocks(paragraph domain.Paragraph, styleID string, inlines []Node) []Node {
	normalized := normalizeDOCXStyle(styleID)

	switch {
	case normalized == "" || normalized == "normal":
		return []Node{i.newParagraph(paragraph, "", inlines)}

	case strings.HasPrefix(normalized, "heading"):
		level, err := strconv.Atoi(strings.TrimPrefix(normalized, "heading"))
		if err != nil || level < 1 {
			return i.unsupportedStyle(paragraph, styleID, inlines)
		}
		if level > MaxHeadingLevel {
			i.warn(fmt.Sprintf("Heading level %d was clamped to %d.", level, MaxHeadingLevel))
			level = MaxHeadingLevel
		}

		return []Node{i.newHeading(paragraph, level, inlines)}

	case normalized == "title":
		i.warn("The Title style was imported as a level 1 heading.")
		return []Node{i.newHeading(paragraph, 1, inlines)}

	case normalized == "subtitle":
		return []Node{i.newParagraph(paragraph, "lead", inlines)}

	case normalized == "caption":
		return []Node{i.newParagraph(paragraph, "caption", inlines)}

	case normalized == "quote" || normalized == "intensequote":
		return []Node{{
			Type:    "blockquote",
			Content: []Node{i.newParagraph(paragraph, "", inlines)},
		}}

	case normalized == "listbullet" || normalized == "listnumber" ||
		normalized == "listparagraph" || normalized == "listcontinue":
		i.warn("Lists and numbering are not preserved; list items were imported as body paragraphs.")
		return []Node{i.newParagraph(paragraph, "", inlines)}
	}

	return i.unsupportedStyle(paragraph, styleID, inlines)
}

func (i *docxImporter) unsupportedStyle(paragraph domain.Paragraph, styleID string, inlines []Node) []Node {
	if styleID != "" && !i.styleWarnings[styleID] {
		if len(i.styleWarnings) >= docxMaxStyleWarnings {
			if !i.styleWarningCap {
				i.styleWarningCap = true
				i.warn(fmt.Sprintf("More than %d unsupported styles were imported as body paragraphs.", docxMaxStyleWarnings))
			}
		} else {
			i.styleWarnings[styleID] = true
			i.warn(fmt.Sprintf("The style %q is not supported and was imported as a body paragraph.", styleID))
		}
	}

	return []Node{i.newParagraph(paragraph, "", inlines)}
}

func (i *docxImporter) newParagraph(paragraph domain.Paragraph, style string, inlines []Node) Node {
	attrs := map[string]any{}
	if style != "" {
		attrs["style"] = style
	}
	if alignment := docxAlignment(paragraph.Alignment()); alignment != "" {
		attrs["textAlign"] = alignment
	}

	node := Node{Type: "paragraph", Content: inlines}
	if len(attrs) > 0 {
		node.Attrs = attrs
	}

	return node
}

func (i *docxImporter) newHeading(paragraph domain.Paragraph, level int, inlines []Node) Node {
	node := Node{
		Type:    "heading",
		Attrs:   map[string]any{"level": level},
		Content: inlines,
	}
	if alignment := docxAlignment(paragraph.Alignment()); alignment != "" {
		node.Attrs["textAlign"] = alignment
	}

	return node
}

func docxAlignment(alignment domain.Alignment) string {
	switch alignment {
	case domain.AlignmentCenter:
		return "center"
	case domain.AlignmentRight:
		return "right"
	case domain.AlignmentJustify:
		return "justify"
	default:
		return ""
	}
}

// normalizeDOCXStyle lowercases a style ID and removes spaces, so "Heading 1",
// "heading1" and "Heading1" all map to the same built-in style.
func normalizeDOCXStyle(styleID string) string {
	normalized := strings.ToLower(strings.TrimSpace(styleID))
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, "_", "")

	return normalized
}

func (i *docxImporter) runMarks(run domain.Run) []Mark {
	var marks []Mark

	if url, ok := docxHyperlinkURL(run.Fields()); ok {
		marks = append(marks, Mark{Type: "link", Attrs: map[string]any{"href": url}})
	}

	if run.Bold() {
		marks = append(marks, Mark{Type: "bold"})
	}
	if run.Italic() {
		marks = append(marks, Mark{Type: "italic"})
	}
	if run.Strike() {
		marks = append(marks, Mark{Type: "strike"})
	}
	if run.Underline() != domain.UnderlineNone {
		marks = append(marks, Mark{Type: "underline"})
	}
	if color := run.Color(); color != (domain.Color{}) {
		marks = append(marks, Mark{
			Type:  "textStyle",
			Attrs: map[string]any{"color": fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)},
		})
	}

	return marks
}

func docxHyperlinkURL(fields []domain.Field) (string, bool) {
	for _, field := range fields {
		if field.Type() != domain.FieldTypeHyperlink {
			continue
		}
		match := docxHyperlinkPattern.FindStringSubmatch(field.Code())
		if len(match) == 2 && strings.TrimSpace(match[1]) != "" {
			return strings.TrimSpace(match[1]), true
		}

		return "", false
	}

	return "", false
}

func (i *docxImporter) image(image domain.Image) (Node, bool) {
	src, ok := imageDataURL(image.Data())
	if !ok {
		i.warn("An embedded image was not a supported PNG, JPEG, GIF or WebP image and was dropped.")
		return Node{}, false
	}

	attrs := map[string]any{"src": src}
	if alt := strings.TrimSpace(image.Description()); alt != "" {
		attrs["alt"] = alt
	}
	if width := docxImageWidth(image.Size()); width > 0 {
		attrs["width"] = width
	}

	return Node{Type: "image", Attrs: attrs}, true
}

func docxImageWidth(size domain.ImageSize) int {
	if size.WidthPx > 0 {
		return size.WidthPx
	}
	if size.WidthEMU > 0 {
		return int(math.Round(float64(size.WidthEMU) / docxEMUPerPixel))
	}

	return 0
}

// table reads rows, cells and merges. docxgo represents a horizontal merge
// with a grid span on the leading cell and a vertical merge with a restart cell
// followed by continuation cells; the model's colspan/rowspan are rebuilt from
// those, and a continuation that cannot be linked back is a warning.
func (i *docxImporter) table(table domain.Table) ([]Node, error) {
	var rows []Node
	origins := make(map[int]*docxMergeOrigin)

	for rowIndex, row := range table.Rows() {
		cellType := "tableCell"
		if rowIndex == 0 {
			cellType = "tableHeader"
		}

		var cells []Node
		column := 0
		covered := 0

		for _, cell := range row.Cells() {
			span := cell.GridSpan()
			if span < MinSpan {
				span = MinSpan
			}
			if span > MaxSpan {
				i.warn(fmt.Sprintf("A table cell spanning %d columns was reduced to %d.", span, MaxSpan))
				span = MaxSpan
			}

			if covered > 0 {
				// A horizontally merged cell is already represented by the
				// leading cell's colspan.
				covered--
				continue
			}
			covered = span - 1

			if cell.VMerge() == domain.VMergeContinue {
				origin := origins[column]
				if origin != nil && origin.span == span {
					origin.rows++
					column += span
					continue
				}
				i.warn("A vertically merged table cell could not be reconstructed and was imported as a plain cell.")
			}

			content, err := i.cellBlocks(cell)
			if err != nil {
				return nil, err
			}

			attrs := map[string]any{}
			if span > 1 {
				attrs["colspan"] = span
			}
			if cell.VMerge() == domain.VMergeRestart {
				origins[column] = &docxMergeOrigin{attrs: attrs, span: span, rows: 1}
			}

			cells = append(cells, Node{Type: cellType, Attrs: attrs, Content: content})
			column += span
		}

		if len(cells) > 0 {
			rows = append(rows, Node{Type: "tableRow", Content: cells})
		}
	}

	for _, origin := range origins {
		if origin.rows > 1 {
			origin.attrs["rowspan"] = origin.rows
		}
	}

	if len(rows) == 0 {
		return nil, nil
	}

	return []Node{{Type: "table", Content: rows}}, nil
}

type docxMergeOrigin struct {
	attrs map[string]any
	span  int
	rows  int
}

func (i *docxImporter) cellBlocks(cell domain.TableCell) ([]Node, error) {
	if len(cell.Tables()) > 0 {
		i.warn("Nested tables are not supported and were dropped.")
	}

	var content []Node
	for _, paragraph := range cell.Paragraphs() {
		content = append(content, i.paragraph(paragraph)...)
	}

	return content, nil
}

func sanitizeDOCXText(text string, limit int) string {
	var builder strings.Builder
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			builder.WriteByte(' ')
			continue
		}
		builder.WriteRune(r)
	}

	clean := strings.TrimSpace(strings.Join(strings.Fields(builder.String()), " "))
	if utf8.RuneCountInString(clean) > limit {
		clean = string([]rune(clean)[:limit])
	}

	return clean
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}

	return value
}
