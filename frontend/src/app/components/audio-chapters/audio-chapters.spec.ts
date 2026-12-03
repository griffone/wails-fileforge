import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { Subject } from 'rxjs';

import { AudioChapters } from './audio-chapters';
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

describe('AudioChapters', () => {
  let fixture: ComponentFixture<AudioChapters>;
  let component: AudioChapters;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const input = request.inputPaths[0];
    return {
      success: true,
      message: 'ok',
      outputs: [1, 2, 3].map((index) => ({
        inputPath: input,
        outputPath: `/tmp/book_chapters/book - 0${index}.mp3`,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: {
        ...request.options,
        chapterCount: 3,
        cutStrategy: 'stream-copy',
      },
      warnings: ['Stream copy cuts land on the nearest keyframe.'],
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
      durationSeconds: 960,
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
      toolId: 'tool.audio.chapters',
      status: 'success',
      progress: {
        current: 100,
        total: 100,
        stage: 'audio.chapters',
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
      toolId: 'tool.audio.chapters',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'audio.chapters',
        message: 'Cutting',
      },
      items: [],
      startedAt: 1,
    };
    return { success: true, message: 'running', found: true, result };
  }

  function changeEvent(value: string): Event {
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
      jobId: 'job-chapters',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.callFake((jobId: string) =>
      Promise.resolve(runningStatus(jobId)),
    );
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancelled',
      jobId: 'job-chapters',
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
      imports: [AudioChapters],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioChapters);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the three detection modes with silence selected', () => {
    const element = fixture.nativeElement as HTMLElement;
    const modes = Array.from(element.querySelectorAll('.chapter-mode')).map(
      (button) => (button as HTMLElement).dataset['mode'],
    );
    expect(modes).toEqual(['silence', 'fixed', 'metadata']);
    expect(
      element
        .querySelector('.chapter-mode[data-mode="silence"]')
        ?.getAttribute('aria-pressed'),
    ).toBe('true');
    expect(element.querySelector('#audio-chapters-noise')).not.toBeNull();
    expect(element.querySelector('#audio-chapters-minutes')).toBeNull();
  });

  it('switches modes and sends the documented option keys', fakeAsync(() => {
    component.onPathsSelected(['/tmp/book.mp3']);
    flushMicrotasks();

    let request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.chapters');
    expect(request.options['mode']).toBe('silence');
    expect(request.options['noiseDb']).toBe(-35);
    expect(request.options['minSilence']).toBe(0.8);
    expect(request.options['minChapter']).toBe(30);
    expect(request.options['format']).toBe('keep');

    component.selectMode('fixed');
    tick(200);
    flushMicrotasks();

    request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.options['mode']).toBe('fixed');
    expect(request.options['minutes']).toBe(10);
  }));

  it('renders the plan chapter count and cut strategy', fakeAsync(() => {
    component.onPathsSelected(['/tmp/book.mp3']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.planChapterCount()).toBe(3);
    expect(component.cutStrategyLabel()).toBe('Stream copy');

    const element = fixture.nativeElement as HTMLElement;
    const preview = element.querySelector('.chapter-preview');
    expect(preview?.textContent).toContain('Chapters');
    expect(preview?.textContent).toContain('3');
    expect(preview?.textContent).toContain('Stream copy');
    expect(preview?.textContent).toContain('nearest keyframe');
  }));

  it('blocks the run and clears the plan for an invalid number', fakeAsync(() => {
    component.onPathsSelected(['/tmp/book.mp3']);
    flushMicrotasks();
    expect(component.plan()).not.toBeNull();

    component.onMinChapterInput(changeEvent('9999'));
    tick(200);
    flushMicrotasks();

    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBeFalse();
    expect(component.numericError()).not.toBe('');
  }));

  it('rejects a naming template without {index}', fakeAsync(() => {
    component.onPathsSelected(['/tmp/book.mp3']);
    flushMicrotasks();

    component.onNamingInput(changeEvent('{name}'));
    tick(200);
    flushMicrotasks();

    expect(component.namingError()).not.toBe('');
    expect(component.canRun()).toBeFalse();
  }));

  it('lists the written chapters from the finished job', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('job-chapters', [
        {
          inputPath: '/tmp/book.mp3',
          outputPath: '/tmp/book_chapters/book - 01.mp3',
          outputs: ['/tmp/book_chapters/book - 01.mp3'],
          outputCount: 1,
          success: true,
          message: 'Chapter 1 written.',
          details: { chapterIndex: 1, start: 0, end: 185.5, duration: 185.5 },
        },
        {
          inputPath: '/tmp/book.mp3',
          outputPath: '/tmp/book_chapters/book - 02.mp3',
          success: true,
          message: 'Chapter 2 written.',
          details: { chapterIndex: 2, start: 185.5, end: 960, duration: 774.5 },
        },
        {
          inputPath: '/tmp/book.mp3',
          outputPath: '/tmp/book_chapters',
          outputCount: 2,
          success: true,
          message: 'Split into 2 chapters.',
          details: { chapterCount: 2, cutStrategy: 'stream-copy' },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/book.mp3']);
    flushMicrotasks();
    void component.run();
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.chapterRows().length).toBe(2);
    expect(component.summaryLabel()).toBe('2 chapters written');
    const rows = fixture.nativeElement.querySelectorAll('.chapter-row');
    expect(rows.length).toBe(2);
    expect(rows[0].textContent).toContain('Chapter 1');
    expect(rows[0].textContent).toContain('3:05');
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'capítulos',
    );
    expect(
      element.querySelector('.chapter-mode[data-mode="silence"]')?.textContent,
    ).toContain('Silencio');
  });
});
