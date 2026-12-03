package audio

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	full := append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)
	output, err := exec.Command("ffmpeg", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v (%s)", args, err, strings.TrimSpace(string(output)))
	}
}

// generateSpeechWithPauses builds a 16 s mono WAV: 4 s tone, 2 s silence, 4 s
// tone, 2 s silence and 4 s tone.
func generateSpeechWithPauses(t *testing.T, path string) {
	t.Helper()
	dir := filepath.Dir(path)
	tone := filepath.Join(dir, "tone.wav")
	silence := filepath.Join(dir, "silence.wav")
	runFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4", "-c:a", "pcm_s16le", tone)
	runFFmpeg(t, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=2", "-c:a", "pcm_s16le", silence)

	list := filepath.Join(dir, "concat.txt")
	content := "file 'tone.wav'\nfile 'silence.wav'\nfile 'tone.wav'\nfile 'silence.wav'\nfile 'tone.wav'\n"
	if err := os.WriteFile(list, []byte(content), 0o644); err != nil {
		t.Fatalf("write concat list: %v", err)
	}
	runFFmpeg(t, "-f", "concat", "-safe", "0", "-i", list, "-c", "copy", path)
}

func TestChaptersSilenceIntegration(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "speech.wav")
	generateSpeechWithPauses(t, input)

	tool := NewChaptersTool()
	request := audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{
		"mode":       "silence",
		"noiseDb":    -35,
		"minSilence": 0.8,
		"minChapter": 1,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 3 {
		t.Fatalf("chapters = %d, want 3", len(plan.Outputs))
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 4 {
		t.Fatalf("items = %d, want 3 chapters + summary", len(items))
	}

	sum := 0.0
	for index := 0; index < 3; index++ {
		probed := probeAudioOutput(t, items[index].OutputPath)
		if probed.Codec != "pcm_s16le" {
			t.Fatalf("chapter %d codec = %q, want a stream copy of pcm_s16le", index, probed.Codec)
		}
		if probed.DurationSeconds <= 0 {
			t.Fatalf("chapter %d has no duration", index)
		}
		sum += probed.DurationSeconds
	}
	if delta := sum - 16; delta > 1 || delta < -1 {
		t.Fatalf("chapter duration sum = %.3f, want 16 ± 1", sum)
	}
	if items[3].Details["chapterCount"] != 3 {
		t.Fatalf("summary = %+v", items[3].Details)
	}
}

func TestChaptersFixedIntegrationTenMinuteTone(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "tone.mp3")
	runFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=16000:duration=600", "-c:a", "libmp3lame", "-b:a", "64k", input)

	tool := NewChaptersTool()
	request := audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{
		"mode":       "fixed",
		"minutes":    3,
		"minChapter": 30,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 4 {
		t.Fatalf("chapters = %d, want 4", len(plan.Outputs))
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	sum := 0.0
	for index := 0; index < 4; index++ {
		probed := probeAudioOutput(t, items[index].OutputPath)
		if probed.Codec != "mp3" {
			t.Fatalf("chapter %d codec = %q, want mp3", index, probed.Codec)
		}
		sum += probed.DurationSeconds
	}
	if delta := sum - 600; delta > 1 || delta < -1 {
		t.Fatalf("chapter duration sum = %.3f, want 600 ± 1", sum)
	}
}

func TestChaptersMetadataIntegration(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "base.mp3")
	runFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=16", "-c:a", "libmp3lame", "-b:a", "128k", base)

	metadata := filepath.Join(dir, "chapters.txt")
	content := `;FFMETADATA1
[CHAPTER]
TIMEBASE=1/1000
START=0
END=4000
title=Intro
[CHAPTER]
TIMEBASE=1/1000
START=4000
END=10000
title=Middle
[CHAPTER]
TIMEBASE=1/1000
START=10000
END=16000
title=Outro
`
	if err := os.WriteFile(metadata, []byte(content), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	input := filepath.Join(dir, "book.mp3")
	runFFmpeg(t, "-i", base, "-i", metadata, "-map_metadata", "1", "-codec", "copy", input)

	tool := NewChaptersTool()
	request := audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"mode": "metadata"})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 3 {
		t.Fatalf("chapters = %d, want 3", len(plan.Outputs))
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	wantDurations := []float64{4, 6, 6}
	for index, want := range wantDurations {
		probed := probeAudioOutput(t, items[index].OutputPath)
		if probed.DurationSeconds < want-0.2 || probed.DurationSeconds > want+0.2 {
			t.Fatalf("chapter %d duration = %.3f, want %.1f ± 0.2", index, probed.DurationSeconds, want)
		}
	}
}

func TestChaptersIntegrationHonoursCancellation(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "speech.wav")
	generateSpeechWithPauses(t, input)

	tool := NewChaptersTool()
	request := audioToolRequest(ToolIDAudioChapters, "single", []string{input}, map[string]any{"minChapter": 1})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, execErr := tool.ExecutePlan(ctx, request, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("expected CANCELED, got %v", execErr)
	}
}
