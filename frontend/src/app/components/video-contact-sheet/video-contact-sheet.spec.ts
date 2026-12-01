import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { VideoContactSheet } from './video-contact-sheet';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('VideoContactSheet', () => {
  let fixture: ComponentFixture<VideoContactSheet>;
  let component: VideoContactSheet;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const options = request.options ?? {};
    const rows = Number(options['rows'] ?? 4);
    const cols = Number(options['cols'] ?? 4);
    const thumbWidth = Number(options['thumbWidth'] ?? 320);
    const format = String(options['format'] ?? 'jpeg');
    const thumbHeight = 180;
    const tiles = rows * cols;

    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths[0] ?? '',
          outputPath: `/tmp/clip_contact.${format === 'png' ? 'png' : 'jpg'}`,
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        rows,
        cols,
        thumbWidth,
        thumbHeight,
        interval: options['interval'],
        sampleFPS: tiles / 20,
        format,
        quality: options['quality'],
        tileCount: tiles,
        sampleCount: tiles,
        sheetWidth: cols * thumbWidth,
        sheetHeight: rows * thumbHeight,
        durationSeconds: 20,
      },
      warnings: [
        'This version does not label tiles with timestamps: ffmpeg drawtext needs a font dependency, so labels are intentionally omitted.',
      ],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 2048,
      durationSeconds: 20,
      kind: 'video',
      exists: true,
    };
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function runButton(): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      '.action-primary',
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
      'verifyJob',
      'openPath',
      'revealInFolder',
      'openFileDialog',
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
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-sheet',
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
      jobId: 'job-sheet',
    });
    wailsSpy.verifyJob.and.resolveTo({
      success: true,
      message: 'ok',
      outputs: [],
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openFileDialog.and.resolveTo('');
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({
      success: true,
      message: 'ok',
      tools: [],
    });
    wailsSpy.validateJob.and.resolveTo({
      success: true,
      message: 'ok',
      valid: true,
    });

    await TestBed.configureTestingModule({
      imports: [VideoContactSheet],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoContactSheet);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with a 4×4 grid and a disabled run', () => {
    expect(component.rows()).toBe(4);
    expect(component.cols()).toBe(4);
    expect(component.thumbWidth()).toBe(320);
    expect(component.format()).toBe('jpeg');
    expect(component.quality()).toBe(90);
    expect(component.tileCount()).toBe(16);
    expect(component.canRun()).toBeFalse();
    expect(runButton().disabled).toBeTrue();
  });

  it('plans the default 4×4 sheet and renders the tile readout', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.video.contact_sheet');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      rows: 4,
      cols: 4,
      thumbWidth: 320,
      format: 'jpeg',
      quality: 90,
      interval: 0,
    });
    expect(component.planTileCount()).toBe(16);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.tile-count-readout')?.textContent).toContain(
      '16 tiles',
    );
    expect(element.textContent).toContain('1280 × 720 px');
    expect(component.canRun()).toBeTrue();
  }));

  it('updates the tile readout live and reports the sampled count', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();
    tick(250);
    flushMicrotasks();

    component.onGridInput('cols', inputEvent('6'));
    component.onIntervalInput(inputEvent('5'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.tileCount()).toBe(24);
    expect(component.sampleCount()).toBe(5);
    const readout = (fixture.nativeElement as HTMLElement).querySelector(
      '.tile-count-readout',
    );
    expect(readout?.textContent).toContain('5 of 24 sampled');
  }));

  it('disables the run when the grid is invalid', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();

    component.onGridInput('rows', inputEvent('9'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.gridError()).toContain('1 and 8');
    expect(component.canRun()).toBeFalse();
    expect(runButton().disabled).toBeTrue();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Rows and columns must be between 1 and 8.',
    );
  }));

  it('sends format and quality in the plan request', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();

    component.onFormatChange(inputEvent('png'));
    component.onQualityInput(inputEvent('70'));
    tick(250);
    flushMicrotasks();

    const request = lastPlanRequest();
    expect(request.options?.['format']).toBe('png');
    expect(request.options?.['quality']).toBe(70);
  }));
});
