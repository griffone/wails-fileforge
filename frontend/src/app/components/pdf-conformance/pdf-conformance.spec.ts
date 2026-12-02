import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { PdfConformance, type ConformanceResult } from './pdf-conformance';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import { FileInfo, JobRequest, PlanJobResponse, Wails } from '../../services/wails';

describe('PdfConformance', () => {
  let fixture: ComponentFixture<PdfConformance>;
  let component: PdfConformance;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_conformance.json'),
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

  function result(overrides: Partial<ConformanceResult> = {}): ConformanceResult {
    return {
      inputPath: '/tmp/in/doc.pdf',
      fileName: 'doc.pdf',
      profile: 'pdfa-2b',
      mode: 'readiness',
      authoritative: false,
      ready: false,
      reportPath: '/tmp/in/doc_conformance.json',
      summary: { pass: 2, fail: 2, warn: 2, unknown: 1 },
      checks: [
        { id: 'xmp-identification', label: 'XMP conformance identifier', status: 'fail', reason: 'no pdfaid:part' },
        { id: 'fonts-embedded', label: 'Fonts embedded', status: 'pass', reason: 'all fonts are embedded' },
        { id: 'figure-alt-text', label: 'Tagged figures with /Alt', status: 'unknown', reason: 'not tagged' },
      ],
      failedRules: [],
      ...overrides,
    };
  }

  function authoritativeResult(): ConformanceResult {
    return result({
      mode: 'authoritative',
      authoritative: true,
      ready: false,
      failedRules: [
        {
          ruleId: '6.1.2-1',
          description: 'The document catalog shall contain an output intent.',
          failedChecks: 2,
          context: 'page 1',
        },
      ],
    });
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
      jobId: 'job-conformance',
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
      jobId: 'job-conformance',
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
      imports: [PdfConformance],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfConformance);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with PDF/A-2b readiness and no results', () => {
    expect(component.profile()).toBe('pdfa-2b');
    expect(component.mode()).toBe('readiness');
    expect(component.results().length).toBe(0);

    const chip = fixture.nativeElement.querySelector(
      '[data-profile="pdfa-2b"]',
    ) as HTMLButtonElement;
    expect(chip.getAttribute('aria-pressed')).toBe('true');
    expect(fixture.nativeElement.querySelector('[data-conformance-results]')).toBeNull();
  });

  it('disables authoritative mode until veraPDF is reported', fakeAsync(() => {
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.verapdfAvailable()).toBeFalse();
    const button = fixture.nativeElement.querySelector(
      '[data-conformance-mode="authoritative"]',
    ) as HTMLButtonElement;
    expect(button.disabled).toBeTrue();
    expect(
      fixture.nativeElement.querySelector('[data-verapdf-unavailable]'),
    ).not.toBeNull();

    component.verapdfAvailable.set(true);
    fixture.detectChanges();
    expect(button.disabled).toBeFalse();
  }));

  it('enables authoritative when the capability row is available', fakeAsync(() => {
    wailsSpy.getLocalCapabilities.and.resolveTo({
      success: true,
      message: 'ok',
      checks: [
        {
          id: 'verapdf',
          label: 'veraPDF',
          available: true,
          required: false,
          detail: 'Authoritative PDF/A and PDF/UA validation',
        },
      ],
      ocrLanguages: [],
    });

    fixture.destroy();
    fixture = TestBed.createComponent(PdfConformance);
    component = fixture.componentInstance;
    fixture.detectChanges();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.verapdfAvailable()).toBeTrue();
    const button = fixture.nativeElement.querySelector(
      '[data-conformance-mode="authoritative"]',
    ) as HTMLButtonElement;
    expect(button.disabled).toBeFalse();
  }));

  it('sends exactly the profile and mode option keys to the planner', fakeAsync(() => {
    component.verapdfAvailable.set(true);
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    component.selectProfile('pdfua-1');
    tick(200);
    flushMicrotasks();
    component.selectMode('authoritative');
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.conformance');
    expect(request.options).toEqual({
      profile: 'pdfua-1',
      mode: 'authoritative',
    });
  }));

  it('renders per-check status and the readiness verdict', () => {
    component.results.set([result()]);
    fixture.detectChanges();

    const rows = fixture.nativeElement.querySelectorAll('[data-check]');
    expect(rows.length).toBe(3);
    expect(
      fixture.nativeElement.querySelector('[data-check="xmp-identification"]').getAttribute('data-status'),
    ).toBe('fail');
    expect(
      fixture.nativeElement.querySelector('[data-check="fonts-embedded"] .status-pill').textContent,
    ).toContain('Pass');
    expect(rows[0].textContent).toContain('no pdfaid:part');
    expect(
      fixture.nativeElement.querySelector('[data-conformance-verdict]').textContent,
    ).toContain('Not ready');
  });

  it('renders failed veraPDF rules in authoritative mode', () => {
    component.results.set([authoritativeResult()]);
    fixture.detectChanges();

    const rule = fixture.nativeElement.querySelector(
      '[data-failed-rule="6.1.2-1"]',
    ) as HTMLElement;
    expect(rule).not.toBeNull();
    expect(rule.textContent).toContain('6.1.2-1');
    expect(rule.textContent).toContain('output intent');
    expect(rule.textContent).toContain('Context: page 1');
    expect(
      fixture.nativeElement.querySelector('[data-conformance-verdict]').textContent,
    ).toContain('Not compliant');
  });

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Preparación');
    expect(fixture.nativeElement.textContent).toContain('PDF/A y PDF/UA');
    expect(fixture.nativeElement.textContent).toContain(
      'no una certificación',
    );
  });
});
