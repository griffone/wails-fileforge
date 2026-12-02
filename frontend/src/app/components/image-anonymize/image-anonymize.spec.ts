import {
  ComponentFixture,
  discardPeriodicTasks,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { EMPTY, Subject } from 'rxjs';

import { ImageAnonymize } from './image-anonymize';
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

describe('ImageAnonymize', () => {
  let fixture: ComponentFixture<ImageAnonymize>;
  let component: ImageAnonymize;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobStateSubject: Subject<JobResult>;

  const THREAT_EN =
    'Face anonymisation reduces the chance of recognition; it is not a guarantee.';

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
      sizeBytes: 2048,
      kind: 'image',
      width: 640,
      height: 480,
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to anonymize faces in 1 image.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_anon.png'),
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
    fixture = TestBed.createComponent(ImageAnonymize);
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
      'getImagePreviewSource',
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
    wailsSpy.getImagePreviewSource.and.resolveTo({
      success: true,
      message: 'ok',
      dataBase64: 'AAAA',
      mimeType: 'image/png',
    });
    wailsSpy.planJob.and.callFake((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'anon-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.resolveTo({
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId: 'anon-job-1',
        success: false,
        message: 'running',
        toolId: 'tool.image.anonymize',
        status: 'running',
        progress: { current: 0, total: 1, stage: 'running', message: 'running' },
        items: [],
        startedAt: 1,
      },
    });
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancel requested',
      jobId: 'anon-job-1',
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
      imports: [ImageAnonymize],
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

  it('plans with the default blur options', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.packReady()).toBeTrue();
    expect(component.packBadge()).toBe('Pack ready');

    component.onPathsSelected(['/tmp/in/photo.png']);
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    const request = wailsSpy.planJob.calls.mostRecent()
      .args[0] as JobRequest;
    expect(request.toolId).toBe('tool.image.anonymize');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      method: 'blur',
      strength: 50,
      scoreThreshold: 0.6,
      expand: 0.15,
    });
    expect(component.canRun()).toBeTrue();
  }));

  it('keeps the threat sentence visible and untruncated', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    const threat = query<HTMLElement>('.threat-banner');
    expect(threat?.textContent).toContain(THREAT_EN);
  }));

  it('sends mosaic and the adjusted sliders to the plan', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    component.onPathsSelected(['/tmp/in/photo.png']);
    tick(250);
    flushMicrotasks();

    component.setMethod('mosaic');
    component.onStrengthInput({ target: { value: '80' } } as unknown as Event);
    component.onThresholdInput({
      target: { value: '0.4' },
    } as unknown as Event);
    component.onExpandInput({ target: { value: '0.3' } } as unknown as Event);
    tick(250);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent()
      .args[0] as JobRequest;
    expect(request.options).toEqual({
      method: 'mosaic',
      strength: 80,
      scoreThreshold: 0.4,
      expand: 0.3,
    });
  }));

  it('blocks plan and run when the pack is missing', fakeAsync(() => {
    create(toolchain(false));
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.packReady()).toBeFalse();
    expect(component.packBanner()?.title).toBe(
      'The face detection pack is not installed.',
    );

    component.onPathsSelected(['/tmp/in/photo.png']);
    tick(250);
    flushMicrotasks();

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBeFalse();
    expect(component.helper()).toBe(
      'The face detection engine or model is not installed. Use Install face pack above.',
    );
  }));

  it('localizes the threat sentence into Spanish', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const threat = query<HTMLElement>('.threat-banner');
    expect(threat?.textContent).toContain(
      'reduce la probabilidad de reconocimiento',
    );
  }));

  it('loads the original and the result after a successful job', fakeAsync(() => {
    create();
    flushMicrotasks();
    fixture.detectChanges();

    component.onPathsSelected(['/tmp/in/photo.png']);
    tick(250);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();

    jobStateSubject.next({
      jobId: 'anon-job-1',
      success: true,
      message: 'done',
      toolId: 'tool.image.anonymize',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/photo.png',
          outputPath: '/tmp/in/photo_anon.png',
          outputs: ['/tmp/in/photo_anon.png'],
          outputCount: 1,
          success: true,
          message: '1 face blurred, 640×480',
          details: { faces: 1, width: 640, height: 480, method: 'blur' },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/in/photo.png',
    );
    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/in/photo_anon.png',
    );
    expect(fixture.nativeElement.textContent).toContain('Original and result');
    discardPeriodicTasks();
  }));
});
