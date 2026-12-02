package anonymize

import (
	"fmt"
	"image"
	"math"
	"strings"
)

// Supported redaction methods.
const (
	MethodBlur   = "blur"
	MethodMosaic = "mosaic"
)

// NormalizeMethod validates the requested redaction method. An empty value
// selects blur.
func NormalizeMethod(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "":
		return MethodBlur, nil
	case MethodBlur, MethodMosaic:
		return normalized, nil
	default:
		return "", fmt.Errorf("method must be blur or mosaic")
	}
}

// BlurRadius derives the box-blur radius from the face size and the strength.
// A fixed radius would barely touch a distant face and erase a close-up, so the
// radius follows the smaller face side: 50% strength blurs about a quarter of
// that side on each axis.
func BlurRadius(minDim float64, strength int) int {
	clamped := clampStrength(strength)
	radius := int(math.Round(minDim * float64(clamped) / 200))
	if radius < 1 {
		return 1
	}

	return radius
}

// MosaicBlock derives the mosaic block size from the face size and the
// strength. Two strict minimums keep a tiny face from receiving a single block
// that copies the original pixels instead of hiding them.
func MosaicBlock(minDim float64, strength int) int {
	clamped := clampStrength(strength)
	block := int(math.Round(minDim * float64(clamped) / 250))
	if block < 2 {
		return 2
	}

	return block
}

func clampStrength(strength int) int {
	if strength < 1 {
		return 1
	}
	if strength > 100 {
		return 100
	}

	return strength
}

// ApplyToNRGBA blurs or mosaics one rectangle of an NRGBA image. Only pixels
// inside rect are written, so everything outside the expanded face box stays
// byte-identical.
func ApplyToNRGBA(img *image.NRGBA, rect Rect, minDim float64, method string, strength int) {
	if img == nil {
		return
	}
	buffer := pixelBuffer{
		pixels: img.Pix,
		stride: img.Stride,
		bpp:    4,
		width:  img.Bounds().Dx(),
		height: img.Bounds().Dy(),
	}
	applyRegion(buffer, rect, minDim, method, strength)
}

// ApplyToRGB blurs or mosaics one rectangle of a packed rgb24 frame. It is the
// video counterpart of ApplyToNRGBA; only the rectangle is written.
func ApplyToRGB(pixels []byte, width, height int, rect Rect, minDim float64, method string, strength int) {
	if width <= 0 || height <= 0 {
		return
	}
	buffer := pixelBuffer{
		pixels: pixels,
		stride: width * 3,
		bpp:    3,
		width:  width,
		height: height,
	}
	applyRegion(buffer, rect, minDim, method, strength)
}

// pixelBuffer is a packed pixel surface. stride is the row pitch in bytes and
// bpp is 3 (rgb24) or 4 (NRGBA).
type pixelBuffer struct {
	pixels []byte
	stride int
	bpp    int
	width  int
	height int
}

// applyRegion dispatches to the requested method after clamping the rectangle
// to the surface.
func applyRegion(buffer pixelBuffer, rect Rect, minDim float64, method string, strength int) {
	clamped := clampRect(rect, buffer.width, buffer.height)
	if clamped.Empty() {
		return
	}
	if minDim <= 0 {
		minDim = float64(min(clamped.Width, clamped.Height))
	}

	switch method {
	case MethodMosaic:
		mosaicRegion(buffer, clamped, minDim, strength)
	default:
		blurRegion(buffer, clamped, minDim, strength)
	}
}

func clampRect(rect Rect, width, height int) Rect {
	left := rect.X
	top := rect.Y
	right := rect.X + rect.Width
	bottom := rect.Y + rect.Height

	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if right > width {
		right = width
	}
	if bottom > height {
		bottom = height
	}
	if right <= left || bottom <= top {
		return Rect{}
	}

	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// blurRegion applies a separable box blur inside the region. The box is
// clipped to the region, so the blur never reads or writes outside it.
func blurRegion(buffer pixelBuffer, rect Rect, minDim float64, strength int) {
	radius := BlurRadius(minDim, strength)
	rowWidth := rect.Width * buffer.bpp

	// Snapshot the region so the two passes read stable source pixels.
	source := make([]byte, rowWidth*rect.Height)
	for y := 0; y < rect.Height; y++ {
		offset := (rect.Y+y)*buffer.stride + rect.X*buffer.bpp
		copy(source[y*rowWidth:(y+1)*rowWidth], buffer.pixels[offset:offset+rowWidth])
	}

	horizontal := make([]byte, len(source))
	prefix := make([]int, (rect.Width+1)*buffer.bpp)

	for y := 0; y < rect.Height; y++ {
		row := source[y*rowWidth : (y+1)*rowWidth]
		for index := 0; index < rect.Width; index++ {
			pixel := row[index*buffer.bpp : (index+1)*buffer.bpp]
			for channel := 0; channel < buffer.bpp; channel++ {
				prefix[(index+1)*buffer.bpp+channel] = prefix[index*buffer.bpp+channel] + int(pixel[channel])
			}
		}

		out := horizontal[y*rowWidth : (y+1)*rowWidth]
		for index := 0; index < rect.Width; index++ {
			left := index - radius
			if left < 0 {
				left = 0
			}
			right := index + radius
			if right > rect.Width-1 {
				right = rect.Width - 1
			}
			count := right - left + 1
			for channel := 0; channel < buffer.bpp; channel++ {
				sum := prefix[(right+1)*buffer.bpp+channel] - prefix[left*buffer.bpp+channel]
				out[index*buffer.bpp+channel] = uint8((sum + count/2) / count)
			}
		}
	}

	// Vertical pass reads only the horizontal result inside the region. A
	// per-column prefix sum keeps the pass linear in the region area.
	output := make([]byte, len(source))
	prefixColumn := make([]int, (rect.Height+1)*buffer.bpp)
	for x := 0; x < rect.Width; x++ {
		for channel := 0; channel < buffer.bpp; channel++ {
			prefixColumn[channel] = 0
		}
		for y := 0; y < rect.Height; y++ {
			base := y * buffer.bpp
			next := (y + 1) * buffer.bpp
			for channel := 0; channel < buffer.bpp; channel++ {
				prefixColumn[next+channel] = prefixColumn[base+channel] +
					int(horizontal[(y*rect.Width+x)*buffer.bpp+channel])
			}
		}

		for y := 0; y < rect.Height; y++ {
			top := y - radius
			if top < 0 {
				top = 0
			}
			bottom := y + radius
			if bottom > rect.Height-1 {
				bottom = rect.Height - 1
			}
			count := bottom - top + 1
			out := output[(y*rect.Width+x)*buffer.bpp : (y*rect.Width+x)*buffer.bpp+buffer.bpp]
			for channel := 0; channel < buffer.bpp; channel++ {
				sum := prefixColumn[(bottom+1)*buffer.bpp+channel] - prefixColumn[top*buffer.bpp+channel]
				out[channel] = uint8((sum + count/2) / count)
			}
		}
	}

	for y := 0; y < rect.Height; y++ {
		offset := (rect.Y+y)*buffer.stride + rect.X*buffer.bpp
		copy(buffer.pixels[offset:offset+rowWidth], output[y*rowWidth:(y+1)*rowWidth])
	}
}

// mosaicRegion replaces every block inside the region with its average colour.
// Blocks are aligned to the region origin and clipped at its right and bottom
// edges, so no pixel outside the rectangle changes.
func mosaicRegion(buffer pixelBuffer, rect Rect, minDim float64, strength int) {
	block := MosaicBlock(minDim, strength)

	source := make([]byte, rect.Width*rect.Height*buffer.bpp)
	for y := 0; y < rect.Height; y++ {
		offset := (rect.Y+y)*buffer.stride + rect.X*buffer.bpp
		copy(source[y*rect.Width*buffer.bpp:(y+1)*rect.Width*buffer.bpp], buffer.pixels[offset:offset+rect.Width*buffer.bpp])
	}

	averages := make([]int, buffer.bpp)
	for blockY := 0; blockY < rect.Height; blockY += block {
		blockHeight := min(block, rect.Height-blockY)
		for blockX := 0; blockX < rect.Width; blockX += block {
			blockWidth := min(block, rect.Width-blockX)
			count := blockWidth * blockHeight
			for channel := 0; channel < buffer.bpp; channel++ {
				averages[channel] = 0
			}

			for y := 0; y < blockHeight; y++ {
				for x := 0; x < blockWidth; x++ {
					index := ((blockY+y)*rect.Width + blockX + x) * buffer.bpp
					for channel := 0; channel < buffer.bpp; channel++ {
						averages[channel] += int(source[index+channel])
					}
				}
			}

			for channel := 0; channel < buffer.bpp; channel++ {
				averages[channel] = (averages[channel] + count/2) / count
			}

			for y := 0; y < blockHeight; y++ {
				offset := (rect.Y+blockY+y)*buffer.stride + (rect.X+blockX)*buffer.bpp
				for x := 0; x < blockWidth; x++ {
					for channel := 0; channel < buffer.bpp; channel++ {
						buffer.pixels[offset+x*buffer.bpp+channel] = uint8(averages[channel])
					}
				}
			}
		}
	}
}
