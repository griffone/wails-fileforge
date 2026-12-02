import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  FolderOpen,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import {
  fileExtension,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import {
  ClipSelection,
  VideoClipPicker,
} from '../video-clip-picker/video-clip-picker';

const VIDEO_GIF_TOOL_ID = 'tool.video.gif';
const VIDEO_GIF_ROUTE = '/video-gif';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;

const SUPPORTED_VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm']);

type GIFDither = 'sierra2_4a' | 'bayer' | 'none';

type VideoGifOptions = {
  fps: number;
  width: number;
  dither: GIFDither;
  loop: number;
};

const DITHERS: readonly GIFDither[] = ['sierra2_4a', 'bayer', 'none'];

const DITHER_LABELS: Record<GIFDither, TranslationKey> = {
  sierra2_4a: 'videoGif.dither.sierra',
  bayer: 'videoGif.dither.bayer',
  none: 'videoGif.dither.none',
};

const MAX_DURATION_SECONDS = 120;
const MIN_FPS = 5;
const MAX_FPS = 30;
const MIN_WIDTH = 160;
const MAX_WIDTH = 1280;
const DEFAULT_DURATION_SECONDS = 5;

function defaultOptions(): VideoGifOptions {
  return { fps: 12, width: 480, dither: 'sierra2_4a', loop: 0 };
}

function isDither(value: unknown): value is GIFDither {
  return value === 'sierra2_4a' || value === 'bayer' || value === 'none';
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<VideoGifOptions> {
  const result: Partial<VideoGifOptions> = {};

  for (const key of ['fps', 'width', 'loop'] as const) {
    const value = stored[key];
    if (typeof value === 'number' && Number.isFinite(value)) {
      result[key] = Math.trunc(value);
    }
  }
  if (isDither(stored['dither'])) {
    result.dither = stored['dither'];
  }

  return result;
}

function timeInput(seconds: number): string {
  const rounded = Math.max(0, Math.round(seconds * 10) / 10);
  const whole = Math.floor(rounded);
  const tenths = Math.round((rounded - whole) * 10);
  const minutes = Math.floor(whole / 60);
  const rest = whole % 60;
  const suffix = tenths > 0 ? `.${tenths}` : '';

  return `${minutes}:${String(rest).padStart(2, '0')}${suffix}`;
}

function parseTime(value: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }
  if (/^\d+(\.\d+)?$/.test(trimmed)) {
    return Number(trimmed);
  }

  const parts = trimmed.split(':');
  if (parts.length < 2 || parts.length > 3) {
    return null;
  }
  let seconds = 0;
  for (const part of parts) {
    if (!/^\d+(\.\d+)?$/.test(part)) {
      return null;
    }
    seconds = seconds * 60 + Number(part);
  }

  return seconds;
}

/**
 * Export a clip as an animated GIF. The player and range handles come from the
 * shared clip picker; this page owns the template-free options and the plan.
 */
@Component({
  selector: 'app-video-gif',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
    VideoClipPicker,
  ],
  templateUrl: './video-gif.html',
  styleUrl: './video-gif.css',
})
export class VideoGif implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  private readonly settings = createToolOptions<VideoGifOptions>(
    this.preferences,
    {
      toolId: VIDEO_GIF_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: VIDEO_GIF_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.canPlan(),
    canRun: () => this.canRun(),
    alwaysRefreshPlanBeforeRun: false,
    fileDialog: 'single',
    describeFileInfo: (info) => this.describeFileInfo(info),
    onFilesInspected: (infos) => this.onFilesInspected(infos),
    messages: {
      start: 'videoGif.error.start',
      planFailed: 'videoGif.error.plan',
      waiting: 'videoGif.status.waiting',
      inspectFailed: 'videoGif.error.inspect',
      statusMissing: 'videoGif.error.status',
      cancelFailed: 'videoGif.error.cancel',
      openFileFailed: 'videoGif.error.openFile',
      revealFailed: 'videoGif.error.openFolder',
    },
    onRunAccepted: () => this.settings.save(this.currentOptions()),
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly dithers = DITHERS;

  readonly fps = signal(12);
  readonly width = signal(480);
  readonly dither = signal<GIFDither>('sierra2_4a');
  readonly loop = signal(0);

  readonly startSeconds = signal(0);
  readonly durationSeconds = signal(0);
  readonly startInput = signal('0:00');
  readonly durationInput = signal('0:00');
  readonly sourceDuration = signal<number | null>(null);

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly plan = this.job.plan;
  readonly planError = this.job.planError;
  readonly planLoading = this.job.planLoading;

  readonly jobResult = this.job.jobResult;
  readonly jobError = this.job.jobError;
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

  readonly selectionEnd = computed(
    () => this.startSeconds() + this.durationSeconds(),
  );

  readonly startError = computed(() => {
    if (!this.startInput().trim()) {
      return this.i18n.t('videoGif.time.errorInvalid');
    }
    const start = parseTime(this.startInput());
    if (start === null) {
      return this.i18n.t('videoGif.time.errorInvalid');
    }
    const duration = this.sourceDuration();
    if (duration !== null && start >= duration) {
      return this.i18n.t('videoGif.time.errorStart');
    }

    return '';
  });

  readonly durationError = computed(() => {
    if (!this.durationInput().trim()) {
      return this.i18n.t('videoGif.time.errorDuration');
    }
    const duration = parseTime(this.durationInput());
    if (duration === null || duration <= 0) {
      return this.i18n.t('videoGif.time.errorDuration');
    }
    if (duration > MAX_DURATION_SECONDS) {
      return this.i18n.t('videoGif.time.errorCap', {
        max: MAX_DURATION_SECONDS,
      });
    }

    return '';
  });

  readonly timeValid = computed(
    () => this.startError() === '' && this.durationError() === '',
  );

  readonly estimatedBytes = computed(() => {
    const plan = this.plan();
    const raw = plan?.effectiveOptions?.['estimatedBytes'];
    return typeof raw === 'number' ? raw : 0;
  });

  readonly estimatedSizeLabel = computed(() =>
    this.estimatedBytes() > 0 ? formatBytes(this.estimatedBytes()) : '',
  );

  readonly longClip = computed(() => this.durationSeconds() > 30);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      this.timeValid() &&
      this.plan()?.success === true &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('videoGif.action.exporting');
    }

    return this.i18n.t('videoGif.action.export');
  });

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoGif.helper.addOne');
    }
    if (this.selectedPaths().length > 1) {
      return this.i18n.t('videoGif.helper.oneInput');
    }
    if (!this.timeValid()) {
      return this.startError() || this.durationError();
    }

    return '';
  });

  readonly fileCountLabel = computed(() =>
    formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.videoOne'),
      this.i18n.t('common.videoMany'),
    ),
  );

  ngOnInit(): void {
    this.restoreOptions();
    this.job.takePendingDrop(VIDEO_GIF_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  ditherLabel(value: GIFDither): string {
    return this.i18n.t(DITHER_LABELS[value]);
  }

  onPathsSelected(paths: string[]): void {
    const trimmed = paths.map((path) => path.trim()).filter(Boolean);
    if (trimmed.length === 0) {
      return;
    }

    const next = trimmed[trimmed.length - 1];
    this.startSeconds.set(0);
    this.startInput.set('0:00');
    this.job.replacePaths([next], { notify: false });
    void this.job.refreshPlan();
  }

  async chooseFiles(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path) {
      this.onPathsSelected([path]);
    }
  }

  clear(): void {
    this.startSeconds.set(0);
    this.durationSeconds.set(0);
    this.startInput.set('0:00');
    this.durationInput.set('0:00');
    this.sourceDuration.set(null);
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  onClipDurationChange(duration: number): void {
    this.sourceDuration.set(duration);
    if (this.durationSeconds() <= 0) {
      const initial = Math.min(DEFAULT_DURATION_SECONDS, duration);
      this.durationSeconds.set(initial);
      this.durationInput.set(timeInput(initial));
      this.schedulePlan();
    }
  }

  onClipSelection(selection: ClipSelection): void {
    const duration = Math.max(0, selection.end - selection.start);
    this.startSeconds.set(selection.start);
    this.startInput.set(timeInput(selection.start));
    this.durationSeconds.set(duration);
    this.durationInput.set(timeInput(duration));
    this.schedulePlan();
  }

  onStartInput(event: Event): void {
    const value = this.readValue(event);
    this.startInput.set(value);
    const parsed = parseTime(value);
    if (parsed !== null) {
      this.startSeconds.set(parsed);
    }
    this.schedulePlan();
  }

  onDurationInput(event: Event): void {
    const value = this.readValue(event);
    this.durationInput.set(value);
    const parsed = parseTime(value);
    if (parsed !== null) {
      this.durationSeconds.set(parsed);
    }
    this.schedulePlan();
  }

  onFPSInput(event: Event): void {
    const value = Number(this.readValue(event));
    if (Number.isFinite(value)) {
      this.fps.set(Math.trunc(value));
      this.schedulePlan();
    }
  }

  onWidthInput(event: Event): void {
    const value = Number(this.readValue(event));
    if (Number.isFinite(value)) {
      this.width.set(Math.trunc(value));
      this.schedulePlan();
    }
  }

  onLoopInput(event: Event): void {
    const value = Number(this.readValue(event));
    if (Number.isFinite(value)) {
      this.loop.set(Math.max(0, Math.trunc(value)));
      this.schedulePlan();
    }
  }

  selectDither(value: GIFDither): void {
    if (this.dither() === value) {
      return;
    }
    this.dither.set(value);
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

  async retryFailed(): Promise<void> {
    const failed = (this.jobResult()?.items ?? [])
      .filter((item) => !item.success)
      .map((item) => item.inputPath)
      .filter((path) => path.length > 0);
    if (failed.length === 0) {
      return;
    }

    this.job.replacePaths([failed[0]], { notify: false });
    this.job.clearRunOutcome();
    if (await this.job.refreshPlan()) {
      await this.job.run();
    }
  }

  reset(): void {
    this.job.reset();
    this.restoreOptions();
    this.startSeconds.set(0);
    this.durationSeconds.set(0);
    this.startInput.set('0:00');
    this.durationInput.set('0:00');
    this.sourceDuration.set(null);
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private canPlan(): boolean {
    return (
      this.selectedPaths().length === 1 &&
      this.timeValid()
    );
  }

  private schedulePlan(): void {
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private onFilesInspected(infos: FileInfo[]): void {
    const duration = infos[0]?.durationSeconds;
    if (typeof duration !== 'number' || duration <= 0) {
      return;
    }
    this.sourceDuration.set(duration);
    // The preview may not load in every environment; the inspected duration is
    // still enough to seed a runnable default clip.
    if (this.durationSeconds() <= 0) {
      const initial = Math.min(DEFAULT_DURATION_SECONDS, duration);
      this.durationSeconds.set(initial);
      this.durationInput.set(timeInput(initial));
      void this.job.refreshPlan();
    }
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.durationSeconds === 'number' && info.durationSeconds > 0) {
      parts.push(
        this.i18n.t('videoGif.fileDuration', {
          duration: info.durationSeconds.toFixed(1),
        }),
      );
    }
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }

    return parts.join(' · ');
  }

  private readValue(event: Event): string {
    return (event.target as HTMLInputElement | null)?.value ?? '';
  }

  private currentOptions(): VideoGifOptions {
    return {
      fps: this.fps(),
      width: this.width(),
      dither: this.dither(),
      loop: this.loop(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.fps.set(options.fps);
    this.width.set(options.width);
    this.dither.set(options.dither);
    this.loop.set(options.loop);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: VIDEO_GIF_TOOL_ID,
      mode: 'single',
      inputPaths: [...paths],
      outputDir: '',
      options: {
        start: this.startSeconds(),
        duration: this.durationSeconds(),
        fps: this.fps(),
        width: this.width(),
        dither: this.dither(),
        loop: this.loop(),
      },
    };
  }
}
