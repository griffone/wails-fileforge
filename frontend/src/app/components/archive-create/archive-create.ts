import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  Archive,
  FolderOpen,
  FolderPlus,
  LockKeyhole,
  LucideAngularModule,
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
import { fileName, formatBytes } from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const ARCHIVE_TOOL_ID = 'tool.files.archive';
const ARCHIVE_ROUTE = '/archive-create';
const OPTIONS_SCHEMA_VERSION = 1;

/** Matches the backend queue cap so the page never asks for a plan it refuses. */
const MAX_INPUTS = 1000;

type ArchiveFormat = 'zip' | 'tar' | 'tar.gz' | '7z';

type ArchiveCreateOptions = {
  format: ArchiveFormat;
  level: number;
  includeHidden: boolean;
  followSymlinks: boolean;
};

const FORMATS: readonly ArchiveFormat[] = ['zip', 'tar', 'tar.gz', '7z'];

const FORMAT_LABELS: Record<ArchiveFormat, TranslationKey> = {
  zip: 'archiveCreate.format.zip.label',
  tar: 'archiveCreate.format.tar.label',
  'tar.gz': 'archiveCreate.format.targz.label',
  '7z': 'archiveCreate.format.7z.label',
};

const FORMAT_HINTS: Record<ArchiveFormat, TranslationKey> = {
  zip: 'archiveCreate.format.zip.hint',
  tar: 'archiveCreate.format.tar.hint',
  'tar.gz': 'archiveCreate.format.targz.hint',
  '7z': 'archiveCreate.format.7z.hint',
};

const LEVELS: readonly number[] = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9];

function isFormat(value: unknown): value is ArchiveFormat {
  return FORMATS.includes(value as ArchiveFormat);
}

function defaultOptions(): ArchiveCreateOptions {
  return {
    format: 'zip',
    level: 6,
    includeHidden: true,
    followSymlinks: false,
  };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ArchiveCreateOptions> {
  const result: Partial<ArchiveCreateOptions> = {};
  if (isFormat(stored['format'])) {
    result.format = stored['format'];
  }
  if (
    typeof stored['level'] === 'number' &&
    stored['level'] >= 0 &&
    stored['level'] <= 9
  ) {
    result.level = stored['level'];
  }
  if (typeof stored['includeHidden'] === 'boolean') {
    result.includeHidden = stored['includeHidden'];
  }
  if (typeof stored['followSymlinks'] === 'boolean') {
    result.followSymlinks = stored['followSymlinks'];
  }

  return result;
}

function numberOption(
  options: Record<string, unknown> | undefined,
  key: string,
): number {
  const value = options?.[key];

  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

/**
 * Create one archive from a queue of files and folders. ZIP, TAR and TAR.GZ are
 * native; 7z and AES-256 ZIP need the optional 7-Zip engine, so the engine
 * capability decides whether those controls are offered at all.
 */
@Component({
  selector: 'app-archive-create',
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
  templateUrl: './archive-create.html',
  styleUrl: './archive-create.css',
})
export class ArchiveCreate implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<ArchiveCreateOptions>(
    this.preferences,
    {
      toolId: ARCHIVE_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: ARCHIVE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length > 0 && !this.overLimit(),
    canRun: () => this.canRun(),
    extraBlocked: () => this.passwordMismatch(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'archiveCreate.error.start',
      planFailed: 'archiveCreate.error.plan',
      waiting: 'archiveCreate.status.waiting',
      inspectFailed: 'archiveCreate.error.inspect',
      statusMissing: 'archiveCreate.error.status',
      cancelFailed: 'archiveCreate.error.cancel',
      openFileFailed: 'archiveCreate.error.openFile',
      revealFailed: 'archiveCreate.error.openFolder',
    },
    notice: {
      rejectedOne: 'archiveCreate.notice.rejectedOne',
      rejectedMany: 'archiveCreate.notice.rejectedMany',
      duplicateOne: 'archiveCreate.notice.duplicateOne',
      duplicateMany: 'archiveCreate.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly archiveIcon = Archive;
  readonly folderIcon = FolderOpen;
  readonly folderPlusIcon = FolderPlus;
  readonly lockIcon = LockKeyhole;
  readonly alertIcon = TriangleAlert;
  readonly closeIcon = X;

  readonly formats = FORMATS;
  readonly levels = LEVELS;

  readonly format = signal<ArchiveFormat>('zip');
  readonly level = signal(6);
  readonly includeHidden = signal(true);
  readonly followSymlinks = signal(false);
  readonly password = signal('');
  readonly confirmPassword = signal('');
  readonly encryptHeaders = signal(false);
  readonly engineAvailable = signal(false);
  readonly capabilitiesLoading = signal(true);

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

  readonly notice = this.job.notice;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;

  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  readonly overLimit = computed(
    () => this.selectedPaths().length > MAX_INPUTS,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canEncrypt = computed(() => this.engineAvailable());

  readonly passwordMismatch = computed(
    () =>
      this.password().length > 0 &&
      this.password() !== this.confirmPassword(),
  );

  readonly levelApplies = computed(
    () => this.format() === 'zip' || this.format() === '7z',
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.overLimit() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling() &&
      !this.passwordMismatch(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('archiveCreate.action.busy');
    }

    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('archiveCreate.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('archiveCreate.action.one');
    }

    return this.i18n.t('archiveCreate.action.many', { count });
  });

  readonly planTitle = computed(() => this.i18n.t('archiveCreate.plan.title'));

  readonly planSub = computed(() =>
    this.i18n.t('archiveCreate.plan.sub', {
      format: this.formatLabel(this.format()),
      level: this.levelApplies() ? this.level() : this.i18n.t('archiveCreate.level.default'),
    }),
  );

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('archiveCreate.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('archiveCreate.helper.add');
    }
    if (this.overLimit()) {
      return this.i18n.t('archiveCreate.helper.overLimit');
    }
    if (this.passwordMismatch()) {
      return this.i18n.t('archiveCreate.password.mismatch');
    }
    if (this.format() === '7z' && !this.engineAvailable()) {
      return this.i18n.t('archiveCreate.engine.required');
    }

    return '';
  });

  readonly limitNotice = computed(() =>
    this.overLimit()
      ? this.i18n.t('archiveCreate.intake.overLimit', {
          selected: this.selectedPaths().length,
          limit: MAX_INPUTS,
        })
      : this.i18n.t('archiveCreate.intake.limit', { count: MAX_INPUTS }),
  );

  readonly planSummary = computed(() => {
    const plan = this.plan();
    if (!plan) {
      return null;
    }
    const entryCount = numberOption(plan.effectiveOptions, 'entryCount');
    const totalBytes = numberOption(plan.effectiveOptions, 'totalBytes');
    const encrypted = plan.effectiveOptions?.['encrypted'] === true;

    return {
      entries: this.i18n.t('archiveCreate.summary.entries', { count: entryCount }),
      size: this.i18n.t('archiveCreate.summary.size', {
        size: formatBytes(totalBytes),
      }),
      encrypted: encrypted
        ? this.i18n.t('archiveCreate.summary.encrypted')
        : '',
    };
  });

  ngOnInit(): void {
    this.restoreOptions();
    void this.loadCapabilities();
    this.job.takePendingDrop(ARCHIVE_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  formatLabel(format: ArchiveFormat): string {
    return this.i18n.t(FORMAT_LABELS[format]);
  }

  formatHint(format: ArchiveFormat): string {
    return this.i18n.t(FORMAT_HINTS[format]);
  }

  levelLabel(level: number): string {
    if (level === 0) {
      return this.i18n.t('archiveCreate.level.store');
    }

    return this.i18n.t('archiveCreate.level.value', { level });
  }

  formatDisabled(format: ArchiveFormat): boolean {
    return format === '7z' && !this.engineAvailable();
  }

  fileCountLabel(): string {
    return this.i18n.t('archiveCreate.intake.count', {
      count: this.selectedPaths().length,
    });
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

  async chooseFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (directory) {
      this.job.onPathsSelected([directory]);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  selectFormat(format: ArchiveFormat): void {
    if (format === this.format() || this.formatDisabled(format)) {
      return;
    }
    this.format.set(format);
    if (format !== '7z') {
      this.encryptHeaders.set(false);
    }
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onLevelChange(event: Event): void {
    const value = Number((event.target as HTMLSelectElement | null)?.value);
    if (!Number.isFinite(value) || value < 0 || value > 9) {
      return;
    }
    this.level.set(Math.trunc(value));
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onIncludeHiddenToggle(event: Event): void {
    this.includeHidden.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onFollowSymlinksToggle(event: Event): void {
    this.followSymlinks.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onEncryptHeadersToggle(event: Event): void {
    this.encryptHeaders.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.actionMessage.set('');
  }

  onPassword(event: Event): void {
    this.password.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onConfirmPassword(event: Event): void {
    this.confirmPassword.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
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

  useInputFolder(): void {
    if (this.outputDir() === '') {
      return;
    }
    this.outputDir.set('');
    void this.job.refreshPlan();
  }

  async run(): Promise<void> {
    await this.job.run();
    // The request already copied the values; nothing keeps them in the page.
    this.password.set('');
    this.confirmPassword.set('');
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
    if (planned) {
      await this.job.run();
    }
  }

  reset(): void {
    this.job.reset();
    this.password.set('');
    this.confirmPassword.set('');
    this.restoreOptions();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private currentOptions(): ArchiveCreateOptions {
    return {
      format: this.format(),
      level: this.level(),
      includeHidden: this.includeHidden(),
      followSymlinks: this.followSymlinks(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.format.set(options.format);
    this.level.set(options.level);
    this.includeHidden.set(options.includeHidden);
    this.followSymlinks.set(options.followSymlinks);
    this.password.set('');
    this.confirmPassword.set('');
    this.encryptHeaders.set(false);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const options: Record<string, unknown> = {
      format: this.format(),
      level: this.level(),
      includeHidden: this.includeHidden(),
      followSymlinks: this.followSymlinks(),
    };
    if (this.canEncrypt() && this.password().length > 0) {
      options['password'] = this.password();
      options['encryptHeaders'] =
        this.format() === '7z' ? this.encryptHeaders() : false;
    }

    return {
      toolId: ARCHIVE_TOOL_ID,
      mode: 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options,
    };
  }

  private async loadCapabilities(): Promise<void> {
    this.capabilitiesLoading.set(true);
    try {
      const response = await this.wailsService.getLocalCapabilities();
      const row = response.checks?.find((check) => check.id === 'sevenzip');
      this.engineAvailable.set(!!row?.available);
    } catch {
      this.engineAvailable.set(false);
    } finally {
      this.capabilitiesLoading.set(false);
    }
  }

  private describeFileInfo(info: FileInfo): string {
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      return formatBytes(info.sizeBytes);
    }

    return fileName(info.path);
  }
}
