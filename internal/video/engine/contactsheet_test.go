package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func contactSheetTestRequest(t *testing.T) ContactSheetRequest {
	t.Helper()

	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	return ContactSheetRequest{
		InputPath:   input,
		OutputPath:  filepath.Join(dir, "clip_contact.jpg"),
		Rows:        4,
		Cols:        4,
		ThumbWidth:  320,
		ThumbHeight: 180,
		SampleFPS:   16.0 / 60.0,
		Format:      ContactSheetFormatJPEG,
		Quality:     90,
	}
}

func TestBuildContactSheetArgsTilesOnePage(t *testing.T) {
	req := contactSheetTestRequest(t)

	args, argsErr := BuildContactSheetArgs(req)
	if argsErr != nil {
		t.Fatalf("build args: %v", argsErr)
	}

	filter := argAfter(args, "-vf")
	wantFilter := "fps=0.266667,scale=320:180:flags=lanczos,tile=4x4"
	if filter != wantFilter {
		t.Fatalf("filter = %q\nwant     %q", filter, wantFilter)
	}
	if got := argAfter(args, "-frames:v"); got != "1" {
		t.Fatalf("-frames:v = %q, want 1", got)
	}
	if got := argAfter(args, "-q:v"); got != "5" {
		t.Fatalf("-q:v = %q, want 5 for quality 90", got)
	}
	if args[len(args)-1] != req.OutputPath {
		t.Fatalf("last arg = %q", args[len(args)-1])
	}
}

func TestBuildContactSheetPNGArgsOmitJPEGQuality(t *testing.T) {
	req := contactSheetTestRequest(t)
	req.Format = ContactSheetFormatPNG
	req.OutputPath = strings.TrimSuffix(req.OutputPath, ".jpg") + ".png"

	args, argsErr := BuildContactSheetArgs(req)
	if argsErr != nil {
		t.Fatalf("build args: %v", argsErr)
	}
	for index, arg := range args {
		if arg == "-q:v" {
			t.Fatalf("png must not carry -q:v: %#v", args)
		}
		if arg == "-vf" && index+1 < len(args) && !strings.Contains(args[index+1], "tile=4x4") {
			t.Fatalf("filter = %q", args[index+1])
		}
	}
}

func TestContactSheetJPEGQualityMapping(t *testing.T) {
	if got := contactSheetJPEGQuality(100); got != 2 {
		t.Fatalf("quality 100 = %d, want 2", got)
	}
	if got := contactSheetJPEGQuality(1); got != 31 {
		t.Fatalf("quality 1 = %d, want 31", got)
	}
	if got := contactSheetJPEGQuality(0); got != 31 {
		t.Fatalf("quality 0 = %d, want 31", got)
	}
}

func TestValidateContactSheetRequestRejectsInvalidGrids(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ContactSheetRequest)
		code   string
	}{
		{name: "rows zero", mutate: func(r *ContactSheetRequest) { r.Rows = 0 }, code: ErrorCodeVideoContactSheetGridInvalid},
		{name: "rows nine", mutate: func(r *ContactSheetRequest) { r.Rows = 9 }, code: ErrorCodeVideoContactSheetGridInvalid},
		{name: "cols nine", mutate: func(r *ContactSheetRequest) { r.Cols = 9 }, code: ErrorCodeVideoContactSheetGridInvalid},
		{name: "thumb narrow", mutate: func(r *ContactSheetRequest) { r.ThumbWidth = 79 }, code: ErrorCodeVideoContactSheetWidthInvalid},
		{name: "thumb wide", mutate: func(r *ContactSheetRequest) { r.ThumbWidth = 1281 }, code: ErrorCodeVideoContactSheetWidthInvalid},
		{name: "sample zero", mutate: func(r *ContactSheetRequest) { r.SampleFPS = 0 }, code: ErrorCodeVideoContactSheetIntervalInvalid},
		{name: "quality zero", mutate: func(r *ContactSheetRequest) { r.Quality = 0 }, code: ErrorCodeVideoContactSheetQualityInvalid},
		{name: "bad format", mutate: func(r *ContactSheetRequest) { r.Format = "webp" }, code: ErrorCodeVideoContactSheetFormatInvalid},
		{name: "extension mismatch", mutate: func(r *ContactSheetRequest) { r.OutputPath = strings.TrimSuffix(r.OutputPath, ".jpg") + ".png" }, code: ErrorCodeVideoContactSheetFormatInvalid},
	}

	for _, testCase := range cases {
		req := contactSheetTestRequest(t)
		testCase.mutate(&req)
		err := ValidateContactSheetRequest(req)
		if err == nil || err.Code != testCase.code {
			t.Fatalf("%s: expected %s, got %#v", testCase.name, testCase.code, err)
		}
	}
}

func TestValidateContactSheetAcceptsEightByEight(t *testing.T) {
	req := contactSheetTestRequest(t)
	req.Rows = 8
	req.Cols = 8

	if err := ValidateContactSheetRequest(req); err != nil {
		t.Fatalf("8x8 must be accepted: %#v", err)
	}
}

func TestGenerateContactSheetPublishesAndCleansUp(t *testing.T) {
	req := contactSheetTestRequest(t)
	runner := &recordingRunner{}

	if err := GenerateContactSheet(context.Background(), stubMergeRuntimeProbe{}, runner, req, 60, nil); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, statErr := os.Stat(req.OutputPath); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(req.OutputPath))
}

func TestGenerateContactSheetRemovesThePartialOutputOnCancel(t *testing.T) {
	req := contactSheetTestRequest(t)
	runner := &recordingRunner{run: func(_ context.Context, _ string, args []string) error {
		if len(args) > 0 {
			_ = os.WriteFile(args[len(args)-1], []byte("partial"), 0o644)
		}
		return context.Canceled
	}}

	err := GenerateContactSheet(context.Background(), stubMergeRuntimeProbe{}, runner, req, 60, nil)
	if err == nil || err.Code != "CANCELED" {
		t.Fatalf("expected CANCELED, got %#v", err)
	}
	if _, statErr := os.Stat(req.OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("cancel must not publish an output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(req.OutputPath))
}
