package audio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func stubChapterMarks(t *testing.T, marks []engine.ChapterMark) {
	t.Helper()
	original := probeAudioChapters
	t.Cleanup(func() { probeAudioChapters = original })
	probeAudioChapters = func(context.Context, string) ([]engine.ChapterMark, *engine.AudioError) {
		return marks, nil
	}
}

func stubSilences(t *testing.T, silences []engine.Silence) {
	t.Helper()
	original := detectAudioSilences
	t.Cleanup(func() { detectAudioSilences = original })
	detectAudioSilences = func(context.Context, string, float64, float64, int) ([]engine.Silence, *engine.AudioError) {
		return silences, nil
	}
}

func stubAudioFileOutput(t *testing.T, result engine.ProbedAudio, ok bool) {
	t.Helper()
	original := probeAudioFileOutput
	t.Cleanup(func() { probeAudioFileOutput = original })
	probeAudioFileOutput = func(context.Context, string) (engine.ProbedAudio, bool) {
		return result, ok
	}
}

func TestChaptersSilencePlanBuildsOneOutputPerChapter(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubSilences(t, []engine.Silence{{Start: 4, End: 6}, {Start: 10, End: 12}})

	probe, encoders := planDeps()
	tool := NewChaptersToolWithDeps(probe, &stubRunner{}, encoders)
	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 0}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 3 {
		t.Fatalf("plan = %+v, want 3 chapter outputs", plan)
	}
	if got := plan.Outputs[0].OutputPath; got != filepath.Join(dir, "book_chapters", "book - 01.wav") {
		t.Fatalf("first output = %q", got)
	}
	if plan.Outputs[0].OutputKind != chapterOutputKindFile {
		t.Fatalf("expected a file output, got %+v", plan.Outputs[0])
	}
	if got := plan.EffectiveOptions["chapterCount"]; got != 3 {
		t.Fatalf("chapterCount = %v, want 3", got)
	}
	if got := plan.EffectiveOptions["cutStrategy"]; got != chapterCutStrategyCopy {
		t.Fatalf("cutStrategy = %v, want stream copy", got)
	}
	ranges := chapterRangesByPath(plan)
	first := ranges[plan.Outputs[0].OutputPath]
	if floatDetail(first, "start") != 0 || floatDetail(first, "end") != 5 {
		t.Fatalf("first range = %+v, want 0-5", first)
	}
}

func TestChaptersSilencePlanFailsWhenNothingIsDetected(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubSilences(t, nil)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 0}))
	if planErr == nil {
		t.Fatal("expected a typed no-silences error")
	}
	if planErr.Code != engine.ErrorCodeChapterNoneFound {
		t.Fatalf("code = %q, want %q", planErr.Code, engine.ErrorCodeChapterNoneFound)
	}
}

func TestChaptersSilencePlanMergesShortChapters(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 60, true)
	stubSilences(t, []engine.Silence{{Start: 20, End: 21}, {Start: 40, End: 41}})

	probe, encoders := planDeps()
	plan, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 30, "minutes": 10}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	// 0-20.5, 20.5-40.5 and 40.5-60 are 20.5 s each, all below 30 s, so the
	// whole file folds into a single chapter.
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want 1 merged chapter", len(plan.Outputs))
	}
}

func TestChaptersFixedModePlan(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.mp3")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 600, true)
	stubSilences(t, nil)

	probe, encoders := planDeps()
	plan, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed", "minutes": 3, "minChapter": 30}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 4 {
		t.Fatalf("outputs = %d, want 4", len(plan.Outputs))
	}
	if got := plan.EffectiveOptions["mode"]; got != "fixed" {
		t.Fatalf("mode = %v", got)
	}
}

func TestChaptersMetadataModePlan(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.m4a")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubChapterMarks(t, []engine.ChapterMark{
		{StartSeconds: 0, EndSeconds: 4, Title: "Intro"},
		{StartSeconds: 4, EndSeconds: 10, Title: "Middle"},
		{StartSeconds: 10, EndSeconds: 16, Title: "Outro"},
	})

	probe, encoders := planDeps()
	plan, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "metadata"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 3 {
		t.Fatalf("outputs = %d, want 3", len(plan.Outputs))
	}
	ranges := chapterRangesByPath(plan)
	if ranges[plan.Outputs[1].OutputPath]["title"] != "Middle" {
		t.Fatalf("metadata title was not carried: %+v", ranges[plan.Outputs[1].OutputPath])
	}
}

func TestChaptersMetadataModeWithoutMarksFails(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.m4a")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubChapterMarks(t, nil)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "metadata"}))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterNoMetadata {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterNoMetadata, planErr)
	}
}

func TestChaptersPlanEnforcesDurationCap(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "long.mp3")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, engine.MaxChapterDurationSeconds+1, true)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed"}))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterDurationLimit {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterDurationLimit, planErr)
	}
}

func TestChaptersPlanEnforcesChapterCountCap(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "long.mp3")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 600, true)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed", "minutes": 0.01, "minChapter": 0}))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterCountLimit {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterCountLimit, planErr)
	}
}

func TestChaptersPlanRejectsInvalidNaming(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 60, true)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed", "naming": "{name}"}))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterNamingInvalid {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterNamingInvalid, planErr)
	}
}

func TestChaptersPlanRejectsUnknownMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "tracklist"}))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterModeInvalid {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterModeInvalid, planErr)
	}
}

func TestChaptersPlanRejectsUnsupportedDuration(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 0, false)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeChapterDurationUnavailable {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterDurationUnavailable, planErr)
	}
}

func TestChaptersExecutePlanWritesChaptersAndSummary(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubSilences(t, []engine.Silence{{Start: 4, End: 6}, {Start: 10, End: 12}})
	stubAudioFileOutput(t, engine.ProbedAudio{Codec: "pcm_s16le", DurationSeconds: 0}, true)

	probe, encoders := planDeps()
	runner := &stubRunner{}
	tool := NewChaptersToolWithDeps(probe, runner, encoders)
	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 0}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, nil), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 4 {
		t.Fatalf("items = %d, want 3 chapters + 1 summary", len(items))
	}
	for index := 0; index < 3; index++ {
		if !items[index].Success || items[index].Details["duration"] == nil {
			t.Fatalf("chapter item %d = %+v", index, items[index])
		}
	}
	summary := items[3]
	if summary.OutputPath != filepath.Dir(plan.Outputs[0].OutputPath) {
		t.Fatalf("summary directory = %q", summary.OutputPath)
	}
	if summary.Details["chapterCount"] != 3 {
		t.Fatalf("summary = %+v", summary.Details)
	}
	if len(runner.calls) != 3 {
		t.Fatalf("ffmpeg calls = %d, want 3", len(runner.calls))
	}
}

func TestChaptersExecutePlanReportsAVerificationFailure(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubSilences(t, []engine.Silence{{Start: 4, End: 6}, {Start: 10, End: 12}})
	stubAudioFileOutput(t, engine.ProbedAudio{}, false)

	probe, encoders := planDeps()
	tool := NewChaptersToolWithDeps(probe, &stubRunner{}, encoders)
	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 0}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, nil), plan, nil)
	if execErr == nil || execErr.Code != engine.ErrorCodeChapterVerifyFailed {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeChapterVerifyFailed, execErr)
	}
	for _, item := range items {
		if item.Success {
			t.Fatalf("expected every item to fail, got %+v", item)
		}
	}
}

func TestChaptersExecutePlanHonoursCancellation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubSilences(t, []engine.Silence{{Start: 4, End: 6}, {Start: 10, End: 12}})

	probe, encoders := planDeps()
	tool := NewChaptersToolWithDeps(probe, &stubRunner{}, encoders)
	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 0}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr := tool.ExecutePlan(ctx, audioToolRequest(ToolIDAudioChapters, "single", []string{input}, nil), plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("expected CANCELED, got %v", execErr)
	}
	if len(items) != 0 {
		t.Fatalf("expected no completed items, got %+v", items)
	}
}

func TestChaptersPlanReencodesWhenTheFormatChanges(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 60, true)

	probe, encoders := planDeps()
	plan, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed", "format": "mp3"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if got := plan.EffectiveOptions["cutStrategy"]; got != chapterCutStrategyReencode {
		t.Fatalf("cutStrategy = %v, want re-encode", got)
	}
	if filepath.Ext(plan.Outputs[0].OutputPath) != ".mp3" {
		t.Fatalf("output = %q, want an mp3", plan.Outputs[0].OutputPath)
	}
}

func TestChaptersPlanKeepsCollisionSafeDirectories(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	if err := os.MkdirAll(filepath.Join(dir, "book_chapters"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	stubAudioSourceDuration(t, 60, true)

	probe, encoders := planDeps()
	plan, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "fixed"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if filepath.Base(filepath.Dir(plan.Outputs[0].OutputPath)) != "book_chapters-2" {
		t.Fatalf("directory = %q, want the collision-safe suffix", filepath.Dir(plan.Outputs[0].OutputPath))
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, " "), "already exists") {
		t.Fatalf("expected an adjusted-directory warning, got %v", plan.Warnings)
	}
}

func TestChaptersPlanRejectsVideoInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	_, planErr := NewChaptersToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioChapters, "single", []string{input}, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeInputUnsupported {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeInputUnsupported, planErr)
	}
}
