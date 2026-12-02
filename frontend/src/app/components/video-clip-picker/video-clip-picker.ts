import {
  Component,
  ElementRef,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import {
  LucideAngularModule,
  Pause,
  Play,
  VideoOff,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { I18nService } from '../../services/i18n.service';
import { MediaSourceResponse, Wails } from '../../services/wails';

const MIN_RANGE_SECONDS = 0.5;
const KEY_STEP_SECONDS = 0.1;
const KEY_STEP_LARGE_SECONDS = 1;

type ClipHandle = 'start' | 'end';

export interface ClipSelection {
  start: number;
  end: number;
}

/**
 * A video player with start/end range handles. It owns media registration and
 * playback; the parent owns the numeric range. The GIF page uses it so the
 * trim interaction is not re-invented, and it is the extraction target for the
 * video-trim page's player.
 */
@Component({
  selector: 'app-video-clip-picker',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './video-clip-picker.html',
  styleUrl: './video-clip-picker.css',
})
export class VideoClipPicker implements OnChanges, OnDestroy {
  private readonly wailsService = inject(Wails);
  private readonly i18n = inject(I18nService);

  @Input() path = '';
  @Input() start = 0;
  @Input() end: number | null = null;
  @Input() minRange = MIN_RANGE_SECONDS;

  @Output() selectionChange = new EventEmitter<ClipSelection>();
  @Output() durationChange = new EventEmitter<number>();
  @Output() errorChange = new EventEmitter<string>();

  readonly playIcon = Play;
  readonly pauseIcon = Pause;
  readonly videoOffIcon = VideoOff;

  readonly mediaUrl = signal<string | null>(null);
  readonly videoError = signal('');
  readonly videoReady = signal(false);
  readonly isPlaying = signal(false);
  readonly currentTime = signal(0);
  readonly mediaDuration = signal<number | null>(null);

  private readonly videoElement =
    viewChild<ElementRef<HTMLVideoElement>>('videoPreview');
  private readonly timelineTrack =
    viewChild<ElementRef<HTMLElement>>('timelineTrack');

  private mediaPrimaryUrl = '';
  private mediaSecondaryUrl = '';
  private mediaTryingSecondary = false;
  private mediaRequestToken = 0;
  private dragHandle: ClipHandle | null = null;
  private endDragListener: (() => void) | null = null;

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['path']) {
      void this.loadMedia(this.path);
    }
  }

  ngOnDestroy(): void {
    this.endMedia();
    this.mediaRequestToken += 1;
  }

  readonly duration = () => this.mediaDuration() ?? 0;

  readonly effectiveEnd = () => {
    const duration = this.duration();
    const end = this.end;
    if (end === null || !Number.isFinite(end)) {
      return duration;
    }
    return Math.min(Math.max(end, 0), duration > 0 ? duration : end);
  };

  readonly selectionStartPercent = () =>
    this.timePercent(this.start);

  readonly selectionEndPercent = () =>
    this.timePercent(this.effectiveEnd());

  readonly selectionWidthPercent = () =>
    Math.max(0, this.selectionEndPercent() - this.selectionStartPercent());

  readonly playheadPercent = () => this.timePercent(this.currentTime());

  formatClock(seconds: number | null): string {
    if (seconds === null || !Number.isFinite(seconds) || seconds < 0) {
      return '0:00';
    }
    const whole = Math.floor(seconds);
    const hours = Math.floor(whole / 3600);
    const minutes = Math.floor((whole % 3600) / 60);
    const rest = whole % 60;
    if (hours > 0) {
      return `${hours}:${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`;
    }

    return `${minutes}:${String(rest).padStart(2, '0')}`;
  }

  text(key: TranslationKey): string {
    return this.i18n.t(key);
  }

  onVideoMetadata(event: Event): void {
    const video = event.target as HTMLVideoElement | null;
    const duration = video?.duration ?? Number.NaN;
    if (!Number.isFinite(duration) || duration <= 0) {
      return;
    }
    this.mediaDuration.set(duration);
    this.videoReady.set(true);
    this.durationChange.emit(duration);
  }

  onTimeUpdate(event: Event): void {
    const video = event.target as HTMLVideoElement | null;
    if (!video) {
      return;
    }
    const time = video.currentTime;
    if (!Number.isFinite(time)) {
      return;
    }
    this.currentTime.set(Math.max(0, time));

    const end = this.effectiveEnd();
    if (this.selectionPlayback && time >= end) {
      this.selectionPlayback = false;
      video.pause();
      this.seekTo(end);
    }
  }

  onVideoEnded(): void {
    this.isPlaying.set(false);
    this.selectionPlayback = false;
  }

  onVideoPlay(): void {
    this.isPlaying.set(true);
  }

  onVideoPause(): void {
    this.isPlaying.set(false);
  }

  onVideoError(): void {
    if (this.mediaSecondaryUrl && !this.mediaTryingSecondary) {
      this.mediaTryingSecondary = true;
      this.videoError.set('');
      this.videoReady.set(false);
      this.mediaUrl.set(this.mediaSecondaryUrl);
      queueMicrotask(() => this.videoElement()?.nativeElement.load());
      return;
    }

    if (!this.mediaUrl()) {
      return;
    }
    this.mediaUrl.set(null);
    this.videoReady.set(false);
    this.isPlaying.set(false);
    const message = this.i18n.t('videoClip.unavailable');
    this.videoError.set(message);
    this.errorChange.emit(message);
  }

  togglePlay(): void {
    const video = this.videoElement()?.nativeElement;
    if (!video || !this.mediaUrl() || this.videoError()) {
      return;
    }

    if (video.paused) {
      this.selectionPlayback = false;
      this.playVideo(video);
      return;
    }

    video.pause();
  }

  playSelection(): void {
    const duration = this.duration();
    if (duration <= 0) {
      return;
    }
    const end = this.effectiveEnd();
    const start = this.clampedStart(this.start, end);
    if (end <= start) {
      return;
    }

    this.selectionPlayback = true;
    this.seekTo(start);
    const video = this.videoElement()?.nativeElement;
    if (video) {
      this.playVideo(video);
    }
  }

  setStartHere(): void {
    const end = this.effectiveEnd();
    const next = this.clampedStart(this.currentTime(), end);
    this.emitSelection(next, end);
  }

  setEndHere(): void {
    const start = this.start;
    const next = this.clampedEnd(this.currentTime(), start);
    this.emitSelection(start, next);
  }

  seekTo(seconds: number): void {
    const video = this.videoElement()?.nativeElement;
    this.currentTime.set(Math.max(0, seconds));
    if (!video) {
      return;
    }
    try {
      video.currentTime = Math.max(0, seconds);
    } catch {
      // Seeking before metadata arrives is safe to ignore.
    }
  }

  onTimelinePointerDown(event: PointerEvent): void {
    if (this.dragHandle) {
      return;
    }
    const time = this.pointerTime(event);
    if (time === null) {
      return;
    }
    event.preventDefault();
    this.seekTo(time);
  }

  onHandlePointerDown(event: PointerEvent, handle: ClipHandle): void {
    event.preventDefault();
    event.stopPropagation();
    if (this.duration() <= 0) {
      return;
    }

    this.endHandleDrag();
    this.dragHandle = handle;

    const onMove = (moveEvent: PointerEvent) => {
      if (this.dragHandle !== handle) {
        return;
      }
      moveEvent.preventDefault();
      const time = this.pointerTime(moveEvent);
      if (time === null) {
        return;
      }
      if (handle === 'start') {
        this.emitSelection(this.clampedStart(time, this.effectiveEnd()), this.effectiveEnd());
      } else {
        this.emitSelection(this.start, this.clampedEnd(time, this.start));
      }
    };
    const onUp = () => this.endHandleDrag();

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp, { once: true });
    window.addEventListener('pointercancel', onUp, { once: true });
    this.endDragListener = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
    };
  }

  onHandleKeydown(event: KeyboardEvent, handle: ClipHandle): void {
    const step = event.shiftKey ? KEY_STEP_LARGE_SECONDS : KEY_STEP_SECONDS;
    let delta = 0;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') {
      delta = -step;
    } else if (event.key === 'ArrowRight' || event.key === 'ArrowUp') {
      delta = step;
    } else {
      return;
    }
    event.preventDefault();

    if (handle === 'start') {
      const end = this.effectiveEnd();
      this.emitSelection(this.clampedStart(this.start + delta, end), end);
      return;
    }
    this.emitSelection(this.start, this.clampedEnd(this.effectiveEnd() + delta, this.start));
  }

  private selectionPlayback = false;

  private emitSelection(start: number, end: number): void {
    const duration = this.duration();
    if (duration <= 0) {
      return;
    }
    const nextStart = this.clampedStart(start, end);
    const nextEnd = Math.max(nextStart + Math.min(this.minRange, duration), Math.min(end, duration));
    this.selectionChange.emit({ start: nextStart, end: Math.min(nextEnd, duration) });
  }

  private clampedStart(value: number, end: number): number {
    const duration = this.duration();
    const upper = Math.min(
      Math.max(0, end - Math.min(this.minRange, duration)),
      Math.max(0, duration - Math.min(this.minRange, duration)),
    );
    return Math.min(Math.max(0, value), upper);
  }

  private clampedEnd(value: number, start: number): number {
    const duration = this.duration();
    const lower = Math.min(duration, start + Math.min(this.minRange, duration));
    return Math.min(Math.max(lower, value), duration);
  }

  private timePercent(seconds: number): number {
    const duration = this.duration();
    if (duration <= 0) {
      return 0;
    }
    return Math.min(100, Math.max(0, (seconds / duration) * 100));
  }

  private pointerTime(event: PointerEvent): number | null {
    const duration = this.duration();
    if (duration <= 0) {
      return null;
    }
    const rect = this.timelineTrack()?.nativeElement.getBoundingClientRect();
    if (!rect || rect.width <= 0) {
      return null;
    }
    const ratio = (event.clientX - rect.left) / rect.width;
    return Math.min(1, Math.max(0, ratio)) * duration;
  }

  private playVideo(video: HTMLVideoElement): void {
    try {
      const result = video.play();
      if (result && typeof result.catch === 'function') {
        result.catch(() => this.isPlaying.set(false));
      }
    } catch {
      this.isPlaying.set(false);
    }
  }

  private endHandleDrag(): void {
    this.dragHandle = null;
    this.endDragListener?.();
    this.endDragListener = null;
  }

  private endMedia(): void {
    this.endHandleDrag();
    const video = this.videoElement()?.nativeElement;
    if (video) {
      video.pause();
    }
    this.mediaUrl.set(null);
    this.videoReady.set(false);
    this.isPlaying.set(false);
    this.currentTime.set(0);
    this.mediaDuration.set(null);
  }

  private async loadMedia(path: string): Promise<void> {
    this.endMedia();
    this.videoError.set('');
    const trimmed = path.trim();
    if (!trimmed) {
      return;
    }

    const token = (this.mediaRequestToken += 1);
    const response: MediaSourceResponse = await this.wailsService
      .registerMediaPath(trimmed)
      .catch(() => ({
        success: false,
        url: '',
        message: this.i18n.t('videoClip.unavailable'),
      }));
    if (token !== this.mediaRequestToken) {
      return;
    }
    if (!response.success || !response.url) {
      const message = this.i18n.t('videoClip.unavailable');
      this.videoError.set(message);
      this.errorChange.emit(message);
      return;
    }

    const preferLoopback = this.shouldPreferLoopback(
      response.url,
      response.fallbackUrl,
    );
    this.mediaPrimaryUrl = preferLoopback
      ? response.fallbackUrl ?? response.url
      : response.url;
    this.mediaSecondaryUrl = preferLoopback
      ? response.url
      : response.fallbackUrl ?? '';
    this.mediaTryingSecondary = false;
    this.mediaUrl.set(this.mediaPrimaryUrl);
  }

  private shouldPreferLoopback(primaryUrl: string, fallbackUrl?: string): boolean {
    if (!fallbackUrl || /^https?:/i.test(primaryUrl)) {
      return false;
    }
    const host = window.location.hostname;
    const port = window.location.port;
    return (host === 'localhost' || host === '127.0.0.1') && port !== '';
  }
}
