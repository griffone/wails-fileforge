import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { Subject } from 'rxjs';

import { AudioTags } from './audio-tags';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

describe('AudioTags', () => {
  let fixture: ComponentFixture<AudioTags>;
  let component: AudioTags;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const input = request.inputPaths[0] ?? '/tmp/voice.mp3';
    const writing = request.options['mode'] === 'write';
    const unchanged =
      writing &&
      (request.options['fields'] as Record<string, string>)?.['title'] ===
        'Unchanged';
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: input,
          outputPath: unchanged
            ? ''
            : writing
              ? '/tmp/voice_tagged.mp3'
              : '/tmp/voice_tags.json',
          outputKind: 'file',
          outputCount: unchanged ? 0 : 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        mode: writing ? 'write' : 'read',
        skipped: unchanged ? 1 : 0,
      },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 4096,
      durationSeconds: 180,
      kind: 'audio',
      exists: true,
    };
  }

  function terminalStatus(
    jobId: string,
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.audio.tags',
      status: 'success',
      progress: {
        current: 100,
        total: 100,
        stage: 'audio.tags.read',
        message: 'Finished',
      },
      items,
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: false,
      message: 'running',
      toolId: 'tool.audio.tags',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'audio.tags.read',
        message: 'Reading',
      },
      items: [],
      startedAt: 1,
    };
    return { success: true, message: 'running', found: true, result };
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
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
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-tags',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.callFake((jobId: string) =>
      Promise.resolve(runningStatus(jobId)),
    );
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancelled',
      jobId: 'job-tags',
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
      imports: [AudioTags],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioTags);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in read mode and sends only the read option', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.tags');
    expect(request.options).toEqual({ mode: 'read' });
    expect(component.primaryLabel()).toBe('Read tags from 1 file');
  }));

  it('switches to write mode and sends the batch fields', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();

    component.selectMode('write');
    tick(200);
    flushMicrotasks();

    component.onFieldInput('title', inputEvent('Chapter One'));
    component.onFieldInput('artist', inputEvent('An Author'));
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['mode']).toBe('write');
    expect(request.options['fields']).toEqual({
      title: 'Chapter One',
      artist: 'An Author',
    });
    expect(component.primaryLabel()).toBe('Write tags to 1 file');
  }));

  it('blocks a write with no values', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();

    component.selectMode('write');
    tick(200);
    flushMicrotasks();

    expect(component.canRun()).toBeFalse();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Fill at least one field',
    );
  }));

  it('imports per-file JSON and sends it as perFile', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();

    component.selectMode('write');
    tick(200);
    flushMicrotasks();

    component.importText.set(
      '{"voice.mp3": {"title": "Imported", "track": "3"}}',
    );
    component.applyImport();
    tick(200);
    flushMicrotasks();

    expect(component.usingImport()).toBeTrue();
    expect(component.importedCount()).toBe(1);

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['perFile']).toEqual({
      'voice.mp3': { title: 'Imported', track: '3' },
    });
    expect('fields' in request.options).toBeFalse();
  }));

  it('reports invalid import JSON and clears the plan', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();

    component.selectMode('write');
    tick(200);
    flushMicrotasks();

    component.importText.set('{not json');
    component.applyImport();
    tick(200);
    flushMicrotasks();

    expect(component.importError()).not.toBe('');
    expect(component.usingImport()).toBeFalse();
    expect(component.plan()).toBeNull();
  }));

  it('renders the read tags table and the cover-art state', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('job-tags', [
        {
          inputPath: '/tmp/voice.mp3',
          outputPath: '/tmp/voice_tags.json',
          outputs: ['/tmp/voice_tags.json'],
          outputCount: 1,
          success: true,
          message: 'Tags read.',
          details: {
            container: 'mp3',
            coverArt: true,
            title: 'Chapter One',
            artist: 'An Author',
            album: 'A Collection',
            track: '3',
            date: '2024-05-01',
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.readRows().length).toBe(1);
    const table = fixture.nativeElement.querySelector(
      '.tag-table',
    ) as HTMLElement;
    expect(table.textContent).toContain('Chapter One');
    expect(table.textContent).toContain('An Author');
    expect(table.textContent).toContain('Present');
  }));

  it('renders the skipped state for unchanged files', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('job-tags', [
        {
          inputPath: '/tmp/voice.mp3',
          outputPath: '',
          outputCount: 0,
          success: true,
          message: 'Tags already match. The file was left untouched.',
          details: { changed: false, skipped: true },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();
    component.selectMode('write');
    tick(200);
    flushMicrotasks();
    component.onFieldInput('title', inputEvent('Unchanged'));
    tick(200);
    flushMicrotasks();

    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.skippedRows().length).toBe(1);
    const panel = fixture.nativeElement.querySelector(
      '.tag-skipped',
    ) as HTMLElement;
    expect(panel.textContent).toContain('voice.mp3');
    expect(panel.textContent).toContain('unchanged');
  }));

  it('exports the current batch values as JSON', fakeAsync(() => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    flushMicrotasks();
    component.selectMode('write');
    component.onFieldInput('title', inputEvent('Exported'));
    tick(200);
    flushMicrotasks();

    component.exportCurrent();

    expect(JSON.parse(component.importText())).toEqual({
      'voice.mp3': { title: 'Exported' },
    });
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'etiquetas de audio',
    );
    expect(
      element.querySelector('.tag-mode[data-mode="read"]')?.textContent,
    ).toContain('Leer');
  });
});
