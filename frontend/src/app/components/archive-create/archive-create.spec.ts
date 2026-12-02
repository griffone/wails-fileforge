import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
} from '@angular/core/testing';

import { ArchiveCreate } from './archive-create';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('ArchiveCreate', () => {
  let fixture: ComponentFixture<ArchiveCreate>;
  let component: ArchiveCreate;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let engineAvailable: boolean;
  let planEntryCount: number;
  let planTotalBytes: number;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths.join(','),
          outputPath: '/tmp/out/archive.zip',
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        ...request.options,
        entryCount: planEntryCount,
        totalBytes: planTotalBytes,
        encrypted: typeof request.options['password'] === 'string',
      },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: '',
      sizeBytes: 1024,
      kind: 'document',
      exists: true,
    };
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function formatButton(format: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-format="${format}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    engineAvailable = true;
    planEntryCount = 3;
    planTotalBytes = 4096;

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
      jobId: 'job-archive',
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
      jobId: 'job-archive',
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
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({ success: true, message: 'ok', tools: [] });
    wailsSpy.validateJob.and.resolveTo({
      success: true,
      message: 'ok',
      valid: true,
    });
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.getLocalCapabilities.and.callFake(() =>
      Promise.resolve({
        success: true,
        message: 'ok',
        checks: [
          {
            id: 'sevenzip',
            label: '7-Zip',
            available: engineAvailable,
            required: false,
            detail: '',
            suggestion: '',
          },
        ],
        ocrLanguages: [],
      } as never),
    );

    await TestBed.configureTestingModule({
      imports: [ArchiveCreate],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ArchiveCreate);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends the manifest defaults and switches format', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photos']);
    flushMicrotasks();

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.archive');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      format: 'zip',
      level: 6,
      includeHidden: true,
      followSymlinks: false,
    });

    formatButton('tar.gz').click();
    flushMicrotasks();

    request = latestPlanRequest();
    expect(request.options['format']).toBe('tar.gz');
    expect(component.format()).toBe('tar.gz');
  }));

  it('shows password controls only when the engine is available', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photos']);
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-password-section]')).not.toBeNull();

    component.onPassword({ target: { value: 'secret' } } as unknown as Event);
    component.onConfirmPassword({
      target: { value: 'secret' },
    } as unknown as Event);
    flushMicrotasks();

    const request = latestPlanRequest();
    expect(request.options['password']).toBe('secret');
    expect(request.options['encryptHeaders']).toBe(false);
  }));

  it('hides encryption and disables 7z without the engine', async () => {
    engineAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(ArchiveCreate);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-password-section]')).toBeNull();
    expect(element.querySelector('[data-engine-hint]')).not.toBeNull();
    expect(formatButton('7z').disabled).toBeTrue();
    expect(component.engineAvailable()).toBeFalse();
  });

  it('blocks a mismatched password confirmation', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/photos']);
    flushMicrotasks();

    component.onPassword({ target: { value: 'one' } } as unknown as Event);
    component.onConfirmPassword({
      target: { value: 'two' },
    } as unknown as Event);
    flushMicrotasks();

    expect(component.passwordMismatch()).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect(component.helperText()).toContain('do not match');
  }));

  it('renders the entry count and size estimate from the plan', fakeAsync(() => {
    planEntryCount = 12;
    planTotalBytes = 2048;
    component.onPathsSelected(['/tmp/in/photos']);
    flushMicrotasks();
    fixture.detectChanges();

    const summary = (fixture.nativeElement as HTMLElement).querySelector(
      '.plan-summary',
    );
    expect(summary?.textContent).toContain('12 entries');
    expect(summary?.textContent).toContain('2 KB');
  }));
});
