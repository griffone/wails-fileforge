import {
  ComponentFixture,
  TestBed,
  fakeAsync,
  tick,
} from '@angular/core/testing';
import type { Editor, JSONContent } from '@tiptap/core';
import { CellSelection } from '@tiptap/pm/tables';

import { DocumentEditor } from './document-editor';
import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_MARK_TYPES,
  DOCUMENT_NODE_TYPES,
  DOCUMENT_VERSION,
  defaultSettings,
  type DocumentSettings,
} from './document-model';

function paragraph(text: string): JSONContent {
  return {
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  };
}

describe('DocumentEditor', () => {
  let fixture: ComponentFixture<DocumentEditor>;
  let component: DocumentEditor;

  beforeEach(async () => {
    localStorage.removeItem(DOCUMENT_DRAFT_KEY);
    await TestBed.configureTestingModule({
      imports: [DocumentEditor],
    }).compileComponents();

    fixture = TestBed.createComponent(DocumentEditor);
    fixture.detectChanges();
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    localStorage.removeItem(DOCUMENT_DRAFT_KEY);
  });

  function editor(): Editor {
    const instance = component.editor();
    expect(instance).withContext('editor instance').not.toBeNull();
    return instance as Editor;
  }

  function click(selector: string): void {
    const element = fixture.nativeElement.querySelector(
      selector,
    ) as HTMLElement | null;
    expect(element).withContext(selector).not.toBeNull();
    element?.click();
    fixture.detectChanges();
  }

  function topNodes(): JSONContent[] {
    return component.currentJson().content.content ?? [];
  }

  function marksOfFirstText(): string[] {
    return (topNodes()[0]?.content?.[0]?.marks ?? []).map(
      (mark) => mark.type ?? '',
    );
  }

  function setDocText(text: string): void {
    const instance = editor();
    instance.commands.setContent(paragraph(text));
    instance.commands.selectAll();
    fixture.detectChanges();
  }

  function selectBlockType(value: string): void {
    const select = fixture.nativeElement.querySelector(
      '[data-testid="block-type"]',
    ) as HTMLSelectElement;
    select.value = value;
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  }

  it('mounts with an empty autofocused document', () => {
    expect(component.editor()).not.toBeNull();
    expect(topNodes()[0]?.type).toBe('paragraph');
    expect(component.dirty()).toBeFalse();
    expect(component.draftRestored()).toBeFalse();
    expect(component.zoom()).toBe(100);
  });

  it('toggles bold, italic and underline marks in the JSON', () => {
    setDocText('Marks');

    click('[data-action="bold"]');
    expect(marksOfFirstText()).toEqual(['bold']);

    click('[data-action="bold"]');
    expect(marksOfFirstText()).toEqual([]);

    click('[data-action="italic"]');
    click('[data-action="underline"]');
    expect(marksOfFirstText()).toEqual(['italic', 'underline']);
  });

  it('changes the block type from the select', () => {
    setDocText('Heading');

    selectBlockType('2');

    expect(topNodes()[0]?.type).toBe('heading');
    expect(topNodes()[0]?.attrs?.['level']).toBe(2);

    selectBlockType('paragraph');
    expect(topNodes()[0]?.type).toBe('paragraph');
  });

  it('applies alignment as a textAlign attribute', () => {
    setDocText('Aligned');

    click('[data-action="align-center"]');
    expect(topNodes()[0]?.attrs?.['textAlign']).toBe('center');

    click('[data-action="align-right"]');
    expect(topNodes()[0]?.attrs?.['textAlign']).toBe('right');
  });

  it('creates bullet, ordered and task lists', () => {
    setDocText('Item');
    click('[data-action="bullet-list"]');
    expect(topNodes()[0]?.type).toBe('bulletList');

    setDocText('Item');
    click('[data-action="ordered-list"]');
    expect(topNodes()[0]?.type).toBe('orderedList');

    setDocText('Item');
    click('[data-action="task-list"]');
    expect(topNodes()[0]?.type).toBe('taskList');
    expect(topNodes()[0]?.content?.[0]?.type).toBe('taskItem');
  });

  it('creates blockquotes, code blocks and horizontal rules', () => {
    setDocText('Quote');
    click('[data-action="blockquote"]');
    expect(topNodes()[0]?.type).toBe('blockquote');

    setDocText('code');
    click('[data-action="code-block"]');
    expect(topNodes()[0]?.type).toBe('codeBlock');

    editor().commands.setTextSelection(1);
    click('[data-action="horizontal-rule"]');
    expect(topNodes().map((node) => node.type)).toContain('horizontalRule');
  });

  it('inserts a 3x3 table through the table menu', () => {
    setDocText('Table');
    click('[data-action="table-menu"]');
    click('[data-action="insert-table"]');

    const table = topNodes()[0];
    expect(table?.type).toBe('table');
    expect(table?.content?.length).toBe(3);
    expect(table?.content?.[0]?.content?.length).toBe(3);
    expect(table?.content?.[0]?.content?.[0]?.type).toBe('tableCell');
  });

  it('merges cells and exports colspan without colwidth', () => {
    component.loadDocument({
      settings: defaultSettings(),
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
                    content: [{ type: 'paragraph', content: [{ type: 'text', text: 'A' }] }],
                  },
                  {
                    type: 'tableCell',
                    content: [{ type: 'paragraph', content: [{ type: 'text', text: 'B' }] }],
                  },
                ],
              },
            ],
          },
        ],
      },
    });

    const instance = editor();
    const positions: number[] = [];
    instance.state.doc.descendants((node, position) => {
      if (node.type.name === 'tableCell') {
        positions.push(position);
      }
    });
    expect(positions.length).toBe(2);

    instance.view.dispatch(
      instance.state.tr.setSelection(
        new CellSelection(
          instance.state.doc.resolve(positions[0]),
          instance.state.doc.resolve(positions[1]),
        ),
      ),
    );
    fixture.detectChanges();

    click('[data-action="table-menu"]');
    click('[data-action="merge-cells"]');

    const row = topNodes()[0]?.content?.[0];
    expect(row?.content?.length).toBe(1);
    expect(row?.content?.[0]?.attrs?.['colspan']).toBe(2);
    expect(row?.content?.[0]?.attrs?.['colwidth']).toBeUndefined();
  });

  it('accepts only valid URLs in the link dialog', () => {
    setDocText('A link');
    click('[data-action="link"]');

    const input = fixture.nativeElement.querySelector(
      '[data-testid="link-input"]',
    ) as HTMLInputElement;
    input.value = 'javascript:alert(1)';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    click('[data-action="apply-link"]');

    expect(
      fixture.nativeElement.querySelector('.tb-link-error'),
    ).not.toBeNull();
    expect(marksOfFirstText()).toEqual([]);

    input.value = 'https://example.com/docs';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    click('[data-action="apply-link"]');

    const marks = topNodes()[0]?.content?.[0]?.marks ?? [];
    expect(marks.map((mark) => mark.type)).toEqual(['link']);
    expect(marks[0]?.attrs?.['href']).toBe('https://example.com/docs');
  });

  it('inserts a page break at the top level', () => {
    setDocText('Before the break');
    editor().commands.setTextSelection(7);
    click('[data-action="page-break"]');

    const types = topNodes().map((node) => node.type);
    expect(types).toContain('pageBreak');
    expect(types[0]).toBe('paragraph');
  });

  it('inserts a page break on Ctrl+Enter', () => {
    setDocText('Keyboard');
    editor().view.dom.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Enter',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    fixture.detectChanges();

    expect(topNodes().map((node) => node.type)).toContain('pageBreak');
  });

  it('inserts an image from a data URL', () => {
    component.insertImage('data:image/png;base64,iVBORw0KGgo=');
    fixture.detectChanges();

    const image = topNodes().find((node) => node.type === 'image');
    expect(image).toBeDefined();
    expect(image?.attrs?.['src']).toBe('data:image/png;base64,iVBORw0KGgo=');
  });

  it('rejects remote image sources', () => {
    component.insertImage('https://example.com/remote.png');
    fixture.detectChanges();

    expect(topNodes().some((node) => node.type === 'image')).toBeFalse();
  });

  it('updates the word and character counters', () => {
    setDocText('Hello world');
    expect(component.words()).toBe(2);
    expect(component.characters()).toBe(11);
    expect(component.readingTime()).toBe(1);

    setDocText('Café 你好');
    expect(component.words()).toBe(3);
    expect(component.characters()).toBe(7);
  });

  it('applies settings to the paper CSS variables and the JSON', () => {
    const next: DocumentSettings = {
      ...defaultSettings(),
      title: 'Field notes',
      pageSize: 'letter',
      fontFamily: 'mono',
      fontSizePt: 14,
      lineHeight: 1.8,
    };

    component.updateSettings(next);
    fixture.detectChanges();

    const paper = fixture.nativeElement.querySelector(
      '[data-testid="paper"]',
    ) as HTMLElement;
    expect(paper.style.getPropertyValue('--doc-font-size')).toBe('14pt');
    expect(paper.style.getPropertyValue('--doc-font-family')).toContain(
      'IBM Plex Mono',
    );
    expect(paper.style.getPropertyValue('--doc-line-height')).toBe('1.8');
    expect(paper.style.getPropertyValue('--paper-width')).toBeTruthy();
    expect(component.currentJson().settings.fontSizePt).toBe(14);
    expect(component.currentJson().settings.pageSize).toBe('letter');
    expect(component.dirty()).toBeTrue();
  });

  it('updates the paper when the page setup panel changes', () => {
    const paper = fixture.nativeElement.querySelector(
      '[data-testid="paper"]',
    ) as HTMLElement;
    const before = paper.style.getPropertyValue('--paper-width');

    const select = fixture.nativeElement.querySelector(
      '[data-testid="setting-page-size"]',
    ) as HTMLSelectElement;
    select.value = 'legal';
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(component.settings().pageSize).toBe('legal');
    expect(paper.style.getPropertyValue('--paper-width')).not.toBe(before);
    expect(component.currentJson().settings.pageSize).toBe('legal');
    expect(component.dirty()).toBeTrue();
  });

  it('renders header and footer previews with placeholders', () => {
    component.updateSettings({
      ...defaultSettings(),
      title: 'Report',
      headerText: '{title}',
      footerText: 'Page {page} of {pages}',
    });
    fixture.detectChanges();

    const header = fixture.nativeElement.querySelector(
      '[data-testid="paper-header"]',
    ) as HTMLElement;
    const footer = fixture.nativeElement.querySelector(
      '[data-testid="paper-footer"]',
    ) as HTMLElement;
    expect(header.textContent?.trim()).toBe('Report');
    expect(footer.textContent?.trim()).toBe('Page 1 of 1');
  });

  it('clamps the zoom at 50 and 150 percent', () => {
    component.setZoom(10);
    expect(component.zoom()).toBe(50);

    component.setZoom(999);
    expect(component.zoom()).toBe(150);

    component.setZoom(100);
    fixture.detectChanges();
    click('[data-action="zoom-in"]');
    expect(component.zoom()).toBe(110);
    expect(
      (
        fixture.nativeElement.querySelector(
          '[data-testid="zoom-label"]',
        ) as HTMLElement
      ).textContent,
    ).toContain('110%');

    component.setZoom(150);
    fixture.detectChanges();
    const zoomIn = fixture.nativeElement.querySelector(
      '[data-action="zoom-in"]',
    ) as HTMLButtonElement;
    expect(zoomIn.disabled).toBeTrue();
  });

  it('emits saveRequested on Ctrl+S', () => {
    let saves = 0;
    component.saveRequested.subscribe(() => {
      saves += 1;
    });

    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }),
    );

    expect(saves).toBe(1);
  });

  it('marks the document dirty on edits and emits dirtyChange', () => {
    const changes: boolean[] = [];
    component.dirtyChange.subscribe((dirty) => changes.push(dirty));

    editor().commands.insertContent('Typed');
    fixture.detectChanges();

    expect(component.dirty()).toBeTrue();
    expect(changes).toEqual([true]);
  });

  it('autosaves after the debounce and restores on the next mount', fakeAsync(() => {
    editor().commands.setContent(paragraph('Autosaved body'));
    tick(700);
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();

    tick(100);
    const raw = localStorage.getItem(DOCUMENT_DRAFT_KEY);
    expect(raw).toBeTruthy();
    const payload = JSON.parse(raw as string) as {
      version: number;
      savedAt: number;
      content: JSONContent;
    };
    expect(payload.version).toBe(DOCUMENT_VERSION);
    expect(payload.savedAt).toBeGreaterThan(0);

    fixture.destroy();
    fixture = TestBed.createComponent(DocumentEditor);
    fixture.detectChanges();
    component = fixture.componentInstance;
    fixture.detectChanges();

    expect(component.draftRestored()).toBeTrue();
    expect(component.currentJson().content.content?.[0]?.content?.[0]?.text).toBe(
      'Autosaved body',
    );

    tick();
  }));

  it('dismisses the restored draft banner without losing content', fakeAsync(() => {
    editor().commands.setContent(paragraph('Keep me'));
    tick(800);

    fixture.destroy();
    fixture = TestBed.createComponent(DocumentEditor);
    fixture.detectChanges();
    component = fixture.componentInstance;
    fixture.detectChanges();

    expect(component.draftRestored()).toBeTrue();
    click('[data-action="dismiss-draft"]');
    expect(component.draftRestored()).toBeFalse();
    expect(component.currentJson().content.content?.[0]?.content?.[0]?.text).toBe(
      'Keep me',
    );

    tick();
  }));

  it('starts a new document and clears the stored draft', fakeAsync(() => {
    editor().commands.setContent(paragraph('Throwaway'));
    tick(800);
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeTruthy();

    component.newDocument();
    fixture.detectChanges();

    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
    expect(component.dirty()).toBeFalse();
    expect(component.draftRestored()).toBeFalse();
    expect(topNodes()[0]?.type).toBe('paragraph');
    expect(topNodes()[0]?.content).toBeUndefined();
    expect(component.settings().title).toBe('');
  }));

  it('loads a document and reports it as saved', () => {
    component.loadDocument({
      version: DOCUMENT_VERSION,
      settings: { title: 'Loaded', pageSize: 'legal' },
      content: {
        type: 'doc',
        content: [
          {
            type: 'heading',
            attrs: { level: 1 },
            content: [{ type: 'text', text: 'Title' }],
          },
        ],
      },
    });
    fixture.detectChanges();

    expect(component.settings().title).toBe('Loaded');
    expect(topNodes()[0]?.type).toBe('heading');
    expect(component.dirty()).toBeFalse();
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
  });

  it('never produces nodes or marks outside the backend allowlist', () => {
    setDocText('Everything');
    click('[data-action="bold"]');
    click('[data-action="italic"]');
    click('[data-action="text-color"]');
    click('[data-color="#b45309"]');
    editor().commands.setTextSelection(editor().state.doc.content.size - 1);
    click('[data-action="table-menu"]');
    click('[data-action="insert-table"]');
    component.insertImage('data:image/png;base64,iVBORw0KGgo=');
    component.insertImage('data:image/gif;base64,R0lGODlhAQABAA==');

    const types: string[] = [];
    const marks: string[] = [];
    const walk = (node: JSONContent): void => {
      if (node.type) {
        types.push(node.type);
        expect(DOCUMENT_NODE_TYPES.has(node.type))
          .withContext(`node ${node.type}`)
          .toBeTrue();
      }
      for (const mark of node.marks ?? []) {
        marks.push(mark.type ?? '');
        expect(DOCUMENT_MARK_TYPES.has(mark.type ?? ''))
          .withContext(`mark ${mark.type}`)
          .toBeTrue();
      }
      for (const child of node.content ?? []) {
        walk(child);
      }
    };
    walk(component.currentJson().content);

    expect(types).toContain('table');
    expect(types).toContain('image');
    expect(marks).toContain('bold');
    expect(marks).toContain('textStyle');
  });
});
