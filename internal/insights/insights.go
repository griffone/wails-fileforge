// Package insights aggregates the terminal-job metric store into the numbers
// the Insights dashboard renders. It reads a metrics.Snapshot and never touches
// the registry, the Wails runtime or the filesystem: range windows, previous
// period comparisons, tool rows, reliability, formats, space and time saved are
// all derived from the snapshot alone.
package insights

import (
	"sort"
	"strings"
	"time"

	"fileforge-desktop/internal/metrics"
	"fileforge-desktop/internal/models"
)

const (
	dayLayout = "2006-01-02"

	maxCodes   = 10
	maxFormats = 10
)

// Range is one selectable dashboard window. Every range is a local-calendar
// window ending today inclusive.
type Range string

const (
	Range7d  Range = "7d"
	Range30d Range = "30d"
	Range90d Range = "90d"
	Range12m Range = "12m"
	RangeAll Range = "all"
)

// ParseRange normalises one external range value. It reports false for an
// unsupported value so the service can answer with a clear message instead of
// silently falling back.
func ParseRange(value string) (Range, bool) {
	switch Range(strings.ToLower(strings.TrimSpace(value))) {
	case Range7d:
		return Range7d, true
	case Range30d:
		return Range30d, true
	case Range90d:
		return Range90d, true
	case Range12m:
		return Range12m, true
	case RangeAll:
		return RangeAll, true
	default:
		return "", false
	}
}

// Request selects one window. Now is injectable so tests are deterministic.
type Request struct {
	Range Range
	Now   time.Time
}

// Result is the DTO-shaped aggregation output. The service fills the success
// envelope and enriches tool names from the registry.
type Result struct {
	From         int64
	To           int64
	CoverageDays int

	KPI      models.InsightsRangeKPI
	Previous *models.InsightsRangeKPI
	Delta    *models.InsightsDelta

	Daily []models.InsightsDay
	Tools []models.InsightsToolRow

	Reliability []models.InsightsFamilyRow
	Codes       []models.InsightsCodeRow
	Formats     []models.InsightsFormatRow

	Space     models.InsightsSpace
	TimeSaved models.InsightsTimeSaved
	Hours     []int

	Streak  int
	Enabled bool
}

// Build aggregates one window out of snapshot. An unsupported range falls back
// to 30d; callers that accept user input validate it with ParseRange first.
func Build(snapshot metrics.Snapshot, req Request) Result {
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	today := dayStart(now)

	selected, _ := ParseRange(string(req.Range))
	if selected == "" {
		selected = Range30d
	}

	hours := make([]int, 24)
	result := Result{
		Enabled:     snapshot.Enabled,
		Hours:       hours,
		Daily:       []models.InsightsDay{},
		Tools:       []models.InsightsToolRow{},
		Reliability: []models.InsightsFamilyRow{},
		Codes:       []models.InsightsCodeRow{},
		Formats:     []models.InsightsFormatRow{},
	}
	result.Streak = streak(snapshot.Days, today, time.Time{})

	var (
		windowDays []metrics.Day
		windowFrom time.Time
		windowTo   time.Time
	)

	if selected == RangeAll {
		windowDays = snapshot.Days

		if snapshot.Since > 0 {
			result.From = snapshot.Since
		} else if len(snapshot.Days) > 0 {
			first, err := time.ParseInLocation(dayLayout, snapshot.Days[0].Date, time.Local)
			if err == nil {
				result.From = first.UnixMilli()
			}
		}
		if result.From == 0 {
			result.From = today.UnixMilli()
		}
		result.To = endOfDay(today).UnixMilli()

		lifetime := snapshot.Lifetime
		result.KPI = models.InsightsRangeKPI{
			Files:       lifetime.SuccessItems,
			Attempts:    lifetime.Items,
			Jobs:        lifetime.Jobs,
			SuccessRate: ratio(lifetime.SuccessItems, lifetime.Items),
			InputBytes:  lifetime.InputBytes,
			OutputBytes: lifetime.OutputBytes,
			NetBytes:    lifetime.OutputBytes - lifetime.InputBytes,
			ActiveDays:  activeDays(windowDays),
			Streak:      result.Streak,
		}

		result.Daily = retainedDaily(windowDays)
	} else {
		windowFrom, windowTo = windowBounds(selected, today)
		result.From = windowFrom.UnixMilli()
		result.To = endOfDay(windowTo).UnixMilli()
		windowDays = selectDays(snapshot.Days, windowFrom, windowTo)

		result.KPI = aggregateKPI(windowDays)
		result.KPI.Streak = result.Streak
		result.Daily = dailySeries(windowDays, windowFrom, windowTo)
	}

	result.CoverageDays = coverageDays(snapshot.Since, today)

	for _, day := range windowDays {
		for hour, count := range day.Hours {
			result.Hours[hour] += count
		}
	}

	if selected != RangeAll {
		previousFrom, previousTo := previousWindow(windowFrom, windowTo)
		if coversPreviousWindow(snapshot.Since, previousFrom) {
			previousKPI := aggregateKPI(selectDays(snapshot.Days, previousFrom, previousTo))
			result.Previous = &previousKPI
			result.Delta = computeDelta(result.KPI, previousKPI)
		}
	}

	result.Tools, result.Reliability, result.Codes, result.Formats, result.Space, result.TimeSaved = summarize(windowDays)

	return result
}

// windowBounds returns the inclusive local-calendar day range for a non-all
// range ending today.
func windowBounds(selected Range, today time.Time) (time.Time, time.Time) {
	switch selected {
	case Range7d:
		return today.AddDate(0, 0, -6), today
	case Range90d:
		return today.AddDate(0, 0, -89), today
	case Range12m:
		// Twelve calendar months ending today inclusive: the day after the same
		// date one year earlier.
		return addMonths(today, -12).AddDate(0, 0, 1), today
	default:
		return today.AddDate(0, 0, -29), today
	}
}

// previousWindow returns the immediately preceding window of the same calendar
// length in days.
func previousWindow(from, to time.Time) (time.Time, time.Time) {
	length := civilDays(from, to)
	previousTo := from.AddDate(0, 0, -1)

	return previousTo.AddDate(0, 0, -(length - 1)), previousTo
}

// coversPreviousWindow reports whether the recorded history starts on or before
// the first day of the previous window. Without that guarantee a delta would
// compare a full window with a truncated one.
func coversPreviousWindow(since int64, previousFrom time.Time) bool {
	if since <= 0 {
		return false
	}
	sinceDay := dayStart(time.UnixMilli(since).In(time.Local))

	return !sinceDay.After(dayStart(previousFrom))
}

func selectDays(days []metrics.Day, from, to time.Time) []metrics.Day {
	fromKey := from.Format(dayLayout)
	toKey := to.Format(dayLayout)

	selected := make([]metrics.Day, 0, len(days))
	for _, day := range days {
		if day.Date >= fromKey && day.Date <= toKey {
			selected = append(selected, day)
		}
	}

	return selected
}

func aggregateKPI(days []metrics.Day) models.InsightsRangeKPI {
	kpi := models.InsightsRangeKPI{}
	for _, day := range days {
		kpi.Files += day.SuccessItems
		kpi.Attempts += day.Items
		kpi.Jobs += day.Jobs
		kpi.InputBytes += day.InputBytes
		kpi.OutputBytes += day.OutputBytes
		if day.Jobs > 0 {
			kpi.ActiveDays++
		}
	}
	kpi.NetBytes = kpi.OutputBytes - kpi.InputBytes
	kpi.SuccessRate = ratio(kpi.Files, kpi.Attempts)

	return kpi
}

func computeDelta(current, previous models.InsightsRangeKPI) *models.InsightsDelta {
	// BytesPct tracks produced output bytes: it answers "did we produce more
	// output this window?" while Space keeps the saved/added split.
	return &models.InsightsDelta{
		FilesPct:       percentChange(current.Files, previous.Files),
		JobsPct:        percentChange(current.Jobs, previous.Jobs),
		BytesPct:       percentChange64(current.OutputBytes, previous.OutputBytes),
		SuccessRatePts: (current.SuccessRate - previous.SuccessRate) * 100,
	}
}

func dailySeries(days []metrics.Day, from, to time.Time) []models.InsightsDay {
	byDate := make(map[string]metrics.Day, len(days))
	for _, day := range days {
		byDate[day.Date] = day
	}

	series := make([]models.InsightsDay, 0, civilDays(from, to))
	for cursor := dayStart(from); !cursor.After(to); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format(dayLayout)
		day := byDate[key]
		series = append(series, models.InsightsDay{
			Date:  key,
			Files: day.SuccessItems,
			Bytes: day.OutputBytes,
		})
	}

	return series
}

// retainedDaily renders the stored days for the all-time range without
// zero-filling gaps that may predate the retained window.
func retainedDaily(days []metrics.Day) []models.InsightsDay {
	series := make([]models.InsightsDay, 0, len(days))
	for _, day := range days {
		series = append(series, models.InsightsDay{
			Date:  day.Date,
			Files: day.SuccessItems,
			Bytes: day.OutputBytes,
		})
	}

	return series
}

// toolAccumulator keeps the derived-only fields that the wire row does not
// carry (the histogram and total duration) while tools are summed.
type toolAccumulator struct {
	row      models.InsightsToolRow
	buckets  [24]int
	duration int64
}

func summarize(days []metrics.Day) ([]models.InsightsToolRow, []models.InsightsFamilyRow, []models.InsightsCodeRow, []models.InsightsFormatRow, models.InsightsSpace, models.InsightsTimeSaved) {
	tools := map[string]*toolAccumulator{}
	families := map[string]int{}
	codes := map[string]int{}
	formats := map[string]int{}

	for _, day := range days {
		for pair, count := range day.FormatPairs {
			formats[pair] += count
		}
		for toolID, stat := range day.Tools {
			if stat == nil {
				continue
			}
			accumulator := tools[toolID]
			if accumulator == nil {
				accumulator = &toolAccumulator{row: models.InsightsToolRow{ToolID: toolID}}
				tools[toolID] = accumulator
			}

			accumulator.row.Jobs += stat.Jobs
			accumulator.row.Items += stat.Items
			accumulator.row.SuccessItems += stat.SuccessItems
			accumulator.row.FailedItems += stat.FailedItems
			accumulator.row.InputBytes += stat.InputBytes
			accumulator.row.OutputBytes += stat.OutputBytes
			accumulator.duration += stat.DurationMsSum
			for index, count := range stat.DurationBuckets {
				accumulator.buckets[index] += count
			}
			for family, count := range stat.FailureFamilies {
				families[family] += count
			}
			for code, count := range stat.FailureCodes {
				codes[code] += count
			}
		}
	}

	rows := make([]models.InsightsToolRow, 0, len(tools))
	timeSaved := models.InsightsTimeSaved{}
	space := models.InsightsSpace{}
	for _, accumulator := range tools {
		row := accumulator.row
		row.NetBytes = row.OutputBytes - row.InputBytes
		row.SuccessRate = ratio(row.SuccessItems, row.Items)
		total := histogramTotal(accumulator.buckets)
		row.P50Ms = metrics.Percentile(accumulator.buckets, total, 0.5)
		row.P95Ms = metrics.Percentile(accumulator.buckets, total, 0.95)
		if accumulator.duration > 0 {
			row.ThroughputMBps = float64(row.OutputBytes) / (float64(accumulator.duration) * 1000)
		}

		minutes, ok := baselineMinutes[row.ToolID]
		row.HasBaseline = ok
		if ok {
			row.TimeSavedMinutes = float64(row.SuccessItems) * minutes
			timeSaved.Minutes += row.TimeSavedMinutes
		} else {
			timeSaved.ItemsWithoutBaseline += row.SuccessItems
		}

		if row.NetBytes < 0 {
			space.SavedBytes += -row.NetBytes
		} else {
			space.AddedBytes += row.NetBytes
		}

		rows = append(rows, row)
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Jobs != rows[j].Jobs {
			return rows[i].Jobs > rows[j].Jobs
		}
		if rows[i].Items != rows[j].Items {
			return rows[i].Items > rows[j].Items
		}
		return rows[i].ToolID < rows[j].ToolID
	})

	return rows,
		sortedFamilies(families),
		sortedCodes(codes),
		sortedFormats(formats),
		space,
		timeSaved
}

func sortedFamilies(counts map[string]int) []models.InsightsFamilyRow {
	rows := make([]models.InsightsFamilyRow, 0, len(counts))
	for family, count := range counts {
		rows = append(rows, models.InsightsFamilyRow{Family: family, Count: count})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Family < rows[j].Family
	})

	return rows
}

func sortedCodes(counts map[string]int) []models.InsightsCodeRow {
	rows := make([]models.InsightsCodeRow, 0, len(counts))
	for code, count := range counts {
		rows = append(rows, models.InsightsCodeRow{
			Code:   code,
			Family: models.CanonicalErrorCode(code),
			Count:  count,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Code < rows[j].Code
	})
	if len(rows) > maxCodes {
		rows = rows[:maxCodes]
	}

	return rows
}

func sortedFormats(counts map[string]int) []models.InsightsFormatRow {
	rows := make([]models.InsightsFormatRow, 0, len(counts))
	for pair, count := range counts {
		rows = append(rows, models.InsightsFormatRow{Pair: pair, Count: count})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Pair < rows[j].Pair
	})
	if len(rows) > maxFormats {
		rows = rows[:maxFormats]
	}

	return rows
}

// streak counts consecutive local days with at least one job ending today, or
// yesterday when today has no jobs yet. floor, when set, stops the count before
// that day.
func streak(days []metrics.Day, today, floor time.Time) int {
	withJobs := make(map[string]struct{}, len(days))
	for _, day := range days {
		if day.Jobs > 0 {
			withJobs[day.Date] = struct{}{}
		}
	}

	cursor := dayStart(today)
	if !hasJobs(withJobs, cursor) {
		cursor = cursor.AddDate(0, 0, -1)
		if !hasJobs(withJobs, cursor) {
			return 0
		}
	}

	count := 0
	for hasJobs(withJobs, cursor) {
		if !floor.IsZero() && cursor.Before(dayStart(floor)) {
			break
		}
		count++
		cursor = cursor.AddDate(0, 0, -1)
	}

	return count
}

func hasJobs(withJobs map[string]struct{}, day time.Time) bool {
	_, ok := withJobs[day.Format(dayLayout)]

	return ok
}

func activeDays(days []metrics.Day) int {
	count := 0
	for _, day := range days {
		if day.Jobs > 0 {
			count++
		}
	}

	return count
}

// coverageDays is the number of calendar days from the first record to today
// inclusive. It is 0 when nothing was ever recorded.
func coverageDays(since int64, today time.Time) int {
	if since <= 0 {
		return 0
	}
	first := dayStart(time.UnixMilli(since).In(time.Local))
	if first.After(today) {
		return 0
	}

	return civilDays(first, today)
}

// civilDays counts calendar days inclusively using UTC date components so a
// daylight-saving transition can never skew the count.
func civilDays(from, to time.Time) int {
	fy, fm, fd := from.Date()
	ty, tm, td := to.Date()
	start := time.Date(fy, fm, fd, 0, 0, 0, 0, time.UTC)
	end := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)

	return int(end.Sub(start)/(24*time.Hour)) + 1
}

func dayStart(value time.Time) time.Time {
	local := value.In(time.Local)
	year, month, day := local.Date()

	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}

func endOfDay(value time.Time) time.Time {
	return dayStart(value).AddDate(0, 0, 1).Add(-time.Millisecond)
}

// addMonths moves a date by whole calendar months, clamping the day to the
// target month's length (Jan 31 -1 month is Dec 31, Mar 31 -1 month is Feb 28).
func addMonths(value time.Time, months int) time.Time {
	year, month, day := value.Date()
	target := time.Date(year, month+time.Month(months), 1, 0, 0, 0, 0, value.Location())
	lastDay := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, target.Location()).Day()
	if day > lastDay {
		day = lastDay
	}

	return time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, value.Location())
}

func histogramTotal(buckets [24]int) int {
	total := 0
	for _, count := range buckets {
		total += count
	}

	return total
}

func ratio(success, attempts int) float64 {
	if attempts <= 0 {
		return 0
	}

	return float64(success) / float64(attempts)
}

func percentChange(current, previous int) float64 {
	if previous == 0 {
		return 0
	}

	return float64(current-previous) / float64(previous) * 100
}

func percentChange64(current, previous int64) float64 {
	if previous == 0 {
		return 0
	}

	return float64(current-previous) / float64(previous) * 100
}
