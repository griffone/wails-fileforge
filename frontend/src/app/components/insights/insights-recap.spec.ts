import { ComponentFixture, TestBed } from '@angular/core/testing';

import { InsightsRecap } from './insights-recap';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import { InsightsRecapResponse, Wails } from '../../services/wails';

const FROM = new Date(2026, 10, 1).getTime();

function recapResponse(
  overrides: Partial<InsightsRecapResponse> = {},
): InsightsRecapResponse {
  return {
    success: true,
    message: 'ok',
    period: 'month',
    from: FROM,
    to: new Date(2026, 10, 30).getTime(),
    files: 12,
    jobs: 4,
    inputBytes: 2_000,
    outputBytes: 4_000,
    netBytes: 2_000,
    savedBytes: 0,
    topTool: 'Merge PDFs',
    topToolItems: 6,
    busiestDay: '2026-11-15',
    busiestDayFiles: 5,
    busiestHour: 14,
    streakDays: 2,
    mostCommonFormat: 'png>webp',
    timeSavedMinutes: 90,
    successRate: 1,
    previousFiles: 6,
    previousBytes: 2_000,
    ...overrides,
  };
}

describe('InsightsRecap', () => {
  let fixture: ComponentFixture<InsightsRecap>;
  let component: InsightsRecap;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let loader: (period: string) => InsightsRecapResponse;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    loader = (period) =>
      recapResponse({ period, from: period === 'year' ? FROM : FROM });

    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getInsightsRecap',
      'saveRecapImage',
    ]);
    wailsSpy.getInsightsRecap.and.callFake((period: string) =>
      Promise.resolve(loader(period)),
    );
    wailsSpy.saveRecapImage.and.resolveTo({
      success: true,
      message: 'Recap image saved to /tmp/recap.png.',
    });

    await TestBed.configureTestingModule({
      imports: [InsightsRecap],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    fixture = TestBed.createComponent(InsightsRecap);
    component = fixture.componentInstance;
  });

  afterEach(() => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  async function render(): Promise<void> {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function dialog(): HTMLElement | null {
    return fixture.nativeElement.querySelector(
      '[role="dialog"]',
    ) as HTMLElement | null;
  }

  function text(): string {
    return (fixture.nativeElement.textContent ?? '').toLowerCase();
  }

  it('loads the month recap into real, accessible DOM', async () => {
    await render();

    expect(wailsSpy.getInsightsRecap).toHaveBeenCalledWith('month');

    const root = dialog();
    expect(root).not.toBeNull();
    expect(root?.getAttribute('aria-modal')).toBe('true');
    expect(root?.getAttribute('aria-labelledby')).toBe('insights-recap-title');
    expect(
      fixture.nativeElement.querySelector('#insights-recap-title')?.textContent,
    ).toContain('Your recap');

    expect(text()).toContain('12');
    expect(text()).toContain('merge pdfs');
    expect(text()).toContain('6 items');
    expect(text()).toContain('nov 15, 2026');
    expect(text()).toContain('14:00–15:00');
    expect(text()).toContain('png → webp');
    expect(text()).toContain('100%');
    expect(text()).toContain('files +100% vs the previous month');
  });

  it('fetches the year recap when the period toggle changes', async () => {
    await render();

    const year = fixture.nativeElement.querySelector(
      '[data-period="year"]',
    ) as HTMLButtonElement;
    year.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(wailsSpy.getInsightsRecap.calls.mostRecent().args[0]).toBe('year');
    expect(year.getAttribute('aria-pressed')).toBe('true');
    expect(component.period()).toBe('year');
  });

  it('explains an empty recap instead of rendering zeros', async () => {
    loader = (period) =>
      recapResponse({ period, files: 0, jobs: 0, topToolItems: 0 });

    await render();

    const empty = fixture.nativeElement.querySelector(
      '.insights-recap-empty',
    ) as HTMLElement;
    expect(empty).not.toBeNull();
    expect(empty.textContent).toContain('Nothing to recap yet');
    expect(fixture.nativeElement.querySelector('.insights-recap-card')).toBeNull();
    expect(fixture.nativeElement.querySelector('.insights-recap-save')).toBeNull();
  });

  it('closes the empty recap from its own action', async () => {
    loader = (period) => recapResponse({ period, files: 0, jobs: 0 });
    const closed = jasmine.createSpy('closed');
    component.closed.subscribe(closed);

    await render();
    const action = fixture.nativeElement.querySelector(
      '.insights-recap-empty .btn-primary',
    ) as HTMLButtonElement;
    action.click();

    expect(closed).toHaveBeenCalled();
  });

  it('renders the recap to a PNG and saves the base64 without the prefix', async () => {
    const toDataURL = spyOn(
      HTMLCanvasElement.prototype,
      'toDataURL',
    ).and.returnValue('data:image/png;base64,QUJD');

    await render();

    const save = fixture.nativeElement.querySelector(
      '.insights-recap-save',
    ) as HTMLButtonElement;
    save.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(toDataURL).toHaveBeenCalledWith('image/png');
    expect(wailsSpy.saveRecapImage).toHaveBeenCalledWith(
      'QUJD',
      'fileforge-recap-month-2026-11.png',
    );

    const message = fixture.nativeElement.querySelector(
      '.insights-recap-message',
    ) as HTMLElement;
    expect(message).not.toBeNull();
    expect(message.getAttribute('data-tone')).toBe('success');
    expect(dialog()).not.toBeNull();
  });

  it('keeps the dialog open and shows the message when the save fails', async () => {
    spyOn(HTMLCanvasElement.prototype, 'toDataURL').and.returnValue(
      'data:image/png;base64,QUJD',
    );
    wailsSpy.saveRecapImage.and.resolveTo({
      success: false,
      message: 'The recap image could not be written.',
    });

    await render();
    (
      fixture.nativeElement.querySelector(
        '.insights-recap-save',
      ) as HTMLButtonElement
    ).click();
    await fixture.whenStable();
    fixture.detectChanges();

    const message = fixture.nativeElement.querySelector(
      '.insights-recap-message',
    ) as HTMLElement;
    expect(message.textContent).toContain(
      'The recap image could not be written.',
    );
    expect(message.getAttribute('data-tone')).toBe('warning');
    expect(dialog()).not.toBeNull();
  });

  it('reports a cancelled save as neutral, not as an error', async () => {
    spyOn(HTMLCanvasElement.prototype, 'toDataURL').and.returnValue(
      'data:image/png;base64,QUJD',
    );
    wailsSpy.saveRecapImage.and.resolveTo({
      success: false,
      message: 'Export cancelled.',
    });

    await render();
    (
      fixture.nativeElement.querySelector(
        '.insights-recap-save',
      ) as HTMLButtonElement
    ).click();
    await fixture.whenStable();
    fixture.detectChanges();

    const message = fixture.nativeElement.querySelector(
      '.insights-recap-message',
    ) as HTMLElement;
    expect(message.textContent).toContain('Save cancelled.');
    expect(message.getAttribute('data-tone')).toBe('info');
  });

  it('closes on Escape', async () => {
    const closed = jasmine.createSpy('closed');
    component.closed.subscribe(closed);
    await render();

    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    );

    expect(closed).toHaveBeenCalled();
  });

  it('traps Tab inside the dialog', async () => {
    await render();

    const buttons = Array.from(
      dialog()?.querySelectorAll('button:not([disabled])') ?? [],
    ) as HTMLButtonElement[];
    expect(buttons.length).toBeGreaterThan(1);

    const first = buttons[0];
    const last = buttons[buttons.length - 1];
    last.focus();
    expect(document.activeElement).toBe(last);

    const event = new KeyboardEvent('keydown', {
      key: 'Tab',
      bubbles: true,
      cancelable: true,
    });
    component.onDialogKeydown(event);

    expect(event.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(first);
  });

  it('shows a retryable error state when the recap fails', async () => {
    loader = (period) => ({
      ...recapResponse({ period }),
      success: false,
      message: 'backend offline',
    });

    await render();

    const error = fixture.nativeElement.querySelector(
      '.insights-recap-error',
    ) as HTMLElement;
    expect(error).not.toBeNull();
    expect(error.textContent).toContain('backend offline');

    loader = (period) => recapResponse({ period });
    (error.querySelector('.btn-secondary') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.insights-recap-card')).not.toBeNull();
  });

  it('resolves the Spanish copy', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await render();

    expect(text()).toContain('tu resumen');
    expect(text()).toContain('este mes');
  });
});
