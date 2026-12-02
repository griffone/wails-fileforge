import {
  ComponentFixture,
  fakeAsync,
  flushMicrotasks,
  TestBed,
} from '@angular/core/testing';

import { SettingsPrivacy } from './privacy';
import { I18nService } from '../../../services/i18n.service';
import { PrivacyState, Wails } from '../../../services/wails';

describe('SettingsPrivacy', () => {
  let fixture: ComponentFixture<SettingsPrivacy>;
  let component: SettingsPrivacy;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function state(overrides: Partial<PrivacyState> = {}): PrivacyState {
    return {
      offline: false,
      retentionDays: 90,
      entries: [
        {
          host: 'api.github.com',
          purpose: 'update',
          bytes: 0,
          at: Date.UTC(2026, 0, 2, 3, 4, 5),
          source: 'go',
        },
      ],
      queuedDownloads: 0,
      ...overrides,
    };
  }

  beforeEach(async () => {
    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getPrivacyState',
      'setOffline',
      'clearEgressLog',
    ]);
    wailsSpy.getPrivacyState.and.resolveTo(state());
    wailsSpy.setOffline.and.callFake((enabled: boolean) =>
      Promise.resolve(state({ offline: enabled })),
    );
    wailsSpy.clearEgressLog.and.resolveTo(state({ entries: [] }));

    await TestBed.configureTestingModule({
      imports: [SettingsPrivacy],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(SettingsPrivacy);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
  });

  function toggle(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#settings-privacy-offline',
    ) as HTMLInputElement;
  }

  function setChecked(input: HTMLInputElement, checked: boolean): void {
    input.checked = checked;
    input.dispatchEvent(new Event('change'));
  }

  it('renders the explanation and the log without URL leakage', fakeAsync(() => {
    flushMicrotasks();
    fixture.detectChanges();

    const element = fixture.nativeElement as HTMLElement;
    expect(element.textContent).toContain(
      'FileForge makes no network request during a job unless it updates itself, installs a tool or model, downloads media from a link you added, or fetches a remote image referenced by a Markdown document.',
    );
    expect(element.textContent).toContain('api.github.com');
    expect(element.textContent).toContain('Update check');
    expect(element.textContent).toContain('FileForge');

    // The model has no URL fields; assert the rendered log cannot leak one.
    expect(element.textContent).not.toContain('?');
    expect(element.textContent).not.toContain('https://');
    expect(element.textContent).not.toContain('/watch');
  }));

  it('enables Offline mode immediately when no download is queued', fakeAsync(() => {
    flushMicrotasks();
    fixture.detectChanges();

    setChecked(toggle(), true);
    flushMicrotasks();

    expect(wailsSpy.setOffline).toHaveBeenCalledOnceWith(true);
    expect(component.confirmOpen()).toBeFalse();
    expect(component.offline()).toBeTrue();
  }));

  it('asks for confirmation when a download is queued', fakeAsync(() => {
    wailsSpy.getPrivacyState.and.resolveTo(state({ queuedDownloads: 2 }));
    component.refresh();
    flushMicrotasks();
    fixture.detectChanges();

    setChecked(toggle(), true);
    flushMicrotasks();
    fixture.detectChanges();

    expect(component.confirmOpen()).toBeTrue();
    expect(wailsSpy.setOffline).not.toHaveBeenCalled();

    const dialog = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="dialog"]',
    );
    expect(dialog?.textContent).toContain('A download is queued');

    component.cancelConfirm();
    fixture.detectChanges();
    expect(component.confirmOpen()).toBeFalse();
    expect(wailsSpy.setOffline).not.toHaveBeenCalled();
    expect(toggle().checked).toBeFalse();

    setChecked(toggle(), true);
    flushMicrotasks();
    component.confirmOffline();
    flushMicrotasks();

    expect(wailsSpy.setOffline).toHaveBeenCalledOnceWith(true);
  }));

  it('clears the log', fakeAsync(() => {
    flushMicrotasks();
    fixture.detectChanges();

    component.clearLog();
    flushMicrotasks();
    fixture.detectChanges();

    expect(wailsSpy.clearEgressLog).toHaveBeenCalled();
    expect(component.entries()).toEqual([]);
  }));
});
