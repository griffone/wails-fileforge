package files

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/testutil"
)

func writeChecksumFixture(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}

	return path
}

func checksumPlan(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, planErr := NewChecksumTool().Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("plan not successful: %s", plan.Message)
	}

	return plan
}

func checksumExecute(t *testing.T, req models.JobRequest, plan models.PlanJobResponse) ([]models.JobResultItem, *models.JobError) {
	t.Helper()

	return NewChecksumTool().ExecutePlan(context.Background(), req, plan, nil)
}

func makeChecksumRequest(toolID, mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     toolID,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestChecksumManifestAndIdentity(t *testing.T) {
	tool := NewChecksumTool()

	if tool.ID() != ToolIDFilesChecksum || tool.Capability() != ToolIDFilesChecksum {
		t.Fatalf("identity = %q/%q", tool.ID(), tool.Capability())
	}

	manifest := tool.Manifest()
	if manifest.Domain != "files" {
		t.Fatalf("domain = %q, want files", manifest.Domain)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("the checksum tool must support single and batch jobs")
	}
	if len(manifest.RuntimeDeps) != 0 {
		t.Fatalf("runtime dependencies = %v, want none", manifest.RuntimeDeps)
	}
	if state := tool.RuntimeState(context.Background()); !state.Healthy {
		t.Fatalf("runtime state = %+v, want healthy", state)
	}
}

func TestChecksumPlanGenerateWritesStemSidecar(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "report.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	plan := checksumPlan(t, req)

	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want 1", len(plan.Outputs))
	}
	wantPath := filepath.Join(dir, "report.sha256")
	if plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputPath = %q, want %q", plan.Outputs[0].OutputPath, wantPath)
	}
	if plan.Outputs[0].OutputKind != checksumOutputKindFile || plan.Outputs[0].OutputCount != 1 {
		t.Fatalf("planned output = %+v", plan.Outputs[0])
	}
	if plan.EffectiveOptions[checksumOptionMode] != checksumModeGenerate {
		t.Fatalf("effective mode = %v", plan.EffectiveOptions[checksumOptionMode])
	}
}

func TestChecksumPlanGenerateAvoidsCollisions(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "report.txt", "abc")
	writeChecksumFixture(t, dir, "report.sha256", "existing sidecar")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	plan := checksumPlan(t, req)

	if got, want := plan.Outputs[0].OutputPath, filepath.Join(dir, "report-2.sha256"); got != want {
		t.Fatalf("outputPath = %q, want %q", got, want)
	}
	if !plan.Outputs[0].Adjusted {
		t.Fatal("a suffixed sidecar must be reported as adjusted")
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("a collision must produce a plan warning")
	}
}

func TestChecksumPlanWarnsOnEmptyFile(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "empty.bin", "")

	plan := checksumPlan(t, makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil))

	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "0 bytes") {
		t.Fatalf("warnings = %v, want an empty-file warning", plan.Warnings)
	}
}

func TestChecksumPlanSupportsMultipleAlgorithms(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "report.txt", "abc")

	plan := checksumPlan(t, makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionAlgorithms: []any{"sha256", "MD5", "sha256"},
	}))

	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %d, want 2 (duplicates deduplicated)", len(plan.Outputs))
	}
	if got := plan.Outputs[1].OutputPath; got != filepath.Join(dir, "report.md5") {
		t.Fatalf("second output = %q, want report.md5", got)
	}
}

func TestChecksumPlanRejectsInvalidRequests(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "report.txt", "abc")
	subdir := filepath.Join(dir, "folder")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}

	manyInputs := make([]string, 0, checksumMaxInputs+1)
	for index := 0; index <= checksumMaxInputs; index++ {
		manyInputs = append(manyInputs, input)
	}

	tests := []struct {
		name     string
		req      models.JobRequest
		wantCode string
	}{
		{
			name:     "no inputs",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "batch", nil, nil),
			wantCode: ErrorCodeInputRequired,
		},
		{
			name:     "too many inputs",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "batch", manyInputs, nil),
			wantCode: ErrorCodeInputLimit,
		},
		{
			name:     "single mode with two inputs",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input, input}, nil),
			wantCode: ErrorCodeInputRequired,
		},
		{
			name:     "unknown algorithm",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionAlgorithms: []any{"blake3"}}),
			wantCode: ErrorCodeAlgorithmInvalid,
		},
		{
			name:     "empty algorithm list",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionAlgorithms: []any{}}),
			wantCode: ErrorCodeAlgorithmRequired,
		},
		{
			name:     "unknown mode",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionMode: "compare"}),
			wantCode: ErrorCodeModeInvalid,
		},
		{
			name:     "missing input",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{filepath.Join(dir, "absent.txt")}, nil),
			wantCode: ErrorCodeInputNotFound,
		},
		{
			name:     "directory input",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{subdir}, nil),
			wantCode: ErrorCodeInputIsDirectory,
		},
		{
			name:     "sidecar path outside verify",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionSidecarPath: filepath.Join(dir, "SHA256SUMS")}),
			wantCode: ErrorCodeOptionInvalid,
		},
		{
			name:     "multiple algorithms without a sidecar",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionWriteSidecar: false, checksumOptionAlgorithms: []any{"sha256", "md5"}}),
			wantCode: ErrorCodeAlgorithmsConflict,
		},
		{
			name:     "invalid writeSidecar type",
			req:      makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{checksumOptionWriteSidecar: 3}),
			wantCode: ErrorCodeOptionInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, planErr := NewChecksumTool().Plan(context.Background(), tt.req)
			if planErr == nil {
				t.Fatal("expected the plan to fail")
			}
			if planErr.DetailCode != tt.wantCode {
				t.Fatalf("detail code = %q, want %q (%s)", planErr.DetailCode, tt.wantCode, planErr.Message)
			}
		})
	}
}

func TestChecksumGenerateHandlesEmptyFile(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "empty.bin", "")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	want := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if items[0].Details["digest"] != want || items[0].Details["sizeBytes"] != int64(0) {
		t.Fatalf("empty-file details = %+v", items[0].Details)
	}
}

func TestChecksumPlanAcceptsTheInputCap(t *testing.T) {
	dir := t.TempDir()
	inputs := make([]string, 0, checksumMaxInputs)
	for index := 0; index < checksumMaxInputs; index++ {
		name := fmt.Sprintf("file-%03d.txt", index)
		inputs = append(inputs, writeChecksumFixture(t, dir, name, "x"))
	}

	plan := checksumPlan(t, makeChecksumRequest(ToolIDFilesChecksum, "batch", inputs, map[string]any{checksumOptionWriteSidecar: false}))

	if len(plan.Outputs) != checksumMaxInputs {
		t.Fatalf("outputs = %d, want %d", len(plan.Outputs), checksumMaxInputs)
	}
}

func TestChecksumGenerateWritesCoreutilsSidecar(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v, want one success", items)
	}

	wantDigest := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if items[0].Details["digest"] != wantDigest {
		t.Fatalf("digest = %v, want %s", items[0].Details["digest"], wantDigest)
	}
	if items[0].Details["algorithm"] != fsx.DigestAlgorithmSHA256 {
		t.Fatalf("algorithm = %v", items[0].Details["algorithm"])
	}
	if items[0].Details["sizeBytes"] != int64(3) {
		t.Fatalf("sizeBytes = %v, want 3", items[0].Details["sizeBytes"])
	}

	content, err := os.ReadFile(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	if want := wantDigest + "  hello.txt\n"; string(content) != want {
		t.Fatalf("sidecar = %q, want %q", string(content), want)
	}
	if len(items[0].Outputs) != 1 || items[0].Outputs[0] != plan.Outputs[0].OutputPath {
		t.Fatalf("item outputs = %v", items[0].Outputs)
	}
}

func TestChecksumGenerateWithoutSidecarWritesNothing(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionWriteSidecar: false,
	})
	plan := checksumPlan(t, req)
	// A digest-only run promises no artifact, so the plan names no output path
	// and can never point an output at the input file.
	if plan.Outputs[0].OutputPath != "" {
		t.Fatalf("digest-only planned output = %q, want an empty path", plan.Outputs[0].OutputPath)
	}
	testutil.AssertPlannedOutputsDoNotCollideWithInputs(t, plan, []string{input})

	items, execErr := checksumExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].OutputPath != "" || len(items[0].Outputs) != 0 {
		t.Fatalf("digest-only item reported outputs: %+v", items[0])
	}

	if _, err := os.Stat(filepath.Join(dir, "hello.sha256")); !os.IsNotExist(err) {
		t.Fatal("writeSidecar=false must not create a sidecar")
	}
}

func TestChecksumGenerateMultipleAlgorithms(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionAlgorithms: []any{"sha256", "md5"},
	})
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}

	want := map[string]string{
		fsx.DigestAlgorithmSHA256: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		fsx.DigestAlgorithmMD5:    "900150983cd24fb0d6963f7d28e17f72",
	}
	for _, item := range items {
		algorithm, _ := item.Details["algorithm"].(string)
		if item.Details["digest"] != want[algorithm] {
			t.Fatalf("%s digest = %v, want %s", algorithm, item.Details["digest"], want[algorithm])
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "hello.sha256")); err != nil {
		t.Fatalf("sha256 sidecar missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello.md5")); err != nil {
		t.Fatalf("md5 sidecar missing: %v", err)
	}
}

func TestChecksumVerifyAcceptsConventionalSidecar(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	// Generate first so the sidecar is produced by the tool itself.
	generate := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	generatePlan := checksumPlan(t, generate)
	if _, execErr := checksumExecute(t, generate, generatePlan); execErr != nil {
		t.Fatalf("generate failed: %s", execErr.Message)
	}

	verifyReq := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionMode: checksumModeVerify,
	})
	verifyPlan := checksumPlan(t, verifyReq)
	if !strings.Contains(strings.Join(verifyPlan.Warnings, "\n"), "writes nothing") {
		t.Fatalf("verify plan must state that it writes nothing: %v", verifyPlan.Warnings)
	}

	items, execErr := checksumExecute(t, verifyReq, verifyPlan)
	if execErr != nil {
		t.Fatalf("verify failed: %s", execErr.Message)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Details["digest"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("verified digest = %v", items[0].Details["digest"])
	}
}

func TestChecksumVerifyDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")
	other := writeChecksumFixture(t, dir, "other.txt", "other")

	sidecar := filepath.Join(dir, "SHA256SUMS")
	writeChecksumFixture(t, dir, "SHA256SUMS", strings.Join([]string{
		"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  hello.txt",
		"0000000000000000000000000000000000000000000000000000000000000000  other.txt",
	}, "\n")+"\n")

	req := makeChecksumRequest(ToolIDFilesChecksum, "batch", []string{input, other}, map[string]any{
		checksumOptionMode:        checksumModeVerify,
		checksumOptionSidecarPath: sidecar,
	})
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr == nil {
		t.Fatal("a mismatch must fail the batch")
	}
	if execErr.DetailCode != ErrorCodeBatchItem {
		t.Fatalf("batch code = %q, want %q", execErr.DetailCode, ErrorCodeBatchItem)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("the untouched file must pass: %+v", items[0])
	}

	failed := items[1]
	if failed.Success || failed.Error == nil {
		t.Fatalf("tampered file must fail: %+v", failed)
	}
	if failed.Error.DetailCode != ErrorCodeMismatch {
		t.Fatalf("detail code = %q, want %q", failed.Error.DetailCode, ErrorCodeMismatch)
	}
	if failed.Error.Details["expectedDigest"] != "0000000000000000000000000000000000000000000000000000000000000000" {
		t.Fatalf("expected digest = %v", failed.Error.Details["expectedDigest"])
	}

	actual, _ := failed.Error.Details["actualDigest"].(string)
	if actual == "" || actual == failed.Error.Details["expectedDigest"] {
		t.Fatalf("actual digest must be the recomputed one: %+v", failed.Error.Details)
	}
	if failed.Details["digest"] != actual {
		t.Fatalf("item details digest = %v, want the reported actual digest %q", failed.Details["digest"], actual)
	}
	if failed.Details["expectedDigest"] != failed.Error.Details["expectedDigest"] {
		t.Fatalf("item details must carry the expected digest: %+v", failed.Details)
	}
}

func TestChecksumVerifyReportsMissingSidecar(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionMode: checksumModeVerify,
	})
	plan := checksumPlan(t, req)
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != filepath.Join(dir, "hello.sha256") {
		t.Fatalf("planned verify target = %+v", plan.Outputs)
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "was not found") {
		t.Fatalf("plan must warn about the missing sidecar: %v", plan.Warnings)
	}

	items, execErr := checksumExecute(t, req, plan)
	if execErr == nil {
		t.Fatal("missing sidecar must fail")
	}
	if len(items) != 1 || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeSidecarMissing {
		t.Fatalf("items = %+v, want %s", items, ErrorCodeSidecarMissing)
	}
}

func TestChecksumVerifyReportsMalformedSidecar(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")
	writeChecksumFixture(t, dir, "hello.sha256", "this is not a checksum line\n")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionMode: checksumModeVerify,
	})
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr == nil {
		t.Fatal("a malformed sidecar must fail")
	}
	if len(items) != 1 || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeSidecarInvalid {
		t.Fatalf("items = %+v, want %s", items, ErrorCodeSidecarInvalid)
	}
}

func TestChecksumVerifyReportsSidecarWithoutEntry(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")
	writeChecksumFixture(t, dir, "hello.sha256", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  another.txt\n")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionMode: checksumModeVerify,
	})
	plan := checksumPlan(t, req)
	items, execErr := checksumExecute(t, req, plan)
	if execErr == nil {
		t.Fatal("a sidecar without the file must fail")
	}
	if len(items) != 1 || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeSidecarEntryMissing {
		t.Fatalf("items = %+v, want %s", items, ErrorCodeSidecarEntryMissing)
	}
}

func TestChecksumVerifyRejectsExplicitSidecarThatDoesNotExist(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, map[string]any{
		checksumOptionMode:        checksumModeVerify,
		checksumOptionSidecarPath: filepath.Join(dir, "SHA256SUMS"),
	})

	if _, planErr := NewChecksumTool().Plan(context.Background(), req); planErr == nil || planErr.DetailCode != ErrorCodeSidecarMissing {
		t.Fatalf("plan error = %+v, want %s", planErr, ErrorCodeSidecarMissing)
	}
}

func TestChecksumExecuteOnlyProcessesPlannedOutputs(t *testing.T) {
	dir := t.TempDir()
	first := writeChecksumFixture(t, dir, "first.txt", "abc")
	second := writeChecksumFixture(t, dir, "second.txt", "def")

	req := makeChecksumRequest(ToolIDFilesChecksum, "batch", []string{first, second}, nil)
	plan := checksumPlan(t, req)

	retryPlan := plan
	retryPlan.Outputs = plan.Outputs[1:]

	items, execErr := checksumExecute(t, req, retryPlan)
	if execErr != nil {
		t.Fatalf("execute failed: %s", execErr.Message)
	}
	if len(items) != 1 || items[0].InputPath != second {
		t.Fatalf("items = %+v, want only the planned second output", items)
	}
	if _, err := os.Stat(filepath.Join(dir, "first.sha256")); !os.IsNotExist(err) {
		t.Fatal("an output outside the plan must not be processed")
	}
}

func TestChecksumExecuteStopsWhenCanceled(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	req := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	plan := checksumPlan(t, req)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	items, execErr := NewChecksumTool().ExecutePlan(ctx, req, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("exec error = %+v, want CANCELED", execErr)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v, want none after cancellation", items)
	}
}

func TestChecksumValidateDelegatesToThePlan(t *testing.T) {
	dir := t.TempDir()
	input := writeChecksumFixture(t, dir, "hello.txt", "abc")

	valid := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{input}, nil)
	if err := NewChecksumTool().Validate(context.Background(), valid); err != nil {
		t.Fatalf("valid request rejected: %s", err.Message)
	}

	invalid := makeChecksumRequest(ToolIDFilesChecksum, "single", []string{filepath.Join(dir, "absent.txt")}, nil)
	err := NewChecksumTool().Validate(context.Background(), invalid)
	if err == nil || err.DetailCode != ErrorCodeInputNotFound {
		t.Fatalf("validation error = %+v, want %s", err, ErrorCodeInputNotFound)
	}
}
