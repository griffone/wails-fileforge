//go:build linux

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testDesktopEntry = `[Desktop Entry]
Type=Application
Name=FileForge
Exec=fileforge-desktop %u
Icon=com.fileforge.desktop
StartupWMClass=com.fileforge.desktop
`

func TestEnsureAppImageDesktopInstallsEntryAndIcon(t *testing.T) {
	dataHome := t.TempDir()
	appImage := `/tmp/My Apps/FileForge 100%.AppImage`
	icon := []byte("fake-png")

	changed, err := ensureAppImageDesktop(dataHome, appImage, icon, []byte(testDesktopEntry))
	if err != nil {
		t.Fatalf("ensureAppImageDesktop() error = %v", err)
	}
	if !changed {
		t.Fatal("first install should report a change")
	}

	entryPath := filepath.Join(dataHome, "applications", appImageDesktopID+".desktop")
	entry, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("read desktop entry: %v", err)
	}
	wantExec := `Exec="/tmp/My Apps/FileForge 100%%.AppImage" %u`
	if !strings.Contains(string(entry), wantExec) {
		t.Fatalf("desktop entry missing %q:\n%s", wantExec, entry)
	}
	for _, want := range []string{"Icon=com.fileforge.desktop", "StartupWMClass=com.fileforge.desktop"} {
		if !strings.Contains(string(entry), want) {
			t.Fatalf("desktop entry missing %q:\n%s", want, entry)
		}
	}

	iconPath := filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", appImageDesktopID+".png")
	gotIcon, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatalf("read icon: %v", err)
	}
	if string(gotIcon) != string(icon) {
		t.Fatalf("icon bytes = %q, want %q", gotIcon, icon)
	}

	info, err := os.Stat(entryPath)
	if err != nil {
		t.Fatalf("stat desktop entry: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("desktop entry mode = %o, want 644", got)
	}
}

func TestEnsureAppImageDesktopIsIdempotent(t *testing.T) {
	dataHome := t.TempDir()
	appImage := "/tmp/FileForge.AppImage"

	if _, err := ensureAppImageDesktop(dataHome, appImage, []byte("icon"), []byte(testDesktopEntry)); err != nil {
		t.Fatalf("first install: %v", err)
	}
	changed, err := ensureAppImageDesktop(dataHome, appImage, []byte("icon"), []byte(testDesktopEntry))
	if err != nil {
		t.Fatalf("second install: %v", err)
	}
	if changed {
		t.Fatal("second install with identical data should not report a change")
	}
}

func TestEnsureAppImageDesktopUpdatesMovedAppImage(t *testing.T) {
	dataHome := t.TempDir()
	if _, err := ensureAppImageDesktop(dataHome, "/tmp/Old/FileForge.AppImage", []byte("icon"), []byte(testDesktopEntry)); err != nil {
		t.Fatalf("first install: %v", err)
	}

	changed, err := ensureAppImageDesktop(dataHome, "/tmp/New/FileForge.AppImage", []byte("icon"), []byte(testDesktopEntry))
	if err != nil {
		t.Fatalf("update install: %v", err)
	}
	if !changed {
		t.Fatal("a moved AppImage should rewrite the entry")
	}

	entry, err := os.ReadFile(filepath.Join(dataHome, "applications", appImageDesktopID+".desktop"))
	if err != nil {
		t.Fatalf("read desktop entry: %v", err)
	}
	if !strings.Contains(string(entry), `Exec="/tmp/New/FileForge.AppImage" %u`) {
		t.Fatalf("entry did not follow the new path:\n%s", entry)
	}
	if strings.Contains(string(entry), "/tmp/Old/FileForge.AppImage") {
		t.Fatalf("entry still points at the old path:\n%s", entry)
	}
}

func TestRenderDesktopEntryRequiresExec(t *testing.T) {
	_, err := renderDesktopEntry([]byte("[Desktop Entry]\nName=FileForge\n"), "/tmp/FileForge.AppImage")
	if err == nil {
		t.Fatal("renderDesktopEntry() should fail when the template has no Exec line")
	}
}

func TestDesktopExecArgQuotesSpecialCharacters(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{path: "/tmp/FileForge.AppImage", want: `"/tmp/FileForge.AppImage"`},
		{path: `/tmp/a"b\c$d`, want: `"/tmp/a\"b\\c\$d"`},
		{path: "/tmp/100%.AppImage", want: `"/tmp/100%%.AppImage"`},
	}
	for _, testCase := range cases {
		if got := desktopExecArg(testCase.path); got != testCase.want {
			t.Errorf("desktopExecArg(%q) = %q, want %q", testCase.path, got, testCase.want)
		}
	}
}

func TestEnsureAppImageDesktopIntegrationSkipsWithoutAppImage(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("APPIMAGE", "")
	t.Setenv("XDG_DATA_HOME", dataHome)

	EnsureAppImageDesktopIntegration([]byte("icon"), []byte(testDesktopEntry))

	if _, err := os.Stat(filepath.Join(dataHome, "applications")); !os.IsNotExist(err) {
		t.Fatalf("applications dir should not be created outside an AppImage, err = %v", err)
	}
}

func TestEnsureAppImageDesktopIntegrationInstallsForAppImage(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("APPIMAGE", "/tmp/App Dir/FileForge.AppImage")
	t.Setenv("XDG_DATA_HOME", dataHome)

	EnsureAppImageDesktopIntegration([]byte("icon"), []byte(testDesktopEntry))

	entry, err := os.ReadFile(filepath.Join(dataHome, "applications", appImageDesktopID+".desktop"))
	if err != nil {
		t.Fatalf("read desktop entry: %v", err)
	}
	if !strings.Contains(string(entry), `Exec="/tmp/App Dir/FileForge.AppImage" %u`) {
		t.Fatalf("desktop entry has the wrong Exec:\n%s", entry)
	}
	if _, err := os.Stat(filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", appImageDesktopID+".png")); err != nil {
		t.Fatalf("icon was not installed: %v", err)
	}
}
