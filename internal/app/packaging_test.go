package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxDesktopEntryRegistersFileTypes(t *testing.T) {
	content := readRepoFile(t, "build", "linux", "com.fileforge.desktop.desktop")
	lines := desktopLines(content)

	assertDesktopLine(t, lines, "Exec", "fileforge-desktop %u")
	assertDesktopLine(t, lines, "Name", "FileForge")
	assertDesktopLine(t, lines, "StartupWMClass", "com.fileforge.desktop")
	assertDesktopLine(t, lines, "Icon", "com.fileforge.desktop")

	categories := desktopValue(lines, "Categories")
	for _, category := range []string{"Graphics", "Office", "Utility"} {
		if !strings.Contains(categories, category) {
			t.Errorf("Categories %q is missing %q", categories, category)
		}
	}
	if strings.Contains(categories, "Development") {
		t.Errorf("Categories %q still carries Development", categories)
	}

	mime := desktopValue(lines, "MimeType")
	for _, expected := range []string{
		"application/x-fileforge-document",
		"application/pdf",
		"image/png",
		"image/jpeg",
		"video/mp4",
		"audio/mpeg",
		"text/markdown",
		"application/zip",
	} {
		if !strings.Contains(mime, expected) {
			t.Errorf("MimeType %q is missing %q", mime, expected)
		}
	}
}

func TestLinuxMimePackageDocumentsFfdoc(t *testing.T) {
	content := readRepoFile(t, "build", "linux", "fileforge-desktop-mime.xml")
	if !strings.Contains(content, `type="application/x-fileforge-document"`) {
		t.Error("mime package does not declare application/x-fileforge-document")
	}
	if !strings.Contains(content, `pattern="*.ffdoc"`) {
		t.Error("mime package does not claim *.ffdoc")
	}
}

func TestWindowsInstallerRegistersEveryCuratedExtension(t *testing.T) {
	content := readRepoFile(t, "build", "windows", "nsis", "wails_tools.nsh")
	for _, ext := range OpenFileExtensions {
		name := strings.TrimPrefix(ext, ".")
		if !strings.Contains(content, `APP_ASSOCIATE "`+name+`"`) {
			t.Errorf("wails_tools.nsh has no APP_ASSOCIATE for %q", name)
		}
		if !strings.Contains(content, `APP_UNASSOCIATE "`+name+`"`) {
			t.Errorf("wails_tools.nsh has no APP_UNASSOCIATE for %q", name)
		}
	}
	if !strings.Contains(content, "!macro wails.associateFiles") {
		t.Error("wails.associateFiles macro is missing")
	}
	if !strings.Contains(content, "!macro wails.unassociateFiles") {
		t.Error("wails.unassociateFiles macro is missing")
	}
}

func TestBuildConfigDeclaresCuratedExtensions(t *testing.T) {
	content := readRepoFile(t, "build", "config.yml")
	for _, ext := range OpenFileExtensions {
		name := strings.TrimPrefix(ext, ".")
		if !strings.Contains(content, "ext: "+name+"\n") {
			t.Errorf("build/config.yml has no fileAssociations entry for %q", name)
		}
	}
}

func readRepoFile(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{"..", ".."}, parts...)...)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}

func desktopLines(content string) []string {
	lines := strings.Split(content, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimSpace(line)
	}
	return lines
}

func desktopValue(lines []string, key string) string {
	prefix := key + "="
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}

func assertDesktopLine(t *testing.T, lines []string, key, want string) {
	t.Helper()
	if got := desktopValue(lines, key); got != want {
		t.Errorf("%s = %q, want %q", key, got, want)
	}
}
