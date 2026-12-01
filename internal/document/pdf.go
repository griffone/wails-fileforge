// PDF export for the canonical document model.
//
// The exporter is a small run-based layout engine on top of gofpdf: every
// block is flattened into styled runs, measured with the same fonts it draws
// with, wrapped on spaces (and by character for overlong words) and painted
// line by line. Page breaks, keep-with-next headings, repeated table headers
// and header/footer frames are managed by a single cursor.
//
// Approximations:
//   - rowspan is best effort. A spanning cell is merged vertically only when
//     its rows stay on one page; otherwise it is painted at its own height on
//     the first row and the continuation is left empty.
//   - a table row is never split across pages. A row taller than the content
//     area overflows the page instead of being broken.
//   - links get a real URL annotation, but the annotation covers each wrapped
//     fragment separately, so a link broken over two lines has two rectangles.
//   - a blockquote's left rule is painted per child block and per page; a
//     quote that crosses a page has no rule on the continuation page.
//   - justification only distributes extra space at word gaps; a line whose
//     last fragment is glued to a word split across marks keeps those two
//     fragments together.
//   - images inside a table cell are represented by their alt text, because
//     the cell layout engine only places text lines.
//   - task list items use the ASCII markers "[x]" and "[ ]" instead of ballot
//     box glyphs, which the bundled Noto Sans does not cover.
//   - an image is drawn at its width attribute (96 DPI), or at its intrinsic
//     pixel size at 96 DPI, capped to the content width; it is never upscaled
//     to fill the column.
//   - the header and footer are single, unwrapped lines; a template longer
//     than the content width is clipped by the page edge.
//   - the table of contents holds one line per entry. An entry wider than the
//     line is truncated with "..." so the block keeps the same height in the
//     two passes; only the page number and the dot leader length change.
//   - a footnote reference is a superscript run at 70% of the body size,
//     raised by 45% of its own size. It is a real text run, so text extraction
//     sees the number next to the marked word.
//   - footnotes are printed at the bottom of the page of their first
//     reference and share one number per distinct text, exactly like DOCX and
//     Markdown. A repeated reference reuses the number without printing the
//     note again.
//   - the footnote band (20 mm) is reserved on every page of a document that
//     contains notes, even pages whose notes live elsewhere. When a page's
//     notes overflow the band, the remaining lines continue at the top of the
//     next page's band, without repeating the note number.
//   - headings inside a table cell are numbered like DOCX but are not listed
//     in the PDF table of contents, because a cell has no page anchor of its
//     own.
//   - the cover page is never paginated: text longer than the page runs past
//     the page edge instead of flowing to a second page.
package document

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"
	"golang.org/x/image/webp"

	docfonts "fileforge-desktop/internal/document/fonts"
)

const (
	// ptToMM converts PostScript points to millimetres.
	ptToMM = 0.352778

	// pdfFrameLine is the header/footer line box height and pdfFrameReserve
	// the vertical band reserved for the frame when it is present.
	pdfFrameLine    = 5.0
	pdfFrameReserve = 10.0
	pdfHeaderY      = 3.0

	// pdfCellPadding is the space between a table cell border and its content.
	pdfCellPadding = 1.5
	// pdfListStep is the minimum body indent of a list item.
	pdfListStep = 5.5
	// pdfQuoteStep is the indent added by one blockquote level.
	pdfQuoteStep = 6.0
	// pdfParagraphAfter is the space below a paragraph.
	pdfParagraphAfter = 2.4
	// pdfCodeSizeFactor scales the body font inside a code block.
	pdfCodeSizeFactor = 0.92
	// pdfCodePadding is the horizontal padding inside a code block.
	pdfCodePadding = 2.0

	// Front matter and footnote layout, in millimetres unless the name says
	// otherwise.
	pdfFootnoteBand      = 20.0
	pdfFootnoteTextTop   = 3.2
	pdfFootnoteSeparator = 1.0
	pdfFootnoteSizeScale = 0.78
	pdfTOCIndent         = 6.0
	pdfTOCLineGap        = 1.2
	pdfTOCGap            = 2.0
	pdfTOCIntroAfter     = 4.0
	pdfCoverTitleScale   = 2.1
	pdfCoverSubScale     = 1.25
	pdfCoverAuthorBefore = 12.0
	pdfCoverAuthorAfter  = 2.0
	pdfCoverTitleAfter   = 5.0
	pdfCoverSubAfter     = 2.0
	pdfCoverStartRatio   = 0.30
	pdfLeadScale         = 1.12
	pdfCaptionScale      = 0.86
	// pdfScriptScale and pdfScriptRaise shape a footnote reference: size as a
	// fraction of the run size, raise as a fraction of the reference size.
	pdfScriptScale = 0.70
	pdfScriptRaise = 0.45
)

const (
	pdfSans  = "NotoSans"
	pdfSerif = "NotoSerif"
	pdfMono  = "NotoSansMono"
)

// standardPageSizesMM holds the portrait dimensions of every supported page
// size in millimetres.
var standardPDFPageSizesMM = map[string][2]float64{
	"a4":     {210.0, 297.0},
	"letter": {215.9, 279.4},
	"legal":  {215.9, 355.6},
}

type pdfExporter struct {
	pdf      *gofpdf.Fpdf
	settings Settings

	baseFamily string
	monoFamily string
	baseSize   float64

	pageWidth  float64
	pageHeight float64

	left, right               float64
	contentTop, contentBottom float64
	contentWidth              float64

	y    float64
	date string

	widthCache map[measureKey]float64
	runeCache  map[runeKey]float64

	// coverPage is the page number of the cover page, or 0 when the document
	// has no cover. The page carries no running header or footer.
	coverPage int

	// section numbering and the table of contents. sectionNumbers is the
	// shared pre-pass result; headingPages records, per heading index, the page
	// the pass-1 render placed the heading on.
	numberSections bool
	sectionNumbers []string
	headingCursor  int
	headingPages   map[int]int
	tocEntries     []pdfTOCEntry
	tocPages       map[int]int

	// Footnotes. noteTexts holds the distinct note texts in first-appearance
	// order; noteNumbers maps a trimmed text to its 1-based number.
	hasFootnotes       bool
	footnoteBandTop    float64
	footnoteBandBottom float64
	noteTexts          []string
	noteNumbers        map[string]int
	notePage           map[int]int
	pageNotes          map[int][]int
	bandUsed           map[int]float64
	footnoteSeparator  map[int]bool
	notesClosedPage    int
	pendingNoteLines   []footnoteLine
}

// PDF exports the document as a PDF file and returns its bytes. The document
// is validated first, so an invalid document never produces a partial file.
//
// The scene is rendered twice. The first pass draws the table of contents with
// placeholder page numbers and records where every heading lands; the second
// pass draws the same scene with the collected numbers. Both passes lay out
// identical blocks, so pagination does not shift between them.
func (d *Document) PDF() ([]byte, error) {
	if d == nil {
		return nil, errors.New("document: nil document")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}

	settings := d.Settings.Normalized()
	plan := newPDFPlan(d, settings)

	first, err := newPDFExporter(settings, len(plan.notes))
	if err != nil {
		return nil, err
	}
	if err := d.renderPDFScene(first, plan, nil); err != nil {
		return nil, err
	}

	exporter, err := newPDFExporter(settings, len(plan.notes))
	if err != nil {
		return nil, err
	}
	if err := d.renderPDFScene(exporter, plan, first.headingPages); err != nil {
		return nil, err
	}

	var buffer bytes.Buffer
	if err := exporter.pdf.Output(&buffer); err != nil {
		return nil, fmt.Errorf("document: pdf export: %w", err)
	}

	return buffer.Bytes(), nil
}

func newPDFExporter(settings Settings, footnoteCount int) (*pdfExporter, error) {
	dims, ok := standardPDFPageSizesMM[settings.PageSize]
	if !ok {
		dims = standardPDFPageSizesMM[DefaultPageSize]
	}
	width, height := dims[0], dims[1]
	orientation := "P"
	if settings.Orientation == "landscape" {
		width, height = height, width
		orientation = "L"
	}

	pdf := gofpdf.New(orientation, "mm", settings.PageSize, "")
	pdf.SetAutoPageBreak(false, 0)
	pdf.AliasNbPages("{nb}")
	pdf.SetCreator("FileForge", true)
	if settings.Title != "" {
		pdf.SetTitle(settings.Title, true)
	}

	exporter := &pdfExporter{
		pdf:               pdf,
		settings:          settings,
		baseFamily:        pdfFamily(settings.FontFamily),
		monoFamily:        pdfMono,
		baseSize:          settings.FontSizePT,
		pageWidth:         width,
		pageHeight:        height,
		left:              settings.MarginsMM.Left,
		right:             settings.MarginsMM.Right,
		date:              time.Now().Format("2006-01-02"),
		widthCache:        make(map[measureKey]float64),
		runeCache:         make(map[runeKey]float64),
		numberSections:    settings.SectionNumbering,
		headingPages:      make(map[int]int),
		noteNumbers:       make(map[string]int),
		notePage:          make(map[int]int),
		pageNotes:         make(map[int][]int),
		bandUsed:          make(map[int]float64),
		footnoteSeparator: make(map[int]bool),
	}
	if settings.Cover.Enabled {
		exporter.coverPage = 1
	}

	top := settings.MarginsMM.Top
	bottom := settings.MarginsMM.Bottom
	if settings.HeaderText != "" && top < pdfFrameReserve {
		top = pdfFrameReserve
	}
	if settings.FooterText != "" && bottom < pdfFrameReserve {
		bottom = pdfFrameReserve
	}
	exporter.contentTop = top
	exporter.contentBottom = height - bottom
	exporter.contentWidth = width - exporter.left - exporter.right
	exporter.footnoteBandBottom = exporter.contentBottom
	if footnoteCount > 0 {
		// The band is carved out of the content area, not out of the footer
		// reserve, so notes always sit above the running footer.
		exporter.hasFootnotes = true
		exporter.contentBottom -= pdfFootnoteBand
	}
	exporter.footnoteBandTop = exporter.contentBottom

	if exporter.contentWidth <= 1 {
		return nil, errors.New("document: pdf export: margins leave no content width")
	}
	if exporter.contentBottom-exporter.contentTop <= 1 {
		return nil, errors.New("document: pdf export: margins leave no content height")
	}

	pdf.SetMargins(exporter.left, exporter.contentTop, exporter.right)

	if err := exporter.registerFonts(); err != nil {
		return nil, err
	}

	pdf.SetHeaderFuncMode(func() { exporter.drawHeader() }, false)
	pdf.SetFooterFunc(func() { exporter.drawFooter() })

	return exporter, nil
}

func pdfFamily(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "serif":
		return pdfSerif
	case "mono":
		return pdfMono
	default:
		return pdfSans
	}
}

type fontSpec struct {
	style string
	file  string
}

func fontSpecsFor(family string) []fontSpec {
	if family == pdfMono {
		return []fontSpec{
			{style: "", file: "NotoSansMono-Regular.ttf"},
			{style: "B", file: "NotoSansMono-Bold.ttf"},
		}
	}
	return []fontSpec{
		{style: "", file: familyFile(family, "Regular")},
		{style: "B", file: familyFile(family, "Bold")},
		{style: "I", file: familyFile(family, "Italic")},
		{style: "BI", file: familyFile(family, "BoldItalic")},
	}
}

func familyFile(family, suffix string) string {
	return family + "-" + suffix + ".ttf"
}

func (e *pdfExporter) registerFonts() error {
	families := []string{e.baseFamily}
	if e.monoFamily != e.baseFamily {
		families = append(families, e.monoFamily)
	}

	for _, family := range families {
		for _, spec := range fontSpecsFor(family) {
			data, err := docfonts.Read(spec.file)
			if err != nil {
				return err
			}
			e.pdf.AddUTF8FontFromBytes(family, spec.style, data)
			if err := e.pdf.Error(); err != nil {
				return fmt.Errorf("document: pdf export: register font %s: %w", spec.file, err)
			}
		}
	}

	return nil
}

func (e *pdfExporter) addPage() {
	e.closePageNotes()
	e.pdf.AddPage()
	e.y = e.contentTop
	e.pdf.SetXY(e.left, e.y)
	e.paintCarriedNotes()
}

// ensureSpace adds a page when the requested height does not fit below the
// cursor.
func (e *pdfExporter) ensureSpace(height float64) {
	if e.y+height > e.contentBottom+1e-9 {
		e.addPage()
	}
}

func (e *pdfExporter) expandTemplate(text string) string {
	replacer := strings.NewReplacer(
		"{page}", strconv.Itoa(e.pdf.PageNo()),
		"{pages}", "{nb}",
		"{title}", e.settings.Title,
		"{date}", e.date,
	)
	return replacer.Replace(text)
}

func (e *pdfExporter) drawHeader() {
	if e.settings.HeaderText == "" {
		return
	}
	if e.coverPage > 0 && e.pdf.PageNo() == e.coverPage {
		return
	}

	e.pdf.SetFont(e.baseFamily, "", 9)
	e.pdf.SetTextColor(pdfMuted.r, pdfMuted.g, pdfMuted.b)
	e.pdf.SetXY(e.left, pdfHeaderY)
	e.pdf.CellFormat(e.contentWidth, pdfFrameLine, e.expandTemplate(e.settings.HeaderText), "", 0, "L", false, 0, "")

	e.pdf.SetDrawColor(pdfHeaderRule.r, pdfHeaderRule.g, pdfHeaderRule.b)
	e.pdf.SetLineWidth(0.2)
	e.pdf.Line(e.left, pdfHeaderY+pdfFrameLine+0.5, e.left+e.contentWidth, pdfHeaderY+pdfFrameLine+0.5)

	e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
}

func (e *pdfExporter) drawFooter() {
	if e.settings.FooterText == "" {
		return
	}
	if e.coverPage > 0 && e.pdf.PageNo() == e.coverPage {
		return
	}

	y := e.pageHeight - pdfHeaderY - pdfFrameLine
	e.pdf.SetDrawColor(pdfHeaderRule.r, pdfHeaderRule.g, pdfHeaderRule.b)
	e.pdf.SetLineWidth(0.2)
	e.pdf.Line(e.left, y-0.5, e.left+e.contentWidth, y-0.5)

	e.pdf.SetFont(e.baseFamily, "", 9)
	e.pdf.SetTextColor(pdfMuted.r, pdfMuted.g, pdfMuted.b)
	e.pdf.SetXY(e.left, y)
	e.pdf.CellFormat(e.contentWidth, pdfFrameLine, e.expandTemplate(e.settings.FooterText), "", 0, "L", false, 0, "")

	e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
}

// pdfBlockContext carries the inherited layout of the block being rendered.
type pdfBlockContext struct {
	indent     float64
	quoteDepth int
	listLevel  int
	bold       bool
	italic     bool
	color      *rgb
	align      string
	// after overrides the paragraph spacing; zero keeps pdfParagraphAfter.
	after float64
}

func (e *pdfExporter) spacingAfter(ctx pdfBlockContext) float64 {
	if ctx.after > 0 {
		return ctx.after
	}
	return pdfParagraphAfter
}

func (e *pdfExporter) baseStyle(ctx pdfBlockContext) runStyle {
	style := runStyle{bold: ctx.bold, italic: ctx.italic, color: ctx.color}
	return style
}

func (e *pdfExporter) renderBlocks(nodes []Node, ctx pdfBlockContext) error {
	for _, node := range nodes {
		if err := e.renderBlock(node, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (e *pdfExporter) renderBlock(node Node, ctx pdfBlockContext) error {
	switch node.Type {
	case "paragraph":
		return e.renderParagraph(node, ctx)

	case "heading":
		return e.renderHeading(node, ctx)

	case "bulletList", "orderedList", "taskList":
		return e.renderList(node, ctx)

	case "blockquote":
		return e.renderBlockquote(node, ctx)

	case "codeBlock":
		return e.renderCodeBlock(node, ctx)

	case "horizontalRule":
		e.renderHorizontalRule(ctx)
		return nil

	case "pageBreak":
		e.addPage()
		return nil

	case "image":
		return e.renderImage(node, ctx)

	case "table":
		return e.renderTable(node, ctx)

	default:
		return unsupportedBlock(node.Type)
	}
}

func (e *pdfExporter) renderParagraph(node Node, ctx pdfBlockContext) error {
	style := e.baseStyle(ctx)
	size := e.baseSize
	after := e.spacingAfter(ctx)

	// Named paragraph styles only change typography, never the layout rules.
	switch pdfParagraphStyleName(node) {
	case "lead":
		size = e.baseSize * pdfLeadScale
		if style.color == nil {
			muted := pdfMuted
			style.color = &muted
		}
		after += e.baseSize * ptToMM * 0.8
	case "caption":
		size = e.baseSize * pdfCaptionScale
		style.italic = true
		if style.color == nil {
			muted := pdfMuted
			style.color = &muted
		}
	}

	atoms, err := e.inlineAtoms(node.Content, style)
	if err != nil {
		return err
	}

	avail := e.contentWidth - ctx.indent
	lines := e.wrapAtoms(atoms, avail, size)

	align := ctx.align
	if value, ok := pdfParagraphAlignment(node.Attrs); ok {
		align = value
	}

	e.drawLines(lines, ctx.indent, avail, size, align, ctx.quoteDepth)
	e.y += after
	return nil
}

// pdfParagraphStyleName returns the normalized named paragraph style. An empty
// string is the unstyled body paragraph.
func pdfParagraphStyleName(node Node) string {
	style, _, _ := stringAttr(node.Attrs, "style")
	return strings.ToLower(strings.TrimSpace(style))
}

func (e *pdfExporter) renderHeading(node Node, ctx pdfBlockContext) error {
	level := headingLevel(node)
	size := e.baseSize * pdfHeadingScale[level]
	before := pdfHeadingBefore[level]
	after := pdfHeadingAfter[level]

	// Every heading consumes one number, whether or not section numbering is
	// on, so the cursor stays aligned with the TOC pre-pass.
	index, number, ok := e.nextHeading()

	style := e.baseStyle(ctx)
	style.bold = true

	atoms := make([]inlineAtom, 0, 2)
	if e.numberSections && ok {
		atoms = append(atoms, inlineAtom{text: number + " ", style: style})
	}

	inline, err := e.inlineAtoms(node.Content, style)
	if err != nil {
		return err
	}
	atoms = append(atoms, inline...)

	avail := e.contentWidth - ctx.indent
	lines := e.wrapAtoms(atoms, avail, size)
	height := float64(len(lines)) * e.lineHeightFor(size)

	// Keep the heading with the first line of the next block.
	keep := height
	nextLine := e.lineHeightFor(e.baseSize)
	if height+nextLine <= e.contentBottom-e.contentTop {
		keep = height + nextLine
	}

	e.ensureSpace(before + keep)
	e.y += before
	e.headingPages[index] = e.pdf.PageNo()

	align := ctx.align
	if value, ok := pdfParagraphAlignment(node.Attrs); ok {
		align = value
	}
	e.drawLines(lines, ctx.indent, avail, size, align, ctx.quoteDepth)
	e.y += after
	return nil
}

var pdfHeadingScale = map[int]float64{1: 1.6, 2: 1.35, 3: 1.15}
var pdfHeadingBefore = map[int]float64{1: 5.0, 2: 4.0, 3: 3.0}
var pdfHeadingAfter = map[int]float64{1: 3.0, 2: 2.5, 3: 2.0}

func (e *pdfExporter) drawLines(lines []flowLine, indent, avail, size float64, align string, quoteDepth int) {
	lineHeight := e.lineHeightFor(size)
	quoteRuleX := 0.0
	if quoteDepth > 0 {
		quoteRuleX = e.left + indent - pdfQuoteStep + 2.0
	}

	for index, line := range lines {
		e.ensureSpace(lineHeight)
		justify := align == "justify" && index < len(lines)-1 && !line.forced
		e.drawFlowLine(line, e.left+indent, avail, e.y, lineHeight, align, justify, quoteRuleX)
		e.y += lineHeight
	}
}

func (e *pdfExporter) renderList(list Node, ctx pdfBlockContext) error {
	level := ctx.listLevel + 1
	start := 1
	if list.Type == "orderedList" {
		start = orderedListStart(list)
	}

	for index, item := range list.Content {
		marker := pdfListItemMarker(list, item, start+index)
		markerStyle := e.baseStyle(ctx)
		markerWidth := e.measure(marker, markerStyle, e.baseSize)

		itemIndent := ctx.indent + math.Max(pdfListStep, markerWidth+2)
		itemCtx := ctx
		itemCtx.indent = itemIndent
		itemCtx.listLevel = level
		itemCtx.after = 0.8

		first := true
		for _, child := range item.Content {
			if isListBlock(child.Type) {
				if first {
					e.drawMarkerLine(marker, ctx)
					first = false
				}
				if err := e.renderBlock(child, itemCtx); err != nil {
					return err
				}
				continue
			}

			if !first {
				if err := e.renderBlock(child, itemCtx); err != nil {
					return err
				}
				continue
			}

			switch child.Type {
			case "paragraph", "heading":
				lineHeight := e.lineHeightFor(e.baseSize)
				e.ensureSpace(lineHeight)
				startY := e.y
				if err := e.renderBlock(child, itemCtx); err != nil {
					return err
				}
				e.drawMarker(marker, ctx, markerStyle, startY)
			default:
				e.drawMarkerLine(marker, ctx)
				if err := e.renderBlock(child, itemCtx); err != nil {
					return err
				}
			}
			first = false
		}

		if first {
			e.drawMarkerLine(marker, ctx)
		}
	}

	return nil
}

func pdfListItemMarker(list, item Node, number int) string {
	switch {
	case list.Type == "orderedList":
		return strconv.Itoa(number) + "."
	case item.Type == "taskItem":
		if checked, _, _ := boolAttr(item.Attrs, "checked"); checked {
			return "[x]"
		}
		return "[ ]"
	default:
		return "•"
	}
}

func (e *pdfExporter) drawMarkerLine(marker string, ctx pdfBlockContext) {
	lineHeight := e.lineHeightFor(e.baseSize)
	e.ensureSpace(lineHeight)
	startY := e.y
	e.y += lineHeight
	e.drawMarker(marker, ctx, e.baseStyle(ctx), startY)
}

func (e *pdfExporter) drawMarker(marker string, ctx pdfBlockContext, style runStyle, lineTop float64) {
	e.applyFont(style, e.baseSize)
	color := pdfBlack
	if style.color != nil {
		color = *style.color
	}
	e.pdf.SetTextColor(color.r, color.g, color.b)
	baseline := e.baselineFor(lineTop, e.lineHeightFor(e.baseSize), style, e.baseSize)
	e.pdf.Text(e.left+ctx.indent, baseline, marker)
}

func (e *pdfExporter) renderBlockquote(node Node, ctx pdfBlockContext) error {
	nested := ctx
	nested.quoteDepth++
	nested.indent = ctx.indent + pdfQuoteStep
	nested.italic = true
	muted := pdfMuted
	nested.color = &muted
	if ctx.after == 0 {
		nested.after = 1.5
	}

	ruleX := e.left + ctx.indent + 1.5

	for _, child := range node.Content {
		startY := e.y
		startPage := e.pdf.PageNo()

		if err := e.renderBlock(child, nested); err != nil {
			return err
		}

		if e.pdf.PageNo() == startPage && e.y > startY {
			e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
			e.pdf.SetLineWidth(0.8)
			e.pdf.Line(ruleX, startY, ruleX, e.y)
		}
	}

	return nil
}

func (e *pdfExporter) renderCodeBlock(node Node, ctx pdfBlockContext) error {
	var code strings.Builder
	for _, child := range node.Content {
		if child.Type != "text" {
			return fmt.Errorf("document: pdf export: code block content must be text, got %q", child.Type)
		}
		code.WriteString(child.Text)
	}

	raw := strings.ReplaceAll(code.String(), "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	logicalLines := strings.Split(raw, "\n")
	if len(logicalLines) > 1 && logicalLines[len(logicalLines)-1] == "" {
		logicalLines = logicalLines[:len(logicalLines)-1]
	}
	if len(logicalLines) == 0 {
		logicalLines = []string{""}
	}

	style := runStyle{code: true}
	size := e.baseSize * pdfCodeSizeFactor
	lineHeight := e.lineHeightFor(size)
	boxHeight := lineHeight + 1.6

	indent := ctx.indent
	boxWidth := e.contentWidth - indent
	innerWidth := boxWidth - 2*pdfCodePadding
	if innerWidth < 5 {
		innerWidth = boxWidth
	}

	for _, logical := range logicalLines {
		for _, chunk := range e.codeChunks(logical, style, size, innerWidth) {
			e.ensureSpace(boxHeight)

			if ctx.quoteDepth > 0 {
				ruleX := e.left + indent - pdfQuoteStep + 2.0
				e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
				e.pdf.SetLineWidth(0.6)
				e.pdf.Line(ruleX, e.y, ruleX, e.y+boxHeight)
			}

			e.pdf.SetFillColor(pdfCodeFill.r, pdfCodeFill.g, pdfCodeFill.b)
			e.pdf.Rect(e.left+indent, e.y, boxWidth, boxHeight, "F")

			e.applyFont(style, size)
			e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
			baseline := e.baselineFor(e.y+0.8, lineHeight, style, size)
			e.pdf.Text(e.left+indent+pdfCodePadding, baseline, chunk)

			e.y += boxHeight
		}
	}

	e.y += e.spacingAfter(ctx)
	return nil
}

func (e *pdfExporter) codeChunks(line string, style runStyle, size, avail float64) []string {
	if line == "" {
		return []string{""}
	}

	runes := []rune(line)
	chunks := make([]string, 0, 1)
	for len(runes) > 0 {
		width := 0.0
		count := 0
		for count < len(runes) {
			runeWidth := e.runeWidth(runes[count], style, size)
			if count > 0 && width+runeWidth > avail {
				break
			}
			width += runeWidth
			count++
			if width > avail {
				break
			}
		}
		if count == 0 {
			count = 1
		}
		chunks = append(chunks, string(runes[:count]))
		runes = runes[count:]
	}

	return chunks
}

func (e *pdfExporter) renderHorizontalRule(ctx pdfBlockContext) {
	e.ensureSpace(5)
	y := e.y + 2
	e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
	e.pdf.SetLineWidth(0.3)
	e.pdf.Line(e.left+ctx.indent, y, e.left+e.contentWidth, y)
	e.y += 5
}

func (e *pdfExporter) renderImage(node Node, ctx pdfBlockContext) error {
	data, imageType, naturalWidth, naturalHeight, err := decodePDFImage(node)
	if err != nil {
		return err
	}

	name := fmt.Sprintf("image-%x", sha1.Sum(data))
	options := gofpdf.ImageOptions{ImageType: imageType, ReadDpi: true}
	e.pdf.RegisterImageOptionsReader(name, options, bytes.NewReader(data))
	if err := e.pdf.Error(); err != nil {
		return fmt.Errorf("document: pdf export: register image: %w", err)
	}

	width := 0.0
	if naturalWidth > 0 {
		width = float64(naturalWidth) / 96.0 * 25.4
	}
	if value, present, attrErr := intAttr(node.Attrs, "width"); attrErr == nil && present && value > 0 {
		width = float64(value) / 96.0 * 25.4
	}

	maxWidth := e.contentWidth - ctx.indent
	if width <= 0 || width > maxWidth {
		width = maxWidth
	}

	height := width * 0.75
	if naturalWidth > 0 && naturalHeight > 0 {
		height = width * float64(naturalHeight) / float64(naturalWidth)
	}

	maxHeight := e.contentBottom - e.contentTop
	if height > maxHeight && maxHeight > 0 {
		width *= maxHeight / height
		height = maxHeight
	}

	e.ensureSpace(height)
	e.pdf.ImageOptions(name, e.left+ctx.indent, e.y, width, height, false, options, 0, "")
	if err := e.pdf.Error(); err != nil {
		return fmt.Errorf("document: pdf export: draw image: %w", err)
	}

	e.y += height + 2
	return nil
}

func decodePDFImage(node Node) ([]byte, string, int, int, error) {
	src, _, _ := stringAttr(node.Attrs, "src")
	mime, payload, err := splitDataURL(src)
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("document: pdf export: image src %v", err)
	}

	data, err := decodeBase64(payload)
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("document: pdf export: image src is not valid base64: %w", err)
	}

	switch mime {
	case "image/webp":
		decoded, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("document: pdf export: decode webp image: %w", err)
		}
		// gofpdf only accepts 8-bit PNG, and the WebP decoder may return a
		// 16-bit image, so normalise to RGBA before encoding.
		bounds := decoded.Bounds()
		canvas := image.NewRGBA(bounds)
		draw.Draw(canvas, bounds, decoded, bounds.Min, draw.Src)

		var encoded bytes.Buffer
		if err := png.Encode(&encoded, canvas); err != nil {
			return nil, "", 0, 0, fmt.Errorf("document: pdf export: encode webp image: %w", err)
		}
		return encoded.Bytes(), "png", bounds.Dx(), bounds.Dy(), nil

	case "image/png":
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("document: pdf export: decode png image: %w", err)
		}
		return data, "png", config.Width, config.Height, nil

	case "image/jpeg", "image/jpg":
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("document: pdf export: decode jpeg image: %w", err)
		}
		return data, "jpg", config.Width, config.Height, nil

	case "image/gif":
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("document: pdf export: decode gif image: %w", err)
		}
		return data, "gif", config.Width, config.Height, nil
	}

	return nil, "", 0, 0, fmt.Errorf("document: pdf export: unsupported image type %q", mime)
}

func pdfParagraphAlignment(attrs map[string]any) (string, bool) {
	value, present, err := stringAttr(attrs, "textAlign")
	if err != nil || !present {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "left", "start":
		return "left", true
	case "center":
		return "center", true
	case "right", "end":
		return "right", true
	case "justify":
		return "justify", true
	default:
		return "", false
	}
}

func pdfCellAlignment(attrs map[string]any) (string, bool) {
	value, present, err := stringAttr(attrs, "alignment")
	if err != nil || !present {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "left":
		return "left", true
	case "center":
		return "center", true
	case "right":
		return "right", true
	default:
		return "", false
	}
}
