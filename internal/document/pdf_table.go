package document

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// cellLine is one laid-out line inside a table cell, positioned relative to
// the cell's content top.
type cellLine struct {
	frags   []frag
	width   float64
	top     float64
	height  float64
	align   string
	justify bool
	indent  float64
	code    bool
	rule    bool
}

type cellLayout struct {
	lines  []cellLine
	height float64
}

// planPDFTable computes which grid column every model cell starts at. It
// mirrors the DOCX planner but reports PDF-specific errors.
func planPDFTable(node Node) ([][]cellPlacement, int, error) {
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
		return nil, 0, errors.New("table has no columns")
	}

	carry := make([]int, width)
	placements := make([][]cellPlacement, 0, len(rows))

	for rowIndex, row := range rows {
		carried := append([]int(nil), carry...)
		column := 0
		rowPlacements := make([]cellPlacement, 0, len(row.Content))

		for cellIndex, cell := range row.Content {
			for column < width && carry[column] > 0 {
				column++
			}
			span := colspan(cell)
			if column >= width || column+span > width {
				return nil, 0, fmt.Errorf(
					"table cell %d in row %d does not fit the table grid",
					cellIndex+1, rowIndex+1)
			}

			rowspanValue := rowspan(cell)
			if rowspanValue > len(rows)-rowIndex {
				return nil, 0, fmt.Errorf(
					"table cell %d in row %d spans past the last row",
					cellIndex+1, rowIndex+1)
			}

			rowPlacements = append(rowPlacements, cellPlacement{node: cell, column: column})
			if rowspanValue > 1 {
				for offset := 0; offset < span; offset++ {
					carry[column+offset] = rowspanValue - 1
				}
			}
			column += span
		}

		placements = append(placements, rowPlacements)
		for index := range carry {
			if carried[index] > 0 {
				carry[index]--
			}
		}
	}

	return placements, width, nil
}

func (e *pdfExporter) renderTable(node Node, ctx pdfBlockContext) error {
	placements, columns, err := planPDFTable(node)
	if err != nil {
		return fmt.Errorf("document: pdf export: %w", err)
	}

	avail := e.contentWidth - ctx.indent
	widths := e.tableColumnWidths(placements, columns, avail)
	offsets := make([]float64, columns)
	cursor := 0.0
	for index, width := range widths {
		offsets[index] = cursor
		cursor += width
	}

	heights := make([]float64, len(placements))
	layouts := make(map[[2]int]*cellLayout)
	for rowIndex, row := range placements {
		rowHeight := 0.0
		for _, placement := range row {
			cellWidth := sumColumnWidths(widths, placement.column, colspan(placement.node))
			layout := e.layoutCell(placement.node, cellWidth-2*pdfCellPadding, rowIndex == 0)
			layouts[[2]int{rowIndex, placement.column}] = layout

			cellHeight := layout.height + 2*pdfCellPadding
			if cellHeight > rowHeight {
				rowHeight = cellHeight
			}
		}
		if rowHeight < 4 {
			rowHeight = 4
		}
		heights[rowIndex] = rowHeight
	}

	if len(heights) == 0 {
		return nil
	}

	// Never start a table with only its header at the bottom of a page.
	required := heights[0]
	if len(heights) > 1 {
		required += heights[1]
	}
	if required > e.contentBottom-e.contentTop {
		required = heights[0]
	}
	e.ensureSpace(required)

	for rowIndex := range placements {
		if e.y+heights[rowIndex] > e.contentBottom+1e-9 {
			e.addPage()
			if rowIndex > 0 {
				e.drawTableRow(0, placements[0], widths, offsets, heights, layouts)
				e.y += heights[0]
			}
		}

		e.drawTableRow(rowIndex, placements[rowIndex], widths, offsets, heights, layouts)
		e.y += heights[rowIndex]
	}

	e.y += e.spacingAfter(ctx)
	return nil
}

func (e *pdfExporter) drawTableRow(rowIndex int, row []cellPlacement, widths, offsets, heights []float64, layouts map[[2]int]*cellLayout) {
	for _, placement := range row {
		cellWidth := sumColumnWidths(widths, placement.column, colspan(placement.node))
		x := e.left + offsets[placement.column]

		height := heights[rowIndex]
		if span := rowspan(placement.node); span > 1 && rowIndex+span <= len(heights) {
			spanHeight := sumColumnWidths(heights, rowIndex, span)
			if e.y+spanHeight <= e.contentBottom+1e-9 {
				height = spanHeight
			}
		}

		if rowIndex == 0 {
			e.pdf.SetFillColor(pdfHeaderFill.r, pdfHeaderFill.g, pdfHeaderFill.b)
			e.pdf.Rect(x, e.y, cellWidth, height, "F")
		}

		e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
		e.pdf.SetLineWidth(0.2)
		e.pdf.Rect(x, e.y, cellWidth, height, "D")

		if layout := layouts[[2]int{rowIndex, placement.column}]; layout != nil {
			e.drawCellLayout(layout, x+pdfCellPadding, e.y+pdfCellPadding, cellWidth-2*pdfCellPadding)
		}
	}
}

func (e *pdfExporter) drawCellLayout(layout *cellLayout, x, y, width float64) {
	for _, line := range layout.lines {
		lineTop := y + line.top

		if line.rule {
			ruleY := lineTop + line.height/2
			e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
			e.pdf.SetLineWidth(0.3)
			e.pdf.Line(x, ruleY, x+width, ruleY)
			continue
		}

		if line.code {
			e.pdf.SetFillColor(pdfCodeFill.r, pdfCodeFill.g, pdfCodeFill.b)
			e.pdf.Rect(x, lineTop, width, line.height, "F")
		}

		lineAvail := width - line.indent
		e.drawFlowLine(
			flowLine{frags: line.frags, width: line.width, forced: !line.justify},
			x+line.indent,
			lineAvail,
			lineTop,
			line.height,
			line.align,
			line.justify,
			0,
		)
	}
}

// layoutCell lays a cell's blocks out into text lines. It reuses the same run
// wrapper as the page flow, so inline marks, colours and links behave the
// same inside a table.
func (e *pdfExporter) layoutCell(cell Node, avail float64, header bool) *cellLayout {
	layout := &cellLayout{}
	style := runStyle{bold: header}
	align := "left"
	if value, ok := pdfCellAlignment(cell.Attrs); ok {
		align = value
	}

	builder := &cellBuilder{
		e:      e,
		layout: layout,
		avail:  avail,
		style:  style,
		align:  align,
	}
	if err := builder.blocks(cell.Content, 0, 1); err != nil {
		// Cell content was validated already; an unexpected node is treated as
		// an empty cell rather than aborting the whole export.
		return layout
	}
	layout.height = builder.cursor
	return layout
}

type cellBuilder struct {
	e      *pdfExporter
	layout *cellLayout
	avail  float64
	style  runStyle
	align  string
	cursor float64
}

func (b *cellBuilder) blocks(nodes []Node, indent float64, level int) error {
	for _, node := range nodes {
		if err := b.block(node, indent, level); err != nil {
			return err
		}
	}
	return nil
}

func (b *cellBuilder) block(node Node, indent float64, level int) error {
	switch node.Type {
	case "paragraph":
		return b.paragraph(node, indent, b.style, b.e.baseSize, b.align)

	case "heading":
		return b.heading(node, indent)

	case "bulletList", "orderedList", "taskList":
		return b.list(node, indent, level)

	case "blockquote":
		nested := b.style
		nested.italic = true
		muted := pdfMuted
		nested.color = &muted

		saved := b.style
		b.style = nested
		err := b.blocks(node.Content, indent+3, level)
		b.style = saved
		return err

	case "codeBlock":
		return b.codeBlock(node, indent)

	case "horizontalRule":
		b.layout.lines = append(b.layout.lines, cellLine{top: b.cursor, height: 2, rule: true})
		b.cursor += 2
		return nil

	case "image":
		alt, _, _ := stringAttr(node.Attrs, "alt")
		text := "[image]"
		if alt != "" {
			text = "[image: " + alt + "]"
		}
		atoms := []inlineAtom{{text: text, style: b.style}}
		b.appendLines(b.e.wrapAtoms(atoms, b.avail-indent, b.e.baseSize), indent, b.e.baseSize, b.align)
		b.cursor += 1
		return nil

	case "pageBreak":
		return nil

	default:
		return nil
	}
}

// heading renders a heading inside a table cell. It consumes a section number
// like the block renderer, so numbering matches DOCX even though a cell
// heading is not a table of contents entry.
func (b *cellBuilder) heading(node Node, indent float64) error {
	_, number, ok := b.e.nextHeading()
	prefix := ""
	if b.e.numberSections && ok {
		prefix = number + " "
	}

	style := b.style
	style.bold = true
	size := b.e.baseSize * pdfHeadingScale[headingLevel(node)]

	children := node.Content
	if prefix != "" {
		children = append([]Node{{Type: "text", Text: prefix}}, children...)
	}

	align := b.align
	if value, ok := pdfParagraphAlignment(node.Attrs); ok {
		align = value
	}

	atoms, err := b.e.inlineAtoms(children, style)
	if err != nil {
		return err
	}
	b.appendLines(b.e.wrapAtoms(atoms, b.avail-indent, size), indent, size, align)
	b.cursor += 1.2
	return nil
}

func (b *cellBuilder) paragraph(node Node, indent float64, style runStyle, size float64, align string) error {
	atoms, err := b.e.inlineAtoms(node.Content, style)
	if err != nil {
		return err
	}
	if value, ok := pdfParagraphAlignment(node.Attrs); ok {
		align = value
	}
	b.appendLines(b.e.wrapAtoms(atoms, b.avail-indent, size), indent, size, align)
	b.cursor += 1.2
	return nil
}

func (b *cellBuilder) list(list Node, indent float64, level int) error {
	start := 1
	if list.Type == "orderedList" {
		start = orderedListStart(list)
	}

	for index, item := range list.Content {
		marker := pdfListItemMarker(list, item, start+index)
		markerWidth := b.e.measure(marker+" ", b.style, b.e.baseSize)
		itemIndent := indent + math.Max(4, markerWidth)

		first := true
		for _, child := range item.Content {
			if isListBlock(child.Type) {
				if first {
					b.appendMarker(marker, indent)
					first = false
				}
				if err := b.block(child, itemIndent, level+1); err != nil {
					return err
				}
				continue
			}

			if first {
				if child.Type == "paragraph" || child.Type == "heading" {
					style := b.style
					size := b.e.baseSize
					if child.Type == "heading" {
						style.bold = true
						size *= pdfHeadingScale[headingLevel(child)]
					}
					atoms, err := b.e.inlineAtoms(child.Content, style)
					if err != nil {
						return err
					}
					lines := b.e.wrapAtoms(atoms, b.avail-itemIndent, size)

					// Place the marker at the list indent and the body on the
					// first line's hanging indent.
					if len(lines) == 0 {
						lines = []flowLine{{}}
					}
					firstLine := lines[0]
					firstLine.frags = append([]frag{{text: marker, style: b.style, size: size, width: markerWidth}}, firstLine.frags...)
					firstLine.width += markerWidth

					b.appendLines([]flowLine{firstLine}, indent, size, b.align)
					if len(lines) > 1 {
						b.appendLines(lines[1:], itemIndent, size, b.align)
					}
				} else {
					b.appendMarker(marker, indent)
					if err := b.block(child, itemIndent, level); err != nil {
						return err
					}
				}
				first = false
				continue
			}

			if err := b.block(child, itemIndent, level); err != nil {
				return err
			}
		}

		if first {
			b.appendMarker(marker, indent)
		}
		b.cursor += 0.6
	}

	return nil
}

func (b *cellBuilder) appendMarker(marker string, indent float64) {
	size := b.e.baseSize
	lineHeight := b.e.lineHeightFor(size)
	b.layout.lines = append(b.layout.lines, cellLine{
		frags:  []frag{{text: marker, style: b.style, size: size, width: b.e.measure(marker, b.style, size)}},
		width:  b.e.measure(marker, b.style, size),
		top:    b.cursor,
		height: lineHeight,
		indent: indent,
		align:  "left",
	})
	b.cursor += lineHeight
}

func (b *cellBuilder) appendLines(lines []flowLine, indent, size float64, align string) {
	lineHeight := b.e.lineHeightFor(size)
	for index, line := range lines {
		b.layout.lines = append(b.layout.lines, cellLine{
			frags:   line.frags,
			width:   line.width,
			top:     b.cursor,
			height:  lineHeight,
			align:   align,
			justify: align == "justify" && index < len(lines)-1 && !line.forced,
			indent:  indent,
		})
		b.cursor += lineHeight
	}
}

func (b *cellBuilder) codeBlock(node Node, indent float64) error {
	style := runStyle{code: true}
	size := b.e.baseSize * pdfCodeSizeFactor
	lineHeight := b.e.lineHeightFor(size)

	var code strings.Builder
	for _, child := range node.Content {
		if child.Type != "text" {
			return fmt.Errorf("document: pdf export: code block content must be text, got %q", child.Type)
		}
		code.WriteString(child.Text)
	}

	raw := code.String()
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	avail := b.avail - indent - 2
	if avail < 5 {
		avail = b.avail
	}
	for _, logical := range strings.Split(raw, "\n") {
		for _, chunk := range b.e.codeChunks(logical, style, size, avail) {
			b.layout.lines = append(b.layout.lines, cellLine{
				frags:  []frag{{text: chunk, style: style, size: size, width: b.e.measure(chunk, style, size)}},
				width:  b.e.measure(chunk, style, size),
				top:    b.cursor,
				height: lineHeight,
				indent: indent + 1,
				align:  "left",
				code:   true,
			})
			b.cursor += lineHeight
		}
	}
	b.cursor += 1
	return nil
}

// tableColumnWidths estimates a natural width per grid column, then fits the
// columns to the available content width.
func (e *pdfExporter) tableColumnWidths(placements [][]cellPlacement, columns int, avail float64) []float64 {
	preferred := make([]float64, columns)
	minimum := make([]float64, columns)

	for rowIndex, row := range placements {
		for _, placement := range row {
			cellPreferred, cellMinimum := e.cellIntrinsic(placement.node, rowIndex == 0)
			span := colspan(placement.node)
			sharePreferred := (cellPreferred + 2*pdfCellPadding) / float64(span)
			shareMinimum := (cellMinimum + 2*pdfCellPadding) / float64(span)

			for column := placement.column; column < placement.column+span && column < columns; column++ {
				if sharePreferred > preferred[column] {
					preferred[column] = sharePreferred
				}
				if shareMinimum > minimum[column] {
					minimum[column] = shareMinimum
				}
			}
		}
	}

	for index := range preferred {
		if preferred[index] <= 0 {
			preferred[index] = 20
		}
		if minimum[index] <= 0 {
			minimum[index] = 5
		}
		if minimum[index] > preferred[index] {
			minimum[index] = preferred[index]
		}
	}

	return fitColumnWidths(preferred, minimum, avail)
}

func fitColumnWidths(preferred, minimum []float64, avail float64) []float64 {
	widths := make([]float64, len(preferred))
	if len(preferred) == 0 {
		return widths
	}

	preferredTotal := 0.0
	minimumTotal := 0.0
	for index := range preferred {
		preferredTotal += preferred[index]
		minimumTotal += minimum[index]
	}

	if preferredTotal <= 0 {
		equal := avail / float64(len(preferred))
		for index := range widths {
			widths[index] = equal
		}
		return widths
	}

	if preferredTotal <= avail {
		copy(widths, preferred)
		return widths
	}

	if minimumTotal >= avail {
		equal := avail / float64(len(preferred))
		for index := range widths {
			widths[index] = equal
		}
		return widths
	}

	extraSpace := avail - minimumTotal
	extraPreferred := preferredTotal - minimumTotal
	for index := range widths {
		widths[index] = minimum[index] + (preferred[index]-minimum[index])*extraSpace/extraPreferred
		if widths[index] < 1 {
			widths[index] = 1
		}
	}
	return widths
}

func (e *pdfExporter) cellIntrinsic(cell Node, header bool) (preferred, minimum float64) {
	style := runStyle{bold: header}
	e.measureCellBlocks(cell.Content, 0, style, &preferred, &minimum)
	return preferred, minimum
}

func (e *pdfExporter) measureCellBlocks(nodes []Node, indent float64, style runStyle, preferred, minimum *float64) {
	for _, node := range nodes {
		switch node.Type {
		case "paragraph", "heading":
			blockStyle := style
			size := e.baseSize
			if node.Type == "heading" {
				blockStyle.bold = true
				size *= pdfHeadingScale[headingLevel(node)]
			}
			atoms, err := e.inlineAtoms(node.Content, blockStyle)
			if err != nil {
				continue
			}
			lines := e.wrapAtoms(atoms, 1e9, size)
			for _, line := range lines {
				if width := line.width + indent; width > *preferred {
					*preferred = width
				}
				for _, fragment := range line.frags {
					if fragment.width > *minimum {
						*minimum = fragment.width
					}
				}
			}

		case "bulletList", "orderedList", "taskList":
			start := 1
			if node.Type == "orderedList" {
				start = orderedListStart(node)
			}
			for index, item := range node.Content {
				marker := pdfListItemMarker(node, item, start+index)
				markerWidth := e.measure(marker+" ", style, e.baseSize)
				e.measureCellBlocks(item.Content, indent+math.Max(4, markerWidth), style, preferred, minimum)
			}

		case "blockquote":
			e.measureCellBlocks(node.Content, indent+3, style, preferred, minimum)

		case "codeBlock":
			blockStyle := runStyle{code: true}
			size := e.baseSize * pdfCodeSizeFactor
			var code strings.Builder
			for _, child := range node.Content {
				if child.Type == "text" {
					code.WriteString(child.Text)
				}
			}
			raw := strings.ReplaceAll(code.String(), "\r\n", "\n")
			raw = strings.ReplaceAll(raw, "\r", "\n")
			for _, line := range strings.Split(raw, "\n") {
				if width := e.measure(line, blockStyle, size) + indent; width > *preferred {
					*preferred = width
				}
			}
			if *minimum < size*ptToMM*3 {
				*minimum = size * ptToMM * 3
			}

		case "image":
			width := 40.0
			if value, present, err := intAttr(node.Attrs, "width"); err == nil && present && value > 0 {
				width = float64(value) / 96.0 * 25.4
			}
			if width+indent > *preferred {
				*preferred = width + indent
			}
			if width > *minimum {
				*minimum = width
			}
		}
	}
}

func sumColumnWidths(widths []float64, start, count int) float64 {
	total := 0.0
	for index := start; index < start+count && index < len(widths); index++ {
		total += widths[index]
	}
	return total
}
