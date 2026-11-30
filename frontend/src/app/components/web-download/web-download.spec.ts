import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';
import { Subject } from 'rxjs';

import { WebDownload } from './web-download';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  DownloadAudioOption,
  DownloadLinkInfoResponse,
  DownloadVideoOption,
  JobProgressEvent,
  JobRequest,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

const LINK_A = 'https://example.test/watch?v=alpha';
const LINK_B = 'https://example.test/watch?v=beta';
const PLAYLIST = 'https://example.test/playlist?list=fixture';

function videoOption(
  height: number,
  sizeBytes: number,
  fps = 30,
  vcodec = 'avc1.640028',
  ext = 'mp4',
): DownloadVideoOption {
  return {
    height,
    ext,
    vcodec,
    fps,
    sizeBytes,
    hdr: false,
  };
}

function audioOption(bitrateKbps: number): DownloadAudioOption {
  return {
    ext: 'm4a',
    acodec: 'mp4a.40.2',
    bitrateKbps,
    sizeBytes: 1024,
  };
}

function probeVideo(
  url: string,
  title: string,
  id: string,
  heights: number[],
): DownloadLinkInfoResponse {
  return {
    success: true,
    message: 'Link formats loaded.',
    url,
    id,
    title,
    uploader: 'Fixture',
    thumbnailUrl: '',
    durationSeconds: 90,
    isPlaylist: false,
    entries: [],
    video: heights.map((height) =>
      height === 1080
        ? videoOption(1080, 320 * 1024 * 1024)
        : videoOption(height, 150 * 1024 * 1024),
    ),
    audio: [audioOption(128)],
  };
}

function probeWithVideo(
  url: string,
  video: DownloadVideoOption[],
): DownloadLinkInfoResponse {
  return { ...probeVideo(url, 'Alpha clip', 'alpha', []), video };
}

function probeFailure(url: string, message: string): DownloadLinkInfoResponse {
  return {
    success: false,
    message,
    url,
    id: '',
    title: '',
    uploader: '',
    thumbnailUrl: '',
    durationSeconds: 0,
    isPlaylist: false,
    entries: [],
    video: [],
    audio: [],
  };
}

describe('WebDownload', () => {
  let fixture: ComponentFixture<WebDownload>;
  let component: WebDownload;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: `/tmp/downloads/${inputPath.split('=').pop()}.mp4`,
        outputKind: 'file',
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    return {
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId,
        success: false,
        message: 'running',
        toolId: 'tool.web.download',
        status: 'running',
        progress: {
          current: 0,
          total: 1,
          stage: 'web.download',
          message: 'Downloading…',
        },
        items: [],
        startedAt: 1,
      },
    };
  }

  function lastPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function selectOptions(index: number): string[] {
    const select = fixture.nativeElement.querySelectorAll('.row-quality')[
      index
    ] as HTMLSelectElement | undefined;
    if (!select) {
      return [];
    }
    return Array.from(select.options).map((option) => option.text.trim());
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
      'openDirectoryDialog',
      'probeDownloadLink',
      'listTools',
      'validateJob',
    ]);

    jobProgressSubject = new Subject<JobProgressEvent>();
    (wailsSpy as unknown as { jobProgress$: unknown }).jobProgress$ =
      jobProgressSubject.asObservable();

    wailsSpy.planJob.and.callFake((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.and.resolveTo({
      success: true,
      message: 'ok',
      files: [],
    });
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-download',
      status: 'queued',
    });
    wailsSpy.getJobStatus.and.callFake((jobId: string) =>
      Promise.resolve(runningStatus(jobId)),
    );
    wailsSpy.cancelJob.and.resolveTo({
      success: true,
      message: 'cancelled',
      jobId: 'job-download',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openDirectoryDialog.and.resolveTo('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.callFake((url: string) => {
      if (url === LINK_A) {
        return Promise.resolve(
          probeVideo(LINK_A, 'Alpha clip', 'alpha', [1080, 720]),
        );
      }
      if (url === LINK_B) {
        return Promise.resolve(probeVideo(LINK_B, 'Beta clip', 'beta', [720]));
      }
      return Promise.resolve(probeVideo(url, url, 'entry', [720]));
    });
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
      imports: [WebDownload],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(WebDownload);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts empty and cannot run', () => {
    expect(component.rows()).toEqual([]);
    expect(component.canRun()).toBeFalse();
    expect(component.canPlan()).toBeFalse();
    expect(component.primaryLabel()).toBe('Download');
    expect(component.actionHelper()).toBe('Add at least one link to download.');
  });

  it('probes two links and sends one per-row request', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    component.draft.set(`${LINK_A}\n${LINK_B}`);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.rows().length).toBe(2);
    expect(component.rows()[0].status).toBe('ready');
    expect(component.rows()[0].title).toBe('Alpha clip');
    expect(wailsSpy.probeDownloadLink).toHaveBeenCalledTimes(2);

    expect(selectOptions(0)).toEqual([
      'Best available',
      '1080p · H.264 · MP4 · 30 fps · 320 MB',
      '720p · H.264 · MP4 · 30 fps · 150 MB',
    ]);
    expect(selectOptions(1)).toEqual([
      'Best available',
      '720p · H.264 · MP4 · 30 fps · 150 MB',
    ]);
    expect(component.rowChoiceLabel(component.rows()[0])).toBe('Best H.264 MP4');
    expect(component.rowHint(component.rows()[0])).toBe('');
    expect(component.queueSummary()).toBe('2 videos');

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.web.download');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual([LINK_A, LINK_B]);
    expect(request.outputDir).toBe('/tmp/downloads');
    expect(request.options).toEqual({
      items: [
        {
          url: LINK_A,
          title: 'Alpha clip',
          id: 'alpha',
          ext: 'mp4',
          kind: 'video',
          maxHeight: 0,
          audioBitrateKbps: 0,
        },
        {
          url: LINK_B,
          title: 'Beta clip',
          id: 'beta',
          ext: 'mp4',
          kind: 'video',
          maxHeight: 0,
          audioBitrateKbps: 0,
        },
      ],
    });

    expect(component.canRun()).toBeTrue();
    void component.run();
    flushMicrotasks();

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
  }));

  it('labels the codec and warns when the selected stream is not H.264', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.resolveTo(
      probeWithVideo(LINK_A, [
        videoOption(1080, 320 * 1024 * 1024),
        videoOption(720, 150 * 1024 * 1024, 30, 'vp09.00.10.08', 'webm'),
      ]),
    );

    component.draft.set(LINK_A);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(selectOptions(0)).toEqual([
      'Best available',
      '1080p · H.264 · MP4 · 30 fps · 320 MB',
      '720p · VP9 · WEBM · 30 fps · 150 MB',
    ]);
    // Best available downloads the H.264 stream, so there is nothing to warn.
    expect(component.rowChoiceLabel(component.rows()[0])).toBe('Best H.264 MP4');
    expect(component.rowHint(component.rows()[0])).toBe('');

    component.onQualityChange(
      { target: { value: '720' } } as unknown as Event,
      LINK_A,
    );
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.rowChoiceLabel(component.rows()[0])).toBe('720p VP9 MP4');
    expect(component.rowHint(component.rows()[0])).toBe(
      'Plays best on modern players.',
    );
  }));

  it('warns when every candidate of a row is not H.264', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.resolveTo(
      probeWithVideo(LINK_A, [
        videoOption(720, 150 * 1024 * 1024, 30, 'vp09.00.10.08', 'webm'),
      ]),
    );

    component.draft.set(LINK_A);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(selectOptions(0)).toEqual([
      'Best available',
      '720p · VP9 · WEBM · 30 fps · 150 MB',
    ]);
    expect(component.rowChoiceLabel(component.rows()[0])).toBe('Best VP9 MP4');
    expect(component.rowHint(component.rows()[0])).toBe(
      'Plays best on modern players.',
    );
  }));

  it('keeps a failed probe row, names it and blocks the run', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.callFake((url: string) =>
      Promise.resolve(
        probeFailure(
          url,
          'yt-dlp does not support this site or link',
        ),
      ),
    );

    component.draft.set(LINK_A);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.rows().length).toBe(1);
    expect(component.rows()[0].status).toBe('failed');
    expect(component.rows()[0].message).toBe(
      'yt-dlp does not support this site or link',
    );
    expect(component.statusNotice()?.tone).toBe('danger');
    expect(component.statusNotice()?.text).toContain(LINK_A);
    expect(component.statusNotice()?.text).toContain('could not be read');
    expect(component.canRun()).toBeFalse();
    expect(component.actionHelper()).toBe(
      'Retry or remove the links that could not be read.',
    );

    void component.run();
    flushMicrotasks();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    // A retry re-probes and unblocks the row.
    wailsSpy.probeDownloadLink.and.resolveTo(
      probeVideo(LINK_A, 'Alpha clip', 'alpha', [1080]),
    );
    component.retry(LINK_A);
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    expect(component.rows()[0].status).toBe('ready');
    expect(component.canRun()).toBeTrue();
  }));

  it('expands a playlist in place into its links', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.callFake((url: string) => {
      if (url === PLAYLIST) {
        return Promise.resolve({
          ...probeVideo(PLAYLIST, 'Fixture playlist', 'PL1', []),
          isPlaylist: true,
          video: [],
          audio: [],
          entries: [
            { url: LINK_A, title: 'Alpha clip', durationSeconds: 90 },
            { url: LINK_B, title: 'Beta clip', durationSeconds: 45 },
          ],
        });
      }
      if (url === LINK_A) {
        return Promise.resolve(
          probeVideo(LINK_A, 'Alpha clip', 'alpha', [1080]),
        );
      }
      return Promise.resolve(probeVideo(LINK_B, 'Beta clip', 'beta', [720]));
    });

    component.draft.set(PLAYLIST);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.rows().map((row) => row.url)).toEqual([LINK_A, LINK_B]);
    expect(component.rows().every((row) => row.fromPlaylist)).toBeTrue();
    expect(component.rows().every((row) => row.status === 'ready')).toBeTrue();
    expect(component.statusNotice()?.text).toBe(
      'Playlist expanded into 2 links.',
    );
    expect(component.selectedPaths()).toEqual([LINK_A, LINK_B]);
  }));

  it('switches one row to audio and sends its bitrate with an mp3 item', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    component.draft.set(LINK_A);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    component.onRowKindChange(
      { target: { value: 'audio' } } as unknown as Event,
      LINK_A,
    );
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    const request = lastPlanRequest();
    expect(request.options).toEqual({
      items: [
        {
          url: LINK_A,
          title: 'Alpha clip',
          id: 'alpha',
          ext: 'mp3',
          kind: 'audio',
          maxHeight: 0,
          audioBitrateKbps: 0,
        },
      ],
    });
    expect(selectOptions(0)).toEqual([
      'Best (VBR)',
      '320 kbps',
      '256 kbps',
      '192 kbps',
      '128 kbps',
    ]);
    expect(selectOptions(0).some((label) => label.includes('p ·'))).toBeFalse();
  }));

  it('builds a mixed queue with each row own kind and quality', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    component.draft.set(`${LINK_A}\n${LINK_B}`);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    component.onQualityChange(
      { target: { value: '1080' } } as unknown as Event,
      LINK_A,
    );
    component.onRowKindChange(
      { target: { value: 'audio' } } as unknown as Event,
      LINK_B,
    );
    component.onQualityChange(
      { target: { value: '256' } } as unknown as Event,
      LINK_B,
    );
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    const [alpha, beta] = component.rows();
    expect(component.rowChoiceLabel(alpha)).toBe('1080p H.264 MP4');
    expect(component.rowChoiceLabel(beta)).toBe('MP3 256 kbps');
    expect(component.queueSummary()).toBe('1 video · 1 audio');
    expect(lastPlanRequest().options).toEqual({
      items: [
        {
          url: LINK_A,
          title: 'Alpha clip',
          id: 'alpha',
          ext: 'mp4',
          kind: 'video',
          maxHeight: 1080,
          audioBitrateKbps: 0,
        },
        {
          url: LINK_B,
          title: 'Beta clip',
          id: 'beta',
          ext: 'mp3',
          kind: 'audio',
          maxHeight: 0,
          audioBitrateKbps: 256,
        },
      ],
    });
    // Different per-row choices are a valid queue, not a blocker.
    expect(component.canPlan()).toBeTrue();
    expect(component.canRun()).toBeTrue();
  }));

  it('copies kind and quality to all, capping rows without that height', fakeAsync(() => {
    component.outputDir.set('/tmp/downloads');
    wailsSpy.probeDownloadLink.and.callFake((url: string) =>
      Promise.resolve(
        probeVideo(
          url,
          url === LINK_A ? 'Alpha clip' : 'Beta clip',
          url === LINK_A ? 'alpha' : 'beta',
          url === LINK_A ? [1080, 720] : [720],
        ),
      ),
    );

    component.draft.set(`${LINK_A}\n${LINK_B}`);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    component.onQualityChange(
      { target: { value: '1080' } } as unknown as Event,
      LINK_A,
    );
    component.applyChoiceToAll(LINK_A);
    tick(200);
    flushMicrotasks();
    fixture.detectChanges();

    const [, beta] = component.rows();
    expect(beta.kind).toBe('video');
    expect(beta.quality).toBe(0);
    expect(beta.cappedHeight).toBe(1080);
    expect(component.rowHint(beta)).toBe(
      'This link does not offer 1080p. It downloads its best available format, capped at 1080p.',
    );
    expect(lastPlanRequest().options['items']).toEqual([
      {
        url: LINK_A,
        title: 'Alpha clip',
        id: 'alpha',
        ext: 'mp4',
        kind: 'video',
        maxHeight: 1080,
        audioBitrateKbps: 0,
      },
      {
        url: LINK_B,
        title: 'Beta clip',
        id: 'beta',
        ext: 'mp4',
        kind: 'video',
        maxHeight: 1080,
        audioBitrateKbps: 0,
      },
    ]);
    expect(component.canRun()).toBeTrue();

    // Applying an audio choice also copies the kind, even over a video row.
    component.onRowKindChange(
      { target: { value: 'audio' } } as unknown as Event,
      LINK_A,
    );
    component.onQualityChange(
      { target: { value: '320' } } as unknown as Event,
      LINK_A,
    );
    component.applyChoiceToAll(LINK_A);
    tick(200);
    flushMicrotasks();

    expect(component.rows().every((row) => row.kind === 'audio')).toBeTrue();
    expect(component.rows().map((row) => row.quality)).toEqual([320, 320]);
    expect(lastPlanRequest().options['items']).toEqual([
      {
        url: LINK_A,
        title: 'Alpha clip',
        id: 'alpha',
        ext: 'mp3',
        kind: 'audio',
        maxHeight: 0,
        audioBitrateKbps: 320,
      },
      {
        url: LINK_B,
        title: 'Beta clip',
        id: 'beta',
        ext: 'mp3',
        kind: 'audio',
        maxHeight: 0,
        audioBitrateKbps: 320,
      },
    ]);
  }));

  it('removes a row and keeps the queue in sync', fakeAsync(() => {    component.outputDir.set('/tmp/downloads');
    component.draft.set(`${LINK_A}\n${LINK_B}`);
    component.addLinks();
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    component.removeRow(LINK_A);
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    expect(component.rows().map((row) => row.url)).toEqual([LINK_B]);
    expect(component.selectedPaths()).toEqual([LINK_B]);
    expect(lastPlanRequest().inputPaths).toEqual([LINK_B]);
  }));

  it('ignores a duplicate link with a notice', fakeAsync(() => {
    component.draft.set(`${LINK_A}\n${LINK_A}`);
    component.addLinks();
    flushMicrotasks();

    expect(component.rows().length).toBe(1);
    expect(component.statusNotice()?.text).toBe(
      '1 duplicate link ignored.',
    );
    expect(wailsSpy.probeDownloadLink).toHaveBeenCalledTimes(1);
  }));
});
