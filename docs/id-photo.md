# ID photo recipe

`recipe.id_photo` turns one portrait into a digital ID photo at 300 DPI for a
document preset, plus a 10 × 15 cm print sheet with as many copies as fit. It
reuses the existing local face detection and background removal engines; nothing
is uploaded.

> **Guidance, not a guarantee of acceptance by the issuing authority.** Every
> authority can reject a photo for reasons a geometry tool cannot check:
> expression, lighting, shadows, glasses, head cover, recency, paper or print
> quality. Always confirm the current rules with the office that will receive the
> photo, and print the sheet at 100% (actual size), never "fit to page".

## Pipeline

1. Probe the source and decode it with its EXIF orientation applied.
2. Detect faces with the pinned YuNet model (the same pass the Anonymize tool
   uses) and keep the largest face. A second face is accepted only when it is
   clearly smaller (< 25% of the subject's box area), because a bystander would
   make the photo ambiguous; otherwise the run is refused.
3. Compute the crop that places the expanded face box (the head estimate) at the
   preset head ratio and the eye line at the preset fraction from the top.
4. Crop, remove/replace the background with the chosen plain color, and resize to
   the exact preset pixels at 300 DPI.
5. Encode the digital photo as `<stem>_id.jpg` and compose
   `<stem>_sheet.jpg` (plus `<stem>_sheet-2.jpg`, … when the copies need more
   sheets) with cut guides around every tile.
6. Verify the pixel size of every output and record the files for undo.

The scan is local. Detection and background replacement need the managed ONNX
packs from Settings → Install / repair; a missing pack is a typed runtime
dependency error, not a silent skip.

## Document presets

Pixel sizes are the physical size converted at exactly 300 DPI.

| Preset | Document | Size | Pixels at 300 DPI | Head height | Eye line (from top) | Background | Source |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `ar` | Argentina DNI | 40 × 40 mm | 472 × 472 | 70–80% (30 mm used; RENAPER does not publish a ratio) | 45% | Plain white, matte or semi-matte | [RENAPER Resolución 169/2011, art. 1 (updated)](https://www.argentina.gob.ar/normativa/nacional/norma-178525/actualizacion); head ratio taken from [ICAO TR Portrait Quality v1.0](https://www.icao.int/sites/default/files/TRIP/Publications/TR-Portrait-Quality-v1.0.pdf) |
| `eu` | EU / Schengen | 35 × 45 mm | 413 × 531 | 32–36 mm (71–80%; 75% used) | 45% | Plain, uniformly lit, light background; white or light gray preferred | [Czech MFA Schengen photo requirements](https://mzv.gov.cz/telaviv/en/visa_and_consular_services/visas/schengen_visas/requirements_for_schengen_visa.mobi) (35 × 45 mm, eyes-to-chin ≥ 13 mm); [European Commission ICAO photo guidelines](https://home-affairs.ec.europa.eu/document/download/5bb16566-c8c2-4afb-b038-530f488cb72a_en) (face 70–80%) |
| `us` | United States passport / visa | 2 × 2 in (50.8 × 50.8 mm) | 600 × 600 | 1–1⅜ in (25–35 mm; 50–69%); 60% used | 37.5% | Plain white or off-white | [U.S. Department of State, photo composition template](https://travel.state.gov/content/travel/en/us-visas/visa-information-resources/photos/photo-composition-template.html) (2 × 2 in, head 1–1⅜ in, eyes 1⅛–1⅜ in from the bottom) |

Notes:

- The AR preset uses the official RENAPER size and background. RENAPER captures
  the DNI photo at the office and publishes no crown-to-chin ratio for the 4 × 4
  cm print, so the ratio and eye line are the ICAO guidance values and are marked
  as guidance, not an AR rule.
- The EU rules are harmonized around ICAO Doc 9303. Some consulates add stricter
  local rules (for example a minimum eyes-to-chin distance); the preset targets
  the middle of the published bands.
- Light gray and light blue are selectable for every preset, but AR and US expect
  white. The plan warns when the chosen background is weaker than the preset
  expects.
- The JPEGs carry pixel dimensions, not physical DPI metadata. Printing the
  sheet at 100% at 300 DPI is what produces the documented millimetres.

## Print sheet

The sheet is exactly 10 × 15 cm at 300 DPI: **1181 × 1772 px**. Photos are never
scaled down to fit; extra copies add another sheet named
`<stem>_sheet-2.jpg`, `<stem>_sheet-3.jpg`, and so on.

| Preset | Grid on one sheet | Photos per sheet | Sheets for 6 copies | Sheets for 12 copies |
| --- | --- | --- | --- | --- |
| `ar` (40 × 40 mm) | 2 × 3 | 6 | 1 | 2 |
| `eu` (35 × 45 mm) | 2 × 3 | 6 | 1 | 2 |
| `us` (2 × 2 in) | 1 × 2 | 2 | 3 | 6 |

Each photo has a one-pixel gray cut guide offset 5 px into the gap, so trimming
never cuts into the photo. The guide is a helper, not a guarantee that a print
lab will trim to the same line.

## Options

| Option | Values | Default | Meaning |
| --- | --- | --- | --- |
| `preset` | `ar`, `eu`, `us` | `eu` | Document geometry from the table above. |
| `background` | `white`, `light-gray`, `light-blue` | `white` | Plain color composited behind the subject. |
| `copies` | 1–12 | 6 | Photos tiled on the sheets. |
| `sheet` | `10x15` | `10x15` | 10 × 15 cm at 300 DPI. |
| `expand` | 0–50 (%) | 20 | Extra room around the detected face so the crown and chin are not clipped. The UI stores it as a percentage; the crop math uses the equivalent 0–0.5 fraction. |

`expand` is the only knob that approximates the head: the face detector returns a
box around the visible face, not the crown and chin. The expanded box is the head
estimate, and the eye line is placed using an estimate of where the eyes sit
inside that box. A portrait with an unusual head shape or a lot of hair can still
need manual adjustment.

## Refusals

| Detail code | When |
| --- | --- |
| `RECIPE_ID_PHOTO_NO_FACE` | No face was detected. |
| `RECIPE_ID_PHOTO_MULTIPLE_FACES` | A second face is at least 25% of the largest face's area. |
| `RECIPE_ID_PHOTO_RESOLUTION_TOO_LOW` | The face is too small to fill the preset at 300 DPI without upscaling. |
| `RECIPE_ID_PHOTO_FRAMING` | The crop would extend past the source; leave more room around the head and shoulders. |
| `RECIPE_ID_PHOTO_UNSUPPORTED_FORMAT` | The source is not JPG, PNG, WebP or TIFF. |
| `RECIPE_ID_PHOTO_BACKGROUND_FAILED` | The background pass produced no readable PNG or changed the image size. |
| `RECIPE_ID_PHOTO_WRITE_FAILED` | An output could not be written. |
| `RECIPE_OUTPUT_EXISTS` | A planned output appeared after planning; the recipe never overwrites. |

Detection and the face-size check run when the job starts, so the plan stays
cheap; the plan warns when the source is already smaller than the preset at
300 DPI.

## Verification

The run verifies that `<stem>_id.jpg` is exactly the preset pixel size and every
sheet is exactly 1181 × 1772 px, and records the outputs for undo. The recipe
never claims that an authority will accept the photo.

## Tests

- Unit tests cover the crop math (head ratio, eye line, centering), the sheet
  grid and page count, the cut guides, the exact preset pixel sizes, option
  validation and every typed refusal. Detection and background removal are
  injected stubs, so no ONNX model or photo of a person is needed.
- `TestIDPhotoModelFixture` is opt-in: set `FILEFORGE_FACE_FIXTURE` to a portrait
  you own to exercise the real managed packs. It skips with a reason when the
  fixture or either pack is missing. No photo of a person ships with the
  repository.
