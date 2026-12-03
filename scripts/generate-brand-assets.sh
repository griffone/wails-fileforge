#!/usr/bin/env bash
# Regenerate every FileForge brand asset from build/brand/*.svg.
#
# Run this after editing the source SVGs. The generated PNG/ICO/ICNS files are
# committed so builds never need ImageMagick or rsvg-convert.
#
# Requirements: rsvg-convert, ImageMagick 7 (`magick`) and the Wails v3 CLI.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BRAND_DIR="$ROOT_DIR/build/brand"
APP_SVG="$BRAND_DIR/appicon.svg"
FAVICON_SVG="$BRAND_DIR/favicon.svg"
APP_PNG="$ROOT_DIR/build/appicon.png"

require() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

require rsvg-convert
require magick

echo "==> Rendering build/appicon.png and the Linux 256 px icon"
rsvg-convert -w 1024 -h 1024 "$APP_SVG" -o "$APP_PNG"
rsvg-convert -w 256 -h 256 "$APP_SVG" -o "$ROOT_DIR/build/appicon-256.png"
cp "$APP_PNG" "$ROOT_DIR/build/linux/appimage/appicon.png"

echo "==> Generating Windows .ico and macOS .icns"
if command -v wails3 >/dev/null 2>&1; then
  (
    cd "$ROOT_DIR/build"
    wails3 generate icons -input appicon.png -macfilename darwin/icons.icns -windowsfilename windows/icon.ico
  )
else
  echo "wails3 not found: install the Wails v3 CLI to refresh icon.ico and icons.icns" >&2
fi

echo "==> Generating favicons"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
for size in 16 32 48; do
  rsvg-convert -w "$size" -h "$size" "$FAVICON_SVG" -o "$TMP_DIR/favicon-$size.png"
done
magick \
  "$TMP_DIR/favicon-16.png" \
  "$TMP_DIR/favicon-32.png" \
  "$TMP_DIR/favicon-48.png" \
  "$ROOT_DIR/frontend/public/favicon.ico"
cp "$FAVICON_SVG" "$ROOT_DIR/frontend/public/favicon.svg"

if [ -x "$ROOT_DIR/scripts/generate-installer-assets.sh" ]; then
  echo "==> Refreshing NSIS installer bitmaps"
  "$ROOT_DIR/scripts/generate-installer-assets.sh"
fi

echo "Brand assets regenerated."
