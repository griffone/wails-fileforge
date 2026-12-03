//go:build linux

package app

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const appImageDesktopID = "com.fileforge.desktop"

// EnsureAppImageDesktopIntegration installs a per-user desktop entry and icon
// when FileForge runs from an AppImage. Desktops match a Wayland window to its
// launcher through the application ID; without an installed .desktop entry KDE
// falls back to the generic Wayland icon even though the binary carries its own
// artwork. The install runs before the first window is created, so the desktop
// can associate that window from the start.
//
// Outside an AppImage this is a no-op: distro packages install the same entry
// and icon themselves.
func EnsureAppImageDesktopIntegration(icon, desktopEntry []byte) {
	appImage := os.Getenv("APPIMAGE")
	if appImage == "" {
		return
	}
	if len(icon) == 0 || len(desktopEntry) == 0 {
		log.Printf("desktop.integration.skipped reason=missing_embedded_assets")
		return
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" || !filepath.IsAbs(dataHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Printf("desktop.integration.skipped reason=no_data_home err=%v", err)
			return
		}
		dataHome = filepath.Join(home, ".local", "share")
	}

	changed, err := ensureAppImageDesktop(dataHome, appImage, icon, desktopEntry)
	if err != nil {
		// A read-only home or a locked-down sandbox must never block startup.
		log.Printf("desktop.integration.failed err=%v", err)
		return
	}
	if changed {
		log.Printf("desktop.integration.installed appimage=%s", appImage)
	}
}

// ensureAppImageDesktop writes the entry and icon and reports whether either
// file changed. Repeated launches are a no-op, so a running desktop is not
// forced to rebuild its caches on every start.
func ensureAppImageDesktop(dataHome, appImage string, icon, desktopEntry []byte) (bool, error) {
	appsDir := filepath.Join(dataHome, "applications")
	iconDir := filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps")
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return false, fmt.Errorf("create applications dir: %w", err)
	}
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		return false, fmt.Errorf("create icon dir: %w", err)
	}

	entry, err := renderDesktopEntry(desktopEntry, appImage)
	if err != nil {
		return false, err
	}
	entryChanged, err := writeIfChanged(filepath.Join(appsDir, appImageDesktopID+".desktop"), entry, 0o644)
	if err != nil {
		return false, fmt.Errorf("write desktop entry: %w", err)
	}
	iconChanged, err := writeIfChanged(filepath.Join(iconDir, appImageDesktopID+".png"), icon, 0o644)
	if err != nil {
		return false, fmt.Errorf("write icon: %w", err)
	}
	return entryChanged || iconChanged, nil
}

// renderDesktopEntry rewrites the packaged template so Exec points at the
// AppImage instead of the distro binary. Everything else (icon name, window
// class, MIME types) stays identical to the packaged entry.
func renderDesktopEntry(template []byte, appImage string) ([]byte, error) {
	lines := strings.Split(string(template), "\n")
	execLine := "Exec=" + desktopExecArg(appImage) + " %u"
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "Exec=") {
			lines[i] = execLine
			replaced = true
			break
		}
	}
	if !replaced {
		return nil, fmt.Errorf("desktop template has no Exec line")
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// desktopExecArg quotes an executable path for a desktop entry's Exec field.
// Paths with spaces are common for AppImages; quotes, backticks, dollar signs
// and backslashes are escaped inside the quoted argument, and a literal percent
// sign is doubled so it is not read as a field code.
func desktopExecArg(path string) string {
	escaped := strings.ReplaceAll(path, "%", "%%")

	var b strings.Builder
	b.WriteByte('"')
	for _, r := range escaped {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func writeIfChanged(path string, data []byte, perm os.FileMode) (bool, error) {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return false, nil
	}
	return true, writeFileAtomic(path, data, perm)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".fileforge-integration-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)

	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
