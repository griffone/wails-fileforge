package insights

import (
	"testing"
	"time"

	"fileforge-desktop/internal/metrics"
)

func dayWithHour(day metrics.Day, hour, count int) metrics.Day {
	day.Hours[hour] += count

	return day
}

func TestRecapMonthAggregatesAndComparesPreviousMonth(t *testing.T) {
	today := fixedNow()

	first := dayWithHour(testDay("2026-11-01", 1, 2, 2, 500, 1000), 9, 1)
	first.FormatPairs["pdf>docx"] = 1
	first.Tools["tool.pdf.merge"] = &metrics.ToolStat{
		Jobs:          1,
		Items:         2,
		SuccessItems:  2,
		InputBytes:    500,
		OutputBytes:   1000,
		DurationMsSum: 1000,
	}

	second := dayWithHour(testDay("2026-11-15", 3, 5, 4, 1000, 3000), 14, 3)
	second.FormatPairs["pdf>docx"] = 3
	second.Tools["tool.pdf.merge"] = &metrics.ToolStat{
		Jobs:          3,
		Items:         5,
		SuccessItems:  4,
		InputBytes:    1000,
		OutputBytes:   3000,
		DurationMsSum: 3000,
	}

	third := dayWithHour(testDay("2026-11-30", 2, 2, 2, 800, 2000), 14, 2)
	third.FormatPairs["png>jpg"] = 2
	third.Tools["tool.image.compress"] = &metrics.ToolStat{
		Jobs:          2,
		Items:         2,
		SuccessItems:  2,
		InputBytes:    800,
		OutputBytes:   2000,
		DurationMsSum: 2000,
	}

	previous := testDay("2026-10-05", 4, 4, 3, 100, 900)

	snapshot := metrics.Snapshot{Enabled: true, Days: []metrics.Day{previous, first, second, third}}
	recap := BuildRecap(snapshot, "month", today)

	if recap.From != time.Date(2026, time.November, 1, 0, 0, 0, 0, time.Local).UnixMilli() {
		t.Fatalf("from = %d, want first of month", recap.From)
	}
	if recap.Files != 8 || recap.Jobs != 6 || recap.InputBytes != 2300 || recap.OutputBytes != 6000 {
		t.Fatalf("recap counters = %+v", recap)
	}
	if recap.NetBytes != 3700 {
		t.Fatalf("net bytes = %d, want 3700", recap.NetBytes)
	}
	if recap.SavedBytes != 0 {
		t.Fatalf("saved bytes = %d, want 0", recap.SavedBytes)
	}
	if recap.TopTool != "tool.pdf.merge" || recap.TopToolItems != 7 {
		t.Fatalf("top tool = %s/%d, want tool.pdf.merge/7", recap.TopTool, recap.TopToolItems)
	}
	if recap.BusiestDay != "2026-11-15" || recap.BusiestDayFiles != 4 {
		t.Fatalf("busiest day = %s/%d, want 2026-11-15/4", recap.BusiestDay, recap.BusiestDayFiles)
	}
	if recap.BusiestHour != 14 {
		t.Fatalf("busiest hour = %d, want 14", recap.BusiestHour)
	}
	if recap.StreakDays != 1 {
		t.Fatalf("streak = %d, want 1", recap.StreakDays)
	}
	if recap.MostCommonFormat != "pdf>docx" {
		t.Fatalf("most common format = %s, want pdf>docx", recap.MostCommonFormat)
	}
	if recap.TimeSavedMinutes != 14 {
		t.Fatalf("time saved = %v, want 14", recap.TimeSavedMinutes)
	}
	if recap.SuccessRate != 8.0/9.0 {
		t.Fatalf("success rate = %v, want %v", recap.SuccessRate, 8.0/9.0)
	}
	if recap.PreviousFiles != 3 || recap.PreviousBytes != 900 {
		t.Fatalf("previous = %d/%d, want 3/900", recap.PreviousFiles, recap.PreviousBytes)
	}
}

func TestRecapYearComparesPreviousYear(t *testing.T) {
	today := fixedNow()

	previousYear := dayWithHour(testDay("2025-12-20", 1, 5, 5, 0, 500), 10, 1)
	january := dayWithHour(testDay("2026-01-10", 1, 2, 2, 0, 200), 11, 1)
	november := dayWithHour(testDay("2026-11-30", 1, 1, 1, 0, 100), 12, 1)

	snapshot := metrics.Snapshot{Enabled: true, Days: []metrics.Day{previousYear, january, november}}
	recap := BuildRecap(snapshot, "year", today)

	if recap.From != time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local).UnixMilli() {
		t.Fatalf("from = %d, want first of year", recap.From)
	}
	if recap.Files != 3 || recap.Jobs != 2 || recap.OutputBytes != 300 {
		t.Fatalf("recap counters = %+v", recap)
	}
	if recap.BusiestDay != "2026-01-10" || recap.BusiestDayFiles != 2 {
		t.Fatalf("busiest day = %s/%d, want 2026-01-10/2", recap.BusiestDay, recap.BusiestDayFiles)
	}
	if recap.BusiestHour != 11 {
		t.Fatalf("busiest hour = %d, want 11", recap.BusiestHour)
	}
	if recap.MostCommonFormat != "" {
		t.Fatalf("most common format = %q, want empty", recap.MostCommonFormat)
	}
	if recap.PreviousFiles != 5 || recap.PreviousBytes != 500 {
		t.Fatalf("previous = %d/%d, want 5/500", recap.PreviousFiles, recap.PreviousBytes)
	}
}

func TestRecapStreakStopsAtPeriodBoundary(t *testing.T) {
	today := fixedNow()

	lastMonth := testDay("2026-10-31", 1, 1, 1, 0, 0)
	yesterday := testDay("2026-11-29", 1, 1, 1, 0, 0)
	todayDay := testDay("2026-11-30", 1, 1, 1, 0, 0)

	snapshot := metrics.Snapshot{Enabled: true, Days: []metrics.Day{lastMonth, yesterday, todayDay}}
	recap := BuildRecap(snapshot, "month", today)

	// The three job days are consecutive, but October is outside the month
	// window, so the recap streak is 2.
	if recap.StreakDays != 2 {
		t.Fatalf("streak = %d, want 2", recap.StreakDays)
	}
}
