import { Component, computed, inject, input } from '@angular/core';

import { I18nService } from '../../services/i18n.service';
import type { InsightsDay } from '../../services/wails';
import { humanizeBytes } from './insights-format';

interface SparklineGeometry {
  linePath: string;
  areaPath: string;
  dot: { x: number; y: number } | null;
  hasData: boolean;
}

const WIDTH = 640;
const HEIGHT = 160;
const PADDING = 6;

/**
 * Dependency-free daily sparkline. The line and area share one integer y
 * domain so an all-zero week stays flat instead of dividing by zero, and a
 * single day renders as a centred dot.
 */
@Component({
  selector: 'app-insights-sparkline',
  standalone: true,
  templateUrl: './insights-sparkline.html',
  styleUrl: './insights-sparkline.css',
})
export class InsightsSparkline {
  private readonly i18n = inject(I18nService);

  readonly points = input<readonly InsightsDay[]>([]);
  readonly summary = input('');

  readonly geometry = computed<SparklineGeometry>(() => {
    const series = this.points();
    if (series.length === 0) {
      return { linePath: '', areaPath: '', dot: null, hasData: false };
    }

    const values = series.map((day) => Math.max(0, day.files));
    // Integer domain: a fractional maximum would produce a non-integer axis
    // that the caller could never label honestly.
    const maximum = Math.max(1, ...values.map((value) => Math.ceil(value)));
    const innerWidth = WIDTH - PADDING * 2;
    const innerHeight = HEIGHT - PADDING * 2;
    const baseline = HEIGHT - PADDING;

    if (values.length === 1) {
      const y = PADDING + innerHeight - (values[0] / maximum) * innerHeight;
      return {
        linePath: '',
        areaPath: '',
        dot: { x: WIDTH / 2, y },
        hasData: true,
      };
    }

    const step = innerWidth / (values.length - 1);
    const coordinates = values.map((value, index) => ({
      x: PADDING + index * step,
      y: PADDING + innerHeight - (value / maximum) * innerHeight,
    }));

    const linePath = coordinates
      .map(
        (point, index) =>
          `${index === 0 ? 'M' : 'L'} ${point.x.toFixed(2)} ${point.y.toFixed(2)}`,
      )
      .join(' ');
    const first = coordinates[0];
    const last = coordinates[coordinates.length - 1];
    const areaPath = `${linePath} L ${last.x.toFixed(2)} ${baseline} L ${first.x.toFixed(2)} ${baseline} Z`;

    return { linePath, areaPath, dot: null, hasData: true };
  });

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
