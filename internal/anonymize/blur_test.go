package anonymize

import (
	"bytes"
	"image"
	"testing"
)

func TestBlurRadiusFollowsFaceSize(t *testing.T) {
	t.Parallel()

	if got := BlurRadius(100, 50); got != 25 {
		t.Fatalf("radius = %d, want 25", got)
	}
	if got := BlurRadius(10, 50); got != 3 {
		t.Fatalf("radius = %d, want 3", got)
	}
	if got := BlurRadius(1, 1); got != 1 {
		t.Fatalf("minimum radius = %d, want 1", got)
	}
	if got := BlurRadius(100, 100); got != 50 {
		t.Fatalf("full strength radius = %d, want 50", got)
	}
}

func TestMosaicBlockFollowsFaceSize(t *testing.T) {
	t.Parallel()

	if got := MosaicBlock(100, 50); got != 20 {
		t.Fatalf("block = %d, want 20", got)
	}
	if got := MosaicBlock(1, 1); got != 2 {
		t.Fatalf("minimum block = %d, want 2", got)
	}
}

func TestApplyBlurOnlyTouchesRegion(t *testing.T) {
	t.Parallel()

	source := checkerboard(24, 24)
	target := cloneNRGBA(source)
	rect := Rect{X: 8, Y: 6, Width: 8, Height: 8}

	ApplyToNRGBA(target, rect, 8, MethodBlur, 50)

	assertOutsideRegionIdentical(t, source, target, rect)
	if bytes.Equal(source.Pix, target.Pix) {
		t.Fatal("blur changed no pixel inside the region")
	}
}

func TestApplyMosaicOnlyTouchesRegion(t *testing.T) {
	t.Parallel()

	source := checkerboard(24, 24)
	target := cloneNRGBA(source)
	rect := Rect{X: 4, Y: 4, Width: 8, Height: 8}

	ApplyToNRGBA(target, rect, 8, MethodMosaic, 50)

	assertOutsideRegionIdentical(t, source, target, rect)
	if bytes.Equal(source.Pix, target.Pix) {
		t.Fatal("mosaic changed no pixel inside the region")
	}

	// Every block of the region must be uniform: the mosaic average.
	block := MosaicBlock(8, 50)
	for y := rect.Y; y < rect.Y+block; y++ {
		for x := rect.X + 1; x < rect.X+block; x++ {
			if pixelAt(target, x, y) != pixelAt(target, rect.X, y) {
				t.Fatalf("mosaic block is not uniform at %d,%d", x, y)
			}
		}
	}
}

func TestApplyBlurRGBOnlyTouchesRegion(t *testing.T) {
	t.Parallel()

	width, height := 24, 24
	source := makeRGB(width, height)
	target := append([]byte(nil), source...)
	rect := Rect{X: 5, Y: 7, Width: 6, Height: 6}

	ApplyToRGB(target, width, height, rect, 6, MethodBlur, 50)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			inside := x >= rect.X && x < rect.X+rect.Width && y >= rect.Y && y < rect.Y+rect.Height
			index := (y*width + x) * 3
			if inside {
				continue
			}
			if !bytes.Equal(source[index:index+3], target[index:index+3]) {
				t.Fatalf("pixel %d,%d outside the region changed", x, y)
			}
		}
	}
}

func checkerboard(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8(0)
			if (x+y)%2 == 0 {
				value = 255
			}
			offset := y*img.Stride + x*4
			img.Pix[offset] = value
			img.Pix[offset+1] = value / 2
			img.Pix[offset+2] = 255 - value
			img.Pix[offset+3] = 255
		}
	}

	return img
}

func cloneNRGBA(source *image.NRGBA) *image.NRGBA {
	clone := image.NewNRGBA(source.Bounds())
	copy(clone.Pix, source.Pix)

	return clone
}

func pixelAt(img *image.NRGBA, x, y int) [4]uint8 {
	offset := y*img.Stride + x*4

	return [4]uint8{img.Pix[offset], img.Pix[offset+1], img.Pix[offset+2], img.Pix[offset+3]}
}

func assertOutsideRegionIdentical(t *testing.T, source, target *image.NRGBA, rect Rect) {
	t.Helper()

	bounds := source.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			inside := x >= rect.X && x < rect.X+rect.Width && y >= rect.Y && y < rect.Y+rect.Height
			if inside {
				continue
			}
			if pixelAt(source, x, y) != pixelAt(target, x, y) {
				t.Fatalf("pixel %d,%d outside the region changed", x, y)
			}
		}
	}
}

func makeRGB(width, height int) []byte {
	pixels := make([]byte, width*height*3)
	for index := range pixels {
		pixels[index] = uint8((index * 37) % 256)
	}

	return pixels
}
