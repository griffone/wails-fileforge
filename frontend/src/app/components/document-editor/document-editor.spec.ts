import {
  ComponentFixture,
  TestBed,
  fakeAsync,
  tick,
} from '@angular/core/testing';
import type { Editor, JSONContent } from '@tiptap/core';
import { CellSelection } from '@tiptap/pm/tables';

import { DocumentEditor } from './document-editor';
import type { DocumentExportFormat } from './document-editor';
import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_MARK_TYPES,
  DOCUMENT_NODE_TYPES,
  DOCUMENT_VERSION,
  defaultSettings,
  type DocumentSettings,
} from './document-model';
import { Wails } from '../../services/wails';
import type {
  DocumentExportResponse,
  DocumentImageResponse,
  DocumentOpenResponse,
  DocumentSaveResponse,
} from '../../services/wails';

function paragraph(text: string): JSONContent {
  return {
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  };
}

function openResponse(
  overrides: Partial<DocumentOpenResponse> = {},
): DocumentOpenResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    content: '',
    ...overrides,
  };
}

function saveResponse(
  overrides: Partial<DocumentSaveResponse> = {},
): DocumentSaveResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    ...overrides,
  };
}

function exportResponse(
  overrides: Partial<DocumentExportResponse> = {},
): DocumentExportResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    assetsDir: '',
    ...overrides,
  };
}

function imageResponse(
  overrides: Partial<DocumentImageResponse> = {},
): DocumentImageResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    dataUrl: '',
    name: '',
    mimeType: '',
    width: 0,
    height: 0,
    sizeBytes: 0,
    ...overrides,
  };
}

describe('DocumentEditor', () => {
  let fixture: ComponentFixture<DocumentEditor>;
  let component: DocumentEditor;
  let wails: jasmine.SpyObj<Wails>;

  beforeEach(async () => {
    localStorage.removeItem(DOCUMENT_DRAFT_KEY);
    wails = jasmine.createSpyObj<Wails>('Wails', [
      'openDocument',
      'saveDocument',
      'exportDocument',
      'pickDocumentImage',
      'revealInFolder',
    ]);
    wails.openDocument.and.resolveTo(openResponse({ canceled: true }));
    wails.saveDocument.and.resolveTo(saveResponse({ canceled: true }));
    wails.exportDocument.and.resolveTo(exportResponse({ canceled: true }));
    wails.pickDocumentImage.and.resolveTo(imageResponse({ canceled: true }));
    wails.revealInFolder.and.resolveTo({ success: true, message: 'ok' });

    await TestBed.configureTestingModule({
      imports: [DocumentEditor],
      providers: [{ provide: Wails, useValue: wails }],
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

  describe('file flows', () => {
    function noticeText(): string {
      return (
        fixture.nativeElement.querySelector('[data-testid="notice-text"]')
          ?.textContent ?? ''
      ).trim();
    }

    function fileName(): string {
      return (
        fixture.nativeElement.querySelector('[data-testid="file-name"]')
          ?.textContent ?? ''
      ).trim();
    }

    function docText(): string {
      return component.currentJson().content.content?.[0]?.content?.[0]?.text ?? '';
    }

    function makeDirty(text = 'Edited body'): void {
      editor().commands.setContent(paragraph(text));
      fixture.detectChanges();
      expect(component.dirty()).toBeTrue();
    }

    it('loads an opened document and shows its file name', async () => {
      wails.openDocument.and.resolveTo(
        openResponse({
          path: '/home/ivan/notes.ffdoc',
          content: JSON.stringify({
            version: DOCUMENT_VERSION,
            settings: { title: 'Opened notes' },
            content: paragraph('Opened body'),
          }),
        }),
      );

      await component.requestOpen();
      fixture.detectChanges();

      expect(docText()).toBe('Opened body');
      expect(component.settings().title).toBe('Opened notes');
      expect(component.filePath()).toBe('/home/ivan/notes.ffdoc');
      expect(fileName()).toBe('notes.ffdoc');
      expect(component.dirty()).toBeFalse();
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
      expect(noticeText()).toBe('Opened notes.ffdoc.');
    });

    it('does nothing when the open dialog is canceled', async () => {
      makeDirty('Keep this');

      await component.requestOpen();
      fixture.detectChanges();

      expect(docText()).toBe('Keep this');
      expect(component.filePath()).toBe('');
      expect(component.notice()).toBeNull();
      expect(fileName()).toBe('Untitled');
    });

    it('shows the error message when opening fails', async () => {
      wails.openDocument.and.resolveTo(
        openResponse({ success: false, message: 'Not a document' }),
      );

      await component.requestOpen();
      fixture.detectChanges();

      expect(component.notice()?.tone).toBe('error');
      expect(noticeText()).toBe('Not a document');
      expect(component.dirty()).toBeFalse();
    });

    it('saves the current JSON to the current path and clears the draft', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Saved body');
      localStorage.setItem(DOCUMENT_DRAFT_KEY, '{"version":1}');
      wails.saveDocument.and.resolveTo(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      const saved = await component.requestSave();
      fixture.detectChanges();

      expect(saved).toBeTrue();
      const request = wails.saveDocument.calls.mostRecent().args[0];
      expect(request.path).toBe('/home/ivan/notes.ffdoc');
      expect(JSON.parse(request.content)).toEqual(component.currentJson());
      expect(component.dirty()).toBeFalse();
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
      expect(noticeText()).toBe('Saved to notes.ffdoc.');
      expect(fileName()).toBe('notes.ffdoc');
    });

    it('save as always sends an empty path and adopts the new file', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty();
      wails.saveDocument.and.resolveTo(
        saveResponse({ path: '/home/ivan/copy.ffdoc' }),
      );

      await component.requestSaveAs();
      fixture.detectChanges();

      expect(wails.saveDocument.calls.mostRecent().args[0].path).toBe('');
      expect(component.filePath()).toBe('/home/ivan/copy.ffdoc');
      expect(component.dirty()).toBeFalse();
    });

    it('keeps the document dirty when the save dialog is canceled', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty();
      wails.saveDocument.and.resolveTo(saveResponse({ canceled: true }));

      const saved = await component.requestSave();
      fixture.detectChanges();

      expect(saved).toBeFalse();
      expect(component.dirty()).toBeTrue();
      expect(component.notice()).toBeNull();
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
    });

    it('wires each export menu item to its format', () => {
      const exportSpy = spyOn(component, 'exportAs').and.resolveTo();
      const formats: Array<[string, DocumentExportFormat]> = [
        ['export-md', 'md'],
        ['export-docx', 'docx'],
        ['export-pdf', 'pdf'],
      ];

      click('[data-action="export-menu"]');
      for (const [action, format] of formats) {
        click(`[data-action="${action}"]`);
        expect(exportSpy).toHaveBeenCalledWith(format);
      }
    });

    it('shows the export path and reveals it in the folder', async () => {
      wails.exportDocument.and.resolveTo(
        exportResponse({
          path: '/home/ivan/out/notes.md',
          assetsDir: '/home/ivan/out/notes.assets',
        }),
      );

      await component.exportAs('md');
      fixture.detectChanges();

      expect(wails.exportDocument.calls.mostRecent().args[0].format).toBe('md');
      expect(
        fixture.nativeElement.querySelector('[data-testid="export-path"]')
          ?.textContent,
      ).toContain('/home/ivan/out/notes.md');
      expect(
        fixture.nativeElement.querySelector('[data-testid="export-assets"]')
          ?.textContent,
      ).toContain('/home/ivan/out/notes.assets');

      click('[data-action="reveal-export"]');
      expect(wails.revealInFolder).toHaveBeenCalledWith('/home/ivan/out/notes.md');
    });

    it('shows the error message when an export fails', async () => {
      wails.exportDocument.and.resolveTo(
        exportResponse({ success: false, message: 'Disk full' }),
      );

      await component.exportAs('pdf');
      fixture.detectChanges();

      expect(component.notice()?.tone).toBe('error');
      expect(noticeText()).toBe('Disk full');
      expect(component.lastExport()).toBeNull();
    });

    it('inserts the picked image with its width', async () => {
      wails.pickDocumentImage.and.resolveTo(
        imageResponse({
          dataUrl: 'data:image/png;base64,iVBORw0KGgo=',
          width: 320,
          height: 200,
        }),
      );

      await component.pickImage();
      fixture.detectChanges();

      const image = topNodes().find((node) => node.type === 'image');
      expect(image?.attrs?.['src']).toBe('data:image/png;base64,iVBORw0KGgo=');
      expect(image?.attrs?.['width']).toBe(320);
    });

    it('leaves the document untouched when the image picker is canceled', async () => {
      makeDirty('No image');
      const before = JSON.stringify(component.currentJson().content);

      await component.pickImage();
      fixture.detectChanges();

      expect(JSON.stringify(component.currentJson().content)).toBe(before);
      expect(topNodes().some((node) => node.type === 'image')).toBeFalse();
      expect(component.notice()).toBeNull();
    });

    it('opens the unsaved dialog on New and saves before starting over', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Unsaved body');
      wails.saveDocument.and.resolveTo(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      component.requestNew();
      fixture.detectChanges();
      expect(component.unsavedOpen()).toBeTrue();
      expect(
        fixture.nativeElement.querySelector('[data-testid="unsaved-dialog"]'),
      ).not.toBeNull();

      await component.confirmSaveAndContinue();
      fixture.detectChanges();

      expect(wails.saveDocument).toHaveBeenCalled();
      expect(component.unsavedOpen()).toBeFalse();
      expect(component.dirty()).toBeFalse();
      expect(component.filePath()).toBe('');
      expect(docText()).toBe('');
      expect(topNodes()[0]?.content).toBeUndefined();
    });

    it('discards the edits without saving when Discard is chosen', () => {
      makeDirty('Discard me');

      component.requestNew();
      fixture.detectChanges();
      expect(component.unsavedOpen()).toBeTrue();

      component.discardAndContinue();
      fixture.detectChanges();

      expect(wails.saveDocument).not.toHaveBeenCalled();
      expect(component.unsavedOpen()).toBeFalse();
      expect(component.dirty()).toBeFalse();
      expect(docText()).toBe('');
    });

    it('keeps the document and the dirty state when Cancel is chosen', async () => {
      makeDirty('Stay here');

      await component.requestOpen();
      fixture.detectChanges();
      expect(component.unsavedOpen()).toBeTrue();

      click('[data-action="unsaved-cancel"]');
      fixture.detectChanges();

      expect(component.unsavedOpen()).toBeFalse();
      expect(component.dirty()).toBeTrue();
      expect(docText()).toBe('Stay here');
      expect(wails.openDocument).not.toHaveBeenCalled();
    });

    it('resolves the route guard after saving from the dialog', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Leaving');
      wails.saveDocument.and.resolveTo(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      const leaving = component.canLeave();
      fixture.detectChanges();
      expect(component.unsavedOpen()).toBeTrue();

      await component.confirmSaveAndContinue();

      expect(await leaving).toBeTrue();
      expect(wails.saveDocument).toHaveBeenCalled();
    });

    it('resolves the route guard as false when the dialog is canceled', async () => {
      makeDirty('Not leaving');

      const leaving = component.canLeave();
      fixture.detectChanges();
      expect(component.unsavedOpen()).toBeTrue();

      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
      );
      fixture.detectChanges();

      expect(component.unsavedOpen()).toBeFalse();
      expect(await leaving).toBeFalse();
      expect(component.dirty()).toBeTrue();
    });

    it('routes Ctrl+S, Ctrl+Shift+S and Ctrl+O to their flows', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      wails.saveDocument.and.resolveTo(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );
      wails.openDocument.and.resolveTo(openResponse({ canceled: true }));

      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }),
      );
      await Promise.resolve();
      expect(wails.saveDocument.calls.mostRecent().args[0].path).toBe(
        '/home/ivan/notes.ffdoc',
      );

      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 's',
          ctrlKey: true,
          shiftKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(wails.saveDocument.calls.mostRecent().args[0].path).toBe('');

      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'o', ctrlKey: true, bubbles: true }),
      );
      await Promise.resolve();
      expect(wails.openDocument).toHaveBeenCalled();

      wails.saveDocument.calls.reset();
      wails.openDocument.calls.reset();
      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'n', ctrlKey: true, bubbles: true }),
      );
      await Promise.resolve();
      expect(wails.saveDocument).not.toHaveBeenCalled();
      expect(wails.openDocument).not.toHaveBeenCalled();
    });
  });
});
