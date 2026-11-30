// DOCX export for the canonical document model.
//
// The exporter writes a real WordprocessingML package through
// github.com/mmonterroca/docxgo/v2: headings use the built-in Heading 1..3
// styles so Word's navigation pane and a later TOC work, tables are real
// w:tbl elements with merged cells, and header/footer page placeholders use
// real PAGE/NUMPAGES fields instead of literal text.
//
// Phase 2 settings map as follows:
//   - the table of contents is a real TOC field (docx.NewTOCField) written to
//     word/document.xml. Word and LibreOffice do not populate a TOC field when
//     they open a document: the reader must update the field (Word: right-click
//     the field and choose "Update Field", or press F9; LibreOffice: Tools >
//     Update > Indexes and Tables) before the entries appear;
//   - section numbering uses the same NumberHeadings pass as the Markdown
//     exporter, so both formats print identical numbers;
//   - footnotes are endnotes. docxgo exposes neither a footnote API nor
//     superscript run formatting, so a footnote mark becomes a literal "[n]"
//     reference and the notes are appended under a "Notes" heading;
//   - the cover page gets its own section with an empty header and footer, so
//     the running header starts with the body. The next-page section break that
//     ends the cover is the page break: content starts on page 2;
//   - the TOC title uses the registered "TOCHeading" style, which is not a
//     Heading style, so Word does not list the title inside its own TOC.
//
// Approximations, because docxgo exposes no API for them:
//   - bullets and numbers are glyph runs ("•", "1.", "☐"/"☒") on a styled,
//     hanging-indented paragraph, not Word numbering definitions; an ordered
//     list's start attribute is honoured by the glyph text;
//   - the run-level "highlight" mark can only use Word's fixed highlight
//     palette, so an arbitrary hex colour is mapped to the nearest palette
//     entry and the "code" mark's light grey shading becomes highlight
//     "lightGray" (Word exposes no arbitrary run shading through docxgo);
//   - a list marker is followed by a space instead of a tab stop, because
//     docxgo has no run-level tab API;
//   - tables nested in a blockquote or list item are not indented: docxgo
//     exposes no table indentation;
//   - webp images are transcoded to PNG for embedding, because docxgo only
//     accepts PNG, JPEG and GIF in memory and has no webp media type.
//
// Everything else maps directly: page size, orientation, margins, default
// font and size, alignment, line spacing, paragraph shading, paragraph
// borders, table grid borders, merged cells and line/page breaks.
package document

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"
	"time"

	docx "github.com/mmonterroca/docxgo/v2"
	"github.com/mmonterroca/docxgo/v2/domain"
	"golang.org/x/image/webp"
)

// Twips are 1/20 of a point and 1/1440 of an inch; Word stores page geometry
// in them.
const (
	twipsPerInch = 1440.0
	twipsPerMM   = 56.69291338582677

	// docxIndentStep is one list or blockquote nesting step (0.5 inch).
	docxIndentStep = 720
	// docxHangingIndent pulls the first line of a list item left of its body.
	docxHangingIndent = 360

	listBulletStyleID = "ListBullet"
	listNumberStyleID = "ListNumber"
	docxBulletGlyph   = "• "
	docxUncheckedBox  = "☐ "
	docxCheckedBox    = "☒ "

	docxHeaderStyle = domain.StyleIDHeader
	docxFooterStyle = domain.StyleIDFooter

	// docxTOCHeadingStyleID is the registered style of the table of contents
	// title. It looks like a heading but is not a Heading style, so the TOC
	// field does not list the title inside its own table.
	docxTOCHeadingStyleID = "TOCHeading"

	// docxEndnotesHeading is the heading of the appended endnotes section.
	docxEndnotesHeading = "Notes"
)

// Cover page spacing, in twips (1440 per inch). The title starts well below
// the top margin and the author block sits in the lower half of the page.
const (
	docxCoverTitleBefore   = 3600
	docxCoverTitleAfter    = 480
	docxCoverSubtitleAfter = 1440
	docxCoverAuthorBefore  = 1440
	docxCoverAuthorAfter   = 240
	docxCoverDateAfter     = 0
	docxTOCTitleBefore     = 0
	docxTOCTitleAfter      = 240
)

// Font names used for the three document font families. The bundled UI
// offers a family choice, not a font picker.
const (
	docxFontSans  = "Noto Sans"
	docxFontSerif = "Noto Serif"
	docxFontMono  = "Noto Sans Mono"
)

var (
	docxMutedColor = domain.Color{R: 0x59, G: 0x59, B: 0x59}
	docxLinkColor  = domain.Color{R: 0x05, G: 0x63, B: 0xC1}
	docxCodeFill   = domain.Color{R: 0xF2, G: 0xF2, B: 0xF2}
	docxHeaderFill = domain.Color{R: 0xE7, G: 0xEB, B: 0xF0}
	docxRuleColor  = domain.Color{R: 0xA0, G: 0xA0, B: 0xA0}
)

// DOCX exports the document as a Word .docx package.
func (d *Document) DOCX() ([]byte, error) {
	doc, err := d.buildDOCX()
	if err != nil {
		return nil, err
	}

	var buffer bytes.Buffer
	if _, err := doc.WriteTo(&buffer); err != nil {
		return nil, fmt.Errorf("document: docx export: write package: %w", err)
	}

	return buffer.Bytes(), nil
}

// buildDOCX assembles the docxgo document model. It is separate from DOCX so
// tests can run the library's own validation on the built document.
func (d *Document) buildDOCX() (domain.Document, error) {
	if d == nil {
		return nil, errors.New("document: nil document")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}

	settings := d.Settings.Normalized()

	doc := docx.NewDocument()
	if settings.Title != "" {
		if err := doc.SetMetadata(&domain.Metadata{Title: settings.Title}); err != nil {
			return nil, fmt.Errorf("document: docx export: metadata: %w", err)
		}
	}

	font := docxFontName(settings.FontFamily)
	fontSetter, ok := doc.(interface{ SetDefaultFont(string) error })
	if !ok {
		return nil, errors.New("document: docx export: library does not expose a default font")
	}
	if err := fontSetter.SetDefaultFont(font); err != nil {
		return nil, fmt.Errorf("document: docx export: default font: %w", err)
	}

	sizeSetter, ok := doc.(interface{ SetDefaultFontSize(int) error })
	if !ok {
		return nil, errors.New("document: docx export: library does not expose a default font size")
	}
	halfPoints := int(math.Round(settings.FontSizePT * 2))
	if err := sizeSetter.SetDefaultFontSize(halfPoints); err != nil {
		return nil, fmt.Errorf("document: docx export: default font size: %w", err)
	}

	section, err := doc.DefaultSection()
	if err != nil {
		return nil, fmt.Errorf("document: docx export: default section: %w", err)
	}
	if err := applySectionSettings(section, settings); err != nil {
		return nil, err
	}

	if err := addListStyles(doc); err != nil {
		return nil, err
	}
	if settings.TableOfContents.Enabled {
		if err := addTOCHeadingStyle(doc); err != nil {
			return nil, err
		}
	}

	renderer := &docxRenderer{
		settings:          settings,
		monoFont:          docxFontMono,
		lineSpacing:       int(math.Round(settings.LineHeight * 240)),
		contentWidthTwips: contentWidthTwips(settings),
		numberSections:    settings.SectionNumbering,
	}
	if renderer.numberSections {
		renderer.sectionNumbers = sectionNumberList{numbers: NumberHeadings(d)}
	}

	// The cover owns the first section. A next-page section break at its end is
	// Word's page break and starts the body section on page 2; the body section
	// is the one that carries the running header and footer.
	if settings.Cover.Enabled {
		if err := renderer.renderCover(doc, settings.Cover); err != nil {
			return nil, err
		}
		bodySection, err := doc.AddSection()
		if err != nil {
			return nil, fmt.Errorf("document: docx export: body section: %w", err)
		}
		if err := applySectionSettings(bodySection, settings); err != nil {
			return nil, err
		}
		section = bodySection
	}

	if settings.TableOfContents.Enabled {
		if err := renderer.renderTableOfContents(doc, settings.TableOfContents); err != nil {
			return nil, err
		}
	}

	if err := renderer.renderBlocks(doc, d.Content.Content, blockContext{}); err != nil {
		return nil, err
	}
	if err := renderer.renderEndnotes(doc); err != nil {
		return nil, err
	}

	// A .docx body must not be empty; Word rejects a package with no block.
	if len(doc.Paragraphs()) == 0 && len(doc.Tables()) == 0 {
		if _, err := doc.AddParagraph(); err != nil {
			return nil, fmt.Errorf("document: docx export: empty document: %w", err)
		}
	}

	if err := renderer.renderSectionParts(section); err != nil {
		return nil, err
	}

	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("document: docx export: invalid package: %w", err)
	}

	return doc, nil
}

// addListStyles registers the style-based list paragraphs. docxgo cannot
// write numbering definitions, so the bullet/number glyph carries the marker
// and the style supplies the indentation and semantic name.
func addListStyles(doc domain.Document) error {
	manager := doc.StyleManager()
	for _, style := range []struct {
		id   string
		name string
	}{
		{id: listBulletStyleID, name: "List Bullet"},
		{id: listNumberStyleID, name: "List Number"},
	} {
		paragraphStyle := docx.NewParagraphStyle(style.id, style.name)
		if err := paragraphStyle.SetBasedOn(domain.StyleIDNormal); err != nil {
			return fmt.Errorf("document: docx export: list style: %w", err)
		}
		if err := paragraphStyle.SetIndentation(domain.Indentation{
			Left:    docxIndentStep,
			Hanging: docxHangingIndent,
		}); err != nil {
			return fmt.Errorf("document: docx export: list style: %w", err)
		}
		if err := manager.AddStyle(paragraphStyle); err != nil {
			return fmt.Errorf("document: docx export: list style: %w", err)
		}
	}
	return nil
}

// addTOCHeadingStyle registers the style of the table of contents title. It
// reads as a heading but is not a Heading style and carries no outline level,
// so the TOC field does not list the title inside its own table.
func addTOCHeadingStyle(doc domain.Document) error {
	manager := doc.StyleManager()

	style := docx.NewParagraphStyle(docxTOCHeadingStyleID, "TOC Heading")
	if err := style.SetBasedOn(domain.StyleIDNormal); err != nil {
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}
	if err := style.SetBold(true); err != nil {
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}
	if err := style.SetSize(32); err != nil { // 16 pt, half-points
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}
	if err := style.SetSpacingBefore(docxTOCTitleBefore); err != nil {
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}
	if err := style.SetSpacingAfter(docxTOCTitleAfter); err != nil {
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}
	if err := manager.AddStyle(style); err != nil {
		return fmt.Errorf("document: docx export: TOC heading style: %w", err)
	}

	return nil
}

// applySectionSettings copies the document page settings onto a section. Both
// the cover section and the body section get the same geometry, so the cover
// has no page-layout surprise on screen or in print.
func applySectionSettings(section domain.Section, settings Settings) error {
	if err := section.SetPageSize(docxPageSize(settings.PageSize)); err != nil {
		return fmt.Errorf("document: docx export: page size: %w", err)
	}

	margins := section.Margins()
	margins.Top = mmToTwips(settings.MarginsMM.Top)
	margins.Right = mmToTwips(settings.MarginsMM.Right)
	margins.Bottom = mmToTwips(settings.MarginsMM.Bottom)
	margins.Left = mmToTwips(settings.MarginsMM.Left)
	if err := section.SetMargins(margins); err != nil {
		return fmt.Errorf("document: docx export: margins: %w", err)
	}

	if strings.EqualFold(settings.Orientation, "landscape") {
		if err := section.SetOrientation(domain.OrientationLandscape); err != nil {
			return fmt.Errorf("document: docx export: orientation: %w", err)
		}
	}

	return nil
}

func docxFontName(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "serif":
		return docxFontSerif
	case "mono":
		return docxFontMono
	default:
		return docxFontSans
	}
}

func docxPageSize(pageSize string) domain.PageSize {
	switch strings.ToLower(strings.TrimSpace(pageSize)) {
	case "letter":
		return domain.PageSizeLetter
	case "legal":
		return domain.PageSizeLegal
	default:
		return domain.PageSizeA4
	}
}

func mmToTwips(mm float64) int {
	return int(math.Round(mm * twipsPerMM))
}

// contentWidthTwips is the usable text width: page width minus both margins,
// with the page dimensions swapped for landscape.
func contentWidthTwips(settings Settings) int {
	page := docxPageSize(settings.PageSize)
	width := page.Width
	if strings.EqualFold(settings.Orientation, "landscape") && width < page.Height {
		width = page.Height
	}
	content := width - mmToTwips(settings.MarginsMM.Left) - mmToTwips(settings.MarginsMM.Right)
	if content <= 0 {
		return width - 2*mmToTwips(DefaultMargins.Left)
	}
	return content
}

// blockContainer is every docxgo element that can receive block content.
type blockContainer interface {
	AddParagraph() (domain.Paragraph, error)
	AddTable(rows, cols int) (domain.Table, error)
}

// blockContext carries the inherited formatting of the block being rendered.
type blockContext struct {
	// listLevel is 1-based inside a list, 0 outside.
	listLevel  int
	quoteDepth int
	// bold is set for a table's header row.
	bold bool
	// defaultAlign is used when a block has no textAlign of its own.
	defaultAlign domain.Alignment

	// marker is prefixed to this paragraph only (a list item's first block).
	marker    string
	listStyle string
}

type inlineContext struct {
	bold   bool
	italic bool
	color  *domain.Color
}

type runFormat struct {
	bold      bool
	italic    bool
	underline bool
	strike    bool
	font      string
	color     *domain.Color
	highlight domain.HighlightColor
}

type docxRenderer struct {
	settings          Settings
	monoFont          string
	lineSpacing       int
	contentWidthTwips int

	// numberSections turns settings.SectionNumbering into a "1.2" prefix on
	// every heading paragraph. sectionNumbers is the shared pre-pass result.
	numberSections bool
	sectionNumbers sectionNumberList

	// footnotes collects the endnote texts in first-appearance order and
	// deduplicates identical texts, matching the Markdown exporter.
	footnotes      []string
	footnoteNumber map[string]int
}

func (r *docxRenderer) renderBlocks(container blockContainer, nodes []Node, ctx blockContext) error {
	for _, node := range nodes {
		if err := r.renderBlock(container, node, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *docxRenderer) renderBlock(container blockContainer, node Node, ctx blockContext) error {
	switch node.Type {
	case "paragraph":
		return r.renderParagraph(container, node, ctx, docxParagraphStyle(node), "")

	case "heading":
		level := headingLevel(node)
		prefix := ""
		if r.numberSections {
			if number, ok := r.sectionNumbers.next(); ok {
				prefix = number + " "
			}
		}
		return r.renderParagraph(container, node, ctx, "Heading"+fmt.Sprint(level), prefix)

	case "bulletList", "orderedList", "taskList":
		return r.renderList(container, node, ctx)

	case "blockquote":
		nested := ctx
		nested.quoteDepth++
		return r.renderBlocks(container, node.Content, nested)

	case "codeBlock":
		return r.renderCodeBlock(container, node, ctx)

	case "horizontalRule":
		return r.renderHorizontalRule(container, ctx)

	case "pageBreak":
		return r.renderPageBreak(container, ctx)

	case "image":
		return r.renderImage(container, node, ctx)

	case "table":
		return r.renderTable(container, node, ctx)

	default:
		return fmt.Errorf("document: docx export: cannot export node type %q", node.Type)
	}
}

// docxParagraphStyle maps the model's named paragraph style to the closest
// built-in Word style. "lead" reads as a subtitle and "caption" as a caption;
// "normal" and an empty style keep the default body paragraph.
func docxParagraphStyle(node Node) string {
	style, _, _ := stringAttr(node.Attrs, "style")
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "lead":
		return domain.StyleIDSubtitle
	case "caption":
		return domain.StyleIDCaption
	default:
		return ""
	}
}

func (r *docxRenderer) renderParagraph(container blockContainer, node Node, ctx blockContext, style, prefix string) error {
	if style == "" {
		style = ctx.listStyle
	}
	paragraph, err := r.addParagraph(container, ctx, style)
	if err != nil {
		return err
	}

	align := ctx.defaultAlign
	if value, ok := textAlign(node.Attrs); ok {
		align = value
	}
	if err := paragraph.SetAlignment(align); err != nil {
		return fmt.Errorf("document: docx export: alignment: %w", err)
	}

	if ctx.marker != "" {
		if err := r.writePlain(paragraph, ctx.marker, baseFormat(ctx)); err != nil {
			return err
		}
	}
	if prefix != "" {
		if err := r.writePlain(paragraph, prefix, baseFormat(ctx)); err != nil {
			return err
		}
	}

	return r.renderInline(paragraph, node.Content, baseInline(ctx))
}

// addParagraph creates a paragraph with the indentation and line spacing
// every exported block shares.
func (r *docxRenderer) addParagraph(container blockContainer, ctx blockContext, style string) (domain.Paragraph, error) {
	paragraph, err := container.AddParagraph()
	if err != nil {
		return nil, fmt.Errorf("document: docx export: add paragraph: %w", err)
	}

	if style != "" {
		if err := paragraph.SetStyle(style); err != nil {
			return nil, fmt.Errorf("document: docx export: paragraph style: %w", err)
		}
	}

	left := ctx.listLevel*docxIndentStep + ctx.quoteDepth*docxIndentStep
	if left > 0 {
		if err := paragraph.SetIndentLeft(left); err != nil {
			return nil, fmt.Errorf("document: docx export: indentation: %w", err)
		}
	}
	if ctx.marker != "" {
		if err := paragraph.SetIndentHanging(docxHangingIndent); err != nil {
			return nil, fmt.Errorf("document: docx export: indentation: %w", err)
		}
	}

	if r.lineSpacing > 0 {
		if err := paragraph.SetLineSpacing(domain.LineSpacing{
			Rule:  domain.LineSpacingAuto,
			Value: r.lineSpacing,
		}); err != nil {
			return nil, fmt.Errorf("document: docx export: line spacing: %w", err)
		}
	}

	return paragraph, nil
}

func (r *docxRenderer) renderList(container blockContainer, list Node, ctx blockContext) error {
	level := ctx.listLevel + 1
	number := orderedListStart(list)
	style := listBulletStyleID
	if list.Type == "orderedList" {
		style = listNumberStyleID
	}

	for index, item := range list.Content {
		marker := listItemMarker(list, item, number+index)
		itemCtx := ctx
		itemCtx.listLevel = level
		itemCtx.listStyle = style
		itemCtx.marker = ""
		itemCtx.defaultAlign = domain.AlignmentLeft

		first := true
		for _, child := range item.Content {
			if isListBlock(child.Type) {
				if err := r.renderBlock(container, child, itemCtx); err != nil {
					return err
				}
				continue
			}

			childCtx := itemCtx
			if first {
				if child.Type != "paragraph" {
					// The marker needs a paragraph of its own before a block
					// that cannot carry inline runs (a table, an image, a rule).
					if err := r.renderMarkerParagraph(container, marker, itemCtx); err != nil {
						return err
					}
				} else {
					childCtx.marker = marker
				}
				first = false
			}
			if err := r.renderBlock(container, child, childCtx); err != nil {
				return err
			}
		}

		if len(item.Content) == 0 {
			if err := r.renderMarkerParagraph(container, marker, itemCtx); err != nil {
				return err
			}
		}
	}

	return nil
}

func (r *docxRenderer) renderMarkerParagraph(container blockContainer, marker string, ctx blockContext) error {
	ctx.marker = marker
	paragraph, err := r.addParagraph(container, ctx, ctx.listStyle)
	if err != nil {
		return err
	}
	return r.writePlain(paragraph, marker, baseFormat(ctx))
}

func listItemMarker(list, item Node, number int) string {
	switch {
	case list.Type == "orderedList":
		return fmt.Sprintf("%d. ", number)
	case item.Type == "taskItem":
		if checked, _, _ := boolAttr(item.Attrs, "checked"); checked {
			return docxCheckedBox
		}
		return docxUncheckedBox
	default:
		return docxBulletGlyph
	}
}

func (r *docxRenderer) renderCodeBlock(container blockContainer, node Node, ctx blockContext) error {
	var code strings.Builder
	for _, child := range node.Content {
		if child.Type != "text" {
			return fmt.Errorf("document: docx export: code block content must be text, got %q", child.Type)
		}
		code.WriteString(child.Text)
	}

	paragraph, err := r.addParagraph(container, ctx, "")
	if err != nil {
		return err
	}
	if err := paragraph.SetShading(docxCodeFill); err != nil {
		return fmt.Errorf("document: docx export: code block shading: %w", err)
	}

	text := strings.TrimSuffix(code.String(), "\n")
	if text == "" {
		return nil
	}

	// The serializer expands "\n" inside a run into line breaks.
	return r.writePlain(paragraph, text, runFormat{font: r.monoFont})
}

func (r *docxRenderer) renderHorizontalRule(container blockContainer, ctx blockContext) error {
	paragraph, err := r.addParagraph(container, ctx, "")
	if err != nil {
		return err
	}
	return paragraph.SetBorderBottom(domain.BorderStyle{
		Style: domain.BorderSingle,
		Width: 6,
		Color: docxRuleColor,
	})
}

func (r *docxRenderer) renderPageBreak(container blockContainer, ctx blockContext) error {
	paragraph, err := r.addParagraph(container, ctx, "")
	if err != nil {
		return err
	}
	return addBreak(paragraph, domain.BreakTypePage)
}

// renderCover writes the cover page. The cover owns the first section and the
// caller ends it with a next-page section break, which is the page break that
// starts the body on page 2. No header or footer is created here, so the cover
// section renders them empty while the body section carries the running text.
func (r *docxRenderer) renderCover(container blockContainer, cover CoverSettings) error {
	if err := r.addCoverParagraph(container, cover.Title, domain.StyleIDTitle,
		domain.AlignmentCenter, docxCoverTitleBefore, docxCoverTitleAfter); err != nil {
		return err
	}
	if err := r.addCoverParagraph(container, cover.Subtitle, domain.StyleIDSubtitle,
		domain.AlignmentCenter, 0, docxCoverSubtitleAfter); err != nil {
		return err
	}
	if err := r.addCoverParagraph(container, cover.Author, "",
		domain.AlignmentCenter, docxCoverAuthorBefore, docxCoverAuthorAfter); err != nil {
		return err
	}
	return r.addCoverParagraph(container, cover.Date, "",
		domain.AlignmentCenter, 0, docxCoverDateAfter)
}

// addCoverParagraph adds one centered cover line with its own spacing. Awkward
// but deliberate: the cover ignores the body's list indentation and line
// spacing rules, which live in docxRenderer.addParagraph.
func (r *docxRenderer) addCoverParagraph(container blockContainer, text, style string, align domain.Alignment, before, after int) error {
	if text == "" {
		return nil
	}

	paragraph, err := container.AddParagraph()
	if err != nil {
		return fmt.Errorf("document: docx export: cover paragraph: %w", err)
	}
	if style != "" {
		if err := paragraph.SetStyle(style); err != nil {
			return fmt.Errorf("document: docx export: cover style: %w", err)
		}
	}
	if err := paragraph.SetAlignment(align); err != nil {
		return fmt.Errorf("document: docx export: cover alignment: %w", err)
	}
	if err := paragraph.SetSpacingBefore(before); err != nil {
		return fmt.Errorf("document: docx export: cover spacing: %w", err)
	}
	if err := paragraph.SetSpacingAfter(after); err != nil {
		return fmt.Errorf("document: docx export: cover spacing: %w", err)
	}

	return r.writePlain(paragraph, text, runFormat{})
}

// renderTableOfContents writes the TOC title and a real Word TOC field. The
// field carries the "TOC \o "1-N" \h \z \u" instruction, so Word and
// LibreOffice build the entries and page numbers when the reader updates it.
func (r *docxRenderer) renderTableOfContents(container blockContainer, toc TOCSettings) error {
	title, err := container.AddParagraph()
	if err != nil {
		return fmt.Errorf("document: docx export: TOC title: %w", err)
	}
	if err := title.SetStyle(docxTOCHeadingStyleID); err != nil {
		return fmt.Errorf("document: docx export: TOC title style: %w", err)
	}
	if err := title.SetSpacingBefore(docxTOCTitleBefore); err != nil {
		return fmt.Errorf("document: docx export: TOC title spacing: %w", err)
	}
	if err := title.SetSpacingAfter(docxTOCTitleAfter); err != nil {
		return fmt.Errorf("document: docx export: TOC title spacing: %w", err)
	}
	if err := r.writePlain(title, toc.Title, runFormat{}); err != nil {
		return err
	}

	paragraph, err := r.addParagraph(container, blockContext{}, "")
	if err != nil {
		return err
	}
	maxLevel := toc.MaxLevel
	if maxLevel < MinTOCMaxLevel || maxLevel > MaxTOCMaxLevel {
		maxLevel = DefaultTOCMaxLevel
	}

	return addField(paragraph, docx.NewTOCField(map[string]string{
		"levels":     fmt.Sprintf("1-%d", maxLevel),
		"hyperlinks": "true",
	}))
}

// renderEndnotes appends the notes collected by renderText. They are endnotes,
// not Word footnotes: the mark stays a literal "[n]" in the body and every note
// text is listed in order under the "Notes" heading.
func (r *docxRenderer) renderEndnotes(container blockContainer) error {
	if len(r.footnotes) == 0 {
		return nil
	}

	heading, err := r.addParagraph(container, blockContext{}, domain.StyleIDHeading1)
	if err != nil {
		return err
	}
	if err := r.writePlain(heading, docxEndnotesHeading, runFormat{}); err != nil {
		return err
	}

	for index, text := range r.footnotes {
		paragraph, err := r.addParagraph(container, blockContext{}, "")
		if err != nil {
			return err
		}
		line := fmt.Sprintf("%d. %s", index+1, text)
		if err := r.writePlain(paragraph, line, runFormat{}); err != nil {
			return err
		}
	}

	return nil
}

func (r *docxRenderer) renderImage(container blockContainer, node Node, ctx blockContext) error {
	data, format, naturalWidth, naturalHeight, isWebP, err := decodeDocxImage(node)
	if err != nil {
		return err
	}
	size := r.imageSize(node, naturalWidth, naturalHeight, isWebP)

	paragraph, err := r.addParagraph(container, ctx, "")
	if err != nil {
		return err
	}
	if err := paragraph.SetAlignment(domain.AlignmentCenter); err != nil {
		return fmt.Errorf("document: docx export: image alignment: %w", err)
	}

	image, err := paragraph.AddImageFromBytesWithSize(data, format, size)
	if err != nil {
		return fmt.Errorf("document: docx export: add image: %w", err)
	}
	if alt, _, _ := stringAttr(node.Attrs, "alt"); alt != "" {
		if err := image.SetDescription(alt); err != nil {
			return fmt.Errorf("document: docx export: image description: %w", err)
		}
	}
	return nil
}

// decodeDocxImage decodes an image data URL into bytes docxgo accepts and
// reports its intrinsic pixel size. docxgo only embeds PNG, JPEG and GIF in
// memory, so webp is re-encoded as PNG; isWebP lets the caller apply the webp
// sizing rule.
func decodeDocxImage(node Node) ([]byte, domain.ImageFormat, int, int, bool, error) {
	src, _, _ := stringAttr(node.Attrs, "src")
	mime, payload, err := splitDataURL(src)
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: image src %v", err)
	}
	data, err := decodeBase64(payload)
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: image src is not valid base64: %w", err)
	}

	format := domain.ImageFormatPNG
	switch mime {
	case "image/png":
		format = domain.ImageFormatPNG
	case "image/jpeg", "image/jpg":
		format = domain.ImageFormatJPEG
	case "image/gif":
		format = domain.ImageFormatGIF
	case "image/webp":
		decoded, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", 0, 0, false, fmt.Errorf("document: docx export: decode webp image: %w", err)
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, decoded); err != nil {
			return nil, "", 0, 0, false, fmt.Errorf("document: docx export: encode webp image: %w", err)
		}
		bounds := decoded.Bounds()
		return encoded.Bytes(), domain.ImageFormatPNG, bounds.Dx(), bounds.Dy(), true, nil
	default:
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: unsupported image type %q", mime)
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: decode image: %w", err)
	}
	return data, format, config.Width, config.Height, false, nil
}

// imageSize fits the image to the text column without upscaling it. The
// node's width attribute, when present, selects the display width in pixels
// at 96 DPI. A webp image is a format docxgo cannot embed, so its display
// width falls back to 6 inches when the node carries no width.
func (r *docxRenderer) imageSize(node Node, naturalWidth, naturalHeight int, isWebP bool) domain.ImageSize {
	maxInches := float64(r.contentWidthTwips) / twipsPerInch

	var widthInches float64
	var heightInches float64
	switch {
	case naturalWidth > 0 && naturalHeight > 0:
		widthInches = float64(naturalWidth) / 96.0
		heightInches = float64(naturalHeight) / 96.0
	default:
		widthInches = 6.0
		heightInches = 4.5
	}

	if isWebP {
		widthInches = 6.0
		if naturalWidth > 0 && naturalHeight > 0 {
			heightInches = widthInches * float64(naturalHeight) / float64(naturalWidth)
		}
	}

	if width, present, err := intAttr(node.Attrs, "width"); err == nil && present && width > 0 {
		widthInches = float64(width) / 96.0
		if naturalWidth > 0 && naturalHeight > 0 {
			heightInches = widthInches * float64(naturalHeight) / float64(naturalWidth)
		}
	}

	if widthInches > maxInches && widthInches > 0 {
		heightInches *= maxInches / widthInches
		widthInches = maxInches
	}
	if widthInches <= 0 {
		widthInches = maxInches
	}
	if heightInches <= 0 {
		heightInches = widthInches * 0.75
	}

	return domain.NewImageSizeInches(widthInches, heightInches)
}

func (r *docxRenderer) renderTable(container blockContainer, node Node, ctx blockContext) error {
	placements, width, err := planTable(node)
	if err != nil {
		return err
	}

	table, err := container.AddTable(len(placements), width)
	if err != nil {
		return fmt.Errorf("document: docx export: add table: %w", err)
	}
	if err := table.SetStyle(domain.TableStyleGrid); err != nil {
		return fmt.Errorf("document: docx export: table style: %w", err)
	}
	if err := table.SetWidth(domain.TableWidth{Type: domain.WidthDXA, Value: r.contentWidthTwips}); err != nil {
		return fmt.Errorf("document: docx export: table width: %w", err)
	}

	for rowIndex, row := range placements {
		tableRow, err := table.Row(rowIndex)
		if err != nil {
			return fmt.Errorf("document: docx export: table row: %w", err)
		}
		if rowIndex == 0 {
			// Word repeats a leading header row on every page.
			if err := tableRow.SetRepeatAsHeader(true); err != nil {
				return fmt.Errorf("document: docx export: table header: %w", err)
			}
		}

		header := rowIndex == 0
		for _, placement := range row {
			cell, err := tableRow.Cell(placement.column)
			if err != nil {
				return fmt.Errorf("document: docx export: table cell: %w", err)
			}

			if span := colspan(placement.node); span > 1 || rowspan(placement.node) > 1 {
				if err := cell.Merge(colspan(placement.node), rowspan(placement.node)); err != nil {
					return fmt.Errorf("document: docx export: merge table cell: %w", err)
				}
			}

			cellCtx := blockContext{bold: header}
			if align, ok := cellAlignment(placement.node.Attrs); ok {
				cellCtx.defaultAlign = align
			}
			if header {
				if err := cell.SetShading(docxHeaderFill); err != nil {
					return fmt.Errorf("document: docx export: header cell shading: %w", err)
				}
			}

			if err := r.renderBlocks(cell, placement.node.Content, cellCtx); err != nil {
				return err
			}
		}
	}

	return nil
}

type cellPlacement struct {
	node   Node
	column int
}

// planTable computes which grid column every model cell starts at, applying
// colspan and rowspan exactly like the Markdown exporter's carry grid. A row
// whose cells do not fit the grid is rejected instead of losing content.
func planTable(node Node) ([][]cellPlacement, int, error) {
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
		return nil, 0, errors.New("document: docx export: table has no columns")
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
					"document: docx export: table cell %d in row %d does not fit the table grid",
					cellIndex+1, rowIndex+1)
			}

			rowspanValue := rowspan(cell)
			if rowspanValue > len(rows)-rowIndex {
				return nil, 0, fmt.Errorf(
					"document: docx export: table cell %d in row %d spans past the last row",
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

func (r *docxRenderer) renderInline(paragraph domain.Paragraph, nodes []Node, ctx inlineContext) error {
	for _, node := range nodes {
		switch node.Type {
		case "text":
			if err := r.renderText(paragraph, node, ctx); err != nil {
				return err
			}
		case "hardBreak":
			if err := addBreak(paragraph, domain.BreakTypeLine); err != nil {
				return err
			}
		default:
			return fmt.Errorf("document: docx export: cannot export inline node type %q", node.Type)
		}
	}
	return nil
}

func (r *docxRenderer) renderText(paragraph domain.Paragraph, node Node, ctx inlineContext) error {
	if node.Text == "" {
		return nil
	}

	if link, ok := findMark(node.Marks, "link"); ok {
		href, _, _ := stringAttr(link.Attrs, "href")
		run, err := paragraph.AddHyperlink(href, node.Text)
		if err != nil {
			return fmt.Errorf("document: docx export: hyperlink: %w", err)
		}
		if err := applyRunFormat(run, r.runFormat(node.Marks, ctx)); err != nil {
			return err
		}
	} else {
		run, err := paragraph.AddRun()
		if err != nil {
			return fmt.Errorf("document: docx export: add run: %w", err)
		}
		if err := run.SetText(node.Text); err != nil {
			return fmt.Errorf("document: docx export: set run text: %w", err)
		}
		if err := applyRunFormat(run, r.runFormat(node.Marks, ctx)); err != nil {
			return err
		}
	}

	// A footnote mark cannot become a Word footnote: docxgo exposes no
	// footnote API and no superscript run formatting. The reference is a
	// literal "[n]" run and the note is collected for the endnotes block.
	if note, ok := findMark(node.Marks, "footnote"); ok {
		if err := r.writePlain(paragraph, r.footnoteRef(note), r.runFormat(node.Marks, ctx)); err != nil {
			return err
		}
	}

	return nil
}

// footnoteRef records a footnote in first-appearance order and returns its
// "[n]" reference. Identical note texts share one number, exactly like the
// Markdown exporter's [^n] references.
func (r *docxRenderer) footnoteRef(mark Mark) string {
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

	return "[" + fmt.Sprint(number) + "]"
}

func (r *docxRenderer) writePlain(paragraph domain.Paragraph, text string, format runFormat) error {
	if text == "" {
		return nil
	}
	run, err := paragraph.AddRun()
	if err != nil {
		return fmt.Errorf("document: docx export: add run: %w", err)
	}
	if err := run.SetText(text); err != nil {
		return fmt.Errorf("document: docx export: set run text: %w", err)
	}
	return applyRunFormat(run, format)
}

// runFormat resolves every mark on a text node, on top of the inherited
// block formatting.
func (r *docxRenderer) runFormat(marks []Mark, ctx inlineContext) runFormat {
	format := runFormat{bold: ctx.bold, italic: ctx.italic, color: ctx.color}

	for _, mark := range marks {
		switch mark.Type {
		case "bold":
			format.bold = true
		case "italic":
			format.italic = true
		case "underline":
			format.underline = true
		case "strike":
			format.strike = true
		case "code":
			// A run cannot carry arbitrary shading through docxgo, so the
			// light grey background becomes Word's lightGray highlight.
			format.font = r.monoFont
			format.highlight = domain.HighlightLightGray
		case "highlight":
			color, _, _ := stringAttr(mark.Attrs, "color")
			format.highlight = nearestHighlight(color)
		case "textStyle":
			color, _, _ := stringAttr(mark.Attrs, "color")
			if parsed, ok := parseHexColor(color); ok {
				format.color = &parsed
			}
		}
	}

	// A link stays blue and underlined, whatever other marks say.
	if containsMark(marks, "link") {
		color := docxLinkColor
		format.color = &color
		format.underline = true
	}

	return format
}

func applyRunFormat(run domain.Run, format runFormat) error {
	if format.bold {
		if err := run.SetBold(true); err != nil {
			return fmt.Errorf("document: docx export: bold run: %w", err)
		}
	}
	if format.italic {
		if err := run.SetItalic(true); err != nil {
			return fmt.Errorf("document: docx export: italic run: %w", err)
		}
	}
	if format.underline {
		if err := run.SetUnderline(domain.UnderlineSingle); err != nil {
			return fmt.Errorf("document: docx export: underline run: %w", err)
		}
	}
	if format.strike {
		if err := run.SetStrike(true); err != nil {
			return fmt.Errorf("document: docx export: strike run: %w", err)
		}
	}
	if format.font != "" {
		if err := run.SetFont(domain.Font{Name: format.font}); err != nil {
			return fmt.Errorf("document: docx export: run font: %w", err)
		}
	}
	if format.color != nil {
		if err := run.SetColor(*format.color); err != nil {
			return fmt.Errorf("document: docx export: run color: %w", err)
		}
	}
	if format.highlight != domain.HighlightNone {
		if err := run.SetHighlight(format.highlight); err != nil {
			return fmt.Errorf("document: docx export: run highlight: %w", err)
		}
	}
	return nil
}

func addBreak(paragraph domain.Paragraph, breakType domain.BreakType) error {
	run, err := paragraph.AddRun()
	if err != nil {
		return fmt.Errorf("document: docx export: add break run: %w", err)
	}
	if err := run.AddBreak(breakType); err != nil {
		return fmt.Errorf("document: docx export: add break: %w", err)
	}
	return nil
}

func baseFormat(ctx blockContext) runFormat {
	format := runFormat{bold: ctx.bold, italic: ctx.quoteDepth > 0}
	if ctx.quoteDepth > 0 {
		color := docxMutedColor
		format.color = &color
	}
	return format
}

func baseInline(ctx blockContext) inlineContext {
	inline := inlineContext{bold: ctx.bold, italic: ctx.quoteDepth > 0}
	if ctx.quoteDepth > 0 {
		color := docxMutedColor
		inline.color = &color
	}
	return inline
}

// renderSectionParts builds the header and footer from the settings text.
// {page} and {pages} become real Word fields so they update when printed.
func (r *docxRenderer) renderSectionParts(section domain.Section) error {
	if r.settings.HeaderText != "" {
		header, err := section.Header(domain.HeaderDefault)
		if err != nil {
			return fmt.Errorf("document: docx export: header: %w", err)
		}
		paragraph, err := header.AddParagraph()
		if err != nil {
			return fmt.Errorf("document: docx export: header paragraph: %w", err)
		}
		if err := paragraph.SetStyle(docxHeaderStyle); err != nil {
			return fmt.Errorf("document: docx export: header style: %w", err)
		}
		if err := r.writeTemplate(paragraph, r.settings.HeaderText); err != nil {
			return err
		}
	}

	if r.settings.FooterText != "" {
		footer, err := section.Footer(domain.FooterDefault)
		if err != nil {
			return fmt.Errorf("document: docx export: footer: %w", err)
		}
		paragraph, err := footer.AddParagraph()
		if err != nil {
			return fmt.Errorf("document: docx export: footer paragraph: %w", err)
		}
		if err := paragraph.SetStyle(docxFooterStyle); err != nil {
			return fmt.Errorf("document: docx export: footer style: %w", err)
		}
		if err := r.writeTemplate(paragraph, r.settings.FooterText); err != nil {
			return err
		}
	}

	return nil
}

func (r *docxRenderer) writeTemplate(paragraph domain.Paragraph, template string) error {
	remaining := template
	for {
		start := strings.IndexByte(remaining, '{')
		if start < 0 {
			return r.writePlain(paragraph, remaining, runFormat{})
		}
		end := strings.IndexByte(remaining[start:], '}')
		if end < 0 {
			return r.writePlain(paragraph, remaining, runFormat{})
		}
		end += start

		if err := r.writePlain(paragraph, remaining[:start], runFormat{}); err != nil {
			return err
		}

		name := remaining[start+1 : end]
		switch name {
		case "page":
			if err := addField(paragraph, docx.NewPageNumberField()); err != nil {
				return err
			}
		case "pages":
			if err := addField(paragraph, docx.NewPageCountField()); err != nil {
				return err
			}
		case "title":
			if err := r.writePlain(paragraph, r.settings.Title, runFormat{}); err != nil {
				return err
			}
		case "date":
			if err := r.writePlain(paragraph, time.Now().Format("2006-01-02"), runFormat{}); err != nil {
				return err
			}
		default:
			// Validation rejects unknown placeholders; keep the text rather
			// than dropping it if the model is ever relaxed.
			if err := r.writePlain(paragraph, remaining[start:end+1], runFormat{}); err != nil {
				return err
			}
		}

		remaining = remaining[end+1:]
	}
}

func addField(paragraph domain.Paragraph, field domain.Field) error {
	run, err := paragraph.AddRun()
	if err != nil {
		return fmt.Errorf("document: docx export: add field run: %w", err)
	}
	if err := run.AddField(field); err != nil {
		return fmt.Errorf("document: docx export: add field: %w", err)
	}
	return nil
}

// textAlign reads a paragraph or heading's alignment. TipTap stores it as
// textAlign in the node attributes.
func textAlign(attrs map[string]any) (domain.Alignment, bool) {
	value, present, err := stringAttr(attrs, "textAlign")
	if err != nil || !present {
		return domain.AlignmentLeft, false
	}
	return parseAlignment(value)
}

// cellAlignment reads a table cell's alignment attribute.
func cellAlignment(attrs map[string]any) (domain.Alignment, bool) {
	value, present, err := stringAttr(attrs, "alignment")
	if err != nil || !present {
		return domain.AlignmentLeft, false
	}
	return parseAlignment(value)
}

func parseAlignment(value string) (domain.Alignment, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "left", "start":
		return domain.AlignmentLeft, true
	case "center":
		return domain.AlignmentCenter, true
	case "right", "end":
		return domain.AlignmentRight, true
	case "justify":
		return domain.AlignmentJustify, true
	default:
		return domain.AlignmentLeft, false
	}
}

func findMark(marks []Mark, markType string) (Mark, bool) {
	for _, mark := range marks {
		if mark.Type == markType {
			return mark, true
		}
	}
	return Mark{}, false
}

// parseHexColor accepts #RGB and #RRGGBB, the forms TipTap writes.
func parseHexColor(value string) (domain.Color, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "#") {
		return domain.Color{}, false
	}
	digits := value[1:]

	switch len(digits) {
	case 3:
		var expanded [6]byte
		for index := 0; index < 3; index++ {
			expanded[index*2] = digits[index]
			expanded[index*2+1] = digits[index]
		}
		digits = string(expanded[:])
	case 6:
	default:
		return domain.Color{}, false
	}

	var color domain.Color
	channels := []*uint8{&color.R, &color.G, &color.B}
	for index := 0; index < 3; index++ {
		high, ok := hexNibble(digits[index*2])
		if !ok {
			return domain.Color{}, false
		}
		low, ok := hexNibble(digits[index*2+1])
		if !ok {
			return domain.Color{}, false
		}
		*channels[index] = high<<4 | low
	}
	return color, true
}

func hexNibble(value byte) (uint8, bool) {
	switch {
	case value >= '0' && value <= '9':
		return value - '0', true
	case value >= 'a' && value <= 'f':
		return value - 'a' + 10, true
	case value >= 'A' && value <= 'F':
		return value - 'A' + 10, true
	default:
		return 0, false
	}
}

type highlightEntry struct {
	color domain.HighlightColor
	red   uint8
	green uint8
	blue  uint8
}

// Word's fixed highlight palette. docxgo exposes only the enum, never
// arbitrary run shading, so a hex colour picks the closest entry.
var highlightPalette = []highlightEntry{
	{domain.HighlightYellow, 0xFF, 0xFF, 0x00},
	{domain.HighlightGreen, 0x00, 0xFF, 0x00},
	{domain.HighlightCyan, 0x00, 0xFF, 0xFF},
	{domain.HighlightMagenta, 0xFF, 0x00, 0xFF},
	{domain.HighlightBlue, 0x00, 0x00, 0xFF},
	{domain.HighlightRed, 0xFF, 0x00, 0x00},
	{domain.HighlightDarkBlue, 0x00, 0x00, 0x80},
	{domain.HighlightDarkCyan, 0x00, 0x80, 0x80},
	{domain.HighlightDarkGreen, 0x00, 0x80, 0x00},
	{domain.HighlightDarkMagenta, 0x80, 0x00, 0x80},
	{domain.HighlightDarkRed, 0x80, 0x00, 0x00},
	{domain.HighlightDarkYellow, 0x80, 0x80, 0x00},
	{domain.HighlightDarkGray, 0x80, 0x80, 0x80},
	{domain.HighlightLightGray, 0xC0, 0xC0, 0xC0},
}

func nearestHighlight(value string) domain.HighlightColor {
	color, ok := parseHexColor(value)
	if !ok {
		// TipTap writes no colour when the user accepts the default.
		return domain.HighlightYellow
	}

	best := domain.HighlightYellow
	bestDistance := math.MaxFloat64
	for _, entry := range highlightPalette {
		dr := float64(int(color.R) - int(entry.red))
		dg := float64(int(color.G) - int(entry.green))
		db := float64(int(color.B) - int(entry.blue))
		distance := dr*dr + dg*dg + db*db
		if distance < bestDistance {
			bestDistance = distance
			best = entry.color
		}
	}
	return best
}
