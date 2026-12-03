# FileForge Brand Manual

The 17-page A4 landscape identity manual for **FileForge 1.8.1**.

Open [`brand-manual.pdf`](brand-manual.pdf).

## What it covers

- The identity: local-first workbench, four principles, product voice.
- The mark: construction, clear space, minimum sizes, variants and misuse.
- The system: colour tokens, typography, iconography and interface components.
- The real product: screenshots of the shipping 1.8.1 build (home, Image
  Convert, light theme, About) and the supplied application assets (tray,
  favicon, sidebar, installer).
- The operations: version metadata, signed release and asset pipeline.

## Source of truth

| Item | Source |
| --- | --- |
| Mark and icon | `build/brand/appicon.svg`, `build/brand/favicon.svg` |
| Generated platform assets | `scripts/generate-brand-assets.sh` |
| Screenshots | `bin/fileforge-desktop` 1.8.1, Linux X11/XWayland |
| Colour and type tokens | `frontend/src/styles.css` |
| Release metadata | `wails.json` and the four synced metadata files |

Every screenshot in the PDF is the running application; there are no redrawn
mockups. The screenshot set is stored in `assets/img/`:
`home-dark.png` (1920 × 1048), `home-light.png`, `tool-convert-dark.png`,
`tool-convert-light.png` and `settings-about.png` (936 × 1012).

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

The HTML and CSS are the editable source. Fonts are bundled under
`assets/fonts/` with their OFL licences; interface icons are Lucide 0.577.

## Output

- Format: A4 landscape, 297 × 210 mm.
- Pages: 17.
- PDF producer: Chromium print-to-PDF, backgrounds included.
