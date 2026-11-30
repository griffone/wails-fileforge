package app

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/metrics"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
)

// fakeInsightsStore is an in-memory metrics backend for the service tests.
type fakeInsightsStore struct {
	snapshot      metrics.Snapshot
	setEnabledErr error
	clearErr      error
	enabledCalls  []bool
	cleared       int
}

func (s *fakeInsightsStore) Snapshot() metrics.Snapshot { return s.snapshot }

func (s *fakeInsightsStore) SetEnabled(enabled bool) error {
	s.enabledCalls = append(s.enabledCalls, enabled)
	return s.setEnabledErr
}

func (s *fakeInsightsStore) Clear() error {
	s.cleared++
	return s.clearErr
}

// fakeInsightsTool registers a display name without a real execution engine.
type fakeInsightsTool struct {
	id   string
	name string
}

func (t fakeInsightsTool) ID() string         { return t.id }
func (t fakeInsightsTool) Capability() string { return t.id }
func (t fakeInsightsTool) Manifest() models.ToolManifest {
	return models.ToolManifest{ToolID: t.id, Name: t.name}
}
func (t fakeInsightsTool) RuntimeState(context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{}
}
func (t fakeInsightsTool) Validate(context.Context, models.JobRequest) *models.JobError {
	return nil
}

func insightsTestNow() time.Time {
	return time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local)
}

func insightsTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()

	reg := registry.NewRegistry()
	reg.SafeRegisterTool(fakeInsightsTool{id: "tool.pdf.merge", name: "Merge PDFs"})

	return reg
}

func insightsTestDay(date, toolID string, jobs, items, success int, input, output int64) metrics.Day {
	stat := &metrics.ToolStat{
		Jobs:         jobs,
		Items:        items,
		SuccessItems: success,
		FailedItems:  items - success,
		InputBytes:   input,
		OutputBytes:  output,
	}
	if items > 0 {
		stat.DurationBuckets[10] = jobs
	}

	return metrics.Day{
		Date:         date,
		Jobs:         jobs,
		Items:        items,
		SuccessItems: success,
		FailedItems:  items - success,
		InputBytes:   input,
		OutputBytes:  output,
		Tools:        map[string]*metrics.ToolStat{toolID: stat},
		FormatPairs:  map[string]int{},
		Kinds:        map[string]int{},
	}
}

func insightsTestSnapshot() metrics.Snapshot {
	yesterday := insightsTestDay("2026-11-29", "tool.pdf.merge", 1, 1, 1, 100, 400)
	today := insightsTestDay("2026-11-30", "tool.pdf.merge", 1, 1, 1, 100, 400)
	today.Tools["tool.unregistered"] = &metrics.ToolStat{
		Jobs:         1,
		Items:        2,
		SuccessItems: 2,
	}

	return metrics.Snapshot{
		Enabled: true,
		Since:   time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local).UnixMilli(),
		Days:    []metrics.Day{yesterday, today},
	}
}

func TestInsightsServiceGetInsightsMapsAndEnrichesNames(t *testing.T) {
	svc := newInsightsService(
		&fakeInsightsStore{snapshot: insightsTestSnapshot()},
		insightsTestRegistry(t),
		insightsTestNow,
		nil,
		"/tmp/metrics.json",
	)

	response := svc.GetInsights("7d")
	if !response.Success {
		t.Fatalf("GetInsights failed: %s", response.Message)
	}
	if response.Range != "7d" {
		t.Fatalf("range = %q, want 7d", response.Range)
	}
	if len(response.Daily) != 7 {
		t.Fatalf("daily points = %d, want 7", len(response.Daily))
	}
	if response.CoverageDays != 30 {
		t.Fatalf("coverage days = %d, want 30", response.CoverageDays)
	}
	if response.Streak != 2 || response.KPI.Streak != 2 {
		t.Fatalf("streak = %d/%d, want 2", response.Streak, response.KPI.Streak)
	}
	if response.Previous == nil || response.Delta == nil {
		t.Fatal("expected a previous window for a month of history")
	}

	names := map[string]string{}
	for _, row := range response.Tools {
		names[row.ToolID] = row.Name
	}
	if names["tool.pdf.merge"] != "Merge PDFs" {
		t.Fatalf("known tool name = %q, want Merge PDFs", names["tool.pdf.merge"])
	}
	if names["tool.unregistered"] != "tool.unregistered" {
		t.Fatalf("unknown tool name = %q, want the raw id", names["tool.unregistered"])
	}
}

func TestInsightsServiceRejectsInvalidInputs(t *testing.T) {
	svc := newInsightsService(
		&fakeInsightsStore{snapshot: insightsTestSnapshot()},
		insightsTestRegistry(t),
		insightsTestNow,
		func(string, string, string, string) (string, error) { return "", nil },
		"/tmp/metrics.json",
	)

	if response := svc.GetInsights("1y"); response.Success || response.Message == "" {
		t.Fatalf("invalid range response = %+v", response)
	}
	if response := svc.GetRecap("week"); response.Success || response.Message == "" {
		t.Fatalf("invalid period response = %+v", response)
	}
	if response := svc.ExportInsights("7d", "xml"); response.Success || response.Message == "" {
		t.Fatalf("invalid format response = %+v", response)
	}
}

func TestInsightsServiceGetRecapEnrichesTopTool(t *testing.T) {
	svc := newInsightsService(
		&fakeInsightsStore{snapshot: insightsTestSnapshot()},
		insightsTestRegistry(t),
		insightsTestNow,
		nil,
		"/tmp/metrics.json",
	)

	response := svc.GetRecap("month")
	if !response.Success {
		t.Fatalf("GetRecap failed: %s", response.Message)
	}
	if response.Period != "month" {
		t.Fatalf("period = %q, want month", response.Period)
	}
	if response.TopTool != "Merge PDFs" {
		t.Fatalf("top tool = %q, want the enriched name", response.TopTool)
	}
	if response.Files != 2 || response.TopToolItems != 2 {
		t.Fatalf("recap counters = %+v", response)
	}
}

func TestInsightsServiceSettingsAndToggle(t *testing.T) {
	store := &fakeInsightsStore{snapshot: insightsTestSnapshot()}
	svc := newInsightsService(store, nil, insightsTestNow, nil, "/tmp/metrics.json")

	settings := svc.GetSettings()
	if !settings.Success || !settings.Enabled || settings.Path != "/tmp/metrics.json" {
		t.Fatalf("settings = %+v", settings)
	}
	if settings.Days != 2 || settings.Since != insightsTestSnapshot().Since {
		t.Fatalf("settings coverage = %+v", settings)
	}

	if response := svc.SetEnabled(true); !response.Success {
		t.Fatalf("SetEnabled failed: %s", response.Message)
	}
	if len(store.enabledCalls) != 1 || !store.enabledCalls[0] {
		t.Fatalf("enabled calls = %+v, want one true call", store.enabledCalls)
	}
	if response := svc.ClearData(); !response.Success || store.cleared != 1 {
		t.Fatalf("ClearData response = %+v, cleared = %d", response, store.cleared)
	}

	store.setEnabledErr = errors.New("disk full")
	if response := svc.SetEnabled(false); response.Success || response.Message == "" {
		t.Fatalf("SetEnabled error response = %+v", response)
	}
	store.clearErr = errors.New("disk full")
	if response := svc.ClearData(); response.Success || response.Message == "" {
		t.Fatalf("ClearData error response = %+v", response)
	}
}

func TestInsightsServiceExportJSONAndCSV(t *testing.T) {
	dir := t.TempDir()
	target := ""
	var gotDefault, gotDisplay, gotPattern string
	save := func(_ string, defaultName, displayName, pattern string) (string, error) {
		gotDefault = defaultName
		gotDisplay = displayName
		gotPattern = pattern
		return target, nil
	}
	svc := newInsightsService(
		&fakeInsightsStore{snapshot: insightsTestSnapshot()},
		insightsTestRegistry(t),
		insightsTestNow,
		save,
		"/tmp/metrics.json",
	)

	t.Run("json", func(t *testing.T) {
		target = filepath.Join(dir, "insights.json")
		response := svc.ExportInsights("7d", "json")
		if !response.Success || !strings.Contains(response.Message, target) {
			t.Fatalf("export response = %+v", response)
		}
		if gotDefault != "fileforge-insights-7d.json" || gotDisplay != "JSON files" || gotPattern != "*.json" {
			t.Fatalf("dialog args = %q/%q/%q", gotDefault, gotDisplay, gotPattern)
		}

		content, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("read export: %v", err)
		}
		decoded := models.InsightsResponse{}
		if err := json.Unmarshal(content, &decoded); err != nil {
			t.Fatalf("decode export: %v", err)
		}
		if !decoded.Success || decoded.Range != "7d" || len(decoded.Tools) != 2 {
			t.Fatalf("exported payload = %+v", decoded)
		}
	})

	t.Run("csv", func(t *testing.T) {
		target = filepath.Join(dir, "insights.csv")
		response := svc.ExportInsights("7d", "csv")
		if !response.Success || !strings.Contains(response.Message, target) {
			t.Fatalf("export response = %+v", response)
		}
		if gotDefault != "fileforge-insights-7d.csv" || gotDisplay != "CSV files" || gotPattern != "*.csv" {
			t.Fatalf("dialog args = %q/%q/%q", gotDefault, gotDisplay, gotPattern)
		}

		content, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("read export: %v", err)
		}
		records, err := csv.NewReader(strings.NewReader(string(content))).ReadAll()
		if err != nil {
			t.Fatalf("decode csv: %v", err)
		}
		wantHeader := []string{
			"tool", "name", "jobs", "items", "success", "failed", "successRate",
			"p50ms", "p95ms", "mbps", "inputBytes", "outputBytes", "netBytes",
			"timeSavedMinutes",
		}
		if strings.Join(records[0], ",") != strings.Join(wantHeader, ",") {
			t.Fatalf("header = %v, want %v", records[0], wantHeader)
		}
		if len(records) != 3 {
			t.Fatalf("csv rows = %d, want header + 2 tools", len(records))
		}
		foundName := false
		for _, record := range records[1:] {
			if record[0] == "tool.pdf.merge" && record[1] == "Merge PDFs" {
				foundName = true
			}
		}
		if !foundName {
			t.Fatalf("enriched tool row missing from csv: %v", records)
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		target = ""
		if response := svc.ExportInsights("7d", "json"); response.Success {
			t.Fatalf("cancelled export reported success: %+v", response)
		}
	})
}

func TestInsightsServiceSaveRecapImage(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "recap.png")
	var gotDefault, gotPattern string
	save := func(_ string, defaultName, _ string, pattern string) (string, error) {
		gotDefault = defaultName
		gotPattern = pattern
		return target, nil
	}
	svc := newInsightsService(nil, nil, insightsTestNow, save, "/tmp/metrics.json")

	png := append(append([]byte{}, pngSignature...), []byte("pixels")...)
	encoded := base64.StdEncoding.EncodeToString(png)

	response := svc.SaveRecapImage(encoded, "weekly recap")
	if !response.Success {
		t.Fatalf("SaveRecapImage failed: %s", response.Message)
	}
	if gotDefault != "weekly recap.png" || gotPattern != "*.png" {
		t.Fatalf("dialog args = %q/%q", gotDefault, gotPattern)
	}
	written, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read image: %v", err)
	}
	if string(written) != string(png) {
		t.Fatalf("written image differs from the decoded payload")
	}

	if response := svc.SaveRecapImage("data:image/png;base64,"+encoded, ""); !response.Success {
		t.Fatalf("data URL image failed: %s", response.Message)
	}
	if gotDefault != "fileforge-recap.png" {
		t.Fatalf("default image name = %q", gotDefault)
	}
}

func TestInsightsServiceSaveRecapImageRejectsInvalidData(t *testing.T) {
	svc := newInsightsService(nil, nil, insightsTestNow, func(string, string, string, string) (string, error) {
		t.Fatal("save dialog must not open for invalid data")
		return "", nil
	}, "/tmp/metrics.json")

	cases := []struct {
		name string
		data string
	}{
		{name: "empty", data: "   "},
		{name: "invalid base64", data: "not base64!!"},
		{name: "not a png", data: base64.StdEncoding.EncodeToString([]byte("hello"))},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			response := svc.SaveRecapImage(tt.data, "recap")
			if response.Success || response.Message == "" {
				t.Fatalf("response = %+v, want a clear failure", response)
			}
		})
	}
}

func TestInsightsServiceTimeSavedMethodologyEnrichesNames(t *testing.T) {
	svc := newInsightsService(nil, insightsTestRegistry(t), insightsTestNow, nil, "/tmp/metrics.json")

	response := svc.GetTimeSavedMethodology()
	if !response.Success || response.Message == "" {
		t.Fatalf("methodology response = %+v", response)
	}
	if len(response.Rows) == 0 {
		t.Fatal("expected the documented baseline table to yield rows")
	}

	byTool := make(map[string]models.TimeSavedMethodologyRow, len(response.Rows))
	for _, row := range response.Rows {
		if row.ToolID == "" || row.ManualEquivalent == "" || row.MinutesPerItem <= 0 {
			t.Fatalf("incomplete methodology row: %+v", row)
		}
		byTool[row.ToolID] = row
	}

	registered, ok := byTool["tool.pdf.merge"]
	if !ok {
		t.Fatal("registered tool missing from the methodology")
	}
	if registered.Name != "Merge PDFs" {
		t.Fatalf("registered name = %q, want Merge PDFs", registered.Name)
	}
	if registered.MinutesPerItem != 2 {
		t.Fatalf("registered minutes = %v, want 2", registered.MinutesPerItem)
	}

	// A documented tool that is not registered falls back to its raw tool id.
	unregistered, ok := byTool["tool.audio.convert"]
	if !ok {
		t.Fatal("unregistered documented tool missing from the methodology")
	}
	if unregistered.Name != "tool.audio.convert" {
		t.Fatalf("unregistered name = %q, want the raw tool id", unregistered.Name)
	}
}
