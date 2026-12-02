import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { PdfEinvoice, type EinvoiceResult } from './pdf-einvoice';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import { FileInfo, JobRequest, PlanJobResponse, Wails } from '../../services/wails';

describe('PdfEinvoice', () => {
  let fixture: ComponentFixture<PdfEinvoice>;
  let component: PdfEinvoice;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_invoice.json'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount: 1,
      kind: 'pdf',
      exists: true,
    };
  }

  function result(overrides: Partial<EinvoiceResult> = {}): EinvoiceResult {
    return {
      inputPath: '/tmp/in/invoice.pdf',
      fileName: 'invoice.pdf',
      profile: 'en16931',
      profileUrn: 'urn:cen.eu:en16931:2017',
      attachmentName: 'factur-x.xml',
      reportPath: '/tmp/in/invoice_invoice.json',
      pdfa3: true,
      valid: true,
      summary: { pass: 7, fail: 0, warn: 1 },
      invoice: {
        number: 'INV-42',
        issueDate: '2026-01-15',
        currency: 'EUR',
        seller: 'Acme',
        buyer: 'Globex',
        lines: [
          {
            id: '1',
            name: 'Widget',
            quantity: '2',
            unitCode: 'C62',
            unitPrice: '50.00',
            lineTotal: '100.00',
          },
        ],
        taxes: [{ category: 'S', rate: '10.00', basis: '100.00', calculated: '10.00' }],
        totals: {
          lineTotal: '100.00',
          taxBasis: '100.00',
          taxTotal: '10.00',
          grandTotal: '110.00',
          duePayable: '110.00',
        },
      },
      checks: [
        {
          id: 'line-total-sum',
          label: 'Sum of line totals equals the header line total',
          status: 'pass',
          reason: '1 line total adds up to 100.00, matching the header',
          expected: '100.00',
          actual: '100.00',
        },
        {
          id: 'pdfa3-wrapper',
          label: 'PDF/A-3 wrapper (pdfaid:part=3)',
          status: 'warn',
          reason: 'the document has no XMP metadata',
        },
      ],
      note: 'Structural and arithmetic inspection only; this is not an EN 16931 or Schematron certification.',
      ...overrides,
    };
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'planJob',
      'inspectFiles',
      'runJob',
      'getJobStatus',
      'cancelJob',
      'openPath',
      'revealInFolder',
      'openMultipleFilesDialog',
      'openDirectoryDialog',
      'isRuntimeAvailable',
      'listTools',
      'validateJob',
      'getThumbnail',
      'getLocalCapabilities',
    ]);

    wailsSpy.planJob.and.callFake((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.and.callFake((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-einvoice',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.resolveTo({
      success: true,
      message: 'running',
      found: false,
    });
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancelled',
      jobId: 'job-einvoice',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({ success: true, message: 'revealed' });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({ success: true, message: 'ok', tools: [] });
    wailsSpy.validateJob.and.resolveTo({ success: true, message: 'ok', valid: true });
    wailsSpy.getLocalCapabilities.and.resolveTo({
      success: true,
      message: 'ok',
      checks: [],
      ocrLanguages: [],
    });

    await TestBed.configureTestingModule({
      imports: [PdfEinvoice],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfEinvoice);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with no results and the structural note', () => {
    expect(component.results().length).toBe(0);
    expect(fixture.nativeElement.querySelector('[data-einvoice-results]')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('not an EN 16931');
  });

  it('sends no option keys beyond the output directory to the planner', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/invoice.pdf']);
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.einvoice');
    expect(request.options).toEqual({});
  }));

  it('renders the invoice header, totals, tax, lines and checks', () => {
    component.results.set([result()]);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent;
    expect(text).toContain('INV-42');
    expect(text).toContain('2026-01-15');
    expect(text).toContain('Acme');
    expect(text).toContain('Globex');
    expect(text).toContain('EN 16931');

    const totals = fixture.nativeElement.querySelector('[data-einvoice-totals]');
    expect(totals.textContent).toContain('110.00');

    const taxes = fixture.nativeElement.querySelectorAll('[data-einvoice-tax]');
    expect(taxes.length).toBe(1);
    expect(taxes[0].textContent).toContain('10.00');

    const lines = fixture.nativeElement.querySelectorAll('[data-einvoice-line]');
    expect(lines.length).toBe(1);
    expect(lines[0].textContent).toContain('Widget');

    const checks = fixture.nativeElement.querySelectorAll('[data-check]');
    expect(checks.length).toBe(2);
    expect(
      fixture.nativeElement.querySelector('[data-check="pdfa3-wrapper"]').getAttribute('data-status'),
    ).toBe('warn');
    expect(
      fixture.nativeElement.querySelector('[data-check="line-total-sum"] [data-check-numbers]')
        .textContent,
    ).toContain('Expected 100.00');

    expect(
      fixture.nativeElement.querySelector('[data-einvoice-verdict]').textContent,
    ).toContain('Arithmetic consistent');
    expect(
      fixture.nativeElement.querySelector('[data-pdfa3]').textContent,
    ).toContain('PDF/A-3 wrapper');
  });

  it('shows a failing verdict and the prepaid row when present', () => {
    component.results.set([
      result({
        valid: false,
        summary: { pass: 6, fail: 1, warn: 1 },
        invoice: {
          ...result().invoice,
          totals: { ...result().invoice.totals, prepaid: '10.00', duePayable: '100.00' },
        },
      }),
    ]);
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-einvoice-verdict]').textContent,
    ).toContain('Checks failed');
    const totals = fixture.nativeElement.querySelector('[data-einvoice-totals]');
    expect(totals.textContent).toContain('10.00');
    expect(totals.textContent).toContain('100.00');
  });

  it('renders the page copy and note in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    component.results.set([result()]);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent;
    expect(text).toContain('Factur-X y ZUGFeRD');
    expect(text).toContain('no es una certificación EN 16931');
    expect(text).toContain('Comprobaciones');
  });
});
