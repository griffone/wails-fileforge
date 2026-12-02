package jobs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/files"
	"fileforge-desktop/internal/models"
)

// TestEngineRunsConfirmedRenamePlan proves the plan/execute seam with the real
// rename tool: the preview hash travels through the request, the engine stores
// the plan and the executor renames the file in place.
func TestEngineRunsConfirmedRenamePlan(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "photo.txt")
	if err := os.WriteFile(source, []byte("bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	tool := files.NewRenameTool()
	engine := newTestEngine(t, newEngineResolver(t, tool), Options{Limits: DefaultLimits()})

	options := map[string]any{"template": "renamed{ext}"}
	preview := engine.Plan(context.Background(), models.JobRequest{
		ToolID:     files.ToolIDFilesRename,
		Mode:       "single",
		InputPaths: []string{source},
		Options:    options,
	})
	if !preview.Success || preview.Error != nil {
		t.Fatalf("preview failed: %+v", preview)
	}
	hash, _ := preview.EffectiveOptions["confirmPlan"].(string)
	if hash == "" {
		t.Fatal("the preview must return a confirmation hash")
	}

	requestOptions := map[string]any{"template": "renamed{ext}", "confirmPlan": hash}
	response := submitTestJob(t, engine, models.JobRequest{
		ToolID:     files.ToolIDFilesRename,
		Mode:       "single",
		InputPaths: []string{source},
		Options:    requestOptions,
	})
	result := awaitEngineJob(t, engine, response.JobID)

	if result.Status != StatusSuccess {
		t.Fatalf("job status = %s (%s)", result.Status, result.Message)
	}
	if len(result.Items) != 1 || !result.Items[0].Success {
		t.Fatalf("items = %#v", result.Items)
	}
	if got := result.Items[0].Details["restorePath"]; got != source {
		t.Fatalf("restorePath = %#v, want %q", got, source)
	}

	target := filepath.Join(dir, "renamed.txt")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("original name must be gone, got %v", err)
	}
	if content, err := os.ReadFile(target); err != nil || string(content) != "bytes" {
		t.Fatalf("content = %q err = %v", content, err)
	}
}

// TestEngineRenameWithoutConfirmHashFailsUntouched proves the server-side gate:
// a run that bypasses the preview never renames a file.
func TestEngineRenameWithoutConfirmHashFailsUntouched(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "photo.txt")
	if err := os.WriteFile(source, []byte("bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	tool := files.NewRenameTool()
	engine := newTestEngine(t, newEngineResolver(t, tool), Options{Limits: DefaultLimits()})

	response := submitTestJob(t, engine, models.JobRequest{
		ToolID:     files.ToolIDFilesRename,
		Mode:       "single",
		InputPaths: []string{source},
		Options:    map[string]any{"template": "renamed{ext}"},
	})
	result := awaitEngineJob(t, engine, response.JobID)

	if result.Status != StatusFailed {
		t.Fatalf("job status = %s, want failed", result.Status)
	}
	if result.Error == nil || result.Error.DetailCode != files.ErrorCodeRenamePlanNotConfirmed {
		t.Fatalf("job error = %#v, want %s", result.Error, files.ErrorCodeRenamePlanNotConfirmed)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("an unconfirmed run must not move the file: %v", err)
	}
}

// TestEngineRenameRejectsStalePlanAtSubmit proves a mismatched confirmation
// hash is refused before the job is created.
func TestEngineRenameRejectsStalePlanAtSubmit(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "photo.txt")
	if err := os.WriteFile(source, []byte("bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	tool := files.NewRenameTool()
	engine := newTestEngine(t, newEngineResolver(t, tool), Options{Limits: DefaultLimits()})

	response, err := engine.Submit(context.Background(), models.JobRequest{
		ToolID:     files.ToolIDFilesRename,
		Mode:       "single",
		InputPaths: []string{source},
		Options:    map[string]any{"template": "renamed{ext}", "confirmPlan": "stale"},
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if response.Success {
		t.Fatal("a stale confirmation must be rejected")
	}
	if response.Error == nil || response.Error.DetailCode != files.ErrorCodeRenamePlanStale {
		t.Fatalf("error = %#v, want %s", response.Error, files.ErrorCodeRenamePlanStale)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("a rejected plan must not move the file: %v", err)
	}
}
