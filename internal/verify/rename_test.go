package verify

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
)

func TestVerifyPathsWithRenamesProvesTheInPlaceRename(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	target := filepath.Join(dir, "new.txt")
	if err := os.WriteFile(target, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	moment := time.Date(2024, 2, 3, 4, 5, 6, 0, time.Local)
	if err := os.Chtimes(target, moment, moment); err != nil {
		t.Fatalf("set mtime: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}

	report := VerifyPathsWithRenames(
		[]string{target},
		map[string]RenameExpectation{
			target: {
				SourcePath: source,
				SizeBytes:  info.Size(),
				ModifiedAt: info.ModTime().UnixMilli(),
			},
		},
	)

	check := renamedCheck(t, report)
	if !check.Passed {
		t.Fatalf("rename check failed: %s", check.Detail)
	}
	if check.Value != "old.txt → new.txt" {
		t.Fatalf("value = %q", check.Value)
	}
}

func TestVerifyPathsWithRenamesRejectsALeftoverSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	target := filepath.Join(dir, "new.txt")
	if err := os.WriteFile(source, []byte("old"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := os.WriteFile(target, []byte("new"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}

	report := VerifyPathsWithRenames(
		[]string{target},
		map[string]RenameExpectation{
			target: {SourcePath: source, SizeBytes: info.Size(), ModifiedAt: info.ModTime().UnixMilli()},
		},
	)

	check := renamedCheck(t, report)
	if check.Passed {
		t.Fatal("a source that still exists with a different file must fail")
	}
	if check.Detail != "the original name still exists" {
		t.Fatalf("detail = %q", check.Detail)
	}
}

func TestVerifyPathsWithRenamesAcceptsAReusedSourceName(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	target := filepath.Join(dir, "new.txt")
	// A permutation replaces the old name with another file of the same batch.
	if err := os.WriteFile(source, []byte("other file"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := os.WriteFile(target, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}

	report := VerifyPathsWithRenames(
		[]string{target},
		map[string]RenameExpectation{
			target: {
				SourcePath:   source,
				SizeBytes:    info.Size(),
				ModifiedAt:   info.ModTime().UnixMilli(),
				SourceReused: true,
			},
		},
	)

	if check := renamedCheck(t, report); !check.Passed {
		t.Fatalf("a reused source name must pass: %s", check.Detail)
	}
}

func TestVerifyPathsWithRenamesRejectsAChangedFingerprint(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	target := filepath.Join(dir, "new.txt")
	if err := os.WriteFile(target, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}

	report := VerifyPathsWithRenames(
		[]string{target},
		map[string]RenameExpectation{
			target: {
				SourcePath: source,
				SizeBytes:  info.Size() + 1,
				ModifiedAt: info.ModTime().UnixMilli(),
			},
		},
	)

	if check := renamedCheck(t, report); check.Passed {
		t.Fatal("a changed size must fail the rename check")
	}
}

func renamedCheck(t *testing.T, report models.VerificationReport) models.VerificationCheck {
	t.Helper()

	for _, output := range report.Outputs {
		for _, check := range output.Checks {
			if check.Key == CheckKindRenamed {
				return check
			}
		}
	}
	t.Fatal("renamed check not found")

	return models.VerificationCheck{}
}
