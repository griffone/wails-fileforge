package audio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func TestTagsWriteRoundTripIntegration(t *testing.T) {
	requireFFmpeg(t)
	containers := []struct {
		name string
		args []string
	}{
		{name: "mp3", args: []string{"-c:a", "libmp3lame", "-b:a", "128k"}},
		{name: "m4a", args: []string{"-c:a", "aac", "-b:a", "128k"}},
		{name: "flac", args: []string{"-c:a", "flac"}},
		{name: "ogg", args: []string{"-c:a", "libvorbis"}},
	}

	for _, container := range containers {
		t.Run(container.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "voice."+container.name)
			args := append([]string{"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=3"}, container.args...)
			args = append(args, input)
			runFFmpeg(t, args...)

			fields := map[string]any{
				"title":       "Chapter One",
				"artist":      "An Author",
				"album":       "A Collection",
				"albumArtist": "An Author",
				"track":       "3",
				"disc":        "1",
				"genre":       "Speech",
				"date":        "2024-05-01",
				"comment":     "Read locally.",
				"composer":    "A Composer",
			}

			tool := NewTagsTool()
			request := audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{
				"mode":   "write",
				"fields": fields,
			})
			plan, planErr := tool.Plan(context.Background(), request)
			if planErr != nil {
				t.Fatalf("plan: %v", planErr)
			}
			if plan.Outputs[0].OutputPath != filepath.Join(dir, "voice_tagged."+container.name) {
				t.Fatalf("output = %q", plan.Outputs[0].OutputPath)
			}

			items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
			if execErr != nil {
				t.Fatalf("execute: %v", execErr)
			}
			if !items[0].Success || items[0].Details["changed"] != true {
				t.Fatalf("item = %+v", items[0])
			}

			read, readErr := engine.ProbeTags(context.Background(), items[0].OutputPath)
			if readErr != nil {
				t.Fatalf("read output tags: %v", readErr)
			}
			want := engine.Tags{
				Title:       "Chapter One",
				Artist:      "An Author",
				Album:       "A Collection",
				AlbumArtist: "An Author",
				Track:       "3",
				Disc:        "1",
				Genre:       "Speech",
				Date:        "2024-05-01",
				Comment:     "Read locally.",
				Composer:    "A Composer",
			}
			if got := read.Map(); len(got) != len(want.Map()) {
				t.Fatalf("tags = %+v, want %+v", got, want.Map())
			}
			for key, value := range want.Map() {
				if !engine.TagValuesEqual(value, read.Value(key)) {
					t.Fatalf("%s = %q, want %q", key, read.Value(key), value)
				}
			}

			original, originalErr := engine.ProbeTags(context.Background(), input)
			if originalErr != nil {
				t.Fatalf("read original tags: %v", originalErr)
			}
			if original.Title != "" {
				t.Fatalf("the input was modified: %+v", original)
			}

			// A second plan over the tagged copy finds identical values and does
			// not schedule another write.
			secondPlan, secondErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioTags, "single", []string{items[0].OutputPath}, map[string]any{
				"mode":   "write",
				"fields": fields,
			}))
			if secondErr != nil {
				t.Fatalf("second plan: %v", secondErr)
			}
			if secondPlan.Outputs[0].OutputPath != "" {
				t.Fatalf("unchanged file planned an output: %+v", secondPlan.Outputs[0])
			}
		})
	}
}

func TestTagsReadIntegrationWritesSidecar(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.mp3")
	runFFmpeg(t,
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=3",
		"-c:a", "libmp3lame", "-b:a", "128k",
		"-metadata", "title=Sidecar Title", "-metadata", "artist=Sidecar Artist",
		input,
	)

	tool := NewTagsTool()
	request := audioToolRequest(ToolIDAudioTags, "single", []string{input}, map[string]any{"mode": "read"})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if items[0].Details["title"] != "Sidecar Title" {
		t.Fatalf("details = %+v", items[0].Details)
	}

	payload, readErr := os.ReadFile(plan.Outputs[0].OutputPath)
	if readErr != nil {
		t.Fatalf("read sidecar: %v", readErr)
	}
	var sidecar struct {
		Tags engine.Tags `json:"tags"`
	}
	if err := json.Unmarshal(payload, &sidecar); err != nil {
		t.Fatalf("parse sidecar: %v", err)
	}
	if sidecar.Tags.Title != "Sidecar Title" || sidecar.Tags.Artist != "Sidecar Artist" {
		t.Fatalf("sidecar = %+v", sidecar.Tags)
	}
}
