// Package metrics keeps a small, versioned, aggregated record of terminal job
// outcomes for the Insights dashboard. It is deliberately separate from
// jobhistory: a dashboard must not rescan a capped history of 50 entries, and
// the aggregate keeps accumulating after individual jobs are pruned.
package metrics

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	currentVersion = 1

	metricsFileName = "metrics.json"

	// maxRetainedDays bounds the per-day window. Older days are dropped after
	// their counters were already accumulated into the lifetime totals, so the
	// all-time numbers never shrink.
	maxRetainedDays = 400
	// maxRecentJobIDs bounds the persisted idempotency ring.
	maxRecentJobIDs = 2000
	// maxFormatPairs and maxFailureCodes bound the per-day maps so a long tail
	// of unusual conversions or detail codes cannot grow the file forever.
	maxFormatPairs  = 200
	maxFailureCodes = 200

	unknownToolID = "unknown"

	dayLayout = "2006-01-02"

	dirPermissions  = 0o755
	filePermissions = 0o644
)

// ToolStat is the aggregate for one tool on one local day.
type ToolStat struct {
	Jobs          int `json:"jobs"`
	SuccessJobs   int `json:"successJobs"`
	FailedJobs    int `json:"failedJobs"`
	CancelledJobs int `json:"cancelledJobs"`

	Items        int `json:"items"`
	SuccessItems int `json:"successItems"`
	// FailedItems counts every non-success item, including the items of a
	// cancelled job: ToolStat has no separate cancelled-items counter.
	FailedItems int `json:"failedItems"`

	InputBytes    int64 `json:"inputBytes"`
	OutputBytes   int64 `json:"outputBytes"`
	DurationMsSum int64 `json:"durationMsSum"`

	// DurationBuckets is a bounded log2 histogram of job durations in ms:
	// index 0 = <1ms, 1 = 1-2ms, 2 = 2-4ms, ... index 23 = >=2^22ms (clamped).
	DurationBuckets [24]int `json:"durationBuckets"`

	// FailureFamilies maps a canonical error family to the number of failed
	// items in it. FailureCodes keeps the raw detail code so the UI can name
	// the real reason behind a family. Both maps are capped.
	FailureFamilies map[string]int `json:"failureFamilies"`
	FailureCodes    map[string]int `json:"failureCodes"`

	// FormatPairs maps "extFrom>extTo" to the number of produced outputs.
	FormatPairs map[string]int `json:"formatPairs"`
}

// Day is the aggregate for one local calendar day.
type Day struct {
	Date string `json:"date"`

	Jobs           int `json:"jobs"`
	Items          int `json:"items"`
	SuccessItems   int `json:"successItems"`
	FailedItems    int `json:"failedItems"`
	CancelledItems int `json:"cancelledItems"`

	InputBytes    int64 `json:"inputBytes"`
	OutputBytes   int64 `json:"outputBytes"`
	DurationMsSum int64 `json:"durationMsSum"`

	// Hours counts job starts by local hour of day.
	Hours [24]int `json:"hours"`

	Tools map[string]*ToolStat `json:"tools"`

	// FormatPairs aggregates every tool's pairs for the day.
	FormatPairs map[string]int `json:"formatPairs"`

	// Kinds counts jobs by engine kind so the dashboard can separate internal
	// recipe steps from user-facing tool runs.
	Kinds map[string]int `json:"kinds"`
}

// Totals holds the lifetime counters. It never shrinks when a day is dropped.
type Totals struct {
	Jobs          int `json:"jobs"`
	SuccessJobs   int `json:"successJobs"`
	FailedJobs    int `json:"failedJobs"`
	CancelledJobs int `json:"cancelledJobs"`

	Items           int     `json:"items"`
	SuccessItems    int     `json:"successItems"`
	FailedItems     int     `json:"failedItems"`
	CancelledItems  int     `json:"cancelledItems"`
	InputBytes      int64   `json:"inputBytes"`
	OutputBytes     int64   `json:"outputBytes"`
	DurationMsSum   int64   `json:"durationMsSum"`
	DurationBuckets [24]int `json:"durationBuckets"`

	FailureFamilies map[string]int `json:"failureFamilies"`
	FailureCodes    map[string]int `json:"failureCodes"`
	FormatPairs     map[string]int `json:"formatPairs"`
	Kinds           map[string]int `json:"kinds"`
}

// Snapshot is a deep copy of the aggregate, safe for a reader to retain.
type Snapshot struct {
	Enabled  bool   `json:"enabled"`
	Days     []Day  `json:"days"`
	Lifetime Totals `json:"lifetime"`
	// Since is the millis timestamp of the first record, so the dashboard can
	// say how long the numbers cover even after old days are pruned.
	Since int64 `json:"since"`
}

// Recorder is the behaviour the Insights dashboard depends on. Store is the
// on-disk implementation; tests and future backends can implement the same
// contract.
type Recorder interface {
	Record(metric models.JobMetric) error
	Snapshot() Snapshot
	Enabled() bool
	SetEnabled(enabled bool) error
	Clear() error
	Shutdown() error
}

var _ Recorder = (*Store)(nil)

// Store persists the aggregate. It is safe for concurrent use.
type Store struct {
	mu sync.Mutex

	path string
	now  func() time.Time

	enabled bool
	closed  bool
	since   int64

	lifetime Totals
	days     []Day

	// recent is the idempotency ring. order preserves insertion order so the
	// oldest id can be evicted when the ring is full.
	recent map[string]struct{}
	order  []string
}

// diskState is the versioned JSON shape. It is separate from Snapshot so the
// persisted schema can evolve without changing the read model.
type diskState struct {
	Version int `json:"version"`
	// Enabled is a pointer so a missing field defaults to true instead of
	// silently disabling metrics.
	Enabled      *bool    `json:"enabled,omitempty"`
	Since        int64    `json:"since,omitempty"`
	Lifetime     Totals   `json:"lifetime"`
	Days         []Day    `json:"days"`
	RecentJobIDs []string `json:"recentJobIds,omitempty"`
}

// DefaultPath returns the persisted metrics location:
// os.UserConfigDir()/fileforge/metrics.json, with a repo-local fallback when
// the platform config directory is unavailable.
func DefaultPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return filepath.Join(".", ".fileforge", metricsFileName)
	}

	return filepath.Join(configDir, "fileforge", metricsFileName)
}

// NewStore loads the metrics at path, tolerating a missing, empty or malformed
// file. A malformed file is preserved next to the original as a ".corrupt"
// sibling before the in-memory aggregate starts clean.
func NewStore(path string) *Store {
	return newStoreWithClock(path, time.Now)
}

// newStoreWithClock is the deterministic constructor used by tests.
func newStoreWithClock(path string, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}

	store := &Store{
		path:     strings.TrimSpace(path),
		now:      now,
		enabled:  true,
		lifetime: newTotals(),
		days:     []Day{},
		recent:   map[string]struct{}{},
		order:    []string{},
	}
	store.load()

	return store
}

// Record adds one terminal job to the aggregate. A job id is recorded at most
// once, including across restarts, while it stays inside the bounded ring.
func (s *Store) Record(metric models.JobMetric) error {
	if s == nil {
		return nil
	}

	jobID := strings.TrimSpace(metric.JobID)
	if jobID == "" {
		return nil
	}

	// File sizes are best-effort and read outside the lock: a vanished file
	// must never fail the record, so a stat error simply counts as zero.
	measured := measureItems(metric.Items)
	now := s.now()
	startedAt := metric.StartedAt
	if startedAt <= 0 {
		startedAt = now.UnixMilli()
	}
	started := time.UnixMilli(startedAt).In(time.Local)
	dayKey := started.Format(dayLayout)
	hour := started.Hour()
	duration := jobDurationMs(metric)

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.enabled || s.closed {
		return nil
	}
	if _, seen := s.recent[jobID]; seen {
		return nil
	}

	if s.since == 0 {
		s.since = now.UnixMilli()
	}

	status := strings.ToLower(strings.TrimSpace(metric.Status))
	day := s.dayLocked(dayKey)
	tool := day.toolLocked(toolID(metric.ToolID))

	day.Jobs++
	day.Hours[hour]++
	day.DurationMsSum += duration
	tool.Jobs++
	tool.DurationMsSum += duration
	tool.DurationBuckets[durationBucket(duration)]++
	s.lifetime.Jobs++
	s.lifetime.DurationMsSum += duration
	s.lifetime.DurationBuckets[durationBucket(duration)]++

	switch status {
	case models.JobStatusSuccess:
		tool.SuccessJobs++
		s.lifetime.SuccessJobs++
	case models.JobStatusCancelled:
		tool.CancelledJobs++
		s.lifetime.CancelledJobs++
	default:
		// failed, partial_success and interrupted are all failures for the
		// dashboard: a failed item never becomes a success by retrying later.
		tool.FailedJobs++
		s.lifetime.FailedJobs++
	}

	kind := strings.TrimSpace(metric.Kind)
	if kind == "" {
		kind = "tool"
	}
	day.Kinds[kind]++
	incrementCapped(s.lifetime.Kinds, kind, maxFormatPairs)

	cancelled := status == models.JobStatusCancelled
	for index, item := range metric.Items {
		itemMeasure := measured[index]

		day.Items++
		tool.Items++
		s.lifetime.Items++

		if item.Success {
			day.SuccessItems++
			tool.SuccessItems++
			s.lifetime.SuccessItems++
		} else {
			// Cancelled items are reported as failed by the tool aggregate
			// (which has no cancelled bucket) and tracked separately per day
			// and for the lifetime.
			tool.FailedItems++
			if cancelled {
				day.CancelledItems++
				s.lifetime.CancelledItems++
			} else {
				day.FailedItems++
				s.lifetime.FailedItems++
			}
		}

		day.InputBytes += itemMeasure.inputBytes
		day.OutputBytes += itemMeasure.outputBytes
		tool.InputBytes += itemMeasure.inputBytes
		tool.OutputBytes += itemMeasure.outputBytes
		s.lifetime.InputBytes += itemMeasure.inputBytes
		s.lifetime.OutputBytes += itemMeasure.outputBytes

		if !item.Success {
			s.recordFailure(day, tool, strings.TrimSpace(item.DetailCode))
		}

		fromExt := extension(item.InputPath)
		for _, outputPath := range itemMeasure.outputs {
			toExt := extension(outputPath)
			if fromExt == "" || toExt == "" {
				continue
			}
			pair := fromExt + ">" + toExt
			incrementCapped(day.FormatPairs, pair, maxFormatPairs)
			incrementCapped(tool.FormatPairs, pair, maxFormatPairs)
			incrementCapped(s.lifetime.FormatPairs, pair, maxFormatPairs)
		}
	}

	s.rememberLocked(jobID)
	s.retainLocked()

	if err := s.saveLocked(); err != nil {
		log.Printf("metrics.persist.failed path=%s jobId=%s err=%v", s.path, jobID, err)
		return err
	}

	return nil
}

func (s *Store) recordFailure(day *Day, tool *ToolStat, detailCode string) {
	if detailCode == "" {
		return
	}

	family := models.CanonicalErrorCode(detailCode)
	incrementCapped(tool.FailureFamilies, family, maxFormatPairs)
	incrementCapped(s.lifetime.FailureFamilies, family, maxFormatPairs)
	incrementCapped(tool.FailureCodes, detailCode, maxFailureCodes)
	incrementCapped(s.lifetime.FailureCodes, detailCode, maxFailureCodes)
}

// Snapshot returns a deep copy of the aggregate.
func (s *Store) Snapshot() Snapshot {
	if s == nil {
		return Snapshot{Days: []Day{}, Lifetime: newTotals()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	days := make([]Day, len(s.days))
	for index := range s.days {
		days[index] = cloneDay(s.days[index])
	}

	return Snapshot{
		Enabled:  s.enabled,
		Days:     days,
		Lifetime: cloneTotals(s.lifetime),
		Since:    s.since,
	}
}

// Enabled reports whether new records are accepted.
func (s *Store) Enabled() bool {
	if s == nil {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.enabled
}

// SetEnabled toggles recording. Disabling keeps every existing record; a
// disabled store simply ignores new ones until it is enabled again.
func (s *Store) SetEnabled(enabled bool) error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.enabled = enabled
	if err := s.saveLocked(); err != nil {
		log.Printf("metrics.persist.failed path=%s reason=set_enabled err=%v", s.path, err)
		return err
	}

	return nil
}

// Clear drops every aggregate and the idempotency ring while keeping the
// enabled flag and the persisted version.
func (s *Store) Clear() error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.lifetime = newTotals()
	s.days = []Day{}
	s.recent = map[string]struct{}{}
	s.order = []string{}
	s.since = 0

	if err := s.saveLocked(); err != nil {
		log.Printf("metrics.persist.failed path=%s reason=clear err=%v", s.path, err)
		return err
	}

	return nil
}

// Shutdown flushes the aggregate and stops accepting new records. Calling it
// more than once is safe.
func (s *Store) Shutdown() error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
	if err := s.saveLocked(); err != nil {
		log.Printf("metrics.persist.failed path=%s reason=shutdown err=%v", s.path, err)
		return err
	}

	return nil
}

func (s *Store) load() {
	if s.path == "" {
		return
	}

	content, err := os.ReadFile(s.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("metrics.load.failed path=%s err=%v", s.path, err)
		}
		return
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		return
	}

	state := diskState{}
	if err := json.Unmarshal(content, &state); err != nil {
		log.Printf("metrics.load.malformed path=%s err=%v", s.path, err)
		s.quarantine()
		return
	}
	if state.Version > currentVersion {
		// A newer writer may use fields this build cannot preserve. Keep the
		// file instead of silently rewriting it with a smaller schema.
		log.Printf("metrics.load.unsupported_version path=%s version=%d", s.path, state.Version)
		s.quarantine()
		return
	}

	if state.Enabled != nil {
		s.enabled = *state.Enabled
	}
	s.since = state.Since
	s.lifetime = normalizeTotals(state.Lifetime)
	s.days = normalizeDays(state.Days)
	s.retainLocked()
	s.loadRecent(state.RecentJobIDs)
}

// quarantine moves a malformed file aside so a later successful write cannot
// destroy the evidence needed to debug it.
func (s *Store) quarantine() {
	target := s.path + ".corrupt"
	if err := fsx.ReplaceFile(s.path, target); err != nil {
		log.Printf("metrics.load.quarantine_failed path=%s target=%s err=%v", s.path, target, err)
	}
}

func (s *Store) loadRecent(jobIDs []string) {
	s.recent = make(map[string]struct{}, len(jobIDs))
	s.order = make([]string, 0, len(jobIDs))

	for _, jobID := range jobIDs {
		trimmed := strings.TrimSpace(jobID)
		if trimmed == "" {
			continue
		}
		if _, exists := s.recent[trimmed]; exists {
			continue
		}
		s.recent[trimmed] = struct{}{}
		s.order = append(s.order, trimmed)
	}

	if len(s.order) > maxRecentJobIDs {
		drop := len(s.order) - maxRecentJobIDs
		for _, jobID := range s.order[:drop] {
			delete(s.recent, jobID)
		}
		s.order = s.order[drop:]
	}
}

func (s *Store) rememberLocked(jobID string) {
	s.recent[jobID] = struct{}{}
	s.order = append(s.order, jobID)
	if len(s.order) <= maxRecentJobIDs {
		return
	}

	oldest := s.order[0]
	s.order = s.order[1:]
	delete(s.recent, oldest)
}

// retainLocked drops the oldest days once the window is full. Lifetime totals
// already include every dropped day, so they never shrink.
func (s *Store) retainLocked() {
	if len(s.days) <= maxRetainedDays {
		return
	}
	drop := len(s.days) - maxRetainedDays
	s.days = append([]Day(nil), s.days[drop:]...)
}

func (s *Store) dayLocked(date string) *Day {
	index := sort.Search(len(s.days), func(i int) bool {
		return s.days[i].Date >= date
	})
	if index < len(s.days) && s.days[index].Date == date {
		return &s.days[index]
	}

	s.days = append(s.days, Day{})
	copy(s.days[index+1:], s.days[index:])
	s.days[index] = newDay(date)

	return &s.days[index]
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}

	enabled := s.enabled
	state := diskState{
		Version:      currentVersion,
		Enabled:      &enabled,
		Since:        s.since,
		Lifetime:     s.lifetime,
		Days:         s.days,
		RecentJobIDs: s.order,
	}
	payload, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode metrics: %w", err)
	}
	if err := fsx.EnsureDir(filepath.Dir(s.path), dirPermissions); err != nil {
		return fmt.Errorf("prepare metrics directory: %w", err)
	}
	if err := fsx.WriteAtomic(s.path, payload, filePermissions); err != nil {
		return fmt.Errorf("persist metrics: %w", err)
	}

	return nil
}

// measuredItem is the best-effort filesystem part of one item, computed before
// the store lock is taken.
type measuredItem struct {
	inputBytes  int64
	outputBytes int64
	outputs     []string
}

func measureItems(items []models.JobMetricItem) []measuredItem {
	measured := make([]measuredItem, len(items))
	for index, item := range items {
		outputs := outputPaths(item)
		outputBytes := int64(0)
		for _, output := range outputs {
			outputBytes += fileSize(output)
		}
		measured[index] = measuredItem{
			inputBytes:  fileSize(item.InputPath),
			outputBytes: outputBytes,
			outputs:     outputs,
		}
	}

	return measured
}

func outputPaths(item models.JobMetricItem) []string {
	paths := make([]string, 0, len(item.Outputs)+1)
	for _, output := range item.Outputs {
		if trimmed := strings.TrimSpace(output); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}
	if len(paths) == 0 {
		if trimmed := strings.TrimSpace(item.OutputPath); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}

	return paths
}

func fileSize(path string) int64 {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return 0
	}

	info, err := os.Stat(trimmed)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}

	return info.Size()
}

func extension(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(path)), "."))
}

func jobDurationMs(metric models.JobMetric) int64 {
	if metric.StartedAt <= 0 || metric.EndedAt <= metric.StartedAt {
		return 0
	}

	return metric.EndedAt - metric.StartedAt
}

// durationBucket places a duration in the bounded log2 histogram.
func durationBucket(ms int64) int {
	if ms < 1 {
		return 0
	}
	if ms >= 1<<23 {
		return 23
	}

	bucket := 0
	for value := ms; value > 0; value >>= 1 {
		bucket++
	}

	return bucket
}

func toolID(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return unknownToolID
	}

	return trimmed
}

// incrementCapped adds one count to key and, when the map grows past limit,
// drops the smallest counts. Ties are broken by key so eviction is
// deterministic.
func incrementCapped(counts map[string]int, key string, limit int) {
	counts[key]++
	if limit <= 0 || len(counts) <= limit {
		return
	}

	keys := make([]string, 0, len(counts))
	for candidate := range counts {
		keys = append(keys, candidate)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] == counts[keys[j]] {
			return keys[i] < keys[j]
		}
		return counts[keys[i]] < counts[keys[j]]
	})

	for _, candidate := range keys[:len(keys)-limit] {
		delete(counts, candidate)
	}
}

func newDay(date string) Day {
	return Day{
		Date:        date,
		Tools:       map[string]*ToolStat{},
		FormatPairs: map[string]int{},
		Kinds:       map[string]int{},
	}
}

func (d *Day) toolLocked(id string) *ToolStat {
	if d.Tools == nil {
		d.Tools = map[string]*ToolStat{}
	}
	if stat, exists := d.Tools[id]; exists {
		return stat
	}

	stat := newToolStat()
	d.Tools[id] = stat

	return stat
}

func newToolStat() *ToolStat {
	return &ToolStat{
		FailureFamilies: map[string]int{},
		FailureCodes:    map[string]int{},
		FormatPairs:     map[string]int{},
	}
}

func newTotals() Totals {
	return Totals{
		FailureFamilies: map[string]int{},
		FailureCodes:    map[string]int{},
		FormatPairs:     map[string]int{},
		Kinds:           map[string]int{},
	}
}

func normalizeTotals(totals Totals) Totals {
	if totals.FailureFamilies == nil {
		totals.FailureFamilies = map[string]int{}
	}
	if totals.FailureCodes == nil {
		totals.FailureCodes = map[string]int{}
	}
	if totals.FormatPairs == nil {
		totals.FormatPairs = map[string]int{}
	}
	if totals.Kinds == nil {
		totals.Kinds = map[string]int{}
	}

	return totals
}

func normalizeDays(days []Day) []Day {
	normalized := make([]Day, 0, len(days))
	seen := make(map[string]struct{}, len(days))
	for _, day := range days {
		date := strings.TrimSpace(day.Date)
		if date == "" {
			continue
		}
		if _, exists := seen[date]; exists {
			continue
		}
		seen[date] = struct{}{}
		normalized = append(normalized, normalizeDay(day, date))
	}

	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].Date < normalized[j].Date
	})

	return normalized
}

func normalizeDay(day Day, date string) Day {
	day.Date = date
	if day.Tools == nil {
		day.Tools = map[string]*ToolStat{}
	}
	for id, stat := range day.Tools {
		if stat == nil {
			day.Tools[id] = newToolStat()
			continue
		}
		if stat.FailureFamilies == nil {
			stat.FailureFamilies = map[string]int{}
		}
		if stat.FailureCodes == nil {
			stat.FailureCodes = map[string]int{}
		}
		if stat.FormatPairs == nil {
			stat.FormatPairs = map[string]int{}
		}
	}
	if day.FormatPairs == nil {
		day.FormatPairs = map[string]int{}
	}
	if day.Kinds == nil {
		day.Kinds = map[string]int{}
	}

	return day
}

func cloneDay(day Day) Day {
	cloned := day
	cloned.Tools = make(map[string]*ToolStat, len(day.Tools))
	for id, stat := range day.Tools {
		if stat == nil {
			continue
		}
		cloned.Tools[id] = cloneToolStat(*stat)
	}
	cloned.FormatPairs = cloneIntMap(day.FormatPairs)
	cloned.Kinds = cloneIntMap(day.Kinds)

	return cloned
}

func cloneToolStat(stat ToolStat) *ToolStat {
	cloned := stat
	cloned.FailureFamilies = cloneIntMap(stat.FailureFamilies)
	cloned.FailureCodes = cloneIntMap(stat.FailureCodes)
	cloned.FormatPairs = cloneIntMap(stat.FormatPairs)

	return &cloned
}

func cloneTotals(totals Totals) Totals {
	cloned := totals
	cloned.FailureFamilies = cloneIntMap(totals.FailureFamilies)
	cloned.FailureCodes = cloneIntMap(totals.FailureCodes)
	cloned.FormatPairs = cloneIntMap(totals.FormatPairs)
	cloned.Kinds = cloneIntMap(totals.Kinds)

	return cloned
}

func cloneIntMap(source map[string]int) map[string]int {
	cloned := make(map[string]int, len(source))
	for key, value := range source {
		cloned[key] = value
	}

	return cloned
}
