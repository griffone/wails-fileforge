import {
  Component,
  ElementRef,
  HostListener,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import type { Editor } from '@tiptap/core';
import {
  Bold,
  ChevronDown,
  Code,
  Columns3,
  Eraser,
  Highlighter,
  ImagePlus,
  Italic,
  Link,
  List,
  ListOrdered,
  ListTodo,
  LucideAngularModule,
  Minus,
  Palette,
  Pilcrow,
  Quote,
  Redo2,
  RemoveFormatting,
  Rows3,
  SeparatorHorizontal,
  SquareCode,
  Strikethrough,
  Superscript,
  Table,
  TableCellsMerge,
  TableCellsSplit,
  TextAlignCenter,
  TextAlignEnd,
  TextAlignJustify,
  TextAlignStart,
  Trash2,
  Underline,
  Undo2,
  X,
} from 'lucide-angular';

import { I18nService } from '../../services/i18n.service';
import {
  FOOTNOTE_TEXT_MAX,
  PARAGRAPH_STYLES,
  nextFootnoteNumber,
  normalizeFootnoteText,
  normalizeParagraphStyle,
  parseLinkHref,
  type ParagraphStyle,
} from './document-model';

type Alignment = 'left' | 'center' | 'right' | 'justify';

interface Swatch {
  label: string;
  value: string;
}

/** Text colours stay in a small, legible palette in the paper's ink world. */
const TEXT_COLORS: readonly Swatch[] = [
  { label: 'Ink', value: '#1f1b16' },
  { label: 'Slate', value: '#475569' },
  { label: 'Amber', value: '#b45309' },
  { label: 'Rust', value: '#b91c1c' },
  { label: 'Forest', value: '#15803d' },
  { label: 'Indigo', value: '#4338ca' },
];

const HIGHLIGHT_COLORS: readonly Swatch[] = [
  { label: 'Yellow', value: '#fef08a' },
  { label: 'Amber', value: '#fed7aa' },
  { label: 'Green', value: '#bbf7d0' },
  { label: 'Blue', value: '#bfdbfe' },
  { label: 'Pink', value: '#fbcfe8' },
  { label: 'Grey', value: '#e2e8f0' },
];

/**
 * Grouped formatting toolbar. It owns no document state: every action goes
 * through the TipTap commands and the page passes the editor in. The revision
 * signal re-renders active/disabled states whenever the editor changes.
 */
@Component({
  selector: 'app-document-toolbar',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './document-toolbar.html',
  styleUrl: './document-toolbar.css',
})
export class DocumentToolbar {
  readonly editor = input<Editor | null>(null);
  readonly imageRequested = output<void>();
  readonly i18n = inject(I18nService);

  readonly icons = {
    undo: Undo2,
    redo: Redo2,
    paragraph: Pilcrow,
    bold: Bold,
    italic: Italic,
    underline: Underline,
    strike: Strikethrough,
    code: Code,
    color: Palette,
    highlight: Highlighter,
    alignLeft: TextAlignStart,
    alignCenter: TextAlignCenter,
    alignRight: TextAlignEnd,
    alignJustify: TextAlignJustify,
    bulletList: List,
    orderedList: ListOrdered,
    taskList: ListTodo,
    blockquote: Quote,
    codeBlock: SquareCode,
    horizontalRule: Minus,
    link: Link,
    footnote: Superscript,
    image: ImagePlus,
    table: Table,
    addRowBefore: Rows3,
    addRowAfter: Rows3,
    addColumnBefore: Columns3,
    addColumnAfter: Columns3,
    deleteRow: Trash2,
    deleteColumn: Trash2,
    deleteTable: Trash2,
    mergeCells: TableCellsMerge,
    splitCell: TableCellsSplit,
    headerRow: TableCellsSplit,
    pageBreak: SeparatorHorizontal,
    clearFormatting: RemoveFormatting,
    erase: Eraser,
    chevron: ChevronDown,
    close: X,
  };

  readonly textColors = TEXT_COLORS;
  readonly highlightColors = HIGHLIGHT_COLORS;
  readonly alignments: readonly Alignment[] = [
    'left',
    'center',
    'right',
    'justify',
  ];
  readonly paragraphStyles = PARAGRAPH_STYLES;
  readonly footnoteMaxLength = FOOTNOTE_TEXT_MAX;

  private readonly footnoteInput =
    viewChild<ElementRef<HTMLInputElement>>('footnoteInput');

  readonly linkOpen = signal(false);
  readonly linkValue = signal('');
  readonly linkError = signal('');
  readonly footnoteOpen = signal(false);
  readonly footnoteValue = signal('');
  readonly footnoteError = signal('');
  readonly tableMenuOpen = signal(false);
  readonly colorMenuOpen = signal(false);
  readonly highlightMenuOpen = signal(false);

  private readonly revision = signal(0);

  constructor() {
    effect((onCleanup) => {
      const editor = this.editor();
      if (!editor) {
        return;
      }
      const bump = (): void => {
        this.revision.update((value) => value + 1);
      };
      editor.on('transaction', bump);
      editor.on('selectionUpdate', bump);
      editor.on('focus', bump);
      editor.on('blur', bump);
      onCleanup(() => {
        editor.off('transaction', bump);
        editor.off('selectionUpdate', bump);
        editor.off('focus', bump);
        editor.off('blur', bump);
      });
    });
  }

  @HostListener('document:pointerdown', ['$event'])
  handleDocumentPointerDown(event: PointerEvent): void {
    const target = event.target as HTMLElement | null;
    if (target?.closest('.tb-menu-wrap')) {
      return;
    }
    this.colorMenuOpen.set(false);
    this.highlightMenuOpen.set(false);
    this.tableMenuOpen.set(false);
  }

  // -------------------------------------------------------------------------
  // State helpers
  // -------------------------------------------------------------------------

  protected active(name: string, attrs?: Record<string, unknown>): boolean {
    this.revision();
    return this.editor()?.isActive(name, attrs) ?? false;
  }

  protected canUndo(): boolean {
    this.revision();
    return this.editor()?.can().undo() ?? false;
  }

  protected canRedo(): boolean {
    this.revision();
    return this.editor()?.can().redo() ?? false;
  }

  protected isAligned(alignment: Alignment): boolean {
    this.revision();
    return this.editor()?.isActive({ textAlign: alignment }) ?? false;
  }

  protected blockType(): string {
    this.revision();
    const editor = this.editor();
    if (!editor) {
      return 'paragraph';
    }
    for (const level of [1, 2, 3]) {
      if (editor.isActive('heading', { level })) {
        return String(level);
      }
    }
    return 'paragraph';
  }

  protected codeBlockLanguage(): string {
    this.revision();
    const language = this.editor()?.getAttributes('codeBlock')['language'];
    return typeof language === 'string' ? language : '';
  }

  protected headingActive(): boolean {
    this.revision();
    return this.editor()?.isActive('heading') ?? false;
  }

  protected paragraphStyle(): ParagraphStyle {
    this.revision();
    const editor = this.editor();
    if (!editor || editor.isActive('heading')) {
      return 'normal';
    }
    return normalizeParagraphStyle(editor.getAttributes('paragraph')['style']);
  }

  protected paragraphStyleLabel(style: ParagraphStyle): string {
    switch (style) {
      case 'lead':
        return this.i18n.t('documentEditor.style.lead');
      case 'caption':
        return this.i18n.t('documentEditor.style.caption');
      default:
        return this.i18n.t('documentEditor.style.normal');
    }
  }

  protected onParagraphStyle(event: Event): void {
    const style = normalizeParagraphStyle(
      (event.target as HTMLSelectElement).value,
    );
    const editor = this.editor();
    // Headings carry a level, not a paragraph style.
    if (!editor || editor.isActive('heading')) {
      return;
    }
    editor.chain().focus().updateAttributes('paragraph', { style }).run();
  }

  protected footnoteActive(): boolean {
    this.revision();
    return this.editor()?.isActive('footnote') ?? false;
  }

  // -------------------------------------------------------------------------
  // Inline marks
  // -------------------------------------------------------------------------

  protected undo(): void {
    this.editor()?.chain().focus().undo().run();
  }

  protected redo(): void {
    this.editor()?.chain().focus().redo().run();
  }

  protected toggleBold(): void {
    this.editor()?.chain().focus().toggleBold().run();
  }

  protected toggleItalic(): void {
    this.editor()?.chain().focus().toggleItalic().run();
  }

  protected toggleUnderline(): void {
    this.editor()?.chain().focus().toggleUnderline().run();
  }

  protected toggleStrike(): void {
    this.editor()?.chain().focus().toggleStrike().run();
  }

  protected toggleCode(): void {
    this.editor()?.chain().focus().toggleCode().run();
  }

  protected setColor(color: string): void {
    this.editor()?.chain().focus().setColor(color).run();
    this.colorMenuOpen.set(false);
  }

  protected clearColor(): void {
    this.editor()?.chain().focus().unsetColor().run();
    this.colorMenuOpen.set(false);
  }

  protected setHighlight(color: string): void {
    this.editor()?.chain().focus().setHighlight({ color }).run();
    this.highlightMenuOpen.set(false);
  }

  protected clearHighlight(): void {
    this.editor()?.chain().focus().unsetHighlight().run();
    this.highlightMenuOpen.set(false);
  }

  protected currentColor(): string {
    this.revision();
    return this.editor()?.getAttributes('textStyle')['color'] ?? '';
  }

  protected currentHighlight(): string {
    this.revision();
    return this.editor()?.getAttributes('highlight')['color'] ?? '';
  }

  protected toggleMenu(menu: 'color' | 'highlight' | 'table'): void {
    if (menu === 'color') {
      this.colorMenuOpen.update((open) => !open);
      this.highlightMenuOpen.set(false);
      this.tableMenuOpen.set(false);
    } else if (menu === 'highlight') {
      this.highlightMenuOpen.update((open) => !open);
      this.colorMenuOpen.set(false);
      this.tableMenuOpen.set(false);
    } else {
      this.tableMenuOpen.update((open) => !open);
      this.colorMenuOpen.set(false);
      this.highlightMenuOpen.set(false);
    }
  }

  // -------------------------------------------------------------------------
  // Blocks
  // -------------------------------------------------------------------------

  protected onBlockChange(event: Event): void {
    const value = (event.target as HTMLSelectElement).value;
    const chain = this.editor()?.chain().focus();
    if (!chain) {
      return;
    }
    if (value === 'paragraph') {
      chain.setParagraph().run();
      return;
    }
    const level = Number(value);
    if (level === 1 || level === 2 || level === 3) {
      chain.setHeading({ level }).run();
    }
  }

  protected setAlignment(alignment: Alignment): void {
    this.editor()?.chain().focus().setTextAlign(alignment).run();
  }

  protected toggleBulletList(): void {
    this.editor()?.chain().focus().toggleBulletList().run();
  }

  protected toggleOrderedList(): void {
    this.editor()?.chain().focus().toggleOrderedList().run();
  }

  protected toggleTaskList(): void {
    this.editor()?.chain().focus().toggleTaskList().run();
  }

  protected toggleBlockquote(): void {
    this.editor()?.chain().focus().toggleBlockquote().run();
  }

  protected toggleCodeBlock(): void {
    this.editor()?.chain().focus().toggleCodeBlock().run();
  }

  protected insertHorizontalRule(): void {
    this.editor()?.chain().focus().setHorizontalRule().run();
  }

  protected insertPageBreak(): void {
    this.editor()?.chain().focus().insertPageBreak().run();
  }

  protected clearFormatting(): void {
    this.editor()?.chain().focus().unsetAllMarks().clearNodes().run();
  }

  // -------------------------------------------------------------------------
  // Link dialog
  // -------------------------------------------------------------------------

  protected openLinkDialog(): void {
    const editor = this.editor();
    if (!editor) {
      return;
    }
    const href = editor.getAttributes('link')['href'];
    this.linkValue.set(typeof href === 'string' ? href : '');
    this.linkError.set('');
    this.linkOpen.set(true);
  }

  protected closeLinkDialog(): void {
    this.linkOpen.set(false);
    this.linkError.set('');
  }

  protected onLinkInput(event: Event): void {
    this.linkValue.set((event.target as HTMLInputElement).value);
    this.linkError.set('');
  }

  protected applyLink(): void {
    const editor = this.editor();
    if (!editor) {
      return;
    }
    const raw = this.linkValue().trim();
    if (!raw) {
      editor.chain().focus().extendMarkRange('link').unsetLink().run();
      this.closeLinkDialog();
      return;
    }
    const href = parseLinkHref(raw);
    if (!href) {
      this.linkError.set('Use an http://, https:// or mailto: address.');
      return;
    }
    editor.chain().focus().extendMarkRange('link').setLink({ href }).run();
    this.closeLinkDialog();
  }

  protected removeLink(): void {
    this.editor()?.chain().focus().extendMarkRange('link').unsetLink().run();
    this.closeLinkDialog();
  }

  // -------------------------------------------------------------------------
  // Footnote dialog
  // -------------------------------------------------------------------------

  protected openFootnoteDialog(): void {
    const editor = this.editor();
    if (!editor) {
      return;
    }
    const existing = editor.getAttributes('footnote')['text'];
    this.footnoteValue.set(typeof existing === 'string' ? existing : '');
    this.footnoteError.set('');
    this.footnoteOpen.set(true);
    void Promise.resolve().then(() =>
      this.footnoteInput()?.nativeElement.focus(),
    );
  }

  protected closeFootnoteDialog(): void {
    this.footnoteOpen.set(false);
    this.footnoteError.set('');
  }

  protected onFootnoteInput(event: Event): void {
    this.footnoteValue.set((event.target as HTMLInputElement).value);
    this.footnoteError.set('');
  }

  /**
   * Applies the note text to the selection, updates the note at the cursor, or
   * inserts a numbered reference when the cursor is simply inside text.
   */
  protected applyFootnote(): void {
    const editor = this.editor();
    if (!editor) {
      return;
    }

    const raw = this.footnoteValue().trim();
    if (!raw) {
      this.footnoteError.set(this.i18n.t('documentEditor.footnote.empty'));
      return;
    }
    if (Array.from(raw).length > FOOTNOTE_TEXT_MAX) {
      this.footnoteError.set(this.i18n.t('documentEditor.footnote.tooLong', {
        max: FOOTNOTE_TEXT_MAX,
      }));
      return;
    }
    const text = normalizeFootnoteText(raw);
    if (!text) {
      this.footnoteError.set(this.i18n.t('documentEditor.footnote.empty'));
      return;
    }

    const chain = editor.chain().focus();
    if (editor.isActive('footnote')) {
      chain.extendMarkRange('footnote').setMark('footnote', { text }).run();
    } else if (!editor.state.selection.empty) {
      chain.setMark('footnote', { text }).run();
    } else {
      const reference = String(nextFootnoteNumber(editor.getJSON()));
      chain
        .insertContent({
          type: 'text',
          text: reference,
          marks: [{ type: 'footnote', attrs: { text } }],
        })
        .run();
    }
    this.closeFootnoteDialog();
  }

  protected removeFootnote(): void {
    this.editor()
      ?.chain()
      .focus()
      .extendMarkRange('footnote')
      .unsetMark('footnote')
      .run();
    this.closeFootnoteDialog();
  }

  // -------------------------------------------------------------------------
  // Images, tables, page breaks
  // -------------------------------------------------------------------------

  protected requestImage(): void {
    this.imageRequested.emit();
  }

  protected insertTable(): void {
    const editor = this.editor();
    this.tableMenuOpen.set(false);
    if (!editor || editor.isActive('table')) {
      // A table inside a cell is outside the backend subset.
      return;
    }
    editor
      .chain()
      .focus()
      .insertTable({ rows: 3, cols: 3, withHeaderRow: false })
      .run();
  }

  protected addRowBefore(): void {
    this.runTableCommand('addRowBefore');
  }

  protected addRowAfter(): void {
    this.runTableCommand('addRowAfter');
  }

  protected addColumnBefore(): void {
    this.runTableCommand('addColumnBefore');
  }

  protected addColumnAfter(): void {
    this.runTableCommand('addColumnAfter');
  }

  protected deleteRow(): void {
    this.runTableCommand('deleteRow');
  }

  protected deleteColumn(): void {
    this.runTableCommand('deleteColumn');
  }

  protected deleteTable(): void {
    this.runTableCommand('deleteTable');
  }

  protected mergeCells(): void {
    this.runTableCommand('mergeCells');
  }

  protected splitCell(): void {
    this.runTableCommand('splitCell');
  }

  protected toggleHeaderRow(): void {
    this.runTableCommand('toggleHeaderRow');
  }

  protected canTable(
    command:
      | 'addRowBefore'
      | 'addRowAfter'
      | 'addColumnBefore'
      | 'addColumnAfter'
      | 'deleteRow'
      | 'deleteColumn'
      | 'deleteTable'
      | 'mergeCells'
      | 'splitCell'
      | 'toggleHeaderRow',
  ): boolean {
    this.revision();
    const editor = this.editor();
    if (!editor) {
      return false;
    }
    const can = editor.can() as unknown as Record<string, () => boolean>;
    return can[command]?.() ?? false;
  }

  protected canInsertTable(): boolean {
    this.revision();
    const editor = this.editor();
    if (!editor || editor.isActive('table')) {
      return false;
    }
    return editor.can().insertTable();
  }

  private runTableCommand(
    command:
      | 'addRowBefore'
      | 'addRowAfter'
      | 'addColumnBefore'
      | 'addColumnAfter'
      | 'deleteRow'
      | 'deleteColumn'
      | 'deleteTable'
      | 'mergeCells'
      | 'splitCell'
      | 'toggleHeaderRow',
  ): void {
    this.tableMenuOpen.set(false);
    const editor = this.editor();
    if (!editor) {
      return;
    }
    const chain = editor.chain().focus() as unknown as Record<
      string,
      () => { run: () => boolean }
    >;
    chain[command]?.().run();
  }
}
