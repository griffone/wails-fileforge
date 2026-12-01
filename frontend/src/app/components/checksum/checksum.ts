import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  Check,
  Copy,
  FolderOpen,
  Hash,
  LucideAngularModule,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { ClipboardService } from '../../services/clipboard.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import { FileInfo, JobRequest, JobResultItem, Wails } from '../../services/wails';
import {
  fileName,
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

const CHECKSUM_TOOL_ID = 'tool.files.checksum';
const CHECKSUM_ROUTE = '/checksum';
const OPTIONS_SCHEMA_VERSION = 1;

/** Matches the backend cap, so the page never asks for a plan it will refuse. */
const MAX_INPUTS = 100;

type ChecksumAlgorithm = 'sha256' | 'sha1' | 'md5';
type ChecksumMode = 'generate' | 'verify';
type DigestBadge = 'verified' | 'mismatch' | 'failed';

type ChecksumOptions = {
  mode: ChecksumMode;
  algorithm: ChecksumAlgorithm;
  writeSidecar: boolean;
};

interface DigestRow {
  key: string;
  path: string;
  name: string;
  algorithm: string;
  digest: string;
  expected: string;
  message: string;
  badge: DigestBadge | null;
}

const ALGORITHMS: readonly ChecksumAlgorithm[] = ['sha256', 'sha1', 'md5'];

const ALGORITHM_LABELS: Record<ChecksumAlgorithm, TranslationKey> = {
  sha256: 'checksum.algorithm.sha256.label',
  sha1: 'checksum.algorithm.sha1.label',
  md5: 'checksum.algorithm.md5.label',
};

const ALGORITHM_HINTS: Record<ChecksumAlgorithm, TranslationKey> = {
  sha256: 'checksum.algorithm.sha256.hint',
  sha1: 'checksum.algorithm.sha1.hint',
  md5: 'checksum.algorithm.md5.hint',
};

const MODE_LABELS: Record<ChecksumMode, TranslationKey> = {
  generate: 'checksum.mode.generate.label',
  verify: 'checksum.mode.verify.label',
};

const MODE_HINTS: Record<ChecksumMode, TranslationKey> = {
  generate: 'checksum.mode.generate.hint',
  verify: 'checksum.mode.verify.hint',
};

function isAlgorithm(value: unknown): value is ChecksumAlgorithm {
  return ALGORITHMS.includes(value as ChecksumAlgorithm);
}

function isMode(value: unknown): value is ChecksumMode {
  return value === 'generate' || value === 'verify';
}

function defaultOptions(): ChecksumOptions {
  return { mode: 'generate', algorithm: 'sha256', writeSidecar: true };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ChecksumOptions> {
  const result: Partial<ChecksumOptions> = {};

  if (isMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (isAlgorithm(stored['algorithm'])) {
    result.algorithm = stored['algorithm'];
  }
  if (typeof stored['writeSidecar'] === 'boolean') {
    result.writeSidecar = stored['writeSidecar'];
  }

  return result;
}

/** Reads a string out of the free-form job item details without leaking `any`. */
function detailText(
  details: JobResultItem['details'],
  key: string,
): string {
  const value = details?.[key];

  return typeof value === 'string' ? value : '';
}

/**
 * Generate sha256sum-compatible sidecars or verify files against them.
 *
 * The page owns the mode, algorithm and sidecar form; intake, plan, run,
 * observation and verification come from the shared ToolRunController. The
 * digest list is page-owned because it reads the per-item details the shared
 * result card does not render.
 */
@Component({
  selector: 'app-checksum',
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
  templateUrl: './checksum.html',
  styleUrl: './checksum.css',
})
export class Checksum implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly clipboard = inject(ClipboardService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<ChecksumOptions>(
    this.preferences,
    {
      toolId: CHECKSUM_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: CHECKSUM_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    // Any regular file can be hashed.
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length > 0 && !this.overLimit(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'checksum.error.start',
      planFailed: 'checksum.error.plan',
      waiting: 'checksum.status.waiting',
      inspectFailed: 'checksum.error.inspect',
      statusMissing: 'checksum.error.status',
      cancelFailed: 'checksum.error.cancel',
      openFileFailed: 'checksum.error.openFile',
      revealFailed: 'checksum.error.openFolder',
    },
    notice: {
      rejectedOne: 'checksum.notice.rejectedOne',
      rejectedMany: 'checksum.notice.rejectedMany',
      duplicateOne: 'checksum.notice.duplicateOne',
      duplicateMany: 'checksum.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
      this.runMode.set(this.mode());
    },
  });

  readonly hashIcon = Hash;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly shieldAlertIcon = ShieldAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly copyIcon = Copy;
  readonly checkIcon = Check;

  readonly algorithms = ALGORITHMS;
  readonly modes: readonly ChecksumMode[] = ['generate', 'verify'];

  readonly mode = signal<ChecksumMode>('generate');
  readonly algorithm = signal<ChecksumAlgorithm>('sha256');
  readonly writeSidecar = signal(true);
  /** Explicit checksum file for verify mode; empty means the convention. */
  readonly sidecarPath = signal('');
  /** Mode of the last accepted run, so the result copy never drifts. */
  readonly runMode = signal<ChecksumMode>('generate');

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

  readonly copyMessage = signal('');
  readonly copiedKey = signal('');

  readonly overLimit = computed(
    () => this.selectedPaths().length > MAX_INPUTS,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  /** True while the visible result belongs to a verify run. */
  readonly verifyRun = computed(() => this.runMode() === 'verify');

  readonly verbPast = computed(() =>
    this.verifyRun() ? 'verified' : 'hashed',
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.overLimit() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('checksum.action.busy');
    }

    const count = this.selectedPaths().length;
    const verify = this.mode() === 'verify';
    if (count === 0) {
      return this.i18n.t(
        verify ? 'checksum.action.verify' : 'checksum.action.idle',
      );
    }
    if (count === 1) {
      return this.i18n.t(
        verify ? 'checksum.action.verifyOne' : 'checksum.action.generateOne',
      );
    }

    return this.i18n.t(
      verify ? 'checksum.action.verifyMany' : 'checksum.action.generateMany',
      { count },
    );
  });

  readonly outputBadge = computed(() => {
    const value = this.algorithmLabel(this.algorithm());
    const verify = this.mode() === 'verify';
    const detail = verify
      ? this.i18n.t('checksum.mode.verify.label')
      : this.writeSidecar()
        ? this.i18n.t('checksum.plan.title')
        : this.i18n.t('checksum.sidecar.digestOnly');

    return this.i18n.t('checksum.badge.summary', { value, detail });
  });

  readonly destinationLabel = computed(() =>
    this.mode() === 'verify'
      ? this.sidecarPath().trim() ||
        this.i18n.t('checksum.destination.convention')
      : this.outputDir().trim() ||
        this.i18n.t('checksum.destination.original'),
  );

  readonly isDefaultDestination = computed(() =>
    this.mode() === 'verify'
      ? this.sidecarPath().trim().length === 0
      : this.outputDir().trim().length === 0,
  );

  readonly planTitle = computed(() => {
    if (this.mode() === 'verify') {
      return this.i18n.t('checksum.plan.titleVerify');
    }

    return this.i18n.t(
      this.writeSidecar() ? 'checksum.plan.title' : 'checksum.plan.titleDigest',
    );
  });

  readonly planSub = computed(() => {
    if (this.mode() === 'verify') {
      return this.i18n.t('checksum.plan.subVerify');
    }

    return this.i18n.t(
      this.writeSidecar() ? 'checksum.plan.sub' : 'checksum.plan.subDigest',
    );
  });

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('checksum.helper.addFile');
    }
    if (this.overLimit()) {
      return this.i18n.t('checksum.helper.overLimit');
    }

    return '';
  });

  readonly limitNotice = computed(() =>
    this.overLimit()
      ? this.i18n.t('checksum.intake.overLimit', {
          selected: this.selectedPaths().length,
          over: this.selectedPaths().length - MAX_INPUTS,
          limit: MAX_INPUTS,
        })
      : this.i18n.t('checksum.intake.limit', { count: MAX_INPUTS }),
  );

  readonly digestRows = computed<DigestRow[]>(() => {
    const job = this.terminalJob();
    if (!job) {
      return [];
    }

    const verifyRun = this.verifyRun();

    return (job.items ?? []).map((item, index) => {
      const algorithm = detailText(item.details, 'algorithm');
      const digest = detailText(item.details, 'digest');
      const expected = detailText(item.details, 'expectedDigest');
      const mismatch = isChecksumMismatch(item);
      const badge: DigestBadge | null = mismatch
        ? 'mismatch'
        : !item.success
          ? 'failed'
          : verifyRun
            ? 'verified'
            : null;

      return {
        key: `${item.inputPath}|${algorithm}|${index}`,
        path: item.inputPath,
        name: fileName(item.inputPath),
        algorithm: algorithm || this.algorithm(),
        digest,
        expected,
        message: item.message,
        badge,
      };
    });
  });

  ngOnInit(): void {
    this.restoreOptions();
    this.job.takePendingDrop(CHECKSUM_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  algorithmLabel(algorithm: string): string {
    return isAlgorithm(algorithm)
      ? this.i18n.t(ALGORITHM_LABELS[algorithm])
      : algorithm.toUpperCase();
  }

  algorithmHint(algorithm: ChecksumAlgorithm): string {
    return this.i18n.t(ALGORITHM_HINTS[algorithm]);
  }

  modeLabel(mode: ChecksumMode): string {
    return this.i18n.t(MODE_LABELS[mode]);
  }

  modeHint(mode: ChecksumMode): string {
    return this.i18n.t(MODE_HINTS[mode]);
  }

  badgeLabel(badge: DigestBadge): string {
    switch (badge) {
      case 'verified':
        return this.i18n.t('checksum.results.verified');
      case 'mismatch':
        return this.i18n.t('checksum.results.mismatch');
      default:
        return this.i18n.t('checksum.results.failed');
    }
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  onPathsSelected(paths: string[]): void {
    this.copyMessage.set('');
    this.copiedKey.set('');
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

  selectMode(mode: ChecksumMode): void {
    if (mode === this.mode()) {
      return;
    }

    this.mode.set(mode);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  selectAlgorithm(algorithm: ChecksumAlgorithm): void {
    if (algorithm === this.algorithm()) {
      return;
    }

    this.algorithm.set(algorithm);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onSidecarToggle(event: Event): void {
    const checked = (event.target as HTMLInputElement | null)?.checked ?? true;
    this.writeSidecar.set(checked);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  async chooseOutputFolder(): Promise<void> {
    if (this.mode() === 'verify') {
      await this.chooseSidecarFile();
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

  async chooseSidecarFile(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.sidecarPath.set(path);
    this.actionMessage.set('');
    await this.job.refreshPlan();
  }

  useConventionalSidecars(): void {
    if (this.sidecarPath() === '') {
      return;
    }
    this.sidecarPath.set('');
    void this.job.refreshPlan();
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
    this.runMode.set(this.mode());
    this.copyMessage.set('');
    this.copiedKey.set('');
    this.restoreOptions();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  async copyDigest(row: DigestRow): Promise<void> {
    if (!row.digest) {
      return;
    }

    const copied = await this.clipboard.writeText(row.digest);
    this.copiedKey.set(copied ? row.key : '');
    this.copyMessage.set(
      copied
        ? this.i18n.t('checksum.results.copied')
        : this.i18n.t('checksum.results.copyFailed'),
    );
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (info.kind && info.kind !== 'other') {
      parts.push(info.kind);
    }

    return parts.join(' · ');
  }

  private currentOptions(): ChecksumOptions {
    return {
      mode: this.mode(),
      algorithm: this.algorithm(),
      writeSidecar: this.writeSidecar(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.mode.set(options.mode);
    this.algorithm.set(options.algorithm);
    this.writeSidecar.set(options.writeSidecar);
    if (options.mode === 'verify') {
      this.sidecarPath.set('');
    }
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const verify = this.mode() === 'verify';
    const options: Record<string, unknown> = {
      mode: this.mode(),
      algorithms: [this.algorithm()],
      writeSidecar: verify ? false : this.writeSidecar(),
    };

    if (verify && this.sidecarPath().trim()) {
      options['sidecarPath'] = this.sidecarPath().trim();
    }

    return {
      toolId: CHECKSUM_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: verify ? '' : this.outputDir(),
      options,
    };
  }
}

function isChecksumMismatch(item: JobResultItem): boolean {
  const codes = [item.error?.detail_code, item.error?.code];

  return codes.some((code) => code === 'CHECKSUM_MISMATCH');
}
