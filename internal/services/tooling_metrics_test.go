package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/metrics"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
)

func newMetricsTestService(t *testing.T) (*ToolingService, *metrics.Store) {
	t.Helper()

	service := newToolingService(registry.NewRegistry(), jobhistory.NewStore(""))
	store := metrics.NewStore(filepath.Join(t.TempDir(), "metrics.json"))
	service.SetMetrics(store)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = service.Shutdown(ctx)
	})

	return service, store
}

func metricsTestJob(jobID string, status string) models.JobResult {
	started := time.Date(2026, 3, 4, 10, 0, 0, 0, time.Local)

	return models.JobResult{
		JobID:     jobID,
		ToolID:    "tool.fake.metrics",
		Kind:      "tool",
		Status:    status,
		StartedAt: started.UnixMilli(),
		EndedAt:   started.Add(1200 * time.Millisecond).UnixMilli(),
		Items: []models.JobResultItem{{
			InputPath:  "/tmp/fileforge-metrics-input.png",
			OutputPath: "/tmp/fileforge-metrics-output.webp",
			Success:    true,
			Message:    "converted",
		}},
	}
}

func TestRecordTerminalJobFeedsMetricsExactlyOnce(t *testing.T) {
	service, store := newMetricsTestService(t)
	job := metricsTestJob("job_metric_once", models.JobStatusSuccess)

	service.recordTerminalJob(job)
	service.recordTerminalJob(job)

	snapshot := store.Snapshot()
	if snapshot.Lifetime.Jobs != 1 {
		t.Fatalf("jobs = %d, want exactly one record", snapshot.Lifetime.Jobs)
	}
	stat := snapshot.Days[0].Tools["tool.fake.metrics"]
	if stat == nil {
		t.Fatalf("tool stat missing: %+v", snapshot.Days[0].Tools)
	}
	if stat.SuccessJobs != 1 || stat.DurationMsSum != 1200 {
		t.Fatalf("unexpected tool stat: %+v", stat)
	}
}

func TestRecordTerminalJobSkipsNonTerminalSnapshots(t *testing.T) {
	for _, status := range []string{
		models.JobStatusQueued,
		models.JobStatusRunning,
		"",
	} {
		t.Run("status "+status, func(t *testing.T) {
			service, store := newMetricsTestService(t)

			service.recordTerminalJob(metricsTestJob("job_not_terminal", status))

			if snapshot := store.Snapshot(); snapshot.Lifetime.Jobs != 0 {
				t.Fatalf("non-terminal status %q produced a record: %+v", status, snapshot.Lifetime)
			}
		})
	}
}

func TestRecipeStepJobIsRecordedByMetricsButNotHistory(t *testing.T) {
	service, store := newMetricsTestService(t)
	job := metricsTestJob("job_recipe_step", models.JobStatusSuccess)
	job.Kind = jobs.KindRecipeStep

	service.recordTerminalJob(job)

	snapshot := store.Snapshot()
	if snapshot.Lifetime.Jobs != 1 {
		t.Fatalf("recipe step was not counted: %+v", snapshot.Lifetime)
	}
	if snapshot.Days[0].Kinds[jobs.KindRecipeStep] != 1 {
		t.Fatalf("job kind was not preserved: %+v", snapshot.Days[0].Kinds)
	}
	if entries := service.ListJobHistory(); len(entries) != 0 {
		t.Fatalf("recipe step leaked into the undo history: %+v", entries)
	}
}

func TestJobMetricFallsBackToTheErrorCode(t *testing.T) {
	service, store := newMetricsTestService(t)
	job := metricsTestJob("job_metric_failure", models.JobStatusFailed)
	job.Items = []models.JobResultItem{{
		InputPath: "/tmp/fileforge-metrics-input.pdf",
		Success:   false,
		Error:     &models.JobError{Code: "EXECUTION_FAILED", Message: "failed"},
	}}

	service.recordTerminalJob(job)

	snapshot := store.Snapshot()
	stat := snapshot.Days[0].Tools["tool.fake.metrics"]
	if stat == nil {
		t.Fatalf("tool stat missing: %+v", snapshot.Days[0].Tools)
	}
	if stat.FailureCodes["EXECUTION_FAILED"] != 1 {
		t.Fatalf("raw code map = %+v", stat.FailureCodes)
	}
	if stat.FailureFamilies[models.ErrorCodeExecIOTransient] != 1 {
		t.Fatalf("canonical family map = %+v", stat.FailureFamilies)
	}
}
