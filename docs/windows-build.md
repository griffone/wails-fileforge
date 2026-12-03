# Windows build and install layout

## One-command build

From the repository root on Linux:

```bash
task package
```

`task package` runs the Windows cross-build described here and then builds the
optimized Linux AppImage, so one command produces the Windows installer, the
portable ZIP and `bin/fileforge-desktop-x86_64.AppImage`. To build only the
Windows artifacts, run `task package-windows` (or `task build:windows`).

The Windows task runs `scripts/build-windows.sh`, which performs the complete
pipeline:

1. Checks the cross-build tools (`go`, `node`, `npm`, `wails3`, `makensis`,
   `mingw-w64`, `pkg-config`, `curl`, `python3`, `zip`).
2. Downloads and prepares the pinned **libvips 8.18.7** Windows x64 package.
3. Builds the Angular frontend.
4. Generates the Windows resources (`.syso`) and cross-compiles the `.exe` with
   cgo enabled.
5. Builds the headless CLI (`fileforge-cli.exe`) with the same cross environment
   and stages it next to the desktop executable.
6. Computes the libvips DLL closure from the executable and copies only the
   reachable DLLs next to it (`scripts/prune-windows-dlls.py`); the
   `vips-modules-*` directories are not bundled.
7. Signs the staged desktop and CLI executables with `scripts/sign-windows.sh`
   when a certificate is configured. Without one the step warns and continues,
   so the build stays usable for local testing.
8. Generates the WebView2 bootstrapper when missing and builds the NSIS
   installer with the committed branded bitmaps. The installer packages the
   already-signed executables.
9. Signs the generated installer, then creates a portable ZIP with the same
   signed executables and DLLs (`zip -9`). The ZIP itself is not signed.
10. `task package-windows` regenerates `bin/SHA256SUMS` as its last step.

Artifacts:

```text
bin/fileforge-desktop-amd64-installer.exe   (~22.1 MiB)
bin/fileforge-desktop-windows-amd64.zip     (~33.2 MiB)
bin/SHA256SUMS                              (generated, not committed)
```

`bin/SHA256SUMS` holds the SHA-256 of the installer, the portable ZIP and the
Linux AppImage. Generate it with `task checksums` **after** signing: signing
rewrites the file bytes, so a checksum taken before signing is wrong. The
`bin/` directory is gitignored; checksums are release output, not source.

The staged bundle is about 83 MiB: the desktop executable, the 20.4 MiB CLI and
48 libvips DLLs (29.8 MiB). The sizes above are the optimized ones: the
installer uses a 64 MB LZMA dictionary and the ZIP is written with maximum
deflate. The ZIP contains a `FileForge Desktop/` folder with both executables
and the pruned DLL set. The optional libvips modules are not bundled because the
app only uses the core loaders (JPEG, PNG, WebP, GIF, TIFF, BMP); JXL,
ImageMagick, Poppler and OpenSlide are unnecessary. The version metadata comes
from `build/windows/info.json` and the `INFO_PRODUCTVERSION` define in
`build/windows/nsis/project.nsi`; the running binary's identity is injected from
`git describe` by `scripts/versionflags` (see the README's version identity
section). That helper falls back to `wails.json` in a source tarball, so keep
`wails.json`, `build/config.yml`, `build/windows/info.json`,
`build/linux/nfpm/nfpm.yaml` and `build/windows/nsis/project.nsi` on the same
version; `task deploy` bumps all five and the version tests enforce it. The libvips
cache lives in `~/.cache/fileforge-windows`; override it with
`FILEFORGE_WINDOWS_CACHE`. The Wails CLI is resolved from `PATH`, then
`$HOME/go/bin/wails3`; override it with `WAILS3_BIN`.

The installer bitmaps under `build/windows/nsis/assets/` are generated from
`build/appicon.png` by `./scripts/generate-installer-assets.sh` (ImageMagick).
They are committed, so the Windows build never needs ImageMagick; rerun the
script only when the artwork or the installer copy changes.

### Bundle pruning

`scripts/prune-windows-dlls.py` parses the PE import tables with
`x86_64-w64-mingw32-objdump` (falling back to `objdump`), walks the transitive
DLL closure from the staged `.exe`, and copies only the reachable DLLs from the
libvips `bin` directory. It fails when a non-system import is missing from the
source. The current closure keeps 48 of 61 DLLs (29.8 MiB) and drops the 13
unreachable ones (11.7 MiB): JXL, ImageMagick, Poppler, OpenSlide, sqlite,
brotli, dicom and libvips-cpp.

## Why cgo and libvips are required

The image tools and the images-to-PDF renderer use `bimg`, which links libvips
through cgo. The Windows build therefore cannot use `CGO_ENABLED=0`. The exe
loads `libvips-42.dll` at startup, so the DLLs must sit next to the executable.
The in-app toolchain cannot install libvips retroactively because the process
has already loaded its imports.

The installer bundles:

- `fileforge-desktop.exe`
- `fileforge-cli.exe` (the headless CLI, installed in the same folder)
- libvips DLLs (the pruned set reachable from the exe)
- the WebView2 bootstrapper
- shortcuts and the uninstaller

The installer does **not** bundle the OCR/transcription toolchain (Tesseract,
Whisper, FFmpeg, models) or the optional background removal pack. The app
downloads that on first run into the current user's LocalAppData.

## Native Windows build

The supported and tested path is the Linux cross-build above. A native Windows
build is also possible with:

- Go (matching `go.mod`), Node/npm, the Wails v3 CLI.
- `vips-dev-x64-all-8.18.7` extracted on the machine, with
  `PKG_CONFIG_PATH` pointing at its `lib/pkgconfig` directory.
- MinGW-w64 and NSIS (`makensis`) on `PATH`.
- `CGO_ENABLED=1` and `GOOS=windows`/`GOARCH=amd64`.
- `build/windows/info.json`, `build/windows/wails.exe.manifest` and
  `build/windows/nsis/project.nsi` from this repository.

Build the frontend, generate the `.syso`, run `go build -tags production` with
the libvips cgo flags, build `./cmd/fileforge-cli` into `bin/fileforge-cli.exe`
with the same environment, run `scripts/prune-windows-dlls.py` to stage the
reachable DLLs, generate the WebView2 bootstrapper and run `makensis` with
`-DLIBVIPS_DIR=<pruned stage>` and `-DFILEFORGE_CLI_BINARY=<cli exe>`. The script
contains the exact commands and is the reference implementation; the native
`build/windows/Taskfile.yml` performs the same two `go build` steps so
`task package-native` on Windows also produces an installer with the CLI.

Do **not** run `wails3 update build-assets` without re-applying the NSIS
changes: it regenerates template files and would drop the libvips bundling.

## Code signing

`scripts/sign-windows.sh` adds an Authenticode signature with SHA-256 and an
RFC 3161 timestamp. `scripts/build-windows.sh` calls it twice:

1. After staging, before `makensis`, for `fileforge-desktop.exe` and
   `fileforge-cli.exe`. The installer therefore packages signed binaries.
2. After `makensis`, for the generated installer `.exe`.

The portable ZIP is written after both steps, so it already contains the signed
executables. The ZIP is not signed.

Signing is optional for local builds. With no certificate configured the script
prints one warning and exits 0, so `task package-windows` keeps working. Set
`REQUIRE_SIGNING=1` to make a missing certificate or signing tool fail the
build instead.

### Environment

| Variable | Meaning |
| --- | --- |
| `WINDOWS_CERT_PFX` | PKCS#12 (`.pfx`/`.p12`) file with the code-signing key. |
| `WINDOWS_CERT_PASSWORD` | PFX password. It is never printed and never placed on a command line; the tool-specific sections below show how each signer receives it. |
| `WINDOWS_CERT_PASSWORD_FILE` | File containing the PFX password. It takes precedence over `WINDOWS_CERT_PASSWORD` and is passed to osslsigncode as a file. |
| `WINDOWS_CERT_THUMBPRINT` | `signtool` only. SHA-1 thumbprint of a certificate already in `Cert:\CurrentUser\My`; no password is needed. |
| `WINDOWS_TIMESTAMP_URL` | RFC 3161 timestamp endpoint. Defaults to `http://timestamp.digicert.com`. |
| `SIGN_WINDOWS=0` | Skip signing on purpose. Combining it with `REQUIRE_SIGNING=1` is an error. |
| `SIGN_WINDOWS_TOOL` | `auto` (default), `osslsigncode` or `signtool`. |
| `REQUIRE_SIGNING=1` | Missing certificate or signing tool becomes a fatal error. |

The password never reaches `argv`:

- `osslsigncode` reads it with `-readpass -` from stdin, or with
  `-readpass <password-file>` when `WINDOWS_CERT_PASSWORD_FILE` is set. The
  script never expands it into a command line and disables `set -x`.
- `signtool` has no stdin password option. The script therefore imports the PFX
  into `Cert:\CurrentUser\My` with PowerShell, reading the password from the
  environment, signs with `/sha1 <thumbprint>`, and removes the imported
  certificate when the run ends. `signtool /p` is never used.
  Setting `WINDOWS_CERT_THUMBPRINT` skips the import entirely and is the
  recommended Windows setup.

For an unencrypted PFX, export `WINDOWS_CERT_PASSWORD` as an empty string.

### Linux: osslsigncode with an exported PFX

Export the code-signing certificate and key from the Windows certificate store
as a PFX (certlm.msc → Personal → Certificates → All Tasks → Export, include
the private key, protect it with a password). Copy the file to the Linux build
host and keep it outside the repository.

```bash
export WINDOWS_CERT_PFX="$HOME/.config/fileforge/codesign.pfx"
export WINDOWS_CERT_PASSWORD_FILE="$HOME/.config/fileforge/codesign.pass"
chmod 600 "$WINDOWS_CERT_PFX" "$WINDOWS_CERT_PASSWORD_FILE"

./scripts/sign-windows.sh --check       # validate, print the plan
./scripts/build-windows.sh              # sign during the build
```

The per-file commands are:

```bash
osslsigncode sign -pkcs12 cert.pfx -readpass - -h sha256 \
  -ts http://timestamp.digicert.com -in file.exe -out file.exe.signed
osslsigncode verify -in file.exe
```

`-ts` requests an RFC 3161 timestamp. Install the tool with your package
manager (`apt install osslsigncode`, `pacman -S osslsigncode`, `brew install
osslsigncode`).

Verification normally checks the digest, the certificate chain, the timestamp
signature and revocation. If the local CA store cannot validate the timestamp
or the CRL endpoints (for example on an offline builder), the script retries
with `-ignore-timestamp -ignore-cdp -ignore-crl` and warns that the signature
and digest were verified but the timestamp signature and revocation status were
not checked locally.

### Windows: signtool

Install the Windows SDK so `signtool` is on `PATH`, then either import the PFX
once and use its thumbprint:

```powershell
$sec = ConvertTo-SecureString -String $env:WINDOWS_CERT_PASSWORD -AsPlainText -Force
$cert = Import-PfxCertificate -FilePath $env:WINDOWS_CERT_PFX `
  -CertStoreLocation Cert:\CurrentUser\My -Password $sec
$env:WINDOWS_CERT_THUMBPRINT = $cert.Thumbprint
```

or let `scripts/sign-windows.sh` do the temporary import itself. The script
uses:

```text
signtool sign /sha1 <thumbprint> /fd sha256 /tr http://timestamp.digicert.com /td sha256 file.exe
signtool verify /pa /all file.exe
```

### Checking and previewing

```bash
./scripts/sign-windows.sh --check
./scripts/sign-windows.sh --dry-run bin/fileforge-desktop-amd64-installer.exe
```

`--check` validates the environment and prints the plan without touching a
file. `--dry-run` prints the exact commands. When the certificate or tool is
missing, both respect `REQUIRE_SIGNING`: warn and exit 0, or fail.

Verify a signed file at any time with:

```bash
osslsigncode verify -in file.exe                    # Linux
signtool verify /pa /all file.exe                   # Windows
Get-AuthenticodeSignature .\file.exe | Format-List  # PowerShell
```

### SmartScreen expectations

Code signing is not a switch that removes every warning on day one.

- An **OV (organization validation)** certificate makes Windows show the
  verified publisher instead of "Unknown publisher" in the UAC prompt. It
  removes the unknown-publisher warning, but SmartScreen reputation is built
  per certificate over downloads and time. A brand-new OV certificate can still
  trigger "Windows protected your PC" until enough users download the file.
- **EV (extended validation)** certificates and **Azure Trusted Signing** start
  with established reputation, so they usually avoid the SmartScreen warning
  immediately.

Do not promise users that the first signed build is warning-free. The honest
baseline is: signed binaries identify the publisher, and SmartScreen reputation
accrues over time unless an EV or Azure Trusted Signing certificate is used.

The NSIS-generated `uninstall.exe` is not signed by this hook. Signing it would
need the `!finalize`/`!uninstfinalize` hooks in `build/windows/nsis/project.nsi`,
which run inside `makensis`; those hooks stay commented out so the signing flow
remains one explicit step in the build script.

## Windows install paths

### Application

The NSIS installer defaults to a per-machine install:

```text
%ProgramFiles%\FileForge\FileForge Desktop\
  fileforge-desktop.exe
  fileforge-cli.exe
  libvips-42.dll + dependencies
  uninstall.exe
```

### Installer experience

The installer is a five-page NSIS wizard: Welcome, Components, Destination
Folder, Install and Finish. The welcome page states that everything runs
locally, with no accounts or uploads. The Components page keeps the app section
required and offers **Desktop shortcut** and **Start Menu shortcut**, both
selected by default. The destination page includes a Browse button and starts at
the previous install location, read from the `InstallDir` value stored with the
uninstall data, so an upgrade reuses the chosen folder (and a first install uses
the path above). The install page shows one friendly status line per step
(WebView2 runtime, app files, local image engine and shortcuts) with the log
hidden. The Finish page offers **Launch FileForge Desktop** and explains that
the conversion tools download on first use from Settings → Tools & Models.

The installer requests administrator rights. The portable ZIP contains the
same folder and can be extracted anywhere; keep the exe and DLLs together.

### Managed toolchain

The app installs its local tools under the current user's LocalAppData:

```text
%LOCALAPPDATA%\FileForge\toolchain\
  micromamba.exe
  env\
    Library\bin\ffmpeg.exe
    Library\bin\ffprobe.exe
    Library\bin\tesseract.exe
    Library\bin\pdftoppm.exe
    Library\bin\pdftotext.exe
    Library\bin\gswin64c.exe
    Library\share\tessdata\
    python.exe
    Scripts\pip.exe
  pdf2docx-venv\
    Scripts\python.exe
    Scripts\pdf2docx.exe
    Lib\site-packages\pdf2docx\
  onnx-venv\
    Scripts\python.exe
    Lib\site-packages\rembg\
    Lib\site-packages\onnxruntime\
  whisper\
    whisper-cli.exe
    ...DLLs
  models\
    ggml-medium.bin        (default)
  rembg\
    .ready
    models\
      isnet-general-use\
        isnet-general-use.onnx
  tessdata\
    eng.traineddata
    spa.traineddata
    configs\pdf
    configs\txt
    pdf.ttf
  manifest.json
  staging\
  mamba-root\
```

Notes:

- `TESSDATA_PREFIX` is set by the app for its child processes to
  `%LOCALAPPDATA%\FileForge\toolchain\tessdata`. It is not a permanent system
  environment variable.
- The app also prepends the conda `Library\bin`, `Scripts` and `bin` folders,
  plus `toolchain\whisper`, to the child-process `PATH`.
- The managed `tessdata` deliberately includes `configs\pdf`, `configs\txt` and
  `pdf.ttf`. Without them Tesseract exits successfully but writes no searchable
  PDF; the installer and the toolchain readiness check now guarantee them.
- The default Whisper model is medium (`ggml-medium.bin`, about 1.5 GB). Small
  and large-v3 can be installed from Settings → Tools & Models.
- DOCX to PDF uses a renderer bundled in the application binary (pure Go, no
  office suite). Ghostscript, already present in the managed toolchain, is used
  only for PDF/A post-processing. Complex desktop-publishing layouts, exact
  floating-shape wrapping and some SmartArt diagrams may differ from Word; the
  tool advertises standard fidelity, not pixel-identical output.
- The PDF to DOCX engine uses the conda Python 3.11 only as its base
  interpreter. pdf2docx and its dependencies live in the isolated
  `pdf2docx-venv` (about 350 MB) with pinned versions; they are never installed
  into the conda environment. The engine is optional: if it is missing, only
  PDF to DOCX is degraded and Settings → Tools & Models can repair it.
- pdf2docx is MIT-licensed; its PDF parser PyMuPDF is AGPL-3.0 (or a commercial
  Artifex license). The dependency is downloaded into the user's toolchain at
  install time, not embedded in the application binary.
- The background removal pack is optional and downloaded at runtime; the
  installer bundles neither Python/rembg nor the model. Installed, it is about
  630 MB (roughly 450-550 MB for the venv plus the 171 MB model). A missing pack
  degrades only Remove Background.
- The `onnx-venv` uses the conda Python 3.11 only as its base interpreter. The
  pinned `rembg[cpu]==2.0.87`, `onnxruntime==1.32.0` and their transitive pins
  live only in that venv, never in the conda environment. Background removal
  and upscaling share it: the upscale pins are a subset of the rembg set with
  identical versions.
- Background removal child processes receive `REMBG_HOME` and `U2NET_HOME`
  pointing at the managed `rembg` folder, overriding inherited values. The
  engine forces `CPUExecutionProvider` and refuses to start without the managed
  model, so rembg/pooch cannot download weights at run time.
- The default `isnet-general-use` model is Apache-2.0. The non-commercial
  `bria-rmbg` model is deliberately not used.
- `onnxruntime` requires the Microsoft Visual C++ 2019+ redistributable on
  Windows.
- Readiness requires the venv interpreter, the rembg package, onnxruntime, a
  non-empty `.ready` marker and the exact model size. Settings Install/repair
  removes only the venv and keeps the model.
- The toolchain is per user. On a shared machine each Windows user downloads
  their own copy.

### Configuration and history

```text
%APPDATA%\fileforge\job_history.json
%APPDATA%\fileforge\jobs.json
%APPDATA%\fileforge\recipe_runs.json
%APPDATA%\fileforge\automation_rules.json
%APPDATA%\fileforge\automation_runs.json
```

Legacy `*_v1.json` files from earlier versions are copied to the unversioned
names on first load and kept on disk as a backup.

WebView2 stores its profile under `%APPDATA%\fileforge-desktop.exe`. The
uninstaller removes that folder together with the matching LocalAppData
variants; it never removes the shared Microsoft Edge WebView2 runtime.

Job scratch directories are created under `%TEMP%\fileforge-*` and removed when
the job finishes or is cancelled. Outputs are written where the user chooses;
the default is next to the input file.

## First run

The app installs the local toolchain automatically when needed. You can re-run
it from **Settings → Tools & Models → Install / repair**. The first install
needs internet access and downloads:

- micromamba
- the conda environment with FFmpeg, Tesseract, Poppler, Ghostscript and Python 3.11
- the isolated pdf2docx venv
- the optional background removal venv and pinned model
- whisper.cpp and the default model
- the Tesseract language data

Expect roughly 3 GB of disk usage, or about 3.6 GB with the background removal
pack; most of it is the medium Whisper model and the Python environments. After
that, conversion and transcription run locally.

## Uninstall and cleanup

Uninstall from **Settings → Apps → Installed apps → FileForge Desktop** or run
`uninstall.exe` from the install folder. The uninstaller is a four-page wizard
(Welcome, Confirm, Uninstall and Finish). The confirmation page warns that the
following data for the current Windows user is removed:

```text
%ProgramFiles%\FileForge\FileForge Desktop\    app, CLI, libvips DLLs, uninstaller
%LOCALAPPDATA%\FileForge                        managed toolchain and models
%LOCALAPPDATA%\fileforge                        local cache fallback
%APPDATA%\fileforge                             settings, job history, automation, trash
%APPDATA%\fileforge-desktop.exe                 WebView2 profile
%LOCALAPPDATA%\fileforge-desktop.exe            WebView2 profile variant
%LOCALAPPDATA%\fileforge-desktop.exe.WebView2   WebView2 profile variant
%TEMP%\fileforge-previews                       preview cache
```

Shortcuts and the uninstall registry key are removed as well. The managed
toolchain covers FFmpeg, Tesseract, Poppler, Ghostscript, Python, Whisper, the
Whisper models and the optional background-removal pack. App data covers the
settings, job history, recipe runs, automation rules and runs, and the app trash.

Converted files are never touched: they live wherever you saved them. The
Microsoft Edge WebView2 runtime is shared with other applications and stays
installed. If the app is running, the installer and the uninstaller ask you to
close it before continuing.

## Troubleshooting

- **The exe does not start / missing libvips DLL**: use the installer or the
  portable ZIP, not the bare `fileforge-desktop.exe`. The DLLs must be in the
  same folder.
- **`fileforge-cli.exe` does not start / missing libvips DLL**: run it from the
  install folder or the extracted portable ZIP. It links the same libvips stack
  and loads `libvips-42.dll` from its own folder, so it cannot be copied out on
  its own.
- **WebView2 missing**: the installer runs the WebView2 bootstrapper. On an
  offline machine, install the Evergreen WebView2 Runtime first.
- **OCR fails with a merge error**: open Settings → Tools & Models and run
  Install / repair. The `tesseract-pdf` component checks `configs\pdf`,
  `configs\txt` and `pdf.ttf`.
- **PDF to DOCX says the engine is not installed**: run Settings → Tools &
  Models → Install / repair. The installer recreates `pdf2docx-venv` with the
  pinned packages; check the network/proxy if the pip download fails. A failed
  venv install does not block the rest of the app.
- **PDF to DOCX output differs from the PDF**: text-based PDFs reconstruct
  paragraphs, styles, images and tables. Scanned PDFs need PDF OCR first;
  multi-column layouts, equations and forms may need manual cleanup.
- **Remove Background is disabled**: open Settings → Tools & Models and read the
  `rembg` and `rembg-model` component details. Run Install / repair. If the
  engine installs but cannot start, install the Microsoft Visual C++ 2019+
  redistributable and check that antivirus/EDR is not quarantining the
  `onnxruntime` DLLs under `onnx-venv\Lib\site-packages\onnxruntime\`.
- **First-run downloads fail**: check the proxy/firewall. The downloads come
  from GitHub, conda-forge and Hugging Face. Re-run Install / repair.
- **SmartScreen warns**: the build was unsigned, or the certificate has no
  reputation yet. Configure code signing as described in
  [Code signing](#code-signing). An OV certificate removes the
  unknown-publisher warning, but SmartScreen reputation accrues over time; EV
  or Azure Trusted Signing start with reputation. Unsigned builds are fine for
  local testing and internal distribution.
- **Windows ARM64**: not built. The toolchain currently supports
  `windows/amd64`.
