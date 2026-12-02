package doc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/doc/engine"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDDocToMarkdown exports documents to Markdown with a fidelity report.
	ToolIDDocToMarkdown = "tool.doc.to_markdown"

	toMarkdownOutputKindFile = "file"
	toMarkdownOutputExt      = "md"
	toMarkdownReportExt      = "json"
	toMarkdownWorkerLimit    = 2
)

// ToMarkdownTool converts DOCX, PDF, HTML, EPUB and TXT documents to Markdown.
type ToMarkdownTool struct {
	converter *engine.MarkdownConverter
}

func NewToMarkdownTool() *ToMarkdownTool {
	return &ToMarkdownTool{converter: engine.NewMarkdownConverter()}
}

// NewToMarkdownToolWithConverter injects the conversion engine for tests.
func NewToMarkdownToolWithConverter(converter *engine.MarkdownConverter) *ToMarkdownTool {
	if converter == nil {
		converter = engine.NewMarkdownConverter()
	}

	return &ToMarkdownTool{converter: converter}
}

func (t *ToMarkdownTool) ID() string {
	return ToolIDDocToMarkdown
}

func (t *ToMarkdownTool) Capability() string {
	return ToolIDDocToMarkdown
}

func (t *ToMarkdownTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Document to Markdown",
		Description:      "Export DOCX, PDF, HTML, EPUB and TXT documents to Markdown with a fidelity report",
		Domain:           "doc",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"docx", "pdf", "html", "htm", "epub", "txt"},
		OutputExtensions: []string{"md", "json"},
		RuntimeDeps:      []string{"pdftotext"},
		ResourceClass:    "cpu",
		MaxWorkers:       toMarkdownWorkerLimit,
		Tags:             []string{"doc", "docx", "pdf", "html", "epub", "txt", "markdown", "ocr"},
	}
}

// RuntimeState always reports enabled: only PDF input needs pdftotext, and the
// plan returns the typed dependency error for it instead of disabling the tool
// for every other format.
func (t *ToMarkdownTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ToMarkdownTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// toMarkdownConfig is the resolved option set for one request.
type toMarkdownConfig struct {
	ExtractImages bool
	HeadingStyle  string
	TableStyle    string
	FrontMatter   bool
	OCRScannedPDF bool
	WriteReport   bool
	MaxPages      int
}

func defaultToMarkdownConfig() toMarkdownConfig {
	return toMarkdownConfig{
		ExtractImages: true,
		HeadingStyle:  "atx",
		TableStyle:    "pipe",
		MaxPages:      engine.DefaultMaxPages,
	}
}

// parseToMarkdownOptions validates every supported option and applies the
// documented defaults.
func parseToMarkdownOptions(options map[string]any) (toMarkdownConfig, *models.JobError) {
	config := defaultToMarkdownConfig()
	if options == nil {
		return config, nil
	}

	var err *models.JobError
	if config.ExtractImages, err = toMarkdownBoolOption(options, "extractImages", config.ExtractImages); err != nil {
		return toMarkdownConfig{}, err
	}
	if config.FrontMatter, err = toMarkdownBoolOption(options, "frontMatter", false); err != nil {
		return toMarkdownConfig{}, err
	}
	if config.OCRScannedPDF, err = toMarkdownBoolOption(options, "ocrScannedPdf", false); err != nil {
		return toMarkdownConfig{}, err
	}
	if config.WriteReport, err = toMarkdownBoolOption(options, "writeReport", false); err != nil {
		return toMarkdownConfig{}, err
	}

	headingStyle := strings.ToLower(toMarkdownStringOption(options, "headingStyle"))
	switch headingStyle {
	case "", "atx":
		config.HeadingStyle = "atx"
	case "setext":
		config.HeadingStyle = "setext"
	default:
		return toMarkdownConfig{}, toMarkdownOptionError("options.headingStyle must be atx or setext")
	}

	tableStyle := strings.ToLower(toMarkdownStringOption(options, "tableStyle"))
	switch tableStyle {
	case "", "pipe":
		config.TableStyle = "pipe"
	case "html":
		config.TableStyle = "html"
	default:
		return toMarkdownConfig{}, toMarkdownOptionError("options.tableStyle must be pipe or html")
	}

	if raw, ok := options["maxPages"]; ok && raw != nil {
		value, parsed := toMarkdownNumericOption(raw)
		if !parsed || value != float64(int(value)) {
			return toMarkdownConfig{}, toMarkdownOptionError("options.maxPages must be a whole number")
		}
		if value < 1 || value > engine.DefaultMaxPages {
			return toMarkdownConfig{}, toMarkdownOptionError(fmt.Sprintf(
				"options.maxPages must be between 1 and %d", engine.DefaultMaxPages))
		}
		config.MaxPages = int(value)
	}

	return config, nil
}

func toMarkdownBoolOption(options map[string]any, key string, fallback bool) (bool, *models.JobError) {
	raw, ok := options[key]
	if !ok || raw == nil {
		return fallback, nil
	}

	switch value := raw.(type) {
	case bool:
		return value, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}

	return false, toMarkdownOptionError(fmt.Sprintf("options.%s must be a boolean", key))
}

func toMarkdownStringOption(options map[string]any, key string) string {
	value, _ := options[key].(string)

	return strings.TrimSpace(value)
}

func toMarkdownNumericOption(raw any) (float64, bool) {
	switch value := raw.(type) {
	case int:
		return float64(value), true
	case int32:
		return float64(value), true
	case int64:
		return float64(value), true
	case float32:
		return float64(value), true
	case float64:
		return value, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func toMarkdownOptionError(message string) *models.JobError {
	return models.NewCanonicalJobError(engine.MarkdownCodeOptionInvalid, message, nil)
}

type toMarkdownPlannedInput struct {
	inputPath  string
	outputPath string
	reportPath string
	assetsDir  string
}

// Plan validates the request and resolves one `<stem>.md` output per input. In
// single mode an explicit options.outputPath is honored; a batch always derives
// per-input names.
func (t *ToMarkdownTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	inputs, config, planErr := t.prepareInputs(ctx, req)
	if planErr != nil {
		return docPlanFailure(plan, planErr)
	}

	outputs := make([]models.PlannedOutput, 0, len(inputs))
	warnings := make([]string, 0, len(inputs)+4)
	hasPDF := false
	explicitOutput := ""
	if strings.TrimSpace(req.Mode) == "single" {
		explicitOutput = toMarkdownStringOption(req.Options, "outputPath")
	}
	for _, item := range inputs {
		planned := models.PlannedOutput{
			InputPath:  item.inputPath,
			OutputPath: item.outputPath,
			OutputKind: toMarkdownOutputKindFile,
		}
		if natural := naturalMarkdownPath(item.inputPath, req.OutputDir, explicitOutput); !fsx.SameFile(natural, item.outputPath) {
			planned.Adjusted = true
			planned.Warnings = append(planned.Warnings, fmt.Sprintf(
				"%s already exists. Saving as %s.",
				filepath.Base(natural),
				filepath.Base(item.outputPath),
			))
		}
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
		if engine.SourceFormat(item.inputPath) == engine.MarkdownFormatPDF {
			hasPDF = true
		}
	}

	if hasPDF {
		warnings = append(warnings, "PDF text is extracted with pdftotext; tables are reconstructed from the layout and are best effort.")
	}
	if config.OCRScannedPDF {
		warnings = append(warnings, "Scanned PDFs are OCR'd with local tesseract; OCR is slow and the recognized text can differ from the page.")
	}
	if config.ExtractImages {
		warnings = append(warnings, "Images are written to <name>_assets next to each Markdown file.")
	}
	if config.WriteReport {
		warnings = append(warnings, "A fidelity report is written next to each Markdown file as <name>.report.json.")
	}

	plan.Success = true
	plan.Message = toMarkdownPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = toMarkdownEffectiveOptions(config)

	return plan, nil
}

// prepareInputs resolves the collision-safe outputs once, so Plan and
// ExecutePlan agree and report paths stay deterministic.
func (t *ToMarkdownTool) prepareInputs(ctx context.Context, req models.JobRequest) ([]toMarkdownPlannedInput, toMarkdownConfig, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return nil, toMarkdownConfig{}, models.NewCanonicalJobError("DOC_TO_MARKDOWN_MODE_INVALID", "mode must be single or batch", nil)
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return nil, toMarkdownConfig{}, models.NewCanonicalJobError("DOC_TO_MARKDOWN_MODE_INVALID", "single mode requires exactly one input", nil)
	}
	if mode == "batch" && len(req.InputPaths) < 1 {
		return nil, toMarkdownConfig{}, models.NewCanonicalJobError("DOC_TO_MARKDOWN_MODE_INVALID", "batch mode requires at least one input", nil)
	}

	config, configErr := parseToMarkdownOptions(req.Options)
	if configErr != nil {
		return nil, toMarkdownConfig{}, configErr
	}

	explicitOutput := ""
	if mode == "single" {
		explicitOutput = toMarkdownStringOption(req.Options, "outputPath")
		if explicitOutput != "" && !strings.EqualFold(filepath.Ext(explicitOutput), ".md") {
			return nil, toMarkdownConfig{}, models.NewCanonicalJobError(engine.MarkdownCodeOutputInvalid, "options.outputPath must use the .md extension", nil)
		}
	} else if toMarkdownStringOption(req.Options, "outputPath") != "" {
		return nil, toMarkdownConfig{}, models.NewCanonicalJobError(engine.MarkdownCodeOutputInvalid, "options.outputPath is only supported in single mode", nil)
	}

	inputs := make([]toMarkdownPlannedInput, 0, len(req.InputPaths))
	used := make(map[string]struct{}, len(req.InputPaths)*2)
	for _, raw := range req.InputPaths {
		inputPath := strings.TrimSpace(raw)
		if inputPath == "" {
			return nil, toMarkdownConfig{}, models.NewCanonicalJobError(engine.MarkdownCodeInputRequired, "inputPath is required", nil)
		}
		if validationErr := t.validateInput(ctx, inputPath, config); validationErr != nil {
			return nil, toMarkdownConfig{}, validationErr
		}
		inputs = append(inputs, toMarkdownPlannedInput{inputPath: inputPath})
		outputplan.MarkUsed(used, inputPath)
	}

	for index := range inputs {
		outputPath, outputErr := resolveMarkdownOutputPath(inputs[index].inputPath, req.OutputDir, explicitOutput, used)
		if outputErr != nil {
			return nil, toMarkdownConfig{}, outputErr
		}
		if fsx.SameFile(inputs[index].inputPath, outputPath) {
			return nil, toMarkdownConfig{}, models.NewCanonicalJobError(engine.MarkdownCodeOutputInvalid, "the output path cannot be the input path", nil)
		}
		inputs[index].outputPath = outputPath
	}

	if config.WriteReport {
		for index := range inputs {
			reportPath, adjusted := outputplan.UniqueFilePath(
				filepath.Dir(inputs[index].outputPath),
				markdownStem(inputs[index].outputPath)+".report",
				toMarkdownReportExt,
				used,
			)
			if adjusted {
				outputplan.MarkUsed(used, reportPath)
			}
			inputs[index].reportPath = reportPath
		}
	}

	if config.ExtractImages {
		for index := range inputs {
			assetsDir := filepath.Join(filepath.Dir(inputs[index].outputPath), markdownStem(inputs[index].outputPath)+"_assets")
			if info, err := os.Stat(assetsDir); err == nil && !info.IsDir() {
				return nil, toMarkdownConfig{}, models.NewCanonicalJobError(engine.MarkdownCodeDestinationMissing, fmt.Sprintf(
					"%s exists and is not a folder, so image assets cannot be written.", filepath.Base(assetsDir)), nil)
			}
			inputs[index].assetsDir = assetsDir
		}
	}

	return inputs, config, nil
}

// validateInput checks extension, size and the PDF page cap.
func (t *ToMarkdownTool) validateInput(ctx context.Context, inputPath string, config toMarkdownConfig) *models.JobError {
	info, err := os.Stat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return models.NewCanonicalJobError(engine.MarkdownCodeInputNotFound, fmt.Sprintf(
				"%s was not found.", filepath.Base(inputPath)), map[string]any{"inputPath": inputPath})
		}
		return models.NewCanonicalJobError(engine.MarkdownCodeInputNotFound, fmt.Sprintf(
			"%s is not accessible.", filepath.Base(inputPath)), map[string]any{"inputPath": inputPath})
	}
	if info.IsDir() {
		return models.NewCanonicalJobError(engine.MarkdownCodeInputIsDir, fmt.Sprintf(
			"%s is a folder, not a document.", filepath.Base(inputPath)), nil)
	}

	format := engine.SourceFormat(inputPath)
	if format == "" {
		return models.NewCanonicalJobError(engine.MarkdownCodeInputUnsupported, fmt.Sprintf(
			"%s is not a DOCX, PDF, HTML, EPUB or TXT file.", filepath.Base(inputPath)), nil)
	}
	if info.Size() > engine.MaxInputBytes {
		return models.NewCanonicalJobError(engine.MarkdownCodeInputTooLarge, fmt.Sprintf(
			"%s is %d MB; the limit is %d MB.",
			filepath.Base(inputPath), info.Size()>>20, int64(engine.MaxInputBytes)>>20), nil)
	}

	if format == engine.MarkdownFormatPDF {
		pages, err := engine.CountPDFPages(ctx, inputPath)
		if err != nil {
			return models.NewCanonicalJobError(engine.MarkdownCodeInputInvalid, fmt.Sprintf(
				"%s is not a readable PDF.", filepath.Base(inputPath)), map[string]any{"inputPath": inputPath})
		}
		if pages > config.MaxPages {
			return models.NewCanonicalJobError(engine.MarkdownCodeMaxPages, fmt.Sprintf(
				"%s has %d pages; the limit is %d.", filepath.Base(inputPath), pages, config.MaxPages), nil)
		}
	}

	return nil
}

func (t *ToMarkdownTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return toMarkdownFailureItem(firstPath(req.InputPaths), "", planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.MarkdownCodeConvertFailed, "the conversion returned no result", nil)
	}

	return toMarkdownFailureItem(firstPath(req.InputPaths), plannedOutputPath(plan), jobErr), jobErr
}

func (t *ToMarkdownTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan converts exactly the outputs resolved by Plan.
func (t *ToMarkdownTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError(engine.MarkdownCodeInputRequired, "at least one document is required", nil)
	}

	config, configErr := parseToMarkdownOptions(req.Options)
	if configErr != nil {
		return nil, configErr
	}

	// Resolve the sidecar and asset paths once, in plan order, so parallel
	// workers cannot race for the same names.
	resolved, resolveErr := t.resolvePlannedPaths(plan, config)
	if resolveErr != nil {
		return nil, resolveErr
	}

	items := make([]models.JobResultItem, total)
	completed := make([]bool, total)
	progress := newDocItemProgress(total, onProgress)

	runErr := utils.ParallelForIndex(ctx, total, toMarkdownWorkerLimit, func(ctx context.Context, index int) error {
		planned := resolved[index]

		result, convertErr := t.converter.Convert(ctx, engine.MarkdownRequest{
			InputPath:  planned.inputPath,
			OutputPath: planned.outputPath,
			AssetsDir:  planned.assetsDir,
			ReportPath: planned.reportPath,
			Options: engine.MarkdownOptions{
				ExtractImages: config.ExtractImages,
				HeadingStyle:  config.HeadingStyle,
				TableStyle:    config.TableStyle,
				FrontMatter:   config.FrontMatter,
				OCRScannedPDF: config.OCRScannedPDF,
				MaxPages:      config.MaxPages,
			},
		})
		if convertErr != nil {
			items[index] = toMarkdownFailureItem(planned.inputPath, planned.outputPath, toMarkdownJobError(convertErr))
		} else {
			items[index] = toMarkdownSuccessItem(planned, result.Report)
		}
		completed[index] = true
		progress.itemCompleted()

		return nil
	})

	if docBatchCancelled(ctx, runErr) {
		return collectCompletedDocItems(items, completed), models.NewCanonicalJobError("DOC_TO_MARKDOWN_CANCELLED", docBatchCancellationCause(ctx, runErr).Error(), nil)
	}
	if runErr != nil {
		return collectCompletedDocItems(items, completed), models.NewCanonicalJobError(engine.MarkdownCodeConvertFailed, runErr.Error(), nil)
	}

	return items, firstFailedDocItemError(items)
}

// resolvePlannedPaths rebuilds the report and asset paths for exactly the
// planned outputs. A reduced retry plan therefore keeps its own names.
func (t *ToMarkdownTool) resolvePlannedPaths(plan models.PlanJobResponse, config toMarkdownConfig) ([]toMarkdownPlannedInput, *models.JobError) {
	resolved := make([]toMarkdownPlannedInput, len(plan.Outputs))
	used := make(map[string]struct{}, len(plan.Outputs)*2)
	for _, output := range plan.Outputs {
		outputplan.MarkUsed(used, output.OutputPath)
	}

	for index, output := range plan.Outputs {
		resolved[index] = toMarkdownPlannedInput{
			inputPath:  output.InputPath,
			outputPath: output.OutputPath,
		}
	}

	if config.WriteReport {
		for index := range resolved {
			reportPath, _ := outputplan.UniqueFilePath(
				filepath.Dir(resolved[index].outputPath),
				markdownStem(resolved[index].outputPath)+".report",
				toMarkdownReportExt,
				used,
			)
			resolved[index].reportPath = reportPath
		}
	}
	if config.ExtractImages {
		for index := range resolved {
			resolved[index].assetsDir = filepath.Join(
				filepath.Dir(resolved[index].outputPath),
				markdownStem(resolved[index].outputPath)+"_assets",
			)
		}
	}

	return resolved, nil
}

func toMarkdownSuccessItem(planned toMarkdownPlannedInput, report engine.MarkdownReport) models.JobResultItem {
	outputs := []string{planned.outputPath}
	if planned.reportPath != "" {
		outputs = append(outputs, planned.reportPath)
	}

	return models.JobResultItem{
		InputPath:   planned.inputPath,
		OutputPath:  planned.outputPath,
		Outputs:     outputs,
		OutputCount: len(outputs),
		Success:     true,
		Message: fmt.Sprintf(
			"Exported to Markdown: %d headings, %d tables, %d images, %d links.",
			report.Counts.Headings, report.Counts.Tables, report.Counts.Images, report.Counts.Links),
		Details: toMarkdownDetails(report),
	}
}

func toMarkdownDetails(report engine.MarkdownReport) map[string]any {
	details := map[string]any{
		"sourceFormat": report.SourceFormat,
		"counts": map[string]any{
			"headings":   report.Counts.Headings,
			"tables":     report.Counts.Tables,
			"images":     report.Counts.Images,
			"links":      report.Counts.Links,
			"lists":      report.Counts.Lists,
			"codeBlocks": report.Counts.CodeBlocks,
		},
		"imagesWritten": report.ImagesWritten,
		"warnings":      report.Warnings,
	}
	if report.Title != "" {
		details["title"] = report.Title
	}
	if report.Pages > 0 {
		details["pages"] = report.Pages
	}
	if report.AssetsDir != "" {
		details["assetsDir"] = report.AssetsDir
	}
	if report.OCRPages > 0 {
		details["ocrPages"] = report.OCRPages
	}

	return details
}

func toMarkdownFailureItem(inputPath, outputPath string, jobErr *models.JobError) models.JobResultItem {
	item := models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
	if outputPath != "" {
		item.Outputs = []string{outputPath}
		item.OutputCount = 1
	}

	return item
}

func toMarkdownJobError(err *engine.MarkdownError) *models.JobError {
	if err == nil {
		return models.NewCanonicalJobError(engine.MarkdownCodeConvertFailed, "the conversion failed", nil)
	}

	return models.NewCanonicalJobError(err.Code, err.Message, nil)
}

func toMarkdownEffectiveOptions(config toMarkdownConfig) map[string]any {
	return map[string]any{
		"extractImages": config.ExtractImages,
		"headingStyle":  config.HeadingStyle,
		"tableStyle":    config.TableStyle,
		"frontMatter":   config.FrontMatter,
		"ocrScannedPdf": config.OCRScannedPDF,
		"writeReport":   config.WriteReport,
		"maxPages":      config.MaxPages,
	}
}

func toMarkdownPlanMessage(count int) string {
	if count == 1 {
		return "Ready to export 1 document to Markdown."
	}

	return fmt.Sprintf("Ready to export %d documents to Markdown.", count)
}

// naturalMarkdownPath is the path the user expects before any collision suffix.
func naturalMarkdownPath(inputPath, outputDir, explicitOutput string) string {
	if explicit := strings.TrimSpace(explicitOutput); explicit != "" {
		return filepath.Clean(explicit)
	}

	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = filepath.Dir(inputPath)
	}

	return filepath.Join(dir, markdownStem(inputPath)+"."+toMarkdownOutputExt)
}

func markdownStem(path string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if stem == "" {
		return "document"
	}

	return stem
}

func resolveMarkdownOutputPath(inputPath, outputDir, explicitOutput string, used map[string]struct{}) (string, *models.JobError) {
	targetDir := strings.TrimSpace(outputDir)
	if strings.TrimSpace(explicitOutput) != "" {
		explicit := filepath.Clean(strings.TrimSpace(explicitOutput))
		targetDir = filepath.Dir(explicit)
		if err := validateMarkdownOutputDir(targetDir); err != nil {
			return "", err
		}
		stem := markdownStem(explicit)
		outputPath, _ := outputplan.UniqueFilePath(targetDir, stem, toMarkdownOutputExt, used)

		return outputPath, nil
	}

	if targetDir == "" {
		targetDir = filepath.Dir(inputPath)
	}
	if err := validateMarkdownOutputDir(targetDir); err != nil {
		return "", err
	}

	outputPath, _ := outputplan.UniqueFilePath(targetDir, markdownStem(inputPath), toMarkdownOutputExt, used)

	return outputPath, nil
}

func validateMarkdownOutputDir(dir string) *models.JobError {
	if strings.TrimSpace(dir) == "" {
		return models.NewCanonicalJobError(engine.MarkdownCodeDestinationMissing, "output directory is required", nil)
	}

	info, err := os.Stat(dir)
	if err != nil {
		return models.NewCanonicalJobError(engine.MarkdownCodeDestinationMissing, "output directory does not exist", nil)
	}
	if !info.IsDir() {
		return models.NewCanonicalJobError(engine.MarkdownCodeDestinationMissing, "output directory must be a directory", nil)
	}

	return nil
}

func plannedOutputPath(plan models.PlanJobResponse) string {
	if len(plan.Outputs) == 0 {
		return ""
	}

	return plan.Outputs[0].OutputPath
}
