# Image format reach

P2-1 adds the formats modern phones and the web actually use. The manifest
always declares the full static set; a cached runtime probe decides what this
libvips build can really read and write, and the UI and plan follow it.

## Format matrix

| Format | Read | Write | How |
| --- | --- | --- | --- |
| JPEG, PNG, WebP, GIF, TIFF, BMP | Yes | JPEG, PNG, WebP, GIF, TIFF | Always available in the linked libvips |
| AVIF | Probed (libheif + AV1 decoder) | Probed (libheif + AV1 encoder) | `heifload` / `heifsave` with `compression=av1` |
| HEIC / HEIF | Probed (libheif + HEVC decoder) | **Never** | `heifload` only; no HEVC encoder is bundled |
| JXL | No | No | Deferred; bimg v1.1.9 has no JXL type and bimg v2 is an untagged pseudo-version |

Tools touched: `tool.image.convert`, `tool.image.resize`, `tool.image.compress`.
The other image tools keep the original extension list until their own coverage
is verified.

## The probe

`internal/image/format_support.go` answers `ReadHEIF`, `ReadAVIF` and
`WriteAVIF` once behind a `sync.Once`. It is lazy: it never runs from `init()`
before libvips is ready, and a panic inside bimg is contained as "not
supported".

Two bimg v1.1.9 aliases make the raw floats unsafe on their own:

- `IsTypeSupported(bimg.AVIF)` asks for the **HEIF loader**, not an AVIF
  decoder.
- `VipsIsTypeSupportedSave(bimg.AVIF)` asks for the **HEIF saver**, which can be
  true on a build whose libheif has no AV1 encoder.

Both raw answers are therefore only gates. Read support is proven by decoding a
2×2 AVIF sample embedded in `format_support.go`; a HEIF-only build fails that
decode, so `ReadAVIF` stays false instead of optimistic. Write support is proven
by a tiny in-memory AVIF encode; if it fails, `WriteAVIF` is false. This is the
difference between "heifsave exists" and "AVIF works", and it is why a HEIF-only
build cannot be advertised as AVIF-capable.

`Manifest()` never calls the probe. `TestToolManifestsGolden` and
`ListToolsContract` stay deterministic across machines. The probe drives:

- `RuntimeState` — a degraded tool with a reason naming the missing pieces;
- `Plan` — `IMAGE_FORMAT_UNSUPPORTED` with `{format, reason}` before any work;
- the UI — disabled chips and an explanation.

## Options

| Option | Range | Default | Applies to |
| --- | --- | --- | --- |
| `avifQuality` | 1–100 (the API accepts 0 and encodes at 1) | 60 | AVIF output only |
| `avifSpeed` | 0–8 | 4 | AVIF output only; higher is faster and larger |

libvips `heifsave` uses `Q` (its own default is 50, and Q 30 is roughly JPEG
75). AVIF is efficient: 50–65 is comparable to JPEG 80–85. The `Speed` value
maps to the AVIF encoder effort (libvips calls it `effort`, default 4, 0–9;
bimg exposes 0–8).

HEIC output is rejected everywhere with `IMAGE_FORMAT_UNSUPPORTED`: the format
is decode-only and FileForge never bundles an HEVC encoder.

The documented `avifQuality` range starts at 1 because bimg reserves
`Quality: 0` for "unset" and substitutes its own default (80). The plan accepts
0 for API symmetry and floors the encode at 1; the UI numbers the field 1–100.

## Alpha and metadata

- AVIF keeps the alpha channel. bimg only flattens when a `background` colour is
  explicitly supplied; the default path leaves transparency intact.
- AVIF output strips EXIF by default, consistent with the Phase 1 image tools.
  Passing `stripMetadata: false` explicitly preserves it.

## Licensing boundary

HEIC uses HEVC, which carries patent licensing obligations. FileForge decodes
HEIC only when the user's libvips build already has a HEVC decoder; it never
ships or enables an HEVC encoder. AVIF uses AV1, which is royalty-free, but it
still depends on the libheif build having an AV1 encoder (aom, rav1e or
SVT-AV1). The capability panel says which half is missing.

JXL is deferred, not rejected on principle: bimg v1.1.9 has no JXL image type
and bimg v2 is an untagged pseudo-version. Neither is a dependency change this
phase can justify.

## Platform notes

- **Linux:** the linked libvips build decides everything. Distro packages vary:
  some ship `libheif` with only HEVC, some with AV1, some with neither. The
  capability rows `heif-read`, `avif-read` and `avif-write` report the truth.
- **Windows:** the bundled DLL set may not include the libheif plugin or the AV1
  encoder. The probe marks those formats unavailable instead of failing a run.
- **macOS:** Homebrew's `libvips` and `libheif` can be built with different
  codec sets; `libheif-plugins` may be a separate formula. Probe again.

## Fallbacks and honesty

- Auto mode with a HEIC/HEIF input cannot keep the source format. Convert writes
  PNG; Resize's "keep" writes PNG and warns that HEIC cannot be written;
  Compress picks JPEG, or PNG when the source has transparency, and warns that
  HEIC is decode-only.
- Auto mode with an AVIF input on a build without an AVIF encoder falls back the
  same way and warns that AVIF output is unavailable.
- A decode failure at execution is still reported per item; the plan gate exists
  so the common unsupported case never starts a long run.
- A HEIF-only build is reported as unable to read AVIF: the embedded AV1 sample
  does not decode, so the probe refuses the claim rather than discovering the
  failure during a run.

## Research notes

`vips_heifsave` writes HEVC by default and AV1 when the target is `.avif` or
`compression` is `av1`; it saves alpha when needed and exposes `Q`, `effort`
(0–9), `bitdepth`, `lossless`, `subsample_mode` and `encoder`. libheif can be
built with libde265 only (HEIC decode), with aom/rav1e/SVT-AV1 for AVIF, or with
any subset; that is why runtime probing is mandatory. bimg's `Options.Speed`
is documented for AVIF 0–8 and is the value the tool exposes as `avifSpeed`.
