import { Component, computed, inject, input } from '@angular/core';

import { I18nService } from '../../services/i18n.service';
import type { InsightsDay } from '../../services/wails';
import { heatLevel, humanizeBytes } from './insights-format';

interface HeatCell {
  date: string;
  files: number;
  bytes: number;
  level: number;
  x: number;
  y: number;
  future: boolean;
  tooltip: string;
}

interface HeatMonth {
  x: number;
  label: string;
}

interface HeatTableRow {
  date: string;
  files: number;
  bytes: number;
}

const WEEKS = 26;
const CELL = 13;
const GAP = 3;
const STEP = CELL + GAP;
const MONTH_ROW = 18;

function startOfDay(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

function addDays(date: Date, days: number): Date {
  const next = new Date(date);
  next.setDate(next.getDate() + days);
  return startOfDay(next);
}

function isoKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

/**
 * Dependency-free 26-week activity grid. Columns are Monday-start weeks, the
 * colour scale is derived from the busiest day of the window, and every cell
 * carries a native `<title>` tooltip. The collapsed table below the chart is
 * the keyboard-accessible alternative.
 */
@Component({
  selector: 'app-insights-heatmap',
  standalone: true,
  templateUrl: './insights-heatmap.html',
  styleUrl: './insights-heatmap.css',
})
export class InsightsHeatmap {
  private readonly i18n = inject(I18nService);

  readonly days = input<readonly InsightsDay[]>([]);
  readonly summary = input('');

  readonly cells = computed<HeatCell[]>(() => {
    const byDate = new Map(this.days().map((day) => [day.date, day]));
    const today = startOfDay(new Date());
    const mondayOffset = (today.getDay() + 6) % 7;
    const currentWeekStart = addDays(today, -mondayOffset);
    const start = addDays(currentWeekStart, -(WEEKS - 1) * 7);
    const todayKey = isoKey(today);

    let maximum = 0;
    for (const day of byDate.values()) {
      if (day.date >= isoKey(start) && day.date <= todayKey) {
        maximum = Math.max(maximum, day.files);
      }
    }

    const cells: HeatCell[] = [];
    for (let week = 0; week < WEEKS; week += 1) {
      for (let weekday = 0; weekday < 7; weekday += 1) {
        const date = addDays(start, week * 7 + weekday);
        const key = isoKey(date);
        const day = byDate.get(key);
        const files = day?.files ?? 0;
        const bytes = day?.bytes ?? 0;
        const future = key > todayKey;
        const level = future ? 0 : heatLevel(files, maximum);

        cells.push({
          date: key,
          files,
          bytes,
          level,
          x: week * STEP,
          y: MONTH_ROW + weekday * STEP,
          future,
          tooltip: future
            ? ''
            : this.i18n.t('insights.heatmap.tooltip', {
                date: this.formatDate(key),
                files,
                size: humanizeBytes(bytes),
              }),
        });
      }
    }

    return cells;
  });

  readonly months = computed<HeatMonth[]>(() => {
    const today = startOfDay(new Date());
    const mondayOffset = (today.getDay() + 6) % 7;
    const currentWeekStart = addDays(today, -mondayOffset);
    const start = addDays(currentWeekStart, -(WEEKS - 1) * 7);
    const formatter = new Intl.DateTimeFormat(this.i18n.locale(), {
      month: 'short',
    });

    const labels: HeatMonth[] = [];
    let lastMonth = -1;
    for (let week = 0; week < WEEKS; week += 1) {
      const monday = addDays(start, week * 7);
      if (monday.getMonth() === lastMonth) {
        continue;
      }
      lastMonth = monday.getMonth();
      labels.push({ x: week * STEP, label: formatter.format(monday) });
    }

    return labels;
  });

  readonly tableRows = computed<HeatTableRow[]>(() =>
    this.cells()
      .filter((cell) => !cell.future)
      .map((cell) => ({
        date: cell.date,
        files: cell.files,
        bytes: cell.bytes,
      })),
  );

  readonly viewBox = `0 0 ${WEEKS * STEP} ${MONTH_ROW + 7 * STEP}`;

  readonly legendLevels = [0, 1, 2, 3, 4];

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

  formatBytes(value: number): string {
    return humanizeBytes(value);
  }

  protected readonly t = this.i18n.t.bind(this.i18n);
}
