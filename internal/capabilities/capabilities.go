// Package capabilities detects the external tools the local FileForge tools can
// use. Detection is best-effort: a missing optional tool is reported with
// guidance, never as an app failure, and nothing is installed or downloaded.
package capabilities

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/h2non/bimg"

	imagefmt "fileforge-desktop/internal/image"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/toolchain"
	"fileforge-desktop/internal/video/engine"
)

// Options injects the binary lookup, the OCR capability provider, the managed
// toolchain snapshot and the libvips build so tests can simulate a machine with
// a specific toolchain. A nil LookPath uses exec.LookPath; a nil OCR provider
// reports no language data, which keeps tests independent from the machine. A
// nil Managed runs the real toolchain detectors and a nil Vips reads bimg.
type Options struct {
	LookPath func(string) (string, error)
	OCR      func(context.Context) models.OCRCapabilitiesResponse
	Managed  func() ManagedRuntime
	Vips     func() (version string, formats int)
	// Formats overrides the HEIF/AVIF probe. Nil reads the cached libvips
	// probe in internal/image.
	Formats func() imagefmt.FormatSupport
}

// ManagedRuntime is the managed-toolchain snapshot rendered by the capability
// panel. It is a value, not a live service, so tests can inject a machine state.
type ManagedRuntime struct {
	DataDir              string
	DataDirError         error
	PDF2DOCX             bool
	RembgReady           bool
	RembgReason          string
	RembgModelReady      bool
	RembgModelReason     string
	UpscaleReady         bool
	UpscaleReason        string
	UpscaleModelReady    bool
	UpscaleModelReason   string
	UpscaleAnimeReady    bool
	UpscaleAnimeReason   string
	AnonymizeReady       bool
	AnonymizeReason      string
	AnonymizeModelReady  bool
	AnonymizeModelReason string
	Whisper              engine.TranscriptionCapabilities
}

// Detect probes the real machine: binaries through exec.LookPath, OCR
// languages through the PDF OCR detector, managed packs through the toolchain
// layout and libvips through the linked bimg build.
func Detect(ctx context.Context) models.LocalCapabilitiesResponse {
	return DetectWith(ctx, Options{OCR: pdf.OCRCapabilities})
}

// DetectWith probes the requested runtime with injectable dependencies.
func DetectWith(ctx context.Context, opts Options) models.LocalCapabilitiesResponse {
	if ctx == nil {
		ctx = context.Background()
	}

	lookPath := opts.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	ocr := opts.OCR
	if ocr == nil {
		ocr = func(context.Context) models.OCRCapabilitiesResponse {
			return models.OCRCapabilitiesResponse{}
		}
	}
	managed := opts.Managed
	if managed == nil {
		managed = detectManagedRuntime
	}
	vips := opts.Vips
	if vips == nil {
		vips = linkedVipsRuntime
	}
	formats := opts.Formats
	if formats == nil {
		formats = imagefmt.ImageFormatSupport
	}

	ocrCapabilities := ocr(ctx)
	languages := ocrCapabilities.Languages
	if languages == nil {
		languages = []string{}
	}

	binaryAvailable := func(name string) bool {
		_, err := lookPath(name)

		return err == nil
	}

	pdftoppm := binaryAvailable("pdftoppm")
	pdftotext := binaryAvailable("pdftotext")
	_, gs := toolchain.ResolveGhostscript(lookPath)
	_, sevenZip := toolchain.ResolveSevenZip(lookPath)
	ffmpeg := binaryAvailable("ffmpeg")
	ffprobe := binaryAvailable("ffprobe")
	cwebp := binaryAvailable("cwebp")

	tesseract := binaryAvailable("tesseract")
	tesseractDetail := "Not installed"
	tesseractSuggestion := ""
	tesseractAvailable := false
	switch {
	case !tesseract:
		tesseractSuggestion = "Install tesseract and at least one language pack (eng, spa, ...)."
	case len(languages) == 0:
		tesseractDetail = "Installed, but no language data was found"
		tesseractSuggestion = "Install tesseract and at least one language pack (eng, spa, ...)."
	default:
		tesseractAvailable = true
		tesseractDetail = "Languages: " + strings.ToUpper(strings.Join(languages, ", "))
	}

	verapdf := binaryAvailable("verapdf") || binaryAvailable("verapdf.bat")

	vipsVersion, vipsFormats := vips()
	vipsAvailable := strings.TrimSpace(vipsVersion) != "" && vipsFormats > 0
	vipsDetail := "Not available"
	if vipsAvailable {
		vipsDetail = fmt.Sprintf("libvips %s, %d formats", strings.TrimSpace(vipsVersion), vipsFormats)
	}

	formatSupport := formats()
	heifRead := formatSupport.ReadHEIF
	heifReadDetail := "Reads iPhone HEIC/HEIF photos (decode only; no HEVC encoder is bundled)"
	heifReadSuggestion := suggestion(heifRead, "Rebuild libvips with libheif (libde265/ffmpeg HEVC decoder) to read HEIC/HEIF.")
	avifRead := formatSupport.ReadAVIF
	avifReadDetail := "Reads AVIF images"
	avifReadSuggestion := suggestion(avifRead, "Rebuild libvips with libheif and an AV1 decoder (dav1d, aom or ffmpeg).")
	avifWrite := formatSupport.WriteAVIF
	avifWriteDetail := "Writes AVIF images"
	avifWriteSuggestion := suggestion(avifWrite, "Rebuild libvips with libheif and an AV1 encoder (aom, rav1e or SVT-AV1) to write AVIF.")

	managedState := managed()

	pdf2docxAvailable := managedState.PDF2DOCX
	pdf2docxDetail := "Not installed"
	pdf2docxSuggestion := ""
	if pdf2docxAvailable {
		pdf2docxDetail = "Managed pdf2docx environment"
	} else {
		pdf2docxSuggestion = pdf.PDFToDOCXUnavailableReason
	}

	rembgAvailable := managedState.RembgReady && managedState.RembgModelReady
	rembgDetail := "Not installed"
	rembgSuggestion := ""
	switch {
	case rembgAvailable:
		rembgDetail = "Background removal engine and model"
	case !managedState.RembgReady:
		rembgSuggestion = managedReason(managedState.RembgReason,
			"Run Install / repair to install the background removal engine.")
	case !managedState.RembgModelReady:
		rembgDetail = "Engine installed, but the model is not ready"
		rembgSuggestion = managedReason(managedState.RembgModelReason,
			"Run Install / repair to download the background removal model.")
	}

	upscaleAvailable := managedState.UpscaleReady && managedState.UpscaleModelReady && managedState.UpscaleAnimeReady
	upscaleDetail := "Not installed"
	upscaleSuggestion := ""
	switch {
	case upscaleAvailable:
		upscaleDetail = "Upscale engine and both models (photo and illustration)"
	case !managedState.UpscaleReady:
		upscaleSuggestion = managedReason(managedState.UpscaleReason,
			"Run Install / repair to install the upscale engine.")
	case !managedState.UpscaleModelReady:
		upscaleDetail = "Engine installed, but the photo model is not ready"
		upscaleSuggestion = managedReason(managedState.UpscaleModelReason,
			"Run Install / repair to download the photo upscale model.")
	case !managedState.UpscaleAnimeReady:
		upscaleDetail = "Engine installed, but the illustration model is not ready"
		upscaleSuggestion = managedReason(managedState.UpscaleAnimeReason,
			"Run Install / repair to download the illustration upscale model.")
	}

	anonymizeAvailable := managedState.AnonymizeReady && managedState.AnonymizeModelReady
	anonymizeDetail := "Not installed"
	anonymizeSuggestion := ""
	switch {
	case anonymizeAvailable:
		anonymizeDetail = "Face detection engine and model"
	case !managedState.AnonymizeReady:
		anonymizeSuggestion = managedReason(managedState.AnonymizeReason,
			"Run Install / repair to install the face detection engine.")
	case !managedState.AnonymizeModelReady:
		anonymizeDetail = "Engine installed, but the face detection model is not ready"
		anonymizeSuggestion = managedReason(managedState.AnonymizeModelReason,
			"Run Install / repair to download the face detection model.")
	}

	whisper := managedState.Whisper
	whisperAvailable := whisper.Available()
	whisperDetail := "Not installed"
	whisperSuggestion := "Install whisper.cpp and a GGML model, or run Install / repair."
	switch {
	case whisperAvailable:
		whisperDetail = "Model: " + whisper.ModelName
		whisperSuggestion = ""
	case whisper.WhisperPresent && !whisper.ModelPresent:
		whisperDetail = "Installed, but no model was found"
		whisperSuggestion = "Download a GGML model in Settings or run Install / repair."
	case !whisper.WhisperPresent && whisper.ModelPresent:
		whisperDetail = "Model found, but whisper-cli was not found"
		whisperSuggestion = "Install whisper.cpp or run Install / repair."
	}

	checks := []models.LocalCapability{
		{
			ID:         "pdftoppm",
			Label:      "pdftoppm",
			Available:  pdftoppm,
			Required:   true,
			Detail:     "OCR page rasterizer",
			Suggestion: suggestion(pdftoppm, "Install poppler-utils (pdftoppm) for local OCR."),
		},
		{
			ID:         "tesseract",
			Label:      "tesseract",
			Available:  tesseractAvailable,
			Required:   true,
			Detail:     tesseractDetail,
			Suggestion: tesseractSuggestion,
		},
		{
			ID:         "pdftotext",
			Label:      "pdftotext",
			Available:  pdftotext,
			Required:   false,
			Detail:     "OCR text-layer verification",
			Suggestion: suggestion(pdftotext, "Install poppler-utils for text verification; the OCR sidecar is used otherwise."),
		},
		{
			ID:         "gs",
			Label:      "gs",
			Available:  gs,
			Required:   false,
			Detail:     "PDF compression for target sizes",
			Suggestion: suggestion(gs, "Install Ghostscript (gswin64c on Windows) to reach PDF target sizes."),
		},
		{
			ID:         "verapdf",
			Label:      "veraPDF",
			Available:  verapdf,
			Required:   false,
			Detail:     "Authoritative PDF/A and PDF/UA validation",
			Suggestion: suggestion(verapdf, "Install Java 8-21 and the veraPDF CLI to enable authoritative PDF/A and PDF/UA validation."),
		},
		{
			ID:         "sevenzip",
			Label:      "7-Zip",
			Available:  sevenZip,
			Required:   false,
			Detail:     "Optional 7z, RAR, AES-256 ZIP and archive integrity checks",
			Suggestion: suggestion(sevenZip, "Install 7-Zip (7z or 7za) to create 7z or encrypted archives and extract RAR, 7z and split volumes."),
		},
		{
			ID:         "ffmpeg",
			Label:      "ffmpeg",
			Available:  ffmpeg,
			Required:   true,
			Detail:     "Video and audio conversion, trimming, merging and normalization",
			Suggestion: suggestion(ffmpeg, "Install ffmpeg for the video and audio tools."),
		},
		{
			ID:         "ffprobe",
			Label:      "ffprobe",
			Available:  ffprobe,
			Required:   true,
			Detail:     "Video and audio metadata, durations and output verification",
			Suggestion: suggestion(ffprobe, "Install ffprobe (usually with ffmpeg)."),
		},
		{
			ID:         "libvips",
			Label:      "libvips",
			Available:  vipsAvailable,
			Required:   true,
			Detail:     vipsDetail,
			Suggestion: suggestion(vipsAvailable, "Rebuild FileForge against libvips (8.5 or newer) with its image loaders; every image tool needs it."),
		},
		{
			ID:         "heif-read",
			Label:      "HEIC/HEIF read",
			Available:  heifRead,
			Required:   false,
			Detail:     heifReadDetail,
			Suggestion: heifReadSuggestion,
		},
		{
			ID:         "avif-read",
			Label:      "AVIF read",
			Available:  avifRead,
			Required:   false,
			Detail:     avifReadDetail,
			Suggestion: avifReadSuggestion,
		},
		{
			ID:         "avif-write",
			Label:      "AVIF write",
			Available:  avifWrite,
			Required:   false,
			Detail:     avifWriteDetail,
			Suggestion: avifWriteSuggestion,
		},
		{
			ID:         "cwebp",
			Label:      "cwebp",
			Available:  cwebp,
			Required:   false,
			Detail:     "Optional WebP preview encoder",
			Suggestion: suggestion(cwebp, "Install WebP tools (cwebp) for WebP previews; PNG previews are used otherwise."),
		},
		{
			ID:         "pdf2docx",
			Label:      "pdf2docx",
			Available:  pdf2docxAvailable,
			Required:   false,
			Detail:     pdf2docxDetail,
			Suggestion: pdf2docxSuggestion,
		},
		{
			ID:         "rembg",
			Label:      "Background removal pack",
			Available:  rembgAvailable,
			Required:   false,
			Detail:     rembgDetail,
			Suggestion: rembgSuggestion,
		},
		{
			ID:         "upscale",
			Label:      "Local upscale engine",
			Available:  upscaleAvailable,
			Required:   false,
			Detail:     upscaleDetail,
			Suggestion: upscaleSuggestion,
		},
		{
			ID:         "anonymize",
			Label:      "Face anonymisation pack",
			Available:  anonymizeAvailable,
			Required:   false,
			Detail:     anonymizeDetail,
			Suggestion: anonymizeSuggestion,
		},
		{
			ID:         "whisper",
			Label:      "Whisper model",
			Available:  whisperAvailable,
			Required:   true,
			Detail:     whisperDetail,
			Suggestion: whisperSuggestion,
		},
	}

	return models.LocalCapabilitiesResponse{
		Success:                true,
		Message:                "Local capabilities checked.",
		Checks:                 checks,
		OCRLanguages:           languages,
		RecommendedOCRLanguage: ocrCapabilities.RecommendedLanguage,
	}
}

// detectManagedRuntime reads the real managed toolchain using the same detectors
// the tools use, so the panel never drifts from the actual runtime.
func detectManagedRuntime() ManagedRuntime {
	state := ManagedRuntime{}

	dataDir, err := toolchain.DataDir()
	if err != nil {
		state.DataDirError = err
		return state
	}
	state.DataDir = dataDir

	_, state.PDF2DOCX = toolchain.ManagedPDF2DOCXPythonPath(dataDir)
	state.RembgReady, state.RembgReason = toolchain.ManagedRembgRuntimeState(dataDir)
	state.RembgModelReady, state.RembgModelReason = toolchain.ManagedRembgModelState(dataDir)
	state.UpscaleReady, state.UpscaleReason = toolchain.ManagedUpscaleRuntimeState(dataDir)
	state.UpscaleModelReady, state.UpscaleModelReason = toolchain.ManagedUpscaleModelState(dataDir)
	state.UpscaleAnimeReady, state.UpscaleAnimeReason = toolchain.ManagedUpscaleAnimeModelState(dataDir)
	state.AnonymizeReady, state.AnonymizeReason = toolchain.ManagedAnonymizeRuntimeState(dataDir)
	state.AnonymizeModelReady, state.AnonymizeModelReason = toolchain.ManagedAnonymizeModelState(dataDir)
	state.Whisper = engine.DetectTranscriptionCapabilities("", "")

	return state
}

// linkedVipsRuntime reports the libvips version bimg was built against and how
// many image formats it exposes for loading.
func linkedVipsRuntime() (string, int) {
	formats := 0
	for imageType := range bimg.ImageTypes {
		if bimg.VipsIsTypeSupported(imageType) {
			formats++
		}
	}

	return bimg.VipsVersion, formats
}

// managedReason keeps the detector guidance when it exists and falls back to
// the panel copy otherwise.
func managedReason(reason, fallback string) string {
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		return trimmed
	}

	return fallback
}

// suggestion returns guidance only when a tool is missing, so available rows
// never carry install instructions.
func suggestion(available bool, text string) string {
	if available {
		return ""
	}

	return text
}
