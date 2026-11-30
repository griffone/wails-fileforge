import {
  MIN_VIEW_SPAN_SECONDS,
  TICK_STEPS,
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

describe('timeline-geometry', () => {
  const view: TimelineView = {
    startSeconds: 10,
    spanSeconds: 30,
    widthPx: 900,
  };

  function roundTrip(time: number, target: TimelineView): number {
    return pxToTime(timeToPx(time, target), target);
  }

  it('maps time to pixels and back without drift', () => {
    expect(timeToPx(10, view)).toBe(0);
    expect(timeToPx(40, view)).toBe(900);
    expect(timeToPx(25, view)).toBe(450);
    expect(pxToTime(450, view)).toBe(25);

    for (const time of [10, 12.345, 25, 39.999]) {
      expect(roundTrip(time, view)).toBeCloseTo(time, 6);
    }

    expect(timeToPx(5, view)).toBeCloseTo(-150, 6);
    expect(pxToTime(-150, view)).toBeCloseTo(5, 6);
  });

  it('keeps the mapping safe for empty views', () => {
    const empty: TimelineView = { startSeconds: 4, spanSeconds: 0, widthPx: 0 };
    expect(timeToPx(10, empty)).toBe(0);
    expect(pxToTime(100, empty)).toBe(4);
  });

  it('picks ruler steps from the fixed table across spans', () => {
    expect(tickStep(10, 900)).toBe(1);
    expect(tickStep(30, 900)).toBe(5);
    expect(tickStep(60, 900)).toBe(5);
    expect(tickStep(120, 900)).toBe(10);
    expect(tickStep(600, 900)).toBe(60);
    expect(tickStep(900, 900)).toBe(120);
    expect(tickStep(1800, 900)).toBe(300);
    expect(tickStep(3600, 900)).toBe(300);
    expect(tickStep(7200, 900)).toBe(600);
    expect(tickStep(86400, 900)).toBe(TICK_STEPS[TICK_STEPS.length - 1]);

    // A narrow plot asks for larger steps; an invalid one stays at 1 s.
    expect(tickStep(60, 200)).toBe(30);
    expect(tickStep(0, 900)).toBe(1);
    expect(tickStep(60, 0)).toBe(1);
  });

  it('snaps drags to frames, 10 ms or 1 ms depending on the modifiers', () => {
    const wide: TimelineView = { startSeconds: 0, spanSeconds: 10, widthPx: 100 };
    // 3.7 px at 10 s / 100 px = 0.37 s.
    expect(dragDeltaSeconds(3.7, wide, { shift: false, alt: false }, 25)).toBe(
      0.36,
    );
    expect(dragDeltaSeconds(3.7, wide, { shift: true, alt: false }, 25)).toBe(
      0.37,
    );
    expect(dragDeltaSeconds(3.7, wide, { shift: false, alt: true }, 25)).toBe(
      0.37,
    );

    // Alt wins when both modifiers are held.
    expect(dragDeltaSeconds(3.7, wide, { shift: true, alt: true }, 25)).toBe(
      0.37,
    );

    // No frame rate (snap toggled off) falls back to the 1 ms grid.
    expect(dragDeltaSeconds(3.7, wide, { shift: false, alt: false }, 0)).toBe(
      0.37,
    );

    expect(dragDeltaSeconds(-3.7, wide, { shift: true, alt: false }, 25)).toBe(
      -0.37,
    );
    expect(dragDeltaSeconds(0, wide, { shift: false, alt: false }, 25)).toBe(0);
    expect(dragDeltaSeconds(10, { startSeconds: 0, spanSeconds: 0, widthPx: 0 }, {
      shift: false,
      alt: false,
    }, 25)).toBe(0);
  });

  it('rounds frame durations and snap targets', () => {
    expect(frameDuration(25)).toBeCloseTo(0.04, 9);
    expect(frameDuration(29.97)).toBeCloseTo(1 / 29.97, 9);
    expect(frameDuration(0)).toBe(0.001);
    expect(frameDuration(Number.NaN)).toBe(0.001);

    expect(snapSeconds(0.337, 0.04)).toBe(0.32);
    expect(snapSeconds(0.345, 0.04)).toBe(0.36);
    expect(snapSeconds(-0.337, 0.04)).toBe(-0.32);
    expect(snapSeconds(0.337, 0)).toBe(0.337);
  });

  it('clamps the offset to the video length in both directions', () => {
    expect(clampOffset(5, 10)).toBe(5);
    expect(clampOffset(12, 10)).toBe(10);
    expect(clampOffset(-12, 10)).toBe(-10);
    expect(clampOffset(-3.276, 10)).toBe(-3.276);
    expect(clampOffset(Number.NaN, 10)).toBe(0);
    expect(clampOffset(42, 0)).toBe(42);
  });

  it('keeps the visible window inside the media without changing the span', () => {
    expect(visibleWindow(100, { startSeconds: 50, spanSeconds: 60, widthPx: 900 }))
      .toEqual({ startSeconds: 40, spanSeconds: 60 });
    expect(visibleWindow(100, { startSeconds: -5, spanSeconds: 10, widthPx: 900 }))
      .toEqual({ startSeconds: 0, spanSeconds: 10 });
    expect(visibleWindow(4, { startSeconds: 0, spanSeconds: 30, widthPx: 900 }))
      .toEqual({ startSeconds: 0, spanSeconds: 4 });
    expect(visibleWindow(0, { startSeconds: 7, spanSeconds: 30, widthPx: 900 }))
      .toEqual({ startSeconds: 7, spanSeconds: 30 });
  });

  it('zooms around the pointer and respects the minimum span', () => {
    const zoomed = zoomViewAround(view, 25, 0.5, 120);
    expect(zoomed.spanSeconds).toBe(15);
    // 25 s was the middle of the old view, so it stays the middle.
    expect(zoomed.startSeconds).toBe(17.5);

    const pressed = zoomViewAround(
      { startSeconds: 0, spanSeconds: 1, widthPx: 900 },
      0.1,
      0.1,
      120,
    );
    expect(pressed.spanSeconds).toBe(MIN_VIEW_SPAN_SECONDS);
    expect(pressed.startSeconds).toBeGreaterThanOrEqual(0);

    const capped = zoomViewAround(view, 25, 100, 120);
    expect(capped.spanSeconds).toBe(120);
    expect(capped.startSeconds).toBe(0);
  });
});
