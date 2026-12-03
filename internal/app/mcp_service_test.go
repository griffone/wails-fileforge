package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/models"
)

func newTestMCPService(t *testing.T) (*MCPService, string) {
	t.Helper()

	dir := t.TempDir()

	return NewMCPService(dir), dir
}

func grantsOf(result MCPConfigResult) mcp.GrantsConfig {
	return mcp.GrantsConfig{Allow: result.Config.Allow, Deny: result.Config.Deny}
}

func TestMCPServiceLoadsTheConfigWithoutWritingAnything(t *testing.T) {
	service, dir := newTestMCPService(t)

	result := service.GetMCPConfig()
	if !result.Success {
		t.Fatalf("load config: %s (%s/%s)", result.Message, result.Code, result.DetailCode)
	}

	if result.Config.ConfigPath != mcp.ConfigPath(dir) {
		t.Fatalf("config path = %q, want %q", result.Config.ConfigPath, mcp.ConfigPath(dir))
	}
	if len(result.Config.AllowedRoots) != 0 {
		t.Fatalf("fresh config roots = %v, want empty", result.Config.AllowedRoots)
	}

	defaults := mcp.DefaultGrants()
	if !reflect.DeepEqual(result.Config.Defaults.Allow, defaults.Allow) ||
		!reflect.DeepEqual(result.Config.Defaults.Deny, defaults.Deny) {
		t.Fatalf("defaults = %#v, want %#v", result.Config.Defaults, defaults)
	}
	if !reflect.DeepEqual(result.Config.Allow, defaults.Allow) ||
		!reflect.DeepEqual(result.Config.Deny, defaults.Deny) {
		t.Fatalf("effective grants = %#v, want the shipped defaults", grantsOf(result))
	}
	if result.Config.ServeCommand != MCPServeCommand {
		t.Fatalf("serve command = %q, want %q", result.Config.ServeCommand, MCPServeCommand)
	}

	// Reading is not an edit: neither the config nor the audit log appears.
	if _, err := os.Stat(mcp.ConfigPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("a read must not create mcp.json, got %v", err)
	}
	if _, err := os.Stat(mcp.AuditPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("the Settings service must never write the audit log, got %v", err)
	}
}

func TestMCPServiceAddsAndRemovesAFolderRoot(t *testing.T) {
	service, dir := newTestMCPService(t)
	folder := filepath.Join(dir, "exports")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("create exports: %v", err)
	}

	added := service.AddMCPRoot(folder)
	if !added.Success {
		t.Fatalf("add root: %s (%s/%s)", added.Message, added.Code, added.DetailCode)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatalf("resolve exports: %v", err)
	}
	if !reflect.DeepEqual(added.Config.AllowedRoots, []string{resolved}) {
		t.Fatalf("roots = %v, want [%s]", added.Config.AllowedRoots, resolved)
	}

	// Granting the same folder twice is a no-op.
	if again := service.AddMCPRoot(folder); !again.Success {
		t.Fatalf("add duplicate root: %s", again.Message)
	}
	if againRoots := service.GetMCPConfig().Config.AllowedRoots; len(againRoots) != 1 {
		t.Fatalf("duplicate roots = %v, want one", againRoots)
	}

	removed := service.RemoveMCPRoot(folder)
	if !removed.Success {
		t.Fatalf("remove root: %s", removed.Message)
	}
	if len(removed.Config.AllowedRoots) != 0 {
		t.Fatalf("roots after removal = %v, want empty", removed.Config.AllowedRoots)
	}

	// Removing an unknown folder is a no-op, not an error.
	if missing := service.RemoveMCPRoot(filepath.Join(dir, "never-granted")); !missing.Success {
		t.Fatalf("remove unknown root: %s", missing.Message)
	}
}

func TestMCPServiceGrantsToolsByExactIDAndPrefixAndDenyWins(t *testing.T) {
	service, _ := newTestMCPService(t)

	denied := service.DenyMCPTool("tool.pdf.merge")
	if !denied.Success {
		t.Fatalf("deny tool: %s (%s/%s)", denied.Message, denied.Code, denied.DetailCode)
	}
	if policy := mcp.NewGrantPolicy(grantsOf(denied)); policy.Allowed("tool.pdf.merge") {
		t.Fatalf("exact deny must win over the default tool.pdf. prefix: %#v", grantsOf(denied))
	}
	if policy := mcp.NewGrantPolicy(grantsOf(denied)); !policy.Allowed("tool.pdf.split") {
		t.Fatalf("an exact deny must not block a sibling: %#v", grantsOf(denied))
	}

	// Allowing the exact tool removes that exact deny entry.
	allowed := service.AllowMCPTool("tool.pdf.merge")
	if !allowed.Success {
		t.Fatalf("allow tool: %s", allowed.Message)
	}
	if policy := mcp.NewGrantPolicy(grantsOf(allowed)); !policy.Allowed("tool.pdf.merge") {
		t.Fatalf("exact allow must remove the exact deny: %#v", grantsOf(allowed))
	}

	// A deny prefix still wins over an exact allow.
	prefixDenied := service.DenyMCPTool("tool.pdf.")
	if !prefixDenied.Success {
		t.Fatalf("deny prefix: %s", prefixDenied.Message)
	}
	exactAllowed := service.AllowMCPTool("tool.pdf.merge")
	if !exactAllowed.Success {
		t.Fatalf("allow after prefix deny: %s", exactAllowed.Message)
	}
	if policy := mcp.NewGrantPolicy(grantsOf(exactAllowed)); policy.Allowed("tool.pdf.merge") {
		t.Fatalf("a deny prefix must win over an exact allow: %#v", grantsOf(exactAllowed))
	}

	// A domain grant adds the prefix to the allow list.
	domain := service.AllowMCPTool("tool.audio.")
	if !domain.Success {
		t.Fatalf("allow domain: %s", domain.Message)
	}
	if policy := mcp.NewGrantPolicy(grantsOf(domain)); !policy.Allowed("tool.audio.extract") {
		t.Fatalf("domain grant must allow its tools: %#v", grantsOf(domain))
	}
}

func TestMCPServiceResetRestoresDefaultsAndKeepsRoots(t *testing.T) {
	service, dir := newTestMCPService(t)
	folder := filepath.Join(dir, "exports")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("create exports: %v", err)
	}
	if result := service.AddMCPRoot(folder); !result.Success {
		t.Fatalf("add root: %s", result.Message)
	}
	if result := service.DenyMCPTool("tool.pdf.merge"); !result.Success {
		t.Fatalf("deny merge: %s", result.Message)
	}
	if result := service.AllowMCPTool("tool.files.checksum"); !result.Success {
		t.Fatalf("allow checksum: %s", result.Message)
	}

	reset := service.ResetMCPGrants()
	if !reset.Success {
		t.Fatalf("reset grants: %s", reset.Message)
	}

	defaults := mcp.DefaultGrants()
	if !reflect.DeepEqual(reset.Config.Allow, defaults.Allow) ||
		!reflect.DeepEqual(reset.Config.Deny, defaults.Deny) {
		t.Fatalf("reset grants = %#v, want %#v", grantsOf(reset), defaults)
	}
	if len(reset.Config.AllowedRoots) != 1 {
		t.Fatalf("reset must keep folder roots, got %v", reset.Config.AllowedRoots)
	}
}

func TestMCPServiceRejectsInvalidEntriesWithATypedError(t *testing.T) {
	service, _ := newTestMCPService(t)
	before := service.GetMCPConfig()

	for _, entry := range []string{"", "not-a-tool", "tool.", "tool.pdf merge"} {
		result := service.AllowMCPTool(entry)
		if result.Success {
			t.Fatalf("allow %q must fail", entry)
		}
		if result.Code != models.ErrorCodeValidationInvalidInput {
			t.Fatalf("allow %q code = %q, want %q", entry, result.Code, models.ErrorCodeValidationInvalidInput)
		}
		if result.DetailCode != mcpGrantInvalidDetailCode {
			t.Fatalf("allow %q detail code = %q, want %q", entry, result.DetailCode, mcpGrantInvalidDetailCode)
		}
		if result.Message == "" {
			t.Fatalf("allow %q must explain the rejection", entry)
		}
		if !reflect.DeepEqual(grantsOf(result), grantsOf(before)) {
			t.Fatalf("a rejected entry must not change grants: %#v", grantsOf(result))
		}
	}

	root := service.AddMCPRoot(filepath.Join(t.TempDir(), "missing"))
	if root.Success {
		t.Fatal("adding a missing folder must fail")
	}
	if root.Code != models.ErrorCodeValidationInvalidInput || root.DetailCode != mcpRootInvalidDetailCode {
		t.Fatalf("missing folder error = %s/%s, want %s/%s", root.Code, root.DetailCode, models.ErrorCodeValidationInvalidInput, mcpRootInvalidDetailCode)
	}
}

func TestMCPServiceIsUnavailableWithoutAConfigDirectory(t *testing.T) {
	service := NewMCPService("")

	result := service.GetMCPConfig()
	if result.Success {
		t.Fatal("an empty config directory must report unavailable")
	}
	if result.Code != models.ErrorCodeExecIOTransient || result.DetailCode != mcpConfigUnavailableDetailCode {
		t.Fatalf("unavailable error = %s/%s, want %s/%s", result.Code, result.DetailCode, models.ErrorCodeExecIOTransient, mcpConfigUnavailableDetailCode)
	}
	if result.Config.ServeCommand != MCPServeCommand {
		t.Fatalf("serve command = %q, want %q", result.Config.ServeCommand, MCPServeCommand)
	}
}
