package toolchain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/netguard"
)

func configureToolchainPrivacyGuard(t *testing.T) {
	t.Helper()

	if err := netguard.Configure(netguard.Config{Path: filepath.Join(t.TempDir(), "privacy.json")}); err != nil {
		t.Fatalf("configure netguard: %v", err)
	}
	t.Cleanup(func() {
		_ = netguard.SetOffline(false)
		_ = netguard.Configure(netguard.Config{})
	})
}

func TestDownloaderOfflineGateDoesNotDialOrCreateAFile(t *testing.T) {
	configureToolchainPrivacyGuard(t)
	if err := netguard.SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	dir := t.TempDir()
	destination := filepath.Join(dir, "tool.zip")
	downloader := &HTTPDownloader{}

	err := downloader.Download(
		context.Background(),
		"https://github.com/example/tool/releases/download/v1/tool.zip",
		destination,
		nil,
	)
	if err == nil || !netguard.IsOffline(err) {
		t.Fatalf("expected NETWORK_OFFLINE, got %v", err)
	}
	if _, statErr := os.Stat(destination); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("offline mode must not create a file, got %v", statErr)
	}
	if entries := netguard.Entries(); len(entries) != 0 {
		t.Fatalf("a blocked request must not be recorded as egress: %#v", entries)
	}
}

type countingToolchainRunner struct {
	calls int
}

func (r *countingToolchainRunner) Run(_ context.Context, _ string, _ []string, _ []string) ([]byte, error) {
	r.calls++

	return nil, nil
}

func TestRegistryCommandOfflineBlocksBeforeTheProcessStarts(t *testing.T) {
	configureToolchainPrivacyGuard(t)
	if err := netguard.SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	runner := &countingToolchainRunner{}
	service := &Service{runner: runner}

	_, err := service.runRegistryCommand(context.Background(), pypiRegistryHost, "python", []string{"-m", "pip", "install", "yt-dlp"}, nil)
	if err == nil || !netguard.IsOffline(err) {
		t.Fatalf("expected NETWORK_OFFLINE, got %v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("offline mode must not spawn pip: calls=%d", runner.calls)
	}
}

func TestRegistryCommandRecordsAnAttributedSpawn(t *testing.T) {
	configureToolchainPrivacyGuard(t)

	runner := &countingToolchainRunner{}
	service := &Service{runner: runner}

	if _, err := service.runRegistryCommand(context.Background(), pypiRegistryHost, "python", []string{"-m", "pip", "install", "yt-dlp"}, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("calls = %d", runner.calls)
	}

	entries := netguard.Entries()
	if len(entries) != 1 || entries[0].Host != pypiRegistryHost || entries[0].Source != netguard.SourceChildProcess || entries[0].Bytes != 0 {
		t.Fatalf("entries = %#v", entries)
	}
}
