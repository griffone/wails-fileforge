// Package toolchain installs and verifies a portable local toolchain inside the
// application data directory: micromamba plus a conda-forge environment
// (ffmpeg, tesseract, poppler, ghostscript), a prebuilt whisper.cpp runtime with
// a Whisper model, and Tesseract language data. Nothing is installed
// system-wide, no administrator rights are required and no user path is
// hardcoded.
package toolchain

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Supported Whisper models, default first. The empty option means the default.
const (
	ModelSmall   = "small"
	ModelMedium  = "medium"
	ModelLargeV3 = "large-v3"

	DefaultModel = ModelMedium
)

// Supported Tesseract language data. The empty option means both.
const (
	OCRLanguageEnglish = "eng"
	OCRLanguageSpanish = "spa"
)

// WhisperReleaseTag pins the prebuilt whisper.cpp release used by the
// installer, so installs are reproducible and the archive layout is verified.
const WhisperReleaseTag = "b5454"

const (
	// ToolchainDirName is the managed folder inside the application data
	// directory.
	ToolchainDirName = "toolchain"
)

// ArchiveKind selects the extraction routine for a downloaded archive.
type ArchiveKind string

const (
	ArchiveKindTarGz ArchiveKind = "tar.gz"
	ArchiveKindZip   ArchiveKind = "zip"
)

// Platform describes the portable artifacts for one OS/arch pair. Supported is
// false when no verified prebuilt exists; Reason then explains why and is safe
// to surface in the UI.
type Platform struct {
	OS               string
	Arch             string
	MicromambaURL    string
	MicromambaBinary string
	WhisperURL       string
	WhisperArchive   ArchiveKind
	Supported        bool
	Reason           string
}

// PlatformFor resolves the portable artifacts for the given GOOS/GOARCH pair.
// It never fails: an unsupported pair returns Supported=false with a clear
// Reason instead of guessing URLs.
func PlatformFor(goos, goarch string) Platform {
	platform := Platform{OS: strings.TrimSpace(goos), Arch: strings.TrimSpace(goarch)}

	switch platform.OS {
	case "linux":
		platform.MicromambaBinary = "micromamba"
		platform.WhisperArchive = ArchiveKindTarGz
		switch platform.Arch {
		case "amd64":
			platform.MicromambaURL = micromambaReleaseBaseURL + "micromamba-linux-64"
			platform.WhisperURL = whisperReleaseBaseURL + "whisper-bin-ubuntu-x64.tar.gz"
		case "arm64":
			platform.MicromambaURL = micromambaReleaseBaseURL + "micromamba-linux-aarch64"
			platform.WhisperURL = whisperReleaseBaseURL + "whisper-bin-ubuntu-arm64.tar.gz"
		default:
			platform.Reason = fmt.Sprintf(
				"The managed toolchain is not available for linux/%s: no verified prebuilt binaries are pinned for this architecture.",
				platform.Arch,
			)
		}
	case "windows":
		platform.MicromambaBinary = "micromamba.exe"
		platform.WhisperArchive = ArchiveKindZip
		switch platform.Arch {
		case "amd64":
			platform.MicromambaURL = micromambaReleaseBaseURL + "micromamba-win-64.exe"
			platform.WhisperURL = whisperReleaseBaseURL + "whisper-bin-x64.zip"
		case "arm64":
			platform.Reason = "The managed toolchain is not available for Windows on ARM: micromamba only ships a win-64 binary and no ARM64 whisper.cpp prebuilt is verified."
		default:
			platform.Reason = fmt.Sprintf(
				"The managed toolchain is not available for windows/%s: no verified prebuilt binaries are pinned for this architecture.",
				platform.Arch,
			)
		}
	case "darwin":
		platform.Reason = "The managed toolchain is not available on macOS yet: no prebuilt whisper.cpp release and micromamba binary are verified for this slice."
	default:
		platform.Reason = fmt.Sprintf(
			"The managed toolchain is not available for %s/%s: no verified prebuilt binaries exist for this platform.",
			platform.OS,
			platform.Arch,
		)
	}

	platform.Supported = platform.Reason == ""

	return platform
}

// CurrentPlatform resolves the portable artifacts for the running machine.
func CurrentPlatform() Platform {
	return PlatformFor(runtime.GOOS, runtime.GOARCH)
}

// ExeSuffix returns the executable extension for the platform.
func (p Platform) ExeSuffix() string {
	if p.OS == "windows" {
		return ".exe"
	}

	return ""
}

// WhisperCLIName returns the whisper.cpp binary name for the platform.
func (p Platform) WhisperCLIName() string {
	return "whisper-cli" + p.ExeSuffix()
}

// MicromambaName returns the micromamba binary name for the platform.
func (p Platform) MicromambaName() string {
	if strings.TrimSpace(p.MicromambaBinary) != "" {
		return p.MicromambaBinary
	}

	return "micromamba" + p.ExeSuffix()
}

// DataDir resolves the per-user application data directory for the running OS:
// Windows %LOCALAPPDATA%\FileForge, macOS ~/Library/Application Support/FileForge
// and Linux $XDG_DATA_HOME/fileforge or ~/.local/share/fileforge.
func DataDir() (string, error) {
	return dataDirFor(runtime.GOOS, os.Getenv, os.UserHomeDir, os.UserCacheDir)
}

// dataDirFor is the injectable data directory resolver used by tests.
func dataDirFor(goos string, getenv func(string) string, homeDir func() (string, error), cacheDir func() (string, error)) (string, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if homeDir == nil {
		homeDir = os.UserHomeDir
	}
	if cacheDir == nil {
		cacheDir = os.UserCacheDir
	}

	switch strings.TrimSpace(goos) {
	case "windows":
		if local := strings.TrimSpace(getenv("LOCALAPPDATA")); local != "" {
			return filepath.Clean(filepath.Join(local, "FileForge")), nil
		}

		cache, err := cacheDir()
		if err != nil {
			return "", fmt.Errorf("resolve the local application data directory: %w", err)
		}
		if strings.TrimSpace(cache) == "" {
			return "", fmt.Errorf("resolve the local application data directory: the cache directory is empty")
		}

		return filepath.Clean(filepath.Join(cache, "FileForge")), nil
	case "darwin":
		home, err := homeDir()
		if err != nil {
			return "", fmt.Errorf("resolve the home directory: %w", err)
		}
		if strings.TrimSpace(home) == "" {
			return "", fmt.Errorf("resolve the home directory: the home directory is empty")
		}

		return filepath.Clean(filepath.Join(home, "Library", "Application Support", "FileForge")), nil
	default:
		if xdg := strings.TrimSpace(getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Clean(filepath.Join(xdg, "fileforge")), nil
		}

		home, err := homeDir()
		if err != nil {
			return "", fmt.Errorf("resolve the home directory: %w", err)
		}
		if strings.TrimSpace(home) == "" {
			return "", fmt.Errorf("resolve the home directory: the home directory is empty")
		}

		return filepath.Clean(filepath.Join(home, ".local", "share", "fileforge")), nil
	}
}

// SupportedModels lists the Whisper models the installer can download, in
// default-first order.
func SupportedModels() []string {
	return []string{ModelSmall, ModelMedium, ModelLargeV3}
}

// NormalizeModel validates a model option. An empty value selects the default.
func NormalizeModel(model string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(model))
	if normalized == "" {
		return DefaultModel, nil
	}
	for _, supported := range SupportedModels() {
		if normalized == supported {
			return normalized, nil
		}
	}

	return "", fmt.Errorf("model must be small, medium, or large-v3: %s", model)
}

// ModelFileName returns the ggml file name for a model.
func ModelFileName(model string) string {
	return "ggml-" + model + ".bin"
}

// ModelURL returns the pinned Hugging Face download URL for a model.
func ModelURL(model string) (string, error) {
	artifact, err := ModelArtifact(model)
	if err != nil {
		return "", err
	}

	return artifact.URL, nil
}

// DefaultRembgModel is the pinned background removal model. It is Apache-2.0
// licensed, and every rembg session must pass it explicitly: the rembg default
// (bria-rmbg) ships non-commercial weights.
const DefaultRembgModel = "isnet-general-use"

// Metadata for the pinned ONNX model. The size is a cheap readiness check; the
// SHA-256 is verified while installing. The legacy upstream MD5
// (fc16ebd8b0c10d971d3513d564d01e29) still matches the same bytes, but the
// installer only needs one strong checksum.
const (
	rembgModelSizeBytes int64 = 178648008
	rembgModelSHA256          = "60920e99c45464f2ba57bee2ad08c919a52bbf852739e96947fbb4358c0d964a"
)

// RembgModelSpec describes one pinned background removal model.
type RembgModelSpec struct {
	Model     string
	FileName  string
	URL       string
	SizeBytes int64
	SHA256    string
}

// defaultRembgModelSpec returns the validated metadata of the default model.
func defaultRembgModelSpec() RembgModelSpec {
	url, _ := RembgModelURL(DefaultRembgModel)

	return RembgModelSpec{
		Model:     DefaultRembgModel,
		FileName:  RembgModelFileName(DefaultRembgModel),
		URL:       url,
		SizeBytes: rembgModelSizeBytes,
		SHA256:    rembgModelSHA256,
	}
}

// DefaultRembgModelSpec returns the metadata of the pinned background removal
// model. Callers use it to gate readiness on the exact size the installer
// verifies instead of duplicating the constant.
func DefaultRembgModelSpec() RembgModelSpec {
	return defaultRembgModelSpec()
}

// rembgModelSpec is the model the installer manages. It is a variable so tests
// can substitute a small fake payload and its checksum; production never
// overwrites it.
var rembgModelSpec = defaultRembgModelSpec()

// RembgModelFileName returns the ONNX file name for a background removal model.
func RembgModelFileName(model string) string {
	return model + ".onnx"
}

// RembgModelURL returns the pinned release URL for a background removal model.
// Only the validated default model is accepted: an arbitrary name would fetch
// unverified weights.
func RembgModelURL(model string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(model))
	if normalized != DefaultRembgModel {
		return "", fmt.Errorf("unsupported background removal model %q: use %s", model, DefaultRembgModel)
	}

	return rembgModelReleaseBaseURL + RembgModelFileName(normalized), nil
}

// Metadata for the pinned face-detection model used by the anonymisation tools.
// It is YuNet from the OpenCV Zoo, exported for OpenCV 5.x with a dynamic
// NCHW input, so the bridge feeds each image at its own padded size instead of
// stretching it to a fixed square. Values were captured on 2026-12-02: the
// OpenCV Zoo master file at commit 26cc381e4d2594bb9f47a26eb8fd96c94a13660d
// publishes the LFS oid and size below, and a fresh download was hashed
// locally to confirm both. The model directory carries an MIT licence
// (Copyright (c) 2020 Shiqi Yu); the zoo repository root is Apache-2.0.
const (
	faceModelFileName        = "face_detection_yunet_2026may.onnx"
	faceModelURL             = "https://github.com/opencv/opencv_zoo/raw/26cc381e4d2594bb9f47a26eb8fd96c94a13660d/models/face_detection_yunet/face_detection_yunet_2026may.onnx"
	faceModelSizeBytes int64 = 229738
	faceModelSHA256          = "ebafce4e3c118d6554634be5c27ab333b4c047a9a8c3faf1d7cf93101c22f0f0"
)

// FaceModelSpec describes the pinned face-detection model.
type FaceModelSpec struct {
	FileName  string
	URL       string
	SizeBytes int64
	SHA256    string
}

// DefaultFaceModelSpec returns the validated metadata of the pinned face
// detection model.
func DefaultFaceModelSpec() FaceModelSpec {
	return defaultFaceModelSpec()
}

func defaultFaceModelSpec() FaceModelSpec {
	return FaceModelSpec{
		FileName:  faceModelFileName,
		URL:       faceModelURL,
		SizeBytes: faceModelSizeBytes,
		SHA256:    faceModelSHA256,
	}
}

// faceModelSpec is the model the installer manages. It is a variable so tests
// can substitute a small fake payload; production never overwrites it.
var faceModelSpec = defaultFaceModelSpec()

// Supported upscale models. Both models are pinned downloads installed by the
// standard toolchain; the option values are kept for request and preference
// compatibility. UpscaleModelAnime is the upstream name of the weight set and
// is displayed to users as the illustration model.
const (
	UpscaleModelGeneral = "general"
	UpscaleModelAnime   = "anime"

	DefaultUpscaleModel = UpscaleModelGeneral
)

// Metadata for the pinned upscale model. It is the compact Real-ESRGAN general
// x4v3 network, exported to ONNX by Qualcomm AI Hub Models v0.67.0. The zip,
// the graph and the external weights are all pinned: the installer verifies the
// archive checksum, then each extracted file. Values were captured on
// 2026-11-27 from the published release asset. The upstream Real-ESRGAN
// licence is BSD-3-Clause (https://github.com/xinntao/Real-ESRGAN/blob/master/LICENSE).
const (
	upscaleModelArchiveName       = "realesr-general-x4v3-onnx-float.zip"
	upscaleModelURL               = "https://qaihub-public-assets.s3.us-west-2.amazonaws.com/qai-hub-models/models/real_esrgan_general_x4v3/releases/v0.67.0/real_esrgan_general_x4v3-onnx-float.zip"
	upscaleModelZipSizeByte int64 = 4541448
	upscaleModelZipSHA256         = "4f3619c89eb0727ff9170b977578d160fa4d696680a0cac4c7f870b52973033b"

	upscaleModelONNXFileName        = "real_esrgan_general_x4v3.onnx"
	upscaleModelONNXSizeBytes int64 = 158541
	upscaleModelONNXSHA256          = "ca44c913c9669c5e656d25bc900da6856e828b98422c17f31ddec69d99b331a0"

	upscaleModelDataFileName        = "real_esrgan_general_x4v3.data"
	upscaleModelDataSizeBytes int64 = 4836096
	upscaleModelDataSHA256          = "512d0ec9940c2e9d85d27f2952f12a0b77b7841dc22df4ce9f3ea458bc98f37f"

	// upscaleModelArchiveDir is the folder inside the pinned zip that holds the
	// graph and its external data file.
	upscaleModelArchiveDir = "real_esrgan_general_x4v3-onnx-float/real_esrgan_general_x4v3_onnx"
)

// Metadata for the pinned illustration (upstream "anime") model. It is the
// RealESRGAN_x4plus_anime_6B network exported to ONNX by skillsafe-ai. The
// graph is self-contained and accepts a dynamic input, so the bridge can use
// the requested tile size instead of the fixed 128 px tile of the general
// model. Values were captured on 2026-11-27 from the commit-pinned Hugging Face
// file. The upstream Real-ESRGAN licence is BSD-3-Clause
// (https://github.com/xinntao/Real-ESRGAN/blob/master/LICENSE).
//
// The general and illustration hashes stay separate constants: updating one
// model must never invalidate the other download.
const (
	upscaleAnimeModelFileName        = "realesrgan_x4plus_anime_6b.onnx"
	upscaleAnimeModelURL             = "https://huggingface.co/skillsafe-ai/realesrgan-x4plus-anime-6b/resolve/c001be50fae1c7a2bae8b2b4dec5e6fcbdbcca96/model.onnx"
	upscaleAnimeModelSizeBytes int64 = 17939975
	upscaleAnimeModelSHA256          = "9a029dae374b2cd4c3eb2dbbed857e22e6d785687c767aa12828e7356b9fb378"
)

// UpscaleFileModelSpec describes one pinned upscale model that is downloaded
// as a single ONNX file, without an archive around it.
type UpscaleFileModelSpec struct {
	Model     string
	FileName  string
	URL       string
	SizeBytes int64
	SHA256    string
}

// DefaultUpscaleAnimeModelSpec returns the validated metadata of the pinned
// illustration model.
func DefaultUpscaleAnimeModelSpec() UpscaleFileModelSpec {
	return defaultUpscaleAnimeModelSpec()
}

func defaultUpscaleAnimeModelSpec() UpscaleFileModelSpec {
	return UpscaleFileModelSpec{
		Model:     UpscaleModelAnime,
		FileName:  upscaleAnimeModelFileName,
		URL:       upscaleAnimeModelURL,
		SizeBytes: upscaleAnimeModelSizeBytes,
		SHA256:    upscaleAnimeModelSHA256,
	}
}

// upscaleAnimeModelSpec is the model the installer manages. It is a variable so
// tests can substitute a small fake payload; production never overwrites it.
var upscaleAnimeModelSpec = defaultUpscaleAnimeModelSpec()

// UpscaleModelsSizeBytes returns the combined download of both pinned upscale
// models. It is the number the install affordances show to users.
func UpscaleModelsSizeBytes() int64 {
	return upscaleModelSpec.SizeBytes + upscaleAnimeModelSpec.SizeBytes
}

// upscalePins is the validated package set the shared ONNX virtual environment
// must satisfy for the upscale engine. Every pin here is also present with the
// same exact version in rembgPins, which is the set actually installed: the
// shared environment is a superset, so a single venv serves both engines.
var upscalePins = []string{
	"onnxruntime==1.32.0",
	"numpy==2.3.5",
	"pillow==12.3.0",
}

// UpscaleModelFile describes one file extracted from the pinned model archive.
type UpscaleModelFile struct {
	Name      string
	SizeBytes int64
	SHA256    string
}

// UpscaleModelSpec describes one pinned upscale model archive and the files the
// installer must extract and verify.
type UpscaleModelSpec struct {
	Model        string
	ArchiveName  string
	URL          string
	SizeBytes    int64
	SHA256       string
	ArchiveDir   string
	ONNXFileName string
	Files        []UpscaleModelFile
}

// DefaultUpscaleModelSpec returns the validated metadata of the shipped model.
func DefaultUpscaleModelSpec() UpscaleModelSpec {
	return defaultUpscaleModelSpec()
}

func defaultUpscaleModelSpec() UpscaleModelSpec {
	return UpscaleModelSpec{
		Model:        DefaultUpscaleModel,
		ArchiveName:  upscaleModelArchiveName,
		URL:          upscaleModelURL,
		SizeBytes:    upscaleModelZipSizeByte,
		SHA256:       upscaleModelZipSHA256,
		ArchiveDir:   upscaleModelArchiveDir,
		ONNXFileName: upscaleModelONNXFileName,
		Files: []UpscaleModelFile{
			{Name: upscaleModelONNXFileName, SizeBytes: upscaleModelONNXSizeBytes, SHA256: upscaleModelONNXSHA256},
			{Name: upscaleModelDataFileName, SizeBytes: upscaleModelDataSizeBytes, SHA256: upscaleModelDataSHA256},
		},
	}
}

// upscaleModelSpec is the model the installer manages. It is a variable so
// tests can substitute a small fake archive; production never overwrites it.
var upscaleModelSpec = defaultUpscaleModelSpec()

// SupportedOCRLanguages lists the downloadable Tesseract language data.
func SupportedOCRLanguages() []string {
	return []string{OCRLanguageEnglish, OCRLanguageSpanish}
}

// NormalizeOCRLanguages validates the requested languages. An empty list means
// English and Spanish. Duplicates are removed and order is preserved.
func NormalizeOCRLanguages(languages []string) ([]string, error) {
	if len(languages) == 0 {
		return SupportedOCRLanguages(), nil
	}

	normalized := make([]string, 0, len(languages))
	seen := make(map[string]struct{}, len(languages))
	for _, language := range languages {
		trimmed := strings.ToLower(strings.TrimSpace(language))
		if trimmed == "" {
			continue
		}

		found := false
		for _, supported := range SupportedOCRLanguages() {
			if trimmed == supported {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unsupported OCR language %q: use eng or spa", language)
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}

		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	if len(normalized) == 0 {
		return SupportedOCRLanguages(), nil
	}

	return normalized, nil
}

// TessdataFileName returns the traineddata file name for a language.
func TessdataFileName(language string) string {
	return language + ".traineddata"
}

// TessdataURL returns the pinned tessdata_fast download URL for a language.
func TessdataURL(language string) (string, error) {
	artifact, err := TessdataArtifact(language)
	if err != nil {
		return "", err
	}

	return artifact.URL, nil
}
