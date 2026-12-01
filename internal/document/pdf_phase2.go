// Phase 2 PDF layout: cover page, table of contents, section numbering and
// page-bottom footnotes.
//
// The table of contents needs the page where every heading lands, which is only
// known after a full layout. The exporter therefore renders the document twice:
// the first pass draws the TOC with placeholder numbers and records the pages,
// the second pass draws the same scene with the real numbers. Both passes use
// the same plan and the same layout rules, so pagination is identical and the
// pass-1 page numbers stay valid.
package document

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// pdfTOCEntry is one table-of-contents line. headingIndex is the position of
// the heading in document order, which is also the key headingPages records.
type pdfTOCEntry struct {
	level        int
	text         string
	headingIndex int
}

// pdfPlan is everything both passes must agree on before the first block is
// drawn: the shared section numbers, the TOC entries and the footnote table.
type pdfPlan struct {
	numbers     []string
	entries     []pdfTOCEntry
	notes       []string
	noteNumbers map[string]int
}

func newPDFPlan(d *Document, settings Settings) pdfPlan {
	plan := pdfPlan{noteNumbers: make(map[string]int)}
	walkPDFNotes(d.Content, &plan)
	plan.numbers = NumberHeadings(d)
	plan.entries = collectPDFTOCEntries(d, settings, plan.numbers)
	return plan
}

// walkPDFNotes collects every footnote text in document order, deduplicating
// identical texts the same way DOCX and Markdown do.
func walkPDFNotes(node Node, plan *pdfPlan) {
	if node.Type == "text" {
		if note, ok := findMark(node.Marks, "footnote"); ok {
			text, _, _ := stringAttr(note.Attrs, "text")
			text = strings.TrimSpace(text)
			if text != "" {
				if _, exists := plan.noteNumbers[text]; !exists {
					plan.notes = append(plan.notes, text)
					plan.noteNumbers[text] = len(plan.notes)
				}
			}
		}
	}
	for _, child := range node.Content {
		walkPDFNotes(child, plan)
	}
}

// walkNumberedHeadings visits every heading in document order, matching the
// order the exporters consume section numbers. inCell reports a heading nested
// in a table cell, which is numbered but has no page anchor of its own.
func walkNumberedHeadings(node Node, inCell bool, visit func(heading Node, inCell bool)) {
	if node.Type == "heading" {
		visit(node, inCell)
		return
	}
	next := inCell || node.Type == "tableCell" || node.Type == "tableHeader"
	for _, child := range node.Content {
		walkNumberedHeadings(child, next, visit)
	}
}

// collectPDFTOCEntries prefilters the headings for the table of contents. The
// cursor advances for every heading, not only the listed ones, so the numbers
// shown next to the entries are exactly the numbers the headings carry.
func collectPDFTOCEntries(d *Document, settings Settings, numbers []string) []pdfTOCEntry {
	maxLevel := settings.TableOfContents.MaxLevel
	if maxLevel < MinTOCMaxLevel || maxLevel > MaxTOCMaxLevel {
		maxLevel = DefaultTOCMaxLevel
	}

	entries := make([]pdfTOCEntry, 0, len(numbers))
	index := 0
	walkNumberedHeadings(d.Content, false, func(heading Node, inCell bool) {
		headingIndex := index
		index++

		level := headingLevel(heading)
		if inCell || level > maxLevel {
			return
		}

		prefix := ""
		if settings.SectionNumbering && headingIndex < len(numbers) {
			prefix = numbers[headingIndex] + " "
		}
		entries = append(entries, pdfTOCEntry{
			level:        level,
			text:         prefix + inlinePlainText(heading.Content),
			headingIndex: headingIndex,
		})
	})
	return entries
}

// inlinePlainText concatenates the text of inline nodes, dropping marks and
// hard breaks. It is only used for TOC entry labels and cell headings.
func inlinePlainText(nodes []Node) string {
	var builder strings.Builder
	for _, node := range nodes {
		if node.Type == "text" {
			builder.WriteString(node.Text)
		}
	}
	return strings.TrimSpace(builder.String())
}

// renderPDFScene draws the cover, the table of contents and the body. tocPages
// is nil in the first pass and the recorded heading pages in the second one.
func (d *Document) renderPDFScene(exporter *pdfExporter, plan pdfPlan, tocPages map[int]int) error {
	exporter.sectionNumbers = plan.numbers
	exporter.tocEntries = plan.entries
	exporter.tocPages = tocPages
	exporter.noteTexts = plan.notes
	exporter.noteNumbers = plan.noteNumbers

	exporter.addPage()
	if exporter.settings.Cover.Enabled {
		exporter.renderCover()
		// The cover is page 1 and the body starts on page 2, which is also the
		// first page with a running header and footer.
		exporter.addPage()
	}
	if exporter.settings.TableOfContents.Enabled {
		exporter.renderTableOfContents()
	}

	if err := exporter.renderBlocks(d.Content.Content, pdfBlockContext{}); err != nil {
		return err
	}

	exporter.finishNotes()
	return nil
}

// nextHeading advances the shared heading cursor and returns the heading index
// and its section number. The cursor must advance once per heading, whether or
// not the number is drawn.
func (e *pdfExporter) nextHeading() (index int, number string, ok bool) {
	index = e.headingCursor
	e.headingCursor++
	if index >= len(e.sectionNumbers) {
		return index, "", false
	}
	return index, e.sectionNumbers[index], true
}

// renderTableOfContents draws the TOC title and one line per entry. Every
// entry is a single line, so the block height does not depend on the page
// numbers and both passes paginate the same way.
func (e *pdfExporter) renderTableOfContents() {
	titleSize := e.baseSize * 1.45
	titleStyle := runStyle{bold: true}
	titleHeight := e.lineHeightFor(titleSize)
	title := e.truncateToWidth(e.settings.TableOfContents.Title, titleStyle, titleSize, e.contentWidth)

	e.ensureSpace(titleHeight + pdfTOCIntroAfter)
	e.applyFont(titleStyle, titleSize)
	e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
	e.pdf.Text(e.left, e.baselineFor(e.y, titleHeight, titleStyle, titleSize), title)
	e.y += titleHeight + pdfTOCIntroAfter

	size := e.baseSize
	lineHeight := e.lineHeightFor(size) * pdfTOCLineGap
	for _, entry := range e.tocEntries {
		e.ensureSpace(lineHeight)
		e.drawTOCEntry(entry, e.tocPages[entry.headingIndex], size, lineHeight)
		e.y += lineHeight
	}
	e.y += pdfParagraphAfter
}

// drawTOCEntry paints one entry: indented label, dot leader, right-aligned
// page number. The placeholder number in the first pass is "00".
func (e *pdfExporter) drawTOCEntry(entry pdfTOCEntry, page int, size, lineHeight float64) {
	style := runStyle{}
	number := "00"
	if page > 0 {
		number = strconv.Itoa(page)
	}

	indent := float64(entry.level) * pdfTOCIndent
	if indent > e.contentWidth/2 {
		indent = e.contentWidth / 2
	}

	x := e.left + indent
	avail := e.contentWidth - indent
	pageWidth := e.measure(number, style, size)
	labelWidth := avail - pageWidth - 2*pdfTOCGap
	if labelWidth < 0 {
		labelWidth = 0
	}

	label := e.truncateToWidth(entry.text, style, size, labelWidth)
	baseline := e.baselineFor(e.y, lineHeight, style, size)

	e.applyFont(style, size)
	e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
	e.pdf.Text(x, baseline, label)

	labelWidth = e.measure(label, style, size)
	dotStart := x + labelWidth + pdfTOCGap
	dotEnd := e.left + e.contentWidth - pageWidth - pdfTOCGap
	dotWidth := e.measure(".", style, size)
	if dotWidth > 0 && dotEnd > dotStart {
		if count := int((dotEnd - dotStart) / dotWidth); count > 0 {
			e.pdf.SetTextColor(pdfMuted.r, pdfMuted.g, pdfMuted.b)
			e.pdf.Text(dotStart, baseline, strings.Repeat(".", count))
		}
	}

	e.pdf.SetTextColor(pdfBlack.r, pdfBlack.g, pdfBlack.b)
	e.pdf.Text(e.left+e.contentWidth-pageWidth, baseline, number)
}

// truncateToWidth trims text to fit avail, appending "..." when it had to cut.
func (e *pdfExporter) truncateToWidth(text string, style runStyle, size, avail float64) string {
	if avail <= 0 {
		return ""
	}
	if e.measure(text, style, size) <= avail {
		return text
	}

	const ellipsis = "..."
	limit := avail - e.measure(ellipsis, style, size)
	if limit <= 0 {
		return ellipsis
	}

	runes := []rune(text)
	width := 0.0
	cut := 0
	for cut < len(runes) {
		runeWidth := e.runeWidth(runes[cut], style, size)
		if width+runeWidth > limit {
			break
		}
		width += runeWidth
		cut++
	}
	return string(runes[:cut]) + ellipsis
}

// renderCover draws the cover page: title, subtitle, author and date centered
// in the upper-middle area. The page never renders the running header/footer.
func (e *pdfExporter) renderCover() {
	cover := e.settings.Cover
	bodyHeight := e.contentBottom - e.contentTop
	e.y = e.contentTop + bodyHeight*pdfCoverStartRatio

	titleStyle := runStyle{bold: true}
	e.drawCoverBlock(cover.Title, titleStyle, e.baseSize*pdfCoverTitleScale, 0, pdfCoverTitleAfter)

	subtitleStyle := runStyle{}
	muted := pdfMuted
	subtitleStyle.color = &muted
	e.drawCoverBlock(cover.Subtitle, subtitleStyle, e.baseSize*pdfCoverSubScale, 0, pdfCoverSubAfter)

	e.drawCoverBlock(cover.Author, runStyle{}, e.baseSize, pdfCoverAuthorBefore, pdfCoverAuthorAfter)

	dateStyle := runStyle{}
	dateStyle.color = &muted
	e.drawCoverBlock(cover.Date, dateStyle, e.baseSize*0.95, 0, 0)
}

// drawCoverBlock draws one centered, wrapped cover line with its own spacing.
// The cover is never paginated; content longer than the page is clipped by the
// page edge.
func (e *pdfExporter) drawCoverBlock(text string, style runStyle, size, before, after float64) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}

	e.y += before
	atoms := []inlineAtom{{text: text, style: style}}
	lineHeight := e.lineHeightFor(size)
	for _, line := range e.wrapAtoms(atoms, e.contentWidth, size) {
		e.drawFlowLine(line, e.left, e.contentWidth, e.y, lineHeight, "center", false, 0)
		e.y += lineHeight
	}
	e.y += after
}

// footnoteLine is one already-wrapped footnote line, ready to be painted in a
// page's footnote band.
type footnoteLine struct {
	line   flowLine
	height float64
}

// footnoteBandHeight is the room available for note text once the separator is
// accounted for.
func (e *pdfExporter) footnoteBandHeight() float64 {
	return e.footnoteBandBottom - e.footnoteBandTop - pdfFootnoteTextTop
}

// registerFootnotePage remembers the page of a note's first reference. A
// repeated reference reuses the number and does not print the note again.
func (e *pdfExporter) registerFootnotePage(number int) {
	page := e.pdf.PageNo()
	if page <= 0 {
		return
	}
	if _, done := e.notePage[number]; done {
		return
	}
	e.notePage[number] = page
	e.pageNotes[page] = append(e.pageNotes[page], number)
}

// layoutFootnoteLines wraps the notes of one page into lines, in note order.
func (e *pdfExporter) layoutFootnoteLines(numbers []int) []footnoteLine {
	if len(numbers) == 0 {
		return nil
	}

	size := e.baseSize * pdfFootnoteSizeScale
	height := e.lineHeightFor(size)
	style := runStyle{}
	muted := pdfMuted
	style.color = &muted

	lines := make([]footnoteLine, 0, len(numbers))
	for _, number := range numbers {
		if number < 1 || number > len(e.noteTexts) {
			continue
		}
		text := fmt.Sprintf("%d. %s", number, e.noteTexts[number-1])
		atoms := []inlineAtom{{text: text, style: style}}
		for _, line := range e.wrapAtoms(atoms, e.contentWidth, size) {
			lines = append(lines, footnoteLine{line: line, height: height})
		}
	}
	return lines
}

// paintFootnoteLines draws lines at the next free slot of a page's band and
// returns the height it consumed. The thin separator is drawn once per page.
func (e *pdfExporter) paintFootnoteLines(lines []footnoteLine, page int) float64 {
	if len(lines) == 0 {
		return 0
	}

	if !e.footnoteSeparator[page] {
		e.footnoteSeparator[page] = true
		e.pdf.SetDrawColor(pdfHeaderRule.r, pdfHeaderRule.g, pdfHeaderRule.b)
		e.pdf.SetLineWidth(0.2)
		y := e.footnoteBandTop + pdfFootnoteSeparator
		e.pdf.Line(e.left, y, e.left+e.contentWidth*0.35, y)
	}

	start := e.footnoteBandTop + pdfFootnoteTextTop + e.bandUsed[page]
	y := start
	for _, item := range lines {
		e.drawFlowLine(item.line, e.left, e.contentWidth, y, item.height, "left", false, 0)
		y += item.height
	}

	used := y - start
	e.bandUsed[page] += used
	return used
}

// fitFootnoteLines returns how many whole lines of the given height fit in
// height millimetres.
func fitFootnoteLines(height, lineHeight float64) int {
	if lineHeight <= 0 || height <= 0 {
		return 0
	}
	return int(math.Floor(height/lineHeight + 1e-9))
}

// closePageNotes paints the notes referenced on the page that is about to be
// closed. Notes that do not fit in the band are queued for the next page.
func (e *pdfExporter) closePageNotes() {
	if !e.hasFootnotes {
		return
	}
	page := e.pdf.PageNo()
	if page <= 0 || page <= e.notesClosedPage {
		return
	}
	e.notesClosedPage = page

	lines := e.layoutFootnoteLines(e.pageNotes[page])
	if len(lines) == 0 {
		return
	}

	fit := fitFootnoteLines(e.footnoteBandHeight()-e.bandUsed[page], lines[0].height)
	if fit > len(lines) {
		fit = len(lines)
	}
	if fit > 0 {
		e.paintFootnoteLines(lines[:fit], page)
	}
	if fit < len(lines) {
		e.pendingNoteLines = append(e.pendingNoteLines, lines[fit:]...)
	}
}

// paintCarriedNotes paints the overflow of the previous page at the top of the
// new page's band, before the page's own notes are laid out at close.
func (e *pdfExporter) paintCarriedNotes() {
	if !e.hasFootnotes || len(e.pendingNoteLines) == 0 {
		return
	}

	page := e.pdf.PageNo()
	if page <= 0 {
		return
	}

	fit := fitFootnoteLines(e.footnoteBandHeight(), e.pendingNoteLines[0].height)
	if fit > len(e.pendingNoteLines) {
		fit = len(e.pendingNoteLines)
	}
	if fit == 0 {
		return
	}

	e.paintFootnoteLines(e.pendingNoteLines[:fit], page)
	e.pendingNoteLines = e.pendingNoteLines[fit:]
}

// finishNotes closes the last page's notes and appends pages until every
// carried note line has been printed.
func (e *pdfExporter) finishNotes() {
	if !e.hasFootnotes {
		return
	}

	for {
		e.closePageNotes()
		if len(e.pendingNoteLines) == 0 {
			return
		}

		e.pdf.AddPage()
		e.y = e.contentTop
		e.pdf.SetXY(e.left, e.y)
		e.paintCarriedNotes()

		// A note line taller than the whole band cannot make progress; stop
		// instead of adding pages forever.
		if len(e.pendingNoteLines) > 0 && fitFootnoteLines(e.footnoteBandHeight(), e.pendingNoteLines[0].height) == 0 {
			return
		}
	}
}
