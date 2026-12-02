package image

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/h2non/bimg"
)

// Batch resize. libvips is reached through bimg, whose Process call already
// implements shrink-on-load for JPEG and WebP (libjpeg DCT scaling / WebP
// scaled decode) whenever the reduction factor is at least 2. bimg does not
// bind vips_thumbnail, so Process with explicit dimensions is the closest call
// available without a new dependency; the plan computes every target size, so
// the encoder is only ever asked for a size the plan already promised.

const (
	ResizeModeLongestEdge = "longestEdge"
	ResizeModeExact       = "exact"
	ResizeModePercent     = "percent"

	ResizeFitContain = "contain"
	ResizeFitCover   = "cover"
	ResizeFitStretch = "stretch"

	ResizeFormatKeep = "keep"
	ResizeFormatPNG  = "png"
	ResizeFormatJPEG = "jpeg"
	ResizeFormatWebP = "webp"
	ResizeFormatAVIF = "avif"

	ResizeMetadataStrip    = "strip"
	ResizeMetadataPreserve = "preserve"

	// ResizeMaxSide and ResizeMaxPixels are the product limits (D7). They are
	// enforced on the planned output, not on the source: libvips streams large
	// inputs, but an oversized output is an out-of-memory and disk hazard.
	ResizeMaxSide        = 20000
	ResizeMaxPixels      = int64(100_000_000)
	ResizeMinLongestEdge = 16
	ResizeMaxLongestEdge = 20000
	ResizeMinPercent     = 1
	ResizeMaxPercent     = 400
	ResizeMinQuality     = 1
	ResizeMaxQuality     = 100
	ResizeDefaultQuality = 82

	ResizeDefaultLongestEdge = 1920
	ResizeDefaultPercent     = 50

	// ErrorCodeResize* are the stable detail codes of the resize tool.
	ErrorCodeResizeModeInvalid      = "IMAGE_RESIZE_MODE_INVALID"
	ErrorCodeResizeLongestEdgeBad   = "IMAGE_RESIZE_LONGEST_EDGE_INVALID"
	ErrorCodeResizeWidthBad         = "IMAGE_RESIZE_WIDTH_INVALID"
	ErrorCodeResizeHeightBad        = "IMAGE_RESIZE_HEIGHT_INVALID"
	ErrorCodeResizePercentBad       = "IMAGE_RESIZE_PERCENT_INVALID"
	ErrorCodeResizeFitInvalid       = "IMAGE_RESIZE_FIT_INVALID"
	ErrorCodeResizeFormatInvalid    = "IMAGE_RESIZE_FORMAT_INVALID"
	ErrorCodeResizeQualityInvalid   = "IMAGE_RESIZE_QUALITY_INVALID"
	ErrorCodeResizeMetadataInvalid  = "IMAGE_RESIZE_METADATA_INVALID"
	ErrorCodeResizeOptionInvalid    = "IMAGE_RESIZE_OPTION_INVALID"
	ErrorCodeResizeInputRequired    = "IMAGE_RESIZE_INPUT_REQUIRED"
	ErrorCodeResizeInputNotFound    = "IMAGE_RESIZE_INPUT_NOT_FOUND"
	ErrorCodeResizeInputUnsupported = "IMAGE_RESIZE_INPUT_UNSUPPORTED"
	ErrorCodeResizeInputLimit       = "IMAGE_RESIZE_INPUT_LIMIT"
	ErrorCodeResizeSideLimit        = "IMAGE_RESIZE_SIDE_LIMIT"
	ErrorCodeResizePixelLimit       = "IMAGE_RESIZE_PIXEL_LIMIT"
	ErrorCodeResizeOutputDirInvalid = "IMAGE_RESIZE_OUTPUT_DIR_INVALID"
	ErrorCodeResizeExecution        = "IMAGE_RESIZE_EXECUTION"
	ErrorCodeResizeCancelled        = "IMAGE_RESIZE_CANCELLED"
	ErrorCodeResizeVerifyFailed     = "IMAGE_RESIZE_VERIFY_FAILED"
	ErrorCodeResizePlanMismatch     = "IMAGE_RESIZE_PLAN_MISMATCH"

	resizeAxisWidth  = "width"
	resizeAxisHeight = "height"
	resizeAxisBoth   = "both"
)

// bimg guards vips_extract_area (used by the cover crop) at 16383 px. The
// contract allows a 20000 px side, so the guard is raised once to that cap.
var resizeMaxSizeOnce sync.Once

func ensureResizeMaxSize() {
	resizeMaxSizeOnce.Do(func() {
		_ = bimg.SetMaxsize(ResizeMaxSide)
	})
}

// ResizeOptions is one normalized resize request.
type ResizeOptions struct {
	Mode          string
	LongestEdge   int
	Width         int
	Height        int
	Percent       int
	Fit           string
	AllowUpscale  bool
	Format        string
	Quality       int
	AVIFQuality   int
	AVIFSpeed     int
	StripMetadata bool
}

// ResizePlan is the resolved operation for one image: the exact output size,
// whether the pixels are resampled at all, and the encoder axis that produces
// that size without a second rounding error.
type ResizePlan struct {
	SourceWidth  int
	SourceHeight int
	Width        int
	Height       int
	Resample     bool
	Upscale      bool
	OutputFormat string
	Axis         string
}

// ResizeError is a typed resize failure with a stable code.
type ResizeError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *ResizeError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *ResizeError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func resizeError(code, message string, details map[string]any) *ResizeError {
	return &ResizeError{Code: code, Message: message, Details: details}
}

func cancelledResizeError(cause error) *ResizeError {
	message := "Resize was cancelled."
	if cause != nil {
		message = fmt.Sprintf("Resize was cancelled: %v", cause)
	}

	return &ResizeError{Code: ErrorCodeResizeCancelled, Message: message, Cause: cause}
}

// NormalizeResizeOptions applies the documented defaults and validates the
// option ranges. A malformed option is rejected instead of being replaced.
func NormalizeResizeOptions(options ResizeOptions) (ResizeOptions, *ResizeError) {
	normalized := ResizeOptions{
		Mode:          strings.TrimSpace(options.Mode),
		LongestEdge:   options.LongestEdge,
		Width:         options.Width,
		Height:        options.Height,
		Percent:       options.Percent,
		Fit:           strings.ToLower(strings.TrimSpace(options.Fit)),
		AllowUpscale:  options.AllowUpscale,
		Format:        normalizeFormatName(options.Format),
		Quality:       options.Quality,
		AVIFQuality:   options.AVIFQuality,
		AVIFSpeed:     options.AVIFSpeed,
		StripMetadata: options.StripMetadata,
	}

	if normalized.Mode == "" {
		normalized.Mode = ResizeModeLongestEdge
	}
	switch normalized.Mode {
	case ResizeModeLongestEdge, ResizeModeExact, ResizeModePercent:
	default:
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeModeInvalid,
			"mode must be longestEdge, exact or percent",
			map[string]any{"mode": options.Mode},
		)
	}

	if normalized.Fit == "" {
		normalized.Fit = ResizeFitContain
	}
	switch normalized.Fit {
	case ResizeFitContain, ResizeFitCover, ResizeFitStretch:
	default:
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeFitInvalid,
			"fit must be contain, cover or stretch",
			map[string]any{"fit": options.Fit},
		)
	}

	if normalized.Format == "" {
		normalized.Format = ResizeFormatKeep
	}
	switch normalized.Format {
	case ResizeFormatKeep, ResizeFormatPNG, ResizeFormatJPEG, ResizeFormatWebP, ResizeFormatAVIF:
	case "heic", "heif":
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeFormatInvalid,
			"HEIC/HEIF output is not available: it is decode-only and no HEVC encoder is bundled",
			map[string]any{"format": options.Format},
		)
	default:
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeFormatInvalid,
			"format must be keep, png, jpeg, webp or avif",
			map[string]any{"format": options.Format},
		)
	}

	if normalized.Quality == 0 {
		normalized.Quality = ResizeDefaultQuality
	}
	if normalized.Quality < ResizeMinQuality || normalized.Quality > ResizeMaxQuality {
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeQualityInvalid,
			fmt.Sprintf("quality must be between %d and %d", ResizeMinQuality, ResizeMaxQuality),
			map[string]any{"quality": options.Quality},
		)
	}
	if normalized.AVIFQuality < AVIFMinQuality || normalized.AVIFQuality > AVIFMaxQuality {
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeQualityInvalid,
			fmt.Sprintf("avifQuality must be between %d and %d", AVIFMinQuality, AVIFMaxQuality),
			map[string]any{"avifQuality": options.AVIFQuality},
		)
	}
	if normalized.AVIFSpeed < AVIFMinSpeed || normalized.AVIFSpeed > AVIFMaxSpeed {
		return ResizeOptions{}, resizeError(
			ErrorCodeResizeQualityInvalid,
			fmt.Sprintf("avifSpeed must be between %d and %d", AVIFMinSpeed, AVIFMaxSpeed),
			map[string]any{"avifSpeed": options.AVIFSpeed},
		)
	}

	switch normalized.Mode {
	case ResizeModeLongestEdge:
		if normalized.LongestEdge == 0 {
			normalized.LongestEdge = ResizeDefaultLongestEdge
		}
		if normalized.LongestEdge < ResizeMinLongestEdge || normalized.LongestEdge > ResizeMaxLongestEdge {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizeLongestEdgeBad,
				fmt.Sprintf("longestEdge must be between %d and %d", ResizeMinLongestEdge, ResizeMaxLongestEdge),
				map[string]any{"longestEdge": options.LongestEdge},
			)
		}
	case ResizeModePercent:
		if normalized.Percent == 0 {
			normalized.Percent = ResizeDefaultPercent
		}
		if normalized.Percent < ResizeMinPercent || normalized.Percent > ResizeMaxPercent {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizePercentBad,
				fmt.Sprintf("percent must be between %d and %d", ResizeMinPercent, ResizeMaxPercent),
				map[string]any{"percent": options.Percent},
			)
		}
	case ResizeModeExact:
		if normalized.Width <= 0 {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizeWidthBad,
				"width is required for exact resizing",
				map[string]any{"width": options.Width},
			)
		}
		if normalized.Height <= 0 {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizeHeightBad,
				"height is required for exact resizing",
				map[string]any{"height": options.Height},
			)
		}
		if normalized.Width > ResizeMaxSide {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizeSideLimit,
				fmt.Sprintf("width must be at most %d pixels", ResizeMaxSide),
				map[string]any{"width": normalized.Width, "limit": ResizeMaxSide},
			)
		}
		if normalized.Height > ResizeMaxSide {
			return ResizeOptions{}, resizeError(
				ErrorCodeResizeSideLimit,
				fmt.Sprintf("height must be at most %d pixels", ResizeMaxSide),
				map[string]any{"height": normalized.Height, "limit": ResizeMaxSide},
			)
		}
	}

	return normalized, nil
}

// ResizeDimensions computes the planned output size for one source image. It
// never touches the filesystem.
func ResizeDimensions(sourceWidth, sourceHeight int, options ResizeOptions) (ResizePlan, *ResizeError) {
	if sourceWidth < 1 || sourceHeight < 1 {
		return ResizePlan{}, resizeError(
			ErrorCodeResizeExecution,
			"the image has no readable dimensions",
			map[string]any{"width": sourceWidth, "height": sourceHeight},
		)
	}

	plan := ResizePlan{
		SourceWidth:  sourceWidth,
		SourceHeight: sourceHeight,
		Width:        sourceWidth,
		Height:       sourceHeight,
		OutputFormat: options.Format,
	}

	switch options.Mode {
	case ResizeModeLongestEdge:
		longest := maxInt(sourceWidth, sourceHeight)
		if !options.AllowUpscale && options.LongestEdge >= longest {
			break
		}
		scale := float64(options.LongestEdge) / float64(longest)
		plan.Width, plan.Height = resizeScaledDimensions(sourceWidth, sourceHeight, scale)
		if sourceWidth >= sourceHeight {
			plan.Axis = resizeAxisWidth
		} else {
			plan.Axis = resizeAxisHeight
		}

	case ResizeModePercent:
		if !options.AllowUpscale && options.Percent > 100 {
			break
		}
		scale := float64(options.Percent) / 100
		plan.Width, plan.Height = resizeScaledDimensions(sourceWidth, sourceHeight, scale)
		if sourceWidth >= sourceHeight {
			plan.Axis = resizeAxisWidth
		} else {
			plan.Axis = resizeAxisHeight
		}

	case ResizeModeExact:
		widthScale := float64(options.Width) / float64(sourceWidth)
		heightScale := float64(options.Height) / float64(sourceHeight)

		switch options.Fit {
		case ResizeFitContain:
			scale := math.Min(widthScale, heightScale)
			if !options.AllowUpscale && scale > 1 {
				break
			}
			plan.Width, plan.Height = resizeScaledDimensions(sourceWidth, sourceHeight, scale)
			if widthScale <= heightScale {
				plan.Axis = resizeAxisWidth
			} else {
				plan.Axis = resizeAxisHeight
			}
		case ResizeFitCover:
			scale := math.Max(widthScale, heightScale)
			if !options.AllowUpscale && scale > 1 {
				break
			}
			plan.Width, plan.Height = options.Width, options.Height
			plan.Axis = resizeAxisBoth
		case ResizeFitStretch:
			if !options.AllowUpscale && (options.Width > sourceWidth || options.Height > sourceHeight) {
				break
			}
			plan.Width, plan.Height = options.Width, options.Height
			plan.Axis = resizeAxisBoth
		}
	}

	plan.Upscale = plan.Width > sourceWidth || plan.Height > sourceHeight
	// Same size means no reason to resample, even when upscaling is allowed:
	// the passthrough keeps the original bytes and metadata.
	plan.Resample = plan.Width != sourceWidth || plan.Height != sourceHeight

	if plan.Width > ResizeMaxSide || plan.Height > ResizeMaxSide {
		return ResizePlan{}, resizeError(
			ErrorCodeResizeSideLimit,
			fmt.Sprintf("the resized image would be %dx%d; the maximum side is %d pixels", plan.Width, plan.Height, ResizeMaxSide),
			map[string]any{"width": plan.Width, "height": plan.Height, "limit": ResizeMaxSide},
		)
	}
	if int64(plan.Width)*int64(plan.Height) > ResizeMaxPixels {
		return ResizePlan{}, resizeError(
			ErrorCodeResizePixelLimit,
			fmt.Sprintf("the resized image would be %d megapixels; the maximum is %d megapixels", int64(plan.Width)*int64(plan.Height)/1_000_000, ResizeMaxPixels/1_000_000),
			map[string]any{"width": plan.Width, "height": plan.Height, "pixels": int64(plan.Width) * int64(plan.Height), "limit": ResizeMaxPixels},
		)
	}

	return plan, nil
}

// ResolveResizeOutputFormat maps "keep" to the source format and reports when an
// input format cannot be written and PNG is used instead.
func ResolveResizeOutputFormat(sourceFormat, requested string) (string, bool, *ResizeError) {
	format := normalizeFormatName(requested)
	if format == "" || format == ResizeFormatKeep {
		source := normalizeFormatName(sourceFormat)
		if source == "" || !resizeCanSave(source) {
			return ResizeFormatPNG, true, nil
		}
		return source, false, nil
	}

	switch format {
	case ResizeFormatPNG, ResizeFormatJPEG, ResizeFormatWebP, ResizeFormatAVIF:
	case "heic", "heif":
		return "", false, resizeError(
			ErrorCodeResizeFormatInvalid,
			"HEIC/HEIF output is not available: it is decode-only and no HEVC encoder is bundled",
			map[string]any{"format": requested},
		)
	default:
		return "", false, resizeError(
			ErrorCodeResizeFormatInvalid,
			"format must be keep, png, jpeg, webp or avif",
			map[string]any{"format": requested},
		)
	}
	if supportErr := CheckOutputFormatSupport(format); supportErr != nil {
		return "", false, resizeError(ErrorCodeResizeFormatInvalid, supportErr.Message, supportErr.Details)
	}
	if !resizeCanSave(format) {
		return "", false, resizeError(
			ErrorCodeResizeFormatInvalid,
			fmt.Sprintf("this libvips build cannot write %s", format),
			map[string]any{"format": format},
		)
	}

	return format, false, nil
}

func resizeCanSave(format string) bool {
	if normalizeFormatName(format) == ResizeFormatAVIF {
		return CanWriteAVIF()
	}
	imageType := mapFormatToImageType(format)
	if imageType == bimg.UNKNOWN {
		return false
	}

	return bimg.IsTypeSupportedSave(imageType)
}

// ResizeExtension is the file extension used for an output format.
func ResizeExtension(format string) string {
	if normalizeFormatName(format) == ResizeFormatJPEG {
		return "jpg"
	}

	return normalizeFormatName(format)
}

// ResizeImageToPath resizes inputPath into outputPath exactly as plan promises.
// A plan that resolves to no resample copies the bytes untouched when the
// format is unchanged, so nothing is upscaled or re-encoded by accident.
func ResizeImageToPath(ctx context.Context, inputPath, outputPath string, plan ResizePlan, options ResizeOptions) *ResizeError {
	if ctx != nil {
		select {
		case <-ctx.Done():
			return cancelledResizeError(ctx.Err())
		default:
		}
	}

	input, readErr := os.ReadFile(inputPath)
	if readErr != nil {
		return &ResizeError{
			Code:    ErrorCodeResizeExecution,
			Message: fmt.Sprintf("Could not read %s.", baseName(inputPath)),
			Cause:   readErr,
		}
	}
	if ctx != nil {
		select {
		case <-ctx.Done():
			return cancelledResizeError(ctx.Err())
		default:
		}
	}

	sourceFormat := normalizeFormatName(bimg.DetermineImageTypeName(input))
	copied := false
	var output []byte

	switch {
	case !plan.Resample && plan.OutputFormat == sourceFormat:
		// Passthrough: the plan promised no resize, so the file is copied
		// byte-for-byte. No re-encode, no quality loss, metadata untouched.
		output = input
		copied = true
	case !plan.Resample:
		encoded, encodeErr := resizeEncode(input, plan, options, false)
		if encodeErr != nil {
			return encodeErr
		}
		output = encoded
	default:
		encoded, encodeErr := resizeEncode(input, plan, options, true)
		if encodeErr != nil {
			return encodeErr
		}
		output = encoded
	}

	if ctx != nil {
		select {
		case <-ctx.Done():
			return cancelledResizeError(ctx.Err())
		default:
		}
	}

	if dir := filepath.Dir(strings.TrimSpace(outputPath)); dir != "" && dir != "." {
		if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
			return &ResizeError{
				Code:    ErrorCodeResizeOutputDirInvalid,
				Message: fmt.Sprintf("The output folder cannot be created: %s", dir),
				Details: map[string]any{"outputDir": dir},
				Cause:   mkErr,
			}
		}
	}

	if writeErr := os.WriteFile(outputPath, output, DefaultFilePermissions); writeErr != nil {
		return &ResizeError{
			Code:    ErrorCodeResizeExecution,
			Message: fmt.Sprintf("Could not write %s.", baseName(outputPath)),
			Cause:   writeErr,
		}
	}

	return verifyResizeOutput(outputPath, plan, copied)
}

// resizeEncode performs the single libvips operation the plan resolved. The
// aspect-preserving modes pass one axis so the encoder scales uniformly; cover
// passes the box and crops, stretch passes the box and forces it.
func resizeEncode(input []byte, plan ResizePlan, options ResizeOptions, resize bool) ([]byte, *ResizeError) {
	ensureResizeMaxSize()

	imageType := mapFormatToImageType(plan.OutputFormat)
	bimgOptions := bimg.Options{
		Type:          imageType,
		Quality:       options.Quality,
		StripMetadata: options.StripMetadata,
		Enlarge:       options.AllowUpscale,
	}
	if imageType == bimg.JPEG {
		bimgOptions.Interlace = true
	}
	if imageType == bimg.PNG {
		bimgOptions.Compression = 9
	}
	if imageType == bimg.AVIF {
		bimgOptions.Quality = options.AVIFQuality
		if bimgOptions.Quality < AVIFMinEncodeQuality {
			// bimg treats Quality 0 as "unset" and substitutes its default.
			bimgOptions.Quality = AVIFMinEncodeQuality
		}
		bimgOptions.Speed = options.AVIFSpeed
	}

	if resize {
		switch plan.Axis {
		case resizeAxisWidth:
			bimgOptions.Width = plan.Width
			bimgOptions.Force = true
		case resizeAxisHeight:
			bimgOptions.Height = plan.Height
			bimgOptions.Force = true
		default:
			bimgOptions.Width = plan.Width
			bimgOptions.Height = plan.Height
			if options.Mode == ResizeModeExact && options.Fit == ResizeFitCover {
				bimgOptions.Crop = true
				bimgOptions.Gravity = bimg.GravityCentre
			} else {
				bimgOptions.Force = true
			}
		}
	}

	output, err := bimg.NewImage(input).Process(bimgOptions)
	if err != nil {
		return nil, &ResizeError{
			Code:    ErrorCodeResizeExecution,
			Message: "Could not resize the image.",
			Cause:   err,
		}
	}

	return output, nil
}

// verifyResizeOutput reads the written file back and proves the pixel size is
// the planned one. A copied original keeps its EXIF orientation, so its stored
// axes are compared after applying the tag; a re-encoded image was written with
// the planned axes as-is.
func verifyResizeOutput(outputPath string, plan ResizePlan, copied bool) *ResizeError {
	data, readErr := os.ReadFile(outputPath)
	if readErr != nil {
		return &ResizeError{
			Code:    ErrorCodeResizeVerifyFailed,
			Message: fmt.Sprintf("%s could not be read back.", baseName(outputPath)),
			Details: map[string]any{"outputPath": outputPath},
			Cause:   readErr,
		}
	}

	metadata, metaErr := bimg.Metadata(data)
	if metaErr != nil || metadata.Size.Width < 1 || metadata.Size.Height < 1 {
		return &ResizeError{
			Code:    ErrorCodeResizeVerifyFailed,
			Message: fmt.Sprintf("%s is not a readable image.", baseName(outputPath)),
			Details: map[string]any{"outputPath": outputPath},
			Cause:   metaErr,
		}
	}

	width, height := metadata.Size.Width, metadata.Size.Height
	if copied {
		orientation := metadata.Orientation
		if orientation == 0 {
			orientation = metadata.EXIF.Orientation
		}
		if orientation >= 5 && orientation <= 8 {
			width, height = height, width
		}
	}

	if resizeAbs(width-plan.Width) > 1 || resizeAbs(height-plan.Height) > 1 {
		return &ResizeError{
			Code:    ErrorCodeResizeVerifyFailed,
			Message: fmt.Sprintf("%s is %dx%d, but %dx%d was planned.", baseName(outputPath), width, height, plan.Width, plan.Height),
			Details: map[string]any{
				"outputPath":     outputPath,
				"expectedWidth":  plan.Width,
				"expectedHeight": plan.Height,
				"actualWidth":    width,
				"actualHeight":   height,
			},
		}
	}

	return nil
}

func resizeAbs(value int) int {
	if value < 0 {
		return -value
	}

	return value
}

func resizeScaledDimensions(width, height int, scale float64) (int, int) {
	scaledWidth := maxInt(1, int(math.Round(float64(width)*scale)))
	scaledHeight := maxInt(1, int(math.Round(float64(height)*scale)))

	return scaledWidth, scaledHeight
}

func baseName(path string) string {
	return filepath.Base(strings.TrimSpace(path))
}
