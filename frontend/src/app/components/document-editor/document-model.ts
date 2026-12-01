import type { JSONContent } from '@tiptap/core';

interface DocumentMark {
  type: string;
  attrs?: Record<string, unknown>;
}

/**
 * Canonical document helpers shared by the editor page, its toolbar and the
 * specs.
 *
 * The backend (`internal/document/model.go`) accepts a strict ProseMirror
 * subset and rejects anything outside it. Everything this module emits goes
 * through the allowlists below and through a sanitizer, so the editor can
 * never hand the exporters a node or mark they would refuse.
 */

/** Document format version written by this build. Mirrors the Go model. */
export const DOCUMENT_VERSION = 2;

/** Draft versions this build can still restore. Version 1 is upgraded in place. */
export const SUPPORTED_DRAFT_VERSIONS: readonly number[] = [1, 2];

/** localStorage key of the autosaved draft. */
export const DOCUMENT_DRAFT_KEY = 'ff-document-draft';

/** Drafts above this size are never stored nor restored. */
export const DRAFT_MAX_BYTES = 5 * 1024 * 1024;

export const ZOOM_MIN = 50;
export const ZOOM_MAX = 150;
export const ZOOM_STEP = 10;

/** Words per minute used to estimate reading time. */
export const WORDS_PER_MINUTE = 200;

/** CSS pixels per millimetre at 96 dpi. */
const PX_PER_MM = 96 / 25.4;

export type PageSize = 'a4' | 'letter' | 'legal';
export type Orientation = 'portrait' | 'landscape';
export type FontFamily = 'sans' | 'serif' | 'mono';

/** Named paragraph styles. `normal` is the unstyled body paragraph. */
export type ParagraphStyle = 'normal' | 'lead' | 'caption';

/** Named document templates. An empty id means "no template". */
export type DocumentTemplate = '' | 'minimal' | 'report' | 'academic' | 'letter';

export interface DocumentMargins {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

export interface DocumentToc {
  enabled: boolean;
  title: string;
  /** Deepest heading level the table of contents lists, 1..3. */
  maxLevel: number;
}

export interface DocumentCover {
  enabled: boolean;
  title: string;
  subtitle: string;
  author: string;
  date: string;
}

/**
 * Document settings, keyed with the exact JSON names the Go model reads and
 * writes (`margins`, `fontSizePT`, `tableOfContents`, `cover`, `template`).
 * Keeping the editor shape identical to the wire shape removes a mapping layer
 * that could silently disagree with the exporters.
 */
export interface DocumentSettings {
  title: string;
  pageSize: PageSize;
  orientation: Orientation;
  margins: DocumentMargins;
  fontFamily: FontFamily;
  fontSizePT: number;
  lineHeight: number;
  headerText: string;
  footerText: string;
  sectionNumbering: boolean;
  tableOfContents: DocumentToc;
  cover: DocumentCover;
  template: DocumentTemplate;
}

export interface DocumentJson {
  version: number;
  settings: DocumentSettings;
  content: JSONContent;
}

export interface DocumentDraft {
  version: number;
  savedAt: number;
  settings: DocumentSettings;
  content: JSONContent;
}

/** Page dimensions in millimetres, portrait orientation. */
export const PAGE_SIZE_MM: Record<PageSize, { width: number; height: number }> = {
  a4: { width: 210, height: 297 },
  letter: { width: 215.9, height: 279.4 },
  legal: { width: 215.9, height: 355.6 },
};

export const PAGE_SIZES: readonly PageSize[] = ['a4', 'letter', 'legal'];
export const ORIENTATIONS: readonly Orientation[] = ['portrait', 'landscape'];
export const FONT_FAMILIES: readonly FontFamily[] = ['sans', 'serif', 'mono'];
export const PARAGRAPH_STYLES: readonly ParagraphStyle[] = [
  'normal',
  'lead',
  'caption',
];

/** Templates in menu order; the empty id is the "no template" choice. */
export const DOCUMENT_TEMPLATES: readonly DocumentTemplate[] = [
  '',
  'minimal',
  'report',
  'academic',
  'letter',
];

/** Defaults the Go `Settings.Normalized` applies to the table of contents. */
export const DEFAULT_TOC_TITLE = 'Contents';
export const DEFAULT_TOC_MAX_LEVEL = 3;
export const MIN_TOC_MAX_LEVEL = 1;

/** Caps that mirror the Go settings validation, in runes. */
export const TOC_TITLE_MAX = 200;
export const COVER_TITLE_MAX = 200;
export const COVER_SUBTITLE_MAX = 300;
export const COVER_AUTHOR_MAX = 120;
export const COVER_DATE_MAX = 60;

/** Cap of a single footnote text, in runes. Mirrors the Go mark validation. */
export const FOOTNOTE_TEXT_MAX = 500;

/** Placeholders the exporters understand in header and footer text. */
export const ALLOWED_PLACEHOLDERS: readonly string[] = [
  'page',
  'pages',
  'title',
  'date',
];

/** Complete node subset accepted by the backend. */
export const DOCUMENT_NODE_TYPES: ReadonlySet<string> = new Set([
  'doc',
  'paragraph',
  'heading',
  'bulletList',
  'orderedList',
  'listItem',
  'taskList',
  'taskItem',
  'blockquote',
  'codeBlock',
  'horizontalRule',
  'hardBreak',
  'pageBreak',
  'image',
  'table',
  'tableRow',
  'tableCell',
  'tableHeader',
  'text',
]);

/** Complete mark subset accepted by the backend. */
export const DOCUMENT_MARK_TYPES: ReadonlySet<string> = new Set([
  'bold',
  'italic',
  'underline',
  'strike',
  'code',
  'highlight',
  'textStyle',
  'link',
  'footnote',
]);

/** Paragraph style values the backend accepts. */
export const DOCUMENT_PARAGRAPH_STYLES: ReadonlySet<string> = new Set(
  PARAGRAPH_STYLES,
);

export function isAllowedNodeType(type: string): boolean {
  return DOCUMENT_NODE_TYPES.has(type);
}

export function isAllowedMarkType(type: string): boolean {
  return DOCUMENT_MARK_TYPES.has(type);
}

/** Fresh defaults. Mirrors the Go `Settings.Normalized` defaults. */
export function defaultSettings(): DocumentSettings {
  return {
    title: '',
    pageSize: 'a4',
    orientation: 'portrait',
    margins: { top: 20, right: 15, bottom: 18, left: 15 },
    fontFamily: 'sans',
    fontSizePT: 11,
    lineHeight: 1.5,
    headerText: '',
    footerText: '',
    sectionNumbering: false,
    tableOfContents: {
      enabled: false,
      title: DEFAULT_TOC_TITLE,
      maxLevel: DEFAULT_TOC_MAX_LEVEL,
    },
    cover: {
      enabled: false,
      title: '',
      subtitle: '',
      author: '',
      date: '',
    },
    template: '',
  };
}

/** A blank document with a single paragraph, ready for autofocus. */
export function emptyDocument(): JSONContent {
  return { type: 'doc', content: [{ type: 'paragraph' }] };
}

/**
 * Normalizes arbitrary input into settings the backend accepts. Unknown
 * values fall back to the documented defaults; numbers are clamped to the
 * backend limits instead of being dropped.
 *
 * Version 1 documents and drafts used `marginsMm` and `fontSizePt`; both are
 * read as aliases so an upgraded payload keeps its page metrics.
 */
export function normalizeSettings(input?: unknown): DocumentSettings {
  const base = defaultSettings();
  const record = asRecord(input);
  const margins = readMargins(record);
  const normalizedMargins = {
    top: clampMargin(asNumber(margins['top'], base.margins.top)),
    right: clampMargin(asNumber(margins['right'], base.margins.right)),
    bottom: clampMargin(asNumber(margins['bottom'], base.margins.bottom)),
    left: clampMargin(asNumber(margins['left'], base.margins.left)),
  };
  // Mirror the Go `Normalized()` rule: four zero margins mean "unset", not
  // "no margins", so the exporters and the preview agree.
  const allZero =
    normalizedMargins.top === 0 &&
    normalizedMargins.right === 0 &&
    normalizedMargins.bottom === 0 &&
    normalizedMargins.left === 0;
  const title = limitText(asString(record['title']), 500);
  const toc = asRecord(record['tableOfContents']);
  const tocTitle = limitText(asString(toc['title']), TOC_TITLE_MAX);
  const cover = asRecord(record['cover']);
  const coverEnabled = cover['enabled'] === true;
  const coverTitle = limitText(asString(cover['title']), COVER_TITLE_MAX);
  // An enabled cover must name its title: the Go model rejects it otherwise.
  // Fall back to the document title, then disable the cover when both are
  // empty so an export can never fail on a setting the UI accepted.
  const resolvedCoverTitle =
    coverEnabled && !coverTitle.trim() && title.trim() ? title : coverTitle;

  return {
    title,
    pageSize: oneOf(asString(record['pageSize']).toLowerCase(), PAGE_SIZES, 'a4'),
    orientation: oneOf(
      asString(record['orientation']).toLowerCase(),
      ORIENTATIONS,
      'portrait',
    ),
    margins: allZero ? base.margins : normalizedMargins,
    fontFamily: oneOf(
      asString(record['fontFamily']).toLowerCase(),
      FONT_FAMILIES,
      'sans',
    ),
    fontSizePT: round(
      clamp(asNumber(alias(record, 'fontSizePT', 'fontSizePt'), 11), 6, 72),
      1,
    ),
    lineHeight: round(clamp(asNumber(record['lineHeight'], 1.5), 0.8, 3), 2),
    headerText: limitText(asString(record['headerText']), 2000),
    footerText: limitText(asString(record['footerText']), 2000),
    sectionNumbering: record['sectionNumbering'] === true,
    tableOfContents: {
      enabled: toc['enabled'] === true,
      title: tocTitle.trim() ? tocTitle : DEFAULT_TOC_TITLE,
      maxLevel: clamp(
        Math.trunc(asNumber(toc['maxLevel'], DEFAULT_TOC_MAX_LEVEL)),
        MIN_TOC_MAX_LEVEL,
        DEFAULT_TOC_MAX_LEVEL,
      ),
    },
    cover: {
      enabled: resolvedCoverTitle.trim().length > 0 ? coverEnabled : false,
      title: resolvedCoverTitle,
      subtitle: limitText(asString(cover['subtitle']), COVER_SUBTITLE_MAX),
      author: limitText(asString(cover['author']), COVER_AUTHOR_MAX),
      date: limitText(asString(cover['date']), COVER_DATE_MAX),
    },
    template: normalizeTemplate(record['template']),
  };
}

/** Page width and height in CSS pixels at 96 dpi, honouring orientation. */
export function paperSizePx(settings: DocumentSettings): {
  width: number;
  height: number;
} {
  const size = PAGE_SIZE_MM[settings.pageSize] ?? PAGE_SIZE_MM.a4;
  const landscape = settings.orientation === 'landscape';
  return {
    width: Math.round((landscape ? size.height : size.width) * PX_PER_MM),
    height: Math.round((landscape ? size.width : size.height) * PX_PER_MM),
  };
}

export function mmToPx(millimetres: number): number {
  return millimetres * PX_PER_MM;
}

/** Clamps a zoom percentage into the supported 50–150 % range. */
export function clampZoom(value: number): number {
  if (!Number.isFinite(value)) {
    return 100;
  }
  return Math.round(clamp(value, ZOOM_MIN, ZOOM_MAX));
}

/**
 * Counts words in plain text. Accented words count once; CJK text counts one
 * word per ideograph, which is the convention every word processor uses for
 * languages without spaces.
 */
export function countWords(text: string): number {
  const trimmed = text.trim();
  if (!trimmed) {
    return 0;
  }
  const segments =
    trimmed.match(
      /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]|[\p{L}\p{N}\p{M}]+(?:['’-][\p{L}\p{N}\p{M}]+)*/gu,
    ) ?? [];
  return segments.length;
}

/** Counts characters by code point, so emoji do not count twice. */
export function countCharacters(text: string): number {
  if (!text) {
    return 0;
  }
  return Array.from(text).length;
}

/** Estimated reading time in minutes, rounded up; 0 for an empty document. */
export function readingMinutes(words: number): number {
  if (!Number.isFinite(words) || words <= 0) {
    return 0;
  }
  return Math.max(1, Math.ceil(words / WORDS_PER_MINUTE));
}

/** Plain text of a JSON document, blocks separated by newlines. */
export function documentText(content: unknown): string {
  return extractText(content).replace(/\n{3,}/g, '\n\n').trim();
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

/**
 * What a template preset controls. Only these fields are applied when the user
 * picks a template: the document title, header and footer belong to the user
 * and are never rewritten by a preset.
 */
export interface DocumentTemplatePreset {
  pageSize: PageSize;
  margins: DocumentMargins;
  fontFamily: FontFamily;
  fontSizePT: number;
  lineHeight: number;
  sectionNumbering: boolean;
  tableOfContents: { enabled: boolean; title: string; maxLevel: number };
  cover: { enabled: boolean };
}

export const TEMPLATE_PRESETS: Readonly<
  Record<Exclude<DocumentTemplate, ''>, DocumentTemplatePreset>
> = {
  minimal: {
    pageSize: 'a4',
    margins: { top: 25, right: 20, bottom: 25, left: 20 },
    fontFamily: 'sans',
    fontSizePT: 11,
    lineHeight: 1.45,
    sectionNumbering: false,
    tableOfContents: {
      enabled: false,
      title: DEFAULT_TOC_TITLE,
      maxLevel: DEFAULT_TOC_MAX_LEVEL,
    },
    cover: { enabled: false },
  },
  report: {
    pageSize: 'a4',
    margins: { top: 22, right: 18, bottom: 24, left: 18 },
    fontFamily: 'serif',
    fontSizePT: 11,
    lineHeight: 1.55,
    sectionNumbering: true,
    tableOfContents: {
      enabled: true,
      title: DEFAULT_TOC_TITLE,
      maxLevel: 2,
    },
    cover: { enabled: true },
  },
  academic: {
    pageSize: 'a4',
    margins: { top: 30, right: 25, bottom: 30, left: 25 },
    fontFamily: 'serif',
    fontSizePT: 12,
    lineHeight: 1.6,
    sectionNumbering: true,
    tableOfContents: {
      enabled: true,
      title: DEFAULT_TOC_TITLE,
      maxLevel: DEFAULT_TOC_MAX_LEVEL,
    },
    cover: { enabled: true },
  },
  letter: {
    pageSize: 'letter',
    margins: { top: 20, right: 18, bottom: 18, left: 18 },
    fontFamily: 'sans',
    fontSizePT: 11,
    lineHeight: 1.5,
    sectionNumbering: false,
    tableOfContents: {
      enabled: false,
      title: DEFAULT_TOC_TITLE,
      maxLevel: DEFAULT_TOC_MAX_LEVEL,
    },
    cover: { enabled: false },
  },
};

/**
 * Applies a template preset and returns normalized settings. The preset owns
 * page size, margins, fonts, line height, numbering, the table of contents and
 * whether a cover exists; everything else (document title, header, footer) is
 * preserved. Picking the empty template only clears the stored name.
 */
export function applyTemplatePreset(
  settings: unknown,
  template: string,
): DocumentSettings {
  const base = normalizeSettings(settings);
  const id = normalizeTemplate(template);
  if (!id) {
    return { ...base, template: '' };
  }

  const preset = TEMPLATE_PRESETS[id];
  return normalizeSettings({
    ...base,
    template: id,
    pageSize: preset.pageSize,
    margins: { ...preset.margins },
    fontFamily: preset.fontFamily,
    fontSizePT: preset.fontSizePT,
    lineHeight: preset.lineHeight,
    sectionNumbering: preset.sectionNumbering,
    tableOfContents: { ...preset.tableOfContents },
    cover: { ...base.cover, enabled: preset.cover.enabled },
  });
}

// ---------------------------------------------------------------------------
// Paragraph styles, footnotes and headings
// ---------------------------------------------------------------------------

/** Coerces any value into a supported paragraph style. */
export function normalizeParagraphStyle(value: unknown): ParagraphStyle {
  const style = asString(value).toLowerCase().trim();
  return oneOf(style, PARAGRAPH_STYLES, 'normal');
}

/**
 * Trims a footnote text and caps it at the backend limit. Control characters
 * are stripped by `asString`, matching the Go validation.
 */
export function normalizeFootnoteText(value: unknown): string {
  return limitText(asString(value).trim(), FOOTNOTE_TEXT_MAX);
}

/**
 * Next footnote reference number: one past the highest numeric reference (or
 * the number of notes when a note is attached to a word), so deleting an early
 * note never reuses a number.
 */
export function nextFootnoteNumber(content: unknown): number {
  let notes = 0;
  let highest = 0;
  const visit = (node: unknown): void => {
    const record = asRecord(node);
    const marks = Array.isArray(record['marks']) ? record['marks'] : [];
    for (const item of marks) {
      const mark = asRecord(item);
      if (asString(mark['type']) !== 'footnote') {
        continue;
      }
      notes += 1;
      const attrs = asRecord(mark['attrs']);
      const number = Number.parseInt(asString(attrs['text']), 10);
      if (Number.isFinite(number) && number > highest) {
        highest = number;
      }
    }
    const children = Array.isArray(record['content']) ? record['content'] : [];
    for (const child of children) {
      visit(child);
    }
  };
  visit(content);
  return Math.max(notes, highest) + 1;
}

export interface DocumentHeading {
  level: number;
  text: string;
}

/** Headings of a document in reading order, for the table-of-contents preview. */
export function documentHeadings(content: unknown): DocumentHeading[] {
  const headings: DocumentHeading[] = [];
  const visit = (node: unknown): void => {
    const record = asRecord(node);
    if (asString(record['type']) === 'heading') {
      const attrs = asRecord(record['attrs']);
      const level = clamp(
        Math.trunc(asNumber(attrs['level'], 1)),
        MIN_TOC_MAX_LEVEL,
        DEFAULT_TOC_MAX_LEVEL,
      );
      const text = inlineText(node).replace(/\s+/g, ' ').trim();
      if (text) {
        headings.push({ level, text });
      }
    }
    const children = Array.isArray(record['content']) ? record['content'] : [];
    for (const child of children) {
      visit(child);
    }
  };
  visit(content);
  return headings;
}

/**
 * Builds the canonical export document: version, normalized settings and a
 * sanitized doc node that only contains allowlisted nodes, marks and attrs.
 */
export function toDocumentJson(
  settings: unknown,
  content: unknown,
): DocumentJson {
  const normalized = normalizeSettings(settings);
  return {
    version: DOCUMENT_VERSION,
    settings: {
      ...normalized,
      headerText: sanitizePlaceholders(normalized.headerText),
      footerText: sanitizePlaceholders(normalized.footerText),
    },
    content: sanitizeDoc(content),
  };
}

/**
 * Restores a persisted document into the shape the editor expects: settings
 * normalized and table cells carrying TipTap's `align` attribute instead of
 * the backend's `alignment`.
 */
export function documentFromJson(input: unknown): DocumentJson {
  const record = asRecord(input);
  const content = adaptForEditor(sanitizeDoc(record['content']));
  return {
    version: DOCUMENT_VERSION,
    settings: normalizeSettings(record['settings']),
    content,
  };
}

/**
 * Validates a stored draft. Returns null when the payload is too large,
 * malformed, belongs to another format version or is not a doc-shaped object.
 */
export function sanitizeDraft(
  raw: string | null | undefined,
): DocumentDraft | null {
  if (typeof raw !== 'string' || raw.length === 0) {
    return null;
  }
  if (byteLength(raw) > DRAFT_MAX_BYTES) {
    return null;
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }

  const record = asRecord(parsed);
  const version = record['version'];
  // Version 1 drafts predate the cover, TOC, numbering and template settings;
  // they restore with the new defaults filled in and the content untouched.
  if (
    version !== undefined &&
    (typeof version !== 'number' || !SUPPORTED_DRAFT_VERSIONS.includes(version))
  ) {
    return null;
  }

  const savedAt = record['savedAt'];
  if (typeof savedAt !== 'number' || !Number.isFinite(savedAt) || savedAt <= 0) {
    return null;
  }

  const content = record['content'];
  if (!isRecord(content) || content['type'] !== 'doc') {
    return null;
  }
  if (!isRecord(record['settings'])) {
    return null;
  }

  const restored = documentFromJson({
    settings: record['settings'],
    content,
  });

  return {
    version: DOCUMENT_VERSION,
    savedAt,
    settings: restored.settings,
    content: restored.content,
  };
}

/**
 * Parses a link typed in the toolbar dialog. Only http(s) and mailto URLs are
 * accepted; anything else returns null. An empty value returns null too, which
 * the toolbar interprets as "remove the link".
 */
export function parseLinkHref(raw: string): string | null {
  const value = raw.trim();
  if (!value) {
    return null;
  }
  if (!/^(https?:\/\/|mailto:)/i.test(value)) {
    return null;
  }
  if (/[\s\u0000-\u001f\u007f]/.test(value)) {
    return null;
  }
  try {
    const url = new URL(value);
    return url.protocol === 'http:' ||
      url.protocol === 'https:' ||
      url.protocol === 'mailto:'
      ? value
      : null;
  } catch {
    return null;
  }
}

/**
 * Safe links for the sanitizer: mirrors the backend rule (no whitespace, no
 * control characters, no javascript/vbscript/data schemes). Relative URLs are
 * accepted because the exporters accept them.
 */
export function isSafeHref(raw: string): boolean {
  const value = raw.trim();
  if (!value || /[\s\u0000-\u001f\u007f]/.test(value)) {
    return false;
  }
  const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(value);
  if (!scheme) {
    return true;
  }
  const name = scheme[1].toLowerCase();
  return name !== 'javascript' && name !== 'vbscript' && name !== 'data';
}

/**
 * Replaces placeholders the backend would reject. Known placeholders survive,
 * an unknown `{name}` collapses to `name` and a dangling `{` is removed.
 */
export function sanitizePlaceholders(text: string): string {
  let out = '';
  for (let index = 0; index < text.length; index += 1) {
    const char = text[index];
    if (char !== '{') {
      out += char;
      continue;
    }
    const end = text.indexOf('}', index + 1);
    if (end < 0) {
      continue;
    }
    const name = text.slice(index + 1, end);
    if (ALLOWED_PLACEHOLDERS.includes(name)) {
      out += `{${name}}`;
    } else {
      out += name;
    }
    index = end;
  }
  return out;
}

/** Substitutes header/footer placeholders for the on-screen preview. */
export function previewPlaceholders(
  text: string,
  settings: DocumentSettings,
  date = new Date(),
): string {
  if (!text) {
    return '';
  }
  return text
    .replace(/\{page\}/g, '1')
    .replace(/\{pages\}/g, '1')
    .replace(/\{title\}/g, settings.title || 'Untitled document')
    .replace(/\{date\}/g, formatDate(date));
}

// ---------------------------------------------------------------------------
// Sanitizer
// ---------------------------------------------------------------------------

function sanitizeDoc(content: unknown): JSONContent {
  const record = asRecord(content);
  const candidates =
    record['type'] === 'doc' || record['type'] === undefined
      ? Array.isArray(record['content'])
        ? record['content']
        : []
      : [content];

  const contentNodes: JSONContent[] = [];
  for (const candidate of candidates) {
    const node = sanitizeNode(candidate, false);
    if (node) {
      contentNodes.push(node);
    }
  }

  return contentNodes.length > 0
    ? { type: 'doc', content: contentNodes }
    : emptyDocument();
}

function sanitizeNode(
  node: unknown,
  inCodeBlock: boolean,
  inCell = false,
): JSONContent | null {
  const record = asRecord(node);
  const type = asString(record['type']);
  if (!isAllowedNodeType(type) || type === 'doc') {
    return null;
  }
  if (type === 'table' && inCell) {
    // The backend rejects tables nested inside a cell.
    return null;
  }

  if (type === 'text') {
    const text = asString(record['text']);
    if (!text) {
      return null;
    }
    const marks = inCodeBlock ? [] : sanitizeMarks(record['marks']);
    const result: JSONContent = { type: 'text', text };
    if (marks.length > 0) {
      result.marks = marks;
    }
    return result;
  }

  const attrs = sanitizeAttrs(type, asRecord(record['attrs']));
  if (type === 'image' && !attrs) {
    // An image without a usable base64 data URL would fail export validation.
    return null;
  }

  const result: JSONContent = { type };
  if (attrs && Object.keys(attrs).length > 0) {
    result.attrs = attrs;
  }

  const rawChildren = Array.isArray(record['content']) ? record['content'] : [];
  if (rawChildren.length > 0) {
    const children: JSONContent[] = [];
    const childInCell =
      inCell || type === 'tableCell' || type === 'tableHeader';
    for (const child of rawChildren) {
      const sanitized = sanitizeNode(
        child,
        type === 'codeBlock',
        childInCell,
      );
      if (sanitized) {
        children.push(sanitized);
      }
    }

    // Rows need cells and tables need rows: an empty structure would be
    // rejected by the exporters, so drop it entirely.
    let effective = children;
    if (type === 'tableRow') {
      effective = children.filter(
        (child) => child.type === 'tableCell' || child.type === 'tableHeader',
      );
    } else if (type === 'table') {
      effective = children.filter(
        (child) =>
          child.type === 'tableRow' && (child.content?.length ?? 0) > 0,
      );
    }
    if (
      (type === 'table' || type === 'tableRow') &&
      effective.length === 0
    ) {
      return null;
    }
    if (effective.length > 0) {
      result.content = effective;
    }
  }

  if ((type === 'table' || type === 'tableRow') && !result.content) {
    return null;
  }

  return result;
}

function sanitizeAttrs(
  type: string,
  attrs: Record<string, unknown>,
): Record<string, unknown> | undefined {
  switch (type) {
    case 'heading': {
      const level = Math.trunc(asNumber(attrs['level'], 1));
      const heading: Record<string, unknown> = { level: clamp(level, 1, 3) };
      const textAlign = normalizedAlignment(attrs['textAlign']);
      if (textAlign) {
        heading['textAlign'] = textAlign;
      }
      return heading;
    }
    case 'orderedList': {
      const start = Math.trunc(asNumber(attrs['start'], 1));
      return start > 1 ? { start } : undefined;
    }
    case 'taskItem':
      return { checked: attrs['checked'] === true };
    case 'codeBlock': {
      const language = asString(attrs['language']).trim();
      return language ? { language } : undefined;
    }
    case 'image': {
      const src = asString(attrs['src']).trim();
      if (!isDataImage(src)) {
        return undefined;
      }
      const image: Record<string, unknown> = { src };
      const alt = asString(attrs['alt']);
      if (alt) {
        image['alt'] = alt;
      }
      const title = asString(attrs['title']);
      if (title) {
        image['title'] = title;
      }
      const width = asNumber(attrs['width'], 0);
      if (width > 0) {
        image['width'] = width;
      }
      return image;
    }
    case 'tableCell':
    case 'tableHeader': {
      const cell: Record<string, unknown> = {};
      const colspan = Math.trunc(asNumber(attrs['colspan'], 1));
      const rowspan = Math.trunc(asNumber(attrs['rowspan'], 1));
      if (colspan > 1) {
        cell['colspan'] = clamp(colspan, 1, 20);
      }
      if (rowspan > 1) {
        cell['rowspan'] = clamp(rowspan, 1, 20);
      }
      const alignment = (
        asString(attrs['alignment']) || asString(attrs['align'])
      ).toLowerCase();
      if (
        alignment === 'left' ||
        alignment === 'center' ||
        alignment === 'right'
      ) {
        cell['alignment'] = alignment;
      }
      return cell;
    }
    case 'paragraph': {
      const paragraph: Record<string, unknown> = {};
      const textAlign = normalizedAlignment(attrs['textAlign']);
      if (textAlign) {
        paragraph['textAlign'] = textAlign;
      }
      // `normal` is the backend's unstyled body paragraph, so it is omitted
      // instead of being written on every block.
      const style = normalizeParagraphStyle(attrs['style']);
      if (style !== 'normal') {
        paragraph['style'] = style;
      }
      return Object.keys(paragraph).length > 0 ? paragraph : undefined;
    }
    default:
      // Lists, blockquotes, rules, breaks and tables carry no exportable
      // attributes: unknown ones are dropped instead of being forwarded.
      return undefined;
  }
}

function normalizedAlignment(value: unknown): string {
  const alignment = asString(value).toLowerCase();
  return alignment === 'left' ||
    alignment === 'center' ||
    alignment === 'right' ||
    alignment === 'justify'
    ? alignment
    : '';
}

function sanitizeMarks(raw: unknown): DocumentMark[] {
  const marks: DocumentMark[] = [];
  const seen = new Set<string>();
  const list = Array.isArray(raw) ? raw : [];

  for (const item of list) {
    const record = asRecord(item);
    const type = asString(record['type']);
    if (!isAllowedMarkType(type) || seen.has(type)) {
      continue;
    }
    const attrs = asRecord(record['attrs']);

    if (type === 'link') {
      const href = asString(attrs['href']).trim();
      if (!isSafeHref(href)) {
        continue;
      }
      marks.push({ type, attrs: { href } });
    } else if (type === 'highlight' || type === 'textStyle') {
      const color = asString(attrs['color']).trim();
      if (!color) {
        continue;
      }
      marks.push({ type, attrs: { color } });
    } else if (type === 'footnote') {
      const text = normalizeFootnoteText(attrs['text']);
      if (!text) {
        // The backend requires a non-empty note text.
        continue;
      }
      marks.push({ type, attrs: { text } });
    } else {
      marks.push({ type });
    }
    seen.add(type);
  }

  return marks;
}

function isDataImage(src: string): boolean {
  if (!/^data:image\/(png|jpe?g|gif|webp);base64,/i.test(src)) {
    return false;
  }
  return !/[\s\u0000-\u001b\u007f]/.test(src);
}

/** Converts backend table cell `alignment` attrs to TipTap's `align`. */
function adaptForEditor(content: JSONContent): JSONContent {
  if (content.type === 'tableCell' || content.type === 'tableHeader') {
    const attrs = content.attrs ?? {};
    const alignment = attrs['alignment'];
    const next: JSONContent = {
      ...content,
      attrs: { ...attrs, align: typeof alignment === 'string' ? alignment : null },
    };
    delete (next.attrs as Record<string, unknown>)['alignment'];
    if (next.content) {
      next.content = next.content.map(adaptForEditor);
    }
    return next;
  }
  if (content.content) {
    return { ...content, content: content.content.map(adaptForEditor) };
  }
  return content;
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

function extractText(node: unknown): string {
  const record = asRecord(node);
  const type = asString(record['type']);
  if (type === 'text') {
    return asString(record['text']);
  }
  if (type === 'hardBreak') {
    return '\n';
  }
  const children = Array.isArray(record['content']) ? record['content'] : [];
  const inner = children.map((child) => extractText(child)).join('');
  if (type === 'doc' || type === 'listItem' || type === 'taskItem') {
    return inner;
  }
  return inner ? `${inner}\n` : '';
}

/** Inline text of a node, without the block separator `extractText` adds. */
function inlineText(node: unknown): string {
  const record = asRecord(node);
  const type = asString(record['type']);
  if (type === 'text') {
    return asString(record['text']);
  }
  if (type === 'hardBreak') {
    return ' ';
  }
  const children = Array.isArray(record['content']) ? record['content'] : [];
  return children.map((child) => inlineText(child)).join('');
}

/** Reads `margins` (current) or `marginsMm` (version 1 payloads). */
function readMargins(record: Record<string, unknown>): Record<string, unknown> {
  const current = asRecord(record['margins']);
  if (Object.keys(current).length > 0) {
    return current;
  }
  return asRecord(record['marginsMm']);
}

/** Reads the first of two field aliases that carries a value. */
function alias(
  record: Record<string, unknown>,
  current: string,
  legacy: string,
): unknown {
  const value = record[current];
  return value === undefined || value === null ? record[legacy] : value;
}

function normalizeTemplate(value: unknown): DocumentTemplate {
  return oneOf(
    asString(value).toLowerCase().trim(),
    DOCUMENT_TEMPLATES,
    '',
  );
}

function formatDate(date: Date): string {
  const day = String(date.getDate()).padStart(2, '0');
  const month = String(date.getMonth() + 1).padStart(2, '0');
  return `${day}/${month}/${date.getFullYear()}`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function asRecord(value: unknown): Record<string, unknown> {
  return isRecord(value) ? value : {};
}

function asString(value: unknown): string {
  return typeof value === 'string' ? stripControlChars(value) : '';
}

function asNumber(value: unknown, fallback: number): number {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value;
  }
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value);
    if (Number.isFinite(parsed)) {
      return parsed;
    }
  }
  return fallback;
}

function oneOf<T extends string>(
  value: string,
  options: readonly T[],
  fallback: T,
): T {
  return (options as readonly string[]).includes(value) ? (value as T) : fallback;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function clampMargin(value: number): number {
  return round(clamp(value, 0, 100), 1);
}

function round(value: number, digits: number): number {
  const factor = 10 ** digits;
  return Math.round(value * factor) / factor;
}

function limitText(value: string, limit: number): string {
  return Array.from(value).slice(0, limit).join('');
}

function stripControlChars(value: string): string {
  // eslint-disable-next-line no-control-regex
  return value.replace(/[\u0000-\u001f\u007f]/g, '');
}

function byteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}
