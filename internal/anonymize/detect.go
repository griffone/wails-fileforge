package anonymize

import (
	"math"
	"sort"
)

// defaultIouThreshold matches the YuNet reference postprocess: faces that
// overlap more than 30% are the same face.
const defaultIouThreshold = 0.3

// Candidate is one anchor row emitted by the Python bridge. The bridge only
// sends anchors above a conservative score floor, so the wire stays small for
// video; the real threshold, box decode and suppression happen here.
type Candidate struct {
	Stride int
	Row    int
	Col    int
	Cls    float64
	Obj    float64
	BX     float64
	BY     float64
	BW     float64
	BH     float64
}

// Detection is one face box in model-input coordinates.
type Detection struct {
	X     float64
	Y     float64
	W     float64
	H     float64
	Score float64
}

// Rect is an integer pixel rectangle clamped to an image.
type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Empty reports whether the rectangle covers no pixels.
func (r Rect) Empty() bool {
	return r.Width <= 0 || r.Height <= 0
}

// DecodeOptions controls anchor decode and suppression.
type DecodeOptions struct {
	// ScoreThreshold is the minimum sqrt(cls*obj) a detection must reach.
	ScoreThreshold float64
	// IouThreshold is the suppression overlap; <=0 uses the reference 0.3.
	IouThreshold float64
	// ScaleX and ScaleY convert model-input coordinates to source coordinates.
	ScaleX float64
	ScaleY float64
}

// Decode turns anchor rows into face boxes: it computes the YuNet score,
// decodes the centre/size offsets, scales to the source image and suppresses
// overlapping boxes. Invalid rows are skipped, never guessed.
func Decode(candidates []Candidate, opts DecodeOptions) []Detection {
	iouThreshold := opts.IouThreshold
	if iouThreshold <= 0 {
		iouThreshold = defaultIouThreshold
	}
	scaleX := opts.ScaleX
	if scaleX <= 0 {
		scaleX = 1
	}
	scaleY := opts.ScaleY
	if scaleY <= 0 {
		scaleY = 1
	}

	decoded := DecodeCandidates(candidates, opts.ScoreThreshold)
	for index := range decoded {
		decoded[index].X *= scaleX
		decoded[index].Y *= scaleY
		decoded[index].W *= scaleX
		decoded[index].H *= scaleY
	}

	return NonMaxSuppression(decoded, iouThreshold)
}

// DecodeCandidates decodes anchor rows in model-input space without scaling or
// suppression. It is the pure part of the YuNet postprocess.
func DecodeCandidates(candidates []Candidate, scoreThreshold float64) []Detection {
	if scoreThreshold < 0 {
		scoreThreshold = 0
	}

	detections := make([]Detection, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Stride <= 0 || candidate.Row < 0 || candidate.Col < 0 {
			continue
		}
		if !finite(candidate.Cls) || !finite(candidate.Obj) ||
			!finite(candidate.BX) || !finite(candidate.BY) ||
			!finite(candidate.BW) || !finite(candidate.BH) {
			continue
		}

		score := math.Sqrt(clamp01(candidate.Cls) * clamp01(candidate.Obj))
		if !finite(score) || score < scoreThreshold {
			continue
		}

		stride := float64(candidate.Stride)
		width := math.Exp(candidate.BW) * stride
		height := math.Exp(candidate.BH) * stride
		if !finite(width) || !finite(height) || width <= 0 || height <= 0 {
			continue
		}

		centreX := (float64(candidate.Col) + candidate.BX) * stride
		centreY := (float64(candidate.Row) + candidate.BY) * stride
		if !finite(centreX) || !finite(centreY) {
			continue
		}

		detections = append(detections, Detection{
			X:     centreX - width/2,
			Y:     centreY - height/2,
			W:     width,
			H:     height,
			Score: score,
		})
	}

	return detections
}

// NonMaxSuppression keeps the highest-scoring box of every overlapping group.
// The output is stable: equal scores keep the first candidate in input order.
func NonMaxSuppression(detections []Detection, iouThreshold float64) []Detection {
	if len(detections) == 0 {
		return nil
	}
	if iouThreshold <= 0 {
		iouThreshold = defaultIouThreshold
	}

	order := make([]int, len(detections))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(left, right int) bool {
		return detections[order[left]].Score > detections[order[right]].Score
	})

	kept := make([]Detection, 0, len(detections))
	for _, index := range order {
		box := detections[index]
		suppressed := false
		for _, winner := range kept {
			if intersectionOverUnion(box, winner) > iouThreshold {
				suppressed = true
				break
			}
		}
		if !suppressed {
			kept = append(kept, box)
		}
	}

	return kept
}

// RectFor turns a detection into the pixel region to alter. expand is a
// fraction of the face size added on every side (0.15 = 15%), clamped to the
// image bounds.
func RectFor(detection Detection, expand float64, width, height int) Rect {
	if width <= 0 || height <= 0 || detection.W <= 0 || detection.H <= 0 {
		return Rect{}
	}
	if expand < 0 {
		expand = 0
	}

	padX := detection.W * expand
	padY := detection.H * expand

	left := int(math.Floor(detection.X - padX))
	top := int(math.Floor(detection.Y - padY))
	right := int(math.Ceil(detection.X + detection.W + padX))
	bottom := int(math.Ceil(detection.Y + detection.H + padY))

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

// intersectionOverUnion returns the overlap ratio of two boxes.
func intersectionOverUnion(left, right Detection) float64 {
	leftX := math.Max(left.X, right.X)
	leftY := math.Max(left.Y, right.Y)
	rightX := math.Min(left.X+left.W, right.X+right.W)
	rightY := math.Min(left.Y+left.H, right.Y+right.H)

	interWidth := math.Max(0, rightX-leftX)
	interHeight := math.Max(0, rightY-leftY)
	intersection := interWidth * interHeight
	if intersection <= 0 {
		return 0
	}

	union := left.W*left.H + right.W*right.H - intersection
	if union <= 0 {
		return 0
	}

	return intersection / union
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}

	return value
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
