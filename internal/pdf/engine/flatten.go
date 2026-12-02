package engine

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/platform/execx"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// PDF flatten. Two honest operations:
//
//   - lock: pdfcpu LockFormFields marks every AcroForm field read-only. The
//     fields stay interactive containers; they just cannot be edited.
//   - annotations: Ghostscript runs the page through pdfwrite with
//     -dPreserveAnnots=false. Ghostscript's documentation says this inserts all
//     annotations into the page content stream instead of preserving them;
//     Link and Widget annotations are not preserved as annotations at all.
//     The result is a visual/print flatten: the marks are page content and the
//     annotation objects are gone. It is not an AcroForm "flatten" in the
//     Acrobat sense because pdfcpu has no such operation (issue #1321).
//
// both runs lock first, then the Ghostscript pass. The final document has no
// interactive fields and no annotation objects.

const (
	FlattenModeLock        = "lock"
	FlattenModeAnnotations = "annotations"
	FlattenModeBoth        = "both"

	FlattenMethodLock            = "lock"
	FlattenMethodGhostscript     = "ghostscript"
	FlattenMethodLockThenFlatten = "lock+ghostscript"
	FlattenMaxPageCount          = 2000
)

const (
	ErrorCodeFlattenModeInvalid        = "PDF_FLATTEN_MODE_INVALID"
	ErrorCodeFlattenPageLimit          = "PDF_FLATTEN_PAGE_LIMIT"
	ErrorCodeFlattenGhostscriptMissing = "PDF_FLATTEN_GHOSTSCRIPT_MISSING"
	ErrorCodeFlattenFailed             = "PDF_FLATTEN_FAILED"
	ErrorCodeFlattenVerifyFailed       = "PDF_FLATTEN_VERIFY_FAILED"
	ErrorCodeFlattenMissingResult      = "PDF_FLATTEN_EXECUTION_MISSING_RESULT"
)

// FlattenOptions is one validated flatten request.
type FlattenOptions struct {
	Mode string
}

// FlattenOutcome reports what the output actually contains.
type FlattenOutcome struct {
	PageCount       int
	AnnotationCount int
	FieldCount      int
	Method          string
	Visual          bool
	// ContentDigestChanged reports whether the page content streams changed.
	// A visual flatten must change them; lock does not have to.
	ContentDigestChanged bool
}

// ValidateFlattenOptions checks the mode without touching a file.
func ValidateFlattenOptions(opts FlattenOptions) *PageOpError {
	switch opts.Mode {
	case FlattenModeLock, FlattenModeAnnotations, FlattenModeBoth:
		return nil
	default:
		return &PageOpError{
			Code:    ErrorCodeFlattenModeInvalid,
			Message: "mode must be lock, annotations or both",
		}
	}
}

// FlattenGhostscriptRunner runs the pdfwrite flatten pass. It is a package
// variable so tests can replace the external binary with a deterministic stub.
var FlattenGhostscriptRunner = runGhostscriptFlatten

func runGhostscriptFlatten(ctx context.Context, inputPath, outputPath string) error {
	binaryPath, found := ResolveGhostscriptPath()
	if !found {
		return fmt.Errorf("ghostscript binary not found (tried %s)", strings.Join(GhostscriptBinaryNames, ", "))
	}

	command := execx.CommandContext(
		ctx,
		binaryPath,
		"-sDEVICE=pdfwrite",
		"-dCompatibilityLevel=1.7",
		"-dNOPAUSE",
		"-dQUIET",
		"-dBATCH",
		"-dSAFER",
		"-dAutoRotatePages=/None",
		"-dPreserveAnnots=false",
		"-sOutputFile="+outputPath,
		inputPath,
	)
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			return fmt.Errorf("ghostscript flatten failed: %w", err)
		}
		return fmt.Errorf("ghostscript flatten failed: %w: %s", err, message)
	}

	return nil
}

// FlattenPDF writes the requested flattening of inputPath to outputPath.
func FlattenPDF(ctx context.Context, inputPath, outputPath string, opts FlattenOptions) (FlattenOutcome, *PageOpError) {
	outcome := FlattenOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("flatten canceled", err)
	}
	if optionErr := ValidateFlattenOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return outcome, countErr
	}
	if pageCount > FlattenMaxPageCount {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenPageLimit,
			Message: fmt.Sprintf("%s has %d pages; flatten is limited to %d pages", filepath.Base(inputPath), pageCount, FlattenMaxPageCount),
			Details: map[string]any{"pageCount": pageCount, "limit": FlattenMaxPageCount},
		}
	}

	if opts.Mode == FlattenModeLock {
		return flattenByLock(ctx, inputPath, outputPath, pageCount)
	}

	if !GhostscriptLookPath() {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenGhostscriptMissing,
			Message: "Ghostscript is required to flatten annotations; install ghostscript and try again",
		}
	}

	source := inputPath
	cleanup := func() {}
	if opts.Mode == FlattenModeBoth {
		if fields, fieldErr := ListFormFields(ctx, inputPath); fieldErr == nil && len(fields) > 0 {
			lockedPath, tempErr := temporaryPDFPath(outputPath)
			if tempErr != nil {
				return outcome, tempErr
			}
			if _, lockErr := LockFormFields(ctx, inputPath, lockedPath); lockErr != nil {
				_ = os.Remove(lockedPath)
				return outcome, lockErr
			}
			source = lockedPath
			cleanup = func() { _ = os.Remove(lockedPath) }
		}
	}
	defer cleanup()

	if err := FlattenGhostscriptRunner(ctx, source, outputPath); err != nil {
		_ = os.Remove(outputPath)
		if strings.Contains(strings.ToLower(err.Error()), "ghostscript binary not found") {
			return outcome, &PageOpError{
				Code:    ErrorCodeFlattenGhostscriptMissing,
				Message: "Ghostscript is required to flatten annotations; install ghostscript and try again",
				Cause:   err,
			}
		}
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenFailed,
			Message: fmt.Sprintf("failed to flatten %s with Ghostscript", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	verified, verifyErr := verifyFlattenOutput(ctx, inputPath, outputPath, pageCount, true)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}

	outcome = verified.FlattenOutcome
	if opts.Mode == FlattenModeBoth {
		outcome.Method = FlattenMethodLockThenFlatten
	} else {
		outcome.Method = FlattenMethodGhostscript
	}
	outcome.Visual = true

	return outcome, nil
}

func flattenByLock(ctx context.Context, inputPath, outputPath string, pageCount int) (FlattenOutcome, *PageOpError) {
	outcome := FlattenOutcome{}

	fields, listErr := ListFormFields(ctx, inputPath)
	if listErr != nil {
		return outcome, listErr
	}
	if _, lockErr := LockFormFields(ctx, inputPath, outputPath); lockErr != nil {
		return outcome, lockErr
	}

	verified, verifyErr := verifyFlattenOutput(ctx, inputPath, outputPath, pageCount, false)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}
	for _, field := range verified.Fields {
		if !field.ReadOnly {
			_ = os.Remove(outputPath)
			return outcome, &PageOpError{
				Code:    ErrorCodeFlattenVerifyFailed,
				Message: fmt.Sprintf("field %q is still editable after the lock pass", field.Name),
			}
		}
	}

	outcome = verified.FlattenOutcome
	outcome.Method = FlattenMethodLock
	outcome.Visual = false
	if len(fields) != verified.FieldCount {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the lock pass changed the number of fields",
			Details: map[string]any{"expected": len(fields), "actual": verified.FieldCount},
		}
	}

	return outcome, nil
}

type flattenVerification struct {
	FlattenOutcome
	Fields []FormField
}

func verifyFlattenOutput(ctx context.Context, inputPath, outputPath string, wantPages int, expectNoAnnotations bool) (flattenVerification, *PageOpError) {
	verified := flattenVerification{}

	gotPages, pageErr := api.PageCountFile(pdfCPUContext(ctx), outputPath)
	if pageErr != nil || gotPages != wantPages {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the flattened output has %d pages; expected %d", gotPages, wantPages),
			Cause:   pageErr,
			Details: map[string]any{"expected": wantPages, "actual": gotPages},
		}
	}
	verified.PageCount = gotPages

	inputDims, inputErr := api.PageDimsFile(pdfCPUContext(ctx), inputPath)
	outputDims, outputErr := api.PageDimsFile(pdfCPUContext(ctx), outputPath)
	if inputErr != nil || outputErr != nil {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the page dimensions could not be read back",
			Cause:   inputErr,
		}
	}
	if len(inputDims) != len(outputDims) {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the flattened output changed the page count",
		}
	}
	for index := range inputDims {
		if math.Abs(inputDims[index].Width-outputDims[index].Width) > 0.01 ||
			math.Abs(inputDims[index].Height-outputDims[index].Height) > 0.01 {
			return verified, &PageOpError{
				Code: ErrorCodeFlattenVerifyFailed,
				Message: fmt.Sprintf("page %d changed size (%0.1fx%0.1f to %0.1fx%0.1f)", index+1,
					inputDims[index].Width, inputDims[index].Height, outputDims[index].Width, outputDims[index].Height),
				Details: map[string]any{"page": index + 1},
			}
		}
	}

	inputDigest, inputDigestErr := pdfContentDigest(ctx, inputPath)
	outputDigest, outputDigestErr := pdfContentDigest(ctx, outputPath)
	if inputDigestErr == nil && outputDigestErr == nil {
		verified.ContentDigestChanged = inputDigest != outputDigest
		if expectNoAnnotations && inputDigest == outputDigest {
			return verified, &PageOpError{
				Code:    ErrorCodeFlattenVerifyFailed,
				Message: "the visual flatten did not change the page content",
			}
		}
	}

	annotations, annotErr := countPDFAnnotations(ctx, outputPath)
	if annotErr != nil {
		return verified, annotErr
	}
	verified.AnnotationCount = annotations
	if expectNoAnnotations && annotations != 0 {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the flattened output still has %d annotation objects", annotations),
			Details: map[string]any{"annotationCount": annotations},
		}
	}

	fields, fieldErr := ListFormFields(ctx, outputPath)
	if fieldErr == nil {
		verified.FieldCount = len(fields)
		verified.Fields = fields
	} else if fieldErr.Code == ErrorCodeFormsNoFields {
		verified.FieldCount = 0
	} else {
		return verified, fieldErr
	}

	return verified, nil
}

func countPDFAnnotations(ctx context.Context, path string) (int, *PageOpError) {
	file, err := os.Open(path)
	if err != nil {
		return 0, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the output PDF is not accessible: %s", filepath.Base(path)),
			Cause:   err,
		}
	}
	defer func() { _ = file.Close() }()

	annotations, annotErr := api.Annotations(pdfCPUContext(ctx), file, nil, newPDFCPUConfig())
	if annotErr != nil {
		return 0, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the annotations of %s could not be read back", filepath.Base(path)),
			Cause:   annotErr,
		}
	}

	count := 0
	for _, pageAnnots := range annotations {
		for _, annot := range pageAnnots {
			if annot.IndRefs != nil {
				count += len(*annot.IndRefs)
			}
		}
	}

	return count, nil
}

func temporaryPDFPath(outputPath string) (string, *PageOpError) {
	file, err := os.CreateTemp(filepath.Dir(outputPath), ".fileforge-flatten-*.pdf")
	if err != nil {
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("a temporary file could not be created next to %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("a temporary file could not be created next to %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	// pdfcpu validates its output does not exist; CreateTemp already created it.
	if err := os.Remove(path); err != nil {
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: "a temporary file could not be prepared",
			Cause:   err,
		}
	}

	return path, nil
}
