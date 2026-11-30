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
  FilePlus,
  LucideAngularModule,
  Save,
  ScrollText,
  ShieldCheck,
  TriangleAlert,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-angular';

import { DocumentPageSetup } from './document-page-setup';
import { DocumentToolbar } from './document-toolbar';
import { PageBreak } from './page-break';
import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_VERSION,
  DRAFT_MAX_BYTES,
  ZOOM_STEP,
  type DocumentJson,
  type DocumentSettings,
  clampZoom,
  countCharacters,
  countWords,
  defaultSettings,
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
    PageBreak,
  ];
}

/**
 * The document editor page: chrome, paper, toolbar, page setup and status bar.
 *
 * The page owns the TipTap instance and the draft lifecycle; D6 wires the
 * file flow through `saveRequested`, `loadDocument()` and `currentJson()`.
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

  private readonly editorHost =
    viewChild.required<ElementRef<HTMLDivElement>>('editorHost');

  readonly settings = signal<DocumentSettings>(defaultSettings());
  readonly zoom = signal(100);
  readonly words = signal(0);
  readonly characters = signal(0);
  readonly dirty = signal(false);
  readonly draftRestored = signal(false);
  readonly draftSavedAt = signal<number | null>(null);
  readonly editor = signal<Editor | null>(null);

  readonly saveRequested = output<void>();
  readonly dirtyChange = output<boolean>();
  readonly settingsChanged = output<DocumentSettings>();

  readonly readingTime = computed(() => readingMinutes(this.words()));
  readonly documentTitle = computed(
    () => this.settings().title.trim() || 'Untitled document',
  );
  readonly headerPreview = computed(() =>
    previewPlaceholders(this.settings().headerText, this.settings()),
  );
  readonly footerPreview = computed(() =>
    previewPlaceholders(this.settings().footerText, this.settings()),
  );
  readonly zoomLabel = computed(() => `${this.zoom()}%`);
  readonly paperStyle = computed<Record<string, string>>(() => {
    const settings = this.settings();
    const size = paperSizePx(settings);
    const margins = settings.marginsMm;
    return {
      '--paper-width': `${size.width}px`,
      '--paper-height': `${size.height}px`,
      '--margin-top': `${mmToPx(margins.top)}px`,
      '--margin-right': `${mmToPx(margins.right)}px`,
      '--margin-bottom': `${mmToPx(margins.bottom)}px`,
      '--margin-left': `${mmToPx(margins.left)}px`,
      '--doc-font-family': FONT_STACKS[settings.fontFamily],
      '--doc-font-size': `${settings.fontSizePt}pt`,
      '--doc-line-height': `${settings.lineHeight}`,
      '--doc-zoom': `${this.zoom() / 100}`,
    };
  });

  readonly icons = {
    save: Save,
    newDocument: FilePlus,
    shield: ShieldCheck,
    alert: TriangleAlert,
    close: X,
    zoomIn: ZoomIn,
    zoomOut: ZoomOut,
    page: ScrollText,
  };

  private autosaveTimer: ReturnType<typeof setTimeout> | null = null;
  private pendingContent: JSONContent | null = null;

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
  }

  @HostListener('document:keydown', ['$event'])
  handleDocumentKeydown(event: KeyboardEvent): void {
    if (
      (event.metaKey || event.ctrlKey) &&
      !event.altKey &&
      event.key.toLowerCase() === 's'
    ) {
      event.preventDefault();
      this.saveRequested.emit();
    }
  }

  /** Loads a persisted `.ffdoc` payload. Safe to call before the view exists. */
  loadDocument(json: unknown): void {
    const restored = documentFromJson(json);
    this.settings.set(restored.settings);
    this.settingsChanged.emit(restored.settings);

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
  insertImage(dataUrl: string): void {
    if (!isSupportedDataImage(dataUrl)) {
      return;
    }
    this.editor()
      ?.chain()
      .focus()
      .setImage({ src: dataUrl, alt: 'Inserted image' })
      .run();
  }

  /** Opens the native picker, then forwards the data URL to `insertImage`. */
  requestImage(): void {
    const view = this.documentRef.defaultView;
    if (!view) {
      return;
    }
    const input = this.documentRef.createElement('input');
    input.type = 'file';
    input.accept = 'image/png,image/jpeg,image/gif,image/webp';
    input.addEventListener('change', () => {
      const file = input.files?.[0];
      if (!file) {
        return;
      }
      const reader = new view.FileReader();
      reader.onload = () => {
        if (typeof reader.result === 'string') {
          this.insertImage(reader.result);
        }
      };
      reader.readAsDataURL(file);
    });
    input.click();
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

  requestSave(): void {
    this.saveRequested.emit();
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

function isSupportedDataImage(value: string): boolean {
  return /^data:image\/(png|jpe?g|gif|webp);base64,[a-z0-9+/=]+$/i.test(value);
}
