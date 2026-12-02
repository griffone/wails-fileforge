package engine

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/platform/fsx"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDF → images rendering. poppler's pdftoppm renders one page per invocation
// here: exact output names come from the tool's plan, peak memory stays at one
// decoded page, and cancelling a page kills only its process group.
//
// The crop box is the page the reader sees (viewers clip to it); the media box
// can include bleed, printer marks or hidden content. `-cropbox` therefore
// defines every exported size, and the page rotation is applied on top of it.
// `-jpeg` output is RGB, so DeviceCMYK pages are converted by poppler before
// they reach the encoder and never come out inverted.

const (
	// RenderFormatPNG and RenderFormatJPEG are the only output formats.
	RenderFormatPNG  = "png"
	RenderFormatJPEG = "jpeg"

	// RenderColorModeColor and RenderColorModeGray are the only color modes.
	RenderColorModeColor = "color"
	RenderColorModeGray  = "gray"

	// DPI and JPEG quality bounds mirror the tool contract.
	RenderDefaultDPI     = 150
	RenderMinDPI         = 72
	RenderMaxDPI         = 600
	RenderDefaultQuality = 85
	RenderMinQuality     = 1
	RenderMaxQuality     = 100

	// RenderLargeOutputBytes is the decoded-pixels estimate above which a plan
	// warns: one page is held in memory as an RGBA bitmap, 4 bytes per pixel.
	RenderLargeOutputBytes int64 = 1 << 30

	// ErrorCodeRender* are the stable detail codes of this renderer.
	ErrorCodeRenderFormatInvalid          = "PDF_TO_IMAGES_FORMAT_INVALID"
	ErrorCodeRenderDPIInvalid             = "PDF_TO_IMAGES_DPI_INVALID"
	ErrorCodeRenderQualityInvalid         = "PDF_TO_IMAGES_QUALITY_INVALID"
	ErrorCodeRenderColorModeInvalid       = "PDF_TO_IMAGES_COLOR_MODE_INVALID"
	ErrorCodeRenderTransparentUnsupported = "PDF_TO_IMAGES_TRANSPARENT_UNSUPPORTED"
	ErrorCodeRenderSelectionInvalid       = "PDF_TO_IMAGES_PAGE_SELECTION_INVALID"
	ErrorCodeRenderSelectionBounds        = "PDF_TO_IMAGES_PAGE_SELECTION_OUT_OF_BOUNDS"
	ErrorCodeRenderPageLimit              = "PDF_TO_IMAGES_PAGE_LIMIT"
	ErrorCodeRenderInputReadFailed        = "PDF_TO_IMAGES_INPUT_READ_FAILED"
	ErrorCodeRenderFailed                 = "PDF_TO_IMAGES_RENDER_FAILED"
	ErrorCodeRenderVerifyFailed           = "PDF_TO_IMAGES_VERIFY_FAILED"
	ErrorCodeRenderRuntimeMissing         = "PDF_TO_IMAGES_PDFTOPPM_MISSING"
	ErrorCodeRenderPlanMismatch           = "PDF_TO_IMAGES_PLAN_MISMATCH"
	ErrorCodeRenderBatchFailed            = "PDF_TO_IMAGES_BATCH_ITEM"

	renderBinaryName     = "pdftoppm"
	renderTempDirPattern = ".fileforge-to-images-*"
	renderTempPagePrefix = "page"
	renderPointsPerInch  = 72.0
	renderBytesPerPixel  = int64(4)
	// renderPageTimeout bounds one page so a wedged poppler process cannot hold
	// a job forever. A 600 DPI page finishes in a few seconds on a laptop.
	renderPageTimeout = 2 * time.Minute
	// renderSizeTolerancePixels absorbs poppler's rounding at the page edges.
	renderSizeTolerancePixels = 1
	// renderReasonMaxRunes bounds the stderr text copied into an error.
	renderReasonMaxRunes = 200
)

// RenderOptions is one normalized rendering request.
type RenderOptions struct {
	Format      string
	DPI         int
	Quality     int
	Gray        bool
	Transparent bool
}

// RenderPage is one page's geometry in points, as the reader sees it: the crop
// box with the document rotation applied. Rotated pages therefore report the
// visual width and height.
type RenderPage struct {
	Number   int
	WidthPT  float64
	HeightPT float64
}

// RenderDocument is the render-relevant view of one PDF.
type RenderDocument struct {
	PageCount int
	Pages     []RenderPage
}

// RenderResult is the pixel size of one rendered page.
type RenderResult struct {
	Width  int
	Height int
}

// RenderEstimate is the decoded-size estimate for a selection of pages.
type RenderEstimate struct {
	Pixels int64
	Bytes  int64
}

// NormalizeRenderOptions applies the documented defaults and rejects values the
// contract does not allow. A malformed option is never silently replaced.
func NormalizeRenderOptions(options RenderOptions) (RenderOptions, *PageOpError) {
	normalized := RenderOptions{
		Format:      strings.ToLower(strings.TrimSpace(options.Format)),
		DPI:         options.DPI,
		Quality:     options.Quality,
		Gray:        options.Gray,
		Transparent: options.Transparent,
	}
	if normalized.Format == "" {
		normalized.Format = RenderFormatPNG
	}
	switch normalized.Format {
	case RenderFormatPNG, RenderFormatJPEG:
	default:
		return RenderOptions{}, &PageOpError{
			Code:    ErrorCodeRenderFormatInvalid,
			Message: fmt.Sprintf("format must be %q or %q", RenderFormatPNG, RenderFormatJPEG),
			Details: map[string]any{"format": options.Format},
		}
	}

	if normalized.DPI == 0 {
		normalized.DPI = RenderDefaultDPI
	}
	if normalized.DPI < RenderMinDPI || normalized.DPI > RenderMaxDPI {
		return RenderOptions{}, &PageOpError{
			Code:    ErrorCodeRenderDPIInvalid,
			Message: fmt.Sprintf("dpi must be between %d and %d", RenderMinDPI, RenderMaxDPI),
			Details: map[string]any{"dpi": options.DPI},
		}
	}

	if normalized.Quality == 0 {
		normalized.Quality = RenderDefaultQuality
	}
	if normalized.Quality < RenderMinQuality || normalized.Quality > RenderMaxQuality {
		return RenderOptions{}, &PageOpError{
			Code:    ErrorCodeRenderQualityInvalid,
			Message: fmt.Sprintf("quality must be between %d and %d", RenderMinQuality, RenderMaxQuality),
			Details: map[string]any{"quality": options.Quality},
		}
	}

	if normalized.Transparent && normalized.Format != RenderFormatPNG {
		return RenderOptions{}, &PageOpError{
			Code:    ErrorCodeRenderTransparentUnsupported,
			Message: "transparent backgrounds are only available for PNG output",
		}
	}

	return normalized, nil
}

// ReadRenderDocument reads the page geometry of the selected pages. The empty
// selection means every page. A PDF that needs a password to open is reported
// with the canonical protected-input code, so the plan fails before poppler is
// ever started.
func ReadRenderDocument(ctx context.Context, inputPath, pageSelection string) (RenderDocument, *PageOpError) {
	ctx = pdfCPUContext(ctx)
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return RenderDocument{}, &PageOpError{Code: ErrorCodeValidation, Message: "inputPath is required"}
	}

	file, openErr := os.Open(trimmed)
	if openErr != nil {
		return RenderDocument{}, &PageOpError{
			Code:    ErrorCodeRenderInputReadFailed,
			Message: fmt.Sprintf("unable to open %s", filepath.Base(trimmed)),
			Cause:   openErr,
		}
	}
	defer func() {
		_ = file.Close()
	}()

	info, infoErr := api.PDFInfo(ctx, file, trimmed, nil, false, model.NewDefaultConfiguration())
	if infoErr != nil {
		return RenderDocument{}, renderDocumentError(trimmed, infoErr)
	}
	if info.PageCount < 1 {
		return RenderDocument{}, &PageOpError{
			Code:    ErrorCodeRenderInputReadFailed,
			Message: fmt.Sprintf("%s has no pages", filepath.Base(trimmed)),
		}
	}

	numbers, selectionErr := renderSelectedPageNumbers(pageSelection, info.PageCount)
	if selectionErr != nil {
		return RenderDocument{}, selectionErr
	}

	pages := make([]RenderPage, 0, len(numbers))
	for _, number := range numbers {
		if number < 1 || number > len(info.PageBoundaries) {
			return RenderDocument{}, &PageOpError{
				Code:    ErrorCodeRenderInputReadFailed,
				Message: fmt.Sprintf("page %d of %s could not be read", number, filepath.Base(trimmed)),
			}
		}

		boundaries := info.PageBoundaries[number-1]
		box := boundaries.CropBox()
		if box == nil {
			return RenderDocument{}, &PageOpError{
				Code:    ErrorCodeRenderInputReadFailed,
				Message: fmt.Sprintf("page %d of %s has no page box", number, filepath.Base(trimmed)),
			}
		}

		widthPT, heightPT := box.Width(), box.Height()
		rotation := boundaries.Rot % 360
		if rotation < 0 {
			rotation += 360
		}
		if rotation == 90 || rotation == 270 {
			widthPT, heightPT = heightPT, widthPT
		}
		if widthPT <= 0 || heightPT <= 0 {
			return RenderDocument{}, &PageOpError{
				Code:    ErrorCodeRenderInputReadFailed,
				Message: fmt.Sprintf("page %d of %s has an empty page box", number, filepath.Base(trimmed)),
			}
		}

		pages = append(pages, RenderPage{Number: number, WidthPT: widthPT, HeightPT: heightPT})
	}

	return RenderDocument{PageCount: info.PageCount, Pages: pages}, nil
}

// RenderPageSize returns the pixel size pdftoppm produces for one page box.
// Poppler rounds each scaled axis up, so the estimate uses ceil as well.
func RenderPageSize(page RenderPage, dpi int) (int, int) {
	scale := float64(dpi) / renderPointsPerInch
	width := int(math.Ceil(page.WidthPT * scale))
	height := int(math.Ceil(page.HeightPT * scale))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}

	return width, height
}

// EstimateRender sums the decoded pixels and bytes of the selected pages.
func EstimateRender(pages []RenderPage, dpi int) RenderEstimate {
	var pixels int64
	for _, page := range pages {
		width, height := RenderPageSize(page, dpi)
		pixels += int64(width) * int64(height)
	}

	return RenderEstimate{Pixels: pixels, Bytes: pixels * renderBytesPerPixel}
}

// RenderPageTo renders one page into outputPath. The render happens in a temp
// directory next to the destination, the image is verified (size and non-empty)
// and only then renamed into place, so a failed or cancelled page never leaves
// a partial image behind.
func RenderPageTo(ctx context.Context, inputPath string, page RenderPage, options RenderOptions, outputPath string) (RenderResult, *PageOpError) {
	ctx = pdfCPUContext(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return RenderResult{}, pageOpCanceled("render canceled", ctxErr)
	}

	normalized, optionErr := NormalizeRenderOptions(options)
	if optionErr != nil {
		return RenderResult{}, optionErr
	}

	trimmedOutput := strings.TrimSpace(outputPath)
	if trimmedOutput == "" {
		return RenderResult{}, &PageOpError{Code: ErrorCodeValidation, Message: "outputPath is required"}
	}
	if samePathKey(trimmedOutput, inputPath) {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeOutputCollidesInput,
			Message: fmt.Sprintf("the output would overwrite the input: %s", filepath.Base(trimmedOutput)),
		}
	}

	outputDir := filepath.Dir(trimmedOutput)
	tempDir, tempErr := os.MkdirTemp(outputDir, renderTempDirPattern)
	if tempErr != nil {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("unable to prepare the output folder: %s", outputDir),
			Cause:   tempErr,
		}
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	renderedPath := filepath.Join(tempDir, renderTempPagePrefix+"."+renderExtension(normalized.Format))
	args := renderArgs(inputPath, page.Number, normalized, filepath.Join(tempDir, renderTempPagePrefix))

	result, runErr := execx.Run(ctx, execx.Command{
		Path:    renderBinaryName,
		Args:    args,
		Timeout: renderPageTimeout,
	})
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return RenderResult{}, pageOpCanceled("render canceled", ctxErr)
		}
		if isPasswordError(result.Stderr) {
			return RenderResult{}, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			}
		}

		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderFailed,
			Message: fmt.Sprintf("page %d of %s could not be rendered", page.Number, filepath.Base(inputPath)),
			Details: map[string]any{"page": page.Number, "reason": boundedRenderReason(result.Stderr, runErr)},
		}
	}

	if normalized.Transparent {
		if transparentErr := makePNGBackgroundTransparent(renderedPath); transparentErr != nil {
			return RenderResult{}, &PageOpError{
				Code:    ErrorCodeRenderFailed,
				Message: fmt.Sprintf("page %d of %s could not be made transparent", page.Number, filepath.Base(inputPath)),
				Details: map[string]any{"page": page.Number, "reason": boundedRenderReason("", transparentErr)},
			}
		}
	}

	rendered, verifyErr := verifyRenderedPage(renderedPath, page, normalized)
	if verifyErr != nil {
		return RenderResult{}, verifyErr
	}

	if err := publishRenderedPage(renderedPath, trimmedOutput); err != nil {
		return RenderResult{}, err
	}

	return rendered, nil
}

// renderSelectedPageNumbers expands the shared selection grammar to page
// numbers. The empty selection means every page.
func renderSelectedPageNumbers(pageSelection string, pageCount int) ([]int, *PageOpError) {
	if pageCount < 1 {
		return nil, &PageOpError{Code: ErrorCodeRenderInputReadFailed, Message: "the PDF page count is unknown"}
	}

	trimmed := strings.TrimSpace(pageSelection)
	if trimmed == "" {
		numbers := make([]int, 0, pageCount)
		for page := 1; page <= pageCount; page++ {
			numbers = append(numbers, page)
		}

		return numbers, nil
	}

	ranges, rangeErr := ParseSplitRanges(trimmed)
	if rangeErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeRenderSelectionInvalid,
			Message: rangeErr.Message,
			Cause:   rangeErr.Cause,
		}
	}

	numbers := make([]int, 0)
	for _, current := range ranges {
		if current.Start < 1 || current.End > pageCount {
			return nil, &PageOpError{
				Code:    ErrorCodeRenderSelectionBounds,
				Message: fmt.Sprintf("page selection %q exceeds the PDF page count %d", trimmed, pageCount),
				Details: map[string]any{"selection": trimmed, "pageCount": pageCount},
			}
		}
		for page := current.Start; page <= current.End; page++ {
			numbers = append(numbers, page)
		}
	}

	if len(numbers) == 0 {
		return nil, &PageOpError{
			Code:    ErrorCodeRenderSelectionInvalid,
			Message: fmt.Sprintf("page selection %q does not select any page", trimmed),
		}
	}

	return numbers, nil
}

func renderArgs(inputPath string, pageNumber int, options RenderOptions, prefix string) []string {
	args := []string{
		"-f", strconv.Itoa(pageNumber),
		"-l", strconv.Itoa(pageNumber),
		"-singlefile",
		"-cropbox",
		"-r", strconv.Itoa(options.DPI),
	}
	if options.Format == RenderFormatJPEG {
		args = append(args, "-jpeg", "-jpegopt", fmt.Sprintf("quality=%d", options.Quality))
	} else {
		args = append(args, "-png")
	}
	if options.Gray {
		args = append(args, "-gray")
	}
	args = append(args, inputPath, prefix)

	return args
}

func renderExtension(format string) string {
	if format == RenderFormatJPEG {
		return "jpg"
	}

	return "png"
}

// verifyRenderedPage decodes the image header and proves the page came out at
// the size the crop box and DPI promise, within one pixel.
func verifyRenderedPage(renderedPath string, page RenderPage, options RenderOptions) (RenderResult, *PageOpError) {
	info, statErr := os.Stat(renderedPath)
	if statErr != nil {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderVerifyFailed,
			Message: fmt.Sprintf("page %d was rendered but its file is missing", page.Number),
			Details: map[string]any{"page": page.Number, "reason": boundedRenderReason("", statErr)},
		}
	}
	if info.Size() == 0 {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderVerifyFailed,
			Message: fmt.Sprintf("page %d was rendered but the image is empty", page.Number),
			Details: map[string]any{"page": page.Number},
		}
	}

	file, openErr := os.Open(renderedPath)
	if openErr != nil {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderVerifyFailed,
			Message: fmt.Sprintf("page %d could not be read back", page.Number),
			Details: map[string]any{"page": page.Number, "reason": boundedRenderReason("", openErr)},
		}
	}
	defer func() {
		_ = file.Close()
	}()

	config, _, decodeErr := image.DecodeConfig(file)
	if decodeErr != nil {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderVerifyFailed,
			Message: fmt.Sprintf("page %d produced an unreadable image", page.Number),
			Details: map[string]any{"page": page.Number, "reason": boundedRenderReason("", decodeErr)},
		}
	}

	expectedWidth, expectedHeight := RenderPageSize(page, options.DPI)
	if absInt(config.Width-expectedWidth) > renderSizeTolerancePixels ||
		absInt(config.Height-expectedHeight) > renderSizeTolerancePixels {
		return RenderResult{}, &PageOpError{
			Code:    ErrorCodeRenderVerifyFailed,
			Message: fmt.Sprintf("page %d rendered at %dx%d px; expected %dx%d px", page.Number, config.Width, config.Height, expectedWidth, expectedHeight),
			Details: map[string]any{
				"page":             page.Number,
				"expectedWidth":    expectedWidth,
				"expectedHeight":   expectedHeight,
				"actualWidth":      config.Width,
				"actualHeight":     config.Height,
				"pageWidthPoints":  page.WidthPT,
				"pageHeightPoints": page.HeightPT,
				"dpi":              options.DPI,
			},
		}
	}

	return RenderResult{Width: config.Width, Height: config.Height}, nil
}

// publishRenderedPage renames the verified temp image into the planned path.
// The existence check is a race guard: planning already resolved a free name.
func publishRenderedPage(renderedPath, outputPath string) *PageOpError {
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return &PageOpError{
			Code:    ErrorCodeOutputAlreadyExists,
			Message: fmt.Sprintf("output already exists: %s", filepath.Base(outputPath)),
			Details: map[string]any{"outputPath": outputPath},
		}
	} else if !os.IsNotExist(statErr) {
		return &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output path is not accessible: %s", filepath.Base(outputPath)),
			Cause:   statErr,
		}
	}

	if renameErr := os.Rename(renderedPath, outputPath); renameErr != nil {
		return &PageOpError{
			Code:    ErrorCodeRenderFailed,
			Message: fmt.Sprintf("the rendered image could not be moved into place: %s", filepath.Base(outputPath)),
			Details: map[string]any{"reason": boundedRenderReason("", renameErr)},
		}
	}

	return nil
}

// makePNGBackgroundTransparent clears the alpha channel of exactly-white
// pixels. Splash paints the page background opaque white, so ambient content
// outside the printed area becomes transparent; content that was antialiased
// against white keeps a light fringe, which the docs state explicitly.
func makePNGBackgroundTransparent(path string) error {
	file, openErr := os.Open(path)
	if openErr != nil {
		return openErr
	}
	source, decodeErr := png.Decode(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return decodeErr
	}
	if closeErr != nil {
		return closeErr
	}

	bounds := source.Bounds()
	target := image.NewNRGBA(bounds)
	draw.Draw(target, bounds, source, bounds.Min, draw.Src)

	for offset := 0; offset+3 < len(target.Pix); offset += 4 {
		if target.Pix[offset] == 0xff && target.Pix[offset+1] == 0xff && target.Pix[offset+2] == 0xff {
			target.Pix[offset+3] = 0
		}
	}

	tempPath := path + ".tmp"
	out, createErr := os.Create(tempPath)
	if createErr != nil {
		return createErr
	}
	if encodeErr := png.Encode(out, target); encodeErr != nil {
		_ = out.Close()
		_ = os.Remove(tempPath)
		return encodeErr
	}
	if writeCloseErr := out.Close(); writeCloseErr != nil {
		_ = os.Remove(tempPath)
		return writeCloseErr
	}

	if renameErr := os.Rename(tempPath, path); renameErr != nil {
		_ = os.Remove(tempPath)
		return renameErr
	}

	return nil
}

// renderDocumentError separates a locked PDF from every other read failure. A
// permissions-only encryption opens with the empty user password, so only a
// real user password reaches the protected-input code.
func renderDocumentError(inputPath string, cause error) *PageOpError {
	reason := strings.ToLower(cause.Error())
	if isPasswordError(reason) {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   cause,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeRenderInputReadFailed,
		Message: fmt.Sprintf("unable to read %s", filepath.Base(inputPath)),
		Details: map[string]any{"reason": boundedRenderReason("", cause)},
		Cause:   cause,
	}
}

func isPasswordError(text string) bool {
	lower := strings.ToLower(text)

	return strings.Contains(lower, "password") || strings.Contains(lower, "encrypted")
}

func boundedRenderReason(stderr string, cause error) string {
	reason := strings.TrimSpace(stderr)
	if reason == "" && cause != nil {
		reason = strings.TrimSpace(cause.Error())
	}
	reason = strings.Join(strings.Fields(reason), " ")
	if runes := []rune(reason); len(runes) > renderReasonMaxRunes {
		reason = string(runes[:renderReasonMaxRunes]) + "..."
	}

	return reason
}

func samePathKey(left, right string) bool {
	return fsx.NormalizePathKey(left) == fsx.NormalizePathKey(right)
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}

	return value
}
