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
