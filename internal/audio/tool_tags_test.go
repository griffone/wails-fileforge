package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func stubTagProbe(t *testing.T, tags engine.Tags) {
	t.Helper()
	original := probeAudioTags
	t.Cleanup(func() { probeAudioTags = original })
	probeAudioTags = func(context.Context, string) (engine.Tags, *engine.AudioError) {
		return tags, nil
	}
}

func TestTagsReadPlanBuildsJSONSidecars(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	plan, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{"mode": "read"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != filepath.Join(dir, "book_tags.json") {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if got := plan.EffectiveOptions["mode"]; got != "read" {
		t.Fatalf("mode = %v", got)
	}
}

func TestTagsReadIsTheDefaultMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.flac")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	plan, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if got := plan.EffectiveOptions["mode"]; got != "read" {
		t.Fatalf("mode = %v, want read", got)
	}
}

func TestTagsWritePlanAddsTaggedOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{Title: "Old"})

	probe, encoders := planDeps()
	plan, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
			"mode":   "write",
			"fields": map[string]any{"title": "New title", "albumArtist": "An Author"},
		}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != filepath.Join(dir, "book_tagged.mp3") {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if got := plan.EffectiveOptions["skipped"]; got != 0 {
		t.Fatalf("skipped = %v, want 0", got)
	}
}

func TestTagsWritePlanSkipsAnUnchangedFile(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{Title: "Same", Track: "3", Date: "2024-05-01"})

	probe, encoders := planDeps()
	plan, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
			"mode":   "write",
			"fields": map[string]any{"title": "Same", "track": "3", "date": "2024-05-01"},
		}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if plan.Outputs[0].OutputPath != "" {
		t.Fatalf("expected no output for an unchanged file, got %+v", plan.Outputs[0])
	}
	if got := plan.EffectiveOptions["skipped"]; got != 1 {
		t.Fatalf("skipped = %v, want 1", got)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, " "), "skipped") {
		t.Fatalf("expected a skip warning, got %v", plan.Warnings)
	}
}

func TestTagsPlanRejectsUnsupportedContainer(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.wav")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	_, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeTagsUnsupportedContainer {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeTagsUnsupportedContainer, planErr)
	}
}

func TestTagsWritePlanRejectsLongValues(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	_, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
			"mode":   "write",
			"fields": map[string]any{"comment": strings.Repeat("x", engine.MaxTagValueLength+1)},
		}))
	if planErr == nil || planErr.Code != engine.ErrorCodeTagsValueTooLong {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeTagsValueTooLong, planErr)
	}
}

func TestTagsWritePlanRejectsUnknownField(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)

	probe, encoders := planDeps()
	_, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
			"mode":   "write",
			"fields": map[string]any{"bpm": "120"},
		}))
	if planErr == nil || planErr.Code != engine.ErrorCodeTagsFieldInvalid {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeTagsFieldInvalid, planErr)
	}
}

func TestTagsWritePlanRequiresALookupForEveryFile(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp3")
	second := filepath.Join(dir, "second.mp3")
	writeAudioFixture(t, first)
	writeAudioFixture(t, second)
	stubTagProbe(t, engine.Tags{})

	probe, encoders := planDeps()
	_, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "batch", []string{first, second}, map[string]any{
			"mode": "write",
			"perFile": map[string]any{
				"first.mp3": map[string]any{"title": "One"},
			},
		}))
	if planErr == nil || planErr.Code != engine.ErrorCodeTagsImportMissing {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeTagsImportMissing, planErr)
	}
}

func TestTagsWritePlanMatchesPerFileEntriesByBaseName(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{})

	probe, encoders := planDeps()
	plan, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
			"mode": "write",
			"perFile": map[string]any{
				"book.mp3": map[string]any{"artist": "A Narrator"},
			},
		}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath == "" {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
}

func TestTagsPlanEnforcesTheFileCap(t *testing.T) {
	inputs := make([]string, 0, engine.MaxTagFiles+1)
	for index := 0; index <= engine.MaxTagFiles; index++ {
		inputs = append(inputs, filepath.Join("/tmp", fmt.Sprintf("file-%04d.mp3", index)))
	}

	probe, encoders := planDeps()
	_, planErr := NewTagsToolWithDeps(probe, nil, encoders).Plan(context.Background(),
		audioToolRequest(ToolIDAudioTags, "batch", inputs, nil))
	if planErr == nil || planErr.Code != engine.ErrorCodeTagsInputLimit {
		t.Fatalf("expected %q, got %v", engine.ErrorCodeTagsInputLimit, planErr)
	}
}

func TestTagsExecuteReadWritesTheSidecar(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{Title: "A Title", Artist: "An Artist", Date: "2024-05-01", HasCoverArt: true})

	probe, encoders := planDeps()
	tool := NewTagsToolWithDeps(probe, nil, encoders)
	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioTags, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), audioToolRequest(ToolIDAudioTags, "single", []string{input}, nil), plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["title"] != "A Title" || items[0].Details["year"] != "2024" {
		t.Fatalf("details = %+v", items[0].Details)
	}

	payload, readErr := os.ReadFile(plan.Outputs[0].OutputPath)
	if readErr != nil {
		t.Fatalf("read sidecar: %v", readErr)
	}
	var sidecar struct {
		Path      string      `json:"path"`
		Container string      `json:"container"`
		Tags      engine.Tags `json:"tags"`
		CoverArt  bool        `json:"coverArt"`
	}
	if err := json.Unmarshal(payload, &sidecar); err != nil {
		t.Fatalf("parse sidecar: %v", err)
	}
	if sidecar.Tags.Title != "A Title" || !sidecar.CoverArt || sidecar.Container != "mp3" {
		t.Fatalf("sidecar = %+v", sidecar)
	}
}

func TestTagsExecuteWriteSkipsTheUnchangedFile(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{Title: "Same"})

	probe, encoders := planDeps()
	tool := NewTagsToolWithDeps(probe, &stubRunner{}, encoders)
	request := audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
		"mode":   "write",
		"fields": map[string]any{"title": "Same"},
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["changed"] != false || items[0].OutputPath != "" {
		t.Fatalf("expected an unchanged skip, got %+v", items[0])
	}
}

func TestTagsExecuteWriteMapsAProcessFailure(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	writeAudioFixture(t, input)
	stubTagProbe(t, engine.Tags{})

	probe, encoders := planDeps()
	runner := &stubRunner{run: func([]string) error { return os.ErrPermission }}
	tool := NewTagsToolWithDeps(probe, runner, encoders)
	request := audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
		"mode":   "write",
		"fields": map[string]any{"title": "New"},
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil {
		t.Fatal("expected the ffmpeg failure to surface")
	}
	if items[0].Success {
		t.Fatalf("expected a failed item, got %+v", items[0])
	}
	if execErr.Code != engine.ErrorCodeOutputWriteFailed && execErr.Code != engine.ErrorCodeExecutionFailed {
		t.Fatalf("code = %q", execErr.Code)
	}
}
