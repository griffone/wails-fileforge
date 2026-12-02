# Archive creation

`tool.files.archive` creates archives from files and folders. It shares one
spine with every other FileForge tool: manifest → plan → execute → verification,
typed error codes, collision-safe outputs through `internal/outputplan`, and no
upload.

The gap it closes is real: Windows 11 can open ZIP, RAR and 7z but cannot create
encrypted archives or prove that an existing one is intact. The design keeps the
everyday formats native and makes every optional capability visible before a job
runs.

## Engine decision: detection, not a managed artifact

ZIP, TAR and TAR.GZ are written with the Go standard library. 7z and AES-256 ZIP
need the host's `7z` binary (`7z`, `7zz`, `7za` or `7z.exe`).

The engine is **detected, never downloaded**:

- `internal/toolchain/sevenzip.go` resolves the binary from `PATH`.
- Settings → Tools & Models reports a `7zip` row with install guidance.
- The plan refuses a request that needs the engine with the typed
  `ARCHIVE_ENGINE_REQUIRED` code (runtime dependency family), before anything is
  written.
- The page hides 7z and encryption controls when the engine is absent.

A managed artifact was considered and rejected: `internal/toolchain/artifacts.go`
pins checksums for every platform it installs, and there are no pinned 7-Zip
artifacts for Linux, Windows and macOS. Inventing download URLs or checksums
would be worse than an honest optional dependency. The engine stays a host
binary like Ghostscript.

## Formats

| Format | Create | Engine |
| --- | --- | --- |
| ZIP (deflate/store) | native | no |
| ZIP + AES-256 | engine | yes |
| TAR | native | no |
| TAR.GZ | native | no |
| 7z | engine | yes |
| RAR | not supported | — |

RAR creation is out of scope: the format is proprietary and 7-Zip's RAR support
is extraction-only.

## Inputs and names

- Files and folders share one queue (the folder picker is the same one the
  duplicates and automation pages use).
- A single selected folder contributes its **contents** at the archive root, so
  `Photos.zip` does not open with a redundant `Photos/Photos` tree.
- Several inputs keep their base names, because dropping the names would make
  two `report.txt` files indistinguishable.
- Nested folders, empty folders and both Unicode normalizations (NFC and NFD)
  round-trip unchanged; names are stored as the filesystem reported them.
- Duplicate names are resolved deterministically: the second `a.txt` becomes
  `a-2.txt`, and the plan warns before the job runs.

## Options

| Option | Values | Default | Notes |
| --- | --- | --- | --- |
| `format` | `zip`, `tar`, `tar.gz`, `7z` | `zip` | `7z` needs the engine |
| `level` | `0`–`9` | `6` | `0` stores without compression; TAR ignores it, TAR.GZ uses the standard gzip level |
| `password` | string | empty | ZIP uses AES-256; 7z uses AES-256 |
| `encryptHeaders` | boolean | `false` | 7z only, and requires a password |
| `includeHidden` | boolean | `true` | hidden names are those starting with `.` |
| `followSymlinks` | boolean | `false` | when false, links are skipped with a warning; when true, a link to a regular file is archived as its target content. Links to folders are skipped to avoid loops |

TAR and TAR.GZ cannot be encrypted; a password with those formats returns
`ARCHIVE_PASSWORD_UNSUPPORTED` instead of silently ignoring it.

## Output

`<name>.zip`, `<name>.tar`, `<name>.tar.gz` or `<name>.7z`, resolved with
`outputplan.UniqueFilePath`. An existing name becomes `report-2.zip` and the
plan shows the adjustment. The name comes from the single input (a file stem or
a folder name) or `archive` for several inputs.

The file is written to a temporary sibling and only moved into place after it
has been re-opened and verified, so a failed write never leaves a half archive
at the visible path.

## Caps

| Guard | Value |
| --- | --- |
| Queue entries per job | 1,000 |
| Archive entries (files + empty folders) | 100,000 |
| Planned uncompressed total | 20 GB hard stop |
| Large-archive warning | above 5 GB |

## Encryption

- ZIP uses AES-256 through 7-Zip. ZipCrypto is never produced.
- `encryptHeaders` applies to 7z only and hides file names as well as content.
- The password is never part of the plan, results, events, history, logs or the
  MCP audit. `TestArchivePasswordNeverReachesDisk` runs a real encrypted job
  under a temporary `XDG_CONFIG_HOME` and greps every written surface for a
  sentinel.
- The 7-Zip engine receives the password as a process argument; the CLI only
  reads a password from its console prompt, never from stdin. The value is
  transient, is never stored, and no error message echoes it.

## Verification

Creation is verified by re-opening the produced archive:

- ZIP: entry names, uncompressed sizes and the stored CRC-32 are compared with
  the values measured while writing.
- TAR and TAR.GZ: entry names and sizes are compared, and the CRC-32 of every
  entry is recomputed from the archive and compared with the source measurement.
- Engine formats: `7z t` runs on the produced file; names and sizes are also
  compared from `7z l -slt`.

## Limits and honest claims

- TAR has no compression level; TAR.GZ uses the standard gzip level.
- A single queued folder is archived by contents; several inputs keep their
  names. This is a deliberate naming rule, documented above.
- Encrypted archives cannot be created without 7-Zip, and the page says so
  before the plan.
