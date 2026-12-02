package files

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/tooloptions"
)

// archiveSentinelPassword is the value every surface is grepped for after a
// real encrypted create + extract job. It is deliberately unlikely to appear
// anywhere else.
const archiveSentinelPassword = "sentinel-7z-Pa55word-never-on-disk"

type archiveCapturingEmitter struct {
	mu       sync.Mutex
	progress []models.JobProgressEvent
	states   []models.JobResult
}

func (e *archiveCapturingEmitter) JobProgress(event models.JobProgressEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.progress = append(e.progress, event)
}

func (e *archiveCapturingEmitter) JobState(result models.JobResult) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states = append(e.states, result)
}

func (e *archiveCapturingEmitter) payloads() [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()

	payloads := make([][]byte, 0, 2)
	if encoded, err := json.Marshal(e.progress); err == nil {
		payloads = append(payloads, encoded)
	}
	if encoded, err := json.Marshal(e.states); err == nil {
		payloads = append(payloads, encoded)
	}

	return payloads
}

// TestArchivePasswordNeverReachesDisk runs a real encrypted create job and a
// real encrypted extract job through the job engine with a temporary user
// config directory, records the jobs in history, appends the audit line, and
// greps every file the app wrote plus every JSON surface for the sentinel.
func TestArchivePasswordNeverReachesDisk(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed, so encrypted archives cannot be exercised")
	}

	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	workDir := t.TempDir()
	source := filepath.Join(workDir, "secret.txt")
	writeFixtureFile(t, source, "classified")

	emitter := &archiveCapturingEmitter{}
	engine := jobs.NewEngine(registry.GetGlobalRegistry(), jobs.Options{
		PersistencePath:  filepath.Join(configDir, "fileforge", "jobs.json"),
		Emitter:          emitter,
		ProgressInterval: time.Millisecond,
		Debounce:         time.Millisecond,
	})

	createRequest := models.JobRequest{
		ToolID:     ToolIDFilesArchive,
		Mode:       "single",
		InputPaths: []string{source},
		OutputDir:  workDir,
		Options: map[string]any{
			archiveOptionFormat:         archiveFormat7z,
			archiveOptionPassword:       archiveSentinelPassword,
			archiveOptionEncryptHeaders: true,
		},
	}

	ctx := context.Background()
	createJob, submitErr := engine.Submit(ctx, createRequest)
	if submitErr != nil {
		t.Fatalf("submit create: %v", submitErr)
	}
	createResult, waitErr := engine.Wait(ctx, createJob.JobID)
	if waitErr != nil {
		t.Fatalf("wait create: %v", waitErr)
	}
	if !createResult.Success {
		t.Fatalf("create job failed: %+v", createResult.Error)
	}

	archivePath := createResult.Items[0].OutputPath
	extractRequest := models.JobRequest{
		ToolID:     ToolIDFilesExtract,
		Mode:       "single",
		InputPaths: []string{archivePath},
		OutputDir:  t.TempDir(),
		Options: map[string]any{
			extractOptionMode:     extractModeExtract,
			extractOptionPassword: archiveSentinelPassword,
		},
	}
	extractJob, extractSubmitErr := engine.Submit(ctx, extractRequest)
	if extractSubmitErr != nil {
		t.Fatalf("submit extract: %v", extractSubmitErr)
	}
	extractResult, extractWaitErr := engine.Wait(ctx, extractJob.JobID)
	if extractWaitErr != nil {
		t.Fatalf("wait extract: %v", extractWaitErr)
	}
	if !extractResult.Success {
		t.Fatalf("extract job failed: %+v", extractResult.Error)
	}
	if shutdownErr := engine.Shutdown(ctx); shutdownErr != nil {
		t.Fatalf("shutdown: %v", shutdownErr)
	}

	surfaces := make(map[string][]byte)
	createPlan, createPlanErr := NewArchiveTool().Plan(ctx, createRequest)
	if createPlanErr != nil {
		t.Fatalf("create plan: %v", createPlanErr)
	}
	extractPlan, extractPlanErr := NewExtractTool().Plan(ctx, extractRequest)
	if extractPlanErr != nil {
		t.Fatalf("extract plan: %v", extractPlanErr)
	}
	surfaces["create-plan.json"] = mustArchiveMarshal(t, createPlan)
	surfaces["extract-plan.json"] = mustArchiveMarshal(t, extractPlan)
	surfaces["create-result.json"] = mustArchiveMarshal(t, createResult)
	surfaces["extract-result.json"] = mustArchiveMarshal(t, extractResult)
	for index, payload := range emitter.payloads() {
		surfaces["events-"+string(rune('a'+index))+".json"] = payload
	}

	history := jobhistory.NewStore(jobhistory.DefaultPath())
	history.RecordJob(createResult)
	history.RecordJob(extractResult)
	if raw, readErr := os.ReadFile(jobhistory.DefaultPath()); readErr == nil {
		surfaces["history.json"] = raw
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("read history: %v", readErr)
	}

	audit := mcp.NewAuditLog(mcp.AuditPath(filepath.Join(configDir, "fileforge")))
	if err := audit.Append(mcp.AuditEntry{
		Tool:       ToolIDFilesArchive,
		InputCount: 1,
		OutputDir:  workDir,
		Status:     createResult.Status,
	}); err != nil {
		t.Fatalf("append audit: %v", err)
	}
	if raw, readErr := os.ReadFile(mcp.AuditPath(filepath.Join(configDir, "fileforge"))); readErr == nil {
		surfaces["mcp_audit.log"] = raw
	} else {
		t.Fatalf("read audit: %v", readErr)
	}

	for name, payload := range surfaces {
		if strings.Contains(string(payload), archiveSentinelPassword) {
			t.Fatalf("the sentinel password reached %s: %s", name, payload)
		}
	}
	for name, payload := range map[string][]byte{
		"create-plan":  mustArchiveMarshal(t, createPlan.EffectiveOptions),
		"extract-plan": mustArchiveMarshal(t, extractPlan.EffectiveOptions),
	} {
		if strings.Contains(string(payload), "password") {
			t.Fatalf("%s effective options contain a password key: %s", name, payload)
		}
	}

	// The encrypted archive must not carry the password in cleartext either.
	archiveBytes, readErr := os.ReadFile(archivePath)
	if readErr != nil {
		t.Fatalf("read archive: %v", readErr)
	}
	if strings.Contains(string(archiveBytes), archiveSentinelPassword) {
		t.Fatal("the encrypted archive contains the password in cleartext")
	}

	written := 0
	walkErr := filepath.WalkDir(configDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		written++
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), archiveSentinelPassword) {
			t.Fatalf("the sentinel password reached %s", path)
		}

		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk config dir: %v", walkErr)
	}
	if written == 0 {
		t.Fatal("the jobs wrote no persisted file; the test proves nothing")
	}

	if tooloptions.RememberOptions(ToolIDFilesArchive) {
		t.Fatal("tool.files.archive must not remember its options")
	}
	if tooloptions.RememberOptions(ToolIDFilesExtract) {
		t.Fatal("tool.files.extract must not remember its options")
	}
}

func mustArchiveMarshal(t *testing.T, value any) []byte {
	t.Helper()

	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	return payload
}
