package pdf

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFToImages renders PDF pages to PNG or JPEG images.
	ToolIDPDFToImages = "tool.pdf.to_images"

	toImagesOutputKindFile = "file"

	toImagesOptionFormat      = "format"
	toImagesOptionDPI         = "dpi"
	toImagesOptionPages       = "pages"
	toImagesOptionQuality     = "quality"
	toImagesOptionColorMode   = "colorMode"
	toImagesOptionTransparent = "transparent"

	// The plan carries the resolved geometry mapping so execution never has to
	// guess which page a planned output belongs to (retries receive a subset).
	toImagesOptionPlannedPages    = "plannedPages"
	toImagesOptionEstimatedPixels = "estimatedPixels"
	toImagesOptionEstimatedBytes  = "estimatedBytes"

	// toImagesMaxPagesPerInput is the hard fan-out cap (D6).
	toImagesMaxPagesPerInput = 500

	// toImagesWorkerLimit bounds concurrent inputs. Each render holds one
	// decoded page in memory, so two inputs at 600 DPI already need ~300 MB.
	toImagesWorkerLimit = 2
)

// PDFToImagesTool renders the selected pages of one or more PDFs to images.
type PDFToImagesTool struct{}

func NewPDFToImagesTool() *PDFToImagesTool {
	return &PDFToImagesTool{}
}

func (t *PDFToImagesTool) ID() string {
	return ToolIDPDFToImages
}

func (t *PDFToImagesTool) Capability() string {
	return ToolIDPDFToImages
}

func (t *PDFToImagesTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF to Images",
		Description:      "Render PDF pages as PNG or JPEG images at a chosen resolution.",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"png", "jpg"},
		RuntimeDeps:      []string{"pdftoppm"},
		Tags:             []string{"pdf", "images", "png", "jpeg", "render", "rasterize"},
		ResourceClass:    "cpu",
		MaxWorkers:       toImagesWorkerLimit,
	}
}

func (t *PDFToImagesTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: "pdftoppm is not installed"}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *PDFToImagesTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves every output image up front: one planned output per selected
// page, collision-safe inside the chosen folder. A PDF that cannot be read is
// planned as a placeholder so execution can report it per item; a PDF that
// needs a password fails the plan with the canonical protected-input error.
func (t *PDFToImagesTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	request, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	options, colorMode, pageSelection, optionErr := toImagesOptions(req.Options)
	if optionErr != nil {
		return planFailure(plan, optionErr)
	}

	if runtimeErr := toImagesRuntimeError(); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	for _, inputPath := range request.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}
	if request.OutputDir != "" {
		if destErr := engine.ValidatePageOpDestination(request.OutputDir); destErr != nil {
			return planFailure(plan, mapPageOpError(destErr))
		}
	}

	used := make(map[string]struct{}, len(request.InputPaths))
	for _, inputPath := range request.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0)
	warnings := make([]string, 0)
	plannedPages := make([]map[string]any, 0)
	var totalPixels, totalBytes int64

	for _, inputPath := range request.InputPaths {
		targetDir := request.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		document, documentErr := engine.ReadRenderDocument(ctx, inputPath, pageSelection)
		if documentErr != nil {
			// A locked or corrupt PDF keeps the batch alive (R5); a bad selection
			// or option is a request error and must fail the plan for everyone.
			if documentErr.Code != engine.ErrorCodeRenderInputReadFailed {
				return planFailure(plan, mapPageOpError(documentErr))
			}

			placeholder := models.PlannedOutput{
				InputPath:  inputPath,
				OutputKind: toImagesOutputKindFile,
				// A placeholder promises no artifact, so it names no output path.
				// Reusing the input path here would let a future writer overwrite
				// the unreadable PDF (R2).
				OutputCount: 0,
				Warnings: []string{fmt.Sprintf(
					"%s could not be read while planning; it will be reported as failed.",
					filepath.Base(inputPath),
				)},
			}
			outputs = append(outputs, placeholder)
			warnings = append(warnings, placeholder.Warnings...)
			continue
		}

		if len(document.Pages) > toImagesMaxPagesPerInput {
			return planFailure(plan, models.NewCanonicalJobError(
				engine.ErrorCodeRenderPageLimit,
				fmt.Sprintf("%s selects %d pages; a job renders at most %d pages per PDF", filepath.Base(inputPath), len(document.Pages), toImagesMaxPagesPerInput),
				map[string]any{"pageCount": len(document.Pages), "limit": toImagesMaxPagesPerInput},
			))
		}

		stem := toImagesStem(inputPath)
		// Padding follows the document page count so the same page keeps the
		// same file name whether it is exported alone or with every other page.
		padding := len(strconv.Itoa(document.PageCount))
		for _, page := range document.Pages {
			base := fmt.Sprintf("%s_page-%0*d", stem, padding, page.Number)
			extension := toImagesExtension(options.Format)
			outputPath, adjusted := outputplan.UniqueFilePath(targetDir, base, extension, used)

			planned := models.PlannedOutput{
				InputPath:   inputPath,
				OutputPath:  outputPath,
				OutputKind:  toImagesOutputKindFile,
				OutputCount: 1,
			}
			if adjusted {
				planned.Adjusted = true
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s.%s already exists. Saving as %s.",
					base, extension, filepath.Base(outputPath),
				))
			}

			outputs = append(outputs, planned)
			warnings = append(warnings, planned.Warnings...)
			plannedPages = append(plannedPages, map[string]any{
				"inputPath":  inputPath,
				"page":       page.Number,
				"outputPath": outputPath,
			})
		}

		estimate := engine.EstimateRender(document.Pages, options.DPI)
		totalPixels += estimate.Pixels
		totalBytes += estimate.Bytes
		if estimate.Bytes > engine.RenderLargeOutputBytes {
			warnings = append(warnings, fmt.Sprintf(
				"%s: %d page(s) at %d DPI need about %s of image data (%s pixels × %d bytes per pixel). Expect a long run and large files.",
				filepath.Base(inputPath), len(document.Pages), options.DPI,
				toImagesFormatBytes(estimate.Bytes), toImagesFormatCount(estimate.Pixels),
				int64(4),
			))
		}
	}

	plan.Success = true
	plan.Message = toImagesPlanMessage(len(plannedPages), len(request.InputPaths))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		toImagesOptionFormat:          options.Format,
		toImagesOptionDPI:             options.DPI,
		toImagesOptionQuality:         options.Quality,
		toImagesOptionColorMode:       colorMode,
		toImagesOptionTransparent:     options.Transparent,
		toImagesOptionPages:           pageSelection,
		toImagesOptionPlannedPages:    plannedPages,
		toImagesOptionEstimatedPixels: totalPixels,
		toImagesOptionEstimatedBytes:  totalBytes,
	}

	return plan, nil
}

// ExecutePlan renders exactly the outputs resolved by Plan. Inputs run in
// parallel (bounded) and pages run sequentially inside an input, so peak
// memory stays at one decoded page and cancellation stops the current page.
func (t *PDFToImagesTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	options, _, pageSelection, optionErr := toImagesOptions(req.Options)
	if optionErr != nil {
		return nil, optionErr
	}
	options = toImagesPlanOptions(plan.EffectiveOptions, options)
	if planned, ok := plan.EffectiveOptions[toImagesOptionPages]; ok {
		if value, isString := planned.(string); isString {
			pageSelection = strings.TrimSpace(value)
		}
	}
	plannedPages := toImagesPlannedPages(plan.EffectiveOptions)

	items := make([]models.JobResultItem, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	groups := toImagesGroups(plan.Outputs)
	progress := newToImagesProgress(len(plan.Outputs), onProgress)

	runErr := utils.ParallelForIndex(ctx, len(groups), toImagesWorkerCount(len(groups)), func(ctx context.Context, groupIndex int) error {
		group := groups[groupIndex]
		document, documentErr := engine.ReadRenderDocument(ctx, group.inputPath, pageSelection)

		for _, outputIndex := range group.indices {
			planned := plan.Outputs[outputIndex]
			pageNumber, mapped := plannedPages[toImagesOutputKey(group.inputPath, planned.OutputPath)]

			if !mapped {
				jobErr := toImagesPlaceholderError(group.inputPath, planned, documentErr)
				items[outputIndex] = toImagesFailureItem(planned.InputPath, planned.OutputPath, nil, jobErr)
				completed[outputIndex] = true
				progress.pageDone(jobErr.Message)
				continue
			}

			if documentErr != nil {
				jobErr := mapPageOpError(documentErr)
				items[outputIndex] = toImagesFailureItem(planned.InputPath, planned.OutputPath, map[string]any{"page": pageNumber}, jobErr)
				completed[outputIndex] = true
				progress.pageDone(jobErr.Message)
				continue
			}

			page, found := toImagesPage(document.Pages, pageNumber)
			if !found {
				jobErr := models.NewCanonicalJobError(
					engine.ErrorCodeRenderPlanMismatch,
					fmt.Sprintf("page %d is not part of the current selection of %s; plan the job again", pageNumber, filepath.Base(group.inputPath)),
					map[string]any{"page": pageNumber, "inputPath": group.inputPath},
				)
				items[outputIndex] = toImagesFailureItem(planned.InputPath, planned.OutputPath, map[string]any{"page": pageNumber}, jobErr)
				completed[outputIndex] = true
				progress.pageDone(jobErr.Message)
				continue
			}

			result, renderErr := engine.RenderPageTo(ctx, group.inputPath, page, options, planned.OutputPath)
			if renderErr != nil {
				jobErr := mapPageOpError(renderErr)
				items[outputIndex] = toImagesFailureItem(planned.InputPath, planned.OutputPath, map[string]any{"page": pageNumber}, jobErr)
			} else {
				items[outputIndex] = models.JobResultItem{
					InputPath:   planned.InputPath,
					OutputPath:  planned.OutputPath,
					Outputs:     []string{planned.OutputPath},
					OutputCount: 1,
					Success:     true,
					Message:     fmt.Sprintf("Page %d rendered to %s", pageNumber, filepath.Base(planned.OutputPath)),
					Details: map[string]any{
						"page":   pageNumber,
						"width":  result.Width,
						"height": result.Height,
						"dpi":    options.DPI,
						"format": options.Format,
					},
				}
			}

			completed[outputIndex] = true
			progress.pageDone(fmt.Sprintf("%s · page %d", filepath.Base(group.inputPath), pageNumber))
		}

		return nil
	})

	collected := toImagesCompletedItems(items, completed)

	if runErr != nil {
		if ctx != nil && ctx.Err() != nil {
			return collected, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}

		return collected, models.NewCanonicalJobError(engine.ErrorCodeRenderFailed, "batch render failed", map[string]any{
			"cause": runErr.Error(),
		})
	}

	if ctx != nil && ctx.Err() != nil {
		return collected, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
	}

	fileErrors := make([]map[string]any, 0)
	rendered := 0
	expected := 0
	for _, item := range collected {
		if _, isPage := plannedPages[toImagesOutputKey(item.InputPath, item.OutputPath)]; isPage {
			expected++
		}
		if item.Success {
			rendered++
			continue
		}
		if item.Error == nil {
			continue
		}
		fileErrors = append(fileErrors, map[string]any{
			"path":    item.InputPath,
			"code":    item.Error.DetailCode,
			"message": item.Error.Message,
		})
	}

	if len(fileErrors) > 0 {
		return collected, models.NewCanonicalJobError(
			engine.ErrorCodeRenderBatchFailed,
			"one or more pages could not be rendered",
			map[string]any{
				"fileErrors": fileErrors,
				// Advisory parity: successful pages must equal the planned pages.
				"pagesRendered": rendered,
				"pagesPlanned":  expected,
			},
		)
	}

	return collected, nil
}

// toImagesOptions reads the request options and normalizes them. The color
// mode is validated here because the renderer only needs the gray flag.
func toImagesOptions(raw map[string]any) (engine.RenderOptions, string, string, *models.JobError) {
	format := optionString(raw, toImagesOptionFormat)
	if format == "" {
		format = engine.RenderFormatPNG
	}

	dpi, present, dpiErr := pageOpIntOption(raw, toImagesOptionDPI)
	if dpiErr != nil {
		return engine.RenderOptions{}, "", "", dpiErr
	}
	if !present {
		dpi = engine.RenderDefaultDPI
	}

	quality, qualityPresent, qualityErr := pageOpIntOption(raw, toImagesOptionQuality)
	if qualityErr != nil {
		return engine.RenderOptions{}, "", "", qualityErr
	}
	if !qualityPresent {
		quality = engine.RenderDefaultQuality
	}

	transparent, transparentOK := planBoolOption(raw, toImagesOptionTransparent)
	if _, exists := raw[toImagesOptionTransparent]; exists && !transparentOK {
		return engine.RenderOptions{}, "", "", pageOpRequestError(engine.ErrorCodeValidation, "options.transparent must be true or false")
	}

	colorMode := strings.ToLower(optionString(raw, toImagesOptionColorMode))
	if colorMode == "" {
		colorMode = engine.RenderColorModeColor
	}
	if colorMode != engine.RenderColorModeColor && colorMode != engine.RenderColorModeGray {
		return engine.RenderOptions{}, "", "", models.NewCanonicalJobError(
			engine.ErrorCodeRenderColorModeInvalid,
			fmt.Sprintf("colorMode must be %q or %q", engine.RenderColorModeColor, engine.RenderColorModeGray),
			map[string]any{"colorMode": optionString(raw, toImagesOptionColorMode)},
		)
	}

	pageSelection := optionString(raw, toImagesOptionPages)

	normalized, normalizeErr := engine.NormalizeRenderOptions(engine.RenderOptions{
		Format:      format,
		DPI:         dpi,
		Quality:     quality,
		Gray:        colorMode == engine.RenderColorModeGray,
		Transparent: transparent,
	})
	if normalizeErr != nil {
		return engine.RenderOptions{}, "", "", mapPageOpError(normalizeErr)
	}

	return normalized, colorMode, pageSelection, nil
}

func toImagesPlanOptions(options map[string]any, fallback engine.RenderOptions) engine.RenderOptions {
	resolved := engine.RenderOptions{
		Format:      toImagesPlanString(options, toImagesOptionFormat),
		DPI:         int(toImagesPlanInt(options, toImagesOptionDPI)),
		Quality:     int(toImagesPlanInt(options, toImagesOptionQuality)),
		Gray:        strings.EqualFold(toImagesPlanString(options, toImagesOptionColorMode), engine.RenderColorModeGray),
		Transparent: toImagesPlanBool(options, toImagesOptionTransparent),
	}
	if resolved.Format == "" {
		return fallback
	}
	normalized, normalizeErr := engine.NormalizeRenderOptions(resolved)
	if normalizeErr != nil {
		return fallback
	}

	return normalized
}

func toImagesPlanString(options map[string]any, key string) string {
	value, ok := options[key].(string)
	if !ok {
		return ""
	}

	return strings.TrimSpace(value)
}

func toImagesPlanInt(options map[string]any, key string) int64 {
	value, ok := ocrNumericOption(options[key])
	if !ok {
		return 0
	}

	return int64(value)
}

func toImagesPlanBool(options map[string]any, key string) bool {
	switch value := options[key].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
}

// toImagesPlannedPages reads the plan's page mapping. Values survive as ints
// for a live job and as floats after a JSON round-trip, so both are accepted.
func toImagesPlannedPages(options map[string]any) map[string]int {
	planned := make(map[string]int)
	raw, exists := options[toImagesOptionPlannedPages]
	if !exists || raw == nil {
		return planned
	}

	var entries []any
	switch typed := raw.(type) {
	case []map[string]any:
		entries = make([]any, 0, len(typed))
		for _, entry := range typed {
			entries = append(entries, entry)
		}
	case []any:
		entries = typed
	default:
		return planned
	}

	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		inputPath, inputOK := entry["inputPath"].(string)
		outputPath, outputOK := entry["outputPath"].(string)
		page, pageOK := ocrNumericOption(entry["page"])
		if !inputOK || !outputOK || !pageOK || page < 1 {
			continue
		}
		planned[toImagesOutputKey(inputPath, outputPath)] = int(page)
	}

	return planned
}

func toImagesOutputKey(inputPath, outputPath string) string {
	return inputPath + "\x00" + outputPath
}

// toImagesGroups collects the plan indices that belong to each input, in plan
// order. Retry subsets keep their original order, so a group is contiguous.
func toImagesGroups(outputs []models.PlannedOutput) []toImagesGroup {
	groups := make([]toImagesGroup, 0)
	indexByInput := make(map[string]int)

	for index, output := range outputs {
		groupIndex, exists := indexByInput[output.InputPath]
		if !exists {
			indexByInput[output.InputPath] = len(groups)
			groups = append(groups, toImagesGroup{inputPath: output.InputPath})
			groupIndex = len(groups) - 1
		}
		groups[groupIndex].indices = append(groups[groupIndex].indices, index)
	}

	return groups
}

type toImagesGroup struct {
	inputPath string
	indices   []int
}

func toImagesPlaceholderError(inputPath string, planned models.PlannedOutput, documentErr *engine.PageOpError) *models.JobError {
	if documentErr != nil {
		return mapPageOpError(documentErr)
	}

	return models.NewCanonicalJobError(
		engine.ErrorCodeRenderPlanMismatch,
		fmt.Sprintf("%s can be read now but the plan has no pages for it; plan the job again", filepath.Base(inputPath)),
		map[string]any{"inputPath": planned.InputPath},
	)
}

func toImagesPage(pages []engine.RenderPage, number int) (engine.RenderPage, bool) {
	for _, page := range pages {
		if page.Number == number {
			return page, true
		}
	}

	return engine.RenderPage{}, false
}

func toImagesWorkerCount(count int) int {
	workers := utils.ParallelWorkerCount()
	if workers > toImagesWorkerLimit {
		workers = toImagesWorkerLimit
	}
	if workers > count {
		workers = count
	}
	if workers < 1 {
		workers = 1
	}

	return workers
}

func toImagesCompletedItems(items []models.JobResultItem, completed []bool) []models.JobResultItem {
	collected := make([]models.JobResultItem, 0, len(items))
	for index, item := range items {
		if completed[index] {
			collected = append(collected, item)
		}
	}

	return collected
}

func toImagesFailureItem(inputPath, outputPath string, details map[string]any, jobErr *models.JobError) models.JobResultItem {
	return models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Details:    details,
		Error:      jobErr,
	}
}

func toImagesRuntimeError() *models.JobError {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return models.NewCanonicalJobError(
			engine.ErrorCodeRenderRuntimeMissing,
			"pdftoppm is not installed; install poppler-utils to render PDF pages",
			nil,
		)
	}

	return nil
}

func toImagesExtension(format string) string {
	if format == engine.RenderFormatJPEG {
		return "jpg"
	}

	return "png"
}

func toImagesStem(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" || stem == "." {
		return "document"
	}

	return stem
}

func toImagesPlanMessage(pages, pdfs int) string {
	if pages == 0 {
		return "No pages to render; the selected PDFs will be reported as failed."
	}
	if pages == 1 {
		return "Ready to render 1 page."
	}
	if pdfs == 1 {
		return fmt.Sprintf("Ready to render %d pages.", pages)
	}

	return fmt.Sprintf("Ready to render %d pages from %d PDFs.", pages, pdfs)
}

func toImagesFormatBytes(bytes int64) string {
	const (
		kib = 1024.0
		mib = kib * 1024.0
		gib = mib * 1024.0
	)

	switch {
	case float64(bytes) >= gib:
		return fmt.Sprintf("%.1f GB", float64(bytes)/gib)
	case float64(bytes) >= mib:
		return fmt.Sprintf("%.0f MB", float64(bytes)/mib)
	case float64(bytes) >= kib:
		return fmt.Sprintf("%.0f KB", float64(bytes)/kib)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func toImagesFormatCount(count int64) string {
	if count >= 1_000_000 {
		return fmt.Sprintf("%.1f M", float64(count)/1_000_000)
	}
	if count >= 1_000 {
		return fmt.Sprintf("%.1f k", float64(count)/1_000)
	}

	return strconv.FormatInt(count, 10)
}

// toImagesProgress serializes page completion so the UI never sees a counter
// move backwards when two inputs finish pages at the same time.
type toImagesProgress struct {
	total      int
	onProgress func(models.JobProgress)
	done       int
	mu         sync.Mutex
}

func newToImagesProgress(total int, onProgress func(models.JobProgress)) *toImagesProgress {
	if onProgress == nil {
		return nil
	}

	return &toImagesProgress{total: total, onProgress: onProgress}
}

func (p *toImagesProgress) pageDone(message string) {
	if p == nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.done++
	p.onProgress(models.JobProgress{
		Current: p.done,
		Total:   p.total,
		Stage:   "rendering",
		Message: message,
	})
}
