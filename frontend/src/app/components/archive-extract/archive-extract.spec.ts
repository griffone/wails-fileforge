import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
} from '@angular/core/testing';

import { ArchiveExtract } from './archive-extract';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('ArchiveExtract', () => {
  let fixture: ComponentFixture<ArchiveExtract>;
  let component: ArchiveExtract;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let planWarnings: string[];
  let engineAvailable: boolean;

  function planResponse(request: JobRequest): PlanJobResponse {
    const testMode = request.options['mode'] === 'test';

    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths[0],
          outputPath: testMode ? '' : '/tmp/out/bundle_extracted',
          outputKind: 'directory',
          outputCount: 7,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        ...request.options,
        entryCount: 7,
        fileCount: 5,
        totalBytes: 2048,
        encrypted: false,
      },
      warnings: planWarnings,
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: 'zip',
      sizeBytes: 4096,
      kind: 'archive',
      exists: true,
    };
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    planWarnings = [];
    engineAvailable = true;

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
      jobId: 'job-extract',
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
      jobId: 'job-extract',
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
      imports: [ArchiveExtract],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ArchiveExtract);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends extract options and toggles to test mode', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    flushMicrotasks();

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.extract');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/bundle.zip']);
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({ mode: 'extract' });

    modeButton('test').click();
    flushMicrotasks();

    request = latestPlanRequest();
    expect(request.options).toEqual({ mode: 'test' });
    expect(component.mode()).toBe('test');
  }));

  it('keeps exactly one archive in the queue', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/one.zip', '/tmp/in/two.zip']);
    flushMicrotasks();

    expect(component.selectedPaths()).toEqual(['/tmp/in/two.zip']);
  }));

  it('renders the entry count and size readout', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    flushMicrotasks();
    fixture.detectChanges();

    const summary = (fixture.nativeElement as HTMLElement).querySelector(
      '.plan-summary',
    );
    expect(summary?.textContent).toContain('7 entries');
    expect(summary?.textContent).toContain('2 KB');
  }));

  it('lists refused entries as plan warnings', fakeAsync(() => {
    planWarnings = [
      '2 symbolic link(s) were refused. Enable extractSymlinks to create them where the OS allows.',
      'a.txt appeared more than once and is extracted as a-2.txt.',
    ];
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    const warnings = element.querySelectorAll('.warning-list li');
    expect(warnings.length).toBe(2);
    expect(warnings[0].textContent).toContain('symbolic link');
  }));

  it('sends the password only in the request options', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/secret.7z']);
    flushMicrotasks();

    component.onPassword({
      target: { value: 'classified' },
    } as unknown as Event);
    flushMicrotasks();

    expect(latestPlanRequest().options['password']).toBe('classified');
  }));

  it('shows engine guidance when 7-Zip is missing', async () => {
    engineAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(ArchiveExtract);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(component.engineAvailable()).toBeFalse();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('[data-engine-hint]'),
    ).not.toBeNull();
  });
});
