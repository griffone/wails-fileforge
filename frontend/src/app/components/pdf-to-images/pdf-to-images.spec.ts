import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { PdfToImages } from './pdf-to-images';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('PdfToImages', () => {
  let fixture: ComponentFixture<PdfToImages>;
  let component: PdfToImages;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const pages = (request.options['pages'] as string | undefined) ?? '';
    const pageNumbers = pages === '1,3' ? [1, 3] : [1, 2];
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.flatMap((inputPath) =>
        pageNumbers.map((page) => ({
          inputPath,
          outputPath: inputPath.replace(/\.pdf$/, `_page-${String(page).padStart(2, '0')}.png`),
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        })),
      ),
      effectiveOptions: {
        ...request.options,
        plannedPages: [],
        estimatedPixels: 1000,
        estimatedBytes: 4000,
      },
      warnings: ['A render warning from the backend.'],
    };
  }

  function fileInfo(path: string, pageCount = 10): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount,
      kind: 'pdf',
      exists: true,
    };
  }

  function terminalStatus(
    status: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId: 'job-to-images',
      success: status === 'success',
      message: 'done',
      toolId: 'tool.pdf.to_images',
      status,
      progress: { current: 4, total: 4, stage: 'rendering', message: 'Done' },
      items,
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function successItem(inputPath: string, page: number): JobResultItem {
    const outputPath = inputPath.replace(/\.pdf$/, `_page-${String(page).padStart(2, '0')}.png`);
    return {
      inputPath,
      outputPath,
      outputs: [outputPath],
      outputCount: 1,
      success: true,
      message: `Page ${page} rendered`,
      details: { page, width: 208, height: 313, dpi: 150, format: 'png' },
    };
  }

  function dpiButton(dpi: number): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-dpi="${dpi}"]`,
    ) as HTMLButtonElement;
  }

  function formatButton(format: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-format="${format}"]`,
    ) as HTMLButtonElement;
  }

  function colorButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-color-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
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
      'verifyJob',
      'openPath',
      'revealInFolder',
      'openMultipleFilesDialog',
      'openDirectoryDialog',
      'isRuntimeAvailable',
      'listTools',
      'validateJob',
      'getThumbnail',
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
      jobId: 'job-to-images',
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
      jobId: 'job-to-images',
    });
    wailsSpy.verifyJob.and.resolveTo({ success: true, message: 'ok', outputs: [] });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({ success: true, message: 'revealed' });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({ success: true, message: 'ok', tools: [] });
    wailsSpy.validateJob.and.resolveTo({ success: true, message: 'ok', valid: true });
    wailsSpy.getThumbnail.and.resolveTo(null);

    await TestBed.configureTestingModule({
      imports: [PdfToImages],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfToImages);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the manifest defaults', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(dpiButton(150).getAttribute('aria-pressed')).toBe('true');
    expect(dpiButton(300).getAttribute('aria-pressed')).toBe('false');
    expect(formatButton('png').getAttribute('aria-pressed')).toBe('true');
    expect(colorButton('color').getAttribute('aria-pressed')).toBe('true');
    expect(element.querySelector('#pdf-to-images-quality')).toBeNull();
    expect(element.querySelector('#pdf-to-images-transparent')).not.toBeNull();
    expect(component.canRun()).toBeFalse();
    expect(component.primaryLabel()).toBe('Render pages');
    expect(component.outputBadge()).toBe('PNG · 150 DPI');
  });

  it('sends exactly the manifest option keys', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.pdf.to_images');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      pages: '',
      dpi: 150,
      format: 'png',
      quality: 85,
      colorMode: 'color',
      transparent: false,
    });

    component.selectDpi(300);
    tick(250);
    flushMicrotasks();
    request = latestPlanRequest();
    expect(request.options['dpi']).toBe(300);
    expect(component.outputBadge()).toBe('PNG · 300 DPI');

    component.selectFormat('jpeg');
    tick(250);
    flushMicrotasks();
    request = latestPlanRequest();
    expect(request.options['format']).toBe('jpeg');
    expect(request.options['transparent']).toBe(false);
    expect(component.showQuality()).toBeTrue();
    expect(component.canRun()).toBeTrue();
  }));

  it('hides and resets transparency when JPEG is selected', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    const toggle = (fixture.nativeElement as HTMLElement).querySelector(
      '#pdf-to-images-transparent',
    ) as HTMLInputElement;
    toggle.checked = true;
    toggle.dispatchEvent(new Event('change'));
    tick(250);
    flushMicrotasks();
    expect(latestPlanRequest().options['transparent']).toBe(true);

    component.selectFormat('jpeg');
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.transparent()).toBeFalse();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector(
        '#pdf-to-images-transparent',
      ),
    ).toBeNull();
    expect(latestPlanRequest().options['transparent']).toBe(false);
  }));

  it('sends the page selection and re-plans', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    const input = fixture.nativeElement.querySelector(
      '#pdf-to-images-pages',
    ) as HTMLInputElement;
    input.value = '1,3';
    input.dispatchEvent(new Event('input'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(latestPlanRequest().options['pages']).toBe('1,3');
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('report_page-01.png');
    expect(text).toContain('report_page-03.png');
  }));

  it('blocks a selection that exceeds the document and mirrors server validation', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    const input = fixture.nativeElement.querySelector(
      '#pdf-to-images-pages',
    ) as HTMLInputElement;
    input.value = '5-2';
    input.dispatchEvent(new Event('input'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBeFalse();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('.field-error')
        ?.textContent,
    ).toContain('ascending order');

    const submitted = wailsSpy.planJob.calls
      .allArgs()
      .map((args) => args[0] as JobRequest)
      .filter((request) => request.options['pages'] === '5-2');
    expect(submitted).toEqual([]);
  }));

  it('blocks documents above the 500-page cap', fakeAsync(() => {
    wailsSpy.inspectFiles.and.callFake((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path, 600)),
      }),
    );

    component.onPathsSelected(['/tmp/in/huge.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.overPageCap()).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'page per-file limit',
    );
  }));

  it('renders the plan warning and the size estimate', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('A render warning from the backend.');
    expect(text).toContain('Estimated image data');
  }));

  it('groups rendered pages by input file', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('partial_success', [
        successItem('/tmp/in/first.pdf', 1),
        successItem('/tmp/in/first.pdf', 2),
        {
          ...successItem('/tmp/in/second.pdf', 1),
          success: false,
          outputs: [],
          outputCount: 0,
          details: { page: 1 },
          error: {
            code: 'EXEC_IO_TRANSIENT',
            detail_code: 'PDF_TO_IMAGES_RENDER_FAILED',
            message: 'page 1 could not be rendered',
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/first.pdf', '/tmp/in/second.pdf']);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(component.pageGroups().length).toBe(2);
    expect(component.pageGroups()[0].pages).toEqual([1, 2]);
    expect(component.pageGroups()[1].failed).toBe(1);
    expect(text).toContain('Pages by file');
    expect(text).toContain('first.pdf');
    expect(text).toContain('second.pdf');
    expect(text).toContain('2 pages');
    expect(text).toContain('1 failed');
    expect(component.terminalJob()?.status).toBe('partial_success');
  }));

  it('remembers the accepted options and restores them on init', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    component.selectDpi(600);
    component.selectFormat('jpeg');
    component.selectColorMode('gray');
    tick(250);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.pdf.to_images',
      1,
      ['pages', 'dpi', 'format', 'quality', 'colorMode', 'transparent'],
    );
    expect(stored).toEqual({
      pages: '',
      dpi: 600,
      format: 'jpeg',
      quality: 85,
      colorMode: 'gray',
      transparent: false,
    });

    const restoredFixture = TestBed.createComponent(PdfToImages);
    restoredFixture.detectChanges();
    const restored = restoredFixture.componentInstance;

    expect(restored.dpi()).toBe(600);
    expect(restored.format()).toBe('jpeg');
    expect(restored.colorMode()).toBe('gray');
    restoredFixture.destroy();
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Convierte páginas',
    );
    expect(element.textContent).toContain('Resolución');
    expect(element.textContent).toContain('Escala de grises');
  });
});
