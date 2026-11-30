import { Component, computed, inject, input } from '@angular/core';

import type { TranslationKey } from '../../i18n';
import { I18nService } from '../../services/i18n.service';
import { ToolRegistryService } from '../../services/tool-registry.service';
import type {
  InsightsCodeRow,
  InsightsFamilyRow,
  InsightsFormatRow,
  InsightsSpace,
  InsightsToolRow,
} from '../../services/wails';
import { humanizeBytes } from './insights-format';

const FAMILY_KEYS: Record<string, string> = {
  VALIDATION_INVALID_INPUT: 'validation',
  RUNTIME_DEP_MISSING: 'runtime',
  EXEC_IO_TRANSIENT: 'execution',
  EXEC_TIMEOUT_TRANSIENT: 'execution',
  UNSUPPORTED_FORMAT: 'execution',
  CANCELLED_BY_USER: 'cancelled',
  UNCLASSIFIED: 'unknown',
};

/**
 * The lower half of the Insights page: failure families, conversion pairs and
 * the saved/added split. It is presentational; the page owns fetching.
 */
@Component({
  selector: 'app-insights-breakdown',
  standalone: true,
  templateUrl: './insights-breakdown.html',
  styleUrl: './insights-breakdown.css',
})
export class InsightsBreakdown {
  readonly i18n = inject(I18nService);
  private readonly registry = inject(ToolRegistryService);

  readonly reliability = input<readonly InsightsFamilyRow[]>([]);
  readonly codes = input<readonly InsightsCodeRow[]>([]);
  readonly formats = input<readonly InsightsFormatRow[]>([]);
  readonly space = input<InsightsSpace>({ savedBytes: 0, addedBytes: 0 });
  readonly tools = input<readonly InsightsToolRow[]>([]);

  readonly humanizeBytes = humanizeBytes;

  readonly maxReliability = computed(() =>
    Math.max(1, ...this.reliability().map((row) => row.count)),
  );

  readonly maxFormats = computed(() =>
    Math.max(1, ...this.formats().map((row) => row.count)),
  );

  readonly spaceContributors = computed(() => {
    const rows = this.tools();
    return {
      saved: rows
        .filter((row) => row.netBytes < 0)
        .sort((left, right) => left.netBytes - right.netBytes)
        .slice(0, 3),
      added: rows
        .filter((row) => row.netBytes > 0)
        .sort((left, right) => right.netBytes - left.netBytes)
        .slice(0, 3),
    };
  });

  familyKey(family: string): string {
    return FAMILY_KEYS[family] ?? 'unknown';
  }

  familyLabel(family: string): string {
    return this.i18n.t(
      `insights.family.${this.familyKey(family)}` as TranslationKey,
    );
  }

  familyTone(family: string): string {
    return this.familyKey(family);
  }

  barWidth(count: number, maximum: number): number {
    if (!Number.isFinite(count) || count <= 0 || maximum <= 0) {
      return 0;
    }
    return Math.max(2, Math.min(100, (count / maximum) * 100));
  }

  pairParts(pair: string): { from: string; to: string } {
    const [from = '', to = ''] = pair.split('>');
    return { from: from.toUpperCase(), to: to.toUpperCase() };
  }

  toolLabel(row: InsightsToolRow): string {
    const tool = this.registry.findById(row.toolId);
    return tool ? this.registry.toolName(tool) : row.name;
  }
}
