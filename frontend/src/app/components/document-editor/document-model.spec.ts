import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_MARK_TYPES,
  DOCUMENT_NODE_TYPES,
  DOCUMENT_VERSION,
  DRAFT_MAX_BYTES,
  countCharacters,
  countWords,
  defaultSettings,
  documentFromJson,
  documentText,
  emptyDocument,
  normalizeSettings,
  paperSizePx,
  parseLinkHref,
  previewPlaceholders,
  readingMinutes,
  sanitizeDraft,
  sanitizePlaceholders,
  toDocumentJson,
} from './document-model';

describe('document-model', () => {
  it('exposes the backend defaults', () => {
    const settings = defaultSettings();

    expect(settings.pageSize).toBe('a4');
    expect(settings.orientation).toBe('portrait');
    expect(settings.marginsMm).toEqual({
      top: 20,
      right: 15,
      bottom: 18,
      left: 15,
    });
    expect(settings.fontFamily).toBe('sans');
    expect(settings.fontSizePt).toBe(11);
    expect(settings.lineHeight).toBe(1.5);
  });

  it('normalizes unknown values and clamps the numeric limits', () => {
    const settings = normalizeSettings({
      title: 'A title',
      pageSize: 'A3',
      orientation: 'sideways',
      marginsMm: { top: -5, right: 400, bottom: 10.46, left: '12' },
      fontFamily: 'comic',
      fontSizePt: 300,
      lineHeight: 0.1,
    });

    expect(settings.pageSize).toBe('a4');
    expect(settings.orientation).toBe('portrait');
    expect(settings.marginsMm).toEqual({
      top: 0,
      right: 100,
      bottom: 10.5,
      left: 12,
    });
    expect(settings.fontFamily).toBe('sans');
    expect(settings.fontSizePt).toBe(72);
    expect(settings.lineHeight).toBe(0.8);
  });

  it('mirrors the backend rule for four zero margins', () => {
    const settings = normalizeSettings({
      marginsMm: { top: 0, right: 0, bottom: 0, left: 0 },
    });

    expect(settings.marginsMm).toEqual({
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
        fontSizePt: 999,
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
    expect(json.settings.fontSizePt).toBe(72);
    expect(json.settings.footerText).toBe('Page {page} — bogus — unclosed');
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
  });

  it('uses the documented draft key', () => {
    expect(DOCUMENT_DRAFT_KEY).toBe('ff-document-draft');
  });
});
