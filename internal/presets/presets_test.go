package presets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/jsonstore"
)

// knownTools is the stub catalog the tests validate against.
var knownTools = map[string]struct{}{
	"tool.image.compress": {},
	"tool.pdf.optimize":   {},
	"tool.pdf.merge":      {},
	"tool.pdf.protect":    {},
	"tool.files.archive":  {},
}

func toolExists(toolID string) bool {
	_, ok := knownTools[toolID]

	return ok
}

func newService(t *testing.T) *Service {
	t.Helper()

	service := NewService(toolExists)
	service.SetPath(filepath.Join(t.TempDir(), "presets.json"))

	return service
}

func savePreset(t *testing.T, service *Service, toolID, name string, options map[string]any) models.ToolPreset {
	t.Helper()

	response := service.SavePreset(models.SavePresetRequest{
		ToolID:  toolID,
		Name:    name,
		Options: options,
	})
	if !response.Success || response.Preset == nil {
		t.Fatalf("save preset %q: %s (%v)", name, response.Message, response.Error)
	}

	return *response.Preset
}

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")

	first := NewService(toolExists)
	first.SetPath(path)
	saved := savePreset(t, first, "tool.image.compress", "Web 400 KB", map[string]any{
		"targetSizeBytes": float64(400 * 1024),
		"format":          "webp",
	})

	reloaded := NewService(toolExists)
	reloaded.SetPath(path)
	list := reloaded.ListPresets("tool.image.compress")
	if len(list.Presets) != 1 {
		t.Fatalf("expected one preset after reload, got %#v", list.Presets)
	}
	got := list.Presets[0]
	if got.ID != saved.ID || got.Name != "Web 400 KB" || got.ToolID != "tool.image.compress" {
		t.Fatalf("preset identity changed after reload: %#v", got)
	}
	if got.CreatedAt != saved.CreatedAt {
		t.Fatalf("createdAt = %d, want %d", got.CreatedAt, saved.CreatedAt)
	}
	if got.Options["format"] != "webp" || got.Options["targetSizeBytes"] != float64(400*1024) {
		t.Fatalf("options changed after reload: %#v", got.Options)
	}
}

func TestSaveRejectsUnknownTool(t *testing.T) {
	service := newService(t)

	response := service.SavePreset(models.SavePresetRequest{
		ToolID:  "tool.nope.missing",
		Name:    "Anything",
		Options: map[string]any{"format": "webp"},
	})
	if response.Success || response.Error == nil {
		t.Fatalf("expected a typed failure, got %#v", response)
	}
	if response.Error.DetailCode != "PRESET_TOOL_NOT_FOUND" {
		t.Fatalf("detail code = %q", response.Error.DetailCode)
	}
	if !strings.Contains(response.Error.Message, "tool.nope.missing") {
		t.Fatalf("message %q must name the tool", response.Error.Message)
	}
}

func TestSaveRejectsUnknownOptionKey(t *testing.T) {
	service := newService(t)

	response := service.SavePreset(models.SavePresetRequest{
		ToolID:  "tool.image.compress",
		Name:    "Typo",
		Options: map[string]any{"format": "webp", "targetsizebytes": 100},
	})
	if response.Success || response.Error == nil {
		t.Fatalf("expected a typed failure, got %#v", response)
	}
	if response.Error.DetailCode != "PRESET_OPTION_UNKNOWN" {
		t.Fatalf("detail code = %q", response.Error.DetailCode)
	}
	if !strings.Contains(response.Error.Message, "targetsizebytes") {
		t.Fatalf("message %q must name the key", response.Error.Message)
	}
}

func TestSaveRejectsPasswordOptions(t *testing.T) {
	service := newService(t)

	for _, key := range []string{"password", "userPassword", "ownerPassword"} {
		response := service.SavePreset(models.SavePresetRequest{
			ToolID:  "tool.image.compress",
			Name:    "Secret",
			Options: map[string]any{key: "hunter2"},
		})
		if response.Success || response.Error == nil {
			t.Fatalf("%s: expected a typed failure, got %#v", key, response)
		}
		if response.Error.DetailCode != "PRESET_PASSWORD_OPTION" {
			t.Fatalf("%s: detail code = %q", key, response.Error.DetailCode)
		}
		if !strings.Contains(response.Error.Message, key) {
			t.Fatalf("%s: message %q must name the key", key, response.Error.Message)
		}
	}
}

func TestSaveRejectsNonRememberedTools(t *testing.T) {
	service := newService(t)

	for _, toolID := range []string{"tool.pdf.protect", "tool.files.archive"} {
		response := service.SavePreset(models.SavePresetRequest{
			ToolID:  toolID,
			Name:    "Encrypted",
			Options: map[string]any{"mode": "encrypt"},
		})
		if response.Success || response.Error == nil {
			t.Fatalf("%s: expected a typed failure, got %#v", toolID, response)
		}
		if response.Error.DetailCode != "PRESET_TOOL_NOT_REMEMBERED" {
			t.Fatalf("%s: detail code = %q", toolID, response.Error.DetailCode)
		}
	}
}

func TestSaveRejectsDestinationOptions(t *testing.T) {
	service := newService(t)

	for _, key := range []string{"outputDir", "outputPath"} {
		response := service.SavePreset(models.SavePresetRequest{
			ToolID:  "tool.image.compress",
			Name:    "Destination",
			Options: map[string]any{key: "/tmp/out"},
		})
		if response.Success || response.Error == nil {
			t.Fatalf("%s: expected a typed failure, got %#v", key, response)
		}
		if response.Error.DetailCode != "PRESET_DESTINATION_OPTION" {
			t.Fatalf("%s: detail code = %q", key, response.Error.DetailCode)
		}
	}
}

func TestSaveRejectsDuplicateName(t *testing.T) {
	service := newService(t)
	savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp"})

	response := service.SavePreset(models.SavePresetRequest{
		ToolID:  "tool.image.compress",
		Name:    " web ",
		Options: map[string]any{"format": "jpeg"},
	})
	if response.Success || response.Error == nil || response.Error.DetailCode != "PRESET_NAME_CONFLICT" {
		t.Fatalf("expected PRESET_NAME_CONFLICT, got %#v", response)
	}

	// The same name for another tool is not a conflict.
	savePreset(t, service, "tool.pdf.optimize", "Web", map[string]any{"compress": true})
}

func TestUpdateKeepsToolAndCreatedAt(t *testing.T) {
	service := newService(t)
	saved := savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp"})

	response := service.SavePreset(models.SavePresetRequest{
		ID:      saved.ID,
		ToolID:  "tool.pdf.optimize",
		Name:    "Web v2",
		Options: map[string]any{"format": "jpeg"},
	})
	if !response.Success || response.Preset == nil {
		t.Fatalf("update failed: %#v", response)
	}
	if response.Preset.ToolID != "tool.image.compress" {
		t.Fatalf("tool changed to %q", response.Preset.ToolID)
	}
	if response.Preset.CreatedAt != saved.CreatedAt {
		t.Fatalf("createdAt changed: %d -> %d", saved.CreatedAt, response.Preset.CreatedAt)
	}
}

func TestApplyReturnsValidatedOptionsAndReplansOnly(t *testing.T) {
	service := newService(t)
	saved := savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp", "quality": float64(80)})

	applied := service.ApplyPreset("tool.image.compress", saved.ID)
	if !applied.Success {
		t.Fatalf("apply failed: %s (%v)", applied.Message, applied.Error)
	}
	if applied.Options["format"] != "webp" || applied.Options["quality"] != float64(80) {
		t.Fatalf("unexpected options: %#v", applied.Options)
	}

	// Mutating the returned map must not change the stored preset.
	applied.Options["format"] = "png"
	again := service.ApplyPreset("tool.image.compress", saved.ID)
	if again.Options["format"] != "webp" {
		t.Fatalf("stored preset changed through the apply result: %#v", again.Options)
	}

	mismatch := service.ApplyPreset("tool.pdf.optimize", saved.ID)
	if mismatch.Success || mismatch.Error == nil || mismatch.Error.DetailCode != "PRESET_TOOL_MISMATCH" {
		t.Fatalf("expected PRESET_TOOL_MISMATCH, got %#v", mismatch)
	}

	missing := service.ApplyPreset("tool.image.compress", "preset.nope")
	if missing.Success || missing.Error == nil || missing.Error.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("expected PRESET_NOT_FOUND, got %#v", missing)
	}
}

func TestApplyRejectsAKeyTheToolNoLongerReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	writeStore(t, path, persistedPresets{
		Version: storeVersion,
		Presets: []models.ToolPreset{{
			ID:        "preset.legacy",
			ToolID:    "tool.image.compress",
			Name:      "Legacy",
			Options:   map[string]any{"removedKey": true},
			CreatedAt: 1,
		}},
	})

	service := NewService(toolExists)
	service.SetPath(path)

	applied := service.ApplyPreset("tool.image.compress", "preset.legacy")
	if applied.Success || applied.Error == nil || applied.Error.DetailCode != "PRESET_OPTION_UNKNOWN" {
		t.Fatalf("expected PRESET_OPTION_UNKNOWN, got %#v", applied)
	}
	if !strings.Contains(applied.Error.Message, "removedKey") {
		t.Fatalf("message %q must name the key", applied.Error.Message)
	}
}

func TestResolveByNameIsCaseInsensitive(t *testing.T) {
	service := newService(t)
	savePreset(t, service, "tool.image.compress", "Web Small", map[string]any{"format": "webp"})

	options, jobErr := service.ResolveByName("tool.image.compress", "web small")
	if jobErr != nil {
		t.Fatalf("resolve: %v", jobErr)
	}
	if options["format"] != "webp" {
		t.Fatalf("unexpected options: %#v", options)
	}

	if _, jobErr := service.ResolveByName("tool.image.compress", "missing"); jobErr == nil || jobErr.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("expected PRESET_NOT_FOUND, got %v", jobErr)
	}
	if _, jobErr := service.ResolveByName("tool.pdf.optimize", "Web Small"); jobErr == nil || jobErr.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("a preset must not resolve for another tool, got %v", jobErr)
	}
}

func TestRenameAndDelete(t *testing.T) {
	service := newService(t)
	saved := savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp"})

	renamed := service.RenamePreset(saved.ID, "Web v2")
	if !renamed.Success || renamed.Preset == nil || renamed.Preset.Name != "Web v2" {
		t.Fatalf("rename failed: %#v", renamed)
	}

	conflict := service.RenamePreset(saved.ID, "")
	if conflict.Success || conflict.Error == nil || conflict.Error.DetailCode != "PRESET_NAME_REQUIRED" {
		t.Fatalf("expected PRESET_NAME_REQUIRED, got %#v", conflict)
	}

	deleted := service.DeletePreset(saved.ID)
	if !deleted.Success {
		t.Fatalf("delete failed: %#v", deleted)
	}
	if list := service.ListPresets("tool.image.compress"); len(list.Presets) != 0 {
		t.Fatalf("expected an empty catalog, got %#v", list.Presets)
	}

	missing := service.DeletePreset(saved.ID)
	if missing.Success || missing.Error == nil || missing.Error.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("expected PRESET_NOT_FOUND, got %#v", missing)
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	source := newService(t)
	webPreset := savePreset(t, source, "tool.image.compress", "Web Small", map[string]any{
		"format":          "webp",
		"targetSizeBytes": float64(300 * 1024),
	})
	savePreset(t, source, "tool.pdf.optimize", "Flatten", map[string]any{"compress": true})

	exportPath := filepath.Join(t.TempDir(), "team.ffpreset.json")
	exported := source.ExportPresets(exportPath, "")
	if !exported.Success || exported.Exported != 2 {
		t.Fatalf("export failed: %#v", exported)
	}

	var payload presetsExportFile
	readJSON(t, exportPath, &payload)
	if payload.FormatVersion != exportFormatVersion || payload.ExportedAt == "" || len(payload.Presets) != 2 {
		t.Fatalf("unexpected export payload: %#v", payload)
	}
	for _, entry := range payload.Presets {
		if entry.ToolID == "" || entry.Name == "" {
			t.Fatalf("exported entry is not addressable: %#v", entry)
		}
	}

	target := newService(t)
	imported := target.ImportPresets(exportPath, false)
	if !imported.Success || imported.Imported != 2 || imported.Skipped != 0 || len(imported.Invalid) != 0 {
		t.Fatalf("import failed: %#v", imported)
	}

	list := target.ListPresets("tool.image.compress")
	if len(list.Presets) != 1 || list.Presets[0].Name != "Web Small" {
		t.Fatalf("unexpected imported preset: %#v", list.Presets)
	}
	if list.Presets[0].Options["format"] != "webp" {
		t.Fatalf("imported options changed: %#v", list.Presets[0].Options)
	}
	if list.Presets[0].ID == webPreset.ID {
		t.Fatal("import must create a fresh identity")
	}
}

func TestImportReportsDuplicatesAndOverwrite(t *testing.T) {
	source := newService(t)
	savePreset(t, source, "tool.image.compress", "Web", map[string]any{"format": "webp"})
	exportPath := filepath.Join(t.TempDir(), "one.ffpreset.json")
	if exported := source.ExportPresets(exportPath, ""); !exported.Success {
		t.Fatalf("export failed: %#v", exported)
	}

	target := newService(t)
	savePreset(t, target, "tool.image.compress", "web", map[string]any{"format": "png"})

	skipped := target.ImportPresets(exportPath, false)
	if !skipped.Success || skipped.Imported != 0 || skipped.Skipped != 1 {
		t.Fatalf("unexpected skip summary: %#v", skipped)
	}
	if len(skipped.Conflicts) != 1 || skipped.Conflicts[0].Overwritten {
		t.Fatalf("expected one non-overwriting conflict, got %#v", skipped.Conflicts)
	}
	if kept := target.ListPresets("tool.image.compress").Presets[0]; kept.Options["format"] != "png" {
		t.Fatalf("a skipped duplicate changed the stored preset: %#v", kept.Options)
	}

	overwritten := target.ImportPresets(exportPath, true)
	if !overwritten.Success || overwritten.Imported != 1 || overwritten.Skipped != 0 {
		t.Fatalf("unexpected overwrite summary: %#v", overwritten)
	}
	if len(overwritten.Conflicts) != 1 || !overwritten.Conflicts[0].Overwritten {
		t.Fatalf("expected one overwriting conflict, got %#v", overwritten.Conflicts)
	}
	list := target.ListPresets("tool.image.compress")
	if len(list.Presets) != 1 || list.Presets[0].Options["format"] != "webp" {
		t.Fatalf("overwrite did not replace the options: %#v", list.Presets)
	}
}

func TestImportRejectsInvalidEntriesButKeepsValidOnes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mixed.ffpreset.json")
	payload := presetsExportFile{
		FormatVersion: exportFormatVersion,
		ExportedAt:    "2026-12-02T00:00:00Z",
		Presets: []exportedPreset{
			{ToolID: "tool.image.compress", Name: "Good", Options: map[string]any{"format": "webp"}},
			{ToolID: "tool.missing", Name: "No tool", Options: map[string]any{"format": "webp"}},
			{ToolID: "tool.image.compress", Name: "Bad key", Options: map[string]any{"nope": true}},
			{ToolID: "tool.pdf.protect", Name: "Secret", Options: map[string]any{"mode": "encrypt"}},
			{ToolID: "tool.image.compress", Name: "Secret key", Options: map[string]any{"password": "x"}},
			{ToolID: "tool.image.compress", Name: "", Options: map[string]any{"format": "webp"}},
		},
	}
	writeJSONFile(t, path, payload)

	service := newService(t)
	imported := service.ImportPresets(path, false)
	if !imported.Success || imported.Imported != 1 || len(imported.Invalid) != 5 {
		t.Fatalf("unexpected import summary: %#v", imported)
	}
	reasons := map[string]string{}
	for _, issue := range imported.Invalid {
		reasons[issue.Name] = issue.Reason
	}
	for _, name := range []string{"No tool", "Bad key", "Secret", "Secret key", "(unnamed preset)"} {
		if reasons[name] == "" {
			t.Fatalf("missing issue for %q: %#v", name, imported.Invalid)
		}
	}
	if got := service.ListPresets("").Presets; len(got) != 1 || got[0].Name != "Good" {
		t.Fatalf("expected only the valid preset, got %#v", got)
	}
}

func TestCorruptImportLeavesStoreIntact(t *testing.T) {
	service := newService(t)
	savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp"})

	before := readFile(t, service.path)

	corrupt := filepath.Join(t.TempDir(), "broken.ffpreset.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	failed := service.ImportPresets(corrupt, true)
	if failed.Success || failed.Error == nil || failed.Error.DetailCode != "PRESET_IMPORT_INVALID_FILE" {
		t.Fatalf("expected PRESET_IMPORT_INVALID_FILE, got %#v", failed)
	}
	if after := readFile(t, service.path); string(after) != string(before) {
		t.Fatalf("a corrupt import changed the store:\nbefore: %s\nafter: %s", before, after)
	}

	unsupported := filepath.Join(t.TempDir(), "v2.ffpreset.json")
	writeJSONFile(t, unsupported, map[string]any{
		"formatVersion": 2,
		"exportedAt":    "2026-12-02T00:00:00Z",
		"presets": []any{
			map[string]any{"toolId": "tool.image.compress", "name": "Future", "options": map[string]any{"format": "webp"}},
		},
	})
	rejected := service.ImportPresets(unsupported, true)
	if !rejected.Success || len(rejected.Invalid) != 1 || rejected.Imported != 0 {
		t.Fatalf("expected a per-entry version issue, got %#v", rejected)
	}
	if after := readFile(t, service.path); string(after) != string(before) {
		t.Fatalf("an unsupported version changed the store:\nbefore: %s\nafter: %s", before, after)
	}
}

func TestExportRequiresSomethingToShare(t *testing.T) {
	service := newService(t)

	noPath := service.ExportPresets("  ", "")
	if noPath.Success || noPath.Error == nil || noPath.Error.DetailCode != "PRESET_EXPORT_PATH_REQUIRED" {
		t.Fatalf("expected PRESET_EXPORT_PATH_REQUIRED, got %#v", noPath)
	}

	empty := service.ExportPresets(filepath.Join(t.TempDir(), "empty.json"), "")
	if empty.Success || empty.Error == nil || empty.Error.DetailCode != "PRESET_EXPORT_EMPTY" {
		t.Fatalf("expected PRESET_EXPORT_EMPTY, got %#v", empty)
	}

	savePreset(t, service, "tool.image.compress", "Web", map[string]any{"format": "webp"})
	filtered := service.ExportPresets(filepath.Join(t.TempDir(), "pdf.json"), "tool.pdf.optimize")
	if filtered.Success || filtered.Error == nil || filtered.Error.DetailCode != "PRESET_EXPORT_EMPTY" {
		t.Fatalf("expected PRESET_EXPORT_EMPTY for the filtered tool, got %#v", filtered)
	}
}

func TestListFiltersAndSortsByName(t *testing.T) {
	service := newService(t)
	savePreset(t, service, "tool.image.compress", "zebra", map[string]any{"format": "webp"})
	savePreset(t, service, "tool.image.compress", "Alpha", map[string]any{"format": "png"})
	savePreset(t, service, "tool.pdf.optimize", "Middle", map[string]any{"compress": true})

	list := service.ListPresets("tool.image.compress")
	if len(list.Presets) != 2 {
		t.Fatalf("expected two presets, got %#v", list.Presets)
	}
	if list.Presets[0].Name != "Alpha" || list.Presets[1].Name != "zebra" {
		t.Fatalf("unexpected order: %#v", list.Presets)
	}
	if all := service.ListPresets(""); len(all.Presets) != 3 {
		t.Fatalf("expected three presets, got %d", len(all.Presets))
	}
}

func TestLoadIgnoresCorruptStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	if err := os.WriteFile(path, []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write store: %v", err)
	}

	service := NewService(toolExists)
	service.SetPath(path)
	if list := service.ListPresets(""); len(list.Presets) != 0 {
		t.Fatalf("expected an empty catalog, got %#v", list.Presets)
	}

	saved := savePreset(t, service, "tool.image.compress", "Recovered", map[string]any{"format": "webp"})
	if saved.Name != "Recovered" {
		t.Fatalf("unexpected save after a corrupt load: %#v", saved)
	}
}

// writeStore writes a persisted catalog through the same atomic store the
// service uses.
func writeStore(t *testing.T, path string, payload persistedPresets) {
	t.Helper()

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("encode store: %v", err)
	}
	store := jsonstore.New(path, jsonstore.Options{})
	if err := store.SaveNow(data); err != nil {
		t.Fatalf("write store: %v", err)
	}
}

func writeJSONFile(t *testing.T, path string, payload any) {
	t.Helper()

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatalf("encode json: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write json: %v", err)
	}
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}
