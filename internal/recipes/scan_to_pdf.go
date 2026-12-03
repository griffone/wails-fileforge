package recipes

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/tools"
	"fileforge-desktop/internal/verify"
)

const (
	// RecipeIDScanToPDF is the curated outcome "Scan to PDF".
	RecipeIDScanToPDF = "recipe.scan_to_pdf"

	scanToPDFStepImages = "images"
	scanToPDFStepOCR    = "ocr"
	scanToPDFStepVerify = "verify"

	scanToPDFStepIndexImages = 0
	scanToPDFStepIndexOCR    = 1
	scanToPDFStepIndexVerify = 2
	scanToPDFStepCount       = 3

	scanToPDFOutputSuffix   = "_scan"
	scanToPDFFallbackStem   = "scan"
	scanToPDFIntermediate   = "scan.pdf"
	scanToPDFTempPattern    = "fileforge-scan-*"
	scanToPDFPageCountCheck = "scan_page_count"

	scanToPDFOptionPageSize    = "pageSize"
	scanToPDFOptionOrientation = "orientation"
	scanToPDFOptionLanguage    = "language"

	scanToPDFPageA4     = "a4"
	scanToPDFPageLetter = "letter"
	scanToPDFPageA5     = "a5"

	scanToPDFOrientationAuto      = "auto"
	scanToPDFOrientationPortrait  = "portrait"
	scanToPDFOrientationLandscape = "landscape"
)

// scanToPDFResolution is the recipe-owned plan: the source images, the
// intermediate PDF in the workspace and the final searchable PDF.
type scanToPDFResolution struct {
	Inputs      []string
	OutputDir   string
	SourcePath  string
	PDFPath     string
	Language    string
	PageSize    string
	Orientation string
	PageCount   int
	Warnings    []string
}

func scanToPDFRecipe() models.Recipe {
	return models.Recipe{
		ID:               RecipeIDScanToPDF,
		Name:             "Scan to PDF",
		Description:      "Turn a set of scanned images into one searchable PDF, with every image on its own page.",
		Category:         "documents",
		InputKind:        "image",
		AcceptExtensions: []string{"png", "jpg", "jpeg", "tif", "tiff"},
		MaxInputs:        0,
		Highlights:       []string{"Images to one PDF", "Local OCR", "Page count verified"},
		Steps: []models.RecipeStep{
			{
				ID:     scanToPDFStepImages,
				Name:   "Combine the scans",
				ToolID: pdf.ToolIDPDFImages,
				Detail: "One image per page at the chosen page size",
			},
			{
				ID:     scanToPDFStepOCR,
				Name:   "Make it searchable",
				ToolID: pdf.ToolIDPDFOCR,
				Detail: "Rasterize and recognize text locally",
			},
			{
				ID:     scanToPDFStepVerify,
				Name:   "Verify page count",
				Detail: "One page per source image",
			},
		},
		OptionSchema: scanToPDFOptionSchema(),
		Duplicable:   true,
	}
}

func scanToPDFOptionSchema() []models.RecipeOptionField {
	return []models.RecipeOptionField{
		{
			Key:     scanToPDFOptionPageSize,
			Label:   "Page size",
			Kind:    models.RecipeOptionEnum,
			Default: scanToPDFPageA4,
			Values: []models.RecipeOptionChoice{
				{Value: scanToPDFPageA4, Label: "A4 (default)"},
				{Value: scanToPDFPageLetter, Label: "US Letter"},
				{Value: scanToPDFPageA5, Label: "A5"},
			},
			Help: "Every scan is fitted onto one page of this size; the image keeps its aspect ratio.",
		},
		{
			Key:     scanToPDFOptionOrientation,
			Label:   "Orientation",
			Kind:    models.RecipeOptionEnum,
			Default: scanToPDFOrientationAuto,
			Values: []models.RecipeOptionChoice{
				{Value: scanToPDFOrientationAuto, Label: "Match the first scan"},
				{Value: scanToPDFOrientationPortrait, Label: "Portrait"},
				{Value: scanToPDFOrientationLandscape, Label: "Landscape"},
			},
			Help: "Auto uses the wider side of the first image to pick portrait or landscape.",
		},
		{
			Key:     scanToPDFOptionLanguage,
			Label:   "OCR language",
			Kind:    models.RecipeOptionText,
			Default: "",
			Help:    "Leave empty to use the installed default (recommended language).",
		},
	}
}

// resolveScanToPDF validates the images, the OCR runtime and the options, and
// resolves the collision-safe destination. The intermediate PDF lives in the
// run workspace and never appears in the plan.
func (s *Service) resolveScanToPDF(recipe *models.Recipe, req models.RecipeRequest) (*resolvedRecipe, *models.JobError) {
	inputs, inputErr := validateScanToPDFInputs(req.InputPaths)
	if inputErr != nil {
		return nil, inputErr
	}
	sourcePath := inputs[0]

	outputDir, dirErr := resolveRecipeOutputDir(req.OutputDir, sourcePath)
	if dirErr != nil {
		return nil, dirErr
	}

	capabilities, capsErr := s.scanToPDFCapabilities()
	if capsErr != nil {
		return nil, capsErr
	}

	language, languageErr := cleanScanLanguageOption(req.Options, capabilities)
	if languageErr != nil {
		return nil, languageErr
	}

	pageSize, pageSizeErr := scanToPDFEnumOption(req.Options, scanToPDFOptionPageSize, scanToPDFPageA4, []string{scanToPDFPageA4, scanToPDFPageLetter, scanToPDFPageA5})
	if pageSizeErr != nil {
		return nil, pageSizeErr
	}
	orientation, orientationErr := scanToPDFEnumOption(req.Options, scanToPDFOptionOrientation, scanToPDFOrientationAuto, []string{scanToPDFOrientationAuto, scanToPDFOrientationPortrait, scanToPDFOrientationLandscape})
	if orientationErr != nil {
		return nil, orientationErr
	}
	if orientation == scanToPDFOrientationAuto {
		orientation = scanToPDFAutoOrientation(sourcePath)
	}

	stem := scanToPDFOutputStem(sourcePath)
	used := make(map[string]struct{}, 2)
	outputplan.MarkUsed(used, sourcePath)

	pdfPath, adjusted := outputplan.UniqueFilePath(outputDir, stem+scanToPDFOutputSuffix, "pdf", used)
	warnings := make([]string, 0, 3)
	if adjusted {
		warnings = append(warnings, fmt.Sprintf(
			"%s already exists. Saving as %s.",
			stem+scanToPDFOutputSuffix+".pdf",
			filepath.Base(pdfPath),
		))
	}
	warnings = append(warnings, "Every image becomes one page; pages are rasterized and the text layer is added by local OCR.")
	if language != "eng" && language != "spa" {
		warnings = append(warnings, fmt.Sprintf(
			"Installed OCR language is %s; install eng/spa language data for better accuracy.",
			language,
		))
	}
	if !capabilities.PDFToText {
		warnings = append(warnings, "pdftotext is not available; the searchable text layer cannot be extracted for verification.")
	}

	return &resolvedRecipe{
		Recipe:         recipe,
		Inputs:         inputs,
		OutputDir:      outputDir,
		PlannedOutputs: []models.PlannedOutput{{InputPath: sourcePath, OutputPath: pdfPath, OutputKind: "file", OutputCount: 1}},
		PlanMessage:    fmt.Sprintf("Ready to combine %d %s into one searchable PDF.", len(inputs), pluralizeScanPage(len(inputs))),
		ScanToPDF: &scanToPDFResolution{
			Inputs:      inputs,
			OutputDir:   outputDir,
			SourcePath:  sourcePath,
			PDFPath:     pdfPath,
			Language:    language,
			PageSize:    pageSize,
			Orientation: orientation,
			PageCount:   len(inputs),
			Warnings:    warnings,
		},
		Warnings: warnings,
	}, nil
}

func validateScanToPDFInputs(rawInputs []string) ([]string, *models.JobError) {
	if len(rawInputs) == 0 {
		return nil, newRecipeError("RECIPE_INVALID_INPUT", "Choose at least one scanned image for Scan to PDF.", nil)
	}

	inputs := make([]string, 0, len(rawInputs))
	seen := make(map[string]struct{}, len(rawInputs))
	for _, rawInput := range rawInputs {
		inputPath := strings.TrimSpace(rawInput)
		if inputPath == "" {
			return nil, newRecipeError("RECIPE_INVALID_INPUT", "Every input must be an image file path.", nil)
		}
		if !supportsScanToPDFExtension(inputPath) {
			return nil, newRecipeError(
				"RECIPE_SCAN_UNSUPPORTED_IMAGE",
				fmt.Sprintf("Only .png, .jpg, .jpeg, .tif and .tiff scans are supported: %s", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		info, err := os.Stat(inputPath)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, newRecipeError(
					"RECIPE_INPUT_MISSING",
					fmt.Sprintf("Scan was not found: %s", filepath.Base(inputPath)),
					map[string]any{"inputPath": inputPath},
				)
			}

			return nil, newRecipeError(
				"RECIPE_INVALID_INPUT",
				fmt.Sprintf("Scan is not accessible: %s", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}
		if !info.Mode().IsRegular() {
			return nil, newRecipeError(
				"RECIPE_INVALID_INPUT",
				fmt.Sprintf("Input is not a regular file: %s", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		key := canonicalInputKey(inputPath)
		if _, exists := seen[key]; exists {
			return nil, newRecipeError(
				"RECIPE_INVALID_INPUT",
				fmt.Sprintf("%s was selected twice. Remove the duplicate.", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}
		seen[key] = struct{}{}
		inputs = append(inputs, inputPath)
	}

	return inputs, nil
}

func supportsScanToPDFExtension(inputPath string) bool {
	switch strings.ToLower(filepath.Ext(inputPath)) {
	case ".png", ".jpg", ".jpeg", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

// scanToPDFCapabilities asks the OCR tool for its runtime state. A missing
// tesseract or pdftoppm is reported as RUNTIME_DEP_MISSING so the UI can send
// the user to the installer instead of failing mid-run.
func (s *Service) scanToPDFCapabilities() (engine.OCRCapabilities, *models.JobError) {
	tool, jobErr := s.toolFor(pdf.ToolIDPDFOCR)
	if jobErr != nil {
		return engine.OCRCapabilities{}, jobErr
	}

	provider, ok := tool.(ocrCapabilityProvider)
	if !ok {
		return engine.OCRCapabilities{}, newRecipeError(
			"RECIPE_TOOL_DEPENDENCY_MISSING",
			fmt.Sprintf("Tool '%s' cannot report its OCR capabilities.", pdf.ToolIDPDFOCR),
			map[string]any{"toolId": pdf.ToolIDPDFOCR},
		)
	}

	capabilities := provider.OCRCapabilities(context.Background())
	if !capabilities.Available() {
		return engine.OCRCapabilities{}, models.NewJobError(
			models.ErrorCodeRuntimeDepMissing,
			"RECIPE_OCR_RUNTIME_UNAVAILABLE",
			pdf.OCRUnavailableReason(capabilities),
			map[string]any{
				"pdftoppm":  capabilities.PDFToPPM,
				"tesseract": capabilities.Tesseract,
				"languages": capabilities.Languages,
			},
		)
	}

	return capabilities, nil
}

// scanToPDFEnumOption reads one enum option, defaulting when absent or null.
func scanToPDFEnumOption(options map[string]any, key, fallback string, allowed []string) (string, *models.JobError) {
	if options != nil {
		if raw, exists := options[key]; exists && raw != nil {
			value, ok := raw.(string)
			if !ok {
				return "", newRecipeError(
					"RECIPE_OPTION_INVALID_VALUE",
					fmt.Sprintf("Option '%s' must be one of: %s.", key, strings.Join(allowed, ", ")),
					map[string]any{"option": key},
				)
			}
			value = strings.TrimSpace(value)
			for _, candidate := range allowed {
				if value == candidate {
					return value, nil
				}
			}

			return "", newRecipeError(
				"RECIPE_OPTION_INVALID_VALUE",
				fmt.Sprintf("Option '%s' must be one of: %s.", key, strings.Join(allowed, ", ")),
				map[string]any{"option": key, "value": value},
			)
		}
	}

	return fallback, nil
}

// scanToPDFAutoOrientation uses the wider side of the first scan. An unreadable
// size falls back to portrait, the conservative office default.
func scanToPDFAutoOrientation(sourcePath string) string {
	info := inspect.InspectFile(sourcePath)
	if info.Width > info.Height && info.Width > 0 {
		return scanToPDFOrientationLandscape
	}

	return scanToPDFOrientationPortrait
}

func scanToPDFOutputStem(sourcePath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath)))
	if stem == "" {
		stem = scanToPDFFallbackStem
	}

	return stem
}

func pluralizeScanPage(count int) string {
	if count == 1 {
		return "scan"
	}

	return "scans"
}

func pluralizeScanToPDFPage(count int) string {
	if count == 1 {
		return "page"
	}

	return "pages"
}

func (s *Service) executeScanToPDF(ctx context.Context, tracked *recipeJob, resolved *resolvedRecipe) {
	scan := resolved.ScanToPDF
	if scan == nil || len(resolved.Recipe.Steps) != scanToPDFStepCount {
		s.failJob(tracked, newRecipeError("RECIPE_INVALID_DEFINITION", "The Scan to PDF recipe definition is invalid.", nil))
		return
	}
	if ctx.Err() != nil {
		s.cancelJob(tracked)
		return
	}

	imagesStep := resolved.Recipe.Steps[scanToPDFStepIndexImages]
	ocrStep := resolved.Recipe.Steps[scanToPDFStepIndexOCR]
	verifyStep := resolved.Recipe.Steps[scanToPDFStepIndexVerify]

	tracked.begin(1)
	s.emitProgress(tracked, models.JobStatusRunning, imagesStep.Name, "starting", fmt.Sprintf("Starting %s.", resolved.Recipe.Name), 5)

	tempDir, tempErr := s.tempDir()
	if tempErr != nil {
		s.failJob(tracked, newRecipeError(
			"RECIPE_TEMP_WORKSPACE_FAILED",
			fmt.Sprintf("Could not create the recipe workspace: %v", tempErr),
			nil,
		))
		return
	}
	s.setWorkspace(tracked, tempDir)
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	intermediatePath := filepath.Join(tempDir, scanToPDFIntermediate)
	created := make([]string, 0, 1)

	if _, statErr := os.Stat(scan.PDFPath); statErr == nil {
		s.failJob(tracked, newRecipeError(
			"RECIPE_OUTPUT_EXISTS",
			fmt.Sprintf("%s already exists. Choose another output folder.", filepath.Base(scan.PDFPath)),
			map[string]any{"outputPath": scan.PDFPath},
		))
		return
	} else if !os.IsNotExist(statErr) {
		s.failJob(tracked, newRecipeError(
			"RECIPE_STEP_FAILED",
			fmt.Sprintf("%s cannot be accessed.", filepath.Base(scan.PDFPath)),
			map[string]any{"outputPath": scan.PDFPath},
		))
		return
	}
	created = append(created, scan.PDFPath)

	// Step 1: combine every scan into one PDF, one image per page.
	imagesMessage, jobErr := s.runScanToPDFImagesStep(ctx, tracked, scan, imagesStep, intermediatePath)
	if jobErr != nil {
		removeCreatedFiles(created)
		if isCancellation(ctx, jobErr) {
			s.cancelJob(tracked)
			return
		}
		tracked.setStep(scanToPDFStepIndexImages, failedRecipeStep(imagesStep, jobErr))
		s.failJob(tracked, jobErr)
		return
	}

	s.emitProgress(tracked, models.JobStatusRunning, imagesStep.Name, "combined", imagesMessage, 45)

	if ctx.Err() != nil {
		removeCreatedFiles(created)
		s.cancelJob(tracked)
		return
	}

	// Step 2: add the searchable text layer.
	ocrMessage, jobErr := s.runScanToPDFOCRStep(ctx, tracked, scan, ocrStep, intermediatePath)
	if jobErr != nil {
		removeCreatedFiles(created)
		if isCancellation(ctx, jobErr) {
			s.cancelJob(tracked)
			return
		}
		tracked.setStep(scanToPDFStepIndexOCR, failedRecipeStep(ocrStep, jobErr))
		s.failJob(tracked, jobErr)
		return
	}

	s.emitProgress(tracked, models.JobStatusRunning, ocrStep.Name, "ocr", ocrMessage, 85)

	if ctx.Err() != nil {
		removeCreatedFiles(created)
		s.cancelJob(tracked)
		return
	}

	// Step 3: verify one page per source image.
	tracked.setCurrentStep(scanToPDFStepIndexVerify + 1)
	s.emitProgress(tracked, models.JobStatusRunning, verifyStep.Name, "verifying", "Verifying the page count.", 90)

	report := buildScanToPDFReport(scan)
	status := models.JobStatusSuccess
	message := fmt.Sprintf("Searchable PDF ready: %s with %d %s.", filepath.Base(scan.PDFPath), scan.PageCount, pluralizeScanPage(scan.PageCount))
	if !report.Success {
		status = models.JobStatusPartialSuccess
		message = fmt.Sprintf("Scan to PDF finished: %s was saved, but verification reported: %s.", filepath.Base(scan.PDFPath), report.Message)
	}

	outputs := []string{scan.PDFPath}
	if s.history != nil {
		s.history.RecordOutputs(tracked.jobID(), scanToPDFHistoryToolID, outputs)
	}

	tracked.setStep(scanToPDFStepIndexVerify, models.RecipeStepResult{
		ID:      verifyStep.ID,
		Name:    verifyStep.Name,
		ToolID:  verifyStep.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: scanToPDFVerifyMessage(report),
		Outputs: outputs,
	})

	tracked.finish(status, message, outputs, &report, nil, true)
	s.emitProgress(tracked, status, verifyStep.Name, status, message, 100)
}

func (s *Service) runScanToPDFImagesStep(ctx context.Context, tracked *recipeJob, scan *scanToPDFResolution, step models.RecipeStep, intermediatePath string) (string, *models.JobError) {
	executor, planner, jobErr := s.singleExecutor(pdf.ToolIDPDFImages)
	if jobErr != nil {
		return "", jobErr
	}

	req := models.JobRequest{
		ToolID:     pdf.ToolIDPDFImages,
		Mode:       "single",
		InputPaths: append([]string{}, scan.Inputs...),
		OutputDir:  filepath.Dir(intermediatePath),
		Options: map[string]any{
			"outputPath":  intermediatePath,
			"pageSize":    scan.PageSize,
			"orientation": scan.Orientation,
			"columns":     1,
			"rows":        1,
			"marginMm":    0,
			"gapMm":       0,
			"fit":         "contain",
		},
	}

	if _, planErr := planner.Plan(ctx, req); planErr != nil {
		return "", planErr
	}

	progress := func(progress models.JobProgress) {
		percent := 15
		if progress.Total > 0 {
			percent = 15 + int(math.Round(float64(progress.Current)/float64(progress.Total)*25))
		}
		s.emitProgress(tracked, models.JobStatusRunning, step.Name, "running", progress.Message, percent)
	}

	var item models.JobResultItem
	if progressExecutor, ok := executor.(tools.SingleExecutorWithProgress); ok {
		item, jobErr = progressExecutor.ExecuteSingleWithProgress(ctx, req, progress)
	} else {
		item, jobErr = executor.ExecuteSingle(ctx, req)
	}
	if jobErr != nil {
		return "", jobErr
	}
	if !item.Success {
		return "", stepItemError(item, pdf.ToolIDPDFImages)
	}

	outputPath := strings.TrimSpace(item.OutputPath)
	if outputPath == "" || !fsx.IsRegularFile(outputPath) {
		return "", newRecipeError(
			"RECIPE_OUTPUT_MISSING",
			"The images step finished but its PDF is missing.",
			map[string]any{"outputPath": intermediatePath},
		)
	}

	message := fmt.Sprintf("%d %s placed on %d %s.", len(scan.Inputs), pluralizeScanPage(len(scan.Inputs)), scan.PageCount, pluralizeScanToPDFPage(scan.PageCount))
	tracked.setStep(scanToPDFStepIndexImages, models.RecipeStepResult{
		ID:      step.ID,
		Name:    step.Name,
		ToolID:  step.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: message,
		Outputs: []string{outputPath},
	})
	tracked.setCurrentStep(scanToPDFStepIndexOCR + 1)

	return message, nil
}

func (s *Service) runScanToPDFOCRStep(ctx context.Context, tracked *recipeJob, scan *scanToPDFResolution, step models.RecipeStep, intermediatePath string) (string, *models.JobError) {
	executor, planner, jobErr := s.singleExecutor(pdf.ToolIDPDFOCR)
	if jobErr != nil {
		return "", jobErr
	}

	req := models.JobRequest{
		ToolID:     pdf.ToolIDPDFOCR,
		Mode:       "single",
		InputPaths: []string{intermediatePath},
		OutputDir:  scan.OutputDir,
		Options: map[string]any{
			"language":    scan.Language,
			"textSidecar": false,
			"outputPath":  scan.PDFPath,
		},
	}

	if _, planErr := planner.Plan(ctx, req); planErr != nil {
		return "", planErr
	}

	progress := func(progress models.JobProgress) {
		percent := 55
		if progress.Total > 0 {
			percent = 55 + int(math.Round(float64(progress.Current)/float64(progress.Total)*30))
			if percent > 85 {
				percent = 85
			}
		}
		s.emitProgress(tracked, models.JobStatusRunning, step.Name, "ocr", progress.Message, percent)
	}

	var item models.JobResultItem
	if progressExecutor, ok := executor.(tools.SingleExecutorWithProgress); ok {
		item, jobErr = progressExecutor.ExecuteSingleWithProgress(ctx, req, progress)
	} else {
		item, jobErr = executor.ExecuteSingle(ctx, req)
	}
	if jobErr != nil {
		return "", jobErr
	}
	if !item.Success {
		return "", stepItemError(item, pdf.ToolIDPDFOCR)
	}

	outputPath := strings.TrimSpace(item.OutputPath)
	if outputPath == "" {
		outputPath = scan.PDFPath
	}
	if !fsx.IsRegularFile(outputPath) {
		return "", newRecipeError(
			"RECIPE_OUTPUT_MISSING",
			fmt.Sprintf("The OCR step finished but the output is missing: %s", filepath.Base(scan.PDFPath)),
			map[string]any{"outputPath": scan.PDFPath},
		)
	}

	message := cleanScanOCRStepMessage(item.Message)
	tracked.setStep(scanToPDFStepIndexOCR, models.RecipeStepResult{
		ID:      step.ID,
		Name:    step.Name,
		ToolID:  step.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: message,
		Outputs: []string{outputPath},
	})
	tracked.setCurrentStep(scanToPDFStepIndexVerify + 1)

	return message, nil
}

// buildScanToPDFReport verifies the generic output checks plus the recipe
// guarantee: the finished PDF has exactly one page per source image.
func buildScanToPDFReport(scan *scanToPDFResolution) models.VerificationReport {
	report := verify.VerifyPaths([]string{scan.PDFPath})

	pages, pageErr := api.PageCountFile(context.Background(), scan.PDFPath)
	passed := pageErr == nil && pages == scan.PageCount
	detail := ""
	if !passed {
		report.Success = false
		report.Message = "verification failed: the page count does not match the source images"
		detail = fmt.Sprintf("expected %d pages", scan.PageCount)
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%s: expected %d pages, got %d",
			filepath.Base(scan.PDFPath),
			scan.PageCount,
			pages,
		))
	}

	appendCleanScanCheck(&report, scan.PDFPath, models.VerificationCheck{
		Key:    scanToPDFPageCountCheck,
		Label:  "Page count",
		Passed: passed,
		Value:  fmt.Sprintf("%d pages", pages),
		Detail: detail,
	})

	return report
}

func scanToPDFVerifyMessage(report models.VerificationReport) string {
	if report.Success {
		return "Page count verified."
	}

	return "Verification found: " + report.Message + "."
}
