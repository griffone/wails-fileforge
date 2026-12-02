import {
  Component,
  NgZone,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  Copy,
  FolderSearch,
  LucideAngularModule,
  Plus,
  ScanSearch,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';
import { Subject, takeUntil } from 'rxjs';

import {
  DuplicateScanBigFile,
  DuplicateScanBrokenFile,
  DuplicateScanFolderRollup,
  DuplicateScanGroup,
  DuplicateScanPlanResponse,
  DuplicateScanProgressEvent,
  DuplicateScanRequest,
  DuplicateScanSimilarGroup,
  DuplicateScanSimilarMember,
  DuplicateScanState,
  JobProgress,
  Wails,
} from '../../services/wails';
import { I18nService } from '../../services/i18n.service';
import { ClipboardService } from '../../services/clipboard.service';
import { fileName, formatBytes, formatRelativeTime } from '../../utils/format';
import { isTerminalJobStatus } from '../../utils/job-status';
import type { TranslationKey } from '../../i18n';

export type DuplicateScanMode =
  | 'exact'
  | 'similarImages'
  | 'similarVideos'
  | 'bigFiles'
  | 'brokenFiles';

type ActionTone = 'success' | 'warning' | 'danger';

interface ActionMessage {
  tone: ActionTone;
  text: string;
}

interface ModeOption {
  id: DuplicateScanMode;
  labelKey: TranslationKey;
  hintKey: TranslationKey;
}

/** Paths visible per group before the "show all" control. */
const VISIBLE_PATHS = 3;

/** Interface defaults, mirrored from the duplicates service. */
export const DUPLICATES_DEFAULT_MIN_SIZE_KIB = 4;
export const DUPLICATES_DEFAULT_MAX_FILES = 20_000;
export const DUPLICATES_MODE_MAX_FILES = 500_000;
export const DUPLICATES_DEFAULT_MAX_DISTANCE = 5;
export const DUPLICATES_MAX_DISTANCE = 16;
export const DUPLICATES_DEFAULT_BIG_FILES = 100;

export const DUPLICATE_MODE_OPTIONS: readonly ModeOption[] = [
  { id: 'exact', labelKey: 'duplicates.mode.exact', hintKey: 'duplicates.mode.exactHint' },
  {
    id: 'similarImages',
    labelKey: 'duplicates.mode.similarImages',
    hintKey: 'duplicates.mode.similarImagesHint',
  },
  {
    id: 'similarVideos',
    labelKey: 'duplicates.mode.similarVideos',
    hintKey: 'duplicates.mode.similarVideosHint',
  },
  { id: 'bigFiles', labelKey: 'duplicates.mode.bigFiles', hintKey: 'duplicates.mode.bigFilesHint' },
  {
    id: 'brokenFiles',
    labelKey: 'duplicates.mode.brokenFiles',
    hintKey: 'duplicates.mode.brokenFilesHint',
  },
] as const;

/**
 * Read-only library scan page.
 *
 * Inputs are folders, not files, so this page deliberately has no file drop,
 * job queue or plan card. It starts a scan, renders the events it emits, and
 * never offers a delete, move or cleanup action.
 */
@Component({
  selector: 'app-duplicates',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './duplicates.html',
  styleUrl: './duplicates.css',
})
export class Duplicates implements OnInit, OnDestroy {
  private readonly wailsService = inject(Wails);
  private readonly clipboard = inject(ClipboardService);
  private readonly zone = inject(NgZone);

  readonly i18n = inject(I18nService);

  readonly shieldIcon = ShieldCheck;
  readonly plusIcon = Plus;
  readonly removeIcon = X;
  readonly scanIcon = ScanSearch;
  readonly alertIcon = TriangleAlert;
  readonly copyIcon = Copy;
  readonly revealIcon = FolderSearch;

  /** Exposed to the template; the helper is pure. */
  readonly formatBytes = formatBytes;
  readonly fileName = fileName;

  readonly modeOptions = DUPLICATE_MODE_OPTIONS;
  readonly maxDistanceLimit = DUPLICATES_MAX_DISTANCE;

  readonly folders = signal<string[]>([]);
  readonly mode = signal<DuplicateScanMode>('exact');
  readonly recursive = signal(true);
  readonly minSizeKiB = signal(String(DUPLICATES_DEFAULT_MIN_SIZE_KIB));
  readonly extensionsText = signal('');
  readonly maxFilesText = signal(String(DUPLICATES_DEFAULT_MAX_FILES));
  readonly unlimitedFiles = signal(false);
  readonly maxDistance = signal(DUPLICATES_DEFAULT_MAX_DISTANCE);
  readonly bigFilesLimitText = signal(String(DUPLICATES_DEFAULT_BIG_FILES));
  readonly formError = signal('');
  readonly formAttempted = signal(false);

  readonly plan = signal<DuplicateScanPlanResponse | null>(null);
  readonly planLoading = signal(false);

  readonly scans = signal<DuplicateScanState[]>([]);
  readonly historyLoading = signal(true);
  readonly historyError = signal('');

  readonly activeScanId = signal('');
  readonly activeScan = signal<DuplicateScanState | null>(null);
  readonly liveProgress = signal<JobProgress | null>(null);
  readonly starting = signal(false);
  readonly cancelling = signal(false);
  readonly actionMessage = signal<ActionMessage | null>(null);

  readonly expandedGroups = signal<ReadonlySet<string>>(new Set());
  readonly thumbnails = signal<ReadonlyMap<string, string | null>>(new Map());

  /** A state event can arrive before the start RPC resolves; keep it aside. */
  private pendingState: DuplicateScanState | null = null;

  private readonly destroy$ = new Subject<void>();
  private planTimer: ReturnType<typeof setTimeout> | null = null;

  readonly scanning = computed(() => {
    const scan = this.activeScan();
    return !!scan && !!scan.scanId && !isTerminalJobStatus(scan.status);
  });

  readonly scanFailed = computed(
    () => this.activeScan()?.status === 'failed',
  );

  readonly scanCancelled = computed(
    () => this.activeScan()?.status === 'cancelled',
  );

  readonly showResults = computed(() => {
    const status = this.activeScan()?.status;
    return status === 'success' || status === 'partial_success';
  });

  readonly resultMode = computed<DuplicateScanMode>(
    () => normalizeMode(this.activeScan()?.mode) ?? this.mode(),
  );

  readonly isExactMode = computed(() => this.mode() === 'exact');
  readonly isSimilarMode = computed(
    () => this.mode() === 'similarImages' || this.mode() === 'similarVideos',
  );
  readonly isVideoSimilarity = computed(
    () => this.mode() === 'similarVideos',
  );
  readonly isBigFilesMode = computed(() => this.mode() === 'bigFiles');
  readonly isBrokenMode = computed(() => this.mode() === 'brokenFiles');

  /** Groups are re-sorted defensively: largest waste first, always. */
  readonly groups = computed<DuplicateScanGroup[]>(() =>
    [...(this.activeScan()?.groups ?? [])].sort(
      (left, right) =>
        right.wastedBytes - left.wastedBytes ||
        right.sizeBytes - left.sizeBytes ||
        left.hash.localeCompare(right.hash),
    ),
  );

  readonly similarGroups = computed<DuplicateScanSimilarGroup[]>(() => {
    const groups = this.activeScan()?.similarGroups ?? [];
    return [...groups].sort(
      (left, right) =>
        right.count - left.count ||
        left.representative.localeCompare(right.representative),
    );
  });

  readonly bigFiles = computed<DuplicateScanBigFile[]>(
    () => this.activeScan()?.bigFiles ?? [],
  );

  readonly folderRollup = computed<DuplicateScanFolderRollup[]>(
    () => this.activeScan()?.folderRollup ?? [],
  );

  readonly brokenFiles = computed<DuplicateScanBrokenFile[]>(
    () => this.activeScan()?.brokenFiles ?? [],
  );

  readonly warnings = computed(() => this.activeScan()?.warnings ?? []);

  readonly totals = computed(() => this.activeScan()?.totals ?? null);

  readonly planWarnings = computed(() => this.plan()?.warnings ?? []);

  readonly comparisonLabel = computed(() => {
    const comparisons = this.plan()?.comparisons ?? 0;
    if (comparisons <= 0) {
      return '';
    }

    return comparisons.toLocaleString(this.i18n.locale());
  });

  readonly thresholdWarning = computed(() => {
    const distance = this.maxDistance();
    if (distance > DUPLICATES_DEFAULT_MAX_DISTANCE) {
      return this.i18n.t('duplicates.threshold.high');
    }
    if (distance === 0) {
      return this.i18n.t('duplicates.threshold.exactOnly');
    }

    return this.i18n.t('duplicates.threshold.live');
  });

  readonly currentProgress = computed<JobProgress | null>(
    () => this.liveProgress() ?? this.activeScan()?.progress ?? null,
  );

  readonly progressPercent = computed<number | null>(() => {
    const scan = this.activeScan();
    if (!scan) {
      return null;
    }
    if (isTerminalJobStatus(scan.status)) {
      return scan.status === 'success' || scan.status === 'partial_success'
        ? 100
        : null;
    }

    const progress = this.currentProgress();
    if (!progress || progress.total <= 0) {
      return null;
    }
    if (progress.stage !== 'hashing' && progress.stage !== 'comparing' && progress.stage !== 'probing') {
      return null;
    }

    return Math.min(
      100,
      Math.max(0, Math.round((progress.current / progress.total) * 100)),
    );
  });

  readonly stageLabel = computed(() => {
    const progress = this.currentProgress();
    const stage = (progress?.stage ?? '').trim();

    switch (stage) {
      case 'walking':
        return this.i18n.t('duplicates.scan.stage.walking');
      case 'hashing':
        return this.i18n.t('duplicates.scan.stage.hashing');
      case 'comparing':
        return this.i18n.t('duplicates.scan.stage.comparing');
      case 'probing':
        return this.i18n.t('duplicates.scan.stage.probing');
      case 'done':
        return this.i18n.t('duplicates.scan.stage.done');
      default:
        return progress?.message?.trim() || this.i18n.t('duplicates.scan.title');
    }
  });

  readonly progressDetail = computed(() => {
    const progress = this.currentProgress();
    if (!progress) {
      return '';
    }

    switch (progress.stage) {
      case 'hashing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.hashed', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'comparing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.compared', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'probing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.probed', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'walking':
        return progress.current > 0
          ? this.i18n.t('duplicates.scan.walked', { count: progress.current })
          : '';
      default:
        return progress.message?.trim() ?? '';
    }
  });

  constructor() {
    this.wailsService.duplicateProgress$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((event) => {
        this.zone.run(() => this.applyProgressEvent(event));
      });

    this.wailsService.duplicateState$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((state) => {
        this.zone.run(() => this.applyStateEvent(state));
      });
  }

  async ngOnInit(): Promise<void> {
    await this.loadHistory(true);
  }

  ngOnDestroy(): void {
    if (this.planTimer !== null) {
      clearTimeout(this.planTimer);
    }
    this.destroy$.next();
    this.destroy$.complete();
  }

  // ---- Form ---------------------------------------------------------------

  async addFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }

    this.folders.update((folders) =>
      folders.includes(directory) ? folders : [...folders, directory],
    );
    this.formError.set('');
    this.schedulePlan();
  }

  removeFolder(path: string): void {
    this.folders.update((folders) => folders.filter((folder) => folder !== path));
    this.formError.set('');
    this.schedulePlan();
  }

  selectMode(mode: DuplicateScanMode): void {
    if (this.mode() === mode || this.scanning()) {
      return;
    }

    this.mode.set(mode);
    this.applyModeDefaults(mode);
    this.formError.set('');
    this.schedulePlan();
  }

  onRecursiveToggle(event: Event): void {
    this.recursive.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
    this.schedulePlan();
  }

  onMinSizeInput(event: Event): void {
    this.minSizeKiB.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  onExtensionsInput(event: Event): void {
    this.extensionsText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onMaxFilesInput(event: Event): void {
    this.maxFilesText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onUnlimitedToggle(event: Event): void {
    this.unlimitedFiles.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  onMaxDistanceInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (Number.isFinite(value)) {
      this.maxDistance.set(value);
    }
  }

  onMaxDistanceChange(): void {
    this.schedulePlan();
  }

  onBigFilesLimitInput(event: Event): void {
    this.bigFilesLimitText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  async startScan(): Promise<void> {
    if (this.starting() || this.scanning()) {
      return;
    }

    this.formAttempted.set(true);
    this.formError.set('');
    this.actionMessage.set(null);

    const request = this.buildRequest();
    if (!request) {
      return;
    }

    await this.refreshPlan(request);

    this.starting.set(true);
    const response = await this.wailsService.startDuplicateScan(request);
    this.starting.set(false);

    if (!response.success) {
      this.formError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.start'),
        ),
      );
      return;
    }

    const scanId = (response.scanId ?? '').trim();
    if (!scanId) {
      this.formError.set(this.i18n.t('duplicates.error.start'));
      return;
    }

    this.activeScanId.set(scanId);
    const pending = this.pendingState;
    if (pending && pending.scanId === scanId) {
      this.applyState(pending, false);
    }

    const snapshot = await this.wailsService.getDuplicateScan(scanId);
    if (snapshot.success && snapshot.scan) {
      this.applyState(snapshot.scan, false);
    }

    void this.loadHistory(false);
  }

  async cancelScan(): Promise<void> {
    const scanId = this.activeScanId();
    if (!scanId || this.cancelling() || !this.scanning()) {
      return;
    }

    this.cancelling.set(true);
    const response = await this.wailsService.cancelDuplicateScan(scanId);
    this.cancelling.set(false);

    if (!response.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.cancel'),
        ),
      });
      return;
    }

    this.actionMessage.set({
      tone: 'warning',
      text: this.i18n.t('duplicates.scan.requested'),
    });
  }

  // ---- Plan ---------------------------------------------------------------

  private schedulePlan(): void {
    if (this.planTimer !== null) {
      clearTimeout(this.planTimer);
    }
    this.planTimer = setTimeout(() => {
      this.planTimer = null;
      const request = this.buildRequest(false);
      if (request) {
        void this.refreshPlan(request);
      } else {
        this.plan.set(null);
      }
    }, 180);
  }

  private async refreshPlan(request: DuplicateScanRequest): Promise<void> {
    if (this.folders().length === 0) {
      this.plan.set(null);
      return;
    }

    this.planLoading.set(true);
    const plan = await this.wailsService.previewDuplicateScan(request);
    this.planLoading.set(false);
    this.plan.set(plan);
  }

  // ---- Results ------------------------------------------------------------

  selectScan(scan: DuplicateScanState): void {
    if (!scan.scanId) {
      return;
    }

    this.actionMessage.set(null);
    this.applyState(scan, false);

    if (!isTerminalJobStatus(scan.status)) {
      void this.reloadScan(scan.scanId);
    }
  }

  groupTitle(group: DuplicateScanGroup): string {
    const first = group.paths[0] ?? '';
    return fileName(first) || group.hash.slice(0, 12);
  }

  groupCountLabel(group: DuplicateScanGroup): string {
    return group.count === 1
      ? this.i18n.t('duplicates.group.filesOne', { count: group.count })
      : this.i18n.t('duplicates.group.filesMany', { count: group.count });
  }

  groupSizeLabel(group: DuplicateScanGroup): string {
    return this.i18n.t('duplicates.group.size', {
      size: formatBytes(group.sizeBytes),
    });
  }

  groupWastedLabel(group: DuplicateScanGroup): string {
    return this.i18n.t('duplicates.group.wasted', {
      size: formatBytes(group.wastedBytes),
    });
  }

  isGroupExpanded(hash: string): boolean {
    return this.expandedGroups().has(hash);
  }

  visiblePaths(group: DuplicateScanGroup): string[] {
    return this.isGroupExpanded(group.hash)
      ? group.paths
      : group.paths.slice(0, VISIBLE_PATHS);
  }

  hasMorePaths(group: DuplicateScanGroup): boolean {
    return group.paths.length > VISIBLE_PATHS;
  }

  toggleGroup(hash: string): void {
    this.expandedGroups.update((current) => {
      const next = new Set(current);
      if (next.has(hash)) {
        next.delete(hash);
      } else {
        next.add(hash);
      }
      return next;
    });
  }

  similarTitle(group: DuplicateScanSimilarGroup): string {
    return fileName(group.representative) || group.hash.slice(0, 12);
  }

  similarCountLabel(group: DuplicateScanSimilarGroup): string {
    return group.count === 1
      ? this.i18n.t('duplicates.group.filesOne', { count: group.count })
      : this.i18n.t('duplicates.group.filesMany', { count: group.count });
  }

  similarWastedLabel(group: DuplicateScanSimilarGroup): string {
    return this.i18n.t('duplicates.group.wasted', {
      size: formatBytes(group.wastedBytes),
    });
  }

  memberDistanceLabel(member: DuplicateScanSimilarMember): string {
    return this.i18n.t('duplicates.similar.distance', {
      distance: member.distance,
    });
  }

  memberFrameLabel(member: DuplicateScanSimilarMember): string {
    if (member.frameA === undefined || member.frameB === undefined) {
      return '';
    }
    if (member.frameA === null || member.frameB === null) {
      return '';
    }

    return this.i18n.t('duplicates.similar.frames', {
      left: member.frameA.toFixed(1),
      right: member.frameB.toFixed(1),
    });
  }

  representativeThumbnail(path: string): string | null {
    return this.thumbnails().get(path) ?? null;
  }

  bigFileSize(file: DuplicateScanBigFile): string {
    return formatBytes(file.sizeBytes);
  }

  rollupLabel(rollup: DuplicateScanFolderRollup): string {
    return this.i18n.t('duplicates.big.rollupRow', {
      files: rollup.files,
      size: formatBytes(rollup.sizeBytes),
    });
  }

  brokenReasonLabel(reason: string): string {
    return this.i18n.tOr(
      `duplicates.broken.reason.${reason}`,
      reason,
    );
  }

  brokenKindLabel(kind: string): string {
    return this.i18n.tOr(`duplicates.broken.kind.${kind}`, kind);
  }

  async revealPath(path: string): Promise<void> {
    const response = await this.wailsService.revealInFolder(path);
    if (!response.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.group.revealFailed'),
        ),
      });
    }
  }

  async copyPath(path: string): Promise<void> {
    const copied = await this.clipboard.writeText(path);
    if (!copied) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.i18n.t('duplicates.group.copyFailed'),
      });
      return;
    }

    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('duplicates.group.copied'),
    });
  }

  // ---- History ------------------------------------------------------------

  isActiveScan(scan: DuplicateScanState): boolean {
    return scan.scanId === this.activeScanId();
  }

  historySummary(scan: DuplicateScanState): string {
    const mode = normalizeMode(scan.mode) ?? 'exact';
    switch (mode) {
      case 'similarImages':
      case 'similarVideos':
        if ((scan.similarGroups ?? []).length === 0) {
          return this.i18n.t('duplicates.history.noSimilar');
        }
        return this.i18n.t('duplicates.history.similarSummary', {
          groups: (scan.similarGroups ?? []).length,
          size: formatBytes(scan.totals.wastedBytes),
        });
      case 'bigFiles':
        return this.i18n.t('duplicates.history.bigSummary', {
          count: (scan.bigFiles ?? []).length,
        });
      case 'brokenFiles':
        return this.i18n.t('duplicates.history.brokenSummary', {
          count: (scan.brokenFiles ?? []).length,
        });
      default:
        if (scan.totals.groups === 0) {
          return this.i18n.t('duplicates.history.noGroups');
        }
        return this.i18n.t('duplicates.history.summary', {
          groups: scan.totals.groups,
          size: formatBytes(scan.totals.wastedBytes),
        });
    }
  }

  modeLabel(mode: string | undefined): string {
    const normalized = normalizeMode(mode) ?? 'exact';
    return this.i18n.tOr(
      `duplicates.mode.${normalized}`,
      normalized,
    );
  }

  scanStartedLabel(scan: DuplicateScanState | null): string {
    const time = scan ? this.relativeTime(scan.startedAt) : '';
    return time ? this.i18n.t('duplicates.history.started', { time }) : '';
  }

  relativeTime(timestamp: number | undefined): string {
    return formatRelativeTime(
      timestamp ?? 0,
      this.i18n.locale(),
      (key, params) => this.i18n.t(key, params),
    );
  }

  scanStatusLabel(status: string | undefined): string {
    switch (status) {
      case 'queued':
        return this.i18n.t('duplicates.status.queued');
      case 'running':
        return this.i18n.t('duplicates.status.running');
      case 'success':
        return this.i18n.t('duplicates.status.success');
      case 'partial_success':
        return this.i18n.t('duplicates.status.partial');
      case 'failed':
        return this.i18n.t('duplicates.status.failed');
      case 'cancelled':
        return this.i18n.t('duplicates.status.cancelled');
      case 'interrupted':
        return this.i18n.t('duplicates.status.interrupted');
      default:
        return status?.trim() || this.i18n.t('duplicates.status.running');
    }
  }

  scanBadgeClass(status: string | undefined): string {
    switch (status) {
      case 'success':
        return 'badge badge-success';
      case 'partial_success':
      case 'interrupted':
        return 'badge badge-warning';
      case 'failed':
        return 'badge badge-danger';
      case 'queued':
      case 'running':
        return 'badge badge-info';
      default:
        return 'badge badge-neutral';
    }
  }

  // ---- Internals ----------------------------------------------------------

  private applyModeDefaults(mode: DuplicateScanMode): void {
    const exact = mode === 'exact';
    if (this.minSizeKiB().trim() === String(DUPLICATES_DEFAULT_MIN_SIZE_KIB) || this.minSizeKiB().trim() === '0') {
      this.minSizeKiB.set(exact ? String(DUPLICATES_DEFAULT_MIN_SIZE_KIB) : '0');
    }
    if (
      this.maxFilesText().trim() === String(DUPLICATES_DEFAULT_MAX_FILES) ||
      this.maxFilesText().trim() === String(DUPLICATES_MODE_MAX_FILES)
    ) {
      this.maxFilesText.set(
        String(exact ? DUPLICATES_DEFAULT_MAX_FILES : DUPLICATES_MODE_MAX_FILES),
      );
    }
  }

  private buildRequest(requireFolders = true): DuplicateScanRequest | null {
    if (this.folders().length === 0) {
      if (requireFolders) {
        this.formError.set(this.i18n.t('duplicates.error.folders'));
      }
      return null;
    }

    const minRaw = this.minSizeKiB().trim();
    const defaultMinKiB = this.isExactMode() ? DUPLICATES_DEFAULT_MIN_SIZE_KIB : 0;
    let minKiB = defaultMinKiB;
    if (minRaw.length > 0) {
      if (!/^\d+$/.test(minRaw) || Number(minRaw) < 0) {
        if (requireFolders) {
          this.formError.set(this.i18n.t('duplicates.error.minSize'));
        }
        return null;
      }
      minKiB = Number(minRaw);
    }

    const defaultMaxFiles = this.isExactMode()
      ? DUPLICATES_DEFAULT_MAX_FILES
      : DUPLICATES_MODE_MAX_FILES;
    let maxFiles = defaultMaxFiles;
    if (!this.unlimitedFiles()) {
      const maxRaw = this.maxFilesText().trim();
      if (maxRaw.length > 0) {
        if (!/^\d+$/.test(maxRaw) || Number(maxRaw) <= 0) {
          if (requireFolders) {
            this.formError.set(this.i18n.t('duplicates.error.maxFiles'));
          }
          return null;
        }
        maxFiles = Number(maxRaw);
      }
    } else {
      // The backend reads a negative cap as "no cap".
      maxFiles = -1;
    }

    const request: DuplicateScanRequest = {
      directories: [...this.folders()],
      recursive: this.recursive(),
      minSizeBytes: minKiB * 1024,
      extensions: this.parseExtensions(this.extensionsText()),
      maxFiles,
    };

    if (this.mode() !== 'exact') {
      request.mode = this.mode();
    }
    if (this.isSimilarMode()) {
      request.maxDistance = this.maxDistance();
    }
    if (this.isBigFilesMode()) {
      const limitRaw = this.bigFilesLimitText().trim();
      if (limitRaw.length > 0) {
        if (!/^\d+$/.test(limitRaw) || Number(limitRaw) <= 0) {
          if (requireFolders) {
            this.formError.set(this.i18n.t('duplicates.error.bigFilesLimit'));
          }
          return null;
        }
        request.bigFilesLimit = Number(limitRaw);
      }
    }

    return request;
  }

  private parseExtensions(value: string): string[] {
    const parsed = value
      .split(/[\s,]+/)
      .map((part) => part.trim().toLowerCase().replace(/^\.+/, ''))
      .filter((part) => part.length > 0);

    return Array.from(new Set(parsed));
  }

  private async loadHistory(selectLatest: boolean): Promise<void> {
    this.historyLoading.set(true);
    const response = await this.wailsService.listDuplicateScans();
    this.historyLoading.set(false);

    if (!response.success) {
      this.historyError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.history'),
        ),
      );
      return;
    }

    this.historyError.set('');
    this.scans.set(response.scans ?? []);

    if (!selectLatest) {
      return;
    }

    const latest = this.latestScan();
    if (!latest) {
      return;
    }

    this.applyState(latest, false);
    if (!isTerminalJobStatus(latest.status)) {
      void this.reloadScan(latest.scanId);
    }
  }

  private latestScan(): DuplicateScanState | null {
    return [...this.scans()].sort(
      (left, right) =>
        right.startedAt - left.startedAt ||
        right.scanId.localeCompare(left.scanId),
    )[0] ?? null;
  }

  private async reloadScan(scanId: string): Promise<void> {
    const response = await this.wailsService.getDuplicateScan(scanId);
    if (response.success && response.scan) {
      this.applyState(response.scan, false);
    }
  }

  private applyProgressEvent(event: DuplicateScanProgressEvent): void {
    if (!event || typeof event.scanId !== 'string') {
      return;
    }

    const activeId = this.activeScanId();
    if (!activeId || event.scanId !== activeId) {
      return;
    }

    this.liveProgress.set(event.progress);
    this.activeScan.update((scan) =>
      scan ? { ...scan, status: event.status, progress: event.progress } : scan,
    );
  }

  private applyStateEvent(state: DuplicateScanState): void {
    if (!state || typeof state.scanId !== 'string' || !state.scanId) {
      return;
    }

    const activeId = this.activeScanId();
    if (!activeId) {
      if (!isTerminalJobStatus(state.status)) {
        this.pendingState = state;
      }
      return;
    }
    if (state.scanId !== activeId) {
      return;
    }

    this.applyState(state, true);
  }

  private applyState(state: DuplicateScanState, notifyHistory: boolean): void {
    if (!state?.scanId) {
      return;
    }

    this.activeScanId.set(state.scanId);
    this.activeScan.set(state);
    this.liveProgress.set(state.progress);
    this.pendingState = null;
    this.cancelling.set(false);

    const mode = normalizeMode(state.mode);
    if (mode && !this.scanning()) {
      this.mode.set(mode);
    }

    if (isTerminalJobStatus(state.status)) {
      this.loadThumbnails(state);
    }

    if (notifyHistory && isTerminalJobStatus(state.status)) {
      void this.loadHistory(false);
    }
  }

  private loadThumbnails(state: DuplicateScanState): void {
    const mode = normalizeMode(state.mode);
    if (mode !== 'similarImages' && mode !== 'similarVideos') {
      return;
    }

    const representatives = (state.similarGroups ?? [])
      .map((group) => group.representative)
      .filter((path) => path.length > 0);

    for (const path of representatives) {
      if (this.thumbnails().has(path)) {
        continue;
      }
      void this.wailsService.getThumbnail(path, 96).then((url) => {
        this.zone.run(() => {
          this.thumbnails.update((current) => {
            const next = new Map(current);
            next.set(path, url);
            return next;
          });
        });
      });
    }
  }

  private friendlyMessage(message: string, fallback: string): string {
    const trimmed = message?.trim() ?? '';
    const technical = /wails\/runtime|Cannot POST|<!DOCTYPE/i.test(trimmed);

    return trimmed.length > 0 &&
      trimmed.length <= 200 &&
      !technical &&
      !/[<>]/.test(trimmed)
      ? trimmed
      : fallback;
  }
}

function normalizeMode(mode: string | undefined): DuplicateScanMode | null {
  switch (mode) {
    case 'exact':
    case 'similarImages':
    case 'similarVideos':
    case 'bigFiles':
    case 'brokenFiles':
      return mode;
    default:
      return null;
  }
}
