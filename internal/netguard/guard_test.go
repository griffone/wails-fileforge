package netguard

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// approvedNetworkImports lists every internal package allowed to import net,
// net/http or net/http/httptest outside test files. Each entry is a deliberate
// decision, not a place to add a future tool that dials.
var approvedNetworkImports = map[string]string{
	"internal/netguard":          "the single egress choke point",
	"internal/web":               "yt-dlp child process host; the Go side must not dial",
	"internal/update":            "release feed and asset downloads through netguard",
	"internal/toolchain":         "binary and model downloads through netguard",
	"internal/app":               "Wails asset/SPA HTTP handlers; local only",
	"internal/media":             "loopback media server; inbound only",
	"internal/platform/mimetype": "content-type sniffing only; no dialing",
}

// TestNoToolDialsOutsideNetguard fails when any package outside the explicit
// allowlist imports net/http (or net, which includes net.Dial). A future tool
// cannot quietly add a network call. Test files are excluded because they may
// legitimately use httptest against the netguard transport.
func TestNoToolDialsOutsideNetguard(t *testing.T) {
	root := repoRoot(t)
	internalRoot := filepath.Join(root, "internal")

	err := filepath.WalkDir(internalRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relativeDir, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		pkg := filepath.ToSlash(relativeDir)
		if _, approved := approvedNetworkImports[pkg]; approved {
			return nil
		}

		parsed, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imported := range parsed.Imports {
			importPath := strings.Trim(imported.Path.Value, `"`)
			switch importPath {
			case "net", "net/http", "net/http/httptest":
				t.Errorf(
					"package %s imports %s outside the approved network allowlist; route the request through internal/netguard instead (approved: %s)",
					pkg,
					importPath,
					approvedList(),
				)
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk internal packages: %v", err)
	}
}

func approvedList() string {
	names := make([]string, 0, len(approvedNetworkImports))
	for name := range approvedNetworkImports {
		names = append(names, name)
	}

	// The map is small; the stable order keeps the failure message readable.
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}

	return strings.Join(names, ", ")
}

func repoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}

	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
