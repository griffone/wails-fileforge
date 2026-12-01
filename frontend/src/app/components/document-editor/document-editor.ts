import { DOCUMENT } from '@angular/common';
import {
  AfterViewInit,
  Component,
  ElementRef,
  HostListener,
  OnDestroy,
  computed,
  inject,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { Editor, type Extensions, type JSONContent } from '@tiptap/core';
import { Highlight } from '@tiptap/extension-highlight';
import { Image } from '@tiptap/extension-image';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { TableKit } from '@tiptap/extension-table';
import { TextAlign } from '@tiptap/extension-text-align';
import { Color, TextStyle } from '@tiptap/extension-text-style';
import { CharacterCount, Placeholder } from '@tiptap/extensions';
import StarterKit from '@tiptap/starter-kit';
import {
  ChevronDown,
  CircleAlert,
  ExternalLink,
  FileDown,
  FilePen,
  FilePlus,
  FileText,
  FileType,
  FolderOpen,
  Import,
  LucideAngularModule,
  Save,
  SaveAll,
  ScrollText,
  ShieldCheck,
  TriangleAlert,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-angular';

import { I18nService } from '../../services/i18n.service';
import { Wails } from '../../services/wails';
import { DocumentPageSetup } from './document-page-setup';
import { DocumentToolbar } from './document-toolbar';
import { Footnote } from './footnote';
import { PageBreak } from './page-break';
import { ParagraphStyle } from './paragraph-style';
import {
  DEFAULT_TOC_MAX_LEVEL,
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_VERSION,
  DRAFT_MAX_BYTES,
  ZOOM_STEP,
  type DocumentHeading,
  type DocumentJson,
  type DocumentSettings,
  clampZoom,
  countCharacters,
  countWords,
  defaultSettings,
  documentHeadings,
  documentText,
  emptyDocument,
  mmToPx,
  normalizeSettings,
  paperSizePx,
  previewPlaceholders,
  readingMinutes,
  sanitizeDraft,
  toDocumentJson,
  documentFromJson,
} from './document-model';

/** Debounce before an edit is written to the local draft. */
const AUTOSAVE_DELAY_MS = 800;

/** Formats the backend exporter understands. */
export type DocumentExportFormat = 'md' | 'docx' | 'pdf';

/** What the unsaved-changes dialog should do once it is dismissed. */
type UnsavedIntent = 'new' | 'open' | 'leave';

type NoticeTone = 'success' | 'error' | 'info';

interface DocumentNotice {
  tone: NoticeTone;
  text: string;
}

interface DocumentExportResult {
  path: string;
  assetsDir: string;
}

const FONT_STACKS: Record<DocumentSettings['fontFamily'], string> = {
  sans: '"Archivo Variable", "Archivo", ui-sans-serif, system-ui, sans-serif',
  serif: '"Instrument Serif", ui-serif, Georgia, "Times New Roman", serif',
  mono: '"IBM Plex Mono", ui-monospace, SFMono-Regular, monospace',
};

/**
 * Builds the complete editor extension set.
 *
 * StarterKit v3 already carries Bold, Italic, Underline, Strike, Code, Link,
 * lists, headings, blockquote, code block, horizontal rule, undo/redo and the
 * gap cursor, so the extra packages only cover tables, text style, highlight,
 * alignment, tasks, images and the utilities.
 */
export function createDocumentExtensions(): Extensions {
  return [
    StarterKit.configure({
      heading: { levels: [1, 2, 3] },
      link: {
        openOnClick: false,
        autolink: true,
        linkOnPaste: true,
        defaultProtocol: 'https',
        HTMLAttributes: { rel: 'noopener noreferrer nofollow' },
      },
    }),
    TableKit.configure({
      table: { resizable: false },
    }),
    TextStyle,
    Color,
    Highlight.configure({ multicolor: true }),
    TextAlign.configure({ types: ['heading', 'paragraph'] }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Image.configure({ allowBase64: true, inline: false }),
    Placeholder.configure({
      placeholder: 'Start writing. Drop in a heading, a list, or an image.',
    }),
    CharacterCount.configure({
      textCounter: countCharacters,
      wordCounter: countWords,
    }),
    ParagraphStyle,
    Footnote,
    PageBreak,
  ];
}

/**
 * The document editor page: chrome, paper, toolbar, page setup and status bar.
 *
 * The page owns the TipTap instance, the draft lifecycle and the file flow:
 * New, Open, Save, Save as, Export and image selection all go through the Wails
 * `DocumentService`, which owns the native dialogs and the file writes.
 */
@Component({
  selector: 'app-document-editor',
  standalone: true,
  imports: [DocumentPageSetup, DocumentToolbar, LucideAngularModule],
  templateUrl: './document-editor.html',
  styleUrl: './document-editor.css',
})
export class DocumentEditor implements AfterViewInit, OnDestroy {
  private readonly documentRef = inject(DOCUMENT);
  private readonly storage = this.documentRef.defaultView?.localStorage ?? null;
  private readonly wails = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly editorHost =
    viewChild.required<ElementRef<HTMLDivElement>>('editorHost');
  private readonly unsavedDialog =
    viewChild<ElementRef<HTMLElement>>('unsavedDialog');
  private readonly unsavedCancelButton =
    viewChild<ElementRef<HTMLButtonElement>>('unsavedCancel');
  private readonly warningsDialog =
    viewChild<ElementRef<HTMLElement>>('warningsDialog');
  private readonly warningsCloseButton =
    viewChild<ElementRef<HTMLButtonElement>>('warningsClose');

  readonly settings = signal<DocumentSettings>(defaultSettings());
  readonly zoom = signal(100);
  readonly words = signal(0);
  readonly characters = signal(0);
  readonly headings = signal<readonly DocumentHeading[]>([]);
  readonly dirty = signal(false);
  readonly draftRestored = signal(false);
  readonly draftSavedAt = signal<number | null>(null);
  readonly editor = signal<Editor | null>(null);

  /** Absolute path of the file last opened or saved; empty for a new document. */
  readonly filePath = signal('');
  readonly busy = signal(false);
  readonly notice = signal<DocumentNotice | null>(null);
  readonly exportMenuOpen = signal(false);
  readonly importMenuOpen = signal(false);
  readonly warningsOpen = signal(false);
  readonly importWarnings = signal<readonly string[]>([]);
  readonly lastExport = signal<DocumentExportResult | null>(null);
  readonly unsavedOpen = signal(false);

  readonly dirtyChange = output<boolean>();
  readonly settingsChanged = output<DocumentSettings>();

  readonly readingTime = computed(() => readingMinutes(this.words()));
  readonly documentTitle = computed(
    () =>
      this.settings().title.trim() ||
      this.i18n.t('documentEditor.file.untitledDocument'),
  );
  readonly fileName = computed(
    () => baseName(this.filePath()) || this.i18n.t('documentEditor.file.untitled'),
  );
  readonly headerPreview = computed(() =>
    previewPlaceholders(this.settings().headerText, this.settings()),
  );
  readonly footerPreview = computed(() =>
    previewPlaceholders(this.settings().footerText, this.settings()),
  );
  readonly tocTitle = computed(() => this.settings().tableOfContents.title);
  /** Headings the table-of-contents preview lists, honouring `maxLevel`. */
  readonly tocEntries = computed(() => {
    const maxLevel = Math.min(
      this.settings().tableOfContents.maxLevel,
      DEFAULT_TOC_MAX_LEVEL,
    );
    return this.headings().filter((heading) => heading.level <= maxLevel);
  });
  readonly zoomLabel = computed(() => `${this.zoom()}%`);
  readonly paperStyle = computed<Record<string, string>>(() => {
    const settings = this.settings();
    const size = paperSizePx(settings);
    const margins = settings.margins;
    return {
      '--paper-width': `${size.width}px`,
      '--paper-height': `${size.height}px`,
      '--margin-top': `${mmToPx(margins.top)}px`,
      '--margin-right': `${mmToPx(margins.right)}px`,
      '--margin-bottom': `${mmToPx(margins.bottom)}px`,
      '--margin-left': `${mmToPx(margins.left)}px`,
      '--doc-font-family': FONT_STACKS[settings.fontFamily],
      '--doc-font-size': `${settings.fontSizePT}pt`,
      '--doc-line-height': `${settings.lineHeight}`,
      '--doc-zoom': `${this.zoom() / 100}`,
    };
  });

  readonly icons = {
    save: Save,
    saveAs: SaveAll,
    open: FolderOpen,
    export: FileDown,
    import: Import,
    newDocument: FilePlus,
    shield: ShieldCheck,
    alert: TriangleAlert,
    notice: CircleAlert,
    reveal: ExternalLink,
    close: X,
    chevron: ChevronDown,
    markdown: FileText,
    docx: FileType,
    pdf: FilePen,
    zoomIn: ZoomIn,
    zoomOut: ZoomOut,
    page: ScrollText,
  };

  private autosaveTimer: ReturnType<typeof setTimeout> | null = null;
  private pendingContent: JSONContent | null = null;
  private unsavedIntent: UnsavedIntent = 'new';
  private pendingLeave: ((proceed: boolean) => void) | null = null;

  ngAfterViewInit(): void {
    const draft = this.restoreDraft();
    const content = draft?.content ?? emptyDocument();

    const editor = new Editor({
      element: this.editorHost().nativeElement,
      extensions: createDocumentExtensions(),
      content,
      autofocus: 'end',
      editorProps: {
        attributes: {
          class: 'doc-prose',
          spellcheck: 'true',
          'aria-label': 'Document body',
        },
      },
      onUpdate: ({ editor: instance }) => this.handleUpdate(instance),
      onCreate: ({ editor: instance }) => this.refreshCounters(instance),
    });

    this.editor.set(editor);
    this.refreshCounters(editor);

    if (draft) {
      this.draftRestored.set(true);
      this.setDirty(true);
    } else if (this.pendingContent) {
      this.applyContent(this.pendingContent);
      this.pendingContent = null;
    }
  }

  ngOnDestroy(): void {
    this.clearAutosave();
    this.editor()?.destroy();
    this.editor.set(null);
    this.resolveLeave(false);
  }

  @HostListener('document:keydown', ['$event'])
  handleDocumentKeydown(event: KeyboardEvent): void {
    if (this.warningsOpen()) {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        this.closeWarnings();
        return;
      }
      if (event.key === 'Tab') {
        this.trapFocusWithin(this.warningsDialog()?.nativeElement, event);
      }
      return;
    }

    if (this.unsavedOpen()) {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        this.cancelUnsaved();
        return;
      }
      if (event.key === 'Tab') {
        this.trapFocusWithin(this.unsavedDialog()?.nativeElement, event);
      }
      return;
    }

    if (!(event.metaKey || event.ctrlKey) || event.altKey) {
      return;
    }
    const key = event.key.toLowerCase();
    if (key === 's') {
      event.preventDefault();
      void this.saveToFile(event.shiftKey);
      return;
    }
    if (key === 'o' && !event.shiftKey) {
      event.preventDefault();
      this.requestOpen();
    }
  }

  @HostListener('document:pointerdown', ['$event'])
  handleDocumentPointerDown(event: PointerEvent): void {
    const target = event.target as HTMLElement | null;
    if (this.exportMenuOpen() && !target?.closest('.doc-export-wrap')) {
      this.exportMenuOpen.set(false);
    }
    if (this.importMenuOpen() && !target?.closest('.doc-import-wrap')) {
      this.importMenuOpen.set(false);
    }
  }

  // -------------------------------------------------------------------------
  // Public editor API
  // -------------------------------------------------------------------------

  /** Loads a persisted `.ffdoc` payload. Safe to call before the view exists. */
  loadDocument(json: unknown): void {
    const restored = documentFromJson(json);
    this.settings.set(restored.settings);
    this.settingsChanged.emit(restored.settings);
    this.lastExport.set(null);

    const editor = this.editor();
    if (!editor) {
      this.pendingContent = restored.content;
      return;
    }
    this.applyContent(restored.content);
    this.clearDraft();
    this.draftRestored.set(false);
    this.setDirty(false);
  }

  /** Starts a blank document and drops the persisted draft. */
  newDocument(): void {
    const settings = defaultSettings();
    this.settings.set(settings);
    this.settingsChanged.emit(settings);

    const editor = this.editor();
    if (editor) {
      editor.commands.setContent(emptyDocument(), { emitUpdate: false });
      editor.commands.focus('start');
      this.refreshCounters(editor);
    } else {
      this.pendingContent = emptyDocument();
    }

    this.filePath.set('');
    this.lastExport.set(null);
    this.notice.set(null);
    this.clearDraft();
    this.draftRestored.set(false);
    this.draftSavedAt.set(null);
    this.setDirty(false);
  }

  /** Canonical export payload, sanitized against the backend subset. */
  currentJson(): DocumentJson {
    return toDocumentJson(
      this.settings(),
      this.editor()?.getJSON() ?? emptyDocument(),
    );
  }

  /** Inserts a data URL image at the cursor, used by the toolbar file picker. */
  insertImage(dataUrl: string, width = 0): void {
    if (!isSupportedDataImage(dataUrl)) {
      return;
    }
    const attrs: { src: string; alt: string; width?: number } = {
      src: dataUrl,
      alt: 'Inserted image',
    };
    if (width > 0) {
      attrs.width = width;
    }
    this.editor()?.chain().focus().setImage(attrs).run();
  }

  updateSettings(next: DocumentSettings): void {
    const settings = normalizeSettings(next);
    this.settings.set(settings);
    this.settingsChanged.emit(settings);
    this.setDirty(true);
    this.scheduleAutosave();
  }

  dismissDraftBanner(): void {
    this.draftRestored.set(false);
  }

  zoomIn(): void {
    this.setZoom(this.zoom() + ZOOM_STEP);
  }

  zoomOut(): void {
    this.setZoom(this.zoom() - ZOOM_STEP);
  }

  setZoom(value: number): void {
    this.zoom.set(clampZoom(value));
  }

  // -------------------------------------------------------------------------
  // File flows
  // -------------------------------------------------------------------------

  /** New button and the draft banner: guarded when there are unsaved edits. */
  requestNew(): void {
    if (this.dirty()) {
      this.openUnsaved('new');
      return;
    }
    this.newDocument();
  }

  /** Open button and Ctrl/Cmd+O: guarded when there are unsaved edits. */
  requestOpen(): Promise<void> {
    if (this.dirty()) {
      this.openUnsaved('open');
      return Promise.resolve();
    }
    return this.openFromDisk();
  }

  /** Save button and Ctrl/Cmd+S. Opens the native dialog when there is no path. */
  requestSave(): Promise<boolean> {
    return this.saveToFile(false);
  }

  /** Save as button and Ctrl/Cmd+Shift+S: always asks for a destination. */
  requestSaveAs(): Promise<boolean> {
    return this.saveToFile(true);
  }

  dismissNotice(): void {
    this.notice.set(null);
    this.lastExport.set(null);
  }

  toggleExportMenu(): void {
    this.importMenuOpen.set(false);
    this.exportMenuOpen.update((open) => !open);
  }

  toggleImportMenu(): void {
    this.exportMenuOpen.set(false);
    this.importMenuOpen.update((open) => !open);
  }

  /** Import menu: Markdown. Replaces the document and keeps it dirty. */
  importMarkdown(): Promise<void> {
    return this.importDocument('markdown');
  }

  /** Import menu: Word package. Replaces the document and keeps it dirty. */
  importDocx(): Promise<void> {
    return this.importDocument('docx');
  }

  closeWarnings(): void {
    this.warningsOpen.set(false);
    this.importWarnings.set([]);
  }

  /** Export menu items. An empty output path asks the backend for a dialog. */
  async exportAs(format: DocumentExportFormat): Promise<void> {
    this.exportMenuOpen.set(false);
    if (this.busy()) {
      return;
    }

    this.busy.set(true);
    try {
      const response = await this.wails.exportDocument({
        content: JSON.stringify(this.currentJson()),
        format,
        outputPath: '',
        title: this.settings().title.trim() || this.fileName(),
      });
      if (response.canceled) {
        return;
      }
      if (!response.success) {
        this.showError(
          response.message,
          this.i18n.t('documentEditor.notice.exportFailed'),
        );
        return;
      }
      this.lastExport.set({
        path: response.path,
        assetsDir: response.assetsDir,
      });
      this.notice.set({
        tone: 'success',
        text: this.i18n.t('documentEditor.notice.exported'),
      });
    } finally {
      this.busy.set(false);
    }
  }

  async revealExport(path: string): Promise<void> {
    if (!path) {
      return;
    }
    const response = await this.wails.revealInFolder(path);
    if (!response.success) {
      this.showError(
        response.message,
        this.i18n.t('documentEditor.notice.revealFailed'),
      );
    }
  }

  /** Toolbar image button: the backend owns the picker and the data URL. */
  async pickImage(): Promise<void> {
    if (this.busy()) {
      return;
    }

    this.busy.set(true);
    try {
      const response = await this.wails.pickDocumentImage();
      if (response.canceled) {
        return;
      }
      if (!response.success || !response.dataUrl) {
        this.showError(
          response.message,
          this.i18n.t('documentEditor.notice.imageFailed'),
        );
        return;
      }
      this.insertImage(response.dataUrl, response.width);
    } finally {
      this.busy.set(false);
    }
  }

  // -------------------------------------------------------------------------
  // Unsaved-changes guard
  // -------------------------------------------------------------------------

  /**
   * `CanDeactivate` hook. Returns synchronously when the document is clean; a
   * dirty document opens the modal and resolves once the user chooses.
   */
  canLeave(): boolean | Promise<boolean> {
    if (!this.dirty()) {
      return true;
    }
    this.openUnsaved('leave');
    return new Promise<boolean>((resolve) => {
      this.pendingLeave = resolve;
    });
  }

  /** Modal Save: the write must finish before New, Open or navigation runs. */
  async confirmSaveAndContinue(): Promise<void> {
    if (this.busy()) {
      return;
    }
    const intent = this.unsavedIntent;
    this.unsavedOpen.set(false);
    const saved = await this.saveToFile(false);
    if (!saved) {
      this.resolveLeave(false);
      return;
    }
    this.runIntent(intent);
  }

  /** Modal Discard: drop the edits and continue without saving. */
  discardAndContinue(): void {
    const intent = this.unsavedIntent;
    this.unsavedOpen.set(false);
    this.runIntent(intent);
  }

  /** Modal Cancel: stay exactly where the user is. */
  cancelUnsaved(): void {
    this.unsavedOpen.set(false);
    this.resolveLeave(false);
  }

  // -------------------------------------------------------------------------
  // File internals
  // -------------------------------------------------------------------------

  /** Returns true only when a file was written; canceled and failed stay false. */
  private async saveToFile(asNew: boolean): Promise<boolean> {
    if (this.busy()) {
      return false;
    }

    const path = asNew ? '' : this.filePath();
    this.busy.set(true);
    try {
      const response = await this.wails.saveDocument({
        content: JSON.stringify(this.currentJson()),
        path,
      });
      if (response.canceled) {
        return false;
      }
      if (!response.success) {
        this.showError(
          response.message,
          this.i18n.t('documentEditor.notice.saveFailed'),
        );
        return false;
      }

      this.filePath.set(response.path || path);
      this.lastExport.set(null);
      this.markSaved();
      this.notice.set({
        tone: 'success',
        text: this.i18n.t('documentEditor.notice.saved', {
          name: this.fileName(),
        }),
      });
      return true;
    } finally {
      this.busy.set(false);
    }
  }

  private async openFromDisk(): Promise<void> {
    if (this.busy()) {
      return;
    }

    this.busy.set(true);
    try {
      const response = await this.wails.openDocument();
      if (response.canceled) {
        return;
      }
      if (!response.success) {
        this.showError(
          response.message,
          this.i18n.t('documentEditor.notice.openFailed'),
        );
        return;
      }

      let payload: unknown;
      try {
        payload = JSON.parse(response.content);
      } catch {
        this.showError(
          '',
          this.i18n.t('documentEditor.notice.invalidDocument'),
        );
        return;
      }

      this.loadDocument(payload);
      this.filePath.set(response.path);
      this.notice.set({
        tone: 'success',
        text: this.i18n.t('documentEditor.notice.opened', {
          name: this.fileName(),
        }),
      });
    } finally {
      this.busy.set(false);
    }
  }

  /**
   * One import flow for both formats. A cancelled dialog changes nothing; a
   * successful import replaces the document, drops the file path and keeps the
   * result dirty so the user must choose where to save it.
   */
  private async importDocument(kind: 'markdown' | 'docx'): Promise<void> {
    if (this.busy()) {
      return;
    }

    this.importMenuOpen.set(false);
    this.busy.set(true);
    try {
      const response =
        kind === 'docx'
          ? await this.wails.importDOCXDocument()
          : await this.wails.importMarkdownDocument();
      if (response.canceled) {
        return;
      }
      if (!response.success) {
        this.showError(
          response.message,
          this.i18n.t('documentEditor.notice.importFailed'),
        );
        return;
      }

      let payload: unknown;
      try {
        payload = JSON.parse(response.content);
      } catch {
        this.showError(
          '',
          this.i18n.t('documentEditor.notice.invalidDocument'),
        );
        return;
      }

      this.replaceDocument(payload);
      this.notice.set({
        tone: 'success',
        text: this.i18n.t('documentEditor.notice.imported', {
          name: baseName(response.path) || this.fileName(),
        }),
      });

      const warnings = (response.warnings ?? [])
        .map((warning) => warning.trim())
        .filter((warning) => warning.length > 0);
      if (warnings.length > 0) {
        this.importWarnings.set(warnings);
        this.warningsOpen.set(true);
        void Promise.resolve().then(() =>
          this.warningsCloseButton()?.nativeElement.focus(),
        );
      }
    } finally {
      this.busy.set(false);
    }
  }

  /** Applies an imported payload as a dirty, path-less document. */
  private replaceDocument(payload: unknown): void {
    const restored = documentFromJson(payload);
    this.settings.set(restored.settings);
    this.settingsChanged.emit(restored.settings);
    this.lastExport.set(null);
    this.notice.set(null);
    const editor = this.editor();
    if (editor) {
      this.applyContent(restored.content);
    } else {
      this.pendingContent = restored.content;
      this.headings.set(documentHeadings(restored.content));
    }
    this.filePath.set('');
    this.clearDraft();
    this.draftRestored.set(false);
    this.draftSavedAt.set(null);
    this.setDirty(true);
    this.scheduleAutosave();
  }

  private markSaved(): void {
    this.clearDraft();
    this.draftRestored.set(false);
    this.draftSavedAt.set(null);
    this.setDirty(false);
  }

  private showError(message: string, fallback: string): void {
    this.notice.set({
      tone: 'error',
      text: (message ?? '').trim() || fallback,
    });
  }

  private openUnsaved(intent: UnsavedIntent): void {
    this.unsavedIntent = intent;
    this.unsavedOpen.set(true);
    this.notice.set(null);
    void Promise.resolve().then(() => this.unsavedCancelButton()?.nativeElement.focus());
  }

  private runIntent(intent: UnsavedIntent): void {
    if (intent === 'leave') {
      this.resolveLeave(true);
      return;
    }
    if (intent === 'new') {
      this.newDocument();
      return;
    }
    void this.openFromDisk();
  }

  private resolveLeave(proceed: boolean): void {
    const resolve = this.pendingLeave;
    this.pendingLeave = null;
    resolve?.(proceed);
  }

  /** Escape cancels the dialog and Tab stays inside it. */
  private trapFocusWithin(
    dialog: HTMLElement | undefined,
    event: KeyboardEvent,
  ): void {
    if (!dialog) {
      return;
    }
    const focusable = Array.from(
      dialog.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      ),
    ).filter((element) => element.offsetParent !== null);
    if (focusable.length === 0) {
      return;
    }

    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    const active = this.documentRef.activeElement;
    if (active && !dialog.contains(active)) {
      event.preventDefault();
      first.focus();
      return;
    }
    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
      return;
    }
    if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  }

  // -------------------------------------------------------------------------
  // Editor lifecycle
  // -------------------------------------------------------------------------

  private handleUpdate(editor: Editor): void {
    this.refreshCounters(editor);
    this.setDirty(true);
    this.scheduleAutosave();
  }

  private refreshCounters(editor: Editor): void {
    this.headings.set(documentHeadings(editor.getJSON()));
    const counter = editor.storage.characterCount;
    if (counter) {
      this.words.set(counter.words());
      this.characters.set(counter.characters());
      return;
    }
    const text = documentText(editor.getJSON());
    this.words.set(countWords(text));
    this.characters.set(countCharacters(text));
  }

  private applyContent(content: JSONContent): void {
    const editor = this.editor();
    if (!editor) {
      return;
    }
    editor.commands.setContent(content, { emitUpdate: false });
    this.refreshCounters(editor);
  }

  private setDirty(next: boolean): void {
    if (this.dirty() === next) {
      return;
    }
    this.dirty.set(next);
    this.dirtyChange.emit(next);
  }

  // -------------------------------------------------------------------------
  // Draft lifecycle
  // -------------------------------------------------------------------------

  private restoreDraft(): ReturnType<typeof sanitizeDraft> {
    const raw = this.readDraft();
    const draft = sanitizeDraft(raw);
    if (!draft) {
      if (raw) {
        this.clearDraft();
      }
      return null;
    }
    this.settings.set(draft.settings);
    return draft;
  }

  private readDraft(): string | null {
    try {
      return this.storage?.getItem(DOCUMENT_DRAFT_KEY) ?? null;
    } catch {
      return null;
    }
  }

  private scheduleAutosave(): void {
    if (this.autosaveTimer !== null) {
      clearTimeout(this.autosaveTimer);
    }
    this.autosaveTimer = setTimeout(() => {
      this.autosaveTimer = null;
      this.writeDraft();
    }, AUTOSAVE_DELAY_MS);
  }

  private writeDraft(): void {
    if (!this.storage) {
      return;
    }
    const json = this.currentJson();
    const payload = {
      version: DOCUMENT_VERSION,
      savedAt: Date.now(),
      settings: json.settings,
      content: json.content,
    };
    let serialized: string;
    try {
      serialized = JSON.stringify(payload);
    } catch {
      return;
    }
    if (serialized.length > DRAFT_MAX_BYTES) {
      return;
    }
    try {
      this.storage.setItem(DOCUMENT_DRAFT_KEY, serialized);
      this.draftSavedAt.set(payload.savedAt);
    } catch {
      // A full quota must never break editing; the next edit retries.
    }
  }

  private clearDraft(): void {
    this.clearAutosave();
    try {
      this.storage?.removeItem(DOCUMENT_DRAFT_KEY);
    } catch {
      // Ignore storage failures: the document itself is still intact.
    }
  }

  private clearAutosave(): void {
    if (this.autosaveTimer !== null) {
      clearTimeout(this.autosaveTimer);
      this.autosaveTimer = null;
    }
  }
}

/** Last path segment for Windows and POSIX paths; empty for an empty path. */
function baseName(path: string): string {
  const trimmed = path.trim();
  if (!trimmed) {
    return '';
  }
  const segment = trimmed.split(/[\\/]/).filter(Boolean).pop() ?? '';
  return segment.trim();
}

function isSupportedDataImage(value: string): boolean {
  return /^data:image\/(png|jpe?g|gif|webp);base64,[a-z0-9+/=]+$/i.test(value);
}
