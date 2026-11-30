import { DOCUMENT } from '@angular/common';
import {
  Component,
  ElementRef,
  HostListener,
  OnDestroy,
  OnInit,
  ViewChild,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { X, Download, LucideAngularModule } from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { I18nService } from '../../services/i18n.service';
import { InsightsRecapResponse, Wails } from '../../services/wails';
import {
  formatDelta,
  formatDurationMs,
  formatPercent,
  humanizeBytes,
} from './insights-format';

export type RecapPeriod = 'month' | 'year';

interface RecapFigure {
  key: string;
  label: string;
  value: string;
  detail: string;
}

interface RecapSummary {
  periodLabel: string;
  periodLong: string;
  files: string;
  figures: RecapFigure[];
  comparisonFiles: string;
  comparisonBytes: string;
}

type ActionTone = 'success' | 'warning' | 'info';

const CANVAS_WIDTH = 1080;
const CANVAS_HEIGHT = 1350;

/**
 * The shareable recap. It renders real DOM first (screen readers and keyboard
 * users get the whole summary), and only exports a PNG when asked. The canvas
 * is a rendering of the same numbers, never the only representation.
 */
@Component({
  selector: 'app-insights-recap',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './insights-recap.html',
  styleUrl: './insights-recap.css',
})
export class InsightsRecap implements OnInit, OnDestroy {
  readonly i18n = inject(I18nService);
  private readonly wails = inject(Wails);
  private readonly document = inject(DOCUMENT);

  readonly closed = output<void>();

  readonly period = signal<RecapPeriod>('month');
  readonly data = signal<InsightsRecapResponse | null>(null);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionMessage = signal('');
  readonly actionTone = signal<ActionTone>('success');
  readonly saving = signal(false);

  readonly closeIcon = X;
  readonly downloadIcon = Download;

  private requestId = 0;
  private focusOrigin: HTMLElement | null = null;

  @ViewChild('recapDialog') private dialog?: ElementRef<HTMLElement>;
  @ViewChild('recapClose') private closeButton?: ElementRef<HTMLButtonElement>;

  readonly isEmpty = computed(() => {
    const data = this.data();
    return !!data && data.success && data.jobs === 0;
  });

  readonly summary = computed<RecapSummary | null>(() => {
    const data = this.data();
    if (!data || !data.success) {
      return null;
    }

    return {
      periodLong: this.formatPeriod(data),
      periodLabel: this.periodLabel(data.period),
      files: String(data.files),
      figures: this.buildFigures(data),
      comparisonFiles: this.comparisonLine(
        'insights.recap.comparisonFiles',
        data.previousFiles > 0,
        data.files,
        data.previousFiles,
      ),
      comparisonBytes: this.comparisonLine(
        'insights.recap.comparisonBytes',
        data.previousBytes > 0,
        data.outputBytes,
        data.previousBytes,
      ),
    };
  });

  readonly hasComparison = computed(() => {
    const summary = this.summary();
    return (
      !!summary && (!!summary.comparisonFiles || !!summary.comparisonBytes)
    );
  });

  ngOnInit(): void {
    this.focusOrigin = this.document.activeElement as HTMLElement | null;
    void this.load(this.period());
  }

  ngAfterViewInit(): void {
    this.closeButton?.nativeElement.focus();
  }

  ngOnDestroy(): void {
    const origin = this.focusOrigin;
    this.focusOrigin = null;
    origin?.focus();
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      this.close();
    }
  }

  selectPeriod(period: RecapPeriod): void {
    if (this.period() === period) {
      return;
    }
    this.period.set(period);
    void this.load(period);
  }

  retry(): void {
    void this.load(this.period());
  }

  close(): void {
    this.closed.emit();
  }

  onBackdrop(event: MouseEvent): void {
    if (event.target === event.currentTarget) {
      this.close();
    }
  }

  /** Keeps Tab inside the dialog: focus must never escape to the page behind. */
  onDialogKeydown(event: KeyboardEvent): void {
    if (event.key !== 'Tab') {
      return;
    }
    const focusable = this.focusableElements();
    if (focusable.length === 0) {
      event.preventDefault();
      return;
    }
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    const active = this.document.activeElement;

    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  }

  formatDate(date: string): string {
    const [year, month, day] = date.split('-').map(Number);
    if (!year || !month || !day) {
      return date;
    }
    return new Date(year, month - 1, day).toLocaleDateString(
      this.i18n.locale(),
      { month: 'short', day: 'numeric', year: 'numeric' },
    );
  }

  formatHour(hour: number): string {
    if (!Number.isFinite(hour) || hour < 0) {
      return '—';
    }
    const start = String(Math.min(23, Math.trunc(hour))).padStart(2, '0');
    const end = String(Math.min(24, Math.trunc(hour) + 1)).padStart(2, '0');
    return `${start}:00–${end}:00`;
  }

  /**
   * Renders the same summary to a 1080×1350 canvas and hands the base64 PNG to
   * the backend. The dialog stays open so the user can export again or read the
   * failure message in place.
   */
  async savePng(): Promise<void> {
    if (this.saving()) {
      return;
    }
    const summary = this.summary();
    if (!summary) {
      return;
    }

    this.saving.set(true);
    this.actionMessage.set('');
    try {
      const canvas = this.document.createElement('canvas');
      canvas.width = CANVAS_WIDTH;
      canvas.height = CANVAS_HEIGHT;
      const context = canvas.getContext('2d');
      if (!context) {
        this.setAction(this.i18n.t('insights.recap.renderError'), 'warning');
        return;
      }

      this.drawRecap(context, summary);
      const dataUrl = canvas.toDataURL('image/png');
      const comma = dataUrl.indexOf(',');
      const base64 = comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl;
      if (!base64) {
        this.setAction(this.i18n.t('insights.recap.renderError'), 'warning');
        return;
      }

      const response = await this.wails.saveRecapImage(
        base64,
        this.suggestedName(),
      );
      if (response.success) {
        this.setAction(
          response.message || this.i18n.t('insights.recap.saved'),
          'success',
        );
        return;
      }
      this.setAction(
        this.isCancel(response.message)
          ? this.i18n.t('insights.recap.cancelled')
          : response.message || this.i18n.t('insights.recap.saveError'),
        this.isCancel(response.message) ? 'info' : 'warning',
      );
    } catch {
      this.setAction(this.i18n.t('insights.recap.saveError'), 'warning');
    } finally {
      this.saving.set(false);
    }
  }

  private async load(period: RecapPeriod): Promise<void> {
    const request = ++this.requestId;
    this.loading.set(true);
    this.error.set('');
    this.actionMessage.set('');

    try {
      const response = await this.wails.getInsightsRecap(period);
      if (request !== this.requestId) {
        return;
      }
      if (!response.success) {
        this.error.set(
          response.message || this.i18n.t('insights.recap.errorTitle'),
        );
        return;
      }
      this.data.set(response);
    } catch {
      if (request === this.requestId) {
        this.error.set(this.i18n.t('insights.recap.errorTitle'));
      }
    } finally {
      if (request === this.requestId) {
        this.loading.set(false);
      }
    }
  }

  private buildFigures(data: InsightsRecapResponse): RecapFigure[] {
    return [
      {
        key: 'jobs',
        label: this.i18n.t('insights.recap.jobs'),
        value: String(data.jobs),
        detail: '',
      },
      {
        key: 'written',
        label: this.i18n.t('insights.recap.written'),
        value: humanizeBytes(data.outputBytes),
        detail: '',
      },
      {
        key: 'net',
        label: this.i18n.t('insights.recap.net'),
        value: humanizeBytes(data.netBytes),
        detail: '',
      },
      {
        key: 'topTool',
        label: this.i18n.t('insights.recap.topTool'),
        value: data.topTool || '—',
        detail:
          data.topToolItems > 0
            ? this.i18n.t('insights.recap.topToolDetail', {
                count: data.topToolItems,
              })
            : '',
      },
      {
        key: 'busiestDay',
        label: this.i18n.t('insights.recap.busiestDay'),
        value: data.busiestDay ? this.formatDate(data.busiestDay) : '—',
        detail:
          data.busiestDayFiles > 0
            ? this.i18n.t('insights.recap.busiestDayDetail', {
                count: data.busiestDayFiles,
              })
            : '',
      },
      {
        key: 'busiestHour',
        label: this.i18n.t('insights.recap.busiestHour'),
        value: data.jobs > 0 ? this.formatHour(data.busiestHour) : '—',
        detail: '',
      },
      {
        key: 'streak',
        label: this.i18n.t('insights.recap.streak'),
        value: String(data.streakDays),
        detail:
          data.streakDays > 0
            ? this.i18n.t('insights.recap.streakDetail', {
                count: data.streakDays,
              })
            : '',
      },
      {
        key: 'format',
        label: this.i18n.t('insights.recap.format'),
        value: data.mostCommonFormat
          ? this.formatPair(data.mostCommonFormat)
          : '—',
        detail: '',
      },
      {
        key: 'reclaimed',
        label: this.i18n.t('insights.recap.reclaimed'),
        value: humanizeBytes(data.savedBytes),
        detail: '',
      },
      {
        key: 'timeSaved',
        label: this.i18n.t('insights.recap.timeSaved'),
        value:
          data.timeSavedMinutes > 0
            ? formatDurationMs(data.timeSavedMinutes * 60000)
            : '—',
        detail: '',
      },
      {
        key: 'success',
        label: this.i18n.t('insights.recap.successRate'),
        value: data.files + data.jobs > 0 ? formatPercent(data.successRate) : '—',
        detail: '',
      },
    ];
  }

  private comparisonLine(
    key: TranslationKey,
    available: boolean,
    current: number,
    previous: number,
  ): string {
    if (!available || previous <= 0) {
      return '';
    }
    const change = ((current - previous) / previous) * 100;
    const formatted = formatDelta(change);
    return this.i18n.t(key, {
      value: formatted.signed,
      period: this.i18n.t(
        `insights.recap.previous.${this.period()}` as TranslationKey,
      ),
    });
  }

  private formatPair(pair: string): string {
    const [from = '', to = ''] = pair.split('>');
    return `${from.toUpperCase()} → ${to.toUpperCase()}`;
  }

  private periodLabel(period: string): string {
    return this.i18n.t(
      period === 'year'
        ? 'insights.recap.period.year'
        : 'insights.recap.period.month',
    );
  }

  private formatPeriod(data: InsightsRecapResponse): string {
    const date = new Date(data.from);
    if (Number.isNaN(date.getTime())) {
      return this.periodLabel(data.period);
    }
    if (data.period === 'year') {
      return String(date.getFullYear());
    }
    return date.toLocaleDateString(this.i18n.locale(), {
      month: 'long',
      year: 'numeric',
    });
  }

  private suggestedName(): string {
    const data = this.data();
    const date = data ? new Date(data.from) : new Date();
    const safe = Number.isNaN(date.getTime()) ? new Date() : date;
    const month = String(safe.getMonth() + 1).padStart(2, '0');
    return `fileforge-recap-${this.period()}-${safe.getFullYear()}-${month}.png`;
  }

  private setAction(message: string, tone: ActionTone): void {
    this.actionMessage.set(message);
    this.actionTone.set(tone);
  }

  private isCancel(message: string | undefined): boolean {
    return !!message && /cancel/i.test(message);
  }

  private focusableElements(): HTMLElement[] {
    const root = this.dialog?.nativeElement;
    if (!root) {
      return [];
    }
    return Array.from(
      root.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      ),
    );
  }

  /** Paints the recap: dark canvas, one clear hierarchy, period footer. */
  private drawRecap(
    context: CanvasRenderingContext2D,
    summary: RecapSummary,
  ): void {
    const sans = '"Archivo Variable", "Archivo", system-ui, sans-serif';
    const mono = '"IBM Plex Mono", ui-monospace, monospace';
    const left = 72;
    const right = CANVAS_WIDTH - 72;
    const contentWidth = right - left;

    context.fillStyle = '#0b0d10';
    context.fillRect(0, 0, CANVAS_WIDTH, CANVAS_HEIGHT);

    context.fillStyle = '#ff8a3d';
    context.fillRect(left, 78, 64, 5);

    context.fillStyle = '#ffa564';
    context.font = `600 22px ${mono}`;
    context.textBaseline = 'alphabetic';
    context.fillText('FILEFORGE · INSIGHTS', left, 130);

    context.fillStyle = '#f4f1ea';
    context.font = `700 74px ${sans}`;
    context.fillText(this.i18n.t('insights.recap.title'), left, 222);

    context.fillStyle = '#8b949f';
    context.font = `400 30px ${sans}`;
    context.fillText(summary.periodLabel, left, 272);

    context.strokeStyle = '#262c35';
    context.lineWidth = 2;
    context.beginPath();
    context.moveTo(left, 318);
    context.lineTo(right, 318);
    context.stroke();

    context.fillStyle = '#8b949f';
    context.font = `600 22px ${mono}`;
    context.fillText(
      this.i18n.t('insights.recap.files').toUpperCase(),
      left,
      386,
    );

    context.fillStyle = '#f4f1ea';
    context.font = `700 156px ${sans}`;
    context.fillText(summary.files, left, 528);

    const columns = 3;
    const cellWidth = contentWidth / columns;
    const startY = 610;
    const rowHeight = 152;
    summary.figures.forEach((figure, index) => {
      const column = index % columns;
      const row = Math.floor(index / columns);
      const x = left + column * cellWidth;
      const y = startY + row * rowHeight;

      context.fillStyle = '#8b949f';
      context.font = `500 20px ${mono}`;
      context.fillText(figure.label.toUpperCase(), x, y);

      context.fillStyle = '#f4f1ea';
      context.font = `650 38px ${sans}`;
      context.fillText(
        this.fitText(context, figure.value, cellWidth - 18),
        x,
        y + 48,
      );

      if (figure.detail) {
        context.fillStyle = '#8b949f';
        context.font = `400 22px ${sans}`;
        context.fillText(
          this.fitText(context, figure.detail, cellWidth - 18),
          x,
          y + 84,
        );
      }
    });

    const footerY = 1300;
    if (this.hasComparison()) {
      context.fillStyle = '#c9c4b9';
      context.font = `400 24px ${sans}`;
      const comparison = [summary.comparisonFiles, summary.comparisonBytes]
        .filter(Boolean)
        .join('  ·  ');
      context.fillText(
        this.fitText(context, comparison, contentWidth),
        left,
        1206,
      );
    }

    context.strokeStyle = '#262c35';
    context.lineWidth = 2;
    context.beginPath();
    context.moveTo(left, 1238);
    context.lineTo(right, 1238);
    context.stroke();

    context.fillStyle = '#8b949f';
    context.font = `500 24px ${sans}`;
    context.fillText(summary.periodLong, left, footerY);

    context.textAlign = 'right';
    context.fillText(
      this.i18n.t('insights.recap.canvasBrand'),
      right,
      footerY,
    );
    context.textAlign = 'left';
  }

  private fitText(
    context: CanvasRenderingContext2D,
    text: string,
    maxWidth: number,
  ): string {
    if (context.measureText(text).width <= maxWidth) {
      return text;
    }
    let trimmed = text;
    while (trimmed.length > 1 && context.measureText(`${trimmed}…`).width > maxWidth) {
      trimmed = trimmed.slice(0, -1);
    }
    return `${trimmed}…`;
  }
}
