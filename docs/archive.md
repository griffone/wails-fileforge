# Archive create and extract

`tool.files.archive` creates archives and `tool.files.extract` reads or
integrity-tests them. They share one spine with every other FileForge tool:
manifest → plan → execute → verification, typed error codes, collision-safe
outputs through `internal/outputplan`, and no upload.

The gap they close is real: Windows 11 can open ZIP, RAR and 7z but cannot
create encrypted archives or prove that an existing one is intact, and no
operating system ships a trustworthy "extract this safely" path. The design
below keeps the everyday formats native and makes every optional capability
visible before a job runs.

## Engine decision: detection, not a managed artifact

ZIP, TAR and TAR.GZ — including gzip-compressed tar — are written and read with
the Go standard library. 7z, RAR, split volumes, AES-256 ZIP and the engine
integrity test need the host's `7z` binary (`7z`, `7zz`, `7za` or `7z.exe`).

The engine is **detected, never downloaded**:

- `internal/toolchain/sevenzip.go` resolves the binary from `PATH`.
- Settings → Tools & Models reports a `7zip` row with install guidance.
- The plan refuses a request that needs the engine with the typed
  `ARCHIVE_ENGINE_REQUIRED` / `EXTRACT_ENGINE_REQUIRED` code (runtime
  dependency family), before anything is written.
- The pages hide 7z and encryption controls when the engine is absent.

A managed artifact was considered and rejected: `internal/toolchain/artifacts.go`
pins checksums for every platform it installs, and there are no pinned 7-Zip
artifacts for Linux, Windows and macOS. Inventing download URLs or checksums
would be worse than an honest optional dependency. The engine stays a host
binary like Ghostscript.

## Formats

| Format | Create | Extract | Test integrity | Engine |
| --- | --- | --- | --- | --- |
| ZIP (deflate/store) | native | native | native (CRC-32) | no |
| ZIP + AES-256 | engine | engine | engine (`7z t`) | yes |
| TAR | native | native | native (read to end) | no |
| TAR.GZ | native | native | native (gzip CRC + read to end) | no |
| 7z | engine | engine | engine (`7z t`) | yes |
| RAR | not supported | engine | engine (`7z t`) | yes |
| Split volumes (`.001`, `.z01`) | not supported | engine | engine (`7z t`) | yes |

RAR creation is out of scope: the format is proprietary and 7-Zip's RAR support
is extraction-only. The extract page says so in words, not in a generic error.

## Create

### Inputs and names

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

### Options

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

### Output

`<name>.zip`, `<name>.tar`, `<name>.tar.gz` or `<name>.7z`, resolved with
`outputplan.UniqueFilePath`. An existing name becomes `report-2.zip` and the
plan shows the adjustment. The name comes from the single input (a file stem or
a folder name) or `archive` for several inputs.

The file is written to a temporary sibling and only moved into place after it
has been re-opened and verified, so a failed write never leaves a half archive
at the visible path.

### Caps

| Guard | Value |
| --- | --- |
| Queue entries per job | 1,000 |
| Archive entries (files + empty folders) | 100,000 |
| Planned uncompressed total | 20 GB hard stop |
| Large-archive warning | above 5 GB |

## Extract

### Format detection

The format is read from the first 512 bytes, not from the extension:

- `PK\x03\x04` / `PK\x05\x06` → ZIP
- `7z\xBC\xAF\x27\x1C` → 7z
- `Rar!\x1a\x07` → RAR
- `\x1F\x8B` → gzip, accepted only when the inner stream is a TAR → TAR.GZ
- `ustar` at offset 257 → TAR

A renamed `.jpg` that is really a ZIP still works; a file with no known magic
gets `EXTRACT_FORMAT_UNSUPPORTED`.

### Destination and overwrite policy

Extraction always goes into a new folder next to the archive:
`<archive>_extracted`, resolved with `outputplan.UniqueDirPath`. Files are
created with `O_CREATE|O_EXCL`; an existing file is skipped with a warning, never
overwritten. A retry against the same plan therefore keeps the already extracted
files and reports them as skipped.

### Modes

- `extract` writes the entries and reports files, bytes and skipped entries.
- `test` reads every entry and writes nothing. Native ZIP is checked against the
  stored CRC-32; TAR.GZ also relies on the gzip CRC/trailer; 7z, RAR, AES ZIP and
  split volumes use `7z t`. A corrupt entry yields
  `EXTRACT_INTEGRITY_FAILED` (unclassified: retrying the same archive cannot
  help).

### Zip-slip proof

Every entry name is normalised (backslashes to slashes, leading `./` removed),
then rejected when it is:

- absolute (`/...`), a drive path (`C:...`) or UNC (`//server/...`);
- a path with a `..` segment, including `..\evil.txt` and `dir/../../evil.txt`;
- a Windows alternate data stream or any segment containing `:`;
- empty, `.` or a name containing a NUL byte.

The resolved path is joined to the destination and re-checked with
`filepath.Rel`, so the guard is not just a string prefix test. Symlink targets
are validated by the same rule against the entry's own directory: absolute or
escaping targets are refused, and the link is only created when the option is
on.

The tests craft real archives (`../`, `/absolute`, `C:\`, `..\`, `a.txt:stream`)
and assert nothing is written next to the archive or the destination.

### Zip-bomb guard

| Guard | Warning | Hard stop |
| --- | --- | --- |
| Entry count | — | 100,000 |
| Uncompressed total | above 5 GB | 20 GB |
| Per-entry expansion ratio | above 100× | above 500× |
| Whole-archive expansion ratio | above 100× | above 500× |

The hard limits are checked in the plan and again before writing, and the copy
loop stops at the declared size, so a header that lies about its size cannot
fill the disk. A 1 MB zero-filled ZIP entry expands about 1000× and is refused
by the default ratio cap; the test builds exactly that archive.

### Refused entries

- Symbolic link entries are refused by default. `extractSymlinks` creates only
  relative links that stay inside the destination, and only where the OS allows
  (`os.Symlink` failures are reported as skipped, never as a crash).
- Hardlinks, device files, FIFOs and sockets are never extracted.
- Duplicate entry names are extracted deterministically as `a.txt`, `a-2.txt`,
  with a warning that names both.
- Encrypted archives without a password return `EXTRACT_PASSWORD_REQUIRED`; a
  wrong password returns `EXTRACT_PASSWORD_INVALID` during planning (7-Zip can
  list an AES ZIP without the password, so the plan runs `7z t` to prove it).
  Nothing is extracted with a password that was not proven.

### Engine extraction

7z, RAR and split volumes are extracted into a private staging folder inside the
destination's parent, then relocated through the same name guard and duplicate
policy as the native path. 7-Zip therefore never writes directly into the user's
folder, and every format obeys one extraction contract. The staging folder is
removed on success and failure.

## Password hygiene

Both tools are excluded from remembered options in `internal/tooloptions` and
`frontend/src/app/utils/tool-options.ts`. Passwords are never part of
`effectiveOptions`, result items, progress events, job history or the MCP audit.
`TestArchivePasswordNeverReachesDisk` runs a real encrypted create job and a real
encrypted extract job under a temporary `XDG_CONFIG_HOME`, greps every written
file and every serialized surface for a sentinel, and asserts that at least one
file was written so the test cannot pass vacuously.

The 7-Zip engine receives the password as a process argument; the CLI only reads
a password from its console prompt, never from stdin. The value is transient, is
never stored, and no error message echoes it.

## Verification

Creation is verified by re-opening the produced archive:

- ZIP: entry names, uncompressed sizes and the stored CRC-32 are compared with
  the values measured while writing.
- TAR and TAR.GZ: entry names and sizes are compared, and the CRC-32 of every
  entry is recomputed from the archive and compared with the source measurement.
- Engine formats: `7z t` runs on the produced file; names and sizes are also
  compared from `7z l -slt`.

Extraction is verified per file: the target must exist with the recorded size.
The result reports files, bytes, skipped entries and, when something failed,
which entries failed while naming the files that were written before the
failure.

## Limits and honest claims

- RAR creation and `.001`/`.z01` creation are not offered.
- TAR has no compression level; TAR.GZ uses the standard gzip level.
- Deflate cannot represent a compression ratio above roughly 1030×, so the
  500× hard stop refuses pathological archives that are technically valid.
- ZIP encryption is AES-256 through 7-Zip. ZipCrypto is never produced.
- A single queued folder is archived by contents; several inputs keep their
  names. This is a deliberate naming rule, documented above.
- Planning an encrypted archive proves the password with `7z t`, so the plan
  reads the archive once before extraction starts. This is what keeps a wrong
  password from becoming a destination folder full of nothing.
