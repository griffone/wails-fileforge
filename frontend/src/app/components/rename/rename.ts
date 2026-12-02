import {
  Component,
  ElementRef,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import {
  AlertTriangle,
  ArrowRight,
  FolderOpen,
  Info,
  LucideAngularModule,
  ShieldCheck,
  Type,
  X,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import {
  describeToolError,
  localizeToolError,
  ToolErrorCopy,
} from '../../services/tool-error';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import { fileName, formatBytes, formatCount } from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const RENAME_TOOL_ID = 'tool.files.rename';
const RENAME_ROUTE = '/rename';
const OPTIONS_SCHEMA_VERSION = 1;

type RenameCase = 'keep' | 'lower' | 'upper';
type RenameNormalize = 'NFC' | 'NFD' | 'none';

type RenameOptions = {
  template: string;
  start: number;
  step: number;
  pad: number;
  caseMode: RenameCase;
  normalize: RenameNormalize;
};

interface RenameToken {
  readonly token: string;
  readonly labelKey: TranslationKey;
  readonly hintKey: TranslationKey;
}

interface RenameRow {
  key: string;
  source: string;
  target: string;
  sourceName: string;
  targetName: string;
  changed: boolean;
  needsHop: boolean;
  warnings: string[];
  problem: string;
  problemCode: string;
}

const TOKENS: readonly RenameToken[] = [
  { token: '{name}', labelKey: 'rename.token.name', hintKey: 'rename.token.nameHint' },
  { token: '{ext}', labelKey: 'rename.token.ext', hintKey: 'rename.token.extHint' },
  { token: '{counter}', labelKey: 'rename.token.counter', hintKey: 'rename.token.counterHint' },
  { token: '{date}', labelKey: 'rename.token.date', hintKey: 'rename.token.dateHint' },
  { token: '{time}', labelKey: 'rename.token.time', hintKey: 'rename.token.timeHint' },
  { token: '{exifDate}', labelKey: 'rename.token.exifDate', hintKey: 'rename.token.exifDateHint' },
  { token: '{exifModel}', labelKey: 'rename.token.exifModel', hintKey: 'rename.token.exifModelHint' },
  { token: '{width}', labelKey: 'rename.token.width', hintKey: 'rename.token.widthHint' },
  { token: '{height}', labelKey: 'rename.token.height', hintKey: 'rename.token.heightHint' },
  { token: '{hash8}', labelKey: 'rename.token.hash8', hintKey: 'rename.token.hash8Hint' },
];

const CASES: readonly RenameCase[] = ['keep', 'lower', 'upper'];
const NORMALIZATIONS: readonly RenameNormalize[] = ['NFC', 'NFD', 'none'];

const CASE_LABELS: Record<RenameCase, TranslationKey> = {
  keep: 'rename.case.keep',
  lower: 'rename.case.lower',
  upper: 'rename.case.upper',
};

const NORMALIZE_LABELS: Record<RenameNormalize, TranslationKey> = {
  NFC: 'rename.normalize.nfc',
  NFD: 'rename.normalize.nfd',
  none: 'rename.normalize.none',
};

const PROBLEM_KEYS: Readonly<Record<string, TranslationKey>> = {
  RENAME_TEMPLATE_REQUIRED: 'rename.problem.templateRequired',
  RENAME_TEMPLATE_INVALID: 'rename.problem.templateInvalid',
  RENAME_TOKEN_UNKNOWN: 'rename.problem.tokenUnknown',
  RENAME_NAME_EMPTY: 'rename.problem.nameEmpty',
  RENAME_NAME_INVALID: 'rename.problem.nameInvalid',
  RENAME_NAME_RESERVED: 'rename.problem.nameReserved',
  RENAME_NAME_TOO_LONG: 'rename.problem.nameTooLong',
  RENAME_TARGET_EXISTS: 'rename.problem.targetExists',
  RENAME_DUPLICATE_TARGET: 'rename.problem.duplicateTarget',
  RENAME_DUPLICATE_INPUT: 'rename.problem.duplicateInput',
  RENAME_MIXED_DIRECTORIES: 'rename.problem.mixedDirectories',
  RENAME_INPUT_REQUIRED: 'rename.problem.inputRequired',
  RENAME_INPUT_NOT_FOUND: 'rename.problem.inputNotFound',
  RENAME_INPUT_UNSUPPORTED: 'rename.problem.inputUnsupported',
  RENAME_OPTION_INVALID: 'rename.problem.optionInvalid',
  RENAME_CASE_INVALID: 'rename.problem.caseInvalid',
  RENAME_NORMALIZE_INVALID: 'rename.problem.normalizeInvalid',
  RENAME_COUNTER_INVALID: 'rename.problem.counterInvalid',
  RENAME_PLAN_NOT_CONFIRMED: 'rename.problem.planNotConfirmed',
  RENAME_PLAN_STALE: 'rename.problem.planStale',
  RENAME_SOURCE_CHANGED: 'rename.problem.sourceChanged',
  RENAME_EXECUTION: 'rename.problem.execution',
  RENAME_VERIFY_FAILED: 'rename.problem.verifyFailed',
  RENAME_CANCELLED: 'rename.problem.cancelled',
  RENAME_PLAN_MISMATCH: 'rename.problem.planMismatch',
  RENAME_HASH_FAILED: 'rename.problem.hashFailed',
};

function defaultOptions(): RenameOptions {
  return {
    template: '',
    start: 1,
    step: 1,
    pad: 3,
    caseMode: 'keep',
    normalize: 'NFC',
  };
}

function isCase(value: unknown): value is RenameCase {
  return value === 'keep' || value === 'lower' || value === 'upper';
}

function isNormalize(value: unknown): value is RenameNormalize {
  return value === 'NFC' || value === 'NFD' || value === 'none';
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<RenameOptions> {
  const result: Partial<RenameOptions> = {};

  if (typeof stored['template'] === 'string') {
    result.template = stored['template'];
  }
  for (const key of ['start', 'step', 'pad'] as const) {
    const value = stored[key];
    if (typeof value === 'number' && Number.isFinite(value)) {
      result[key] = Math.trunc(value);
    }
  }
  if (isCase(stored['caseMode'])) {
    result.caseMode = stored['caseMode'];
  }
  if (isNormalize(stored['normalize'])) {
    result.normalize = stored['normalize'];
  }

  return result;
}

function stringValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function numberValue(value: unknown): number {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return Math.trunc(value);
  }

  return 0;
}

function warningsValue(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === 'string')
    : [];
}

function renameRowsFromPlan(
  effective: Record<string, unknown> | undefined,
): RenameRow[] {
  const raw = effective?.['renames'];
  if (!Array.isArray(raw)) {
    return [];
  }

  const rows: RenameRow[] = [];
  for (const [index, item] of raw.entries()) {
    if (!item || typeof item !== 'object') {
      continue;
    }
    const record = item as Record<string, unknown>;
    const source = stringValue(record['source']);
    const target = stringValue(record['target']);
    if (!source || !target) {
      continue;
    }
    rows.push({
      key: `${index}:${source}`,
      source,
      target,
      sourceName: stringValue(record['sourceName']) || fileName(source),
      targetName: stringValue(record['targetName']) || fileName(target),
      changed: record['changed'] === true,
      needsHop: record['needsHop'] === true,
      warnings: warningsValue(record['warnings']),
      problem: stringValue(record['problem']),
      problemCode: stringValue(record['problemCode']),
    });
  }

  return rows;
}

/**
 * Rename files in place from a template.
 *
 * The page owns the template model and the preview table. Planning, running,
 * observation and verification come from the shared ToolRunController; the
 * server refuses a run unless the request carries the confirmation hash the
 * preview produced, so the dialog and the backend gate agree.
 */
@Component({
  selector: 'app-rename',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    ResultCard,
    JobCard,
  ],
  templateUrl: './rename.html',
  styleUrl: './rename.css',
})
export class Rename implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly templateInput =
    viewChild<ElementRef<HTMLInputElement>>('templateInput');
  private readonly confirmDialog =
    viewChild<ElementRef<HTMLElement>>('confirmDialog');

  private readonly settings = createToolOptions<RenameOptions>(
    this.preferences,
    {
      toolId: RENAME_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: RENAME_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    // Any regular file can be renamed.
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length > 0 && this.template().trim() !== '',
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'rename.error.start',
      planFailed: 'rename.error.plan',
      waiting: 'rename.status.waiting',
      inspectFailed: 'rename.error.inspect',
      statusMissing: 'rename.error.status',
      cancelFailed: 'rename.error.cancel',
      openFileFailed: 'rename.error.openFile',
      revealFailed: 'rename.error.openFolder',
    },
    notice: {
      rejectedOne: 'rename.notice.rejectedOne',
      rejectedMany: 'rename.notice.rejectedMany',
      duplicateOne: 'rename.notice.duplicateOne',
      duplicateMany: 'rename.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly alertIcon = AlertTriangle;
  readonly arrowIcon = ArrowRight;
  readonly folderIcon = FolderOpen;
  readonly infoIcon = Info;
  readonly shieldIcon = ShieldCheck;
  readonly typeIcon = Type;
  readonly closeIcon = X;

  readonly tokens = TOKENS;
  readonly cases = CASES;
  readonly normalizations = NORMALIZATIONS;

  readonly template = signal('');
  readonly start = signal(1);
  readonly step = signal(1);
  readonly pad = signal(3);
  readonly caseMode = signal<RenameCase>('keep');
  readonly normalize = signal<RenameNormalize>('NFC');

  readonly confirmOpen = signal(false);

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly plan = this.job.plan;
  readonly planError = this.job.planError;
  readonly planLoading = this.job.planLoading;

  readonly jobResult = this.job.jobResult;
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

  readonly rows = computed<RenameRow[]>(() =>
    renameRowsFromPlan(this.plan()?.effectiveOptions),
  );

  readonly collisions = computed(() => {
    const plan = this.plan();
    if (!plan) {
      return 0;
    }
    const marked = this.rows().filter((row) => row.problem !== '');
    if (marked.length > 0) {
      return marked.length;
    }

    return plan.success === false ? 1 : 0;
  });

  readonly changedCount = computed(
    () => this.rows().filter((row) => row.changed && row.problem === '').length,
  );

  readonly planBlocked = computed(
    () => this.plan()?.success === false || this.collisions() > 0,
  );

  readonly planErrorCopy = computed<ToolErrorCopy | null>(() => {
    const error = this.planError();
    if (!error) {
      return null;
    }
    const copy = describeToolError(
      error,
      this.i18n.t('rename.error.plan'),
    );
    const localized = localizeToolError((key) => this.i18n.t(key), copy);
    const mapped = this.problemKey(error.detail_code ?? '');
    if (mapped) {
      return {
        ...localized,
        kind: 'generic',
        title: this.i18n.t('rename.error.planTitle'),
        description: this.i18n.t(mapped),
      };
    }

    return localized;
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.template().trim() !== '' &&
      this.plan()?.success === true &&
      this.changedCount() > 0 &&
      this.collisions() === 0 &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('rename.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('rename.action.planning');
    }
    const count = this.changedCount();
    if (count === 0) {
      return this.i18n.t('rename.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('rename.action.one');
    }

    return this.i18n.t('rename.action.many', { count });
  });

  readonly fileCountLabel = computed(() =>
    formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    ),
  );

  readonly changedLabel = computed(() =>
    formatCount(
      this.changedCount(),
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    ),
  );

  readonly collisionLabel = computed(() =>
    formatCount(
      this.collisions(),
      this.i18n.t('rename.preview.collisionOne'),
      this.i18n.t('rename.preview.collisionMany'),
    ),
  );

  readonly confirmBody = computed(() =>
    this.i18n.t('rename.confirm.body', { files: this.changedLabel() }),
  );

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('rename.helper.addFile');
    }
    if (this.template().trim() === '') {
      return this.i18n.t('rename.helper.addTemplate');
    }
    if (this.planLoading()) {
      return this.i18n.t('rename.helper.planning');
    }
    if (this.collisions() > 0) {
      return this.i18n.t('rename.helper.collisions');
    }
    if (this.plan()?.success === true && this.changedCount() === 0) {
      return this.i18n.t('rename.helper.unchanged');
    }

    return '';
  });

  ngOnInit(): void {
    this.restoreOptions();
    this.job.takePendingDrop(RENAME_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  caseLabel(value: RenameCase): string {
    return this.i18n.t(CASE_LABELS[value]);
  }

  normalizeLabel(value: RenameNormalize): string {
    return this.i18n.t(NORMALIZE_LABELS[value]);
  }

  problemText(row: RenameRow): string {
    const key = this.problemKey(row.problemCode);
    if (key) {
      return this.i18n.t(key);
    }

    return row.problem;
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
    this.confirmOpen.set(false);
    this.job.clear();
  }

  removeFile(path: string): void {
    this.confirmOpen.set(false);
    this.job.removeFile(path);
  }

  onTemplateInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.applyTemplate(value);
  }

  insertToken(token: string): void {
    const input = this.templateInput()?.nativeElement;
    const current = this.template();
    const start = input?.selectionStart ?? current.length;
    const end = input?.selectionEnd ?? current.length;
    const next = `${current.slice(0, start)}${token}${current.slice(end)}`;
    this.applyTemplate(next);

    queueMicrotask(() => {
      if (!input) {
        return;
      }
      input.focus();
      const caret = start + token.length;
      input.setSelectionRange(caret, caret);
    });
  }

  selectCase(value: RenameCase): void {
    if (this.caseMode() === value) {
      return;
    }
    this.caseMode.set(value);
    this.optionsChanged();
  }

  selectNormalize(value: RenameNormalize): void {
    if (this.normalize() === value) {
      return;
    }
    this.normalize.set(value);
    this.optionsChanged();
  }

  onCounterInput(field: 'start' | 'step' | 'pad', event: Event): void {
    const raw = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(raw)) {
      return;
    }
    const value = Math.max(0, Math.trunc(raw));
    if (field === 'start') {
      this.start.set(value);
    } else if (field === 'step') {
      this.step.set(Math.max(1, value));
    } else {
      this.pad.set(Math.max(1, Math.min(12, value)));
    }
    this.optionsChanged();
  }

  requestRun(): void {
    if (!this.canRun()) {
      return;
    }
    this.confirmOpen.set(true);
    queueMicrotask(() => this.confirmDialog()?.nativeElement.focus());
  }

  cancelConfirm(): void {
    this.confirmOpen.set(false);
  }

  async confirmRun(): Promise<void> {
    if (!this.canRun()) {
      this.confirmOpen.set(false);
      return;
    }
    this.confirmOpen.set(false);
    await this.job.run();
  }

  async onOpen(path: string): Promise<void> {
    await this.job.openPath(path);
  }

  async onReveal(path: string): Promise<void> {
    await this.job.revealPath(path);
  }

  async cancel(): Promise<void> {
    await this.job.cancel();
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
    this.confirmOpen.set(false);
    this.job.reset();
    this.restoreOptions();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.confirmOpen.set(false);
    this.job.adoptRunAgain(event);
  }

  private applyTemplate(value: string): void {
    if (this.template() === value) {
      return;
    }
    this.template.set(value);
    this.optionsChanged();
  }

  private optionsChanged(): void {
    this.confirmOpen.set(false);
    this.job.schedulePlanRefresh(150);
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

  private currentOptions(): RenameOptions {
    return {
      template: this.template(),
      start: this.start(),
      step: this.step(),
      pad: this.pad(),
      caseMode: this.caseMode(),
      normalize: this.normalize(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.template.set(options.template);
    this.start.set(options.start);
    this.step.set(options.step);
    this.pad.set(options.pad);
    this.caseMode.set(options.caseMode);
    this.normalize.set(options.normalize);
  }

  private confirmPlan(): string {
    const plan = this.job.plan();
    if (!plan || plan.success !== true) {
      return '';
    }
    const hash = plan.effectiveOptions?.['confirmPlan'];
    return typeof hash === 'string' ? hash : '';
  }

  private problemKey(code: string): TranslationKey | null {
    const key = PROBLEM_KEYS[code];
    return key ?? null;
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: RENAME_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      // Rename works in place; the backend refuses a destination.
      outputDir: '',
      options: {
        template: this.template(),
        start: this.start(),
        step: this.step(),
        pad: this.pad(),
        case: this.caseMode(),
        normalize: this.normalize(),
        confirmPlan: this.confirmPlan(),
      },
    };
  }
}
