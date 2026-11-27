import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  OnInit,
  computed,
  effect,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import {
  Check,
  FolderOpen,
  LucideAngularModule,
  Music,
  Play,
  Plus,
  ShieldCheck,
  Square,
  Trash2,
  TriangleAlert,
  Wand2,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import {
  JobRequest,
  MediaSyncWindow,
  Wails,
} from '../../services/wails';
import {
  fileExtension,
  fileName,
  formatBytes,
  formatCount,
  formatDuration,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import {
  OriginalAudioMode,
  PreviewPlan,
  PreviewSource,
  SyncPreview,
  shouldWarnDrift,
} from './sync-preview';
import {
  SyncTimeline,
  TimelinePeaks,
  TimelineSegmentChange,
} from './timeline';
import {
  MIN_VIEW_SPAN_SECONDS,
  TimelineView,
  clampOffset,
  visibleWindow,
} from './timeline-geometry';

const TOOL_ID = 'tool.video.audio_sync';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;
const PEAKS_DEBOUNCE_MS = 150;
const PEAK_BUCKETS = 900;
const DEFAULT_VIEW_SECONDS = 30;
const DEFAULT_SEGMENT_SECONDS = 5;
const PREVIEW_SPAN_SECONDS = 8;
const MIN_SEGMENT_SECONDS = 0.05;
const HIGH_CONFIDENCE = 0.8;
const MEDIUM_CONFIDENCE = 0.5;
const RESIDUAL_WARN_MS = 5;
const FADE_DEFAULT_MS = 15;
const MIN_GAIN_DB = -60;
const MAX_GAIN_DB = 24;

const VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm', 'avi', 'm4v']);
const AUDIO_EXTENSIONS = new Set([
  'mp3',
  'm4a',
  'wav',
  'aac',
  'flac',
  'ogg',
  'opus',
  'aif',
  'aiff',
  'wma',
]);

const FORMAT_LABELS = {
  mp4: 'MP4',
  mkv: 'MKV',
} as const;

type SyncMode = 'replace' | 'sections';
type DetectState = 'idle' | 'running' | 'done' | 'failed';
type ConfidenceLevel = 'none' | 'high' | 'medium' | 'low';

interface AudioSourceEntry {
  path: string;
  name: string;
  durationSeconds: number;
  hasAudio: boolean;
}

/** Editor row. The request keeps only the six fields the backend accepts. */
interface SegmentRow {
  videoStart: number;
  videoEnd: number;
  sourcePath: string;
  sourceStart: number;
  gainDb: number;
  fadeMs: number;
  confidence: number | null;
  detectMessage: string;
}

interface SegmentIssue {
  index: number;
  message: string;
}

type VideoAudioSyncOptions = {
  mode: SyncMode;
  originalAudio: OriginalAudioMode;
  originalGainDb: number;
  sourceGainDb: number;
  audioBitrateKbps: number;
  normalize: boolean;
  frameSnap: boolean;
};

function defaultOptions(): VideoAudioSyncOptions {
  return {
    mode: 'replace',
    originalAudio: 'remove',
    originalGainDb: -18,
    sourceGainDb: 0,
    audioBitrateKbps: 256,
    normalize: false,
    frameSnap: true,
  };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<VideoAudioSyncOptions> {
  const result: Partial<VideoAudioSyncOptions> = {};

  const mode = stored['mode'];
  if (mode === 'replace' || mode === 'sections') {
    result.mode = mode;
  }

  const originalAudio = stored['originalAudio'];
  if (
    originalAudio === 'remove' ||
    originalAudio === 'keep' ||
    originalAudio === 'duck'
  ) {
    result.originalAudio = originalAudio;
  }

  const number = (key: string): number | null => {
    const value = stored[key];
    return typeof value === 'number' && Number.isFinite(value)
      ? value
      : null;
  };

  const originalGainDb = number('originalGainDb');
  if (originalGainDb !== null) {
    result.originalGainDb = Math.min(0, Math.max(MIN_GAIN_DB, originalGainDb));
  }
  const sourceGainDb = number('sourceGainDb');
  if (sourceGainDb !== null) {
    result.sourceGainDb = Math.min(
      MAX_GAIN_DB,
      Math.max(MIN_GAIN_DB, sourceGainDb),
    );
  }

  const bitrate = stored['audioBitrateKbps'];
  if (
    typeof bitrate === 'number' &&
    [128, 192, 256, 320].includes(bitrate)
  ) {
    result.audioBitrateKbps = bitrate;
  }

  if (typeof stored['normalize'] === 'boolean') {
    result.normalize = stored['normalize'];
  }
  if (typeof stored['frameSnap'] === 'boolean') {
    result.frameSnap = stored['frameSnap'];
  }

  return result;
}

function roundMs(value: number): number {
  return Number(value.toFixed(3));
}

function clamp(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) {
    return min;
  }
  return Math.min(Math.max(value, min), max);
}

function formatSignedMs(value: number): string {
  const rounded = Math.round(value);
  return `${rounded > 0 ? '+' : ''}${rounded} ms`;
}

function formatSignedNumber(value: number): string {
  const rounded = Math.round(value);
  return `${rounded > 0 ? '+' : ''}${rounded}`;
}

function numberLabel(value: number, decimals = 3): string {
  return String(Number(value.toFixed(decimals)));
}

/**
 * Audio-in-video sync editor.
 *
 * One page, two modes: a single measured offset (replace) and per-span blocks
 * (sections). The timeline is the hero: both waveforms, the source drawn where
 * it would play, drag/nudge/snap, detect with head/middle/tail residuals, then
 * a live preview and an 8 s rendered preview before the export.
 *
 * The request never sends `outputPath`; auto naming belongs to the backend.
 */
@Component({
  selector: 'app-video-audio-sync',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
    SyncTimeline,
  ],
  templateUrl: './video-audio-sync.html',
  styleUrl: './video-audio-sync.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class VideoAudioSync implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    fileDialog: 'single',
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.canPlan(),
    canRun: () => this.canRun(),
    alwaysRefreshPlanBeforeRun: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    afterPathsChanged: () => this.applyVideoPaths(),
    onRunAccepted: () => this.settings.save(this.currentOptions()),
    onRunAgainAdopted: (request) => this.adoptRequest(request),
    noticeText: (rejected) =>
      rejected.length > 0
        ? {
            tone: 'warning',
            text: this.i18n.t('videoAudioSync.intake.rejectedVideo', {
              names: rejected.map((path) => fileName(path)).join(', '),
            }),
          }
        : null,
    messages: {
      start: 'videoAudioSync.error.start',
      planFailed: 'videoAudioSync.error.plan',
      waiting: 'videoAudioSync.status.waiting',
      inspectFailed: 'videoAudioSync.error.inspect',
      statusMissing: 'videoAudioSync.error.status',
      cancelFailed: 'videoAudioSync.error.cancel',
      openFileFailed: 'videoAudioSync.error.openFile',
      revealFailed: 'videoAudioSync.error.openFolder',
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly playIcon = Play;
  readonly stopIcon = Square;
  readonly detectIcon = Wand2;
  readonly addIcon = Plus;
  readonly musicIcon = Music;
  readonly trashIcon = Trash2;
  readonly checkIcon = Check;

  readonly audioBitrates = [128, 192, 256, 320] as const;
  readonly originalAudioModes: OriginalAudioMode[] = ['remove', 'keep', 'duck'];

  /* ---- Shared run pipeline -------------------------------------------- */

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly outputDir = this.job.outputDir;
  readonly plan = this.job.plan;
  readonly planLoading = this.job.planLoading;
  readonly jobResult = this.job.jobResult;
  readonly outputInfos = this.job.outputInfos;
  readonly isSubmitting = this.job.isSubmitting;
  readonly isPolling = this.job.isPolling;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;
  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  /* ---- Media ---------------------------------------------------------- */

  readonly videoPath = computed(() => this.job.selectedPaths()[0] ?? '');
  readonly audioSources = signal<AudioSourceEntry[]>([]);
  readonly mediaError = signal('');
  readonly sourceNotice = signal('');
  readonly probedDuration = signal(0);
  readonly probedFrameRate = signal(0);
  readonly videoHasAudio = signal(true);

  /* ---- Editor state --------------------------------------------------- */

  readonly mode = signal<SyncMode>('replace');
  readonly offsetSeconds = signal(0);
  readonly offsetDraft = signal('0');
  readonly sourceStartSeconds = signal(0);
  readonly sourceStartDraft = signal('0');
  readonly frameSnap = signal(true);
  readonly view = signal<TimelineView>({
    startSeconds: 0,
    spanSeconds: DEFAULT_VIEW_SECONDS,
    widthPx: 900,
  });
  readonly currentTime = signal(0);
  readonly activeSegmentIndex = signal(0);
  readonly segments = signal<SegmentRow[]>([]);
  readonly segmentBusy = signal<number | null>(null);

  readonly referencePeaks = signal<TimelinePeaks | null>(null);
  readonly sourcePeaks = signal<TimelinePeaks | null>(null);
  readonly peaksLoading = signal(false);
  readonly peaksMessage = signal('');

  /* ---- Detection ------------------------------------------------------ */

  readonly detectState = signal<DetectState>('idle');
  readonly detectMessage = signal('');
  readonly detectConfidence = signal(0);
  readonly detectWindows = signal<MediaSyncWindow[]>([]);
  readonly detectDriftPpm = signal<number | null>(null);
  readonly detectNotes = signal<string[]>([]);
  readonly earChecked = signal(false);

  /* ---- Output options ------------------------------------------------- */

  readonly originalAudio = signal<OriginalAudioMode>('remove');
  readonly originalGainDb = signal(-18);
  readonly sourceGainDb = signal(0);
  readonly audioBitrateKbps = signal(256);
  readonly normalize = signal(false);

  /* ---- Preview -------------------------------------------------------- */

  readonly liveVideoUrl = signal<string | null>(null);
  readonly liveSources = signal<PreviewSource[]>([]);
  readonly liveReady = signal(false);
  readonly liveActive = signal(false);
  readonly liveMessage = signal('');
  readonly renderPreviewUrl = signal<string | null>(null);
  readonly renderLoading = signal(false);
  readonly renderMessage = signal('');

  private readonly livePreview =
    viewChild<ElementRef<HTMLVideoElement>>('livePreview');

  private preview: SyncPreview | null = null;

  /* ---- Derived -------------------------------------------------------- */

  readonly durationSeconds = computed(() => {
    const planned = this.plan()?.effectiveOptions?.['durationSeconds'];
    if (typeof planned === 'number' && planned > 0) {
      return planned;
    }
    return this.probedDuration();
  });

  readonly frameRate = computed(() => {
    const planned = this.plan()?.effectiveOptions?.['frameRate'];
    if (typeof planned === 'number' && planned > 0) {
      return planned;
    }
    return this.probedFrameRate();
  });

  readonly container = computed(() => {
    const planned = this.plan()?.effectiveOptions?.['container'];
    return typeof planned === 'string' ? planned.toLowerCase() : '';
  });

  readonly containerLabel = computed(
    () =>
      FORMAT_LABELS[this.container() as keyof typeof FORMAT_LABELS] ??
      this.i18n.t('videoAudioSync.output.containerUnknown'),
  );

  readonly planWarnings = computed(() => this.plan()?.warnings ?? []);

  readonly containerWarnings = computed(() =>
    this.container() && this.container() !== 'mp4' ? this.planWarnings() : [],
  );

  readonly activeSourcePath = computed(() =>
    this.mode() === 'replace' ? (this.audioSources()[0]?.path ?? '') : '',
  );

  readonly laneRow = computed<SegmentRow | null>(() => {
    if (this.mode() !== 'sections') {
      return null;
    }
    const rows = this.segments();
    if (rows.length === 0) {
      return null;
    }
    const index = clamp(this.activeSegmentIndex(), 0, rows.length - 1);
    return rows[index] ?? null;
  });

  readonly laneSourcePath = computed(
    () =>
      this.laneRow()?.sourcePath ||
      this.audioSources()[0]?.path ||
      '',
  );

  readonly laneSource = computed(() => {
    const path = this.laneSourcePath();
    return this.audioSources().find((source) => source.path === path) ?? null;
  });

  /** Where the displayed source's t = 0 sits on the video timeline. */
  readonly laneShift = computed(() => {
    const row = this.laneRow();
    return row ? roundMs(row.videoStart - row.sourceStart) : this.offsetSeconds();
  });

  readonly offsetMs = computed(() => Math.round(this.offsetSeconds() * 1000));

  readonly offsetFrame = computed(() => {
    const rate = this.frameRate();
    return rate > 0 ? Math.round(this.offsetSeconds() * rate) : 0;
  });

  readonly offsetSecondsLabel = computed(
    () => `${this.offsetSeconds().toFixed(3)}`,
  );

  readonly frameCountLabel = computed(() =>
    formatCount(
      Math.abs(this.offsetFrame()),
      this.i18n.t('videoAudioSync.offset.frameOne'),
      this.i18n.t('videoAudioSync.offset.frameMany'),
    ),
  );

  readonly frameStep = computed(() => {
    const rate = this.frameRate();
    return rate > 0 ? 1 / rate : 0.04;
  });

  readonly confidenceLevel = computed<ConfidenceLevel>(() => {
    if (this.detectState() !== 'done') {
      return 'none';
    }
    const confidence = this.detectConfidence();
    if (confidence >= HIGH_CONFIDENCE) {
      return 'high';
    }
    if (confidence >= MEDIUM_CONFIDENCE) {
      return 'medium';
    }
    return 'low';
  });

  readonly confidencePercent = computed(() =>
    Math.round(this.detectConfidence() * 100),
  );

  readonly confidenceLabel = computed(() => {
    switch (this.confidenceLevel()) {
      case 'high':
        return this.i18n.t('videoAudioSync.confidence.high');
      case 'medium':
        return this.i18n.t('videoAudioSync.confidence.medium');
      case 'low':
        return this.i18n.t('videoAudioSync.confidence.low');
      default:
        return this.i18n.t('videoAudioSync.confidence.none');
    }
  });

  readonly residuals = computed(() =>
    this.detectWindows().map((window) => ({
      label: this.i18n.tOr(
        `videoAudioSync.residual.${window.label}`,
        window.label,
      ),
      text: formatSignedMs(window.residualMs),
      warn: Math.abs(window.residualMs) > RESIDUAL_WARN_MS,
    })),
  );

  readonly driftPpm = computed(() => {
    const value = this.detectDriftPpm();
    return shouldWarnDrift(value) ? (value as number) : null;
  });

  readonly driftLine = computed(() => {
    const value = this.driftPpm();
    if (value === null) {
      return '';
    }
    return this.i18n.t('videoAudioSync.drift.line', {
      ppm: formatSignedNumber(value),
    });
  });

  readonly earCheckRequired = computed(() => {
    if (this.mode() === 'replace') {
      return (
        this.detectState() === 'done' &&
        this.detectConfidence() < MEDIUM_CONFIDENCE
      );
    }
    return this.segments().some(
      (row) => row.confidence !== null && row.confidence < MEDIUM_CONFIDENCE,
    );
  });

  readonly segmentIssues = computed<SegmentIssue[]>(() => {
    const rows = this.segments();
    const duration = this.durationSeconds();
    const issues: SegmentIssue[] = [];

    rows.forEach((row, index) => {
      if (!(row.videoEnd > row.videoStart)) {
        issues.push({
          index,
          message: this.i18n.t('videoAudioSync.sections.errorEnd'),
        });
      }
      if (
        row.videoStart < 0 ||
        (duration > 0 && row.videoEnd > duration + 0.000001)
      ) {
        issues.push({
          index,
          message: this.i18n.t('videoAudioSync.sections.errorRange'),
        });
      }
      if (!row.sourcePath) {
        issues.push({
          index,
          message: this.i18n.t('videoAudioSync.sections.errorSource'),
        });
      } else if (
        !this.audioSources().some((source) => source.path === row.sourcePath)
      ) {
        issues.push({
          index,
          message: this.i18n.t('videoAudioSync.sections.errorSourceMissing'),
        });
      }
    });

    const order = rows
      .map((row, index) => ({ row, index }))
      .filter((entry) => entry.row.videoEnd > entry.row.videoStart)
      .sort((left, right) => left.row.videoStart - right.row.videoStart);

    for (let position = 1; position < order.length; position += 1) {
      const previous = order[position - 1];
      const current = order[position];
      if (current.row.videoStart < previous.row.videoEnd - 0.000001) {
        issues.push({
          index: current.index,
          message: this.i18n.t('videoAudioSync.sections.errorOverlap'),
        });
      }
    }

    return issues;
  });

  readonly segmentsValid = computed(
    () => this.segments().length > 0 && this.segmentIssues().length === 0,
  );

  readonly canDetect = computed(
    () =>
      this.mode() === 'replace' &&
      this.videoPath().length > 0 &&
      this.activeSourcePath().length > 0 &&
      this.detectState() !== 'running',
  );

  readonly canPlan = computed(() => {
    if (!this.videoPath()) {
      return false;
    }

    if (this.mode() === 'replace') {
      const source = this.audioSources()[0];
      return !!source && source.hasAudio;
    }

    if (!this.segmentsValid()) {
      return false;
    }

    return this.segments().every(
      (row) =>
        this.audioSources().find((source) => source.path === row.sourcePath)
          ?.hasAudio !== false,
    );
  });

  readonly canRun = computed(
    () =>
      this.canPlan() &&
      (!this.earCheckRequired() || this.earChecked()) &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly canRenderPreview = computed(() => this.canPlan());

  readonly canLivePreview = computed(
    () =>
      this.canPlan() &&
      this.liveReady() &&
      !!this.liveVideoUrl() &&
      this.liveSources().length > 0,
  );

  readonly primaryLabel = computed(() =>
    this.isSubmitting() || this.isPolling()
      ? this.i18n.t('videoAudioSync.action.exporting')
      : this.i18n.t('videoAudioSync.action.export'),
  );

  readonly liveLabel = computed(() =>
    this.liveActive()
      ? this.i18n.t('videoAudioSync.preview.stop')
      : this.i18n.t('videoAudioSync.preview.live'),
  );

  readonly renderLabel = computed(() =>
    this.renderLoading()
      ? this.i18n.t('videoAudioSync.preview.rendering')
      : this.i18n.t('videoAudioSync.preview.render'),
  );

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('videoAudioSync.output.destinationEach'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly actionHelper = computed(() => {
    if (!this.videoPath()) {
      return this.i18n.t('videoAudioSync.helper.needVideo');
    }
    if (this.mode() === 'replace' && !this.activeSourcePath()) {
      return this.i18n.t('videoAudioSync.helper.needSource');
    }
    if (this.mode() === 'sections' && this.segments().length === 0) {
      return this.i18n.t('videoAudioSync.helper.needSections');
    }
    const issue = this.segmentIssues()[0];
    if (issue) {
      return issue.message;
    }
    if (this.earCheckRequired() && !this.earChecked()) {
      return this.i18n.t('videoAudioSync.helper.needEarCheck');
    }
    return '';
  });

  readonly audioSourceCountLabel = computed(() =>
    formatCount(
      this.audioSources().length,
      this.i18n.t('videoAudioSync.intake.sourceCountOne'),
      this.i18n.t('videoAudioSync.intake.sourceCountMany', {
        count: this.audioSources().length,
      }),
    ),
  );

  private lastVideoPath = '';
  private peaksTimer: ReturnType<typeof setTimeout> | null = null;
  private peaksToken = 0;
  private liveToken = 0;
  private liveSignature = '';

  constructor() {
    // The live preview follows every alignment and option change immediately.
    effect(() => {
      const plan = this.previewPlan();
      if (this.preview) {
        this.preview.setPlan(plan);
      }
    });
  }

  ngOnInit(): void {
    this.restoreOptions();
    this.job.takePendingDrop('/video-audio-sync');
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.clearPeaksTimer();
    this.stopLive();
    this.preview?.dispose();
    this.preview = null;
    this.job.dispose();
  }

  /* ---- Intake --------------------------------------------------------- */

  onVideoPaths(paths: string[]): void {
    const accepted = (Array.isArray(paths) ? paths : [])
      .map((path) => path.trim())
      .filter((path) => path.length > 0)
      .filter((path) =>
        VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
      );
    if (accepted.length === 0) {
      this.sourceNotice.set('');
      return;
    }

    this.job.replacePaths([accepted[0]]);
  }

  async chooseVideo(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    this.onVideoPaths(paths);
  }

  removeVideo(path: string): void {
    this.job.removeFile(path);
  }

  async chooseAudioSources(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    this.onAudioPaths(paths);
  }

  onAudioPaths(paths: string[]): void {
    const incoming = (Array.isArray(paths) ? paths : [])
      .map((path) => path.trim())
      .filter((path) => path.length > 0);
    if (incoming.length === 0) {
      return;
    }

    const rejected: string[] = [];
    const accepted: string[] = [];
    for (const path of incoming) {
      if (!AUDIO_EXTENSIONS.has(fileExtension(path).toLowerCase())) {
        rejected.push(path);
        continue;
      }
      accepted.push(path);
    }

    this.sourceNotice.set(
      rejected.length > 0
        ? this.i18n.t('videoAudioSync.intake.rejectedSources', {
            names: rejected.map((path) => fileName(path)).join(', '),
          })
        : '',
    );
    if (accepted.length === 0) {
      return;
    }

    const existing = this.mode() === 'replace' ? [] : this.audioSources();
    const known = new Set(existing.map((source) => source.path));
    const added: AudioSourceEntry[] = [];
    for (const path of accepted) {
      if (known.has(path)) {
        continue;
      }
      known.add(path);
      added.push({
        path,
        name: fileName(path),
        durationSeconds: 0,
        hasAudio: true,
      });
    }
    if (added.length === 0) {
      return;
    }

    this.audioSources.set([...existing, ...added]);
    this.earChecked.set(false);
    void this.probeSources(added.map((source) => source.path));
    this.afterSourcesChanged();
  }

  removeAudioSource(path: string): void {
    const next = this.audioSources().filter((source) => source.path !== path);
    if (next.length === this.audioSources().length) {
      return;
    }
    this.audioSources.set(next);
    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  isSourceUsed(path: string): boolean {
    if (this.mode() === 'replace') {
      return path === this.activeSourcePath();
    }
    return this.segments().some((row) => row.sourcePath === path);
  }

  sourceMeta(source: AudioSourceEntry): string {
    if (!source.hasAudio) {
      return this.i18n.t('videoAudioSync.intake.sourceNoAudio');
    }
    return source.durationSeconds > 0
      ? formatDuration(source.durationSeconds)
      : this.i18n.t('videoAudioSync.intake.sourceReading');
  }

  /* ---- Mode ----------------------------------------------------------- */

  setMode(mode: SyncMode): void {
    if (mode === this.mode()) {
      return;
    }
    this.mode.set(mode);
    this.earChecked.set(false);
    this.activeSegmentIndex.set(0);
    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  switchToSections(): void {
    this.setMode('sections');
  }

  /* ---- Detection ------------------------------------------------------ */

  async detect(): Promise<void> {
    if (!this.canDetect()) {
      return;
    }

    this.detectState.set('running');
    this.detectMessage.set('');
    this.detectNotes.set([]);

    const response = await this.wailsService
      .detectMediaSync({
        referencePath: this.videoPath(),
        sourcePath: this.activeSourcePath(),
        maxOffsetSeconds: 0,
        windowSeconds: 10,
      })
      .catch(() => null);

    if (!response || !response.success) {
      this.detectState.set('failed');
      this.detectMessage.set(
        response?.message && response.message.trim()
          ? response.message
          : this.i18n.t('videoAudioSync.detect.failed'),
      );
      return;
    }

    this.detectState.set('done');
    this.detectConfidence.set(clamp(response.confidence, 0, 1));
    this.detectWindows.set(response.windows);
    this.detectDriftPpm.set(
      typeof response.driftPpm === 'number' ? response.driftPpm : null,
    );
    this.detectNotes.set(response.notes);
    this.earChecked.set(false);
    this.setOffsetSeconds(response.offsetSeconds);
  }

  async detectSegment(index: number): Promise<void> {
    const row = this.segments()[index];
    if (!row || !row.sourcePath || this.segmentBusy() !== null) {
      return;
    }

    this.segmentBusy.set(index);
    this.updateSegment(index, { detectMessage: '' });

    const response = await this.wailsService
      .detectMediaSync({
        referencePath: this.videoPath(),
        sourcePath: row.sourcePath,
        maxOffsetSeconds: 0,
        windowSeconds: 10,
      })
      .catch(() => null);

    this.segmentBusy.set(null);

    if (!response || !response.success) {
      this.updateSegment(index, {
        detectMessage:
          response?.message && response.message.trim()
            ? response.message
            : this.i18n.t('videoAudioSync.detect.failed'),
      });
      return;
    }

    this.earChecked.set(false);
    this.updateSegment(index, {
      sourceStart: roundMs(
        Math.max(0, row.videoStart - response.offsetSeconds),
      ),
      confidence: clamp(response.confidence, 0, 1),
      detectMessage: '',
    });
    this.activeSegmentIndex.set(index);
    this.schedulePeaks();
    this.schedulePlan();
  }

  /* ---- Manual alignment ----------------------------------------------- */

  onOffsetInput(event: Event): void {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    this.offsetDraft.set(raw);
    const value = Number(raw);
    if (raw.trim() === '' || !Number.isFinite(value)) {
      return;
    }
    this.applyOffset(value / 1000, false);
  }

  onOffsetBlur(): void {
    this.offsetDraft.set(String(this.offsetMs()));
  }

  nudgeOffset(seconds: number): void {
    this.applyOffset(this.offsetSeconds() + seconds, true);
  }

  onFrameSnapChange(event: Event): void {
    this.frameSnap.set(
      (event.target as HTMLInputElement | null)?.checked ?? true,
    );
  }

  onSourceStartInput(event: Event): void {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    this.sourceStartDraft.set(raw);
    const value = Number(raw);
    if (raw.trim() === '' || !Number.isFinite(value)) {
      return;
    }
    this.setSourceStartSeconds(value);
  }

  onSourceStartBlur(): void {
    this.sourceStartDraft.set(this.sourceStartSeconds().toFixed(3));
  }

  onTimelineOffset(shift: number): void {
    if (this.mode() === 'replace') {
      this.applyOffset(shift, true);
      return;
    }

    const index = this.activeSegmentIndex();
    const row = this.segments()[index];
    if (!row) {
      return;
    }
    this.updateSegment(index, {
      sourceStart: roundMs(Math.max(0, row.videoStart - shift)),
    });
    this.schedulePeaks();
    this.schedulePlan();
  }

  onTimelineSeek(time: number): void {
    this.currentTime.set(clamp(time, 0, this.durationSeconds() || time));
    const video = this.livePreview()?.nativeElement;
    if (video) {
      try {
        video.currentTime = this.currentTime();
      } catch {
        // Metadata not ready yet; the next frame retries.
      }
    }
    this.preview?.syncOnce();
  }

  onViewChange(view: TimelineView): void {
    const current = this.view();
    if (
      current.startSeconds === view.startSeconds &&
      current.spanSeconds === view.spanSeconds &&
      current.widthPx === view.widthPx
    ) {
      return;
    }
    this.view.set({
      startSeconds: view.startSeconds,
      spanSeconds: Math.max(MIN_VIEW_SPAN_SECONDS, view.spanSeconds),
      widthPx: view.widthPx,
    });
    this.schedulePeaks();
  }

  /* ---- Sections ------------------------------------------------------- */

  setActiveSegment(index: number): void {
    if (index === this.activeSegmentIndex()) {
      return;
    }
    this.activeSegmentIndex.set(index);
    this.schedulePeaks();
  }

  addSegmentAtPlayhead(): void {
    const duration = this.durationSeconds();
    if (duration <= 0 || this.audioSources().length === 0) {
      return;
    }

    const start = clamp(
      this.currentTime(),
      0,
      Math.max(0, duration - MIN_SEGMENT_SECONDS),
    );
    let end = Math.min(duration, start + DEFAULT_SEGMENT_SECONDS);
    if (end <= start) {
      end = Math.min(duration, start + MIN_SEGMENT_SECONDS * 2);
    }
    if (end <= start) {
      return;
    }

    const row: SegmentRow = {
      videoStart: roundMs(start),
      videoEnd: roundMs(end),
      sourcePath: this.laneSourcePath() || this.audioSources()[0]?.path || '',
      sourceStart: 0,
      gainDb: this.sourceGainDb(),
      fadeMs: FADE_DEFAULT_MS,
      confidence: null,
      detectMessage: '',
    };

    this.segments.update((rows) => [...rows, row]);
    this.activeSegmentIndex.set(this.segments().length - 1);
    this.earChecked.set(false);
    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  removeSegment(index: number): void {
    this.segments.update((rows) =>
      rows.filter((_row, position) => position !== index),
    );
    this.activeSegmentIndex.set(
      clamp(this.activeSegmentIndex(), 0, Math.max(0, this.segments().length - 1)),
    );
    this.earChecked.set(false);
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  onSegmentNumberInput(
    index: number,
    field: 'videoStart' | 'videoEnd' | 'sourceStart' | 'gainDb' | 'fadeMs',
    event: Event,
  ): void {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    const value = Number(raw);
    if (raw.trim() === '' || !Number.isFinite(value)) {
      return;
    }

    const row = this.segments()[index];
    if (!row) {
      return;
    }

    const patch: Partial<SegmentRow> = {};
    switch (field) {
      case 'videoStart':
      case 'videoEnd':
        patch[field] = roundMs(
          clamp(value, 0, this.durationSeconds() || Number.POSITIVE_INFINITY),
        );
        break;
      case 'sourceStart':
        patch.sourceStart = roundMs(Math.max(0, value));
        break;
      case 'gainDb':
        patch.gainDb = clamp(value, MIN_GAIN_DB, MAX_GAIN_DB);
        break;
      case 'fadeMs':
        patch.fadeMs = clamp(
          value,
          0,
          Math.max(0, (row.videoEnd - row.videoStart) * 500),
        );
        break;
    }

    this.updateSegment(index, patch);
    this.earChecked.set(false);
    this.schedulePeaks();
    this.schedulePlan();
  }

  onSegmentSourceChange(index: number, event: Event): void {
    const path = (event.target as HTMLSelectElement | null)?.value ?? '';
    this.updateSegment(index, {
      sourcePath: path,
      confidence: null,
      detectMessage: '',
    });
    this.earChecked.set(false);
    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  onSegmentEdgeChange(change: TimelineSegmentChange): void {
    if (change.videoStart !== undefined) {
      this.updateSegment(change.index, { videoStart: change.videoStart });
    }
    if (change.videoEnd !== undefined) {
      this.updateSegment(change.index, { videoEnd: change.videoEnd });
    }
    this.schedulePeaks();
    this.schedulePlan();
  }

  segmentIssueFor(index: number): string {
    return (
      this.segmentIssues().find((issue) => issue.index === index)?.message ?? ''
    );
  }

  segmentConfidenceLabel(row: SegmentRow): string {
    return row.confidence === null
      ? this.i18n.t('videoAudioSync.sections.notMeasured')
      : `${Math.round(row.confidence * 100)}%`;
  }

  segmentConfidenceTone(
    row: SegmentRow,
  ): 'high' | 'medium' | 'low' | 'none' {
    if (row.confidence === null) {
      return 'none';
    }
    if (row.confidence >= HIGH_CONFIDENCE) {
      return 'high';
    }
    if (row.confidence >= MEDIUM_CONFIDENCE) {
      return 'medium';
    }
    return 'low';
  }

  segmentSpanLabel(row: SegmentRow): string {
    return `${formatDuration(row.videoStart)} – ${formatDuration(row.videoEnd)}`;
  }

  /* ---- Output options ------------------------------------------------- */

  setOriginalAudio(mode: OriginalAudioMode): void {
    if (mode === this.originalAudio()) {
      return;
    }
    this.originalAudio.set(mode);
    this.schedulePlan();
    this.syncLivePlan();
  }

  onOriginalGainInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return;
    }
    this.originalGainDb.set(clamp(value, MIN_GAIN_DB, 0));
    this.schedulePlan();
    this.syncLivePlan();
  }

  onSourceGainInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return;
    }
    this.sourceGainDb.set(clamp(value, MIN_GAIN_DB, MAX_GAIN_DB));
    this.schedulePlan();
    this.syncLivePlan();
  }

  onBitrateChange(event: Event): void {
    const value = Number((event.target as HTMLSelectElement | null)?.value ?? '');
    if (![128, 192, 256, 320].includes(value)) {
      return;
    }
    this.audioBitrateKbps.set(value);
    this.schedulePlan();
  }

  onNormalizeChange(event: Event): void {
    this.normalize.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
    this.schedulePlan();
  }

  onEarCheckChange(event: Event): void {
    this.earChecked.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  /* ---- Preview -------------------------------------------------------- */

  toggleLive(): void {
    if (this.liveActive()) {
      this.stopLive();
      return;
    }
    this.startLive();
  }

  startLive(): void {
    if (!this.canLivePreview()) {
      this.liveMessage.set(
        this.i18n.t('videoAudioSync.preview.liveUnavailable'),
      );
      return;
    }

    const video = this.livePreview()?.nativeElement;
    if (!video) {
      return;
    }

    // The element can be re-created when the media URL changes, so the
    // controller is rebuilt for the element the page currently owns.
    this.preview?.dispose();
    this.preview = new SyncPreview(video);
    this.preview.attachSources(this.liveSources());
    this.preview.setPlan(this.previewPlan());
    this.liveMessage.set('');
    this.liveActive.set(true);

    try {
      video.currentTime = this.currentTime();
      const result = video.play();
      if (result && typeof result.catch === 'function') {
        result.catch(() => this.stopLive());
      }
    } catch {
      this.stopLive();
      this.liveMessage.set(
        this.i18n.t('videoAudioSync.preview.liveUnavailable'),
      );
      return;
    }

    this.preview.start();
  }

  stopLive(): void {
    this.preview?.stop();
    const video = this.livePreview()?.nativeElement;
    if (video) {
      try {
        video.pause();
      } catch {
        // Detached element; nothing to pause.
      }
    }
    this.liveActive.set(false);
  }

  onLiveTimeUpdate(event: Event): void {
    const video = event.target as HTMLVideoElement | null;
    const time = video?.currentTime ?? Number.NaN;
    if (!Number.isFinite(time) || !this.liveActive()) {
      return;
    }
    this.currentTime.set(time);
  }

  onLiveEnded(): void {
    this.stopLive();
  }

  async renderPreview(): Promise<void> {
    if (!this.canRenderPreview() || this.renderLoading()) {
      return;
    }

    this.renderLoading.set(true);
    this.renderMessage.set('');
    this.renderPreviewUrl.set(null);

    const duration = this.durationSeconds();
    const span =
      duration > 0
        ? Math.min(PREVIEW_SPAN_SECONDS, duration)
        : PREVIEW_SPAN_SECONDS;
    const start = clamp(
      this.currentTime(),
      0,
      Math.max(0, duration - span),
    );
    const mode = this.mode();

    const response = await this.wailsService
      .renderSyncPreview({
        videoPath: this.videoPath(),
        startSeconds: start,
        spanSeconds: span,
        mode,
        sourcePath: mode === 'replace' ? this.activeSourcePath() : '',
        offsetSeconds: this.offsetSeconds(),
        sourceStartSeconds: this.sourceStartSeconds(),
        originalAudio: this.originalAudio(),
        originalGainDb: this.originalGainDb(),
        sourceGainDb: this.sourceGainDb(),
        segments:
          mode === 'sections'
            ? this.segments().map((row) => ({
                videoStart: row.videoStart,
                videoEnd: row.videoEnd,
                sourcePath: row.sourcePath,
                sourceStart: row.sourceStart,
                gainDb: row.gainDb,
                fadeMs: row.fadeMs,
              }))
            : [],
        audioBitrateKbps: this.audioBitrateKbps(),
        durationSeconds: duration,
      })
      .catch(() => null);

    this.renderLoading.set(false);

    if (!response || !response.success) {
      this.renderMessage.set(
        response?.message && response.message.trim()
          ? response.message
          : this.i18n.t('videoAudioSync.preview.renderFailed'),
      );
      return;
    }

    const url = this.preferredMediaUrl(
      response.url ?? '',
      response.fallbackUrl,
    );
    if (!url) {
      this.renderMessage.set(
        this.i18n.t('videoAudioSync.preview.renderFailed'),
      );
      return;
    }

    this.renderPreviewUrl.set(url);
  }

  /* ---- Run ------------------------------------------------------------ */

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  useOriginalFolders(): void {
    if (!this.outputDir()) {
      return;
    }
    this.outputDir.set('');
    this.schedulePlan();
  }

  async run(): Promise<void> {
    await this.job.run();
  }

  async cancel(): Promise<void> {
    await this.job.cancel();
  }

  async onOpen(path: string): Promise<void> {
    await this.job.openPath(path);
  }

  async onReveal(path: string): Promise<void> {
    await this.job.revealPath(path);
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  reset(): void {
    this.clearPeaksTimer();
    this.stopLive();
    this.renderPreviewUrl.set(null);
    this.renderMessage.set('');
    this.job.reset();
    this.lastVideoPath = '';
    this.resetMediaSession();
    this.audioSources.set([]);
    this.sourceNotice.set('');
    this.mediaError.set('');
    this.liveSignature = '';
    this.liveVideoUrl.set(null);
    this.liveSources.set([]);
    this.liveReady.set(false);
    this.liveMessage.set('');
    this.restoreOptions();
  }

  /* ---- Formatting helpers used by the template ------------------------ */

  formatNumber(value: number, decimals = 3): string {
    return numberLabel(value, decimals);
  }

  formatClock(seconds: number): string {
    if (!Number.isFinite(seconds) || seconds < 0) {
      return '0:00';
    }
    const total = Math.floor(seconds);
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor((total % 3600) / 60);
    const rest = total % 60;
    return hours > 0
      ? `${hours}:${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`
      : `${minutes}:${String(rest).padStart(2, '0')}`;
  }

  originalOptionLabel(mode: OriginalAudioMode): string {
    return this.i18n.tOr(
      `videoAudioSync.output.original_${mode}`,
      mode,
    );
  }

  sourceMissing(row: SegmentRow): boolean {
    return !this.audioSources().some(
      (source) => source.path === row.sourcePath,
    );
  }

  /* ---- Internals ------------------------------------------------------ */

  private currentOptions(): VideoAudioSyncOptions {
    return {
      mode: this.mode(),
      originalAudio: this.originalAudio(),
      originalGainDb: this.originalGainDb(),
      sourceGainDb: this.sourceGainDb(),
      audioBitrateKbps: this.audioBitrateKbps(),
      normalize: this.normalize(),
      frameSnap: this.frameSnap(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.mode.set(options.mode);
    this.originalAudio.set(options.originalAudio);
    this.originalGainDb.set(options.originalGainDb);
    this.sourceGainDb.set(options.sourceGainDb);
    this.audioBitrateKbps.set(options.audioBitrateKbps);
    this.normalize.set(options.normalize);
    this.frameSnap.set(options.frameSnap);
  }

  private adoptRequest(request: JobRequest): void {
    // The adopted request carries the video it was planned for; reload the
    // media when it differs from what the editor currently shows.
    this.applyVideoPaths();

    const mode = request.options['mode'];
    if (mode === 'replace' || mode === 'sections') {
      this.mode.set(mode);
    }

    const originalAudio = request.options['originalAudio'];
    if (
      originalAudio === 'remove' ||
      originalAudio === 'keep' ||
      originalAudio === 'duck'
    ) {
      this.originalAudio.set(originalAudio);
    }

    const number = (key: string): number | null => {
      const value = request.options[key];
      return typeof value === 'number' && Number.isFinite(value)
        ? value
        : null;
    };

    const originalGain = number('originalGainDb');
    if (originalGain !== null) {
      this.originalGainDb.set(originalGain);
    }
    const sourceGain = number('sourceGainDb');
    if (sourceGain !== null) {
      this.sourceGainDb.set(sourceGain);
    }
    const bitrate = number('audioBitrateKbps');
    if (bitrate !== null && [128, 192, 256, 320].includes(bitrate)) {
      this.audioBitrateKbps.set(bitrate);
    }
    if (typeof request.options['normalize'] === 'boolean') {
      this.normalize.set(request.options['normalize']);
    }

    if (mode === 'sections') {
      const raw = request.options['segments'];
      const rows: SegmentRow[] = Array.isArray(raw)
        ? (raw as Array<Record<string, unknown>>).map((item) => ({
            videoStart: Number(item['videoStart'] ?? 0),
            videoEnd: Number(item['videoEnd'] ?? 0),
            sourcePath: String(item['sourcePath'] ?? ''),
            sourceStart: Number(item['sourceStart'] ?? 0),
            gainDb: Number(item['gainDb'] ?? 0),
            fadeMs: Number(item['fadeMs'] ?? FADE_DEFAULT_MS),
            confidence: null,
            detectMessage: '',
          }))
        : [];
      this.segments.set(rows);
      this.activeSegmentIndex.set(0);
    } else {
      const offset = number('offsetSeconds');
      if (offset !== null) {
        this.applyOffset(offset, true);
      }
      const sourceStart = number('sourceStartSeconds');
      if (sourceStart !== null) {
        this.setSourceStartSeconds(sourceStart);
      }
    }

    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  private applyVideoPaths(): void {
    const path = this.videoPath();
    if (path === this.lastVideoPath) {
      this.schedulePlan();
      return;
    }

    this.lastVideoPath = path;
    this.resetMediaSession();
    if (!path) {
      this.resetView();
      return;
    }

    void this.probeVideo(path);
    void this.refreshLiveUrls();
    this.schedulePeaks();
    this.schedulePlan();
  }

  private resetMediaSession(): void {
    this.clearPeaksTimer();
    this.peaksToken += 1;
    this.referencePeaks.set(null);
    this.sourcePeaks.set(null);
    this.peaksMessage.set('');
    this.peaksLoading.set(false);
    this.mediaError.set('');
    this.probedDuration.set(0);
    this.probedFrameRate.set(0);
    this.videoHasAudio.set(true);
    this.currentTime.set(0);
    this.offsetSeconds.set(0);
    this.offsetDraft.set('0');
    this.sourceStartSeconds.set(0);
    this.sourceStartDraft.set('0');
    this.detectState.set('idle');
    this.detectMessage.set('');
    this.detectConfidence.set(0);
    this.detectWindows.set([]);
    this.detectDriftPpm.set(null);
    this.detectNotes.set([]);
    this.earChecked.set(false);
    this.segments.set([]);
    this.activeSegmentIndex.set(0);
    this.stopLive();
    this.renderPreviewUrl.set(null);
    this.renderMessage.set('');
    this.liveVideoUrl.set(null);
    this.liveSources.set([]);
    this.liveReady.set(false);
    this.liveMessage.set('');
    this.liveSignature = '';
  }

  private async probeVideo(path: string): Promise<void> {
    const response = await this.wailsService.probeMedia(path).catch(() => null);
    if (path !== this.videoPath()) {
      return;
    }

    if (!response || !response.success) {
      this.mediaError.set(
        response?.message && response.message.trim()
          ? response.message
          : this.i18n.t('videoAudioSync.error.probe'),
      );
      return;
    }

    this.probedDuration.set(response.durationSeconds);
    this.probedFrameRate.set(response.frameRate);
    this.videoHasAudio.set(response.hasAudio);
    this.mediaError.set('');
    this.resetView();
    this.schedulePeaks();
    this.schedulePlan();
  }

  private async probeSources(paths: string[]): Promise<void> {
    await Promise.all(
      paths.map(async (path) => {
        const response = await this.wailsService
          .probeMedia(path)
          .catch(() => null);
        if (!this.audioSources().some((source) => source.path === path)) {
          return;
        }

        this.audioSources.update((sources) =>
          sources.map((source) =>
            source.path === path
              ? {
                  ...source,
                  durationSeconds:
                    response?.success && response.durationSeconds > 0
                      ? response.durationSeconds
                      : 0,
                  hasAudio:
                    response && response.success
                      ? response.hasAudio
                      : source.hasAudio,
                }
              : source,
          ),
        );
      }),
    );

    this.schedulePeaks();
    this.schedulePlan();
  }

  private afterSourcesChanged(): void {
    this.schedulePeaks();
    this.schedulePlan();
    void this.refreshLiveUrls();
  }

  private resetView(): void {
    const duration = this.durationSeconds();
    const span =
      duration > 0
        ? Math.min(DEFAULT_VIEW_SECONDS, Math.max(MIN_VIEW_SPAN_SECONDS, duration))
        : DEFAULT_VIEW_SECONDS;
    this.view.set({
      startSeconds: 0,
      spanSeconds: span,
      widthPx: this.view().widthPx,
    });
  }

  private applyOffset(seconds: number, syncDraft: boolean): void {
    const duration = this.durationSeconds();
    // The backend rejects an offset at or past the video end, so leave a frame
    // of room while still honouring the sign convention.
    const limit = duration > 0 ? duration - 0.001 : duration;
    const next = roundMs(clampOffset(seconds, limit));
    this.offsetSeconds.set(next);
    if (syncDraft) {
      this.offsetDraft.set(String(Math.round(next * 1000)));
    }
    this.schedulePeaks();
    this.schedulePlan();
    this.syncLivePlan();
  }

  private setOffsetSeconds(seconds: number): void {
    this.applyOffset(seconds, true);
  }

  private setSourceStartSeconds(seconds: number): void {
    const duration = this.laneSource()?.durationSeconds ?? 0;
    const max = duration > 0 ? duration : Number.POSITIVE_INFINITY;
    const next = roundMs(clamp(seconds, 0, max));
    this.sourceStartSeconds.set(next);
    this.sourceStartDraft.set(next.toFixed(3));
    this.schedulePeaks();
    this.schedulePlan();
  }

  private syncLivePlan(): void {
    if (this.preview) {
      this.preview.setPlan(this.previewPlan());
    }
  }

  private schedulePlan(): void {
    if (!this.canPlan()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private clearPeaksTimer(): void {
    if (this.peaksTimer) {
      clearTimeout(this.peaksTimer);
      this.peaksTimer = null;
    }
  }

  private schedulePeaks(): void {
    this.clearPeaksTimer();
    this.peaksTimer = setTimeout(() => {
      this.peaksTimer = null;
      void this.refreshPeaks();
    }, PEAKS_DEBOUNCE_MS);
  }

  private async refreshPeaks(): Promise<void> {
    const video = this.videoPath();
    const duration = this.durationSeconds();
    if (!video || duration <= 0 || this.view().spanSeconds <= 0) {
      this.referencePeaks.set(null);
      this.sourcePeaks.set(null);
      return;
    }

    const window = visibleWindow(duration, this.view());
    if (window.spanSeconds <= 0) {
      return;
    }

    const source = this.laneSource();
    const sourceRequest = this.sourcePeaksRequest(source, window);
    const token = (this.peaksToken += 1);
    this.peaksLoading.set(true);

    const [reference, lane] = await Promise.all([
      this.wailsService.analyzeMediaPeaks({
        path: video,
        startSeconds: window.startSeconds,
        spanSeconds: window.spanSeconds,
        buckets: PEAK_BUCKETS,
      }),
      sourceRequest
        ? this.wailsService.analyzeMediaPeaks(sourceRequest)
        : Promise.resolve(null),
    ]);

    if (token !== this.peaksToken) {
      return;
    }

    this.peaksLoading.set(false);
    this.referencePeaks.set(
      reference.success
        ? {
            startSeconds: reference.startSeconds,
            spanSeconds: reference.spanSeconds,
            min: reference.min,
            max: reference.max,
            hasAudio: reference.hasAudio,
          }
        : null,
    );
    this.sourcePeaks.set(
      lane && lane.success
        ? {
            startSeconds: lane.startSeconds,
            spanSeconds: lane.spanSeconds,
            min: lane.min,
            max: lane.max,
            hasAudio: lane.hasAudio,
          }
        : null,
    );

    const failed = [reference, lane].find(
      (response) => response && !response.success,
    );
    this.peaksMessage.set(failed?.message ?? '');
  }

  private sourcePeaksRequest(
    source: AudioSourceEntry | null,
    window: { startSeconds: number; spanSeconds: number },
  ): {
    path: string;
    startSeconds: number;
    spanSeconds: number;
    buckets: number;
  } | null {
    if (!source || source.durationSeconds <= 0) {
      return null;
    }

    const shift = this.laneShift();
    const start = Math.max(0, window.startSeconds - shift);
    const end = Math.min(
      source.durationSeconds,
      window.startSeconds + window.spanSeconds - shift,
    );
    if (end - start < 0.01) {
      return null;
    }

    return {
      path: source.path,
      startSeconds: start,
      spanSeconds: end - start,
      buckets: PEAK_BUCKETS,
    };
  }

  private previewPlan(): PreviewPlan {
    return {
      mode: this.mode(),
      sourcePath: this.activeSourcePath(),
      offsetSeconds: this.offsetSeconds(),
      sourceStartSeconds: this.sourceStartSeconds(),
      sourceGainDb: this.sourceGainDb(),
      originalAudio: this.originalAudio(),
      originalGainDb: this.originalGainDb(),
      segments: this.segments().map((row) => ({
        videoStart: row.videoStart,
        videoEnd: row.videoEnd,
        sourcePath: row.sourcePath,
        sourceStart: row.sourceStart,
        gainDb: row.gainDb,
      })),
    };
  }

  private usedSourcePaths(): string[] {
    if (this.mode() === 'replace') {
      const path = this.activeSourcePath();
      return path ? [path] : [];
    }

    const paths = new Set<string>();
    for (const row of this.segments()) {
      if (row.sourcePath) {
        paths.add(row.sourcePath);
      }
    }
    return [...paths];
  }

  private async refreshLiveUrls(): Promise<void> {
    const video = this.videoPath();
    const used = this.usedSourcePaths();
    const signature = [video, this.mode(), ...used].join('\n');
    if (signature === this.liveSignature) {
      return;
    }

    this.liveSignature = signature;
    const token = (this.liveToken += 1);

    if (this.liveActive()) {
      this.stopLive();
    }
    this.liveVideoUrl.set(null);
    this.liveSources.set([]);
    this.liveReady.set(false);

    if (!video) {
      this.liveMessage.set('');
      return;
    }

    const videoUrl = await this.resolveMediaUrl(video);
    const sources = await Promise.all(
      used.map(async (path) => ({
        path,
        url: await this.resolveMediaUrl(path),
      })),
    );

    if (token !== this.liveToken) {
      return;
    }

    this.liveVideoUrl.set(videoUrl);
    this.liveSources.set(
      sources.filter(
        (source): source is PreviewSource => !!source.url,
      ),
    );

    const complete =
      !!videoUrl && sources.every((source) => !!source.url);
    this.liveReady.set(complete);
    this.liveMessage.set(
      complete ? '' : this.i18n.t('videoAudioSync.preview.liveUnavailable'),
    );
  }

  private async resolveMediaUrl(path: string): Promise<string | null> {
    const response = await this.wailsService
      .registerMediaPath(path)
      .catch(() => null);
    if (!response || !response.success) {
      return null;
    }
    return (
      this.preferredMediaUrl(response.url ?? '', response.fallbackUrl) || null
    );
  }

  /**
   * Wails dev loads the webview from the Angular dev server, so the relative
   * `/media/<token>` path never reaches the Go middleware. Prefer the loopback
   * URL there; production keeps the relative URL and only retries on error.
   */
  private preferredMediaUrl(primary: string, fallback?: string): string {
    if (!fallback || /^https?:/i.test(primary)) {
      return primary || fallback || '';
    }

    const host = window.location.hostname;
    const port = window.location.port;
    return (host === 'localhost' || host === '127.0.0.1') && port !== ''
      ? fallback
      : primary;
  }

  private updateSegment(index: number, patch: Partial<SegmentRow>): void {
    this.segments.update((rows) =>
      rows.map((row, position) =>
        position === index ? { ...row, ...patch } : row,
      ),
    );
  }

  private buildRequest(): JobRequest {
    const mode = this.mode();
    const options: Record<string, unknown> = {
      mode,
      originalAudio: this.originalAudio(),
      originalGainDb: this.originalGainDb(),
      sourceGainDb: this.sourceGainDb(),
      audioBitrateKbps: this.audioBitrateKbps(),
      normalize: this.normalize(),
    };

    if (mode === 'replace') {
      options['sourcePath'] = this.activeSourcePath();
      options['offsetSeconds'] = roundMs(this.offsetSeconds());
      options['sourceStartSeconds'] = roundMs(this.sourceStartSeconds());
    } else {
      options['segments'] = this.segments().map((row) => ({
        videoStart: row.videoStart,
        videoEnd: row.videoEnd,
        sourcePath: row.sourcePath,
        sourceStart: row.sourceStart,
        gainDb: row.gainDb,
        fadeMs: row.fadeMs,
      }));
    }

    return {
      toolId: TOOL_ID,
      mode: 'single',
      inputPaths: this.videoPath() ? [this.videoPath()] : [],
      outputDir: this.outputDir().trim(),
      options,
    };
  }

  private describeFileInfo(info: {
    sizeBytes?: number;
    durationSeconds?: number;
  }): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.durationSeconds === 'number' && info.durationSeconds > 0) {
      parts.push(formatDuration(info.durationSeconds));
    }
    return parts.join(' · ');
  }
}
