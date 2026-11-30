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
export const DOCUMENT_VERSION = 1;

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

export interface DocumentMargins {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

export interface DocumentSettings {
  title: string;
  pageSize: PageSize;
  orientation: Orientation;
  marginsMm: DocumentMargins;
  fontFamily: FontFamily;
  fontSizePt: number;
  lineHeight: number;
  headerText: string;
  footerText: string;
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
]);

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
    marginsMm: { top: 20, right: 15, bottom: 18, left: 15 },
    fontFamily: 'sans',
    fontSizePt: 11,
    lineHeight: 1.5,
    headerText: '',
    footerText: '',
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
 */
export function normalizeSettings(input?: unknown): DocumentSettings {
  const base = defaultSettings();
  const record = asRecord(input);
  const margins = asRecord(record['marginsMm']);
  const normalizedMargins = {
    top: clampMargin(asNumber(margins['top'], base.marginsMm.top)),
    right: clampMargin(asNumber(margins['right'], base.marginsMm.right)),
    bottom: clampMargin(asNumber(margins['bottom'], base.marginsMm.bottom)),
    left: clampMargin(asNumber(margins['left'], base.marginsMm.left)),
  };
  // Mirror the Go `Normalized()` rule: four zero margins mean "unset", not
  // "no margins", so the exporters and the preview agree.
  const allZero =
    normalizedMargins.top === 0 &&
    normalizedMargins.right === 0 &&
    normalizedMargins.bottom === 0 &&
    normalizedMargins.left === 0;

  return {
    title: limitText(asString(record['title']), 500),
    pageSize: oneOf(asString(record['pageSize']).toLowerCase(), PAGE_SIZES, 'a4'),
    orientation: oneOf(
      asString(record['orientation']).toLowerCase(),
      ORIENTATIONS,
      'portrait',
    ),
    marginsMm: allZero ? base.marginsMm : normalizedMargins,
    fontFamily: oneOf(
      asString(record['fontFamily']).toLowerCase(),
      FONT_FAMILIES,
      'sans',
    ),
    fontSizePt: round(clamp(asNumber(record['fontSizePt'], 11), 6, 72), 1),
    lineHeight: round(clamp(asNumber(record['lineHeight'], 1.5), 0.8, 3), 2),
    headerText: limitText(asString(record['headerText']), 2000),
    footerText: limitText(asString(record['footerText']), 2000),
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
  if (version !== undefined && version !== DOCUMENT_VERSION) {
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
      const textAlign = normalizedAlignment(attrs['textAlign']);
      return textAlign ? { textAlign } : undefined;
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
