// PDF and plain-text conversion.
//
// A PDF with a text layer is read with `pdftotext -layout -enc UTF-8`. The
// layout mode keeps the visual columns, which is the only way to see a table in
// a PDF, but it also interleaves multi-column prose; the report warns when the
// heuristic thinks that happened. A scanned PDF has no text layer, so the tool
// refuses it by default and only runs OCR when the user asked for it, page by
// page, through the same tesseract pack the OCR tools use.
package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	pdfengine "fileforge-desktop/internal/pdf/engine"
)

const (
	markdownOCRDPI         = 300
	markdownTempDirPattern = "fileforge-md-*"
	markdownPagePrefix     = "page-"
)

// convertPDF extracts the text layer, or OCRs the pages on request.
func (c *MarkdownConverter) convertPDF(ctx context.Context, inputPath string, options MarkdownOptions) (formatConversion, *MarkdownError) {
	pages, err := readPDFPageCount(ctx, inputPath)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the PDF page count could not be read.", err)
	}
	if pages <= 0 {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the PDF has no pages.", nil)
	}
	if pages > options.MaxPages {
		return formatConversion{}, markdownError(MarkdownCodeMaxPages, fmt.Sprintf(
			"the PDF has %d pages; the limit is %d.", pages, options.MaxPages), nil)
	}

	text, extractionErr := c.extractPDFText(ctx, inputPath)
	if extractionErr != nil {
		return formatConversion{}, extractionErr
	}

	warnings := make([]string, 0, 4)
	ocrPages := 0
	if strings.TrimSpace(text) == "" {
		if !options.OCRScannedPDF {
			return formatConversion{}, markdownError(MarkdownCodePDFNoTextLayer, fmt.Sprintf(
				"%s has no text layer. Enable the ocrScannedPdf option to read it with local tesseract OCR.",
				filepath.Base(inputPath)), nil)
		}

		ocrText, ocrWarnings, ocrErr := c.ocrPDF(ctx, inputPath, pages)
		if ocrErr != nil {
			return formatConversion{}, ocrErr
		}
		text = ocrText
		ocrPages = pages
		warnings = append(warnings, ocrWarnings...)
	}

	markdown, pageWarnings := pdfTextToMarkdown(text)
	warnings = append(warnings, pageWarnings...)
	warnings = append(warnings, "Tables in a PDF are reconstructed from the text layout and are best effort.")

	title := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))

	return formatConversion{
		markdown: []byte(markdown),
		title:    title,
		pages:    pages,
		ocrPages: ocrPages,
		warnings: dedupeWarnings(warnings),
	}, nil
}

// extractPDFText runs pdftotext with the layout mode. A missing binary is a
// runtime dependency error, not a conversion failure.
func (c *MarkdownConverter) extractPDFText(ctx context.Context, inputPath string) (string, *MarkdownError) {
	if !c.lookPath("pdftotext") {
		return "", markdownError(MarkdownCodePDFToTextMissing,
			"pdftotext is required to read a PDF text layer. Install poppler-utils, or enable ocrScannedPdf.", nil)
	}

	output, err := c.runner().Output(ctx, "pdftotext", []string{"-layout", "-enc", "UTF-8", inputPath, "-"})
	if err != nil {
		if ctx.Err() != nil {
			return "", markdownError("DOC_TO_MARKDOWN_CANCELLED", "conversion cancelled", ctx.Err())
		}
		return "", markdownError(MarkdownCodeConvertFailed, "pdftotext could not read the PDF.", err)
	}

	return string(output), nil
}

// ocrPDF rasterizes every page and recognizes it with tesseract. It never runs
// unless the caller asked for it.
func (c *MarkdownConverter) ocrPDF(ctx context.Context, inputPath string, pages int) (string, []string, *MarkdownError) {
	capabilities := c.ocrCapabilities(ctx)
	if !capabilities.PDFToPPM || !capabilities.Tesseract || len(capabilities.Languages) == 0 {
		return "", nil, markdownError(MarkdownCodeOCRDependency, ocrUnavailableReason(capabilities), nil)
	}

	tempDir, err := os.MkdirTemp("", markdownTempDirPattern)
	if err != nil {
		return "", nil, markdownError(MarkdownCodeConvertFailed, "the OCR workspace could not be created.", err)
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	prefix := filepath.Join(tempDir, "page")
	if _, err := c.runner().Output(ctx, "pdftoppm", []string{
		"-r", strconv.Itoa(markdownOCRDPI),
		"-png",
		inputPath,
		prefix,
	}); err != nil {
		if ctx.Err() != nil {
			return "", nil, markdownError("DOC_TO_MARKDOWN_CANCELLED", "conversion cancelled", ctx.Err())
		}
		return "", nil, markdownError(MarkdownCodeConvertFailed, "the PDF pages could not be rasterized for OCR.", err)
	}

	images, err := collectOCRImages(tempDir)
	if err != nil || len(images) != pages {
		return "", nil, markdownError(MarkdownCodeConvertFailed, fmt.Sprintf(
			"OCR expected %d rasterized pages but found %d.", pages, len(images)), err)
	}

	language := capabilities.RecommendedLanguage
	pageTexts := make([]string, len(images))
	for index, image := range images {
		if err := ctx.Err(); err != nil {
			return "", nil, markdownError("DOC_TO_MARKDOWN_CANCELLED", "conversion cancelled", err)
		}
		base := filepath.Join(tempDir, fmt.Sprintf("ocr-%d", index+1))
		if _, err := c.runner().Output(ctx, "tesseract", []string{
			image, base,
			"-l", language,
			"--dpi", strconv.Itoa(markdownOCRDPI),
			"txt",
		}); err != nil {
			return "", nil, markdownError(MarkdownCodeConvertFailed, fmt.Sprintf(
				"tesseract could not recognize page %d.", index+1), err)
		}
		text, err := os.ReadFile(base + ".txt")
		if err != nil {
			return "", nil, markdownError(MarkdownCodeConvertFailed, fmt.Sprintf(
				"the recognized text of page %d could not be read.", index+1), err)
		}
		pageTexts[index] = string(text)
	}

	warnings := []string{fmt.Sprintf(
		"OCR ran on %d page(s): the text is recognized, not extracted, so it can differ from the visible page.",
		len(images))}

	return strings.Join(pageTexts, "\f"), warnings, nil
}

func collectOCRImages(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	type pageImage struct {
		path   string
		number int
	}
	images := make([]pageImage, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, markdownPagePrefix) || !strings.EqualFold(filepath.Ext(name), ".png") {
			continue
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(name, markdownPagePrefix), filepath.Ext(name))
		number, err := strconv.Atoi(raw)
		if err != nil {
			continue
		}
		images = append(images, pageImage{path: filepath.Join(dir, name), number: number})
	}
	sort.Slice(images, func(left, right int) bool { return images[left].number < images[right].number })

	paths := make([]string, len(images))
	for index, image := range images {
		paths[index] = image.path
	}

	return paths, nil
}

// pdfTextToMarkdown turns the pdftotext layout output into Markdown blocks. It
// keeps whitespace-aligned grids as pipe tables and joins prose lines into
// paragraphs.
func pdfTextToMarkdown(text string) (string, []string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	pages := strings.Split(text, "\f")
	if len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}

	warnings := make([]string, 0, 2)
	blocks := make([]string, 0, len(pages)*4)
	columnsWarned := false

	for _, page := range pages {
		lines := strings.Split(page, "\n")
		if !columnsWarned && pageLooksMultiColumn(lines) {
			columnsWarned = true
			warnings = append(warnings, "Multiple text columns were detected; the reading order may be interleaved.")
		}

		for _, group := range groupLayoutLines(lines) {
			if table, ok := modelTableFromLines(group); ok {
				blocks = append(blocks, table)
				continue
			}
			paragraph := paragraphFromLines(group)
			if paragraph != "" {
				blocks = append(blocks, paragraph)
			}
		}
	}

	return strings.Join(blocks, "\n\n") + "\n", warnings
}

// groupLayoutLines groups consecutive non-blank lines. A single blank line
// separates blocks.
func groupLayoutLines(lines []string) [][]string {
	groups := make([][]string, 0, len(lines)/4+1)
	current := make([]string, 0, 4)
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if len(current) > 0 {
				groups = append(groups, current)
				current = nil
			}
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}

	return groups
}

// pageLooksMultiColumn reports whether at least three non-blank lines and at
// least a third of them hold two or more whitespace-separated columns.
func pageLooksMultiColumn(lines []string) bool {
	nonBlank := 0
	columnar := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		nonBlank++
		if len(layoutColumnPattern.Split(strings.TrimRight(line, " \t"), -1)) >= 2 {
			columnar++
		}
	}

	return nonBlank >= 6 && columnar >= 4 && columnar*2 >= nonBlank
}

// convertText turns a plain text file into Markdown, preserving line breaks as
// hard breaks and blank lines as paragraph separators.
func (c *MarkdownConverter) convertText(inputPath string) (formatConversion, *MarkdownError) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return formatConversion{}, markdownError(MarkdownCodeInputInvalid, "the text file could not be read.", err)
	}

	warnings := make([]string, 0, 1)
	text, warning := decodeTextFile(data)
	if warning != "" {
		warnings = append(warnings, warning)
	}

	markdown := textToMarkdown(text)
	title := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))

	return formatConversion{
		markdown: []byte(markdown),
		title:    title,
		warnings: warnings,
	}, nil
}

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEBOM = []byte{0xFF, 0xFE}
	utf16BEBOM = []byte{0xFE, 0xFF}
)

// decodeTextFile strips a BOM and decodes UTF-16 or Latin-1 when the bytes are
// not valid UTF-8.
func decodeTextFile(data []byte) (string, string) {
	switch {
	case hasPrefix(data, utf8BOM):
		return string(data[len(utf8BOM):]), ""
	case hasPrefix(data, utf16LEBOM):
		return decodeUTF16(data[len(utf16LEBOM):], false), "The text file is UTF-16 and was decoded to UTF-8."
	case hasPrefix(data, utf16BEBOM):
		return decodeUTF16(data[len(utf16BEBOM):], true), "The text file is UTF-16 and was decoded to UTF-8."
	}

	if isValidUTF8(data) {
		return string(data), ""
	}

	runes := make([]rune, len(data))
	for index, value := range data {
		runes[index] = rune(value)
	}

	return string(runes), "The text file is not valid UTF-8 and was decoded as Latin-1."
}

func isValidUTF8(data []byte) bool {
	return utf8.Valid(data)
}

func hasPrefix(data, prefix []byte) bool {
	if len(data) < len(prefix) {
		return false
	}
	for index := range prefix {
		if data[index] != prefix[index] {
			return false
		}
	}

	return true
}

func decodeUTF16(data []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(data)/2)
	for index := 0; index+1 < len(data); index += 2 {
		if bigEndian {
			units = append(units, uint16(data[index])<<8|uint16(data[index+1]))
			continue
		}
		units = append(units, uint16(data[index+1])<<8|uint16(data[index]))
	}

	return string(utf16.Decode(units))
}

func textToMarkdown(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	var builder strings.Builder
	lastBlank := true
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimRight(line, " \t")
		if strings.TrimSpace(trimmed) == "" {
			if !lastBlank {
				builder.WriteString("\n\n")
				lastBlank = true
			}
			continue
		}
		builder.WriteString(escapeMarkdownTextLine(strings.TrimSpace(trimmed), false))
		builder.WriteString("  \n")
		lastBlank = false
	}

	output := strings.TrimRight(builder.String(), " \n")
	if output == "" {
		return ""
	}

	return output + "\n"
}

// pdfPageCount reads the page count without extracting text.
func readPDFPageCount(ctx context.Context, inputPath string) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	return api.PageCountFile(ctx, inputPath)
}

// CountPDFPages exposes the page count to the planner, which rejects a PDF
// above the page cap before anything runs.
func CountPDFPages(ctx context.Context, inputPath string) (int, error) {
	return readPDFPageCount(ctx, inputPath)
}

// ocrUnavailableReason explains which OCR dependency is missing.
func ocrUnavailableReason(capabilities pdfengine.OCRCapabilities) string {
	missing := make([]string, 0, 2)
	if !capabilities.PDFToPPM {
		missing = append(missing, "pdftoppm")
	}
	if !capabilities.Tesseract {
		missing = append(missing, "tesseract")
	}
	if len(missing) > 0 {
		return fmt.Sprintf("Local OCR is unavailable: install %s.", strings.Join(missing, " and "))
	}

	return "Local OCR is unavailable: no tesseract language data is installed (install eng or spa)."
}
