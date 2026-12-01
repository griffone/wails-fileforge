import { Component, computed, signal } from '@angular/core';
import {
  FileImage,
  FolderOpen,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import type { TranslationKey } from '../../i18n';
import { formatBytes, fileName } from '../../utils/format';
import type { JobResultItem } from '../../services/wails';
import type { PdfPageOpsCopy } from '../pdf-page-ops/pdf-page-ops-config';
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { validatePageSelection } from '../pdf-page-ops/pdf-page-ops-validation';

const PDF_TO_IMAGES_TOOL_ID = 'tool.pdf.to_images';

/** Mirrors `toImagesMaxPagesPerInput` in `internal/pdf/tool_to_images.go`. */
const MAX_PAGES_PER_INPUT = 500;

const DPI_PRESETS = [72, 150, 300, 600] as const;
type DpiPreset = (typeof DPI_PRESETS)[number];

const FORMATS = ['png', 'jpeg'] as const;
type ImageFormat = (typeof FORMATS)[number];

const COLOR_MODES = ['color', 'gray'] as const;
type ColorMode = (typeof COLOR_MODES)[number];

const MIN_QUALITY = 1;
const MAX_QUALITY = 100;
const DEFAULT_QUALITY = 85;

const PDF_TO_IMAGES_COPY: PdfPageOpsCopy = {
  eyebrow: 'pdfToImages.eyebrow',
  titleLead: 'pdfToImages.titleLead',
  titleTail: 'pdfToImages.titleTail',
  sub: 'pdfToImages.sub',
  intakeTitle: 'pdfToImages.intake.title',
  intakeSub: 'pdfToImages.intake.sub',
  dropTitle: 'pdfPageOps.intake.dropTitle',
  dropHint: 'pdfPageOps.intake.dropHint',
  dropAria: 'pdfPageOps.intake.dropAria',
  outputTitle: 'pdfPageOps.output.title',
  outputSub: 'pdfToImages.options.sub',
  actionIdle: 'pdfToImages.action.idle',
  actionOne: 'pdfToImages.action.one',
  actionMany: 'pdfToImages.action.many',
  actionBusy: 'pdfToImages.action.busy',
  helperAddOne: 'pdfToImages.helper.addOne',
};

const DPI_HINTS: Record<DpiPreset, TranslationKey> = {
  72: 'pdfToImages.dpi.72.hint',
  150: 'pdfToImages.dpi.150.hint',
  300: 'pdfToImages.dpi.300.hint',
  600: 'pdfToImages.dpi.600.hint',
};

const FORMAT_LABELS: Record<ImageFormat, TranslationKey> = {
  png: 'pdfToImages.format.png.label',
  jpeg: 'pdfToImages.format.jpeg.label',
};

const FORMAT_HINTS: Record<ImageFormat, TranslationKey> = {
  png: 'pdfToImages.format.png.hint',
  jpeg: 'pdfToImages.format.jpeg.hint',
};

const COLOR_LABELS: Record<ColorMode, TranslationKey> = {
  color: 'pdfToImages.colorMode.color.label',
  gray: 'pdfToImages.colorMode.gray.label',
};

type PdfToImagesOptions = {
  pages: string;
  dpi: DpiPreset;
  format: ImageFormat;
  quality: number;
  colorMode: ColorMode;
  transparent: boolean;
};

interface PageGroup {
  path: string;
  name: string;
  pages: number[];
  failed: number;
}

function isDpiPreset(value: unknown): value is DpiPreset {
  return DPI_PRESETS.includes(value as DpiPreset);
}

function isFormat(value: unknown): value is ImageFormat {
  return FORMATS.includes(value as ImageFormat);
}

function isColorMode(value: unknown): value is ColorMode {
  return COLOR_MODES.includes(value as ColorMode);
}

function defaultOptions(): PdfToImagesOptions {
  return {
    pages: '',
    dpi: 150,
    format: 'png',
    quality: DEFAULT_QUALITY,
    colorMode: 'color',
    transparent: false,
  };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<PdfToImagesOptions> {
  const result: Partial<PdfToImagesOptions> = {};

  if (typeof stored['pages'] === 'string') {
    result.pages = stored['pages'];
  }
  if (isDpiPreset(stored['dpi'])) {
    result.dpi = stored['dpi'];
  }
  if (isFormat(stored['format'])) {
    result.format = stored['format'];
  }
  const quality = stored['quality'];
  if (
    typeof quality === 'number' &&
    Number.isInteger(quality) &&
    quality >= MIN_QUALITY &&
    quality <= MAX_QUALITY
  ) {
    result.quality = quality;
  }
  if (isColorMode(stored['colorMode'])) {
    result.colorMode = stored['colorMode'];
  }
  if (typeof stored['transparent'] === 'boolean') {
    result.transparent = stored['transparent'];
  }

  return result;
}

/** Reads the per-page number the backend records in the item details. */
function detailPage(details: JobResultItem['details']): number {
  const value = details?.['page'];

  return typeof value === 'number' && Number.isInteger(value) && value > 0
    ? value
    : 0;
}

/**
 * Render PDF pages to PNG or JPEG images.
 *
 * The page reuses the shared PDF page-operation lifecycle (intake, plan, run,
 * observe, verification) and the shared page-selection grammar. It owns the
 * render options (format, DPI, quality, color mode, transparency) and the
 * per-input page grouping of the result.
 */
@Component({
  selector: 'app-pdf-to-images',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './pdf-to-images.html',
  styleUrl: '../pdf-page-ops/pdf-page-ops.css',
  styles: `
    .dpi-grid {
      grid-template-columns: repeat(4, minmax(0, 1fr));
    }

    .quality-input {
      max-width: 120px;
    }

    .check-row {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      width: fit-content;
      color: var(--text-soft);
      font-size: 0.8125rem;
      font-weight: 500;
      cursor: pointer;
    }

    .check-row input {
      width: 15px;
      height: 15px;
      margin: 0;
      accent-color: var(--accent);
    }

    .page-groups {
      display: flex;
      flex-direction: column;
      gap: 6px;
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .page-group {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 8px 12px;
      padding: 9px 11px;
      border: 1px solid var(--border);
      border-radius: 9px;
      background: var(--surface-2);
    }

    .page-group-copy {
      display: flex;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
    }

    .page-group-name {
      overflow: hidden;
      color: var(--text);
      font-size: 0.8125rem;
      font-weight: 600;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .page-group-pages {
      overflow-wrap: anywhere;
      font-size: 0.6875rem;
      color: var(--muted);
    }

    .page-group-meta {
      display: flex;
      align-items: center;
      gap: 6px;
    }

    @media (max-width: 640px) {
      .dpi-grid {
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
    }
  `,
})
export class PdfToImages extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly imageIcon = FileImage;

  readonly dpiPresets = DPI_PRESETS;
  readonly formats = FORMATS;
  readonly colorModes = COLOR_MODES;

  readonly pages = signal('');
  readonly dpi = signal<DpiPreset>(150);
  readonly format = signal<ImageFormat>('png');
  readonly quality = signal(DEFAULT_QUALITY);
  readonly colorMode = signal<ColorMode>('color');
  readonly transparent = signal(false);

  private readonly selection = computed(() =>
    validatePageSelection(this.pages(), this.knownPageCounts()),
  );

  readonly pageError = computed(() => this.pageSelectionMessage(this.selection()));

  /** True when the selection (or the whole document) exceeds the 500-page cap. */
  readonly overPageCap = computed(() => {
    const selected = this.selection().selectedPages;
    if (selected > MAX_PAGES_PER_INPUT) {
      return true;
    }

    // An empty selection means every page, so the inspected counts decide.
    return (
      this.pages().trim() === '' &&
      this.knownPageCounts().some((count) => count > MAX_PAGES_PER_INPUT)
    );
  });

  readonly overCapMessage = computed(() =>
    this.overPageCap()
      ? this.i18n.t('pdfToImages.pageCap', {
          count: Math.max(this.selection().selectedPages, MAX_PAGES_PER_INPUT + 1),
        })
      : '',
  );

  readonly showQuality = computed(() => this.format() === 'jpeg');

  readonly estimatedLabel = computed(() => {
    const bytes = this.plan()?.effectiveOptions?.['estimatedBytes'];

    return typeof bytes === 'number' && bytes > 0
      ? this.i18n.t('pdfToImages.estimate', { size: formatBytes(bytes) })
      : '';
  });

  readonly pageGroups = computed<PageGroup[]>(() => {
    const job = this.terminalJob();
    if (!job) {
      return [];
    }

    const groups = new Map<string, PageGroup>();
    for (const item of job.items ?? []) {
      const key = item.inputPath;
      let group = groups.get(key);
      if (!group) {
        group = { path: key, name: fileName(key), pages: [], failed: 0 };
        groups.set(key, group);
      }

      const page = detailPage(item.details);
      if (page > 0) {
        group.pages.push(page);
      }
      if (!item.success) {
        group.failed += 1;
      }
    }

    for (const group of groups.values()) {
      group.pages.sort((left, right) => left - right);
    }

    return [...groups.values()];
  });

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_TO_IMAGES_TOOL_ID,
      route: '/pdf-to-images',
      copy: PDF_TO_IMAGES_COPY,
      verbPast: 'rendered',
      toolLabel: 'image',
      optionsSchemaVersion: 1,
    });
  }

  dpiLabel(dpi: DpiPreset): string {
    return `${dpi} DPI`;
  }

  dpiHint(dpi: DpiPreset): string {
    return this.i18n.t(DPI_HINTS[dpi]);
  }

  formatLabel(format: ImageFormat): string {
    return this.i18n.t(FORMAT_LABELS[format]);
  }

  formatHint(format: ImageFormat): string {
    return this.i18n.t(FORMAT_HINTS[format]);
  }

  colorModeLabel(mode: ColorMode): string {
    return this.i18n.t(COLOR_LABELS[mode]);
  }

  pageList(group: PageGroup): string {
    const visible = group.pages.slice(0, 24);
    const rest = group.pages.length - visible.length;
    const list = visible.join(', ');

    return rest > 0 ? `${list} +${rest}` : list;
  }

  outputBadge(): string {
    const resolution = this.i18n.t('pdfPageOps.badge.summary', {
      value: this.formatLabel(this.format()).toUpperCase(),
      detail: this.dpiLabel(this.dpi()),
    });

    return this.colorMode() === 'gray'
      ? this.i18n.t('pdfPageOps.badge.summary', {
          value: resolution,
          detail: this.colorModeLabel('gray'),
        })
      : resolution;
  }

  onPagesInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.pages.set(value);
    this.actionMessage.set('');

    if (this.selection().issue || this.overPageCap()) {
      this.clearPlanForOptions();
      return;
    }

    this.refreshPlanForOptions();
  }

  selectDpi(dpi: DpiPreset): void {
    if (dpi === this.dpi()) {
      return;
    }
    this.dpi.set(dpi);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  selectFormat(format: ImageFormat): void {
    if (format === this.format()) {
      return;
    }
    this.format.set(format);
    if (format === 'jpeg') {
      // Transparency is a PNG-only feature; never send a stale true value.
      this.transparent.set(false);
    }
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onQualityInput(event: Event): void {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    const parsed = Number.parseInt(raw, 10);
    const quality = Number.isFinite(parsed)
      ? Math.min(MAX_QUALITY, Math.max(MIN_QUALITY, parsed))
      : DEFAULT_QUALITY;

    if (quality === this.quality()) {
      return;
    }
    this.quality.set(quality);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  selectColorMode(mode: ColorMode): void {
    if (mode === this.colorMode()) {
      return;
    }
    this.colorMode.set(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onTransparentToggle(event: Event): void {
    const checked = (event.target as HTMLInputElement | null)?.checked ?? false;
    if (this.format() !== 'png') {
      this.transparent.set(false);
      return;
    }
    this.transparent.set(checked);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  protected override toolBlocked(): boolean {
    return this.selection().issue !== null || this.overPageCap();
  }

  protected override extraHelper(): string {
    return this.pageError() || this.overCapMessage();
  }

  protected defaultOptions(): Record<string, unknown> {
    return { ...defaultOptions() };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return normalizeOptions(stored);
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeOptions(options);
    this.pages.set(restored.pages ?? '');
    this.dpi.set(restored.dpi ?? 150);
    this.format.set(restored.format ?? 'png');
    this.quality.set(restored.quality ?? DEFAULT_QUALITY);
    this.colorMode.set(restored.colorMode ?? 'color');
    this.transparent.set(
      (restored.transparent ?? false) && (restored.format ?? 'png') === 'png',
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return { ...defaultOptions(), ...this.optionsPayload() };
  }

  protected buildOptions(): Record<string, unknown> {
    return this.optionsPayload();
  }

  private optionsPayload(): PdfToImagesOptions {
    return {
      pages: this.pages().trim(),
      dpi: this.dpi(),
      format: this.format(),
      quality: this.quality(),
      colorMode: this.colorMode(),
      transparent: this.format() === 'png' ? this.transparent() : false,
    };
  }
}
