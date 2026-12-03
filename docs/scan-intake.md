# Scanned-document intake

FileForge turns a folder of scans into searchable PDFs with an automation
template, without scanner drivers. This document describes the recipe, the
template, the deliberate non-goal and the rename that stays deferred.

## The `recipe.scan_to_pdf` recipe

One or more scanned images become one searchable PDF:

1. `pdf.images` places every input on its own page at the chosen page size.
2. `pdf.ocr` rasterizes the intermediate PDF and adds a local text layer with
   `pdftoppm` + `tesseract`.
3. Verification checks that the finished PDF has exactly one page per source
   image.

Options:

| Option | Values | Default |
| --- | --- | --- |
| `pageSize` | `a4`, `letter`, `a5` | `a4` |
| `orientation` | `auto`, `portrait`, `landscape` | `auto` |
| `language` | any installed tesseract language | installed default |

`auto` orientation uses the wider side of the first image; an unreadable size
falls back to portrait. `language` is empty by default, which lets the OCR tool
pick the recommended installed language. The output folder is the recipe
request's output folder, so it defaults to the first image's folder.

Output is `<first-stem>_scan.pdf`, collision-safe (`-2`, `-3`, …). The source
images are never modified or deleted. The intermediate PDF lives in the recipe
workspace and is removed after the run.

Typed errors:

| Condition | Error |
| --- | --- |
| No images selected | `RECIPE_INVALID_INPUT` |
| Unsupported extension | `RECIPE_SCAN_UNSUPPORTED_IMAGE` (`UNSUPPORTED_FORMAT`) |
| Missing or unreadable image | `RECIPE_INPUT_MISSING` / `RECIPE_INVALID_INPUT` |
| Missing `tesseract`, `pdftoppm` or language data | `RUNTIME_DEP_MISSING` (`RECIPE_OCR_RUNTIME_UNAVAILABLE`) |
| Page count mismatch after the run | `partial_success` with a failed `scan_page_count` check |

The recipe accepts `png`, `jpg`, `jpeg`, `tif` and `tiff`, the formats a flatbed
scanner and a phone scanner typically produce.

## The "Scanned documents" automation template

`internal/automation/templates.go` holds a small catalog. The first entry is
`scanned-documents`; installing it creates two disabled recipe rules in the
folder the user chooses:

| Rule | Extensions | Recipe | Destination |
| --- | --- | --- | --- |
| Scanned images | `png`, `jpg`, `jpeg`, `tif`, `tiff` | `recipe.scan_to_pdf` | `<watchDir>/scanned` |
| Scanned PDFs | `pdf` | `recipe.clean_scan` | `<watchDir>/scanned` |

Both rules keep the source (`DeleteSource=false`) and do not include
subfolders. The `scanned` subfolder is created at install time and is excluded
from the watcher, so a rule never processes its own output. Rules are installed
disabled, stay editable and deletable, and can be enabled from the Automations
page.

Install behaviour:

- The chosen folder must exist and be writable; otherwise the install is refused
  with `AUTOMATION_TEMPLATE_FOLDER_MISSING`,
  `AUTOMATION_TEMPLATE_FOLDER_NOT_DIRECTORY` or
  `AUTOMATION_TEMPLATE_FOLDER_NOT_WRITABLE`.
- Rule names are unique. Installing the template twice yields `Scanned images
  (2)` and `Scanned PDFs (2)` instead of duplicates.
- Preview resolves the same rules and folders without creating the rules or the
  output folder; the folder is still probed for writability. Install validates
  every rule before saving and removes the rules it created if a later save
  fails.
- A missing `tesseract` (or `pdftoppm`) does not block the install. The rules are
  installed disabled with a warning, and enabling them is refused with
  `AUTOMATION_DEPENDENCY_MISSING` until the tool is installed. The same check
  covers `recipe.clean_scan`, because both recipes run the local OCR pipeline.

## Non-goal: scanner drivers

WIA (Windows), SANE (Linux) and TWAIN are deliberately out of scope. Each is a
platform-specific driver stack with its own device discovery, permission model
and UI, and supporting them properly would be a product of its own. The template
covers the scanner workflow where the operating system already writes scans to a
folder, which is how most bundled scanner utilities work. A future driver bridge
would be a separate integration, not a change to this recipe.

## Deferred: rename from OCR text

The original idea was to rename each result to `YYYY-MM-DD_<first words>` using
the recognized text. That is deferred, not forgotten:

- An automation rule has exactly one action: run a recipe or organize files.
- Actions do not chain, and a recipe cannot run a second action after its own
  steps finish.
- Renaming from OCR text after `recipe.scan_to_pdf` would therefore need a new
  action type (or a post-action hook) plus its own naming, collision and undo
  model.

Until that exists, the searchable PDF keeps its predictable `<stem>_scan.pdf`
name. Adding a "rename from text" action is the change that would unblock the
original behaviour; it is not part of P4-5.

## Verification

- `internal/recipes/scan_to_pdf_test.go` covers the plan, collision-safe naming,
  unsupported and missing inputs, the missing-OCR `RUNTIME_DEP_MISSING` error,
  and a real run that asserts the page count. The run test skips cleanly when the
  local OCR runtime is unavailable.
- `internal/automation/templates_test.go` covers the rule factory fields, the
  catalog, install, second-install suffixes, invalid and read-only folders, the
  missing-OCR warning and the enable-time dependency error.
- `frontend/src/app/components/automations/automations.spec.ts` covers the
  template card, folder selection, review list, install call and error state.
