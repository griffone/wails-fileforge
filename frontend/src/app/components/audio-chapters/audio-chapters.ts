import { Component, computed, signal, WritableSignal } from '@angular/core';
import {
  FolderOpen,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { fileName, formatDuration } from '../../utils/format';
import { AUDIO_CHAPTERS_COPY } from '../audio/audio-copy';
import { AudioToolPage, audioToolPageDeps } from '../audio/audio-tool-page';
import {
  AUDIO_INPUT_ACCEPT,
  AUDIO_INPUT_EXTENSIONS,
  detailNumber,
} from '../audio/audio-tool-config';

const AUDIO_CHAPTERS_TOOL_ID = 'tool.audio.chapters';

export const CHAPTER_MODES = ['silence', 'fixed', 'metadata'] as const;
export type ChapterMode = (typeof CHAPTER_MODES)[number];

export const DEFAULT_CHAPTER_NOISE_DB = -35;
export const DEFAULT_CHAPTER_MIN_SILENCE = 0.8;
export const DEFAULT_CHAPTER_MIN_CHAPTER = 30;
export const DEFAULT_CHAPTER_MINUTES = 10;
export const DEFAULT_CHAPTER_PAD_INDEX = 2;
export const DEFAULT_CHAPTER_NAMING = '{name} - {index}';

/** One rendered chapter row from a finished job. */
export interface ChapterRow {
  path: string;
  name: string;
  label: string;
}

function parseNumberInRange(
  raw: string,
  min: number,
  max: number,
): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  return Number.isFinite(value) && value >= min && value <= max ? value : null;
}

function isValidChapterNaming(template: string): boolean {
  const text = template.trim();
  if (!text.includes('{index}')) {
    return false;
  }
  const tokens = text.match(/\{[^}]*\}/g) ?? [];
  return (
    tokens.every((token) => token === '{name}' || token === '{index}') &&
    (text.match(/\{/g) ?? []).length === (text.match(/\}/g) ?? []).length
  );
}

function isChapterMode(value: unknown): value is ChapterMode {
  return (
    typeof value === 'string' &&
    (CHAPTER_MODES as readonly string[]).includes(value)
  );
}

/**
 * Chapter splitter.
 *
 * Three detection modes share one form: silence detection, a fixed interval and
 * embedded chapter marks. The plan is always resolved by the backend, which
 * runs silencedetect once and stores the exact boundaries in the plan, so the
 * preview and the cuts cannot disagree.
 */
@Component({
  selector: 'app-audio-chapters',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    ResultCard,
    JobCard,
  ],
  templateUrl: './audio-chapters.html',
  styleUrls: ['../audio/audio-tools.css', './audio-chapters.css'],
})
export class AudioChapters extends AudioToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly modes = CHAPTER_MODES;

  readonly chapterMode = signal<ChapterMode>('silence');
  readonly noiseDbInput = signal(String(DEFAULT_CHAPTER_NOISE_DB));
  readonly minSilenceInput = signal(String(DEFAULT_CHAPTER_MIN_SILENCE));
  readonly minChapterInput = signal(String(DEFAULT_CHAPTER_MIN_CHAPTER));
  readonly minutesInput = signal(String(DEFAULT_CHAPTER_MINUTES));
  readonly padIndex = signal(DEFAULT_CHAPTER_PAD_INDEX);
  readonly namingInput = signal(DEFAULT_CHAPTER_NAMING);

  readonly noiseDb = computed(() =>
    parseNumberInRange(this.noiseDbInput(), -100, 0),
  );
  readonly minSilence = computed(() =>
    parseNumberInRange(this.minSilenceInput(), 0.01, 60),
  );
  readonly minChapter = computed(() =>
    parseNumberInRange(this.minChapterInput(), 0, 3600),
  );
  readonly minutes = computed(() =>
    parseNumberInRange(this.minutesInput(), 0.01, 1440),
  );
  readonly namingValid = computed(() =>
    isValidChapterNaming(this.namingInput()),
  );

  readonly numericError = computed(() => {
    if (this.chapterMode() === 'fixed' && this.minutes() === null) {
      return this.i18n.t('audioChapters.option.error');
    }
    if (this.minChapter() === null) {
      return this.i18n.t('audioChapters.option.error');
    }
    if (this.chapterMode() === 'silence' && this.noiseDb() === null) {
      return this.i18n.t('audioChapters.option.error');
    }
    if (this.chapterMode() === 'silence' && this.minSilence() === null) {
      return this.i18n.t('audioChapters.option.error');
    }
    return '';
  });

  readonly namingError = computed(() =>
    this.namingValid() ? '' : this.i18n.t('audioChapters.option.namingError'),
  );

  readonly planChapterCount = computed(() => {
    const value = this.plan()?.effectiveOptions?.['chapterCount'];
    return typeof value === 'number' && Number.isFinite(value) ? value : 0;
  });

  readonly planCutStrategy = computed(() => {
    const value = this.plan()?.effectiveOptions?.['cutStrategy'];
    return typeof value === 'string' ? value : 'stream-copy';
  });

  readonly cutStrategyLabel = computed(() =>
    this.planCutStrategy() === 're-encode'
      ? this.i18n.t('audioChapters.preview.cutReencode')
      : this.i18n.t('audioChapters.preview.cutStreamCopy'),
  );

  readonly chapterRows = computed<ChapterRow[]>(() => {
    const rows: ChapterRow[] = [];
    for (const item of this.terminalJob()?.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const index = detailNumber(item.details, 'chapterIndex');
      const start = detailNumber(item.details, 'start');
      const end = detailNumber(item.details, 'end');
      if (index === null || start === null || end === null) {
        continue;
      }
      rows.push({
        path: item.outputPath || item.inputPath,
        name: fileName(item.outputPath || item.inputPath),
        label: this.i18n.t('audioChapters.results.row', {
          index,
          start: formatDuration(start),
          end: formatDuration(end),
        }),
      });
    }
    return rows;
  });

  readonly summaryLabel = computed(() => {
    for (const item of this.terminalJob()?.items ?? []) {
      const count = detailNumber(item.details ?? null, 'chapterCount');
      if (count !== null) {
        return count === 1
          ? this.i18n.t('audioChapters.results.summaryOne')
          : this.i18n.t('audioChapters.results.summaryMany', { count });
      }
    }
    return '';
  });

  constructor() {
    super(audioToolPageDeps(), {
      toolId: AUDIO_CHAPTERS_TOOL_ID,
      route: '/audio-chapters',
      copy: AUDIO_CHAPTERS_COPY,
      verbPast: 'split',
      acceptAttribute: AUDIO_INPUT_ACCEPT,
      acceptedExtensions: AUDIO_INPUT_EXTENSIONS,
      optionsSchemaVersion: 1,
    });
  }

  outputBadge(): string {
    return this.cutStrategyLabel();
  }

  modeLabel(mode: ChapterMode): string {
    switch (mode) {
      case 'fixed':
        return this.i18n.t('audioChapters.mode.fixed.title');
      case 'metadata':
        return this.i18n.t('audioChapters.mode.metadata.title');
      default:
        return this.i18n.t('audioChapters.mode.silence.title');
    }
  }

  modeHint(mode: ChapterMode): string {
    switch (mode) {
      case 'fixed':
        return this.i18n.t('audioChapters.mode.fixed.hint');
      case 'metadata':
        return this.i18n.t('audioChapters.mode.metadata.hint');
      default:
        return this.i18n.t('audioChapters.mode.silence.hint');
    }
  }

  selectMode(mode: ChapterMode): void {
    if (!isChapterMode(mode) || mode === this.chapterMode()) {
      return;
    }
    this.chapterMode.set(mode);
    this.refreshPlanForOptions();
  }

  onNoiseDbInput(event: Event): void {
    this.updateNumber(this.noiseDbInput, event);
  }

  onMinSilenceInput(event: Event): void {
    this.updateNumber(this.minSilenceInput, event);
  }

  onMinChapterInput(event: Event): void {
    this.updateNumber(this.minChapterInput, event);
  }

  onMinutesInput(event: Event): void {
    this.updateNumber(this.minutesInput, event);
  }

  onPadIndexChange(event: Event): void {
    const value = Number(
      (event.target as HTMLSelectElement | null)?.value ?? '',
    );
    this.padIndex.set(
      Number.isInteger(value) && value >= 0 && value <= 6
        ? value
        : DEFAULT_CHAPTER_PAD_INDEX,
    );
    this.refreshPlanForOptions();
  }

  onNamingInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.namingInput.set(value);
    if (!isValidChapterNaming(value)) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }

  protected override toolBlocked(): boolean {
    return Boolean(this.numericError() || this.namingError());
  }

  protected buildOptions(): Record<string, unknown> {
    return this.options();
  }

  protected defaultOptions(): Record<string, unknown> {
    return {
      mode: 'silence',
      noiseDb: DEFAULT_CHAPTER_NOISE_DB,
      minSilence: DEFAULT_CHAPTER_MIN_SILENCE,
      minChapter: DEFAULT_CHAPTER_MIN_CHAPTER,
      minutes: DEFAULT_CHAPTER_MINUTES,
      padIndex: DEFAULT_CHAPTER_PAD_INDEX,
      naming: DEFAULT_CHAPTER_NAMING,
      format: 'keep',
    };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (isChapterMode(stored['mode'])) {
      result['mode'] = stored['mode'];
    }
    for (const key of [
      'noiseDb',
      'minSilence',
      'minChapter',
      'minutes',
    ] as const) {
      const value = stored[key];
      if (typeof value === 'number' && Number.isFinite(value)) {
        result[key] = value;
      }
    }
    if (
      typeof stored['padIndex'] === 'number' &&
      Number.isInteger(stored['padIndex']) &&
      stored['padIndex'] >= 0 &&
      stored['padIndex'] <= 6
    ) {
      result['padIndex'] = stored['padIndex'];
    }
    if (
      typeof stored['naming'] === 'string' &&
      isValidChapterNaming(stored['naming'])
    ) {
      result['naming'] = stored['naming'];
    }
    if (stored['format'] === 'keep') {
      result['format'] = 'keep';
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = this.normalizeOptions(options);
    this.chapterMode.set(
      isChapterMode(restored['mode']) ? restored['mode'] : 'silence',
    );
    this.noiseDbInput.set(
      String(restored['noiseDb'] ?? DEFAULT_CHAPTER_NOISE_DB),
    );
    this.minSilenceInput.set(
      String(restored['minSilence'] ?? DEFAULT_CHAPTER_MIN_SILENCE),
    );
    this.minChapterInput.set(
      String(restored['minChapter'] ?? DEFAULT_CHAPTER_MIN_CHAPTER),
    );
    this.minutesInput.set(
      String(restored['minutes'] ?? DEFAULT_CHAPTER_MINUTES),
    );
    this.padIndex.set(
      typeof restored['padIndex'] === 'number'
        ? restored['padIndex']
        : DEFAULT_CHAPTER_PAD_INDEX,
    );
    this.namingInput.set(
      typeof restored['naming'] === 'string'
        ? restored['naming']
        : DEFAULT_CHAPTER_NAMING,
    );
  }

  protected currentOptions(): Record<string, unknown> {
    return this.options();
  }

  private options(): Record<string, unknown> {
    return {
      mode: this.chapterMode(),
      noiseDb: this.noiseDb() ?? DEFAULT_CHAPTER_NOISE_DB,
      minSilence: this.minSilence() ?? DEFAULT_CHAPTER_MIN_SILENCE,
      minChapter: this.minChapter() ?? DEFAULT_CHAPTER_MIN_CHAPTER,
      minutes: this.minutes() ?? DEFAULT_CHAPTER_MINUTES,
      padIndex: this.padIndex(),
      naming: this.namingInput(),
      format: 'keep',
    };
  }

  private updateNumber(target: WritableSignal<string>, event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    target.set(value);
    if (this.numericError()) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }
}
