package insights

import (
	"strings"
	"time"

	"fileforge-desktop/internal/metrics"
)

// Recap is the DTO-shaped monthly or yearly summary. The service fills the
// success envelope and enriches TopTool from the registry.
type Recap struct {
	From int64
	To   int64

	Files       int
	Jobs        int
	InputBytes  int64
	OutputBytes int64
	NetBytes    int64
	SavedBytes  int64

	TopTool      string
	TopToolItems int

	BusiestDay      string
	BusiestDayFiles int
	BusiestHour     int
	StreakDays      int

	MostCommonFormat string
	TimeSavedMinutes float64
	SuccessRate      float64

	PreviousFiles int
	PreviousBytes int64
}

// BuildRecap aggregates the current calendar month or year up to today and
// compares it with the immediately preceding calendar period. An unsupported
// period falls back to "month"; the service validates it first.
func BuildRecap(snapshot metrics.Snapshot, period string, now time.Time) Recap {
	if now.IsZero() {
		now = time.Now()
	}
	today := dayStart(now)

	normalized := strings.ToLower(strings.TrimSpace(period))
	if normalized != "year" {
		normalized = "month"
	}

	from := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.Local)
	if normalized == "year" {
		from = time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
	}

	days := selectDays(snapshot.Days, from, today)
	kpi := aggregateKPI(days)
	rows, _, _, formats, space, timeSaved := summarize(days)

	recap := Recap{
		From:             from.UnixMilli(),
		To:               endOfDay(today).UnixMilli(),
		Files:            kpi.Files,
		Jobs:             kpi.Jobs,
		InputBytes:       kpi.InputBytes,
		OutputBytes:      kpi.OutputBytes,
		NetBytes:         kpi.NetBytes,
		SavedBytes:       space.SavedBytes,
		StreakDays:       streak(snapshot.Days, today, from),
		TimeSavedMinutes: timeSaved.Minutes,
		SuccessRate:      kpi.SuccessRate,
	}
	if len(formats) > 0 {
		recap.MostCommonFormat = formats[0].Pair
	}

	for _, row := range rows {
		if row.Items == 0 {
			continue
		}
		better := recap.TopTool == "" ||
			row.Items > recap.TopToolItems ||
			(row.Items == recap.TopToolItems && row.ToolID < recap.TopTool)
		if better {
			recap.TopTool = row.ToolID
			recap.TopToolItems = row.Items
		}
	}

	recap.BusiestDay, recap.BusiestDayFiles = busiestDay(days)
	recap.BusiestHour = busiestHour(days)

	previousFrom, previousTo := previousRecapWindow(normalized, from)
	previous := aggregateKPI(selectDays(snapshot.Days, previousFrom, previousTo))
	recap.PreviousFiles = previous.Files
	recap.PreviousBytes = previous.OutputBytes

	return recap
}

func previousRecapWindow(period string, from time.Time) (time.Time, time.Time) {
	if period == "year" {
		previousFrom := time.Date(from.Year()-1, time.January, 1, 0, 0, 0, 0, time.Local)
		return previousFrom, from.AddDate(0, 0, -1)
	}

	return addMonths(from, -1), from.AddDate(0, 0, -1)
}

func busiestDay(days []metrics.Day) (string, int) {
	date := ""
	files := 0
	for _, day := range days {
		if day.SuccessItems > files {
			date = day.Date
			files = day.SuccessItems
		}
	}

	return date, files
}

func busiestHour(days []metrics.Day) int {
	hours := [24]int{}
	for _, day := range days {
		for hour, count := range day.Hours {
			hours[hour] += count
		}
	}

	busiest := 0
	best := -1
	for hour, count := range hours {
		if count > best {
			busiest = hour
			best = count
		}
	}

	return busiest
}
