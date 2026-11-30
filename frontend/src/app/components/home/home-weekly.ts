import { Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  ArrowUpRight,
  ChartNoAxesColumn,
  LucideAngularModule,
} from 'lucide-angular';

import { I18nService } from '../../services/i18n.service';
import type { InsightsResponse } from '../../services/wails';
import {
  formatDurationMs,
  formatPercent,
  humanizeBytes,
} from '../insights/insights-format';

/**
 * The compact "This week" card on Home. It is a quiet read of the same 7d
 * insights range: it hides itself when statistics are off or the week is empty,
 * and a failure degrades to a muted line instead of blocking the page.
 */
@Component({
  selector: 'app-home-weekly',
  standalone: true,
  imports: [RouterLink, LucideAngularModule],
  templateUrl: './home-weekly.html',
  styleUrl: './home-weekly.css',
})
export class HomeWeekly {
  readonly i18n = inject(I18nService);

  readonly data = input<InsightsResponse | null>(null);
  readonly loading = input(true);
  readonly error = input('');

  readonly weeklyIcon = ChartNoAxesColumn;
  readonly arrowIcon = ArrowUpRight;

  readonly show = computed(() => {
    const data = this.data();
    return !!data && data.enabled && data.kpi.jobs > 0;
  });

  readonly files = computed(() => String(this.data()?.kpi.files ?? 0));

  readonly net = computed(() =>
    humanizeBytes(this.data()?.kpi.netBytes ?? 0),
  );

  readonly timeSaved = computed(() => {
    const minutes = this.data()?.timeSaved.minutes ?? 0;
    return minutes > 0 ? formatDurationMs(minutes * 60000) : '—';
  });

  readonly success = computed(() => {
    const kpi = this.data()?.kpi;
    return kpi && kpi.attempts > 0 ? formatPercent(kpi.successRate) : '—';
  });
}
