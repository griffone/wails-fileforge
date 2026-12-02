# PDF page furniture and imposition

Two tools finish a document for production without a page editor: **PDF Stamp**
adds numbers and marks, **PDF N-up** imposes pages onto larger sheets. Both run
locally through [pdfcpu](https://pdfcpu.io/) and never send the document
anywhere.

## PDF Stamp

**Home → PDF → Stamp** writes page furniture onto a PDF and writes
`<name>_stamped.pdf` next to the source (or in the chosen folder). The original
file is never modified.

| Mode | Writes |
| --- | --- |
| Page numbers | A template such as `Page %p of %P`; `%p` is the number, `%P` the page count. Text without a token is printed unchanged on every selected page. |
| Bates | `prefix + separator + zero-padded number + separator + suffix`, for example `ABC-000123-XY`. One job keeps the sequence continuous across every input, in queue order. |
| Watermark | Text or a PNG/JPEG placed behind or on top of the content, with rotation, diagonal or a 3×3 repeat. |
| Image stamp | A PNG/JPEG (a drawn signature works) at a normalized position and scale, on top of the page. |

Options: anchor (nine positions), font size 4–144, hex color, opacity 0–1, margin
0–144 points, page range, start number, digit padding 1–12, separator up to 8
characters, rotation -180–180°, image up to 20 MB. The input limit is 2,000
pages per PDF; the page range is validated against the real page count before
anything is written.

### Why one pass

pdfcpu's `AddWatermarksMap` accepts one `*model.Watermark` per page and applies
the whole map in a single read/transform/write pass. The planner builds the
per-page text itself (`%p`, `%P` and the Bates counter), so numbering is exact
without an overlay PDF, per-page rewrites or a temporary document. Page-number
and Bates text use absolute scale 1 so the requested point size is the rendered
point size; a short "12" is not blown up to half the page.

Bates numbering is the one sequential execution path: the executor walks the
planned outputs in order and advances a running counter by the stamped pages of
each file. Retrying a failed subset re-plans it, so it restarts from the
configured start number; re-run the whole job when the sequence must stay
continuous.

### Verification and honesty

The engine verifies:

- the page count did not change;
- every page kept its dimensions (mixed A4/A5/Letter inputs work);
- the extracted page content streams changed.

It does **not** rasterize and OCR the result to claim "the text is present".
The text is written as real PDF text operators, but the honest guarantee is
structural: the page changed, at the requested geometry. A password-protected
input fails with `PDF_PROTECTED_INPUT` before any output is written.

Rotated source pages keep their rotation; pdfcpu draws the stamp in the page's
visual coordinate system, so the mark stays upright on the page as displayed.

### Research notes

- `Watermark.OnTop` selects behind (`watermark`) versus in front (`stamp`).
- The default watermark diagonal is enabled by `model.DiagonalLLToUR`; page
  numbers and Bates clear it and set `UserRotOrDiagonal`, otherwise every mark
  is drawn at the page diagonal angle.
- `Opacity` and `OnTop` must agree across a map; per-page text, anchor, color
  and size may differ.
- Image stamps position with the bottom-left anchor plus point offsets computed
  from each page's real dimensions; the scale is a fraction of the page width.
- The image is limited to PNG/JPEG because pdfcpu decodes it with the Go image
  packages before embedding it.

## PDF N-up

**Home → PDF → N-up** places several pages on one sheet or imposes a folded
booklet, writing `<name>_nup.pdf` next to the source. Inputs are capped at 2,000
pages.

| Option | Values |
| --- | --- |
| Pages per sheet | 2, 4, 6, 8, 9, 16 (booklet: 2, 4, 6, 8) |
| Paper | A4, Letter, A3, A5 |
| Orientation | Portrait or landscape |
| Cut lines | Cell borders for grids; fold/cut guides for booklets |
| Booklet | Reorders pages for a folded signature and pads with blanks |
| Binding | Long or short edge |

The output page count is `ceil(pages / perSheet)` for a grid and
`2 × ceil(pages / (2 × perSheet))` for a booklet: a booklet consumes both sides
of every sheet, so a 5-page 2-up booklet produces 4 output pages (blank padding
included). The UI shows the expected count from the inspected page counts; the
engine re-checks the real count and every output page size before publishing.

### How it is imposed

`api.NUpFile`/`api.BookletFile` receive a `model.NUp` built from
`api.PDFNUpConfig` or `api.PDFBookletConfig` with `papersize:<paper><P|L>`.
Booklet binding maps to `model.LongEdge`/`model.ShortEdge`; the cut-line toggle
drives `Border` for grids and `BookletGuides` for booklets.

A 3-page 2-up booklet on A4 portrait, long-edge binding, is imposed as:

- sheet 1: [blank, page 1]
- sheet 2: [page 3, page 2]

The engine verifies both the page count and the paper dimensions; it does not
rasterize the sheets to claim the content layout is correct.

### Research notes

- `api.NUpValues()` returns 2, 3, 4, 6, 8, 9, 12, 16; this tool exposes the
  subset the UI offers and rejects anything else with `PDF_NUP_PER_SHEET_INVALID`.
- `NUpValuesForBooklets()` is 2, 4, 6, 8; 6-up booklets with top-fold binding
  are rejected by pdfcpu itself, so the engine maps that failure to
  `PDF_NUP_FAILED` after validation.
- `types.ParsePageFormat` accepts the `L`/`P` suffix, so orientation is applied
  by the paper string rather than by rotating the source pages.
- pdfcpu inserts blank pages at the end of a booklet signature automatically;
  no separate padding pass is needed.

## PDF Forms

**Home → PDF → Forms** reads, fills and locks AcroForm fields. The input is
never modified.

| Mode | Writes | pdfcpu call |
| --- | --- | --- |
| List | `<name>_form.json` | `api.FormFields` + `api.ExportFormJSON` |
| Fill | `<name>_filled.pdf` | `api.FillFormFile` (JSON built from validated values) |
| Lock | `<name>_locked.pdf` | `api.LockFormFieldsFile` (empty field list = every field) |

The field table is built from the real field tree. Each row carries the name,
the type (text, checkbox, radio, combo or list), the current value, the options,
the required bit and the read-only bit. pdfcpu's public field list does not
expose the required and read-only `/Ff` bits, so the engine walks the AcroForm
field tree for those two flags. Date fields are reported as text: pdfcpu stores
them as a text field with a format.

Values are keyed by field name. An unknown name fails the plan with
`PDF_FORMS_UNKNOWN_FIELD` and lists the available fields. A value whose type
does not match the field fails with `PDF_FORMS_TYPE_MISMATCH`. Radio and list
values are also checked against the field's options. Filling a form whose
values already match is a success: pdfcpu reports "no form fields affected",
and the engine copies the source instead of failing.

### JSON and CSV

`List` writes pdfcpu's form JSON, and `Fill` accepts the same shape through the
`formData` option. Only the first form in the document is used, mirroring
`api.FillForm`. Unknown keys are rejected.

Batch CSV uses one row per input. The first row is the header:

- a leading `file` (or `input`/`filename`) column matches each row to an input
  by base name or absolute path; any order is accepted;
- without that column, record N applies to input N in request order;
- an empty cell or `-` leaves that field untouched;
- the header names are field names and may not repeat.

Limits: 2,000 pages per PDF and 5,000 fields per PDF. `list` needs a document
with at least one field; `fill` and `lock` need values and fields respectively.

### Verification and honesty

After filling, the engine re-reads the output with pdfcpu and compares every
requested value field by field (text equality, checkbox state, list values).
After locking, it re-reads the output and requires every field to be read-only.
The tool does not rasterize the page or claim that a viewer renders the field
appearance identically.

Locking is not flattening. pdfcpu has no AcroForm flatten
([issue #1321](https://github.com/pdfcpu/pdfcpu/issues/1321)); the fields stay
interactive containers that cannot be edited. Use PDF Flatten for the other
operation.

## PDF Protect

**Home → PDF → Protect** encrypts, removes encryption, or changes the
permission flags. All three go through pdfcpu.

| Mode | Writes | pdfcpu call |
| --- | --- | --- |
| Encrypt | `<name>_protected.pdf` | `api.EncryptFile` with `model.NewAESConfiguration` |
| Decrypt | `<name>_unlocked.pdf` | `api.DecryptFile` with the user password |
| Permissions | `<name>_protected.pdf` | `api.SetPermissionsFile` with the owner password |

Encryption levels are AES-128 and AES-256; AES-256 is the default. Encrypt
requires a user password; the owner password is optional and defaults to the
user password. Decrypt requires the current user password. Changing permissions
requires the current owner password because pdfcpu refuses to rewrite `/P`
without it; the passwords are not changed.

Permissions are four independent flags: print, copy, modify, annotate. Encrypt
defaults to allowing all four (no restriction). The permissions mode requires an
explicit set so a missing object cannot silently deny everything.

### Password hygiene

A password is used for one run and is never persisted:

- the plan's `EffectiveOptions` is built from a fixed allowlist and never
  contains `userPassword` or `ownerPassword`;
- plan, result items, `JobResult`, progress/state events, job history and the
  MCP audit log do not carry the password; the jobs snapshot stores only
  `JobResult`, which has no request or option fields;
- the desktop option memory and the last-request snapshot exclude
  `tool.pdf.protect` (see `nonRememberedTools` in
  `internal/tooloptions/options.go`), so "run again" is unavailable instead of
  keeping a credential;
- error messages name the file and the failure, never the attempted password.

A test runs a real encrypt job through the job engine with a temporary
`XDG_CONFIG_HOME`, records the job in history, appends an MCP audit line, then
greps every file written under the config directory and every serialized
surface for a sentinel password.

### Verification and honesty

The engine verifies that the encrypted output does not open without a password,
that the user password opens it with the same page count, and that the written
permission bits read back with `api.Permissions`. Decrypt verifies the output
opens with no password. Permission changes verify the bits and that the
password requirement survived.

Permissions are advisory PDF flags. A conforming reader should honour them, but
FileForge cannot force a reader or another tool to. The UI says so next to the
checkboxes. A lost password cannot be recovered.

### MCP

The MCP surface has a per-tool allow/deny list (`mcp.json` → `toolGrants`), and
`tool.pdf.protect` is denied by default, so an agent cannot encrypt a document
until the user grants that exact tool from the terminal. A deny entry wins over
an allow entry, and a denied tool is absent from `list_tools`, refused by
`run_job` with `MCP_TOOL_NOT_ALLOWED`, and audited as `denied`. The audit log
records the tool, input count, output directory, status and error code, and
never option values, so nothing password-shaped is logged. See
[docs/mcp.md](mcp.md#per-tool-grants).

## PDF Flatten

**Home → PDF → Flatten** offers the two honest operations PDFs allow here.

| Mode | What it does | Method reported |
| --- | --- | --- |
| Lock fields | `api.LockFormFieldsFile`; every field becomes read-only and stays an interactive container | `lock` |
| Visual flatten | Ghostscript `pdfwrite` with `-dPreserveAnnots=false`; annotation appearances are drawn into the page content and the annotation objects are removed | `ghostscript` |
| Both | Locks the fields first, then runs the Ghostscript pass | `lock+ghostscript` |

### Research and the exact claim

pdfcpu has no AcroForm flatten: issue #1321 answers that the supported
operation is "lock the form between filling and signing", which makes the
fields read-only. Ghostscript's `pdfwrite` documentation says that
`-dPreserveAnnots=false` "will cause all annotations to be inserted into the
page content stream, instead of preserved as annotations", and that Link and
Widget annotations are not preserved as annotations at all.

We verified this empirically on Ghostscript 10.08 with a one-page form and a
sticky-note annotation:

- before: one `/Annots` array, five form widgets and one text annotation;
- after `gs -sDEVICE=pdfwrite -dCompatibilityLevel=1.7 -dNOPAUSE -dQUIET
  -dBATCH -dSAFER -dAutoRotatePages=/None -dPreserveAnnots=false`: zero
  annotation objects, no AcroForm, and `pdftotext` still extracted the field
  values and the page text. Ghostscript drew the appearances as vector content,
  not a raster image.

The shipped claim is therefore: **annotations, including form widget
appearances, are drawn into the page content and the annotation objects are
removed; this is a visual/print flatten, not an Acrobat AcroForm flatten.**
`-dAutoRotatePages=/None` keeps the page orientation stable. `-dPrinted` was
investigated and is not needed for flattening; it controls the page device's
Printed flag, not annotation handling.

The `lock` mode never claims to flatten. If Ghostscript is missing, the
`annotations` and `both` modes fail at plan time with
`PDF_FLATTEN_GHOSTSCRIPT_MISSING` (a dependency error, never a generic
execution failure). The `both` mode on a PDF without form fields behaves like
`annotations`.

### Verification

The engine verifies that the page count and every page dimension are unchanged,
that a visual flatten leaves zero annotation objects, and that the locked fields
reopen as read-only. It reports the method, the annotation count and the field
count in the result details. It does not OCR the output.
