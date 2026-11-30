package insights

import (
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/metrics"
	"fileforge-desktop/internal/models"
)

func fixedNow() time.Time {
	return time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)
}

func testDay(date string, jobs, items, success int, input, output int64) metrics.Day {
	return metrics.Day{
		Date:         date,
		Jobs:         jobs,
		Items:        items,
		SuccessItems: success,
		FailedItems:  items - success,
		InputBytes:   input,
		OutputBytes:  output,
		Tools:        map[string]*metrics.ToolStat{},
		FormatPairs:  map[string]int{},
		Kinds:        map[string]int{},
	}
}

func testDayWithTool(date string, toolID string, stat metrics.ToolStat) metrics.Day {
	day := testDay(date, stat.Jobs, stat.Items, stat.SuccessItems, stat.InputBytes, stat.OutputBytes)
	day.DurationMsSum = stat.DurationMsSum
	day.Tools[toolID] = &stat

	return day
}

func dayKey(date time.Time) string {
	return date.Format(dayLayout)
}

func findTool(t *testing.T, rows []models.InsightsToolRow, toolID string) models.InsightsToolRow {
	t.Helper()

	for _, row := range rows {
		if row.ToolID == toolID {
			return row
		}
	}
	t.Fatalf("tool %q not found in %+v", toolID, rows)

	return models.InsightsToolRow{}
}

func TestRangeWindowsAreLocalCalendarDays(t *testing.T) {
	today := fixedNow()
	since := today.AddDate(0, 0, -40).UnixMilli()

	days := []metrics.Day{
		testDay(dayKey(today.AddDate(0, 0, -100)), 1, 1, 1, 0, 0),
		testDay(dayKey(today.AddDate(0, 0, -90)), 1, 1, 1, 0, 0),
		testDay(dayKey(today.AddDate(0, 0, -31)), 1, 1, 1, 0, 0),
		testDay(dayKey(today.AddDate(0, 0, -30)), 1, 1, 1, 0, 0),
		testDay(dayKey(today.AddDate(0, 0, -7)), 1, 1, 1, 0, 0),
		testDay(dayKey(today.AddDate(0, 0, -1)), 1, 1, 1, 0, 0),
		testDay(dayKey(today), 1, 1, 1, 0, 0),
	}
	snapshot := metrics.Snapshot{
		Enabled: true,
		Since:   since,
		Days:    days,
		Lifetime: metrics.Totals{
			Jobs:         42,
			Items:        10,
			SuccessItems: 9,
			InputBytes:   100,
			OutputBytes:  300,
		},
	}

	tests := []struct {
		name     string
		selected Range
		wantFrom time.Time
		wantDays int
	}{
		{name: "7d", selected: Range7d, wantFrom: today.AddDate(0, 0, -6), wantDays: 7},
		{name: "30d", selected: Range30d, wantFrom: today.AddDate(0, 0, -29), wantDays: 30},
		{name: "90d", selected: Range90d, wantFrom: today.AddDate(0, 0, -89), wantDays: 90},
		{
			name:     "12m",
			selected: Range12m,
			wantFrom: addMonths(today, -12).AddDate(0, 0, 1),
			wantDays: civilDays(addMonths(today, -12).AddDate(0, 0, 1), today),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Build(snapshot, Request{Range: tt.selected, Now: today})

			if result.From != tt.wantFrom.UnixMilli() {
				t.Fatalf("from = %d (%s), want %d (%s)", result.From, time.UnixMilli(result.From), tt.wantFrom.UnixMilli(), tt.wantFrom)
			}
			if len(result.Daily) != tt.wantDays {
				t.Fatalf("daily points = %d, want %d", len(result.Daily), tt.wantDays)
			}
			if result.Daily[0].Date != dayKey(tt.wantFrom) {
				t.Fatalf("first daily date = %s, want %s", result.Daily[0].Date, dayKey(tt.wantFrom))
			}
			if result.Daily[len(result.Daily)-1].Date != dayKey(today) {
				t.Fatalf("last daily date = %s, want %s", result.Daily[len(result.Daily)-1].Date, dayKey(today))
			}
			if result.CoverageDays != 41 {
				t.Fatalf("coverage days = %d, want 41", result.CoverageDays)
			}
		})
	}

	t.Run("all uses lifetime totals", func(t *testing.T) {
		result := Build(snapshot, Request{Range: RangeAll, Now: today})

		if result.From != since {
			t.Fatalf("from = %d, want since %d", result.From, since)
		}
		if result.KPI.Jobs != 42 || result.KPI.Files != 9 || result.KPI.Attempts != 10 {
			t.Fatalf("all KPI = %+v, want lifetime counters", result.KPI)
		}
		if result.KPI.NetBytes != 200 {
			t.Fatalf("net bytes = %d, want 200", result.KPI.NetBytes)
		}
		if len(result.Daily) != len(days) {
			t.Fatalf("all daily points = %d, want %d", len(result.Daily), len(days))
		}
		if result.Previous != nil || result.Delta != nil {
			t.Fatal("all-time range must not report a previous window")
		}
	})
}

func TestPreviousPeriodRequiresFullCoverage(t *testing.T) {
	today := fixedNow()
	currentFrom := today.AddDate(0, 0, -6)
	previousFrom := today.AddDate(0, 0, -13)

	days := make([]metrics.Day, 0, 14)
	for offset := 0; offset < 7; offset++ {
		date := dayKey(previousFrom.AddDate(0, 0, offset))
		days = append(days, testDay(date, 2, 4, 2, 0, 200))
	}
	for offset := 0; offset < 7; offset++ {
		date := dayKey(currentFrom.AddDate(0, 0, offset))
		days = append(days, testDay(date, 1, 1, 1, 0, 100))
	}

	covered := metrics.Snapshot{Enabled: true, Since: previousFrom.UnixMilli(), Days: days}
	result := Build(covered, Request{Range: Range7d, Now: today})

	if result.Previous == nil || result.Delta == nil {
		t.Fatal("expected a previous window when since covers it")
	}
	if result.Previous.Files != 14 || result.Previous.Jobs != 14 || result.Previous.OutputBytes != 1400 {
		t.Fatalf("previous KPI = %+v, want files 14 jobs 14 bytes 1400", result.Previous)
	}
	if result.Delta.FilesPct != -50 {
		t.Fatalf("files delta = %v, want -50", result.Delta.FilesPct)
	}
	if result.Delta.SuccessRatePts != 50 {
		t.Fatalf("success rate delta = %v, want 50 points", result.Delta.SuccessRatePts)
	}

	truncated := covered
	truncated.Since = today.AddDate(0, 0, -5).UnixMilli()
	result = Build(truncated, Request{Range: Range7d, Now: today})

	if result.Previous != nil || result.Delta != nil {
		t.Fatalf("expected no previous window for a truncated history, got %+v / %+v", result.Previous, result.Delta)
	}
}

func TestStreakRules(t *testing.T) {
	today := fixedNow()

	tests := []struct {
		name    string
		offsets []int
		want    int
	}{
		{name: "ends today", offsets: []int{0, 1, 2}, want: 3},
		{name: "ends yesterday", offsets: []int{1, 2}, want: 2},
		{name: "broken yesterday", offsets: []int{0, 2}, want: 1},
		{name: "stale", offsets: []int{2, 3}, want: 0},
		{name: "none", offsets: nil, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			days := make([]metrics.Day, 0, len(tt.offsets))
			for _, offset := range tt.offsets {
				days = append(days, testDay(dayKey(today.AddDate(0, 0, -offset)), 1, 1, 1, 0, 0))
			}

			result := Build(metrics.Snapshot{Enabled: true, Days: days}, Request{Range: Range7d, Now: today})
			if result.Streak != tt.want || result.KPI.Streak != tt.want {
				t.Fatalf("streak = %d/%d, want %d", result.Streak, result.KPI.Streak, tt.want)
			}
		})
	}
}

func TestSuccessRateWithZeroAttempts(t *testing.T) {
	today := fixedNow()
	stat := metrics.ToolStat{Jobs: 2, Items: 0}
	days := []metrics.Day{testDayWithTool(dayKey(today), "tool.pdf.merge", stat)}

	result := Build(metrics.Snapshot{Enabled: true, Days: days}, Request{Range: Range7d, Now: today})

	if result.KPI.Attempts != 0 {
		t.Fatalf("attempts = %d, want 0", result.KPI.Attempts)
	}
	if result.KPI.SuccessRate != 0 {
		t.Fatalf("success rate = %v, want 0", result.KPI.SuccessRate)
	}
	if result.Tools[0].SuccessRate != 0 {
		t.Fatalf("tool success rate = %v, want 0", result.Tools[0].SuccessRate)
	}
}

func TestSpaceAndTimeSavedUseOnlyDocumentedBaselines(t *testing.T) {
	today := fixedNow()
	merge := metrics.ToolStat{
		Jobs:         1,
		Items:        2,
		SuccessItems: 2,
		InputBytes:   1000,
		OutputBytes:  400,
	}
	unknown := metrics.ToolStat{
		Jobs:         1,
		Items:        3,
		SuccessItems: 3,
		InputBytes:   100,
		OutputBytes:  300,
	}
	day := testDayWithTool(dayKey(today), "tool.pdf.merge", merge)
	day.Tools["tool.unregistered"] = &unknown

	result := Build(metrics.Snapshot{Enabled: true, Days: []metrics.Day{day}}, Request{Range: Range7d, Now: today})

	if result.Space.SavedBytes != 600 || result.Space.AddedBytes != 200 {
		t.Fatalf("space = %+v, want saved 600 added 200", result.Space)
	}
	if result.TimeSaved.Minutes != 4 {
		t.Fatalf("time saved = %v, want 4", result.TimeSaved.Minutes)
	}
	if result.TimeSaved.ItemsWithoutBaseline != 3 {
		t.Fatalf("items without baseline = %d, want 3", result.TimeSaved.ItemsWithoutBaseline)
	}

	mergeRow := findTool(t, result.Tools, "tool.pdf.merge")
	if !mergeRow.HasBaseline || mergeRow.TimeSavedMinutes != 4 {
		t.Fatalf("merge row = %+v, want baseline 4 minutes", mergeRow)
	}
	unknownRow := findTool(t, result.Tools, "tool.unregistered")
	if unknownRow.HasBaseline || unknownRow.TimeSavedMinutes != 0 {
		t.Fatalf("unknown row = %+v, want no baseline and no estimate", unknownRow)
	}
}

func TestToolDerivedMetrics(t *testing.T) {
	today := fixedNow()
	stat := metrics.ToolStat{
		Jobs:          2,
		Items:         2,
		SuccessItems:  1,
		FailedItems:   1,
		InputBytes:    500,
		OutputBytes:   2_000_000,
		DurationMsSum: 2000,
	}
	stat.DurationBuckets[10] = 2 // bucket 10 is 1024ms

	result := Build(
		metrics.Snapshot{Enabled: true, Days: []metrics.Day{testDayWithTool(dayKey(today), "tool.pdf.merge", stat)}},
		Request{Range: Range7d, Now: today},
	)

	row := findTool(t, result.Tools, "tool.pdf.merge")
	if row.P50Ms != 1024 || row.P95Ms != 1024 {
		t.Fatalf("percentiles = %v/%v, want 1024/1024", row.P50Ms, row.P95Ms)
	}
	if row.ThroughputMBps != 1 {
		t.Fatalf("throughput = %v, want 1 MB/s", row.ThroughputMBps)
	}
	if row.SuccessRate != 0.5 {
		t.Fatalf("success rate = %v, want 0.5", row.SuccessRate)
	}
	if row.NetBytes != 1_999_500 {
		t.Fatalf("net bytes = %d, want 1999500", row.NetBytes)
	}
}

func TestZeroDurationThroughput(t *testing.T) {
	today := fixedNow()
	stat := metrics.ToolStat{Jobs: 1, Items: 1, SuccessItems: 1, OutputBytes: 1000}

	result := Build(
		metrics.Snapshot{Enabled: true, Days: []metrics.Day{testDayWithTool(dayKey(today), "tool.image.compress", stat)}},
		Request{Range: Range7d, Now: today},
	)

	if row := findTool(t, result.Tools, "tool.image.compress"); row.ThroughputMBps != 0 {
		t.Fatalf("throughput = %v, want 0 when duration is 0", row.ThroughputMBps)
	}
}

func TestReliabilityFormatsAndToolSorting(t *testing.T) {
	today := fixedNow()
	first := metrics.ToolStat{
		Jobs:  5,
		Items: 5,
		FailureFamilies: map[string]int{
			models.ErrorCodeValidationInvalidInput: 3,
			models.ErrorCodeExecIOTransient:        2,
			models.ErrorCodeRuntimeDepMissing:      2,
		},
		FailureCodes: map[string]int{
			"IMAGE_INPUT_REQUIRED":   5,
			"PDF_MERGE_FAILED":       4,
			"PDF_SPLIT_FAILED":       3,
			"AUDIO_EXECUTION_FAILED": 3,
			"CODE_Z":                 3,
			"CODE_C":                 3,
			"CODE_B":                 3,
			"CODE_A":                 3,
			"CODE_E":                 2,
			"CODE_D":                 2,
			"CODE_G":                 1,
			"CODE_F":                 1,
		},
		FormatPairs: map[string]int{"png>jpg": 2, "pdf>docx": 4, "docx>pdf": 4},
	}
	second := metrics.ToolStat{
		Jobs:  5,
		Items: 3,
	}

	day := testDayWithTool(dayKey(today), "tool.image.compress", first)
	day.Tools["tool.pdf.merge"] = &second
	for pair, count := range first.FormatPairs {
		day.FormatPairs[pair] = count
	}
	day.FormatPairs["mp4>mkv"] = 1
	day.FormatPairs["wav>mp3"] = 6

	result := Build(metrics.Snapshot{Enabled: true, Days: []metrics.Day{day}}, Request{Range: Range7d, Now: today})

	if len(result.Reliability) != 3 {
		t.Fatalf("family rows = %d, want 3", len(result.Reliability))
	}
	if result.Reliability[0].Family != models.ErrorCodeValidationInvalidInput || result.Reliability[0].Count != 3 {
		t.Fatalf("first family = %+v, want validation 3", result.Reliability[0])
	}
	if result.Reliability[1].Family != models.ErrorCodeExecIOTransient || result.Reliability[2].Family != models.ErrorCodeRuntimeDepMissing {
		t.Fatalf("family tie order = %+v", result.Reliability)
	}
	if len(result.Codes) != maxCodes {
		t.Fatalf("code rows = %d, want %d", len(result.Codes), maxCodes)
	}
	if result.Codes[0].Code != "IMAGE_INPUT_REQUIRED" || result.Codes[0].Family == "" {
		t.Fatalf("first code = %+v, want IMAGE_INPUT_REQUIRED with a family", result.Codes[0])
	}
	for index := 1; index < len(result.Codes); index++ {
		if result.Codes[index].Count > result.Codes[index-1].Count {
			t.Fatalf("codes not sorted desc at %d: %+v", index, result.Codes)
		}
	}

	if len(result.Formats) != 5 {
		t.Fatalf("format rows = %d, want 5", len(result.Formats))
	}
	if result.Formats[0].Pair != "wav>mp3" || result.Formats[0].Count != 6 {
		t.Fatalf("first format = %+v, want wav>mp3 6", result.Formats[0])
	}
	if result.Formats[1].Pair != "docx>pdf" || result.Formats[2].Pair != "pdf>docx" {
		t.Fatalf("format tie order = %+v", result.Formats)
	}

	if result.Tools[0].ToolID != "tool.image.compress" {
		t.Fatalf("first tool = %+v, want the 5-item tool", result.Tools[0])
	}
}

func TestMethodologyCoversEveryDocumentedBaseline(t *testing.T) {
	rows := Methodology()
	if len(rows) != len(baselines) {
		t.Fatalf("methodology rows = %d, want one per baseline entry (%d)", len(rows), len(baselines))
	}

	seen := make(map[string]struct{}, len(rows))
	for index, row := range rows {
		if row.ToolID == "" {
			t.Fatalf("row %d has an empty tool id", index)
		}
		if _, duplicate := seen[row.ToolID]; duplicate {
			t.Fatalf("tool %q appears twice in the methodology", row.ToolID)
		}
		seen[row.ToolID] = struct{}{}

		if row.MinutesPerItem <= 0 {
			t.Fatalf("tool %q has a non-positive minute estimate: %v", row.ToolID, row.MinutesPerItem)
		}
		if strings.TrimSpace(row.ManualEquivalent) == "" {
			t.Fatalf("tool %q has no manual equivalent", row.ToolID)
		}
	}

	for index := 1; index < len(rows); index++ {
		if rows[index-1].ToolID > rows[index].ToolID {
			t.Fatalf("methodology not sorted by tool id at %d: %q > %q", index, rows[index-1].ToolID, rows[index].ToolID)
		}
	}
}

func TestMethodologyHandlesAnEmptyTable(t *testing.T) {
	rows := methodologyRows(nil)
	if rows == nil {
		t.Fatal("expected an empty slice, got nil")
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %d, want 0", len(rows))
	}
}
