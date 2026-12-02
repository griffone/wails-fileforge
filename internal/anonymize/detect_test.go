package anonymize

import (
	"math"
	"testing"
)

func TestDecodeCandidatesKnownAnchor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		candidate Candidate
		want      Detection
	}{
		{
			name:      "unit box at stride 32",
			candidate: Candidate{Stride: 32, Row: 2, Col: 3, Cls: 0.81, Obj: 0.81, BW: 0, BH: 0},
			want:      Detection{X: 80, Y: 48, W: 32, H: 32, Score: 0.81},
		},
		{
			name:      "expanded width doubles",
			candidate: Candidate{Stride: 8, Row: 1, Col: 5, Cls: 0.64, Obj: 1, BW: math.Log(2), BH: math.Log(0.5)},
			want:      Detection{X: 32, Y: 6, W: 16, H: 4, Score: 0.8},
		},
		{
			name:      "scores are clipped before the square root",
			candidate: Candidate{Stride: 16, Row: 0, Col: 0, Cls: 4, Obj: 0.25, BW: 0, BH: 0},
			want:      Detection{X: -8, Y: -8, W: 16, H: 16, Score: 0.5},
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := DecodeCandidates([]Candidate{test.candidate}, 0)
			if len(got) != 1 {
				t.Fatalf("decoded %d detections, want 1", len(got))
			}

			assertDetection(t, got[0], test.want)
		})
	}
}

func TestDecodeCandidatesFilters(t *testing.T) {
	t.Parallel()

	candidates := []Candidate{
		{Stride: 32, Row: 0, Col: 0, Cls: 0.9, Obj: 0.9, BW: 0, BH: 0},       // score 0.9
		{Stride: 32, Row: 0, Col: 1, Cls: 0.2, Obj: 0.2, BW: 0, BH: 0},       // score 0.2
		{Stride: 0, Row: 0, Col: 0, Cls: 1, Obj: 1, BW: 0, BH: 0},            // bad stride
		{Stride: 32, Row: 0, Col: 0, Cls: math.NaN(), Obj: 1, BW: 0, BH: 0},  // not finite
		{Stride: 32, Row: 0, Col: 0, Cls: 1, Obj: 1, BW: math.Inf(1), BH: 0}, // non-finite box
		{Stride: 32, Row: 0, Col: 0, Cls: 1, Obj: 1, BW: 0, BH: math.Log(0)}, // zero height
	}

	got := DecodeCandidates(candidates, 0.6)
	if len(got) != 1 {
		t.Fatalf("decoded %d detections, want 1: %+v", len(got), got)
	}
	if got[0].Score != 0.9 {
		t.Fatalf("score = %v, want 0.9", got[0].Score)
	}
}

func TestNonMaxSuppressionKeepsBestBox(t *testing.T) {
	t.Parallel()

	detections := []Detection{
		{X: 0, Y: 0, W: 10, H: 10, Score: 0.9},
		{X: 1, Y: 1, W: 10, H: 10, Score: 0.8},   // IoU ~0.68, suppressed
		{X: 50, Y: 50, W: 10, H: 10, Score: 0.7}, // disjoint, kept
	}

	got := NonMaxSuppression(detections, defaultIouThreshold)
	if len(got) != 2 {
		t.Fatalf("kept %d detections, want 2", len(got))
	}
	if got[0].Score != 0.9 || got[1].Score != 0.7 {
		t.Fatalf("unexpected survivors: %+v", got)
	}
}

func TestNonMaxSuppressionThreshold(t *testing.T) {
	t.Parallel()

	detections := []Detection{
		{X: 0, Y: 0, W: 10, H: 10, Score: 0.9},
		{X: 5, Y: 0, W: 10, H: 10, Score: 0.8}, // IoU 0.333
	}

	if got := NonMaxSuppression(detections, 0.3); len(got) != 1 {
		t.Fatalf("IoU 0.3 kept %d, want 1", len(got))
	}
	if got := NonMaxSuppression(detections, 0.34); len(got) != 2 {
		t.Fatalf("IoU 0.34 kept %d, want 2", len(got))
	}
}

func TestDecodeScalesToSource(t *testing.T) {
	t.Parallel()

	candidates := []Candidate{{Stride: 32, Row: 1, Col: 1, Cls: 1, Obj: 1, BW: 0, BH: 0}}
	got := Decode(candidates, DecodeOptions{ScoreThreshold: 0.6, ScaleX: 2, ScaleY: 3})
	if len(got) != 1 {
		t.Fatalf("decoded %d detections, want 1", len(got))
	}

	assertDetection(t, got[0], Detection{X: 32, Y: 48, W: 64, H: 96, Score: 1})
}

func TestRectForExpandsAndClamps(t *testing.T) {
	t.Parallel()

	detection := Detection{X: 10, Y: 20, W: 100, H: 50}

	plain := RectFor(detection, 0, 200, 200)
	if plain != (Rect{X: 10, Y: 20, Width: 100, Height: 50}) {
		t.Fatalf("plain rect = %+v", plain)
	}

	expanded := RectFor(detection, 0.1, 200, 200)
	if expanded != (Rect{X: 0, Y: 15, Width: 120, Height: 60}) {
		t.Fatalf("expanded rect = %+v", expanded)
	}

	clamped := RectFor(Detection{X: 180, Y: 190, W: 40, H: 40}, 0.5, 200, 200)
	if clamped != (Rect{X: 160, Y: 170, Width: 40, Height: 30}) {
		t.Fatalf("clamped rect = %+v", clamped)
	}
}

func assertDetection(t *testing.T, got, want Detection) {
	t.Helper()

	const epsilon = 1e-9
	if math.Abs(got.X-want.X) > epsilon ||
		math.Abs(got.Y-want.Y) > epsilon ||
		math.Abs(got.W-want.W) > epsilon ||
		math.Abs(got.H-want.H) > epsilon ||
		math.Abs(got.Score-want.Score) > 1e-6 {
		t.Fatalf("detection = %+v, want %+v", got, want)
	}
}
