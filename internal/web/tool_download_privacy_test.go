package web

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/netguard"
	"fileforge-desktop/internal/platform/execx"
)

func configureWebPrivacyGuard(t *testing.T) {
	t.Helper()

	if err := netguard.Configure(netguard.Config{Path: filepath.Join(t.TempDir(), "privacy.json")}); err != nil {
		t.Fatalf("configure netguard: %v", err)
	}
	t.Cleanup(func() {
		_ = netguard.SetOffline(false)
		_ = netguard.Configure(netguard.Config{})
	})
}

func privacyDownloadRequest(t *testing.T) (models.JobRequest, string) {
	t.Helper()

	outDir := t.TempDir()
	request := downloadRequest("single", outDir, []string{testVideoURL}, map[string]any{
		"items": []any{downloadItemOption(testVideoURL, "Clip", "abc123", "mp4")},
	})

	return request, outDir
}

func TestDownloadPlanBlocksOfflineBeforeTheRuntimeCheck(t *testing.T) {
	configureWebPrivacyGuard(t)
	if err := netguard.SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	request, _ := privacyDownloadRequest(t)
	tool := NewDownloadToolWithDeps(stubWebProbe{}, &fakeWebRunner{})
	_, planErr := tool.Plan(context.Background(), request)
	if planErr == nil || planErr.DetailCode != netguard.CodeOffline {
		t.Fatalf("expected NETWORK_OFFLINE, got %#v", planErr)
	}
	if !strings.Contains(planErr.Message, "www.youtube.com") {
		t.Fatalf("the message must name the blocked host: %q", planErr.Message)
	}
	if !strings.Contains(planErr.Message, "Settings → Privacy") {
		t.Fatalf("the message must name the toggle: %q", planErr.Message)
	}
}

func TestDownloadExecutePlanBlocksOfflineBeforeSpawning(t *testing.T) {
	configureWebPrivacyGuard(t)

	requests, _ := privacyDownloadRequest(t)
	runner := &fakeWebRunner{}
	tool := NewDownloadToolWithDeps(stubWebProbe{}, runner)
	plan, planErr := tool.Plan(context.Background(), requests)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	if err := netguard.SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	items, execErr := tool.ExecutePlan(context.Background(), requests, plan, nil)
	if execErr == nil || execErr.DetailCode != netguard.CodeOffline {
		t.Fatalf("expected NETWORK_OFFLINE, got %#v", execErr)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("offline mode must not spawn the downloader: %#v", runner.calls)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %#v", items)
	}
}

func TestDownloadExecutePlanRecordsAnAttributedChildProcess(t *testing.T) {
	configureWebPrivacyGuard(t)

	requests, _ := privacyDownloadRequest(t)
	receipt := netguard.NewReceipt()
	ctx := netguard.WithReceipt(context.Background(), receipt)

	var outputPath string
	runner := &fakeWebRunner{run: func(_ webRunnerCall, stdout func(line string)) (execx.Result, error) {
		if err := os.WriteFile(outputPath, []byte("media"), 0o644); err != nil {
			return execx.Result{}, err
		}
		stdout(outputPath)

		return execx.Result{}, nil
	}}
	tool := NewDownloadToolWithDeps(stubWebProbe{}, runner)
	plan, planErr := tool.Plan(context.Background(), requests)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	outputPath = plan.Outputs[0].OutputPath

	items, execErr := tool.ExecutePlan(ctx, requests, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %#v", items)
	}

	summary := receipt.Summary()
	if !summary.Used || summary.Operations != 1 || !summary.AttributedOnly {
		t.Fatalf("summary = %#v", summary)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("expected one downloader spawn, got %d", len(runner.calls))
	}
}
