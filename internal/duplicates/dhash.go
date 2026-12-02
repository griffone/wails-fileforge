// Perceptual hashing (dHash) for the similarity modes.
//
// A dHash is 64 bits computed from a 9x8 grayscale thumbnail: each bit says
// whether a pixel is brighter than its right neighbour. The hash survives
// resizing and recompression, which is exactly what "similar" means here; it is
// not a content digest and two unrelated flat images can collide. The mode
// reports every distance so the user can judge, and the scan is read-only.
package duplicates

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math/bits"

	"github.com/h2non/bimg"
)

const (
	// dHashWidth and dHashHeight are the thumbnail dimensions. A 9x8 grayscale
	// image yields 8 horizontal comparisons per row and 8 rows: 64 bits.
	dHashWidth  = 9
	dHashHeight = 8
	// dHashBits is the length of one hash.
	dHashBits = 64

	// DefaultMaxDistance is the default Hamming threshold. Five bits tolerates
	// a resize and a recompression without merging unrelated pictures.
	DefaultMaxDistance = 5
	// MaxDistanceLimit is the largest accepted threshold: past 16, more than a
	// quarter of the bits may differ and the group loses its meaning.
	MaxDistanceLimit = 16
)

// errEmptyImage is returned when a candidate has no bytes to decode.
var errEmptyImage = errors.New("image is empty")

// dHashImage decodes an image through bimg, so HEIC and AVIF work exactly like
// PNG and JPEG, then computes the 64-bit difference hash.
func dHashImage(data []byte) (uint64, error) {
	if len(data) == 0 {
		return 0, errEmptyImage
	}

	// bimg applies EXIF orientation and does the heavy decode. Force keeps the
	// 9x8 target even when the source is not 9:8; the grayscale interpretation
	// removes any colour-space surprise before the pixels are read back.
	normalized, err := bimg.NewImage(data).Process(bimg.Options{
		Width:          dHashWidth,
		Height:         dHashHeight,
		Force:          true,
		Type:           bimg.PNG,
		Interpretation: bimg.InterpretationBW,
	})
	if err != nil {
		return 0, fmt.Errorf("decode image: %w", err)
	}

	decoded, err := png.Decode(bytes.NewReader(normalized))
	if err != nil {
		return 0, fmt.Errorf("decode thumbnail: %w", err)
	}

	bounds := decoded.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return 0, errors.New("image has no pixels")
	}

	luma := grayscale9x8(decoded, bounds)

	var hash uint64
	for y := 0; y < dHashHeight; y++ {
		for x := 0; x < dHashWidth-1; x++ {
			if luma[y*dHashWidth+x] > luma[y*dHashWidth+x+1] {
				hash |= 1 << uint(y*(dHashWidth-1)+x)
			}
		}
	}

	return hash, nil
}

// grayscale9x8 samples the decoded thumbnail into an exact 9x8 luminance grid.
// The thumbnail is normally already 9x8; nearest-neighbour sampling keeps the
// hash stable if libvips ever returns a different size.
func grayscale9x8(img image.Image, bounds image.Rectangle) [dHashWidth * dHashHeight]uint16 {
	var luma [dHashWidth * dHashHeight]uint16

	width := bounds.Dx()
	height := bounds.Dy()
	for y := 0; y < dHashHeight; y++ {
		sourceY := bounds.Min.Y + y*height/dHashHeight
		for x := 0; x < dHashWidth; x++ {
			sourceX := bounds.Min.X + x*width/dHashWidth
			red, green, blue, _ := img.At(sourceX, sourceY).RGBA()
			// RGBA returns 16-bit channels; the standard luma weights keep the
			// hash close to what the eye sees.
			luma[y*dHashWidth+x] = uint16((299*uint32(red) + 587*uint32(green) + 114*uint32(blue)) / 1000)
		}
	}

	return luma
}

// hammingDistance is the number of differing bits between two dHashes.
func hammingDistance(left, right uint64) int {
	return bits.OnesCount64(left ^ right)
}

// dHashHex renders a hash for the report. It is presentation only: grouping
// relies on the numeric distance.
func dHashHex(hash uint64) string {
	return fmt.Sprintf("%016x", hash)
}
