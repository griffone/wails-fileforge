package pdf

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
)

const (
	// ToolIDPDFStamp adds page numbers, Bates numbers, watermarks and image
	// stamps without changing the page count or geometry.
	ToolIDPDFStamp = "tool.pdf.stamp"

	stampOutputSuffix = "_stamped"

	stampOptionMode          = "mode"
	stampOptionPageSelection = "pageSelection"
	stampOptionAnchor        = "anchor"
	stampOptionFontSize      = "fontSize"
	stampOptionColor         = "color"
	stampOptionOpacity       = "opacity"
	stampOptionMargin        = "margin"
	stampOptionTextFormat    = "textFormat"
	stampOptionStartNumber   = "startNumber"
	stampOptionPrefix        = "prefix"
	stampOptionSuffix        = "suffix"
	stampOptionSeparator     = "separator"
	stampOptionPadding       = "padding"
	stampOptionText          = "text"
	stampOptionImagePath     = "imagePath"
	stampOptionRotation      = "rotation"
	stampOptionDiagonal      = "diagonal"
	stampOptionRepeat        = "repeat"
	stampOptionPlacement     = "placement"
	stampOptionX             = "x"
	stampOptionY             = "y"
	stampOptionScale         = "scale"
)

// StampTool writes page furniture onto PDF pages in a single pdfcpu pass.
type StampTool struct{}

func NewStampTool() *StampTool {
	return &StampTool{}
}

func (t *StampTool) ID() string {
	return ToolIDPDFStamp
}

func (t *StampTool) Capability() string {
	return ToolIDPDFStamp
}

func (t *StampTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Stamp",
		Description:      "Add page numbers, Bates numbering, watermarks or an image stamp to PDF pages",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "stamp", "watermark", "bates", "page numbers"},
		ResourceClass:    "cpu",
	}
}

func (t *StampTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *StampTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the request against the real page count and resolves one
// collision-safe <stem>_stamped.pdf per input without writing anything.
func (t *StampTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := stampReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	if optionErr := engine.ValidateStampOptions(parsed.Options); optionErr != nil {
		return planFailure(plan, mapPageOpError(optionErr))
	}

	for _, inputPath := range parsed.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}

	// Validate the selection and the page cap against the real page count.
	// An unreadable input keeps the plan alive so its per-item execution
	// reports the canonical failure inside a batch.
	for _, inputPath := range parsed.InputPaths {
		pageCount, countErr := engine.PageOpPageCount(inputPath)
		if countErr != nil {
			if countErr.Code == engine.ErrorCodeProtectedInputPDF {
				return planFailure(plan, mapPageOpError(countErr))
			}
			continue
		}
		if pageCount > engine.StampMaxPageCount {
			return planFailure(plan, mapPageOpError(&engine.PageOpError{
				Code:    engine.ErrorCodeStampPageLimit,
				Message: fmt.Sprintf("%s has %d pages; stamping is limited to %d pages", filepath.Base(inputPath), pageCount, engine.StampMaxPageCount),
				Details: map[string]any{"pageCount": pageCount, "limit": engine.StampMaxPageCount},
			}))
		}
		if selectionErr := engine.ValidateStampPageSelection(parsed.Options.PageSelection, pageCount); selectionErr != nil {
			return planFailure(plan, mapPageOpError(selectionErr))
		}
	}

	if parsed.OutputDir != "" {
		if destErr := engine.ValidatePageOpDestination(parsed.OutputDir); destErr != nil {
			return planFailure(plan, mapPageOpError(destErr))
		}
	}

	used := make(map[string]struct{}, len(parsed.InputPaths))
	for _, inputPath := range parsed.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.InputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), stampOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = stampPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = stampEffectiveOptions(parsed.Options)

	return plan, nil
}

func (t *StampTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := stampReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}

	if parsed.Mode != "single" {
		jobErr := pageOpRequestError(engine.ErrorCodeValidation, "mode must be single")
		return pageOpFailureItem(parsed.InputPath, "", jobErr), jobErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeStampMissingResult, "stamp execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *StampTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := stampReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	if parsed.Mode != "batch" {
		return nil, pageOpRequestError(engine.ErrorCodeValidation, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan stamps exactly the planned outputs. Bates mode runs sequentially
// with a running counter so numbering is continuous across inputs in plan
// order; the other modes run in parallel.
func (t *StampTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := stampReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	options := parsed.Options
	if len(plan.EffectiveOptions) > 0 {
		if restored, restoreErr := stampOptionsFromEffective(plan.EffectiveOptions); restoreErr == nil {
			options = restored
		}
	}

	if options.Mode == engine.StampModeBates {
		return executeSequentialStampPlan(ctx, plan, onProgress, options)
	}

	return executePageOpFilePlan(ctx, plan, onProgress, engine.ErrorCodeStampFailed, "PDF stamp successful", func(ctx context.Context, planned models.PlannedOutput) error {
		_, err := engine.Stamp(ctx, planned.InputPath, planned.OutputPath, options, options.StartNumber)
		if err != nil {
			return err
		}
		return nil
	})
}

// executeSequentialStampPlan keeps the requested order and advances the Bates
// counter by the pages of every planned file, so the sequence is exact even
// when one file fails.
func executeSequentialStampPlan(ctx context.Context, plan models.PlanJobResponse, onProgress func(models.JobProgress), options engine.StampOptions) ([]models.JobResultItem, *models.JobError) {
	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	fileErrors := make([]map[string]any, 0)
	progress := newPDFBatchProgress(len(plan.Outputs), onProgress)
	next := options.StartNumber

	for _, planned := range plan.Outputs {
		if ctx.Err() != nil {
			return items, &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}

		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		stamped, err := engine.Stamp(ctx, planned.InputPath, planned.OutputPath, options, next)
		if err != nil {
			jobErr := mapPageOpError(err)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			fileErrors = append(fileErrors, map[string]any{
				"path":    planned.InputPath,
				"code":    jobErr.DetailCode,
				"message": jobErr.Message,
			})
		} else {
			item.Success = true
			item.Message = "PDF stamp successful"
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			next += stamped
		}

		items = append(items, item)
		progress.itemCompleted()
	}

	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(engine.ErrorCodeStampFailed, "one or more files failed in the batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type stampRequestFields struct {
	pageOpRequestFields
	Mode    string
	Options engine.StampOptions
}

func stampReqFields(req models.JobRequest) (stampRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return stampRequestFields{}, parseErr
	}

	mode := optionString(req.Options, stampOptionMode)
	options := engine.StampOptions{
		Mode:          mode,
		PageSelection: optionString(req.Options, stampOptionPageSelection),
		Anchor:        optionString(req.Options, stampOptionAnchor),
		FontSize:      engine.StampMinFontSize,
		Color:         "#000000",
		Opacity:       1,
		Margin:        0,
		StartNumber:   1,
		Padding:       engine.StampDefaultPadding,
		Separator:     engine.StampDefaultSeparator,
		TextFormat:    "%p",
	}

	switch mode {
	case engine.StampModePageNumbers:
		options.FontSize = 10
		options.Anchor = "bc"
		options.Margin = 24
		options.OnTop = true
	case engine.StampModeBates:
		options.FontSize = 10
		options.Anchor = "br"
		options.Margin = 24
		options.OnTop = true
	case engine.StampModeWatermark:
		options.FontSize = 36
		options.Anchor = "c"
		options.Color = "#808080"
		options.Opacity = 0.2
		options.Rotation = 45
		options.OnTop = false
	default:
		options.FontSize = 12
		options.Anchor = "c"
		options.Opacity = 1
		options.X = 0.5
		options.Y = 0.5
		options.Scale = 0.25
		options.OnTop = true
	}

	if value, present, err := stampFloatOption(req.Options, stampOptionOpacity); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Opacity = value
	}
	if value, present, err := stampFloatOption(req.Options, stampOptionMargin); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Margin = value
	}
	if value, present, err := stampFloatOption(req.Options, stampOptionRotation); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Rotation = value
	}
	if value, present, err := stampFloatOption(req.Options, stampOptionX); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.X = value
	}
	if value, present, err := stampFloatOption(req.Options, stampOptionY); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Y = value
	}
	if value, present, err := stampFloatOption(req.Options, stampOptionScale); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Scale = value
	}

	if value, present, err := pageOpIntOption(req.Options, stampOptionFontSize); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.FontSize = value
	}
	if value, present, err := pageOpIntOption(req.Options, stampOptionStartNumber); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.StartNumber = value
	}
	if value, present, err := pageOpIntOption(req.Options, stampOptionPadding); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Padding = value
	}

	if value, present, err := stampBoolOption(req.Options, stampOptionDiagonal); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Diagonal = value
	}
	if value, present, err := stampBoolOption(req.Options, stampOptionRepeat); err != nil {
		return stampRequestFields{}, err
	} else if present {
		options.Repeat = value
	}

	if value := optionString(req.Options, stampOptionColor); value != "" {
		options.Color = value
	}
	if value := optionString(req.Options, stampOptionTextFormat); value != "" {
		options.TextFormat = value
	}
	if value := optionString(req.Options, stampOptionAnchor); value != "" {
		options.Anchor = strings.ToLower(value)
	}
	options.Prefix = optionString(req.Options, stampOptionPrefix)
	options.Suffix = optionString(req.Options, stampOptionSuffix)
	if value := optionString(req.Options, stampOptionSeparator); value != "" {
		options.Separator = value
	}
	options.Text = optionString(req.Options, stampOptionText)
	options.ImagePath = optionString(req.Options, stampOptionImagePath)
	if placement := optionString(req.Options, stampOptionPlacement); placement != "" {
		if placement != engine.StampPlacementWatermark && placement != engine.StampPlacementStamp {
			return stampRequestFields{}, pageOpRequestError(engine.ErrorCodeStampFormatInvalid, "placement must be watermark or stamp")
		}
		options.OnTop = placement == engine.StampPlacementStamp
	}

	return stampRequestFields{
		pageOpRequestFields: base,
		Mode:                base.Mode,
		Options:             options,
	}, nil
}

// stampFloatOption reads an optional float option. A supplied value that is not
// a finite number is rejected instead of being coerced.
func stampFloatOption(options map[string]any, key string) (float64, bool, *models.JobError) {
	if options == nil {
		return 0, false, nil
	}
	raw, ok := options[key]
	if !ok || raw == nil {
		return 0, false, nil
	}

	var value float64
	switch typed := raw.(type) {
	case float64:
		value = typed
	case float32:
		value = float64(typed)
	case int:
		value = float64(typed)
	case int64:
		value = float64(typed)
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, true, pageOpRequestError(engine.ErrorCodeStampFormatInvalid, fmt.Sprintf("options.%s must be a number", key))
		}
		value = parsed
	default:
		return 0, true, pageOpRequestError(engine.ErrorCodeStampFormatInvalid, fmt.Sprintf("options.%s must be a number", key))
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, true, pageOpRequestError(engine.ErrorCodeStampFormatInvalid, fmt.Sprintf("options.%s must be a finite number", key))
	}

	return value, true, nil
}

func stampBoolOption(options map[string]any, key string) (bool, bool, *models.JobError) {
	if options == nil {
		return false, false, nil
	}
	raw, ok := options[key]
	if !ok || raw == nil {
		return false, false, nil
	}
	value, isBool := raw.(bool)
	if !isBool {
		return false, true, pageOpRequestError(engine.ErrorCodeStampFormatInvalid, fmt.Sprintf("options.%s must be a boolean", key))
	}

	return value, true, nil
}

// stampOptionsFromEffective restores the plan echo so a retry subset runs the
// exact options the plan approved.
func stampOptionsFromEffective(effective map[string]any) (engine.StampOptions, error) {
	options := engine.StampOptions{
		Mode:          optionString(effective, stampOptionMode),
		PageSelection: optionString(effective, stampOptionPageSelection),
		Anchor:        optionString(effective, stampOptionAnchor),
		Color:         optionString(effective, stampOptionColor),
		TextFormat:    optionString(effective, stampOptionTextFormat),
		Prefix:        optionString(effective, stampOptionPrefix),
		Suffix:        optionString(effective, stampOptionSuffix),
		Separator:     optionString(effective, stampOptionSeparator),
		Text:          optionString(effective, stampOptionText),
		ImagePath:     optionString(effective, stampOptionImagePath),
		FontSize:      intOption(effective, stampOptionFontSize),
		StartNumber:   intOption(effective, stampOptionStartNumber),
		Padding:       intOption(effective, stampOptionPadding),
		Opacity:       floatOption(effective, stampOptionOpacity),
		Margin:        floatOption(effective, stampOptionMargin),
		Rotation:      floatOption(effective, stampOptionRotation),
		X:             floatOption(effective, stampOptionX),
		Y:             floatOption(effective, stampOptionY),
		Scale:         floatOption(effective, stampOptionScale),
	}
	if value, ok := effective[stampOptionDiagonal].(bool); ok {
		options.Diagonal = value
	}
	if value, ok := effective[stampOptionRepeat].(bool); ok {
		options.Repeat = value
	}
	if placement := optionString(effective, stampOptionPlacement); placement == engine.StampPlacementStamp {
		options.OnTop = true
	}
	if options.Mode == "" {
		return options, fmt.Errorf("missing mode")
	}
	if options.FontSize == 0 {
		return options, fmt.Errorf("missing fontSize")
	}

	return options, nil
}

func floatOption(options map[string]any, key string) float64 {
	switch value := options[key].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	default:
		return 0
	}
}

func stampEffectiveOptions(options engine.StampOptions) map[string]any {
	effective := map[string]any{
		stampOptionMode:          options.Mode,
		stampOptionPageSelection: options.PageSelection,
		stampOptionAnchor:        options.Anchor,
		stampOptionFontSize:      options.FontSize,
		stampOptionColor:         options.Color,
		stampOptionOpacity:       options.Opacity,
		stampOptionMargin:        options.Margin,
	}
	if options.OnTop {
		effective[stampOptionPlacement] = engine.StampPlacementStamp
	} else {
		effective[stampOptionPlacement] = engine.StampPlacementWatermark
	}
	switch options.Mode {
	case engine.StampModePageNumbers:
		effective[stampOptionTextFormat] = options.TextFormat
		effective[stampOptionStartNumber] = options.StartNumber
	case engine.StampModeBates:
		effective[stampOptionPrefix] = options.Prefix
		effective[stampOptionSuffix] = options.Suffix
		effective[stampOptionSeparator] = options.Separator
		effective[stampOptionPadding] = options.Padding
		effective[stampOptionStartNumber] = options.StartNumber
	case engine.StampModeWatermark:
		if options.ImagePath != "" {
			effective[stampOptionImagePath] = options.ImagePath
		} else {
			effective[stampOptionText] = options.Text
			effective[stampOptionRotation] = options.Rotation
			effective[stampOptionDiagonal] = options.Diagonal
			effective[stampOptionRepeat] = options.Repeat
		}
	case engine.StampModeImageStamp:
		effective[stampOptionImagePath] = options.ImagePath
		effective[stampOptionX] = options.X
		effective[stampOptionY] = options.Y
		effective[stampOptionScale] = options.Scale
	}

	return effective
}

func stampPlanMessage(count int) string {
	if count == 1 {
		return "Ready to stamp 1 PDF."
	}

	return fmt.Sprintf("Ready to stamp %d PDFs.", count)
}
