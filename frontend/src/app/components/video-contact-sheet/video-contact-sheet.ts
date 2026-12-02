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
  LayoutGrid,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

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

const CONTACT_SHEET_TOOL_ID = 'tool.video.contact_sheet';
const CONTACT_SHEET_ROUTE = '/video-contact-sheet';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;

const SUPPORTED_VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm']);

type SheetFormat = 'jpeg' | 'png';

type ContactSheetOptions = {
  rows: number;
  cols: number;
  thumbWidth: number;
  format: SheetFormat;
  quality: number;
};

const MIN_GRID = 1;
const MAX_GRID = 8;
const MAX_TILES = 64;
const MIN_THUMB_WIDTH = 80;
const MAX_THUMB_WIDTH = 1280;

function defaultOptions(): ContactSheetOptions {
  return { rows: 4, cols: 4, thumbWidth: 320, format: 'jpeg', quality: 90 };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ContactSheetOptions> {
  const result: Partial<ContactSheetOptions> = {};

  for (const key of ['rows', 'cols', 'thumbWidth', 'quality'] as const) {
    const value = stored[key];
    if (typeof value === 'number' && Number.isFinite(value)) {
      result[key] = Math.trunc(value);
    }
  }
  if (stored['format'] === 'jpeg' || stored['format'] === 'png') {
    result.format = stored['format'];
  }

  return result;
}

/**
 * Build a contact sheet from one video. Even sampling fills the grid over the
 * whole clip; an explicit interval samples one frame every N seconds. The tile
 * count is the grid size and is shown live before planning.
 */
@Component({
  selector: 'app-video-contact-sheet',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './video-contact-sheet.html',
  styleUrl: './video-contact-sheet.css',
})
export class VideoContactSheet implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  private readonly settings = createToolOptions<ContactSheetOptions>(
    this.preferences,
    {
      toolId: CONTACT_SHEET_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: CONTACT_SHEET_TOOL_ID,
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
      start: 'videoContactSheet.error.start',
      planFailed: 'videoContactSheet.error.plan',
      waiting: 'videoContactSheet.status.waiting',
      inspectFailed: 'videoContactSheet.error.inspect',
      statusMissing: 'videoContactSheet.error.status',
      cancelFailed: 'videoContactSheet.error.cancel',
      openFileFailed: 'videoContactSheet.error.openFile',
      revealFailed: 'videoContactSheet.error.openFolder',
    },
    onRunAccepted: () => this.settings.save(this.currentOptions()),
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly gridIcon = LayoutGrid;

  readonly rows = signal(4);
  readonly cols = signal(4);
  readonly thumbWidth = signal(320);
  readonly intervalInput = signal('');
  readonly format = signal<SheetFormat>('jpeg');
  readonly quality = signal(90);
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

  readonly tileCount = computed(() => this.rows() * this.cols());

  readonly intervalSeconds = computed(() => {
    const raw = this.intervalInput().trim();
    if (!raw) {
      return 0;
    }
    const value = Number(raw);
    return Number.isFinite(value) ? value : Number.NaN;
  });

  readonly gridError = computed(() => {
    if (
      this.rows() < MIN_GRID ||
      this.rows() > MAX_GRID ||
      this.cols() < MIN_GRID ||
      this.cols() > MAX_GRID
    ) {
      return this.i18n.t('videoContactSheet.grid.errorRange');
    }
    if (this.tileCount() > MAX_TILES) {
      return this.i18n.t('videoContactSheet.grid.errorCap', { max: MAX_TILES });
    }
    if (this.thumbWidth() < MIN_THUMB_WIDTH || this.thumbWidth() > MAX_THUMB_WIDTH) {
      return this.i18n.t('videoContactSheet.thumb.errorRange');
    }

    return '';
  });

  readonly intervalError = computed(() => {
    const value = this.intervalSeconds();
    if (Number.isNaN(value) || value < 0) {
      return this.i18n.t('videoContactSheet.interval.error');
    }

    return '';
  });

  readonly sampleCount = computed(() => {
    const tiles = this.tileCount();
    const interval = this.intervalSeconds();
    const duration = this.sourceDuration();
    if (interval <= 0 || duration === null) {
      return tiles;
    }

    return Math.min(tiles, Math.floor(duration / interval) + 1);
  });

  readonly tileReadout = computed(() => {
    const tiles = this.tileCount();
    const interval = this.intervalSeconds();
    if (interval > 0) {
      return this.i18n.t('videoContactSheet.grid.sampled', {
        samples: this.sampleCount(),
        tiles,
      });
    }

    return this.i18n.t('videoContactSheet.grid.readout', { tiles });
  });

  readonly planTileCount = computed(() => {
    const raw = this.plan()?.effectiveOptions?.['tileCount'];
    return typeof raw === 'number' ? raw : 0;
  });

  readonly planDimensions = computed(() => {
    const effective = this.plan()?.effectiveOptions;
    const width = effective?.['sheetWidth'];
    const height = effective?.['sheetHeight'];
    if (typeof width !== 'number' || typeof height !== 'number') {
      return '';
    }

    return `${width} × ${height} px`;
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      this.gridError() === '' &&
      this.intervalError() === '' &&
      this.plan()?.success === true &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('videoContactSheet.action.rendering');
    }

    return this.i18n.t('videoContactSheet.action.render');
  });

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoContactSheet.helper.addOne');
    }
    if (this.selectedPaths().length > 1) {
      return this.i18n.t('videoContactSheet.helper.oneInput');
    }
    if (this.gridError()) {
      return this.gridError();
    }
    if (this.intervalError()) {
      return this.intervalError();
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
    this.job.takePendingDrop(CONTACT_SHEET_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  onPathsSelected(paths: string[]): void {
    const trimmed = paths.map((path) => path.trim()).filter(Boolean);
    if (trimmed.length === 0) {
      return;
    }

    this.job.replacePaths([trimmed[trimmed.length - 1]], { notify: false });
    void this.job.refreshPlan();
  }

  async chooseFiles(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path) {
      this.onPathsSelected([path]);
    }
  }

  clear(): void {
    this.sourceDuration.set(null);
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  onGridInput(field: 'rows' | 'cols', event: Event): void {
    const value = Number(this.readValue(event));
    if (!Number.isFinite(value)) {
      return;
    }
    const next = Math.trunc(value);
    if (field === 'rows') {
      this.rows.set(next);
    } else {
      this.cols.set(next);
    }
    this.schedulePlan();
  }

  onThumbWidthInput(event: Event): void {
    const value = Number(this.readValue(event));
    if (Number.isFinite(value)) {
      this.thumbWidth.set(Math.trunc(value));
      this.schedulePlan();
    }
  }

  onIntervalInput(event: Event): void {
    this.intervalInput.set(this.readValue(event));
    this.schedulePlan();
  }

  onFormatChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value;
    if (value !== 'jpeg' && value !== 'png') {
      return;
    }
    this.format.set(value);
    this.schedulePlan();
  }

  onQualityInput(event: Event): void {
    const value = Number(this.readValue(event));
    if (Number.isFinite(value)) {
      this.quality.set(Math.max(1, Math.min(100, Math.trunc(value))));
      this.schedulePlan();
    }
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
    this.sourceDuration.set(null);
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private canPlan(): boolean {
    return (
      this.selectedPaths().length === 1 &&
      this.gridError() === '' &&
      this.intervalError() === ''
    );
  }

  private schedulePlan(): void {
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private onFilesInspected(infos: FileInfo[]): void {
    const duration = infos[0]?.durationSeconds;
    if (typeof duration === 'number' && duration > 0) {
      this.sourceDuration.set(duration);
    }
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.durationSeconds === 'number' && info.durationSeconds > 0) {
      parts.push(`${info.durationSeconds.toFixed(1)} s`);
    }
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }

    return parts.join(' · ');
  }

  private readValue(event: Event): string {
    return (event.target as HTMLInputElement | null)?.value ?? '';
  }

  private currentOptions(): ContactSheetOptions {
    return {
      rows: this.rows(),
      cols: this.cols(),
      thumbWidth: this.thumbWidth(),
      format: this.format(),
      quality: this.quality(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.rows.set(options.rows);
    this.cols.set(options.cols);
    this.thumbWidth.set(options.thumbWidth);
    this.format.set(options.format);
    this.quality.set(options.quality);
    this.intervalInput.set('');
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const options: Record<string, unknown> = {
      rows: this.rows(),
      cols: this.cols(),
      thumbWidth: this.thumbWidth(),
      format: this.format(),
      quality: this.quality(),
    };
    const interval = this.intervalSeconds();
    options['interval'] = Number.isFinite(interval) ? interval : 0;

    return {
      toolId: CONTACT_SHEET_TOOL_ID,
      mode: 'single',
      inputPaths: [...paths],
      outputDir: '',
      options,
    };
  }
}
