import { Component, computed, signal } from '@angular/core';
import {
  FolderOpen,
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
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { PDF_FLATTEN_COPY } from './pdf-flatten-copy';

const PDF_FLATTEN_TOOL_ID = 'tool.pdf.flatten';

export type FlattenMode = 'lock' | 'annotations' | 'both';

export const FLATTEN_MODES: readonly FlattenMode[] = [
  'lock',
  'annotations',
  'both',
];

/**
 * PDF flatten. "lock" marks fields read-only with pdfcpu; "annotations" runs
 * Ghostscript with -dPreserveAnnots=false and draws annotation appearances into
 * the page; "both" locks first. The page states exactly which one it ran.
 */
@Component({
  selector: 'app-pdf-flatten',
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
  templateUrl: './pdf-flatten.html',
  styleUrls: ['./pdf-flatten.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfFlatten extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly modes = FLATTEN_MODES;

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_FLATTEN_TOOL_ID,
      route: '/pdf-flatten',
      copy: PDF_FLATTEN_COPY,
      verbPast: 'flattened',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });
  }

  readonly mode = signal<FlattenMode>('lock');

  readonly lastMethodLabel = computed(() => {
    const job = this.terminalJob();
    const item = job?.items?.find((entry) => entry.success);
    const method = item?.details?.['method'];
    if (typeof method !== 'string' || method.length === 0) {
      return '';
    }
    const annotations = item?.details?.['annotationCount'];
    const fields = item?.details?.['fieldCount'];
    const methodKey =
      method === 'lock'
        ? 'pdfFlatten.result.method.lock'
        : method === 'ghostscript'
          ? 'pdfFlatten.result.method.ghostscript'
          : method === 'lock+ghostscript'
            ? 'pdfFlatten.result.method.lock+ghostscript'
            : '';
    if (!methodKey) {
      return '';
    }
    const parts = [this.i18n.t(methodKey)];
    if (typeof annotations === 'number') {
      parts.push(
        this.i18n.t('pdfFlatten.result.annotations', { count: annotations }),
      );
    }
    if (typeof fields === 'number') {
      parts.push(this.i18n.t('pdfFlatten.result.fields', { count: fields }));
    }
    return parts.join(' · ');
  });

  modeLabel(mode: FlattenMode): string {
    return this.i18n.t(`pdfFlatten.mode.${mode}`);
  }

  modeHelp(mode: FlattenMode): string {
    return this.i18n.t(`pdfFlatten.mode.${mode}.help`);
  }

  selectMode(mode: FlattenMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  override outputBadge(): string {
    return this.i18n.t(`pdfFlatten.badge.${this.mode()}`);
  }

  protected defaultOptions(): Record<string, unknown> {
    return { mode: 'lock' };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const mode = stored['mode'];
    if (mode === 'lock' || mode === 'annotations' || mode === 'both') {
      return { mode };
    }
    return {};
  }

  protected override applyOptions(options: Record<string, unknown>): void {
    const normalized = this.normalizeOptions(options);
    this.mode.set((normalized['mode'] as FlattenMode | undefined) ?? 'lock');
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return { mode: this.mode() };
  }
}
