// Package netguard is the single choke point for every network request
// FileForge itself makes. It records host, purpose, byte count, time and source
// in a bounded local log, and it enforces Offline mode before a request can
// dial. Child processes that make their own requests (the downloader) are
// recorded at spawn time and explicitly marked as attributed, never measured.
package netguard

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/jsonstore"
)

const (
	// CodeOffline is the stable detail code of a request blocked by Offline mode.
	CodeOffline = "NETWORK_OFFLINE"

	// Purposes are the fixed labels the egress log stores. They describe why a
	// request was made; they never contain a URL.
	PurposeUpdate       = "update"
	PurposeToolDownload = "tool-download"
	PurposeRemoteImage  = "remote-image"
	PurposeWebDownload  = "web-download"
	PurposeWebProbe     = "web-probe"

	// Sources distinguish a request FileForge made from one a child process made.
	SourceGo           = "go"
	SourceChildProcess = "child-process"

	DefaultRetentionDays = 90
	DefaultCapacity      = 500

	privacyFileName = "privacy.json"
)

// Config configures the process-wide guard. Path empty keeps the log in memory
// (tests); the app configures DefaultPath at startup.
type Config struct {
	Path      string
	Capacity  int
	Retention time.Duration
	// Now overrides the clock in tests.
	Now func() time.Time
}

type persistedState struct {
	Offline bool                  `json:"offline"`
	Entries []models.PrivacyEntry `json:"entries"`
}

type guard struct {
	mu        sync.Mutex
	offline   bool
	entries   []models.PrivacyEntry
	capacity  int
	retention time.Duration
	now       func() time.Time
	store     *jsonstore.Store
}

var currentGuard = newGuard(Config{})

func newGuard(cfg Config) *guard {
	capacity := cfg.Capacity
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	retention := cfg.Retention
	if retention <= 0 {
		retention = DefaultRetentionDays * 24 * time.Hour
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	g := &guard{
		capacity:  capacity,
		retention: retention,
		now:       now,
	}

	path := strings.TrimSpace(cfg.Path)
	if path != "" {
		g.store = jsonstore.New(path, jsonstore.Options{Debounce: 200 * time.Millisecond})
		g.load(path)
	}

	return g
}

// Configure installs the process-wide guard. The app calls it once at startup;
// tests call it with a temporary path.
func Configure(cfg Config) error {
	g := newGuard(cfg)
	g.mu.Lock()
	g.pruneLocked()
	g.mu.Unlock()
	currentGuard = g

	return nil
}

// DefaultPath is os.UserConfigDir()/fileforge/privacy.json, with a repo-local
// fallback when the platform config directory is unavailable.
func DefaultPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return filepath.Join(".", ".fileforge", privacyFileName)
	}

	return filepath.Join(configDir, "fileforge", privacyFileName)
}

func (g *guard) load(path string) {
	var state persistedState
	if err := jsonstore.Load(path, &state); err != nil {
		return
	}
	g.offline = state.Offline
	g.entries = sanitizeEntries(state.Entries)
}

// Offline reports whether Offline mode is on.
func Offline() bool {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.offline
}

// SetOffline toggles Offline mode and persists it with the log.
func SetOffline(enabled bool) error {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	g.offline = enabled
	g.pruneLocked()

	return g.persistLocked()
}

// RetentionDays is the configured retention window in whole days.
func RetentionDays() int {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	return int(g.retention / (24 * time.Hour))
}

// Entries returns the log newest first. The slice never aliases the guard.
func Entries() []models.PrivacyEntry {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	g.pruneLocked()

	return newestFirst(g.entries)
}

// Snapshot returns the Settings → Privacy state. queuedDownloads is supplied by
// the service, which can see the job engine.
func Snapshot(queuedDownloads int) models.PrivacyState {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	g.pruneLocked()
	entries := newestFirst(g.entries)
	if entries == nil {
		entries = []models.PrivacyEntry{}
	}

	return models.PrivacyState{
		Offline:         g.offline,
		RetentionDays:   int(g.retention / (24 * time.Hour)),
		Entries:         entries,
		QueuedDownloads: queuedDownloads,
	}
}

// Clear empties the log but keeps Offline mode.
func Clear() error {
	g := currentGuard
	g.mu.Lock()
	defer g.mu.Unlock()

	g.entries = nil

	return g.persistLocked()
}

// record appends one operation, prunes, caps and persists.
func (g *guard) record(entry models.PrivacyEntry) {
	if strings.TrimSpace(entry.Host) == "" {
		return
	}
	if entry.At <= 0 {
		entry.At = g.now().UnixMilli()
	}
	entry.Host = strings.ToLower(strings.TrimSpace(entry.Host))
	entry.Purpose = normalizePurpose(entry.Purpose)
	entry.Source = normalizeSource(entry.Source)

	g.mu.Lock()
	defer g.mu.Unlock()

	g.entries = append(g.entries, entry)
	g.pruneLocked()
	if err := g.persistLocked(); err != nil {
		log.Printf("netguard.persist.failed err=%v", err)
	}
}

func (g *guard) persistLocked() error {
	if g.store == nil {
		return nil
	}
	payload, err := json.MarshalIndent(persistedState{Offline: g.offline, Entries: g.entries}, "", "  ")
	if err != nil {
		return err
	}

	return g.store.SaveNow(payload)
}

func (g *guard) pruneLocked() {
	cutoff := g.now().Add(-g.retention).UnixMilli()
	kept := g.entries[:0]
	for _, entry := range g.entries {
		if entry.At >= cutoff {
			kept = append(kept, entry)
		}
	}
	if len(kept) > g.capacity {
		kept = kept[len(kept)-g.capacity:]
	}
	g.entries = kept
}

func sanitizeEntries(entries []models.PrivacyEntry) []models.PrivacyEntry {
	cleaned := make([]models.PrivacyEntry, 0, len(entries))
	for _, entry := range entries {
		host := strings.ToLower(strings.TrimSpace(entry.Host))
		if host == "" {
			continue
		}
		entry.Host = host
		entry.Purpose = normalizePurpose(entry.Purpose)
		entry.Source = normalizeSource(entry.Source)
		cleaned = append(cleaned, entry)
	}

	return cleaned
}

func newestFirst(entries []models.PrivacyEntry) []models.PrivacyEntry {
	out := make([]models.PrivacyEntry, len(entries))
	for index, entry := range entries {
		out[len(entries)-1-index] = entry
	}

	return out
}

func normalizePurpose(purpose string) string {
	trimmed := strings.ToLower(strings.TrimSpace(purpose))
	if trimmed == "" {
		return "unknown"
	}

	return trimmed
}

func normalizeSource(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), SourceChildProcess) {
		return SourceChildProcess
	}

	return SourceGo
}
