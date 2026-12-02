package jobhistory

import (
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestUndoRenameRenamesFilesBackInPlace(t *testing.T) {
	store, dir := newTestStore(t)
	oldA := filepath.Join(dir, "alpha.txt")
	oldB := filepath.Join(dir, "beta.txt")
	newA := filepath.Join(dir, "alpha-renamed.txt")
	newB := filepath.Join(dir, "beta-renamed.txt")

	writeTestFile(t, oldA, "alpha")
	writeTestFile(t, oldB, "beta")
	if err := os.Rename(oldA, newA); err != nil {
		t.Fatalf("rename alpha: %v", err)
	}
	if err := os.Rename(oldB, newB); err != nil {
		t.Fatalf("rename beta: %v", err)
	}

	store.RecordMoves("job-rename", RenameToolID, []MoveRecord{
		{Source: oldA, Destination: newA},
		{Source: oldB, Destination: newB},
	})

	result := store.Undo("job-rename")
	if !result.Success {
		t.Fatalf("undo failed: %s (%#v)", result.Message, result.Skipped)
	}
	if len(result.Moved) != 2 {
		t.Fatalf("moved = %#v", result.Moved)
	}

	if got := readTestFile(t, oldA); got != "alpha" {
		t.Fatalf("alpha content = %q", got)
	}
	if got := readTestFile(t, oldB); got != "beta" {
		t.Fatalf("beta content = %q", got)
	}
	for _, path := range []string{newA, newB} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("renamed file %s must be gone, got %v", path, err)
		}
	}
	if _, err := os.Stat(store.trashRoot); !os.IsNotExist(err) {
		t.Fatalf("rename undo must not create a trash entry: %v", err)
	}
	if leftovers := listUndoTemps(t, dir); len(leftovers) != 0 {
		t.Fatalf("temporary names left behind: %v", leftovers)
	}

	entry, ok := store.Get("job-rename")
	if !ok || !entry.Undone {
		t.Fatalf("history entry not marked undone: %#v", entry)
	}
}

func TestUndoRenameRefusesWhenFileChanged(t *testing.T) {
	store, dir := newTestStore(t)
	oldA := filepath.Join(dir, "alpha.txt")
	oldB := filepath.Join(dir, "beta.txt")
	newA := filepath.Join(dir, "alpha-renamed.txt")
	newB := filepath.Join(dir, "beta-renamed.txt")

	writeTestFile(t, oldA, "alpha")
	writeTestFile(t, oldB, "beta")
	if err := os.Rename(oldA, newA); err != nil {
		t.Fatalf("rename alpha: %v", err)
	}
	if err := os.Rename(oldB, newB); err != nil {
		t.Fatalf("rename beta: %v", err)
	}

	store.RecordMoves("job-rename-changed", RenameToolID, []MoveRecord{
		{Source: oldA, Destination: newA},
		{Source: oldB, Destination: newB},
	})

	writeTestFile(t, newA, "alpha modified after the rename")

	result := store.Undo("job-rename-changed")
	if result.Success {
		t.Fatal("undo must refuse when a renamed file changed")
	}
	if len(result.Moved) != 0 {
		t.Fatalf("refused undo moved files: %#v", result.Moved)
	}
	if !containsPath(result.Skipped, oldA) {
		t.Fatalf("refusal must name the changed file: %#v", result.Skipped)
	}

	// Nothing moved: both renamed files are still in place and the original
	// names are still free.
	if got := readTestFile(t, newA); got != "alpha modified after the rename" {
		t.Fatalf("changed file was altered: %q", got)
	}
	if got := readTestFile(t, newB); got != "beta" {
		t.Fatalf("untouched file was moved: %q", got)
	}
}

func TestUndoRenameRefusesWhenOriginalNameIsReused(t *testing.T) {
	store, dir := newTestStore(t)
	old := filepath.Join(dir, "alpha.txt")
	renamed := filepath.Join(dir, "alpha-renamed.txt")

	writeTestFile(t, old, "alpha")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatalf("rename: %v", err)
	}
	store.RecordMoves("job-rename-reused", RenameToolID, []MoveRecord{
		{Source: old, Destination: renamed},
	})

	writeTestFile(t, old, "a different file took the name")

	result := store.Undo("job-rename-reused")
	if result.Success {
		t.Fatal("undo must refuse when the original name is taken")
	}
	if got := readTestFile(t, old); got != "a different file took the name" {
		t.Fatalf("the occupying file must not be overwritten: %q", got)
	}
	if got := readTestFile(t, renamed); got != "alpha" {
		t.Fatalf("the renamed file must stay in place: %q", got)
	}
}

func TestUndoRenameHandlesPermutation(t *testing.T) {
	store, dir := newTestStore(t)
	first := filepath.Join(dir, "001.txt")
	second := filepath.Join(dir, "002.txt")

	// Final state after a swap: 002 holds the file that was 001, and vice versa.
	writeTestFile(t, first, "former-second")
	writeTestFile(t, second, "former-first")

	store.RecordMoves("job-rename-swap", RenameToolID, []MoveRecord{
		{Source: first, Destination: second},
		{Source: second, Destination: first},
	})

	result := store.Undo("job-rename-swap")
	if !result.Success {
		t.Fatalf("permutation undo failed: %s (%#v)", result.Message, result.Skipped)
	}
	if got := readTestFile(t, first); got != "former-first" {
		t.Fatalf("001.txt = %q", got)
	}
	if got := readTestFile(t, second); got != "former-second" {
		t.Fatalf("002.txt = %q", got)
	}
	if leftovers := listUndoTemps(t, dir); len(leftovers) != 0 {
		t.Fatalf("temporary names left behind: %v", leftovers)
	}
}

func TestRestoreDoesNothingForRenameEntries(t *testing.T) {
	store, dir := newTestStore(t)
	old := filepath.Join(dir, "alpha.txt")
	renamed := filepath.Join(dir, "alpha-renamed.txt")

	writeTestFile(t, old, "alpha")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatalf("rename: %v", err)
	}
	store.RecordMoves("job-rename-restore", RenameToolID, []MoveRecord{
		{Source: old, Destination: renamed},
	})

	result := store.Restore("job-rename-restore")
	if result.Success {
		t.Fatalf("restore must not succeed for an in-place rename: %#v", result)
	}
	if result.Message != "job has nothing to restore" {
		t.Fatalf("message = %q", result.Message)
	}
	if got := readTestFile(t, renamed); got != "alpha" {
		t.Fatalf("file changed during restore: %q", got)
	}
}

func containsPath(skipped []models.UndoSkipped, path string) bool {
	for _, item := range skipped {
		if item.Path == path {
			return true
		}
	}

	return false
}

func listUndoTemps(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	temps := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if len(name) >= len(".fileforge-undo-") && name[:len(".fileforge-undo-")] == ".fileforge-undo-" {
			temps = append(temps, name)
		}
	}

	return temps
}
