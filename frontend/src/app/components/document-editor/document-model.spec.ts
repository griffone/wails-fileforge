import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_MARK_TYPES,
  DOCUMENT_NODE_TYPES,
  DOCUMENT_PARAGRAPH_STYLES,
  DOCUMENT_VERSION,
  DRAFT_MAX_BYTES,
  FOOTNOTE_TEXT_MAX,
  TEMPLATE_PRESETS,
  applyTemplatePreset,
  countCharacters,
  countWords,
  defaultSettings,
  documentFromJson,
  documentHeadings,
  documentText,
  emptyDocument,
  nextFootnoteNumber,
  normalizeFootnoteText,
  normalizeParagraphStyle,
  normalizeSettings,
  paperSizePx,
  parseLinkHref,
  previewPlaceholders,
  readingMinutes,
  sanitizeDraft,
  sanitizePlaceholders,
  toDocumentJson,
} from './document-model';

function paragraphDoc(text: string) {
  return {
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  };
}

describe('document-model', () => {
  it('exposes the backend defaults', () => {
    const settings = defaultSettings();

    expect(settings.pageSize).toBe('a4');
    expect(settings.orientation).toBe('portrait');
    expect(settings.margins).toEqual({
      top: 20,
      right: 15,
      bottom: 18,
      left: 15,
    });
    expect(settings.fontFamily).toBe('sans');
    expect(settings.fontSizePT).toBe(11);
    expect(settings.lineHeight).toBe(1.5);
    expect(settings.sectionNumbering).toBeFalse();
    expect(settings.tableOfContents).toEqual({
      enabled: false,
      title: 'Contents',
      maxLevel: 3,
    });
    expect(settings.cover).toEqual({
      enabled: false,
      title: '',
      subtitle: '',
      author: '',
      date: '',
    });
    expect(settings.template).toBe('');
  });

  it('normalizes unknown values and clamps the numeric limits', () => {
    const settings = normalizeSettings({
      title: 'A title',
      pageSize: 'A3',
      orientation: 'sideways',
      margins: { top: -5, right: 400, bottom: 10.46, left: '12' },
      fontFamily: 'comic',
      fontSizePT: 300,
      lineHeight: 0.1,
      tableOfContents: { enabled: 'yes', title: '  ', maxLevel: 9 },
      cover: { enabled: true, title: 'Cover' },
      template: 'Fancy',
    });

    expect(settings.pageSize).toBe('a4');
    expect(settings.orientation).toBe('portrait');
    expect(settings.margins).toEqual({
      top: 0,
      right: 100,
      bottom: 10.5,
      left: 12,
    });
    expect(settings.fontFamily).toBe('sans');
    expect(settings.fontSizePT).toBe(72);
    expect(settings.lineHeight).toBe(0.8);
    expect(settings.sectionNumbering).toBeFalse();
    expect(settings.tableOfContents).toEqual({
      enabled: false,
      title: 'Contents',
      maxLevel: 3,
    });
    expect(settings.cover.enabled).toBeTrue();
    expect(settings.template).toBe('');
  });

  it('reads the version 1 margins and font size aliases', () => {
    const settings = normalizeSettings({
      marginsMm: { top: 12, right: 13, bottom: 14, left: 15 },
      fontSizePt: 13.5,
      margins: {},
    });

    expect(settings.margins).toEqual({
      top: 12,
      right: 13,
      bottom: 14,
      left: 15,
    });
    expect(settings.fontSizePT).toBe(13.5);
  });

  it('never enables a cover without a title', () => {
    const withoutTitle = normalizeSettings({ cover: { enabled: true } });
    expect(withoutTitle.cover.enabled).toBeFalse();

    const fromDocumentTitle = normalizeSettings({
      title: 'Annual report',
      cover: { enabled: true },
    });
    expect(fromDocumentTitle.cover.enabled).toBeTrue();
    expect(fromDocumentTitle.cover.title).toBe('Annual report');
  });

  it('mirrors the backend rule for four zero margins', () => {
    const settings = normalizeSettings({
      margins: { top: 0, right: 0, bottom: 0, left: 0 },
    });

    expect(settings.margins).toEqual({
      top: 20,
      right: 15,
      bottom: 18,
      left: 15,
    });
  });

  it('strips control characters and caps the text fields', () => {
    const settings = normalizeSettings({
      title: `bad\u0000title`,
      headerText: 'x'.repeat(2100),
      footerText: 'Page {page}',
    });

    expect(settings.title).toBe('badtitle');
    expect(settings.headerText.length).toBe(2000);
    expect(settings.footerText).toBe('Page {page}');
  });

  it('counts words across accents, CJK and punctuation', () => {
    expect(countWords('')).toBe(0);
    expect(countWords('   ')).toBe(0);
    expect(countWords('Hello, world!')).toBe(2);
    expect(countWords('Café à la carte')).toBe(4);
    expect(countWords('你好世界')).toBe(4);
    expect(countWords('don’t stop')).toBe(2);
    expect(countWords('... — ?!')).toBe(0);
  });

  it('counts characters by code point', () => {
    expect(countCharacters('')).toBe(0);
    expect(countCharacters('abc')).toBe(3);
    expect(countCharacters('a😀b')).toBe(3);
  });

  it('rounds reading time up and keeps an empty document at zero', () => {
    expect(readingMinutes(0)).toBe(0);
    expect(readingMinutes(1)).toBe(1);
    expect(readingMinutes(200)).toBe(1);
    expect(readingMinutes(201)).toBe(2);
    expect(readingMinutes(1000)).toBe(5);
  });

  it('builds an empty doc with one paragraph', () => {
    expect(emptyDocument()).toEqual({
      type: 'doc',
      content: [{ type: 'paragraph' }],
    });
  });

  it('derives paper dimensions from size and orientation', () => {
    const a4 = defaultSettings();
    const portrait = paperSizePx(a4);
    const landscape = paperSizePx({ ...a4, orientation: 'landscape' });

    expect(portrait.width).toBeLessThan(portrait.height);
    expect(landscape.width).toBe(portrait.height);
    expect(landscape.height).toBe(portrait.width);
    expect(paperSizePx({ ...a4, pageSize: 'legal' }).height).toBeGreaterThan(
      portrait.height,
    );
  });

  it('emits version, normalized settings and sanitized content', () => {
    const json = toDocumentJson(
      {
        ...defaultSettings(),
        fontSizePT: 999,
        footerText: 'Page {page} — {bogus} — {unclosed',
      },
      {
        type: 'doc',
        content: [
          {
            type: 'paragraph',
            attrs: { textAlign: 'center', bogus: 'drop me' },
            content: [
              { type: 'text', text: 'Hello ', marks: [{ type: 'bold' }] },
              {
                type: 'text',
                text: 'link',
                marks: [
                  { type: 'link', attrs: { href: 'javascript:alert(1)' } },
                  { type: 'unknownMark' },
                ],
              },
            ],
          },
          {
            type: 'table',
            content: [
              {
                type: 'tableRow',
                content: [
                  {
                    type: 'tableCell',
                    attrs: { colspan: 2, colwidth: [120, 120], align: 'center' },
                    content: [{ type: 'paragraph' }],
                  },
                ],
              },
            ],
          },
          { type: 'paragraph', content: [{ type: 'text', text: 'drop me too' }] },
        ],
      },
    );

    expect(json.version).toBe(DOCUMENT_VERSION);
    expect(json.version).toBe(2);
    expect(json.settings.fontSizePT).toBe(72);
    expect(json.settings.margins).toEqual(defaultSettings().margins);
    expect(json.settings.footerText).toBe('Page {page} — bogus — unclosed');
    expect(json.settings.tableOfContents.title).toBe('Contents');
    expect(json.settings.template).toBe('');
    expect(json.content.type).toBe('doc');

    const paragraph = json.content.content?.[0];
    expect(paragraph?.attrs).toEqual({ textAlign: 'center' });
    expect(paragraph?.content?.[0]?.marks).toEqual([{ type: 'bold' }]);
    // A javascript: link and an unsupported mark are removed, not forwarded.
    expect(paragraph?.content?.[1]?.marks).toBeUndefined();

    const cell = json.content.content?.[1]?.content?.[0]?.content?.[0];
    expect(cell?.attrs).toEqual({ colspan: 2, alignment: 'center' });
  });

  it('drops images that are not base64 data URLs', () => {
    const json = toDocumentJson(defaultSettings(), {
      type: 'doc',
      content: [
        { type: 'image', attrs: { src: 'https://example.com/a.png' } },
        {
          type: 'image',
          attrs: { src: 'data:image/png;base64,iVBORw0KGgo=', alt: 'x' },
        },
      ],
    });

    expect(json.content.content?.length).toBe(1);
    expect(json.content.content?.[0]?.type).toBe('image');
    expect(json.content.content?.[0]?.attrs?.['src']).toContain('data:image/png');
  });

  it('drops empty tables, empty rows and nested tables', () => {
    const json = toDocumentJson(defaultSettings(), {
      type: 'doc',
      content: [
        { type: 'table', content: [] },
        { type: 'table', content: [{ type: 'tableRow', content: [] }] },
        {
          type: 'table',
          content: [
            {
              type: 'tableRow',
              content: [
                {
                  type: 'tableCell',
                  content: [
                    {
                      type: 'table',
                      content: [
                        {
                          type: 'tableRow',
                          content: [{ type: 'tableCell', content: [] }],
                        },
                      ],
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    });

    const blocks = json.content.content ?? [];
    expect(blocks.length).toBe(1);
    expect(blocks[0]?.type).toBe('table');
    const cell = blocks[0]?.content?.[0]?.content?.[0];
    expect(cell?.content).toBeUndefined();
  });

  it('restores backend cells with TipTap align attributes', () => {
    const restored = documentFromJson({
      settings: { pageSize: 'legal' },
      content: {
        type: 'doc',
        content: [
          {
            type: 'table',
            content: [
              {
                type: 'tableRow',
                content: [
                  {
                    type: 'tableCell',
                    attrs: { alignment: 'right' },
                    content: [{ type: 'paragraph' }],
                  },
                ],
              },
            ],
          },
        ],
      },
    });

    expect(restored.settings.pageSize).toBe('legal');
    const cell = restored.content.content?.[0]?.content?.[0]?.content?.[0];
    expect(cell?.attrs).toEqual({ align: 'right' });
  });

  it('rejects malformed, oversized and wrong-version drafts', () => {
    expect(sanitizeDraft(null)).toBeNull();
    expect(sanitizeDraft('')).toBeNull();
    expect(sanitizeDraft('{not json')).toBeNull();

    const valid = JSON.stringify({
      version: DOCUMENT_VERSION,
      savedAt: Date.now(),
      settings: defaultSettings(),
      content: emptyDocument(),
    });

    expect(sanitizeDraft(valid)).not.toBeNull();

    const padded = `${' '.repeat(DRAFT_MAX_BYTES + 1)}${valid}`;
    expect(sanitizeDraft(padded)).toBeNull();

    const wrongVersion = JSON.stringify({
      version: 99,
      savedAt: Date.now(),
      settings: defaultSettings(),
      content: emptyDocument(),
    });
    expect(sanitizeDraft(wrongVersion)).toBeNull();

    const noContent = JSON.stringify({
      version: DOCUMENT_VERSION,
      savedAt: Date.now(),
      settings: defaultSettings(),
    });
    expect(sanitizeDraft(noContent)).toBeNull();
  });

  it('accepts a draft only when the saved timestamp is valid', () => {
    const draft = sanitizeDraft(
      JSON.stringify({
        version: DOCUMENT_VERSION,
        savedAt: 1700000000000,
        settings: { title: 'Recovered' },
        content: {
          type: 'doc',
          content: [
            { type: 'paragraph', content: [{ type: 'text', text: 'Body' }] },
          ],
        },
      }),
    );

    expect(draft?.savedAt).toBe(1700000000000);
    expect(draft?.settings.title).toBe('Recovered');
    expect(documentText(draft?.content)).toBe('Body');
  });

  it('migrates a version 1 draft and fills the version 2 defaults', () => {
    const draft = sanitizeDraft(
      JSON.stringify({
        version: 1,
        savedAt: 1700000000000,
        settings: {
          title: 'Old draft',
          marginsMm: { top: 10, right: 11, bottom: 12, left: 13 },
          fontSizePt: 12,
        },
        content: paragraphDoc('Legacy body'),
      }),
    );

    expect(draft?.version).toBe(DOCUMENT_VERSION);
    expect(draft?.settings.margins).toEqual({
      top: 10,
      right: 11,
      bottom: 12,
      left: 13,
    });
    expect(draft?.settings.fontSizePT).toBe(12);
    expect(draft?.settings.tableOfContents.enabled).toBeFalse();
    expect(draft?.settings.cover.enabled).toBeFalse();
    expect(draft?.settings.template).toBe('');
    expect(documentText(draft?.content)).toBe('Legacy body');
  });

  it('round-trips the version 2 settings through JSON', () => {
    const settings = {
      ...defaultSettings(),
      sectionNumbering: true,
      tableOfContents: { enabled: true, title: 'Index', maxLevel: 2 },
      cover: {
        enabled: true,
        title: 'Cover',
        subtitle: 'Sub',
        author: 'Ada',
        date: '2026-11-30',
      },
      template: 'report' as const,
    };
    const json = toDocumentJson(settings, paragraphDoc('Body'));

    expect(json.settings).toEqual(settings);
    expect(json.version).toBe(2);
    // The wire names are the Go names.
    expect(JSON.stringify(json.settings)).toContain('"fontSizePT"');
    expect(JSON.stringify(json.settings)).toContain('"margins"');
    expect(JSON.stringify(json.settings)).not.toContain('marginsMm');

    const restored = documentFromJson({
      version: 2,
      settings: json.settings,
      content: json.content,
    });
    expect(restored.settings).toEqual(settings);
  });

  it('applies only the scope of a template preset', () => {
    const base = {
      ...defaultSettings(),
      title: 'Keep the title',
      headerText: 'Header',
      footerText: 'Footer',
      orientation: 'landscape' as const,
    };

    const report = applyTemplatePreset(base, 'report');
    expect(report.template).toBe('report');
    expect(report.pageSize).toBe(TEMPLATE_PRESETS.report.pageSize);
    expect(report.margins).toEqual(TEMPLATE_PRESETS.report.margins);
    expect(report.fontFamily).toBe('serif');
    expect(report.fontSizePT).toBe(11);
    expect(report.lineHeight).toBe(1.55);
    expect(report.sectionNumbering).toBeTrue();
    expect(report.tableOfContents.enabled).toBeTrue();
    expect(report.tableOfContents.maxLevel).toBe(2);
    // The cover is enabled, but its title came from the document title.
    expect(report.cover.enabled).toBeTrue();
    expect(report.cover.title).toBe('Keep the title');
    // Outside the preset scope nothing moves.
    expect(report.title).toBe('Keep the title');
    expect(report.headerText).toBe('Header');
    expect(report.footerText).toBe('Footer');
    expect(report.orientation).toBe('landscape');

    const letter = applyTemplatePreset(report, 'letter');
    expect(letter.pageSize).toBe('letter');
    expect(letter.sectionNumbering).toBeFalse();
    expect(letter.tableOfContents.enabled).toBeFalse();
    expect(letter.cover.enabled).toBeFalse();
    expect(letter.title).toBe('Keep the title');

    const cleared = applyTemplatePreset(letter, '');
    expect(cleared.template).toBe('');
    expect(cleared.title).toBe('Keep the title');
    expect(cleared.pageSize).toBe('letter');
  });

  it('keeps a cover title the user already wrote', () => {
    const settings = applyTemplatePreset(
      {
        ...defaultSettings(),
        title: 'Document',
        cover: { ...defaultSettings().cover, title: 'My own cover' },
      },
      'academic',
    );

    expect(settings.cover.enabled).toBeTrue();
    expect(settings.cover.title).toBe('My own cover');
  });

  it('parses only http, https and mailto link targets', () => {
    expect(parseLinkHref('https://example.com/a?b=1')).toBe(
      'https://example.com/a?b=1',
    );
    expect(parseLinkHref('http://example.com')).toBe('http://example.com');
    expect(parseLinkHref('mailto:team@example.com')).toBe(
      'mailto:team@example.com',
    );
    expect(parseLinkHref('  https://example.com  ')).toBe(
      'https://example.com',
    );
    expect(parseLinkHref('')).toBeNull();
    expect(parseLinkHref('javascript:alert(1)')).toBeNull();
    expect(parseLinkHref('ftp://example.com')).toBeNull();
    expect(parseLinkHref('example.com')).toBeNull();
    expect(parseLinkHref('https://exa mple.com')).toBeNull();
  });

  it('sanitizes placeholders and previews the supported ones', () => {
    expect(sanitizePlaceholders('Page {page}/{pages} {title} {date}')).toBe(
      'Page {page}/{pages} {title} {date}',
    );
    expect(sanitizePlaceholders('{nope} {page} {oops')).toBe(
      'nope {page} oops',
    );

    const settings = { ...defaultSettings(), title: 'Report' };
    expect(
      previewPlaceholders('Page {page}/{pages} · {title}', settings),
    ).toBe('Page 1/1 · Report');
  });

  it('exports only allowlisted node and mark types', () => {
    const json = toDocumentJson(defaultSettings(), {
      type: 'doc',
      content: [
        { type: 'customBlock', content: [] },
        {
          type: 'paragraph',
          content: [
            {
              type: 'text',
              text: 'ok',
              marks: [
                ...Array.from(DOCUMENT_MARK_TYPES).map((type) => ({
                  type,
                  attrs:
                    type === 'link'
                      ? { href: 'https://example.com' }
                      : type === 'highlight' || type === 'textStyle'
                        ? { color: '#fff' }
                        : type === 'footnote'
                          ? { text: 'A note' }
                          : undefined,
                })),
                { type: 'sparkles' },
              ],
            },
          ],
        },
      ],
    });

    expect(DOCUMENT_NODE_TYPES.has(json.content.type ?? '')).toBeTrue();
    const marks = json.content.content?.[0]?.content?.[0]?.marks ?? [];
    expect(marks.length).toBe(DOCUMENT_MARK_TYPES.size);
    for (const mark of marks) {
      expect(DOCUMENT_MARK_TYPES.has(mark.type ?? '')).toBeTrue();
    }
    const footnote = marks.find((mark) => mark.type === 'footnote');
    expect(footnote?.attrs?.['text']).toBe('A note');
  });

  it('sanitizes footnote marks and paragraph styles against the allowlists', () => {
    const json = toDocumentJson(defaultSettings(), {
      type: 'doc',
      content: [
        {
          type: 'paragraph',
          attrs: { style: 'LEAD' },
          content: [
            {
              type: 'text',
              text: '1',
              marks: [{ type: 'footnote', attrs: { text: '  A footnote  ' } }],
            },
          ],
        },
        {
          type: 'paragraph',
          attrs: { style: 'fancy' },
          content: [{ type: 'text', text: 'Body' }],
        },
        {
          type: 'paragraph',
          attrs: { style: 'normal' },
          content: [{ type: 'text', text: 'Normal' }],
        },
        {
          type: 'paragraph',
          content: [
            {
              type: 'text',
              text: '2',
              marks: [{ type: 'footnote', attrs: { text: '   ' } }],
            },
          ],
        },
      ],
    });

    const blocks = json.content.content ?? [];
    expect(blocks[0]?.attrs?.['style']).toBe('lead');
    expect(blocks[0]?.content?.[0]?.marks).toEqual([
      { type: 'footnote', attrs: { text: 'A footnote' } },
    ]);
    // Unknown styles collapse to `normal`, which the backend treats as unset.
    expect(blocks[1]?.attrs).toBeUndefined();
    expect(blocks[2]?.attrs).toBeUndefined();
    // A footnote without text is dropped instead of failing export validation.
    expect(blocks[3]?.content?.[0]?.marks).toBeUndefined();
    expect(DOCUMENT_PARAGRAPH_STYLES.has('lead')).toBeTrue();
    expect(DOCUMENT_MARK_TYPES.has('footnote')).toBeTrue();
  });

  it('caps footnote text at the backend limit', () => {
    expect(normalizeFootnoteText('  short note  ')).toBe('short note');
    expect(normalizeFootnoteText('x'.repeat(FOOTNOTE_TEXT_MAX + 20)).length).toBe(
      FOOTNOTE_TEXT_MAX,
    );
    expect(normalizeFootnoteText('bad\u0000text')).toBe('badtext');
  });

  it('numbers the next footnote past the highest reference', () => {
    const reference = (text: string, note = text) => ({
      type: 'text',
      text,
      marks: [{ type: 'footnote', attrs: { text: note } }],
    });

    expect(nextFootnoteNumber(emptyDocument())).toBe(1);
    expect(
      nextFootnoteNumber({
        type: 'doc',
        content: [
          { type: 'paragraph', content: [reference('1'), reference('2')] },
        ],
      }),
    ).toBe(3);
    expect(
      nextFootnoteNumber({
        type: 'doc',
        content: [{ type: 'paragraph', content: [reference('2')] }],
      }),
    ).toBe(3);
    expect(
      nextFootnoteNumber({
        type: 'doc',
        content: [
          {
            type: 'paragraph',
            content: [
              {
                type: 'text',
                text: 'marked',
                marks: [{ type: 'footnote', attrs: { text: 'Long note' } }],
              },
            ],
          },
        ],
      }),
    ).toBe(2);
  });

  it('lists the document headings for the preview', () => {
    const headings = documentHeadings({
      type: 'doc',
      content: [
        {
          type: 'heading',
          attrs: { level: 1 },
          content: [{ type: 'text', text: 'Chapter one' }],
        },
        {
          type: 'blockquote',
          content: [
            {
              type: 'heading',
              attrs: { level: 2 },
              content: [{ type: 'text', text: 'Nested  heading' }],
            },
          ],
        },
        {
          type: 'heading',
          attrs: { level: 9 },
          content: [{ type: 'text', text: 'Clamped' }],
        },
        {
          type: 'heading',
          attrs: { level: 2 },
          content: [{ type: 'text', text: '   ' }],
        },
      ],
    });

    expect(headings).toEqual([
      { level: 1, text: 'Chapter one' },
      { level: 2, text: 'Nested heading' },
      { level: 3, text: 'Clamped' },
    ]);
  });

  it('coerces paragraph styles', () => {
    expect(normalizeParagraphStyle('Lead')).toBe('lead');
    expect(normalizeParagraphStyle('caption')).toBe('caption');
    expect(normalizeParagraphStyle('normal')).toBe('normal');
    expect(normalizeParagraphStyle('fancy')).toBe('normal');
    expect(normalizeParagraphStyle(undefined)).toBe('normal');
  });

  it('uses the documented draft key', () => {
    expect(DOCUMENT_DRAFT_KEY).toBe('ff-document-draft');
  });
});
