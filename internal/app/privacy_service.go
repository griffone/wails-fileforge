package app

import (
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/netguard"
)

// PrivacyService exposes the local egress log and the Offline mode toggle.
// It performs no network I/O of its own.
type PrivacyService struct {
	tooling jobLister
}

// jobLister is the small slice of the tooling service the privacy snapshot
// needs. Keeping it narrow keeps this service testable without an engine.
type jobLister interface {
	ListJobs(limit int) models.JobListResponse
}

// NewPrivacyService builds the Settings → Privacy service.
func NewPrivacyService(tooling jobLister) *PrivacyService {
	return &PrivacyService{tooling: tooling}
}

// GetPrivacyState returns the current toggle, retention window, egress log and
// the number of downloads that Offline mode would block.
func (s *PrivacyService) GetPrivacyState() models.PrivacyState {
	return netguard.Snapshot(s.queuedDownloads())
}

// SetOffline enables or disables Offline mode and returns the new state.
func (s *PrivacyService) SetOffline(enabled bool) models.PrivacyState {
	_ = netguard.SetOffline(enabled)

	return netguard.Snapshot(s.queuedDownloads())
}

// ClearEgressLog empties the local log without changing Offline mode.
func (s *PrivacyService) ClearEgressLog() models.PrivacyState {
	_ = netguard.Clear()

	return netguard.Snapshot(s.queuedDownloads())
}

// queuedDownloads counts link downloads that would be blocked if Offline mode
// were enabled now. The frontend uses it to ask for confirmation.
func (s *PrivacyService) queuedDownloads() int {
	if s.tooling == nil {
		return 0
	}

	results := s.tooling.ListJobs(500).Jobs
	queued := 0
	for _, job := range results {
		if job.ToolID != "tool.web.download" {
			continue
		}
		if job.Status == jobs.StatusQueued || job.Status == jobs.StatusRunning {
			queued++
		}
	}

	return queued
}
