import { Component, effect, signal } from '@angular/core';
import {
  FileText,
  FolderOpen,
  LucideAngularModule,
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
import { PDF_EINVOICE_COPY } from './pdf-einvoice-copy';

const PDF_EINVOICE_TOOL_ID = 'tool.pdf.einvoice';

export type EinvoiceProfile =
  | 'minimum'
  | 'basic-wl'
  | 'basic'
  | 'en16931'
  | 'extended';

export type EinvoiceStatus = 'pass' | 'fail' | 'warn';

/** Mirrors engine.EinvoiceCheck in internal/pdf/engine/einvoice.go. */
export interface EinvoiceCheck {
  id: string;
  label: string;
  status: EinvoiceStatus;
  reason: string;
  expected?: string;
  actual?: string;
}

/** Mirrors engine.EinvoiceLine in internal/pdf/engine/einvoice.go. */
export interface EinvoiceLine {
  id: string;
  name: string;
  quantity: string;
  unitCode?: string;
  unitPrice?: string;
  lineTotal?: string;
}

/** Mirrors engine.EinvoiceTax in internal/pdf/engine/einvoice.go. */
export interface EinvoiceTax {
  category: string;
  typeCode?: string;
  rate?: string;
  basis?: string;
  calculated?: string;
}

/** Mirrors engine.EinvoiceTotals in internal/pdf/engine/einvoice.go. */
export interface EinvoiceTotals {
  lineTotal?: string;
  taxBasis?: string;
  taxTotal?: string;
  grandTotal?: string;
  duePayable?: string;
  prepaid?: string;
  allowance?: string;
  charge?: string;
}

/** Mirrors engine.EinvoiceInvoice in internal/pdf/engine/einvoice.go. */
export interface EinvoiceInvoice {
  number: string;
  issueDate?: string;
  typeCode?: string;
  currency?: string;
  seller?: string;
  buyer?: string;
  lines: EinvoiceLine[];
  taxes: EinvoiceTax[];
  totals: EinvoiceTotals;
}

export interface EinvoiceSummary {
  pass: number;
  fail: number;
  warn: number;
}

export interface EinvoiceResult {
  inputPath: string;
  fileName: string;
  profile: EinvoiceProfile | '';
  profileUrn: string;
  attachmentName: string;
  reportPath: string;
  pdfa3: boolean;
  valid: boolean;
  summary: EinvoiceSummary;
  invoice: EinvoiceInvoice;
  checks: EinvoiceCheck[];
  note: string;
}

type DetailsRecord = Record<string, unknown>;

/**
 * Factur-X and ZUGFeRD page. The engine parses the embedded CII XML and returns
 * the invoice plus its checks in the job details; this page renders that report
 * and never re-reads the PDF. The result is a structural inspection, not an
 * EN 16931 or Schematron certification.
 */
@Component({
  selector: 'app-pdf-einvoice',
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
  templateUrl: './pdf-einvoice.html',
  styleUrls: ['./pdf-einvoice.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfEinvoice extends PdfPageOpsToolPage {
  readonly invoiceIcon = FileText;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly results = signal<EinvoiceResult[]>([]);

  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_EINVOICE_TOOL_ID,
      route: '/pdf-einvoice',
      copy: PDF_EINVOICE_COPY,
      verbPast: 'inspected',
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

  profileLabel(profile: EinvoiceProfile | ''): string {
    return profile
      ? this.i18n.t(`pdfEinvoice.profile.${profile}`)
      : this.i18n.t('pdfEinvoice.profile.unknown');
  }

  statusLabel(status: EinvoiceStatus): string {
    return this.i18n.t(`pdfEinvoice.status.${status}`);
  }

  verdictLabel(result: EinvoiceResult): string {
    return this.i18n.t(
      result.valid
        ? 'pdfEinvoice.results.verdict.valid'
        : 'pdfEinvoice.results.verdict.invalid',
    );
  }

  resultMeta(result: EinvoiceResult): string {
    return this.i18n.t('pdfEinvoice.results.meta', {
      profile: this.profileLabel(result.profile),
      attachment: result.attachmentName,
    });
  }

  pdfa3Label(result: EinvoiceResult): string {
    return this.i18n.t(
      result.pdfa3
        ? 'pdfEinvoice.pdfa3.present'
        : 'pdfEinvoice.pdfa3.missing',
    );
  }

  /** The numbers a check used, or an empty string when it had none. */
  checkNumbers(check: EinvoiceCheck): string {
    if (!check.expected && !check.actual) {
      return '';
    }
    return this.i18n.t('pdfEinvoice.results.checkNumbers', {
      expected: check.expected ?? '—',
      actual: check.actual ?? '—',
    });
  }

  hasPrepaid(result: EinvoiceResult): boolean {
    return !!result.invoice.totals.prepaid;
  }

  outputBadge(): string {
    return this.i18n.t('pdfEinvoice.badge');
  }

  protected defaultOptions(): Record<string, unknown> {
    return {};
  }

  protected normalizeOptions(
    _stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return {};
  }

  protected applyOptions(_options: Record<string, unknown>): void {
    // This tool reads no options beyond the shared output directory.
  }

  protected currentOptions(): Record<string, unknown> {
    return {};
  }

  protected buildOptions(): Record<string, unknown> {
    return {};
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): EinvoiceResult[] {
    const adopted: EinvoiceResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      const details = item.details;
      const invoice = this.toInvoice(details['invoice']);
      const inputPath = item.inputPath ?? '';
      adopted.push({
        inputPath,
        fileName: inputPath.split(/[\\/]/).pop() ?? inputPath,
        profile: this.toProfile(details['profile']),
        profileUrn:
          typeof details['profileUrn'] === 'string'
            ? details['profileUrn']
            : '',
        attachmentName:
          typeof details['attachmentName'] === 'string'
            ? details['attachmentName']
            : '',
        reportPath:
          typeof details['reportPath'] === 'string'
            ? details['reportPath']
            : '',
        pdfa3: details['pdfa3'] === true,
        valid: details['valid'] === true,
        summary: this.toSummary(details['summary']),
        invoice,
        checks: this.toChecks(details['checks']),
        note: typeof details['note'] === 'string' ? details['note'] : '',
      });
    }
    return adopted;
  }

  private toInvoice(raw: unknown): EinvoiceInvoice {
    const value = this.isRecord(raw) ? raw : {};
    const totals = this.isRecord(value['totals']) ? value['totals'] : {};
    return {
      number: this.text(value['number']),
      issueDate: this.text(value['issueDate']),
      typeCode: this.text(value['typeCode']),
      currency: this.text(value['currency']),
      seller: this.text(value['seller']),
      buyer: this.text(value['buyer']),
      lines: this.toLines(value['lines']),
      taxes: this.toTaxes(value['taxes']),
      totals: {
        lineTotal: this.text(totals['lineTotal']),
        taxBasis: this.text(totals['taxBasis']),
        taxTotal: this.text(totals['taxTotal']),
        grandTotal: this.text(totals['grandTotal']),
        duePayable: this.text(totals['duePayable']),
        prepaid: this.text(totals['prepaid']),
        allowance: this.text(totals['allowance']),
        charge: this.text(totals['charge']),
      },
    };
  }

  private toLines(raw: unknown): EinvoiceLine[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        id: this.text(entry['id']),
        name: this.text(entry['name']),
        quantity: this.text(entry['quantity']),
        unitCode: this.text(entry['unitCode']) || undefined,
        unitPrice: this.text(entry['unitPrice']) || undefined,
        lineTotal: this.text(entry['lineTotal']) || undefined,
      }));
  }

  private toTaxes(raw: unknown): EinvoiceTax[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        category: this.text(entry['category']),
        typeCode: this.text(entry['typeCode']) || undefined,
        rate: this.text(entry['rate']) || undefined,
        basis: this.text(entry['basis']) || undefined,
        calculated: this.text(entry['calculated']) || undefined,
      }));
  }

  private toChecks(raw: unknown): EinvoiceCheck[] {
    if (!Array.isArray(raw)) {
      return [];
    }
    return raw
      .filter((entry): entry is DetailsRecord => this.isRecord(entry))
      .map((entry) => ({
        id: this.text(entry['id']),
        label: this.text(entry['label']),
        status: this.toStatus(entry['status']),
        reason: this.text(entry['reason']),
        expected: this.text(entry['expected']) || undefined,
        actual: this.text(entry['actual']) || undefined,
      }))
      .filter((entry) => entry.id !== '');
  }

  private toSummary(raw: unknown): EinvoiceSummary {
    const summary: DetailsRecord = this.isRecord(raw) ? raw : {};
    return {
      pass: this.toCount(summary['pass']),
      fail: this.toCount(summary['fail']),
      warn: this.toCount(summary['warn']),
    };
  }

  private toStatus(raw: unknown): EinvoiceStatus {
    return raw === 'pass' || raw === 'fail' ? raw : 'warn';
  }

  private toProfile(raw: unknown): EinvoiceProfile | '' {
    return raw === 'minimum' ||
      raw === 'basic-wl' ||
      raw === 'basic' ||
      raw === 'en16931' ||
      raw === 'extended'
      ? raw
      : '';
  }

  private toCount(raw: unknown): number {
    return typeof raw === 'number' && Number.isFinite(raw) && raw > 0
      ? Math.trunc(raw)
      : 0;
  }

  private text(raw: unknown): string {
    return typeof raw === 'string' ? raw.trim() : '';
  }

  private isRecord(raw: unknown): raw is DetailsRecord {
    return !!raw && typeof raw === 'object' && !Array.isArray(raw);
  }
}
