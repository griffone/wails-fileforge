# FileForge Brand Book

The 20-page A4 landscape brand book for FileForge.

Open [`brand-manual.pdf`](brand-manual.pdf).

## What it covers

- **The idea** — the local-first workbench, the audience and the promise.
- **The voice** — how FileForge speaks, with real product copy.
- **The signature** — the forward-F mark and the surfaces it lives on.
- **The atmosphere** — obsidian, ember and paper; the three typefaces; the graphic gestures.
- **The work** — the product as brand imagery: the workbench, the tool flow,
  daylight, and the craft details.
- **The world** — applications and campaign expressions.

There is no repository, version, build or implementation detail in the book.
It is a brand document, not a release note.

## Source

| Item | Path |
| --- | --- |
| Book source | `manual.html`, `manual.css` |
| Screenshots | `assets/img/` — captured from the shipping desktop app |
| Icon and surfaces | `assets/img/appicon.png`, `favicon.svg`, `installer-header.png` |
| Fonts | `assets/fonts/` — Archivo, Instrument Serif, IBM Plex Mono + OFL licences |
| PDF build | `build-pdf.cjs` |

The screenshots are the running application, not redrawn mockups. The lockup
and tab applications are composed from the supplied brand assets and the real
type system.

## Regenerate the PDF

From the repository root:

```sh
node docs/brand/build-pdf.cjs
```

Requirements:

- `frontend/node_modules` installed (`npm install` in `frontend/`).
- A Chromium-based browser. The script uses `CHROME_BIN` when set, then tries
  `brave`, `brave-browser`, `chromium`, `chromium-browser`, `google-chrome`
  and `google-chrome-stable`.

## Output

- Format: A4 landscape, 297 × 210 mm.
- Pages: 20.
- PDF producer: Chromium print-to-PDF, backgrounds included.
