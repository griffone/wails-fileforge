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
| Linux (AppImage) | The AppImage embeds the same `.desktop` entry, so standard MIME types integrate after the user installs or integrates the image. | Same argv parser. | Same as above. The custom `.ffdoc` MIME XML is not installed system-wide by the AppImage, so `.ffdoc` association depends on the host or an AppImage integration tool. |
| macOS | Not shipped. | The Go side listens for the Wails event, but there is no bundle document type yet. | Not applicable. |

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
