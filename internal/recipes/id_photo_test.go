package recipes

import (
	"context"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/anonymize"
	"golang.org/x/image/tiff"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/toolchain"
)

// idPhotoTestFace is a plausible portrait face box for a 2400 × 3200 source:
// the head sits slightly above centre and leaves room for shoulders.
var idPhotoTestFace = anonymize.Detection{X: 950, Y: 800, W: 500, H: 650, Score: 0.98}

func newIDPhotoTestService(t *testing.T) (*Service, *eventRecorder) {
	t.Helper()

	service, _, recorder := newTestServiceWith(t, func(reg *registry.Registry) {})
	return service, recorder
}

// stubIDPhotoDetector returns fixed source geometry and face boxes without
// running the ONNX model.
func stubIDPhotoDetector(width, height int, faces ...anonymize.Detection) func(context.Context, string) (anonymize.FaceDetection, *models.JobError) {
	return func(context.Context, string) (anonymize.FaceDetection, *models.JobError) {
		return anonymize.FaceDetection{Width: width, Height: height, Faces: faces}, nil
	}
}

// stubIDPhotoBackground fills the cropped photo with the requested background
// color, exactly like the managed rembg pass does after segmentation.
func stubIDPhotoBackground(t *testing.T) func(context.Context, string, string, string) *models.JobError {
	t.Helper()

	return func(_ context.Context, inputPath, outputPath, backgroundColor string) *models.JobError {
		file, err := os.Open(inputPath)
		if err != nil {
			return newRecipeError("STUB_READ_FAILED", err.Error(), nil)
		}
		decoded, decodeErr := png.Decode(file)
		_ = file.Close()
		if decodeErr != nil {
			return newRecipeError("STUB_DECODE_FAILED", decodeErr.Error(), nil)
		}

		red, green, blue, colorErr := parseIDPhotoTestColor(backgroundColor)
		if colorErr != nil {
			return newRecipeError("STUB_COLOR_FAILED", colorErr.Error(), nil)
		}

		filled := image.NewNRGBA(decoded.Bounds())
		stddraw.Draw(filled, filled.Bounds(), image.NewUniform(color.NRGBA{R: red, G: green, B: blue, A: 255}), image.Point{}, stddraw.Src)

		out, createErr := os.Create(outputPath)
		if createErr != nil {
			return newRecipeError("STUB_WRITE_FAILED", createErr.Error(), nil)
		}
		encodeErr := png.Encode(out, filled)
		closeErr := out.Close()
		if encodeErr != nil {
			return newRecipeError("STUB_ENCODE_FAILED", encodeErr.Error(), nil)
		}
		if closeErr != nil {
			return newRecipeError("STUB_CLOSE_FAILED", closeErr.Error(), nil)
		}

		return nil
	}
}

func parseIDPhotoTestColor(value string) (uint8, uint8, uint8, error) {
	var red, green, blue uint8
	if _, err := fmt.Sscanf(value, "#%02x%02x%02x", &red, &green, &blue); err != nil {
		return 0, 0, 0, fmt.Errorf("parse color %q: %w", value, err)
	}

	return red, green, blue, nil
}

func TestIDPhotoPresetPixelSizes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		preset string
		width  int
		height int
	}{
		{preset: idPhotoPresetAR, width: 472, height: 472},
		{preset: idPhotoPresetEU, width: 413, height: 531},
		{preset: idPhotoPresetUS, width: 600, height: 600},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.preset, func(t *testing.T) {
			t.Parallel()

			preset, found := idPhotoPresets[testCase.preset]
			if !found {
				t.Fatalf("preset %q is not declared", testCase.preset)
			}
			if preset.PixelWidth() != testCase.width || preset.PixelHeight() != testCase.height {
				t.Fatalf("pixels = %d × %d, want %d × %d", preset.PixelWidth(), preset.PixelHeight(), testCase.width, testCase.height)
			}
		})
	}
}

func TestIDPhotoSheetPlanUsesOnlyWholePhotos(t *testing.T) {
	t.Parallel()

	cases := []struct {
		preset      string
		copies      int
		wantColumns int
		wantRows    int
		wantPerPage int
		wantPages   int
	}{
		{preset: idPhotoPresetEU, copies: 6, wantColumns: 2, wantRows: 3, wantPerPage: 6, wantPages: 1},
		{preset: idPhotoPresetEU, copies: 12, wantColumns: 2, wantRows: 3, wantPerPage: 6, wantPages: 2},
		{preset: idPhotoPresetAR, copies: 6, wantColumns: 2, wantRows: 3, wantPerPage: 6, wantPages: 1},
		{preset: idPhotoPresetUS, copies: 6, wantColumns: 1, wantRows: 2, wantPerPage: 2, wantPages: 3},
		{preset: idPhotoPresetUS, copies: 1, wantColumns: 1, wantRows: 2, wantPerPage: 2, wantPages: 1},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(fmt.Sprintf("%s-%d", testCase.preset, testCase.copies), func(t *testing.T) {
			t.Parallel()

			preset := idPhotoPresets[testCase.preset]
			plan := planIDPhotoSheet(preset.PixelWidth(), preset.PixelHeight(), testCase.copies)
			if plan.Columns != testCase.wantColumns || plan.Rows != testCase.wantRows {
				t.Fatalf("grid = %d × %d, want %d × %d", plan.Columns, plan.Rows, testCase.wantColumns, testCase.wantRows)
			}
			if plan.PerSheet != testCase.wantPerPage || plan.Pages != testCase.wantPages {
				t.Fatalf("perSheet/pages = %d/%d, want %d/%d", plan.PerSheet, plan.Pages, testCase.wantPerPage, testCase.wantPages)
			}
		})
	}
}

func TestIDPhotoCropPlacesHeadRatioAndEyeLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		preset string
		source struct{ width, height int }
	}{
		{preset: idPhotoPresetEU, source: struct{ width, height int }{2400, 3200}},
		{preset: idPhotoPresetAR, source: struct{ width, height int }{2400, 3200}},
		{preset: idPhotoPresetUS, source: struct{ width, height int }{2400, 3200}},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.preset, func(t *testing.T) {
			t.Parallel()

			preset := idPhotoPresets[testCase.preset]
			crop, cropErr := computeIDPhotoCrop(testCase.source.width, testCase.source.height, idPhotoTestFace, preset, 0.2)
			if cropErr != nil {
				t.Fatalf("computeIDPhotoCrop: %+v", cropErr)
			}

			headRatio := crop.HeadBoxHeight * crop.ScaleY / float64(preset.PixelHeight())
			if diff := headRatio - preset.HeadRatio; diff > 1e-9 || diff < -1e-9 {
				t.Fatalf("head ratio = %.6f, want %.6f", headRatio, preset.HeadRatio)
			}

			eyeLine := (crop.EyeY - crop.Top) * crop.ScaleY / float64(preset.PixelHeight())
			if diff := eyeLine - preset.EyeLineFromTop; diff > 1e-9 || diff < -1e-9 {
				t.Fatalf("eye line = %.6f, want %.6f", eyeLine, preset.EyeLineFromTop)
			}

			center := crop.Left + crop.Width/2
			if diff := center - (idPhotoTestFace.X + idPhotoTestFace.W/2); diff > 1e-9 || diff < -1e-9 {
				t.Fatalf("crop center = %.3f, want %.3f", center, idPhotoTestFace.X+idPhotoTestFace.W/2)
			}

			rect := crop.Rect(testCase.source.width, testCase.source.height)
			if rect.Dx() < preset.PixelWidth() || rect.Dy() < preset.PixelHeight() {
				t.Fatalf("crop %d × %d cannot fill the %d × %d output", rect.Dx(), rect.Dy(), preset.PixelWidth(), preset.PixelHeight())
			}
			if rect.Max.X > testCase.source.width || rect.Max.Y > testCase.source.height {
				t.Fatalf("crop %v is outside the source", rect)
			}
		})
	}
}

func TestIDPhotoCropRefusesLowResolutionAndTightFraming(t *testing.T) {
	t.Parallel()

	smallFace := idPhotoTestFace
	smallFace.W = 100
	smallFace.H = 130
	if _, cropErr := computeIDPhotoCrop(800, 1000, smallFace, idPhotoPresets[idPhotoPresetEU], 0.2); cropErr == nil || cropErr.DetailCode != "RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW" {
		t.Fatalf("low-resolution error = %+v, want RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW", cropErr)
	}

	largeFace := anonymize.Detection{X: 50, Y: 50, W: 900, H: 900}
	if _, cropErr := computeIDPhotoCrop(1000, 1000, largeFace, idPhotoPresets[idPhotoPresetEU], 0.2); cropErr == nil || cropErr.DetailCode != "RECIPE_ID_PHOTO_FRAMING" {
		t.Fatalf("framing error = %+v, want RECIPE_ID_PHOTO_FRAMING", cropErr)
	}

	// The crop fits inside the source but the face touches the top-left corner,
	// so the required head placement would have to be clamped away.
	edgeFace := anonymize.Detection{X: 0, Y: 0, W: 300, H: 400}
	if _, cropErr := computeIDPhotoCrop(800, 800, edgeFace, idPhotoPresets[idPhotoPresetEU], 0.2); cropErr == nil || cropErr.DetailCode != "RECIPE_ID_PHOTO_FRAMING" {
		t.Fatalf("headroom error = %+v, want RECIPE_ID_PHOTO_FRAMING", cropErr)
	}
}

func TestSelectIDPhotoFacePrefersTheLargest(t *testing.T) {
	t.Parallel()

	small := anonymize.Detection{X: 100, Y: 100, W: 60, H: 80}
	large := anonymize.Detection{X: 500, Y: 500, W: 400, H: 520}

	face, ignored, faceErr := selectIDPhotoFace([]anonymize.Detection{small, large})
	if faceErr != nil {
		t.Fatalf("selectIDPhotoFace: %+v", faceErr)
	}
	if face != large {
		t.Fatalf("selected face = %+v, want the largest", face)
	}
	if ignored != 1 {
		t.Fatalf("ignored faces = %d, want 1", ignored)
	}

	if _, _, faceErr := selectIDPhotoFace([]anonymize.Detection{large, large}); faceErr == nil || faceErr.DetailCode != "RECIPE_ID_PHOTO_MULTIPLE_FACES" {
		t.Fatalf("ambiguous error = %+v, want RECIPE_ID_PHOTO_MULTIPLE_FACES", faceErr)
	}

	if _, _, faceErr := selectIDPhotoFace(nil); faceErr == nil || faceErr.DetailCode != "RECIPE_ID_PHOTO_NO_FACE" {
		t.Fatalf("no-face error = %+v, want RECIPE_ID_PHOTO_NO_FACE", faceErr)
	}
}

func TestComposeIDPhotoSheetDimensionsAndCutGuides(t *testing.T) {
	t.Parallel()

	preset := idPhotoPresets[idPhotoPresetEU]
	plan := planIDPhotoSheet(preset.PixelWidth(), preset.PixelHeight(), 1)
	photo := image.NewNRGBA(image.Rect(0, 0, preset.PixelWidth(), preset.PixelHeight()))
	stddraw.Draw(photo, photo.Bounds(), image.NewUniform(color.NRGBA{R: 20, G: 120, B: 200, A: 255}), image.Point{}, stddraw.Src)

	sheet := composeIDPhotoSheet(photo, plan, 1)
	if sheet.Bounds().Dx() != idPhotoSheetWidthPX || sheet.Bounds().Dy() != idPhotoSheetHeightPX {
		t.Fatalf("sheet = %d × %d, want %d × %d", sheet.Bounds().Dx(), sheet.Bounds().Dy(), idPhotoSheetWidthPX, idPhotoSheetHeightPX)
	}

	rects := idPhotoTileRects(plan, preset.PixelWidth(), preset.PixelHeight(), 1)
	if len(rects) != 1 {
		t.Fatalf("tiles = %d, want 1", len(rects))
	}
	tile := rects[0]

	if got := sheet.NRGBAAt(tile.Min.X+10, tile.Min.Y+10); got != (color.NRGBA{R: 20, G: 120, B: 200, A: 255}) {
		t.Fatalf("tile pixel = %+v, want the photo color", got)
	}
	if got := sheet.NRGBAAt(tile.Min.X-idPhotoCutGuideInsetPX, tile.Min.Y-idPhotoCutGuideInsetPX); got != idPhotoGuideColor {
		t.Fatalf("guide pixel = %+v, want %+v", got, idPhotoGuideColor)
	}
	if got := sheet.NRGBAAt(tile.Min.X-idPhotoCutGuideInsetPX*2, tile.Min.Y-idPhotoCutGuideInsetPX*2); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("outside pixel = %+v, want white", got)
	}
	if got := sheet.NRGBAAt(tile.Max.X+idPhotoCutGuideInsetPX-1, tile.Max.Y+idPhotoCutGuideInsetPX-1); got != idPhotoGuideColor {
		t.Fatalf("far guide pixel = %+v, want %+v", got, idPhotoGuideColor)
	}
}

func TestPlanIDPhotoDefaultPresetAndDisclaimer(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "portrait.png")
	writeRecipePNG(t, source, 2400, 3200, false)

	plan := service.Plan(models.RecipeRequest{RecipeID: RecipeIDIDPhoto, InputPaths: []string{source}})
	if !plan.Success {
		t.Fatalf("plan failed: %+v", plan.Error)
	}
	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %+v, want the ID photo and one sheet", plan.Outputs)
	}
	if filepath.Base(plan.Outputs[0].OutputPath) != "portrait_id.jpg" {
		t.Fatalf("ID output = %q, want portrait_id.jpg", plan.Outputs[0].OutputPath)
	}
	if filepath.Base(plan.Outputs[1].OutputPath) != "portrait_sheet.jpg" {
		t.Fatalf("sheet output = %q, want portrait_sheet.jpg", plan.Outputs[1].OutputPath)
	}
	if !warningsContain(plan.Warnings, idPhotoDisclaimer) {
		t.Fatalf("warnings = %+v, want the guidance disclaimer", plan.Warnings)
	}
}

func TestPlanIDPhotoCopiesAddSheets(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "portrait.png")
	writeRecipePNG(t, source, 2400, 3200, false)

	plan := service.Plan(models.RecipeRequest{
		RecipeID:   RecipeIDIDPhoto,
		InputPaths: []string{source},
		Options:    map[string]any{idPhotoOptionCopies: float64(12)},
	})
	if !plan.Success {
		t.Fatalf("plan failed: %+v", plan.Error)
	}
	if len(plan.Outputs) != 3 {
		t.Fatalf("outputs = %+v, want the photo plus two sheets", plan.Outputs)
	}
	if filepath.Base(plan.Outputs[2].OutputPath) != "portrait_sheet-2.jpg" {
		t.Fatalf("second sheet = %q, want portrait_sheet-2.jpg", plan.Outputs[2].OutputPath)
	}
}

func TestPlanIDPhotoReadsTIFFDimensions(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "portrait.tif")
	file, err := os.Create(source)
	if err != nil {
		t.Fatalf("create tiff: %v", err)
	}
	if err := tiff.Encode(file, image.NewNRGBA(image.Rect(0, 0, 2400, 3200)), nil); err != nil {
		_ = file.Close()
		t.Fatalf("encode tiff: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close tiff: %v", err)
	}

	plan := service.Plan(models.RecipeRequest{RecipeID: RecipeIDIDPhoto, InputPaths: []string{source}})
	if !plan.Success {
		t.Fatalf("plan failed: %+v", plan.Error)
	}
	if warningsContain(plan.Warnings, "Could not read") {
		t.Fatalf("warnings = %+v, want no dimension warning", plan.Warnings)
	}
}

func TestPlanIDPhotoWarnsOnLowResolution(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "tiny.png")
	writeRecipePNG(t, source, 300, 400, false)

	plan := service.Plan(models.RecipeRequest{RecipeID: RecipeIDIDPhoto, InputPaths: []string{source}})
	if !plan.Success {
		t.Fatalf("plan failed: %+v", plan.Error)
	}
	if !warningsContain(plan.Warnings, "needs at least") {
		t.Fatalf("warnings = %+v, want a low-resolution warning", plan.Warnings)
	}
}

func TestPlanIDPhotoRefusesUnsupportedFormat(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "portrait.gif")
	if err := os.WriteFile(source, []byte("GIF89a"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	plan := service.Plan(models.RecipeRequest{RecipeID: RecipeIDIDPhoto, InputPaths: []string{source}})
	if plan.Success || plan.Error == nil || plan.Error.DetailCode != "RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT" {
		t.Fatalf("plan = %+v, want RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT", plan)
	}
}

func TestPlanIDPhotoRejectsInvalidOptions(t *testing.T) {
	t.Parallel()

	service, _ := newIDPhotoTestService(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "portrait.png")
	writeRecipePNG(t, source, 2400, 3200, false)

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "preset", options: map[string]any{idPhotoOptionPreset: "xx"}, code: "RECIPE_OPTION_INVALID_VALUE"},
		{name: "background", options: map[string]any{idPhotoOptionBackground: "green"}, code: "RECIPE_OPTION_INVALID_VALUE"},
		{name: "sheet", options: map[string]any{idPhotoOptionSheet: "a4"}, code: "RECIPE_OPTION_INVALID_VALUE"},
		{name: "copies high", options: map[string]any{idPhotoOptionCopies: float64(13)}, code: "RECIPE_OPTION_OUT_OF_RANGE"},
		{name: "copies low", options: map[string]any{idPhotoOptionCopies: float64(0)}, code: "RECIPE_OPTION_OUT_OF_RANGE"},
		{name: "expand high", options: map[string]any{idPhotoOptionExpand: float64(51)}, code: "RECIPE_OPTION_OUT_OF_RANGE"},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			plan := service.Plan(models.RecipeRequest{
				RecipeID:   RecipeIDIDPhoto,
				InputPaths: []string{source},
				Options:    testCase.options,
			})
			if plan.Success || plan.Error == nil || plan.Error.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", plan.Error, testCase.code)
			}
		})
	}
}

func TestRunIDPhotoProducesExactSizes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		preset     string
		copies     int
		wantSheets int
	}{
		{preset: idPhotoPresetAR, copies: 6, wantSheets: 1},
		{preset: idPhotoPresetEU, copies: 6, wantSheets: 1},
		{preset: idPhotoPresetUS, copies: 6, wantSheets: 3},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.preset, func(t *testing.T) {
			t.Parallel()

			service, _ := newIDPhotoTestService(t)
			service.idPhotoDetector = stubIDPhotoDetector(2400, 3200, idPhotoTestFace)
			service.idPhotoBackground = stubIDPhotoBackground(t)

			dir := t.TempDir()
			source := filepath.Join(dir, "portrait.png")
			writeRecipePNG(t, source, 2400, 3200, false)

			response := service.Run(context.Background(), models.RecipeRequest{
				RecipeID:   RecipeIDIDPhoto,
				InputPaths: []string{source},
				Options: map[string]any{
					idPhotoOptionPreset: testCase.preset,
					idPhotoOptionCopies: float64(testCase.copies),
				},
			})
			if !response.Success {
				t.Fatalf("run rejected: %+v", response.Error)
			}

			result := waitForRecipeTerminal(t, service, response.JobID)
			if result.Status != models.JobStatusSuccess {
				t.Fatalf("status = %s (%+v), want success", result.Status, result.Error)
			}
			if len(result.Outputs) != 1+testCase.wantSheets {
				t.Fatalf("outputs = %+v, want %d", result.Outputs, 1+testCase.wantSheets)
			}
			if result.Verification == nil || !result.Verification.Success {
				t.Fatalf("verification = %+v, want success", result.Verification)
			}

			preset := idPhotoPresets[testCase.preset]
			idInfo := inspectIDPhotoOutput(t, result.Outputs[0])
			if idInfo.Width != preset.PixelWidth() || idInfo.Height != preset.PixelHeight() {
				t.Fatalf("ID size = %d × %d, want %d × %d", idInfo.Width, idInfo.Height, preset.PixelWidth(), preset.PixelHeight())
			}
			if testCase.preset == idPhotoPresetEU {
				// The stub background fills the whole crop, so a uniform white
				// photo proves the chosen color reached the managed step.
				assertIDPhotoCorner(t, result.Outputs[0], color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
			for _, sheetPath := range result.Outputs[1:] {
				sheetInfo := inspectIDPhotoOutput(t, sheetPath)
				if sheetInfo.Width != idPhotoSheetWidthPX || sheetInfo.Height != idPhotoSheetHeightPX {
					t.Fatalf("sheet size = %d × %d, want %d × %d", sheetInfo.Width, sheetInfo.Height, idPhotoSheetWidthPX, idPhotoSheetHeightPX)
				}
			}
		})
	}
}

func TestRunIDPhotoRefusals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		width      int
		height     int
		faces      []anonymize.Detection
		wantDetail string
	}{
		{
			name:       "no face",
			width:      2400,
			height:     3200,
			faces:      nil,
			wantDetail: "RECIPE_ID_PHOTO_NO_FACE",
		},
		{
			name:   "two faces",
			width:  2400,
			height: 3200,
			faces: []anonymize.Detection{
				idPhotoTestFace,
				{X: 1500, Y: 900, W: 400, H: 520},
			},
			wantDetail: "RECIPE_ID_PHOTO_MULTIPLE_FACES",
		},
		{
			name:       "low resolution",
			width:      800,
			height:     1000,
			faces:      []anonymize.Detection{{X: 350, Y: 300, W: 100, H: 130}},
			wantDetail: "RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW",
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			service, _ := newIDPhotoTestService(t)
			service.idPhotoDetector = stubIDPhotoDetector(testCase.width, testCase.height, testCase.faces...)
			service.idPhotoBackground = stubIDPhotoBackground(t)

			dir := t.TempDir()
			source := filepath.Join(dir, "portrait.png")
			writeRecipePNG(t, source, testCase.width, testCase.height, false)

			response := service.Run(context.Background(), models.RecipeRequest{
				RecipeID:   RecipeIDIDPhoto,
				InputPaths: []string{source},
			})
			if !response.Success {
				t.Fatalf("run rejected: %+v", response.Error)
			}

			result := waitForRecipeTerminal(t, service, response.JobID)
			if result.Status != models.JobStatusFailed {
				t.Fatalf("status = %s, want failed", result.Status)
			}
			if result.Error == nil || result.Error.DetailCode != testCase.wantDetail {
				t.Fatalf("error = %+v, want %s", result.Error, testCase.wantDetail)
			}
			if len(result.Outputs) != 0 {
				t.Fatalf("outputs = %+v, want none", result.Outputs)
			}
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatalf("read output dir: %v", readErr)
			}
			for _, entry := range entries {
				if strings.Contains(entry.Name(), "_id.jpg") || strings.Contains(entry.Name(), "_sheet") {
					t.Fatalf("refused run left an output behind: %s", entry.Name())
				}
			}
		})
	}
}

// TestIDPhotoModelFixture is the opt-in check against the real managed packs.
// Point FILEFORGE_FACE_FIXTURE at a portrait you own; no photo of a person ships
// with the repository.
func TestIDPhotoModelFixture(t *testing.T) {
	fixture := os.Getenv("FILEFORGE_FACE_FIXTURE")
	if fixture == "" {
		t.Skip("set FILEFORGE_FACE_FIXTURE to a portrait to run the real detection and background packs")
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture is not readable: %v", err)
	}

	dataDir, err := toolchain.DataDir()
	if err != nil {
		t.Skipf("managed data directory is unavailable: %v", err)
	}
	if ready, reason := toolchain.ManagedAnonymizeRuntimeState(dataDir); !ready {
		t.Skipf("face detection pack is not installed: %s", reason)
	}
	if _, ok := toolchain.ManagedAnonymizeModelPath(dataDir); !ok {
		t.Skip("the pinned face detection model is not installed")
	}
	if ready, reason := toolchain.ManagedRembgRuntimeState(dataDir); !ready {
		t.Skipf("background removal pack is not installed: %s", reason)
	}
	if _, ok := toolchain.ManagedRembgModelPath(dataDir, toolchain.DefaultRembgModel); !ok {
		t.Skip("the pinned background removal model is not installed")
	}

	service := NewService(registry.NewRegistry(), nil, nil)
	dir := t.TempDir()
	response := service.Run(context.Background(), models.RecipeRequest{
		RecipeID:   RecipeIDIDPhoto,
		InputPaths: []string{fixture},
		OutputDir:  dir,
	})
	if !response.Success {
		t.Fatalf("run rejected: %+v", response.Error)
	}

	result := waitForRecipeTerminal(t, service, response.JobID)
	if result.Status != models.JobStatusSuccess {
		t.Fatalf("status = %s (%+v), want success", result.Status, result.Error)
	}
	if len(result.Outputs) == 0 {
		t.Fatal("the model run produced no outputs")
	}
	info := inspectIDPhotoOutput(t, result.Outputs[0])
	preset := idPhotoPresets[idPhotoPresetEU]
	if info.Width != preset.PixelWidth() || info.Height != preset.PixelHeight() {
		t.Fatalf("ID size = %d × %d, want %d × %d", info.Width, info.Height, preset.PixelWidth(), preset.PixelHeight())
	}
}

func TestIDPhotoCanonicalErrorCodes(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"RECIPE_ID_PHOTO_NO_FACE":            models.ErrorCodeValidationInvalidInput,
		"RECIPE_ID_PHOTO_MULTIPLE_FACES":     models.ErrorCodeValidationInvalidInput,
		"RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW": models.ErrorCodeValidationInvalidInput,
		"RECIPE_ID_PHOTO_FRAMING":            models.ErrorCodeValidationInvalidInput,
		"RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT": models.ErrorCodeUnsupportedFormat,
		"RECIPE_ID_PHOTO_BACKGROUND_FAILED":  models.ErrorCodeExecIOTransient,
		"RECIPE_ID_PHOTO_ENCODE_FAILED":      models.ErrorCodeExecIOTransient,
		"RECIPE_ID_PHOTO_WRITE_FAILED":       models.ErrorCodeExecIOTransient,
	}

	for code, want := range cases {
		if got := models.CanonicalErrorCode(code); got != want {
			t.Fatalf("CanonicalErrorCode(%q) = %q, want %q", code, got, want)
		}
	}
}

func assertIDPhotoCorner(t *testing.T, path string, want color.NRGBA) {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open output %s: %v", path, err)
	}
	defer func() {
		_ = file.Close()
	}()
	decoded, _, decodeErr := image.Decode(file)
	if decodeErr != nil {
		t.Fatalf("decode output %s: %v", path, decodeErr)
	}
	got := color.NRGBAModel.Convert(decoded.At(decoded.Bounds().Min.X+2, decoded.Bounds().Min.Y+2)).(color.NRGBA)
	if got.R < want.R-8 || got.G < want.G-8 || got.B < want.B-8 {
		t.Fatalf("corner pixel = %+v, want approximately %+v", got, want)
	}
}

func inspectIDPhotoOutput(t *testing.T, path string) models.FileInfo {
	t.Helper()

	info := models.FileInfo{}
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open output %s: %v", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	config, _, decodeErr := image.DecodeConfig(file)
	if decodeErr != nil {
		t.Fatalf("decode output %s: %v", path, decodeErr)
	}
	info.Width = config.Width
	info.Height = config.Height

	return info
}
