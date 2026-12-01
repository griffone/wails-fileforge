import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
  tick,
} from '@angular/core/testing';

import { Checksum } from './checksum';
import { ClipboardService } from '../../services/clipboard.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';

const SHA256_HELLO =
  'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad';
const SHA256_OTHER =
  '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08';
const SHA256_EXPECTED =
  '0000000000000000000000000000000000000000000000000000000000000000';

describe('Checksum', () => {
  let fixture: ComponentFixture<Checksum>;
  let component: Checksum;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let clipboardSpy: jasmine.SpyObj<ClipboardService>;

  function sidecarPathFor(inputPath: string, algorithm = 'sha256'): string {
    return inputPath.replace(/\.[^./\\]+$/, `.${algorithm}`);
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: sidecarPathFor(inputPath),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'txt',
      sizeBytes: 3,
      kind: 'document',
      exists: true,
    };
  }

  function terminalStatus(
    status: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId: 'job-checksum',
      success: status === 'success',
      message: 'done',
      toolId: 'tool.files.checksum',
      status,
      progress: { current: 100, total: 100, stage: 'checksum', message: 'Done' },
      items,
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function algorithmButton(algorithm: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-algorithm="${algorithm}"]`,
    ) as HTMLButtonElement;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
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
    clipboardSpy = jasmine.createSpyObj<ClipboardService>('ClipboardService', [
      'writeText',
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
      jobId: 'job-checksum',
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
      jobId: 'job-checksum',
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
    clipboardSpy.writeText.and.resolveTo(true);

    await TestBed.configureTestingModule({
      imports: [Checksum],
      providers: [
        { provide: Wails, useValue: wailsSpy },
        { provide: ClipboardService, useValue: clipboardSpy },
      ],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(Checksum);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the manifest defaults', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(modeButton('generate').getAttribute('aria-pressed')).toBe('true');
    expect(modeButton('verify').getAttribute('aria-pressed')).toBe('false');
    expect(algorithmButton('sha256').getAttribute('aria-pressed')).toBe('true');
    expect(algorithmButton('sha1').getAttribute('aria-pressed')).toBe('false');
    expect(element.querySelector('#checksum-write-sidecar')).not.toBeNull();
    expect(component.canRun()).toBeFalse();
    expect(component.primaryLabel()).toBe('Generate checksums');
    expect(component.outputBadge()).toBe('SHA-256 · Sidecars to write');
  });

  it('sends exactly the manifest option keys', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.checksum');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/hello.txt']);
    expect(request.options).toEqual({
      mode: 'generate',
      algorithms: ['sha256'],
      writeSidecar: true,
    });

    component.selectAlgorithm('md5');
    flushMicrotasks();

    request = latestPlanRequest();
    expect(request.options['algorithms']).toEqual(['md5']);
    expect(component.canRun()).toBeTrue();

    component.selectMode('verify');
    flushMicrotasks();

    request = latestPlanRequest();
    expect(request.options).toEqual({
      mode: 'verify',
      algorithms: ['md5'],
      writeSidecar: false,
    });
  }));

  it('hides the sidecar toggle in verify mode and shows the checksum file field', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(
      (fixture.nativeElement as HTMLElement).querySelector(
        '#checksum-write-sidecar',
      ),
    ).not.toBeNull();

    component.selectMode('verify');
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('#checksum-write-sidecar')).toBeNull();
    expect(element.querySelector('#checksum-sidecar-path')).not.toBeNull();
    expect(element.textContent).toContain('Checksums to read');
    expect(component.outputBadge()).toBe('SHA-256 · Verify');
    expect(component.primaryLabel()).toBe('Verify checksum');
  }));

  it('switches the plan to digest-only when sidecar writing is off', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.textContent).toContain('Sidecars to write');

    const toggle = element.querySelector(
      '#checksum-write-sidecar',
    ) as HTMLInputElement;
    toggle.checked = false;
    toggle.dispatchEvent(new Event('change'));
    flushMicrotasks();
    fixture.detectChanges();

    expect(element.textContent).toContain('Files to hash');
    expect(element.textContent).toContain('Nothing is written');
    expect(latestPlanRequest().options['writeSidecar']).toBe(false);
    expect(component.outputBadge()).toBe('SHA-256 · Digest only');
  }));

  it('includes an explicit checksum file only in verify mode', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();

    component.selectMode('verify');
    component.sidecarPath.set('/tmp/in/SHA256SUMS');
    flushMicrotasks();

    component.run();
    flushMicrotasks();

    expect(latestPlanRequest().options['sidecarPath']).toBe(
      '/tmp/in/SHA256SUMS',
    );
    expect(component.destinationLabel()).toBe('/tmp/in/SHA256SUMS');
  }));

  it('renders the planned sidecars before running', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/alpha.txt', '/tmp/in/beta.txt']);
    flushMicrotasks();
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Sidecars to write');
    expect(text).toContain('alpha.sha256');
    expect(text).toContain('beta.sha256');
    expect(latestPlanRequest().mode).toBe('batch');
  }));

  it('renders a verified digest with a copy action', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('success', [
        {
          inputPath: '/tmp/in/hello.txt',
          outputPath: '',
          success: true,
          message: 'SHA-256 digest verified',
          details: {
            digest: SHA256_HELLO,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_HELLO,
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();
    component.selectMode('verify');
    flushMicrotasks();
    component.run();
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(component.terminalJob()?.status).toBe('success');
    expect(element.textContent).toContain('1 file verified');
    expect(element.textContent).toContain(SHA256_HELLO);
    expect(element.querySelector('.badge-success')?.textContent).toContain(
      'Verified',
    );

    const copy = element.querySelector(
      'button.digest-copy',
    ) as HTMLButtonElement;
    copy.click();
    flushMicrotasks();
    fixture.detectChanges();

    expect(clipboardSpy.writeText).toHaveBeenCalledWith(SHA256_HELLO);
    expect(element.textContent).toContain('Digest copied.');
  }));

  it('renders a mismatch state with both digests', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('partial_success', [
        {
          inputPath: '/tmp/in/hello.txt',
          outputPath: '',
          success: true,
          message: 'SHA-256 digest verified',
          details: {
            digest: SHA256_HELLO,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_HELLO,
          },
        },
        {
          inputPath: '/tmp/in/other.txt',
          outputPath: '',
          success: false,
          message: 'checksum mismatch',
          details: {
            digest: SHA256_OTHER,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_EXPECTED,
          },
          error: {
            code: 'ERROR_UNCLASSIFIED',
            detail_code: 'CHECKSUM_MISMATCH',
            message: 'SHA-256 checksum mismatch',
            details: {
              algorithm: 'sha256',
              expectedDigest: SHA256_EXPECTED,
              actualDigest: SHA256_OTHER,
            },
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/hello.txt', '/tmp/in/other.txt']);
    flushMicrotasks();
    component.selectMode('verify');
    flushMicrotasks();
    component.run();
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    const mismatch = element.querySelector(
      '.digest-row[data-state="mismatch"]',
    ) as HTMLElement | null;
    expect(mismatch).not.toBeNull();
    expect(mismatch?.textContent).toContain('Mismatch');
    expect(mismatch?.textContent).toContain(SHA256_OTHER);
    expect(mismatch?.textContent).toContain(SHA256_EXPECTED);
    expect(element.textContent).toContain(
      'This file does not match the expected digest.',
    );
    expect(element.querySelector('.badge-success')).not.toBeNull();
    expect(element.querySelector('.badge-danger')).not.toBeNull();
  }));

  it('blocks the run above the 100-file cap', fakeAsync(() => {
    const paths = Array.from(
      { length: 101 },
      (_, index) => `/tmp/in/file-${index}.txt`,
    );

    component.onPathsSelected(paths);
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(component.overLimit()).toBeTrue();
    expect(component.canRun()).toBeFalse();
    expect(element.textContent).toContain('Remove 1 to stay within the 100-file limit.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  }));

  it('remembers the accepted options and restores them on init', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    flushMicrotasks();

    component.selectAlgorithm('sha1');
    component.selectMode('verify');
    tick(250);
    flushMicrotasks();

    component.run();
    flushMicrotasks();

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.files.checksum',
      1,
      ['mode', 'algorithm', 'writeSidecar'],
    );
    expect(stored).toEqual({
      mode: 'verify',
      algorithm: 'sha1',
      writeSidecar: true,
    });

    const restoredFixture = TestBed.createComponent(Checksum);
    restoredFixture.detectChanges();
    const restored = restoredFixture.componentInstance;

    expect(restored.mode()).toBe('verify');
    expect(restored.algorithm()).toBe('sha1');
    restoredFixture.destroy();
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Calcula y verifica',
    );
    expect(element.textContent).toContain('Algoritmo');
    expect(element.textContent).toContain('SHA-256');
    expect(element.textContent).toContain('Recomendado');
  });
});
