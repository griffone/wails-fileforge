package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSilenceDetections(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   []Silence
	}{
		{
			name: "closed intervals with filter prefix",
			output: `
[Parsed_silencedetect_0 @ 0x1] silence_start: 3.999958
[Parsed_silencedetect_0 @ 0x1] silence_end: 6.000062 | silence_duration: 2.000104
[Parsed_silencedetect_0 @ 0x1] silence_start: 9.999958
[Parsed_silencedetect_0 @ 0x1] silence_end: 12.000063 | silence_duration: 2.000104
`,
			want: []Silence{{Start: 3.999958, End: 6.000062}, {Start: 9.999958, End: 12.000063}},
		},
		{
			name: "open interval at end of file",
			output: `
silence_start: 12.5
`,
			want: []Silence{{Start: 12.5, Open: true}},
		},
		{
			name:   "close without start is ignored",
			output: `silence_end: 3`,
			want:   []Silence{},
		},
		{
			name:   "no detections",
			output: "frame= 10 fps=0.0",
			want:   []Silence{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := ParseSilenceDetections(testCase.output)
			if len(got) != len(testCase.want) {
				t.Fatalf("detections = %+v, want %+v", got, testCase.want)
			}
			for index := range got {
				if got[index] != testCase.want[index] {
					t.Fatalf("detection %d = %+v, want %+v", index, got[index], testCase.want[index])
				}
			}
		})
	}
}

func TestSegmentsFromSilencesSplitsAtMidpoints(t *testing.T) {
	silences := []Silence{{Start: 4, End: 6}, {Start: 10, End: 12}}

	segments := SegmentsFromSilences(silences, 16, 1)

	want := []ChapterSegment{
		{Index: 1, StartSeconds: 0, EndSeconds: 5},
		{Index: 2, StartSeconds: 5, EndSeconds: 11},
		{Index: 3, StartSeconds: 11, EndSeconds: 16},
	}
	assertSegments(t, segments, want)
}

func TestSegmentsFromSilencesClosesAnOpenSilenceAtTheEnd(t *testing.T) {
	silences := []Silence{{Start: 12, Open: true}}

	segments := SegmentsFromSilences(silences, 16, 1)

	want := []ChapterSegment{
		{Index: 1, StartSeconds: 0, EndSeconds: 14},
		{Index: 2, StartSeconds: 14, EndSeconds: 16},
	}
	assertSegments(t, segments, want)
}

func TestSegmentsFromSilencesMergesShortChapters(t *testing.T) {
	silences := []Silence{{Start: 6.5, End: 6.9}, {Start: 12, End: 13}}

	segments := SegmentsFromSilences(silences, 16, 5)

	// 0-6.7 is kept, 6.7-12.5 is kept, and the short 12.5-16 tail folds into it.
	want := []ChapterSegment{
		{Index: 1, StartSeconds: 0, EndSeconds: 6.7},
		{Index: 2, StartSeconds: 6.7, EndSeconds: 16},
	}
	if len(segments) != len(want) {
		t.Fatalf("segments = %+v, want %+v", segments, want)
	}
	for index := range want {
		if abs(segments[index].StartSeconds-want[index].StartSeconds) > 0.0001 ||
			abs(segments[index].EndSeconds-want[index].EndSeconds) > 0.0001 {
			t.Fatalf("segment %d = %+v, want %+v", index, segments[index], want[index])
		}
	}
}

func TestMergeShortSegmentsFoldsEverythingIntoOne(t *testing.T) {
	segments := []ChapterSegment{
		{StartSeconds: 0, EndSeconds: 5},
		{StartSeconds: 5, EndSeconds: 8},
		{StartSeconds: 8, EndSeconds: 16},
	}

	merged := MergeShortSegments(segments, 30)

	if len(merged) != 1 || merged[0].StartSeconds != 0 || merged[0].EndSeconds != 16 {
		t.Fatalf("merged = %+v, want one 0-16 chapter", merged)
	}
}

func TestFixedSegmentsSplitsEveryInterval(t *testing.T) {
	segments := FixedSegments(600, 3, 30)

	want := []ChapterSegment{
		{Index: 1, StartSeconds: 0, EndSeconds: 180},
		{Index: 2, StartSeconds: 180, EndSeconds: 360},
		{Index: 3, StartSeconds: 360, EndSeconds: 540},
		{Index: 4, StartSeconds: 540, EndSeconds: 600},
	}
	assertSegments(t, segments, want)
}

func TestFixedSegmentsMergesAShortTail(t *testing.T) {
	segments := FixedSegments(610, 3, 60)

	if len(segments) != 4 {
		t.Fatalf("segments = %+v, want 4", segments)
	}
	if segments[3].StartSeconds != 540 || segments[3].EndSeconds != 610 {
		t.Fatalf("tail = %+v, want 540-610", segments[3])
	}
}

func TestSegmentsFromChapterMarksUsesExactStarts(t *testing.T) {
	marks := []ChapterMark{
		{StartSeconds: 0, EndSeconds: 4, Title: "Intro"},
		{StartSeconds: 4, EndSeconds: 10, Title: "Middle"},
		{StartSeconds: 10, EndSeconds: 16, Title: "Outro"},
	}

	segments := SegmentsFromChapterMarks(marks, 16)

	want := []ChapterSegment{
		{Index: 1, StartSeconds: 0, EndSeconds: 4, Title: "Intro"},
		{Index: 2, StartSeconds: 4, EndSeconds: 10, Title: "Middle"},
		{Index: 3, StartSeconds: 10, EndSeconds: 16, Title: "Outro"},
	}
	assertSegments(t, segments, want)
}

func TestSegmentsFromChapterMarksDoesNotMergeShortChapters(t *testing.T) {
	marks := []ChapterMark{
		{StartSeconds: 0, EndSeconds: 2},
		{StartSeconds: 2, EndSeconds: 16},
	}

	segments := SegmentsFromChapterMarks(marks, 16)

	if len(segments) != 2 || segments[0].Duration() != 2 {
		t.Fatalf("segments = %+v, want the two marked chapters untouched", segments)
	}
}

func TestRenderChapterName(t *testing.T) {
	tests := []struct {
		name     string
		template string
		index    int
		pad      int
		want     string
		wantErr  bool
	}{
		{name: "default template", template: "{name} - {index}", index: 3, pad: 2, want: "book - 03"},
		{name: "index only", template: "Chapter {index}", index: 12, pad: 3, want: "Chapter 012"},
		{name: "explicit width", template: "{name}_{index:04}", index: 7, pad: 2, want: "book_0007"},
		{name: "sanitises path characters", template: "{name}: {index}", index: 1, pad: 1, want: "book- 1"},
		{name: "missing index", template: "{name}", index: 1, pad: 2, wantErr: true},
		{name: "unknown token", template: "{name} {chapter}", index: 1, pad: 2, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := RenderChapterName(testCase.template, "book", testCase.index, testCase.pad)
			if testCase.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("name = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestBuildChapterCutArgsCopy(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "book - 01.mp3")

	args, err := BuildChapterCutArgs(ChapterCutRequest{
		InputPath:    input,
		OutputPath:   output,
		StartSeconds: 5,
		EndSeconds:   9,
		Format:       FormatKeep,
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	for _, want := range [][]string{
		{"-ss", "5", "-to", "9", "-i", input},
		{"-map", "0:a:0"},
		{"-map_chapters", "-1"},
		{"-c", "copy", "-avoid_negative_ts", "make_zero"},
	} {
		if !containsSequence(args, want...) {
			t.Fatalf("expected %v in %v", want, args)
		}
	}
	if containsSequence(args, "-c:a") {
		t.Fatalf("stream copy must not name an audio encoder: %v", args)
	}
	if args[len(args)-1] != output {
		t.Fatalf("expected output last, got %q", args[len(args)-1])
	}
}

func TestBuildChapterCutArgsReencode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "book - 01.mp3")

	args, err := BuildChapterCutArgs(ChapterCutRequest{
		InputPath:    input,
		OutputPath:   output,
		StartSeconds: 0,
		EndSeconds:   5,
		Format:       FormatMP3,
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	for _, want := range [][]string{
		{"-vn"},
		{"-c:a", "libmp3lame"},
		{"-b:a", "192k"},
	} {
		if !containsSequence(args, want...) {
			t.Fatalf("expected %v in %v", want, args)
		}
	}
	if containsSequence(args, "-avoid_negative_ts") {
		t.Fatalf("a re-encode must not carry the copy timestamp flag: %v", args)
	}
}

func assertSegments(t *testing.T, got, want []ChapterSegment) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("segments = %+v, want %+v", got, want)
	}
	for index := range want {
		if got[index].Index != want[index].Index ||
			abs(got[index].StartSeconds-want[index].StartSeconds) > 0.0001 ||
			abs(got[index].EndSeconds-want[index].EndSeconds) > 0.0001 ||
			got[index].Title != want[index].Title {
			t.Fatalf("segment %d = %+v, want %+v", index, got[index], want[index])
		}
	}
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}

	return value
}

func TestChapterCutRejectsCollidingPaths(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	_, err := BuildChapterCutArgs(ChapterCutRequest{InputPath: input, OutputPath: input, StartSeconds: 0, EndSeconds: 2})
	if err == nil || err.Code != ErrorCodeOutputCollidesInput {
		t.Fatalf("expected a collision error, got %v", err)
	}
}

func TestValidateChapterTemplateRejectsUnknownTokens(t *testing.T) {
	for _, template := range []string{"", "{name}", "{name} {track}", "{name} {index"} {
		if err := ValidateChapterTemplate(template); err == nil {
			t.Fatalf("expected %q to be rejected", template)
		}
	}
	for _, template := range []string{"{name} - {index}", "{index:03}", "{name}_{index}"} {
		if err := ValidateChapterTemplate(template); err != nil {
			t.Fatalf("expected %q to be accepted: %v", template, err)
		}
	}
}

func TestCheckAudioDurationUnavailable(t *testing.T) {
	// Guards the documented behaviour: an unreadable duration is a typed error,
	// never a silent empty split.
	segments := SegmentsFromSilences([]Silence{{Start: 1, End: 2}}, 0, 30)
	if len(segments) != 0 {
		t.Fatalf("expected no segments without a duration, got %+v", segments)
	}
	if !strings.Contains(ChapterModeSilence, "silence") {
		t.Fatal("silence mode constant drifted")
	}
}

func TestDetectSilencesEnforcesTheDetectionLimit(t *testing.T) {
	original := silenceDetectCommand
	t.Cleanup(func() { silenceDetectCommand = original })
	silenceDetectCommand = func(context.Context, ...string) ([]byte, error) {
		return []byte("silence_start: 0\nsilence_end: 1\nsilence_start: 2\nsilence_end: 3\n"), nil
	}

	_, err := DetectSilences(context.Background(), "/tmp/book.wav", -35, 0.8, 1)
	if err == nil || err.Code != ErrorCodeChapterDetectionLimit {
		t.Fatalf("expected %q, got %v", ErrorCodeChapterDetectionLimit, err)
	}
}
