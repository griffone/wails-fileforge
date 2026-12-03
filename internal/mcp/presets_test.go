package mcp

import (
	"io"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/models"
)

// TestPlanJobAppliesStoredPresetWithExplicitOptionsWinsning proves the MCP
// `preset` argument is resolved before planning: the preset supplies values the
// request omits, and an explicit option replaces the preset for that key.
func TestPlanJobAppliesStoredPresetWithExplicitOptionsWins(t *testing.T) {
	dir := t.TempDir()
	server, _ := newIntegrationServer(t, []string{dir})
	input := filepath.Join(dir, "input.pdf")
	writePDFFixture(t, input)

	saved := server.presets.SavePreset(models.SavePresetRequest{
		ToolID: "tool.pdf.optimize",
		Name:   "Small target",
		Options: map[string]any{
			"compress":        true,
			"targetSizeBytes": float64(1234567),
			"metadata":        map[string]any{"title": "Preset title"},
		},
	})
	if !saved.Success {
		t.Fatalf("save preset: %s (%v)", saved.Message, saved.Error)
	}

	payload, isError := callIntegrationTool(t, server, "plan_job", map[string]any{
		"toolId":     "tool.pdf.optimize",
		"inputPaths": []string{input},
		"outputDir":  dir,
		"preset":     "small target",
	})
	if isError {
		t.Fatalf("expected the preset plan to succeed, got %#v", payload)
	}
	effective, ok := payload["effectiveOptions"].(map[string]any)
	if !ok {
		t.Fatalf("expected effectiveOptions, got %#v", payload["effectiveOptions"])
	}
	if effective["compress"] != true {
		t.Fatalf("preset compress not applied: %#v", effective)
	}
	if effective["targetSizeBytes"] != float64(1234567) {
		t.Fatalf("preset target not applied: %#v", effective)
	}

	payload, isError = callIntegrationTool(t, server, "plan_job", map[string]any{
		"toolId":     "tool.pdf.optimize",
		"inputPaths": []string{input},
		"outputDir":  dir,
		"preset":     "Small target",
		"options":    map[string]any{"targetSizeBytes": float64(654321)},
	})
	if isError {
		t.Fatalf("expected the override plan to succeed, got %#v", payload)
	}
	effective, ok = payload["effectiveOptions"].(map[string]any)
	if !ok {
		t.Fatalf("expected effectiveOptions, got %#v", payload["effectiveOptions"])
	}
	if effective["targetSizeBytes"] != float64(654321) {
		t.Fatalf("explicit option must win over the preset: %#v", effective)
	}
	if effective["compress"] != true {
		t.Fatalf("preset keys must survive an explicit override: %#v", effective)
	}
	metadata, ok := effective["metadata"].(map[string]any)
	if !ok || metadata["title"] != "Preset title" {
		t.Fatalf("preset metadata must survive an explicit override: %#v", effective)
	}
}

func TestPlanJobRejectsUnknownPreset(t *testing.T) {
	dir := t.TempDir()
	server, _ := newIntegrationServer(t, []string{dir})
	input := filepath.Join(dir, "input.pdf")
	writePDFFixture(t, input)

	payload, isError := callIntegrationTool(t, server, "plan_job", map[string]any{
		"toolId":     "tool.pdf.optimize",
		"inputPaths": []string{input},
		"preset":     "missing",
	})
	if !isError {
		t.Fatalf("expected the unknown preset to fail, got %#v", payload)
	}
	if code := payloadErrorCode(payload); code != "PRESET_NOT_FOUND" {
		t.Fatalf("expected PRESET_NOT_FOUND, got %q", code)
	}
}

func TestPlanRecipeRejectsPreset(t *testing.T) {
	dir := t.TempDir()
	server, _ := newIntegrationServer(t, []string{dir})
	input := filepath.Join(dir, "input.pdf")
	writePDFFixture(t, input)

	payload, isError := callIntegrationTool(t, server, "plan_recipe", map[string]any{
		"recipeId":   "recipe.email_pdf",
		"inputPaths": []string{input},
		"preset":     "anything",
	})
	if !isError {
		t.Fatalf("expected a preset on a recipe to fail, got %#v", payload)
	}
	if code := payloadErrorCode(payload); code != "PRESET_TOOL_ONLY" {
		t.Fatalf("expected PRESET_TOOL_ONLY, got %q", code)
	}
}

// TestToolSchemasExposePresetOnlyForTools pins the schema split: a tool call
// advertises the optional preset, a recipe call does not.
func TestToolSchemasExposePresetOnlyForTools(t *testing.T) {
	server := NewServer(Deps{Stderr: io.Discard})

	for _, name := range []string{"plan_job", "run_job"} {
		schema := server.toolByName[name].InputSchema
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no properties", name)
		}
		if _, ok := properties["preset"]; !ok {
			t.Fatalf("%s: expected a preset property", name)
		}
	}

	for _, name := range []string{"plan_recipe", "run_recipe"} {
		schema := server.toolByName[name].InputSchema
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no properties", name)
		}
		if _, ok := properties["preset"]; ok {
			t.Fatalf("%s must not advertise a preset property", name)
		}
	}
}
