import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  ArrowDownRight,
  ArrowUpRight,
  ChartNoAxesColumn,
  LucideAngularModule,
  Minus,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  TriangleAlert,
  type LucideIconData,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { I18nService } from '../../services/i18n.service';
import { ToolRegistryService } from '../../services/tool-registry.service';
import {
  InsightsDay,
  InsightsKPI,
  InsightsRange,
  InsightsResponse,
  InsightsToolRow,
  Wails,
} from '../../services/wails';
import type { ToolDefinition } from '../../config/tools';
import {
  formatDelta,
  formatDurationMs,
  formatPercent,
  formatThroughput,
  humanizeBytes,
  type DeltaUnit,
  type FormattedDelta,
} from './insights-format';
import { InsightsBreakdown } from './insights-breakdown';
import { InsightsHeatmap } from './insights-heatmap';
import { InsightsRecap } from './insights-recap';
import { InsightsSparkline } from './insights-sparkline';
import { InsightsTimeSaved } from './insights-time-saved';

type SortKey =
  | 'jobs'
  | 'successRate'
  | 'p95Ms'
  | 'throughputMBps'
  | 'timeSavedMinutes'
  | 'netBytes';

type SortDirection = 'asc' | 'desc';

interface SortState {
  key: SortKey;
  direction: SortDirection;
}

interface RangeOption {
  value: InsightsRange;
  labelKey: TranslationKey;
}

interface CardDelta {
  direction: FormattedDelta['direction'];
  signed: string;
  aria: string;
  icon: LucideIconData;
}

interface KpiCard {
  key: string;
  labelKey: TranslationKey;
  value: string;
  secondary: string;
  isText: boolean;
  delta: CardDelta | null;
}

interface ToolColumn {
  key: string;
  labelKey: TranslationKey;
  sortKey: SortKey | null;
}

function isoKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

function lastWeeks(days: readonly InsightsDay[], weeks: number): InsightsDay[] {
  const today = new Date();
  const todayKey = isoKey(today);
  const start = new Date(today.getFullYear(), today.getMonth(), today.getDate());
  start.setDate(start.getDate() - (weeks * 7 - 1));
  const startKey = isoKey(start);

  return days.filter((day) => day.date >= startKey && day.date <= todayKey);
}

/**
 * Local analytics dashboard. It reads the aggregated metrics the backend keeps
 * on this machine, never sends anything away and does not add a chart library:
 * the two visualisations are small SVG components with a table fallback.
 */
@Component({
  selector: 'app-insights',
  standalone: true,
  imports: [
    RouterLink,
    LucideAngularModule,
    InsightsBreakdown,
    InsightsHeatmap,
    InsightsRecap,
    InsightsSparkline,
    InsightsTimeSaved,
  ],
  templateUrl: './insights.html',
  styleUrl: './insights.css',
})
export class Insights implements OnInit {
  readonly i18n = inject(I18nService);
  private readonly registry = inject(ToolRegistryService);
  private readonly router = inject(Router);
  private readonly wails = inject(Wails);

  readonly range = signal<InsightsRange>('30d');
  readonly data = signal<InsightsResponse | null>(null);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionMessage = signal('');
  readonly enabling = signal(false);
  readonly sort = signal<SortState>({ key: 'jobs', direction: 'desc' });
  readonly recapOpen = signal(false);

  private readonly heatmapState = signal<InsightsDay[]>([]);
  private requestId = 0;
  private heatmapRequestId = 0;

  readonly insightsIcon = ChartNoAxesColumn;
  readonly shieldIcon = ShieldCheck;
  readonly refreshIcon = RefreshCw;
  readonly recapIcon = Sparkles;
  readonly alertIcon = TriangleAlert;

  readonly skeletonCards = [0, 1, 2, 3, 4];

  readonly rangeOptions: readonly RangeOption[] = [
    { value: '7d', labelKey: 'insights.range.7d' },
    { value: '30d', labelKey: 'insights.range.30d' },
    { value: '90d', labelKey: 'insights.range.90d' },
    { value: '12m', labelKey: 'insights.range.12m' },
    { value: 'all', labelKey: 'insights.range.all' },
  ];

  readonly toolColumns: readonly ToolColumn[] = [
    { key: 'jobs', labelKey: 'insights.tools.jobs', sortKey: 'jobs' },
    { key: 'items', labelKey: 'insights.tools.items', sortKey: null },
    {
      key: 'success',
      labelKey: 'insights.tools.success',
      sortKey: 'successRate',
    },
    { key: 'p50', labelKey: 'insights.tools.p50', sortKey: null },
    { key: 'p95', labelKey: 'insights.tools.p95', sortKey: 'p95Ms' },
    {
      key: 'throughput',
      labelKey: 'insights.tools.throughput',
      sortKey: 'throughputMBps',
    },
    { key: 'io', labelKey: 'insights.tools.io', sortKey: null },
    { key: 'net', labelKey: 'insights.tools.net', sortKey: 'netBytes' },
    {
      key: 'timeSaved',
      labelKey: 'insights.tools.timeSaved',
      sortKey: 'timeSavedMinutes',
    },
  ];

  readonly formatPercent = formatPercent;
  readonly formatDuration = formatDurationMs;
  readonly formatThroughput = formatThroughput;
  readonly humanizeBytes = humanizeBytes;

  readonly daily = computed(() => this.data()?.daily ?? []);
  readonly tools = computed(() => this.data()?.tools ?? []);
  readonly reliability = computed(() => this.data()?.reliability ?? []);
  readonly codes = computed(() => this.data()?.codes ?? []);
  readonly formats = computed(() => this.data()?.formats ?? []);
  readonly space = computed(
    () => this.data()?.space ?? { savedBytes: 0, addedBytes: 0 },
  );
  readonly timeSaved = computed(
    () => this.data()?.timeSaved ?? { minutes: 0, itemsWithoutBaseline: 0 },
  );

  readonly enabled = computed(() => this.data()?.enabled !== false);
  readonly isDisabled = computed(
    () => this.data() !== null && this.data()?.enabled === false,
  );
  readonly isEmpty = computed(() => {
    const data = this.data();
    if (!data) {
      return false;
    }
    return (
      data.kpi.jobs === 0 &&
      data.kpi.attempts === 0 &&
      data.tools.length === 0 &&
      data.daily.every((day) => day.files === 0)
    );
  });
  readonly hasContent = computed(
    () => this.data() !== null && this.enabled() && !this.isEmpty(),
  );
  readonly showEmptyState = computed(
    () => this.data() !== null && this.enabled() && this.isEmpty(),
  );

  readonly heatmapData = computed(() =>
    this.heatmapState().length > 0 ? this.heatmapState() : this.daily(),
  );

  readonly rangeCoverage = computed(() => {
    const data = this.data();
    if (!data) {
      return '';
    }
    return data.range === 'all'
      ? this.i18n.t('insights.range.allCoverage')
      : this.i18n.t('insights.range.coverage', {
          days: data.coverageDays,
        });
  });

  readonly kpiCards = computed<KpiCard[]>(() => {
    const data = this.data();
    if (!data) {
      return [];
    }
    const kpi = data.kpi;
    const previous = data.previous;
    const delta = data.delta;
    const saved = data.space.savedBytes;
    const added = data.space.addedBytes;

    return [
      {
        key: 'files',
        labelKey: 'insights.kpi.files',
        value: String(kpi.files),
        secondary: '',
        isText: false,
        delta: this.buildDelta(
          previous,
          delta?.filesPct,
          'insights.metric.files',
        ),
      },
      {
        key: 'written',
        labelKey: 'insights.kpi.written',
        value: humanizeBytes(kpi.outputBytes),
        secondary: this.i18n.t('insights.kpi.read', {
          size: humanizeBytes(kpi.inputBytes),
        }),
        isText: false,
        delta: this.buildDelta(
          previous,
          delta?.bytesPct,
          'insights.metric.written',
        ),
      },
      {
        key: 'net',
        labelKey: 'insights.kpi.net',
        value: humanizeBytes(kpi.netBytes),
        secondary:
          kpi.netBytes <= 0
            ? this.i18n.t('insights.kpi.saved', {
                size: humanizeBytes(saved),
              })
            : this.i18n.t('insights.kpi.added', {
                size: humanizeBytes(added),
              }),
        isText: false,
        // The backend tracks output bytes for this comparison; the accessible
        // sentence names the metric instead of implying net-space history.
        delta: this.buildDelta(
          previous,
          delta?.bytesPct,
          'insights.metric.output',
        ),
      },
      {
        key: 'success',
        labelKey: 'insights.kpi.success',
        value:
          kpi.attempts === 0
            ? this.i18n.t('insights.noData')
            : formatPercent(kpi.successRate),
        secondary:
          kpi.attempts === 0
            ? ''
            : this.i18n.t('insights.kpi.attempts', { count: kpi.attempts }),
        isText: kpi.attempts === 0,
        delta: this.buildDelta(
          previous,
          delta?.successRatePts,
          'insights.metric.success',
          'points',
        ),
      },
      {
        key: 'active',
        labelKey: 'insights.kpi.activeDays',
        value: String(kpi.activeDays),
        secondary:
          kpi.streak > 0
            ? this.i18n.t('insights.kpi.streak', { count: kpi.streak })
            : this.i18n.t('insights.kpi.noStreak'),
        isText: false,
        delta: this.buildDelta(
          previous,
          delta?.jobsPct,
          'insights.metric.jobs',
        ),
      },
    ];
  });

  readonly sortedTools = computed(() => {
    const { key, direction } = this.sort();
    const sign = direction === 'asc' ? 1 : -1;
    return [...this.tools()].sort((left, right) => {
      const difference = left[key] - right[key];
      if (difference !== 0) {
        return difference * sign;
      }
      return left.name.localeCompare(right.name);
    });
  });

  readonly heatmapSummary = computed(() => {
    const days = lastWeeks(this.heatmapData(), 26);
    const files = days.reduce((total, day) => total + day.files, 0);
    const active = days.filter((day) => day.files > 0).length;
    return this.i18n.t('insights.heatmap.aria', { files, active });
  });

  readonly sparklineSummary = computed(() => {
    const days = this.daily();
    if (days.length === 0) {
      return '';
    }
    const files = days.reduce((total, day) => total + day.files, 0);
    return this.i18n.t('insights.sparkline.aria', {
      from: this.formatDate(days[0].date),
      to: this.formatDate(days[days.length - 1].date),
      files,
      days: days.length,
    });
  });

  ngOnInit(): void {
    void this.refresh();
  }

  /** Loads the selected range and the independent heatmap window together. */
  async refresh(): Promise<void> {
    this.actionMessage.set('');
    await Promise.all([this.loadInsights(this.range()), this.loadHeatmap()]);
  }

  selectRange(value: InsightsRange): void {
    if (this.range() === value) {
      return;
    }
    this.range.set(value);
    void this.loadInsights(value);
  }

  retry(): void {
    void this.refresh();
  }

  /** Opens the recap modal; it owns its own period toggle and export. */
  openRecap(): void {
    this.recapOpen.set(true);
  }

  closeRecap(): void {
    this.recapOpen.set(false);
  }

  /** Turns recording back on and reloads the dashboard with the new payload. */
  async enableStatistics(): Promise<void> {
    if (this.enabling()) {
      return;
    }

    this.enabling.set(true);
    this.actionMessage.set('');
    try {
      const response = await this.wails.setInsightsEnabled(true);
      if (!response.success) {
        this.actionMessage.set(
          response.message || this.i18n.t('insights.state.enableError'),
        );
        return;
      }
      await this.refresh();
    } finally {
      this.enabling.set(false);
    }
  }

  sortBy(key: SortKey): void {
    const current = this.sort();
    this.sort.set(
      current.key === key
        ? {
            key,
            direction: current.direction === 'desc' ? 'asc' : 'desc',
          }
        : { key, direction: 'desc' },
    );
  }

  ariaSort(key: SortKey): 'ascending' | 'descending' | 'none' {
    const current = this.sort();
    if (current.key !== key) {
      return 'none';
    }
    return current.direction === 'asc' ? 'ascending' : 'descending';
  }

  sortMark(key: SortKey): string {
    const current = this.sort();
    if (current.key !== key) {
      return '';
    }
    return current.direction === 'asc' ? '↑' : '↓';
  }

  toolFor(row: InsightsToolRow): ToolDefinition | null {
    return this.registry.findById(row.toolId);
  }

  toolLabel(row: InsightsToolRow): string {
    const tool = this.toolFor(row);
    return tool ? this.registry.toolName(tool) : row.name;
  }

  toolRoute(row: InsightsToolRow): string {
    return this.toolFor(row)?.route ?? '';
  }

  openTool(row: InsightsToolRow): void {
    const route = this.toolRoute(row);
    if (route) {
      void this.router.navigateByUrl(route);
    }
  }

  onToolSpace(event: Event, row: InsightsToolRow): void {
    if (!this.toolRoute(row)) {
      return;
    }
    event.preventDefault();
    this.openTool(row);
  }

  successText(row: InsightsToolRow): string {
    return row.items === 0
      ? this.i18n.t('insights.noData')
      : formatPercent(row.successRate);
  }

  timeSavedText(row: InsightsToolRow): string {
    return row.hasBaseline
      ? formatDurationMs(row.timeSavedMinutes * 60000)
      : '';
  }

  formatDate(date: string): string {
    const [year, month, day] = date.split('-').map(Number);
    if (!year || !month || !day) {
      return date;
    }
    return new Date(year, month - 1, day).toLocaleDateString(
      this.i18n.locale(),
      { month: 'short', day: 'numeric' },
    );
  }

  private buildDelta(
    previous: InsightsKPI | null,
    value: number | undefined,
    metric: TranslationKey,
    unit: DeltaUnit = 'percent',
  ): CardDelta | null {
    if (!previous || value === undefined) {
      return null;
    }

    const formatted = formatDelta(value, unit);
    const key: TranslationKey =
      formatted.direction === 'up'
        ? 'insights.delta.up'
        : formatted.direction === 'down'
          ? 'insights.delta.down'
          : 'insights.delta.flat';

    return {
      direction: formatted.direction,
      signed: formatted.signed,
      aria: this.i18n.t(key, {
        metric: this.i18n.t(metric),
        value: formatted.amount,
      }),
      icon:
        formatted.direction === 'up'
          ? ArrowUpRight
          : formatted.direction === 'down'
            ? ArrowDownRight
            : Minus,
    };
  }

  private async loadInsights(range: InsightsRange): Promise<void> {
    const request = ++this.requestId;
    this.loading.set(true);
    this.error.set('');

    try {
      const response = await this.wails.getInsights(range);
      if (request !== this.requestId) {
        return;
      }
      if (!response.success) {
        this.error.set(
          response.message || this.i18n.t('insights.state.errorTitle'),
        );
        return;
      }
      this.data.set(response);
    } catch {
      if (request === this.requestId) {
        this.error.set(this.i18n.t('insights.state.errorTitle'));
      }
    } finally {
      if (request === this.requestId) {
        this.loading.set(false);
      }
    }
  }

  /**
   * The heatmap always covers 26 weeks, so it asks for the longest stable
   * window once instead of following the selected range. A failure here must
   * never replace the selected-range dashboard: the page falls back to the
   * range daily series.
   */
  private async loadHeatmap(): Promise<void> {
    const request = ++this.heatmapRequestId;
    try {
      const response = await this.wails.getInsights('12m');
      if (request !== this.heatmapRequestId) {
        return;
      }
      if (response.success) {
        this.heatmapState.set(response.daily);
      }
    } catch {
      // The selected range still renders; the grid degrades to its fallback.
    }
  }
}
