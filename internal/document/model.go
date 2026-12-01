// Package document defines FileForge's canonical document model: a faithful
// subset of ProseMirror JSON, the shape the TipTap editor produces, plus the
// document settings every exporter shares.
//
// Parse unmarshals strictly. Unknown JSON fields, node types and mark types are
// rejected instead of being dropped, so an exporter can never silently lose
// user content. The supported subset is documented on the package's node and
// mark tables below; anything else must be added here first.
//
// Version 1 documents are accepted, upgraded to version 2 with the new settings
// defaulted, and validated. A document from a newer version is rejected.
package document

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CurrentVersion is the document format version this build writes and reads.
// Version 1 documents are accepted and upgraded to version 2 on load.
const CurrentVersion = 2

// Model limits. They bound the work an export can do for a single document and
// are enforced by Validate.
const (
	// MaxTextRunes caps the total text the document holds.
	MaxTextRunes = 2_000_000
	// MaxDepth caps node nesting, counting the root doc node as depth 0.
	MaxDepth = 50
	// MaxImageBytes caps the decoded size of a single embedded image.
	MaxImageBytes = 10 << 20
	// MaxHeadingLevel caps the supported heading levels.
	MaxHeadingLevel = 3
	// MinSpan and MaxSpan bound table cell colspan and rowspan.
	MinSpan = 1
	MaxSpan = 20

	// MinFontSizePT and MaxFontSizePT bound Settings.FontSizePT.
	MinFontSizePT = 6.0
	MaxFontSizePT = 72.0
	// MinLineHeight and MaxLineHeight bound Settings.LineHeight.
	MinLineHeight = 0.8
	MaxLineHeight = 3.0
	// MaxMarginMM caps every page margin.
	MaxMarginMM = 100.0

	// MinTOCMaxLevel and MaxTOCMaxLevel bound Settings.TableOfContents.MaxLevel.
	MinTOCMaxLevel = 1
	MaxTOCMaxLevel = 3

	// Settings string caps, in runes.
	maxTOCTitleRunes      = 200
	maxCoverTitleRunes    = 200
	maxCoverSubtitleRunes = 300
	maxCoverAuthorRunes   = 120
	maxCoverDateRunes     = 60

	// maxFootnoteTextRunes caps the text of a single footnote mark.
	maxFootnoteTextRunes = 500
)

// Settings defaults. Parse applies them with Settings.Normalized so exporters
// never have to special-case empty values.
const (
	DefaultPageSize    = "a4"
	DefaultOrientation = "portrait"
	DefaultFontFamily  = "sans"
	DefaultFontSizePT  = 11.0
	DefaultLineHeight  = 1.5
	// DefaultTOCTitle and DefaultTOCMaxLevel are the table of contents
	// defaults. They apply even when the table of contents is disabled.
	DefaultTOCTitle    = "Contents"
	DefaultTOCMaxLevel = MaxTOCMaxLevel
)

// DefaultMargins are the page margins used when every margin is zero. They match
// the Markdown to PDF engine defaults.
var DefaultMargins = Margins{Top: 20, Right: 15, Bottom: 18, Left: 15}

// Node is a ProseMirror node. Attrs is preserved verbatim so attributes this
// build does not interpret survive a save/load round trip.
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []Node         `json:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
}

// Mark is a ProseMirror mark attached to a text node.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Margins are page margins in millimetres.
type Margins struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// TOCSettings configure the generated table of contents. Only the DOCX and PDF
// exporters render it; Markdown ignores it because it has no page numbers.
type TOCSettings struct {
	Enabled  bool   `json:"enabled,omitempty"`
	Title    string `json:"title,omitempty"`    // default "Contents"
	MaxLevel int    `json:"maxLevel,omitempty"` // 1..3, default 3
}

// CoverSettings configure the generated cover page. A cover with Enabled true
// requires a title. Only the DOCX and PDF exporters render it; Markdown ignores
// it because a cover is a page layout concept.
type CoverSettings struct {
	Enabled  bool   `json:"enabled,omitempty"`
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Author   string `json:"author,omitempty"`
	Date     string `json:"date,omitempty"`
}

// Settings are the document-wide page and typography settings. Empty values
// select the documented defaults; Settings.Normalized materialises them.
type Settings struct {
	Title       string  `json:"title,omitempty"`
	PageSize    string  `json:"pageSize,omitempty"`    // a4 | letter | legal
	Orientation string  `json:"orientation,omitempty"` // portrait | landscape
	MarginsMM   Margins `json:"margins,omitempty"`
	FontFamily  string  `json:"fontFamily,omitempty"` // sans | serif | mono
	FontSizePT  float64 `json:"fontSizePT,omitempty"`
	LineHeight  float64 `json:"lineHeight,omitempty"`
	HeaderText  string  `json:"headerText,omitempty"`
	// FooterText supports the placeholders {page}, {pages}, {title} and {date}.
	FooterText string `json:"footerText,omitempty"`
	// SectionNumbering prefixes headings with their computed section number.
	SectionNumbering bool          `json:"sectionNumbering,omitempty"`
	TableOfContents  TOCSettings   `json:"tableOfContents,omitempty"`
	Cover            CoverSettings `json:"cover,omitempty"`
	// Template names the document template: "" | "minimal" | "report" |
	// "academic" | "letter".
	Template string `json:"template,omitempty"`
}

// Document is the canonical project document. Content is always a doc node.
type Document struct {
	Version  int      `json:"version"`
	Settings Settings `json:"settings"`
	Content  Node     `json:"content"`
}

// Parse decodes a .ffdoc document, applies settings defaults and validates the
// result. Unknown JSON fields, node types and mark types are rejected.
func Parse(data []byte) (*Document, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()

	var doc Document
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("document: parse json: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("document: parse json: unexpected data after the document object")
	}

	doc.normalize()
	if err := doc.Validate(); err != nil {
		return nil, err
	}

	return &doc, nil
}

// Validate checks every node, mark and setting against the supported subset.
// Errors name the offending block and its JSON path so the editor can point at
// the content that must be fixed.
func (d *Document) Validate() error {
	if d == nil {
		return errors.New("document: nil document")
	}
	if err := validateVersion(d.Version); err != nil {
		return fmt.Errorf("document: %w", err)
	}
	if err := d.Settings.validate(); err != nil {
		return fmt.Errorf("document: settings: %w", err)
	}

	root := d.Content
	if root.Type != "doc" {
		return fmt.Errorf("document: root node must have type %q, got %q", "doc", root.Type)
	}
	if root.Text != "" {
		return errors.New("document: root doc node cannot carry text")
	}
	if len(root.Marks) > 0 {
		return errors.New("document: root doc node cannot carry marks")
	}

	state := &validateState{}
	for index, child := range root.Content {
		ctx := validateContext{
			block:      index + 1,
			path:       fmt.Sprintf("content[%d]", index),
			depth:      1,
			parentType: "doc",
			parent:     childrenBlocks,
		}
		if err := validateNode(child, ctx, state); err != nil {
			return fmt.Errorf("document: %w", err)
		}
	}

	return nil
}

// Normalized returns the settings with every empty field replaced by its
// documented default. Parse applies it automatically.
func (s Settings) Normalized() Settings {
	normalized := s

	if normalized.PageSize = strings.ToLower(strings.TrimSpace(normalized.PageSize)); normalized.PageSize == "" {
		normalized.PageSize = DefaultPageSize
	}
	if normalized.Orientation = strings.ToLower(strings.TrimSpace(normalized.Orientation)); normalized.Orientation == "" {
		normalized.Orientation = DefaultOrientation
	}
	if normalized.MarginsMM == (Margins{}) {
		normalized.MarginsMM = DefaultMargins
	}
	if normalized.FontFamily = strings.ToLower(strings.TrimSpace(normalized.FontFamily)); normalized.FontFamily == "" {
		normalized.FontFamily = DefaultFontFamily
	}
	if normalized.FontSizePT == 0 {
		normalized.FontSizePT = DefaultFontSizePT
	}
	if normalized.LineHeight == 0 {
		normalized.LineHeight = DefaultLineHeight
	}
	if normalized.TableOfContents.Title = strings.TrimSpace(normalized.TableOfContents.Title); normalized.TableOfContents.Title == "" {
		normalized.TableOfContents.Title = DefaultTOCTitle
	}
	if normalized.TableOfContents.MaxLevel == 0 {
		normalized.TableOfContents.MaxLevel = DefaultTOCMaxLevel
	}
	// An empty template stays empty: it means "no template".
	normalized.Template = strings.ToLower(strings.TrimSpace(normalized.Template))
	// The cover is never invented: an empty cover title stays empty, so
	// validation can report a cover that is enabled without a title.
	return normalized
}

// normalize upgrades older documents to the current version. A document from a
// newer version keeps its number so validation rejects it.
func (d *Document) normalize() {
	if d.Version < CurrentVersion {
		d.Version = CurrentVersion
	}
	d.Settings = d.Settings.Normalized()
}

func validateVersion(version int) error {
	if version < 1 || version > CurrentVersion {
		return fmt.Errorf("unsupported document version %d (this build supports versions 1 to %d)", version, CurrentVersion)
	}
	return nil
}

func (s Settings) validate() error {
	switch strings.ToLower(strings.TrimSpace(s.PageSize)) {
	case "", "a4", "letter", "legal":
	default:
		return fmt.Errorf("pageSize must be a4, letter or legal, got %q", s.PageSize)
	}

	switch strings.ToLower(strings.TrimSpace(s.Orientation)) {
	case "", "portrait", "landscape":
	default:
		return fmt.Errorf("orientation must be portrait or landscape, got %q", s.Orientation)
	}

	margins := []struct {
		name  string
		value float64
	}{
		{name: "top", value: s.MarginsMM.Top},
		{name: "right", value: s.MarginsMM.Right},
		{name: "bottom", value: s.MarginsMM.Bottom},
		{name: "left", value: s.MarginsMM.Left},
	}
	for _, margin := range margins {
		if math.IsNaN(margin.value) || math.IsInf(margin.value, 0) || margin.value < 0 || margin.value > MaxMarginMM {
			return fmt.Errorf("margins.%s must be between 0 and %.0f mm, got %v", margin.name, MaxMarginMM, margin.value)
		}
	}

	switch strings.ToLower(strings.TrimSpace(s.FontFamily)) {
	case "", "sans", "serif", "mono":
	default:
		return fmt.Errorf("fontFamily must be sans, serif or mono, got %q", s.FontFamily)
	}

	if s.FontSizePT != 0 && (math.IsNaN(s.FontSizePT) || s.FontSizePT < MinFontSizePT || s.FontSizePT > MaxFontSizePT) {
		return fmt.Errorf("fontSizePT must be between %.0f and %.0f, got %v", MinFontSizePT, MaxFontSizePT, s.FontSizePT)
	}
	if s.LineHeight != 0 && (math.IsNaN(s.LineHeight) || s.LineHeight < MinLineHeight || s.LineHeight > MaxLineHeight) {
		return fmt.Errorf("lineHeight must be between %.1f and %.1f, got %v", MinLineHeight, MaxLineHeight, s.LineHeight)
	}

	if err := validateSettingText("title", s.Title, 500); err != nil {
		return err
	}
	if err := validateSettingText("headerText", s.HeaderText, 2000); err != nil {
		return err
	}
	if err := validateSettingText("footerText", s.FooterText, 2000); err != nil {
		return err
	}
	if err := validatePlaceholders(s.FooterText); err != nil {
		return fmt.Errorf("footerText %w", err)
	}

	if s.TableOfContents.MaxLevel != 0 &&
		(s.TableOfContents.MaxLevel < MinTOCMaxLevel || s.TableOfContents.MaxLevel > MaxTOCMaxLevel) {
		return fmt.Errorf("tableOfContents.maxLevel must be between %d and %d, got %d", MinTOCMaxLevel, MaxTOCMaxLevel, s.TableOfContents.MaxLevel)
	}
	if err := validateSettingText("tableOfContents.title", s.TableOfContents.Title, maxTOCTitleRunes); err != nil {
		return err
	}

	if s.Cover.Enabled && strings.TrimSpace(s.Cover.Title) == "" {
		return errors.New("cover title is required when the cover page is enabled")
	}
	if err := validateSettingText("cover.title", s.Cover.Title, maxCoverTitleRunes); err != nil {
		return err
	}
	if err := validateSettingText("cover.subtitle", s.Cover.Subtitle, maxCoverSubtitleRunes); err != nil {
		return err
	}
	if err := validateSettingText("cover.author", s.Cover.Author, maxCoverAuthorRunes); err != nil {
		return err
	}
	if err := validateSettingText("cover.date", s.Cover.Date, maxCoverDateRunes); err != nil {
		return err
	}

	if !allowedTemplates[strings.ToLower(strings.TrimSpace(s.Template))] {
		return fmt.Errorf("template %q is not supported (use minimal, report, academic, letter or an empty value)", s.Template)
	}

	return nil
}

var allowedTemplates = map[string]bool{
	"":         true,
	"minimal":  true,
	"report":   true,
	"academic": true,
	"letter":   true,
}

func validateSettingText(field, value string, maxRunes int) error {
	if utf8.RuneCountInString(value) > maxRunes {
		return fmt.Errorf("%s exceeds the limit of %d characters", field, maxRunes)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%s must not contain control characters", field)
		}
	}
	return nil
}

var allowedPlaceholders = map[string]bool{
	"page":  true,
	"pages": true,
	"title": true,
	"date":  true,
}

func validatePlaceholders(text string) error {
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		end := strings.IndexByte(text[i:], '}')
		if end < 0 {
			return errors.New(`contains an unclosed placeholder (expected "{name}")`)
		}
		name := text[i+1 : i+end]
		if !allowedPlaceholders[name] {
			return fmt.Errorf("contains the unsupported placeholder {%s} (use {page}, {pages}, {title} or {date})", name)
		}
		i += end
	}
	return nil
}

type childKind int

const (
	childrenNone childKind = iota
	childrenBlocks
	childrenInline
	childrenListItems
	childrenTaskItems
	childrenRows
	childrenCells
	childrenCodeText
)

// supportedNodes is the complete node subset. Every type reachable from a doc
// node must be listed here; anything else is rejected by Validate.
var supportedNodes = map[string]nodeInfo{
	"doc":            {child: childrenBlocks},
	"paragraph":      {child: childrenInline},
	"heading":        {child: childrenInline},
	"bulletList":     {child: childrenListItems},
	"orderedList":    {child: childrenListItems},
	"taskList":       {child: childrenTaskItems},
	"listItem":       {child: childrenBlocks},
	"taskItem":       {child: childrenBlocks},
	"blockquote":     {child: childrenBlocks},
	"codeBlock":      {child: childrenCodeText},
	"horizontalRule": {child: childrenNone},
	"hardBreak":      {child: childrenNone},
	"pageBreak":      {child: childrenNone},
	"image":          {child: childrenNone},
	"table":          {child: childrenRows},
	"tableRow":       {child: childrenCells},
	"tableCell":      {child: childrenBlocks},
	"tableHeader":    {child: childrenBlocks},
	"text":           {child: childrenNone},
}

type nodeInfo struct {
	child childKind
}

// supportedMarks is the complete mark subset. The Markdown exporter renders all
// of them except highlight and textStyle, which only carry a colour.
var supportedMarks = map[string]bool{
	"bold":      true,
	"italic":    true,
	"underline": true,
	"strike":    true,
	"code":      true,
	"highlight": true,
	"textStyle": true,
	"link":      true,
	"footnote":  true,
}

// allowedParagraphStyles are the named paragraph styles. An empty style is the
// unstyled body paragraph.
var allowedParagraphStyles = map[string]bool{
	"":        true,
	"normal":  true,
	"lead":    true,
	"caption": true,
}

// allowedChildren lists, per parent child kind, the node types that may appear
// as children. A doc node is only valid at the root, so it appears nowhere.
var allowedChildren = map[childKind]map[string]bool{
	childrenBlocks: {
		"paragraph":      true,
		"heading":        true,
		"bulletList":     true,
		"orderedList":    true,
		"taskList":       true,
		"blockquote":     true,
		"codeBlock":      true,
		"horizontalRule": true,
		"pageBreak":      true,
		"image":          true,
		"table":          true,
	},
	childrenInline:    {"text": true, "hardBreak": true},
	childrenListItems: {"listItem": true},
	childrenTaskItems: {"taskItem": true},
	childrenRows:      {"tableRow": true},
	childrenCells:     {"tableCell": true, "tableHeader": true},
	childrenCodeText:  {"text": true},
	childrenNone:      {},
}

type validateContext struct {
	block      int
	path       string
	depth      int
	parentType string
	parent     childKind
	inCell     bool
}

type validateState struct {
	runes int
}

func validateNode(node Node, ctx validateContext, state *validateState) error {
	where := fmt.Sprintf("block %d (%s)", ctx.block, ctx.path)

	if ctx.depth > MaxDepth {
		return fmt.Errorf("%s: nesting depth exceeds the limit of %d", where, MaxDepth)
	}

	info, ok := supportedNodes[node.Type]
	if !ok {
		return fmt.Errorf("%s: unsupported node type %q", where, node.Type)
	}
	if !allowedChildren[ctx.parent][node.Type] {
		return placementError(node.Type, where, ctx.parentType)
	}
	if info.child == childrenNone && len(node.Content) > 0 {
		return fmt.Errorf("%s: node type %q cannot have child nodes", where, node.Type)
	}

	if node.Type != "text" {
		if node.Text != "" {
			return fmt.Errorf("%s: node type %q cannot carry text", where, node.Type)
		}
		if len(node.Marks) > 0 {
			return fmt.Errorf("%s: node type %q cannot carry marks", where, node.Type)
		}
	} else {
		if ctx.parent == childrenCodeText && len(node.Marks) > 0 {
			return fmt.Errorf("%s: text inside a code block cannot carry marks", where)
		}
		state.runes += utf8.RuneCountInString(node.Text)
		if state.runes > MaxTextRunes {
			return fmt.Errorf("%s: total text exceeds the limit of %d runes", where, MaxTextRunes)
		}
		if err := validateMarks(node.Marks, where); err != nil {
			return err
		}
	}

	if err := validateNodeAttrs(node, where, ctx); err != nil {
		return err
	}

	nextInCell := ctx.inCell || node.Type == "tableCell" || node.Type == "tableHeader"
	for index, child := range node.Content {
		childCtx := validateContext{
			block:      ctx.block,
			path:       fmt.Sprintf("%s.content[%d]", ctx.path, index),
			depth:      ctx.depth + 1,
			parentType: node.Type,
			parent:     info.child,
			inCell:     nextInCell,
		}
		if err := validateNode(child, childCtx, state); err != nil {
			return err
		}
	}

	return nil
}

func placementError(nodeType, where, parentType string) error {
	switch nodeType {
	case "tableCell", "tableHeader":
		return fmt.Errorf("%s: a table cell must be inside a table row (table > tableRow > tableCell), found it inside %q", where, parentType)
	case "tableRow":
		return fmt.Errorf("%s: a table row must be inside a table (table > tableRow), found it inside %q", where, parentType)
	case "text":
		return fmt.Errorf("%s: text must be inside a paragraph, heading or table cell, found it inside %q", where, parentType)
	case "hardBreak":
		return fmt.Errorf("%s: a hard break must be inside a paragraph, heading or table cell, found it inside %q", where, parentType)
	default:
		return fmt.Errorf("%s: node type %q is not allowed inside %q", where, nodeType, parentType)
	}
}

func validateNodeAttrs(node Node, where string, ctx validateContext) error {
	switch node.Type {
	case "heading":
		level, present, err := intAttr(node.Attrs, "level")
		if err != nil {
			return fmt.Errorf("%s: heading attribute \"level\" must be an integer", where)
		}
		if !present {
			return fmt.Errorf("%s: heading requires a level between 1 and %d", where, MaxHeadingLevel)
		}
		if level < 1 || level > MaxHeadingLevel {
			return fmt.Errorf("%s: heading level %d is not supported (use 1-%d)", where, level, MaxHeadingLevel)
		}
		if style, present, err := stringAttr(node.Attrs, "style"); err != nil {
			return fmt.Errorf("%s: heading attribute \"style\" must be a string", where)
		} else if present && strings.TrimSpace(style) != "" {
			return fmt.Errorf("%s: heading does not take a style (it uses level %d), got %q", where, level, style)
		}

	case "paragraph":
		style, present, err := stringAttr(node.Attrs, "style")
		if err != nil {
			return fmt.Errorf("%s: paragraph attribute \"style\" must be a string", where)
		}
		if present && !allowedParagraphStyles[strings.ToLower(strings.TrimSpace(style))] {
			return fmt.Errorf("%s: paragraph style %q is not supported (use normal, lead or caption)", where, style)
		}

	case "orderedList":
		start, present, err := intAttr(node.Attrs, "start")
		if err != nil {
			return fmt.Errorf("%s: ordered list attribute \"start\" must be an integer", where)
		}
		if present && start < 1 {
			return fmt.Errorf("%s: ordered list start must be at least 1, got %d", where, start)
		}

	case "taskItem":
		if _, _, err := boolAttr(node.Attrs, "checked"); err != nil {
			return fmt.Errorf("%s: task item attribute \"checked\" must be a boolean", where)
		}

	case "codeBlock":
		language, present, err := stringAttr(node.Attrs, "language")
		if err != nil {
			return fmt.Errorf("%s: code block attribute \"language\" must be a string", where)
		}
		if present && !validCodeLanguage(language) {
			return fmt.Errorf("%s: code block language %q must not contain whitespace, backticks or control characters", where, language)
		}

	case "image":
		return validateImageAttrs(node.Attrs, where)

	case "tableCell", "tableHeader":
		return validateCellAttrs(node.Attrs, where)

	case "table":
		if len(node.Content) == 0 {
			return fmt.Errorf("%s: a table must have at least one row", where)
		}
		for index, row := range node.Content {
			if len(row.Content) == 0 {
				return fmt.Errorf("%s: table row %d must have at least one cell", where, index)
			}
		}
		if ctx.inCell {
			return fmt.Errorf("%s: tables cannot be nested inside a table cell", where)
		}
	}

	return nil
}

func validateImageAttrs(attrs map[string]any, where string) error {
	src, present, err := stringAttr(attrs, "src")
	if err != nil {
		return fmt.Errorf("%s: image attribute \"src\" must be a string", where)
	}
	if !present || strings.TrimSpace(src) == "" {
		return fmt.Errorf("%s: image requires a \"src\" data URL", where)
	}
	if strings.ContainsAny(src, " \t\r\n") {
		return fmt.Errorf("%s: image src must not contain whitespace", where)
	}

	mime, payload, err := splitDataURL(src)
	if err != nil {
		return fmt.Errorf("%s: image src %v (expected data:image/(png|jpeg|jpg|gif|webp);base64,...)", where, err)
	}

	data, err := decodeBase64(payload)
	if err != nil {
		return fmt.Errorf("%s: image src is not valid base64: %v", where, err)
	}
	if len(data) == 0 {
		return fmt.Errorf("%s: image data is empty", where)
	}
	if len(data) >= MaxImageBytes {
		return fmt.Errorf("%s: %s image decodes to %d bytes, above the %d byte limit", where, mime, len(data), MaxImageBytes)
	}

	if _, _, err := stringAttr(attrs, "alt"); err != nil {
		return fmt.Errorf("%s: image attribute \"alt\" must be a string", where)
	}
	if _, _, err := stringAttr(attrs, "title"); err != nil {
		return fmt.Errorf("%s: image attribute \"title\" must be a string", where)
	}
	if raw, exists := attrs["width"]; exists && raw != nil {
		width, ok := toFloat(raw)
		if !ok || math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return fmt.Errorf("%s: image attribute \"width\" must be a positive number", where)
		}
	}

	return nil
}

func validateCellAttrs(attrs map[string]any, where string) error {
	for _, span := range []string{"colspan", "rowspan"} {
		value, present, err := intAttr(attrs, span)
		if err != nil {
			return fmt.Errorf("%s: cell attribute %q must be an integer", where, span)
		}
		if present && (value < MinSpan || value > MaxSpan) {
			return fmt.Errorf("%s: cell %s must be between %d and %d, got %d", where, span, MinSpan, MaxSpan, value)
		}
	}

	alignment, present, err := stringAttr(attrs, "alignment")
	if err != nil {
		return fmt.Errorf("%s: cell attribute \"alignment\" must be a string", where)
	}
	if present {
		switch alignment {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("%s: cell alignment %q is not supported (use left, center or right)", where, alignment)
		}
	}

	return nil
}

func validateMarks(marks []Mark, where string) error {
	seen := make(map[string]bool, len(marks))
	for _, mark := range marks {
		if !supportedMarks[mark.Type] {
			return fmt.Errorf("%s: unsupported mark type %q", where, mark.Type)
		}
		if seen[mark.Type] {
			return fmt.Errorf("%s: duplicate mark type %q", where, mark.Type)
		}
		seen[mark.Type] = true

		switch mark.Type {
		case "link":
			href, present, err := stringAttr(mark.Attrs, "href")
			if err != nil {
				return fmt.Errorf("%s: link attribute \"href\" must be a string", where)
			}
			if !present || strings.TrimSpace(href) == "" {
				return fmt.Errorf("%s: link mark requires an \"href\"", where)
			}
			if err := validateHref(href); err != nil {
				return fmt.Errorf("%s: link href %q %v", where, href, err)
			}
		case "highlight", "textStyle":
			color, present, err := stringAttr(mark.Attrs, "color")
			if err != nil {
				return fmt.Errorf("%s: %s attribute \"color\" must be a string", where, mark.Type)
			}
			if present && strings.TrimSpace(color) == "" {
				return fmt.Errorf("%s: %s attribute \"color\" must not be empty", where, mark.Type)
			}
			if present && hasControlChars(color) {
				return fmt.Errorf("%s: %s attribute \"color\" must not contain control characters", where, mark.Type)
			}
		case "footnote":
			text, present, err := stringAttr(mark.Attrs, "text")
			if err != nil {
				return fmt.Errorf("%s: footnote attribute \"text\" must be a string", where)
			}
			if !present {
				return fmt.Errorf("%s: footnote mark requires a \"text\"", where)
			}
			trimmed := strings.TrimSpace(text)
			if trimmed == "" {
				return fmt.Errorf("%s: footnote text must not be empty", where)
			}
			if utf8.RuneCountInString(trimmed) > maxFootnoteTextRunes {
				return fmt.Errorf("%s: footnote text exceeds the limit of %d characters", where, maxFootnoteTextRunes)
			}
			if hasControlChars(trimmed) {
				return fmt.Errorf("%s: footnote text must not contain control characters", where)
			}
		}
	}

	return nil
}

func validateHref(href string) error {
	if strings.ContainsAny(href, " \t\r\n") {
		return errors.New("must not contain whitespace")
	}
	if hasControlChars(href) {
		return errors.New("must not contain control characters")
	}

	if colon := strings.IndexByte(href, ':'); colon > 0 && isScheme(href[:colon]) {
		switch strings.ToLower(href[:colon]) {
		case "javascript", "vbscript", "data":
			return fmt.Errorf("uses the unsupported scheme %q", strings.ToLower(href[:colon]))
		}
	}

	return nil
}

func isScheme(candidate string) bool {
	if candidate == "" {
		return false
	}
	for index, r := range candidate {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case index > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'):
		default:
			return false
		}
	}
	return true
}

func hasControlChars(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validCodeLanguage(language string) bool {
	if language == "" {
		return true
	}
	return !strings.ContainsAny(language, " \t\r\n`") && !hasControlChars(language)
}

// splitDataURL splits an image data URL into its media type and base64 payload.
// Only the supported image types are accepted.
func splitDataURL(src string) (string, string, error) {
	const prefix = "data:"
	if !strings.HasPrefix(src, prefix) {
		return "", "", errors.New("must start with data:")
	}

	rest := src[len(prefix):]
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return "", "", errors.New("is missing the comma before the payload")
	}

	meta := strings.ToLower(rest[:comma])
	const base64Suffix = ";base64"
	if !strings.HasSuffix(meta, base64Suffix) {
		return "", "", errors.New("must declare ;base64 encoding")
	}

	mime := meta[:len(meta)-len(base64Suffix)]
	switch mime {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp":
	default:
		return "", "", fmt.Errorf("uses the unsupported image type %q (use png, jpeg, gif or webp)", mime)
	}

	return mime, rest[comma+1:], nil
}

// decodeBase64 accepts both padded and unpadded standard base64, which are both
// seen in data URLs produced by browsers.
func decodeBase64(payload string) ([]byte, error) {
	if data, err := base64.StdEncoding.DecodeString(payload); err == nil {
		return data, nil
	}
	return base64.RawStdEncoding.DecodeString(payload)
}

func stringAttr(attrs map[string]any, key string) (string, bool, error) {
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

func boolAttr(attrs map[string]any, key string) (bool, bool, error) {
	raw, exists := attrs[key]
	if !exists || raw == nil {
		return false, false, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return false, false, errors.New("not a boolean")
	}
	return value, true, nil
}

func intAttr(attrs map[string]any, key string) (int, bool, error) {
	raw, exists := attrs[key]
	if !exists || raw == nil {
		return 0, false, nil
	}
	value, ok := toFloat(raw)
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) {
		return 0, false, errors.New("not an integer")
	}
	return int(value), true, nil
}

func toFloat(raw any) (float64, bool) {
	switch value := raw.(type) {
	case json.Number:
		parsed, err := value.Float64()
		return parsed, err == nil
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case int32:
		return float64(value), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
