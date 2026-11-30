/**
 * Pure timeline geometry for the sync editor.
 *
 * Nothing here touches Angular or the DOM: the canvas component converts
 * pointer positions with these helpers, and the specs pin the numbers. A
 * `TimelineView` describes the visible window in seconds plus the pixel width
 * of the plot area (the canvas minus its label gutter).
 */

export interface TimelineView {
  startSeconds: number;
  spanSeconds: number;
  widthPx: number;
}

export interface DragModifiers {
  shift: boolean;
  alt: boolean;
}

/**
 * Label steps offered by the ruler, in seconds. The editor never invents a
 * step: a view picks the smallest one that keeps labels ~64 px apart.
 */
export const TICK_STEPS = [
  1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600,
] as const;

export const MIN_TICK_LABEL_PX = 64;

/** Grids used by drags and keyboard nudges. */
export const MS_GRID_SECONDS = 0.001;
export const TEN_MS_GRID_SECONDS = 0.01;

/** Smallest span the editor allows when zooming in. */
export const MIN_VIEW_SPAN_SECONDS = 0.5;

export function timeToPx(timeSeconds: number, view: TimelineView): number {
  if (
    !Number.isFinite(timeSeconds) ||
    !Number.isFinite(view.startSeconds) ||
    !Number.isFinite(view.spanSeconds) ||
    view.spanSeconds <= 0 ||
    view.widthPx <= 0
  ) {
    return 0;
  }

  return ((timeSeconds - view.startSeconds) / view.spanSeconds) * view.widthPx;
}

export function pxToTime(px: number, view: TimelineView): number {
  if (
    !Number.isFinite(px) ||
    !Number.isFinite(view.startSeconds) ||
    !Number.isFinite(view.spanSeconds) ||
    view.spanSeconds <= 0 ||
    view.widthPx <= 0
  ) {
    return view.startSeconds;
  }

  return view.startSeconds + (px / view.widthPx) * view.spanSeconds;
}

/**
 * Smallest ruler step that keeps neighbouring labels readable. Invalid or
 * empty views fall back to one second so the ruler always has an answer.
 */
export function tickStep(spanSeconds: number, widthPx: number): number {
  if (
    !Number.isFinite(spanSeconds) ||
    !Number.isFinite(widthPx) ||
    spanSeconds <= 0 ||
    widthPx <= 0
  ) {
    return TICK_STEPS[0];
  }

  const minimum = (spanSeconds / widthPx) * MIN_TICK_LABEL_PX;
  for (const step of TICK_STEPS) {
    if (step >= minimum) {
      return step;
    }
  }

  return TICK_STEPS[TICK_STEPS.length - 1];
}

/** Rounds to the nearest multiple of `step`, avoiding float dust. */
export function snapSeconds(value: number, step: number): number {
  if (!Number.isFinite(value)) {
    return 0;
  }
  if (!Number.isFinite(step) || step <= 0) {
    return value;
  }

  return Number((Math.round(value / step) * step).toFixed(6));
}

/** One video frame in seconds; a millisecond when the rate is unknown. */
export function frameDuration(frameRate: number): number {
  return Number.isFinite(frameRate) && frameRate > 0
    ? 1 / frameRate
    : MS_GRID_SECONDS;
}

/**
 * Converts a horizontal drag into a time delta on the active grid.
 *
 * `Alt` wins over `Shift` (1 ms beats 10 ms), and a plain drag lands on the
 * video frame grid. Passing `frameRate <= 0` disables frame snapping and uses
 * the 1 ms grid, which is how the page turns the snap toggle off.
 */
export function dragDeltaSeconds(
  deltaPx: number,
  view: TimelineView,
  modifiers: DragModifiers,
  frameRate: number,
): number {
  if (
    !Number.isFinite(deltaPx) ||
    !Number.isFinite(view.spanSeconds) ||
    !Number.isFinite(view.widthPx) ||
    view.spanSeconds <= 0 ||
    view.widthPx <= 0
  ) {
    return 0;
  }

  const seconds = (deltaPx / view.widthPx) * view.spanSeconds;
  if (modifiers.alt) {
    return snapSeconds(seconds, MS_GRID_SECONDS);
  }
  if (modifiers.shift) {
    return snapSeconds(seconds, TEN_MS_GRID_SECONDS);
  }

  return snapSeconds(seconds, frameDuration(frameRate));
}

/**
 * Keeps the offset inside a sane range. The source cannot start after the
 * video ends, and a recording cannot start more than one video length before
 * the camera; the range is symmetric so nudges behave predictably.
 */
export function clampOffset(
  value: number,
  durationSeconds: number,
): number {
  if (!Number.isFinite(value)) {
    return 0;
  }

  if (!Number.isFinite(durationSeconds) || durationSeconds <= 0) {
    return value;
  }

  return Math.min(durationSeconds, Math.max(-durationSeconds, value));
}

/**
 * Visible window clamped to the media. The span (zoom level) is preserved so
 * panning at the end of a file does not silently zoom; the start slides back
 * to keep the whole window inside. An unknown duration keeps the request.
 */
export function visibleWindow(
  durationSeconds: number,
  view: TimelineView,
): { startSeconds: number; spanSeconds: number } {
  const requestedSpan =
    Number.isFinite(view.spanSeconds) && view.spanSeconds > 0
      ? view.spanSeconds
      : 1;
  const requestedStart = Number.isFinite(view.startSeconds)
    ? view.startSeconds
    : 0;

  if (!Number.isFinite(durationSeconds) || durationSeconds <= 0) {
    return {
      startSeconds: Math.max(0, requestedStart),
      spanSeconds: requestedSpan,
    };
  }

  const span = Math.min(requestedSpan, durationSeconds);
  const maxStart = Math.max(0, durationSeconds - span);
  return {
    startSeconds: Math.min(Math.max(requestedStart, 0), maxStart),
    spanSeconds: span,
  };
}

/**
 * Zooms around a pointer time. Returns the view that keeps `anchorSeconds`
 * under the same pixel while the span changes.
 */
export function zoomViewAround(
  view: TimelineView,
  anchorSeconds: number,
  factor: number,
  durationSeconds: number,
): TimelineView {
  const width = view.widthPx > 0 ? view.widthPx : 1;
  const maxSpan =
    Number.isFinite(durationSeconds) && durationSeconds > 0
      ? Math.max(durationSeconds, MIN_VIEW_SPAN_SECONDS)
      : Math.max(view.spanSeconds, MIN_VIEW_SPAN_SECONDS);
  const nextSpan = Math.min(
    maxSpan,
    Math.max(MIN_VIEW_SPAN_SECONDS, view.spanSeconds * factor),
  );
  const anchorRatio = Math.min(1, Math.max(0, timeToPx(anchorSeconds, view) / width));
  const nextStart = anchorSeconds - anchorRatio * nextSpan;
  const maxStart = Math.max(0, durationSeconds - nextSpan);

  return {
    startSeconds: Math.min(Math.max(nextStart, 0), maxStart),
    spanSeconds: nextSpan,
    widthPx: view.widthPx,
  };
}
