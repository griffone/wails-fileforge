import { Component, effect, inject, signal } from '@angular/core';
import {
  FolderOpen,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { Wails } from '../../services/wails';
import { PDF_CONFORMANCE_COPY } from './pdf-conformance-copy';

const PDF_CONFORMANCE_TOOL_ID = 'tool.pdf.conformance';

export type ConformanceProfile =
  | 'pdfa-1b'
  | 'pdfa-2b'
  | 'pdfa-3b'
  | 'pdfa-4'
  | 'pdfua-1';

export type ConformanceMode = 'readiness' | 'authoritative';

export type ConformanceStatus = 'pass' | 'fail' | 'warn' | 'unknown';

/** Mirrors engine.ConformanceCheck in internal/pdf/engine/conformance.go. */
export interface ConformanceCheck {
  id: string;
  label: string;
  status: ConformanceStatus;
  reason: string;
}

/** Mirrors engine.ConformanceFailedRule in internal/pdf/engine/conformance.go. */
export interface ConformanceFailedRule {
  ruleId: string;
  description: string;
  specification?: string;
  clause?: string;
  testNumber?: number;
  failedChecks: number;
  location?: string;
  context?: string;
  errorMessage?: string;
}

export interface ConformanceSummary {
  pass: number;
  fail: number;
  warn: number;
  unknown: number;
}

export interface ConformanceResult {
  inputPath: string;
  fileName: string;
  profile: ConformanceProfile;
  mode: ConformanceMode;
  authoritative: boolean;
  ready: boolean;
  reportPath: string;
  summary: ConformanceSummary;
  checks: ConformanceCheck[];
  failedRules: ConformanceFailedRule[];
}

type DetailsRecord = Record<string, unknown>;

/**
 * PDF/A and PDF/UA conformance page. The built-in mode is a readiness check,
 * not a certificate; authoritative mode is enabled only when veraPDF is
 * detected. The page renders the per-check report the engine returns in the
 * job details, so it never re-reads the PDF.
 */
@Component({
  selector: 'app-pdf-conformance',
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
  templateUrl: './pdf-conformance.html',
  styleUrls: ['./pdf-conformance.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfConformance extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly profiles: readonly ConformanceProfile[] = [
    'pdfa-1b',
    'pdfa-2b',
    'pdfa-3b',
    'pdfa-4',
    'pdfua-1',
  ];
  readonly modes: readonly ConformanceMode[] = ['readiness', 'authoritative'];

  readonly profile = signal<ConformanceProfile>('pdfa-2b');
  readonly mode = signal<ConformanceMode>('readiness');
  readonly verapdfAvailable = signal(false);
  readonly capabilitiesLoaded = signal(false);
  readonly results = signal<ConformanceResult[]>([]);

  private readonly engineWails = inject(Wails);

  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_CONFORMANCE_TOOL_ID,
      route: '/pdf-conformance',
      copy: PDF_CONFORMANCE_COPY,
      verbPast: 'checked',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });

    effect(() => {
      const job = this.terminalJob();
      if (!job) {
        this.lastAdoptedJob = '';
        this.results.set([]);
        return;
      }
      if (job.jobId === this.lastAdoptedJob) {
        return;
      }
      this.lastAdoptedJob = job.jobId;
      this.results.set(this.adoptResults(job));
    });
  }

  override ngOnInit(): void {
    super.ngOnInit();
    void this.loadEngineAvailability();
  }

  profileLabel(profile: ConformanceProfile): string {
    return this.i18n.t(`pdfConformance.profile.${profile}`);
  }

  modeLabel(mode: ConformanceMode): string {
    return this.i18n.t(`pdfConformance.mode.${mode}`);
  }

  modeHelp(mode: ConformanceMode): string {
    return this.i18n.t(`pdfConformance.mode.${mode}.help`);
  }

  statusLabel(status: ConformanceStatus): string {
    return this.i18n.t(`pdfConformance.status.${status}`);
  }

  resultMeta(result: ConformanceResult): string {
    return this.i18n.t('pdfConformance.results.meta', {
      profile: this.profileLabel(result.profile),
      mode: this.modeLabel(result.mode),
    });
  }

  verdictLabel(result: ConformanceResult): string {
    if (result.authoritative) {
      return this.i18n.t(
        result.ready
          ? 'pdfConformance.results.verdict.compliant'
          : 'pdfConformance.results.verdict.nonCompliant',
      );
    }
    return this.i18n.t(
      result.ready
        ? 'pdfConformance.results.verdict.ready'
        : 'pdfConformance.results.verdict.notReady',
    );
  }

  ruleContext(rule: ConformanceFailedRule): string {
    const context = rule.context?.trim() || rule.location?.trim() || '';
    return context
      ? this.i18n.t('pdfConformance.results.ruleContext', { context })
      : '';
  }

  selectProfile(profile: ConformanceProfile): void {
    if (this.profile() === profile) {
      return;
    }
    this.profile.set(profile);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  selectMode(mode: ConformanceMode): void {
    if (this.mode() === mode) {
      return;
    }
    if (mode === 'authoritative' && !this.verapdfAvailable()) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  override outputBadge(): string {
    return this.profileLabel(this.profile());
  }

  protected override toolBlocked(): boolean {
    return this.mode() === 'authoritative' && !this.verapdfAvailable();
  }

  protected override extraHelper(): string {
    if (!this.verapdfAvailable()) {
      return this.i18n.t(
        'pdfConformance.mode.authoritative.unavailable',
      );
    }
    return '';
  }

  protected defaultOptions(): Record<string, unknown> {
    return { profile: 'pdfa-2b', mode: 'readiness' };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    const result: Partial<Record<string, unknown>> = {};
    if (this.isProfile(stored['profile'])) {
      result['profile'] = stored['profile'];
    }
    if (this.isMode(stored['mode'])) {
      result['mode'] = stored['mode'];
    }
    return result;
  }

  protected applyOptions(options: Record<string, unknown>): void {
    if (this.isProfile(options['profile'])) {
      this.profile.set(options['profile']);
    }
    if (this.isMode(options['mode'])) {
      this.mode.set(options['mode']);
    }
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    return { profile: this.profile(), mode: this.mode() };
  }

  private async loadEngineAvailability(): Promise<void> {
    try {
      const capabilities = await this.engineWails.getLocalCapabilities();
      const check = (capabilities.checks ?? []).find(
        (entry) => entry.id === 'verapdf',
      );
      this.verapdfAvailable.set(check?.available === true);
    } catch {
      this.verapdfAvailable.set(false);
    } finally {
      this.capabilitiesLoaded.set(true);
      if (this.mode() === 'authoritative' && !this.verapdfAvailable()) {
        this.mode.set('readiness');
        this.refreshPlanForOptions();
      }
    }
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): ConformanceResult[] {
    const adopted: ConformanceResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const details = item.details;
      const profile = this.toProfile(details['profile']);
      const mode = this.toMode(details['mode']);
      if (!profile || !mode) {
        continue;
      }
      const inputPath = item.inputPath ?? '';
      adopted.push({
        inputPath,
        fileName: inputPath.split(/[\\/]/).pop() ?? inputPath,
        profile,
        mode,
        authoritative: details['authoritative'] === true,
        ready: details['ready'] === true,
        reportPath:
          typeof details['reportPath'] === 'string'
            ? details['reportPath']
            : '',
        summary: this.toSummary(details['summary']),
        checks: this.toChecks(details['checks']),
        failedRules: this.toFailedRules(details['failedRules']),
      });
    }
    return adopted;
  }

  private toChecks(raw: unknown): ConformanceCheck[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        id: typeof entry['id'] === 'string' ? entry['id'] : '',
        label: typeof entry['label'] === 'string' ? entry['label'] : '',
        status: this.toStatus(entry['status']),
        reason: typeof entry['reason'] === 'string' ? entry['reason'] : '',
      }))
      .filter((entry) => entry.id !== '');
  }

  private toFailedRules(raw: unknown): ConformanceFailedRule[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        ruleId: typeof entry['ruleId'] === 'string' ? entry['ruleId'] : '',
        description:
          typeof entry['description'] === 'string' ? entry['description'] : '',
        specification:
          typeof entry['specification'] === 'string'
            ? entry['specification']
            : undefined,
        clause: typeof entry['clause'] === 'string' ? entry['clause'] : undefined,
        testNumber:
          typeof entry['testNumber'] === 'number'
            ? entry['testNumber']
            : undefined,
        failedChecks:
          typeof entry['failedChecks'] === 'number'
            ? entry['failedChecks']
            : 0,
        location:
          typeof entry['location'] === 'string' ? entry['location'] : undefined,
        context:
          typeof entry['context'] === 'string' ? entry['context'] : undefined,
        errorMessage:
          typeof entry['errorMessage'] === 'string'
            ? entry['errorMessage']
            : undefined,
      }))
      .filter((entry) => entry.ruleId !== '');
  }

  private toSummary(raw: unknown): ConformanceSummary {
    const summary: DetailsRecord = this.isRecord(raw) ? raw : {};
    return {
      pass: this.toCount(summary['pass']),
      fail: this.toCount(summary['fail']),
      warn: this.toCount(summary['warn']),
      unknown: this.toCount(summary['unknown']),
    };
  }

  private toStatus(raw: unknown): ConformanceStatus {
    return raw === 'pass' || raw === 'fail' || raw === 'warn' ? raw : 'unknown';
  }

  private toCount(raw: unknown): number {
    return typeof raw === 'number' && Number.isFinite(raw) && raw > 0
      ? Math.trunc(raw)
      : 0;
  }

  private toProfile(raw: unknown): ConformanceProfile | null {
    return this.isProfile(raw) ? raw : null;
  }

  private toMode(raw: unknown): ConformanceMode | null {
    return this.isMode(raw) ? raw : null;
  }

  private isProfile(raw: unknown): raw is ConformanceProfile {
    return (
      raw === 'pdfa-1b' ||
      raw === 'pdfa-2b' ||
      raw === 'pdfa-3b' ||
      raw === 'pdfa-4' ||
      raw === 'pdfua-1'
    );
  }

  private isMode(raw: unknown): raw is ConformanceMode {
    return raw === 'readiness' || raw === 'authoritative';
  }

  private isRecord(raw: unknown): raw is DetailsRecord {
    return !!raw && typeof raw === 'object' && !Array.isArray(raw);
  }
}
