package jobhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	defaultMaxEntries = 50
	defaultMaxOutputs = 500

	defaultTrashMaxBytes int64 = 1 << 30 // 1 GiB
	defaultTrashMaxAge         = 30 * 24 * time.Hour

	dirPermissions  = 0o755
	filePermissions = 0o644

	historyFileName       = "job_history.json"
	legacyHistoryFileName = "job_history_v1.json"
	trashDirName          = "trash"

	reasonMissing  = "file is missing"
	reasonModified = "modified after conversion"
)

// Store keeps a capped, persisted history of terminal jobs and the output
// fingerprints needed to undo them. Undo moves untouched outputs to an
// app-managed trash directory; the app never deletes a user file.
type Store struct {
	// mu guards the in-memory entries. File I/O and JSON writes never run
	// under this lock, so readers are never blocked by disk work.
	mu sync.RWMutex
	// opMu serializes mutable operations (record, undo, restore, empty trash,
	// retention) so each operation observes and applies one consistent change.
	opMu sync.Mutex
	// writeMu serializes JSON writes and preserves snapshot order.
	writeMu sync.Mutex

	path       string
	trashRoot  string
	maxEntries int
	maxOutputs int

	trashMaxBytes int64
	trashMaxAge   time.Duration

	entries []models.JobHistoryEntry
	rename  func(oldPath, newPath string) error
}

// DefaultPath returns the persisted history location:
// os.UserConfigDir()/fileforge/job_history.json, with a repo-local fallback
// when the platform config directory is unavailable.
func DefaultPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return filepath.Join(".", ".fileforge", historyFileName)
	}

	return filepath.Join(configDir, "fileforge", historyFileName)
}

// NewStore loads the history at path, tolerating a missing or malformed file.
func NewStore(path string) *Store {
	return newStore(path, defaultMaxEntries, defaultMaxOutputs)
}

func newStore(path string, maxEntries, maxOutputs int) *Store {
	store := &Store{
		path:          strings.TrimSpace(path),
		maxEntries:    maxEntries,
		maxOutputs:    maxOutputs,
		trashMaxBytes: defaultTrashMaxBytes,
		trashMaxAge:   defaultTrashMaxAge,
		rename:        os.Rename,
	}
	if store.path != "" {
		store.trashRoot = filepath.Join(filepath.Dir(store.path), trashDirName)
		store.migrateLegacyFile()
	}
	store.load()
	if err := store.retainTrash(); err != nil {
		log.Printf("jobhistory.retention.failed err=%v", err)
	}
	return store
}

// migrateLegacyFile copies the versioned history file to the unversioned name
// when the store uses the current default filename. The legacy file is kept so
// no user data is lost; a missing legacy file is a no-op.
func (s *Store) migrateLegacyFile() {
	if filepath.Base(s.path) != historyFileName {
		return
	}

	legacyPath := filepath.Join(filepath.Dir(s.path), legacyHistoryFileName)
	if err := fsx.MigrateFile(legacyPath, s.path, filePermissions); err != nil {
		log.Printf("jobhistory.migration.failed path=%s err=%v", s.path, err)
	}
}

// SetTrashRetention configures the limits applied to the app trash. A
// non-positive maxBytes or maxAge disables that limit. The defaults are 1 GiB
// and 30 days.
func (s *Store) SetTrashRetention(maxBytes int64, maxAge time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.trashMaxBytes = maxBytes
	s.trashMaxAge = maxAge
}

func (s *Store) configured() bool {
	return s.path != ""
}

// RecordJob records the successful outputs of a terminal job. Non-terminal
// snapshots and jobs without existing outputs are ignored. A job id is
// recorded at most once.
func (s *Store) RecordJob(job models.JobResult) {
	s.RecordJobWithTarget(job, 0)
}

// RecordJobWithTarget records a terminal job and the target size it requested.
// Persisting the target next to the outputs keeps a finished job verifiable
// after a restart, when the engine no longer holds the original request.
func (s *Store) RecordJobWithTarget(job models.JobResult, targetBytes int64) {
	if !isTerminalStatus(job.Status) {
		return
	}

	s.record(job.JobID, job.ToolID, successfulOutputs(job), job.EndedAt, targetBytes)
}

// RecordOutputs records explicit outputs for jobs that do not run through the
// job engine, such as recipe runs. The same fingerprint and dedupe rules as
// RecordJob apply.
func (s *Store) RecordOutputs(jobID, toolID string, outputs []string) {
	s.record(jobID, toolID, outputs, time.Now().UnixMilli(), 0)
}

// RenameToolID is the in-place batch rename tool. Its history entries carry a
// RestorePath on every output and are undone by renaming the file back, never
// by moving it to the trash (D5): trashing a file the user just renamed would
// break the folder they are working in. The id is the only discriminator the
// persisted history needs, so the public history JSON keeps its shape.
const RenameToolID = "tool.files.rename"

// MoveRecord is one file an operation moved without producing a new output,
// such as an organize rule. Destination is where the file is now; Source is
// where it must go back on restore.
type MoveRecord struct {
	Source      string
	Destination string
}

// RecordMoves records successful moves so the existing undo workflow can revert
// them: Undo moves the destination to the app trash, and Restore puts the file
// back at its original source path. The destination fingerprint is captured
// now, so a file modified after the move is never trashed by undo.
func (s *Store) RecordMoves(jobID, toolID string, moves []MoveRecord) {
	if !s.configured() {
		return
	}

	records := make([]models.JobOutputRecord, 0, len(moves))
	seen := make(map[string]struct{}, len(moves))
	for _, move := range moves {
		destination := strings.TrimSpace(move.Destination)
		source := strings.TrimSpace(move.Source)
		if destination == "" || source == "" {
			continue
		}
		path := filepath.Clean(destination)
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}

		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		records = append(records, models.JobOutputRecord{
			Path:        path,
			SizeBytes:   info.Size(),
			ModifiedAt:  info.ModTime().UnixMilli(),
			RestorePath: filepath.Clean(source),
		})
	}
	if len(records) == 0 {
		return
	}

	s.insertEntry(models.JobHistoryEntry{
		JobID:     strings.TrimSpace(jobID),
		ToolID:    toolID,
		CreatedAt: time.Now().UnixMilli(),
		Outputs:   records,
	})
}

func (s *Store) record(jobID, toolID string, outputs []string, createdAt, targetBytes int64) {
	if !s.configured() {
		return
	}

	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return
	}

	records := fingerprintOutputs(outputs)
	if len(records) == 0 {
		return
	}
	if createdAt <= 0 {
		createdAt = time.Now().UnixMilli()
	}

	s.insertEntry(models.JobHistoryEntry{
		JobID:       jobID,
		ToolID:      toolID,
		CreatedAt:   createdAt,
		TargetBytes: targetBytes,
		Outputs:     records,
	})
}

// insertEntry prepends one entry unless its job id is already recorded, then
// persists the snapshot. A job id is recorded at most once.
func (s *Store) insertEntry(entry models.JobHistoryEntry) {
	jobID := strings.TrimSpace(entry.JobID)
	if jobID == "" || len(entry.Outputs) == 0 {
		return
	}
	entry.JobID = jobID

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	if s.findIndexLocked(jobID) >= 0 {
		s.mu.Unlock()
		return
	}

	s.entries = append([]models.JobHistoryEntry{entry}, s.entries...)
	s.pruneLocked()
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	if err := s.saveSnapshot(snapshot); err != nil {
		log.Printf("jobhistory.persist.failed path=%s jobId=%s err=%v", s.path, jobID, err)
	}
}

// List returns recorded jobs newest first.
func (s *Store) List() []models.JobHistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.snapshotEntriesLocked()
}

// Get returns a deep copy of one recorded job. It lets callers verify jobs
// whose engine state has already been evicted from memory.
func (s *Store) Get(jobID string) (models.JobHistoryEntry, bool) {
	trimmed := strings.TrimSpace(jobID)
	if trimmed == "" {
		return models.JobHistoryEntry{}, false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	index := s.findIndexLocked(trimmed)
	if index < 0 {
		return models.JobHistoryEntry{}, false
	}

	return cloneEntry(s.entries[index]), true
}

// renameUndoItem is one file an undo must move from its current name back to
// its original name.
type renameUndoItem struct {
	current  string
	original string
}

// undoRenames reverses an in-place rename set. It is all-or-nothing: every
// current file must still match its recorded fingerprint, otherwise nothing is
// touched and the changed files are reported. A successful undo parks every
// file at a temporary name and then renames it back, which keeps permutations
// (a→b and b→a) safe; no file ever enters the trash.
func (s *Store) undoRenames(entry models.JobHistoryEntry) models.UndoResult {
	result := newUndoResult()

	items := make([]renameUndoItem, 0, len(entry.Outputs))
	total := 0
	for _, output := range entry.Outputs {
		if output.Undone {
			continue
		}
		total++
		original := strings.TrimSpace(output.RestorePath)
		if original == "" {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: output.Path, Reason: "the entry has no original name"})
			continue
		}
		items = append(items, renameUndoItem{current: output.Path, original: original})
	}

	if len(result.Skipped) > 0 {
		result.Message = renameUndoRefusal(result.Skipped, total)
		return result
	}
	if len(items) == 0 {
		result.Success = true
		result.Message = "job is already undone"
		return result
	}

	currentKeys := make(map[string]struct{}, len(items))
	for _, item := range items {
		currentKeys[fsx.HostPathKey(item.current)] = struct{}{}
	}

	for _, item := range items {
		index := findOutputIndex(&entry, item.current)
		if index < 0 {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.current, Reason: "the entry does not match the recorded rename"})
			continue
		}
		output := entry.Outputs[index]

		info, err := os.Stat(item.current)
		if err != nil {
			reason := reasonMissing
			if !errors.Is(err, os.ErrNotExist) {
				reason = fmt.Sprintf("file cannot be accessed: %v", err)
			}
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.original, Reason: reason})
			continue
		}
		if !info.Mode().IsRegular() {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.original, Reason: "path is not a regular file"})
			continue
		}
		if !matchesFingerprint(info, output) {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.original, Reason: reasonModified})
			continue
		}
		if _, err := os.Lstat(item.original); err == nil {
			if fsx.SameFile(item.original, item.current) {
				continue
			}
			if _, movesToo := currentKeys[fsx.HostPathKey(item.original)]; movesToo {
				continue
			}
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.original, Reason: "the original name is taken"})
		} else if !errors.Is(err, os.ErrNotExist) {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: item.original, Reason: fmt.Sprintf("the original name cannot be checked: %v", err)})
		}
	}

	if len(result.Skipped) > 0 {
		result.Message = renameUndoRefusal(result.Skipped, total)
		return result
	}

	// Phase 1: park every file at a temporary name so every original name is
	// free. Phase 2: move each parked file to its original name.
	tempPaths := make([]string, len(items))
	restored := make([]bool, len(items))
	for index, item := range items {
		tempPath, err := reserveRenameUndoTemp(filepath.Dir(item.current))
		if err != nil {
			renameUndoRollback(s, items, tempPaths, restored)
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   item.original,
				Reason: fmt.Sprintf("could not reserve a temporary name: %v", err),
			})
			result.Message = renameUndoRefusal(result.Skipped, total)
			return result
		}
		if err := s.rename(item.current, tempPath); err != nil {
			_ = os.Remove(tempPath)
			renameUndoRollback(s, items, tempPaths, restored)
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   item.original,
				Reason: fmt.Sprintf("could not park the file: %v", err),
			})
			result.Message = renameUndoRefusal(result.Skipped, total)
			return result
		}
		tempPaths[index] = tempPath
	}

	for index, item := range items {
		if err := s.rename(tempPaths[index], item.original); err != nil {
			renameUndoRollback(s, items, tempPaths, restored)
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   item.original,
				Reason: fmt.Sprintf("could not rename the file back: %v", err),
			})
			result.Message = renameUndoRefusal(result.Skipped, total)
			return result
		}
		restored[index] = true
		result.Moved = append(result.Moved, item.original)
	}

	s.mu.Lock()
	liveIndex := s.findIndexLocked(entry.JobID)
	if liveIndex < 0 {
		s.mu.Unlock()
		result.Message = fmt.Sprintf("job '%s' is not in history", entry.JobID)
		return result
	}
	liveEntry := &s.entries[liveIndex]
	for _, item := range items {
		targetIndex := findOutputIndex(liveEntry, item.current)
		if targetIndex < 0 {
			continue
		}
		liveEntry.Outputs[targetIndex].Undone = true
	}
	liveEntry.Undone = allUndone(liveEntry.Outputs)
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	result.Success = true
	if err := s.saveSnapshot(snapshot); err != nil {
		result.Success = false
		result.Message = fmt.Sprintf("renamed %d files back, but the history could not be saved: %v", len(items), err)
		return result
	}

	result.Message = fmt.Sprintf("renamed %d %s back", len(items), pluralize("file", len(items)))

	return result
}

// renameUndoRollback returns every file to the name it had before the undo
// started. Restored files are parked again first, so no rename can ever land on
// an occupied name; it is best effort, and a path that cannot be moved is left
// where it is instead of risking an overwrite.
func renameUndoRollback(s *Store, items []renameUndoItem, tempPaths []string, restored []bool) {
	for index := range items {
		if !restored[index] || tempPaths[index] == "" {
			continue
		}
		if err := s.rename(items[index].original, tempPaths[index]); err != nil {
			tempPaths[index] = ""
			continue
		}
		restored[index] = false
	}

	for index := len(items) - 1; index >= 0; index-- {
		location := tempPaths[index]
		if location == "" {
			continue
		}
		// Never overwrite a file that appeared while the undo was running.
		if _, err := os.Lstat(items[index].current); err == nil && !fsx.SameFile(items[index].current, location) {
			continue
		}
		_ = s.rename(location, items[index].current)
	}
}

func renameUndoRefusal(skipped []models.UndoSkipped, total int) string {
	names := make([]string, 0, 3)
	for _, item := range skipped {
		if len(names) == 3 {
			break
		}
		names = append(names, filepath.Base(item.Path))
	}
	if len(names) == 0 {
		return "rename undo refused; nothing was changed"
	}

	return fmt.Sprintf("rename undo refused: %d of %d file(s) cannot be renamed back (%s); nothing was changed", len(skipped), total, strings.Join(names, ", "))
}

func reserveRenameUndoTemp(dir string) (string, error) {
	file, err := os.CreateTemp(dir, ".fileforge-undo-*"+".tmp")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Remove(name); err != nil {
		return "", err
	}

	return name, nil
}

// Undo moves every untouched output of a recorded job to the app trash.
// Outputs that are missing, are not regular files, or no longer match their
// recorded size and modification time are skipped and reported, never moved.
//
// File I/O runs outside the data lock: the entry is snapshotted, inspected and
// moved, then re-found and updated under the lock before the snapshot is
// persisted. Concurrent readers never wait for a file move or fsync.
func (s *Store) Undo(jobID string) models.UndoResult {
	jobID = strings.TrimSpace(jobID)

	result := newUndoResult()
	if !s.configured() {
		result.Message = "job history is not configured"
		return result
	}
	if jobID == "" {
		result.Message = "job id is required"
		return result
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.RLock()
	index := s.findIndexLocked(jobID)
	if index < 0 {
		s.mu.RUnlock()
		result.Message = fmt.Sprintf("job '%s' is not in history", jobID)
		return result
	}
	entry := cloneEntry(s.entries[index])
	s.mu.RUnlock()

	if len(entry.Outputs) == 0 {
		result.Message = "job has no recorded outputs"
		return result
	}

	if entry.ToolID == RenameToolID {
		return s.undoRenames(entry)
	}

	pending := 0
	for _, output := range entry.Outputs {
		if !output.Undone {
			pending++
		}
	}
	if pending == 0 {
		result.Success = true
		result.Message = "job is already undone"
		return result
	}

	type movedOutput struct {
		path      string
		trashPath string
	}
	moved := make([]movedOutput, 0, len(entry.Outputs))

	for outputIndex := range entry.Outputs {
		output := &entry.Outputs[outputIndex]
		if output.Undone {
			continue
		}

		info, err := os.Stat(output.Path)
		if err != nil {
			reason := reasonMissing
			if !errors.Is(err, os.ErrNotExist) {
				reason = fmt.Sprintf("file cannot be accessed: %v", err)
			}
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: output.Path, Reason: reason})
			continue
		}
		if !info.Mode().IsRegular() {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: output.Path, Reason: "path is not a regular file"})
			continue
		}
		if !matchesFingerprint(info, *output) {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: output.Path, Reason: reasonModified})
			continue
		}

		trashPath := s.trashPathFor(entry.JobID, outputIndex, output.Path)
		if err := os.MkdirAll(filepath.Dir(trashPath), dirPermissions); err != nil {
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   output.Path,
				Reason: fmt.Sprintf("could not create trash folder: %v", err),
			})
			continue
		}
		if err := moveFile(output.Path, trashPath, s.rename); err != nil {
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   output.Path,
				Reason: fmt.Sprintf("could not move file to trash: %v", err),
			})
			continue
		}

		moved = append(moved, movedOutput{path: output.Path, trashPath: trashPath})
		result.Moved = append(result.Moved, output.Path)
	}

	if len(moved) == 0 {
		result.Message = undoMessage(0, len(entry.Outputs), len(result.Skipped))
		return result
	}

	s.mu.Lock()
	liveIndex := s.findIndexLocked(jobID)
	if liveIndex < 0 {
		s.mu.Unlock()
		// The files are already in the trash and are reported as moved, but
		// there is no entry left to update or persist.
		result.Message = fmt.Sprintf("job '%s' is not in history", jobID)
		return result
	}

	liveEntry := &s.entries[liveIndex]
	for _, item := range moved {
		targetIndex := findOutputIndex(liveEntry, item.path)
		if targetIndex < 0 {
			continue
		}
		target := &liveEntry.Outputs[targetIndex]
		if target.Undone || target.TrashedPath != "" {
			continue
		}
		target.TrashedPath = item.trashPath
		target.Undone = true
	}
	liveEntry.Undone = allUndone(liveEntry.Outputs)
	liveEntry.TrashEmptied = false
	total := len(liveEntry.Outputs)
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	result.Success = true
	if err := s.saveSnapshot(snapshot); err != nil {
		result.Success = false
		result.Message = appendMessage(undoMessage(len(result.Moved), total, len(result.Skipped)),
			fmt.Sprintf("history could not be saved: %v", err))
		return result
	}
	if err := s.retainTrash(); err != nil {
		log.Printf("jobhistory.retention.failed err=%v", err)
	}

	result.Message = undoMessage(len(result.Moved), total, len(result.Skipped))
	return result
}

// Restore moves trashed outputs back to their original paths. For a moved file
// recorded with a RestorePath, the original path is where the file came from,
// not where the move put it. A destination that already exists is never
// overwritten; the trashed copy stays in place and the conflict is reported.
//
// Like Undo, file I/O runs outside the data lock and the entry is re-found
// before its snapshot is persisted.
func (s *Store) Restore(jobID string) models.UndoResult {
	jobID = strings.TrimSpace(jobID)

	result := newUndoResult()
	if !s.configured() {
		result.Message = "job history is not configured"
		return result
	}
	if jobID == "" {
		result.Message = "job id is required"
		return result
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.RLock()
	index := s.findIndexLocked(jobID)
	if index < 0 {
		s.mu.RUnlock()
		result.Message = fmt.Sprintf("job '%s' is not in history", jobID)
		return result
	}
	entry := cloneEntry(s.entries[index])
	s.mu.RUnlock()

	hasTrashed := false
	for _, output := range entry.Outputs {
		if strings.TrimSpace(output.TrashedPath) != "" {
			hasTrashed = true
			break
		}
	}
	if !hasTrashed {
		if entry.TrashEmptied {
			result.Message = "the trash for this job was emptied; files cannot be restored"
			return result
		}
		result.Message = "job has nothing to restore"
		return result
	}

	type restoredOutput struct {
		recordPath string
		restoredTo string
		trashPath  string
	}
	restored := make([]restoredOutput, 0, len(entry.Outputs))

	for outputIndex := range entry.Outputs {
		output := &entry.Outputs[outputIndex]
		trashPath := strings.TrimSpace(output.TrashedPath)
		if trashPath == "" {
			continue
		}

		restorePath := strings.TrimSpace(output.RestorePath)
		if restorePath == "" {
			restorePath = output.Path
		}

		if _, err := os.Stat(restorePath); err == nil {
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: restorePath, Reason: "destination already exists"})
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   restorePath,
				Reason: fmt.Sprintf("destination cannot be checked: %v", err),
			})
			continue
		}

		if _, err := os.Stat(trashPath); err != nil {
			reason := "file is missing from trash"
			if !errors.Is(err, os.ErrNotExist) {
				reason = fmt.Sprintf("trashed file cannot be accessed: %v", err)
			}
			result.Skipped = append(result.Skipped, models.UndoSkipped{Path: restorePath, Reason: reason})
			continue
		}

		if err := os.MkdirAll(filepath.Dir(restorePath), dirPermissions); err != nil {
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   restorePath,
				Reason: fmt.Sprintf("could not create destination folder: %v", err),
			})
			continue
		}
		if err := moveFile(trashPath, restorePath, s.rename); err != nil {
			result.Skipped = append(result.Skipped, models.UndoSkipped{
				Path:   restorePath,
				Reason: fmt.Sprintf("could not restore file: %v", err),
			})
			continue
		}

		restored = append(restored, restoredOutput{
			recordPath: output.Path,
			restoredTo: restorePath,
			trashPath:  trashPath,
		})
		result.Moved = append(result.Moved, restorePath)
	}

	if len(restored) == 0 {
		result.Message = restoreMessage(0, len(result.Skipped))
		return result
	}

	s.mu.Lock()
	liveIndex := s.findIndexLocked(jobID)
	if liveIndex < 0 {
		s.mu.Unlock()
		// The files are already back at their original paths and are reported
		// as restored, but there is no entry left to update or persist.
		result.Message = fmt.Sprintf("job '%s' is not in history", jobID)
		return result
	}

	liveEntry := &s.entries[liveIndex]
	for _, item := range restored {
		targetIndex := findOutputIndex(liveEntry, item.recordPath)
		if targetIndex < 0 {
			continue
		}
		target := &liveEntry.Outputs[targetIndex]
		if target.TrashedPath != item.trashPath {
			continue
		}
		target.TrashedPath = ""
		target.Undone = false
	}
	liveEntry.Undone = allUndone(liveEntry.Outputs)
	liveEntry.TrashEmptied = false
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	result.Success = true
	if err := s.saveSnapshot(snapshot); err != nil {
		result.Success = false
		result.Message = appendMessage(restoreMessage(len(result.Moved), len(result.Skipped)),
			fmt.Sprintf("history could not be saved: %v", err))
		return result
	}

	result.Message = restoreMessage(len(result.Moved), len(result.Skipped))
	return result
}

// EmptyTrash permanently removes the app trash directory. History entries stay
// for the audit trail: entries that had trashed files are marked TrashEmptied,
// their per-output trash paths are cleared, and the outputs stay marked undone
// because the files no longer exist.
func (s *Store) EmptyTrash() error {
	if !s.configured() {
		return errors.New("jobhistory: history path is not configured")
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	if err := os.RemoveAll(s.trashRoot); err != nil {
		return fmt.Errorf("jobhistory: empty trash: %w", err)
	}

	// The root is usually gone by now, so retention finds nothing to prune.
	// It still runs here because another process may have recreated trash
	// entries for the same history file between the removal and this point.
	if err := s.retainTrash(); err != nil {
		log.Printf("jobhistory.retention.failed err=%v", err)
	}

	s.mu.Lock()
	for index := range s.entries {
		entry := &s.entries[index]
		touched := false
		for outputIndex := range entry.Outputs {
			output := &entry.Outputs[outputIndex]
			if output.TrashedPath == "" {
				continue
			}
			output.TrashedPath = ""
			output.Undone = true
			touched = true
		}
		if touched {
			entry.TrashEmptied = true
			entry.Undone = allUndone(entry.Outputs)
		}
	}
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	if err := s.saveSnapshot(snapshot); err != nil {
		return fmt.Errorf("jobhistory: persist after empty trash: %w", err)
	}

	return nil
}

// TrashStats counts the regular files currently in the app trash and sums
// their sizes. It walks the trash root instead of reading history, so files
// whose history entry was pruned are still counted. A missing trash directory
// is an empty trash, not an error.
func (s *Store) TrashStats() (int, int64, error) {
	root := strings.TrimSpace(s.trashRoot)
	if root == "" {
		return 0, 0, nil
	}

	files := 0
	var bytes int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			if errors.Is(infoErr, os.ErrNotExist) {
				return nil
			}
			return infoErr
		}
		if !info.Mode().IsRegular() {
			return nil
		}

		files++
		bytes += info.Size()

		return nil
	})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("count trash files: %w", err)
	}

	return files, bytes, nil
}

func (s *Store) load() {
	if !s.configured() {
		s.entries = []models.JobHistoryEntry{}
		return
	}

	content, err := os.ReadFile(s.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("jobhistory.load.failed path=%s err=%v", s.path, err)
		}
		s.entries = []models.JobHistoryEntry{}
		return
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		s.entries = []models.JobHistoryEntry{}
		return
	}

	entries := make([]models.JobHistoryEntry, 0)
	if err := json.Unmarshal(content, &entries); err != nil {
		log.Printf("jobhistory.load.malformed path=%s err=%v", s.path, err)
		s.entries = []models.JobHistoryEntry{}
		return
	}

	s.entries = normalizeEntries(entries)
	s.pruneLocked()
}

func normalizeEntries(entries []models.JobHistoryEntry) []models.JobHistoryEntry {
	normalized := make([]models.JobHistoryEntry, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		jobID := strings.TrimSpace(entry.JobID)
		if jobID == "" {
			continue
		}
		if _, exists := seen[jobID]; exists {
			continue
		}
		seen[jobID] = struct{}{}

		entry.JobID = jobID
		if entry.Outputs == nil {
			entry.Outputs = []models.JobOutputRecord{}
		}
		normalized = append(normalized, entry)
	}

	return normalized
}

func (s *Store) pruneLocked() {
	if s.maxEntries > 0 && len(s.entries) > s.maxEntries {
		s.entries = s.entries[:s.maxEntries]
	}
	if s.maxOutputs <= 0 {
		return
	}

	total := 0
	for _, entry := range s.entries {
		total += len(entry.Outputs)
	}
	for total > s.maxOutputs && len(s.entries) > 1 {
		oldest := s.entries[len(s.entries)-1]
		total -= len(oldest.Outputs)
		s.entries = s.entries[:len(s.entries)-1]
	}
}

// trashUnit is one removable entry under the trash root: a job directory or a
// stray top-level file.
type trashUnit struct {
	path    string
	size    int64
	modTime time.Time
}

// retainTrash removes trash units until the configured size and age
// limits are satisfied, then updates the matching history records. It expects
// opMu to be held and never holds s.mu during filesystem work.
func (s *Store) retainTrash() error {
	if !s.configured() {
		return nil
	}

	s.mu.RLock()
	maxBytes := s.trashMaxBytes
	maxAge := s.trashMaxAge
	s.mu.RUnlock()

	if maxBytes <= 0 && maxAge <= 0 {
		return nil
	}

	units, err := scanTrashUnits(s.trashRoot)
	if err != nil {
		return fmt.Errorf("scan trash: %w", err)
	}
	if len(units) == 0 {
		return nil
	}

	prune := selectTrashPrunes(units, maxBytes, maxAge, time.Now())

	removed := make(map[string]struct{}, len(prune))
	prunedUnits := 0
	prunedBytes := int64(0)
	for _, unit := range units {
		if _, ok := prune[unit.path]; !ok {
			continue
		}
		if err := os.RemoveAll(unit.path); err != nil {
			log.Printf("jobhistory.trash.prune_failed err=%v", err)
			continue
		}
		prunedUnits++
		prunedBytes += unit.size
		removed[fsx.HostPathKey(unit.path)] = struct{}{}
	}
	if prunedUnits == 0 {
		return nil
	}
	log.Printf("jobhistory.trash.pruned units=%d bytes=%d maxBytes=%d maxAge=%s", prunedUnits, prunedBytes, maxBytes, maxAge)

	s.mu.Lock()
	changed := false
	for index := range s.entries {
		entry := &s.entries[index]
		touched := false
		for outputIndex := range entry.Outputs {
			output := &entry.Outputs[outputIndex]
			if output.TrashedPath == "" {
				continue
			}
			if _, ok := removed[fsx.HostPathKey(filepath.Dir(output.TrashedPath))]; !ok {
				continue
			}
			output.TrashedPath = ""
			output.Undone = true
			touched = true
		}
		if !touched {
			continue
		}
		entry.TrashEmptied = true
		entry.Undone = allUndone(entry.Outputs)
		changed = true
	}
	if !changed {
		s.mu.Unlock()
		return nil
	}
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	if err := s.saveSnapshot(snapshot); err != nil {
		return fmt.Errorf("persist history after trash retention: %w", err)
	}

	return nil
}

func scanTrashUnits(root string) ([]trashUnit, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	units := make([]trashUnit, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		unitPath := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			size, sizeErr := directorySize(unitPath)
			if sizeErr != nil {
				if errors.Is(sizeErr, os.ErrNotExist) {
					continue
				}
				return nil, sizeErr
			}
			units = append(units, trashUnit{path: unitPath, size: size, modTime: info.ModTime()})
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		units = append(units, trashUnit{path: unitPath, size: info.Size(), modTime: info.ModTime()})
	}

	return units, nil
}

func directorySize(root string) (int64, error) {
	total := int64(0)
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			if errors.Is(infoErr, os.ErrNotExist) {
				return nil
			}
			return infoErr
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})

	return total, err
}

// selectTrashPrunes chooses the units to remove. Expired units are pruned
// first; if the remaining size still exceeds maxBytes, the oldest units are
// pruned until the limit holds. Ties are broken by path for determinism.
func selectTrashPrunes(units []trashUnit, maxBytes int64, maxAge time.Duration, now time.Time) map[string]struct{} {
	ordered := make([]trashUnit, len(units))
	copy(ordered, units)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].modTime.Equal(ordered[j].modTime) {
			return ordered[i].path < ordered[j].path
		}
		return ordered[i].modTime.Before(ordered[j].modTime)
	})

	prune := make(map[string]struct{}, len(ordered))
	remainingBytes := int64(0)
	for _, unit := range ordered {
		if maxAge > 0 && now.Sub(unit.modTime) > maxAge {
			prune[unit.path] = struct{}{}
			continue
		}
		remainingBytes += unit.size
	}

	if maxBytes <= 0 {
		return prune
	}
	for _, unit := range ordered {
		if remainingBytes <= maxBytes {
			break
		}
		if _, ok := prune[unit.path]; ok {
			continue
		}
		prune[unit.path] = struct{}{}
		remainingBytes -= unit.size
	}

	return prune
}

// saveSnapshot marshals and persists one immutable history snapshot. Callers
// build the snapshot under s.mu and release it before calling, so readers are
// never blocked by encoding, fsync, or rename.
func (s *Store) saveSnapshot(entries []models.JobHistoryEntry) error {
	if !s.configured() {
		return errors.New("jobhistory: history path is not configured")
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	payload, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	if err := fsx.WriteAtomic(s.path, payload, filePermissions); err != nil {
		return fmt.Errorf("persist history: %w", err)
	}

	return nil
}

// snapshotEntriesLocked returns a deep copy of the entries. Callers must hold
// s.mu for reading or writing.
func (s *Store) snapshotEntriesLocked() []models.JobHistoryEntry {
	entries := make([]models.JobHistoryEntry, len(s.entries))
	for index, entry := range s.entries {
		entries[index] = cloneEntry(entry)
	}

	return entries
}

func cloneEntry(entry models.JobHistoryEntry) models.JobHistoryEntry {
	copied := entry
	copied.Outputs = append([]models.JobOutputRecord(nil), entry.Outputs...)
	if copied.Outputs == nil {
		copied.Outputs = []models.JobOutputRecord{}
	}

	return copied
}

func (s *Store) findIndexLocked(jobID string) int {
	for index := range s.entries {
		if s.entries[index].JobID == jobID {
			return index
		}
	}

	return -1
}

func findOutputIndex(entry *models.JobHistoryEntry, path string) int {
	for index := range entry.Outputs {
		if entry.Outputs[index].Path == path {
			return index
		}
	}

	return -1
}

func (s *Store) trashPathFor(jobID string, outputIndex int, originalPath string) string {
	const maxCollisionAttempts = 100

	jobDir := filepath.Join(s.trashRoot, safePathComponent(jobID))
	base := safePathComponent(filepath.Base(originalPath))
	for attempt := 0; attempt <= maxCollisionAttempts; attempt++ {
		name := fmt.Sprintf("%d-%s", outputIndex, base)
		if attempt > 0 {
			name = fmt.Sprintf("%d-%s.%d", outputIndex, base, attempt)
		}

		candidate := filepath.Join(jobDir, name)
		_, err := os.Stat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate
		}
		if err != nil {
			// The path cannot be inspected; return it so the move reports the
			// real problem instead of hiding it behind a renamed candidate.
			return candidate
		}
	}

	return filepath.Join(jobDir, fmt.Sprintf("%d-%s.%d", outputIndex, base, maxCollisionAttempts+1))
}

func safePathComponent(value string) string {
	cleaned := filepath.Base(filepath.Clean(strings.TrimSpace(value)))
	if cleaned == "" || cleaned == "." || cleaned == ".." || cleaned == string(filepath.Separator) {
		return "item"
	}

	return cleaned
}

func isTerminalStatus(status string) bool {
	switch status {
	case models.JobStatusSuccess,
		models.JobStatusPartialSuccess,
		models.JobStatusFailed,
		models.JobStatusCancelled,
		models.JobStatusInterrupted:
		return true
	default:
		return false
	}
}

func successfulOutputs(job models.JobResult) []string {
	outputs := make([]string, 0, len(job.Items))
	for _, item := range job.Items {
		if !item.Success {
			continue
		}
		if len(item.Outputs) > 0 {
			outputs = append(outputs, item.Outputs...)
			continue
		}
		outputs = append(outputs, item.OutputPath)
	}

	return outputs
}

// fingerprintOutputs dedupes, normalizes and stats output paths. Missing or
// non-regular paths are skipped: they cannot be undone.
func fingerprintOutputs(outputs []string) []models.JobOutputRecord {
	records := make([]models.JobOutputRecord, 0, len(outputs))
	seen := make(map[string]struct{}, len(outputs))
	for _, output := range outputs {
		trimmed := strings.TrimSpace(output)
		if trimmed == "" {
			continue
		}
		path := filepath.Clean(trimmed)
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}

		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		records = append(records, models.JobOutputRecord{
			Path:       path,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UnixMilli(),
		})
	}

	return records
}

func matchesFingerprint(info os.FileInfo, output models.JobOutputRecord) bool {
	if info.Size() != output.SizeBytes {
		return false
	}
	if output.ModifiedAt <= 0 {
		return true
	}

	return info.ModTime().UnixMilli() == output.ModifiedAt
}

func allUndone(outputs []models.JobOutputRecord) bool {
	if len(outputs) == 0 {
		return false
	}
	for _, output := range outputs {
		if !output.Undone {
			return false
		}
	}

	return true
}

func newUndoResult() models.UndoResult {
	return models.UndoResult{
		Moved:   []string{},
		Skipped: []models.UndoSkipped{},
	}
}

func undoMessage(moved, total, skipped int) string {
	switch {
	case moved == 0 && skipped == 0:
		return "no outputs were moved"
	case moved == 0:
		return fmt.Sprintf("no outputs were moved; skipped %d of %d", skipped, total)
	case skipped == 0:
		return fmt.Sprintf("moved %d %s to trash", moved, pluralize("output", moved))
	default:
		return fmt.Sprintf("moved %d of %d outputs to trash; skipped %d", moved, total, skipped)
	}
}

func restoreMessage(moved, skipped int) string {
	switch {
	case moved == 0 && skipped == 0:
		return "no outputs were restored"
	case moved == 0:
		return fmt.Sprintf("no outputs were restored; skipped %d", skipped)
	case skipped == 0:
		return fmt.Sprintf("restored %d %s", moved, pluralize("output", moved))
	default:
		return fmt.Sprintf("restored %d outputs; skipped %d", moved, skipped)
	}
}

func appendMessage(message, suffix string) string {
	if strings.TrimSpace(message) == "" {
		return suffix
	}

	return message + "; " + suffix
}

func pluralize(word string, count int) string {
	if count == 1 {
		return word
	}

	return word + "s"
}

// moveFile renames src to dst and falls back to copy+remove when rename is not
// possible, which is the cross-device case on most platforms. Metadata
// (permissions, modification time) is preserved by the fallback so the
// recorded fingerprint stays valid after a round trip.
func moveFile(src, dst string, rename func(oldPath, newPath string) error) error {
	if rename != nil {
		if err := rename(src, dst); err == nil {
			return nil
		}
	}

	if err := copyFilePreservingMetadata(src, dst); err != nil {
		return fmt.Errorf("copy %s to %s: %w", src, dst, err)
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("remove source %s: %w", src, err)
	}

	return nil
}

func copyFilePreservingMetadata(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source is not a regular file")
	}

	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		_ = source.Close()
	}()

	permissions := info.Mode().Perm()
	if permissions == 0 {
		permissions = filePermissions
	}
	target, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, permissions)
	if err != nil {
		return err
	}

	if _, copyErr := io.Copy(target, source); copyErr != nil {
		_ = target.Close()
		_ = os.Remove(dst)
		return copyErr
	}
	if err := target.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}

	modified := info.ModTime()
	if err := os.Chtimes(dst, modified, modified); err != nil {
		_ = os.Remove(dst)
		return err
	}

	return nil
}
