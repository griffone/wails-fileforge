// Document to Markdown conversion engine.
//
// Four of the five supported formats are converted through the canonical
// document model, so DOCX, HTML and EPUB all share one Markdown exporter and
// one asset policy. PDF text and plain text have no block structure, so they are
// converted line by line and the result is parsed back with goldmark to build
// the fidelity report.
//
// The report is the product: it counts what the produced Markdown actually
// contains (headings, tables, images, links, lists, code blocks) and lists every
// loss the conversion had to accept. Nothing in this package claims a fidelity
// the generated file cannot prove.
package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"fileforge-desktop/internal/document"
	pdfengine "fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/platform/fsx"
)

// Stable detail codes. The tool maps them to canonical job errors.
const (
	MarkdownCodeInputRequired      = "DOC_TO_MARKDOWN_INPUT_REQUIRED"
	MarkdownCodeInputNotFound      = "DOC_TO_MARKDOWN_INPUT_NOT_FOUND"
	MarkdownCodeInputIsDir         = "DOC_TO_MARKDOWN_INPUT_IS_DIR"
	MarkdownCodeInputUnsupported   = "DOC_TO_MARKDOWN_INPUT_UNSUPPORTED"
	MarkdownCodeInputTooLarge      = "DOC_TO_MARKDOWN_INPUT_TOO_LARGE"
	MarkdownCodeInputInvalid       = "DOC_TO_MARKDOWN_INPUT_INVALID"
	MarkdownCodeOptionInvalid      = "DOC_TO_MARKDOWN_OPTION_INVALID"
	MarkdownCodeMaxPages           = "DOC_TO_MARKDOWN_MAX_PAGES"
	MarkdownCodeAssetLimit         = "DOC_TO_MARKDOWN_ASSET_LIMIT"
	MarkdownCodeOutputInvalid      = "DOC_TO_MARKDOWN_OUTPUT_INVALID"
	MarkdownCodeConvertFailed      = "DOC_TO_MARKDOWN_CONVERT_FAILED"
	MarkdownCodeWriteFailed        = "DOC_TO_MARKDOWN_WRITE_FAILED"
	MarkdownCodeReportWriteFailed  = "DOC_TO_MARKDOWN_REPORT_WRITE_FAILED"
	MarkdownCodeVerifyFailed       = "DOC_TO_MARKDOWN_VERIFY_FAILED"
	MarkdownCodePDFNoTextLayer     = "DOC_PDF_NO_TEXT_LAYER"
	MarkdownCodePDFToTextMissing   = "DOC_PDFTOTEXT_MISSING"
	MarkdownCodeOCRDependency      = "DOC_OCR_DEPENDENCY_MISSING"
	MarkdownCodeEPUBInvalid        = "DOC_EPUB_INVALID"
	MarkdownCodeEPUBNothingToRead  = "DOC_EPUB_SPINE_EMPTY"
	MarkdownCodeDestinationMissing = "DOC_TO_MARKDOWN_OUTPUT_DIR_INVALID"
)

// Format identifiers returned in the fidelity report.
const (
	MarkdownFormatDOCX = "docx"
	MarkdownFormatPDF  = "pdf"
	MarkdownFormatHTML = "html"
	MarkdownFormatEPUB = "epub"
	MarkdownFormatTXT  = "txt"
)

// Limits shared with the tool planner.
const (
	// MaxInputBytes is the largest accepted source file.
	MaxInputBytes = 200 << 20
	// MaxAssetBytes caps the total image data a single export may write.
	MaxAssetBytes = 1 << 30
	// DefaultMaxPages caps how many PDF pages one input may hold.
	DefaultMaxPages = 2000

	markdownDefaultHeadingStyle = "atx"
	markdownDefaultTableStyle   = "pipe"
	markdownHeadingSetext       = "setext"
)

// assetByteLimit is a variable so tests can lower the 1 GiB cap.
var assetByteLimit = int64(MaxAssetBytes)

// MarkdownOptions are the resolved conversion options.
type MarkdownOptions struct {
	ExtractImages bool
	HeadingStyle  string
	TableStyle    string
	FrontMatter   bool
	OCRScannedPDF bool
	MaxPages      int
}

// Normalized fills the documented defaults.
func (o MarkdownOptions) Normalized() MarkdownOptions {
	if o.HeadingStyle == "" {
		o.HeadingStyle = markdownDefaultHeadingStyle
	}
	if o.TableStyle == "" {
		o.TableStyle = markdownDefaultTableStyle
	}
	if o.MaxPages <= 0 {
		o.MaxPages = DefaultMaxPages
	}

	return o
}

// MarkdownRequest is one input to export.
type MarkdownRequest struct {
	InputPath  string
	OutputPath string
	// AssetsDir is empty when images stay as data URLs or the format has none.
	AssetsDir  string
	ReportPath string
	Options    MarkdownOptions
}

// MarkdownCounts is the per-feature count of the produced Markdown.
type MarkdownCounts struct {
	Headings   int `json:"headings"`
	Tables     int `json:"tables"`
	Images     int `json:"images"`
	Links      int `json:"links"`
	Lists      int `json:"lists"`
	CodeBlocks int `json:"codeBlocks"`
}

// MarkdownReport is the fidelity report stored in JobResultItem.Details.
type MarkdownReport struct {
	SourceFormat  string         `json:"sourceFormat"`
	Title         string         `json:"title,omitempty"`
	Pages         int            `json:"pages,omitempty"`
	Counts        MarkdownCounts `json:"counts"`
	ImagesWritten int            `json:"imagesWritten"`
	AssetsDir     string         `json:"assetsDir,omitempty"`
	OCRPages      int            `json:"ocrPages,omitempty"`
	Warnings      []string       `json:"warnings"`
}

// MarkdownResult is the produced Markdown plus its report.
type MarkdownResult struct {
	Markdown []byte
	Report   MarkdownReport
}

// MarkdownError is a typed conversion failure with a stable code.
type MarkdownError struct {
	Code    string
	Message string
	Cause   error
}

func (e *MarkdownError) Error() string {
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *MarkdownError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func markdownError(code, message string, cause error) *MarkdownError {
	return &MarkdownError{Code: code, Message: message, Cause: cause}
}

// MarkdownCommandRunner runs an external binary. Its method set matches
// pdfengine.CommandRunner, so the same runner feeds the OCR capability detector.
type MarkdownCommandRunner interface {
	Output(ctx context.Context, name string, args []string) ([]byte, error)
}

// MarkdownConverter converts one input at a time. Its dependencies are
// injectable so tests can simulate a machine without poppler or tesseract.
type MarkdownConverter struct {
	Runner          MarkdownCommandRunner
	LookPath        func(string) (string, error)
	OCRCapabilities func(context.Context) pdfengine.OCRCapabilities
}

// NewMarkdownConverter returns a converter that runs real binaries.
func NewMarkdownConverter() *MarkdownConverter {
	return &MarkdownConverter{}
}

func (c *MarkdownConverter) runner() MarkdownCommandRunner {
	if c.Runner == nil {
		return &pdfengine.ExecCommandRunner{}
	}

	return c.Runner
}

func (c *MarkdownConverter) lookPath(name string) bool {
	lookPath := c.LookPath
	if lookPath == nil {
		lookPath = execLookPath
	}
	_, err := lookPath(name)

	return err == nil
}

func (c *MarkdownConverter) ocrCapabilities(ctx context.Context) pdfengine.OCRCapabilities {
	if c.OCRCapabilities != nil {
		return c.OCRCapabilities(ctx)
	}

	return pdfengine.DetectCapabilities(ctx, c.runner())
}

// Convert reads one input and writes its Markdown, assets and optional report.
func (c *MarkdownConverter) Convert(ctx context.Context, req MarkdownRequest) (MarkdownResult, *MarkdownError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return MarkdownResult{}, markdownError("DOC_TO_MARKDOWN_CANCELLED", "conversion cancelled", err)
	}

	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return MarkdownResult{}, markdownError(MarkdownCodeInputRequired, "inputPath is required", nil)
	}
	info, err := os.Stat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return MarkdownResult{}, markdownError(MarkdownCodeInputNotFound, fmt.Sprintf("%s was not found.", filepath.Base(inputPath)), err)
		}
		return MarkdownResult{}, markdownError(MarkdownCodeInputNotFound, fmt.Sprintf("%s is not accessible.", filepath.Base(inputPath)), err)
	}
	if info.IsDir() {
		return MarkdownResult{}, markdownError(MarkdownCodeInputIsDir, fmt.Sprintf("%s is a folder, not a document.", filepath.Base(inputPath)), nil)
	}
	if info.Size() > MaxInputBytes {
		return MarkdownResult{}, markdownError(MarkdownCodeInputTooLarge, fmt.Sprintf(
			"%s is %d MB; the limit is %d MB.", filepath.Base(inputPath), info.Size()>>20, MaxInputBytes>>20), nil)
	}

	format := SourceFormat(inputPath)
	if format == "" {
		return MarkdownResult{}, markdownError(MarkdownCodeInputUnsupported, fmt.Sprintf(
			"%s is not a DOCX, PDF, HTML, EPUB or TXT file.", filepath.Base(inputPath)), nil)
	}

	options := req.Options.Normalized()
	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return MarkdownResult{}, markdownError(MarkdownCodeOutputInvalid, "outputPath is required", nil)
	}
	if !strings.EqualFold(filepath.Ext(outputPath), ".md") {
		return MarkdownResult{}, markdownError(MarkdownCodeOutputInvalid, "outputPath must use the .md extension", nil)
	}
	if fsx.NormalizePathKey(inputPath) == fsx.NormalizePathKey(outputPath) {
		return MarkdownResult{}, markdownError(MarkdownCodeOutputInvalid, "the output path cannot be the input path", nil)
	}

	conversion, convErr := c.convertFormat(ctx, format, inputPath, options, req.AssetsDir)
	if convErr != nil {
		return MarkdownResult{}, convErr
	}
	if err := ctx.Err(); err != nil {
		return MarkdownResult{}, markdownError("DOC_TO_MARKDOWN_CANCELLED", "conversion cancelled", err)
	}

	markdown := conversion.markdown
	if options.HeadingStyle == markdownHeadingSetext {
		markdown = applySetextHeadings(markdown)
	}
	if options.FrontMatter {
		markdown = prependFrontMatter(markdown, conversion.title, filepath.Base(inputPath))
	}

	counts, countErr := countMarkdownFeatures(markdown)
	if countErr != nil {
		return MarkdownResult{}, markdownError(MarkdownCodeConvertFailed, "the produced Markdown could not be parsed", countErr)
	}

	if err := verifyImageLinks(markdown, outputPath); err != nil {
		return MarkdownResult{}, markdownError(MarkdownCodeVerifyFailed, err.Error(), nil)
	}

	if err := fsx.WriteAtomic(outputPath, markdown, 0o644); err != nil {
		return MarkdownResult{}, markdownError(MarkdownCodeWriteFailed, fmt.Sprintf("could not write %s.", filepath.Base(outputPath)), err)
	}

	report := MarkdownReport{
		SourceFormat:  format,
		Title:         conversion.title,
		Pages:         conversion.pages,
		Counts:        counts,
		ImagesWritten: conversion.imagesWritten,
		AssetsDir:     conversion.assetsDir,
		OCRPages:      conversion.ocrPages,
		Warnings:      conversion.warnings,
	}
	if report.Warnings == nil {
		report.Warnings = []string{}
	}

	if strings.TrimSpace(req.ReportPath) != "" {
		if err := writeMarkdownReport(req.ReportPath, report); err != nil {
			return MarkdownResult{}, markdownError(MarkdownCodeReportWriteFailed, "could not write the fidelity report.", err)
		}
	}

	return MarkdownResult{Markdown: markdown, Report: report}, nil
}

// formatConversion is the intermediate result before post-processing.
type formatConversion struct {
	markdown      []byte
	title         string
	pages         int
	imagesWritten int
	assetsDir     string
	ocrPages      int
	warnings      []string
}

// convertFormat dispatches on the detected format.
func (c *MarkdownConverter) convertFormat(ctx context.Context, format, inputPath string, options MarkdownOptions, assetsDir string) (formatConversion, *MarkdownError) {
	switch format {
	case MarkdownFormatDOCX:
		return c.convertDOCX(inputPath, options, assetsDir)
	case MarkdownFormatHTML:
		return c.convertHTML(inputPath, options, assetsDir)
	case MarkdownFormatEPUB:
		return c.convertEPUB(inputPath, options, assetsDir)
	case MarkdownFormatPDF:
		return c.convertPDF(ctx, inputPath, options)
	default:
		return c.convertText(inputPath)
	}
}

func (c *MarkdownConverter) convertDOCX(inputPath string, options MarkdownOptions, assetsDir string) (formatConversion, *MarkdownError) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the DOCX file could not be read.", err)
	}

	doc, warnings, err := document.ImportDOCX(data)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, fmt.Sprintf("%s is not a readable DOCX file.", filepath.Base(inputPath)), err)
	}

	return c.convertModel(doc, MarkdownFormatDOCX, options, assetsDir, warnings)
}

func (c *MarkdownConverter) convertHTML(inputPath string, options MarkdownOptions, assetsDir string) (formatConversion, *MarkdownError) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the HTML file could not be read.", err)
	}

	doc, warnings, err := htmlDocument(data, filepath.Dir(inputPath))
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, fmt.Sprintf("%s is not readable HTML.", filepath.Base(inputPath)), err)
	}

	return c.convertModel(doc, MarkdownFormatHTML, options, assetsDir, warnings)
}

func (c *MarkdownConverter) convertEPUB(inputPath string, options MarkdownOptions, assetsDir string) (formatConversion, *MarkdownError) {
	doc, warnings, err := epubDocument(inputPath)
	if err != nil {
		var markdownErr *MarkdownError
		if errors.As(err, &markdownErr) {
			return formatConversion{}, markdownErr
		}
		return formatConversion{}, markdownError(MarkdownCodeEPUBInvalid, fmt.Sprintf("%s is not a readable EPUB.", filepath.Base(inputPath)), err)
	}

	return c.convertModel(doc, MarkdownFormatEPUB, options, assetsDir, warnings)
}

// convertModel exports a canonical document through the shared Markdown
// exporter, then adds the totals the report needs.
func (c *MarkdownConverter) convertModel(doc *document.Document, format string, options MarkdownOptions, assetsDir string, warnings []string) (formatConversion, *MarkdownError) {
	if err := doc.Validate(); err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the document content is not representable.", err)
	}

	total := embeddedImageBytes(doc)
	if total > assetByteLimit {
		return formatConversion{}, markdownError(MarkdownCodeAssetLimit, fmt.Sprintf(
			"the images total %d MB; the limit is %d MB.", total>>20, assetByteLimit>>20), nil)
	}

	markdownOptions := document.MarkdownOptions{}
	assetsWritten := 0
	if options.ExtractImages {
		markdownOptions.AssetsDir = strings.TrimSpace(assetsDir)
		markdownOptions.ContentHashNames = true
	}
	if options.TableStyle == "html" {
		markdownOptions.TableStyle = document.MarkdownTableStyleHTML
	}

	markdown, err := doc.Markdown(markdownOptions)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeConvertFailed, "the document could not be exported to Markdown.", err)
	}

	if markdownOptions.AssetsDir != "" {
		assetsWritten = countImageFiles(markdownOptions.AssetsDir)
	}

	conversion := formatConversion{
		markdown:      markdown,
		title:         cleanTitle(doc.Settings.Title),
		imagesWritten: assetsWritten,
		warnings:      dedupeWarnings(warnings),
	}
	if options.ExtractImages && assetsWritten > 0 {
		conversion.assetsDir = filepath.Base(markdownOptions.AssetsDir)
	}

	return conversion, nil
}

// embeddedImageBytes sums the decoded bytes of every image the model embeds, so
// the asset cap is enforced before anything is written.
func embeddedImageBytes(doc *document.Document) int64 {
	var total int64
	var walk func(nodes []document.Node)
	walk = func(nodes []document.Node) {
		for _, node := range nodes {
			if node.Type == "image" {
				src, _, _ := stringAttrValue(node.Attrs, "src")
				total += dataURLBytes(src)
			}
			walk(node.Content)
		}
	}
	walk(doc.Content.Content)

	return total
}

func countImageFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.Name(), "image-") {
			count++
		}
	}

	return count
}

func writeMarkdownReport(path string, report MarkdownReport) error {
	payload, err := marshalReport(report)
	if err != nil {
		return err
	}

	return fsx.WriteAtomic(path, payload, 0o644)
}

// SourceFormat maps an extension to a supported format, or "".
func SourceFormat(path string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "docx":
		return MarkdownFormatDOCX
	case "pdf":
		return MarkdownFormatPDF
	case "html", "htm":
		return MarkdownFormatHTML
	case "epub":
		return MarkdownFormatEPUB
	case "txt":
		return MarkdownFormatTXT
	default:
		return ""
	}
}

func dedupeWarnings(warnings []string) []string {
	seen := make(map[string]bool, len(warnings))
	deduped := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		warning = strings.TrimSpace(warning)
		if warning == "" || seen[warning] {
			continue
		}
		seen[warning] = true
		deduped = append(deduped, warning)
	}

	return deduped
}

// countMarkdownFeatures parses the produced Markdown with goldmark (GFM) and
// counts what a reader will actually see.
func countMarkdownFeatures(source []byte) (MarkdownCounts, error) {
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM))
	reader := text.NewReader(source)
	root := parser.Parser().Parse(reader)

	var counts MarkdownCounts
	walkErr := ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch typed := node.(type) {
		case *ast.Heading:
			counts.Headings++
		case *extast.Table:
			counts.Tables++
		case *ast.Image:
			counts.Images++
		case *ast.Link, *ast.AutoLink:
			counts.Links++
		case *ast.List:
			counts.Lists++
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			counts.CodeBlocks++
		case *ast.HTMLBlock:
			segment := bytes.ToLower(typed.Lines().Value(source))
			if bytes.Contains(segment, []byte("<table")) {
				counts.Tables++
			}
			counts.Images += bytes.Count(segment, []byte("<img"))
			counts.Links += bytes.Count(segment, []byte("<a "))
		}

		return ast.WalkContinue, nil
	})
	if walkErr != nil {
		return MarkdownCounts{}, walkErr
	}

	return counts, nil
}
