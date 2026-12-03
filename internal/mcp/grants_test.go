package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultGrantsExposeFiveDomainsAndDenyFilesAndProtect(t *testing.T) {
	policy := NewGrantPolicy(DefaultGrants())

	allowed := []string{
		"tool.audio.extract",
		"tool.doc.md_to_pdf",
		"tool.image.convert",
		"tool.pdf.merge",
		"tool.video.trim",
	}
	for _, toolID := range allowed {
		if !policy.Allowed(toolID) {
			t.Fatalf("default grants must allow %q", toolID)
		}
	}

	denied := []string{
		"tool.files.checksum",
		"tool.files.archive",
		"tool.pdf.protect",
		"tool.web.download",
		"tool.automation.run",
	}
	for _, toolID := range denied {
		if policy.Allowed(toolID) {
			t.Fatalf("default grants must deny %q", toolID)
		}
	}
}

func TestGrantPolicyMatrix(t *testing.T) {
	tests := []struct {
		name   string
		grants GrantsConfig
		toolID string
		want   bool
	}{
		{
			name:   "exact allow",
			grants: GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{}},
			toolID: "tool.pdf.merge",
			want:   true,
		},
		{
			name:   "exact allow does not cover a sibling",
			grants: GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{}},
			toolID: "tool.pdf.split",
			want:   false,
		},
		{
			name:   "prefix allow",
			grants: GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{}},
			toolID: "tool.pdf.split",
			want:   true,
		},
		{
			name:   "exact deny",
			grants: GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{"tool.pdf.merge"}},
			toolID: "tool.pdf.merge",
			want:   false,
		},
		{
			name:   "prefix deny",
			grants: GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{"tool.files."}},
			toolID: "tool.files.checksum",
			want:   false,
		},
		{
			name:   "deny wins over an exact allow",
			grants: GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{"tool.pdf.merge"}},
			toolID: "tool.pdf.merge",
			want:   false,
		},
		{
			name:   "deny prefix wins over an exact allow",
			grants: GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{"tool.pdf."}},
			toolID: "tool.pdf.merge",
			want:   false,
		},
		{
			name:   "empty grants deny everything",
			grants: GrantsConfig{Allow: []string{}, Deny: []string{}},
			toolID: "tool.pdf.merge",
			want:   false,
		},
		{
			name:   "empty tool id is denied",
			grants: GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{}},
			toolID: "  ",
			want:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := NewGrantPolicy(test.grants)
			if got := policy.Allowed(test.toolID); got != test.want {
				t.Fatalf("Allowed(%q) = %v, want %v", test.toolID, got, test.want)
			}
		})
	}
}

func TestStoreMigratesLegacyConfigToDefaultGrants(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"version":1,"allowedRoots":["/tmp/exports"]}`
	if err := os.WriteFile(ConfigPath(dir), []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	store := NewStore(dir)
	config, err := store.Load()
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if config.Version != ConfigVersion {
		t.Fatalf("version = %d, want %d", config.Version, ConfigVersion)
	}
	if config.ToolGrants != nil {
		t.Fatalf("a legacy config must keep grants absent so the defaults apply, got %#v", config.ToolGrants)
	}

	grants, err := store.Grants()
	if err != nil {
		t.Fatalf("read grants: %v", err)
	}
	if !NewGrantPolicy(grants).Allowed("tool.pdf.merge") {
		t.Fatal("legacy config must receive the default allow list")
	}
}

func TestStorePersistsToolGrantsAndDenyWins(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	if _, err := store.DenyTool("tool.pdf.merge"); err != nil {
		t.Fatalf("deny merge: %v", err)
	}
	grants, err := store.Grants()
	if err != nil {
		t.Fatalf("read grants: %v", err)
	}
	if NewGrantPolicy(grants).Allowed("tool.pdf.merge") {
		t.Fatal("a deny entry must win over the default tool.pdf. prefix")
	}

	// Allowing the exact tool removes the exact deny entry.
	if _, err := store.AllowTool("tool.pdf.merge"); err != nil {
		t.Fatalf("allow merge: %v", err)
	}
	grants, err = store.Grants()
	if err != nil {
		t.Fatalf("read grants after allow: %v", err)
	}
	if !NewGrantPolicy(grants).Allowed("tool.pdf.merge") {
		t.Fatal("allowing a tool must remove its exact deny entry")
	}
	for _, entry := range grants.Deny {
		if entry == "tool.pdf.merge" {
			t.Fatalf("deny list still contains the allowed tool: %v", grants.Deny)
		}
	}

	// The grant block is persisted next to the folder allowlist and versioned.
	payload, err := os.ReadFile(ConfigPath(dir))
	if err != nil {
		t.Fatalf("read mcp.json: %v", err)
	}
	var stored Config
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("decode mcp.json: %v", err)
	}
	if stored.Version != ConfigVersion || stored.ToolGrants == nil {
		t.Fatalf("unexpected stored config: %#v", stored)
	}
	if len(stored.AllowedRoots) != 0 {
		t.Fatalf("folder grants must stay untouched: %v", stored.AllowedRoots)
	}
}

func TestStoreExplicitEmptyGrantsDenyEveryTool(t *testing.T) {
	dir := t.TempDir()
	payload := `{"version":2,"allowedRoots":[],"toolGrants":{"allow":[],"deny":[]}}`
	if err := os.WriteFile(ConfigPath(dir), []byte(payload), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	grants, err := NewStore(dir).Grants()
	if err != nil {
		t.Fatalf("read grants: %v", err)
	}
	if NewGrantPolicy(grants).Allowed("tool.pdf.merge") {
		t.Fatal("an explicitly empty grant block must deny every tool")
	}
}

func TestStoreRejectsInvalidToolGrants(t *testing.T) {
	for _, entry := range []string{"not-a-tool", "tool.", "tool..merge", "tool.pdf merge"} {
		t.Run(entry, func(t *testing.T) {
			if _, err := NewStore(t.TempDir()).DenyTool(entry); err == nil {
				t.Fatalf("expected %q to be rejected", entry)
			}
		})
	}

	dir := t.TempDir()
	payload := `{"version":2,"allowedRoots":[],"toolGrants":{"allow":["nope"],"deny":[]}}`
	if err := os.WriteFile(ConfigPath(dir), []byte(payload), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := NewStore(dir).Load(); err == nil {
		t.Fatal("a config with an invalid grant entry must not load as a grant")
	}
}

func catalogIDs(t *testing.T, server *Server) map[string]bool {
	t.Helper()

	payload, isError := callIntegrationTool(t, server, "list_tools", map[string]any{})
	if isError {
		t.Fatalf("list_tools failed: %#v", payload)
	}
	tools, ok := payload["tools"].([]any)
	if !ok {
		t.Fatalf("expected a tools array, got %#v", payload["tools"])
	}

	ids := make(map[string]bool, len(tools))
	for _, raw := range tools {
		entry := raw.(map[string]any)
		id, _ := entry["id"].(string)
		ids[id] = true
	}

	return ids
}

func TestListToolsCatalogAndRunJobAgreeOnGrants(t *testing.T) {
	server, _ := newIntegrationServer(t, nil)

	tests := []struct {
		name    string
		grants  *GrantsConfig
		toolID  string
		allowed bool
	}{
		{
			name:    "exact allow",
			grants:  &GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{}},
			toolID:  "tool.pdf.merge",
			allowed: true,
		},
		{
			name:    "prefix allow",
			grants:  &GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{}},
			toolID:  "tool.pdf.split",
			allowed: true,
		},
		{
			name:    "exact deny",
			grants:  &GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{"tool.pdf.merge"}},
			toolID:  "tool.pdf.merge",
			allowed: false,
		},
		{
			name:    "prefix deny",
			grants:  &GrantsConfig{Allow: []string{"tool.pdf."}, Deny: []string{"tool.pdf."}},
			toolID:  "tool.pdf.split",
			allowed: false,
		},
		{
			name:    "deny wins",
			grants:  &GrantsConfig{Allow: []string{"tool.pdf.merge"}, Deny: []string{"tool.pdf.merge"}},
			toolID:  "tool.pdf.merge",
			allowed: false,
		},
		{
			name:    "empty grants",
			grants:  &GrantsConfig{Allow: []string{}, Deny: []string{}},
			toolID:  "tool.pdf.merge",
			allowed: false,
		},
		{
			name:    "defaults deny protect",
			grants:  nil,
			toolID:  "tool.pdf.protect",
			allowed: false,
		},
		{
			name:    "defaults allow merge",
			grants:  nil,
			toolID:  "tool.pdf.merge",
			allowed: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.grants == nil {
				server.grants = NewGrantPolicy(DefaultGrants())
			} else {
				server.grants = NewGrantPolicy(*test.grants)
			}

			listed := catalogIDs(t, server)[test.toolID]
			payload, isError := callIntegrationTool(t, server, "run_job", map[string]any{
				"toolId":     test.toolID,
				"inputPaths": []string{filepath.Join(t.TempDir(), "missing.pdf")},
			})
			runAllowed := !(isError && payloadErrorCode(payload) == mcpToolNotAllowed)

			if listed != test.allowed {
				t.Fatalf("catalog listed = %v, want %v", listed, test.allowed)
			}
			if runAllowed != test.allowed {
				t.Fatalf("run_job allowed = %v, want %v (payload=%#v)", runAllowed, test.allowed, payload)
			}
			if listed != runAllowed {
				t.Fatalf("tools/list and run_job disagree: listed=%v runnable=%v", listed, runAllowed)
			}
		})
	}
}

func TestRunJobDeniedByGrantIsAudited(t *testing.T) {
	dir := t.TempDir()
	server, auditPath := newIntegrationServerWithGrants(t, []string{dir}, &GrantsConfig{
		Allow: []string{"tool.pdf."},
		Deny:  []string{"tool.pdf.merge"},
	})
	first, second := mergeInputs(t, dir)

	payload, isError := callIntegrationTool(t, server, "run_job", map[string]any{
		"toolId":     "tool.pdf.merge",
		"inputPaths": []string{first, second},
		"outputDir":  dir,
	})
	if !isError {
		t.Fatalf("expected the grant to deny the run, got %#v", payload)
	}
	if code := payloadErrorCode(payload); code != mcpToolNotAllowed {
		t.Fatalf("expected %s, got %q", mcpToolNotAllowed, code)
	}
	if _, err := os.Stat(filepath.Join(dir, "first_merged.pdf")); !os.IsNotExist(err) {
		t.Fatalf("a denied run must not write an output, got %v", err)
	}

	entries := readAuditLines(t, auditPath)
	if len(entries) != 1 {
		t.Fatalf("expected one audit line, got %d", len(entries))
	}
	entry := entries[0]
	if entry["tool"] != "tool.pdf.merge" || entry["status"] != "denied" || entry["errorCode"] != mcpToolNotAllowed {
		t.Fatalf("unexpected audit entry: %#v", entry)
	}
}

func TestStoreResetGrantsRestoresDefaultsAndKeepsRoots(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	folder := filepath.Join(dir, "exports")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("create exports: %v", err)
	}
	if _, err := store.Allow(folder); err != nil {
		t.Fatalf("allow exports: %v", err)
	}

	if _, err := store.DenyTool("tool.pdf.merge"); err != nil {
		t.Fatalf("deny merge: %v", err)
	}
	if _, err := store.AllowTool("tool.files.checksum"); err != nil {
		t.Fatalf("allow checksum: %v", err)
	}

	grants, err := store.ResetGrants()
	if err != nil {
		t.Fatalf("reset grants: %v", err)
	}

	defaults := DefaultGrants()
	if !reflect.DeepEqual(grants.Allow, defaults.Allow) || !reflect.DeepEqual(grants.Deny, defaults.Deny) {
		t.Fatalf("reset grants = %#v, want %#v", grants, defaults)
	}
	if !NewGrantPolicy(grants).Allowed("tool.pdf.merge") {
		t.Fatal("reset must restore tool.pdf.merge inside the default allow prefix")
	}
	if NewGrantPolicy(grants).Allowed("tool.files.checksum") {
		t.Fatal("reset must drop the extra tool.files grant")
	}

	roots, err := store.Roots()
	if err != nil {
		t.Fatalf("read roots: %v", err)
	}
	if len(roots) != 1 || roots[0] != folder {
		t.Fatalf("reset must keep folder roots, got %v", roots)
	}
}
