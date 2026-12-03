# Automation content conditions

Folder rules accept a file by path first: extension, base-name glob and folder
scope. Content conditions narrow that accepted set further, so a rule can wait
for an invoice instead of every PDF.

All conditions are optional and migration-safe. A rule written before they
existed has none of these keys and keeps matching exactly by path.

## Model

`internal/models/automation.go`:

```json
{
  "documentTextContains": ["invoice", "account number"],
  "ocrTextContains": ["paid"],
  "minSizeBytes": 10240,
  "maxSizeBytes": 5242880
}
```

- `documentTextContains`: PDFs only. The text layer is read with `pdftotext`;
  matching is case-insensitive and **every** entry must appear (AND).
- `ocrTextContains`: PDFs and images. It is opt-in by the presence of the
  field. It runs the managed `tesseract` (and `pdftoppm` for PDFs) on at most
  20 pages per file. Same substring semantics.
- `minSizeBytes` / `maxSizeBytes`: optional file size bounds. `0` means unset.

Caps, enforced by the backend at save time and mirrored by the rule editor:

| Cap | Value |
| --- | --- |
| Characters per condition | 2,000 |
| Entries per condition kind | 3 |
| OCR pages per file | 20 |

An empty entry is dropped, duplicates are removed case-insensitively, and a
minimum above the maximum is rejected.

## Evaluation order

The watcher applies the conditions in cost order, after the path filters:

1. Path: extension, name pattern, recursive scope, hidden/temp names, output
   folder exclusion.
2. Size: both bounds, using the file's `stat` size.
3. Document text: `pdftotext` when a document condition exists.
4. OCR: `tesseract` last, because it is the most expensive.

A condition that cannot be evaluated for a file is a **no-match**, not an
error: a PNG with a document condition, a PDF with no text layer, an
unsupported image type, or a command that fails. The file is left alone and no
run is recorded.

## Dependency errors

A missing binary referenced by an active condition is a typed rule error, never
a silent no-match. The detail code is `AUTOMATION_DEPENDENCY_MISSING`, which
maps to the canonical `RUNTIME_DEP_MISSING` family.

- Enabling a rule checks the binaries first and refuses with that typed error.
- If the binary disappears while a rule is already enabled, each arriving file
  records a failed run whose `errorCode` is `AUTOMATION_DEPENDENCY_MISSING`; the
  run history and the live event carry it so the UI does not parse the message.

Required binaries:

- `documentTextContains` → `pdftotext` (poppler-utils).
- `ocrTextContains` → `tesseract`; a rule that can receive PDFs also needs
  `pdftoppm`.

## Preview honesty

The organize preview lists path matches only. It never reads file contents and
never runs `pdftotext` or `tesseract`. When content or size conditions exist,
the preview response sets `contentConditionsDeferred` and the editor says the
conditions are evaluated when the rule runs. The preview never pretends to know
whether a file's text matches.

## Tests

- `internal/automation/content_test.go`: size bounds, document text
  match/no-match, case-insensitivity, AND entries, a non-applicable file type,
  OCR opt-in, the 20-page raster window, typed dependency errors, the watcher
  integration, the run-log error code, preview without content reads, caps, and
  migration of a rule with the fields absent.
- Real fixtures: a text PDF through `gofpdf`, a scanned-style PDF with no text
  layer made from a rasterized page, a PNG with text, and a large file. OCR
  assertions run the real binary and skip with a clear reason when `tesseract`
  or its language data is unavailable.
- `frontend/src/app/components/automations/automations.spec.ts`: the content
  section, chip caps, size errors, the OCR cost warning, the missing-dependency
  state, and the preview note.
