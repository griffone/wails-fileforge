import { ComponentFixture, TestBed, fakeAsync, flushMicrotasks } from '@angular/core/testing';

import { I18nService } from '../../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../../services/preferences.service';
import {
  ImportPresetsResponse,
  ListPresetsResponse,
  PresetResponse,
  ToolPreset,
  Wails,
} from '../../../services/wails';
import { PresetBarComponent } from './preset-bar';

describe('PresetBarComponent', () => {
  let fixture: ComponentFixture<PresetBarComponent>;
  let component: PresetBarComponent;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function preset(overrides: Partial<ToolPreset> = {}): ToolPreset {
    return {
      id: 'preset.1',
      toolId: 'tool.image.compress',
      name: 'Web 400 KB',
      options: { targetSizeBytes: 409600, format: 'webp' },
      createdAt: 1,
      ...overrides,
    };
  }

  function listResponse(presets: ToolPreset[]): ListPresetsResponse {
    return { success: true, message: 'ok', presets };
  }

  function selectPreset(id: string): void {
    const select = fixture.nativeElement.querySelector(
      '.preset-select',
    ) as HTMLSelectElement;
    select.value = id;
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  }

  function setInput(selector: string, value: string): void {
    const input = fixture.nativeElement.querySelector(
      selector,
    ) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }

  function click(selector: string): void {
    (fixture.nativeElement.querySelector(selector) as HTMLButtonElement).click();
    fixture.detectChanges();
  }

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );
    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'listPresets',
      'savePreset',
      'renamePreset',
      'deletePreset',
      'applyPreset',
      'exportPresets',
      'importPresets',
      'saveFileDialog',
      'openImportFileDialog',
      'runJob',
    ]);
    wailsSpy.listPresets.and.resolveTo(listResponse([preset()]));
    wailsSpy.savePreset.and.resolveTo({
      success: true,
      message: 'saved',
      preset: preset({ id: 'preset.2', name: 'New preset' }),
    });
    wailsSpy.renamePreset.and.resolveTo({
      success: true,
      message: 'renamed',
      preset: preset({ name: 'Renamed' }),
    });
    wailsSpy.deletePreset.and.resolveTo({ success: true, message: 'deleted' });
    wailsSpy.applyPreset.and.resolveTo({
      success: true,
      message: 'applied',
      options: { targetSizeBytes: 409600, format: 'webp' },
    });
    wailsSpy.exportPresets.and.resolveTo({
      success: true,
      message: 'exported',
      path: '/tmp/out.ffpreset.json',
      exported: 1,
    });
    wailsSpy.importPresets.and.resolveTo({
      success: true,
      message: 'imported',
      imported: 1,
      skipped: 0,
      conflicts: [],
      invalid: [],
    });

    await TestBed.configureTestingModule({
      imports: [PresetBarComponent],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = {
      targetSizeBytes: 409600,
      format: 'webp',
    };
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('lists the tool presets and applies the selected one without running a job', fakeAsync(() => {
    expect(wailsSpy.listPresets).toHaveBeenCalledWith('tool.image.compress');

    const applied: Array<Record<string, unknown>> = [];
    component.apply.subscribe((options) => applied.push(options));

    selectPreset('preset.1');
    expect(component.canApply()).toBeTrue();

    const applyButton = fixture.nativeElement.querySelector(
      '.preset-apply',
    ) as HTMLButtonElement;
    applyButton.click();
    flushMicrotasks();

    expect(wailsSpy.applyPreset).toHaveBeenCalledWith(
      'tool.image.compress',
      'preset.1',
    );
    expect(applied).toEqual([
      { targetSizeBytes: 409600, format: 'webp' },
    ]);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  }));

  it('saves the current options under a drafted name', fakeAsync(() => {
    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    saveCurrent.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.preset-name-input')).not.toBeNull();
    setInput('.preset-name-input', 'My preset');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.savePreset).toHaveBeenCalledWith({
      toolId: 'tool.image.compress',
      name: 'My preset',
      options: { targetSizeBytes: 409600, format: 'webp' },
    });
    expect(component.nameMode()).toBe('idle');
    expect(fixture.nativeElement.textContent).toContain('Saved preset "My preset"');
  }));

  it('renames the selected preset in place', fakeAsync(() => {
    selectPreset('preset.1');
    click('.preset-rename');
    flushMicrotasks();
    fixture.detectChanges();

    expect(
      (fixture.nativeElement.querySelector('.preset-name-input') as HTMLInputElement)
        .value,
    ).toBe('Web 400 KB');
    setInput('.preset-name-input', 'Renamed');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    flushMicrotasks();

    expect(wailsSpy.renamePreset).toHaveBeenCalledWith('preset.1', 'Renamed');
    expect(wailsSpy.savePreset).not.toHaveBeenCalled();
  }));

  it('deletes only after explicit confirmation', fakeAsync(() => {
    selectPreset('preset.1');
    click('.preset-delete');
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.deletePreset).not.toHaveBeenCalled();
    const confirm = fixture.nativeElement.querySelector(
      '.preset-delete-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    flushMicrotasks();

    expect(wailsSpy.deletePreset).toHaveBeenCalledWith('preset.1');
    expect(component.selectedId()).toBe('');
  }));

  it('exports the tool presets through the save dialog', fakeAsync(() => {
    wailsSpy.saveFileDialog.and.resolveTo('/tmp/team.ffpreset.json');

    const exportButton = fixture.nativeElement.querySelector(
      '.preset-export',
    ) as HTMLButtonElement;
    exportButton.click();
    flushMicrotasks();

    expect(wailsSpy.exportPresets).toHaveBeenCalledWith(
      '/tmp/team.ffpreset.json',
      'tool.image.compress',
    );
  }));

  it('does nothing when the export dialog is cancelled', fakeAsync(() => {
    wailsSpy.saveFileDialog.and.resolveTo('');

    const exportButton = fixture.nativeElement.querySelector(
      '.preset-export',
    ) as HTMLButtonElement;
    exportButton.click();
    flushMicrotasks();

    expect(wailsSpy.exportPresets).not.toHaveBeenCalled();
  }));

  it('imports with the overwrite flag and shows the typed summary', fakeAsync(() => {
    wailsSpy.openImportFileDialog.and.resolveTo('/tmp/team.ffpreset.json');
    const summary: ImportPresetsResponse = {
      success: true,
      message: 'imported',
      imported: 2,
      skipped: 1,
      conflicts: [
        { name: 'Web 400 KB', toolId: 'tool.image.compress', overwritten: false },
      ],
      invalid: [
        {
          name: 'Legacy',
          toolId: 'tool.image.compress',
          reason: "Option 'nope' is not supported.",
        },
      ],
    };
    wailsSpy.importPresets.and.resolveTo(summary);

    const overwrite = fixture.nativeElement.querySelector(
      '.preset-import-overwrite',
    ) as HTMLInputElement;
    overwrite.checked = true;
    overwrite.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    const importButton = fixture.nativeElement.querySelector(
      '.preset-import',
    ) as HTMLButtonElement;
    importButton.click();
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.importPresets).toHaveBeenCalledWith(
      '/tmp/team.ffpreset.json',
      true,
    );
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Imported: 2');
    expect(text).toContain('Duplicates found: 1');
    expect(text).toContain('Legacy');
  }));

  it('shows a backend failure as an alert', fakeAsync(() => {
    const failure: PresetResponse = {
      success: false,
      message: "A preset named 'Web 400 KB' already exists for this tool.",
    };
    wailsSpy.savePreset.and.resolveTo(failure);

    click('.preset-save');
    flushMicrotasks();
    fixture.detectChanges();
    setInput('.preset-name-input', 'Web 400 KB');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    flushMicrotasks();
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector(
      '.preset-bar-error',
    ) as HTMLElement;
    expect(alert).not.toBeNull();
    expect(alert.getAttribute('role')).toBe('alert');
    expect(alert.textContent).toContain('already exists');
  }));

  it('refuses to save for a tool that handles a password', fakeAsync(() => {
    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.pdf.protect';
    component.currentOptions = { mode: 'encrypt' };
    fixture.detectChanges();
    flushMicrotasks();
    fixture.detectChanges();

    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    expect(saveCurrent.disabled).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain(
      'handles a password',
    );
    expect(fixture.nativeElement.querySelector('input[type="password"]')).toBeNull();
  }));

  it('refuses to save when the current options carry a password key', fakeAsync(() => {
    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = { format: 'webp', password: 'hunter2' };
    fixture.detectChanges();
    flushMicrotasks();
    fixture.detectChanges();

    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    expect(saveCurrent.disabled).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('password field');

    saveCurrent.click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.preset-name-input')).toBeNull();
  }));

  it('never renders a password control', () => {
    expect(fixture.nativeElement.querySelector('input[type="password"]')).toBeNull();
    expect(component.saveBlocked()).toBeFalse();
  });

  it('disables apply until a preset is selected', () => {
    const applyButton = fixture.nativeElement.querySelector(
      '.preset-apply',
    ) as HTMLButtonElement;
    expect(applyButton.disabled).toBeTrue();
  });

  it('keeps the failure inline when the list cannot be read', fakeAsync(() => {
    wailsSpy.listPresets.and.resolveTo({
      success: false,
      message: 'Could not read the preset store.',
      presets: [],
    } as ListPresetsResponse);

    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = {};
    fixture.detectChanges();
    flushMicrotasks();
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector(
      '.preset-bar-error',
    ) as HTMLElement;
    expect(alert).not.toBeNull();
    expect(alert.textContent).toContain('Could not read');
  }));
});
