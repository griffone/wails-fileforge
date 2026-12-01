import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { PdfStamp } from './pdf-stamp';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('PdfStamp', () => {
  let fixture: ComponentFixture<PdfStamp>;
  let component: PdfStamp;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_stamped.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 3): FileInfo {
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

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  function anchorButton(anchor: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-anchor="${anchor}"]`,
    ) as HTMLButtonElement;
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
      'openFileDialog',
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
      jobId: 'job-stamp',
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
      jobId: 'job-stamp',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openFileDialog.and.resolveTo('');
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
      imports: [PdfStamp],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfStamp);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the page-number defaults and the live example', () => {
    expect(modeButton('pageNumbers').getAttribute('aria-selected')).toBe('true');
    expect(component.primaryLabel()).toBe('Add PDFs to stamp');
    expect(component.liveExample()).toBe('1');
    expect(component.canRun()).toBeFalse();
    expect(
      (fixture.nativeElement.querySelector('#pdf-stamp-pages') as HTMLInputElement)
        .value,
    ).toBe('');
  });

  it('sends exactly the Bates option keys', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    flushMicrotasks();

    component.selectMode('bates');
    component.onPrefixInput(changeEvent('ABC'));
    component.onPaddingInput(changeEvent('4'));
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.stamp');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      mode: 'bates',
      pageSelection: '',
      anchor: 'br',
      fontSize: 10,
      color: '#000000',
      opacity: 1,
      margin: 24,
      prefix: 'ABC',
      suffix: '',
      separator: '-',
      padding: 4,
      startNumber: 1,
    });
    expect(component.liveExample()).toBe('ABC-0001');
  }));

  it('moves the anchor with the 3x3 picker', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    flushMicrotasks();

    expect(
      (fixture.nativeElement as HTMLElement).querySelectorAll('[data-anchor]')
        .length,
    ).toBe(9);
    expect(anchorButton('bc').getAttribute('aria-pressed')).toBe('true');

    anchorButton('tl').click();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(anchorButton('tl').getAttribute('aria-pressed')).toBe('true');
    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['anchor']).toBe('tl');
  }));

  it('validates the page range against the inspected page count', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    component.onPagesInput(changeEvent('5'));
    fixture.detectChanges();

    expect(component.pageError()).toContain('3');
    expect(component.canRun()).toBeFalse();

    component.onPagesInput(changeEvent('1-2'));
    fixture.detectChanges();

    expect(component.pageError()).toBe('');
    expect(component.canRun()).toBeTrue();
  }));

  it('requires an image for the image stamp and rejects other formats', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    flushMicrotasks();

    component.selectMode('imageStamp');
    fixture.detectChanges();

    expect(component.imageError()).toBe('Choose a PNG or JPEG image.');
    expect(component.canRun()).toBeFalse();

    component.setImage('/tmp/signature.gif');
    expect(component.imageError()).toBe(
      'The stamp image must be a PNG or JPEG file.',
    );

    component.setImage('/tmp/signature.png');
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.imageError()).toBe('');
    expect(component.canRun()).toBeTrue();
    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['imagePath']).toBe('/tmp/signature.png');
    expect(request.options['scale']).toBe(0.25);
  }));

  it('switches the watermark placement and explains repeated text', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    flushMicrotasks();

    component.selectMode('watermark');
    fixture.detectChanges();

    expect(component.placement()).toBe('watermark');
    expect(component.liveExample()).toBe('CONFIDENTIAL');

    component.selectPlacement('stamp');
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['placement']).toBe('stamp');
    expect(request.options['repeat']).toBeFalse();
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Bates y sellos');
    expect(fixture.nativeElement.textContent).toContain('Números de página');
  });
});
