import {
  MediaClock,
  PreviewPlan,
  PreviewSegment,
  RESYNC_THRESHOLD_SECONDS,
  SyncPreview,
  defaultPreviewPlan,
  dbToGain,
  duckVolume,
  resolveActiveSegment,
  resolveSourceTime,
  segmentSourceTime,
  shouldWarnDrift,
} from './sync-preview';

class FakeClock implements MediaClock {
  currentTime = 0;
  duration = 60;
  paused = true;
  muted = false;
  volume = 1;
  playCalls = 0;
  pauseCalls = 0;

  play(): Promise<void> {
    this.playCalls += 1;
    this.paused = false;
    return Promise.resolve();
  }

  pause(): void {
    this.pauseCalls += 1;
    this.paused = true;
  }
}

function plan(patch: Partial<PreviewPlan> = {}): PreviewPlan {
  return {
    ...defaultPreviewPlan(),
    sourcePath: '/tmp/rec.wav',
    ...patch,
  };
}

function segment(patch: Partial<PreviewSegment> = {}): PreviewSegment {
  return {
    videoStart: 0,
    videoEnd: 5,
    sourcePath: '/tmp/rec.wav',
    sourceStart: 0,
    gainDb: 0,
    ...patch,
  };
}

describe('sync-preview helpers', () => {
  it('resolves the source time with the backend sign convention', () => {
    // Source started 2 s after the video: at video 10 s the source is at 8 s.
    expect(resolveSourceTime(10, 2, 0)).toBe(8);
    // Source started 40 s before the video: at video 10 s the source is at 50 s.
    expect(resolveSourceTime(10, -40, 0)).toBe(50);
    // A trimmed source head shifts the audible source time.
    expect(resolveSourceTime(10, 2, 5)).toBe(13);
    expect(resolveSourceTime(0, 0, 0)).toBe(0);
    expect(resolveSourceTime(Number.NaN, 2, 0)).toBe(0);
  });

  it('maps a block through its own sourceStart', () => {
    expect(
      segmentSourceTime(12, segment({ videoStart: 10, sourceStart: 2 })),
    ).toBe(4);
  });

  it('resolves the active segment in gaps and at boundaries', () => {
    const segments = [
      segment({ videoStart: 0, videoEnd: 5 }),
      segment({ videoStart: 10, videoEnd: 15 }),
    ];

    expect(resolveActiveSegment(2, segments)).toBe(segments[0]);
    expect(resolveActiveSegment(0, segments)).toBe(segments[0]);
    expect(resolveActiveSegment(4.999, segments)).toBe(segments[0]);
    // The end is exclusive, so the gap starts there.
    expect(resolveActiveSegment(5, segments)).toBeNull();
    expect(resolveActiveSegment(7, segments)).toBeNull();
    // A start boundary belongs to the block that starts there.
    expect(resolveActiveSegment(10, segments)).toBe(segments[1]);
    expect(resolveActiveSegment(15, segments)).toBeNull();

    // An unsorted list still resolves to the latest matching block.
    const overlapping = [
      segment({ videoStart: 0, videoEnd: 8, sourceStart: 1 }),
      segment({ videoStart: 2, videoEnd: 9, sourceStart: 2 }),
    ];
    expect(resolveActiveSegment(3, overlapping)?.sourceStart).toBe(2);

    expect(resolveActiveSegment(Number.NaN, segments)).toBeNull();
  });

  it('decides the drift warning from the ppm threshold', () => {
    expect(shouldWarnDrift(94)).toBeTrue();
    expect(shouldWarnDrift(-94)).toBeTrue();
    expect(shouldWarnDrift(50)).toBeTrue();
    expect(shouldWarnDrift(49.9)).toBeFalse();
    expect(shouldWarnDrift(0)).toBeFalse();
    expect(shouldWarnDrift(null)).toBeFalse();
    expect(shouldWarnDrift(Number.NaN)).toBeFalse();
  });

  it('derives a duck volume from the gain with a documented fallback', () => {
    expect(duckVolume(undefined)).toBe(0.12);
    expect(duckVolume(-18)).toBeCloseTo(0.1259, 3);
    expect(duckVolume(0)).toBe(1);
    expect(duckVolume(12)).toBe(1);
    expect(dbToGain(0)).toBe(1);
  });
});

describe('SyncPreview', () => {
  let video: FakeClock;
  let audioA: FakeClock;
  let audioB: FakeClock;
  let preview: SyncPreview;

  beforeEach(() => {
    video = new FakeClock();
    video.currentTime = 5;
    video.paused = false;
    audioA = new FakeClock();
    audioB = new FakeClock();
    preview = new SyncPreview(video, (url) =>
      url === '/media/b' ? audioB : audioA,
    );
    preview.attachSources([
      { path: '/tmp/rec.wav', url: '/media/a' },
      { path: '/tmp/room.wav', url: '/media/b' },
    ]);
  });

  afterEach(() => {
    preview.dispose();
  });

  it('aligns the single source around a positive offset', () => {
    preview.setPlan(plan({ offsetSeconds: 2, sourceGainDb: -6 }));
    audioA.currentTime = 0;

    preview.syncOnce();

    expect(audioA.currentTime).toBe(3);
    expect(audioA.volume).toBeCloseTo(0.501, 3);
    expect(audioA.playCalls).toBe(1);
    // A source not used by the replace plan never plays.
    expect(audioB.playCalls).toBe(0);
    expect(audioB.pauseCalls).toBeGreaterThan(0);
  });

  it('aligns a negative offset and stops before the source starts', () => {
    preview.setPlan(plan({ offsetSeconds: -40 }));
    audioA.currentTime = 0;
    preview.syncOnce();
    expect(audioA.currentTime).toBe(45);

    video.currentTime = 30;
    audioA.currentTime = 70;
    preview.syncOnce();
    // Target is -10 s: the source has not started yet, so it pauses.
    expect(audioA.playCalls).toBe(1);
    expect(audioA.paused).toBeTrue();
    expect(audioA.currentTime).toBe(70);
  });

  it('only seeks when the clock drifted more than 40 ms', () => {
    preview.setPlan(plan({ offsetSeconds: 2 }));

    audioA.currentTime = 3 + RESYNC_THRESHOLD_SECONDS / 2;
    preview.syncOnce();
    expect(audioA.currentTime).toBe(3 + RESYNC_THRESHOLD_SECONDS / 2);

    audioA.currentTime = 3 + RESYNC_THRESHOLD_SECONDS * 2;
    preview.syncOnce();
    expect(audioA.currentTime).toBe(3);
  });

  it('applies the original-audio mode to the video element', () => {
    preview.setPlan(plan({ originalAudio: 'remove' }));
    expect(video.muted).toBeTrue();
    expect(video.volume).toBe(1);

    preview.setPlan(plan({ originalAudio: 'keep' }));
    expect(video.muted).toBeFalse();
    expect(video.volume).toBe(1);

    preview.setPlan(plan({ originalAudio: 'duck', originalGainDb: -18 }));
    expect(video.muted).toBeFalse();
    expect(video.volume).toBeCloseTo(0.126, 3);
  });

  it('plays the segment that covers the playhead and pauses the rest', () => {
    preview.setPlan(
      plan({
        mode: 'sections',
        sourceGainDb: 0,
        segments: [
          segment({
            videoStart: 10,
            videoEnd: 15,
            sourcePath: '/tmp/room.wav',
            sourceStart: 2,
            gainDb: -6,
          }),
        ],
      }),
    );
    video.currentTime = 12;
    audioB.currentTime = 0;
    audioB.paused = true;

    preview.syncOnce();

    expect(audioB.currentTime).toBe(4);
    expect(audioB.volume).toBeCloseTo(0.501, 3);
    expect(audioB.playCalls).toBe(1);
    expect(audioA.playCalls).toBe(0);

    // A gap pauses every source.
    video.currentTime = 20;
    preview.syncOnce();
    expect(audioA.paused).toBeTrue();
    expect(audioB.paused).toBeTrue();
  });

  it('pauses the audio while the video is paused', () => {
    video.paused = true;
    preview.setPlan(plan({ offsetSeconds: 0 }));

    preview.syncOnce();

    expect(audioA.paused).toBeTrue();
    expect(audioA.playCalls).toBe(0);
  });

  it('runs on requestAnimationFrame and cleans up on stop', () => {
    const raf = spyOn(window, 'requestAnimationFrame').and.returnValue(7);
    const cancel = spyOn(window, 'cancelAnimationFrame').and.callFake(
      () => undefined,
    );

    preview.start();
    expect(raf).toHaveBeenCalledTimes(1);

    preview.stop();
    expect(cancel).toHaveBeenCalledWith(7);
    expect(audioA.pauseCalls).toBeGreaterThan(0);
  });
});
