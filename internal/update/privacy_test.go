package update

import (
	"context"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/netguard"
)

func configureUpdatePrivacyGuard(t *testing.T) {
	t.Helper()

	if err := netguard.Configure(netguard.Config{Path: filepath.Join(t.TempDir(), "privacy.json")}); err != nil {
		t.Fatalf("configure netguard: %v", err)
	}
	t.Cleanup(func() {
		_ = netguard.SetOffline(false)
		_ = netguard.Configure(netguard.Config{})
	})
}

func TestProviderOfflineGateBlocksTheReleaseCheck(t *testing.T) {
	configureUpdatePrivacyGuard(t)
	if err := netguard.SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	provider, err := NewProvider(ProviderConfig{})
	if err != nil {
		t.Fatalf("provider: %v", err)
	}

	_, checkErr := provider.Check(context.Background(), "0.1.0")
	if checkErr == nil {
		t.Fatal("offline mode must block the release check")
	}
	if !netguard.IsOffline(checkErr) {
		t.Fatalf("expected the netguard offline error, got %v", checkErr)
	}
	if entries := netguard.Entries(); len(entries) != 0 {
		t.Fatalf("a blocked request must not be recorded as egress: %#v", entries)
	}
}
