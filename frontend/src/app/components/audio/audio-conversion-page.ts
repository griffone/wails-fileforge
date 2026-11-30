import { computed, signal } from '@angular/core';

import { parseTimeToSeconds } from '../../utils/format';
import { AudioToolPage } from './audio-tool-page';
import type { AudioConversionPageCopy } from './audio-tool-config';
import {
  AUDIO_BITRATE_OPTIONS,
  AUDIO_FORMAT_LABELS,
  AUDIO_FORMATS,
  DEFAULT_AUDIO_FORMAT,
  isAudioFormat,
  isLosslessAudioFormat,
  normalizeAudioConversionOptions,
  defaultAudioConversionOptions,
} from './audio-tool-config';
import type { AudioFormat } from './audio-tool-config';

/**
 * Shared option form for extract and convert.
 *
 * Both tools send the same two backend keys: `format` (one of the manifest's
 * five formats, defaulting to mp3) and an optional `bitrateKbps`. When the
 * format is lossless the bitrate control is disabled, the key is omitted from
 * the request, and the page states the same warning the backend plan emits
 * instead of dropping the value silently.
 *
 * Extract also exposes an optional source range through `supportsRange`. Convert
 * keeps the flag false, so it renders no range fields and never sends
 * `startTime`/`endTime`.
 */
export abstract class AudioConversionPage extends AudioToolPage {
  declare readonly copy: AudioConversionPageCopy;

  /** Only extract sets this; it gates the range fields and their option keys. */
  readonly supportsRange: boolean = false;

  readonly formats = AUDIO_FORMATS;
  readonly formatLabels = AUDIO_FORMAT_LABELS;
  readonly bitrateOptions = AUDIO_BITRATE_OPTIONS;

  readonly format = signal<AudioFormat>(DEFAULT_AUDIO_FORMAT);
  readonly bitrateKbps = signal<number | null>(null);
  readonly startInput = signal('');
  readonly endInput = signal('');

  readonly isLossless = computed(() =>
    isLosslessAudioFormat(this.format()),
  );

  readonly startSeconds = computed(() =>
    parseTimeToSeconds(this.startInput()),
  );
  readonly endSeconds = computed(() => parseTimeToSeconds(this.endInput()));

  /** Empty while the range is valid, or when the page has no range support. */
  readonly rangeError = computed(() => {
    if (!this.supportsRange) {
      return '';
    }

    const start = this.startSeconds();
    const end = this.endSeconds();
    if (this.startInput().trim() && start === null) {
      return this.i18n.t('audioTool.range.errorInvalid');
    }
    if (this.endInput().trim() && end === null) {
      return this.i18n.t('audioTool.range.errorInvalid');
    }
    if (end !== null && (start ?? 0) >= end) {
      return this.i18n.t('audioTool.range.errorEndAfterStart');
    }

    return '';
  });

  readonly rangeValid = computed(() => this.rangeError() === '');

  outputBadge(): string {
    const detail = this.isLossless()
      ? this.i18n.t('audioTool.losslessShort')
      : this.bitrateKbps() !== null
        ? this.i18n.t('audioTool.bitrate.option', {
            value: this.bitrateKbps() ?? 0,
          })
        : this.i18n.t('audioTool.bitrate.auto');

    return this.i18n.t('audioTool.output.summary', {
      format: AUDIO_FORMAT_LABELS[this.format()],
      detail,
    });
  }

  /** Empty for lossy formats; the backend's lossless-bitrate warning otherwise. */
  losslessWarning(): string {
    return this.isLossless()
      ? this.i18n.t('audioTool.bitrate.losslessWarning', {
          format: AUDIO_FORMAT_LABELS[this.format()],
        })
      : '';
  }

  onFormatChange(event: Event): void {
    const value = this.readSelect(event);
    if (!isAudioFormat(value)) {
      return;
    }

    this.format.set(value);
    // A lossless output ignores bitrate, so the control never carries a value
    // the backend would warn about.
    if (isLosslessAudioFormat(value)) {
      this.bitrateKbps.set(null);
    }
    this.refreshPlanForOptions();
  }

  onBitrateChange(event: Event): void {
    const value = this.readSelect(event);
    if (value === '') {
      this.bitrateKbps.set(null);
      this.refreshPlanForOptions();
      return;
    }

    const kbps = Number(value);
    if (!(AUDIO_BITRATE_OPTIONS as readonly number[]).includes(kbps)) {
      return;
    }
    this.bitrateKbps.set(kbps);
    this.refreshPlanForOptions();
  }

  onRangeStartInput(event: Event): void {
    this.startInput.set(this.readText(event));
    this.onRangeChanged();
  }

  onRangeEndInput(event: Event): void {
    this.endInput.set(this.readText(event));
    this.onRangeChanged();
  }

  /** Blur canonicalizes `75` to `1:15`, matching Video Trim. */
  onRangeStartBlur(event: Event): void {
    this.startInput.set(this.canonicalRangeText(this.readText(event)));
    this.onRangeChanged();
  }

  onRangeEndBlur(event: Event): void {
    this.endInput.set(this.canonicalRangeText(this.readText(event)));
    this.onRangeChanged();
  }

  protected override toolBlocked(): boolean {
    return this.rangeError() !== '';
  }

  protected readSelect(event: Event): string {
    return (event.target as HTMLSelectElement | null)?.value ?? '';
  }

  protected readText(event: Event): string {
    return (event.target as HTMLInputElement | null)?.value ?? '';
  }

  private onRangeChanged(): void {
    if (this.rangeError()) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }

  private canonicalRangeText(text: string): string {
    const seconds = parseTimeToSeconds(text);
    return seconds === null ? text.trim() : this.toTimeInput(seconds);
  }

  private toTimeInput(seconds: number): string {
    const rounded = Math.round(Math.max(0, seconds) * 10) / 10;
    const tenths = Math.round(rounded * 10);
    const whole = Math.floor(tenths / 10);
    const fraction = tenths % 10;

    const hours = Math.floor(whole / 3600);
    const minutes = Math.floor((whole % 3600) / 60);
    const rest = whole % 60;
    const suffix = fraction > 0 ? `.${fraction}` : '';

    if (hours > 0) {
      return `${hours}:${this.padTwo(minutes)}:${this.padTwo(rest)}${suffix}`;
    }
    return `${minutes}:${this.padTwo(rest)}${suffix}`;
  }

  private padTwo(value: number): string {
    return String(value).padStart(2, '0');
  }

  protected defaultOptions(): Record<string, unknown> {
    return { ...defaultAudioConversionOptions(this.supportsRange) };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return normalizeAudioConversionOptions(stored, this.supportsRange);
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeAudioConversionOptions(
      options,
      this.supportsRange,
    );
    const format = restored.format ?? DEFAULT_AUDIO_FORMAT;

    this.format.set(format);
    this.bitrateKbps.set(
      isLosslessAudioFormat(format) ? null : (restored.bitrateKbps ?? null),
    );
    if (this.supportsRange) {
      this.startInput.set(this.restoredRangeText(restored.startTime));
      this.endInput.set(this.restoredRangeText(restored.endTime));
    }
  }

  protected currentOptions(): Record<string, unknown> {
    const options: Record<string, unknown> = {
      format: this.format(),
      bitrateKbps: this.bitrateKbps(),
    };
    if (this.supportsRange) {
      options['startTime'] = this.startSeconds();
      options['endTime'] = this.endSeconds();
    }

    return options;
  }

  protected buildOptions(): Record<string, unknown> {
    const options: Record<string, unknown> = { format: this.format() };
    const bitrateKbps = this.bitrateKbps();
    if (!this.isLossless() && bitrateKbps !== null) {
      options['bitrateKbps'] = bitrateKbps;
    }
    if (this.supportsRange) {
      const start = this.startSeconds();
      const end = this.endSeconds();
      // Empty or unparsable bounds are omitted; the run is blocked meanwhile.
      if (start !== null) {
        options['startTime'] = start;
      }
      if (end !== null) {
        options['endTime'] = end;
      }
    }

    return options;
  }

  private restoredRangeText(seconds: number | null | undefined): string {
    return typeof seconds === 'number' && Number.isFinite(seconds)
      ? this.toTimeInput(seconds)
      : '';
  }
}
