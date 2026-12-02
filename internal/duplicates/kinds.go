package duplicates

import (
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
)

// Candidate kinds. They drive the extension filter of the similarity modes and
// the probe a brokenFiles scan chooses.
const (
	kindImage = "image"
	kindPDF   = "pdf"
	kindVideo = "video"
	kindAudio = "audio"
	kindOther = "other"
)

// imageExtensions are the formats bimg/libvips decodes, including the HEIC and
// AVIF paths libvips adds on this build. The list mirrors internal/inspect; it
// is duplicated here to keep the scanner free of UI-oriented packages.
var imageExtensions = map[string]struct{}{
	"jpg": {}, "jpeg": {}, "png": {}, "webp": {}, "gif": {},
	"tif": {}, "tiff": {}, "avif": {}, "heic": {}, "heif": {},
}

// videoExtensions mirrors the containers the video tools accept.
var videoExtensions = map[string]struct{}{
	"mp4": {}, "m4v": {}, "mov": {}, "mkv": {}, "webm": {},
	"avi": {}, "wmv": {}, "flv": {}, "ts": {}, "mts": {}, "3gp": {},
}

// audioExtensions mirrors the containers the audio tools decode.
var audioExtensions = map[string]struct{}{
	"mp3": {}, "m4a": {}, "aac": {}, "opus": {}, "ogg": {},
	"wav": {}, "flac": {}, "wma": {}, "aiff": {}, "aif": {},
}

// extensionOf returns the lowercase extension without the leading dot.
func extensionOf(path string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(path))), ".")
}

// kindOfPath classifies a file by its extension for the storage probes.
func kindOfPath(path string) string {
	extension := extensionOf(path)
	_, image := imageExtensions[extension]
	_, video := videoExtensions[extension]
	_, audio := audioExtensions[extension]
	switch {
	case image:
		return kindImage
	case extension == "pdf":
		return kindPDF
	case video:
		return kindVideo
	case audio:
		return kindAudio
	default:
		return kindOther
	}
}

// reasonConstants re-exports the model codes so the scanner and its tests use
// one spelling.
const (
	reasonEmptyFile          = models.BrokenReasonEmptyFile
	reasonUnreadable         = models.BrokenReasonUnreadable
	reasonImageDecode        = models.BrokenReasonImageDecode
	reasonImageTooLarge      = models.BrokenReasonImageTooLarge
	reasonPDFInvalid         = models.BrokenReasonPDFInvalid
	reasonPDFEncrypted       = models.BrokenReasonPDFEncrypted
	reasonMediaProbe         = models.BrokenReasonMediaProbe
	reasonMediaNoStream      = models.BrokenReasonMediaNoStream
	reasonProbeTimeout       = models.BrokenReasonProbeTimeout
	reasonRuntimeUnavailable = models.BrokenReasonRuntimeUnavailable
)
