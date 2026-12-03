# OS integration: opening files with FileForge

FileForge registers itself as an optional handler for the file types its tools
own. "Open with FileForge" opens the matching tool page with the paths already
queued; it does not start a job, rewrite the input or copy the file. Nothing
leaves the machine.

MacOS packaging is **out of scope for this phase**. The Go intake listens for
the Wails open-file event on Windows and macOS, but no bundle document types are
generated or claimed here.

## What each platform does

| Platform | Registration | How the paths reach the app | Multi-file launch |
| --- | --- | --- | --- |
| Windows | NSIS writes `Software\Classes\.<ext>` and a `FileForge.<Type>` class per extension; uninstall restores the previous association and removes the class. `application.Options.FileAssociations` tells Wails which argv[1] values are files. | `common:ApplicationOpenedWithFile`; the filename is held until the frontend listener is ready. argv is parsed too, so a multi-file launch still queues in order. | Multiple paths queue in argv order; duplicate delivery from the event and argv collapses. |
| Linux (deb/rpm/pacman) | The packaged `.desktop` file lists `MimeType` and uses `Exec=fileforge-desktop %u`; `application/x-fileforge-document` for `.ffdoc` ships in `/usr/share/mime/packages/`. | `os.Args` is parsed at startup. `file://` URLs and plain paths are accepted; flags, missing paths and directories are ignored. | Multiple paths queue in argv order. |
| Linux (AppImage) | On first launch the AppImage installs a per-user `.desktop` entry and icon, so panels and docks can associate the window with its launcher without a separate integration step. | Same argv parser. | Same as above. The custom `.ffdoc` MIME XML is not installed system-wide by the AppImage, so `.ffdoc` association depends on the host or an AppImage integration tool. |
| macOS | Not shipped. | The Go side listens for the Wails event, but there is no bundle document type yet. | Not applicable. |

### AppImage desktop integration

Running an AppImage directly does not install a system-wide launcher. On first
launch FileForge writes
`~/.local/share/applications/com.fileforge.desktop.desktop` and the 256 px icon
under `~/.local/share/icons/hicolor/`, with `Exec` pointing at the AppImage
path. KDE, GNOME and Sway can then associate the window with that entry on
Wayland and X11 without any manual `desktop-file-install` step. The files are
rewritten only when the AppImage moves or the entry content changes. Distro
packages install the same entry system-wide, and packaged runs do not create
the per-user copy.

Linux intake is **cold start only**. Launching a second copy of the binary does
not forward its argv to the already-running window; single-instance forwarding
is not part of this phase. Closing the window keeps the process in the tray, so
a new "Open with" starts a new process only if the old one has fully quit.

## Routing table

The first path decides the destination. Every path in the payload is queued for
that tool, so a tool that accepts several files receives the whole batch. An
unknown extension opens the tool catalog rather than guessing.

| Extensions | Tool page |
| --- | --- |
| `ffdoc` | `/document-editor` |
| `pdf` | `/pdf-optimize` |
| `png`, `jpg`, `jpeg`, `webp`, `avif`, `heic`, `heif`, `gif`, `bmp`, `tiff` | `/image-converter` |
| `mp4`, `mov`, `mkv`, `webm`, `avi` | `/video-convert` |
| `mp3`, `wav`, `flac`, `ogg`, `m4a`, `aac`, `opus`, `wma`, `aiff` | `/audio-convert` |
| `md` | `/doc-md-to-pdf` |
| `docx` | `/doc-docx-to-pdf` |
| `epub`, `html`, `htm`, `txt` | `/doc-to-markdown` |
| `zip`, `7z`, `rar`, `tar`, `tgz`, `gz` | `/archive-extract` |
| anything else | `/tool-catalog` |

The Windows association list is intentionally curated and mirrors the
`MimeType` list in the Linux desktop entry:

`ffdoc, pdf, png, jpg, jpeg, webp, avif, heic, heif, mp4, mov, mkv, mp3, wav,
flac, md, docx, epub, zip, 7z`

`gif`, `bmp`, `tiff`, `webm`, `avi`, `ogg`, `m4a`, `aac`, `opus`, `html`,
`htm`, `txt`, `tar`, `tgz`, `gz`, `wma` and `aiff` still route correctly when
opened; they are just not claimed as default handlers. The routing table covers
more extensions than the registration list so "Open with FileForge" from a file
manager and a drag onto the app behave the same.

## Extension parity

P4-6 closed the gap between the tool manifests and the routing table. Every
entry below is accepted by a tool that actually reads it; the guard
`TestOpenFileRoutesHaveAReader` fails the build if a route is advertised without
a manifest that lists the extension.

| Extension | Reader | Decision |
| --- | --- | --- |
| `tar` | `tool.files.extract` (`listTarEntries`) | Routed to `/archive-extract`. |
| `tgz` | `tool.files.extract` (`listTarEntries`) | Routed to `/archive-extract`. |
| `gz` | `tool.files.extract` (gzip + TAR detection) | Routed to `/archive-extract`. A `.tar.gz` extracts natively; a bare single-stream `.gz` is refused with `EXTRACT_FORMAT_UNSUPPORTED`, which is the honest answer from the right tool. |
| `htm` | `tool.doc.to_markdown` (`case "html", "htm"`) | Routed to `/doc-to-markdown`. |
| `wma` | `engine.AudioInputExtensions()`; convert, normalize, chapters and extract decode it | Routed to `/audio-convert`. Audio Tags only handles `mp3/m4a/flac/ogg/opus`; the drop overlay recommends at group level and the Tags page rejects it, the same way `webm`/`avi` behave for a subset of video tools. |
| `aiff` | Same as `wma` | Routed to `/audio-convert`. |

`aif` stays out of the table: the audio engine accepts it during validation, but
`AudioInputExtensions()` does not advertise it in any manifest, and an extension
is never advertised without a manifest entry.

No new MIME types are claimed. The curated association lists above (Windows NSIS
and Linux `MimeType`) are unchanged: routing is broader than registration, so a
new extension does not silently become a default handler.

## Verification harnesses

P4-6 added two repeatable harnesses. They are not part of `task verify` because
they inspect a built package, which the Go unit tests cannot see.

| Platform | Harness | Status |
| --- | --- | --- |
| Linux | `scripts/verify-linux-desktop.sh` | Executed here against `bin/fileforge-desktop.deb`; exit `0`. Output below. |
| Windows | `scripts/verify-associations.ps1` | Ready, **not executed**: no Windows host or VM was available. Exact command below. |
| macOS | — | Out of scope for this phase; nothing is packaged or claimed. |

### Linux — executed

`scripts/verify-linux-desktop.sh` unpacks the deb with `ar` and `tar` into a
throwaway directory (no root required), runs `desktop-file-validate`, asserts
`Exec=fileforge-desktop %u`, the 19 curated `MimeType` values and the `.ffdoc`
MIME XML, checks both payload binaries, and compares the packaged desktop/MIME
files with `build/linux/` so a stale artifact fails. `gio mime` and `xdg-mime`
are queried for information only: they describe the host, not the artifact.

The packaged desktop and MIME files were byte-identical to the repo sources, so
the existing deb was current for this check and did not need a rebuild.

```console
$ ./scripts/verify-linux-desktop.sh
STATUS  CHECK                               DETAIL
------  ----------------------------------  ----------------------------------------
INFO    artifact                            /home/ivan/Documents/Repos/Personales/wails-fileforge/bin/fileforge-desktop.deb
PASS    deb: debian-binary                  present
PASS    deb: data.tar                       data.tar.gz extracted
PASS    deb: control.tar                    control.tar.gz extracted
PASS    control: Package                    fileforge-desktop
PASS    control: Architecture               amd64
INFO    control: Version                    0.1.0-1 (nfpm.yaml carries the value)
PASS    desktop: installed                  usr/share/applications/com.fileforge.desktop.desktop
PASS    desktop: validate                   desktop-file-validate is clean
PASS    desktop: Exec                       Exec=fileforge-desktop %u
PASS    desktop: MimeType                   19 curated types
PASS    mime: installed                     usr/share/mime/packages/fileforge-desktop-mime.xml
PASS    mime: ffdoc                         application/x-fileforge-document *.ffdoc
PASS    mime: well-formed                   xmllint accepted the XML
PASS    payload: fileforge-desktop          executable
PASS    payload: fileforge-cli              executable
PASS    artifact: desktop fresh             matches build/linux/com.fileforge.desktop.desktop
PASS    artifact: mime fresh                matches build/linux/fileforge-desktop-mime.xml
INFO    gio: application/pdf                Default application for “application/pdf”: onlyoffice-desktopeditors.desktop
INFO    gio: application/x-fileforge-document  No default applications for “application/x-fileforge-document”
INFO    xdg-mime: application/pdf           onlyoffice-desktopeditors.desktop
INFO    xdg-mime: application/x-fileforge-document

RESULT: all checks passed
```

Exit code: `0`. Re-running is safe: the script only reads the artifact and
removes its temp root on exit. A tampered deb (Exec without `%u`, one
`MimeType` removed) was used to confirm the harness exits `1` and names the
mismatch.

A passing `gio`/`xdg-mime` row is not expected on a machine that never installed
the package: the default handler belongs to the host, so those lines stay
informational.

### Windows — ready, not executed

`scripts/verify-associations.ps1` is read-only and needs no admin rights. It
reads the association table from `build/windows/nsis/wails_tools.nsh` (the file
the installer is built from) and cross-checks the extension list against
`OpenFileExtensions` in `internal/app/openfiles.go`, so neither can drift
silently. It prints a PASS/FAIL table and exits non-zero on any failure.

Exact commands:

```powershell
# installed state
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\verify-associations.ps1 `
  -RepoRoot . `
  -ExePath "C:\Program Files\FileForge\FileForge Desktop\fileforge-desktop.exe"

# after running the uninstaller
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\verify-associations.ps1 `
  -RepoRoot . -AfterUninstall `
  -ExePath "C:\Program Files\FileForge\FileForge Desktop\fileforge-desktop.exe"
```

For every curated extension it reads these keys, which are exactly what
`APP_ASSOCIATE` writes:

- `Software\Classes\.<ext>` default value = `<Class>` —
  `WriteRegStr SHELL_CONTEXT "Software\Classes\.${EXT}" "" "${FILECLASS}"`
- `Software\Classes\<Class>` default value = the description,
  `DefaultIcon`, `shell` = `open`, `shell\open` = the command label, and
  `shell\open\command` = `"$INSTDIR\${PRODUCT_EXECUTABLE} $\"%1$\""`.
- `SHELL_CONTEXT` is `HKLM` when `wails.setShellContext` selects the all-users
  context (the default `REQUEST_EXECUTION_LEVEL=admin`) and `HKCU` for a
  per-user install. The harness probes `HKLM` and `HKCU` in both the 64-bit and
  32-bit registry views, reports the location that matches, and requires the
  open command to end in `"%1"` and to launch either `-ExePath` or
  `PRODUCT_EXECUTABLE`.

`-AfterUninstall` asserts the `FileForge.*` class key is gone and that no
`.ext` key still points at it, matching `APP_UNASSOCIATE`
(`WriteRegStr ... "${FILECLASS}_backup"` back into `.${EXT}` and
`DeleteRegKey ... \${FILECLASS}`). It also fails if `-ExePath`'s install folder
survives. The `<Class>_backup` value is reported as INFO because the macro
leaves it behind by design but it no longer affects routing.

`ApplicationOpenedWithFile` is a **manual step** printed by every run: Wails
delivers `common:ApplicationOpenedWithFile` at runtime after Explorer starts the
process, and no registry value represents that routing. The runbook is:
launch the app once, double-click a sample `.pdf` (or right-click → Open with →
FileForge) and confirm the PDF page opens with the file queued, then repeat with
a two-file selection and confirm both queue in order.

The script was structurally checked here (balanced delimiters, strings and
comments) but **not executed**: this machine has no PowerShell. Treat the
Windows matrix as pending until someone runs the commands above on Windows.

User data gets one automated proxy in `-AfterUninstall`: the resolved
`Documents` and `Desktop` shell folders must still exist, because the
uninstaller never removes them. File-level survival of a converted document
cannot be automated (the harness has no knowledge of where the user saved it),
so that half stays in the printed manual step; the app data the uninstaller
removes by design is listed in its own confirmation page.

## Linux single-instance decision

Deferred, with reasons; the current behavior is cold start only (see
above). Options considered:

- **DBus activation** would make a second launch hand the path to the running
  process. It needs a session bus name, a `.service` file installed with the
  package, and `DBusActivatable=true` plus `%U` handling in the desktop entry.
  That is a new packaging artifact and a new failure mode per desktop
  environment.
- **Cold start already covers the main flow.** The launcher passes the path in
  `argv` and the intake queues it before the first paint, so "Open with
  FileForge" works while the app is not running. The only gap is a second launch
  while the tray process is alive.
- **Forwarding needs its own protocol.** A socket or named pipe has to carry the
  paths, authenticate the peer, and sanitise path traversal; getting that wrong
  turns a file handler into a local attack surface. That is not a trivial change,
  so it stays out.

What would change the decision: a second process that finds the running instance
and a hardened, tested forwarding channel, or a DBus service file with
per-desktop verification. Neither is in P4-6.

## Default-association caveats

- FileForge never silently becomes the default for a type. Windows registers a
  handler and the user picks it from "Open with"; Linux desktops decide whether
  to honour a new `MimeType` provider and keep the user's existing default.
- The Linux desktop entry uses `%u`, the single-URL field. A launcher that
  selects several files may start one process per file, and Linux intake is
  cold-start only, so a batch is preserved only when the launcher passes every
  path to one process. Windows argv parsing always receives the whole selection.
- Uninstall on Windows restores the association that existed before install
  (`APP_UNASSOCIATE` writes the backup value back) and deletes the FileForge
  class. It does not delete user files.
- The Windows installer and the Linux packages are separate hand-maintained
  build assets. `wails3 update build-assets` would overwrite the customized
  NSIS, nfpm and desktop files; the association macros were applied from a
  generated reference instead. Re-run that command only in a scratch copy and
  diff before copying anything back.
- `.ffdoc` is plain JSON. The Linux MIME entry claims the `*.ffdoc` glob only;
  there is no magic-byte rule, so a file manager that ignores globs may not
  classify it.
- The deb/rpm control version comes from `build/linux/nfpm/nfpm.yaml`, which
  `task deploy` bumps together with `wails.json`, `build/config.yml`,
  `build/windows/info.json` and `build/windows/nsis/project.nsi`. The
  association assets inside the deb match the repo.
