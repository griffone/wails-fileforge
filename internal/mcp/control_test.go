package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/services"
)

// fakeSlowTool implements Planner and SingleExecutorWithProgress so the MCP
// progress and cancellation paths run without a real media tool. It writes its
// output only after the work finishes, which lets a cancellation test prove no
// partial file exists.
type fakeSlowTool struct {
	id      string
	started chan struct{}
	release chan struct{}

	startOnce sync.Once
}

func (t *fakeSlowTool) ID() string {
	return t.id
}

func (t *fakeSlowTool) Capability() string {
	return t.id
}

func (t *fakeSlowTool) Manifest() models.ToolManifest {
	return models.ToolManifest{ToolID: t.id, Name: "Slow Fake", Description: "slow test tool"}
}

func (t *fakeSlowTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *fakeSlowTool) Validate(_ context.Context, _ models.JobRequest) *models.JobError {
	return nil
}

func (t *fakeSlowTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	return models.PlanJobResponse{
		Success: true,
		Message: "planned",
		Outputs: []models.PlannedOutput{{
			InputPath:  firstInputPath(req),
			OutputPath: t.outputPath(req.OutputDir),
			OutputKind: "file",
		}},
	}, nil
}

func (t *fakeSlowTool) outputPath(outputDir string) string {
	return filepath.Join(outputDir, "slow_output.txt")
}

func (t *fakeSlowTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req)
	item := models.JobResultItem{InputPath: inputPath}

	t.startOnce.Do(func() {
		if t.started != nil {
			close(t.started)
		}
	})

	onProgress(models.JobProgress{Current: 1, Total: 2, Stage: "running", Message: "halfway"})
	if t.release != nil {
		select {
		case <-ctx.Done():
		case <-t.release:
		}
	} else {
		select {
		case <-ctx.Done():
		case <-time.After(150 * time.Millisecond):
		}
	}

	if ctx.Err() != nil {
		return item, models.NewCanonicalJobError("JOB_CANCELLED", "fake cancelled", nil)
	}

	onProgress(models.JobProgress{Current: 2, Total: 2, Stage: "running", Message: "finishing"})
	outputPath := t.outputPath(req.OutputDir)
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return item, models.NewCanonicalJobError("FAKE_WRITE_FAILED", err.Error(), nil)
	}
	if err := os.WriteFile(outputPath, []byte("slow output"), 0o644); err != nil {
		return item, models.NewCanonicalJobError("FAKE_WRITE_FAILED", err.Error(), nil)
	}

	item.Success = true
	item.Message = "slow output written"
	item.OutputPath = outputPath
	item.Outputs = []string{outputPath}
	item.OutputCount = 1

	return item, nil
}

func firstInputPath(req models.JobRequest) string {
	if len(req.InputPaths) == 0 {
		return ""
	}

	return req.InputPaths[0]
}

func newSlowToolServer(t *testing.T, release chan struct{}) (*Server, *fakeSlowTool, string) {
	t.Helper()

	dir := t.TempDir()
	reg := registry.NewRegistry()
	tool := &fakeSlowTool{
		id:      "tool.pdf.slow",
		started: make(chan struct{}),
		release: release,
	}
	if err := reg.RegisterTool(tool); err != nil {
		t.Fatalf("register fake tool: %v", err)
	}

	tooling := services.NewHeadlessToolingService(reg)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tooling.Shutdown(ctx)
	})

	server := NewServer(Deps{
		Registry: reg,
		Tooling:  tooling,
		Policy:   NewPolicy([]string{dir}),
		Grants:   NewGrantPolicy(GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{}}),
		Version:  "test",
		Stderr:   io.Discard,
	})

	return server, tool, dir
}

func runJobRequestLine(t *testing.T, dir string) string {
	t.Helper()

	return fmt.Sprintf(
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"run_job","arguments":{"toolId":"tool.pdf.slow","inputPaths":[%q],"outputDir":%q}}}`,
		filepath.Join(dir, "input.txt"), dir,
	)
}

func runJobRequestLineWithProgress(t *testing.T, dir string, token any) string {
	t.Helper()

	return fmt.Sprintf(
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"run_job","arguments":{"toolId":"tool.pdf.slow","inputPaths":[%q],"outputDir":%q},"_meta":{"progressToken":%s}}}`,
		filepath.Join(dir, "input.txt"), dir, token,
	)
}

func TestRunJobEmitsProgressNotificationsBeforeTheResponse(t *testing.T) {
	server, _, dir := newSlowToolServer(t, nil)

	responses := serveExchange(t, server, runJobRequestLineWithProgress(t, dir, `"token-1"`))
	if len(responses) < 2 {
		t.Fatalf("expected progress notifications plus a response, got %#v", responses)
	}

	last := responses[len(responses)-1]
	if last["id"] != float64(7) || last["result"] == nil {
		t.Fatalf("the final line must be the run_job response, got %#v", last)
	}

	progressValues := make([]float64, 0, len(responses)-1)
	for _, response := range responses[:len(responses)-1] {
		if response["method"] != "notifications/progress" {
			t.Fatalf("expected only progress notifications before the response, got %#v", response)
		}
		params, ok := response["params"].(map[string]any)
		if !ok {
			t.Fatalf("progress notification has no params: %#v", response)
		}
		if params["progressToken"] != "token-1" {
			t.Fatalf("progressToken = %#v, want %q", params["progressToken"], "token-1")
		}
		if _, ok := params["total"].(float64); !ok {
			t.Fatalf("progress notification must carry a numeric total: %#v", params)
		}
		message, _ := params["message"].(string)
		if strings.TrimSpace(message) == "" {
			t.Fatalf("progress notification must carry a message: %#v", params)
		}
		value, ok := params["progress"].(float64)
		if !ok {
			t.Fatalf("progress notification must carry a numeric progress: %#v", params)
		}
		if len(progressValues) > 0 && value <= progressValues[len(progressValues)-1] {
			t.Fatalf("progress values must increase, got %v then %v", progressValues, value)
		}
		progressValues = append(progressValues, value)
	}
}

func TestRunJobWithoutProgressTokenSendsNoNotification(t *testing.T) {
	server, _, dir := newSlowToolServer(t, nil)

	responses := serveExchange(t, server, runJobRequestLine(t, dir))
	if len(responses) != 1 {
		t.Fatalf("expected only the response, got %#v", responses)
	}
	if responses[0]["id"] != float64(7) {
		t.Fatalf("expected the run_job response, got %#v", responses[0])
	}
}

func TestCancelledNotificationSuppressesTheResponse(t *testing.T) {
	server, tool, dir := newSlowToolServer(t, make(chan struct{}))

	reader, writer := io.Pipe()
	var stdout bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(context.Background(), reader, &stdout)
	}()

	if _, err := io.WriteString(writer, runJobRequestLine(t, dir)+"\n"); err != nil {
		t.Fatalf("write run_job: %v", err)
	}

	select {
	case <-tool.started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the fake job to start")
	}

	if _, err := io.WriteString(writer, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"user"}}`+"\n"); err != nil {
		t.Fatalf("write cancellation: %v", err)
	}
	_ = writer.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the server to stop")
	}

	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var response map[string]any
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("stdout line is not JSON: %q: %v", line, err)
		}
		if response["id"] != nil {
			t.Fatalf("a cancelled request must not receive a response, got %#v", response)
		}
		if response["method"] != "notifications/progress" {
			t.Fatalf("unexpected stdout line: %#v", response)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "slow_output.txt")); !os.IsNotExist(err) {
		t.Fatalf("a cancelled job must not leave an output, got %v", err)
	}
}

func TestCancelJobStopsARunningJob(t *testing.T) {
	server, tool, dir := newSlowToolServer(t, make(chan struct{}))

	submitted := server.tooling.RunJob(models.JobRequest{
		ToolID:     "tool.pdf.slow",
		Mode:       "single",
		InputPaths: []string{filepath.Join(dir, "input.txt")},
		OutputDir:  dir,
	})
	if !submitted.Success {
		t.Fatalf("submit failed: %#v", submitted)
	}

	select {
	case <-tool.started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the fake job to start")
	}

	payload, isError := callIntegrationTool(t, server, "cancel_job", map[string]any{
		"jobId": submitted.JobID,
	})
	if isError {
		t.Fatalf("cancel_job failed: %#v", payload)
	}
	if payload["success"] != true {
		t.Fatalf("unexpected cancel payload: %#v", payload)
	}

	var status models.JobResult
	deadline := time.Now().Add(5 * time.Second)
	for {
		current := server.tooling.GetJobStatus(submitted.JobID)
		if current.Success && current.Result != nil {
			status = *current.Result
			if isTerminalJobStatus(status.Status) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not reach a terminal state, last status %q", status.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.Status != models.JobStatusCancelled {
		t.Fatalf("status = %q, want %q", status.Status, models.JobStatusCancelled)
	}
	if _, err := os.Stat(filepath.Join(dir, "slow_output.txt")); !os.IsNotExist(err) {
		t.Fatalf("a cancelled job must not leave an output, got %v", err)
	}
}

func TestJobControlToolsRejectUnknownIDs(t *testing.T) {
	server, _, _ := newSlowToolServer(t, nil)

	for _, name := range []string{"job_status", "cancel_job"} {
		t.Run(name, func(t *testing.T) {
			payload, isError := callIntegrationTool(t, server, name, map[string]any{"jobId": "job_missing"})
			if !isError {
				t.Fatalf("expected an error, got %#v", payload)
			}
			if code := payloadErrorCode(payload); code != mcpJobNotFound {
				t.Fatalf("expected %s, got %q", mcpJobNotFound, code)
			}
		})
	}
}

func TestJobStatusReportsProgressAndOutputs(t *testing.T) {
	server, _, dir := newSlowToolServer(t, nil)

	submitted := server.tooling.RunJob(models.JobRequest{
		ToolID:     "tool.pdf.slow",
		Mode:       "single",
		InputPaths: []string{filepath.Join(dir, "input.txt")},
		OutputDir:  dir,
	})
	if !submitted.Success {
		t.Fatalf("submit failed: %#v", submitted)
	}

	var payload map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for {
		var isError bool
		payload, isError = callIntegrationTool(t, server, "job_status", map[string]any{"jobId": submitted.JobID})
		if isError {
			t.Fatalf("job_status failed: %#v", payload)
		}
		if payload["status"] == models.JobStatusSuccess {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not succeed, last payload %#v", payload)
		}
		time.Sleep(10 * time.Millisecond)
	}

	outputs, ok := payload["outputs"].([]any)
	if !ok || len(outputs) != 1 {
		t.Fatalf("expected one output, got %#v", payload["outputs"])
	}
	outputPath, _ := outputs[0].(map[string]any)["path"].(string)
	if outputPath != filepath.Join(dir, "slow_output.txt") {
		t.Fatalf("unexpected output path %q", outputPath)
	}
}
