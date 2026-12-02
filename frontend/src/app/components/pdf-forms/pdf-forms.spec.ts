import { ComponentFixture, fakeAsync, flushMicrotasks, TestBed, tick } from '@angular/core/testing';

import { PdfForms } from './pdf-forms';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import { FileInfo, JobRequest, PlanJobResponse, Wails } from '../../services/wails';

describe('PdfForms', () => {
  let fixture: ComponentFixture<PdfForms>;
  let component: PdfForms;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, request.options?.['mode'] === 'list' ? '_form.json' : '_filled.pdf'),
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
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount: 1,
      kind: 'pdf',
      exists: true,
    };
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
      jobId: 'job-forms',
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
      jobId: 'job-forms',
    });
    wailsSpy.openPath.and.resolveTo({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.and.resolveTo({ success: true, message: 'revealed' });
    wailsSpy.openMultipleFilesDialog.and.resolveTo([]);
    wailsSpy.openDirectoryDialog.and.resolveTo('');
    wailsSpy.getThumbnail.and.resolveTo(null);
    wailsSpy.isRuntimeAvailable.and.returnValue(true);
    wailsSpy.listTools.and.resolveTo({ success: true, message: 'ok', tools: [] });
    wailsSpy.validateJob.and.resolveTo({ success: true, message: 'ok', valid: true });

    await TestBed.configureTestingModule({
      imports: [PdfForms],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfForms);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in list mode with no fields and a read-fields action', () => {
    expect(component.mode()).toBe('list');
    expect(component.fields().length).toBe(0);
    expect(component.primaryLabel()).toBe('Add PDFs to continue');
    const listButton = fixture.nativeElement.querySelector(
      '[data-forms-mode="list"]',
    ) as HTMLButtonElement;
    expect(listButton.getAttribute('aria-pressed')).toBe('true');
  });

  it('renders a type-appropriate input per field', () => {
    component.fields.set([
      { name: 'name', type: 'text', value: 'Alice' },
      { name: 'agree', type: 'checkbox', value: true },
      { name: 'city', type: 'combo', value: 'Paris', options: ['Paris', 'Rome'] },
      { name: 'color', type: 'radio', value: 'red', options: ['red', 'blue'] },
      { name: 'tags', type: 'list', value: ['a'], options: ['a', 'b'] },
    ]);
    fixture.detectChanges();

    const text = fixture.nativeElement.querySelector('[data-field="name"] input') as HTMLInputElement;
    expect(text.type).toBe('text');
    expect(text.value).toBe('Alice');
    const checkbox = fixture.nativeElement.querySelector('[data-field="agree"] input') as HTMLInputElement;
    expect(checkbox.type).toBe('checkbox');
    expect(checkbox.checked).toBeTrue();
    expect(fixture.nativeElement.querySelector('[data-field="city"] select')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('[data-field="color"] select')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('[data-field="tags"] select').multiple).toBeTrue();
  });

  it('disables filling until fields are read and a value exists', () => {
    component.selectMode('fill');
    fixture.detectChanges();
    expect(component.canRun()).toBeFalse();

    component.fields.set([{ name: 'name', type: 'text', value: 'Alice' }]);
    component.values.set({ name: 'Bob' });
    component.onPathsSelected(['/tmp/in/form.pdf']);
    fixture.detectChanges();

    expect(component.canRun()).toBeTrue();
  });

  it('exports the values in the pdfcpu form JSON shape and imports them back', () => {
    component.fields.set([
      { name: 'name', type: 'text', value: 'Alice' },
      { name: 'agree', type: 'checkbox', value: true },
    ]);
    component.values.set({ name: 'Bob', agree: false });

    component.exportValues();
    const exported = JSON.parse(component.jsonText()) as {
      forms: Array<{
        textfield: Array<{ name: string; id: string; value: string }>;
        checkbox: Array<{ name: string; value: boolean }>;
      }>;
    };
    expect(exported.forms[0].textfield[0]).toEqual({ name: 'name', id: 'name', value: 'Bob' });
    expect(exported.forms[0].checkbox[0].value).toBeFalse();

    component.values.set({});
    component.importValues();
    expect(component.values()['name']).toBe('Bob');
    expect(component.values()['agree']).toBeFalse();
  });

  it('sends exactly the manifest option keys in fill mode', fakeAsync(() => {
    component.fields.set([{ name: 'name', type: 'text', value: 'Alice' }]);
    component.values.set({ name: 'Bob' });
    component.lockAfterFill.set(true);
    component.selectMode('fill');
    component.onPathsSelected(['/tmp/in/form.pdf']);
    flushMicrotasks();
    tick(200);
    flushMicrotasks();

    const request = wailsSpy.planJob.calls.mostRecent().args[0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.forms');
    expect(request.options).toEqual({
      mode: 'fill',
      values: { name: 'Bob' },
      lock: true,
    });
  }));

  it('renders the page copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Leer y rellenar');
    expect(fixture.nativeElement.textContent).toContain('Listar campos');
  });
});
