// Package presets stores named, reusable tool option sets.
//
// A preset is a configuration, not a request: it never carries input paths or
// a destination, and applying one validates every option key and returns the
// values for the caller to re-plan with. Nothing here runs a job.
//
// The store is one versioned JSON file under the config directory. Presets are
// grouped by toolId inside it, so the desktop, the headless CLI and the MCP
// server read the same catalog.
package presets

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
	"fileforge-desktop/internal/platform/jsonstore"
	"fileforge-desktop/internal/tooloptions"
)

const (
	// presetsFileName is the persisted preset catalog written next to the
	// other user configuration files.
	presetsFileName = "presets.json"

	// exportFormatVersion versions the shareable preset file. A reader that
	// sees another value reports every entry as invalid instead of guessing at
	// an unknown shape.
	exportFormatVersion = 1

	// storeVersion versions the on-disk payload so a future shape change can
	// migrate instead of guessing.
	storeVersion = 1

	// presetIDPrefix namespaces generated ids so a store edit cannot collide
	// with a hand-written id.
	presetIDPrefix = "preset."

	// maxPresetNameLength keeps names usable in menus and selects.
	maxPresetNameLength = 80
)

// destinationOptionKeys are the option keys that name a destination. A preset
// is a reusable configuration, so a machine-specific output path would make
// the same preset produce a different plan on another machine.
var destinationOptionKeys = map[string]struct{}{
	"outputDir":  {},
	"outputPath": {},
}

// persistedPresets versions the on-disk preset catalog.
type persistedPresets struct {
	Version int                 `json:"version"`
	Presets []models.ToolPreset `json:"presets"`
}

// exportedPreset is one shareable entry. The generated id and creation time
// stay local: import always creates fresh identities unless it overwrites a
// stored name.
type exportedPreset struct {
	ToolID  string         `json:"toolId"`
	Name    string         `json:"name"`
	Options map[string]any `json:"options"`
}

// presetsExportFile is the versioned payload written by export and read by
// import.
type presetsExportFile struct {
	FormatVersion int              `json:"formatVersion"`
	ExportedAt    string           `json:"exportedAt"`
	Presets       []exportedPreset `json:"presets"`
}

// Service owns the preset catalog. ToolExists reports whether a tool is in the
// running catalog; it is injected so this package stays independent from the
// registry and headless tests can use a stub.
type Service struct {
	mu         sync.RWMutex
	presets    []models.ToolPreset
	path       string
	store      *jsonstore.Store
	toolExists func(string) bool
}

// NewService builds an in-memory catalog. Call SetPath to persist it.
func NewService(toolExists func(string) bool) *Service {
	return &Service{toolExists: toolExists}
}

// DefaultPresetsPath returns the persisted preset location:
// os.UserConfigDir()/fileforge/presets.json, with a repo-local fallback when
// the platform config directory is unavailable.
func DefaultPresetsPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return filepath.Join(".", ".fileforge", presetsFileName)
	}

	return filepath.Join(configDir, "fileforge", presetsFileName)
}

// SetPath configures the preset store. It is called once at wiring time and
// again after the store is replaced in tests. An empty path keeps the catalog
// in memory only.
func (s *Service) SetPath(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}

	s.mu.Lock()
	s.path = path
	s.store = jsonstore.New(path, jsonstore.Options{
		Debounce: jsonstore.DefaultDebounce,
		OnError: func(err error) {
			log.Printf("presets.persistence.write.failed path=%s err=%v", path, err)
		},
	})
	s.presets = nil
	s.mu.Unlock()

	s.load(path)
}

// load reads the persisted catalog. A missing, corrupt or unknown-version file
// starts empty and is logged, so startup never fails.
func (s *Service) load(path string) {
	info, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("presets.persistence.load.failed path=%s err=%v", path, err)
		}
		return
	}
	if info.Size() == 0 {
		return
	}

	var persisted persistedPresets
	if err := jsonstore.Load(path, &persisted); err != nil {
		log.Printf("presets.persistence.load.failed path=%s err=%v", path, err)
		return
	}
	if persisted.Version != storeVersion {
		log.Printf("presets.persistence.unsupported.version path=%s version=%d", path, persisted.Version)
		return
	}

	presets := make([]models.ToolPreset, 0, len(persisted.Presets))
	for _, preset := range persisted.Presets {
		normalized, ok := normalizeStoredPreset(preset)
		if !ok {
			log.Printf("presets.persistence.skip.invalid id=%q tool=%q", preset.ID, preset.ToolID)
			continue
		}
		presets = append(presets, normalized)
	}

	s.mu.Lock()
	s.presets = presets
	s.mu.Unlock()
}

// normalizeStoredPreset trims the persisted fields and drops entries that
// cannot be addressed later.
func normalizeStoredPreset(preset models.ToolPreset) (models.ToolPreset, bool) {
	preset.ID = strings.TrimSpace(preset.ID)
	preset.ToolID = strings.TrimSpace(preset.ToolID)
	preset.Name = strings.TrimSpace(preset.Name)
	if preset.ID == "" || preset.ToolID == "" || preset.Name == "" {
		return models.ToolPreset{}, false
	}
	if preset.Options == nil {
		preset.Options = map[string]any{}
	}

	return preset, true
}

// ListPresets returns every stored preset, or only the tool's presets when a
// tool id is given. The result is sorted by name so a select never reorders
// itself between saves.
func (s *Service) ListPresets(toolID string) models.ListPresetsResponse {
	trimmed := strings.TrimSpace(toolID)

	s.mu.RLock()
	presets := make([]models.ToolPreset, 0, len(s.presets))
	for _, preset := range s.presets {
		if trimmed != "" && preset.ToolID != trimmed {
			continue
		}
		presets = append(presets, clonePreset(preset))
	}
	s.mu.RUnlock()

	sort.SliceStable(presets, func(i, j int) bool {
		left := strings.ToLower(presets[i].Name)
		right := strings.ToLower(presets[j].Name)
		if left != right {
			return left < right
		}
		return presets[i].ID < presets[j].ID
	})

	return models.ListPresetsResponse{
		Success: true,
		Message: "presets listed",
		Presets: presets,
	}
}

// SavePreset creates a preset or updates the stored one named by req.ID.
func (s *Service) SavePreset(req models.SavePresetRequest) models.PresetResponse {
	existingID := strings.TrimSpace(req.ID)
	var existing models.ToolPreset
	if existingID != "" {
		stored, found := s.presetByID(existingID)
		if !found {
			return presetFailure(newPresetError(
				"PRESET_NOT_FOUND",
				fmt.Sprintf("Preset '%s' was not found.", existingID),
				map[string]any{"presetId": existingID},
			))
		}
		existing = stored
	}

	// Editing never moves a preset to another tool; the stored tool wins.
	toolID := strings.TrimSpace(req.ToolID)
	if existingID != "" {
		toolID = existing.ToolID
	}

	toolID, name, options, presetErr := s.validate(toolID, req.Name, req.Options)
	if presetErr != nil {
		return presetFailure(presetErr)
	}

	if conflict, found := s.nameConflict(toolID, name, existingID); found {
		return presetFailure(newPresetError(
			"PRESET_NAME_CONFLICT",
			fmt.Sprintf("A preset named '%s' already exists for this tool.", conflict.Name),
			map[string]any{"presetId": conflict.ID, "name": conflict.Name, "toolId": toolID},
		))
	}

	preset := models.ToolPreset{
		ID:        existingID,
		ToolID:    toolID,
		Name:      name,
		Options:   options,
		CreatedAt: existing.CreatedAt,
	}
	if preset.ID == "" {
		preset.ID = s.nextID()
	}
	if preset.CreatedAt == 0 {
		preset.CreatedAt = time.Now().UnixMilli()
	}

	if err := s.persistPreset(preset); err != nil {
		return presetFailure(newPresetError(
			"PRESET_SAVE_FAILED",
			fmt.Sprintf("Could not save the preset: %v", err),
			map[string]any{"presetId": preset.ID},
		))
	}

	saved := clonePreset(preset)

	return models.PresetResponse{
		Success: true,
		Message: "preset saved",
		Preset:  &saved,
	}
}

// RenamePreset changes the display name of a stored preset.
func (s *Service) RenamePreset(id, name string) models.PresetResponse {
	trimmedID := strings.TrimSpace(id)
	preset, found := s.presetByID(trimmedID)
	if !found {
		return presetFailure(newPresetError(
			"PRESET_NOT_FOUND",
			fmt.Sprintf("Preset '%s' was not found.", trimmedID),
			map[string]any{"presetId": trimmedID},
		))
	}

	trimmedName, nameErr := validatePresetName(name)
	if nameErr != nil {
		return presetFailure(nameErr)
	}
	if conflict, exists := s.nameConflict(preset.ToolID, trimmedName, preset.ID); exists {
		return presetFailure(newPresetError(
			"PRESET_NAME_CONFLICT",
			fmt.Sprintf("A preset named '%s' already exists for this tool.", conflict.Name),
			map[string]any{"presetId": conflict.ID, "name": conflict.Name, "toolId": preset.ToolID},
		))
	}
	preset.Name = trimmedName

	if err := s.persistPreset(preset); err != nil {
		return presetFailure(newPresetError(
			"PRESET_SAVE_FAILED",
			fmt.Sprintf("Could not rename the preset: %v", err),
			map[string]any{"presetId": preset.ID},
		))
	}

	renamed := clonePreset(preset)

	return models.PresetResponse{
		Success: true,
		Message: "preset renamed",
		Preset:  &renamed,
	}
}

// DeletePreset permanently removes a stored preset.
func (s *Service) DeletePreset(id string) models.PresetResponse {
	trimmedID := strings.TrimSpace(id)
	if _, found := s.presetByID(trimmedID); !found {
		return presetFailure(newPresetError(
			"PRESET_NOT_FOUND",
			fmt.Sprintf("Preset '%s' was not found.", trimmedID),
			map[string]any{"presetId": trimmedID},
		))
	}

	if err := s.deletePresetRecord(trimmedID); err != nil {
		return presetFailure(newPresetError(
			"PRESET_DELETE_FAILED",
			fmt.Sprintf("Could not delete the preset: %v", err),
			map[string]any{"presetId": trimmedID},
		))
	}

	return models.PresetResponse{
		Success: true,
		Message: "preset deleted",
	}
}

// ApplyPreset validates a stored preset against the current option catalog and
// returns a copy of its values. A tool whose option keys changed since the
// preset was saved fails here with the offending key instead of reaching the
// planner.
func (s *Service) ApplyPreset(toolID, presetID string) models.ApplyPresetResponse {
	trimmedID := strings.TrimSpace(presetID)
	preset, found := s.presetByID(trimmedID)
	if !found {
		return applyFailure(newPresetError(
			"PRESET_NOT_FOUND",
			fmt.Sprintf("Preset '%s' was not found.", trimmedID),
			map[string]any{"presetId": trimmedID},
		))
	}

	trimmedTool := strings.TrimSpace(toolID)
	if trimmedTool != "" && trimmedTool != preset.ToolID {
		return applyFailure(newPresetError(
			"PRESET_TOOL_MISMATCH",
			fmt.Sprintf("Preset '%s' belongs to '%s', not '%s'.", preset.Name, preset.ToolID, trimmedTool),
			map[string]any{"presetId": preset.ID, "toolId": preset.ToolID},
		))
	}

	_, _, options, presetErr := s.validate(preset.ToolID, preset.Name, preset.Options)
	if presetErr != nil {
		return applyFailure(presetErr)
	}

	return models.ApplyPresetResponse{
		Success: true,
		Message: "preset applied",
		Options: options,
	}
}

// ResolveByName returns the validated options of the named preset for a tool.
// The match is case-insensitive because it comes from a command line or an MCP
// argument. An unknown name is a typed error.
func (s *Service) ResolveByName(toolID, name string) (map[string]any, *models.JobError) {
	trimmedTool := strings.TrimSpace(toolID)
	trimmedName := strings.TrimSpace(name)
	if trimmedTool == "" {
		return nil, newPresetError("PRESET_TOOL_REQUIRED", "A tool id is required to resolve a preset.", nil)
	}
	if trimmedName == "" {
		return nil, newPresetError("PRESET_NAME_REQUIRED", "A preset name is required.", nil)
	}

	s.mu.RLock()
	var match *models.ToolPreset
	for index := range s.presets {
		candidate := s.presets[index]
		if candidate.ToolID != trimmedTool {
			continue
		}
		if strings.EqualFold(candidate.Name, trimmedName) {
			cloned := clonePreset(candidate)
			match = &cloned
			break
		}
	}
	s.mu.RUnlock()

	if match == nil {
		return nil, newPresetError(
			"PRESET_NOT_FOUND",
			fmt.Sprintf("Preset '%s' was not found for tool '%s'.", trimmedName, trimmedTool),
			map[string]any{"name": trimmedName, "toolId": trimmedTool},
		)
	}

	_, _, options, presetErr := s.validate(match.ToolID, match.Name, match.Options)
	if presetErr != nil {
		return nil, presetErr
	}

	return options, nil
}

// MergeOptions layers explicit option values over a preset's values. An
// explicit value always wins, so `--option targetSizeBytes=…` overrides the
// preset without dropping its other keys. The result is a fresh map.
func MergeOptions(base, override map[string]any) map[string]any {
	merged := make(map[string]any, len(base)+len(override))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range override {
		merged[key] = value
	}

	return merged
}

// ExportPresets writes one versioned file. An empty tool id exports every
// tool's presets; a tool id filters them. Exporting nothing fails instead of
// writing an empty file that would look like a successful share.
func (s *Service) ExportPresets(path, toolID string) models.ExportPresetsResponse {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return exportFailure("PRESET_EXPORT_PATH_REQUIRED", "Choose where to save the preset export.")
	}

	trimmedTool := strings.TrimSpace(toolID)
	list := s.ListPresets(trimmedTool).Presets
	if len(list) == 0 {
		message := "Select at least one preset to export."
		if trimmedTool != "" {
			message = fmt.Sprintf("Tool '%s' has no presets to export.", trimmedTool)
		}
		return exportFailure("PRESET_EXPORT_EMPTY", message)
	}

	payload := presetsExportFile{
		FormatVersion: exportFormatVersion,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Presets:       make([]exportedPreset, 0, len(list)),
	}
	for _, preset := range list {
		payload.Presets = append(payload.Presets, exportedPreset{
			ToolID:  preset.ToolID,
			Name:    preset.Name,
			Options: cloneOptions(preset.Options),
		})
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return exportFailure("PRESET_EXPORT_FAILED", fmt.Sprintf("Could not encode the preset export: %v", err))
	}

	if err := fsx.WriteAtomic(trimmedPath, data, 0o644); err != nil {
		return exportFailure("PRESET_EXPORT_FAILED", fmt.Sprintf("Could not write the preset export: %v", err))
	}

	return models.ExportPresetsResponse{
		Success:  true,
		Message:  fmt.Sprintf("Exported %d presets.", len(payload.Presets)),
		Path:     trimmedPath,
		Exported: len(payload.Presets),
	}
}

// ImportPresets reads a preset file, validates every entry and applies the
// valid ones. Duplicates are decided by tool id and name, case-insensitively:
// an existing name is kept unless overwrite is true, in which case the stored
// preset is replaced in place. Every duplicate and every invalid entry is
// reported. The catalog is written once, so a corrupt file or a failed write
// leaves the store untouched.
func (s *Service) ImportPresets(path string, overwrite bool) models.ImportPresetsResponse {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return importFailure("PRESET_IMPORT_PATH_REQUIRED", "Choose a preset file to import.", nil, nil)
	}

	data, err := os.ReadFile(trimmedPath)
	if err != nil {
		return importFailure("PRESET_IMPORT_READ_FAILED", fmt.Sprintf("Could not read the preset file: %v", err), nil, nil)
	}

	var payload presetsExportFile
	if err := json.Unmarshal(data, &payload); err != nil {
		return importFailure("PRESET_IMPORT_INVALID_FILE", "The preset file is not valid JSON.", nil, nil)
	}

	if payload.FormatVersion != exportFormatVersion {
		reason := fmt.Sprintf(
			"Unsupported preset file version %d; this app reads version %d.",
			payload.FormatVersion,
			exportFormatVersion,
		)
		invalid := make([]models.PresetImportIssue, 0, len(payload.Presets))
		for _, entry := range payload.Presets {
			invalid = append(invalid, models.PresetImportIssue{
				Name:   presetNameOrFallback(entry.Name),
				ToolID: strings.TrimSpace(entry.ToolID),
				Reason: reason,
			})
		}

		return models.ImportPresetsResponse{
			Success:   true,
			Message:   fmt.Sprintf("Imported 0, skipped 0, %d invalid.", len(invalid)),
			Conflicts: []models.PresetImportConflict{},
			Invalid:   invalid,
		}
	}

	valid := make([]models.ToolPreset, 0, len(payload.Presets))
	invalid := make([]models.PresetImportIssue, 0)
	for _, entry := range payload.Presets {
		toolID, name, options, presetErr := s.validate(entry.ToolID, entry.Name, entry.Options)
		if presetErr != nil {
			invalid = append(invalid, models.PresetImportIssue{
				Name:   presetNameOrFallback(entry.Name),
				ToolID: strings.TrimSpace(entry.ToolID),
				Reason: presetErr.Message,
			})
			continue
		}
		valid = append(valid, models.ToolPreset{
			ToolID:  toolID,
			Name:    name,
			Options: options,
		})
	}

	imported, skipped, conflicts, applyErr := s.applyImportedPresets(valid, overwrite)
	if applyErr != nil {
		return importFailure("PRESET_IMPORT_SAVE_FAILED", fmt.Sprintf("Could not save the imported presets: %v", applyErr), conflicts, invalid)
	}

	return models.ImportPresetsResponse{
		Success:   true,
		Message:   fmt.Sprintf("Imported %d, skipped %d, %d invalid.", imported, skipped, len(invalid)),
		Imported:  imported,
		Skipped:   skipped,
		Conflicts: conflicts,
		Invalid:   invalid,
	}
}

// applyImportedPresets merges validated entries into the catalog under one lock
// and persists once. A write failure restores the previous catalog and reports
// zero applied.
func (s *Service) applyImportedPresets(entries []models.ToolPreset, overwrite bool) (int, int, []models.PresetImportConflict, error) {
	conflicts := make([]models.PresetImportConflict, 0)
	if len(entries) == 0 {
		return 0, 0, conflicts, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	previous := append([]models.ToolPreset(nil), s.presets...)
	next := make([]models.ToolPreset, 0, len(s.presets)+len(entries))
	byName := make(map[string]int, len(s.presets)+len(entries))
	usedIDs := make(map[string]struct{}, len(s.presets)+len(entries))
	for _, preset := range s.presets {
		cloned := clonePreset(preset)
		byName[presetKey(cloned.ToolID, cloned.Name)] = len(next)
		usedIDs[cloned.ID] = struct{}{}
		next = append(next, cloned)
	}

	imported, skipped := 0, 0
	now := time.Now().UnixMilli()
	for offset, entry := range entries {
		key := presetKey(entry.ToolID, entry.Name)
		if index, exists := byName[key]; exists {
			conflicts = append(conflicts, models.PresetImportConflict{
				Name:        entry.Name,
				ToolID:      entry.ToolID,
				Overwritten: overwrite,
			})
			if !overwrite {
				skipped++
				continue
			}
			replacement := &next[index]
			replacement.Name = entry.Name
			replacement.Options = cloneOptions(entry.Options)
			imported++
			continue
		}

		preset := models.ToolPreset{
			ID:        nextPresetID(usedIDs),
			ToolID:    entry.ToolID,
			Name:      entry.Name,
			Options:   cloneOptions(entry.Options),
			CreatedAt: now + int64(offset),
		}
		byName[key] = len(next)
		next = append(next, preset)
		imported++
	}

	if imported == 0 {
		return 0, skipped, conflicts, nil
	}

	s.presets = next
	if err := s.writeLocked(); err != nil {
		s.presets = previous
		return 0, 0, conflicts, err
	}

	return imported, skipped, conflicts, nil
}

// validate trims and checks every field a preset needs to be addressable and
// safe: a real tool, a rememberable tool, an accepted key set with no password
// or destination keys, and a usable name. Values are not schema-validated; the
// planner is the final judge of a value.
func (s *Service) validate(toolID, rawName string, options map[string]any) (string, string, map[string]any, *models.JobError) {
	trimmedTool := strings.TrimSpace(toolID)
	if trimmedTool == "" {
		return "", "", nil, newPresetError("PRESET_TOOL_REQUIRED", "A preset needs a tool id.", nil)
	}
	if s.toolExists == nil || !s.toolExists(trimmedTool) {
		return "", "", nil, newPresetError(
			"PRESET_TOOL_NOT_FOUND",
			fmt.Sprintf("Tool '%s' was not found.", trimmedTool),
			map[string]any{"toolId": trimmedTool},
		)
	}
	if !tooloptions.RememberOptions(trimmedTool) {
		return "", "", nil, newPresetError(
			"PRESET_TOOL_NOT_REMEMBERED",
			fmt.Sprintf("Tool '%s' handles a password, so presets are disabled for it.", trimmedTool),
			map[string]any{"toolId": trimmedTool},
		)
	}

	keys, found := tooloptions.KnownKeys(trimmedTool)
	if !found {
		return "", "", nil, newPresetError(
			"PRESET_TOOL_UNKNOWN",
			fmt.Sprintf("Tool '%s' is not in the option catalog, so its options cannot be preset.", trimmedTool),
			map[string]any{"toolId": trimmedTool},
		)
	}

	name, nameErr := validatePresetName(rawName)
	if nameErr != nil {
		return "", "", nil, nameErr
	}

	allowed := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		allowed[key] = struct{}{}
	}

	sortedKeys := make([]string, 0, len(options))
	for key := range options {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Strings(sortedKeys)

	normalized := make(map[string]any, len(options))
	for _, key := range sortedKeys {
		if tooloptions.IsPasswordKey(key) {
			return "", "", nil, newPresetError(
				"PRESET_PASSWORD_OPTION",
				fmt.Sprintf("Option '%s' is a password and can never be stored in a preset.", key),
				map[string]any{"option": key, "toolId": trimmedTool},
			)
		}
		if _, isDestination := destinationOptionKeys[key]; isDestination {
			return "", "", nil, newPresetError(
				"PRESET_DESTINATION_OPTION",
				fmt.Sprintf("Option '%s' is a destination and is not part of a preset.", key),
				map[string]any{"option": key, "toolId": trimmedTool},
			)
		}
		if _, ok := allowed[key]; !ok {
			return "", "", nil, newPresetError(
				"PRESET_OPTION_UNKNOWN",
				fmt.Sprintf("Option '%s' is not supported by tool '%s'. Supported options: %s.", key, trimmedTool, strings.Join(keys, ", ")),
				map[string]any{"option": key, "toolId": trimmedTool},
			)
		}
		normalized[key] = options[key]
	}

	return trimmedTool, name, normalized, nil
}

// validatePresetName trims and bounds the display name.
func validatePresetName(raw string) (string, *models.JobError) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", newPresetError("PRESET_NAME_REQUIRED", "Give the preset a name before saving.", nil)
	}
	if len([]rune(name)) > maxPresetNameLength {
		return "", newPresetError(
			"PRESET_NAME_TOO_LONG",
			fmt.Sprintf("The preset name must be %d characters or fewer.", maxPresetNameLength),
			map[string]any{"maxLength": maxPresetNameLength},
		)
	}

	return name, nil
}

// presetByID returns a copy of one stored preset.
func (s *Service) presetByID(id string) (models.ToolPreset, bool) {
	trimmed := strings.TrimSpace(id)

	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, preset := range s.presets {
		if preset.ID == trimmed {
			return clonePreset(preset), true
		}
	}

	return models.ToolPreset{}, false
}

// nameConflict reports a stored preset with the same tool and name, ignoring
// the preset being edited. Names compare case-insensitively so a select never
// shows two presets that look identical.
func (s *Service) nameConflict(toolID, name, exceptID string) (models.ToolPreset, bool) {
	key := presetKey(toolID, name)

	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, preset := range s.presets {
		if preset.ID == exceptID {
			continue
		}
		if presetKey(preset.ToolID, preset.Name) == key {
			return clonePreset(preset), true
		}
	}

	return models.ToolPreset{}, false
}

// persistPreset inserts or updates a preset and writes the catalog
// synchronously. The previous slice is restored when the write fails so memory
// and disk never disagree.
func (s *Service) persistPreset(preset models.ToolPreset) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous := append([]models.ToolPreset(nil), s.presets...)
	next := make([]models.ToolPreset, 0, len(s.presets)+1)
	for _, candidate := range s.presets {
		if candidate.ID == preset.ID {
			continue
		}
		next = append(next, candidate)
	}
	next = append(next, clonePreset(preset))

	s.presets = next
	if err := s.writeLocked(); err != nil {
		s.presets = previous
		return err
	}

	return nil
}

// deletePresetRecord removes a preset and writes the catalog synchronously.
func (s *Service) deletePresetRecord(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous := append([]models.ToolPreset(nil), s.presets...)
	next := make([]models.ToolPreset, 0, len(s.presets))
	for _, candidate := range s.presets {
		if candidate.ID == id {
			continue
		}
		next = append(next, candidate)
	}

	s.presets = next
	if err := s.writeLocked(); err != nil {
		s.presets = previous
		return err
	}

	return nil
}

func (s *Service) writeLocked() error {
	if s.store == nil {
		return nil
	}

	payload, err := json.MarshalIndent(persistedPresets{
		Version: storeVersion,
		Presets: s.presets,
	}, "", "  ")
	if err != nil {
		return err
	}

	return s.store.SaveNow(payload)
}

// nextID returns an id that no stored preset uses yet.
func (s *Service) nextID() string {
	s.mu.RLock()
	used := make(map[string]struct{}, len(s.presets))
	for _, preset := range s.presets {
		used[preset.ID] = struct{}{}
	}
	s.mu.RUnlock()

	return nextPresetID(used)
}

// nextPresetID returns an id that is unique inside used and records it.
func nextPresetID(used map[string]struct{}) string {
	base := time.Now().UnixNano()
	for offset := int64(0); ; offset++ {
		id := fmt.Sprintf("%s%d", presetIDPrefix, base+offset)
		if _, exists := used[id]; exists {
			continue
		}
		used[id] = struct{}{}
		return id
	}
}

func presetKey(toolID, name string) string {
	return strings.ToLower(strings.TrimSpace(toolID)) + "\x00" + strings.ToLower(strings.TrimSpace(name))
}

func presetNameOrFallback(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "(unnamed preset)"
	}

	return trimmed
}

func clonePreset(preset models.ToolPreset) models.ToolPreset {
	cloned := preset
	cloned.Options = cloneOptions(preset.Options)

	return cloned
}

func cloneOptions(options map[string]any) map[string]any {
	if options == nil {
		return nil
	}

	cloned := make(map[string]any, len(options))
	for key, value := range options {
		cloned[key] = value
	}

	return cloned
}

func newPresetError(code, message string, details map[string]any) *models.JobError {
	return models.NewCanonicalJobError(code, message, details)
}

func presetFailure(jobErr *models.JobError) models.PresetResponse {
	message := "The preset could not be saved."
	if jobErr != nil && strings.TrimSpace(jobErr.Message) != "" {
		message = jobErr.Message
	}

	return models.PresetResponse{
		Success: false,
		Message: message,
		Error:   jobErr,
	}
}

func applyFailure(jobErr *models.JobError) models.ApplyPresetResponse {
	message := "The preset could not be applied."
	if jobErr != nil && strings.TrimSpace(jobErr.Message) != "" {
		message = jobErr.Message
	}

	return models.ApplyPresetResponse{
		Success: false,
		Message: message,
		Options: map[string]any{},
		Error:   jobErr,
	}
}

func exportFailure(code, message string) models.ExportPresetsResponse {
	return models.ExportPresetsResponse{
		Success: false,
		Message: message,
		Error:   newPresetError(code, message, nil),
	}
}

func importFailure(code, message string, conflicts []models.PresetImportConflict, invalid []models.PresetImportIssue) models.ImportPresetsResponse {
	if conflicts == nil {
		conflicts = []models.PresetImportConflict{}
	}
	if invalid == nil {
		invalid = []models.PresetImportIssue{}
	}

	return models.ImportPresetsResponse{
		Success:   false,
		Message:   message,
		Conflicts: conflicts,
		Invalid:   invalid,
		Error:     newPresetError(code, message, nil),
	}
}
