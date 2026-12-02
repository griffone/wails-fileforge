package app

import (
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/netguard"
)

type fakeJobLister struct {
	jobs []models.JobResult
}

func (f fakeJobLister) ListJobs(int) models.JobListResponse {
	return models.JobListResponse{Success: true, Jobs: f.jobs}
}

func configurePrivacyGuard(t *testing.T) {
	t.Helper()

	if err := netguard.Configure(netguard.Config{Path: filepath.Join(t.TempDir(), "privacy.json")}); err != nil {
		t.Fatalf("configure netguard: %v", err)
	}
	t.Cleanup(func() {
		_ = netguard.SetOffline(false)
		_ = netguard.Configure(netguard.Config{})
	})
}

func TestPrivacyServiceStateAndQueuedDownloads(t *testing.T) {
	configurePrivacyGuard(t)

	lister := fakeJobLister{jobs: []models.JobResult{
		{ToolID: "tool.web.download", Status: jobs.StatusQueued},
		{ToolID: "tool.web.download", Status: jobs.StatusRunning},
		{ToolID: "tool.web.download", Status: jobs.StatusSuccess},
		{ToolID: "tool.files.checksum", Status: jobs.StatusRunning},
	}}
	service := NewPrivacyService(lister)

	state := service.GetPrivacyState()
	if state.Offline {
		t.Fatal("offline must start off")
	}
	if state.RetentionDays != netguard.DefaultRetentionDays {
		t.Fatalf("retention = %d", state.RetentionDays)
	}
	if len(state.Entries) != 0 {
		t.Fatalf("entries = %#v", state.Entries)
	}
	if state.QueuedDownloads != 2 {
		t.Fatalf("queuedDownloads = %d, want 2", state.QueuedDownloads)
	}

	next := service.SetOffline(true)
	if !next.Offline || !netguard.Offline() {
		t.Fatal("SetOffline did not enable the gate")
	}
	if next.QueuedDownloads != 2 {
		t.Fatalf("queuedDownloads = %d", next.QueuedDownloads)
	}

	service.SetOffline(false)
	if netguard.Offline() {
		t.Fatal("SetOffline(false) did not disable the gate")
	}
}

func TestPrivacyServiceClearKeepsOfflineMode(t *testing.T) {
	configurePrivacyGuard(t)
	service := NewPrivacyService(nil)
	service.SetOffline(true)

	state := service.ClearEgressLog()
	if !state.Offline {
		t.Fatal("clear must not disable Offline mode")
	}
	if len(state.Entries) != 0 {
		t.Fatalf("entries = %#v", state.Entries)
	}
}
