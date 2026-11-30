import { ComponentFixture, TestBed } from '@angular/core/testing';

import { InsightsTimeSaved } from './insights-time-saved';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import {
  InsightsTimeSaved as TimeSavedModel,
  InsightsToolRow,
  TimeSavedMethodologyRow,
  Wails,
} from '../../services/wails';

function makeTool(overrides: Partial<InsightsToolRow> = {}): InsightsToolRow {
  return {
    toolId: 'tool.pdf.merge',
    name: 'Merge PDFs',
    jobs: 2,
    items: 4,
    successItems: 4,
    failedItems: 0,
    successRate: 1,
    p50Ms: 120,
    p95Ms: 800,
    throughputMBps: 4,
    inputBytes: 1000,
    outputBytes: 2000,
    netBytes: 1000,
    timeSavedMinutes: 8,
    hasBaseline: true,
    ...overrides,
  };
}

const methodology: TimeSavedMethodologyRow[] = [
  {
    toolId: 'tool.pdf.merge',
    name: 'Merge PDFs',
    minutesPerItem: 2,
    manualEquivalent: 'combine PDFs in a viewer and save the result',
  },
  {
    toolId: 'tool.image.convert',
    name: 'Image Convert',
    minutesPerItem: 0.5,
    manualEquivalent: 're-save one image in another format',
  },
];

describe('InsightsTimeSaved', () => {
  let fixture: ComponentFixture<InsightsTimeSaved>;
  let component: InsightsTimeSaved;
  let wailsSpy: jasmine.SpyObj<Wails>;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getInsightsMethodology',
    ]);
    wailsSpy.getInsightsMethodology.and.resolveTo({
      success: true,
      message: 'ok',
      rows: methodology,
    });

    await TestBed.configureTestingModule({
      imports: [InsightsTimeSaved],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    fixture = TestBed.createComponent(InsightsTimeSaved);
    component = fixture.componentInstance;
  });

  afterEach(() => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  async function render(
    timeSaved: TimeSavedModel,
    tools: InsightsToolRow[] = [],
  ): Promise<void> {
    fixture.componentRef.setInput('timeSaved', timeSaved);
    fixture.componentRef.setInput('tools', tools);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function text(): string {
    return (fixture.nativeElement.textContent ?? '').toLowerCase();
  }

  it('renders the estimated total next to the unestimated items', async () => {
    await render(
      { minutes: 90, itemsWithoutBaseline: 4 },
      [makeTool()],
    );

    const value = fixture.nativeElement.querySelector(
      '.insights-saved-value',
    ) as HTMLElement;
    expect(value.textContent).toContain('1.5 h');

    const note = fixture.nativeElement.querySelector(
      '.insights-saved-unknown',
    ) as HTMLElement;
    expect(note).not.toBeNull();
    expect(note.textContent).toContain(
      '4 successful items have no documented baseline',
    );
    expect(note.getAttribute('role')).toBe('note');
  });

  it('marks a tool without a baseline as not estimated', async () => {
    await render({ minutes: 8, itemsWithoutBaseline: 3 }, [
      makeTool(),
      makeTool({
        toolId: 'tool.unregistered',
        name: 'Unregistered tool',
        jobs: 1,
        items: 3,
        successItems: 3,
        timeSavedMinutes: 0,
        hasBaseline: false,
      }),
    ]);

    const rows = fixture.nativeElement.querySelectorAll(
      '.insights-saved-row',
    ) as NodeListOf<HTMLElement>;
    expect(rows.length).toBe(2);

    const unknown = Array.from(rows).find((row) =>
      row.textContent?.includes('Unregistered tool'),
    );
    expect(unknown?.textContent).toContain('Not estimated');
  });

  it('renders the methodology disclosure table from the backend', async () => {
    await render({ minutes: 8, itemsWithoutBaseline: 0 }, [makeTool()]);

    const disclosure = fixture.nativeElement.querySelector(
      '.insights-methodology',
    ) as HTMLDetailsElement;
    expect(disclosure).not.toBeNull();
    expect(disclosure.querySelector('summary')?.textContent).toContain(
      'How this is calculated',
    );

    const copy = disclosure.textContent?.toLowerCase() ?? '';
    expect(copy).toContain('estimate, not a measurement');

    const table = disclosure.querySelector(
      '.insights-methodology-table',
    ) as HTMLTableElement;
    expect(table).not.toBeNull();
    expect(table.textContent).toContain('Minutes per item');
    expect(table.textContent).toContain('Manual equivalent');
    expect(table.textContent).toContain('Merge PDFs');
    expect(table.textContent).toContain(
      'combine PDFs in a viewer and save the result',
    );
    expect(table.textContent).toContain('2 min');
  });

  it('says there is no estimate instead of showing a zero', async () => {
    await render({ minutes: 0, itemsWithoutBaseline: 3 }, []);

    const value = fixture.nativeElement.querySelector(
      '.insights-saved-value',
    ) as HTMLElement;
    expect(value.textContent).toContain('No estimate yet');
    expect(value.textContent).not.toContain('0');
    expect(text()).toContain('no successful items in this range yet');
  });

  it('reports a methodology failure without hiding the estimate', async () => {
    wailsSpy.getInsightsMethodology.and.resolveTo({
      success: false,
      message: 'backend offline',
      rows: [],
    });

    await render({ minutes: 8, itemsWithoutBaseline: 0 }, [makeTool()]);

    expect(text()).toContain('backend offline');
    const value = fixture.nativeElement.querySelector(
      '.insights-saved-value',
    ) as HTMLElement;
    expect(value.textContent).toContain('8 min');
  });

  it('resolves the Spanish copy', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await render({ minutes: 8, itemsWithoutBaseline: 1 }, [makeTool()]);

    expect(text()).toContain('tiempo ahorrado');
    expect(text()).toContain('cómo se calcula');
  });
});
