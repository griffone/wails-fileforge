import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  NgZone,
  OnDestroy,
  AfterViewInit,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';

import { I18nService } from '../../services/i18n.service';
import { fileName } from '../../utils/format';
import {
  MIN_VIEW_SPAN_SECONDS,
  TimelineView,
  clampOffset,
  dragDeltaSeconds,
  frameDuration,
  pxToTime,
  snapSeconds,
  tickStep,
  timeToPx,
  visibleWindow,
  zoomViewAround,
} from './timeline-geometry';

const GUTTER_PX = 66;
const RIGHT_PAD_PX = 10;
const RULER_HEIGHT = 28;
const LANE_GAP = 8;
const MIN_LANE_HEIGHT = 42;
const EDGE_HIT_PX = 6;
const DRAG_THRESHOLD_PX = 2;

export type TimelineMode = 'replace' | 'sections';

/** One visible window of waveform data, as the backend measured it. */
export interface TimelinePeaks {
  startSeconds: number;
  spanSeconds: number;
  min: number[];
  max: number[];
  hasAudio: boolean;
}

export interface TimelineSegment {
  videoStart: number;
  videoEnd: number;
  sourcePath: string;
  sourceStart: number;
  gainDb: number;
  fadeMs: number;
}

export interface TimelineSegmentChange {
  index: number;
  videoStart?: number;
  videoEnd?: number;
}

type LaneName = 'ruler' | 'reference' | 'source';

interface TimelineDrag {
  kind: 'offset' | 'segment-start' | 'segment-end';
  startX: number;
  startValue: number;
  index: number;
  moved: boolean;
}

function roundSix(value: number): number {
  return Number(value.toFixed(6));
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

/** Ruler label: `0:05` for whole seconds, `1.5s` when zoomed below a second. */
export function formatTickLabel(seconds: number, step: number): string {
  if (step < 1) {
    return `${seconds.toFixed(1)}s`;
  }

  const total = Math.max(0, Math.round(seconds));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const rest = total % 60;

  return hours > 0
    ? `${hours}:${padTwo(minutes)}:${padTwo(rest)}`
    : `${minutes}:${padTwo(rest)}`;
}

/**
 * Canvas timeline for the audio-in-video editor.
 *
 * Two lanes: the video's own audio (reference) and the displayed source. The
 * source lane is drawn where the source's t = 0 sits on the video, so dragging
 * it right means "the recording started later" (a positive offset). The page
 * owns every value; this component only converts pointer math and emits.
 *
 * Interactions: drag the source lane to align, click to seek, ctrl/cmd + wheel
 * zooms around the cursor, wheel pans, arrow keys nudge (Shift 10 ms, Alt 1 ms,
 * otherwise one frame). Segment edges are draggable in sections mode.
 */
@Component({
  selector: 'app-sync-timeline',
  standalone: true,
  templateUrl: './timeline.html',
  styleUrl: './timeline.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncTimeline implements AfterViewInit, OnDestroy {
  private readonly i18n = inject(I18nService);
  private readonly zone = inject(NgZone);
  private readonly host = inject(ElementRef<HTMLElement>);

  readonly durationSeconds = input(0);
  readonly frameRate = input(0);
  readonly frameSnap = input(true);
  readonly view = input.required<TimelineView>();
  /** Where the source's t = 0 sits on the video timeline. */
  readonly offsetSeconds = input(0);
  readonly currentTime = input(0);
  readonly referencePeaks = input<TimelinePeaks | null>(null);
  readonly sourcePeaks = input<TimelinePeaks | null>(null);
  readonly segments = input<TimelineSegment[]>([]);
  readonly mode = input<TimelineMode>('replace');
  readonly hasVideoAudio = input(true);
  readonly hasSource = input(false);

  readonly offsetChange = output<number>();
  readonly seek = output<number>();
  readonly viewChange = output<TimelineView>();
  readonly segmentChange = output<TimelineSegmentChange>();

  readonly canvasRef = viewChild<ElementRef<HTMLCanvasElement>>('canvas');

  /** Plot width in CSS pixels, measured from the canvas box. */
  readonly plotWidth = signal(0);

  readonly ariaLabel = computed(() => this.i18n.t('videoAudioSync.timeline.aria'));

  private resizeObserver: ResizeObserver | null = null;
  private drag: TimelineDrag | null = null;
  private dragCleanup: (() => void) | null = null;

  constructor() {
    effect(() => {
      this.draw();
    });
  }

  ngAfterViewInit(): void {
    this.measure();
    if (typeof ResizeObserver === 'undefined') {
      return;
    }

    this.resizeObserver = new ResizeObserver(() => {
      this.zone.run(() => this.measure());
    });
    const canvas = this.canvasRef()?.nativeElement;
    if (canvas) {
      this.resizeObserver.observe(canvas);
    }
  }

  ngOnDestroy(): void {
    this.resizeObserver?.disconnect();
    this.resizeObserver = null;
    this.endDrag();
  }

  localView(): TimelineView {
    const view = this.view();
    const width = this.plotWidth() > 0 ? this.plotWidth() : view.widthPx;
    return {
      startSeconds: view.startSeconds,
      spanSeconds: view.spanSeconds,
      widthPx: Math.max(0, width),
    };
  }

  onPointerDown(event: PointerEvent): void {
    const canvas = this.canvasRef()?.nativeElement;
    if (!canvas || event.button !== 0) {
      return;
    }

    const rect = canvas.getBoundingClientRect();
    const x = event.clientX - rect.left;
    const y = event.clientY - rect.top;
    if (x < GUTTER_PX) {
      return;
    }

    event.preventDefault();
    canvas.focus({ preventScroll: true });

    const local = this.localView();
    const plotX = Math.min(Math.max(x - GUTTER_PX, 0), local.widthPx);
    const time = pxToTime(plotX, local);

    if (this.mode() === 'sections') {
      const hit = this.segmentEdgeAt(x, y);
      if (hit) {
        this.beginDrag(
          {
            kind: hit.kind,
            startX: event.clientX,
            startValue: hit.value,
            index: hit.index,
            moved: false,
          },
          local,
        );
        return;
      }
    }

    const lane = this.laneAt(y);
    if (lane === 'source') {
      this.beginDrag(
        {
          kind: 'offset',
          startX: event.clientX,
          startValue: this.offsetSeconds(),
          index: -1,
          moved: false,
        },
        local,
      );
      return;
    }

    this.emitSeek(time);
  }

  onWheel(event: WheelEvent): void {
    const canvas = this.canvasRef()?.nativeElement;
    if (!canvas) {
      return;
    }

    event.preventDefault();
    const rect = canvas.getBoundingClientRect();
    const local = this.localView();
    if (local.widthPx <= 0) {
      return;
    }

    const plotX = Math.min(
      Math.max(event.clientX - rect.left - GUTTER_PX, 0),
      local.widthPx,
    );
    const duration = this.durationSeconds();

    if (event.ctrlKey || event.metaKey) {
      const factor = Math.exp(event.deltaY * 0.0015);
      const anchor = pxToTime(plotX, local);
      this.emitViewChange(zoomViewAround(local, anchor, factor, duration));
      return;
    }

    const deltaSeconds =
      ((event.deltaX + event.deltaY) / local.widthPx) * local.spanSeconds;
    const maxStart = Math.max(0, duration - local.spanSeconds);
    const start = Math.min(
      Math.max(local.startSeconds + deltaSeconds, 0),
      duration > 0 ? maxStart : Number.POSITIVE_INFINITY,
    );
    this.emitViewChange({
      startSeconds: start,
      spanSeconds: local.spanSeconds,
      widthPx: local.widthPx,
    });
  }

  onKeydown(event: KeyboardEvent): void {
    const duration = this.durationSeconds();
    const frame = this.frameSnap() ? frameDuration(this.frameRate()) : 0.001;

    switch (event.key) {
      case 'ArrowLeft':
      case 'ArrowRight': {
        event.preventDefault();
        const direction = event.key === 'ArrowLeft' ? -1 : 1;
        const step = event.shiftKey ? 0.01 : event.altKey ? 0.001 : frame;
        this.offsetChange.emit(
          roundSix(
            clampOffset(this.offsetSeconds() + direction * step, duration),
          ),
        );
        return;
      }
      case 'Home':
        event.preventDefault();
        this.emitSeek(0);
        return;
      case 'End':
        event.preventDefault();
        this.emitSeek(duration);
        return;
      default:
        return;
    }
  }

  private beginDrag(drag: TimelineDrag, local: TimelineView): void {
    this.endDrag();
    this.drag = drag;

    const onMove = (moveEvent: PointerEvent) => {
      if (!this.drag) {
        return;
      }
      const dx = moveEvent.clientX - this.drag.startX;
      if (!this.drag.moved && Math.abs(dx) >= DRAG_THRESHOLD_PX) {
        this.drag.moved = true;
      }
      if (!this.drag.moved) {
        return;
      }

      moveEvent.preventDefault();
      this.applyDrag(dx, moveEvent, local);
    };
    const onUp = (upEvent: PointerEvent) => {
      const finished = this.drag;
      this.endDrag();
      if (!finished || finished.moved) {
        return;
      }
      // A click on the source lane still seeks.
      const canvas = this.canvasRef()?.nativeElement;
      if (!canvas) {
        return;
      }
      const rect = canvas.getBoundingClientRect();
      const boundView = this.localView();
      const plotX = Math.min(
        Math.max(upEvent.clientX - rect.left - GUTTER_PX, 0),
        boundView.widthPx,
      );
      this.emitSeek(pxToTime(plotX, boundView));
    };

    document.addEventListener('pointermove', onMove);
    document.addEventListener('pointerup', onUp);
    document.addEventListener('pointercancel', onUp);
    this.dragCleanup = () => {
      document.removeEventListener('pointermove', onMove);
      document.removeEventListener('pointerup', onUp);
      document.removeEventListener('pointercancel', onUp);
    };
  }

  private applyDrag(
    dx: number,
    event: PointerEvent,
    local: TimelineView,
  ): void {
    const drag = this.drag;
    if (!drag) {
      return;
    }

    const frameRate = this.frameSnap() ? this.frameRate() : 0;
    const delta = dragDeltaSeconds(
      dx,
      local,
      { shift: event.shiftKey, alt: event.altKey },
      frameRate,
    );
    const duration = this.durationSeconds();

    if (drag.kind === 'offset') {
      this.offsetChange.emit(
        roundSix(clampOffset(drag.startValue + delta, duration)),
      );
      return;
    }

    const segment = this.segments()[drag.index];
    if (!segment) {
      return;
    }

    const minimum = Math.max(
      frameRate > 0 ? 1 / frameRate : 0.01,
      0.001,
    );

    if (drag.kind === 'segment-start') {
      const upper = Math.max(0, segment.videoEnd - minimum);
      const videoStart = Math.min(
        snapSeconds(
          Math.min(Math.max(drag.startValue + delta, 0), upper),
          minimum,
        ),
        upper,
      );
      this.segmentChange.emit({ index: drag.index, videoStart });
      return;
    }

    const lower = segment.videoStart + minimum;
    const upper = duration > 0 ? duration : Number.POSITIVE_INFINITY;
    const videoEnd = Math.max(
      lower,
      Math.min(
        snapSeconds(
          Math.min(Math.max(drag.startValue + delta, lower), upper),
          minimum,
        ),
        upper,
      ),
    );
    this.segmentChange.emit({ index: drag.index, videoEnd });
  }

  private segmentEdgeAt(
    x: number,
    y: number,
  ): { kind: 'segment-start' | 'segment-end'; index: number; value: number } | null {
    const layout = this.layout();
    if (!layout || y < layout.sourceTop || y > layout.sourceTop + layout.laneHeight) {
      return null;
    }

    const local = this.localView();
    const segments = this.segments();

    for (let index = segments.length - 1; index >= 0; index -= 1) {
      const segment = segments[index];
      const left = GUTTER_PX + timeToPx(segment.videoStart, local);
      const right = GUTTER_PX + timeToPx(segment.videoEnd, local);
      if (Math.abs(x - left) <= EDGE_HIT_PX) {
        return { kind: 'segment-start', index, value: segment.videoStart };
      }
      if (Math.abs(x - right) <= EDGE_HIT_PX) {
        return { kind: 'segment-end', index, value: segment.videoEnd };
      }
    }

    return null;
  }

  private laneAt(y: number): LaneName {
    const layout = this.layout();
    if (!layout) {
      return 'ruler';
    }
    if (y < layout.referenceTop) {
      return 'ruler';
    }
    if (y <= layout.referenceTop + layout.laneHeight) {
      return 'reference';
    }
    return 'source';
  }

  private emitSeek(time: number): void {
    const duration = this.durationSeconds();
    const clamped =
      duration > 0
        ? Math.min(Math.max(time, 0), duration)
        : Math.max(0, time);
    this.seek.emit(roundSix(clamped));
  }

  private emitViewChange(view: TimelineView): void {
    this.viewChange.emit({
      startSeconds: roundSix(view.startSeconds),
      spanSeconds: roundSix(Math.max(MIN_VIEW_SPAN_SECONDS, view.spanSeconds)),
      widthPx: Math.round(view.widthPx),
    });
  }

  private measure(): void {
    const canvas = this.canvasRef()?.nativeElement;
    if (!canvas) {
      return;
    }

    const rect = canvas.getBoundingClientRect();
    const cssWidth = rect.width || canvas.clientWidth || 0;
    const width = Math.max(
      0,
      Math.round(cssWidth - GUTTER_PX - RIGHT_PAD_PX),
    );
    if (width <= 0 || width === this.plotWidth()) {
      return;
    }

    this.plotWidth.set(width);
    const view = this.localView();
    this.emitViewChange(view);
  }

  private endDrag(): void {
    this.dragCleanup?.();
    this.dragCleanup = null;
    this.drag = null;
  }

  /* ---- Drawing ---------------------------------------------------------- */

  private draw(): void {
    const canvas = this.canvasRef()?.nativeElement;
    if (!canvas) {
      return;
    }

    const rect = canvas.getBoundingClientRect();
    const cssWidth = rect.width || canvas.clientWidth || 0;
    const cssHeight = rect.height || canvas.clientHeight || 0;
    if (cssWidth <= GUTTER_PX + 20 || cssHeight <= RULER_HEIGHT + 20) {
      return;
    }

    const ratio = window.devicePixelRatio || 1;
    const pixelWidth = Math.round(cssWidth * ratio);
    const pixelHeight = Math.round(cssHeight * ratio);
    if (canvas.width !== pixelWidth || canvas.height !== pixelHeight) {
      canvas.width = pixelWidth;
      canvas.height = pixelHeight;
    }

    const context = canvas.getContext('2d');
    if (!context) {
      return;
    }

    context.setTransform(ratio, 0, 0, ratio, 0, 0);
    context.clearRect(0, 0, cssWidth, cssHeight);

    const layout = this.layout();
    if (!layout) {
      return;
    }

    const colors = this.colors();
    const local = this.localView();
    const range = visibleWindow(this.durationSeconds(), local);

    this.drawLanes(context, local, layout, colors);
    this.drawGrid(context, local, range, layout, colors);
    this.drawRuler(context, local, range, colors);

    this.drawPeaks(
      context,
      this.referencePeaks(),
      0,
      layout.referenceTop,
      layout.laneHeight,
      local,
      colors.reference,
    );
    this.drawPeaks(
      context,
      this.sourcePeaks(),
      this.offsetSeconds(),
      layout.sourceTop,
      layout.laneHeight,
      local,
      colors.source,
    );

    if (this.durationSeconds() <= 0) {
      this.drawCentered(
        context,
        this.i18n.t('videoAudioSync.timeline.emptyVideo'),
        GUTTER_PX,
        layout.referenceTop,
        local.widthPx,
        layout.laneHeight,
        colors.muted,
      );
    } else if (!this.hasVideoAudio()) {
      this.drawCentered(
        context,
        this.i18n.t('videoAudioSync.timeline.noAudio'),
        GUTTER_PX,
        layout.referenceTop,
        local.widthPx,
        layout.laneHeight,
        colors.muted,
      );
    }
    if (!this.hasSource()) {
      this.drawCentered(
        context,
        this.i18n.t('videoAudioSync.timeline.noSource'),
        GUTTER_PX,
        layout.sourceTop,
        local.widthPx,
        layout.laneHeight,
        colors.muted,
      );
    } else if (!this.sourcePeaks() && this.mode() === 'replace') {
      this.drawCentered(
        context,
        this.i18n.t('videoAudioSync.timeline.loading'),
        GUTTER_PX,
        layout.sourceTop,
        local.widthPx,
        layout.laneHeight,
        colors.muted,
      );
    }

    if (this.mode() === 'sections') {
      this.drawSegments(context, local, layout, colors);
    } else {
      this.drawSourceOrigin(context, local, layout, colors);
    }

    this.drawPlayhead(context, local, layout, colors);
  }

  private layout(): {
    referenceTop: number;
    sourceTop: number;
    laneHeight: number;
    bottom: number;
  } | null {
    const canvas = this.canvasRef()?.nativeElement;
    if (!canvas) {
      return null;
    }
    const height = canvas.getBoundingClientRect().height || canvas.clientHeight;
    if (!height || height <= RULER_HEIGHT + LANE_GAP * 2 + MIN_LANE_HEIGHT) {
      return null;
    }

    const available = height - RULER_HEIGHT - LANE_GAP * 2 - 6;
    const laneHeight = Math.max(MIN_LANE_HEIGHT, available / 2);
    const referenceTop = RULER_HEIGHT + 4;
    const sourceTop = referenceTop + laneHeight + LANE_GAP;

    return {
      referenceTop,
      sourceTop,
      laneHeight,
      bottom: sourceTop + laneHeight,
    };
  }

  private colors(): {
    muted: string;
    border: string;
    borderStrong: string;
    text: string;
    accent: string;
    accentSoft: string;
    playhead: string;
    reference: string;
    source: string;
    surface: string;
    warning: string;
  } {
    const style = getComputedStyle(this.host.nativeElement as HTMLElement);
    const token = (name: string, fallback: string) =>
      style.getPropertyValue(name).trim() || fallback;

    return {
      muted: token('--muted', '#8b949f'),
      border: token('--border', '#262c35'),
      borderStrong: token('--border-strong', '#343c48'),
      text: token('--text', '#f4f1ea'),
      accent: token('--accent', '#ff8a3d'),
      accentSoft: token('--accent-soft', 'rgba(255, 138, 61, 0.12)'),
      playhead: token('--focus', '#ffb37a'),
      reference: token('--text-soft', '#c9c4b9'),
      source: token('--accent', '#ff8a3d'),
      surface: token('--surface', '#12151a'),
      warning: token('--warning', '#fbbf24'),
    };
  }

  private drawGrid(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    range: { startSeconds: number; spanSeconds: number },
    layout: { bottom: number },
    colors: { border: string },
  ): void {
    const step = tickStep(range.spanSeconds, local.widthPx);
    const end = range.startSeconds + range.spanSeconds;
    context.save();
    context.strokeStyle = colors.border;
    context.lineWidth = 1;
    context.globalAlpha = 0.7;
    context.beginPath();
    for (
      let tick = Math.ceil(range.startSeconds / step) * step;
      tick <= end;
      tick += step
    ) {
      const x = Math.round(GUTTER_PX + timeToPx(tick, local)) + 0.5;
      context.moveTo(x, RULER_HEIGHT);
      context.lineTo(x, layout.bottom);
    }
    context.stroke();
    context.restore();
  }

  private drawRuler(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    range: { startSeconds: number; spanSeconds: number },
    colors: { border: string; muted: string },
  ): void {
    const step = tickStep(range.spanSeconds, local.widthPx);
    const end = range.startSeconds + range.spanSeconds;

    context.save();
    context.font = '500 10px "IBM Plex Mono", ui-monospace, monospace';
    context.textBaseline = 'middle';
    context.fillStyle = colors.muted;
    context.strokeStyle = colors.border;

    for (
      let tick = Math.ceil(range.startSeconds / step) * step;
      tick <= end;
      tick += step
    ) {
      const x = Math.round(GUTTER_PX + timeToPx(tick, local)) + 0.5;
      context.beginPath();
      context.moveTo(x, RULER_HEIGHT - 7);
      context.lineTo(x, RULER_HEIGHT);
      context.stroke();

      const label = formatTickLabel(tick, step);
      const labelWidth = context.measureText(label).width;
      const clamped = Math.min(
        Math.max(x + 4, GUTTER_PX + 2),
        GUTTER_PX + local.widthPx - labelWidth - 2,
      );
      context.fillText(label, clamped, RULER_HEIGHT / 2 - 3);
    }

    context.strokeStyle = colors.border;
    context.beginPath();
    context.moveTo(GUTTER_PX, RULER_HEIGHT + 0.5);
    context.lineTo(GUTTER_PX + local.widthPx, RULER_HEIGHT + 0.5);
    context.stroke();
    context.restore();
  }

  private drawLanes(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    layout: { referenceTop: number; sourceTop: number; laneHeight: number },
    colors: { surface: string; border: string; muted: string; text: string },
  ): void {
    context.save();
    context.fillStyle = colors.surface;
    context.strokeStyle = colors.border;
    context.lineWidth = 1;

    for (const top of [layout.referenceTop, layout.sourceTop]) {
      context.fillRect(
        GUTTER_PX,
        top,
        local.widthPx,
        layout.laneHeight,
      );
      context.strokeRect(
        GUTTER_PX + 0.5,
        top + 0.5,
        Math.max(0, local.widthPx - 1),
        Math.max(0, layout.laneHeight - 1),
      );
    }

    context.font = '600 10px "IBM Plex Mono", ui-monospace, monospace';
    context.textBaseline = 'middle';
    context.fillStyle = colors.muted;
    context.fillText(
      this.i18n.t('videoAudioSync.timeline.reference'),
      12,
      layout.referenceTop + layout.laneHeight / 2,
    );
    context.fillStyle = colors.text;
    context.fillText(
      this.i18n.t('videoAudioSync.timeline.source'),
      12,
      layout.sourceTop + layout.laneHeight / 2,
    );
    context.restore();
  }

  private drawPeaks(
    context: CanvasRenderingContext2D,
    peaks: TimelinePeaks | null,
    shiftSeconds: number,
    top: number,
    laneHeight: number,
    local: TimelineView,
    color: string,
  ): void {
    if (!peaks || peaks.min.length === 0 || peaks.spanSeconds <= 0) {
      return;
    }

    const count = Math.min(peaks.min.length, peaks.max.length);
    const bucketSpan = peaks.spanSeconds / count;
    const center = top + laneHeight / 2;
    const half = laneHeight / 2 - 4;

    context.save();
    context.strokeStyle = color;
    context.lineWidth = 1;
    context.globalAlpha = 0.9;
    context.beginPath();

    for (let index = 0; index < count; index += 1) {
      const time =
        peaks.startSeconds + (index + 0.5) * bucketSpan + shiftSeconds;
      const x = GUTTER_PX + timeToPx(time, local);
      if (x < GUTTER_PX - 1 || x > GUTTER_PX + local.widthPx + 1) {
        continue;
      }

      const high = Math.max(0, Math.min(1, peaks.max[index] ?? 0));
      const low = Math.max(-1, Math.min(0, peaks.min[index] ?? 0));
      context.moveTo(Math.round(x) + 0.5, center - high * half);
      context.lineTo(Math.round(x) + 0.5, center - low * half);
    }

    context.stroke();
    context.restore();
  }

  private drawSourceOrigin(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    layout: { sourceTop: number; laneHeight: number },
    colors: { accent: string },
  ): void {
    if (!this.sourcePeaks()) {
      return;
    }

    const x = GUTTER_PX + timeToPx(this.offsetSeconds(), local);
    if (x < GUTTER_PX || x > GUTTER_PX + local.widthPx) {
      return;
    }

    context.save();
    context.strokeStyle = colors.accent;
    context.setLineDash([3, 3]);
    context.lineWidth = 1;
    context.beginPath();
    context.moveTo(Math.round(x) + 0.5, layout.sourceTop);
    context.lineTo(
      Math.round(x) + 0.5,
      layout.sourceTop + layout.laneHeight,
    );
    context.stroke();
    context.restore();
  }

  private drawSegments(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    layout: { sourceTop: number; laneHeight: number },
    colors: {
      accent: string;
      accentSoft: string;
      text: string;
      surface: string;
    },
  ): void {
    const segments = this.segments();
    if (segments.length === 0) {
      this.drawCentered(
        context,
        this.i18n.t('videoAudioSync.timeline.emptySections'),
        GUTTER_PX,
        layout.sourceTop,
        local.widthPx,
        layout.laneHeight,
        colors.text,
      );
      return;
    }

    context.save();
    context.font = '500 10px "IBM Plex Mono", ui-monospace, monospace';
    context.textBaseline = 'top';

    segments.forEach((segment) => {
      const left = GUTTER_PX + timeToPx(segment.videoStart, local);
      const right = GUTTER_PX + timeToPx(segment.videoEnd, local);
      if (right < GUTTER_PX || left > GUTTER_PX + local.widthPx) {
        return;
      }

      const x = Math.max(GUTTER_PX, left);
      const width = Math.max(2, Math.min(GUTTER_PX + local.widthPx, right) - x);
      const top = layout.sourceTop + 1;
      const height = layout.laneHeight - 2;

      context.fillStyle = colors.accentSoft;
      context.fillRect(x, top, width, height);
      context.strokeStyle = colors.accent;
      context.lineWidth = 1;
      context.strokeRect(x + 0.5, top + 0.5, Math.max(0, width - 1), height - 1);

      context.fillStyle = colors.accent;
      context.fillRect(x, top, 3, height);
      context.fillRect(x + width - 3, top, 3, height);

      if (width > 48) {
        context.fillStyle = colors.text;
        context.save();
        context.beginPath();
        context.rect(x + 7, top + 3, width - 14, height - 6);
        context.clip();
        context.fillText(fileName(segment.sourcePath), x + 7, top + 4);
        context.restore();
      }
    });

    context.restore();
  }

  private drawPlayhead(
    context: CanvasRenderingContext2D,
    local: TimelineView,
    layout: { bottom: number },
    colors: { playhead: string },
  ): void {
    const x = GUTTER_PX + timeToPx(this.currentTime(), local);
    if (x < GUTTER_PX || x > GUTTER_PX + local.widthPx) {
      return;
    }

    context.save();
    context.strokeStyle = colors.playhead;
    context.fillStyle = colors.playhead;
    context.lineWidth = 1;
    context.beginPath();
    context.moveTo(Math.round(x) + 0.5, RULER_HEIGHT - 4);
    context.lineTo(Math.round(x) + 0.5, layout.bottom);
    context.stroke();

    context.beginPath();
    context.moveTo(x - 4, RULER_HEIGHT - 9);
    context.lineTo(x + 4, RULER_HEIGHT - 9);
    context.lineTo(x, RULER_HEIGHT - 2);
    context.closePath();
    context.fill();
    context.restore();
  }

  private drawCentered(
    context: CanvasRenderingContext2D,
    text: string,
    left: number,
    top: number,
    width: number,
    height: number,
    color: string,
  ): void {
    context.save();
    context.font = '500 10px "IBM Plex Mono", ui-monospace, monospace';
    context.fillStyle = color;
    context.textAlign = 'center';
    context.textBaseline = 'middle';
    context.fillText(text, left + width / 2, top + height / 2);
    context.restore();
  }
}
