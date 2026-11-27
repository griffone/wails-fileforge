/**
 * Live sync preview controller for the audio-in-video editor.
 *
 * The page owns the `<video>` element; this class owns one audio element per
 * source and keeps them glued to the video clock. There are no timers: a
 * `requestAnimationFrame` loop re-checks the clock every frame and seeks an
 * audio element only when it drifted more than 40 ms, which is enough to hear
 * the result while dragging the offset without stuttering the playback.
 *
 * The helpers are exported on their own so the specs can pin the sign
 * convention and the segment lookup without touching the DOM.
 */

export type PreviewMode = 'replace' | 'sections';
export type OriginalAudioMode = 'remove' | 'keep' | 'duck';

/** How far an audio element may drift before it is seeked back. */
export const RESYNC_THRESHOLD_SECONDS = 0.04;

/** Duck level used when the plan does not carry a gain (≈ -18 dB). */
export const DUCK_VOLUME = 0.12;

/** Drift at or above this magnitude is worth warning about. */
export const DRIFT_WARN_PPM = 50;

export interface PreviewSegment {
  videoStart: number;
  videoEnd: number;
  sourcePath: string;
  sourceStart: number;
  gainDb: number;
}

export interface PreviewPlan {
  mode: PreviewMode;
  sourcePath: string;
  offsetSeconds: number;
  sourceStartSeconds: number;
  sourceGainDb: number;
  originalAudio: OriginalAudioMode;
  originalGainDb: number;
  segments: PreviewSegment[];
}

export interface PreviewSource {
  path: string;
  url: string;
}

/**
 * The slice of `HTMLMediaElement` the controller needs. Keeping it structural
 * lets the specs drive plain objects instead of a real media pipeline.
 */
export interface MediaClock {
  currentTime: number;
  readonly duration: number;
  paused: boolean;
  muted: boolean;
  volume: number;
  play(): Promise<void> | void;
  pause(): void;
}

export type AudioClockFactory = (url: string) => MediaClock;

export function defaultPreviewPlan(): PreviewPlan {
  return {
    mode: 'replace',
    sourcePath: '',
    offsetSeconds: 0,
    sourceStartSeconds: 0,
    sourceGainDb: 0,
    originalAudio: 'remove',
    originalGainDb: -18,
    segments: [],
  };
}

/**
 * Sign convention from the design annex: the offset is where the source's
 * t = 0 sits on the video timeline, so `sourceTime = videoTime - offset`.
 * `sourceStartSeconds` trims the head of the source before it is used.
 */
export function resolveSourceTime(
  videoTime: number,
  offsetSeconds: number,
  sourceStartSeconds: number,
): number {
  if (!Number.isFinite(videoTime)) {
    return 0;
  }
  return (
    videoTime -
    (Number.isFinite(offsetSeconds) ? offsetSeconds : 0) +
    (Number.isFinite(sourceStartSeconds) ? sourceStartSeconds : 0)
  );
}

/** Source time of one placed block: the block maps its own `sourceStart`. */
export function segmentSourceTime(
  videoTime: number,
  segment: PreviewSegment,
): number {
  return videoTime - segment.videoStart + segment.sourceStart;
}

/**
 * Segment under the playhead. Boundaries belong to the block that starts
 * there, and gaps return null. An unsorted list still resolves to the latest
 * matching block.
 */
export function resolveActiveSegment<T extends PreviewSegment>(
  videoTime: number,
  segments: readonly T[],
): T | null {
  if (!Number.isFinite(videoTime)) {
    return null;
  }

  let found: T | null = null;
  for (const segment of segments) {
    if (videoTime < segment.videoStart || videoTime >= segment.videoEnd) {
      continue;
    }
    if (!found || segment.videoStart >= found.videoStart) {
      found = segment;
    }
  }

  return found;
}

/** True when a measured drift is large enough to recommend sections. */
export function shouldWarnDrift(driftPpm: number | null | undefined): boolean {
  return (
    typeof driftPpm === 'number' &&
    Number.isFinite(driftPpm) &&
    Math.abs(driftPpm) >= DRIFT_WARN_PPM
  );
}

export function dbToGain(db: number): number {
  return Number.isFinite(db) ? Math.pow(10, db / 20) : 1;
}

export function clampVolume(value: number): number {
  if (!Number.isFinite(value)) {
    return 0;
  }
  return Math.min(1, Math.max(0, value));
}

/** Duck level from the configured gain, or the documented fallback. */
export function duckVolume(originalGainDb?: number): number {
  if (typeof originalGainDb === 'number' && Number.isFinite(originalGainDb)) {
    return clampVolume(dbToGain(originalGainDb));
  }
  return DUCK_VOLUME;
}

/**
 * Plays the video and the sources in sync.
 *
 * Lifecycle: `attachSources` once per media set, `setPlan` whenever the
 * alignment or the options change, `start`/`stop` with the preview toggle and
 * `dispose` when the page is destroyed.
 */
export class SyncPreview {
  private readonly audios = new Map<string, MediaClock>();
  private plan: PreviewPlan = defaultPreviewPlan();
  private running = false;
  private frameId: number | null = null;

  constructor(
    private readonly video: MediaClock,
    private readonly audioFactory: AudioClockFactory = (url) =>
      new Audio(url) as unknown as MediaClock,
  ) {}

  /** Replaces every audio element; previous ones are paused and dropped. */
  attachSources(sources: readonly PreviewSource[]): void {
    this.stop();
    for (const audio of this.audios.values()) {
      this.safePause(audio);
    }
    this.audios.clear();

    for (const source of sources) {
      const audio = this.audioFactory(source.url);
      audio.muted = false;
      audio.volume = 1;
      this.audios.set(source.path, audio);
    }
  }

  setPlan(plan: PreviewPlan): void {
    this.plan = {
      ...plan,
      segments: [...plan.segments],
    };
    this.applyOriginalAudio();
    this.syncOnce();
  }

  start(): void {
    if (this.running) {
      return;
    }

    this.running = true;
    this.applyOriginalAudio();
    this.syncOnce();
    this.scheduleFrame();
  }

  stop(): void {
    this.running = false;
    if (this.frameId !== null) {
      cancelAnimationFrame(this.frameId);
      this.frameId = null;
    }
    for (const audio of this.audios.values()) {
      this.safePause(audio);
    }
  }

  dispose(): void {
    this.stop();
    this.audios.clear();
  }

  /**
   * One synchronization step. Public so the page can align right after a drag
   * while the preview is paused, and so the specs stay deterministic.
   */
  syncOnce(): void {
    const videoTime = this.video.currentTime;
    if (!Number.isFinite(videoTime)) {
      return;
    }

    this.applyOriginalAudio();

    for (const [path, audio] of this.audios) {
      const target = this.targetFor(path, videoTime);
      if (!target || this.video.paused) {
        this.safePause(audio);
        continue;
      }

      audio.volume = clampVolume(dbToGain(target.gainDb));
      if (
        Math.abs(audio.currentTime - target.time) > RESYNC_THRESHOLD_SECONDS
      ) {
        audio.currentTime = target.time;
      }
      if (audio.paused) {
        this.safePlay(audio);
      }
    }
  }

  private targetFor(
    path: string,
    videoTime: number,
  ): { time: number; gainDb: number } | null {
    const plan = this.plan;

    if (plan.mode === 'replace') {
      const replacePath = plan.sourcePath || this.singlePath();
      if (replacePath && path !== replacePath) {
        return null;
      }

      const time = resolveSourceTime(
        videoTime,
        plan.offsetSeconds,
        plan.sourceStartSeconds,
      );
      if (time < 0) {
        return null;
      }

      const audio = this.audios.get(path);
      if (
        audio &&
        Number.isFinite(audio.duration) &&
        audio.duration > 0 &&
        time >= audio.duration
      ) {
        return null;
      }

      return { time, gainDb: plan.sourceGainDb };
    }

    const segment = resolveActiveSegment(
      videoTime,
      plan.segments.filter((candidate) => candidate.sourcePath === path),
    );
    if (!segment) {
      return null;
    }

    return {
      time: segmentSourceTime(videoTime, segment),
      gainDb: segment.gainDb,
    };
  }

  private singlePath(): string {
    if (this.audios.size !== 1) {
      return '';
    }
    return this.audios.keys().next().value ?? '';
  }

  private applyOriginalAudio(): void {
    const mode = this.plan.originalAudio;
    this.video.muted = mode === 'remove';
    this.video.volume =
      mode === 'duck' ? duckVolume(this.plan.originalGainDb) : 1;
  }

  private scheduleFrame(): void {
    if (!this.running || typeof requestAnimationFrame !== 'function') {
      return;
    }
    this.frameId = requestAnimationFrame(() => {
      this.frameId = null;
      if (!this.running) {
        return;
      }
      this.syncOnce();
      this.scheduleFrame();
    });
  }

  private safePause(audio: MediaClock): void {
    try {
      audio.pause();
    } catch {
      // A detached element cannot pause; nothing to do.
    }
  }

  private safePlay(audio: MediaClock): void {
    try {
      const result = audio.play();
      if (result && typeof result.catch === 'function') {
        result.catch(() => undefined);
      }
    } catch {
      // Autoplay can be rejected; the next frame retries.
    }
  }
}
