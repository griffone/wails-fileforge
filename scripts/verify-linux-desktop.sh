#!/usr/bin/env bash
# Verify the OS-association assets shipped inside a built .deb.
#
# The deb is unpacked into a throwaway root with ar/tar, so no root privileges
# are needed and nothing is installed on the host. The script validates the
# desktop entry, its curated MimeType list, the .ffdoc MIME package and the
# payload binaries, then queries the live default handler with gio/xdg-mime
# when those tools exist.
#
# Usage:
#   scripts/verify-linux-desktop.sh [path/to/fileforge-desktop.deb]
#
# Defaults to bin/fileforge-desktop.deb. Exits non-zero on the first mismatch,
# after printing a PASS/FAIL table. Safe to run repeatedly.
set -euo pipefail

REPO_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
DEB_PATH=${1:-"$REPO_ROOT/bin/fileforge-desktop.deb"}
case "$DEB_PATH" in
  /*) ;;
  *) DEB_PATH="$REPO_ROOT/$DEB_PATH" ;;
esac

PACKAGE_NAME="fileforge-desktop"
DESKTOP_REL="usr/share/applications/com.fileforge.desktop.desktop"
MIME_XML_REL="usr/share/mime/packages/fileforge-desktop-mime.xml"
DESKTOP_EXEC="Exec=fileforge-desktop %u"
FFDOC_MIME="application/x-fileforge-document"
FFDOC_GLOB="*.ffdoc"
DESKTOP_SOURCE="$REPO_ROOT/build/linux/com.fileforge.desktop.desktop"
MIME_XML_SOURCE="$REPO_ROOT/build/linux/fileforge-desktop-mime.xml"

# The curated registration list. It is deliberately narrower than the routing
# table in config/open-files.ts: FileForge claims these types as a handler and
# only routes the rest when the user picks it explicitly.
EXPECTED_MIMETYPES=(
  application/x-fileforge-document
  application/pdf
  image/png
  image/jpeg
  image/webp
  image/avif
  image/heic
  image/heif
  video/mp4
  video/quicktime
  video/x-matroska
  audio/mpeg
  audio/x-wav
  audio/flac
  text/markdown
  application/vnd.openxmlformats-officedocument.wordprocessingml.document
  application/epub+zip
  application/zip
  application/x-7z-compressed
)

ROWS=()
FAILURES=0

row() {
  ROWS+=("$1|$2|$3")
}

pass() {
  row PASS "$1" "$2"
}

fail() {
  row FAIL "$1" "$2"
  FAILURES=$((FAILURES + 1))
}

info() {
  row INFO "$1" "$2"
}

require_tool() {
  if ! command -v "$1" >/dev/null 2>&1; then
    fail "tool: $1" "required by this harness but not on PATH"
    return 1
  fi
  return 0
}

print_table() {
  printf '\n%-6s  %-34s  %s\n' "STATUS" "CHECK" "DETAIL"
  printf '%-6s  %-34s  %s\n' "------" "----------------------------------" "----------------------------------------"
  local entry status check detail
  for entry in "${ROWS[@]}"; do
    IFS='|' read -r status check detail <<<"$entry"
    printf '%-6s  %-34s  %s\n' "$status" "$check" "$detail"
  done
}

TMP_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/fileforge-desktop-verify.XXXXXX")
cleanup() {
  rm -rf "$TMP_ROOT"
}
trap cleanup EXIT

if [ ! -f "$DEB_PATH" ]; then
  fail "artifact" "$DEB_PATH does not exist; build it with task linux:package"
  print_table
  printf '\nRESULT: 1 failing check (artifact missing)\n'
  exit 1
fi

if ! require_tool ar || ! require_tool tar; then
  print_table
  printf '\nRESULT: 1 failing check (missing extraction tool)\n'
  exit 1
fi
info "artifact" "$DEB_PATH"

mkdir -p "$TMP_ROOT/deb" "$TMP_ROOT/root" "$TMP_ROOT/control"
if ! ( cd "$TMP_ROOT/deb" && ar x "$DEB_PATH" ); then
  fail "deb: ar extract" "ar could not unpack the deb"
  print_table
  printf '\nRESULT: %d failing check(s)\n' "$FAILURES"
  exit 1
fi

if [ -f "$TMP_ROOT/deb/debian-binary" ]; then
  pass "deb: debian-binary" "present"
else
  fail "deb: debian-binary" "missing"
fi

DATA_MEMBER=""
CONTROL_MEMBER=""
for candidate in data.tar.gz data.tar.xz data.tar.zst data.tar; do
  if [ -f "$TMP_ROOT/deb/$candidate" ]; then
    DATA_MEMBER="$candidate"
    break
  fi
done
for candidate in control.tar.gz control.tar.xz control.tar.zst control.tar; do
  if [ -f "$TMP_ROOT/deb/$candidate" ]; then
    CONTROL_MEMBER="$candidate"
    break
  fi
done

if [ -z "$DATA_MEMBER" ] || [ -z "$CONTROL_MEMBER" ]; then
  fail "deb: members" "expected data.tar.* and control.tar.* inside the deb"
  print_table
  printf '\nRESULT: %d failing check(s)\n' "$FAILURES"
  exit 1
fi

if tar -xf "$TMP_ROOT/deb/$DATA_MEMBER" -C "$TMP_ROOT/root" 2>/dev/null; then
  pass "deb: data.tar" "$DATA_MEMBER extracted"
else
  fail "deb: data.tar" "$DATA_MEMBER could not be extracted (zstd support missing?)"
fi
if tar -xf "$TMP_ROOT/deb/$CONTROL_MEMBER" -C "$TMP_ROOT/control" 2>/dev/null; then
  pass "deb: control.tar" "$CONTROL_MEMBER extracted"
else
  fail "deb: control.tar" "$CONTROL_MEMBER could not be extracted (zstd support missing?)"
fi

ROOT="$TMP_ROOT/root"
CONTROL="$TMP_ROOT/control/control"

if [ -f "$CONTROL" ]; then
  if grep -q "^Package: $PACKAGE_NAME$" "$CONTROL"; then
    pass "control: Package" "$PACKAGE_NAME"
  else
    fail "control: Package" "expected '$PACKAGE_NAME'"
  fi
  architecture=$(sed -n 's/^Architecture: //p' "$CONTROL" | head -n1)
  if [ -n "$architecture" ]; then
    pass "control: Architecture" "$architecture"
  else
    fail "control: Architecture" "missing"
  fi
  version=$(sed -n 's/^Version: //p' "$CONTROL" | head -n1)
  info "control: Version" "${version:-missing} (nfpm.yaml carries the value)"
else
  fail "control: control" "missing after extraction"
fi

DESKTOP_FILE="$ROOT/$DESKTOP_REL"
MIME_XML_FILE="$ROOT/$MIME_XML_REL"

if [ -f "$DESKTOP_FILE" ]; then
  pass "desktop: installed" "$DESKTOP_REL"
else
  fail "desktop: installed" "$DESKTOP_REL is missing from the deb"
fi

if [ -f "$DESKTOP_FILE" ]; then
  if command -v desktop-file-validate >/dev/null 2>&1; then
    if desktop-file-validate "$DESKTOP_FILE" >/dev/null 2>&1; then
      pass "desktop: validate" "desktop-file-validate is clean"
    else
      fail "desktop: validate" "$(desktop-file-validate "$DESKTOP_FILE" 2>&1 | head -n2 | tr '\n' ' ')"
    fi
  else
    fail "desktop: validate" "desktop-file-validate is not installed"
  fi

  exec_line=$(sed -n 's/^Exec=//p' "$DESKTOP_FILE" | head -n1)
  if [ "Exec=$exec_line" = "$DESKTOP_EXEC" ]; then
    pass "desktop: Exec" "$DESKTOP_EXEC"
  else
    fail "desktop: Exec" "got 'Exec=$exec_line', want '$DESKTOP_EXEC'"
  fi

  mime_line=$(sed -n 's/^MimeType=//p' "$DESKTOP_FILE" | head -n1)
  ACTUAL_MIMETYPES=()
  IFS=';' read -r -a raw_mimetypes <<<"$mime_line"
  for mime in "${raw_mimetypes[@]}"; do
    if [ -n "$mime" ]; then
      ACTUAL_MIMETYPES+=("$mime")
    fi
  done

  expected_sorted=$(printf '%s\n' "${EXPECTED_MIMETYPES[@]}" | sort)
  actual_sorted=$(printf '%s\n' "${ACTUAL_MIMETYPES[@]}" | sort)
  missing=$(comm -23 <(printf '%s\n' "$expected_sorted") <(printf '%s\n' "$actual_sorted") | paste -sd ',' -)
  unexpected=$(comm -13 <(printf '%s\n' "$expected_sorted") <(printf '%s\n' "$actual_sorted") | paste -sd ',' -)

  if [ -z "$missing" ] && [ -z "$unexpected" ]; then
    pass "desktop: MimeType" "${#ACTUAL_MIMETYPES[@]} curated types"
  else
    fail "desktop: MimeType" "missing=[${missing:-none}] unexpected=[${unexpected:-none}]"
  fi
fi

if [ -f "$MIME_XML_FILE" ]; then
  pass "mime: installed" "$MIME_XML_REL"
  if grep -Fq "type=\"$FFDOC_MIME\"" "$MIME_XML_FILE" && grep -Fq "pattern=\"$FFDOC_GLOB\"" "$MIME_XML_FILE"; then
    pass "mime: ffdoc" "$FFDOC_MIME $FFDOC_GLOB"
  else
    fail "mime: ffdoc" "missing $FFDOC_MIME or $FFDOC_GLOB"
  fi
  if command -v xmllint >/dev/null 2>&1; then
    if xmllint --noout "$MIME_XML_FILE" 2>/dev/null; then
      pass "mime: well-formed" "xmllint accepted the XML"
    else
      fail "mime: well-formed" "xmllint rejected the XML"
    fi
  else
    info "mime: well-formed" "xmllint not installed, skipped"
  fi
else
  fail "mime: installed" "$MIME_XML_REL is missing from the deb"
fi

for binary in usr/local/bin/fileforge-desktop usr/local/bin/fileforge-cli; do
  if [ -x "$ROOT/$binary" ]; then
    pass "payload: $(basename "$binary")" "executable"
  else
    fail "payload: $(basename "$binary")" "missing or not executable"
  fi
done

if [ -f "$DESKTOP_SOURCE" ] && [ -f "$DESKTOP_FILE" ]; then
  if cmp -s "$DESKTOP_SOURCE" "$DESKTOP_FILE"; then
    pass "artifact: desktop fresh" "matches build/linux/com.fileforge.desktop.desktop"
  else
    fail "artifact: desktop fresh" "deb is stale, rebuild it with task linux:package:deb"
  fi
fi
if [ -f "$MIME_XML_SOURCE" ] && [ -f "$MIME_XML_FILE" ]; then
  if cmp -s "$MIME_XML_SOURCE" "$MIME_XML_FILE"; then
    pass "artifact: mime fresh" "matches build/linux/fileforge-desktop-mime.xml"
  else
    fail "artifact: mime fresh" "deb is stale, rebuild it with task linux:package:deb"
  fi
fi

# The live default handler describes the host, not the artifact, so it is
# printed as information instead of a pass/fail assertion.
if command -v gio >/dev/null 2>&1; then
  info "gio: application/pdf" "$(gio mime application/pdf 2>/dev/null | head -n1)"
  info "gio: $FFDOC_MIME" "$(gio mime "$FFDOC_MIME" 2>/dev/null | head -n1)"
else
  info "gio" "not installed, skipped"
fi
if command -v xdg-mime >/dev/null 2>&1; then
  info "xdg-mime: application/pdf" "$(xdg-mime query default application/pdf 2>/dev/null || echo none)"
  info "xdg-mime: $FFDOC_MIME" "$(xdg-mime query default "$FFDOC_MIME" 2>/dev/null || echo none)"
else
  info "xdg-mime" "not installed, skipped"
fi

print_table

if [ "$FAILURES" -gt 0 ]; then
  printf '\nRESULT: %d failing check(s)\n' "$FAILURES"
  exit 1
fi

printf '\nRESULT: all checks passed\n'
exit 0
