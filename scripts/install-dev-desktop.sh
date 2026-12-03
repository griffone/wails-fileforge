#!/usr/bin/env bash
# Install a user-level .desktop entry for the current checkout so the Linux
# panel/dock can associate the running window with the FileForge icon.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$ROOT_DIR/bin/fileforge-desktop"
ICON_SRC="$ROOT_DIR/build/appicon-256.png"
DESKTOP_SRC="$ROOT_DIR/build/linux/com.fileforge.desktop.desktop"
DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
APPS_DIR="$DATA_HOME/applications"
ICON_DIR="$DATA_HOME/icons/hicolor/256x256/apps"
ICON_NAME="com.fileforge.desktop"

if [ ! -x "$BIN" ]; then
  echo "Missing $BIN. Build the app first (wails3 task linux:build PRODUCTION=true)." >&2
  exit 1
fi
if [ ! -f "$ICON_SRC" ] || [ ! -f "$DESKTOP_SRC" ]; then
  echo "Missing icon or desktop source; run ./scripts/generate-brand-assets.sh first." >&2
  exit 1
fi

mkdir -p "$APPS_DIR" "$ICON_DIR"
install -m 0644 "$ICON_SRC" "$ICON_DIR/$ICON_NAME.png"
sed "s|^Exec=.*|Exec=\"$BIN\" %u|" "$DESKTOP_SRC" >"$APPS_DIR/$ICON_NAME.desktop"

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APPS_DIR" >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -f -t "$DATA_HOME/icons/hicolor" >/dev/null 2>&1 || true
fi

echo "Installed $APPS_DIR/$ICON_NAME.desktop"
echo "Installed $ICON_DIR/$ICON_NAME.png"
echo "Relaunch FileForge; if the old icon is pinned, unpin and pin it again."
