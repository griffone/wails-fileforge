import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { Subject } from 'rxjs';

import { PdfOptimize } from './pdf-optimize';
import { DESTINATION_PRESETS } from '../../config/destination-presets';
import { I18nService } from '../../services/i18n.service';
import {
  TOOL_OPTIONS_STORAGE_PREFIX,
  toolOptionsStorageKey,
} from '../../services/preferences.service';
import { LAST_REQUEST_STORAGE_PREFIX } from '../../services/last-request.service';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('PdfOptimize', () => {
  let fixture: ComponentFixture<PdfOptimize>;
  let component: PdfOptimize;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: 'pdf',
      sizeBytes: 2 * 1024 * 1024,
      kind: 'pdf',
      pageCount: 4,
      exists: true,
    };
  }

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function fileStem(path: string): string {
    const name = path.split(/[\\/]/).pop() ?? 'document';
    return name.replace(/\.pdf$/i, '');
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const outputs = request.inputPaths.map((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const name = `${fileStem(inputPath)}_optimized.pdf`;
      return {
        inputPath,
        outputPath: dir ? `${dir}/${name}` : name,
        outputKind: 'file',
        exists: false,
        adjusted: false,
      };
    });

    return {
      success: true,
      message: 'ok',
      outputs,
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function status(
    jobId: string,
    jobStatus: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    return {
      success: true,
      message: jobStatus,
      found: true,
      result: {
        jobId,
        success: jobStatus === 'success',
        message: jobStatus,
        toolId: 'tool.pdf.optimize',
        status: jobStatus,
        progress: {
          current: jobStatus === 'running' ? 1 : items.length,
          total: items.length || 1,
          stage: jobStatus,
          message: jobStatus,
        },
        items,
        startedAt: 1,
        endedAt: jobStatus === 'running' ? undefined : 2,
      },
    };
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  function preset(id: string) {
    const found = DESTINATION_PRESETS.find((candidate) => candidate.id === id);
    if (!found) {
      throw new Error(`missing preset ${id}`);
    }
    return found;
  }

  function lastPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function clearToolStorage(): void {
    const prefixes = [
      TOOL_OPTIONS_STORAGE_PREFIX,
      LAST_REQUEST_STORAGE_PREFIX,
    ];
    const keys: string[] = [];
    for (let index = 0; index < localStorage.length; index += 1) {
      const key = localStorage.key(index);
      if (key && prefixes.some((prefix) => key.startsWith(prefix))) {
        keys.push(key);
      }
    }
    for (const key of keys) {
      localStorage.removeItem(key);
    }
  }

  function seedOptions(values: Record<string, unknown>): void {
    localStorage.setItem(
      toolOptionsStorageKey('tool.pdf.optimize'),
      JSON.stringify({ schemaVersion: 1, values }),
    );
  }

  function storedOptions(): Record<string, unknown> {
    return JSON.parse(
      localStorage.getItem(toolOptionsStorageKey('tool.pdf.optimize')) ?? '{}',
    );
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'planJob',
      'inspectFiles',
      'getThumbnail',
      'runJob',
      'getJobStatus',
      'cancelJob',
      'openPath',
      'revealInFolder',
      'openMultipleFilesDialog',
      'openDirectoryDialog',
      'isRuntimeAvailable',
      'listTools',
      'listPresets',
    ]);
    wailsSpy.listPresets.and.resolveTo({
      success: true,
      message: 'ok',
      presets: [],
    });

    jobProgressSubject = new Subject<JobProgressEvent>();
    (wailsSpy as unknown as { jobProgress$: unknown }).jobProgress$ =
      jobProgressSubject.asObservable();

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
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.callFake((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancelled',
      jobId: 'job-1',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({
      success: true,
      message: 'ok',
      tools: [],
    });

    await TestBed.configureTestingModule({
      imports: [PdfOptimize],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfOptimize);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans one PDF with default compression and no metadata', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.pdf.optimize');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({});
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/a_optimized.pdf',
    );
    expect(component.primaryLabel()).toBe('Optimize 1 PDF');
    expect(component.canRun()).toBeTrue();
    expect(
      (fixture.nativeElement.querySelector('.action-primary') as HTMLButtonElement)
        .disabled,
    ).toBeFalse();
  }));

  it('rejects non-PDFs and duplicates with a notice', fakeAsync(() => {
    component.onPathsSelected([
      '/tmp/notes.txt',
      '/tmp/a.pdf',
      '/tmp/a.pdf',
    ]);
    flushMicrotasks();

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(component.notice()?.text).toContain('notes.txt');
    expect(component.notice()?.text).toContain("isn't a PDF");
    expect(component.notice()?.text).toContain('a.pdf is already in the queue.');
  }));

  it('adds and removes PDFs, switching between single and batch mode', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    flushMicrotasks();

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(lastPlanRequest().mode).toBe('batch');
    expect(component.primaryLabel()).toBe('Optimize 2 PDFs');
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.plan()?.outputs[1].outputPath).toBe(
      '/tmp/b_optimized.pdf',
    );

    component.removeFile('/tmp/a.pdf');
    flushMicrotasks();

    expect(component.selectedPaths()).toEqual(['/tmp/b.pdf']);
    expect(lastPlanRequest().mode).toBe('single');
    expect(component.primaryLabel()).toBe('Optimize 1 PDF');
  }));

  it('sends trimmed metadata and the compression opt-out', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.onCompressToggle({
      target: { checked: false },
    } as unknown as Event);
    flushMicrotasks();

    component.onMetadataInput('title', inputEvent('  Annual report  '));
    component.onMetadataInput('keywords', inputEvent('pdf, report'));
    component.onMetadataInput('author', inputEvent('   '));
    tick(250);
    flushMicrotasks();

    const request = lastPlanRequest();
    expect(request.options['compress']).toBeFalse();
    expect(request.options['metadata']).toEqual({
      title: 'Annual report',
      keywords: 'pdf, report',
    });
    expect(request.mode).toBe('single');
  }));

  it('turns compression on and plans a preset target', fakeAsync(() => {
    component.onCompressToggle(checkedEvent(false));
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();
    expect(component.compress()).toBeFalse();

    component.selectTargetPreset(preset('discord'));
    tick(250);
    flushMicrotasks();

    expect(component.compress()).toBeTrue();
    expect(component.targetMb()).toBe(9.5);
    expect(component.activeTargetPresetId()).toBe('discord');
    expect(component.targetValid()).toBeTrue();
    expect(component.targetSizeBytes()).toBe(9_961_472);

    const request = lastPlanRequest();
    expect(request.options['targetSizeBytes']).toBe(9_961_472);
    expect(request.options['compress']).toBeUndefined();
  }));

  it('turns compression on when a custom target is typed', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.onCompressToggle(checkedEvent(false));
    flushMicrotasks();
    expect(component.compress()).toBeFalse();

    component.onTargetInput(inputEvent('5'));
    tick(250);
    flushMicrotasks();

    expect(component.compress()).toBeTrue();
    expect(component.activeTargetPresetId()).toBeNull();
    expect(lastPlanRequest().options['targetSizeBytes']).toBe(5_242_880);
  }));

  it('blocks a target without compression', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.selectTargetPreset(preset('discord'));
    tick(250);
    flushMicrotasks();
    const planCalls = wailsSpy.planJob.calls.count();

    component.onCompressToggle(checkedEvent(false));
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.targetValid()).toBeTrue();
    expect(component.targetRequiresCompression()).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Enable compression to use a target size.',
    );
    expect(wailsSpy.planJob.calls.count()).toBe(planCalls);

    void component.run();
    flushMicrotasks();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
    expect(
      (fixture.nativeElement.querySelector('.action-primary') as HTMLButtonElement)
        .disabled,
    ).toBeTrue();
  }));

  it('shows the target preset on the plan card', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.selectTargetPreset(preset('discord'));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    const targetRow = fixture.nativeElement.querySelector(
      '.output-plan-target',
    ) as HTMLElement;
    expect(targetRow.textContent).toContain('Target');
    expect(targetRow.textContent).toContain('9.5 MB');
    expect(targetRow.textContent).toContain('Discord');
  }));

  it('omits compression and metadata when nothing changes them', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.onMetadataInput('title', inputEvent('  '));
    component.onMetadataInput('creator', inputEvent(''));
    tick(250);
    flushMicrotasks();

    const request = lastPlanRequest();
    expect(request.options['compress']).toBeUndefined();
    expect(request.options['metadata']).toBeUndefined();
  }));

  it('resets compression and metadata to the defaults', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.onCompressToggle({
      target: { checked: false },
    } as unknown as Event);
    component.onMetadataInput('title', inputEvent('Draft'));
    tick(250);
    flushMicrotasks();

    component.resetAdvanced();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.compress()).toBeTrue();
    expect(component.metadata()['title']).toBe('');
    expect(lastPlanRequest().options).toEqual({});
    expect(
      (fixture.nativeElement.querySelector('#pdf-optimize-compress') as HTMLInputElement)
        .checked,
    ).toBeTrue();
  }));

  it('blocks the action and clears the plan for oversized metadata', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    component.onMetadataInput('subject', inputEvent('a'.repeat(513)));
    tick(250);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.metadataInvalid()).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Shorten each metadata value to 512 characters or fewer.',
    );
    expect(
      (fixture.nativeElement.querySelector('.action-primary') as HTMLButtonElement)
        .disabled,
    ).toBeTrue();

    void component.run();
    flushMicrotasks();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  }));

  it('uses the chosen destination folder in the plan', fakeAsync(() => {
    wailsSpy.openDirectoryDialog.and.resolveTo('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    flushMicrotasks();

    void component.chooseOutputFolder();
    flushMicrotasks();

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBeFalse();

    let request = lastPlanRequest();
    expect(request.outputDir).toBe('/tmp/out');
    expect(component.plan()?.outputs.map((output) => output.outputPath)).toEqual([
      '/tmp/out/a_optimized.pdf',
      '/tmp/out/b_optimized.pdf',
    ]);

    component.useOriginalFolders();
    flushMicrotasks();

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each PDF');
    request = lastPlanRequest();
    expect(request.outputDir).toBe('');
  }));

  it('keeps a failed plan as the source of truth and blocks the run', fakeAsync(() => {
    wailsSpy.planJob.and.resolveTo({
      success: false,
      message: 'options.metadata.title must be at most 512 characters',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'PDF_OPTIMIZE_METADATA_INVALID',
        message: 'options.metadata.title must be at most 512 characters',
      },
    });

    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.plan()?.success).toBeFalse();
    expect(component.planBlocked()).toBeTrue();
    expect(
      (fixture.nativeElement.querySelector('.action-primary') as HTMLButtonElement)
        .disabled,
    ).toBeTrue();

    void component.run();
    flushMicrotasks();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  }));

  it('plans and runs without a validation step, then observes', fakeAsync(() => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = wailsSpy.runJob.calls.mostRecent()
      .args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.optimize');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
    expect(
      (wailsSpy as unknown as { validateJob?: unknown }).validateJob,
    ).toBeUndefined();
    expect(wailsSpy.getJobStatus).toHaveBeenCalled();
    expect(component.isPolling()).toBeTrue();
    expect(component.activeJobId()).toBe('job-1');
  }));

  it('renders the optimized result and opens the output', fakeAsync(() => {
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.resolveTo(
      status('job-2', 'success', [
        {
          inputPath: '/tmp/a.pdf',
          outputPath: '/tmp/a_optimized.pdf',
          outputs: ['/tmp/a_optimized.pdf'],
          outputCount: 1,
          success: true,
          message: 'PDF optimized',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.terminalJob()?.status).toBe('success');
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('1 PDF optimized');
    expect(text).toContain('a_optimized.pdf');

    const inspectedPaths = wailsSpy.inspectFiles.calls
      .allArgs()
      .map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some((paths) =>
        paths.includes('/tmp/a_optimized.pdf'),
      ),
    ).toBeTrue();

    (fixture.nativeElement.querySelector('.result-open') as HTMLButtonElement).click();
    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/a_optimized.pdf');
  }));

  it('renders the workbench header and no legacy validate step', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.eyebrow')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Optimize',
    );
    expect(element.querySelectorAll('.page-head a').length).toBe(0);

    const text = element.textContent as string;
    expect(text).toContain(
      'Compress PDFs and edit document metadata. Everything runs on this machine.',
    );
    expect(text).toContain('Leave blank to keep the existing value.');

    const legacy = component as unknown as Record<string, unknown>;
    expect(legacy['validate']).toBeUndefined();
  });

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Optimizar');
    expect(title).toContain('PDF');
    expect(element.textContent).toContain('Comprimir PDF');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });

  it('restores the remembered options on init', fakeAsync(() => {
    seedOptions({
      compress: false,
      metadata: { title: 'Kept title' },
    });

    const recreated = TestBed.createComponent(PdfOptimize);
    recreated.detectChanges();
    flushMicrotasks();

    expect(recreated.componentInstance.compress()).toBeFalse();
    expect(recreated.componentInstance.metadata()['title']).toBe('Kept title');

    recreated.destroy();
  }));

  it('saves the options and the submitted request after a successful run', fakeAsync(() => {
    component.onCompressToggle({ target: { checked: false } } as unknown as Event);
    component.onMetadataInput('title', inputEvent('Draft'));
    tick(250);
    flushMicrotasks();

    component.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();

    expect(storedOptions()).toEqual({
      schemaVersion: 1,
      values: {
        compress: false,
        targetMb: null,
        metadata: {
          title: 'Draft',
          author: '',
          subject: '',
          keywords: '',
          creator: '',
        },
      },
    });

    const request = JSON.parse(
      localStorage.getItem(
        `${LAST_REQUEST_STORAGE_PREFIX}tool.pdf.optimize`,
      ) ?? '{}',
    );
    expect(request.request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.request.options).toEqual({
      compress: false,
      metadata: { title: 'Draft' },
    });
  }));

  it('keeps the remembered options when reset clears the form', fakeAsync(() => {
    seedOptions({ compress: false, metadata: { title: 'Kept title' } });

    const recreated = TestBed.createComponent(PdfOptimize);
    recreated.detectChanges();
    flushMicrotasks();
    const page = recreated.componentInstance;

    page.onPathsSelected(['/tmp/a.pdf']);
    flushMicrotasks();
    void page.run();
    flushMicrotasks();

    page.reset();
    flushMicrotasks();

    expect(page.selectedPaths()).toEqual([]);
    expect(page.jobResult()).toBeNull();
    expect(page.compress()).toBeFalse();
    expect(page.metadata()['title']).toBe('Kept title');
    expect(storedOptions()).toEqual({
      schemaVersion: 1,
      values: {
        compress: false,
        targetMb: null,
        metadata: {
          title: 'Kept title',
          author: '',
          subject: '',
          keywords: '',
          creator: '',
        },
      },
    });

    recreated.destroy();
  }));

  it('adopts and observes a job started from run again', fakeAsync(() => {
    const request: JobRequest = {
      toolId: 'tool.pdf.optimize',
      mode: 'single',
      inputPaths: ['/tmp/a.pdf'],
      outputDir: '/tmp/out',
      options: {},
    };

    component.onRunAgainStarted({
      jobId: 'job-again-1',
      request,
      plan: planResponse(request),
    });
    flushMicrotasks();

    expect(component.activeJobId()).toBe('job-again-1');
    expect(component.isPolling()).toBeTrue();
    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(component.jobResult()?.status).toBe('running');
    expect(wailsSpy.getJobStatus).toHaveBeenCalledWith('job-again-1');
  }));
});
