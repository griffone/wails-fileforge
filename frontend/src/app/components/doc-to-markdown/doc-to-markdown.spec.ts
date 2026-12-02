import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
} from '@angular/core/testing';

import { DocToMarkdown, fidelityRowFromItem } from './doc-to-markdown';
import { I18nService } from '../../services/i18n.service';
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

describe('DocToMarkdown', () => {
  let fixture: ComponentFixture<DocToMarkdown>;
  let component: DocToMarkdown;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let tesseractAvailable: boolean;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: `/tmp/out/${inputPath.split('/').pop()?.replace(/\.[^.]+$/, '')}.md`,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: { ...request.options },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: path.split('.').pop() ?? '',
      sizeBytes: 2048,
      kind: 'document',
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
      toolId: 'tool.doc.to_markdown',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'done', message: 'Done' },
      items,
      startedAt: 1,
      endedAt: 2,
    };

    return { success: true, message: 'done', found: true, result };
  }

  function latestPlanRequest(): JobRequest {
    return wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
  }

  function headingButton(style: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-heading="${style}"]`,
    ) as HTMLButtonElement;
  }

  function tableButton(style: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-table="${style}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    tesseractAvailable = true;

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
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.runJob.and.resolveTo({
      success: true,
      message: 'queued',
      jobId: 'job-markdown',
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
      jobId: 'job-markdown',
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
            id: 'tesseract',
            label: 'tesseract',
            available: tesseractAvailable,
            required: true,
            detail: '',
            suggestion: '',
          },
          {
            id: 'pdftotext',
            label: 'pdftotext',
            available: true,
            required: false,
            detail: '',
            suggestion: '',
          },
        ],
        ocrLanguages: [],
      } as never),
    );

    await TestBed.configureTestingModule({
      imports: [DocToMarkdown],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(DocToMarkdown);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends the manifest defaults and switches heading and table styles', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.docx']);
    flushMicrotasks();

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.doc.to_markdown');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      extractImages: true,
      headingStyle: 'atx',
      tableStyle: 'pipe',
      frontMatter: false,
      ocrScannedPdf: false,
      writeReport: false,
      maxPages: 2000,
    });

    headingButton('setext').click();
    flushMicrotasks();
    request = latestPlanRequest();
    expect(request.options['headingStyle']).toBe('setext');

    tableButton('html').click();
    flushMicrotasks();
    request = latestPlanRequest();
    expect(request.options['tableStyle']).toBe('html');
  }));

  it('hints that unsupported files are rejected before a plan', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/notes.rtf']);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.selectedPaths()).toEqual([]);
    expect(component.canRun()).toBeFalse();

    component.onPathsSelected(['/tmp/in/report.epub']);
    flushMicrotasks();
    expect(component.selectedPaths()).toEqual(['/tmp/in/report.epub']);
  }));

  it('warns about OCR only while the toggle is on', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/scan.pdf']);
    flushMicrotasks();
    fixture.detectChanges();

    let element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-warning]')).toBeNull();

    const toggle = element.querySelector('#doc-md-ocr') as HTMLInputElement;
    toggle.checked = true;
    toggle.dispatchEvent(new Event('change'));
    flushMicrotasks();
    fixture.detectChanges();

    element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-warning]')?.textContent).toContain(
      'OCR runs locally',
    );
    expect(latestPlanRequest().options['ocrScannedPdf']).toBe(true);
  }));

  it('warns when OCR is enabled without tesseract installed', async () => {
    tesseractAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(DocToMarkdown);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    component.onOCRToggle({
      target: { checked: true },
    } as unknown as Event);
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-missing]')?.textContent).toContain(
      'tesseract is not installed',
    );
  });

  it('clamps the PDF page limit to the supported range', fakeAsync(() => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    flushMicrotasks();

    component.onMaxPagesChange({ target: { value: '99999' } } as unknown as Event);
    flushMicrotasks();
    expect(component.maxPages()).toBe(2000);
    expect(latestPlanRequest().options['maxPages']).toBe(2000);

    component.onMaxPagesChange({ target: { value: '0' } } as unknown as Event);
    flushMicrotasks();
    expect(component.maxPages()).toBe(1);
  }));

  it('renders the fidelity report per input with counts and warnings', fakeAsync(() => {
    wailsSpy.getJobStatus.and.resolveTo(
      terminalStatus('job-markdown', [
        {
          inputPath: '/tmp/in/report.docx',
          outputPath: '/tmp/out/report.md',
          outputs: ['/tmp/out/report.md'],
          outputCount: 1,
          success: true,
          message: 'Exported to Markdown',
          details: {
            sourceFormat: 'docx',
            counts: {
              headings: 3,
              tables: 1,
              images: 2,
              links: 4,
              lists: 2,
              codeBlocks: 0,
            },
            imagesWritten: 2,
            warnings: ['Lists and numbering are not preserved.'],
          },
        },
        {
          inputPath: '/tmp/in/broken.epub',
          outputPath: '/tmp/out/broken.md',
          success: false,
          message: 'the EPUB is not readable',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/report.docx', '/tmp/in/broken.epub']);
    flushMicrotasks();
    component.run();
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(component.terminalJob()?.status).toBe('success');
    expect(element.querySelectorAll('[data-report-for]').length).toBe(2);

    const report = element.querySelector(
      '[data-report-for="report.docx"]',
    ) as HTMLElement;
    expect(report.textContent).toContain('docx');
    expect(report.textContent).toContain('Headings');
    expect(report.textContent).toContain('3');
    expect(report.textContent).toContain('Lists and numbering are not preserved.');

    const failed = element.querySelector(
      '[data-report-for="broken.epub"]',
    ) as HTMLElement;
    expect(failed.textContent).toContain('the EPUB is not readable');
  }));

  it('reads counts and warnings defensively from item details', () => {
    const empty = fidelityRowFromItem(
      {
        inputPath: '/tmp/in/file.txt',
        outputPath: '/tmp/out/file.md',
        success: true,
        message: 'ok',
        details: null,
      },
      0,
    );
    expect(empty.counts).toEqual({
      headings: 0,
      tables: 0,
      images: 0,
      links: 0,
      lists: 0,
      codeBlocks: 0,
    });
    expect(empty.warnings).toEqual([]);

    const bad = fidelityRowFromItem(
      {
        inputPath: '/tmp/in/file.html',
        outputPath: '/tmp/out/file.md',
        success: true,
        message: 'ok',
        details: { counts: 'nope', warnings: [1, 'kept'] },
      },
      1,
    );
    expect(bad.counts.headings).toBe(0);
    expect(bad.warnings).toEqual(['kept']);
  });
});
