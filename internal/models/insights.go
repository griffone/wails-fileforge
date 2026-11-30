package models

// InsightsRangeKPI is the headline number set for the selected window. Files
// counts successful items, Attempts counts every item and SuccessRate is
// Files/Attempts (0 when Attempts is 0).
type InsightsRangeKPI struct {
	Files       int     `json:"files"`
	Attempts    int     `json:"attempts"`
	Jobs        int     `json:"jobs"`
	SuccessRate float64 `json:"successRate"`

	InputBytes  int64 `json:"inputBytes"`
	OutputBytes int64 `json:"outputBytes"`
	NetBytes    int64 `json:"netBytes"`

	ActiveDays int `json:"activeDays"`
	Streak     int `json:"streak"`
}

// InsightsDelta compares the selected window with the immediately preceding
// window of the same length. Percentages are relative changes (0 when the
// previous value was 0) and SuccessRatePts is the difference in percentage
// points.
type InsightsDelta struct {
	FilesPct       float64 `json:"filesPct"`
	JobsPct        float64 `json:"jobsPct"`
	BytesPct       float64 `json:"bytesPct"`
	SuccessRatePts float64 `json:"successRatePts"`
}

// InsightsDay is one local calendar day of the daily series.
type InsightsDay struct {
	Date  string `json:"date"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// InsightsToolRow aggregates one tool across the selected window.
type InsightsToolRow struct {
	ToolID string `json:"toolId"`
	Name   string `json:"name"`

	Jobs         int `json:"jobs"`
	Items        int `json:"items"`
	SuccessItems int `json:"successItems"`
	FailedItems  int `json:"failedItems"`

	SuccessRate float64 `json:"successRate"`
	P50Ms       float64 `json:"p50Ms"`
	P95Ms       float64 `json:"p95Ms"`
	// ThroughputMBps is produced output bytes per second of job duration,
	// expressed in megabytes per second. It is 0 when no duration was recorded.
	ThroughputMBps float64 `json:"throughputMBps"`

	InputBytes  int64 `json:"inputBytes"`
	OutputBytes int64 `json:"outputBytes"`
	NetBytes    int64 `json:"netBytes"`

	TimeSavedMinutes float64 `json:"timeSavedMinutes"`
	HasBaseline      bool    `json:"hasBaseline"`
}

// InsightsFamilyRow is one canonical error family and how many failed items it
// accounts for.
type InsightsFamilyRow struct {
	Family string `json:"family"`
	Count  int    `json:"count"`
}

// InsightsCodeRow is one raw failure detail code and its canonical family.
type InsightsCodeRow struct {
	Code   string `json:"code"`
	Family string `json:"family"`
	Count  int    `json:"count"`
}

// InsightsFormatRow is one "extFrom>extTo" conversion pair and its count.
type InsightsFormatRow struct {
	Pair  string `json:"pair"`
	Count int    `json:"count"`
}

// InsightsSpace splits the net byte change into space saved and space added.
type InsightsSpace struct {
	SavedBytes int64 `json:"savedBytes"`
	AddedBytes int64 `json:"addedBytes"`
}

// InsightsTimeSaved is the documented-baseline time saving for the window.
// ItemsWithoutBaseline counts successful items of tools that have no baseline,
// so the UI never claims an estimate it cannot justify.
type InsightsTimeSaved struct {
	Minutes              float64 `json:"minutes"`
	ItemsWithoutBaseline int     `json:"itemsWithoutBaseline"`
}

// TimeSavedMethodologyRow is one documented baseline: the tool, the minutes it
// assumes per successful item and the manual work it translates.
type TimeSavedMethodologyRow struct {
	ToolID           string  `json:"toolId"`
	Name             string  `json:"name"`
	MinutesPerItem   float64 `json:"minutesPerItem"`
	ManualEquivalent string  `json:"manualEquivalent"`
}

// TimeSavedMethodologyResponse documents how the time-saved estimate is built so
// the UI can disclose it instead of showing an unexplained number.
type TimeSavedMethodologyResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`

	Rows []TimeSavedMethodologyRow `json:"rows"`
}

// InsightsResponse is the full dashboard payload for one range.
type InsightsResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Range   string `json:"range"`

	From         int64 `json:"from"`
	To           int64 `json:"to"`
	CoverageDays int   `json:"coverageDays"`

	KPI      InsightsRangeKPI  `json:"kpi"`
	Previous *InsightsRangeKPI `json:"previous"`
	Delta    *InsightsDelta    `json:"delta"`

	Daily []InsightsDay     `json:"daily"`
	Tools []InsightsToolRow `json:"tools"`

	Reliability []InsightsFamilyRow `json:"reliability"`
	Codes       []InsightsCodeRow   `json:"codes"`
	Formats     []InsightsFormatRow `json:"formats"`

	Space     InsightsSpace     `json:"space"`
	TimeSaved InsightsTimeSaved `json:"timeSaved"`
	Hours     []int             `json:"hours"`

	Streak  int  `json:"streak"`
	Enabled bool `json:"enabled"`
}

// RecapResponse is the monthly or yearly recap shown as a shareable card.
type RecapResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Period  string `json:"period"`

	From int64 `json:"from"`
	To   int64 `json:"to"`

	Files       int   `json:"files"`
	Jobs        int   `json:"jobs"`
	InputBytes  int64 `json:"inputBytes"`
	OutputBytes int64 `json:"outputBytes"`
	NetBytes    int64 `json:"netBytes"`
	SavedBytes  int64 `json:"savedBytes"`

	TopTool      string `json:"topTool"`
	TopToolItems int    `json:"topToolItems"`

	BusiestDay      string `json:"busiestDay"`
	BusiestDayFiles int    `json:"busiestDayFiles"`
	BusiestHour     int    `json:"busiestHour"`
	StreakDays      int    `json:"streakDays"`

	MostCommonFormat string  `json:"mostCommonFormat"`
	TimeSavedMinutes float64 `json:"timeSavedMinutes"`
	SuccessRate      float64 `json:"successRate"`

	PreviousFiles int   `json:"previousFiles"`
	PreviousBytes int64 `json:"previousBytes"`
}

// InsightsSettingsResponse reports the aggregation state and its storage.
type InsightsSettingsResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`

	Enabled bool   `json:"enabled"`
	Path    string `json:"path"`
	Since   int64  `json:"since"`
	Days    int    `json:"days"`
}

// InsightsActionResponse acknowledges a settings or export action.
type InsightsActionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}
