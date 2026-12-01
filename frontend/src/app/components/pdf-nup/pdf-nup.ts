import { Component, computed, signal } from '@angular/core';
import {
  FolderOpen,
  Layers,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import { PdfPageOpsToolPage, pdfPageOpsDeps } from '../pdf-page-ops/pdf-page-ops-tool-page';
import { PDF_NUP_COPY } from './pdf-nup-copy';

const PDF_NUP_TOOL_ID = 'tool.pdf.nup';

export type NUpPaper = 'A4' | 'Letter' | 'A3' | 'A5';
export type NUpOrientation = 'portrait' | 'landscape';
export type NUpBinding = 'long' | 'short';

/** Same set as `engine.NUpPerSheetValues`. */
export const NUP_PER_SHEET = [2, 4, 6, 8, 9, 16] as const;
/** Same booklet subset as `engine.NUpBookletPerSheetValues`. */
export const NUP_BOOKLET_PER_SHEET = [2, 4, 6, 8] as const;
export const NUP_PAPERS: readonly NUpPaper[] = ['A4', 'Letter', 'A3', 'A5'];

export type NUpOptions = {
  perSheet: number;
  paper: NUpPaper;
  orientation: NUpOrientation;
  border: boolean;
  booklet: boolean;
  binding: NUpBinding;
};

export function defaultNUpOptions(): NUpOptions {
  return {
    perSheet: 2,
    paper: 'A4',
    orientation: 'portrait',
    border: false,
    booklet: false,
    binding: 'long',
  };
}

function isPaper(value: unknown): value is NUpPaper {
  return NUP_PAPERS.includes(value as NUpPaper);
}

function isOrientation(value: unknown): value is NUpOrientation {
  return value === 'portrait' || value === 'landscape';
}

function isBinding(value: unknown): value is NUpBinding {
  return value === 'long' || value === 'short';
}

function isPerSheet(value: unknown): boolean {
  return (
    typeof value === 'number' &&
    (NUP_PER_SHEET as readonly number[]).includes(value)
  );
}

export function normalizeNUpOptions(
  stored: Record<string, unknown>,
): Partial<NUpOptions> {
  const result: Partial<NUpOptions> = {};
  if (isPerSheet(stored['perSheet'])) {
    result.perSheet = stored['perSheet'] as number;
  }
  if (isPaper(stored['paper'])) {
    result.paper = stored['paper'];
  }
  if (isOrientation(stored['orientation'])) {
    result.orientation = stored['orientation'];
  }
  if (isBinding(stored['binding'])) {
    result.binding = stored['binding'];
  }
  if (typeof stored['border'] === 'boolean') {
    result.border = stored['border'];
  }
  if (typeof stored['booklet'] === 'boolean') {
    result.booklet = stored['booklet'];
  }

  return result;
}

/** Output pages for one source page count; mirrors `engine.NUpExpectedPageCount`. */
export function nupOutputPageCount(
  pageCount: number,
  perSheet: number,
  booklet: boolean,
): number {
  if (pageCount < 1) {
    return 0;
  }
  if (booklet) {
    return 2 * Math.ceil(pageCount / (2 * perSheet));
  }

  return Math.ceil(pageCount / perSheet);
}

/**
 * N-up and booklet imposition. The grid is one of the pdfcpu-supported tile
 * counts, the paper set is fixed so the output size is verifiable, and the
 * booklet mode adds page reordering and blank padding.
 */
@Component({
  selector: 'app-pdf-nup',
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
  templateUrl: './pdf-nup.html',
  styleUrls: ['./pdf-nup.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfNUp extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly layersIcon = Layers;

  readonly perSheetOptions = NUP_PER_SHEET;
  readonly papers = NUP_PAPERS;
  readonly orientations: readonly NUpOrientation[] = ['portrait', 'landscape'];
  readonly bindings: readonly NUpBinding[] = ['long', 'short'];

  readonly perSheet = signal(2);
  readonly paper = signal<NUpPaper>('A4');
  readonly orientation = signal<NUpOrientation>('portrait');
  readonly border = signal(false);
  readonly booklet = signal(false);
  readonly binding = signal<NUpBinding>('long');

  readonly outputPages = computed(() => {
    const counts = this.knownPageCounts();
    if (counts.length === 0) {
      return 0;
    }
    return counts.reduce(
      (total, count) =>
        total + nupOutputPageCount(count, this.perSheet(), this.booklet()),
      0,
    );
  });

  readonly tileCount = computed(() => this.perSheet());

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_NUP_TOOL_ID,
      route: '/pdf-nup',
      copy: PDF_NUP_COPY,
      verbPast: 'imposed',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });
  }

  perSheetLabel(value: number): string {
    return this.i18n.t('pdfNup.perSheet.value', { count: value });
  }

  paperLabel(paper: NUpPaper): string {
    return this.i18n.t(`pdfNup.paper.${paper}`);
  }

  orientationLabel(orientation: NUpOrientation): string {
    return this.i18n.t(`pdfNup.orientation.${orientation}`);
  }

  bindingLabel(binding: NUpBinding): string {
    return this.i18n.t(`pdfNup.binding.${binding}`);
  }

  perSheetDisabled(value: number): boolean {
    return this.booklet() && !(NUP_BOOKLET_PER_SHEET as readonly number[]).includes(value);
  }

  selectPerSheet(value: number): void {
    if (value === this.perSheet()) {
      return;
    }
    this.perSheet.set(value);
    this.onOptionChange();
  }

  selectPaper(value: NUpPaper): void {
    if (value === this.paper()) {
      return;
    }
    this.paper.set(value);
    this.onOptionChange();
  }

  selectOrientation(value: NUpOrientation): void {
    if (value === this.orientation()) {
      return;
    }
    this.orientation.set(value);
    this.onOptionChange();
  }

  selectBinding(value: NUpBinding): void {
    if (value === this.binding()) {
      return;
    }
    this.binding.set(value);
    this.onOptionChange();
  }

  onPaperChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value;
    if (isPaper(value)) {
      this.selectPaper(value);
    }
  }

  onBorderToggle(event: Event): void {
    this.border.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.onOptionChange();
  }

  onBookletToggle(event: Event): void {
    const booklet = !!(event.target as HTMLInputElement | null)?.checked;
    this.booklet.set(booklet);
    if (booklet && this.perSheetDisabled(this.perSheet())) {
      this.perSheet.set(2);
    }
    this.onOptionChange();
  }

  outputBadge(): string {
    const detail = this.i18n.t('pdfNup.badge.detail', {
      paper: this.paperLabel(this.paper()),
      orientation: this.orientationLabel(this.orientation()),
    });
    const value = this.i18n.t('pdfNup.badge.value', {
      count: this.perSheet(),
    });
    return this.i18n.t('pdfPageOps.badge.summary', { value, detail });
  }

  outputPagesLabel(): string {
    const pages = this.outputPages();
    if (pages === 0) {
      return this.i18n.t('pdfNup.output.unknown');
    }
    return this.i18n.t('pdfNup.output.pages', { count: pages });
  }

  protected defaultOptions(): Record<string, unknown> {
    return { ...defaultNUpOptions() };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return normalizeNUpOptions(stored);
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeNUpOptions(options);
    this.perSheet.set(restored.perSheet ?? 2);
    this.paper.set(restored.paper ?? 'A4');
    this.orientation.set(restored.orientation ?? 'portrait');
    this.border.set(restored.border ?? false);
    this.booklet.set(restored.booklet ?? false);
    this.binding.set(restored.binding ?? 'long');
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return {
      perSheet: this.perSheet(),
      paper: this.paper(),
      orientation: this.orientation(),
      border: this.border(),
      booklet: this.booklet(),
      binding: this.binding(),
    };
  }

  private onOptionChange(): void {
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }
}
