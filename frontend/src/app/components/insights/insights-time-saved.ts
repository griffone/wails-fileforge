import { Component, OnInit, computed, inject, input, signal } from '@angular/core';

import { I18nService } from '../../services/i18n.service';
import { ToolRegistryService } from '../../services/tool-registry.service';
import {
  InsightsTimeSaved as TimeSavedModel,
  InsightsToolRow,
  TimeSavedMethodologyRow,
  Wails,
} from '../../services/wails';
import { formatDurationMs } from './insights-format';

interface SavedRow {
  row: InsightsToolRow;
  label: string;
}

/**
 * The time-saved section: the estimated total, the per-tool contributors and a
 * disclosure that shows exactly which documented baselines produced the number.
 *
 * The estimate is deliberately honest: successful items whose tool has no
 * documented baseline are reported as "not estimated" and never counted.
 */
@Component({
  selector: 'app-insights-time-saved',
  standalone: true,
  templateUrl: './insights-time-saved.html',
  styleUrl: './insights-time-saved.css',
})
export class InsightsTimeSaved implements OnInit {
  readonly i18n = inject(I18nService);
  private readonly registry = inject(ToolRegistryService);
  private readonly wails = inject(Wails);

  readonly timeSaved = input<TimeSavedModel>({
    minutes: 0,
    itemsWithoutBaseline: 0,
  });
  readonly tools = input<readonly InsightsToolRow[]>([]);

  readonly methodologyRows = signal<readonly TimeSavedMethodologyRow[]>([]);
  readonly methodologyLoading = signal(true);
  readonly methodologyError = signal('');

  readonly formatDuration = formatDurationMs;

  readonly hasEstimate = computed(() => this.timeSaved().minutes > 0);

  readonly totalLabel = computed(() =>
    this.hasEstimate()
      ? formatDurationMs(this.timeSaved().minutes * 60000)
      : this.i18n.t('insights.timeSaved.none'),
  );

  readonly estimatedItems = computed(() =>
    this.tools()
      .filter((row) => row.hasBaseline)
      .reduce((total, row) => total + row.successItems, 0),
  );

  readonly contributors = computed<SavedRow[]>(() => {
    return this.tools()
      .filter((row) => row.successItems > 0)
      .sort((left, right) => {
        const leftMinutes = left.hasBaseline ? left.timeSavedMinutes : -1;
        const rightMinutes = right.hasBaseline ? right.timeSavedMinutes : -1;
        if (leftMinutes !== rightMinutes) {
          return rightMinutes - leftMinutes;
        }
        if (left.successItems !== right.successItems) {
          return right.successItems - left.successItems;
        }
        return left.toolId.localeCompare(right.toolId);
      })
      .map((row) => ({ row, label: this.toolLabel(row) }));
  });

  ngOnInit(): void {
    void this.loadMethodology();
  }

  toolLabel(row: InsightsToolRow): string {
    const tool = this.registry.findById(row.toolId);
    return tool ? this.registry.toolName(tool) : row.name || row.toolId;
  }

  savedText(row: InsightsToolRow): string {
    return formatDurationMs(row.timeSavedMinutes * 60000);
  }

  itemCount(count: number): string {
    return this.i18n.t('insights.timeSaved.items', { count });
  }

  private async loadMethodology(): Promise<void> {
    this.methodologyLoading.set(true);
    this.methodologyError.set('');
    try {
      const response = await this.wails.getInsightsMethodology();
      if (!response.success) {
        this.methodologyError.set(
          response.message || this.i18n.t('insights.timeSaved.methodologyError'),
        );
        return;
      }
      this.methodologyRows.set(response.rows);
    } catch {
      this.methodologyError.set(
        this.i18n.t('insights.timeSaved.methodologyError'),
      );
    } finally {
      this.methodologyLoading.set(false);
    }
  }
}
