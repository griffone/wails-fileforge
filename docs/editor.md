# Document editor

A rich-text editor that produces Markdown, DOCX and PDF from one canonical
document, entirely on the machine.

- Create, style and lay out a document in the app.
- Save it as a self-contained `.ffdoc` project.
- Export to `.md`, `.docx` or `.pdf`.

## The project file

`.ffdoc` is plain JSON with two parts: document settings and the content model.

```json
{
  "version": 1,
  "settings": {
    "title": "Quarterly report",
    "pageSize": "a4",
    "orientation": "portrait",
    "marginsMm": { "top": 20, "right": 15, "bottom": 18, "left": 15 },
    "fontFamily": "sans",
    "fontSizePt": 11,
    "lineHeight": 1.5,
    "headerText": "",
    "footerText": "Page {page} of {pages}"
  },
  "content": { "type": "doc", "content": [ /* blocks */ ] }
}
```

Images are embedded as `data:` URLs, so a project never breaks because a file
moved. The app refuses projects over 20 MiB and single images over 10 MiB.

The content model is a strict subset of ProseMirror JSON. Unsupported nodes or
marks are rejected with a message naming the block, never silently dropped
(`internal/document/model.go`).

## What the editor supports

| Group | Supported |
| --- | --- |
| Blocks | Paragraph, Heading 1-3, bullet/ordered/task lists, blockquote, code block, horizontal rule, page break |
| Inline | Bold, italic, underline, strike, inline code, highlight, text colour, links |
| Media | Images (picker, drag or paste), embedded in the project |
| Tables | Insert, rows/columns, merge/split cells, header row, per-cell alignment |
| Layout | A4/Letter/Legal, portrait/landscape, four margins, sans/serif/mono, size, line height |
| Chrome | Title, header and footer with `{page}`, `{pages}`, `{title}`, `{date}` |

Drafts autosave locally 800 ms after the last change and are restored on the next
open, with an explicit "Start new document" action.

Shortcuts: `Ctrl/Cmd+S` save, `Ctrl/Cmd+Shift+S` save as, `Ctrl/Cmd+O` open,
`Ctrl/Cmd+B/I/U` marks, `Ctrl/Cmd+Enter` page break.

## Export fidelity

All three exporters read the same model, so content never differs between them —
only what each format can express.

### Markdown

Exact: headings, bold/italic/strike/inline code, links, bullet/ordered/task lists,
blockquotes, fenced code with the language, tables (GFM), images.

Approximated: underline becomes `<u>`, highlight and text colour are dropped
(Markdown has no colour), alignment is dropped, a page break becomes
`<!-- page-break -->`, `colspan`/`rowspan` are expanded into a cell grid, and list
markers of nested/adjacent lists can merge on re-import. Images are written next to
the file in `<name>_assets/` and referenced relatively.

### DOCX

Exact: page size, orientation, margins, headings as real Word styles (so the
navigation pane works), bold/italic/underline/strike, text colour, alignment,
hyperlinks, tables with merges, embedded images, header/footer with real
`PAGE`/`NUMPAGES` fields, horizontal rule as a border.

Approximated: lists use Word's list styles plus a marker run instead of numbering
definitions, so Word will not renumber them automatically; task lists are
`☐`/`☒` glyphs, not Word checkboxes; highlight maps to Word's 15-colour palette;
tables use automatic column widths; WebP images are transcoded to PNG.

### PDF

Exact: embedded Noto Sans/Serif/Sans Mono (no system font dependency), run-based
inline styles, justified/centred/right text, nested lists, blockquotes, code blocks
with shading, tables with colspan and repeated headers across pages, images scaled
to the content width, page numbers, header and footer on every page.

Approximated: rowspan merges vertically only when the spanned rows stay on one page;
table rows are never split across pages; link annotations are per wrapped fragment;
images inside table cells render as their alt text.

Not supported by the bundled fonts: CJK and other scripts outside Noto Sans/Serif's
Latin/Greek/Cyrillic coverage.

## Privacy

The document never leaves the machine. There is no upload, no cloud conversion and
no telemetry. The only network access in the whole flow is none: exports are local
files.

## Limits

- One document per window; no tabs yet.
- No automatic table of contents, section numbering, footnotes, cover pages,
  named styles/templates, or importing `.md`/`.docx` (planned for a later phase).
- DOCX/PDF pagination is best effort: a table row taller than the page overflows
  rather than splitting.
- The `.ffdoc` format is versioned; a future version bump will migrate older files
  rather than silently changing their meaning.
