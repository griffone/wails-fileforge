import {
  Component,
  OnDestroy,
  OnInit,
  computed,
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
import { fileExtension, formatBytes } from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const ANONYMIZE_TOOL_ID = 'tool.video.anonymize';
const PLAN_DEBOUNCE_MS = 250;
const OPTIONS_SCHEMA_VERSION = 1;
const DEFAULT_OCR_LANGUAGES = ['eng', 'spa'];
const SUPPORTED_VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv']);
const METHODS = ['blur', 'mosaic'] as const;
const FRAME_STEPS = [1, 2, 3, 5, 10] as const;

type AnonymizeMethod = (typeof METHODS)[number];
type FrameStep = (typeof FRAME_STEPS)[number];

type VideoAnonymizeOptions = {
  frameStep: FrameStep;
  method: AnonymizeMethod;
  strength: number;
  scoreThreshold: number;
  expand: number;
};

function defaultOptions(): VideoAnonymizeOptions {
  return {
    frameStep: 3,
    method: 'blur',
    strength: 50,
    scoreThreshold: 0.6,
    expand: 0.15,
  };
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<VideoAnonymizeOptions> {
  const result: Partial<VideoAnonymizeOptions> = {};

  const frameStep = Number(stored['frameStep']);
  if (FRAME_STEPS.some((option) => option === frameStep)) {
    result.frameStep = frameStep as FrameStep;
  }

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
  selector: 'app-video-anonymize',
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
  templateUrl: './video-anonymize.html',
  styleUrl: './video-anonymize.css',
})
export class VideoAnonymize implements OnDestroy, OnInit {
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
      SUPPORTED_VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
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
      start: 'videoAnonymize.error.start',
      planFailed: 'videoAnonymize.error.plan',
      waiting: 'videoAnonymize.status.waiting',
      inspectFailed: 'videoAnonymize.error.inspect',
      statusMissing: 'videoAnonymize.error.status',
      cancelFailed: 'videoAnonymize.error.cancel',
      openFileFailed: 'videoAnonymize.error.openFile',
      revealFailed: 'videoAnonymize.error.openFolder',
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
  readonly frameSteps = FRAME_STEPS;
  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;

  readonly frameStep = signal<FrameStep>(3);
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
      status?.installing && event && !event.done
        ? event.percent
        : (status?.percent ?? 0);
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
        title: this.i18n.t('videoAnonymize.pack.checkErrorTitle'),
        detail: this.i18n.t('videoAnonymize.pack.checkErrorDetail'),
      };
    }
    const anyReady = this.engineReady() || this.modelReady();
    return {
      title: anyReady
        ? this.i18n.t('videoAnonymize.pack.needsRepairTitle')
        : this.i18n.t('videoAnonymize.pack.missingTitle'),
      detail: this.i18n.t('videoAnonymize.pack.detail', {
        size: this.i18n.t('videoAnonymize.pack.size'),
      }),
    };
  });

  readonly packBadge = computed(() =>
    this.packReady()
      ? this.i18n.t('videoAnonymize.pack.badge.ready')
      : this.i18n.t('videoAnonymize.pack.badge.missing'),
  );

  readonly samplingNotice = computed(() =>
    this.i18n.t('videoAnonymize.threat.sampling', { step: this.frameStep() }),
  );

  readonly strengthLabel = computed(() => `${Math.round(this.strength())}`);
  readonly thresholdLabel = computed(() => this.scoreThreshold().toFixed(2));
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
      return this.i18n.t('videoAnonymize.action.anonymizing');
    }
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoAnonymize.action.anonymize');
    }
    return this.i18n.t('videoAnonymize.action.anonymizeOne');
  });

  readonly helper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoAnonymize.helper.addVideo');
    }
    if (this.toolchainChecking()) {
      return this.i18n.t('videoAnonymize.helper.checking');
    }
    if (!this.packReady()) {
      return this.i18n.t('videoAnonymize.helper.notReady');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('videoAnonymize.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly verdict = computed<string | null>(() => {
    const job = this.terminalJob();
    if (!job) {
      return null;
    }
    const item = (job.items ?? []).find(
      (candidate) => candidate.success && candidate.message?.trim(),
    );
    return item ? item.message.trim() : null;
  });

  ngOnInit(): void {
    this.restoreOptions();
    void this.refreshToolchain();
    this.job.takePendingDrop('/video-anonymize');
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  onPathsSelected(paths: string[]): void {
    // One video per run: the pipeline decodes every frame, so a batch would
    // serialize several long passes behind one progress bar.
    this.job.onPathsSelected(paths.slice(-1));
  }

  async chooseFile(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    if (paths.length > 0) {
      this.onPathsSelected(paths);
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

  onFrameStepChange(event: Event): void {
    const value = Number((event.target as HTMLSelectElement | null)?.value ?? '');
    if (!FRAME_STEPS.some((option) => option === value)) {
      return;
    }
    this.frameStep.set(value as FrameStep);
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

  private currentOptions(): VideoAnonymizeOptions {
    return {
      frameStep: this.frameStep(),
      method: this.method(),
      strength: Math.round(this.strength()),
      scoreThreshold: this.scoreThreshold(),
      expand: this.expand(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.frameStep.set(options.frameStep);
    this.method.set(options.method);
    this.strength.set(options.strength);
    this.scoreThreshold.set(options.scoreThreshold);
    this.expand.set(options.expand);
  }

  private applyRequestOptions(request: JobRequest): void {
    const options = request.options ?? {};
    const frameStep = Number(options['frameStep']);
    if (FRAME_STEPS.some((option) => option === frameStep)) {
      this.frameStep.set(frameStep as FrameStep);
    }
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
    return {
      toolId: ANONYMIZE_TOOL_ID,
      mode: 'single',
      inputPaths: [...this.selectedPaths()],
      outputDir: this.outputDir(),
      options: {
        frameStep: this.frameStep(),
        method: this.method(),
        strength: Math.round(this.strength()),
        scoreThreshold: this.scoreThreshold(),
        expand: this.expand(),
      },
    };
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.durationSeconds === 'number' && info.durationSeconds > 0) {
      const seconds = Math.round(info.durationSeconds);
      parts.push(`${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`);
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
        ? this.i18n.t('videoAnonymize.notice.filesOne')
        : this.i18n.t('videoAnonymize.notice.filesMany', { count });

    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('videoAnonymize.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('videoAnonymize.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }

    return `${filesCopy} ${extensionsCopy} ${this.i18n.t('videoAnonymize.notice.single')}`;
  }
}
