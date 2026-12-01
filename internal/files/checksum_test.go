package files

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/platform/fsx"
)

func TestSidecarNameFor(t *testing.T) {
	tests := []struct {
		name      string
		inputPath string
		algorithm string
		want      string
	}{
		{name: "regular file", inputPath: "/tmp/report.txt", algorithm: "sha256", want: "report.sha256"},
		{name: "already hashed name", inputPath: "/tmp/report.md5", algorithm: "sha256", want: "report.sha256"},
		{name: "multi-dot name", inputPath: "/tmp/archive.tar.gz", algorithm: "sha1", want: "archive.tar.sha1"},
		{name: "dotfile keeps its name", inputPath: "/tmp/.bashrc", algorithm: "sha256", want: ".bashrc.sha256"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SidecarNameFor(tt.inputPath, tt.algorithm); got != tt.want {
				t.Fatalf("SidecarNameFor(%q, %q) = %q, want %q", tt.inputPath, tt.algorithm, got, tt.want)
			}
		})
	}
}

func TestSidecarPathForKeepsInputDirectory(t *testing.T) {
	got := SidecarPathFor(filepath.Join("data", "report.txt"), "sha256")
	want := filepath.Join("data", "report.sha256")
	if got != want {
		t.Fatalf("SidecarPathFor = %q, want %q", got, want)
	}
}

func TestFormatSidecarLineMatchesCoreutils(t *testing.T) {
	digest := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	if got := FormatSidecarLine(digest, "hello.txt"); got != digest+"  hello.txt\n" {
		t.Fatalf("FormatSidecarLine = %q", got)
	}

	escaped := FormatSidecarLine(digest, `back\slash.txt`)
	if !strings.HasPrefix(escaped, `\`+digest+`  back\\slash.txt`) {
		t.Fatalf("escaped line = %q", escaped)
	}
}

func TestParseSidecarAcceptsEverySupportedForm(t *testing.T) {
	const (
		sha256 = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
		sha1   = "a9993e364706816aba3e25717850c26c9cd0d89d"
		md5    = "900150983cd24fb0d6963f7d28e17f72"
	)

	payload := strings.Join([]string{
		"# a comment line",
		"",
		sha256 + "  hello.txt",
		sha1 + " *binary.txt",
		"SHA256 (bsd.txt) = " + sha256,
		`\` + sha256 + `  escaped\\name.txt`,
		"this line is not a checksum",
	}, "\n")

	parsed := ParseSidecar([]byte(payload))

	want := []SidecarEntry{
		{Digest: sha256, Name: "hello.txt"},
		{Digest: sha1, Name: "binary.txt"},
		{Digest: sha256, Name: "bsd.txt"},
		{Digest: sha256, Name: `escaped\name.txt`},
	}
	if len(parsed.Entries) != len(want) {
		t.Fatalf("entries = %d, want %d: %+v", len(parsed.Entries), len(want), parsed.Entries)
	}
	for index := range want {
		if parsed.Entries[index] != want[index] {
			t.Fatalf("entry %d = %+v, want %+v", index, parsed.Entries[index], want[index])
		}
	}

	if len(parsed.Warnings) != 1 {
		t.Fatalf("warnings = %v, want exactly one for the unknown line", parsed.Warnings)
	}
	if !strings.Contains(parsed.Warnings[0], "line 7") {
		t.Fatalf("warning = %q, want the offending line number", parsed.Warnings[0])
	}
}

func TestParseSidecarSkipsEmptyAndCommentLinesWithoutWarnings(t *testing.T) {
	parsed := ParseSidecar([]byte("# only a comment\n\n   \n"))

	if len(parsed.Entries) != 0 {
		t.Fatalf("entries = %+v, want none", parsed.Entries)
	}
	if len(parsed.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", parsed.Warnings)
	}
}

func TestParseSidecarRejectsNonHexDigest(t *testing.T) {
	parsed := ParseSidecar([]byte("zzzz  hello.txt"))

	if len(parsed.Entries) != 0 {
		t.Fatalf("entries = %+v, want none", parsed.Entries)
	}
	if len(parsed.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one", parsed.Warnings)
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	const digest = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	payload := FormatSidecar([]SidecarEntry{
		{Digest: digest, Name: "empty.txt"},
		{Digest: digest, Name: "with space.txt"},
	})

	parsed := ParseSidecar(payload)
	if len(parsed.Entries) != 2 || len(parsed.Warnings) != 0 {
		t.Fatalf("round trip = %+v", parsed)
	}
	if parsed.Entries[1].Name != "with space.txt" {
		t.Fatalf("name with a space was lost: %q", parsed.Entries[1].Name)
	}
}

func TestLookupSidecarEntry(t *testing.T) {
	const digest = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	entries := []SidecarEntry{
		{Digest: digest, Name: "report.txt"},
		{Digest: digest, Name: "nested/other.txt"},
	}

	tests := []struct {
		name      string
		inputPath string
		wantName  string
		wantFound bool
	}{
		{name: "base name", inputPath: "/data/report.txt", wantName: "report.txt", wantFound: true},
		{name: "relative path", inputPath: "/data/nested/other.txt", wantName: "nested/other.txt", wantFound: true},
		{name: "missing", inputPath: "/data/absent.txt", wantFound: false},
		{name: "empty", inputPath: "", wantFound: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, found := LookupSidecarEntry(entries, tt.inputPath)
			if found != tt.wantFound {
				t.Fatalf("found = %v, want %v", found, tt.wantFound)
			}
			if found && entry.Name != tt.wantName {
				t.Fatalf("name = %q, want %q", entry.Name, tt.wantName)
			}
		})
	}
}

func TestDigestFileKnownVectors(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		algorithm string
		want      string
	}{
		{name: "sha256 empty", content: "", algorithm: fsx.DigestAlgorithmSHA256, want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{name: "sha256 abc", content: "abc", algorithm: fsx.DigestAlgorithmSHA256, want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{name: "sha1 empty", content: "", algorithm: fsx.DigestAlgorithmSHA1, want: "da39a3ee5e6b4b0d3255bfef95601890afd80709"},
		{name: "sha1 abc", content: "abc", algorithm: fsx.DigestAlgorithmSHA1, want: "a9993e364706816aba3e25717850c26c9cd0d89d"},
		{name: "md5 empty", content: "", algorithm: fsx.DigestAlgorithmMD5, want: "d41d8cd98f00b204e9800998ecf8427e"},
		{name: "md5 abc", content: "abc", algorithm: fsx.DigestAlgorithmMD5, want: "900150983cd24fb0d6963f7d28e17f72"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vector.bin")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatalf("write fixture: %v", err)
			}

			digest, size, err := fsx.DigestFile(context.Background(), path, tt.algorithm)
			if err != nil {
				t.Fatalf("DigestFile: %v", err)
			}
			if digest != tt.want {
				t.Fatalf("digest = %q, want %q", digest, tt.want)
			}
			if size != int64(len(tt.content)) {
				t.Fatalf("size = %d, want %d", size, len(tt.content))
			}
		})
	}
}

// TestDigestFileStreamsLargeFile proves the digest spans more than one 4 MB
// read and still matches the whole-content hash.
func TestDigestFileStreamsLargeFile(t *testing.T) {
	content := strings.Repeat("fileforge-checksum-", 400_000) // ~7.6 MB
	path := filepath.Join(t.TempDir(), "large.bin")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	digest, size, err := fsx.DigestFile(context.Background(), path, fsx.DigestAlgorithmSHA256)
	if err != nil {
		t.Fatalf("DigestFile: %v", err)
	}
	if size != int64(len(content)) {
		t.Fatalf("size = %d, want %d", size, len(content))
	}
	if digest != wholeContentDigest(t, content, fsx.DigestAlgorithmSHA256) {
		t.Fatalf("streamed digest %q does not match the whole-content digest", digest)
	}
}

func TestDigestFileHonorsCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cancel.bin")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 1024)), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := fsx.DigestFile(ctx, path, fsx.DigestAlgorithmSHA256); err == nil {
		t.Fatal("expected a canceled context to stop the digest")
	}
}

func TestDigestFileRejectsUnknownAlgorithm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vector.bin")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	if _, _, err := fsx.DigestFile(context.Background(), path, "blake3"); err == nil {
		t.Fatal("expected an unknown algorithm to fail")
	}
}

// wholeContentDigest hashes an in-memory payload with the standard library so
// the streaming helper is compared against an independent implementation.
func wholeContentDigest(t *testing.T, content, algorithm string) string {
	t.Helper()

	var hasher hash.Hash
	switch algorithm {
	case fsx.DigestAlgorithmSHA256:
		hasher = sha256.New()
	case fsx.DigestAlgorithmSHA1:
		hasher = sha1.New()
	case fsx.DigestAlgorithmMD5:
		hasher = md5.New()
	default:
		t.Fatalf("unsupported test algorithm %q", algorithm)
	}

	if _, err := hasher.Write([]byte(content)); err != nil {
		t.Fatalf("hash content: %v", err)
	}

	return hex.EncodeToString(hasher.Sum(nil))
}
