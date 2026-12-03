import { ComponentFixture, TestBed } from '@angular/core/testing';

import { SettingsMCP } from './mcp';
import { I18nService } from '../../../services/i18n.service';
import { MCPConfigResult, Wails } from '../../../services/wails';

describe('SettingsMCP', () => {
  let fixture: ComponentFixture<SettingsMCP>;
  let component: SettingsMCP;
  let wailsSpy: jasmine.SpyObj<Wails>;

  function result(overrides: Partial<MCPConfigResult> = {}): MCPConfigResult {
    return {
      success: true,
      message: 'MCP configuration loaded.',
      config: {
        configPath: '/home/tester/.config/fileforge/mcp.json',
        allowedRoots: ['/home/tester/Exports'],
        allow: ['tool.audio.', 'tool.pdf.merge'],
        deny: ['tool.files.', 'tool.pdf.protect'],
        defaults: {
          allow: ['tool.audio.', 'tool.doc.', 'tool.image.', 'tool.pdf.', 'tool.video.'],
          deny: ['tool.files.', 'tool.pdf.protect'],
        },
        serveCommand: 'fileforge-cli mcp serve',
      },
      ...overrides,
    };
  }

  beforeEach(async () => {
    wailsSpy = jasmine.createSpyObj<Wails>('Wails', [
      'getMCPConfig',
      'openDirectoryDialog',
      'addMCPRoot',
      'removeMCPRoot',
      'allowMCPTool',
      'denyMCPTool',
      'resetMCPGrants',
    ]);
    wailsSpy.getMCPConfig.and.resolveTo(result());
    wailsSpy.openDirectoryDialog.and.resolveTo('/home/tester/Photos');
    wailsSpy.addMCPRoot.and.callFake((path: string) =>
      Promise.resolve(
        result({
          config: {
            ...result().config,
            allowedRoots: [...(result().config.allowedRoots ?? []), path],
          },
        }),
      ),
    );
    wailsSpy.removeMCPRoot.and.resolveTo(
      result({ config: { ...result().config, allowedRoots: [] } }),
    );
    wailsSpy.allowMCPTool.and.resolveTo(result());
    wailsSpy.denyMCPTool.and.resolveTo(result());
    wailsSpy.resetMCPGrants.and.resolveTo(result());

    await TestBed.configureTestingModule({
      imports: [SettingsMCP],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(SettingsMCP);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
  });

  function text(): string {
    return (fixture.nativeElement as HTMLElement).textContent ?? '';
  }

  function buttonsByText(label: string): HTMLButtonElement[] {
    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];

    return buttons.filter((button) => button.textContent?.trim() === label);
  }

  function buttonByText(label: string, index = 0): HTMLButtonElement {
    return buttonsByText(label)[index];
  }

  it('renders the config path, folders, grants, defaults and command', () => {
    expect(text()).toContain('/home/tester/.config/fileforge/mcp.json');
    expect(text()).toContain('/home/tester/Exports');
    expect(text()).toContain('tool.pdf.merge');
    expect(text()).toContain('tool.files.');
    expect(text()).toContain('tool.video.');
    expect(text()).toContain('fileforge-cli mcp serve');
  });

  it('adds and removes an allowed folder through the folder picker', async () => {
    buttonByText('Add folder').click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(wailsSpy.openDirectoryDialog).toHaveBeenCalled();
    expect(wailsSpy.addMCPRoot).toHaveBeenCalledOnceWith('/home/tester/Photos');
    expect(text()).toContain('/home/tester/Photos');

    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove /home/tester/Photos from the allowed folders"]',
    ) as HTMLButtonElement;
    remove.click();
    await fixture.whenStable();

    expect(wailsSpy.removeMCPRoot).toHaveBeenCalledOnceWith('/home/tester/Photos');
  });

  it('adds and removes an allow entry', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-allow-input',
    ) as HTMLInputElement;
    input.value = 'tool.pdf.split';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    buttonByText('Add', 0).click();
    await fixture.whenStable();

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledOnceWith('tool.pdf.split');

    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove tool.pdf.merge from the Allow list"]',
    ) as HTMLButtonElement;
    remove.click();
    await fixture.whenStable();

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledOnceWith('tool.pdf.merge');
  });

  it('adds and removes a deny entry', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-deny-input',
    ) as HTMLInputElement;
    input.value = 'tool.pdf.merge';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    buttonByText('Add', 1).click();
    await fixture.whenStable();

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledOnceWith('tool.pdf.merge');

    wailsSpy.allowMCPTool.calls.reset();
    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove tool.files. from the Deny list"]',
    ) as HTMLButtonElement;
    remove.click();
    await fixture.whenStable();

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledOnceWith('tool.files.');
  });

  it('asks for confirmation before resetting the grants', async () => {
    buttonByText('Reset to defaults').click();
    fixture.detectChanges();

    const dialog = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="dialog"]',
    );
    expect(dialog?.textContent).toContain('Reset tool grants');
    expect(wailsSpy.resetMCPGrants).not.toHaveBeenCalled();

    component.cancelResetConfirm();
    fixture.detectChanges();
    expect(wailsSpy.resetMCPGrants).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();

    buttonByText('Reset to defaults').click();
    fixture.detectChanges();
    buttonByText('Reset grants').click();
    await fixture.whenStable();

    expect(wailsSpy.resetMCPGrants).toHaveBeenCalled();
  });

  it('shows the restart note with the exact serve command', () => {
    expect(text()).toContain('Restart the MCP client');
    expect(text()).toContain('There is no daemon');
    expect(text()).toContain('fileforge-cli mcp serve');
  });

  it('renders a localized error when the configuration cannot be read', async () => {
    wailsSpy.getMCPConfig.and.resolveTo(
      result({
        success: false,
        message: 'The MCP configuration could not be read: permission denied',
        code: 'EXEC_IO_TRANSIENT',
        detailCode: 'MCP_CONFIG_IO_ERROR',
      }),
    );

    await component.refresh();
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain(
      'The MCP configuration could not be read or saved.',
    );
    expect(alert?.textContent).toContain('permission denied');
  });

  it('shows a typed error when an entry is invalid', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-allow-input',
    ) as HTMLInputElement;
    input.value = 'not-a-tool';
    input.dispatchEvent(new Event('input'));
    wailsSpy.allowMCPTool.and.resolveTo(
      result({
        success: false,
        message: 'tool grant "not-a-tool" must start with "tool."',
        code: 'VALIDATION_INVALID_INPUT',
        detailCode: 'MCP_GRANT_INVALID',
      }),
    );

    buttonByText('Add').click();
    await fixture.whenStable();
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('The tool grant is not valid.');
    expect(input.value).toBe('not-a-tool');
  });
});
