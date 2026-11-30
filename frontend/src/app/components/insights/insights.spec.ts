import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { Insights } from './insights';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import {
  InsightsDay,
  InsightsKPI,
  InsightsResponse,
  InsightsToolRow,
  Wails,
} from '../../services/wails';

function makeKpi(overrides: Partial<InsightsKPI> = {}): InsightsKPI {
  return {
    files: 42,
    attempts: 45,
    jobs: 12,
    successRate: 42 / 45,
    inputBytes: 5_000_000,
    outputBytes: 3_000_000,
    netBytes: -2_000_000,
    activeDays: 8,
    streak: 3,
    ...overrides,
  };
}

function makeTool(
  overrides: Partial<InsightsToolRow> = {},
): InsightsToolRow {
  return {
    toolId: 'tool.image.convert',
    name: 'Image Convert',
    jobs: 4,
    items: 6,
    successItems: 5,
    failedItems: 1,
    successRate: 5 / 6,
    p50Ms: 120,
    p95Ms: 900,
    throughputMBps: 12.5,
    inputBytes: 2_000_000,
    outputBytes: 1_000_000,
    netBytes: -1_000_000,
    timeSavedMinutes: 1.5,
    hasBaseline: true,
    ...overrides,
  };
}

function recentDays(count: number, files: number): InsightsDay[] {
  const days: InsightsDay[] = [];
  const today = new Date();
  for (let offset = count - 1; offset >= 0; offset -= 1) {
    const date = new Date(
      today.getFullYear(),
      today.getMonth(),
      today.getDate() - offset,
    );
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    days.push({
      date: `${date.getFullYear()}-${month}-${day}`,
      files,
      bytes: files * 1000,
    });
  }
  return days;
}

function makeResponse(
  overrides: Partial<InsightsResponse> = {},
): InsightsResponse {
  return {
    success: true,
    message: 'ok',
    range: '30d',
    from: 0,
    to: 0,
    coverageDays: 30,
    kpi: makeKpi(),
    previous: makeKpi({
      files: 30,
      attempts: 30,
      jobs: 9,
      successRate: 1,
      inputBytes: 3_000_000,
      outputBytes: 2_000_000,
      netBytes: -1_000_000,
      activeDays: 5,
      streak: 2,
    }),
    delta: { filesPct: 40, jobsPct: 33.3, bytesPct: 50, successRatePts: 2.5 },
    daily: recentDays(30, 1),
    tools: [makeTool()],
    reliability: [],
    codes: [],
    formats: [],
    space: { savedBytes: 1_000_000, addedBytes: 0 },
    timeSaved: { minutes: 1.5, itemsWithoutBaseline: 0 },
    hours: Array.from({ length: 24 }, () => 0),
    streak: 3,
    enabled: true,
    ...overrides,
  };
}

describe('Insights', () => {
  let fixture: ComponentFixture<Insights>;
  let component: Insights;
  let wailsSpy: jasmine.SpyObj<Wails>;
  let loader: (range: string) => InsightsResponse;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    loader = (range) => makeResponse({ range });

    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getInsights',
      'getInsightsMethodology',
      'getInsightsRecap',
      'saveRecapImage',
      'setInsightsEnabled',
    ]);
    wailsSpy.getInsights.and.callFake((range: string) =>
      Promise.resolve(loader(range)),
    );
    wailsSpy.getInsightsMethodology.and.resolveTo({
      success: true,
      message: 'ok',
      rows: [
        {
          toolId: 'tool.image.convert',
          name: 'Image Convert',
          minutesPerItem: 0.5,
          manualEquivalent: 're-save one image in another format',
        },
      ],
    });
    wailsSpy.setInsightsEnabled.and.resolveTo({
      success: true,
      message: 'Insights enabled.',
    });
    wailsSpy.getInsightsRecap.and.resolveTo({
      success: true,
      message: 'ok',
      period: 'month',
      from: new Date(2026, 10, 1).getTime(),
      to: new Date(2026, 10, 30).getTime(),
      files: 12,
      jobs: 4,
      inputBytes: 1000,
      outputBytes: 4000,
      netBytes: 3000,
      savedBytes: 0,
      topTool: 'Image Convert',
      topToolItems: 6,
      busiestDay: '2026-11-15',
      busiestDayFiles: 5,
      busiestHour: 14,
      streakDays: 2,
      mostCommonFormat: 'png>webp',
      timeSavedMinutes: 3,
      successRate: 1,
      previousFiles: 6,
      previousBytes: 2000,
    });
    wailsSpy.saveRecapImage.and.resolveTo({
      success: true,
      message: 'saved',
    });

    await TestBed.configureTestingModule({
      imports: [Insights],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    fixture = TestBed.createComponent(Insights);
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

  function text(): string {
    return (fixture.nativeElement.textContent ?? '').toLowerCase();
  }

  function kpiCards(): HTMLElement[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll('.insights-kpi'),
    );
  }

  it('loads 30 days by default and renders the KPI row', async () => {
    await render();

    expect(wailsSpy.getInsights.calls.allArgs()).toContain(['30d']);
    expect(wailsSpy.getInsights.calls.allArgs()).toContain(['12m']);
    expect(kpiCards().length).toBe(5);
    expect(kpiCards()[0].textContent).toContain('42');
    expect(kpiCards()[3].textContent).toContain('93.3%');
    expect(fixture.nativeElement.querySelector('.insights-kpis')).not.toBeNull();
  });

  it('shows the delta arrow, value and an accessible sentence', async () => {
    await render();

    const filesCard = kpiCards()[0];
    const delta = filesCard.querySelector('.insights-kpi-delta') as HTMLElement;
    expect(delta.getAttribute('data-direction')).toBe('up');
    expect(delta.textContent).toContain('+40%');
    expect(delta.getAttribute('aria-label')).toContain('Files produced');
    expect(delta.getAttribute('aria-label')).toContain('previous period');
  });

  it('says there is no previous data instead of faking a zero delta', async () => {
    loader = (range) =>
      makeResponse({ range, previous: null, delta: null });
    await render();

    const empty = fixture.nativeElement.querySelectorAll(
      '.insights-kpi-delta.is-empty',
    );
    expect(empty.length).toBe(5);
    expect(empty[0].textContent).toContain('No previous data');
  });

  it('renders no data for a zero-attempt success rate', async () => {
    loader = (range) =>
      makeResponse({
        range,
        kpi: makeKpi({
          files: 0,
          attempts: 0,
          jobs: 2,
          successRate: 0,
        }),
        daily: recentDays(30, 0),
        tools: [],
      });
    await render();

    const successCard = kpiCards()[3];
    expect(successCard.textContent).toContain('No data');
    expect(successCard.textContent).not.toContain('0%');
  });

  it('navigates to the tool route when a row is clicked', async () => {
    await render();
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);

    const row = fixture.nativeElement.querySelector(
      '.insights-tool-row',
    ) as HTMLElement;
    row.click();
    await fixture.whenStable();

    expect(navigate).toHaveBeenCalledWith('/image-converter');
  });

  it('renders reliability families, raw codes and format counts', async () => {
    loader = (range) =>
      makeResponse({
        range,
        reliability: [
          { family: 'VALIDATION_INVALID_INPUT', count: 3 },
          { family: 'EXEC_IO_TRANSIENT', count: 1 },
        ],
        codes: [
          {
            code: 'PDF_MERGE_PAGE_RANGE_INVALID',
            family: 'VALIDATION_INVALID_INPUT',
            count: 3,
          },
        ],
        formats: [{ pair: 'png>webp', count: 7 }],
      });
    await render();

    const reliability = fixture.nativeElement.querySelector(
      '.insights-reliability',
    ) as HTMLElement;
    expect(reliability.textContent).toContain('Validation');
    expect(reliability.textContent).toContain('Execution');
    expect(reliability.textContent).toContain('PDF_MERGE_PAGE_RANGE_INVALID');

    const formats = fixture.nativeElement.querySelector(
      '.insights-formats',
    ) as HTMLElement;
    expect(formats.textContent).toContain('PNG');
    expect(formats.textContent).toContain('WEBP');
    expect(formats.textContent).toContain('7');
  });

  it('shows the empty state when there is no activity at all', async () => {
    loader = (range) =>
      makeResponse({
        range,
        kpi: makeKpi({
          files: 0,
          attempts: 0,
          jobs: 0,
          successRate: 0,
          inputBytes: 0,
          outputBytes: 0,
          netBytes: 0,
          activeDays: 0,
          streak: 0,
        }),
        previous: null,
        delta: null,
        daily: recentDays(30, 0),
        tools: [],
        space: { savedBytes: 0, addedBytes: 0 },
        timeSaved: { minutes: 0, itemsWithoutBaseline: 0 },
      });
    await render();

    const empty = fixture.nativeElement.querySelector(
      '.insights-empty',
    ) as HTMLElement;
    expect(empty).not.toBeNull();
    expect(empty.textContent).toContain('No activity to chart yet');
    expect(empty.querySelector('a')?.getAttribute('href')).toBe('/');
  });

  it('explains the disabled state and enables statistics', async () => {
    let enabled = false;
    loader = (range) => makeResponse({ range, enabled });
    wailsSpy.setInsightsEnabled.and.callFake(async (value: boolean) => {
      enabled = value;
      return { success: true, message: 'Insights enabled.' };
    });

    await render();

    const disabled = fixture.nativeElement.querySelector(
      '.insights-disabled',
    ) as HTMLElement;
    expect(disabled).not.toBeNull();
    expect(disabled.textContent).toContain('Statistics are turned off');

    (disabled.querySelector('.insights-enable') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(wailsSpy.setInsightsEnabled).toHaveBeenCalledWith(true);
    expect(fixture.nativeElement.querySelector('.insights-disabled')).toBeNull();
    expect(fixture.nativeElement.querySelector('.insights-kpis')).not.toBeNull();
  });

  it('shows an error banner and retries the same range', async () => {
    let failing = true;
    loader = (range) =>
      failing
        ? {
            ...makeResponse({ range }),
            success: false,
            message: 'backend offline',
          }
        : makeResponse({ range });

    await render();

    const errorState = fixture.nativeElement.querySelector(
      '.insights-error-state',
    ) as HTMLElement;
    expect(errorState).not.toBeNull();
    expect(errorState.textContent).toContain('backend offline');

    failing = false;
    (errorState.querySelector('.insights-retry') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.insights-kpis')).not.toBeNull();
  });

  it('refetches with the new range and keeps the selected control', async () => {
    await render();
    loader = (range) =>
      makeResponse({
        range,
        kpi: makeKpi({ files: 7 }),
      });

    const sevenDays = fixture.nativeElement.querySelector(
      '[data-range="7d"]',
    ) as HTMLButtonElement;
    sevenDays.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(wailsSpy.getInsights.calls.mostRecent().args[0]).toBe('7d');
    expect(sevenDays.getAttribute('aria-pressed')).toBe('true');
    expect(component.range()).toBe('7d');
    expect(kpiCards()[0].textContent).toContain('7');
  });

  it('opens the recap dialog from the header', async () => {
    await render();

    const trigger = fixture.nativeElement.querySelector(
      '.insights-recap-trigger',
    ) as HTMLButtonElement;
    expect(trigger).not.toBeNull();
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const dialog = fixture.nativeElement.querySelector('[role="dialog"]');
    expect(dialog).not.toBeNull();
    expect(wailsSpy.getInsightsRecap).toHaveBeenCalledWith('month');
  });

  it('keeps English overlays resolvable in the Spanish locale', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await render();

    expect(text()).toContain('estadísticas');
    expect(wailsSpy.getInsights.calls.allArgs()).toContain(['30d']);
  });
});
