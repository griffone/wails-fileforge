package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/version"
)

// mcpStdin is the protocol input. It is a variable so tests can drive
// `mcp serve` without replacing os.Stdin.
var mcpStdin io.Reader = os.Stdin

// runMCP handles `mcp serve`, the folder allowlist commands and their help.
func runMCP(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printMCPUsage(stderr)
		return exitValidation
	}

	switch args[0] {
	case "help", "-h", "--help":
		printMCPUsage(stdout)
		return exitSuccess
	case "serve":
		return runMCPServe(ctx, args[1:], stdout, stderr)
	case "allow":
		return runMCPAllow(args[1:], stdout, stderr)
	case "deny":
		return runMCPDeny(args[1:], stdout, stderr)
	case "list":
		return runMCPList(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown mcp command %q\n\n", args[0])
		printMCPUsage(stderr)
		return exitValidation
	}
}

// runMCPServe composes the headless stack and speaks MCP on stdout. Nothing
// except JSON-RPC responses is written to stdout; startup and errors go to
// stderr.
func runMCPServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "usage: fileforge-cli mcp serve")
		return exitValidation
	}

	dir, err := mcp.DefaultDir()
	if err != nil {
		fmt.Fprintf(stderr, "mcp serve: %v\n", err)
		return exitInternal
	}

	store := mcp.NewStore(dir)
	config, loadErr := store.Load()
	if loadErr != nil {
		// A corrupt or unreadable allowlist must never be treated as a grant.
		// Start with an empty policy and no tool grants so every request is
		// denied with a clear message the user can act on.
		fmt.Fprintf(stderr, "mcp serve: %v; starting with an empty allowlist and no tool grants (all requests denied)\n", loadErr)
		config = mcp.Config{
			Version:      mcp.ConfigVersion,
			AllowedRoots: []string{},
			ToolGrants:   &mcp.GrantsConfig{Allow: []string{}, Deny: []string{}},
		}
	}

	stack := newStack()
	defer stack.close()

	policy := mcp.NewPolicy(config.AllowedRoots)
	grants := mcp.NewGrantPolicy(mcp.EffectiveGrants(config.ToolGrants))
	server := mcp.NewServer(mcp.Deps{
		Registry: stack.registry,
		Tooling:  stack.tooling,
		Recipes:  stack.recipes,
		Presets:  stack.presets,
		Policy:   policy,
		Grants:   grants,
		Audit:    mcp.NewAuditLog(mcp.AuditPath(dir)),
		Version:  version.Number(),
		Stderr:   stderr,
	})

	fmt.Fprintf(stderr, "fileforge mcp: serving stdio with %d allowed root(s) and %d allow / %d deny tool grant(s)\n",
		len(policy.Roots()), len(grants.Allow()), len(grants.Deny()))

	if err := server.Serve(ctx, mcpStdin, stdout); err != nil {
		fmt.Fprintf(stderr, "mcp serve: %v\n", err)
		return exitInternal
	}

	return exitSuccess
}

// runMCPAllow grants a folder or a tool scope. It never runs a job.
func runMCPAllow(args []string, stdout, stderr io.Writer) int {
	target, toolScope, ok := singleMCPGrantArg("allow", args, stderr)
	if !ok {
		return exitValidation
	}

	store, code := openMCPStore(stderr)
	if code != exitSuccess {
		return code
	}

	if toolScope {
		granted, err := store.AllowTool(target)
		if err != nil {
			fmt.Fprintf(stderr, "mcp allow: %v\n", err)
			return exitValidation
		}
		fmt.Fprintf(stdout, "allowed %s\n", granted)
		return exitSuccess
	}

	normalized, err := store.Allow(target)
	if err != nil {
		fmt.Fprintf(stderr, "mcp allow: %v\n", err)
		return exitValidation
	}

	fmt.Fprintf(stdout, "allowed %s\n", normalized)
	return exitSuccess
}

// runMCPDeny revokes a folder or denies a tool scope. It never runs a job.
func runMCPDeny(args []string, stdout, stderr io.Writer) int {
	target, toolScope, ok := singleMCPGrantArg("deny", args, stderr)
	if !ok {
		return exitValidation
	}

	store, code := openMCPStore(stderr)
	if code != exitSuccess {
		return code
	}

	if toolScope {
		denied, err := store.DenyTool(target)
		if err != nil {
			fmt.Fprintf(stderr, "mcp deny: %v\n", err)
			return exitValidation
		}
		fmt.Fprintf(stdout, "denied %s\n", denied)
		return exitSuccess
	}

	removed, err := store.Deny(target)
	if err != nil {
		fmt.Fprintf(stderr, "mcp deny: %v\n", err)
		return exitValidation
	}
	if len(removed) == 0 {
		fmt.Fprintf(stdout, "%s was not in the allowlist\n", strings.TrimSpace(target))
		return exitSuccess
	}

	for _, root := range removed {
		fmt.Fprintf(stdout, "denied %s\n", root)
	}
	return exitSuccess
}

// runMCPList prints the stored roots, one per line, or the effective tool
// grants with `mcp list tools`.
func runMCPList(args []string, stdout, stderr io.Writer) int {
	showTools := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "tools" || args[0] == "--tools"):
		showTools = true
	default:
		fmt.Fprintln(stderr, "usage: fileforge-cli mcp list [tools]")
		return exitValidation
	}

	store, code := openMCPStore(stderr)
	if code != exitSuccess {
		return code
	}

	if showTools {
		grants, err := store.Grants()
		if err != nil {
			fmt.Fprintf(stderr, "mcp list: %v\n", err)
			return exitInternal
		}
		for _, entry := range grants.Allow {
			fmt.Fprintf(stdout, "allow\t%s\n", entry)
		}
		for _, entry := range grants.Deny {
			fmt.Fprintf(stdout, "deny\t%s\n", entry)
		}
		return exitSuccess
	}

	roots, err := store.Roots()
	if err != nil {
		fmt.Fprintf(stderr, "mcp list: %v\n", err)
		return exitInternal
	}

	for _, root := range roots {
		fmt.Fprintln(stdout, root)
	}
	if len(roots) == 0 {
		fmt.Fprintln(stderr, "no allowed roots; every MCP request is denied")
	}

	return exitSuccess
}

func isToolGrant(target string) bool {
	return strings.HasPrefix(strings.TrimSpace(target), "tool.")
}

// singleMCPGrantArg distinguishes a folder from a tool scope. An argument
// starting with "tool." is a tool grant; `--tool` selects the tool form
// explicitly so a typo is rejected instead of being treated as a folder.
func singleMCPGrantArg(command string, args []string, stderr io.Writer) (string, bool, bool) {
	usage := fmt.Sprintf("usage: fileforge-cli mcp %s <dir|tool-id>\n       fileforge-cli mcp %s --tool <tool-id|prefix>\n", command, command)
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stderr, usage)
		return "", false, false
	}
	if len(args) == 2 && args[0] == "--tool" && strings.TrimSpace(args[1]) != "" {
		return args[1], true, true
	}
	if len(args) == 1 && args[0] == "--tool" {
		fmt.Fprint(stderr, usage)
		return "", false, false
	}
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		fmt.Fprint(stderr, usage)
		return "", false, false
	}

	return args[0], isToolGrant(args[0]), true
}

func openMCPStore(stderr io.Writer) (*mcp.Store, int) {
	dir, err := mcp.DefaultDir()
	if err != nil {
		fmt.Fprintf(stderr, "mcp: %v\n", err)
		return nil, exitInternal
	}

	return mcp.NewStore(dir), exitSuccess
}

func printMCPUsage(w io.Writer) {
	fmt.Fprint(w, `fileforge-cli mcp serves the local Model Context Protocol server and manages its grants.

Usage:
  fileforge-cli mcp serve                  speak MCP over stdio; stdout is protocol only
  fileforge-cli mcp allow <dir>            grant a folder to MCP tools
  fileforge-cli mcp allow <tool-id|prefix> allow a tool or a domain prefix
  fileforge-cli mcp deny <dir>             revoke a folder
  fileforge-cli mcp deny <tool-id|prefix>  deny a tool or a domain prefix
  fileforge-cli mcp list                   print the allowed roots
  fileforge-cli mcp list tools             print the effective tool grants

The grants live in mcp.json in the FileForge config directory. Every input path,
output directory and path-valued option in a request must resolve, after
symbolic links, inside an allowed root. An empty allowlist denies everything.
Each catalog tool must also be granted; a deny entry always wins over an allow
entry. Defaults allow tool.audio., tool.doc., tool.image., tool.pdf. and
tool.video., and deny tool.files. and tool.pdf.protect.

No MCP tool can add, remove or list grants; only these commands can. Restart the
MCP client after changing grants so the server reloads them.

Grant a folder and a tool scope before connecting a client:
  fileforge-cli mcp allow ~/Documents/Exports
  fileforge-cli mcp allow tool.pdf.protect
`)
}
