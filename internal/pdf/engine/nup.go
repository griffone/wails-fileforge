package engine

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PDF n-up and booklet imposition. The engine wraps pdfcpu's NUpFile and
// BookletFile, validates the supported grid/paper set and re-reads the output
// to prove the page count and page size before reporting success.

const (
	NUpOrientationPortrait  = "portrait"
	NUpOrientationLandscape = "landscape"

	NUpBindingLong  = "long"
	NUpBindingShort = "short"

	NUpMinPerSheet = 2
	NUpMaxPerSheet = 16
	NUpPageLimit   = 2000

	ErrorCodeNUpFailed             = "PDF_NUP_FAILED"
	ErrorCodeNUpPerSheetInvalid    = "PDF_NUP_PER_SHEET_INVALID"
	ErrorCodeNUpPaperInvalid       = "PDF_NUP_PAPER_INVALID"
	ErrorCodeNUpOrientationInvalid = "PDF_NUP_ORIENTATION_INVALID"
	ErrorCodeNUpBindingInvalid     = "PDF_NUP_BINDING_INVALID"
	ErrorCodeNUpPageLimit          = "PDF_NUP_PAGE_LIMIT"
	ErrorCodeNUpVerifyFailed       = "PDF_NUP_VERIFY_FAILED"
	ErrorCodeNUpMissingResult      = "PDF_NUP_EXECUTION_MISSING_RESULT"
)

// NUpPerSheetValues is the supported grid size set. Booklet imposition uses the
// subset pdfcpu supports for a folded signature.
var NUpPerSheetValues = []int{2, 4, 6, 8, 9, 16}

// NUpBookletPerSheetValues is the booklet subset.
var NUpBookletPerSheetValues = []int{2, 4, 6, 8}

// NUpPaperValues is the standard paper set; custom sizes are out of scope so
// the verification can compare against a known dimension.
var NUpPaperValues = []string{"A4", "Letter", "A3", "A5"}

// NUpOptions is the validated option surface for one imposition run.
type NUpOptions struct {
	PerSheet    int
	Paper       string
	Orientation string
	Border      bool
	Booklet     bool
	Binding     string
}

// ValidateNUpOptions checks the supported grid, paper, orientation and binding.
func ValidateNUpOptions(opts NUpOptions) *PageOpError {
	if !intMember(opts.PerSheet, NUpPerSheetValues) {
		return &PageOpError{
			Code:    ErrorCodeNUpPerSheetInvalid,
			Message: fmt.Sprintf("perSheet must be one of %s", intList(NUpPerSheetValues)),
			Details: map[string]any{"perSheet": opts.PerSheet},
		}
	}
	if opts.Booklet && !intMember(opts.PerSheet, NUpBookletPerSheetValues) {
		return &PageOpError{
			Code:    ErrorCodeNUpPerSheetInvalid,
			Message: fmt.Sprintf("booklet perSheet must be one of %s", intList(NUpBookletPerSheetValues)),
			Details: map[string]any{"perSheet": opts.PerSheet},
		}
	}
	paper := normalizePaperName(opts.Paper)
	if paper == "" {
		return &PageOpError{
			Code:    ErrorCodeNUpPaperInvalid,
			Message: fmt.Sprintf("paper must be one of %s", strings.Join(NUpPaperValues, ", ")),
			Details: map[string]any{"paper": opts.Paper},
		}
	}
	orientation := strings.ToLower(strings.TrimSpace(opts.Orientation))
	if orientation != NUpOrientationPortrait && orientation != NUpOrientationLandscape {
		return &PageOpError{
			Code:    ErrorCodeNUpOrientationInvalid,
			Message: "orientation must be portrait or landscape",
			Details: map[string]any{"orientation": opts.Orientation},
		}
	}
	binding := strings.ToLower(strings.TrimSpace(opts.Binding))
	if binding == "" {
		binding = NUpBindingLong
	}
	if binding != NUpBindingLong && binding != NUpBindingShort {
		return &PageOpError{
			Code:    ErrorCodeNUpBindingInvalid,
			Message: "binding must be long or short",
			Details: map[string]any{"binding": opts.Binding},
		}
	}

	return nil
}

// NUpExpectedPageCount reports the output page count for a source page count.
// A booklet spends both sides of every sheet, so it doubles the sheet count.
func NUpExpectedPageCount(pageCount, perSheet int, booklet bool) int {
	if pageCount < 1 || perSheet < 1 {
		return 0
	}
	if booklet {
		return 2 * int(math.Ceil(float64(pageCount)/float64(2*perSheet)))
	}

	return int(math.Ceil(float64(pageCount) / float64(perSheet)))
}

// NUpPaperDimensions returns the point dimensions of paper in the requested
// orientation.
func NUpPaperDimensions(paper, orientation string) (float64, float64, bool) {
	dim := types.PaperSize[normalizePaperName(paper)]
	if dim == nil {
		return 0, 0, false
	}
	width, height := dim.Width, dim.Height
	if strings.ToLower(strings.TrimSpace(orientation)) == NUpOrientationLandscape {
		width, height = height, width
	}

	return width, height, true
}

// NUp validates the request, imposes the pages and verifies the output.
func NUp(ctx context.Context, inputPath, outputPath string, opts NUpOptions) *PageOpError {
	if err := ctx.Err(); err != nil {
		return pageOpCanceled("n-up canceled", err)
	}

	if optionErr := ValidateNUpOptions(opts); optionErr != nil {
		return optionErr
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return countErr
	}
	if pageCount > NUpPageLimit {
		return &PageOpError{
			Code:    ErrorCodeNUpPageLimit,
			Message: fmt.Sprintf("%s has %d pages; n-up is limited to %d pages", filepath.Base(inputPath), pageCount, NUpPageLimit),
			Details: map[string]any{"pageCount": pageCount, "limit": NUpPageLimit},
		}
	}

	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outputErr
	}

	conf := newPDFCPUConfig()
	pageSize := orientPaperName(opts.Paper, opts.Orientation)
	desc := "papersize:" + pageSize

	var runErr error
	if opts.Booklet {
		nup, buildErr := api.PDFBookletConfig(opts.PerSheet, desc, conf)
		if buildErr != nil {
			return &PageOpError{Code: ErrorCodeNUpFailed, Message: "the booklet configuration was rejected", Cause: buildErr}
		}
		// Booklets use fold/cut guides; grid mode uses cell borders.
		nup.BookletGuides = opts.Border
		if strings.ToLower(strings.TrimSpace(opts.Binding)) == NUpBindingShort {
			nup.BookletBinding = model.ShortEdge
		} else {
			nup.BookletBinding = model.LongEdge
		}
		runErr = api.BookletFile(pdfCPUContext(ctx), []string{inputPath}, outputPath, nil, nup, conf)
	} else {
		nup, buildErr := api.PDFNUpConfig(opts.PerSheet, desc, conf)
		if buildErr != nil {
			return &PageOpError{Code: ErrorCodeNUpFailed, Message: "the n-up configuration was rejected", Cause: buildErr}
		}
		nup.Border = opts.Border
		runErr = api.NUpFile(pdfCPUContext(ctx), []string{inputPath}, outputPath, nil, nup, conf)
	}
	if runErr != nil {
		return mapNUpExecutionError(inputPath, runErr)
	}

	if verifyErr := verifyNUpOutput(ctx, outputPath, pageCount, opts); verifyErr != nil {
		_ = os.Remove(outputPath)
		return verifyErr
	}

	return nil
}

func mapNUpExecutionError(inputPath string, err error) *PageOpError {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "password") || strings.Contains(message, "encrypt") || strings.Contains(message, "protected") {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeNUpFailed,
		Message: fmt.Sprintf("failed to impose %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

func verifyNUpOutput(ctx context.Context, outputPath string, sourcePages int, opts NUpOptions) *PageOpError {
	wantPages := NUpExpectedPageCount(sourcePages, opts.PerSheet, opts.Booklet)
	gotPages, err := api.PageCountFile(pdfCPUContext(ctx), outputPath)
	if err != nil {
		return &PageOpError{Code: ErrorCodeNUpVerifyFailed, Message: fmt.Sprintf("the output PDF could not be read back: %s", filepath.Base(outputPath)), Cause: err}
	}
	if gotPages != wantPages {
		return &PageOpError{
			Code:    ErrorCodeNUpVerifyFailed,
			Message: fmt.Sprintf("the output has %d page(s); expected %d", gotPages, wantPages),
			Details: map[string]any{"expected": wantPages, "actual": gotPages, "sourcePages": sourcePages},
		}
	}

	wantWidth, wantHeight, ok := NUpPaperDimensions(opts.Paper, opts.Orientation)
	if !ok {
		return &PageOpError{Code: ErrorCodeNUpPaperInvalid, Message: fmt.Sprintf("paper %q is not supported", opts.Paper)}
	}
	dims, dimErr := api.PageDimsFile(pdfCPUContext(ctx), outputPath)
	if dimErr != nil {
		return &PageOpError{Code: ErrorCodeNUpVerifyFailed, Message: "the output page dimensions could not be read back", Cause: dimErr}
	}
	if len(dims) != gotPages {
		return &PageOpError{Code: ErrorCodeNUpVerifyFailed, Message: "the output page dimensions are incomplete"}
	}
	for index, dim := range dims {
		if math.Abs(dim.Width-wantWidth) > 0.01 || math.Abs(dim.Height-wantHeight) > 0.01 {
			return &PageOpError{
				Code:    ErrorCodeNUpVerifyFailed,
				Message: fmt.Sprintf("page %d is %0.0fx%0.0f points; expected %0.0fx%0.0f", index+1, dim.Width, dim.Height, wantWidth, wantHeight),
				Details: map[string]any{"page": index + 1},
			}
		}
	}

	return nil
}

func normalizePaperName(paper string) string {
	trimmed := strings.TrimSpace(paper)
	for _, candidate := range NUpPaperValues {
		if strings.EqualFold(trimmed, candidate) {
			return candidate
		}
	}

	return ""
}

func orientPaperName(paper, orientation string) string {
	name := normalizePaperName(paper)
	if strings.ToLower(strings.TrimSpace(orientation)) == NUpOrientationLandscape {
		return name + "L"
	}

	return name + "P"
}

func intMember(value int, values []int) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}

	return false
}

func intList(values []int) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = fmt.Sprint(value)
	}

	return strings.Join(parts, ", ")
}
