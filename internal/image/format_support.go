package image

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"fileforge-desktop/internal/models"

	"github.com/h2non/bimg"
)

// FormatSupport is the runtime answer for the formats that depend on how
// libvips was compiled. The manifest always declares the full static set; this
// probe drives RuntimeState, the plan error and the UI, never Manifest().
//
// bimg v1.1.9 aliases the AVIF probe to the HEIF loader/saver:
//   - IsTypeSupported(AVIF) returns the HEIF load support.
//   - VipsIsTypeSupportedSave(AVIF) returns the HEIF save support, which can be
//     true even when libheif was built without an AV1 encoder.
//
// The save probe is therefore only a gate: a tiny in-memory AVIF encode
// confirms that an AV1 encoder really exists. Without that confirmation a
// HEIF-only build would be advertised as AVIF-capable and fail at run time,
// which R13/R14 forbid.
type FormatSupport struct {
	ReadHEIF  bool
	ReadAVIF  bool
	WriteAVIF bool
}

var (
	formatSupportOnce  sync.Once
	formatSupportValue FormatSupport
	// formatSupportProbe is replaced by tests so a machine without libheif can
	// be simulated. It is never called from init(): libvips may not be ready.
	formatSupportProbe = defaultFormatSupport
)

// ImageFormatSupport reports the cached runtime support. The first call is
// lazy; a panic inside bimg is contained and reported as "not supported"
// instead of taking the process down.
func ImageFormatSupport() FormatSupport {
	formatSupportOnce.Do(func() {
		defer func() {
			if recover() != nil {
				formatSupportValue = FormatSupport{}
			}
		}()

		formatSupportValue = formatSupportProbe()
	})

	return formatSupportValue
}

// CanReadHEIF reports whether the HEIF/HEIC loader is available.
func CanReadHEIF() bool { return ImageFormatSupport().ReadHEIF }

// CanReadAVIF reports whether AVIF decoding is available.
func CanReadAVIF() bool { return ImageFormatSupport().ReadAVIF }

// CanWriteAVIF reports whether an AVIF encoder is available.
func CanWriteAVIF() bool { return ImageFormatSupport().WriteAVIF }

func defaultFormatSupport() FormatSupport {
	support := FormatSupport{
		ReadHEIF: bimg.IsTypeSupported(bimg.HEIF),
		// IsTypeSupported(AVIF) answers with the HEIF loader, so the embedded
		// AV1 sample is the only honest proof of an AVIF decoder.
		ReadAVIF:  canDecodeTinyAVIF(),
		WriteAVIF: bimg.VipsIsTypeSupportedSave(bimg.AVIF),
	}
	if !support.WriteAVIF {
		return support
	}

	encoded, err := bimg.NewImage(tinyPNG()).Process(bimg.Options{
		Type:    bimg.AVIF,
		Quality: 50,
		Speed:   8,
	})
	if err != nil || len(encoded) == 0 {
		support.WriteAVIF = false
	}

	return support
}

// tinyAVIF is a 2x2 AVIF written by libvips heifsave (AV1, Q 30, stripped).
// Decoding it is the only way to prove an AV1 decoder exists: bimg v1.1.9's
// IsTypeSupported(AVIF) returns the HEIF loader answer.
const tinyAVIFBase64 = "AAAAHGZ0eXBhdmlmAAAAAG1pZjFhdmlmbWlhZgAAANZtZXRhAAAAAAAAACFoZGxyAAAAAAAAAABwaWN0AAAAAAAAAAAAAAAAAAAAACJpbG9jAAAAAERAAAEAAQAAAAAA+gABAAAAAAAAAB8AAAAjaWluZgAAAAAAAQAAABVpbmZlAgAAAAABAABhdjAxAAAAAA5waXRtAAAAAAABAAAAVmlwcnAAAAA4aXBjbwAAAAxhdjFDgQAMAAAAABRpc3BlAAAAAAAAAAIAAAACAAAAEHBpeGkAAAAAAwgICAAAABZpcG1hAAAAAAAAAAEAAQOBAgMAAAAnbWRhdBIACggYADaICGg0IDIRHEeHhd3AACwAAJA1jjx+iFA="

// canDecodeTinyAVIF reports whether this libvips build can decode the AV1
// sample. A failure or a panic means "no".
func canDecodeTinyAVIF() (decodable bool) {
	defer func() {
		if recover() != nil {
			decodable = false
		}
	}()

	data, err := base64.StdEncoding.DecodeString(tinyAVIFBase64)
	if err != nil {
		return false
	}
	metadata, metaErr := bimg.Metadata(data)
	if metaErr != nil {
		return false
	}

	return metadata.Size.Width > 0 && metadata.Size.Height > 0
}

// tinyPNG builds a 2x2 transparent PNG without a file dependency.
func tinyPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, color.NRGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, img)

	return buffer.Bytes()
}

// resetFormatSupportForTests swaps the probe and clears the cache. It returns a
// restore function so a test cannot leak its fake into another test.
func resetFormatSupportForTests(probe func() FormatSupport) func() {
	original := formatSupportProbe
	formatSupportProbe = probe
	formatSupportOnce = sync.Once{}

	return func() {
		formatSupportProbe = original
		formatSupportOnce = sync.Once{}
	}
}

// FormatUnsupportedError is the shared plan error for a format this build
// cannot read or write. The message names the missing piece and points at the
// capability panel.
func FormatUnsupportedError(format, reason string) *models.JobError {
	message := fmt.Sprintf("%s is not supported by this build: %s Check Settings → Tools & Models for the libvips/libheif row.",
		strings.ToUpper(strings.TrimSpace(format)), strings.TrimSpace(reason))

	return models.NewCanonicalJobError("IMAGE_FORMAT_UNSUPPORTED", message, map[string]any{
		"format": normalizeFormatName(format),
		"reason": strings.TrimSpace(reason),
	})
}

// CheckOutputFormatSupport rejects HEIC output always and AVIF output when no
// AV1 encoder is present.
func CheckOutputFormatSupport(format string) *models.JobError {
	switch normalizeFormatName(format) {
	case "heic", "heif":
		return FormatUnsupportedError(format, "HEIC/HEIF is decode-only; no HEVC encoder is bundled because of its patent licensing.")
	case "avif":
		if !CanWriteAVIF() {
			return FormatUnsupportedError(format, "this libvips build has no AV1 encoder (libheif with aom, rav1e or SVT-AV1).")
		}
	}

	return nil
}

// CheckInputFormatSupport rejects HEIC/HEIF and AVIF inputs when the loader is
// missing.
func CheckInputFormatSupport(extension string) *models.JobError {
	switch normalizeFormatName(extension) {
	case "heic", "heif":
		if !CanReadHEIF() {
			return FormatUnsupportedError(extension, "this libvips build has no libheif HEVC decoder.")
		}
	case "avif":
		if !CanReadAVIF() {
			return FormatUnsupportedError(extension, "this libvips build has no libheif AV1 decoder.")
		}
	}

	return nil
}
