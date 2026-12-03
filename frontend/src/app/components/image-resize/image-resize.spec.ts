import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { ImageResize } from './image-resize';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { FormatSupportService } from '../../services/format-support.service';
import { FakeFormatSupport, createFakeFormatSupport } from '../../../testing/format-support';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('ImageResize', () => {
  let fixture: ComponentFixture<ImageResize>;
  let component: ImageResize;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let formatSupport: FakeFormatSupport;

  function plannedImages(request: JobRequest): Record<string, unknown>[] {
    return request.inputPaths.map((inputPath, index) => ({
      inputPath,
      outputPath: inputPath.replace(/\.[^./\\]+$/, '_resized.png'),
      sourceWidth: 4000,
      sourceHeight: 3000,
      width: 1920 - index,
      height: 1440,
      resample: true,
      upscale: false,
      format: 'png',
      axis: 'width',
    }));
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_resized.png'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: {
        ...request.options,
        plannedImages: plannedImages(request),
      },
      warnings: ['A resize warning from the backend.'],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'png',
      sizeBytes: 4096,
      width: 4000,
      height: 3000,
      kind: 'image',
      exists: true,
    };
  }

  function terminalStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.image.resize',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'running', message: 'Finished' },
      items: [
        {
          inputPath: '/tmp/in/photo.png',
          outputPath: '/tmp/in/photo_resized.png',
          outputs: ['/tmp/in/photo_resized.png'],
          outputCount: 1,
          success: true,
          message: 'resized',
          details: { width: 1920, height: 1440, resampled: true },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  beforeEach(async () => {
    formatSupport = createFakeFormatSupport();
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
      'listPresets',
    ]);
    wailsSpy.listPresets.and.resolveTo({
      success: true,
      message: 'ok',
      presets: [],
    });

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
      jobId: 'job-resize',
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
      jobId: 'job-resize',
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
      imports: [ImageResize],
      providers: [
        { provide: Wails, useValue: wailsSpy },
        { provide: FormatSupportService, useValue: formatSupport },
      ],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ImageResize);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  function query<T extends HTMLElement>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  it('renders the manifest defaults', () => {
    expect(query('[data-mode="longestEdge"]')?.getAttribute('aria-pressed')).toBe('true');
    expect(query('[data-longest-edge="1920"]')?.getAttribute('aria-pressed')).toBe('true');
    expect((query('#image-resize-no-upscale') as HTMLInputElement).checked).toBeTrue();
    expect((query('#image-resize-strip-metadata') as HTMLInputElement).checked).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect(component.primaryLabel()).toBe('Resize images');
    expect(component.outputBadge()).toBe('1920 px');
  });

  it('fills the field from a preset chip and re-plans', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();
    fixture.detectChanges();

    (query('[data-longest-edge="800"]') as HTMLButtonElement).click();
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.longestEdge()).toBe(800);
    expect((query('#image-resize-longest-edge') as HTMLInputElement).value).toBe('800');
    expect(latestPlanRequest().options['longestEdge']).toBe(800);
    expect(component.outputBadge()).toBe('800 px');
  }));

  it('sends only the keys of the active mode', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();

    expect(latestPlanRequest().options).toEqual({
      mode: 'longestEdge',
      longestEdge: 1920,
      allowUpscale: false,
      format: 'keep',
      quality: 82,
      metadata: 'strip',
    });

    component.selectMode('percent');
    tick(250);
    flushMicrotasks();
    expect(latestPlanRequest().options).toEqual({
      mode: 'percent',
      percent: 50,
      allowUpscale: false,
      format: 'keep',
      quality: 82,
      metadata: 'strip',
    });

    component.selectMode('exact');
    tick(250);
    flushMicrotasks();
    const exact = latestPlanRequest().options;
    expect(exact['width']).toBe(800);
    expect(exact['height']).toBe(600);
    expect(exact['fit']).toBe('contain');
  }));

  it('blocks an invalid exact size before planning', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();
    component.selectMode('exact');
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    const width = query('#image-resize-width') as HTMLInputElement;
    width.value = '0';
    width.dispatchEvent(new Event('input'));
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.exactError()).toContain('between 1 and 20000');
    expect(component.canRun()).toBeFalse();
    expect(query('.field-error')?.textContent).toContain('between 1 and 20000');

    const invalidPlans = wailsSpy.planJob.calls
      .allArgs()
      .map((args) => args[0] as JobRequest)
      .filter((request) => request.options['width'] === 0);
    expect(invalidPlans).toEqual([]);
  }));

  it('fills the exact size from a social shortcut chip', fakeAsync(() => {
    component.selectMode('exact');
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    (query('[data-shortcut="share"]') as HTMLButtonElement).click();
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.exactWidth()).toBe(1200);
    expect(component.exactHeight()).toBe(630);
    expect((query('#image-resize-width') as HTMLInputElement).value).toBe('1200');
    expect((query('#image-resize-height') as HTMLInputElement).value).toBe('630');
  }));

  it('renders the plan warning and the per-file dimensions', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png', '/tmp/in/second.png']);
    flushMicrotasks();
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('A resize warning from the backend.');
    expect(text).toContain('photo.png');
    expect(text).toContain('second.png');
    expect(text).toContain('4000×3000 → 1920×1440');
    expect(text).toContain('4000×3000 → 1919×1440');
  }));

  it('shows quality only for lossy formats and sends the format', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(query('#image-resize-quality')).toBeNull();

    component.selectFormat('jpeg');
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.showQuality()).toBeTrue();
    expect(query('#image-resize-quality')).not.toBeNull();
    expect(latestPlanRequest().options['format']).toBe('jpeg');
  }));

  it('renders the result card with the shared verb', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(terminalStatus('job-resize'));

    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.terminalJob()?.status).toBe('success');
    expect(fixture.nativeElement.textContent).toContain('1 image resized');
    expect(fixture.nativeElement.textContent).toContain('photo_resized.png');
  }));

  it('remembers the accepted options and restores them on init', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photo.png']);
    flushMicrotasks();

    component.selectMode('percent');
    component.selectPercent(25);
    component.selectFormat('webp');
    tick(250);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.image.resize',
      1,
      [
        'mode',
        'longestEdge',
        'percent',
        'width',
        'height',
        'fit',
        'dontUpscale',
        'format',
        'quality',
        'stripMetadata',
      ],
    );
    expect(stored).toEqual({
      mode: 'percent',
      longestEdge: 1920,
      percent: 25,
      width: 800,
      height: 600,
      fit: 'contain',
      dontUpscale: true,
      format: 'webp',
      quality: 82,
      stripMetadata: true,
    });

    const restoredFixture = TestBed.createComponent(ImageResize);
    restoredFixture.detectChanges();
    const restored = restoredFixture.componentInstance;

    expect(restored.mode()).toBe('percent');
    expect(restored.percent()).toBe(25);
    expect(restored.format()).toBe('webp');
    restoredFixture.destroy();
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Cambia el tamaño',
    );
    expect(element.textContent).toContain('Modo');
    expect(element.textContent).toContain('Lado mayor');
  });

  it('disables the AVIF format card and explains when it is unavailable', () => {
    formatSupport.writeAVIF.set(false);
    fixture.detectChanges();

    const card = (fixture.nativeElement as HTMLElement).querySelector(
      '[data-format="avif"]',
    ) as HTMLButtonElement;
    expect(card.disabled).toBeTrue();
    expect(card.textContent).toContain('unavailable in this build');

    formatSupport.writeAVIF.set(true);
    fixture.detectChanges();
    expect(card.disabled).toBeFalse();
  });
});
