# Embedded PDF fonts

The PDF exporter embeds the TrueType files in this directory, so an exported
document does not depend on the fonts installed on the reader's machine.

Source: the Noto fonts package shipped with this system, `/usr/share/fonts/noto/`.

| File | Family | Weight / style |
| --- | --- | --- |
| `NotoSans-Regular.ttf` | Noto Sans | regular |
| `NotoSans-Bold.ttf` | Noto Sans | bold |
| `NotoSans-Italic.ttf` | Noto Sans | italic |
| `NotoSans-BoldItalic.ttf` | Noto Sans | bold italic |
| `NotoSerif-Regular.ttf` | Noto Serif | regular |
| `NotoSerif-Bold.ttf` | Noto Serif | bold |
| `NotoSerif-Italic.ttf` | Noto Serif | italic |
| `NotoSerif-BoldItalic.ttf` | Noto Serif | bold italic |
| `NotoSansMono-Regular.ttf` | Noto Sans Mono | regular |
| `NotoSansMono-Bold.ttf` | Noto Sans Mono | bold |

Noto Sans Mono ships no italic face upstream, so the `mono` family maps italic
runs to regular and bold-italic runs to bold.

The files are licensed under the SIL Open Font License, Version 1.1. The full
license text is in `OFL-1.1.txt`; it was copied from
`/usr/share/doc/systemd/LICENSES/OFL-1.1.txt`.
