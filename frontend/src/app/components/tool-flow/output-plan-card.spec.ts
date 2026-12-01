import { ComponentFixture, TestBed } from '@angular/core/testing';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import { PlanJobResponse } from '../../services/wails';
import { OutputPlanCard } from './output-plan-card';

describe('OutputPlanCard', () => {
  let fixture: ComponentFixture<OutputPlanCard>;
  let component: OutputPlanCard;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );
    await TestBed.configureTestingModule({ imports: [OutputPlanCard] }).compileComponents();
    fixture = TestBed.createComponent(OutputPlanCard);
    component = fixture.componentInstance;
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  function planWith(outputs: PlanJobResponse['outputs']): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs,
      warnings: [],
    };
  }

  it('renders planned names, directories and the adjusted warning', () => {
    component.plan = planWith([
      {
        inputPath: '/tmp/in/photo.jpg',
        outputPath: '/tmp/in/photo.webp',
        outputKind: 'file',
        exists: false,
        adjusted: true,
      },
      {
        inputPath: '/tmp/in/scan.png',
        outputPath: '/tmp/in/scan.webp',
        outputKind: 'file',
        exists: false,
        adjusted: false,
      },
    ]);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Save to');
    expect(text).toContain('photo.webp');
    expect(text).toContain('scan.webp');
    expect(text).toContain('/tmp/in');
    expect(text).toContain('Existing names will be adjusted to avoid overwriting.');
    expect(fixture.nativeElement.querySelector('.badge-warning')?.textContent).toContain(
      'Adjusted',
    );
  });

  it('renders a placeholder row from the input name and marks it as having no output', () => {
    component.plan = planWith([
      {
        inputPath: '/tmp/in/broken.pdf',
        outputPath: '',
        outputKind: 'file',
        outputCount: 0,
        exists: false,
        adjusted: false,
        warnings: [
          'broken.pdf could not be read while planning; it will be reported as failed.',
        ],
      },
    ]);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('broken.pdf');
    expect(text).toContain('/tmp/in');
    expect(text).toContain('could not be read');
    expect(
      fixture.nativeElement.querySelector('.badge-warning')?.textContent,
    ).toContain('No output');
  });

  it('renders directory outputs as folders with their file count', () => {
    component.plan = planWith([
      {
        inputPath: '/tmp/in/a.pdf',
        outputPath: '/tmp/in/a_pages',
        outputKind: 'directory',
        outputCount: 6,
        exists: false,
        adjusted: false,
      },
      {
        inputPath: '/tmp/in/b.pdf',
        outputPath: '/tmp/out/b_pages',
        outputKind: 'directory',
        outputCount: 1,
        exists: false,
        adjusted: false,
      },
    ]);
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('a_pages');
    expect(text).toContain('b_pages');
    expect(fixture.nativeElement.querySelectorAll('.output-plan-item').length).toBe(2);
    expect(
      fixture.nativeElement.querySelectorAll('.output-plan-item .badge-neutral')
        .length,
    ).toBe(2);
    expect(text).toContain('Folder');
    expect(text).toContain('6 files');
    expect(text).toContain('1 file');
  });

  it('renders the card copy and counts in Spanish', () => {
    const i18n = TestBed.inject(I18nService);
    i18n.setLocale('es');
    component.plan = planWith(
      Array.from({ length: 6 }, (_, index) => ({
        inputPath: `/tmp/in/${index}.png`,
        outputPath: `/tmp/in/${index}.webp`,
        outputKind: index === 0 ? 'directory' : 'file',
        outputCount: index === 0 ? 3 : undefined,
        exists: false,
        adjusted: index === 0,
      })),
    );
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Guardar en');
    expect(text).toContain('Elige dónde deben ir los archivos convertidos.');
    expect(text).toContain('Cambiar');
    expect(text).toContain('Destino');
    expect(text).toContain('Predeterminado');
    expect(text).toContain('Carpeta');
    expect(text).toContain('3 archivos');
    expect(text).toContain('Ajustado');
    expect(text).toContain('+ 2 más');
    expect(text).toContain(
      'Los nombres existentes se ajustarán para no sobrescribir.',
    );
    expect(
      fixture.nativeElement
        .querySelector('.output-plan-list')
        ?.getAttribute('aria-label'),
    ).toBe('Salidas planificadas');

    i18n.setLocale('en');
  });

  it('renders the empty state copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'Los detalles de salida aparecerán cuando elijas archivos.',
    );
  });

  it('makes a single output directory the primary line', () => {
    component.plan = planWith([
      {
        inputPath: '/tmp/in/a.pdf',
        outputPath: '/tmp/in/a_pages',
        outputKind: 'directory',
        outputCount: 12,
        exists: false,
        adjusted: false,
      },
    ]);
    fixture.detectChanges();

    const primary = fixture.nativeElement.querySelector('.output-plan-primary') as HTMLElement;
    expect(primary).not.toBeNull();
    expect(primary.textContent).toContain('a_pages');
    expect(primary.textContent).toContain('/tmp/in');
    expect(primary.textContent).toContain('12 files');
    expect(fixture.nativeElement.querySelector('.output-plan-list')).toBeNull();
  });

  it('collapses extra planned outputs', () => {
    component.plan = planWith(
      Array.from({ length: 6 }, (_, index) => ({
        inputPath: `/tmp/in/${index}.png`,
        outputPath: `/tmp/in/${index}.webp`,
        outputKind: 'file',
        exists: false,
        adjusted: false,
      })),
    );
    fixture.detectChanges();

    const names = fixture.nativeElement.querySelectorAll('.output-plan-name');
    expect(names.length).toBe(4);
    expect(fixture.nativeElement.textContent).toContain('+ 2 more');
  });

  it('shows every output when the visible limit covers them', () => {
    component.visibleLimit = 6;
    component.plan = planWith(
      Array.from({ length: 6 }, (_, index) => ({
        inputPath: `/tmp/in/${index}.png`,
        outputPath: `/tmp/in/${index}.webp`,
        outputKind: 'file',
        exists: false,
        adjusted: false,
      })),
    );
    fixture.detectChanges();

    const names = fixture.nativeElement.querySelectorAll('.output-plan-name');
    expect(names.length).toBe(6);
    expect(fixture.nativeElement.querySelector('.output-plan-more')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('more');
  });

  it('shows the working state while loading', () => {
    component.loading = true;
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Working out the output…');
  });

  it('renders a plain-language banner for plan errors', () => {
    component.plan = {
      success: false,
      message: 'exists',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'IMAGE_OUTPUT_EXISTS',
        message: 'output exists',
      },
    };
    fixture.detectChanges();

    const banner = fixture.nativeElement.querySelector('.banner-danger') as HTMLElement;
    expect(banner.textContent).toContain('A file with that name already exists.');
    expect(banner.textContent).toContain("FileForge won't overwrite it.");
  });

  it('renders a localized tool-error banner in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    component.plan = {
      success: false,
      message: 'exists',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'IMAGE_OUTPUT_EXISTS',
        message: 'output exists',
      },
    };
    fixture.detectChanges();

    const banner = fixture.nativeElement.querySelector('.banner-danger') as HTMLElement;
    expect(banner.textContent).toContain('Ya existe un archivo con ese nombre.');
    expect(banner.textContent).toContain(
      'FileForge no lo sobrescribirá. Elige otro nombre o carpeta.',
    );
  });

  it('shows the active target preset next to the destination', () => {
    component.destinationLabel = '/tmp/out';
    component.isDefaultDestination = false;
    component.targetLabel = 'Discord';
    component.targetValue = '10 MB';
    fixture.detectChanges();

    const targetRow = fixture.nativeElement.querySelector(
      '.output-plan-target',
    ) as HTMLElement;
    expect(targetRow.textContent).toContain('Target');
    expect(targetRow.textContent).toContain('10 MB');
    expect(targetRow.textContent).toContain('Discord');
    expect(fixture.nativeElement.textContent).toContain('/tmp/out');
  });

  it('hides the target row when no target is set', () => {
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('.output-plan-target'),
    ).toBeNull();
  });

  it('renders the target row copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    component.targetLabel = 'Correo';
    component.targetValue = '25 MB';
    fixture.detectChanges();

    const targetRow = fixture.nativeElement.querySelector(
      '.output-plan-target',
    ) as HTMLElement;
    expect(targetRow.textContent).toContain('Objetivo');
    expect(targetRow.textContent).toContain('Correo');
  });

  it('emits changeDestination from the Change button', () => {
    const spy = jasmine.createSpy('changeDestination');
    component.changeDestination.subscribe(spy);
    fixture.detectChanges();

    (fixture.nativeElement.querySelector('.output-plan-change') as HTMLButtonElement).click();

    expect(spy).toHaveBeenCalledTimes(1);
  });

  it('shows a metadata suggestion and emits it when used', () => {
    const spy = jasmine.createSpy('applySuggestedName');
    component.applySuggestedName.subscribe(spy);
    component.suggestedName = 'Quarterly Report';
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Suggested name');
    expect(text).toContain('Quarterly Report');
    expect(text).toContain('Use');

    const button = fixture.nativeElement.querySelector(
      '.output-plan-suggestion-use',
    ) as HTMLButtonElement;
    button.click();

    expect(spy).toHaveBeenCalledOnceWith('Quarterly Report');
  });

  it('hides the suggestion row without a suggested name', () => {
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('.output-plan-suggestion'),
    ).toBeNull();
  });

  it('renders the suggestion copy in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    component.suggestedName = 'Informe trimestral';
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Nombre sugerido');
    expect(text).toContain('Usar');
  });
});
