# FileForge Desktop

A local-first file workbench for Windows, macOS and Linux. FileForge wraps a growing set of conversion and editing tools in a single desktop app: image convert/crop/annotate/compress/watermark/OCR/background removal/face anonymisation, PDF merge/split/crop/optimize/OCR/from-images/to-DOCX, Markdown and DOCX to PDF, a rich-text document editor that exports Markdown/DOCX/PDF, video convert/trim/merge/transcribe/face anonymisation, audio extract/convert/normalize/chapters/tags, URL downloads, and audio-in-video sync, plus curated recipes.

Everything runs on your machine. There are no uploads, no accounts, and no FileForge cloud service. Background removal, local upscaling and face anonymisation install with the rest of the managed toolchain: the first-run setup (or Settings → Tools & Models) downloads their engines and models, and images never leave the machine. The upscale engine and both pinned models (photo and illustration) are checksum-verified downloads that share one ONNX environment with background removal and face detection; the illustration choice has an optional advanced override for your own ONNX file. See [docs/upscale.md](docs/upscale.md) and [docs/anonymize.md](docs/anonymize.md).

Insights, the dashboard in the navigation rail, reads a bounded local aggregate of terminal job outcomes — counts, sizes, timings and format pairs — and never records paths, file names or contents. Recording can be turned off, cleared or exported from Settings → Local statistics. See [docs/insights.md](docs/insights.md).

## Tools

| Domain | Tools |
| --- | --- |
| Image | Convert (PNG/JPG/WebP/AVIF; reads HEIC/HEIF), Crop, Annotate (text, arrow, box, blur, redact), Compress to target size (AVIF output; HEIC input), Resize (presets, percent, exact; AVIF output; HEIC input), Watermark (text/logo), OCR, Remove background, Upscale 2x/4x, Anonymize faces (blur/mosaic) — single and batch |
| PDF | Merge (explicit order), Split (pages, ranges, page count or bookmarks), Crop (presets or margins), Optimize (compression + metadata), OCR (searchable PDF + text sidecar), Stamp (page numbers, Bates, watermark, image), N-up and booklet imposition, Forms (list/fill/lock, JSON and CSV), Protect (AES-128/256, decrypt, permissions), Flatten (field lock, visual annotation flatten), Conformance (PDF/A and PDF/UA readiness, optional veraPDF), E-Invoice (Factur-X/ZUGFeRD CII profile and arithmetic), Images → PDF, PDF → DOCX, Pages → PNG/JPEG (72–600 DPI) |
| Documents | Markdown → PDF (optional header/footer, single and batch), DOCX → PDF (bundled pure-Go renderer, single and batch), Document → Markdown (DOCX/PDF/HTML/EPUB/TXT with a per-feature fidelity report) |
| Files | Checksums (SHA-256, SHA-1, MD5: write `sha256sum`-compatible sidecars or verify files against them), Batch rename (template + counter + metadata tokens, in-place with preview and undo), Create archive (ZIP/TAR/TAR.GZ natively; 7z and AES-256 with 7-Zip), Extract archive (content-detected ZIP/TAR/TAR.GZ natively; 7z/RAR/split volumes with 7-Zip; integrity test) |
| Library | Exact duplicates (SHA-256), Similar images and videos (64-bit dHash + Hamming threshold), Big files (top N + folder rollup), Broken files (image/PDF/media decode probes) — all read-only folder scans |
| Video | Convert, Trim, Merge, Transcribe (Whisper), Audio in Video (replace or section-based sync), GIF export (paletted clip), Contact sheet (sampled preview grid), Anonymize faces (blur/mosaic, audio preserved) |
| Audio | Extract (with optional time range), Convert, Normalize (EBU R128), Chapters (silence, fixed interval or embedded marks, stream copy), Tags (read to JSON, edit text tags on a copy; MP3/M4A/FLAC/OGG) |
| Web | Download (links → MP4 at a real available resolution, or MP3 at a chosen bitrate) |
| Writing | Document Editor (rich text with headings, lists, tables, images, page setup → Markdown/DOCX/PDF) |

The Document Editor is a full-page workspace rather than a job: it keeps a self-contained `.ffdoc` project with embedded images and exports the same document to Markdown, DOCX and PDF through three exporters fed by one model. See [docs/editor.md](docs/editor.md) for the file format and an honest fidelity table per format.

Audio Chapters splits into a `<stem>_chapters/` folder and stream-copies cuts, so boundaries land on the nearest keyframe unless a format change forces a re-encode. Audio Tags reads metadata into `<stem>_tags.json` or writes `<stem>_tagged.<ext>`; the input is never modified and an unchanged file is skipped. See [docs/audio-chapters.md](docs/audio-chapters.md) and [docs/audio-tags.md](docs/audio-tags.md).

Every batch-capable tool plans one output per input and reports partial success per item; PDF Merge, Video Merge, Images → PDF and PDF → DOCX are single-job operations. Download Media runs a link queue as one job: each link keeps its own kind and quality.

Audio in Video measures the offset between a video and a separately recorded track instead of trusting a number: it reports confidence, the residual at head/middle/tail, and clock drift in ppm, and it offers section-based placement when a single offset cannot hold. Video is always stream-copied. See [docs/media-pack.md](docs/media-pack.md) for the sign convention, the measurement method and the limits.

Curated recipes compose the tools into outcomes: Email PDF, Web image set, Social clip, Clean scan, Burned-in subtitles, Archive document, ID photo and Scan to PDF. The ID photo recipe turns one portrait into a 300 DPI ID photo (AR, EU/Schengen or US) plus a 10 × 15 cm print sheet with cut guides; it is guidance, not a guarantee of acceptance by the issuing authority. See [docs/id-photo.md](docs/id-photo.md). Scan to PDF combines a set of scanned images into one searchable PDF, one image per page, and verifies the page count. Folder automations run a recipe when a matching file arrives; a rule can watch subfolders and filter by extension and file-name patterns.

DOCX → PDF renders with the bundled pure-Go engine, so no office suite is
installed or required. PDF/A export post-processes the rendered PDF with the
managed Ghostscript. Standard business documents convert with their text,
styles, tables and images; complex desktop-publishing layouts, exact
floating-shape wrapping and some SmartArt diagrams may differ from Word.

PDF Conformance inspects the same PDF/A claim without rewriting the file: the
built-in readiness check reports the XMP identifier, output intent, embedded
fonts, tagging, language and figure alt text, and veraPDF authoritative
validation runs the reference validator when it is installed. The built-in
result is not a certificate. See [docs/conformance.md](docs/conformance.md).

PDF E-Invoice reads the Factur-X or ZUGFeRD CII XML inside a PDF, names the
profile, parses the parties, lines, tax breakdown and totals, and re-adds the
arithmetic. It is a structural and arithmetic inspection, not an EN 16931 or
Schematron certification, and it never rewrites the PDF. See
[docs/einvoice.md](docs/einvoice.md).

## Background tasks

Tool jobs and recipe runs keep running when you switch tools. The Activity button in the topbar shows how many tasks are running and opens a drawer with their stage, progress, elapsed time, ETA, cancel and open actions. When a task finishes, the app shows an in-app toast and, if the window is in the background, a desktop notification. Recently finished jobs survive an app restart.

The drawer is event-driven: it seeds once from `ListJobs` and then follows `jobs/progress`, `jobs/state`, `recipes/progress` and `recipes/state` events. Pages subscribe to the same events instead of polling, and the elapsed-time label ticks locally without touching the backend.

Closing the window while a job or recipe is running keeps the process alive in the tray instead of killing the work. The tray menu lists active tasks with show and cancel actions, and the window title and tray tooltip carry the running count. An idle close quits; quitting is always explicit from the tray or the app menu.

## Workbench capabilities

- **Trash and job history:** Settings → Trash and history lists finished jobs with open, reveal, undo and restore actions. It shows the trash size read from disk and empties the trash only after an explicit confirmation.
- **Remembered options:** tool pages with durable options restore the last values used for that tool. The store is versioned per tool and validates the stored shape on read, so a corrupt or outdated payload falls back to defaults instead of breaking the form.
- **Named presets:** Image Compress, Image Resize, Video Convert and PDF Optimize save the current options as a named preset, then apply, rename, delete, export and import them (`.ffpreset.json`). Applying re-plans and never runs; every option key is validated against the tool catalog, passwords and destinations are refused, and the headless CLI can run a tool from a preset with `--preset`. See [docs/presets.md](docs/presets.md).
- **Automation content conditions:** a folder rule can also require size bounds, PDF text (`pdftotext`) or OCR text (`tesseract`, opt-in and capped at 20 pages per file). Matching is case-insensitive, every entry must match, caps are enforced in the editor and backend, and a missing binary is a typed dependency error in the rule and the run log instead of a silent no-match. The organize preview stays path-only and says so. See [docs/automation-conditions.md](docs/automation-conditions.md).
- **Scanned-document template:** Automations → "Start from a template" installs two disabled rules into a chosen folder: images become a searchable PDF through `recipe.scan_to_pdf`, PDFs go through Clean scan, and both write to `<watchDir>/scanned` without touching the originals. The folder is validated, names are suffixed on a second install, and a missing tesseract is reported as a warning at install time and a typed dependency error when enabling. Scanner drivers (WIA/SANE/TWAIN) are an explicit non-goal, and renaming from OCR text is deferred because an automation rule has only one action. See [docs/scan-intake.md](docs/scan-intake.md).
- **Run again:** Image Compress, PDF Optimize, DOCX → PDF and Video Transcribe store the last submitted request and offer "Run again with the same settings", which re-plans the same inputs and produces a collision-safe new output.
- **Drag reorder:** PDF Merge, Video Merge and multi-input recipes accept drag reordering. The move-up/move-down buttons remain as the keyboard-accessible fallback.
- **Document thumbnails:** DOCX and Markdown inputs render a first-page thumbnail through the same in-process document engines as the conversion tools, then the shared PDF preview pipeline (`pdftoppm`). Oversized or corrupt documents degrade to the typed "no preview" state instead of failing the card.
- **Capability panel:** Settings → Tools & Models reports every dependency it can detect — `pdftoppm`, `tesseract`, `pdftotext`, `gs`, `7z`, `ffmpeg`, `ffprobe`, `libvips`, HEIC/HEIF read, AVIF read/write, `cwebp`, `pdf2docx`, `yt-dlp`, Deno, background removal, the upscale engine and both upscale models, and Whisper — with install guidance for each missing one.
- **Document editor:** write and lay out a document with headings, lists, tables, images, paragraph styles, a cover page, an automatic table of contents, section numbering, footnotes, page setup and a header/footer, then export it to Markdown, DOCX or PDF. It imports existing Markdown and DOCX files (reporting everything it cannot preserve), keeps self-contained `.ffdoc` projects with embedded images, and autosaves drafts locally (`docs/editor.md`).
- **Markdown export reports what it lost:** DOCX, HTML and EPUB convert through the canonical document model; PDF reads the `pdftotext` text layer and only OCRs a scanned page when the user enables it. The result carries per-feature counts parsed back with goldmark (headings, tables, images, links, lists, code blocks) plus explicit warnings for every dropped style, reconstructed table, detected column layout and OCR page. Images are content-hash deduped into `<name>_assets/` and every link is verified to resolve. See [docs/doc-to-markdown.md](docs/doc-to-markdown.md).
- **Archives stay honest:** ZIP, TAR and TAR.GZ create and extract natively; 7z, RAR, split volumes, AES-256 ZIP and `7z t` are detected from the host's 7-Zip binary and refused with a typed dependency error when it is absent. Extraction proves zip-slip safety, applies entry/size/ratio caps, never overwrites a file, and can test an archive without writing anything. Passwords never reach plans, results, events, history, logs or the MCP audit. See [docs/archive.md](docs/archive.md).
- **Library scans are read-only and bounded:** the Library page finds exact duplicates, perceptually similar images and videos, the largest files with a per-folder rollup, and files that fail their decode probe. Similarity uses a 64-bit dHash on a 9×8 thumbnail with an adjustable Hamming threshold; groups show every distance, the representative and the matched video timestamps. Broken files always carry a typed reason. The plan shows the caps (500,000 files walked, 5,000 images / 500 videos per run, 20 GiB hashed) before anything is read, and nothing is ever deleted, moved or written. See [docs/similarity.md](docs/similarity.md).
- **Open with FileForge:** the Windows installer and the Linux packages register the curated file types above, and an OS launch opens the matching tool with every selected path already queued. Unknown extensions fall back to the tool catalog. Linux intake is cold-start only, and macOS packaging is not shipped yet. See [docs/os-integration.md](docs/os-integration.md).
- **One run pipeline:** every tool page uses `ToolRunController` for plan → run → observe → verify → undo, and one shared status vocabulary (`frontend/src/app/utils/job-status.ts`) renders job states consistently in the job card, activity drawer, result card and Home.
- **Insights:** the dashboard charts files, bytes, speed, reliability and an estimated time saved from an aggregate kept on this machine. Settings → Local statistics turns recording off, clears the data after a blocking confirmation, and exports any range as JSON or CSV. The aggregate never stores paths, file names or contents.

## Stack

- **Backend:** Go 1.26 + Wails v3.1 (stable), typed Wails services and generated TypeScript bindings
- **Job engine:** one queue with per-class concurrency, cancellation, retries, persistence and typed events
- **Frontend:** Angular 21, standalone components, TypeScript strict
- **Styling:** Tailwind CSS v4 + a token-based design system (`frontend/src/styles.css`)
- **Icons:** `lucide-angular`
- **Fonts:** Archivo Variable, Instrument Serif, IBM Plex Mono (bundled via `@fontsource`, no CDN)
- **Tests:** 2,359 Go test functions in the repository; Karma + Jasmine (1,485 specs)

## Quick start

```bash
# Install frontend dependencies
cd frontend && npm install

# Run the desktop app in dev mode (frontend + Wails)
task dev

# Production build
task build

# Headless CLI for the host (bin/fileforge-cli)
task build:cli

# Optimized Windows installer + portable ZIP and Linux AppImage
task package

# Package only the current OS
task package-native

# Full Linux package set (AppImage, deb, rpm, aur)
task package-linux-full
```

### Version identity

`internal/version` holds `Version`, `Commit` and `BuiltAt`. Every build path
(`Taskfile.yml`, the Linux/Windows/macOS Taskfiles and
`scripts/build-windows.sh`) calls `go run ./scripts/versionflags` and passes the
printed `-X` flags to `go build`, so one helper stamps both the desktop app and
the CLI.

- **Version:** `git describe --tags --always --dirty` when git is available.
  A source tarball with no `.git` falls back to the `version` in `wails.json`.
- **Commit:** `git rev-parse --short HEAD`, or `none`.
- **Build time:** the current UTC time at build, in RFC 3339 format.

`wails.json` stays the release-facing version. `build/config.yml` and
`build/windows/info.json` mirror it for the Wails and Windows metadata; bump all
three together when cutting a release and let the git tag provide the compiled
identity. `internal/version` has a test that fails when those three copies
drift, and, when a release version is injected, when it does not match
`wails.json`. Development builds and dirty trees keep `dev`/`none`/`unknown`
and `version.IsRelease()` returns false, so a future updater can refuse to
compare them.

The Windows build and the Windows install layout are documented in
[docs/windows-build.md](docs/windows-build.md).

## Release artifacts

`task package` builds the Windows artifacts and the Linux AppImage from Linux
in one run: the optimized Windows installer and portable ZIP (both cross-built),
the optimized AppImage, and the headless CLI.

| Artifact | Size |
| --- | --- |
| `bin/fileforge-desktop-amd64-installer.exe` | ~22.1 MiB |
| `bin/fileforge-desktop-windows-amd64.zip` | ~33.2 MiB |
| `bin/fileforge-desktop-x86_64.AppImage` | ~116.2 MiB |
| `bin/fileforge-cli` | ~20.0 MiB |

`fileforge-cli` is the headless CLI built from `cmd/fileforge-cli`. It runs the
same tools and recipes as the desktop app without booting Wails. It ships per
platform:

| Platform | Where the CLI ships | Installed path |
| --- | --- | --- |
| Windows | inside the installer and the portable ZIP (`FileForge Desktop/fileforge-cli.exe`) | `%ProgramFiles%\FileForge\FileForge Desktop\fileforge-cli.exe` |
| Linux (AppImage) | `bin/fileforge-cli`, beside the AppImage | wherever the two files are copied together |
| Linux (deb/rpm/arch) | inside the package | `/usr/local/bin/fileforge-cli` |

The Linux CLI is deliberately **not** embedded in the AppImage: the generated
`AppRun` launches the desktop app only, so a second binary inside the bundle
would be unreachable. Run it from the extracted directory instead.

### MCP server

`fileforge-cli mcp serve` exposes the toolbox to MCP clients (Claude Desktop,
Cursor, OpenCode, any stdio client) with terminal-managed folder and per-tool
grants. The server offers eight tools — `list_tools`, `plan_job`, `run_job`,
`job_status`, `cancel_job`, `list_recipes`, `plan_recipe`, `run_recipe` — with
progress notifications and request cancellation on stdio. Nothing it exposes
moves or deletes existing files. Prefer `plan_*` before `run_*`: the plan shows
the exact destination without writing anything.

```bash
fileforge-cli mcp allow ~/Documents/Exports   # grant a folder first
fileforge-cli mcp list tools                  # review allow/deny tool grants
fileforge-cli mcp deny tool.pdf.protect       # deny a tool or domain
```

An empty allowlist denies everything, paths are resolved through symlinks before
the check, a deny entry wins over an allow entry, and `tool.files.*` plus
`tool.pdf.protect` are denied by default. Every run is appended to
`mcp_audit.log` without option values. No MCP tool can grant permissions; only
the terminal can, and clients must be restarted to reload grants. See
[docs/mcp.md](docs/mcp.md) for client configuration, the grant schema, progress
and cancellation, and the limitations.

The Windows build stages the exe and copies only the libvips DLLs reachable
from it (`scripts/prune-windows-dlls.py`), writes the portable ZIP with maximum
deflate and uses a 64 MB LZMA dictionary for the installer. The CLI is built in
`scripts/build-windows.sh` with the same mingw + libvips cross environment,
staged next to the desktop exe, installed by NSIS into the same folder and
picked up by the portable ZIP. The Linux build post-processes the generated
AppImage (`scripts/optimize-appimage.sh`): it removes the unused GTK3/WebKit2GTK
4.1 stack and the GObject-introspection typelibs, then repacks with zstd. Set
`OPTIMIZE_APPIMAGE=0` to keep the generated AppImage unchanged.

### Windows installer

`bin/fileforge-desktop-amd64-installer.exe` is a branded NSIS wizard for
non-technical users: Welcome, Components, Destination Folder, Install and
Finish. It installs for all users, keeps the desktop and Start Menu shortcuts
optional (both selected by default), remembers the previous destination and
offers to launch the app on Finish. The welcome and header bitmaps are
generated by `scripts/generate-installer-assets.sh` from `build/appicon.png`;
the BMPs are committed, so ImageMagick is only needed when the artwork changes.

The uninstaller removes the application, shortcuts, the managed toolchain
(FFmpeg, Tesseract, Poppler, Ghostscript, Python, Whisper, models and the
background-removal pack), settings, job history, app trash, the preview cache
and the app's WebView2 profile for the current Windows user. Your converted
files are never deleted, and the shared Microsoft Edge WebView2 runtime stays
installed for other apps.

Builds are unsigned. Code signing with `signtool` is a release follow-up;
unsigned builds are fine for local testing and internal distribution.

`task dev` delegates to the `wails3` binary from `PATH`. Install the CLI once with:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Then run it directly when needed:

```bash
wails3 dev -config ./build/config.yml -port 9245
```

### Frontend only

```bash
cd frontend
npm run dev        # Angular dev server on :4200
npm run build:dev  # development build
npm run build      # production build
```

The Angular dev server is useful for UI work, but Wails IPC is unavailable there. Pages fall back to the static tool registry and show a `Preview only` runtime state.

## Tests

```bash
task verify           # go build ./..., go vet ./..., go test ./...
task verify:frontend  # npm run build + Karma (1,284 specs)
task verify:all       # both gates
```

The suite currently holds 1,806 `Test*` functions.

`task verify:frontend` runs `scripts/verify-frontend.sh`, which resolves a Chromium-based browser automatically: it honors `CHROME_BIN` when set and otherwise looks for `brave`, `brave-browser`, `chromium`, `chromium-browser`, `google-chrome`, or `google-chrome-stable` on `PATH`. Karma falls back to the Chromium bundled by Puppeteer when one is installed.

Override the browser explicitly when needed:

```bash
CHROME_BIN=/usr/bin/brave task verify:frontend
```

Frontend only:

```bash
cd frontend
npm run build
npx ng test --watch=false
```

Run one spec:

```bash
cd frontend
npx ng test --watch=false --include src/app/components/home/home.spec.ts
```

Go tests:

```bash
go test ./... -count=1
go test -race ./internal/app ./internal/jobs ./internal/pdf/... -count=1
```

## UI architecture

The app is a single workbench shell with a persistent navigation rail, a command palette, and tool pages built from one composition recipe.

- **Design system:** `frontend/src/styles.css` — semantic tokens for dark/light themes, typography, surfaces, buttons, fields, banners, badges and page composition. Existing Tailwind gray/blue/amber/red/slate utilities are remapped to these tokens, so every screen follows the active theme.
- **Shell:** `frontend/src/app/app.ts|html` — brand rail grouped by domain, top bar with breadcrumb, `Ctrl/Cmd+K` palette trigger, theme toggle and runtime status.
- **Command palette:** `frontend/src/app/components/command-palette/` — recent tools, grouped results, full keyboard navigation.
- **Tool registry:** `frontend/src/app/config/tools.ts` + `services/tool-registry.service.ts` — the single source of truth for routes, names, descriptions, icons, formats and keywords.
- **Theme:** `frontend/src/app/services/theme.service.ts` — persists `ff-theme`, follows the OS on first load.
- **Recent tools:** `frontend/src/app/services/recent-tools.service.ts` — last four destinations, persisted locally.
- **Shared components:** `components/file-drop`, `components/tool-flow/file-queue`, `components/tool-flow/output-plan-card`, `components/tool-flow/result-card`, `components/job-card`, `components/activity-panel`, `components/settings/trash-history`, `components/toast-host`.
- **Run lifecycle:** `frontend/src/app/utils/tool-run-controller.ts` — one plan → run → observe → verify → undo pipeline, plus the intake, progress, cancellation and resume helpers that every tool page used to copy.
- **Status vocabulary:** `frontend/src/app/utils/job-status.ts` — the single mapping from backend job status to label and tone for the job card, activity drawer, result card and Home.
- **Option memory:** `frontend/src/app/utils/tool-options.ts` — versioned per-tool option stores on top of `PreferencesService`; `LastRequestService` keeps the last submitted request for "Run again" on the four tools that expose it.
- **File-first tool flow:** drop/choose files → file cards → preset or advanced outcome → `OutputPlanCard` with the exact destination → one primary action → `ResultCard` with open/reveal/retry and, where available, "Run again with the same settings". Backend `PlanJob` is the source of truth; there is no separate Validate step and no free-text output path.
- **Page recipe:** `.page` → `.page-head` (eyebrow, title, subtitle) → `.panel` sections → `.field`/`.input` forms → `.banner` messages → `.btn` actions.

See [`docs/ui-ux.md`](docs/ui-ux.md) for the token contract, page conventions and a checklist for adding a tool.

## Project structure

```
main.go                          Wails bootstrap, service registration, asset embedding
internal/
  app/                           Composition root + Wails services + desktop lifecycle
    tool_service.go              Catalog, plan, run, cancel, status, verify, history, undo/restore
    recipe_service.go            Recipe list, plan, run, status, cancel
    automation_service.go        Rules CRUD, enable/disable, status, runs, template install
    toolchain_service.go         Toolchain status, install, cancel
    preview_service.go           Image/PDF/video/document preview jobs
    system_service.go            Dialogs, open/reveal, inspect, media, notifications
    events.go, eventbus.go       Typed event registration and injection
    tray.go                      Tray menu, close-to-hide, running-task count
    tray_platform_linux.go       StatusNotifierWatcher availability probe
  jobs/                          Priority queue, class limits, job state machine, persistence
  services/                      Job execution facade: plan, run, verify, history, activity
  recipes/                       Curated recipes and step execution on the job engine
  automation/                    Watchers, recursive/pattern matching, templates and rule/run stores
  preview/                       Preview jobs, document thumbnails and cache
  toolchain/                     Installer, pinned downloads and layout
  capabilities/                  Runtime dependency detection for the Settings panel
  verify/                        Output verification and target-size checks
  jobhistory/                    Job history, undo/restore and app trash
  inspect/                       Input inspection for file cards
  outputplan/                    Collision-safe output naming
  registry/                      Tool registry instance
  media/                         Token registry and streaming server
  image|pdf|video|doc/           Per-domain tools, engines and tests
  tools/                         Tool contract and shared tool helpers
  platform/                      Shared adapters
    fsx/                         Atomic file ops, unique paths, probes, path keys
    execx/                       Bounded process runner, process groups, timeouts
    jsonstore/                   Atomic JSON store with a debounced writer
    logx/                        Structured logging and correlation IDs
    progress/                    Coalescing progress reporter
    eventbus/                    Event bus contract used below the Wails layer
  models/                        Wire DTOs
  testutil/, utils/              Test helpers and shared utilities
frontend/src/app/
  app.ts|html|css                Workbench shell
  config/tools.ts                Tool registry data
  services/                      IPC wrappers, job/recipe observers, preferences, theme, registry
  utils/                         Run controller, status vocabulary, option memory, formatting
  components/                    Shell palette, tool pages, shared tool-flow and settings panels
  styles.css                     Design system and global styles
frontend/bindings/               Generated Wails bindings (do not edit)
scripts/                         Build and verification helpers
docs/                            Product and UI documentation
odd/tasks/                       Organic development task tracking
```

## Known limitations

- **Markdown export is honest, not lossless.** DOCX headers/footers/footnotes, PDF images and PDF table structure, remote HTML images and links wrapped around images are not exported; each loss is a warning in the fidelity report. DOCX lists are read from Word numbering when the package exposes it; continuation paragraphs without numbering close the list. PDF tables and column detection are whitespace heuristics. See [docs/doc-to-markdown.md](docs/doc-to-markdown.md).
- **DOCX → PDF is standard fidelity, not Word-identical.** Complex desktop-publishing layouts, exact floating-shape wrapping and some SmartArt diagrams may differ. The tool manifest and the page both state "standard fidelity" (`internal/doc/tool_docx_to_pdf.go`, `doc-docx-to-pdf.spec.ts`).
- **The DOCX renderer is pinned at a pre-1.0 release.** `github.com/bobyeoh/docx2pdf-go v0.3.0` is pinned in `go.mod` and isolated behind `engine.DOCXRenderer`; PDF/A export also requires Ghostscript, and a missing `gs` is a dependency error rather than a silent downgrade.
- **PDF Merge has no page-level progress.** `pdfcpu` merges in one call and exposes no page hook, so the job reports honest per-input stages instead of a percentage (`internal/pdf/tool_merge.go`, `internal/pdf/engine/merge.go`).
- **Target sizes cover images, PDFs and video, with different guarantees.** Image Compress bisects quality and PNG is best effort; PDF Optimize tries pdfcpu then Ghostscript tiers; the video tools compute a bitrate, apply a per-resolution floor and report "not met (best effort)" honestly when the floor binds (`internal/video/engine/target.go`, `internal/pdf/engine/optimize.go`).
- **Video targets always re-encode.** Copy and remux modes cannot honour a size, so the plan switches to a two-pass encode and says so; merging measures against the summed input duration, so crossfades can land above the target.
- **Image target size is best effort.** JPEG and WebP use a quality search; PNG uses palette quantisation and cannot use the quality knob (`internal/image/tool_compress.go`).
- **The Linux tray needs a status-notifier host.** Wails exports a StatusNotifierItem, so a desktop without `org.kde.StatusNotifierWatcher` (KDE, or GNOME with the AppIndicator extension) gets no tray icon; close then quits instead of hiding (`internal/app/tray_platform_linux.go`).
- **Drag reorder is pointer-only.** The queues use native HTML5 drag events with no touch path; the move-up/move-down buttons remain the accessible and touch fallback (`components/tool-flow/file-queue.ts`).
- **Option memory covers the pages that have an option model.** Image Annotate, PDF Merge and PDF to DOCX keep per-input or per-run state by design. "Run again" is available on every tool page because the run controller stores the last request centrally (`utils/tool-options.ts`, `utils/tool-run-controller.ts`).
- **Redaction asks before it runs.** Any annotation set containing a `redact` operation goes through a blocking confirmation that states the change is irreversible (`components/image-annotate/`).
- **MCP reads its folder and tool grants at startup.** Changing either requires restarting the MCP client. Tool calls run in the server with progress notifications and `cancel_job`; there is no durable task handle, so a job cannot outlive the server process, and there is a 50-input cap (`internal/mcp/`).
- **The CLI is not inside the Linux AppImage.** The generated `AppRun` launches the app only, so the CLI ships beside the AppImage instead of being unreachable inside it.
- **Auto-update needs a public release feed and a pinned key.** Development builds and builds without an injected public key report updates as unavailable, an AppImage replaces itself, and a deb/rpm/arch install is told to use its package manager and is never offered a download (`internal/update/gate.go`).
- **Windows auto-update is unverified.** The path downloads the signed installer and runs it after consent, but it has not been exercised on a Windows host.
- **Undo skips outputs modified after the conversion.** The history records size and modification time and refuses to move a file that no longer matches, so a user edit is never trashed (`internal/jobhistory/history.go`).
- **Download Media needs a JavaScript runtime for full YouTube formats.** yt-dlp returns a reduced format list without Deno, so the downloader reports a degraded state until the toolchain is installed or repaired. There is no cookie, login or DRM support, and the tool is deliberately absent from MCP because it fetches from the network and the MCP contract is folder-allowlist based (`internal/web/engine/`, `internal/toolchain/service.go`).
- **The document editor exports honestly, not identically.** DOCX lists use styles plus a marker run because the writer cannot create numbering definitions, so Word does not renumber them; DOCX footnotes become an endnotes section; a DOCX table of contents needs a manual field update; PDF rowspans merge only within a page; Markdown drops colour, alignment, the cover and the TOC. DOCX imports lose list numbering, headers/footers and footnotes, and Markdown imports reset document settings — every loss is listed in the warnings dialog. CJK is outside the bundled PDF fonts (`internal/document/`, `docs/editor.md`).
- **Audio-in-video sync measures, it does not guess.** Confidence below 0.5 means "could not measure" and the export asks for explicit confirmation; drift is reported in ppm but not corrected by stretching audio — section-based placement is the supported fix. Analysis refuses inputs longer than 6 hours per side and jobs are capped at 100 sections (`internal/media/analysis/`, `internal/video/engine/audiomix.go`).
- **Insights is an estimate over a bounded window.** Time saved multiplies successful items by documented manual baselines, so it is an order of magnitude, not a measurement. Daily history keeps at most 400 local-calendar days and previous-period deltas appear only when the previous window is fully covered (`internal/insights/`, `internal/metrics/store.go`, [docs/insights.md](docs/insights.md)).
- **HEIC is read-only, AVIF is probe-gated, JXL is deferred.** HEIC/HEIF input works only when the user's libvips has a HEVC decoder; no HEVC encoder is ever bundled because of its patent licensing. AVIF read and write are probed at runtime (the bimg v1.1.9 save probe aliases HEIF, so a tiny AVIF encode confirms the AV1 encoder); the manifest stays static and the plan returns `IMAGE_FORMAT_UNSUPPORTED` with the reason. JXL waits for a tagged bimg with a JXL type. See [docs/format-reach.md](docs/format-reach.md).
- **Network use is visible, not assumed.** FileForge makes no network request during a job unless it updates itself, installs a tool or model, downloads media from a link you added, or fetches a remote image referenced by a Markdown document. Every terminal job carries a `network` receipt; Settings → Privacy shows the last 90 days of hosts and purposes (never URLs), and Offline mode blocks new requests, downloader spawns and tool-install spawns with a typed `NETWORK_OFFLINE` error (`internal/netguard/`, [docs/privacy.md](docs/privacy.md)).

## Generated bindings

`frontend/bindings/` is generated. Never edit it by hand. After changing a Go-exposed API:

```bash
wails3 generate bindings -clean=true -ts -i -names
```

## License

See the repository for licensing information.
