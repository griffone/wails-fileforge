#!/usr/bin/env bash
#
# One-command release: version bump, verification, merge, build, sign, publish.
#
#   task deploy VERSION=1.5.0
#   task deploy -- 1.5.0
#   task deploy VERSION=1.5.0 -- --yes
#   task deploy VERSION=1.5.0 -- --skip-verify --no-push
#   task deploy VERSION=1.5.0 -- --dry-run
#
# The script is also usable directly: scripts/deploy.sh 1.5.0 --dry-run
#
# What it does, in order:
#   1. Preconditions: clean tree, main not behind origin, tag does not exist,
#      signing keys present, tools available.
#   2. Verification: task verify + task verify:frontend (unless --skip-verify).
#   3. Version bump in wails.json, build/config.yml and build/windows/info.json.
#   4. Commit chore(release), merge into main, build with the pinned update key.
#   5. Sign, verify every artifact, assemble dist/<version>.
#   6. Tag, push main and the tag, publish the GitHub release with its assets,
#      then verify the published SHA256SUMS against the local one.
#
# Nothing is pushed before every artifact is signed and verified.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="${DEPLOY_VERSION:-}"
NOTES_FILE=""
ASSUME_YES=0
DRY_RUN=0
SKIP_VERIFY=0
NO_PUSH=0

usage() {
  sed -n '3,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

die() {
  printf 'deploy: %s\n' "$*" >&2
  exit 1
}

step() {
  printf '\n==> %s\n' "$*"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -y|--yes) ASSUME_YES=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    --skip-verify) SKIP_VERIFY=1; shift ;;
    --no-push) NO_PUSH=1; shift ;;
    --notes-file) [[ $# -ge 2 ]] || die "--notes-file needs a path"; NOTES_FILE="$2"; shift 2 ;;
    -v|--version) [[ $# -ge 2 ]] || die "-v needs a version"; VERSION="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) die "unknown flag: $1 (see --help)" ;;
    *) [[ -z "$VERSION" ]] || die "version already set to $VERSION"; VERSION="$1"; shift ;;
  esac
done

[[ -n "$VERSION" ]] || { usage; die "a version is required, e.g. task deploy 1.5.0"; }
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must be X.Y.Z, got: $VERSION"

TAG="v$VERSION"
KEY="${FILEFORGE_RELEASE_KEY:-$HOME/.config/fileforge/release-key.key}"
PUBKEY_FILE="${FILEFORGE_RELEASE_PUBKEY:-$HOME/.config/fileforge/release-key.pub}"

step "Preconditions for $TAG"
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || die "not a git repository"
if [[ -n "$(git status --porcelain)" ]]; then
  die "the working tree is not clean; commit or stash first
$(git status --short)"
fi
for tool in go task node npm curl python3; do
  command -v "$tool" >/dev/null 2>&1 || die "required tool not found: $tool"
done
command -v wails3 >/dev/null 2>&1 || die "wails3 not found in PATH"
[[ -f "$KEY" ]] || die "release private key not found: $KEY (override with FILEFORGE_RELEASE_KEY)"
[[ -f "$PUBKEY_FILE" ]] || die "release public key not found: $PUBKEY_FILE (override with FILEFORGE_RELEASE_PUBKEY)"
KEY="$(cd "$(dirname "$KEY")" && pwd)/$(basename "$KEY")"
PUBKEY_FILE="$(cd "$(dirname "$PUBKEY_FILE")" && pwd)/$(basename "$PUBKEY_FILE")"

BASE_BRANCH="$(git branch --show-current)"
[[ -n "$BASE_BRANCH" ]] || die "detached HEAD; check out a branch first"

git fetch --tags origin >/dev/null
if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
  die "tag $TAG already exists locally"
fi
if git ls-remote --exit-code --tags origin "refs/tags/$TAG" >/dev/null 2>&1; then
  die "tag $TAG already exists on origin"
fi
if [[ "$BASE_BRANCH" != "main" ]]; then
  behind="$(git rev-list --count main..origin/main)"
  [[ "$behind" == "0" ]] || die "main is $behind commit(s) behind origin/main; update it first"
fi
git rev-parse -q --verify refs/heads/main >/dev/null || die "no main branch"

CURRENT_VERSION="$(sed -n 's/^  "version": "\([^"]*\)".*/\1/p' wails.json | head -n1)"
[[ -n "$CURRENT_VERSION" ]] || die "could not read the version from wails.json"
if [[ "$CURRENT_VERSION" == "$VERSION" ]] && [[ "$BASE_BRANCH" == "main" ]]; then
  echo "note: wails.json already says $VERSION"
fi

echo "  branch:   $BASE_BRANCH"
echo "  version:  $CURRENT_VERSION -> $VERSION"
echo "  key:      $KEY"
echo "  publish:  $([[ "$NO_PUSH" == 1 ]] && echo 'no (--no-push)' || echo 'origin/main + GitHub release')"

if [[ "$DRY_RUN" == 1 ]]; then
  step "Dry run: no changes made"
  cat <<EOF
would run:
  task verify
  task verify:frontend
  bump wails.json, build/config.yml, build/windows/info.json, build/linux/nfpm/nfpm.yaml, build/windows/nsis/project.nsi -> $VERSION
  git commit -m "chore(release): $VERSION"
EOF
if [[ "$BASE_BRANCH" != "main" ]]; then
  echo "  git checkout main && git merge --no-ff $BASE_BRANCH -m \"merge: release $VERSION\""
else
  echo "  (already on main; no merge needed)"
fi
cat <<EOF
  git tag -a $TAG            # before the build so versionflags embeds the release version
  task build:cli && task package-windows && task linux:package && task checksums
  task release:sign / release:verify / release:dist
  git push origin main && git push origin $TAG
  publish the GitHub release with every signed asset in dist/$VERSION
EOF
  exit 0
fi

if [[ "$ASSUME_YES" != 1 ]]; then
  if [[ -t 0 ]]; then
    printf '\nPublish %s to origin/main and GitHub? [y/N] ' "$TAG"
    read -r answer
    [[ "$answer" == "y" || "$answer" == "Y" ]] || die "aborted by the user"
  else
    die "non-interactive shell: pass --yes to publish, or --dry-run to preview"
  fi
fi

if [[ "$SKIP_VERIFY" != 1 ]]; then
  step "Verifying the tree"
  task verify
  task verify:frontend
else
  echo "note: verification skipped (--skip-verify)"
fi

step "Bumping the version to $VERSION"
python3 - "$VERSION" "$CURRENT_VERSION" <<'PY'
import json, re, sys
version, current = sys.argv[1], sys.argv[2]

def sub_file(path, pattern, replacement):
    text = open(path).read()
    updated, count = re.subn(pattern, replacement, text, flags=re.M)
    if count == 0:
        raise SystemExit(f"deploy: no version occurrence found in {path}")
    open(path, "w").write(updated)
    print(f"  {path}: {count} replacement(s)")

sub_file("wails.json", r'"version": "[^"]*"', f'"version": "{version}"')
sub_file("build/config.yml", r'^(  version: )"[^"]*"', rf'\g<1>"{version}"')
sub_file("build/windows/info.json", r'"(file_version|ProductVersion)": "[^"]*"', rf'"\1": "{version}"')
sub_file("build/linux/nfpm/nfpm.yaml", r'^(version: )"[^"]*"', rf'\g<1>"{version}"')
sub_file("build/windows/nsis/project.nsi", r'^(!define INFO_PRODUCTVERSION )"[^"]*"', rf'\g<1>"{version}"')

json.load(open("wails.json"))
json.load(open("build/windows/info.json"))
PY
go test ./internal/version/ -count=1

step "Committing the release bump"
git add wails.json build/config.yml build/windows/info.json build/linux/nfpm/nfpm.yaml build/windows/nsis/project.nsi
git commit -m "chore(release): $VERSION"

step "Merging into main"
if [[ "$BASE_BRANCH" != "main" ]]; then
  git checkout main
  git merge --no-ff "$BASE_BRANCH" -m "merge: release $VERSION"
else
  echo "  already on main"
fi

step "Tagging $TAG before the build"
# The tag must exist before building: scripts/versionflags derives the embedded
# version from git describe. Building first would stamp a development identity
# such as 1.5.0-13-gabc1234, which version.IsRelease() rejects, so the release
# would never offer updates. A local tag is cheap to delete if the build fails.
git tag -a "$TAG" -m "FileForge $VERSION"

step "Building artifacts with the pinned update key"
FILEFORGE_UPDATE_PUBKEY="$(cat "$PUBKEY_FILE")"
export FILEFORGE_UPDATE_PUBKEY
task build:cli
task package-windows
task linux:package
task checksums

step "Signing and verifying every artifact"
task release:sign KEY="$KEY"
task release:verify PUBKEY="$FILEFORGE_UPDATE_PUBKEY"

step "Assembling dist/$VERSION"
task release:dist KEY="$KEY" PUBKEY="$FILEFORGE_UPDATE_PUBKEY"
DIST="dist/$VERSION"
[[ -d "$DIST" ]] || die "expected $DIST to exist"
ASSET_COUNT="$(find "$DIST" -maxdepth 1 -type f | wc -l | tr -d ' ')"

if [[ "$NO_PUSH" == 1 ]]; then
  step "Skipping the push (--no-push)"
  echo "  artifacts are in $DIST; publish with: git push origin main && git push origin $TAG"
  exit 0
fi

step "Pushing main and $TAG"
git push origin main
git push origin "$TAG"

# --- Release notes -----------------------------------------------------------
NOTES_TMP="$(mktemp)"
cleanup() { rm -f "$NOTES_TMP" "$NOTES_TMP"*.json "$NOTES_TMP"*.resp "$NOTES_TMP"*.asset "$NOTES_TMP"*.latest "$NOTES_TMP"*.published-sums; }
trap cleanup EXIT

if [[ -n "$NOTES_FILE" ]]; then
  [[ -f "$NOTES_FILE" ]] || die "notes file not found: $NOTES_FILE"
  cp "$NOTES_FILE" "$NOTES_TMP"
elif [[ -f "RELEASE_NOTES.md" ]]; then
  cp "RELEASE_NOTES.md" "$NOTES_TMP"
else
  PREVIOUS_TAG="$(git describe --tags --abbrev=0 "$TAG^" 2>/dev/null || true)"
  {
    printf '## FileForge %s\n\n' "$VERSION"
    if [[ -n "$PREVIOUS_TAG" ]]; then
      printf 'Changes since %s:\n\n' "$PREVIOUS_TAG"
      git log --no-merges --pretty='- %s' "$PREVIOUS_TAG..$TAG"
    else
      git log --no-merges --pretty='- %s' "$TAG"
    fi
    printf '\nEvery artifact is signed with the pinned release key; SHA256SUMS is included.\n'
  } >"$NOTES_TMP"
fi

# --- Publish -----------------------------------------------------------------
step "Publishing $TAG"
TOKEN="${FILEFORGE_GITHUB_TOKEN:-}"
if [[ -z "$TOKEN" ]]; then
  TOKEN="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill 2>/dev/null | sed -n 's/^password=//p' || true)"
fi
[[ -n "$TOKEN" ]] || die "no GitHub token: set FILEFORGE_GITHUB_TOKEN or store a git credential for github.com"

REPO="$(git remote get-url origin | sed -E 's#(git@|https://)github.com[:/](.+)\.git#\2#')"
[[ "$REPO" == */* ]] || die "could not derive owner/repo from origin: $(git remote get-url origin)"

API="https://api.github.com/repos/$REPO/releases"
AUTH=(-H "Authorization: Bearer $TOKEN" -H "Accept: application/vnd.github+json")

if curl -sS -o /dev/null -w '%{http_code}' "${AUTH[@]}" "$API/tags/$TAG" | grep -q '^200$'; then
  die "release $TAG already exists on GitHub"
fi

if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
  gh release create "$TAG" "$DIST"/* --repo "$REPO" --title "FileForge $VERSION" --notes-file "$NOTES_TMP"
else
  python3 - "$VERSION" "$TAG" "$NOTES_TMP" >"$NOTES_TMP.json" <<'PY'
import json, sys
version, tag, notes_path = sys.argv[1], sys.argv[2], sys.argv[3]
json.dump({
    "tag_name": tag,
    "name": f"FileForge {version}",
    "body": open(notes_path).read(),
    "draft": False,
    "prerelease": False,
}, sys.stdout)
PY
  code="$(curl -sS -o "$NOTES_TMP.resp" -w '%{http_code}' -X POST "$API" \
    "${AUTH[@]}" -H 'Content-Type: application/json' --data @"$NOTES_TMP.json")"
  [[ "$code" == "201" ]] || { cat "$NOTES_TMP.resp" >&2; die "release creation failed (HTTP $code)"; }
  RELEASE_ID="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["id"])' "$NOTES_TMP.resp")"

  step "Uploading $ASSET_COUNT assets"
  for asset in "$DIST"/*; do
    name="$(basename "$asset")"
    code="$(curl -sS -o "$NOTES_TMP.asset" -w '%{http_code}' -X POST \
      "https://uploads.github.com/repos/$REPO/releases/$RELEASE_ID/assets?name=$name" \
      "${AUTH[@]}" -H 'Content-Type: application/octet-stream' --data-binary @"$asset")"
    if [[ "$code" != "201" ]]; then
      cat "$NOTES_TMP.asset" >&2
      die "upload failed for $name (HTTP $code)"
    fi
    printf '  uploaded %s\n' "$name"
  done
  rm -f "$NOTES_TMP.json" "$NOTES_TMP.resp" "$NOTES_TMP.asset"
fi

step "Verifying the published release"
curl -sS "${AUTH[@]}" "https://api.github.com/repos/$REPO/releases/latest" -o "$NOTES_TMP.latest"
python3 - "$NOTES_TMP.latest" "$TAG" "$ASSET_COUNT" <<'PY'
import json, sys
path, tag, expected = sys.argv[1], sys.argv[2], int(sys.argv[3])
data = json.load(open(path))
if data.get("tag_name") != tag:
    raise SystemExit(f"deploy: latest release is {data.get('tag_name')}, expected {tag}")
if data.get("draft") or data.get("prerelease"):
    raise SystemExit("deploy: the release is a draft or a prerelease")
if len(data.get("assets", [])) != expected:
    raise SystemExit(f"deploy: {len(data['assets'])} assets published, expected {expected}")
print(f"  latest={data['tag_name']} assets={len(data['assets'])} url={data['html_url']}")
PY

PUBLISHED_SUMS="$NOTES_TMP.published-sums"
curl -sSL -H "Authorization: Bearer $TOKEN" -o "$PUBLISHED_SUMS" \
  "https://github.com/$REPO/releases/download/$TAG/SHA256SUMS"
if ! diff -q "$PUBLISHED_SUMS" "$DIST/SHA256SUMS" >/dev/null; then
  die "the published SHA256SUMS does not match $DIST/SHA256SUMS"
fi
rm -f "$NOTES_TMP.latest" "$PUBLISHED_SUMS"

step "Done: $TAG"
echo "  release:  https://github.com/$REPO/releases/tag/$TAG"
echo "  artifacts: $DIST ($ASSET_COUNT files, signed and verified)"
