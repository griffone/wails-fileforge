package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/color"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PDF stamp: page numbers, Bates numbering, text/image watermarks and image
// stamps. pdfcpu's AddWatermarksMap applies one watermark per page in a single
// read/write pass, so per-page text is exact without an overlay document.
//
// Verification is structural: page count and dimensions must not change and
// the page content streams must differ. The tool never claims the text is
// present; proving that would require rasterising the page and running OCR.

const (
	StampModePageNumbers = "pageNumbers"
	StampModeBates       = "bates"
	StampModeWatermark   = "watermark"
	StampModeImageStamp  = "imageStamp"

	StampPlacementWatermark = "watermark"
	StampPlacementStamp     = "stamp"

	StampMinFontSize      = 4
	StampMaxFontSize      = 144
	StampMaxMargin        = 144.0
	StampMinStartNumber   = 1
	StampMaxStartNumber   = 1_000_000_000
	StampMinPadding       = 1
	StampMaxPadding       = 12
	StampMaxPageCount     = 2000
	StampMaxImageBytes    = 20 << 20
	StampMaxTextLength    = 200
	StampMaxAffixLength   = 64
	StampMaxSeparatorLen  = 8
	StampDefaultPadding   = 6
	StampDefaultSeparator = "-"
)

const (
	ErrorCodeStampFailed              = "PDF_STAMP_FAILED"
	ErrorCodeStampModeInvalid         = "PDF_STAMP_MODE_INVALID"
	ErrorCodeStampAnchorInvalid       = "PDF_STAMP_ANCHOR_INVALID"
	ErrorCodeStampFontSizeInvalid     = "PDF_STAMP_FONT_SIZE_INVALID"
	ErrorCodeStampOpacityInvalid      = "PDF_STAMP_OPACITY_INVALID"
	ErrorCodeStampColorInvalid        = "PDF_STAMP_COLOR_INVALID"
	ErrorCodeStampMarginInvalid       = "PDF_STAMP_MARGIN_INVALID"
	ErrorCodeStampPageSelectionBad    = "PDF_STAMP_PAGE_SELECTION_INVALID"
	ErrorCodeStampPageSelectionBounds = "PDF_STAMP_PAGE_SELECTION_OUT_OF_BOUNDS"
	ErrorCodeStampNumberInvalid       = "PDF_STAMP_NUMBER_INVALID"
	ErrorCodeStampPaddingInvalid      = "PDF_STAMP_PADDING_INVALID"
	ErrorCodeStampFormatInvalid       = "PDF_STAMP_FORMAT_INVALID"
	ErrorCodeStampTextRequired        = "PDF_STAMP_TEXT_REQUIRED"
	ErrorCodeStampImageRequired       = "PDF_STAMP_IMAGE_REQUIRED"
	ErrorCodeStampImageInvalid        = "PDF_STAMP_IMAGE_INVALID"
	ErrorCodeStampImageTooLarge       = "PDF_STAMP_IMAGE_TOO_LARGE"
	ErrorCodeStampPositionInvalid     = "PDF_STAMP_POSITION_INVALID"
	ErrorCodeStampRotationInvalid     = "PDF_STAMP_ROTATION_INVALID"
	ErrorCodeStampPageLimit           = "PDF_STAMP_PAGE_LIMIT"
	ErrorCodeStampVerifyFailed        = "PDF_STAMP_VERIFY_FAILED"
	ErrorCodeStampMissingResult       = "PDF_STAMP_EXECUTION_MISSING_RESULT"
)

// StampOptions is the validated option surface for one stamp request. The tool
// layer parses the job options into this struct and the planner validates it
// against the real page count before execution.
type StampOptions struct {
	Mode string

	PageSelection string
	Anchor        string
	FontSize      int
	Color         string
	Opacity       float64
	Margin        float64

	// pageNumbers
	TextFormat  string
	StartNumber int

	// bates
	Prefix    string
	Suffix    string
	Separator string
	Padding   int

	// watermark / imageStamp
	Text      string
	ImagePath string
	Rotation  float64
	Diagonal  bool
	Repeat    bool
	OnTop     bool

	// imageStamp normalized placement
	X     float64
	Y     float64
	Scale float64
}

// ValidateStampOptions checks the mode-independent option rules. Page-count
// dependent checks live in ValidateStampPageSelection.
func ValidateStampOptions(opts StampOptions) *PageOpError {
	switch opts.Mode {
	case StampModePageNumbers, StampModeBates, StampModeWatermark, StampModeImageStamp:
	default:
		return &PageOpError{
			Code:    ErrorCodeStampModeInvalid,
			Message: "mode must be pageNumbers, bates, watermark or imageStamp",
		}
	}

	if _, err := types.ParseAnchor(opts.Anchor); err != nil {
		return &PageOpError{
			Code:    ErrorCodeStampAnchorInvalid,
			Message: fmt.Sprintf("anchor must be one of tl, tc, tr, l, c, r, bl, bc, br; got %q", opts.Anchor),
		}
	}
	if opts.FontSize < StampMinFontSize || opts.FontSize > StampMaxFontSize {
		return &PageOpError{
			Code:    ErrorCodeStampFontSizeInvalid,
			Message: fmt.Sprintf("fontSize must be between %d and %d", StampMinFontSize, StampMaxFontSize),
			Details: map[string]any{"fontSize": opts.FontSize},
		}
	}
	if opts.Opacity < 0 || opts.Opacity > 1 || math.IsNaN(opts.Opacity) {
		return &PageOpError{
			Code:    ErrorCodeStampOpacityInvalid,
			Message: "opacity must be between 0 and 1",
			Details: map[string]any{"opacity": opts.Opacity},
		}
	}
	if !strings.HasPrefix(opts.Color, "#") {
		return &PageOpError{
			Code:    ErrorCodeStampColorInvalid,
			Message: fmt.Sprintf("color must be a hex value such as #000000; got %q", opts.Color),
		}
	}
	if _, err := color.ParseColor(opts.Color); err != nil {
		return &PageOpError{
			Code:    ErrorCodeStampColorInvalid,
			Message: fmt.Sprintf("color must be a hex value such as #000000; got %q", opts.Color),
		}
	}
	if opts.Margin < 0 || opts.Margin > StampMaxMargin {
		return &PageOpError{
			Code:    ErrorCodeStampMarginInvalid,
			Message: fmt.Sprintf("margin must be between 0 and %.0f points", StampMaxMargin),
			Details: map[string]any{"margin": opts.Margin},
		}
	}

	if opts.ImagePath != "" {
		if err := validateStampImage(opts.ImagePath); err != nil {
			return err
		}
	}

	switch opts.Mode {
	case StampModePageNumbers:
		if err := validateStampFormat(opts.TextFormat); err != nil {
			return err
		}
		if err := validateStampNumber(opts.StartNumber); err != nil {
			return err
		}
	case StampModeBates:
		if err := validateStampNumber(opts.StartNumber); err != nil {
			return err
		}
		if opts.Padding < StampMinPadding || opts.Padding > StampMaxPadding {
			return &PageOpError{
				Code:    ErrorCodeStampPaddingInvalid,
				Message: fmt.Sprintf("padding must be between %d and %d digits", StampMinPadding, StampMaxPadding),
				Details: map[string]any{"padding": opts.Padding},
			}
		}
		if len(opts.Prefix) > StampMaxAffixLength || len(opts.Suffix) > StampMaxAffixLength {
			return &PageOpError{
				Code:    ErrorCodeStampFormatInvalid,
				Message: fmt.Sprintf("prefix and suffix must be at most %d characters", StampMaxAffixLength),
			}
		}
		if len(opts.Separator) > StampMaxSeparatorLen {
			return &PageOpError{
				Code:    ErrorCodeStampFormatInvalid,
				Message: fmt.Sprintf("separator must be at most %d characters", StampMaxSeparatorLen),
			}
		}
	case StampModeWatermark:
		if opts.ImagePath == "" {
			if strings.TrimSpace(opts.Text) == "" {
				return &PageOpError{Code: ErrorCodeStampTextRequired, Message: "text is required for a text watermark"}
			}
			if len(opts.Text) > StampMaxTextLength {
				return &PageOpError{
					Code:    ErrorCodeStampFormatInvalid,
					Message: fmt.Sprintf("text must be at most %d characters", StampMaxTextLength),
				}
			}
			if err := validateStampRotation(opts.Rotation); err != nil {
				return err
			}
		}
		if opts.ImagePath != "" && strings.TrimSpace(opts.Text) != "" {
			return &PageOpError{
				Code:    ErrorCodeStampImageInvalid,
				Message: "choose either text or an image for the watermark, not both",
			}
		}
		if opts.ImagePath != "" && opts.Repeat {
			return &PageOpError{
				Code:    ErrorCodeStampImageInvalid,
				Message: "repeated watermarks are text only",
			}
		}
	case StampModeImageStamp:
		if strings.TrimSpace(opts.ImagePath) == "" {
			return &PageOpError{Code: ErrorCodeStampImageRequired, Message: "imagePath is required for an image stamp"}
		}
		if opts.X < 0 || opts.X > 1 || opts.Y < 0 || opts.Y > 1 || math.IsNaN(opts.X) || math.IsNaN(opts.Y) {
			return &PageOpError{
				Code:    ErrorCodeStampPositionInvalid,
				Message: "x and y must be between 0 and 1 (normalized page position)",
			}
		}
		if opts.Scale <= 0 || opts.Scale > 1 || math.IsNaN(opts.Scale) {
			return &PageOpError{
				Code:    ErrorCodeStampPositionInvalid,
				Message: "scale must be greater than 0 and at most 1 (fraction of the page width)",
			}
		}
	}

	return nil
}

func validateStampFormat(format string) *PageOpError {
	if format == "" {
		return &PageOpError{Code: ErrorCodeStampFormatInvalid, Message: "textFormat is required"}
	}
	if len(format) > StampMaxTextLength {
		return &PageOpError{
			Code:    ErrorCodeStampFormatInvalid,
			Message: fmt.Sprintf("textFormat must be at most %d characters", StampMaxTextLength),
		}
	}
	// Only the two documented placeholders expand; anything else is literal
	// text, which lets a user print a fixed label on every selected page.
	remainder := strings.ReplaceAll(format, "%p", "")
	remainder = strings.ReplaceAll(remainder, "%P", "")
	if strings.Contains(remainder, "%") {
		return &PageOpError{
			Code:    ErrorCodeStampFormatInvalid,
			Message: "textFormat supports %p (page number) and %P (page count); remove the other percent tokens",
		}
	}

	return nil
}

func validateStampNumber(number int) *PageOpError {
	if number < StampMinStartNumber || number > StampMaxStartNumber {
		return &PageOpError{
			Code:    ErrorCodeStampNumberInvalid,
			Message: fmt.Sprintf("startNumber must be between %d and %d", StampMinStartNumber, StampMaxStartNumber),
			Details: map[string]any{"startNumber": number},
		}
	}

	return nil
}

func validateStampRotation(rotation float64) *PageOpError {
	if rotation < -180 || rotation > 180 || math.IsNaN(rotation) {
		return &PageOpError{
			Code:    ErrorCodeStampRotationInvalid,
			Message: "rotation must be between -180 and 180 degrees",
			Details: map[string]any{"rotation": rotation},
		}
	}

	return nil
}

func validateStampImage(path string) *PageOpError {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image was not found: %s", filepath.Base(path))}
		}
		return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image is not accessible: %s", filepath.Base(path)), Cause: err}
	}
	if info.IsDir() {
		return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image is a folder: %s", filepath.Base(path))}
	}
	if info.Size() > StampMaxImageBytes {
		return &PageOpError{
			Code:    ErrorCodeStampImageTooLarge,
			Message: fmt.Sprintf("stamp image must be at most %d MB", StampMaxImageBytes>>20),
			Details: map[string]any{"sizeBytes": info.Size(), "limitBytes": StampMaxImageBytes},
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return &PageOpError{
			Code:    ErrorCodeStampImageInvalid,
			Message: "stamp image must be a PNG or JPEG file",
		}
	}
}

// ValidateStampPageSelection validates the selection against a known page
// count. A non-positive pageCount defers the bounds check to execution.
func ValidateStampPageSelection(pageSelection string, pageCount int) *PageOpError {
	if pageCount < 1 {
		return nil
	}

	_, _, selectionErr := resolvePageSelection(pageSelection, pageCount, ErrorCodeStampPageSelectionBad)
	if selectionErr != nil {
		return selectionErr
	}

	return nil
}

// Stamp applies one stamp request and returns the number of stamped pages so a
// Bates sequence can continue in the next input. firstNumber is the number for
// the first selected page in Bates mode; pageNumbers uses opts.StartNumber.
func Stamp(ctx context.Context, inputPath, outputPath string, opts StampOptions, firstNumber int) (int, *PageOpError) {
	if err := ctx.Err(); err != nil {
		return 0, pageOpCanceled("stamp canceled", err)
	}

	if optionErr := ValidateStampOptions(opts); optionErr != nil {
		return 0, optionErr
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return 0, countErr
	}
	if pageCount > StampMaxPageCount {
		return 0, &PageOpError{
			Code:    ErrorCodeStampPageLimit,
			Message: fmt.Sprintf("%s has %d pages; stamping is limited to %d pages", filepath.Base(inputPath), pageCount, StampMaxPageCount),
			Details: map[string]any{"pageCount": pageCount, "limit": StampMaxPageCount},
		}
	}

	if selectionErr := ValidateStampPageSelection(opts.PageSelection, pageCount); selectionErr != nil {
		return 0, selectionErr
	}

	pages, pageErr := stampSelectedPages(opts.PageSelection, pageCount)
	if pageErr != nil {
		return 0, pageErr
	}

	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return 0, outputErr
	}

	inputDigest, digestErr := pdfContentDigest(ctx, inputPath)
	if digestErr != nil {
		return 0, mapStampInputReadError(inputPath, digestErr)
	}

	if err := applyStamp(ctx, inputPath, outputPath, opts, firstNumber, pages, pageCount); err != nil {
		return 0, err
	}

	outputDigest, digestErr := pdfContentDigest(ctx, outputPath)
	if digestErr != nil {
		_ = os.Remove(outputPath)
		return 0, &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: fmt.Sprintf("the stamped content stream could not be read back: %s", filepath.Base(outputPath)),
			Cause:   digestErr,
		}
	}
	if outputDigest == inputDigest {
		_ = os.Remove(outputPath)
		return 0, &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: "the stamped PDF content stream did not change",
		}
	}
	if verifyErr := verifyStampGeometry(ctx, inputPath, outputPath, pageCount); verifyErr != nil {
		_ = os.Remove(outputPath)
		return 0, verifyErr
	}

	return len(pages), nil
}

func applyStamp(ctx context.Context, inputPath, outputPath string, opts StampOptions, firstNumber int, pages []int, pageCount int) *PageOpError {
	conf := newPDFCPUConfig()

	if opts.Mode == StampModeWatermark && opts.Repeat {
		sliceMap, buildErr := stampRepeatedWatermarks(ctx, inputPath, opts, pages, pageCount)
		if buildErr != nil {
			return buildErr
		}
		if err := api.AddWatermarksSliceMapFile(pdfCPUContext(ctx), inputPath, outputPath, sliceMap, conf); err != nil {
			return mapStampExecutionError(inputPath, err)
		}
		return nil
	}

	watermarks, buildErr := stampWatermarkMap(ctx, inputPath, opts, firstNumber, pages, pageCount)
	if buildErr != nil {
		return buildErr
	}
	if err := api.AddWatermarksMapFile(pdfCPUContext(ctx), inputPath, outputPath, watermarks, conf); err != nil {
		return mapStampExecutionError(inputPath, err)
	}

	return nil
}

func mapStampInputReadError(inputPath string, err error) *PageOpError {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "password") || strings.Contains(message, "encrypt") || strings.Contains(message, "protected") {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeStampVerifyFailed,
		Message: fmt.Sprintf("the input content stream could not be read: %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

func mapStampExecutionError(inputPath string, err error) *PageOpError {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "password") || strings.Contains(message, "encrypt") || strings.Contains(message, "protected") {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeStampFailed,
		Message: fmt.Sprintf("failed to stamp %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

// stampWatermarkMap builds one watermark per selected page. pdfcpu applies the
// map in one pass and requires every entry to agree on placement and opacity.
func stampWatermarkMap(ctx context.Context, inputPath string, opts StampOptions, firstNumber int, pages []int, pageCount int) (map[int]*model.Watermark, *PageOpError) {
	if opts.Mode == StampModeImageStamp {
		return stampImageMap(ctx, inputPath, opts, pages)
	}

	var imageData []byte
	if opts.ImagePath != "" {
		data, readErr := os.ReadFile(opts.ImagePath)
		if readErr != nil {
			return nil, &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image could not be read: %s", filepath.Base(opts.ImagePath)), Cause: readErr}
		}
		imageData = data
	}

	fillColor, _ := color.ParseColor(opts.Color)
	anchor, _ := types.ParseAnchor(opts.Anchor)
	result := make(map[int]*model.Watermark, len(pages))
	sequence := firstNumber
	if sequence < 1 {
		sequence = opts.StartNumber
	}

	for index, page := range pages {
		number := opts.StartNumber + index
		if opts.Mode == StampModeBates {
			number = sequence + index
		}
		var wm *model.Watermark
		switch opts.Mode {
		case StampModePageNumbers:
			wm = stampTextWatermark(stampPageNumberText(opts.TextFormat, number, pageCount), anchor, fillColor, opts)
		case StampModeBates:
			wm = stampTextWatermark(stampBatesText(opts, number), anchor, fillColor, opts)
		case StampModeWatermark:
			if len(imageData) > 0 {
				wm = stampImageWatermark(imageData, opts)
			} else {
				wm = stampBigTextWatermark(opts)
			}
		}
		result[page] = wm
	}

	return result, nil
}

func stampTextWatermark(text string, anchor types.Anchor, fillColor color.SimpleColor, opts StampOptions) *model.Watermark {
	wm := model.DefaultWatermarkConfig()
	wm.Mode = model.WMText
	wm.TextString = text
	wm.Pos = anchor
	wm.FontSize = opts.FontSize
	wm.FillColor = fillColor
	wm.Color = fillColor
	wm.Opacity = opts.Opacity
	wm.OnTop = opts.OnTop
	// Absolute scale 1 keeps FontSize meaningful. The relative default would
	// blow a short page number up to half the page height.
	wm.ScaleAbs = true
	wm.Scale = 1
	wm.Diagonal = model.NoDiagonal
	wm.Rotation = 0
	wm.UserRotOrDiagonal = true
	wm.InpUnit = types.POINTS
	wm.Dx, wm.Dy = stampAnchorOffsets(anchor, opts.Margin)

	return wm
}

func stampBigTextWatermark(opts StampOptions) *model.Watermark {
	wm := model.DefaultWatermarkConfig()
	wm.Mode = model.WMText
	wm.TextString = opts.Text
	wm.Pos = types.Center
	wm.FontSize = opts.FontSize
	fillColor, _ := color.ParseColor(opts.Color)
	wm.FillColor = fillColor
	wm.Color = fillColor
	wm.Opacity = opts.Opacity
	wm.OnTop = opts.OnTop
	wm.ScaleAbs = false
	wm.Scale = 0.5
	if opts.Diagonal {
		wm.Diagonal = model.DiagonalLLToUR
		wm.Rotation = 0
	} else {
		wm.Diagonal = model.NoDiagonal
		wm.Rotation = opts.Rotation
	}
	wm.UserRotOrDiagonal = true
	wm.InpUnit = types.POINTS

	return wm
}

func stampImageWatermark(imageData []byte, opts StampOptions) *model.Watermark {
	wm := model.DefaultWatermarkConfig()
	wm.Mode = model.WMImage
	wm.Image = bytes.NewReader(imageData)
	wm.Pos = types.Center
	wm.Opacity = opts.Opacity
	wm.OnTop = opts.OnTop
	wm.ScaleAbs = false
	wm.Scale = 0.5
	if opts.Diagonal {
		wm.Diagonal = model.DiagonalLLToUR
		wm.Rotation = 0
	} else {
		wm.Diagonal = model.NoDiagonal
		wm.Rotation = opts.Rotation
	}
	wm.UserRotOrDiagonal = true
	wm.InpUnit = types.POINTS

	return wm
}

func stampImageMap(ctx context.Context, inputPath string, opts StampOptions, pages []int) (map[int]*model.Watermark, *PageOpError) {
	data, readErr := os.ReadFile(opts.ImagePath)
	if readErr != nil {
		return nil, &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image could not be read: %s", filepath.Base(opts.ImagePath)), Cause: readErr}
	}

	dims, dimErr := api.PageDimsFile(pdfCPUContext(ctx), inputPath)
	if dimErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeStampFailed,
			Message: fmt.Sprintf("the page dimensions of %s could not be read", filepath.Base(inputPath)),
			Cause:   dimErr,
		}
	}

	result := make(map[int]*model.Watermark, len(pages))
	for _, page := range pages {
		if page < 1 || page > len(dims) {
			return nil, &PageOpError{
				Code:    ErrorCodeStampPageSelectionBounds,
				Message: fmt.Sprintf("page %d is outside the document", page),
			}
		}
		dim := dims[page-1]
		wm := model.DefaultWatermarkConfig()
		wm.Mode = model.WMImage
		wm.Image = bytes.NewReader(data)
		wm.Pos = types.BottomLeft
		wm.Opacity = opts.Opacity
		wm.OnTop = true
		wm.ScaleAbs = false
		wm.Scale = opts.Scale
		wm.Diagonal = model.NoDiagonal
		wm.Rotation = 0
		wm.UserRotOrDiagonal = true
		wm.InpUnit = types.POINTS
		wm.Dx = opts.X * dim.Width
		wm.Dy = opts.Y * dim.Height
		result[page] = wm
	}

	return result, nil
}

func stampRepeatedWatermarks(ctx context.Context, inputPath string, opts StampOptions, pages []int, pageCount int) (map[int][]*model.Watermark, *PageOpError) {
	// The 3x3 grid is positioned from each page's real dimensions.
	_ = pageCount
	dims, dimErr := api.PageDimsFile(pdfCPUContext(ctx), inputPath)
	if dimErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeStampFailed,
			Message: fmt.Sprintf("the page dimensions of %s could not be read", filepath.Base(inputPath)),
			Cause:   dimErr,
		}
	}
	fillColor, _ := color.ParseColor(opts.Color)
	result := make(map[int][]*model.Watermark, len(pages))
	for _, page := range pages {
		if page < 1 || page > len(dims) {
			return nil, &PageOpError{
				Code:    ErrorCodeStampPageSelectionBounds,
				Message: fmt.Sprintf("page %d is outside the document", page),
			}
		}
		dim := dims[page-1]
		copies := make([]*model.Watermark, 0, 9)
		for row := 0; row < 3; row++ {
			for col := 0; col < 3; col++ {
				wm := model.DefaultWatermarkConfig()
				wm.Mode = model.WMText
				wm.TextString = opts.Text
				wm.Pos = types.BottomLeft
				wm.FontSize = opts.FontSize
				wm.FillColor = fillColor
				wm.Color = fillColor
				wm.Opacity = opts.Opacity
				wm.OnTop = opts.OnTop
				wm.ScaleAbs = true
				wm.Scale = 1
				wm.Diagonal = model.NoDiagonal
				wm.Rotation = 0
				wm.UserRotOrDiagonal = true
				wm.InpUnit = types.POINTS
				wm.Dx = (float64(col) + 0.5) / 3 * dim.Width
				wm.Dy = (float64(row) + 0.5) / 3 * dim.Height
				copies = append(copies, wm)
			}
		}
		result[page] = copies
	}

	return result, nil
}

// stampAnchorOffsets moves the mark inward from the page edge by the margin.
func stampAnchorOffsets(anchor types.Anchor, margin float64) (float64, float64) {
	if margin <= 0 {
		return 0, 0
	}

	var dx, dy float64
	switch anchor {
	case types.TopLeft, types.Left, types.BottomLeft:
		dx = margin
	case types.TopCenter, types.Center, types.BottomCenter:
		dx = 0
	case types.TopRight, types.Right, types.BottomRight:
		dx = -margin
	}
	switch anchor {
	case types.TopLeft, types.TopCenter, types.TopRight:
		dy = -margin
	case types.Left, types.Center, types.Right:
		dy = 0
	case types.BottomLeft, types.BottomCenter, types.BottomRight:
		dy = margin
	}

	return dx, dy
}

func stampSelectedPages(pageSelection string, pageCount int) ([]int, *PageOpError) {
	_, ranges, selectionErr := resolvePageSelection(pageSelection, pageCount, ErrorCodeStampPageSelectionBad)
	if selectionErr != nil {
		return nil, selectionErr
	}

	if len(ranges) == 0 {
		pages := make([]int, 0, pageCount)
		for page := 1; page <= pageCount; page++ {
			pages = append(pages, page)
		}
		return pages, nil
	}

	pages := make([]int, 0, pageCount)
	for _, r := range ranges {
		for page := r.Start; page <= r.End; page++ {
			pages = append(pages, page)
		}
	}

	return pages, nil
}

func stampPageNumberText(format string, number, pageCount int) string {
	text := strings.ReplaceAll(format, "%p", strconv.Itoa(number))
	return strings.ReplaceAll(text, "%P", strconv.Itoa(pageCount))
}

func stampBatesText(opts StampOptions, number int) string {
	padded := strconv.Itoa(number)
	if len(padded) < opts.Padding {
		padded = strings.Repeat("0", opts.Padding-len(padded)) + padded
	}

	var builder strings.Builder
	if opts.Prefix != "" {
		builder.WriteString(opts.Prefix)
		builder.WriteString(opts.Separator)
	}
	builder.WriteString(padded)
	if opts.Suffix != "" {
		builder.WriteString(opts.Separator)
		builder.WriteString(opts.Suffix)
	}

	return builder.String()
}

func verifyStampGeometry(ctx context.Context, inputPath, outputPath string, wantPages int) *PageOpError {
	gotPages, err := api.PageCountFile(pdfCPUContext(ctx), outputPath)
	if err != nil {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: fmt.Sprintf("the output PDF could not be read back: %s", filepath.Base(outputPath)), Cause: err}
	}
	if gotPages != wantPages {
		return &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: fmt.Sprintf("the output has %d page(s); expected %d", gotPages, wantPages),
			Details: map[string]any{"expected": wantPages, "actual": gotPages},
		}
	}

	inputDims, inputErr := api.PageDimsFile(pdfCPUContext(ctx), inputPath)
	if inputErr != nil {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: "the input page dimensions could not be read back", Cause: inputErr}
	}
	outputDims, outputErr := api.PageDimsFile(pdfCPUContext(ctx), outputPath)
	if outputErr != nil {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: "the output page dimensions could not be read back", Cause: outputErr}
	}
	if len(inputDims) != len(outputDims) {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: "the output page count changed"}
	}
	for index := range inputDims {
		if math.Abs(inputDims[index].Width-outputDims[index].Width) > 0.01 ||
			math.Abs(inputDims[index].Height-outputDims[index].Height) > 0.01 {
			return &PageOpError{
				Code: ErrorCodeStampVerifyFailed,
				Message: fmt.Sprintf("page %d changed size (%0.1fx%0.1f to %0.1fx%0.1f)", index+1,
					inputDims[index].Width, inputDims[index].Height, outputDims[index].Width, outputDims[index].Height),
				Details: map[string]any{"page": index + 1},
			}
		}
	}

	return nil
}

// pdfContentDigest hashes the extracted page content streams. It produces the
// structural change proof the stamp verification reports: page count and
// dimensions stay fixed, content changes.
func pdfContentDigest(ctx context.Context, path string) (string, error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".fileforge-content-")
	if err != nil {
		return "", err
	}
	defer func() {
		_ = os.RemoveAll(dir)
	}()

	if err := api.ExtractContentFile(pdfCPUContext(ctx), path, dir, nil, nil); err != nil {
		return "", err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no content streams were extracted")
	}
	sort.Strings(names)

	hash := sha256.New()
	for _, name := range names {
		data, readErr := os.ReadFile(filepath.Join(dir, name))
		if readErr != nil {
			return "", readErr
		}
		_, _ = fmt.Fprintf(hash, "%s:%d:", name, len(data))
		_, _ = hash.Write(data)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}
