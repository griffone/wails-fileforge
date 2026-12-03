package models

// ToolPreset is a named set of option values for one tool. A preset is a
// reusable configuration, not a request: it never carries input paths or a
// destination, and applying it only re-plans the current selection.
type ToolPreset struct {
	ID        string         `json:"id"`
	ToolID    string         `json:"toolId"`
	Name      string         `json:"name"`
	Options   map[string]any `json:"options"`
	CreatedAt int64          `json:"createdAt"`
}

// SavePresetRequest creates a preset when ID is empty and updates the named
// preset otherwise. The options are validated against the tool option catalog
// before they are stored.
type SavePresetRequest struct {
	ID      string         `json:"id,omitempty"`
	ToolID  string         `json:"toolId"`
	Name    string         `json:"name"`
	Options map[string]any `json:"options"`
}

// PresetResponse returns the saved, renamed or deleted preset.
type PresetResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Preset  *ToolPreset `json:"preset,omitempty"`
	Error   *JobError   `json:"error,omitempty"`
}

// ListPresetsResponse lists the stored presets, optionally filtered to one
// tool. The slice is always non-nil so the UI can render an empty state.
type ListPresetsResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Presets []ToolPreset `json:"presets"`
}

// ApplyPresetResponse returns the validated options of one preset. Applying a
// preset never runs a job; the caller re-plans with these values.
type ApplyPresetResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Options map[string]any `json:"options"`
	Error   *JobError      `json:"error,omitempty"`
}

// ExportPresetsResponse reports where the preset file was written and how many
// presets it contains.
type ExportPresetsResponse struct {
	Success  bool      `json:"success"`
	Message  string    `json:"message"`
	Path     string    `json:"path,omitempty"`
	Exported int       `json:"exported"`
	Error    *JobError `json:"error,omitempty"`
}

// PresetImportIssue names one imported entry that failed validation and why.
// Invalid entries are reported, never silently skipped.
type PresetImportIssue struct {
	Name   string `json:"name"`
	ToolID string `json:"toolId"`
	Reason string `json:"reason"`
}

// PresetImportConflict reports a duplicate preset name. Overwritten is true
// when the import replaced the stored preset and false when it kept it.
type PresetImportConflict struct {
	Name        string `json:"name"`
	ToolID      string `json:"toolId"`
	Overwritten bool   `json:"overwritten"`
}

// ImportPresetsResponse is the typed import summary: how many presets were
// applied, how many were skipped, which duplicates were found and every entry
// that failed validation.
type ImportPresetsResponse struct {
	Success   bool                   `json:"success"`
	Message   string                 `json:"message"`
	Imported  int                    `json:"imported"`
	Skipped   int                    `json:"skipped"`
	Conflicts []PresetImportConflict `json:"conflicts"`
	Invalid   []PresetImportIssue    `json:"invalid"`
	Error     *JobError              `json:"error,omitempty"`
}
