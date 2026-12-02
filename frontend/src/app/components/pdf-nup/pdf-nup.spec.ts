import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { PdfNUp } from './pdf-nup';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('PdfNUp', () => {
  let fixture: ComponentFixture<PdfNUp>;
  let component: PdfNUp;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_nup.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 5): FileInfo {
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

  function perSheetButton(value: number): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-persheet="${value}"]`,
    ) as HTMLButtonElement;
  }

  function orientationButton(value: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-orientation="${value}"]`,
    ) as HTMLButtonElement;
  }

  function bindingButton(value: string): HTMLButtonElement | null {
    return fixture.nativeElement.querySelector(`[data-binding="${value}"]`);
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
      jobId: 'job-nup',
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
      jobId: 'job-nup',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({ success: true, message: 'ok', tools: [] });
    wailsSpy.validateJob.and.resolveTo({
      success: true,
      message: 'ok',
      valid: true,
    });

    await TestBed.configureTestingModule({
      imports: [PdfNUp],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfNUp);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the 2-up A4 portrait defaults', () => {
    expect(perSheetButton(2).getAttribute('aria-pressed')).toBe('true');
    expect(orientationButton('portrait').getAttribute('aria-pressed')).toBe('true');
    expect(component.outputBadge()).toBe('2-up · A4 · Portrait');
    expect(component.outputPagesLabel()).toBe('Add PDFs to see the page count');
    expect(component.canRun()).toBeFalse();
    expect(bindingButton('long')).toBeNull();
  });

  it('updates the output page readout from the inspected page counts', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.outputPagesLabel()).toBe('3 pages');

    component.selectPerSheet(4);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.outputPagesLabel()).toBe('2 pages');

    component.onBookletToggle({ target: { checked: true } } as unknown as Event);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.outputPagesLabel()).toBe('2 pages');

    component.selectPerSheet(2);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.outputPagesLabel()).toBe('4 pages');
  }));

  it('disables 9 and 16 in booklet mode and falls back to 2-up', fakeAsync(() => {
    component.selectPerSheet(9);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.perSheet()).toBe(9);
    expect(perSheetButton(9).disabled).toBeFalse();

    component.onBookletToggle({ target: { checked: true } } as unknown as Event);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.perSheet()).toBe(2);
    expect(perSheetButton(9).disabled).toBeTrue();
    expect(perSheetButton(16).disabled).toBeTrue();
    expect(perSheetButton(8).disabled).toBeFalse();
    expect(bindingButton('long')).not.toBeNull();
    expect(bindingButton('long')?.getAttribute('aria-pressed')).toBe('true');
  }));

  it('sends exactly the manifest option keys', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    component.selectPaper('Letter');
    component.selectOrientation('landscape');
    component.onBorderToggle({ target: { checked: true } } as unknown as Event);
    component.onBookletToggle({ target: { checked: true } } as unknown as Event);
    component.selectBinding('short');
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.nup');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      perSheet: 2,
      paper: 'Letter',
      orientation: 'landscape',
      border: true,
      booklet: true,
      binding: 'short',
    });
  }));

  it('accepts the paper select through the DOM', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    const select = fixture.nativeElement.querySelector(
      '#pdf-nup-paper',
    ) as HTMLSelectElement;
    select.value = 'A3';
    select.dispatchEvent(new Event('change'));
    tick(200);
    flushMicrotasks();

    expect(component.paper()).toBe('A3');
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Más páginas');
    expect(fixture.nativeElement.textContent).toContain('Páginas por hoja');
  });
});
