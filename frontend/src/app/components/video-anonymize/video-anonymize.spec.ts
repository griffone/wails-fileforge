import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { EMPTY, Subject } from 'rxjs';

import { VideoAnonymize } from './video-anonymize';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  ToolchainStatus,
  Wails,
} from '../../services/wails';

describe('VideoAnonymize', () => {
  let fixture: ComponentFixture<VideoAnonymize>;
  let component: VideoAnonymize;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function toolchain(ready: boolean): ToolchainStatus {
    return {
      success: true,
      message: 'ok',
      ready,
      installing: false,
      percent: ready ? 100 : 0,
      storageDir: '/home/user/.local/share/fileforge/toolchain',
      components: [
        {
          id: 'anonymize',
          label: 'Face detection engine',
          ready,
          required: false,
          standard: true,
          detail: ready
            ? 'Local face detection engine'
            : 'The face detection engine is not installed. Run Install / repair.',
        },
        {
          id: 'anonymize-model',
          label: 'Face detection model',
          ready,
          required: false,
          standard: true,
          detail: ready
            ? 'Local face detection model'
            : 'The face detection model is not installed. Run Install / repair.',
        },
      ],
      model: 'medium',
      ocrLanguages: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 4096,
      kind: 'video',
      width: 1920,
      height: 1080,
      durationSeconds: 5,
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to anonymize faces in 1 video.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_anon.mp4'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function create(status: ToolchainStatus = toolchain(true)): void {
    wailsSpy.getToolchainStatus.and.resolveTo(status);
    fixture = TestBed.createComponent(VideoAnonymize);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getToolchainStatus',
      'getToolchainInstallState',
      'startToolchainInstall',
      'cancelToolchainInstall',
      'inspectFiles',
      'getThumbnail',
      'planJob',
      'runJob',
      'getJobStatus',
      'cancelJob',
      'openDirectoryDialog',
      'openMultipleFilesDialog',
      'openPath',
      'revealInFolder',
      'verifyJob',
    ]);
    (wailsSpy as unknown as { jobProgress$: unknown }).jobProgress$ = EMPTY;
    (wailsSpy as unknown as { toolchainInstall$: unknown }).toolchainInstall$ =
      EMPTY;
    jobStateSubject = new Subject<JobResult>();
    (wailsSpy as unknown as { jobState$: unknown }).jobState$ =
      jobStateSubject.asObservable();

    wailsSpy.getToolchainStatus.and.resolveTo(toolchain(true));
    wailsSpy.getToolchainInstallState.and.resolveTo(toolchain(true));
    wailsSpy.startToolchainInstall.and.resolveTo(toolchain(false));
    wailsSpy.cancelToolchainInstall.and.resolveTo(toolchain(false));
    wailsSpy.inspectFiles.and.callFake((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.planJob.and.callFake((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'video-anon-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.resolveTo({
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId: 'video-anon-1',
        success: false,
        message: 'running',
        toolId: 'tool.video.anonymize',
        status: 'running',
        progress: { current: 0, total: 1, stage: 'running', message: 'running' },
        items: [],
        startedAt: 1,
      },
    });
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancel requested',
      jobId: 'video-anon-1',
    });
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openPath.and.resolveTo({ success: true, message: '' });
    wailsSpy.revealInFolder.and.resolveTo({ success: true, message: '' });
    wailsSpy.verifyJob.and.resolveTo({
      success: false,
      message: 'unavailable',
      outputs: [],
    });

    await TestBed.configureTestingModule({
      imports: [VideoAnonymize],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
  });

  afterEach(() => {
    fixture?.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans with the default frame step and blur options', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    tick(250);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent()
      .args[0] as JobRequest;
    expect(request.toolId).toBe('tool.video.anonymize');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      frameStep: 3,
      method: 'blur',
      strength: 50,
      scoreThreshold: 0.6,
      expand: 0.15,
    });
    expect(component.canRun()).toBeTrue();
  }));

  it('states that detection runs every N frames', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'Detection runs every 3 frames',
    );

    component.onFrameStepChange({ target: { value: '5' } } as unknown as Event);
    flushMicrotasks();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'Detection runs every 5 frames',
    );
  }));

  it('keeps the threat sentence visible next to the verdict', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    tick(250);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();

    jobStateSubject.next({
      jobId: 'video-anon-1',
      success: true,
      message: 'done',
      toolId: 'tool.video.anonymize',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/clip.mp4',
          outputPath: '/tmp/in/clip_anon.mp4',
          outputs: ['/tmp/in/clip_anon.mp4'],
          outputCount: 1,
          success: true,
          message: '150 frames, 50 sampled, 2 faces, 5.0 s',
          details: {
            frames: 150,
            sampledFrames: 50,
            faces: 2,
            durationSeconds: 5,
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    flushMicrotasks();
    fixture.detectChanges();

    expect(query<HTMLElement>('.verdict-panel')?.textContent).toContain(
      'Detection runs every 3 frames',
    );
    expect(query<HTMLElement>('.verdict-panel')?.textContent).toContain(
      'reduces the chance of recognition',
    );
  }));

  it('blocks plan and run when the pack is missing', fakeAsync(() => {
    create(toolchain(false));
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.packReady()).toBeFalse();
    component.onPathsSelected(['/tmp/in/clip.mp4']);
    tick(250);
    flushMicrotasks();

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBeFalse();
  }));

  it('localizes the sampling sentence into Spanish', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'La detección se ejecuta cada 3 fotogramas',
    );
  }));
});
