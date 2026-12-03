package app

import (
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/presets"
)

// PresetService exposes the named tool-option presets. A preset is a reusable
// configuration: applying one validates its keys and returns the values so the
// page can re-plan. It never runs a job.
type PresetService struct {
	service *presets.Service
}

// ListPresets lists every stored preset, or one tool's presets when toolID is
// not empty.
func (s *PresetService) ListPresets(toolID string) models.ListPresetsResponse {
	return s.service.ListPresets(toolID)
}

// SavePreset creates or updates a named preset after validating every option
// key against the tool option catalog.
func (s *PresetService) SavePreset(req models.SavePresetRequest) models.PresetResponse {
	return s.service.SavePreset(req)
}

// RenamePreset changes the display name of a stored preset.
func (s *PresetService) RenamePreset(id, name string) models.PresetResponse {
	return s.service.RenamePreset(id, name)
}

// DeletePreset permanently removes a stored preset.
func (s *PresetService) DeletePreset(id string) models.PresetResponse {
	return s.service.DeletePreset(id)
}

// ApplyPreset validates a stored preset and returns its option values. The
// caller applies them to the form and re-plans; nothing is executed here.
func (s *PresetService) ApplyPreset(toolID, presetID string) models.ApplyPresetResponse {
	return s.service.ApplyPreset(toolID, presetID)
}

// ExportPresets writes the tool's presets, or every preset when toolID is
// empty, to one shareable .ffpreset.json file.
func (s *PresetService) ExportPresets(path, toolID string) models.ExportPresetsResponse {
	return s.service.ExportPresets(path, toolID)
}

// ImportPresets validates and applies a shared preset file, reporting imported,
// skipped, duplicate and invalid entries without partially applying a bad one.
func (s *PresetService) ImportPresets(path string, overwrite bool) models.ImportPresetsResponse {
	return s.service.ImportPresets(path, overwrite)
}
