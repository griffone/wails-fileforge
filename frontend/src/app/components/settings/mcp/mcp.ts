import {
  Component,
  ElementRef,
  OnInit,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import {
  FolderOpen,
  LucideAngularModule,
  RotateCcw,
  TriangleAlert,
} from 'lucide-angular';

import { I18nService } from '../../../services/i18n.service';
import { MCPConfigResult, Wails } from '../../../services/wails';

type GrantKind = 'allow' | 'deny';

/**
 * Settings → Local MCP server. It edits mcp.json through the MCPService and
 * never starts a server: the panel always ends with the restart note and the
 * exact command the client must run.
 */
@Component({
  selector: 'app-settings-mcp',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './mcp.html',
  styleUrl: './mcp.css',
})
export class SettingsMCP implements OnInit {
  private readonly wails = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly confirmResetButton =
    viewChild<ElementRef<HTMLButtonElement>>('confirmResetButton');

  readonly folderIcon = FolderOpen;
  readonly alertIcon = TriangleAlert;
  readonly resetIcon = RotateCcw;

  readonly state = signal<MCPConfigResult | null>(null);
  readonly loading = signal(true);
  readonly busy = signal(false);
  readonly allowDraft = signal('');
  readonly denyDraft = signal('');
  readonly confirmResetOpen = signal(false);

  readonly config = computed(() => this.state()?.config ?? null);
  readonly allowedRoots = computed(
    () => this.state()?.config.allowedRoots ?? [],
  );
  readonly allow = computed(() => this.state()?.config.allow ?? []);
  readonly deny = computed(() => this.state()?.config.deny ?? []);
  readonly defaultAllow = computed(
    () => this.state()?.config.defaults.allow ?? [],
  );
  readonly defaultDeny = computed(
    () => this.state()?.config.defaults.deny ?? [],
  );

  /** Localized, actionable error for the banner; empty when the last call won. */
  readonly errorMessage = computed(() => {
    const result = this.state();
    if (!result || result.success) {
      return '';
    }

    return this.localizedError(result);
  });

  readonly errorDetail = computed(() => {
    const result = this.state();
    if (!result || result.success) {
      return '';
    }

    return result.message;
  });

  ngOnInit(): void {
    void this.refresh();
  }

  async refresh(): Promise<void> {
    this.loading.set(true);
    this.state.set(await this.wails.getMCPConfig());
    this.loading.set(false);
  }

  async addRoot(): Promise<void> {
    if (this.busy()) {
      return;
    }

    const folder = (await this.wails.openDirectoryDialog()).trim();
    if (!folder) {
      return;
    }

    await this.run(() => this.wails.addMCPRoot(folder));
  }

  async removeRoot(path: string): Promise<void> {
    if (this.busy()) {
      return;
    }

    await this.run(() => this.wails.removeMCPRoot(path));
  }

  onDraftInput(kind: GrantKind, event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    if (kind === 'allow') {
      this.allowDraft.set(value);
    } else {
      this.denyDraft.set(value);
    }
  }

  async addGrant(kind: GrantKind): Promise<void> {
    if (this.busy()) {
      return;
    }

    const entry = (kind === 'allow' ? this.allowDraft() : this.denyDraft())
      .trim();
    if (!entry) {
      return;
    }

    const result = await this.run(() =>
      kind === 'allow'
        ? this.wails.allowMCPTool(entry)
        : this.wails.denyMCPTool(entry),
    );
    if (result?.success) {
      if (kind === 'allow') {
        this.allowDraft.set('');
      } else {
        this.denyDraft.set('');
      }
    }
  }

  async removeGrant(kind: GrantKind, entry: string): Promise<void> {
    if (this.busy()) {
      return;
    }

    // Removing an allow entry records a deny and removing a deny entry records
    // an allow: the two lists are the only primitive the store exposes, and
    // the safe direction (deny) is what happens when an allow is removed.
    await this.run(() =>
      kind === 'allow'
        ? this.wails.denyMCPTool(entry)
        : this.wails.allowMCPTool(entry),
    );
  }

  openResetConfirm(): void {
    this.confirmResetOpen.set(true);
    queueMicrotask(() => this.confirmResetButton()?.nativeElement.focus());
  }

  cancelResetConfirm(): void {
    this.confirmResetOpen.set(false);
  }

  async confirmReset(): Promise<void> {
    this.confirmResetOpen.set(false);
    await this.run(() => this.wails.resetMCPGrants());
  }

  grantListLabel(kind: GrantKind): string {
    return this.i18n.t(
      kind === 'allow'
        ? 'settings.mcp.grants.listAria'
        : 'settings.mcp.grants.denyListAria',
    );
  }

  private async run(
    action: () => Promise<MCPConfigResult>,
  ): Promise<MCPConfigResult | null> {
    this.busy.set(true);
    try {
      const result = await action();
      this.state.set(result);

      return result;
    } finally {
      this.busy.set(false);
    }
  }

  private localizedError(result: MCPConfigResult): string {
    switch (result.detailCode) {
      case 'MCP_GRANT_INVALID':
        return this.i18n.t('settings.mcp.error.grant');
      case 'MCP_ROOT_INVALID':
        return this.i18n.t('settings.mcp.error.root');
      default:
        return this.i18n.t('settings.mcp.error.io');
    }
  }
}
