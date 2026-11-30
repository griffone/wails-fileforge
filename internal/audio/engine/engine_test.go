package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseEncoderListKeepsOnlyAudioEncoders(t *testing.T) {
	output := `
Encoders:
 V..... libx264              H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (codec h264)
 A..... libmp3lame           libmp3lame MP3 (MPEG audio layer 3) (codec mp3)
 A..... aac                  AAC (Advanced Audio Coding)
 A....D libopus              libopus Opus (codec opus)
 A..... pcm_s16le            PCM signed 16-bit little-endian
 A..... flac                 FLAC (Free Lossless Audio Codec)
 S..... srt                  SubRip subtitle
 ------ 
`
	encoders := ParseEncoderList(output)
	for _, want := range []string{"libmp3lame", "aac", "libopus", "pcm_s16le", "flac"} {
		if _, ok := encoders[want]; !ok {
			t.Fatalf("expected encoder %q in %v", want, encoders)
		}
	}
	for _, unwanted := range []string{"libx264", "srt", "Encoders:", "------"} {
		if _, ok := encoders[unwanted]; ok {
			t.Fatalf("did not expect %q in the audio encoder set", unwanted)
		}
	}
}

func TestFormatResolution(t *testing.T) {
	format, err := FormatByName("")
	if err != nil || format.Name != FormatMP3 {
		t.Fatalf("expected mp3 default, got %+v err=%v", format, err)
	}

	format, err = FormatByName("FLAC")
	if err != nil || format.Name != FormatFLAC || !format.Lossless {
		t.Fatalf("expected lossless flac, got %+v err=%v", format, err)
	}

	if _, err := FormatByName("ogg"); err == nil || err.Code != ErrorCodeFormatUnsupported {
		t.Fatalf("expected unsupported format, got %v", err)
	}

	if got := TargetFormatForInput("clip.OGG"); got.Name != FormatOpus {
		t.Fatalf("expected ogg to map to opus, got %q", got.Name)
	}
	if got := TargetFormatForInput("clip.aac"); got.Name != FormatM4A {
		t.Fatalf("expected aac to map to m4a, got %q", got.Name)
	}
	if got := TargetFormatForInput("clip.wma"); got.Name != FormatMP3 {
		t.Fatalf("expected wma to fall back to mp3, got %q", got.Name)
	}
	if got := TargetFormatForInput("clip.m4a"); got.Name != FormatM4A {
		t.Fatalf("expected m4a to be preserved, got %q", got.Name)
	}
}

func TestBuildArgsUsesEncoderAndDropsVideo(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "clip.mp3")

	args, err := BuildArgs(Request{InputPath: input, OutputPath: output, Format: FormatMP3})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}
	for _, want := range [][]string{
		{"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin"},
		{"-vn"},
		{"-c:a", "libmp3lame"},
		{"-b:a", "192k"},
	} {
		if !containsSequence(args, want...) {
			t.Fatalf("expected %v in %v", want, args)
		}
	}
	if args[len(args)-1] != output {
		t.Fatalf("expected output last, got %q", args[len(args)-1])
	}
}

func TestBuildArgsLosslessIgnoresBitrate(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	args, err := BuildArgs(Request{InputPath: input, OutputPath: filepath.Join(dir, "clip.flac"), Format: FormatFLAC, BitrateKbps: 320})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}
	if containsSequence(args, "-b:a") {
		t.Fatalf("lossless output must not carry a bitrate, got %v", args)
	}
	if !containsSequence(args, "-c:a", "flac") {
		t.Fatalf("expected the flac encoder, got %v", args)
	}
}

func TestBuildArgsRange(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	tests := []struct {
		name        string
		start       float64
		end         float64
		wantSeek    string
		wantTrimmed string
	}{
		{name: "no range", start: 0, end: 0},
		{name: "start only", start: 2, end: 0, wantSeek: "2"},
		{name: "start and end", start: 2.5, end: 6, wantSeek: "2.5", wantTrimmed: "3.5"},
		{name: "both unset", start: 0, end: 0},
	}

	for index, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := filepath.Join(dir, fmt.Sprintf("clip-%d.mp3", index))
			args, err := BuildArgs(Request{
				InputPath:    input,
				OutputPath:   output,
				Format:       FormatMP3,
				StartSeconds: testCase.start,
				EndSeconds:   testCase.end,
			})
			if err != nil {
				t.Fatalf("build args: %v", err)
			}

			inputIndex := indexOf(args, "-i")
			if inputIndex < 0 {
				t.Fatalf("expected -i in %v", args)
			}

			seekIndex := indexOf(args, "-ss")
			if testCase.wantSeek == "" {
				if seekIndex >= 0 {
					t.Fatalf("expected no -ss, got %v", args)
				}
			} else {
				if seekIndex < 0 || seekIndex >= inputIndex {
					t.Fatalf("expected -ss before -i, got %v", args)
				}
				if seekIndex+1 >= len(args) || args[seekIndex+1] != testCase.wantSeek {
					t.Fatalf("expected -ss %s, got %v", testCase.wantSeek, args)
				}
			}

			trimIndex := indexOf(args, "-t")
			if testCase.wantTrimmed == "" {
				if trimIndex >= 0 {
					t.Fatalf("expected no -t, got %v", args)
				}
			} else {
				if trimIndex < 0 || trimIndex <= inputIndex {
					t.Fatalf("expected -t after -i, got %v", args)
				}
				if trimIndex+1 >= len(args) || args[trimIndex+1] != testCase.wantTrimmed {
					t.Fatalf("expected -t %s, got %v", testCase.wantTrimmed, args)
				}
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
			if args[len(args)-1] != output {
				t.Fatalf("expected output last, got %q", args[len(args)-1])
			}
		})
	}
}

func TestValidateRequestRange(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	tests := []struct {
		name  string
		start float64
		end   float64
		want  string
	}{
		{name: "negative start", start: -1, end: 0, want: ErrorCodeRangeInvalid},
		{name: "end equals start", start: 5, end: 5, want: ErrorCodeRangeInvalid},
		{name: "end before start", start: 5, end: 4, want: ErrorCodeRangeInvalid},
		{name: "negative end", start: 0, end: -1, want: ErrorCodeRangeInvalid},
		{name: "start only", start: 2, end: 0},
		{name: "end only", start: 0, end: 3},
		{name: "fractional range", start: 1.5, end: 2.25},
	}

	for index, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := filepath.Join(dir, fmt.Sprintf("clip-%d.mp3", index))
			err := ValidateRequest(Request{
				InputPath:    input,
				OutputPath:   output,
				Format:       FormatMP3,
				StartSeconds: testCase.start,
				EndSeconds:   testCase.end,
			})
			if testCase.want == "" {
				if err != nil {
					t.Fatalf("expected a valid range, got %v", err)
				}
				return
			}
			if err == nil || err.Code != testCase.want {
				t.Fatalf("expected %q, got %v", testCase.want, err)
			}
		})
	}
}

func TestConvertProgressUsesTrimmedDuration(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	original := SourceDurationProbe
	t.Cleanup(func() {
		SourceDurationProbe = original
	})
	SourceDurationProbe = func(context.Context, string) (float64, bool) {
		return 10, true
	}

	runner := &captureProgressRunner{}
	err := Convert(context.Background(), stubRuntimeProbe{}, runner, Request{
		InputPath:    input,
		OutputPath:   filepath.Join(dir, "clip.mp3"),
		Format:       FormatMP3,
		StartSeconds: 2,
		EndSeconds:   5,
	}, func(float64, string) {})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}

	if runner.durationSeconds != 3 {
		t.Fatalf("progress duration = %v, want 3", runner.durationSeconds)
	}
}

func TestConvertProgressUsesRemainingDurationForStartOnly(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	original := SourceDurationProbe
	t.Cleanup(func() {
		SourceDurationProbe = original
	})
	SourceDurationProbe = func(context.Context, string) (float64, bool) {
		return 10, true
	}

	runner := &captureProgressRunner{}
	err := Convert(context.Background(), stubRuntimeProbe{}, runner, Request{
		InputPath:    input,
		OutputPath:   filepath.Join(dir, "clip.mp3"),
		Format:       FormatMP3,
		StartSeconds: 4,
	}, func(float64, string) {})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}

	if runner.durationSeconds != 6 {
		t.Fatalf("progress duration = %v, want 6", runner.durationSeconds)
	}
}

type stubRuntimeProbe struct{}

func (stubRuntimeProbe) Check(context.Context) error { return nil }

// captureProgressRunner records the duration the encoder was told to expect and
// writes a placeholder output so the atomic publish path completes.
type captureProgressRunner struct {
	durationSeconds float64
}

func (r *captureProgressRunner) Run(_ context.Context, _ string, args []string) error {
	return os.WriteFile(args[len(args)-1], []byte("output"), 0o644)
}

func (r *captureProgressRunner) RunWithProgress(_ context.Context, _ string, args []string, durationSeconds float64, _ func(percent float64, message string)) error {
	r.durationSeconds = durationSeconds
	return r.Run(context.Background(), "ffmpeg", args)
}

func indexOf(args []string, want string) int {
	for index, value := range args {
		if value == want {
			return index
		}
	}

	return -1
}

func TestValidateRequestRejectsFormatMismatch(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	err := ValidateRequest(Request{InputPath: input, OutputPath: filepath.Join(dir, "clip.opus"), Format: FormatMP3})
	if err == nil || err.Code != ErrorCodeFormatMismatch {
		t.Fatalf("expected a format mismatch, got %v", err)
	}
}

func TestParseLoudnormReport(t *testing.T) {
	output := `[Parsed_loudnorm_0 @ 0x7f95b4003900] 
{
	"input_i" : "-21.75",
	"input_tp" : "-18.06",
	"input_lra" : "0.00",
	"input_thresh" : "-31.75",
	"output_i" : "-14.05",
	"output_tp" : "-10.31",
	"output_lra" : "0.00",
	"output_thresh" : "-24.05",
	"normalization_type" : "linear",
	"target_offset" : "0.05"
}
size=      48KiB time=00:00:02.00 bitrate= 198.3kbits/s speed=39.5x`

	result, ok := ParseLoudnormReport(output)
	if !ok {
		t.Fatal("expected the report to parse")
	}
	if result.InputLUFS != -21.75 || result.OutputLUFS != -14.05 {
		t.Fatalf("unexpected loudness values: %+v", result)
	}
	if result.InputTruePeak != -18.06 || result.OutputTruePeak != -10.31 {
		t.Fatalf("unexpected true peak values: %+v", result)
	}
	if result.NormalizationType != "linear" {
		t.Fatalf("expected linear normalization, got %q", result.NormalizationType)
	}

	if _, ok := ParseLoudnormReport("no report here"); ok {
		t.Fatal("expected malformed output to be rejected")
	}
}

func TestResolveLoudnormTargetAndTruePeak(t *testing.T) {
	tests := map[string]float64{
		"":          -14,
		"streaming": -14,
		"broadcast": -23,
		"podcast":   -16,
		"-23":       -23,
	}
	for raw, want := range tests {
		target, err := ResolveLoudnormTarget(raw)
		if err != nil {
			t.Fatalf("ResolveLoudnormTarget(%q): %v", raw, err)
		}
		if target.IntegratedLoudness != want {
			t.Fatalf("ResolveLoudnormTarget(%q) = %.0f, want %.0f", raw, target.IntegratedLoudness, want)
		}
	}
	if _, err := ResolveLoudnormTarget("loud"); err == nil || err.Code != ErrorCodeTargetLufsInvalid {
		t.Fatalf("expected an invalid target error, got %v", err)
	}

	for _, valid := range []float64{0, -1.5, -9} {
		if err := ValidateTruePeak(valid); err != nil {
			t.Fatalf("expected %v to be a valid true peak: %v", valid, err)
		}
	}
	for _, invalid := range []float64{1, -10} {
		if err := ValidateTruePeak(invalid); err == nil || err.Code != ErrorCodeTruePeakInvalid {
			t.Fatalf("expected %v to be rejected, got %v", invalid, err)
		}
	}
}

func TestApplyFilterCarriesMeasuredValues(t *testing.T) {
	target, _ := ResolveLoudnormTarget("podcast")
	report := loudnormReport{
		InputI:       "-20.5",
		InputTP:      "-1.2",
		InputLRA:     "4.0",
		InputThresh:  "-30.0",
		TargetOffset: "0.10",
	}
	filter := BuildLoudnormApplyFilter(target, -2, report)
	for _, want := range []string{
		"I=-16.0",
		"TP=-2.0",
		"measured_I=-20.5",
		"measured_TP=-1.2",
		"measured_LRA=4.0",
		"measured_thresh=-30.0",
		"offset=0.10",
		"linear=true",
		"print_format=json",
	} {
		if !strings.Contains(filter, want) {
			t.Fatalf("expected %q in %q", want, filter)
		}
	}
}

func containsSequence(args []string, want ...string) bool {
	if len(want) == 0 {
		return true
	}
	for index := 0; index+len(want) <= len(args); index++ {
		matched := true
		for offset, value := range want {
			if args[index+offset] != value {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}
