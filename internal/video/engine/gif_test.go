package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gifTestRequest(t *testing.T) GIFRequest {
	t.Helper()

	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	return GIFRequest{
		InputPath:  input,
		OutputPath: filepath.Join(dir, "clip_clip.gif"),
		Start:      1.5,
		Duration:   10,
		FPS:        GIFDefaultFPS,
		Width:      GIFDefaultWidth,
		Dither:     GIFDitherSierra24A,
		Loop:       0,
	}
}

func argAfter(args []string, flag string) string {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag {
			return args[index+1]
		}
	}

	return ""
}

func TestBuildGIFArgsUsesTheCanonicalPaletteChain(t *testing.T) {
	req := gifTestRequest(t)

	args, argsErr := BuildGIFArgs(req)
	if argsErr != nil {
		t.Fatalf("build args: %v", argsErr)
	}

	filter := argAfter(args, "-vf")
	wantFilter := "fps=12,scale=480:-2:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=256:stats_mode=diff[p];[s1][p]paletteuse=dither=sierra2_4a:diff_mode=rectangle"
	if filter != wantFilter {
		t.Fatalf("filter = %q\nwant     %q", filter, wantFilter)
	}
	if strings.Contains(filter, "'") || strings.Contains(filter, "`") {
		t.Fatalf("filter must not be shell-quoted: %q", filter)
	}
	if got := argAfter(args, "-loop"); got != "0" {
		t.Fatalf("-loop = %q, want 0", got)
	}
	if got := argAfter(args, "-ss"); got != "1.500" {
		t.Fatalf("-ss = %q", got)
	}
	if got := argAfter(args, "-t"); got != "10.000" {
		t.Fatalf("-t = %q", got)
	}
	if args[len(args)-1] != req.OutputPath {
		t.Fatalf("last arg = %q, want the output path", args[len(args)-1])
	}
	if !hasArgSequence(args, "-i", req.InputPath) {
		t.Fatalf("args must pass the input path after -i: %#v", args)
	}
}

func TestGIFDitherVariantsAreRenderedInTheFilter(t *testing.T) {
	for _, dither := range []string{GIFDitherSierra24A, GIFDitherBayer, GIFDitherNone} {
		req := gifTestRequest(t)
		req.Dither = dither
		args, argsErr := BuildGIFArgs(req)
		if argsErr != nil {
			t.Fatalf("%s: %v", dither, argsErr)
		}
		if !strings.Contains(argAfter(args, "-vf"), "dither="+dither) {
			t.Fatalf("%s: filter %q", dither, argAfter(args, "-vf"))
		}
	}
}

func TestValidateGIFRequestRejectsOutOfRangeOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*GIFRequest)
		code   string
	}{
		{name: "fps low", mutate: func(r *GIFRequest) { r.FPS = 4 }, code: ErrorCodeVideoGIFFPSInvalid},
		{name: "fps high", mutate: func(r *GIFRequest) { r.FPS = 31 }, code: ErrorCodeVideoGIFFPSInvalid},
		{name: "width low", mutate: func(r *GIFRequest) { r.Width = 159 }, code: ErrorCodeVideoGIFWidthInvalid},
		{name: "width high", mutate: func(r *GIFRequest) { r.Width = 1281 }, code: ErrorCodeVideoGIFWidthInvalid},
		{name: "duration zero", mutate: func(r *GIFRequest) { r.Duration = 0 }, code: ErrorCodeVideoGIFTimeRangeInvalid},
		{name: "duration cap", mutate: func(r *GIFRequest) { r.Duration = 121 }, code: ErrorCodeVideoGIFDurationLimit},
		{name: "negative start", mutate: func(r *GIFRequest) { r.Start = -1 }, code: ErrorCodeVideoGIFTimeRangeInvalid},
		{name: "unknown dither", mutate: func(r *GIFRequest) { r.Dither = "atkinson" }, code: ErrorCodeVideoGIFDitherInvalid},
		{name: "negative loop", mutate: func(r *GIFRequest) { r.Loop = -1 }, code: ErrorCodeVideoGIFLoopInvalid},
		{name: "not gif", mutate: func(r *GIFRequest) { r.OutputPath = strings.TrimSuffix(r.OutputPath, ".gif") + ".webp" }, code: ErrorCodeVideoGIFValidation},
	}

	for _, testCase := range cases {
		req := gifTestRequest(t)
		testCase.mutate(&req)
		err := ValidateGIFRequest(req)
		if err == nil || err.Code != testCase.code {
			t.Fatalf("%s: expected %s, got %#v", testCase.name, testCase.code, err)
		}
	}
}

func TestGenerateGIFPublishesTheOutputAndLeavesNoTemp(t *testing.T) {
	req := gifTestRequest(t)
	runner := &recordingRunner{}

	if err := GenerateGIF(context.Background(), stubMergeRuntimeProbe{}, runner, req, nil); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, statErr := os.Stat(req.OutputPath); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(req.OutputPath))
}

func TestGenerateGIFRemovesThePartialOutputOnCancel(t *testing.T) {
	req := gifTestRequest(t)
	runner := &recordingRunner{run: func(_ context.Context, _ string, args []string) error {
		if len(args) > 0 {
			_ = os.WriteFile(args[len(args)-1], []byte("partial"), 0o644)
		}
		return context.Canceled
	}}

	err := GenerateGIF(context.Background(), stubMergeRuntimeProbe{}, runner, req, nil)
	if err == nil || err.Code != "CANCELED" {
		t.Fatalf("expected CANCELED, got %#v", err)
	}
	if _, statErr := os.Stat(req.OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("cancel must not publish an output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(req.OutputPath))
}

func TestGenerateGIFReportsAMissingInput(t *testing.T) {
	req := gifTestRequest(t)
	if err := os.Remove(req.InputPath); err != nil {
		t.Fatalf("remove input: %v", err)
	}

	err := GenerateGIF(context.Background(), stubMergeRuntimeProbe{}, &recordingRunner{}, req, nil)
	if err == nil || err.Code != ErrorCodeVideoGIFValidation {
		t.Fatalf("expected validation, got %#v", err)
	}
}

type gifProgressRunner struct {
	percents []float64
	args     []string
}

func (r *gifProgressRunner) Run(_ context.Context, _ string, args []string) error {
	return writeRunnerOutput(args)
}

func (r *gifProgressRunner) RunWithProgress(_ context.Context, _ string, args []string, _ float64, onProgress func(percent float64, message string)) error {
	r.args = args
	for _, percent := range r.percents {
		onProgress(percent, "frame")
	}

	return writeRunnerOutput(args)
}

func TestGenerateGIFMapsFFmpegProgressIntoTheEventRange(t *testing.T) {
	req := gifTestRequest(t)
	runner := &gifProgressRunner{percents: []float64{0, 50, 100}}
	var events []ImageExportProgressEvent

	if err := GenerateGIF(context.Background(), stubMergeRuntimeProbe{}, runner, req, func(evt ImageExportProgressEvent) {
		events = append(events, evt)
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if len(events) < 4 {
		t.Fatalf("events = %#v", events)
	}
	previous := -1.0
	for _, evt := range events {
		if evt.Percent < 0 || evt.Percent > 100 {
			t.Fatalf("percent out of range: %#v", evt)
		}
		if evt.Percent < previous {
			t.Fatalf("progress went backwards: %#v", events)
		}
		previous = evt.Percent
	}
	if events[len(events)-1].Stage != "gif.done" {
		t.Fatalf("last stage = %q", events[len(events)-1].Stage)
	}
	if !strings.Contains(argAfter(runner.args, "-vf"), "paletteuse") {
		t.Fatalf("the palette filter must reach the progress runner: %#v", runner.args)
	}
}

func hasArgSequence(args []string, want ...string) bool {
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
