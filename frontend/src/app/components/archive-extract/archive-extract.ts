import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import {
  ArchiveRestore,
  FolderOpen,
  LockKeyhole,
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
import { fileName, formatBytes } from '../../utils/format';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const EXTRACT_TOOL_ID = 'tool.files.extract';
const EXTRACT_ROUTE = '/archive-extract';

type ExtractMode = 'extract' | 'test';

const MODES: readonly ExtractMode[] = ['extract', 'test'];

const MODE_LABELS: Record<ExtractMode, TranslationKey> = {
  extract: 'archiveExtract.mode.extract.label',
  test: 'archiveExtract.mode.test.label',
};

const MODE_HINTS: Record<ExtractMode, TranslationKey> = {
  extract: 'archiveExtract.mode.extract.hint',
  test: 'archiveExtract.mode.test.hint',
};

function numberOption(
  options: Record<string, unknown> | undefined,
  key: string,
): number {
  const value = options?.[key];

  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

/**
 * Extract or integrity-test one archive. The archive format is detected from
 * content, not the extension; ZIP, TAR and TAR.GZ are native, while 7z, RAR,
 * split volumes and encrypted ZIP need the optional 7-Zip engine.
 */
@Component({
  selector: 'app-archive-extract',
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
  templateUrl: './archive-extract.html',
  styleUrl: './archive-extract.css',
})
export class ArchiveExtract implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly job: ToolRunController = new ToolRunController({
    toolId: EXTRACT_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length === 1,
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    fileDialog: 'single',
    messages: {
      start: 'archiveExtract.error.start',
      planFailed: 'archiveExtract.error.plan',
      waiting: 'archiveExtract.status.waiting',
      inspectFailed: 'archiveExtract.error.inspect',
      statusMissing: 'archiveExtract.error.status',
      cancelFailed: 'archiveExtract.error.cancel',
      openFileFailed: 'archiveExtract.error.openFile',
      revealFailed: 'archiveExtract.error.openFolder',
    },
    notice: {
      rejectedOne: 'archiveExtract.notice.rejectedOne',
      rejectedMany: 'archiveExtract.notice.rejectedMany',
      duplicateOne: 'archiveExtract.notice.duplicateOne',
      duplicateMany: 'archiveExtract.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly archiveIcon = ArchiveRestore;
  readonly folderIcon = FolderOpen;
  readonly lockIcon = LockKeyhole;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly closeIcon = X;

  readonly modes = MODES;

  readonly mode = signal<ExtractMode>('extract');
  readonly password = signal('');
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

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('archiveExtract.action.busy');
    }
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('archiveExtract.action.idle');
    }

    return this.mode() === 'test'
      ? this.i18n.t('archiveExtract.action.test')
      : this.i18n.t('archiveExtract.action.extract');
  });

  readonly planTitle = computed(() =>
    this.mode() === 'test'
      ? this.i18n.t('archiveExtract.plan.titleTest')
      : this.i18n.t('archiveExtract.plan.title'),
  );

  readonly planSub = computed(() =>
    this.mode() === 'test'
      ? this.i18n.t('archiveExtract.plan.subTest')
      : this.i18n.t('archiveExtract.plan.sub'),
  );

  readonly destinationLabel = computed(() => {
    if (this.mode() === 'test') {
      return this.i18n.t('archiveExtract.destination.none');
    }

    const output = this.plan()?.outputs?.[0]?.outputPath ?? '';

    return output || this.i18n.t('archiveExtract.destination.pending');
  });

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('archiveExtract.helper.add');
    }

    return '';
  });

  readonly planWarnings = computed(() => this.plan()?.warnings ?? []);

  readonly planSummary = computed(() => {
    const plan = this.plan();
    if (!plan) {
      return null;
    }

    return {
      entries: this.i18n.t('archiveExtract.summary.entries', {
        count: numberOption(plan.effectiveOptions, 'entryCount'),
      }),
      files: this.i18n.t('archiveExtract.summary.files', {
        count: numberOption(plan.effectiveOptions, 'fileCount'),
      }),
      size: this.i18n.t('archiveExtract.summary.size', {
        size: formatBytes(numberOption(plan.effectiveOptions, 'totalBytes')),
      }),
      format: String(plan.effectiveOptions?.['format'] ?? '').toUpperCase(),
    };
  });

  ngOnInit(): void {
    void this.loadCapabilities();
    this.job.takePendingDrop(EXTRACT_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: ExtractMode): string {
    return this.i18n.t(MODE_LABELS[mode]);
  }

  modeHint(mode: ExtractMode): string {
    return this.i18n.t(MODE_HINTS[mode]);
  }

  /** The page accepts one archive: a new selection replaces the previous one. */
  onPathsSelected(paths: string[]): void {
    const selected = (Array.isArray(paths) ? paths : [])
      .map((path) => path.trim())
      .filter((path) => path.length > 0)
      .pop();
    if (!selected) {
      return;
    }

    this.job.replacePaths([selected]);
  }

  async chooseArchive(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path) {
      this.job.replacePaths([path]);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  selectMode(mode: ExtractMode): void {
    if (mode === this.mode()) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onPassword(event: Event): void {
    this.password.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  async chooseOutputFolder(): Promise<void> {
    if (this.mode() === 'test') {
      return;
    }
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    await this.job.refreshPlan();
  }

  async run(): Promise<void> {
    await this.job.run();
    // The request already copied the value; nothing keeps it in the page.
    this.password.set('');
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
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const options: Record<string, unknown> = { mode: this.mode() };
    if (this.password().length > 0) {
      options['password'] = this.password();
    }

    return {
      toolId: EXTRACT_TOOL_ID,
      mode: 'single',
      inputPaths: [...paths],
      outputDir: this.mode() === 'test' ? '' : this.outputDir(),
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
