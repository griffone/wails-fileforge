package metrics

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

func testClock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

func testMetric(jobID, toolID, status string, started time.Time, duration time.Duration) models.JobMetric {
	return models.JobMetric{
		JobID:     jobID,
		ToolID:    toolID,
		Kind:      "tool",
		Status:    status,
		StartedAt: started.UnixMilli(),
		EndedAt:   started.Add(duration).UnixMilli(),
		Items:     []models.JobMetricItem{{Success: true}},
	}
}

func readMetricsFile(t *testing.T, path string) map[string]any {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read metrics file: %v", err)
	}
	decoded := map[string]any{}
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("decode metrics file: %v", err)
	}

	return decoded
}

func TestMissingFileStartsCleanWithoutCreatingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fileforge", "metrics.json")

	store := NewStore(path)
	snapshot := store.Snapshot()

	if !snapshot.Enabled {
		t.Fatal("expected a fresh store to be enabled")
	}
	if snapshot.Days == nil || len(snapshot.Days) != 0 {
		t.Fatalf("expected empty non-nil days, got %#v", snapshot.Days)
	}
	if snapshot.Lifetime.Jobs != 0 || snapshot.Since != 0 {
		t.Fatalf("expected zero lifetime and since, got %+v", snapshot)
	}
	if fsx.Exists(path) {
		t.Fatalf("loading a missing file must not create it")
	}
}

func TestEmptyFileStartsCleanWithoutQuarantine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "metrics.json")
	if err := os.WriteFile(path, []byte("   \n"), 0o644); err != nil {
		t.Fatalf("write empty metrics file: %v", err)
	}

	store := NewStore(path)

	if snapshot := store.Snapshot(); len(snapshot.Days) != 0 || snapshot.Lifetime.Jobs != 0 {
		t.Fatalf("expected a clean store, got %+v", snapshot)
	}
	if fsx.Exists(path + ".corrupt") {
		t.Fatal("an empty file is not malformed and must not be quarantined")
	}
}

func TestMalformedFileIsQuarantinedAndPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "metrics.json")
	malformed := []byte(`{"version":1,"days":[`)
	if err := os.WriteFile(path, malformed, 0o644); err != nil {
		t.Fatalf("write malformed metrics file: %v", err)
	}

	store := NewStore(path)
	if snapshot := store.Snapshot(); snapshot.Lifetime.Jobs != 0 || len(snapshot.Days) != 0 {
		t.Fatalf("expected a clean store after a malformed file, got %+v", snapshot)
	}

	corruptPath := path + ".corrupt"
	content, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatalf("expected the malformed file at %s: %v", corruptPath, err)
	}
	if !reflect.DeepEqual(content, malformed) {
		t.Fatalf("quarantined content changed: %s", content)
	}
	if fsx.Exists(path) {
		t.Fatal("the malformed original must be moved aside, not left in place")
	}

	// A later successful write recreates a healthy file.
	at := time.Date(2026, 3, 4, 10, 0, 0, 0, time.Local)
	if err := store.Record(testMetric("job_after_corrupt", "tool.pdf.merge", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record after quarantine: %v", err)
	}
	reloaded := NewStore(path)
	if got := reloaded.Snapshot().Lifetime.Jobs; got != 1 {
		t.Fatalf("reloaded jobs = %d, want 1", got)
	}
}

func TestUnsupportedVersionIsPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "metrics.json")
	future := []byte(`{"version":99,"days":[]}`)
	if err := os.WriteFile(path, future, 0o644); err != nil {
		t.Fatalf("write future metrics file: %v", err)
	}

	NewStore(path)

	if content, err := os.ReadFile(path + ".corrupt"); err != nil || !reflect.DeepEqual(content, future) {
		t.Fatalf("future-version file was not preserved: content=%q err=%v", content, err)
	}
}

func TestRoundTripPersistenceAndCrossReloadIdempotency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fileforge", "metrics.json")
	at := time.Date(2026, 3, 4, 10, 30, 0, 0, time.Local)
	store := newStoreWithClock(path, testClock(at))

	metric := models.JobMetric{
		JobID:     "job_1",
		ToolID:    "tool.image.compress",
		Kind:      "tool",
		Status:    models.JobStatusSuccess,
		StartedAt: at.UnixMilli(),
		EndedAt:   at.Add(1500 * time.Millisecond).UnixMilli(),
		Items: []models.JobMetricItem{{
			InputPath:  filepath.Join(dir, "input.png"),
			OutputPath: filepath.Join(dir, "output.webp"),
			Success:    true,
		}},
	}
	if err := store.Record(metric); err != nil {
		t.Fatalf("record metric: %v", err)
	}

	snapshot := store.Snapshot()
	if snapshot.Since != at.UnixMilli() {
		t.Fatalf("since = %d, want %d", snapshot.Since, at.UnixMilli())
	}
	if snapshot.Lifetime.Jobs != 1 || snapshot.Lifetime.SuccessJobs != 1 {
		t.Fatalf("unexpected lifetime counters: %+v", snapshot.Lifetime)
	}
	if len(snapshot.Days) != 1 || snapshot.Days[0].Date != "2026-03-04" {
		t.Fatalf("unexpected days: %+v", snapshot.Days)
	}
	if pairCount := snapshot.Days[0].FormatPairs["png>webp"]; pairCount != 1 {
		t.Fatalf("format pair png>webp = %d, want 1", pairCount)
	}

	raw := readMetricsFile(t, path)
	if version, ok := raw["version"].(float64); !ok || int(version) != currentVersion {
		t.Fatalf("persisted version = %v, want %d", raw["version"], currentVersion)
	}

	reloaded := newStoreWithClock(path, testClock(at.Add(time.Hour)))
	reloadedSnapshot := reloaded.Snapshot()
	if !reflect.DeepEqual(snapshot, reloadedSnapshot) {
		t.Fatalf("round trip changed the snapshot:\nfirst:  %+v\nsecond: %+v", snapshot, reloadedSnapshot)
	}

	// The idempotency ring is persisted, so a reloaded store ignores the same
	// job id even though this process never saw the record.
	if err := reloaded.Record(metric); err != nil {
		t.Fatalf("record duplicate after reload: %v", err)
	}
	if jobs := reloaded.Snapshot().Lifetime.Jobs; jobs != 1 {
		t.Fatalf("duplicate record after reload counted %d jobs, want 1", jobs)
	}
}

func TestRecordIsIdempotentPerJobID(t *testing.T) {
	store := newStoreWithClock("", testClock(time.Date(2026, 3, 4, 9, 0, 0, 0, time.Local)))
	metric := testMetric("job_same", "tool.pdf.merge", models.JobStatusSuccess, time.Date(2026, 3, 4, 9, 0, 0, 0, time.Local), time.Second)

	if err := store.Record(metric); err != nil {
		t.Fatalf("first record: %v", err)
	}
	if err := store.Record(metric); err != nil {
		t.Fatalf("second record: %v", err)
	}

	snapshot := store.Snapshot()
	if snapshot.Lifetime.Jobs != 1 {
		t.Fatalf("jobs = %d, want 1", snapshot.Lifetime.Jobs)
	}
	if snapshot.Days[0].Tools["tool.pdf.merge"].Jobs != 1 {
		t.Fatalf("tool jobs = %d, want 1", snapshot.Days[0].Tools["tool.pdf.merge"].Jobs)
	}
}

func TestLocalDayAndHourBucketing(t *testing.T) {
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local)
	store := newStoreWithClock("", testClock(now))

	beforeMidnight := time.Date(2026, 3, 4, 23, 30, 0, 0, time.Local)
	afterMidnight := time.Date(2026, 3, 5, 0, 15, 0, 0, time.Local)
	morning := time.Date(2026, 3, 4, 9, 5, 0, 0, time.Local)

	if err := store.Record(testMetric("job_1", "tool.a", models.JobStatusSuccess, beforeMidnight, 40*time.Minute)); err != nil {
		t.Fatalf("record before midnight: %v", err)
	}
	if err := store.Record(testMetric("job_2", "tool.a", models.JobStatusSuccess, afterMidnight, time.Second)); err != nil {
		t.Fatalf("record after midnight: %v", err)
	}
	if err := store.Record(testMetric("job_3", "tool.a", models.JobStatusSuccess, morning, time.Second)); err != nil {
		t.Fatalf("record morning: %v", err)
	}

	snapshot := store.Snapshot()
	if len(snapshot.Days) != 2 {
		t.Fatalf("days = %d, want 2: %+v", len(snapshot.Days), snapshot.Days)
	}
	if snapshot.Days[0].Date != "2026-03-04" || snapshot.Days[1].Date != "2026-03-05" {
		t.Fatalf("days not ascending by local date: %+v", snapshot.Days)
	}
	// A job that crosses midnight still belongs to the day and hour it started.
	if snapshot.Days[0].Jobs != 2 {
		t.Fatalf("first day jobs = %d, want 2", snapshot.Days[0].Jobs)
	}
	if snapshot.Days[0].Hours[23] != 1 || snapshot.Days[0].Hours[9] != 1 {
		t.Fatalf("first day hours = %v", snapshot.Days[0].Hours)
	}
	if snapshot.Days[1].Jobs != 1 || snapshot.Days[1].Hours[0] != 1 {
		t.Fatalf("second day = %+v", snapshot.Days[1])
	}
}

func TestRetentionDropsOldDaysButLifetimeKeepsGrowing(t *testing.T) {
	start := time.Date(2025, 1, 1, 12, 0, 0, 0, time.Local)
	current := start
	store := newStoreWithClock("", func() time.Time { return current })

	for offset := 0; offset <= maxRetainedDays; offset++ {
		current = start.AddDate(0, 0, offset)
		if err := store.Record(testMetric(
			"job_"+current.Format(dayLayout),
			"tool.a",
			models.JobStatusSuccess,
			current,
			time.Second,
		)); err != nil {
			t.Fatalf("record day %d: %v", offset, err)
		}
	}

	snapshot := store.Snapshot()
	if len(snapshot.Days) != maxRetainedDays {
		t.Fatalf("retained days = %d, want %d", len(snapshot.Days), maxRetainedDays)
	}
	oldest := start.AddDate(0, 0, 1).Format(dayLayout)
	if snapshot.Days[0].Date != oldest {
		t.Fatalf("oldest retained day = %s, want %s", snapshot.Days[0].Date, oldest)
	}
	if snapshot.Lifetime.Jobs != maxRetainedDays+1 {
		t.Fatalf("lifetime jobs = %d, want %d", snapshot.Lifetime.Jobs, maxRetainedDays+1)
	}
	if snapshot.Since != start.UnixMilli() {
		t.Fatalf("since = %d, want the first record time %d", snapshot.Since, start.UnixMilli())
	}
}

func TestPartialSuccessCountsAndFailureFamilies(t *testing.T) {
	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock("", testClock(at))

	partial := models.JobMetric{
		JobID:     "job_partial",
		ToolID:    "tool.pdf.merge",
		Kind:      "tool",
		Status:    models.JobStatusPartialSuccess,
		StartedAt: at.UnixMilli(),
		EndedAt:   at.Add(2 * time.Second).UnixMilli(),
		Items: []models.JobMetricItem{
			{InputPath: "a.pdf", OutputPath: "a_out.pdf", Success: true},
			{InputPath: "b.pdf", Success: false, DetailCode: "PDF_MERGE_PAGE_RANGE_INVALID"},
		},
	}
	if err := store.Record(partial); err != nil {
		t.Fatalf("record partial: %v", err)
	}

	cancelled := models.JobMetric{
		JobID:     "job_cancelled",
		ToolID:    "tool.pdf.merge",
		Kind:      "tool",
		Status:    models.JobStatusCancelled,
		StartedAt: at.UnixMilli(),
		EndedAt:   at.Add(time.Second).UnixMilli(),
		Items: []models.JobMetricItem{
			{InputPath: "c.pdf", Success: false, DetailCode: "PDF_IMAGES_CANCELLED"},
		},
	}
	if err := store.Record(cancelled); err != nil {
		t.Fatalf("record cancelled: %v", err)
	}

	snapshot := store.Snapshot()
	day := snapshot.Days[0]
	stat := day.Tools["tool.pdf.merge"]
	if stat == nil {
		t.Fatalf("missing tool stat: %+v", day.Tools)
	}

	if day.Jobs != 2 || stat.Jobs != 2 || snapshot.Lifetime.Jobs != 2 {
		t.Fatalf("job counters: day=%+v stat=%+v lifetime=%+v", day, stat, snapshot.Lifetime)
	}
	if stat.FailedJobs != 1 || stat.CancelledJobs != 1 || stat.SuccessJobs != 0 {
		t.Fatalf("status counters = %+v", stat)
	}
	if day.Items != 3 || day.SuccessItems != 1 || day.FailedItems != 1 || day.CancelledItems != 1 {
		t.Fatalf("day item counters = %+v", day)
	}
	if stat.Items != 3 || stat.SuccessItems != 1 || stat.FailedItems != 2 {
		t.Fatalf("tool item counters = %+v", stat)
	}

	validation := models.ErrorCodeValidationInvalidInput
	if stat.FailureFamilies[validation] != 1 {
		t.Fatalf("expected the canonical validation family, got %+v", stat.FailureFamilies)
	}
	if stat.FailureFamilies["PDF_MERGE_PAGE_RANGE_INVALID"] != 0 {
		t.Fatalf("the raw code must not leak into the family map: %+v", stat.FailureFamilies)
	}
	if stat.FailureCodes["PDF_MERGE_PAGE_RANGE_INVALID"] != 1 {
		t.Fatalf("raw failure code map = %+v", stat.FailureCodes)
	}
	if stat.FailureFamilies[models.ErrorCodeCancelledByUser] != 1 {
		t.Fatalf("cancelled family = %+v", stat.FailureFamilies)
	}
	if stat.FailureCodes["PDF_IMAGES_CANCELLED"] != 1 {
		t.Fatalf("raw cancelled code map = %+v", stat.FailureCodes)
	}
	if snapshot.Lifetime.FailureFamilies[validation] != 1 {
		t.Fatalf("lifetime family map = %+v", snapshot.Lifetime.FailureFamilies)
	}
}

func TestBytesAreBestEffortAndMissingFilesCountAsZero(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.png")
	output := filepath.Join(dir, "output.webp")
	if err := os.WriteFile(input, []byte("12345"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if err := os.WriteFile(output, []byte("abcdef"), 0o644); err != nil {
		t.Fatalf("write output: %v", err)
	}
	missing := filepath.Join(dir, "missing")

	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock("", testClock(at))
	metric := models.JobMetric{
		JobID:     "job_bytes",
		ToolID:    "tool.image.compress",
		Status:    models.JobStatusSuccess,
		StartedAt: at.UnixMilli(),
		EndedAt:   at.Add(time.Second).UnixMilli(),
		Items: []models.JobMetricItem{{
			InputPath:  input,
			OutputPath: output,
			Outputs:    []string{output, missing},
			Success:    true,
		}},
	}
	if err := store.Record(metric); err != nil {
		t.Fatalf("record metric with a missing file: %v", err)
	}

	snapshot := store.Snapshot()
	stat := snapshot.Days[0].Tools["tool.image.compress"]
	if stat.InputBytes != 5 || stat.OutputBytes != 6 {
		t.Fatalf("byte counters = %+v", stat)
	}
	if snapshot.Days[0].InputBytes != 5 || snapshot.Days[0].OutputBytes != 6 {
		t.Fatalf("day byte counters = %+v", snapshot.Days[0])
	}
	if snapshot.Lifetime.InputBytes != 5 || snapshot.Lifetime.OutputBytes != 6 {
		t.Fatalf("lifetime byte counters = %+v", snapshot.Lifetime)
	}
	if stat.FormatPairs["png>webp"] != 1 {
		t.Fatalf("format pairs = %+v", stat.FormatPairs)
	}
}

func TestDisabledStoreKeepsDataAndClearKeepsEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fileforge", "metrics.json")
	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock(path, testClock(at))

	if err := store.Record(testMetric("job_1", "tool.a", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record first: %v", err)
	}
	if err := store.SetEnabled(false); err != nil {
		t.Fatalf("disable store: %v", err)
	}
	if err := store.Record(testMetric("job_2", "tool.a", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record disabled: %v", err)
	}

	snapshot := store.Snapshot()
	if snapshot.Enabled {
		t.Fatal("expected the store to be disabled")
	}
	if snapshot.Lifetime.Jobs != 1 {
		t.Fatalf("disabled store changed data: %+v", snapshot.Lifetime)
	}

	reloaded := NewStore(path)
	if reloaded.Enabled() {
		t.Fatal("expected the disabled flag to survive a reload")
	}
	if err := reloaded.Record(testMetric("job_3", "tool.a", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record reloaded disabled store: %v", err)
	}
	if reloaded.Snapshot().Lifetime.Jobs != 1 {
		t.Fatal("a reloaded disabled store must still ignore records")
	}

	if err := reloaded.SetEnabled(true); err != nil {
		t.Fatalf("enable store: %v", err)
	}
	if err := reloaded.Clear(); err != nil {
		t.Fatalf("clear store: %v", err)
	}

	cleared := reloaded.Snapshot()
	if !cleared.Enabled {
		t.Fatal("clear must keep the enabled flag")
	}
	if cleared.Lifetime.Jobs != 0 || cleared.Lifetime.Items != 0 || len(cleared.Days) != 0 || cleared.Since != 0 {
		t.Fatalf("clear left data behind: %+v", cleared)
	}

	final := NewStore(path)
	finalSnapshot := final.Snapshot()
	if !finalSnapshot.Enabled {
		t.Fatal("the enabled flag was not persisted")
	}
	if finalSnapshot.Lifetime.Jobs != 0 || len(finalSnapshot.Days) != 0 {
		t.Fatalf("cleared data came back after reload: %+v", finalSnapshot)
	}
	raw := readMetricsFile(t, path)
	if int(raw["version"].(float64)) != currentVersion {
		t.Fatalf("clear changed the version: %v", raw["version"])
	}
}

func TestShutdownFlushesAndStopsRecording(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics", "metrics.json")
	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock(path, testClock(at))

	if err := store.Record(testMetric("job_1", "tool.a", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record first: %v", err)
	}
	if err := store.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if err := store.Record(testMetric("job_2", "tool.a", models.JobStatusSuccess, at, time.Second)); err != nil {
		t.Fatalf("record after shutdown: %v", err)
	}

	reloaded := NewStore(path)
	if jobs := reloaded.Snapshot().Lifetime.Jobs; jobs != 1 {
		t.Fatalf("reloaded jobs = %d, want 1", jobs)
	}
}

func TestDurationBucketsUseLog2Boundaries(t *testing.T) {
	cases := []struct {
		ms   int64
		want int
	}{
		{ms: 0, want: 0},
		{ms: 1, want: 1},
		{ms: 2, want: 2},
		{ms: 3, want: 2},
		{ms: 4, want: 3},
		{ms: 1023, want: 10},
		{ms: 1024, want: 11},
		{ms: 1 << 22, want: 23},
		{ms: 1 << 23, want: 23},
		{ms: 1 << 30, want: 23},
	}
	for _, tc := range cases {
		if got := durationBucket(tc.ms); got != tc.want {
			t.Errorf("durationBucket(%d) = %d, want %d", tc.ms, got, tc.want)
		}
	}

	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock("", testClock(at))
	if err := store.Record(testMetric("job_1", "tool.a", models.JobStatusSuccess, at, 3*time.Millisecond)); err != nil {
		t.Fatalf("record: %v", err)
	}
	snapshot := store.Snapshot()
	if snapshot.Lifetime.DurationBuckets[2] != 1 {
		t.Fatalf("lifetime buckets = %v, want one count in bucket 2", snapshot.Lifetime.DurationBuckets)
	}
	if snapshot.Days[0].Tools["tool.a"].DurationBuckets[2] != 1 {
		t.Fatalf("tool buckets = %v", snapshot.Days[0].Tools["tool.a"].DurationBuckets)
	}
}

func TestPercentileReturnsBucketUpperBound(t *testing.T) {
	cases := []struct {
		name    string
		buckets [24]int
		total   int
		p       float64
		want    float64
	}{
		{name: "empty", total: 0, p: 0.5, want: 0},
		{name: "all under one ms", buckets: [24]int{0: 10}, total: 10, p: 0.5, want: 1},
		{name: "median in one to two ms", buckets: [24]int{0: 1, 1: 5, 2: 4}, total: 10, p: 0.5, want: 2},
		{name: "seventy percent in two to four ms", buckets: [24]int{0: 1, 1: 5, 2: 4}, total: 10, p: 0.7, want: 4},
		{name: "p zero uses the first bucket", buckets: [24]int{0: 3}, total: 3, p: 0, want: 1},
		{name: "p one uses the last occupied bucket", buckets: [24]int{0: 1, 1: 1, 2: 1}, total: 3, p: 1, want: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Percentile(tc.buckets, tc.total, tc.p); got != tc.want {
				t.Fatalf("Percentile() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFormatPairsAreCapped(t *testing.T) {
	at := time.Date(2026, 3, 4, 11, 0, 0, 0, time.Local)
	store := newStoreWithClock("", testClock(at))

	for index := 0; index < maxFormatPairs+22; index++ {
		suffix := strconv.Itoa(index)
		metric := models.JobMetric{
			JobID:     "job_" + suffix,
			ToolID:    "tool.a",
			Status:    models.JobStatusSuccess,
			StartedAt: at.UnixMilli(),
			EndedAt:   at.Add(time.Second).UnixMilli(),
			Items: []models.JobMetricItem{{
				InputPath:  "input.ext" + suffix,
				OutputPath: "output.ext" + suffix,
				Success:    true,
			}},
		}
		if err := store.Record(metric); err != nil {
			t.Fatalf("record %d: %v", index, err)
		}
	}

	snapshot := store.Snapshot()
	if got := len(snapshot.Days[0].FormatPairs); got > maxFormatPairs {
		t.Fatalf("day format pairs = %d, want <= %d", got, maxFormatPairs)
	}
	if got := len(snapshot.Days[0].Tools["tool.a"].FormatPairs); got > maxFormatPairs {
		t.Fatalf("tool format pairs = %d, want <= %d", got, maxFormatPairs)
	}
}

// TestPersistedFileContainsNoPathsOrFileNames is the privacy guarantee the
// Insights docs make: the aggregate may keep counters, extensions, static tool
// ids and canonical detail codes, but never an input/output path, a file name
// or any file content. The metric below carries sentinels in every field a
// caller could fill; only the path and file-name sentinels must be absent.
func TestPersistedFileContainsNoPathsOrFileNames(t *testing.T) {
	const (
		dirSentinel  = "sentinel-dir-9f3a"
		inSentinel   = "sentinel-input-9f3a"
		outSentinel  = "sentinel-output-9f3a"
		toolSentinel = "tool.sentinel-9f3a"
		codeSentinel = "SENTINEL_CODE_9F3A"
	)

	dir := t.TempDir()
	path := filepath.Join(dir, "metrics.json")
	inputDir := filepath.Join(dir, dirSentinel)
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatalf("create sentinel input directory: %v", err)
	}
	inputPath := filepath.Join(inputDir, inSentinel+".png")
	outputPath := filepath.Join(inputDir, outSentinel+".webp")

	// Real files make the store's best-effort size measurement run; the names
	// themselves must still never reach the persisted aggregate.
	if err := os.WriteFile(inputPath, []byte("private input bytes"), 0o644); err != nil {
		t.Fatalf("write input file: %v", err)
	}
	if err := os.WriteFile(outputPath, []byte("private output bytes"), 0o644); err != nil {
		t.Fatalf("write output file: %v", err)
	}

	at := time.Date(2026, 3, 4, 15, 0, 0, 0, time.Local)
	store := newStoreWithClock(path, testClock(at))
	metric := models.JobMetric{
		JobID:     "job_privacy",
		ToolID:    toolSentinel,
		Kind:      "tool",
		Status:    models.JobStatusFailed,
		StartedAt: at.UnixMilli(),
		EndedAt:   at.Add(2 * time.Second).UnixMilli(),
		Items: []models.JobMetricItem{{
			InputPath:  inputPath,
			OutputPath: outputPath,
			Outputs:    []string{outputPath},
			Success:    false,
			DetailCode: codeSentinel,
		}},
	}
	if err := store.Record(metric); err != nil {
		t.Fatalf("record metric: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read metrics file: %v", err)
	}
	for _, sentinel := range []string{dirSentinel, inSentinel, outSentinel} {
		if bytes.Contains(content, []byte(sentinel)) {
			t.Fatalf("persisted metrics leaked %q:\n%s", sentinel, content)
		}
	}

	// The expected aggregate is still there: counters, the extension pair and
	// the bounded detail code, which is a stable identifier and not a message.
	reloaded := NewStore(path).Snapshot()
	if reloaded.Lifetime.Jobs != 1 || reloaded.Lifetime.Items != 1 || reloaded.Lifetime.FailedItems != 1 {
		t.Fatalf("lifetime counters = %+v, want 1 job, 1 item and 1 failed item", reloaded.Lifetime)
	}
	if len(reloaded.Days) != 1 {
		t.Fatalf("days = %d, want 1", len(reloaded.Days))
	}
	day := reloaded.Days[0]
	if day.FormatPairs["png>webp"] != 1 {
		t.Fatalf("format pairs = %+v, want the png>webp extension pair only", day.FormatPairs)
	}
	tool := day.Tools[toolSentinel]
	if tool == nil || tool.Jobs != 1 || tool.FailedItems != 1 {
		t.Fatalf("tool stats = %+v, want 1 failed job", tool)
	}
	if tool.FailureCodes[codeSentinel] != 1 {
		t.Fatalf("failure codes = %+v, want the canonical code recorded once", tool.FailureCodes)
	}
}
