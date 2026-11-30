package document

import (
	"strings"
	"unicode"
)

// rgb is a colour in the 0..255 range the PDF canvas uses.
type rgb struct {
	r, g, b int
}

var (
	pdfBlack      = rgb{0x00, 0x00, 0x00}
	pdfMuted      = rgb{0x59, 0x59, 0x59}
	pdfLink       = rgb{0x05, 0x63, 0xC1}
	pdfCodeFill   = rgb{0xF2, 0xF2, 0xF2}
	pdfHeaderFill = rgb{0xE7, 0xEB, 0xF0}
	pdfBorder     = rgb{0xA0, 0xA0, 0xA0}
	pdfHighlight  = rgb{0xFF, 0xF3, 0xA3}
	pdfHeaderRule = rgb{0xC8, 0xC8, 0xC8}
)

// runStyle is the fully resolved formatting of an inline run: every mark has
// already been folded into it, including the inherited block formatting.
type runStyle struct {
	bold      bool
	italic    bool
	underline bool
	strike    bool
	code      bool
	color     *rgb
	highlight *rgb
	link      string
}

// inlineAtom is one flattened inline element: either text with a style or a
// hard break.
type inlineAtom struct {
	text      string
	style     runStyle
	hardBreak bool
}

// frag is a measured piece of text placed on a line. gap is the width of the
// spaces that precede it; a gap of zero means the fragment is glued to the
// previous one (a word split across marks).
type frag struct {
	text  string
	style runStyle
	size  float64
	width float64
	gap   float64
}

// flowLine is one wrapped line of inline content.
type flowLine struct {
	frags  []frag
	width  float64
	forced bool
}

type measureKey struct {
	text   string
	family string
	style  string
	size   float64
}

type runeKey struct {
	r      rune
	family string
	style  string
	size   float64
}

// inlineAtoms flattens a block's inline content into styled atoms, folding the
// parent's base style into every run.
func (e *pdfExporter) inlineAtoms(nodes []Node, base runStyle) ([]inlineAtom, error) {
	atoms := make([]inlineAtom, 0, len(nodes))
	for _, node := range nodes {
		switch node.Type {
		case "text":
			if node.Text == "" {
				continue
			}
			atoms = append(atoms, inlineAtom{text: node.Text, style: e.resolveMarks(base, node.Marks)})
		case "hardBreak":
			atoms = append(atoms, inlineAtom{hardBreak: true})
		default:
			return nil, e.errUnsupportedInline(node.Type)
		}
	}
	return atoms, nil
}

func (e *pdfExporter) resolveMarks(base runStyle, marks []Mark) runStyle {
	style := base
	for _, mark := range marks {
		switch mark.Type {
		case "bold":
			style.bold = true
		case "italic":
			style.italic = true
		case "underline":
			style.underline = true
		case "strike":
			style.strike = true
		case "code":
			style.code = true
		case "highlight":
			color, _, _ := stringAttr(mark.Attrs, "color")
			if parsed, ok := parsePDFColor(color); ok {
				style.highlight = &parsed
			} else {
				highlight := pdfHighlight
				style.highlight = &highlight
			}
		case "textStyle":
			color, _, _ := stringAttr(mark.Attrs, "color")
			if parsed, ok := parsePDFColor(color); ok {
				style.color = &parsed
			}
		case "link":
			href, _, _ := stringAttr(mark.Attrs, "href")
			style.link = href
		}
	}

	// A link stays blue and underlined, whatever the other marks say.
	if style.link != "" {
		color := pdfLink
		style.color = &color
		style.underline = true
	}

	return style
}

func parsePDFColor(value string) (rgb, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "#") {
		return rgb{}, false
	}
	digits := value[1:]
	switch len(digits) {
	case 3:
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	case 6:
	default:
		return rgb{}, false
	}

	var channels [3]uint8
	for index := 0; index < 3; index++ {
		high, ok := hexNibble(digits[index*2])
		if !ok {
			return rgb{}, false
		}
		low, ok := hexNibble(digits[index*2+1])
		if !ok {
			return rgb{}, false
		}
		channels[index] = high<<4 | low
	}
	return rgb{int(channels[0]), int(channels[1]), int(channels[2])}, true
}

func (e *pdfExporter) fontFamily(style runStyle) string {
	if style.code {
		return e.monoFamily
	}
	return e.baseFamily
}

func (e *pdfExporter) fontStyle(style runStyle) string {
	family := e.fontFamily(style)
	value := ""
	if style.bold {
		value += "B"
	}
	if style.italic {
		value += "I"
	}
	// Noto Sans Mono has no italic face. Italic falls back to regular and
	// bold-italic to bold.
	if family == e.monoFamily && strings.Contains(value, "I") {
		value = strings.ReplaceAll(value, "I", "")
	}
	return value
}

func (e *pdfExporter) applyFont(style runStyle, size float64) {
	e.pdf.SetFont(e.fontFamily(style), e.fontStyle(style), size)
}

func (e *pdfExporter) measure(text string, style runStyle, size float64) float64 {
	key := measureKey{text: text, family: e.fontFamily(style), style: e.fontStyle(style), size: size}
	if width, ok := e.widthCache[key]; ok {
		return width
	}
	e.applyFont(style, size)
	width := e.pdf.GetStringWidth(text)
	e.widthCache[key] = width
	return width
}

func (e *pdfExporter) runeWidth(r rune, style runStyle, size float64) float64 {
	key := runeKey{r: r, family: e.fontFamily(style), style: e.fontStyle(style), size: size}
	if width, ok := e.runeCache[key]; ok {
		return width
	}
	e.applyFont(style, size)
	width := e.pdf.GetStringWidth(string(r))
	e.runeCache[key] = width
	return width
}

func (e *pdfExporter) measureSpaces(count int, style runStyle, size float64) float64 {
	if count <= 0 {
		return 0
	}
	return e.measure(strings.Repeat(" ", count), style, size)
}

// lineHeightFor converts a point size into the line box height in millimetres
// using the document's line height multiplier.
func (e *pdfExporter) lineHeightFor(size float64) float64 {
	return size * ptToMM * e.settings.LineHeight
}

func (e *pdfExporter) fontMetrics(style runStyle, size float64) (ascent, descent float64) {
	desc := e.pdf.GetFontDesc(e.fontFamily(style), e.fontStyle(style))
	scale := size * ptToMM / 1000
	return float64(desc.Ascent) * scale, float64(desc.Descent) * scale
}

// baselineFor places a baseline inside a line box so the glyphs sit centred.
func (e *pdfExporter) baselineFor(lineTop, lineHeight float64, style runStyle, size float64) float64 {
	ascent, descent := e.fontMetrics(style, size)
	return lineTop + (lineHeight+ascent-descent)/2
}

// lineBuilder wraps atoms into lines, breaking on spaces and by character for
// words wider than the available width.
type lineBuilder struct {
	e            *pdfExporter
	avail        float64
	size         float64
	lines        []flowLine
	current      flowLine
	currentWidth float64
}

func (e *pdfExporter) wrapAtoms(atoms []inlineAtom, avail, size float64) []flowLine {
	builder := &lineBuilder{e: e, avail: avail, size: size}

	var word strings.Builder
	var wordStyle runStyle
	pendingSpaces := 0
	var spaceStyle runStyle

	flushWord := func() {
		if word.Len() == 0 {
			return
		}
		text := word.String()
		word.Reset()

		gap := 0.0
		if pendingSpaces > 0 {
			gap = e.measureSpaces(pendingSpaces, spaceStyle, size)
			pendingSpaces = 0
		}
		builder.addWord(text, wordStyle, gap)
	}

	for _, atom := range atoms {
		if atom.hardBreak {
			flushWord()
			builder.forceBreak()
			pendingSpaces = 0
			continue
		}

		if word.Len() > 0 && atom.style != wordStyle {
			flushWord()
		}
		wordStyle = atom.style

		for _, r := range atom.text {
			if unicode.IsSpace(r) {
				flushWord()
				if pendingSpaces == 0 {
					spaceStyle = atom.style
				}
				pendingSpaces++
				continue
			}
			word.WriteRune(r)
		}
	}
	flushWord()

	return builder.finish()
}

func (b *lineBuilder) addWord(text string, style runStyle, gap float64) {
	width := b.e.measure(text, style, b.size)
	if width <= 0 {
		return
	}

	if len(b.current.frags) == 0 {
		if width <= b.avail {
			b.appendFrag(text, style, width, 0)
			return
		}
		b.breakWord(text, style, width)
		return
	}

	if gap == 0 {
		// Glued to the previous fragment: the line may only break inside it.
		if b.currentWidth+width <= b.avail {
			b.appendFrag(text, style, width, 0)
			return
		}
		b.breakWord(text, style, width)
		return
	}

	if b.currentWidth+gap+width <= b.avail {
		b.appendFrag(text, style, width, gap)
		return
	}

	b.flush(false)
	if width <= b.avail {
		b.appendFrag(text, style, width, 0)
		return
	}
	b.breakWord(text, style, width)
}

// breakWord splits a word that is wider than the line by characters, filling
// the rest of the current line before moving to the next one.
func (b *lineBuilder) breakWord(text string, style runStyle, width float64) {
	runes := []rune(text)
	for len(runes) > 0 {
		if b.currentWidth >= b.avail {
			b.flush(false)
		}

		available := b.avail - b.currentWidth
		chunkWidth := 0.0
		count := 0
		for count < len(runes) {
			rw := b.e.runeWidth(runes[count], style, b.size)
			if count > 0 && chunkWidth+rw > available {
				break
			}
			chunkWidth += rw
			count++
			if chunkWidth > available {
				break
			}
		}
		if count == 0 {
			count = 1
			chunkWidth = b.e.runeWidth(runes[0], style, b.size)
		}

		b.appendFrag(string(runes[:count]), style, chunkWidth, 0)
		runes = runes[count:]
		if len(runes) > 0 {
			b.flush(false)
		}
	}
}

func (b *lineBuilder) appendFrag(text string, style runStyle, width, gap float64) {
	b.current.frags = append(b.current.frags, frag{text: text, style: style, size: b.size, width: width, gap: gap})
	b.currentWidth += gap + width
	b.current.width = b.currentWidth
}

func (b *lineBuilder) flush(forced bool) {
	if len(b.current.frags) == 0 {
		return
	}
	b.current.forced = forced
	b.lines = append(b.lines, b.current)
	b.current = flowLine{}
	b.currentWidth = 0
}

func (b *lineBuilder) forceBreak() {
	if len(b.current.frags) > 0 {
		b.flush(true)
		return
	}
	b.lines = append(b.lines, flowLine{forced: true})
}

func (b *lineBuilder) finish() []flowLine {
	if len(b.current.frags) > 0 {
		b.flush(false)
	}
	if len(b.lines) == 0 {
		b.lines = append(b.lines, flowLine{})
	}
	return b.lines
}

// drawFlowLine paints one line. lineTop is the absolute top of the line box.
// justify adds the extra space to every inter-word gap.
func (e *pdfExporter) drawFlowLine(line flowLine, x, avail, lineTop, lineHeight float64, align string, justify bool, quoteRuleX float64) {
	if len(line.frags) == 0 {
		return
	}

	startX := x
	switch align {
	case "center":
		startX = x + (avail-line.width)/2
	case "right":
		startX = x + avail - line.width
	}

	extra := 0.0
	if justify {
		gaps := 0
		for _, f := range line.frags {
			if f.gap > 0 {
				gaps++
			}
		}
		if gaps > 0 {
			extra = (avail - line.width) / float64(gaps)
		}
	}

	if quoteRuleX > 0 {
		e.pdf.SetDrawColor(pdfBorder.r, pdfBorder.g, pdfBorder.b)
		e.pdf.SetLineWidth(0.6)
		e.pdf.Line(quoteRuleX, lineTop, quoteRuleX, lineTop+lineHeight)
	}

	cursor := startX
	for _, f := range line.frags {
		if f.gap > 0 {
			cursor += f.gap
			if justify {
				cursor += extra
			}
		}

		e.applyFont(f.style, f.size)
		ascent, descent := e.fontMetrics(f.style, f.size)
		baseline := e.baselineFor(lineTop, lineHeight, f.style, f.size)

		if f.style.highlight != nil {
			color := *f.style.highlight
			e.pdf.SetFillColor(color.r, color.g, color.b)
			e.pdf.Rect(cursor, baseline-ascent-0.4, f.width, ascent-descent+0.8, "F")
		}

		textColor := pdfBlack
		if f.style.color != nil {
			textColor = *f.style.color
		}
		e.pdf.SetTextColor(textColor.r, textColor.g, textColor.b)
		e.pdf.Text(cursor, baseline, f.text)

		e.pdf.SetDrawColor(textColor.r, textColor.g, textColor.b)
		e.pdf.SetLineWidth(0.25)
		if f.style.strike {
			strikeY := baseline - f.size*ptToMM*0.30
			e.pdf.Line(cursor, strikeY, cursor+f.width, strikeY)
		}
		if f.style.underline {
			underlineY := baseline + f.size*ptToMM*0.10
			e.pdf.Line(cursor, underlineY, cursor+f.width, underlineY)
		}
		if f.style.link != "" {
			height := ascent - descent
			e.pdf.LinkString(cursor, baseline-ascent, f.width, height, f.style.link)
		}

		cursor += f.width
	}
}

func (e *pdfExporter) errUnsupportedInline(nodeType string) error {
	return &pdfUnsupportedError{kind: "inline node", name: nodeType}
}

func unsupportedBlock(nodeType string) error {
	return &pdfUnsupportedError{kind: "node", name: nodeType}
}

type pdfUnsupportedError struct {
	kind string
	name string
}

func (err *pdfUnsupportedError) Error() string {
	return "document: pdf export: cannot export " + err.kind + " type " + "\"" + err.name + "\""
}
