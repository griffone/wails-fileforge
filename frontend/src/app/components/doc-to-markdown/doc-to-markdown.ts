import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  FileText,
  FolderOpen,
  LucideAngularModule,
  ScanText,
  TriangleAlert,
  X,
} from 'lucide-angular';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import {
  FileInfo,
  JobRequest,
  JobResultItem,
  Wails,
} from '../../services/wails';
import { fileExtension, fileName, formatBytes } from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const DOC_TO_MARKDOWN_TOOL_ID = 'tool.doc.to_markdown';
const DOC_TO_MARKDOWN_ROUTE = '/doc-to-markdown';
const OPTIONS_SCHEMA_VERSION = 1;

const MAX_PDF_PAGES = 2000;
const DEFAULT_MAX_PDF_PAGES = 2000;

const SUPPORTED_EXTENSIONS = [
  'docx',
  'pdf',
  'html',
  'htm',
  'epub',
  'txt',
] as const;

type HeadingStyle = 'atx' | 'setext';
type TableStyle = 'pipe' | 'html';

type DocToMarkdownOptions = {
  extractImages: boolean;
  headingStyle: HeadingStyle;
  tableStyle: TableStyle;
  frontMatter: boolean;
  ocrScannedPdf: boolean;
  writeReport: boolean;
  maxPages: number;
};

type FidelityCounts = {
  headings: number;
  tables: number;
  images: number;
  links: number;
  lists: number;
  codeBlocks: number;
};

/** One rendered fidelity report row, read from the job item details. */
export interface FidelityRow {
  id: string;
  name: string;
  format: string;
  success: boolean;
  message: string;
  counts: FidelityCounts;
  imagesWritten: number;
  pages: number;
  ocrPages: number;
  warnings: string[];
}

const HEADING_STYLES: readonly HeadingStyle[] = ['atx', 'setext'];
const TABLE_STYLES: readonly TableStyle[] = ['pipe', 'html'];

const HEADING_LABELS: Record<HeadingStyle, TranslationKey> = {
  atx: 'docToMarkdown.options.headingAtx',
  setext: 'docToMarkdown.options.headingSetext',
};

const TABLE_LABELS: Record<TableStyle, TranslationKey> = {
  pipe: 'docToMarkdown.options.tablePipe',
  html: 'docToMarkdown.options.tableHtml',
};

function defaultOptions(): DocToMarkdownOptions {
  return {
    extractImages: true,
    headingStyle: 'atx',
    tableStyle: 'pipe',
    frontMatter: false,
    ocrScannedPdf: false,
    writeReport: false,
    maxPages: DEFAULT_MAX_PDF_PAGES,
  };
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<DocToMarkdownOptions> {
  const result: Partial<DocToMarkdownOptions> = {};
  if (typeof stored['extractImages'] === 'boolean') {
    result.extractImages = stored['extractImages'];
  }
  if (stored['headingStyle'] === 'atx' || stored['headingStyle'] === 'setext') {
    result.headingStyle = stored['headingStyle'];
  }
  if (stored['tableStyle'] === 'pipe' || stored['tableStyle'] === 'html') {
    result.tableStyle = stored['tableStyle'];
  }
  if (typeof stored['frontMatter'] === 'boolean') {
    result.frontMatter = stored['frontMatter'];
  }
  if (typeof stored['ocrScannedPdf'] === 'boolean') {
    result.ocrScannedPdf = stored['ocrScannedPdf'];
  }
  if (typeof stored['writeReport'] === 'boolean') {
    result.writeReport = stored['writeReport'];
  }
  if (
    typeof stored['maxPages'] === 'number' &&
    stored['maxPages'] >= 1 &&
    stored['maxPages'] <= MAX_PDF_PAGES
  ) {
    result.maxPages = Math.trunc(stored['maxPages']);
  }

  return result;
}

function detailNumber(
  details: Record<string, unknown> | null | undefined,
  key: string,
): number {
  const value = details?.[key];
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

function detailText(
  details: Record<string, unknown> | null | undefined,
  key: string,
): string {
  const value = details?.[key];
  return typeof value === 'string' ? value : '';
}

function detailStrings(
  details: Record<string, unknown> | null | undefined,
  key: string,
): string[] {
  const value = details?.[key];
  if (!Array.isArray(value)) {
    return [];
  }

  return value.filter((entry): entry is string => typeof entry === 'string');
}

/** Reads one item's fidelity report. Details are typed loosely on the wire. */
export function fidelityRowFromItem(
  item: JobResultItem,
  index: number,
): FidelityRow {
  const details = (item.details ?? {}) as Record<string, unknown>;
  const counts = (details['counts'] ?? {}) as Record<string, unknown>;

  return {
    id: `${item.inputPath}-${index}`,
    name: fileName(item.inputPath),
    format: detailText(details, 'sourceFormat'),
    success: item.success,
    message: item.message,
    counts: {
      headings: detailNumber(counts, 'headings'),
      tables: detailNumber(counts, 'tables'),
      images: detailNumber(counts, 'images'),
      links: detailNumber(counts, 'links'),
      lists: detailNumber(counts, 'lists'),
      codeBlocks: detailNumber(counts, 'codeBlocks'),
    },
    imagesWritten: detailNumber(details, 'imagesWritten'),
    pages: detailNumber(details, 'pages'),
    ocrPages: detailNumber(details, 'ocrPages'),
    warnings: detailStrings(details, 'warnings'),
  };
}

/**
 * Export DOCX, PDF, HTML, EPUB and TXT documents to Markdown. The page renders
 * the per-input fidelity report, because what the conversion lost is part of
 * the result, not a footnote.
 */
@Component({
  selector: 'app-doc-to-markdown',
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
  templateUrl: './doc-to-markdown.html',
  styleUrl: './doc-to-markdown.css',
})
export class DocToMarkdown implements OnDestroy, OnInit {
  private readonly preferences = inject(PreferencesService);
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<DocToMarkdownOptions>(
    this.preferences,
    {
      toolId: DOC_TO_MARKDOWN_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultOptions,
      normalize: normalizeOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: DOC_TO_MARKDOWN_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => this.isSupportedPath(path),
    canPlan: () => this.selectedPaths().length > 0,
    canRun: () => this.canRun(),
    extraBlocked: () => this.unsupportedCount() > 0,
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'docToMarkdown.error.start',
      planFailed: 'docToMarkdown.error.plan',
      waiting: 'docToMarkdown.status.waiting',
      inspectFailed: 'docToMarkdown.error.inspect',
      statusMissing: 'docToMarkdown.error.status',
      cancelFailed: 'docToMarkdown.error.cancel',
      openFileFailed: 'docToMarkdown.error.openFile',
      revealFailed: 'docToMarkdown.error.openFolder',
    },
    notice: {
      rejectedOne: 'docToMarkdown.notice.rejectedOne',
      rejectedMany: 'docToMarkdown.notice.rejectedMany',
      duplicateOne: 'docToMarkdown.notice.duplicateOne',
      duplicateMany: 'docToMarkdown.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly documentIcon = FileText;
  readonly folderIcon = FolderOpen;
  readonly scanIcon = ScanText;
  readonly alertIcon = TriangleAlert;
  readonly closeIcon = X;

  readonly headingStyles = HEADING_STYLES;
  readonly tableStyles = TABLE_STYLES;

  readonly extractImages = signal(true);
  readonly headingStyle = signal<HeadingStyle>('atx');
  readonly tableStyle = signal<TableStyle>('pipe');
  readonly frontMatter = signal(false);
  readonly ocrScannedPdf = signal(false);
  readonly writeReport = signal(false);
  readonly maxPages = signal(DEFAULT_MAX_PDF_PAGES);
  readonly tesseractAvailable = signal(false);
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

  readonly unsupportedCount = computed(
    () => this.selectedPaths().filter((path) => !this.isSupportedPath(path)).length,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling() &&
      this.unsupportedCount() === 0,
  );

  readonly primaryLabel = computed(() =>
    this.isSubmitting() || this.isPolling()
      ? this.i18n.t('docToMarkdown.action.busy')
      : this.i18n.t('docToMarkdown.action.run'),
  );

  readonly planTitle = computed(() =>
    this.i18n.t('docToMarkdown.plan.title'),
  );

  readonly planSub = computed(() =>
    this.i18n.t('docToMarkdown.plan.sub', {
      heading: this.i18n.t(HEADING_LABELS[this.headingStyle()]),
      table: this.i18n.t(TABLE_LABELS[this.tableStyle()]),
    }),
  );

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('docToMarkdown.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('docToMarkdown.helper.add');
    }
    if (this.unsupportedCount() > 0) {
      return this.i18n.t('docToMarkdown.helper.unsupported');
    }

    return '';
  });

  readonly planWarnings = computed(() => this.plan()?.warnings ?? []);

  /** The per-input fidelity report rendered below the run controls. */
  readonly fidelityRows = computed<FidelityRow[]>(() =>
    (this.jobResult()?.items ?? []).map((item, index) =>
      fidelityRowFromItem(item, index),
    ),
  );

  ngOnInit(): void {
    this.restoreOptions();
    void this.loadCapabilities();
    this.job.takePendingDrop(DOC_TO_MARKDOWN_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  isSupportedPath(path: string): boolean {
    return (SUPPORTED_EXTENSIONS as readonly string[]).includes(
      fileExtension(path).toLowerCase(),
    );
  }

  headingLabel(style: HeadingStyle): string {
    return this.i18n.t(HEADING_LABELS[style]);
  }

  tableLabel(style: TableStyle): string {
    return this.i18n.t(TABLE_LABELS[style]);
  }

  fileCountLabel(): string {
    return this.i18n.t('docToMarkdown.intake.count', {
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

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  selectHeadingStyle(style: HeadingStyle): void {
    if (style === this.headingStyle()) {
      return;
    }
    this.headingStyle.set(style);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  selectTableStyle(style: TableStyle): void {
    if (style === this.tableStyle()) {
      return;
    }
    this.tableStyle.set(style);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onExtractImagesToggle(event: Event): void {
    this.extractImages.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onFrontMatterToggle(event: Event): void {
    this.frontMatter.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onWriteReportToggle(event: Event): void {
    this.writeReport.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onOCRToggle(event: Event): void {
    this.ocrScannedPdf.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onMaxPagesChange(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value);
    if (!Number.isFinite(value)) {
      return;
    }
    const clamped = Math.min(
      MAX_PDF_PAGES,
      Math.max(1, Math.trunc(value)),
    );
    this.maxPages.set(clamped);
    this.actionMessage.set('');
    void this.job.refreshPlan();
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
    this.restoreOptions();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private currentOptions(): DocToMarkdownOptions {
    return {
      extractImages: this.extractImages(),
      headingStyle: this.headingStyle(),
      tableStyle: this.tableStyle(),
      frontMatter: this.frontMatter(),
      ocrScannedPdf: this.ocrScannedPdf(),
      writeReport: this.writeReport(),
      maxPages: this.maxPages(),
    };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.extractImages.set(options.extractImages);
    this.headingStyle.set(options.headingStyle);
    this.tableStyle.set(options.tableStyle);
    this.frontMatter.set(options.frontMatter);
    this.ocrScannedPdf.set(options.ocrScannedPdf);
    this.writeReport.set(options.writeReport);
    this.maxPages.set(options.maxPages);
  }

  private buildRequest(): JobRequest {
    return {
      toolId: DOC_TO_MARKDOWN_TOOL_ID,
      mode: this.selectedPaths().length > 1 ? 'batch' : 'single',
      inputPaths: [...this.selectedPaths()],
      outputDir: this.outputDir(),
      options: {
        extractImages: this.extractImages(),
        headingStyle: this.headingStyle(),
        tableStyle: this.tableStyle(),
        frontMatter: this.frontMatter(),
        ocrScannedPdf: this.ocrScannedPdf(),
        writeReport: this.writeReport(),
        maxPages: this.maxPages(),
      },
    };
  }

  private async loadCapabilities(): Promise<void> {
    this.capabilitiesLoading.set(true);
    try {
      const response = await this.wailsService.getLocalCapabilities();
      const row = response.checks?.find((check) => check.id === 'tesseract');
      this.tesseractAvailable.set(!!row?.available);
    } catch {
      this.tesseractAvailable.set(false);
    } finally {
      this.capabilitiesLoading.set(false);
    }
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }

    return parts.join(' · ');
  }
}
