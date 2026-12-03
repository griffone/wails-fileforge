package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/presets"
	"fileforge-desktop/internal/registry"
)

// seedPresets stores presets in the isolated config directory the CLI reads.
func seedPresets(t *testing.T, entries ...models.SavePresetRequest) {
	t.Helper()

	service := presets.NewService(func(toolID string) bool {
		_, err := registry.GetGlobalRegistry().GetTool(toolID)

		return err == nil
	})
	service.SetPath(presets.DefaultPresetsPath())

	for _, entry := range entries {
		response := service.SavePreset(entry)
		if !response.Success {
			t.Fatalf("seed preset %q: %s (%v)", entry.Name, response.Message, response.Error)
		}
	}
}

func TestPresetsListFiltersByTool(t *testing.T) {
	isolateEnvironment(t)
	seedPresets(t,
		models.SavePresetRequest{ToolID: "tool.image.compress", Name: "Web", Options: map[string]any{"format": "webp"}},
		models.SavePresetRequest{ToolID: "tool.pdf.optimize", Name: "Flatten", Options: map[string]any{"compress": true}},
	)

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"presets", "list", "--tool", "tool.image.compress", "--json",
	}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", code, stderr.String())
	}

	var decoded models.ListPresetsResponse
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("decode json %q: %v", stdout.String(), err)
	}
	if len(decoded.Presets) != 1 || decoded.Presets[0].Name != "Web" || decoded.Presets[0].ToolID != "tool.image.compress" {
		t.Fatalf("unexpected presets: %#v", decoded.Presets)
	}

	stdout.Reset()
	stderr.Reset()
	code = run(context.Background(), []string{"presets", "list"}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", code, stderr.String())
	}
	if lines := strings.Count(strings.TrimSpace(stdout.String()), "\n") + 1; lines != 2 {
		t.Fatalf("expected two textual rows, got %q", stdout.String())
	}
}

func TestPresetsExportAndImportRoundTrip(t *testing.T) {
	isolateEnvironment(t)
	seedPresets(t,
		models.SavePresetRequest{ToolID: "tool.image.compress", Name: "Web", Options: map[string]any{"format": "webp"}},
	)

	exportPath := filepath.Join(t.TempDir(), "team.ffpreset.json")
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"presets", "export", exportPath}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("expected export exit 0, got %d (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "exported 1 presets") {
		t.Fatalf("unexpected export output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run(context.Background(), []string{"presets", "import", exportPath, "--overwrite"}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("expected import exit 0, got %d (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "imported 1") || !strings.Contains(stdout.String(), "overwrote") {
		t.Fatalf("unexpected import output: %q", stdout.String())
	}
}

func TestPresetsImportRejectsCorruptFile(t *testing.T) {
	isolateEnvironment(t)

	corrupt := filepath.Join(t.TempDir(), "broken.ffpreset.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"presets", "import", corrupt, "--overwrite"}, &stdout, &stderr)
	if code != exitValidation {
		t.Fatalf("expected exit 2, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
}

func TestRunToolUnknownPresetExitsValidation(t *testing.T) {
	isolateEnvironment(t)

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"run", "tool", "tool.image.compress", "--input", "whatever.png", "--preset", "missing", "--json",
	}, &stdout, &stderr)
	if code != exitValidation {
		t.Fatalf("expected exit 2, got %d (stderr=%s)", code, stderr.String())
	}

	var decoded struct {
		Error *struct {
			DetailCode string `json:"detail_code"`
			Message    string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("decode json %q: %v", stdout.String(), err)
	}
	if decoded.Error == nil || decoded.Error.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("unexpected error: %#v", decoded.Error)
	}
	if !strings.Contains(decoded.Error.Message, "missing") {
		t.Fatalf("message %q must name the preset", decoded.Error.Message)
	}
}

// TestRunToolPresetAndExplicitOptionPrecedence proves two things at once: the
// preset is applied when no explicit value is given, and an explicit --option
// replaces just that key. A two-page split produces two parts at one page per
// file and one part at two, so the output count is the observable difference.
func TestRunToolPresetAndExplicitOptionPrecedence(t *testing.T) {
	isolateEnvironment(t)

	dir := t.TempDir()
	input := filepath.Join(dir, "two.pdf")
	writeTwoPagePDFFixture(t, input)
	seedPresets(t, models.SavePresetRequest{
		ToolID:  "tool.pdf.split",
		Name:    "One page each",
		Options: map[string]any{"strategy": "pages_per_file", "pagesPerFile": float64(1)},
	})

	presetOnlyDir := filepath.Join(dir, "preset-only")
	if err := os.MkdirAll(presetOnlyDir, 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"run", "tool", "tool.pdf.split",
		"--input", input,
		"--out", presetOnlyDir,
		"--preset", "one page each",
		"--json",
	}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("preset run: expected exit 0, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	if got := countReportOutputs(t, stdout.Bytes()); got != 2 {
		t.Fatalf("the preset must split into two parts, got %d", got)
	}

	overrideDir := filepath.Join(dir, "override")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	code = run(context.Background(), []string{
		"run", "tool", "tool.pdf.split",
		"--input", input,
		"--out", overrideDir,
		"--preset", "One Page Each",
		"--option", "pagesPerFile=2",
		"--json",
	}, &stdout, &stderr)
	if code != exitSuccess {
		t.Fatalf("override run: expected exit 0, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	if got := countReportOutputs(t, stdout.Bytes()); got != 1 {
		t.Fatalf("an explicit --option must win over the preset, got %d outputs", got)
	}
}

func TestPresetRunOptionsMergeKeepsExplicitValues(t *testing.T) {
	service := presets.NewService(func(string) bool { return true })
	service.SetPath("")
	if response := service.SavePreset(models.SavePresetRequest{
		ToolID:  "tool.pdf.split",
		Name:    "Preset",
		Options: map[string]any{"strategy": "pages_per_file", "pagesPerFile": float64(1)},
	}); !response.Success {
		t.Fatalf("seed preset: %s", response.Message)
	}

	merged, jobErr := presetRunOptions(service, "tool.pdf.split", "preset", map[string]any{"pagesPerFile": float64(3)})
	if jobErr != nil {
		t.Fatalf("merge: %v", jobErr)
	}
	if merged["pagesPerFile"] != float64(3) {
		t.Fatalf("explicit value lost: %#v", merged)
	}
	if merged["strategy"] != "pages_per_file" {
		t.Fatalf("preset value lost: %#v", merged)
	}

	if _, jobErr := presetRunOptions(service, "tool.pdf.split", "missing", nil); jobErr == nil || jobErr.DetailCode != "PRESET_NOT_FOUND" {
		t.Fatalf("expected PRESET_NOT_FOUND, got %v", jobErr)
	}
}

func countReportOutputs(t *testing.T, raw []byte) int {
	t.Helper()

	var decoded struct {
		Outputs []struct {
			Path string `json:"path"`
		} `json:"outputs"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode report %q: %v", raw, err)
	}

	return len(decoded.Outputs)
}
