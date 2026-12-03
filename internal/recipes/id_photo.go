package recipes

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/h2non/bimg"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"fileforge-desktop/internal/anonymize"
	ffimage "fileforge-desktop/internal/image"
	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/verify"
)

const (
	// RecipeIDIDPhoto is the curated outcome "ID photo".
	RecipeIDIDPhoto = "recipe.id_photo"

	idPhotoStepDetect     = "detect"
	idPhotoStepBackground = "background"
	idPhotoStepCompose    = "compose"

	idPhotoStepIndexDetect     = 0
	idPhotoStepIndexBackground = 1
	idPhotoStepIndexCompose    = 2
	idPhotoStepCount           = 3

	idPhotoOutputSuffix       = "_id"
	idPhotoSheetSuffix        = "_sheet"
	idPhotoFallbackStem       = "photo"
	idPhotoJPEGQuality        = 92
	idPhotoDPITarget          = 300.0
	idPhotoMillimetresPerInch = 25.4
	idPhotoScoreThreshold     = 0.6
	idPhotoEyeWithinHead      = 0.45
	idPhotoMinFaceDominance   = 0.25
	idPhotoDefaultCopies      = 6
	idPhotoMaxCopies          = 12
	idPhotoDefaultExpandPct   = 20
	idPhotoMaxExpandPct       = 50
	idPhotoSheetWidthPX       = 1181
	idPhotoSheetHeightPX      = 1772
	idPhotoSheetMarginPX      = 30
	idPhotoSheetGapPX         = 24
	idPhotoCutGuideInsetPX    = 5

	idPhotoPresetAR = "ar"
	idPhotoPresetEU = "eu"
	idPhotoPresetUS = "us"

	idPhotoBackgroundWhite = "white"
	idPhotoBackgroundGray  = "light-gray"
	idPhotoBackgroundBlue  = "light-blue"

	idPhotoSheet10x15 = "10x15"

	// idPhotoDisclaimer is the honest label every plan and result carries.
	idPhotoDisclaimer = "Guidance, not a guarantee of acceptance by the issuing authority."

	idPhotoOptionPreset     = "preset"
	idPhotoOptionBackground = "background"
	idPhotoOptionCopies     = "copies"
	idPhotoOptionSheet      = "sheet"
	idPhotoOptionExpand     = "expand"

	idPhotoDimensionCheck = "recipe.id_photo_dimensions"
)

// idPhotoPresets is the data table behind the preset option. Dimensions are
// millimetres; the pixel size is derived at 300 DPI. Head and eye targets are
// documented in docs/id-photo.md with their sources; the AR preset has no
// official head-height ratio, so it uses the ICAO 70-80% band.
var idPhotoPresets = map[string]idPhotoPreset{
	idPhotoPresetAR: {
		ID:              idPhotoPresetAR,
		Label:           "Argentina DNI — 40 × 40 mm",
		WidthMM:         40,
		HeightMM:        40,
		HeadRatio:       0.75,
		HeadRatioMin:    0.70,
		HeadRatioMax:    0.80,
		EyeLineFromTop:  0.45,
		WhiteBackground: true,
	},
	idPhotoPresetEU: {
		ID:             idPhotoPresetEU,
		Label:          "EU / Schengen — 35 × 45 mm",
		WidthMM:        35,
		HeightMM:       45,
		HeadRatio:      0.75,
		HeadRatioMin:   0.71,
		HeadRatioMax:   0.80,
		EyeLineFromTop: 0.45,
	},
	idPhotoPresetUS: {
		ID:              idPhotoPresetUS,
		Label:           "United States — 2 × 2 in (50.8 × 50.8 mm)",
		WidthMM:         50.8,
		HeightMM:        50.8,
		HeadRatio:       0.60,
		HeadRatioMin:    0.49,
		HeadRatioMax:    0.69,
		EyeLineFromTop:  0.375,
		WhiteBackground: true,
	},
}

// idPhotoBackgrounds maps the option value to the composited #RRGGBB color.
var idPhotoBackgrounds = map[string]string{
	idPhotoBackgroundWhite: "#ffffff",
	idPhotoBackgroundGray:  "#f0f0f0",
	idPhotoBackgroundBlue:  "#dce9f5",
}

// idPhotoPreset is one document photo specification.
type idPhotoPreset struct {
	ID              string
	Label           string
	WidthMM         float64
	HeightMM        float64
	HeadRatio       float64
	HeadRatioMin    float64
	HeadRatioMax    float64
	EyeLineFromTop  float64
	WhiteBackground bool
}

// PixelWidth is the exact output width at 300 DPI.
func (p idPhotoPreset) PixelWidth() int {
	return idPhotoMillimetresToPixels(p.WidthMM)
}

// PixelHeight is the exact output height at 300 DPI.
func (p idPhotoPreset) PixelHeight() int {
	return idPhotoMillimetresToPixels(p.HeightMM)
}

// idPhotoMillimetresToPixels converts a physical size to 300 DPI pixels.
func idPhotoMillimetresToPixels(millimetres float64) int {
	return int(math.Round(millimetres / idPhotoMillimetresPerInch * idPhotoDPITarget))
}

// idPhotoResolution is the recipe-owned plan: the chosen preset, the exact
// destinations and the sheet layout.
type idPhotoResolution struct {
	SourcePath    string
	OutputDir     string
	Preset        idPhotoPreset
	Background    string
	BackgroundHex string
	Copies        int
	Expand        float64
	IDPath        string
	SheetPaths    []string
	Sheet         idPhotoSheetPlan
}

func idPhotoRecipe() models.Recipe {
	return models.Recipe{
		ID:               RecipeIDIDPhoto,
		Name:             "ID photo",
		Description:      "Turn one portrait into a 300 DPI ID photo for a chosen document preset plus a 10 × 15 cm print sheet. Guidance, not a guarantee of acceptance by the issuing authority.",
		Category:         "image",
		InputKind:        "image",
		AcceptExtensions: []string{"jpg", "jpeg", "png", "webp", "tiff", "tif"},
		MaxInputs:        1,
		Highlights:       []string{"AR / EU / US presets", "300 DPI exact size", "Print sheet + cut guides"},
		Steps: []models.RecipeStep{
			{
				ID:     idPhotoStepDetect,
				Name:   "Detect the face",
				Detail: "Local YuNet pass; the largest face is the subject",
			},
			{
				ID:     idPhotoStepBackground,
				Name:   "Replace the background",
				ToolID: ffimage.ToolIDImageBackground,
				Detail: "Local background removal, then the chosen plain color",
			},
			{
				ID:     idPhotoStepCompose,
				Name:   "Compose the outputs",
				Detail: "Exact 300 DPI photo plus print sheets with cut guides",
			},
		},
		OptionSchema: idPhotoOptionSchema(),
		Duplicable:   true,
	}
}

// idPhotoOptionSchema declares the document preset, background, copy count,
// sheet size and face margin. The face margin is stored as a percentage so the
// existing integer option control stays valid; the crop math converts it to the
// documented 0-0.5 fraction.
func idPhotoOptionSchema() []models.RecipeOptionField {
	copiesMin := 1.0
	copiesMax := float64(idPhotoMaxCopies)
	expandMin := 0.0
	expandMax := float64(idPhotoMaxExpandPct)

	return []models.RecipeOptionField{
		{
			Key:     idPhotoOptionPreset,
			Label:   "Document preset",
			Kind:    models.RecipeOptionEnum,
			Default: idPhotoPresetEU,
			Values: []models.RecipeOptionChoice{
				{Value: idPhotoPresetAR, Label: idPhotoPresets[idPhotoPresetAR].Label},
				{Value: idPhotoPresetEU, Label: idPhotoPresets[idPhotoPresetEU].Label},
				{Value: idPhotoPresetUS, Label: idPhotoPresets[idPhotoPresetUS].Label},
			},
			Help: "The exact print size at 300 DPI follows the selected document.",
		},
		{
			Key:     idPhotoOptionBackground,
			Label:   "Background",
			Kind:    models.RecipeOptionEnum,
			Default: idPhotoBackgroundWhite,
			Values: []models.RecipeOptionChoice{
				{Value: idPhotoBackgroundWhite, Label: "White"},
				{Value: idPhotoBackgroundGray, Label: "Light gray"},
				{Value: idPhotoBackgroundBlue, Label: "Light blue"},
			},
			Help: "The background is replaced with this plain color. AR and US expect white.",
		},
		{
			Key:     idPhotoOptionCopies,
			Label:   "Copies",
			Kind:    models.RecipeOptionInteger,
			Min:     &copiesMin,
			Max:     &copiesMax,
			Default: idPhotoDefaultCopies,
			Help:    "Photos to place on the 10 × 15 cm sheets; extra copies add another sheet.",
		},
		{
			Key:     idPhotoOptionSheet,
			Label:   "Print sheet",
			Kind:    models.RecipeOptionEnum,
			Default: idPhotoSheet10x15,
			Values: []models.RecipeOptionChoice{
				{Value: idPhotoSheet10x15, Label: "10 × 15 cm at 300 DPI"},
			},
			Help: "One 10 × 15 cm sheet holds as many photos as fit without scaling.",
		},
		{
			Key:     idPhotoOptionExpand,
			Label:   "Face margin",
			Kind:    models.RecipeOptionInteger,
			Unit:    "%",
			Min:     &expandMin,
			Max:     &expandMax,
			Default: idPhotoDefaultExpandPct,
			Help:    "Extra room around the detected face so the crown and chin are not clipped.",
		},
	}
}

// resolveIDPhoto validates the input, options and output folder, and plans the
// exact photo and sheet destinations. Detection and low-resolution checks that
// need the face size only happen when the run starts.
func (s *Service) resolveIDPhoto(recipe *models.Recipe, req models.RecipeRequest) (*resolvedRecipe, *models.JobError) {
	inputs, inputErr := validateIDPhotoInputs(req.InputPaths)
	if inputErr != nil {
		return nil, inputErr
	}
	sourcePath := inputs[0]

	preset, presetErr := idPhotoPresetOption(req.Options)
	if presetErr != nil {
		return nil, presetErr
	}
	background, backgroundErr := idPhotoBackgroundOption(req.Options)
	if backgroundErr != nil {
		return nil, backgroundErr
	}
	copies, copiesErr := idPhotoCopiesOption(req.Options)
	if copiesErr != nil {
		return nil, copiesErr
	}
	if sheetErr := idPhotoSheetOption(req.Options); sheetErr != nil {
		return nil, sheetErr
	}
	expand, expandErr := idPhotoExpandOption(req.Options)
	if expandErr != nil {
		return nil, expandErr
	}

	outputDir, dirErr := resolveRecipeOutputDir(req.OutputDir, sourcePath)
	if dirErr != nil {
		return nil, dirErr
	}

	stem := idPhotoOutputStem(sourcePath)
	used := make(map[string]struct{}, 1+idPhotoMaxCopies)
	outputplan.MarkUsed(used, sourcePath)

	idPath, idAdjusted := outputplan.UniqueFilePath(outputDir, stem+idPhotoOutputSuffix, "jpg", used)
	warnings := make([]string, 0, 4)
	if idAdjusted {
		warnings = append(warnings, fmt.Sprintf(
			"%s already exists. Saving as %s.",
			stem+idPhotoOutputSuffix+".jpg",
			filepath.Base(idPath),
		))
	}

	sheet := planIDPhotoSheet(preset.PixelWidth(), preset.PixelHeight(), copies)
	sheetPaths := make([]string, 0, sheet.Pages)
	planned := make([]models.PlannedOutput, 0, 1+sheet.Pages)
	planned = append(planned, models.PlannedOutput{
		InputPath:   sourcePath,
		OutputPath:  idPath,
		OutputKind:  "file",
		OutputCount: 1,
	})
	for page := 1; page <= sheet.Pages; page++ {
		base := stem + idPhotoSheetSuffix
		if page > 1 {
			base = fmt.Sprintf("%s%s-%d", stem, idPhotoSheetSuffix, page)
		}
		sheetPath, adjusted := outputplan.UniqueFilePath(outputDir, base, "jpg", used)
		if adjusted {
			warnings = append(warnings, fmt.Sprintf(
				"%s.jpg already exists. Saving as %s.",
				base,
				filepath.Base(sheetPath),
			))
		}
		sheetPaths = append(sheetPaths, sheetPath)
		planned = append(planned, models.PlannedOutput{
			InputPath:   sourcePath,
			OutputPath:  sheetPath,
			OutputKind:  "file",
			OutputCount: 1,
		})
	}

	sourceWidth, sourceHeight := idPhotoSourceDimensions(sourcePath)
	if sourceWidth > 0 && sourceHeight > 0 && (sourceWidth < preset.PixelWidth() || sourceHeight < preset.PixelHeight()) {
		warnings = append(warnings, fmt.Sprintf(
			"Source is %d × %d px; a %s photo needs at least %d × %d px at 300 DPI. The run stops if the detected face is too small.",
			sourceWidth,
			sourceHeight,
			preset.Label,
			preset.PixelWidth(),
			preset.PixelHeight(),
		))
	}
	if preset.WhiteBackground && background != idPhotoBackgroundWhite {
		warnings = append(warnings, fmt.Sprintf(
			"The %s preset expects a plain white background; %s is guidance only.",
			preset.Label,
			background,
		))
	}
	warnings = append(warnings, idPhotoDisclaimer)

	return &resolvedRecipe{
		Recipe:         recipe,
		Inputs:         inputs,
		OutputDir:      outputDir,
		PlannedOutputs: planned,
		PlanMessage: fmt.Sprintf(
			"Ready to create a %s ID photo at 300 DPI plus %d print %s.",
			preset.Label,
			sheet.Pages,
			pluralizeSheet(sheet.Pages),
		),
		IDPhoto: &idPhotoResolution{
			SourcePath:    sourcePath,
			OutputDir:     outputDir,
			Preset:        preset,
			Background:    background,
			BackgroundHex: idPhotoBackgrounds[background],
			Copies:        copies,
			Expand:        expand,
			IDPath:        idPath,
			SheetPaths:    sheetPaths,
			Sheet:         sheet,
		},
		Warnings: warnings,
	}, nil
}

func validateIDPhotoInputs(rawInputs []string) ([]string, *models.JobError) {
	if len(rawInputs) == 0 {
		return nil, newRecipeError("RECIPE_INVALID_INPUT", "Choose one portrait photo for ID photo.", nil)
	}

	inputs := make([]string, 0, len(rawInputs))
	for _, rawInput := range rawInputs {
		inputPath := strings.TrimSpace(rawInput)
		if inputPath == "" {
			return nil, newRecipeError("RECIPE_INVALID_INPUT", "Every input must be an image file path.", nil)
		}
		inputs = append(inputs, inputPath)
	}

	if len(inputs) != 1 {
		return nil, newRecipeError(
			"RECIPE_INVALID_INPUT",
			"ID photo takes exactly one portrait. Remove the extra files.",
			nil,
		)
	}

	inputPath := inputs[0]
	if !supportsIDPhotoExtension(inputPath) {
		return nil, newRecipeError(
			"RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT",
			fmt.Sprintf("Only .jpg, .jpeg, .png, .webp and .tif images are supported: %s", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	info, err := os.Stat(inputPath)
	if err != nil {
		message := fmt.Sprintf("The source photo cannot be read: %s", filepath.Base(inputPath))
		if os.IsNotExist(err) {
			message = fmt.Sprintf("The source photo was not found: %s", filepath.Base(inputPath))
		}

		return nil, newRecipeError("RECIPE_INPUT_UNREADABLE", message, map[string]any{"inputPath": inputPath})
	}
	if !info.Mode().IsRegular() {
		return nil, newRecipeError(
			"RECIPE_INVALID_INPUT",
			fmt.Sprintf("The source is not a regular file: %s", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	width, height := idPhotoSourceDimensions(inputPath)
	if width <= 0 || height <= 0 {
		return nil, newRecipeError(
			"RECIPE_INPUT_UNREADABLE",
			fmt.Sprintf("Could not read the image dimensions for %s.", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	return inputs, nil
}

// idPhotoSourceDimensions reads the display dimensions, including EXIF-swapped
// orientation. It uses libvips first because inspect does not read TIFF, then
// falls back to inspect for formats libvips cannot probe.
func idPhotoSourceDimensions(path string) (int, int) {
	payload, readErr := os.ReadFile(path)
	if readErr == nil {
		if metadata, metaErr := bimg.Metadata(payload); metaErr == nil && metadata.Size.Width > 0 && metadata.Size.Height > 0 {
			width := metadata.Size.Width
			height := metadata.Size.Height
			orientation := metadata.Orientation
			if orientation == 0 {
				orientation = metadata.EXIF.Orientation
			}
			if orientation >= 5 && orientation <= 8 {
				width, height = height, width
			}

			return width, height
		}
	}

	info := inspect.InspectFile(path)
	return info.Width, info.Height
}

func supportsIDPhotoExtension(inputPath string) bool {
	switch strings.ToLower(filepath.Ext(inputPath)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

// idPhotoPresetOption reads options.preset, defaulting to the EU preset.
func idPhotoPresetOption(options map[string]any) (idPhotoPreset, *models.JobError) {
	value := idPhotoPresetEU
	if raw, exists := options[idPhotoOptionPreset]; exists && raw != nil {
		text, ok := raw.(string)
		if !ok {
			return idPhotoPreset{}, idPhotoOptionError(idPhotoOptionPreset, "one of: ar, eu, us")
		}
		value = strings.TrimSpace(text)
	}

	preset, found := idPhotoPresets[value]
	if !found {
		return idPhotoPreset{}, newRecipeError(
			"RECIPE_OPTION_INVALID_VALUE",
			"Option 'preset' must be one of: ar, eu, us.",
			map[string]any{"option": idPhotoOptionPreset, "value": value},
		)
	}

	return preset, nil
}

// idPhotoBackgroundOption reads options.background, defaulting to white.
func idPhotoBackgroundOption(options map[string]any) (string, *models.JobError) {
	value := idPhotoBackgroundWhite
	if raw, exists := options[idPhotoOptionBackground]; exists && raw != nil {
		text, ok := raw.(string)
		if !ok {
			return "", idPhotoOptionError(idPhotoOptionBackground, "one of: white, light-gray, light-blue")
		}
		value = strings.TrimSpace(text)
	}

	if _, found := idPhotoBackgrounds[value]; !found {
		return "", newRecipeError(
			"RECIPE_OPTION_INVALID_VALUE",
			"Option 'background' must be one of: white, light-gray, light-blue.",
			map[string]any{"option": idPhotoOptionBackground, "value": value},
		)
	}

	return value, nil
}

// idPhotoCopiesOption reads options.copies, defaulting to six whole photos.
func idPhotoCopiesOption(options map[string]any) (int, *models.JobError) {
	value := idPhotoDefaultCopies
	if raw, exists := options[idPhotoOptionCopies]; exists && raw != nil {
		number, ok := numericOption(raw)
		if !ok || math.Trunc(number) != number {
			return 0, idPhotoOptionError(idPhotoOptionCopies, "a whole number between 1 and 12")
		}
		value = int(number)
	}
	if value < 1 || value > idPhotoMaxCopies {
		return 0, newRecipeError(
			"RECIPE_OPTION_OUT_OF_RANGE",
			fmt.Sprintf("Option 'copies' must be between 1 and %d.", idPhotoMaxCopies),
			map[string]any{"option": idPhotoOptionCopies, "value": value},
		)
	}

	return value, nil
}

// idPhotoSheetOption accepts only the documented 10 × 15 cm sheet.
func idPhotoSheetOption(options map[string]any) *models.JobError {
	value := idPhotoSheet10x15
	if raw, exists := options[idPhotoOptionSheet]; exists && raw != nil {
		text, ok := raw.(string)
		if !ok {
			return idPhotoOptionError(idPhotoOptionSheet, idPhotoSheet10x15)
		}
		value = strings.TrimSpace(text)
	}
	if value != idPhotoSheet10x15 {
		return newRecipeError(
			"RECIPE_OPTION_INVALID_VALUE",
			"Option 'sheet' must be: 10x15.",
			map[string]any{"option": idPhotoOptionSheet, "value": value},
		)
	}

	return nil
}

// idPhotoExpandOption reads the face margin percentage and returns the 0-0.5
// fraction the crop math uses.
func idPhotoExpandOption(options map[string]any) (float64, *models.JobError) {
	value := idPhotoDefaultExpandPct
	if raw, exists := options[idPhotoOptionExpand]; exists && raw != nil {
		number, ok := numericOption(raw)
		if !ok || math.Trunc(number) != number {
			return 0, idPhotoOptionError(idPhotoOptionExpand, "a whole percentage between 0 and 50")
		}
		value = int(number)
	}
	if value < 0 || value > idPhotoMaxExpandPct {
		return 0, newRecipeError(
			"RECIPE_OPTION_OUT_OF_RANGE",
			fmt.Sprintf("Option 'expand' must be between 0 and %d%%.", idPhotoMaxExpandPct),
			map[string]any{"option": idPhotoOptionExpand, "value": value},
		)
	}

	return float64(value) / 100, nil
}

func idPhotoOptionError(option, expected string) *models.JobError {
	return newRecipeError(
		"RECIPE_OPTION_INVALID_TYPE",
		fmt.Sprintf("Option '%s' must be %s.", option, expected),
		map[string]any{"option": option},
	)
}

func idPhotoOutputStem(sourcePath string) string {
	stem := recipeSourceStem(sourcePath)
	if stem == "" {
		return idPhotoFallbackStem
	}

	return stem
}

func pluralizeSheet(count int) string {
	if count == 1 {
		return "sheet"
	}

	return "sheets"
}

// idPhotoSheetPlan is the deterministic grid for one 10 × 15 cm sheet: how many
// photos fit per sheet and how many sheets a copy count needs.
type idPhotoSheetPlan struct {
	Columns  int
	Rows     int
	PerSheet int
	Pages    int
}

// planIDPhotoSheet computes the largest unscaled grid that fits inside the
// sheet margins. Photos are never shrunk to fit: extra copies add sheets.
func planIDPhotoSheet(tileWidth, tileHeight, copies int) idPhotoSheetPlan {
	columns := (idPhotoSheetWidthPX - 2*idPhotoSheetMarginPX + idPhotoSheetGapPX) / (tileWidth + idPhotoSheetGapPX)
	if columns < 1 {
		columns = 1
	}
	rows := (idPhotoSheetHeightPX - 2*idPhotoSheetMarginPX + idPhotoSheetGapPX) / (tileHeight + idPhotoSheetGapPX)
	if rows < 1 {
		rows = 1
	}

	perSheet := columns * rows
	pages := (copies + perSheet - 1) / perSheet

	return idPhotoSheetPlan{Columns: columns, Rows: rows, PerSheet: perSheet, Pages: pages}
}

// idPhotoTileRects lays count tiles on one sheet inside a centered grid. The
// last page of a multi-page job centers the rows it actually uses.
func idPhotoTileRects(plan idPhotoSheetPlan, tileWidth, tileHeight, count int) []image.Rectangle {
	if count > plan.PerSheet {
		count = plan.PerSheet
	}
	if count <= 0 {
		return nil
	}

	rows := plan.Rows
	if used := (count + plan.Columns - 1) / plan.Columns; used < rows {
		rows = used
	}
	columns := plan.Columns
	if used := (count + rows - 1) / rows; used < columns {
		columns = used
	}

	gridWidth := columns*tileWidth + (columns-1)*idPhotoSheetGapPX
	gridHeight := rows*tileHeight + (rows-1)*idPhotoSheetGapPX

	startX := (idPhotoSheetWidthPX - gridWidth) / 2
	startY := (idPhotoSheetHeightPX - gridHeight) / 2

	rects := make([]image.Rectangle, 0, count)
	for index := 0; index < count; index++ {
		column := index % columns
		row := index / columns
		left := startX + column*(tileWidth+idPhotoSheetGapPX)
		top := startY + row*(tileHeight+idPhotoSheetGapPX)
		rects = append(rects, image.Rect(left, top, left+tileWidth, top+tileHeight))
	}

	return rects
}

// idPhotoCrop is the source rectangle a preset needs, in floating point so the
// tests can assert the head ratio and eye line without rounding noise.
type idPhotoCrop struct {
	Left          float64
	Top           float64
	Width         float64
	Height        float64
	HeadBoxLeft   float64
	HeadBoxTop    float64
	HeadBoxWidth  float64
	HeadBoxHeight float64
	EyeY          float64
	ScaleX        float64
	ScaleY        float64
}

// computeIDPhotoCrop turns one detected face box into the crop a preset needs.
// The expanded face box stands in for the head (YuNet stops near the forehead);
// the crop is centered horizontally and the eye line is placed at the preset
// fraction from the top. Crop coordinates are clamped to the source bounds.
func computeIDPhotoCrop(sourceWidth, sourceHeight int, face anonymize.Detection, preset idPhotoPreset, expand float64) (idPhotoCrop, *models.JobError) {
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return idPhotoCrop{}, newRecipeError(
			"RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW",
			"Could not read the source photo dimensions.",
			nil,
		)
	}
	if face.W <= 0 || face.H <= 0 {
		return idPhotoCrop{}, newRecipeError("RECIPE_ID_PHOTO_NO_FACE", "The detected face has no usable size.", nil)
	}
	if expand < 0 {
		expand = 0
	}
	if expand > 0.5 {
		expand = 0.5
	}

	headWidth := face.W * (1 + 2*expand)
	headHeight := face.H * (1 + 2*expand)
	cropHeight := headHeight / preset.HeadRatio
	cropWidth := cropHeight * float64(preset.PixelWidth()) / float64(preset.PixelHeight())
	scaleX := float64(preset.PixelWidth()) / cropWidth
	scaleY := float64(preset.PixelHeight()) / cropHeight

	if cropWidth > float64(sourceWidth) || cropHeight > float64(sourceHeight) {
		return idPhotoCrop{}, newRecipeError(
			"RECIPE_ID_PHOTO_FRAMING",
			fmt.Sprintf(
				"The photo is too tight for a %s ID photo. Leave more space above the head and around the shoulders.",
				preset.Label,
			),
			map[string]any{
				"sourceWidth":  sourceWidth,
				"sourceHeight": sourceHeight,
				"cropWidth":    int(math.Round(cropWidth)),
				"cropHeight":   int(math.Round(cropHeight)),
				"preset":       preset.ID,
			},
		)
	}
	if cropWidth < float64(preset.PixelWidth()) || cropHeight < float64(preset.PixelHeight()) {
		return idPhotoCrop{}, newRecipeError(
			"RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW",
			fmt.Sprintf(
				"The face is too small for a %s photo at 300 DPI. The photo needs at least %d × %d px of head detail; use a higher-resolution portrait.",
				preset.Label,
				preset.PixelWidth(),
				preset.PixelHeight(),
			),
			map[string]any{
				"preset":         preset.ID,
				"requiredWidth":  preset.PixelWidth(),
				"requiredHeight": preset.PixelHeight(),
				"cropWidth":      int(math.Round(cropWidth)),
				"cropHeight":     int(math.Round(cropHeight)),
			},
		)
	}

	headLeft := face.X - face.W*expand
	headTop := face.Y - face.H*expand
	eyeY := headTop + idPhotoEyeWithinHead*headHeight

	left := face.X + face.W/2 - cropWidth/2
	top := eyeY - preset.EyeLineFromTop*cropHeight

	// A small rounding clamp is harmless; a real overshoot means the source has
	// no headroom (or no room beside the face) and the eye line would silently
	// drift, so refuse instead of hiding it.
	const tolerance = 0.02
	if left < -tolerance*cropWidth || top < -tolerance*cropHeight ||
		left+cropWidth > float64(sourceWidth)+tolerance*cropWidth ||
		top+cropHeight > float64(sourceHeight)+tolerance*cropHeight {
		return idPhotoCrop{}, newRecipeError(
			"RECIPE_ID_PHOTO_FRAMING",
			fmt.Sprintf(
				"The photo has no room for a %s ID photo with the required head placement. Leave more space above the head and around the shoulders.",
				preset.Label,
			),
			map[string]any{
				"sourceWidth":  sourceWidth,
				"sourceHeight": sourceHeight,
				"cropWidth":    int(math.Round(cropWidth)),
				"cropHeight":   int(math.Round(cropHeight)),
				"preset":       preset.ID,
			},
		)
	}

	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if left+cropWidth > float64(sourceWidth) {
		left = float64(sourceWidth) - cropWidth
	}
	if top+cropHeight > float64(sourceHeight) {
		top = float64(sourceHeight) - cropHeight
	}

	return idPhotoCrop{
		Left:          left,
		Top:           top,
		Width:         cropWidth,
		Height:        cropHeight,
		HeadBoxLeft:   headLeft,
		HeadBoxTop:    headTop,
		HeadBoxWidth:  headWidth,
		HeadBoxHeight: headHeight,
		EyeY:          eyeY,
		ScaleX:        scaleX,
		ScaleY:        scaleY,
	}, nil
}

// Rect is the integer source rectangle to crop, clamped so rounding can never
// read past the source.
func (c idPhotoCrop) Rect(sourceWidth, sourceHeight int) image.Rectangle {
	left := int(math.Round(c.Left))
	top := int(math.Round(c.Top))
	width := int(math.Round(c.Width))
	height := int(math.Round(c.Height))

	if width > sourceWidth {
		width = sourceWidth
	}
	if height > sourceHeight {
		height = sourceHeight
	}
	if left+width > sourceWidth {
		left = sourceWidth - width
	}
	if top+height > sourceHeight {
		top = sourceHeight - height
	}
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}

	return image.Rect(left, top, left+width, top+height)
}

// selectIDPhotoFace keeps the largest face and refuses the photo when a second
// face is big enough to make the subject ambiguous. ignored reports how many
// clearly smaller background faces were left out.
func selectIDPhotoFace(faces []anonymize.Detection) (anonymize.Detection, int, *models.JobError) {
	if len(faces) == 0 {
		return anonymize.Detection{}, 0, newRecipeError(
			"RECIPE_ID_PHOTO_NO_FACE",
			"No face was detected. Use a portrait where the face is clearly visible and facing the camera.",
			nil,
		)
	}

	sorted := append([]anonymize.Detection(nil), faces...)
	sort.SliceStable(sorted, func(left, right int) bool {
		return sorted[left].W*sorted[left].H > sorted[right].W*sorted[right].H
	})

	largest := sorted[0]
	largestArea := largest.W * largest.H
	if len(sorted) > 1 && sorted[1].W*sorted[1].H >= largestArea*idPhotoMinFaceDominance {
		return anonymize.Detection{}, 0, newRecipeError(
			"RECIPE_ID_PHOTO_MULTIPLE_FACES",
			fmt.Sprintf(
				"%d faces were detected. An ID photo must show one person; use a portrait without bystanders.",
				len(sorted),
			),
			map[string]any{"faces": len(sorted)},
		)
	}

	return largest, len(sorted) - 1, nil
}

// idPhotoDetector is the detection seam. The default resolves the managed face
// pack; tests replace it so no model is needed.
func (s *Service) idPhotoDetectorFn() func(context.Context, string) (anonymize.FaceDetection, *models.JobError) {
	if s.idPhotoDetector != nil {
		return s.idPhotoDetector
	}

	return defaultIDPhotoDetector
}

// idPhotoBackgroundFn is the background replacement seam. The default resolves
// the managed RemBG pack; tests replace it so no model is needed.
func (s *Service) idPhotoBackgroundFn() func(context.Context, string, string, string) *models.JobError {
	if s.idPhotoBackground != nil {
		return s.idPhotoBackground
	}

	return defaultIDPhotoBackground
}

func defaultIDPhotoDetector(ctx context.Context, sourcePath string) (anonymize.FaceDetection, *models.JobError) {
	detection, detectErr := ffimage.DetectFaceBoxes(ctx, sourcePath, idPhotoScoreThreshold)
	if detectErr != nil {
		return anonymize.FaceDetection{}, idPhotoEngineError(detectErr.Code, detectErr.Message, detectErr.Details, detectErr.Cause)
	}

	return detection, nil
}

func defaultIDPhotoBackground(ctx context.Context, inputPath, outputPath, backgroundColor string) *models.JobError {
	_, replaceErr := ffimage.ReplaceImageBackground(ctx, inputPath, outputPath, backgroundColor)
	if replaceErr != nil {
		return idPhotoEngineError(replaceErr.Code, replaceErr.Message, replaceErr.Details, replaceErr.Cause)
	}

	return nil
}

// idPhotoEngineError maps a managed engine failure to the canonical job error
// family. A missing pack is reported as a runtime dependency so the UI can send
// the user to Install / repair.
func idPhotoEngineError(code, message string, details map[string]any, cause error) *models.JobError {
	copied := make(map[string]any, len(details)+1)
	for key, value := range details {
		copied[key] = value
	}
	if cause != nil {
		copied["error"] = cause.Error()
	}

	switch code {
	case anonymize.CodeRuntimeUnavailable, anonymize.CodeModelUnavailable,
		ffimage.BackgroundRemoveCodeRuntimeUnavailable, ffimage.BackgroundRemoveCodeModelUnavailable:
		return models.NewJobError(models.ErrorCodeRuntimeDepMissing, code, message, copied)
	case anonymize.CodeInputUnsupported, ffimage.BackgroundRemoveCodeInputUnsupported:
		return models.NewJobError(models.ErrorCodeUnsupportedFormat, code, message, copied)
	case anonymize.CodeCancelled, ffimage.BackgroundRemoveCodeCancelled:
		return models.NewJobError(models.ErrorCodeCancelledByUser, code, message, copied)
	case anonymize.CodeInvalidInput, anonymize.CodeInputNotFound, anonymize.CodeInvalidOption,
		ffimage.BackgroundRemoveCodeInvalidInput, ffimage.BackgroundRemoveCodeInputNotFound,
		ffimage.BackgroundRemoveCodeInvalidOption, ffimage.BackgroundRemoveCodeOutputInvalid,
		ffimage.BackgroundRemoveCodeOutputExists:
		return models.NewJobError(models.ErrorCodeValidationInvalidInput, code, message, copied)
	default:
		return models.NewJobError(models.ErrorCodeExecIOTransient, code, message, copied)
	}
}

func (s *Service) executeIDPhoto(ctx context.Context, tracked *recipeJob, resolved *resolvedRecipe) {
	photo := resolved.IDPhoto
	if photo == nil || len(resolved.Recipe.Steps) != idPhotoStepCount {
		s.failJob(tracked, newRecipeError("RECIPE_INVALID_DEFINITION", "The ID photo recipe definition is invalid.", nil))
		return
	}
	if ctx.Err() != nil {
		s.cancelJob(tracked)
		return
	}

	detectStep := resolved.Recipe.Steps[idPhotoStepIndexDetect]
	backgroundStep := resolved.Recipe.Steps[idPhotoStepIndexBackground]
	composeStep := resolved.Recipe.Steps[idPhotoStepIndexCompose]

	tracked.begin(1)
	s.emitProgress(tracked, models.JobStatusRunning, detectStep.Name, "starting", fmt.Sprintf("Starting %s.", resolved.Recipe.Name), 5)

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

	created := make([]string, 0, 1+len(photo.SheetPaths))

	// Step 1: detect the subject face.
	s.emitProgress(tracked, models.JobStatusRunning, detectStep.Name, "detecting", "Looking for faces in the portrait.", 15)
	detection, detectErr := s.idPhotoDetectorFn()(ctx, photo.SourcePath)
	if detectErr != nil {
		s.failIDPhotoStep(ctx, tracked, detectStep, idPhotoStepIndexDetect, detectErr, created)
		return
	}
	if ctx.Err() != nil {
		s.cancelJob(tracked)
		return
	}

	face, ignoredFaces, faceErr := selectIDPhotoFace(detection.Faces)
	if faceErr != nil {
		s.failIDPhotoStep(ctx, tracked, detectStep, idPhotoStepIndexDetect, faceErr, created)
		return
	}

	detectMessage := "1 face detected."
	if ignoredFaces == 1 {
		detectMessage = "1 subject face detected; 1 smaller face ignored."
	} else if ignoredFaces > 1 {
		detectMessage = fmt.Sprintf("1 subject face detected; %d smaller faces ignored.", ignoredFaces)
	}
	tracked.setStep(idPhotoStepIndexDetect, models.RecipeStepResult{
		ID:      detectStep.ID,
		Name:    detectStep.Name,
		ToolID:  detectStep.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: detectMessage,
	})
	tracked.setCurrentStep(idPhotoStepIndexBackground + 1)

	// The decoded source is oriented like the bridge saw it, so the face box and
	// the crop share one coordinate space.
	source, sourceWidth, sourceHeight, decodeErr := decodeIDPhotoSource(photo.SourcePath)
	if decodeErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, decodeErr, created)
		return
	}

	crop, cropErr := computeIDPhotoCrop(sourceWidth, sourceHeight, face, photo.Preset, photo.Expand)
	if cropErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, cropErr, created)
		return
	}
	cropped := cropIDPhoto(source, crop.Rect(sourceWidth, sourceHeight))

	cropPath := filepath.Join(tempDir, "crop.png")
	if writeErr := writeIDPhotoPNG(cropPath, cropped); writeErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, writeErr, created)
		return
	}

	// Step 2: replace the background with the chosen color.
	s.emitProgress(tracked, models.JobStatusRunning, backgroundStep.Name, "running", fmt.Sprintf("Replacing the background with %s.", photo.Background), 40)
	backgroundPath := filepath.Join(tempDir, "background.png")
	if backgroundErr := s.idPhotoBackgroundFn()(ctx, cropPath, backgroundPath, photo.BackgroundHex); backgroundErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, backgroundErr, created)
		return
	}
	if ctx.Err() != nil {
		s.cancelJob(tracked)
		return
	}

	background, backgroundWidth, backgroundHeight, backgroundDecodeErr := decodeIDPhotoPNG(backgroundPath)
	if backgroundDecodeErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, backgroundDecodeErr, created)
		return
	}
	cropRect := crop.Rect(sourceWidth, sourceHeight)
	if backgroundWidth != cropRect.Dx() || backgroundHeight != cropRect.Dy() {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, newRecipeError(
			"RECIPE_ID_PHOTO_BACKGROUND_FAILED",
			fmt.Sprintf(
				"The background step changed the image size (%d × %d instead of %d × %d).",
				backgroundWidth,
				backgroundHeight,
				cropRect.Dx(),
				cropRect.Dy(),
			),
			map[string]any{"expectedWidth": cropRect.Dx(), "expectedHeight": cropRect.Dy()},
		), created)
		return
	}

	photoImage := resizeIDPhoto(background, photo.Preset.PixelWidth(), photo.Preset.PixelHeight())
	idPayload, encodeErr := encodeIDPhotoJPEG(photoImage)
	if encodeErr != nil {
		s.failIDPhotoStep(ctx, tracked, backgroundStep, idPhotoStepIndexBackground, newRecipeError(
			"RECIPE_ID_PHOTO_ENCODE_FAILED",
			fmt.Sprintf("Could not encode the ID photo: %v", encodeErr),
			nil,
		), created)
		return
	}

	tracked.setStep(idPhotoStepIndexBackground, models.RecipeStepResult{
		ID:      backgroundStep.ID,
		Name:    backgroundStep.Name,
		ToolID:  backgroundStep.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: fmt.Sprintf("Background replaced with %s.", photo.Background),
	})
	tracked.setCurrentStep(idPhotoStepIndexCompose + 1)

	// Step 3: publish the digital photo and every sheet.
	s.emitProgress(tracked, models.JobStatusRunning, composeStep.Name, "publishing", "Writing the ID photo.", 65)
	if publishErr := publishIDPhotoBytes(photo.IDPath, idPayload); publishErr != nil {
		s.failIDPhotoStep(ctx, tracked, composeStep, idPhotoStepIndexCompose, publishErr, created)
		return
	}
	created = append(created, photo.IDPath)

	outputs := []string{photo.IDPath}
	for index, sheetPath := range photo.SheetPaths {
		if ctx.Err() != nil {
			removeCreatedFiles(created)
			s.cancelJob(tracked)
			return
		}

		count := photo.Copies - index*photo.Sheet.PerSheet
		if count > photo.Sheet.PerSheet {
			count = photo.Sheet.PerSheet
		}
		sheetImage := composeIDPhotoSheet(photoImage, photo.Sheet, count)
		sheetPayload, sheetErr := encodeIDPhotoJPEG(sheetImage)
		if sheetErr != nil {
			s.failIDPhotoStep(ctx, tracked, composeStep, idPhotoStepIndexCompose, newRecipeError(
				"RECIPE_ID_PHOTO_ENCODE_FAILED",
				fmt.Sprintf("Could not encode print sheet %d: %v", index+1, sheetErr),
				nil,
			), created)
			return
		}
		s.emitProgress(
			tracked,
			models.JobStatusRunning,
			composeStep.Name,
			"publishing",
			fmt.Sprintf("Writing print sheet %d of %d.", index+1, len(photo.SheetPaths)),
			70+int(math.Round(float64(index+1)/float64(len(photo.SheetPaths))*15)),
		)
		if publishErr := publishIDPhotoBytes(sheetPath, sheetPayload); publishErr != nil {
			s.failIDPhotoStep(ctx, tracked, composeStep, idPhotoStepIndexCompose, publishErr, created)
			return
		}
		created = append(created, sheetPath)
		outputs = append(outputs, sheetPath)
	}

	s.emitProgress(tracked, models.JobStatusRunning, composeStep.Name, "verifying", "Verifying the exact pixel sizes.", 90)
	report := addIDPhotoDimensionChecks(verify.VerifyPaths(outputs), photo)
	if ignoredFaces > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d smaller %s ignored; an ID photo must show one person.",
			ignoredFaces,
			pluralizeFace(ignoredFaces),
		))
	}

	status := models.JobStatusSuccess
	message := fmt.Sprintf(
		"ID photo ready: %s at 300 DPI plus %d print %s. %s",
		photo.Preset.Label,
		len(photo.SheetPaths),
		pluralizeSheet(len(photo.SheetPaths)),
		idPhotoDisclaimer,
	)
	if !report.Success {
		status = models.JobStatusPartialSuccess
		message = fmt.Sprintf("ID photo ready, but verification reported: %s.", report.Message)
	}

	if s.history != nil {
		s.history.RecordOutputs(tracked.jobID(), idPhotoHistoryToolID, outputs)
	}

	tracked.setStep(idPhotoStepIndexCompose, models.RecipeStepResult{
		ID:      composeStep.ID,
		Name:    composeStep.Name,
		ToolID:  composeStep.ToolID,
		Status:  recipeStepStatusSuccess,
		Message: fmt.Sprintf("%d %s written.", len(outputs), pluralizeOutput(outputs)),
		Outputs: outputs,
	})

	tracked.finish(status, message, outputs, &report, nil, true)
	s.emitProgress(tracked, status, composeStep.Name, status, message, 100)
}

// failIDPhotoStep removes the outputs this run created, marks the failing step
// and never reports both a cancellation and a failure.
func (s *Service) failIDPhotoStep(ctx context.Context, tracked *recipeJob, step models.RecipeStep, stepIndex int, jobErr *models.JobError, created []string) {
	removeCreatedFiles(created)
	if isCancellation(ctx, jobErr) {
		s.cancelJob(tracked)
		return
	}

	tracked.setStep(stepIndex, failedRecipeStep(step, jobErr))
	message := "The ID photo recipe failed."
	if jobErr != nil && strings.TrimSpace(jobErr.Message) != "" {
		message = jobErr.Message
	}
	tracked.finish(models.JobStatusFailed, message, []string{}, nil, jobErr, false)
	s.emitTerminal(tracked, models.JobStatusFailed, step.Name, message)
}

func pluralizeFace(count int) string {
	if count == 1 {
		return "face was"
	}

	return "faces were"
}

func pluralizeOutput(outputs []string) string {
	if len(outputs) == 1 {
		return "file"
	}

	return "files"
}

// decodeIDPhotoSource decodes the source with its EXIF orientation applied, so
// the face box from the bridge and the crop pixels share one coordinate space.
func decodeIDPhotoSource(path string) (*image.NRGBA, int, int, *models.JobError) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, newRecipeError(
			"RECIPE_INPUT_UNREADABLE",
			fmt.Sprintf("Could not read %s.", filepath.Base(path)),
			map[string]any{"inputPath": path},
		)
	}

	oriented := payload
	if metadata, metaErr := bimg.Metadata(payload); metaErr == nil {
		orientation := metadata.Orientation
		if orientation == 0 {
			orientation = metadata.EXIF.Orientation
		}
		if orientation > 1 {
			rotated, rotateErr := bimg.NewImage(payload).AutoRotate()
			if rotateErr != nil {
				return nil, 0, 0, newRecipeError(
					"RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT",
					fmt.Sprintf("%s could not be oriented: %v", filepath.Base(path), rotateErr),
					map[string]any{"inputPath": path},
				)
			}
			oriented = rotated
		}
	}

	decoded, _, decodeErr := image.Decode(bytes.NewReader(oriented))
	if decodeErr != nil {
		converted, convertErr := bimg.NewImage(oriented).Convert(bimg.PNG)
		if convertErr != nil {
			return nil, 0, 0, newRecipeError(
				"RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT",
				fmt.Sprintf("%s could not be decoded: %v", filepath.Base(path), decodeErr),
				map[string]any{"inputPath": path},
			)
		}
		decoded, decodeErr = png.Decode(bytes.NewReader(converted))
		if decodeErr != nil {
			return nil, 0, 0, newRecipeError(
				"RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT",
				fmt.Sprintf("%s could not be decoded: %v", filepath.Base(path), decodeErr),
				map[string]any{"inputPath": path},
			)
		}
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(bounds)
	xdraw.Draw(nrgba, bounds, decoded, bounds.Min, xdraw.Src)

	return nrgba, bounds.Dx(), bounds.Dy(), nil
}

// decodeIDPhotoPNG reads the background step output and verifies it decodes.
func decodeIDPhotoPNG(path string) (*image.NRGBA, int, int, *models.JobError) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, newRecipeError(
			"RECIPE_ID_PHOTO_BACKGROUND_FAILED",
			fmt.Sprintf("Could not read the background step output: %v", err),
			nil,
		)
	}
	defer func() {
		_ = file.Close()
	}()

	decoded, decodeErr := png.Decode(file)
	if decodeErr != nil {
		return nil, 0, 0, newRecipeError(
			"RECIPE_ID_PHOTO_BACKGROUND_FAILED",
			fmt.Sprintf("The background step did not produce a readable PNG: %v", decodeErr),
			nil,
		)
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(bounds)
	xdraw.Draw(nrgba, bounds, decoded, bounds.Min, xdraw.Src)

	return nrgba, bounds.Dx(), bounds.Dy(), nil
}

// cropIDPhoto copies the requested source rectangle into its own image.
func cropIDPhoto(source *image.NRGBA, rect image.Rectangle) *image.NRGBA {
	rect = rect.Intersect(source.Bounds())
	target := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	xdraw.Draw(target, target.Bounds(), source, rect.Min, xdraw.Src)

	return target
}

// resizeIDPhoto scales the cropped photo to the exact preset pixels.
func resizeIDPhoto(source image.Image, width, height int) *image.NRGBA {
	target := image.NewNRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(target, target.Bounds(), source, source.Bounds(), xdraw.Src, nil)

	return target
}

func encodeIDPhotoJPEG(source image.Image) ([]byte, error) {
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, source, &jpeg.Options{Quality: idPhotoJPEGQuality}); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func writeIDPhotoPNG(path string, source image.Image) *models.JobError {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		return newRecipeError(
			"RECIPE_ID_PHOTO_WRITE_FAILED",
			fmt.Sprintf("Could not prepare the cropped photo: %v", err),
			nil,
		)
	}
	if err := fsx.WriteAtomic(path, buffer.Bytes(), 0o644); err != nil {
		return newRecipeError(
			"RECIPE_ID_PHOTO_WRITE_FAILED",
			fmt.Sprintf("Could not write the cropped photo: %v", err),
			map[string]any{"path": path},
		)
	}

	return nil
}

// publishIDPhotoBytes writes a JPEG next to its destination and never
// overwrites an existing file.
func publishIDPhotoBytes(path string, payload []byte) *models.JobError {
	if _, statErr := os.Stat(path); statErr == nil {
		return newRecipeError(
			"RECIPE_OUTPUT_EXISTS",
			fmt.Sprintf("%s already exists. Choose another output folder.", filepath.Base(path)),
			map[string]any{"outputPath": path},
		)
	} else if !os.IsNotExist(statErr) {
		return newRecipeError(
			"RECIPE_ID_PHOTO_WRITE_FAILED",
			fmt.Sprintf("%s cannot be accessed.", filepath.Base(path)),
			map[string]any{"outputPath": path},
		)
	}

	if err := fsx.WriteAtomic(path, payload, 0o644); err != nil {
		return newRecipeError(
			"RECIPE_ID_PHOTO_WRITE_FAILED",
			fmt.Sprintf("Could not save %s: %v", filepath.Base(path), err),
			map[string]any{"outputPath": path},
		)
	}

	return nil
}

// idPhotoGuideColor marks the cut line around each photo on a print sheet.
var idPhotoGuideColor = color.NRGBA{R: 150, G: 150, B: 150, A: 255}

// composeIDPhotoSheet places count copies of the exact photo on one white
// 10 × 15 cm sheet and draws a cut guide around each tile.
func composeIDPhotoSheet(photo image.Image, plan idPhotoSheetPlan, count int) *image.NRGBA {
	sheet := image.NewNRGBA(image.Rect(0, 0, idPhotoSheetWidthPX, idPhotoSheetHeightPX))
	xdraw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.White), image.Point{}, xdraw.Src)

	rects := idPhotoTileRects(plan, photo.Bounds().Dx(), photo.Bounds().Dy(), count)
	for _, rect := range rects {
		xdraw.Draw(sheet, rect, photo, photo.Bounds().Min, xdraw.Src)
	}
	for _, rect := range rects {
		drawIDPhotoCutGuide(sheet, rect)
	}

	return sheet
}

// drawIDPhotoCutGuide draws a one-pixel rectangle around a tile, offset into the
// gap so the guide never covers the photo. The guide is clipped to the sheet.
func drawIDPhotoCutGuide(sheet *image.NRGBA, tile image.Rectangle) {
	const offset = idPhotoCutGuideInsetPX
	guide := image.Rect(
		tile.Min.X-offset,
		tile.Min.Y-offset,
		tile.Max.X+offset,
		tile.Max.Y+offset,
	).Intersect(sheet.Bounds())
	if guide.Empty() {
		return
	}

	for x := guide.Min.X; x < guide.Max.X; x++ {
		sheet.SetNRGBA(x, guide.Min.Y, idPhotoGuideColor)
		sheet.SetNRGBA(x, guide.Max.Y-1, idPhotoGuideColor)
	}
	for y := guide.Min.Y; y < guide.Max.Y; y++ {
		sheet.SetNRGBA(guide.Min.X, y, idPhotoGuideColor)
		sheet.SetNRGBA(guide.Max.X-1, y, idPhotoGuideColor)
	}
}

// addIDPhotoDimensionChecks appends one exact-pixel-size check per output. A
// mismatch fails the report instead of passing a silently upscaled photo.
func addIDPhotoDimensionChecks(report models.VerificationReport, photo *idPhotoResolution) models.VerificationReport {
	failed := false
	for index := range report.Outputs {
		output := &report.Outputs[index]
		wantWidth := idPhotoSheetWidthPX
		wantHeight := idPhotoSheetHeightPX
		if output.Path == photo.IDPath {
			wantWidth = photo.Preset.PixelWidth()
			wantHeight = photo.Preset.PixelHeight()
		}

		actual := inspect.InspectFile(output.Path)
		passed := actual.Width == wantWidth && actual.Height == wantHeight
		detail := ""
		if !passed {
			failed = true
			detail = fmt.Sprintf("expected %d × %d px at 300 DPI", wantWidth, wantHeight)
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: expected %d × %d px, got %d × %d px",
				filepath.Base(output.Path),
				wantWidth,
				wantHeight,
				actual.Width,
				actual.Height,
			))
		}

		output.Checks = append(output.Checks, models.VerificationCheck{
			Key:    idPhotoDimensionCheck,
			Label:  "Exact print size",
			Passed: passed,
			Value:  fmt.Sprintf("%d × %d px", actual.Width, actual.Height),
			Detail: detail,
		})
	}

	if failed {
		report.Success = false
		report.Message = "verification failed: ID photo dimensions do not match the plan"
	}

	return report
}
