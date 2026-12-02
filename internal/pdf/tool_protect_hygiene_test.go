package pdf_test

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
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/registry"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// sentinelPassword is the value every surface is grepped for after a full
// encrypt job. It is deliberately unlikely to appear anywhere else.
const sentinelPassword = "sentinel-9f3c-Pa55word-never-on-disk"

type capturingEmitter struct {
	mu       sync.Mutex
	progress []models.JobProgressEvent
	states   []models.JobResult
}

func (e *capturingEmitter) JobProgress(event models.JobProgressEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.progress = append(e.progress, event)
}

func (e *capturingEmitter) JobState(result models.JobResult) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states = append(e.states, result)
}

func (e *capturingEmitter) payloads() [][]byte {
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

func writeHygieneFixture(t *testing.T, path string) {
	t.Helper()

	dir := t.TempDir()
	source := `{"pages":{"1":{"content":{"text":[{"value":"SECRET TEST","pos":[40,760],"font":{"name":"Helvetica","size":14}}]}}}}`
	jsonPath := filepath.Join(dir, "src.json")
	if err := os.WriteFile(jsonPath, []byte(source), 0o644); err != nil {
		t.Fatalf("write json: %v", err)
	}
	if err := api.CreateFile(context.Background(), "", jsonPath, path, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create pdf: %v", err)
	}
}

// TestProtectPasswordNeverReachesDisk runs a real encrypt job through the job
// engine with a temporary user config directory, records the job in history,
// appends the audit line, and greps every file the app wrote plus every JSON
// surface for the sentinel password.
func TestProtectPasswordNeverReachesDisk(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	workDir := t.TempDir()
	input := filepath.Join(workDir, "secret.pdf")
	writeHygieneFixture(t, input)

	emitter := &capturingEmitter{}
	engine := jobs.NewEngine(registry.GetGlobalRegistry(), jobs.Options{
		PersistencePath:  filepath.Join(configDir, "fileforge", "jobs.json"),
		Emitter:          emitter,
		ProgressInterval: time.Millisecond,
		Debounce:         time.Millisecond,
	})

	request := models.JobRequest{
		ToolID:     pdf.ToolIDPDFProtect,
		Mode:       "single",
		InputPaths: []string{input},
		Options: map[string]any{
			"mode":         "encrypt",
			"userPassword": sentinelPassword,
			"encryption":   "aes-256",
			"permissions":  map[string]any{"print": true},
		},
	}

	ctx := context.Background()
	submitted, submitErr := engine.Submit(ctx, request)
	if submitErr != nil {
		t.Fatalf("submit: %v", submitErr)
	}
	result, waitErr := engine.Wait(ctx, submitted.JobID)
	if waitErr != nil {
		t.Fatalf("wait: %v", waitErr)
	}
	if !result.Success {
		t.Fatalf("job failed: %+v", result.Error)
	}
	if shutdownErr := engine.Shutdown(ctx); shutdownErr != nil {
		t.Fatalf("shutdown: %v", shutdownErr)
	}

	// Every serialized surface the app produces for this job.
	surfaces := make(map[string][]byte)
	if plan, planErr := pdf.NewProtectTool().Plan(ctx, request); planErr == nil {
		surfaces["plan.json"] = mustMarshal(t, plan)
	} else {
		t.Fatalf("plan: %v", planErr)
	}
	surfaces["result.json"] = mustMarshal(t, result)
	for index, payload := range emitter.payloads() {
		surfaces["events-"+string(rune('a'+index))+".json"] = payload
	}

	history := jobhistory.NewStore(jobhistory.DefaultPath())
	history.RecordJob(result)
	if raw, readErr := os.ReadFile(jobhistory.DefaultPath()); readErr == nil {
		surfaces["history.json"] = raw
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("read history: %v", readErr)
	}

	audit := mcp.NewAuditLog(mcp.AuditPath(filepath.Join(configDir, "fileforge")))
	if err := audit.Append(mcp.AuditEntry{
		Tool:       pdf.ToolIDPDFProtect,
		InputCount: 1,
		OutputDir:  workDir,
		Status:     result.Status,
	}); err != nil {
		t.Fatalf("append audit: %v", err)
	}
	if raw, readErr := os.ReadFile(mcp.AuditPath(filepath.Join(configDir, "fileforge"))); readErr == nil {
		surfaces["mcp_audit.log"] = raw
	} else {
		t.Fatalf("read audit: %v", readErr)
	}

	for name, payload := range surfaces {
		if strings.Contains(string(payload), sentinelPassword) {
			t.Fatalf("the sentinel password reached %s: %s", name, payload)
		}
	}

	// Every file the app wrote under the config directory.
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
		if strings.Contains(string(raw), sentinelPassword) {
			t.Fatalf("the sentinel password reached %s", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk config dir: %v", walkErr)
	}
	if written == 0 {
		t.Fatal("the job wrote no persisted file; the test proves nothing")
	}
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return payload
}
