import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Editor } from '@tiptap/core';

import { createDocumentExtensions } from './document-editor';
import { DocumentToolbar } from './document-toolbar';

describe('DocumentToolbar', () => {
  let fixture: ComponentFixture<DocumentToolbar>;
  let editor: Editor;
  let host: HTMLElement;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [DocumentToolbar],
    }).compileComponents();

    host = document.createElement('div');
    document.body.appendChild(host);
    editor = new Editor({
      element: host,
      extensions: createDocumentExtensions(),
      content: '<p>Toolbar probe</p>',
    });

    fixture = TestBed.createComponent(DocumentToolbar);
    fixture.componentRef.setInput('editor', editor);
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    editor.destroy();
    host.remove();
  });

  it('reflects and toggles the bold mark', () => {
    editor.commands.selectAll();
    fixture.detectChanges();

    const button = fixture.nativeElement.querySelector(
      '[data-action="bold"]',
    ) as HTMLButtonElement;
    expect(button.getAttribute('aria-pressed')).toBe('false');

    button.click();
    fixture.detectChanges();

    expect(editor.isActive('bold')).toBeTrue();
    expect(button.getAttribute('aria-pressed')).toBe('true');

    button.click();
    fixture.detectChanges();
    expect(editor.isActive('bold')).toBeFalse();
  });

  it('switches the block type from the select', () => {
    const select = fixture.nativeElement.querySelector(
      '[data-testid="block-type"]',
    ) as HTMLSelectElement;

    select.value = '3';
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(editor.isActive('heading', { level: 3 })).toBeTrue();
    expect(select.value).toBe('3');
  });

  it('emits imageRequested when the image button is used', () => {
    let requested = 0;
    fixture.componentInstance.imageRequested.subscribe(() => {
      requested += 1;
    });

    (
      fixture.nativeElement.querySelector(
        '[data-action="image"]',
      ) as HTMLButtonElement
    ).click();

    expect(requested).toBe(1);
  });

  it('keeps the link dialog closed until asked', () => {
    expect(
      fixture.nativeElement.querySelector('[data-testid="link-dialog"]'),
    ).toBeNull();

    (
      fixture.nativeElement.querySelector(
        '[data-action="link"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="link-dialog"]'),
    ).not.toBeNull();
  });
});
