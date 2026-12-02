package app

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestRouteForOpenFile(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/home/me/invoice.ffdoc", "/document-editor"},
		{"/home/me/report.PDF", "/pdf-optimize"},
		{"/home/me/photo.png", "/image-converter"},
		{"/home/me/photo.jpg", "/image-converter"},
		{"/home/me/photo.jpeg", "/image-converter"},
		{"/home/me/photo.webp", "/image-converter"},
		{"/home/me/photo.avif", "/image-converter"},
		{"/home/me/photo.heic", "/image-converter"},
		{"/home/me/photo.heif", "/image-converter"},
		{"/home/me/photo.gif", "/image-converter"},
		{"/home/me/photo.bmp", "/image-converter"},
		{"/home/me/photo.tiff", "/image-converter"},
		{"/home/me/clip.mp4", "/video-convert"},
		{"/home/me/clip.mov", "/video-convert"},
		{"/home/me/clip.mkv", "/video-convert"},
		{"/home/me/clip.webm", "/video-convert"},
		{"/home/me/clip.avi", "/video-convert"},
		{"/home/me/song.mp3", "/audio-convert"},
		{"/home/me/song.wav", "/audio-convert"},
		{"/home/me/song.flac", "/audio-convert"},
		{"/home/me/song.ogg", "/audio-convert"},
		{"/home/me/song.m4a", "/audio-convert"},
		{"/home/me/song.aac", "/audio-convert"},
		{"/home/me/song.opus", "/audio-convert"},
		{"/home/me/notes.md", "/doc-md-to-pdf"},
		{"/home/me/notes.docx", "/doc-docx-to-pdf"},
		{"/home/me/book.epub", "/doc-to-markdown"},
		{"/home/me/page.html", "/doc-to-markdown"},
		{"/home/me/page.txt", "/doc-to-markdown"},
		{"/home/me/bundle.zip", "/archive-extract"},
		{"/home/me/bundle.7z", "/archive-extract"},
		{"/home/me/bundle.rar", "/archive-extract"},
		{"/home/me/unknown.xyz", UnknownOpenFileRoute},
		{"/home/me/no-extension", UnknownOpenFileRoute},
		{"  /home/me/space.pdf  ", "/pdf-optimize"},
	}

	for _, test := range tests {
		if got := RouteForOpenFile(test.path); got != test.want {
			t.Errorf("RouteForOpenFile(%q) = %q, want %q", test.path, got, test.want)
		}
	}
}

func TestOpenFileExtensionsHaveRoutes(t *testing.T) {
	for _, ext := range OpenFileExtensions {
		path := filepath.Join("dir", "input"+ext)
		if route := RouteForOpenFile(path); route == UnknownOpenFileRoute {
			t.Errorf("curated extension %q has no tool route", ext)
		}
	}
}

func TestParseOpenFileArgs(t *testing.T) {
	dir := t.TempDir()
	first := writeOpenFileTestFixture(t, dir, "first.pdf")
	second := writeOpenFileTestFixture(t, dir, "second.png")
	third := writeOpenFileTestFixture(t, dir, "third.mp4")

	tests := []struct {
		name string
		argv []string
		want []string
	}{
		{
			name: "flags are ignored",
			argv: []string{"fileforge-desktop", "--open", "-v", first},
			want: []string{first},
		},
		{
			name: "nonexistent paths are ignored",
			argv: []string{"fileforge-desktop", filepath.Join(dir, "missing.pdf"), second},
			want: []string{second},
		},
		{
			name: "multiple files keep argv order",
			argv: []string{"fileforge-desktop", third, first, second},
			want: []string{third, first, second},
		},
		{
			name: "the binary itself is never a file argument",
			argv: []string{first},
			want: nil,
		},
		{
			name: "directories are ignored",
			argv: []string{"fileforge-desktop", dir, first},
			want: []string{first},
		},
		{
			name: "file urls are resolved",
			argv: []string{"fileforge-desktop", (&url.URL{Scheme: "file", Path: first}).String()},
			want: []string{first},
		},
		{
			name: "other schemes are ignored",
			argv: []string{"fileforge-desktop", "https://example.com/file.pdf"},
			want: nil,
		},
		{
			name: "duplicates collapse",
			argv: []string{"fileforge-desktop", first, first, second},
			want: []string{first, second},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ParseOpenFileArgs(test.argv)
			if len(got) != len(test.want) {
				t.Fatalf("ParseOpenFileArgs(%v) = %v, want %v", test.argv, got, test.want)
			}
			for index := range test.want {
				if got[index] != test.want[index] {
					t.Fatalf("ParseOpenFileArgs(%v) = %v, want %v", test.argv, got, test.want)
				}
			}
		})
	}
}

func TestOpenFileIntakeWaitsForReadyAndEmitsOnce(t *testing.T) {
	var payloads []OpenFilesPayload
	intake := newOpenFileIntake(func(payload OpenFilesPayload) {
		payloads = append(payloads, payload)
	})

	intake.add("/tmp/report.pdf")
	intake.add("/tmp/report.pdf", "/tmp/photo.png")
	intake.add("  ")

	if len(payloads) != 0 {
		t.Fatalf("emitted before the frontend was ready: %v", payloads)
	}

	intake.flush()
	if len(payloads) != 1 {
		t.Fatalf("flush emitted %d payloads, want 1", len(payloads))
	}
	if payloads[0].Route != "/pdf-optimize" {
		t.Errorf("route = %q, want /pdf-optimize", payloads[0].Route)
	}
	want := []string{"/tmp/report.pdf", "/tmp/photo.png"}
	if len(payloads[0].Paths) != len(want) {
		t.Fatalf("paths = %v, want %v", payloads[0].Paths, want)
	}
	for index := range want {
		if payloads[0].Paths[index] != want[index] {
			t.Fatalf("paths = %v, want %v", payloads[0].Paths, want)
		}
	}

	// A second ready event must not replay the same files.
	intake.flush()
	if len(payloads) != 1 {
		t.Fatalf("second flush emitted another payload: %v", payloads)
	}

	// After the handshake, a new file is emitted immediately.
	intake.add("/tmp/clip.mp4")
	if len(payloads) != 2 {
		t.Fatalf("post-ready add emitted %d payloads, want 2", len(payloads))
	}
	if payloads[1].Route != "/video-convert" {
		t.Errorf("post-ready route = %q, want /video-convert", payloads[1].Route)
	}
}

func writeOpenFileTestFixture(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}
