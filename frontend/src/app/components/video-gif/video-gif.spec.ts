import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { VideoGif } from './video-gif';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('VideoGif', () => {
  let fixture: ComponentFixture<VideoGif>;
  let component: VideoGif;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const options = request.options ?? {};
    const duration = Number(options['duration'] ?? 0);
    const fps = Number(options['fps'] ?? 12);
    const width = Number(options['width'] ?? 480);
    const height = Math.round(width * (1080 / 1920) / 2) * 2;
    const estimatedBytes = Math.round(width * height * fps * duration * 0.12);
    const warnings = [
      'GIF always re-encodes: the clip is rebuilt from decoded frames, so a stream copy is impossible and quality is lossy.',
    ];
    if (duration > 30) {
      warnings.push(
        `This clip is ${duration.toFixed(1)} s. At ${width} px and ${fps} fps the GIF is estimated around 9.0 MiB; shorten the clip or lower fps/width to keep it small.`,
      );
    }

    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths[0] ?? '',
          outputPath: '/tmp/clip_clip.gif',
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        start: options['start'],
        duration,
        fps,
        width,
        dither: options['dither'],
        loop: options['loop'],
        expectedWidth: width,
        expectedHeight: height,
        estimatedBytes,
        sourceDuration: 60,
      },
      warnings,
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
      durationSeconds: 60,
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
      'registerMediaPath',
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
      jobId: 'job-gif',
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
      jobId: 'job-gif',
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
    wailsSpy.registerMediaPath.and.resolveTo({
      success: true,
      message: 'ok',
      url: '/media/token',
    });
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
      imports: [VideoGif],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoGif);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with the manifest defaults and a disabled run', () => {
    expect(component.fps()).toBe(12);
    expect(component.width()).toBe(480);
    expect(component.dither()).toBe('sierra2_4a');
    expect(component.loop()).toBe(0);
    expect(component.canRun()).toBeFalse();
    expect(runButton().disabled).toBeTrue();
  });

  it('plans the default 5 s clip and renders the estimated size', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.selectedPaths()).toEqual(['/tmp/clip.mp4']);
    expect(component.durationSeconds()).toBe(5);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.video.gif');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      start: 0,
      duration: 5,
      fps: 12,
      width: 480,
      dither: 'sierra2_4a',
      loop: 0,
    });
    expect(component.estimatedBytes()).toBeGreaterThan(0);

    const element = fixture.nativeElement as HTMLElement;
    const estimate = element.querySelector('.video-gif-estimate');
    expect(estimate?.textContent?.trim()).not.toBe('Waiting for the plan');
    expect(component.canRun()).toBeTrue();
  }));

  it('warns when the clip is longer than 30 seconds', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();

    const input = (fixture.nativeElement as HTMLElement).querySelector(
      '#video-gif-duration',
    ) as HTMLInputElement;
    input.value = '45';
    input.dispatchEvent(new Event('input'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.longClip()).toBeTrue();
    expect(component.estimatedSizeLabel()).not.toBe('');
    expect(component.canRun()).toBeTrue();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.textContent).toContain('Over 30 s');
    expect(element.textContent).toContain('estimated around');
  }));

  it('blocks a duration over the 120 second cap', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();

    const input = (fixture.nativeElement as HTMLElement).querySelector(
      '#video-gif-duration',
    ) as HTMLInputElement;
    input.value = '121';
    input.dispatchEvent(new Event('input'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.durationError()).toContain('120');
    expect(component.canRun()).toBeFalse();
    expect(runButton().disabled).toBeTrue();
  }));

  it('sends the selected dither and counter values', fakeAsync(() => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    flushMicrotasks();

    component.selectDither('bayer');
    component.onFPSInput(inputEvent('15'));
    component.onWidthInput(inputEvent('640'));
    component.onLoopInput(inputEvent('3'));
    tick(250);
    flushMicrotasks();

    const request = lastPlanRequest();
    expect(request.options?.['dither']).toBe('bayer');
    expect(request.options?.['fps']).toBe(15);
    expect(request.options?.['width']).toBe(640);
    expect(request.options?.['loop']).toBe(3);
  }));
});
