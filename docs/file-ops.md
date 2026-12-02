# Phase 1 file operations

Phase 1 adds the everyday file operations that were still missing from the
workbench: checksums, PDF → images, batch resize, batch rename, GIF/contact
sheet export and a privacy receipt. They share one domain (`tool.files.*` for
path-level work) and the same spine as every other tool:

- a manifest that declares its runtime dependencies;
- a plan the UI shows before anything runs (`Validate` delegates to `Plan`);
- collision-safe outputs resolved through `internal/outputplan`, never an
  overwrite and never an in-place edit of an input;
- typed error codes with a per-item result, so one broken file never fails the
  whole batch;
- verification in `internal/verify` that proves the output was produced, not
  just that a file exists;
- hard limits stated in the plan, not discovered mid-run.

Each section below documents one tool. The order matches
`odd/tasks/phase1-file-ops.md`.

## Checksums

`tool.files.checksum` writes and verifies digest sidecars. Every digest it
reports was measured, and the verifier recomputes it from the file itself.

### Algorithms

| Algorithm | Id | Notes |
| --- | --- | --- |
| SHA-256 | `sha256` | Default. Use it unless a legacy list forces otherwise. |
| SHA-1 | `sha1` | Legacy compatibility only. |
| MD5 | `md5` | Legacy compatibility only. |

The page sends one algorithm per job. The backend also accepts a list
(`options.algorithms`), and writing sidecars then produces one sidecar per
algorithm per input; digest-only runs (`writeSidecar: false`) accept a single
algorithm because each result item reports one digest.

### Sidecar naming

A sidecar is written next to its input (or in the chosen output folder) and is
named after the file stem plus the algorithm:

| Input | Sidecar |
| --- | --- |
| `report.txt` | `report.sha256` |
| `archive.tar.gz` | `archive.tar.sha1` |
| `.bashrc` | `.bashrc.sha256` |

Existing names are never overwritten: a collision becomes `report-2.sha256`,
and the plan warns about the adjustment before the job runs.
Turning "write a sidecar" off keeps the digests in the result card only.

### Sidecar grammar

The writer emits the GNU coreutils format, the same one `sha256sum` produces:

```
<hex digest>  <file name>
```

The reader accepts every common variant:

| Form | Example | Notes |
| --- | --- | --- |
| GNU text | `ba7816bf…  report.txt` | Two spaces between digest and name. |
| GNU binary | `ba7816bf… *report.txt` | The `*` marker is accepted and ignored. |
| BSD | `SHA256 (report.txt) = ba7816bf…` | As printed by `shasum` and BSD `sha256`. |
| Escaped name | `\ba7816bf…  with\\backslash.txt` | A leading `\` marks a GNU-escaped name. |

Empty lines and `#` comments are ignored. Any other unrecognized line is
ignored with a warning instead of aborting the read, so a checksum file with
one bad line still verifies every file it lists. The digest must be valid
hexadecimal and match the algorithm's length; anything else is a malformed
sidecar, reported as its own typed error.

Names are matched by base name first and then by the cleaned path, exactly and
case-sensitively, the same rule `sha256sum -c` applies.

### Interop

The sidecar names the file by its base name, so run the check from the folder
that holds both files:

```bash
sha256sum -c report.sha256      # GNU coreutils
shasum -a 256 -c report.sha256  # macOS / BSD
md5sum -c report.md5
```

A checksum list that covers many files at once (`SHA256SUMS`, the layout used
by our own releases) can be verified in place: switch to **Verify** and choose
the file. Every queued input is looked up in that list.

### Verify mode

Verify mode reads `<stem>.<algorithm>` next to each file, or one explicit
checksum file, recomputes every digest and compares it. Nothing is written.

| Situation | Error code |
| --- | --- |
| The file does not match the expected digest | `CHECKSUM_MISMATCH` (per item, carries both digests) |
| No sidecar exists for the file | `CHECKSUM_SIDECAR_MISSING` |
| The sidecar exists but cannot be parsed | `CHECKSUM_SIDECAR_INVALID` |
| The sidecar is valid but does not list this file | `CHECKSUM_SIDECAR_ENTRY_MISSING` |
| The file cannot be read | `CHECKSUM_READ_FAILED` |

A batch reports every file independently: the mismatching file fails, the rest
still verify, and the job status is `partial_success`.

### Limits

- At most **100 files** per job. The cap is enforced in the plan and shown in
  the page before running.
- Directories are refused (the plan fails with `CHECKSUM_INPUT_IS_DIRECTORY`);
  a checksum job only hashes regular files.
- Empty files are hashed and reported with a plan warning: the digest of an
  empty file is a real, useful answer.
- Files are streamed in 4 MB chunks and never loaded into memory, so a
  multi-gigabyte file costs the same as a small one.
- Sidecar files larger than 8 MB are rejected as malformed.

### Verification

The result card shows the digest the verifier measured, not the value the
writer computed. In generate mode the tool writes the sidecar, reads it back and
asks `internal/verify` to recompute the file's digest before reporting success;
in verify mode the verifier recomputes it and the check decides pass or
mismatch. Verification is the reason a checksum tool's output can be trusted.

### MCP

`tool.files.*` is deliberately invisible to the MCP server in this phase. The
allowlist in `internal/mcp/tools.go` is prefix-based, and the same domain will
host batch rename, which moves existing files; widening the prefix would expose
a destructive operation without a per-tool decision.

## PDF → images

`tool.pdf.to_images` renders the selected pages of a PDF as PNG or JPEG images.
Every page becomes its own file, and the batch never stops because one input is
broken.

### Renderer and flags

Rendering uses poppler's `pdftoppm` (the Splash renderer) one page per process:
`-f N -l N -singlefile -cropbox -r <dpi> -png` (or `-jpeg -jpegopt quality=<q>`)
and `-gray` for grayscale. A per-page process keeps peak memory at one decoded
page instead of a whole document, gives every planned file an exact name, and
lets cancellation kill only the page that is running. Inputs run two at a time;
the pages inside one input run sequentially. `pdftocairo` was evaluated as an
alternative: it is faster on text-heavy documents and can emit a transparent
background, but Splash is the renderer the poppler tools use by default, handles
`-cropbox` and RGB JPEG predictably, and transparency is applied in-process
instead (see below).

### Page box, rotation and naming

Exports follow the **crop box**, the rectangle a PDF viewer shows; the media box
can include bleed, printer marks or content the author clipped away. A page with
`/Rotate 90` or `/Rotate 270` reports its visual width and height, so a 100×200
point page rotated 90° exports as 200×100 points.

Files are named `<stem>_page-<page>.<png|jpg>`, zero-padded to the width of the
document page count (`report_page-01` … `report_page-10`). Padding follows the
document, not the selection, so exporting one page and exporting every page use
the same file name. Existing names are never overwritten; a collision becomes
`report_page-01-2.png` and the plan says so.

### DPI and size

Pixel size grows quadratically with DPI: doubling the resolution quadruples the
pixel count. The table shows an A4 page (595.28 × 841.89 pt); poppler rounds each
axis up.

| DPI | Pixels per A4 page | Megapixels | Decoded RGBA memory |
| --- | --- | --- | --- |
| 72 | 596 × 842 | 0.5 MP | ≈ 2 MB |
| 150 | 1241 × 1754 | 2.2 MP | ≈ 9 MB |
| 300 | 2481 × 3508 | 8.7 MP | ≈ 35 MB |
| 600 | 4961 × 7016 | 34.8 MP | ≈ 139 MB |

PNG files are lossless and larger; JPEG stays much smaller at the cost of
quality (`quality` 1–100, default 85, JPEG only). The plan estimates the decoded
size of an input as `pixels × 4 bytes` and warns above **1 GiB** per input, so a
long run is never a surprise.

### Limits and errors

- **500 pages per input.** A larger selection fails the plan with
  `PDF_TO_IMAGES_PAGE_LIMIT`; select a smaller range.
- **72–600 DPI.** A value outside the range fails the plan with
  `PDF_TO_IMAGES_DPI_INVALID`; the page only offers 72/150/300/600.
- A PDF that needs a password fails the plan with the canonical
  `PDF_PROTECTED_INPUT`, so poppler never waits for input. Permissions-only
  encryption (an owner password with an empty user password) opens and renders.
- A corrupt PDF is planned as a placeholder with a warning and reported as its
  own failed item, so the readable inputs in the same batch still produce their
  images. The aggregate error carries `pagesRendered` and `pagesPlanned` as the
  advisory page-count parity check.

### Verification

Every page is checked before it is published: the image must decode, must not be
empty, and its pixel size must equal `page box × dpi / 72` within one pixel. The
image is rendered into a temp directory beside its destination and renamed into
place only after that check, so a failed or cancelled page never leaves a partial
file. The shared verifier then reads every output again (`image_dimensions`).

### Transparency

`transparent` is PNG-only and maps to alpha 0 for exactly-white pixels: the
Splash background is flat white, so unpainted areas become transparent.
Content that was antialiased against white keeps a light fringe, and the setting
costs an extra decode/encode pass per page. JPEG output is always RGB, so
DeviceCMYK documents are converted by poppler and never come out inverted.

## Resize

`tool.image.resize` scales images to a longest-edge preset, a percentage or an
exact box, in single or batch mode. It uses the same libvips (bimg) pipeline as
the other image tools, so no new engine or binary is involved.

### Modes

| Mode | Input | Result |
| --- | --- | --- |
| Longest edge | 1920 / 1280 / 800 / 400 or any value 16–20000 | The longer side becomes that size; the other side keeps the aspect ratio. |
| Percent | 1–400 (default 50) | Both sides scale by that percentage, rounded to whole pixels. |
| Exact | width × height, 1–20000 each | `contain` fits the image inside the box, `cover` fills and centre-crops it, `stretch` forces the box. |

Exact `contain` reports the size the image actually gets (a 1000×333 image in a
500×500 box becomes 500×167), while `cover` and `stretch` always produce the
exact box. The page also offers two exact-size shortcuts for the sizes that
cover most sharing needs: 1080×1080 (square post) and 1200×630 (link preview /
Open Graph).

### Never upscale silently

`allowUpscale` defaults to false. When an image is already at or below the
target, the plan warns and the item is **copied through without resampling**:
the same bytes are written when the format is unchanged, so there is no quality
loss and no re-encode. A requested format change still converts the image, but
at its original size. Turning `allowUpscale` on lifts the guard and the plan
warns that the output is enlarged.

### Format and metadata

`format` keeps the source format by default; PNG, JPEG and WebP are explicit
choices. JPEG stays `.jpg`. `quality` (1–100, default 82) applies to JPEG and
WebP; PNG ignores it and the plan says so when a non-default quality was sent.
`metadata` defaults to `strip`, which removes EXIF/GPS/XMP from re-encoded
files; `preserve` keeps what libvips can carry. Two honest limitations follow
from the encoder:

- A copied-through image keeps its metadata even when stripping is requested:
  the file is not re-encoded.
- An EXIF-rotated JPEG is autorotated by libvips before resizing, and that path
  re-reads the buffer without its orientation tag. Other rotated formats keep
  the tag, which some viewers then apply again; strip metadata (the default) to
  avoid it.

### Limits and failures

- **500 images per job.** The cap fails the plan.
- **20000 px per side and 100 megapixels per output.** The check runs on the
  planned output; a larger source is allowed because libvips streams it.
- An image that cannot be read is planned as a placeholder (no output path, a
  warning) and reported as a failed item, so the rest of the batch still runs.
- Animated GIFs are resized from their first frame, with an explicit plan
  warning; the output is a static GIF (or the chosen format).
- Outputs are named `<stem>_resized.<ext>` and resolved through `outputplan`, so
  an existing file is never overwritten.

### Verification

After writing, the tool reads the file back and proves its pixel size equals the
planned size within one pixel (a copied original is compared after applying its
EXIF orientation). The shared verifier then decodes every output again
(`image_dimensions`). A planned resize that produces a different size fails with
`IMAGE_RESIZE_VERIFY_FAILED` instead of being reported as a success.

### Research notes

libvips recommends `vips_thumbnail` for downscaling because it combines load and
resize and enables shrink-on-load. bimg (the Go bridge already in the project)
does not bind `vips_thumbnail`; its `Process` call performs the same
shrink-on-load for JPEG and WebP when the reduction factor is at least two
(libjpeg DCT scaling and WebP scaled decode), and libvips' bicubic resampler
handles the residual. The tool therefore computes every target size and calls
`Process` once per image: no new dependency, shrink-on-load where libvips offers
it, and an output size the plan already promised. PowerToys' Fill / Fit /
Stretch vocabulary maps to `cover` / `contain` / `stretch`, and the 500-input,
20000 px and 100 MP caps bound the worst case.

## Batch rename

`tool.files.rename` renames files **in place** from a template. It is the only
tool that edits an input path, so the whole design is built around a preview
that the server re-validates before a single file moves.

### Tokens

| Token | Value | Fallback |
| --- | --- | --- |
| `{name}` | Original file name without the extension | — |
| `{ext}` | Original extension **including the dot** (`.jpg`); empty when there is none | — |
| `{counter}` | `start + index × step`, zero-padded to `pad` digits | — |
| `{date}` | File modification date, `YYYY-MM-DD` | — |
| `{time}` | File modification time, `HH-MM-SS` | — |
| `{exifDate}` | EXIF capture date, `YYYY-MM-DD` | Modification date + a per-item warning |
| `{exifModel}` | EXIF camera model, cleaned for a file name | Empty + a per-item warning |
| `{width}` | Image width in pixels | `0` + a per-item warning |
| `{height}` | Image height in pixels | `0` + a per-item warning |
| `{hash8}` | First 8 hex characters of the SHA-256 digest | The item fails if the file cannot be read |

`{ext}` keeps the dot on purpose: `{name}{ext}` rebuilds the original name.
Literal text stays as typed. An unknown token, an unclosed brace or a rendered
name that cannot be a file name is a plan error with the byte position, and no
file is touched.

Options: `template` (required), `start` (default 1), `step` (default 1), `pad`
(default 3, max 12), `case` (`keep`, `lower`, `upper`), `normalize` (`NFC`
default, `NFD`, `none`) and `scope` (`files` only in this phase).

### Safety rules

- **One folder.** Every input must live in the same directory; rename never
  moves a file to another folder.
- **Never overwrite.** A target that already exists is a plan collision. Target
  names are compared case-insensitively and NFC-normalized, so a folder later
  opened on Windows or macOS cannot collide.
- **Bounded names.** Empty names, path separators, `..`, control characters,
  trailing dots or spaces, names longer than 255 bytes and the reserved Windows
  device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1–9`, `LPT1–9`) are refused with
  a typed code.
- **Duplicates are errors.** Two inputs that render the same name, or the same
  file added twice, fail the plan.
- **No-op is a warning.** A file whose rendered name equals its current name is
  skipped and reported as `changed: false`; it never becomes a planned output.
- **Two-phase moves.** A permutation (`a → b` and `b → a`) and a case-only or
  normalization-only rename pass through a temporary name in the same folder.
  Cancellation is only observed while no file is parked, and every failure path
  returns a parked file to its name.
- **Confirmed plan.** `Plan` returns the full old → new mapping plus a SHA-256
  hash of the directory, options and file fingerprints. `ExecutePlan` refuses
  an empty or mismatched `confirmPlan`, and each file is re-checked against its
  planned size and modification time before it moves.
- **Partial success.** A failed item is reported and the rest of the batch still
  renames; the successful files keep their new names.

### Undo contract

A successful job records a `rename` history entry with each old → new pair and
the fingerprint of the new file. Undo from Settings → Trash and history renames
the files back **in place**; it never moves them to the trash. Undo is
all-or-nothing: it verifies every fingerprint and every original name first,
then parks the current names at temporary names and renames them back. If any
file changed since the rename, or an original name was reused, the whole undo is
refused and the response names the files that blocked it. Restore (from trash)
does not apply to rename entries; there is nothing in the trash to restore.

### Verification

The tool renames the file and then runs the `renamed` check in
`internal/verify`: the new name exists with the recorded size and modification
time, and the old name is gone (a case-insensitive filesystem alias counts as
gone). A failure rolls the file back when its old name is free and reports
`RENAME_VERIFY_FAILED`; a successful rename is never reported as a failure.

### MCP

`tool.files.*` is outside the current MCP prefix allowlist. Batch rename is
deliberately invisible to MCP in this phase because it is destructive; widening
the allowlist is a separate decision.

## GIF export

`tool.video.gif` turns one clip into an animated GIF. GIF has no inter-frame
codec, so it is always a re-encode; the plan says so and the UI never implies a
lossless or stream-copied result.

### Filter chain

```
fps=<fps>,scale=<width>:-2:flags=lanczos,split[s0][s1];
[s0]palettegen=max_colors=256:stats_mode=diff[p];
[s1][p]paletteuse=dither=<sierra2_4a|bayer|none>:diff_mode=rectangle
```

- `fps` runs before the palette so the palette is built from the frames that
  actually ship. `scale=width:-2` keeps the aspect ratio and rounds the height
  to an even number.
- `split` feeds the same scaled stream to `palettegen` and `paletteuse` in one
  ffmpeg process: the canonical single-command two-pass palette pipeline.
- `stats_mode=diff` weights the palette toward moving pixels, which is the
  right default for clips with a static background. `diff_mode=rectangle`
  restricts dithering to changed areas, reducing size without touching static
  regions.
- `sierra2_4a` is the default dither: error diffusion keeps gradients smooth.
  `bayer` is a fixed pattern that compresses better; `none` is best for flat
  art. `max_colors=256` (with ffmpeg's default transparency reservation, 255
  visible colours) is the GIF limit.

The alternative two-process recipe (write a palette PNG, then encode) was
rejected: it needs a temporary palette file and two ffmpeg runs, and the
single-graph form produces the same palette from the same frames.

### Limits and size

- 120 s hard cap; >30 s adds a plan warning with an estimated size.
- `fps` 5–30 and `width` 160–1280; out-of-range values are plan errors, not
  silent clamps.
- The estimate assumes a dithered GIF (`0.12` bytes per pixel per frame, about
  one eighth of raw RGB). Real size depends on motion and colours; the warning
  is guidance, not a promise.
- Output is `<stem>_clip.gif` next to the input (or in `outputDir`) through
  `outputplan`; an existing file is never overwritten.

### Why not gifski?

gifski's per-frame palettes and temporal dithering usually beat ffmpeg's
palette per byte on gradients, but it is a new managed binary and this phase
forbids new dependencies. ffmpeg's palette chain is already installed, runs
faster, and is good enough for short clips; users who need gifski-grade output
can still export an MP4/WebM with Video Convert (smaller for the same quality,
though not universally embeddable like GIF).

### Verification

The written file is read back: the width must equal the plan, the height must
match the aspect-ratio height within one pixel (ffmpeg rounds to even), and the
shared verifier adds `image_dimensions`. The duration is compared with the
planned clip length within one frame period plus 0.1 s as an advisory warning;
container timing is not treated as a guarantee.

## Contact sheet

`tool.video.contact_sheet` samples frames from one video and tiles them into a
single JPEG or PNG.

### Filter chain

```
fps=<rate>,scale=<thumbWidth>:<thumbHeight>:flags=lanczos,tile=<cols>x<rows>
```

plus `-frames:v 1`. The explicit thumbnail height is computed from the source
aspect ratio and rounded once, so the sheet dimensions are honest instead of
depending on ffmpeg's `-1`/`-2` rounding. `tile` fills missing cells with black,
and `-frames:v 1` guarantees a single image: without it, a long clip produces a
second page.

Sampling:

- Even sampling (the default) uses `rate = rows×cols / duration`, so the grid
  covers the whole clip.
- An explicit interval uses `rate = 1 / interval`. If the clip is shorter than
  `interval × tiles`, only the first cells fill and the plan warns with the
  sample count.

### Even sampling vs scene detection

`select='gt(scene,…)'` and the `thumbnail` filter pick visually interesting
frames, but their output count depends on the footage; a short event can be
missed entirely, and a scene-heavy clip can overflow the grid. A contact sheet
is a predictable overview, so v1 samples evenly and documents that choice.
Scene detection is a possible future mode, not a replacement.

### Limits and labels

- `rows` and `cols` are each 1–8; the sheet holds at most 64 tiles.
- `thumbWidth` 80–1280; `format` is JPEG (quality 1–100) or PNG (quality
  ignored with a plan warning).
- Output is `<stem>_contact.jpg` or `.png` next to the input (or in
  `outputDir`) through `outputplan`.
- **No timestamp labels in v1.** ffmpeg's `drawtext` needs a font file and a
  font dependency; shipping a broken label was worse than omitting it. The
  limitation is stated in the page and the plan warnings.

### Verification

The sheet must be a readable image (a decode failure fails the item), and the
planned `cols×thumbWidth` by `rows×thumbHeight` dimensions are compared as an
advisory check because encoders may round; a mismatch is a warning on the item.

### MCP

`tool.video.*` is already inside the MCP allowlist, so both tools are visible to
MCP automatically. They are non-destructive (new files only, no input edits), so
that exposure is intended; the allowlist is not changed.

### Research summary

- `palettegen`/`paletteuse` in one graph with `stats_mode=diff` and a
  content-appropriate dither is the 2025 consensus recipe; `sierra2_4a` is the
  safe default, `bayer` trades smoothness for size, `none` suits flat art.
- `scale=…:-2:flags=lanczos` is the recommended downscale before the palette:
  Lanczos is consistently better than the bilinear default, and `-2` avoids
  odd heights.
- `tile` needs a fixed frame count and `-frames:v 1`; too few frames leave black
  cells, too many start a second sheet.
- Even `fps` sampling beats `thumbnail`/scene detection for a predictable
  contact sheet; scene detection is better for "find the interesting moment".
- gifski generally wins on quality per byte but is not in the toolchain; GIF
  remains the portable choice, and Video Convert covers MP4/WebM when size
  matters more than embeddability.
