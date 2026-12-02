package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestProbeTagsMapsContainerKeys(t *testing.T) {
	original := tagsProbeCommand
	t.Cleanup(func() { tagsProbeCommand = original })
	tagsProbeCommand = func(context.Context, string) ([]byte, error) {
		return []byte(`{
			"streams": [
				{"codec_type": "audio", "codec_name": "vorbis", "tags": {"TITLE": "Stream title", "ARTIST": "Ogg artist"}},
				{"codec_type": "video", "codec_name": "png", "disposition": {"attached_pic": 1}}
			],
			"format": {"tags": {"album": "Format album", "ALBUMARTIST": "AA", "track": "3/12", "date": "2024-05-01"}}
		}`), nil
	}

	tags, err := ProbeTags(context.Background(), "/tmp/book.ogg")
	if err != nil {
		t.Fatalf("probe tags: %v", err)
	}
	if tags.Title != "Stream title" || tags.Artist != "Ogg artist" {
		t.Fatalf("stream tags were not merged: %+v", tags)
	}
	if tags.Album != "Format album" || tags.AlbumArtist != "AA" {
		t.Fatalf("format tags were not mapped: %+v", tags)
	}
	if tags.Track != "3/12" || tags.Date != "2024-05-01" {
		t.Fatalf("numeric tags were not mapped: %+v", tags)
	}
	if !tags.HasCoverArt {
		t.Fatalf("attached picture was not detected: %+v", tags)
	}
}

func TestBuildTagWriteArgsMapsFields(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.mp3")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "book_tagged.mp3")

	args, err := BuildTagWriteArgs(TagWriteRequest{
		InputPath:  input,
		OutputPath: output,
		Values: map[string]string{
			"albumArtist": "An Author",
			"title":       "A Title",
		},
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	for _, want := range [][]string{
		{"-i", input},
		{"-map", "0"},
		{"-map_metadata", "0"},
		{"-c", "copy"},
		{"-metadata", "album_artist=An Author"},
		{"-metadata", "title=A Title"},
	} {
		if !containsSequence(args, want...) {
			t.Fatalf("expected %v in %v", want, args)
		}
	}
}

func TestTagValuesEqualHandlesNumberTotals(t *testing.T) {
	tests := []struct {
		want, got string
		equal     bool
	}{
		{want: "3", got: "3", equal: true},
		{want: "3", got: "3/12", equal: true},
		{want: "3/12", got: "3/12", equal: true},
		{want: "A Title", got: "A Title", equal: true},
		{want: "A Title", got: "B Title", equal: false},
		{want: "", got: "", equal: true},
		{want: "", got: "x", equal: false},
	}
	for _, testCase := range tests {
		if got := TagValuesEqual(testCase.want, testCase.got); got != testCase.equal {
			t.Fatalf("TagValuesEqual(%q, %q) = %v, want %v", testCase.want, testCase.got, got, testCase.equal)
		}
	}
}

func TestIsTagSupportedContainer(t *testing.T) {
	for _, extension := range []string{"mp3", "M4A", "flac", "ogg", "opus"} {
		if !IsTagSupportedContainer(extension) {
			t.Fatalf("expected %q to be supported", extension)
		}
	}
	for _, extension := range []string{"wav", "aac", "wma", "aiff", ""} {
		if IsTagSupportedContainer(extension) {
			t.Fatalf("expected %q to be rejected", extension)
		}
	}
}

func TestNormalizeTagOptionKey(t *testing.T) {
	tests := map[string]string{
		"title":        "title",
		"ALBUM_ARTIST": "albumArtist",
		"albumartist":  "albumArtist",
		"year":         "date",
		"TRACKNUMBER":  "track",
		"disk":         "disc",
		"unknown":      "",
	}
	for raw, want := range tests {
		if got := NormalizeTagOptionKey(raw); got != want {
			t.Fatalf("NormalizeTagOptionKey(%q) = %q, want %q", raw, got, want)
		}
	}
}
