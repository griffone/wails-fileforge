import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  FolderOpen,
  LucideAngularModule,
  RefreshCw,
  ScanFace,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { LastRequestService } from '../../services/last-request.service';
import { ActivityService } from '../../services/activity.service';
import { ToolchainStateService } from '../../services/toolchain-state.service';
import {
  FileInfo,
  JobRequest,
  ToolchainInstallOptions,
  ToolchainStatus,
  Wails,
} from '../../services/wails';
import {
  fileExtension,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const ANONYMIZE_TOOL_ID = 'tool.image.anonymize';
const PLAN_DEBOUNCE_MS = 250;
const OPTIONS_SCHEMA_VERSION = 1;
const DEFAULT_OCR_LANGUAGES = ['eng', 'spa'];

const METHODS = ['blur', 'mosaic'] as const;
const SUPPORTED_IMAGE_EXTENSIONS = new Set([
  'jpg',
  'jpeg',
  'png',
  'webp',
  'tiff',
  'tif',
]);

type AnonymizeMethod = (typeof METHODS)[number];

type ImageAnonymizeOptions = {
  method: AnonymizeMethod;
  strength: number;
  scoreThreshold: number;
  expand: number;
};

function defaultOptions(): ImageAnonymizeOptions {
  return { method: 'blur', strength: 50, scoreThreshold: 0.6, expand: 0.15 };
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ImageAnonymizeOptions> {
  const result: Partial<ImageAnonymizeOptions> = {};

  const method = stored['method'];
  if (method === 'blur' || method === 'mosaic') {
    result.method = method;
  }

  const strength = Number(stored['strength']);
  if (Number.isFinite(strength) && strength >= 1 && strength <= 100) {
    result.strength = Math.round(strength);
  }

  const scoreThreshold = Number(stored['scoreThreshold']);
  if (
    Number.isFinite(scoreThreshold) &&
    scoreThreshold >= 0.1 &&
    scoreThreshold <= 0.99
  ) {
    result.scoreThreshold = scoreThreshold;
  }

  const expand = Number(stored['expand']);
  if (Number.isFinite(expand) && expand >= 0 && expand <= 0.5) {
    result.expand = expand;
  }

  return result;
}

@Component({
  selector: 'app-image-anonymize',
  standalone: true,
  imports: [
    RouterLink,
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './image-anonymize.html',
  styleUrl: './image-anonymize.css',
})
export class ImageAnonymize implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);
  private readonly pack = inject(ToolchainStateService);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: ANONYMIZE_TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: ANONYMIZE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_IMAGE_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () =>
      this.selectedPaths().length > 0 && this.packReady() && this.optionsValid(),
    canRun: () => this.canRun(),
    extraBlocked: () => this.planBlocked(),
    describeFileInfo: (info) => this.describeFileInfo(info),
    afterPathsChanged: () => this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    messages: {
      start: 'imageAnonymize.error.start',
      planFailed: 'imageAnonymize.error.plan',
      waiting: 'imageAnonymize.status.waiting',
      inspectFailed: 'imageAnonymize.error.inspect',
      statusMissing: 'imageAnonymize.error.status',
      cancelFailed: 'imageAnonymize.error.cancel',
      openFileFailed: 'imageAnonymize.error.openFile',
      revealFailed: 'imageAnonymize.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
    onRunAgainAdopted: (request) => this.applyRequestOptions(request),
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly recheckIcon = RefreshCw;
  readonly faceIcon = ScanFace;

  readonly methods = METHODS;
  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;

  readonly method = signal<AnonymizeMethod>('blur');
  readonly strength = signal(50);
  readonly scoreThreshold = signal(0.6);
  readonly expand = signal(0.15);
  readonly outputDir = this.job.outputDir;

  readonly toolchain = this.pack.status;
  readonly toolchainEvent = this.pack.event;
  readonly toolchainChecking = signal(false);
  private readonly toolchainChecked = signal(false);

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

  readonly previewBeforeUrl = signal('');
  readonly previewAfterUrl = signal('');
  readonly previewLoading = signal(false);
  readonly previewProblem = signal('');

  readonly toolchainState = computed<'loading' | 'ok' | 'error'>(() => {
    if (!this.toolchainChecked()) {
      return 'loading';
    }
    return this.toolchain()?.success ? 'ok' : 'error';
  });

  readonly engineReady = computed(
    () =>
      (this.toolchain()?.components ?? []).find(
        (component) => component.id === 'anonymize',
      )?.ready === true,
  );

  readonly modelReady = computed(
    () =>
      (this.toolchain()?.components ?? []).find(
        (component) => component.id === 'anonymize-model',
      )?.ready === true,
  );

  readonly packReady = computed(() => this.engineReady() && this.modelReady());

  readonly packInstalling = computed(
    () => this.toolchain()?.installing === true,
  );

  readonly packPercent = computed(() => {
    const status = this.toolchain();
    const event = this.toolchainEvent();
    const raw =
      status?.installing && event && !event.done ? event.percent : (status?.percent ?? 0);
    if (!Number.isFinite(raw)) {
      return 0;
    }
    return clamp(Math.round(raw), 0, 100);
  });

  readonly packMessage = computed(
    () =>
      this.toolchainEvent()?.message ||
      this.toolchain()?.detail ||
      this.toolchain()?.message ||
      '',
  );

  readonly packBanner = computed(() => {
    if (this.packReady() || this.toolchainState() === 'loading') {
      return null;
    }
    if (this.toolchainState() === 'error') {
      return {
        title: this.i18n.t('imageAnonymize.pack.checkErrorTitle'),
        detail: this.i18n.t('imageAnonymize.pack.checkErrorDetail'),
      };
    }

    const anyReady = this.engineReady() || this.modelReady();
    return {
      title: anyReady
        ? this.i18n.t('imageAnonymize.pack.needsRepairTitle')
        : this.i18n.t('imageAnonymize.pack.missingTitle'),
      detail: this.i18n.t('imageAnonymize.pack.detail', {
        size: this.i18n.t('imageAnonymize.pack.size'),
      }),
    };
  });

  readonly packBadge = computed(() =>
    this.packReady()
      ? this.i18n.t('imageAnonymize.pack.badge.ready')
      : this.i18n.t('imageAnonymize.pack.badge.missing'),
  );

  readonly strengthLabel = computed(() => `${Math.round(this.strength())}`);
  readonly thresholdLabel = computed(() =>
    this.scoreThreshold().toFixed(2),
  );
  readonly expandLabel = computed(() => `${Math.round(this.expand() * 100)}%`);

  readonly optionsValid = computed(
    () =>
      this.strength() >= 1 &&
      this.strength() <= 100 &&
      this.scoreThreshold() >= 0.1 &&
      this.scoreThreshold() <= 0.99 &&
      this.expand() >= 0 &&
      this.expand() <= 0.5,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.packReady() &&
      this.optionsValid() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('imageAnonymize.action.anonymizing');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('imageAnonymize.action.anonymize');
    }
    return count === 1
      ? this.i18n.t('imageAnonymize.action.anonymizeOne')
      : this.i18n.t('imageAnonymize.action.anonymizeMany', { count });
  });

  readonly helper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('imageAnonymize.helper.addImage');
    }
    if (this.toolchainChecking()) {
      return this.i18n.t('imageAnonymize.helper.checking');
    }
    if (!this.packReady()) {
      return this.i18n.t('imageAnonymize.helper.notReady');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('imageAnonymize.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly facesSummary = computed<string | null>(() => {
    const job = this.terminalJob();
    if (!job) {
      return null;
    }
    const item = (job.items ?? []).find(
      (candidate) => candidate.success && candidate.message?.trim(),
    );
    return item ? item.message.trim() : null;
  });

  constructor() {
    effect(() => {
      const job = this.terminalJob();
      const success = (job?.items ?? []).find(
        (item) => item.success && item.outputPath,
      );
      if (!success) {
        this.previewBeforeUrl.set('');
        this.previewAfterUrl.set('');
        this.previewProblem.set('');
        return;
      }
      void this.loadComparison(success.inputPath, success.outputPath);
    });
  }

  ngOnInit(): void {
    this.restoreOptions();
    void this.refreshToolchain();
    this.job.takePendingDrop('/image-anonymize');
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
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

  setMethod(method: AnonymizeMethod): void {
    this.method.set(method);
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onStrengthInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return;
    }
    this.strength.set(clamp(Math.round(value), 1, 100));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onThresholdInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return;
    }
    this.scoreThreshold.set(clamp(value, 0.1, 0.99));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  onExpandInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return;
    }
    this.expand.set(clamp(value, 0, 0.5));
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
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  useOriginalFolders(): void {
    if (this.outputDir() === '') {
      return;
    }
    this.outputDir.set('');
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  async refreshToolchain(): Promise<void> {
    this.toolchainChecking.set(true);
    try {
      await this.pack.refresh();
    } finally {
      this.toolchainChecking.set(false);
      this.toolchainChecked.set(true);
    }

    if (this.selectedPaths().length === 0) {
      return;
    }
    if (this.packReady()) {
      this.schedulePlan();
    } else {
      this.job.clearPlan();
    }
  }

  async installPack(): Promise<void> {
    if (this.packInstalling()) {
      return;
    }
    const status = this.toolchain();
    const response = await this.pack.install(this.installOptions(status));
    if (response?.installing) {
      await this.pack.refresh();
    }
    await this.refreshToolchain();
  }

  async cancelPackInstall(): Promise<void> {
    await this.pack.cancel();
  }

  async run(): Promise<void> {
    await this.job.run();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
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
  }

  private installOptions(status: ToolchainStatus | null): ToolchainInstallOptions {
    return {
      model: status?.model || 'medium',
      ocrLanguages:
        status?.ocrLanguages && status.ocrLanguages.length > 0
          ? [...status.ocrLanguages]
          : [...DEFAULT_OCR_LANGUAGES],
    };
  }

  private currentOptions(): ImageAnonymizeOptions {
    return {
      method: this.method(),
      strength: Math.round(this.strength()),
      scoreThreshold: this.scoreThreshold(),
      expand: this.expand(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.method.set(options.method);
    this.strength.set(options.strength);
    this.scoreThreshold.set(options.scoreThreshold);
    this.expand.set(options.expand);
  }

  private applyRequestOptions(request: JobRequest): void {
    const options = request.options ?? {};
    const method = options['method'];
    if (method === 'blur' || method === 'mosaic') {
      this.method.set(method);
    }
    const strength = Number(options['strength']);
    if (Number.isFinite(strength) && strength > 0) {
      this.strength.set(clamp(Math.round(strength), 1, 100));
    }
    const scoreThreshold = Number(options['scoreThreshold']);
    if (Number.isFinite(scoreThreshold) && scoreThreshold > 0) {
      this.scoreThreshold.set(clamp(scoreThreshold, 0.1, 0.99));
    }
    const expand = Number(options['expand']);
    if (Number.isFinite(expand) && expand >= 0) {
      this.expand.set(clamp(expand, 0, 0.5));
    }
  }

  private schedulePlan(): void {
    if (
      this.selectedPaths().length === 0 ||
      !this.packReady() ||
      !this.optionsValid()
    ) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: ANONYMIZE_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: {
        method: this.method(),
        strength: Math.round(this.strength()),
        scoreThreshold: this.scoreThreshold(),
        expand: this.expand(),
      },
    };
  }

  private async loadComparison(
    inputPath: string,
    outputPath: string,
  ): Promise<void> {
    this.previewLoading.set(true);
    this.previewProblem.set('');
    try {
      const [before, after] = await Promise.all([
        this.wailsService.getImagePreviewSource(inputPath),
        this.wailsService.getImagePreviewSource(outputPath),
      ]);
      if (before.success && before.dataBase64) {
        this.previewBeforeUrl.set(
          `data:${before.mimeType || 'image/png'};base64,${before.dataBase64}`,
        );
      } else {
        this.previewBeforeUrl.set('');
      }
      if (after.success && after.dataBase64) {
        this.previewAfterUrl.set(
          `data:${after.mimeType || 'image/png'};base64,${after.dataBase64}`,
        );
      } else {
        this.previewAfterUrl.set('');
      }
      if (!this.previewBeforeUrl() || !this.previewAfterUrl()) {
        this.previewProblem.set(
          this.i18n.t('imageAnonymize.preview.unavailable'),
        );
      }
    } finally {
      this.previewLoading.set(false);
    }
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

  private rejectionNotice(rejected: readonly string[]): string {
    const extensions = [
      ...new Set(
        rejected.map((path) => fileExtension(path).toUpperCase() || 'UNKNOWN'),
      ),
    ];
    const count = rejected.length;
    const filesCopy =
      count === 1
        ? this.i18n.t('imageAnonymize.notice.filesOne')
        : this.i18n.t('imageAnonymize.notice.filesMany', { count });

    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('imageAnonymize.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('imageAnonymize.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }

    return `${filesCopy} ${extensionsCopy}`;
  }
}
