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
  Scaling,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { PresetBarComponent } from '../tool-flow/preset-bar/preset-bar';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import {
  fileExtension,
  fileName,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FormatSupportService } from '../../services/format-support.service';

const IMAGE_RESIZE_TOOL_ID = 'tool.image.resize';
const OPTIONS_SCHEMA_VERSION = 1;
const SETTINGS_PLAN_DEBOUNCE_MS = 200;

const MIN_LONGEST_EDGE = 16;
const MAX_LONGEST_EDGE = 20000;
const MIN_PERCENT = 1;
const MAX_PERCENT = 400;
const MIN_SIDE = 1;
const MAX_SIDE = 20000;
const MIN_QUALITY = 1;
const MAX_QUALITY = 100;
const DEFAULT_QUALITY = 82;

const SUPPORTED_IMAGE_EXTENSIONS = new Set([
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'bmp',
  'tiff',
  'tif',
]);

type ResizeMode = 'longestEdge' | 'percent' | 'exact';
type ResizeFit = 'contain' | 'cover' | 'stretch';
type ResizeFormat = 'keep' | 'png' | 'jpeg' | 'webp' | 'avif';

const MODES: readonly ResizeMode[] = ['longestEdge', 'percent', 'exact'];
const FITS: readonly ResizeFit[] = ['contain', 'cover', 'stretch'];
const FORMATS: readonly ResizeFormat[] = ['keep', 'png', 'jpeg', 'webp', 'avif'];
const LONGEST_EDGE_PRESETS = [1920, 1280, 800, 400] as const;
const PERCENT_PRESETS = [25, 50, 75] as const;

/** Social presets that fit the exact-size form without a new control. */
const EXACT_SHORTCUTS = [
  { id: 'square', width: 1080, height: 1080 },
  { id: 'share', width: 1200, height: 630 },
] as const;

type ExactShortcut = (typeof EXACT_SHORTCUTS)[number];

const EXACT_SHORTCUT_LABELS: Record<ExactShortcut['id'], TranslationKey> = {
  square: 'imageResize.exact.square',
  share: 'imageResize.exact.share',
};

type ResizeOptionsState = {
  mode: ResizeMode;
  longestEdge: number;
  percent: number;
  width: number;
  height: number;
  fit: ResizeFit;
  dontUpscale: boolean;
  format: ResizeFormat;
  quality: number;
  avifQuality: number;
  avifSpeed: number;
  stripMetadata: boolean;
};

interface PlannedRow {
  key: string;
  name: string;
  from: string;
  to: string;
  unchanged: boolean;
  upscaled: boolean;
}

function defaultOptions(): ResizeOptionsState {
  return {
    mode: 'longestEdge',
    longestEdge: 1920,
    percent: 50,
    width: 800,
    height: 600,
    fit: 'contain',
    dontUpscale: true,
    format: 'keep',
    quality: DEFAULT_QUALITY,
    avifQuality: 60,
    avifSpeed: 4,
    stripMetadata: true,
  };
}

function isMode(value: unknown): value is ResizeMode {
  return MODES.includes(value as ResizeMode);
}

function isFit(value: unknown): value is ResizeFit {
  return FITS.includes(value as ResizeFit);
}

function isFormat(value: unknown): value is ResizeFormat {
  return FORMATS.includes(value as ResizeFormat);
}

function wholeNumber(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isInteger(value) ? value : fallback;
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ResizeOptionsState> {
  const result: Partial<ResizeOptionsState> = {};

  if (isMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (isFit(stored['fit'])) {
    result.fit = stored['fit'];
  }
  if (isFormat(stored['format'])) {
    result.format = stored['format'];
  }
  result.longestEdge = wholeNumber(stored['longestEdge'], 1920);
  result.percent = wholeNumber(stored['percent'], 50);
  result.width = wholeNumber(stored['width'], 800);
  result.height = wholeNumber(stored['height'], 600);
  result.quality = wholeNumber(stored['quality'], DEFAULT_QUALITY);
  result.avifQuality = wholeNumber(stored['avifQuality'], 60);
  result.avifSpeed = wholeNumber(stored['avifSpeed'], 4);
  if (typeof stored['dontUpscale'] === 'boolean') {
    result.dontUpscale = stored['dontUpscale'];
  }
  if (typeof stored['stripMetadata'] === 'boolean') {
    result.stripMetadata = stored['stripMetadata'];
  }

  return result;
}

/** Reads a numeric field out of the free-form planned-entry map. */
function entryNumber(entry: Record<string, unknown>, key: string): number {
  const value = entry[key];

  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

/**
 * Resize a batch of images to a preset, a percentage or an exact size.
 *
 * The page owns the size model and the per-file dimension preview; intake,
 * plan, run, observation and verification come from the shared run controller.
 */
@Component({
  selector: 'app-image-resize',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
    PresetBarComponent,
  ],
  templateUrl: './image-resize.html',
  styleUrl: '../pdf-page-ops/pdf-page-ops.css',
  styles: `
    .resize-grid {
      grid-template-columns: repeat(4, minmax(0, 1fr));
    }

    .fit-grid,
    .shortcut-grid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }

    .number-input {
      max-width: 140px;
    }

    .side-row {
      display: flex;
      align-items: flex-end;
      gap: 10px;
      flex-wrap: wrap;
    }

    .side-row .field {
      flex: 1;
      min-width: 120px;
    }

    .check-row {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      width: fit-content;
      color: var(--text-soft);
      font-size: 0.8125rem;
      font-weight: 500;
      cursor: pointer;
    }

    .check-row input {
      width: 15px;
      height: 15px;
      margin: 0;
      accent-color: var(--accent);
    }

    .dimension-list {
      display: flex;
      flex-direction: column;
      gap: 6px;
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .dimension-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 6px 12px;
      padding: 8px 10px;
      border: 1px solid var(--border);
      border-radius: 9px;
      background: var(--surface-2);
    }

    .dimension-copy {
      display: flex;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
    }

    .dimension-name {
      overflow: hidden;
      color: var(--text);
      font-size: 0.8125rem;
      font-weight: 600;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .dimension-value {
      font-size: 0.6875rem;
      color: var(--muted);
    }

    .dimension-meta {
      display: flex;
      align-items: center;
      gap: 6px;
    }

    @media (max-width: 640px) {
      .resize-grid {
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }

      .fit-grid,
      .shortcut-grid {
        grid-template-columns: minmax(0, 1fr);
      }
    }
  `,
})
export class ImageResize implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly formatSupport = inject(FormatSupportService);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<ResizeOptionsState>(
    this.preferences,
    {
      toolId: IMAGE_RESIZE_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: IMAGE_RESIZE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => this.acceptsImagePath(path),
    canPlan: () => this.selectedPaths().length > 0 && !this.optionsBlocked(),
    canRun: () => this.canRun(),
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'imageResize.error.start',
      planFailed: 'imageResize.error.plan',
      waiting: 'imageResize.status.waiting',
      inspectFailed: 'imageResize.error.inspect',
      statusMissing: 'imageResize.error.status',
      cancelFailed: 'imageResize.error.cancel',
      openFileFailed: 'imageResize.error.openFile',
      revealFailed: 'imageResize.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly scaleIcon = Scaling;

  readonly modes = MODES;
  readonly fits = FITS;
  readonly formats = FORMATS;
  readonly presetToolId = IMAGE_RESIZE_TOOL_ID;
  readonly longestEdgePresets = LONGEST_EDGE_PRESETS;
  readonly percentPresets = PERCENT_PRESETS;
  readonly exactShortcuts = EXACT_SHORTCUTS;

  readonly mode = signal<ResizeMode>('longestEdge');
  readonly longestEdge = signal(1920);
  readonly percent = signal(50);
  readonly exactWidth = signal(800);
  readonly exactHeight = signal(600);
  readonly fit = signal<ResizeFit>('contain');
  readonly dontUpscale = signal(true);
  readonly format = signal<ResizeFormat>('keep');
  readonly quality = signal(DEFAULT_QUALITY);
  readonly avifQuality = signal(60);
  readonly avifSpeed = signal(4);
  readonly stripMetadata = signal(true);

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly outputDir = this.job.outputDir;

  readonly plan = this.job.plan;
  readonly planError = this.job.planError;
  readonly planLoading = this.job.planLoading;

  readonly jobResult = this.job.jobResult;
  readonly jobError = this.job.jobError;
  readonly outputInfos = this.job.outputInfos;

  readonly isSubmitting = this.job.isSubmitting;
  readonly isPolling = this.job.isPolling;
  readonly activeJobId = this.job.activeJobId;

  readonly notice = this.job.notice;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;

  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  readonly showQuality = computed(
    () => this.format() === 'jpeg' || this.format() === 'webp',
  );
  readonly isAvif = computed(() => this.format() === 'avif');

  readonly planBlocked = computed(() => this.plan()?.success === false);

  /**
   * Current option values in the tool's own keys, so a preset saved from this
   * page is exactly what the planner would receive.
   */
  readonly presetOptions = computed<Record<string, unknown>>(() => {
    const options: Record<string, unknown> = {
      mode: this.mode(),
      allowUpscale: !this.dontUpscale(),
      format: this.format(),
      metadata: this.stripMetadata() ? 'strip' : 'preserve',
    };

    if (this.isAvif()) {
      options['avifQuality'] = this.avifQuality();
      options['avifSpeed'] = this.avifSpeed();
    } else {
      options['quality'] = this.quality();
    }

    switch (this.mode()) {
      case 'percent':
        options['percent'] = this.percent();
        break;
      case 'exact':
        options['width'] = this.exactWidth();
        options['height'] = this.exactHeight();
        options['fit'] = this.fit();
        break;
      default:
        options['longestEdge'] = this.longestEdge();
    }

    return options;
  });

  readonly longestEdgeError = computed(() =>
    this.inRange(this.longestEdge(), MIN_LONGEST_EDGE, MAX_LONGEST_EDGE)
      ? ''
      : this.i18n.t('imageResize.longestEdge.error'),
  );

  readonly percentError = computed(() =>
    this.inRange(this.percent(), MIN_PERCENT, MAX_PERCENT)
      ? ''
      : this.i18n.t('imageResize.percent.error'),
  );

  readonly exactError = computed(() =>
    this.inRange(this.exactWidth(), MIN_SIDE, MAX_SIDE) &&
    this.inRange(this.exactHeight(), MIN_SIDE, MAX_SIDE)
      ? ''
      : this.i18n.t('imageResize.exact.error'),
  );

  readonly optionsError = computed(() => {
    switch (this.mode()) {
      case 'percent':
        return this.percentError();
      case 'exact':
        return this.exactError();
      default:
        return this.longestEdgeError();
    }
  });

  readonly optionsBlocked = computed(() => this.optionsError().length > 0);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.optionsBlocked() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('imageResize.action.busy');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('imageResize.action.idle');
    }

    return count === 1
      ? this.i18n.t('imageResize.action.one')
      : this.i18n.t('imageResize.action.many', { count });
  });

  readonly outputBadge = computed(() => {
    switch (this.mode()) {
      case 'percent':
        return `${this.percent()}%`;
      case 'exact':
        return `${this.exactWidth()}×${this.exactHeight()} · ${this.fitLabel(this.fit())}`;
      default:
        return `${this.longestEdge()} px`;
    }
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('imageResize.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly actionHelper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('imageResize.helper.addImage');
    }

    return this.optionsError();
  });

  readonly plannedRows = computed<PlannedRow[]>(() => {
    const raw = this.plan()?.effectiveOptions?.['plannedImages'];
    const entries: unknown[] = Array.isArray(raw) ? raw : [];

    return entries.map((entry, index) => {
      const record =
        typeof entry === 'object' && entry !== null
          ? (entry as Record<string, unknown>)
          : {};
      const inputPath =
        typeof record['inputPath'] === 'string' ? record['inputPath'] : '';
      const sourceWidth = entryNumber(record, 'sourceWidth');
      const sourceHeight = entryNumber(record, 'sourceHeight');
      const width = entryNumber(record, 'width');
      const height = entryNumber(record, 'height');

      return {
        key: `${inputPath}#${index}`,
        name: fileName(inputPath),
        from: `${sourceWidth}×${sourceHeight}`,
        to: `${width}×${height}`,
        unchanged: record['resample'] === false,
        upscaled: record['upscale'] === true,
      };
    });
  });

  ngOnInit(): void {
    this.restoreOptions();
    void this.formatSupport.ensureLoaded();
    this.job.takePendingDrop('/image-resize');
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: ResizeMode): string {
    return this.i18n.t(`imageResize.mode.${mode}.label`);
  }

  modeHint(mode: ResizeMode): string {
    return this.i18n.t(`imageResize.mode.${mode}.hint`);
  }

  fitLabel(fit: ResizeFit): string {
    return this.i18n.t(`imageResize.fit.${fit}.label`);
  }

  fitHint(fit: ResizeFit): string {
    return this.i18n.t(`imageResize.fit.${fit}.hint`);
  }

  formatLabel(format: ResizeFormat): string {
    return this.i18n.t(`imageResize.format.${format}.label`);
  }

  formatHint(format: ResizeFormat): string {
    const hint = this.i18n.t(`imageResize.format.${format}.hint`);
    if (format === 'avif' && !this.formatSupport.writeAVIF()) {
      return `${hint} ${this.i18n.t('imageResize.format.unavailable')}`;
    }

    return hint;
  }

  formatDisabled(format: ResizeFormat): boolean {
    return format === 'avif' && !this.formatSupport.writeAVIF();
  }

  acceptsImagePath(path: string): boolean {
    const extension = fileExtension(path).toLowerCase();
    if (extension === 'heic' || extension === 'heif') {
      return this.formatSupport.readHEIF();
    }
    if (extension === 'avif') {
      return this.formatSupport.readAVIF();
    }
    return SUPPORTED_IMAGE_EXTENSIONS.has(extension);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.imageOne'),
      this.i18n.t('common.imageMany'),
    );
  }

  onPathsSelected(paths: string[]): void {
    this.job.onPathsSelected(paths);
  }

  async chooseFiles(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    if (paths.length > 0) {
      this.job.onPathsSelected(paths);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  selectMode(mode: ResizeMode): void {
    if (mode === this.mode()) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  selectLongestEdge(value: number): void {
    if (value === this.longestEdge()) {
      return;
    }
    this.longestEdge.set(value);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onLongestEdgeInput(event: Event): void {
    this.longestEdge.set(this.readNumber(event));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  selectPercent(value: number): void {
    if (value === this.percent()) {
      return;
    }
    this.percent.set(value);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onPercentInput(event: Event): void {
    this.percent.set(this.readNumber(event));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onWidthInput(event: Event): void {
    this.exactWidth.set(this.readNumber(event));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onHeightInput(event: Event): void {
    this.exactHeight.set(this.readNumber(event));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  shortcutLabel(shortcut: ExactShortcut): string {
    return this.i18n.t(EXACT_SHORTCUT_LABELS[shortcut.id]);
  }

  selectExactShortcut(shortcut: ExactShortcut): void {
    this.exactWidth.set(shortcut.width);
    this.exactHeight.set(shortcut.height);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  selectFit(fit: ResizeFit): void {
    if (fit === this.fit()) {
      return;
    }
    this.fit.set(fit);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onUpscaleToggle(event: Event): void {
    const checked = (event.target as HTMLInputElement | null)?.checked ?? true;
    this.dontUpscale.set(checked);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  selectFormat(format: ResizeFormat): void {
    if (format === this.format() || this.formatDisabled(format)) {
      return;
    }
    this.format.set(format);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onAvifQualityInput(event: Event): void {
    const value = this.readNumber(event);
    this.avifQuality.set(Math.min(100, Math.max(1, value || 1)));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onAvifSpeedInput(event: Event): void {
    const value = this.readNumber(event);
    this.avifSpeed.set(Math.min(8, Math.max(0, value || 0)));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onQualityInput(event: Event): void {
    const value = this.readNumber(event);
    this.quality.set(
      Math.min(MAX_QUALITY, Math.max(MIN_QUALITY, value || DEFAULT_QUALITY)),
    );
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onMetadataToggle(event: Event): void {
    const checked = (event.target as HTMLInputElement | null)?.checked ?? true;
    this.stripMetadata.set(checked);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    await this.job.refreshPlan();
  }

  useOriginalFolders(): void {
    if (this.outputDir() === '') {
      return;
    }
    this.outputDir.set('');
    void this.job.refreshPlan();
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

    this.job.replacePaths([...new Set(failed)], { notify: false });
    this.job.clearRunOutcome();

    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }

    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.restoreOptions();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.width === 'number' && typeof info.height === 'number') {
      parts.push(`${info.width} × ${info.height}`);
    }

    return parts.join(' · ');
  }

  /**
   * Applies a validated preset to the form and re-plans. Unknown or malformed
   * values fall back to the defaults so an old preset can never leave a stale
   * value behind.
   */
  applyPresetOptions(options: Record<string, unknown>): void {
    const defaults = defaultOptions();

    this.mode.set(isMode(options['mode']) ? options['mode'] : defaults.mode);
    this.fit.set(isFit(options['fit']) ? options['fit'] : defaults.fit);
    this.format.set(
      isFormat(options['format']) ? options['format'] : defaults.format,
    );

    this.longestEdge.set(
      this.boundedInteger(
        options['longestEdge'],
        MIN_LONGEST_EDGE,
        MAX_LONGEST_EDGE,
        defaults.longestEdge,
      ),
    );
    this.percent.set(
      this.boundedInteger(
        options['percent'],
        MIN_PERCENT,
        MAX_PERCENT,
        defaults.percent,
      ),
    );
    this.exactWidth.set(
      this.boundedInteger(options['width'], MIN_SIDE, MAX_SIDE, defaults.width),
    );
    this.exactHeight.set(
      this.boundedInteger(options['height'], MIN_SIDE, MAX_SIDE, defaults.height),
    );

    this.quality.set(
      this.boundedInteger(options['quality'], MIN_QUALITY, MAX_QUALITY, defaults.quality),
    );
    this.avifQuality.set(
      this.boundedInteger(options['avifQuality'], 1, 100, defaults.avifQuality),
    );
    this.avifSpeed.set(
      this.boundedInteger(options['avifSpeed'], 0, 8, defaults.avifSpeed),
    );

    this.dontUpscale.set(
      typeof options['allowUpscale'] === 'boolean'
        ? !options['allowUpscale']
        : defaults.dontUpscale,
    );
    this.stripMetadata.set(
      options['metadata'] === 'strip' || options['metadata'] === 'preserve'
        ? options['metadata'] === 'strip'
        : defaults.stripMetadata,
    );

    this.actionMessage.set('');
    this.schedulePlan();
  }

  /** A whole number inside the control range, or the default. */
  private boundedInteger(
    value: unknown,
    minimum: number,
    maximum: number,
    fallback: number,
  ): number {
    if (typeof value !== 'number' || !Number.isInteger(value)) {
      return fallback;
    }
    if (value < minimum || value > maximum) {
      return fallback;
    }

    return value;
  }

  private currentOptions(): ResizeOptionsState {
    return {
      mode: this.mode(),
      longestEdge: this.longestEdge(),
      percent: this.percent(),
      width: this.exactWidth(),
      height: this.exactHeight(),
      fit: this.fit(),
      dontUpscale: this.dontUpscale(),
      format: this.format(),
      quality: this.quality(),
      avifQuality: this.avifQuality(),
      avifSpeed: this.avifSpeed(),
      stripMetadata: this.stripMetadata(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.mode.set(options.mode);
    this.longestEdge.set(options.longestEdge);
    this.percent.set(options.percent);
    this.exactWidth.set(options.width);
    this.exactHeight.set(options.height);
    this.fit.set(options.fit);
    this.dontUpscale.set(options.dontUpscale);
    this.format.set(options.format);
    this.quality.set(options.quality);
    this.avifQuality.set(options.avifQuality);
    this.avifSpeed.set(options.avifSpeed);
    this.stripMetadata.set(options.stripMetadata);
  }

  private schedulePlan(): void {
    if (this.selectedPaths().length === 0 || this.optionsBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(SETTINGS_PLAN_DEBOUNCE_MS);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: IMAGE_RESIZE_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: { ...this.presetOptions() },
    };
  }

  private inRange(value: number, minimum: number, maximum: number): boolean {
    return Number.isInteger(value) && value >= minimum && value <= maximum;
  }

  private readNumber(event: Event): number {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    const parsed = Number.parseInt(raw, 10);

    return Number.isFinite(parsed) ? parsed : 0;
  }
}
