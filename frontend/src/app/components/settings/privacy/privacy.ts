import {
  Component,
  ElementRef,
  OnInit,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { LucideAngularModule, ShieldCheck, TriangleAlert } from 'lucide-angular';

import type { TranslationKey } from '../../../i18n';
import { I18nService } from '../../../services/i18n.service';
import { PrivacyEntry, PrivacyState, Wails } from '../../../services/wails';

const PURPOSE_KEYS: Readonly<Record<string, TranslationKey>> = {
  update: 'settings.privacy.purpose.update',
  'tool-download': 'settings.privacy.purpose.toolDownload',
  'remote-image': 'settings.privacy.purpose.remoteImage',
  'web-download': 'settings.privacy.purpose.webDownload',
  'web-probe': 'settings.privacy.purpose.webProbe',
};

/**
 * Settings → Privacy: the Offline mode toggle, the local egress log and the
 * honest limits of both. It never renders a URL; the backend only sends the
 * host.
 */
@Component({
  selector: 'app-settings-privacy',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './privacy.html',
  styleUrl: './privacy.css',
})
export class SettingsPrivacy implements OnInit {
  private readonly wails = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly offlineToggle =
    viewChild<ElementRef<HTMLInputElement>>('offlineToggle');
  private readonly confirmButton =
    viewChild<ElementRef<HTMLButtonElement>>('confirmOfflineButton');

  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;

  readonly state = signal<PrivacyState | null>(null);
  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly confirmOpen = signal(false);
  readonly actionMessage = signal('');

  readonly offline = computed(() => this.state()?.offline === true);
  readonly entries = computed<PrivacyEntry[]>(() => this.state()?.entries ?? []);
  readonly queuedDownloads = computed(
    () => this.state()?.queuedDownloads ?? 0,
  );
  readonly retentionDays = computed(
    () => this.state()?.retentionDays ?? 90,
  );

  ngOnInit(): void {
    void this.refresh();
  }

  async refresh(): Promise<void> {
    this.loading.set(true);
    try {
      this.state.set(await this.wails.getPrivacyState());
    } catch {
      this.state.set(null);
    }
    this.loading.set(false);
  }

  onOfflineChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (input.checked && this.queuedDownloads() > 0) {
      this.confirmOpen.set(true);
      queueMicrotask(() => this.confirmButton()?.nativeElement.focus());
      return;
    }

    void this.applyOffline(input.checked);
  }

  cancelConfirm(): void {
    this.confirmOpen.set(false);
    this.syncToggle();
  }

  async confirmOffline(): Promise<void> {
    this.confirmOpen.set(false);
    await this.applyOffline(true);
  }

  async clearLog(): Promise<void> {
    this.actionMessage.set('');
    try {
      this.state.set(await this.wails.clearEgressLog());
    } catch {
      this.actionMessage.set(this.i18n.t('settings.privacy.error.clear'));
    }
  }

  purposeLabel(purpose: string): string {
    const key = PURPOSE_KEYS[purpose];
    return key ? this.i18n.t(key) : this.i18n.t('settings.privacy.purpose.other');
  }

  sourceLabel(source: string): string {
    return source === 'child-process'
      ? this.i18n.t('settings.privacy.source.child')
      : this.i18n.t('settings.privacy.source.go');
  }

  formatDate(at: number): string {
    if (!Number.isFinite(at) || at <= 0) {
      return '';
    }

    return new Intl.DateTimeFormat(this.i18n.locale(), {
      dateStyle: 'medium',
      timeStyle: 'short',
    }).format(new Date(at));
  }

  private async applyOffline(enabled: boolean): Promise<void> {
    this.saving.set(true);
    this.actionMessage.set('');
    try {
      this.state.set(await this.wails.setOffline(enabled));
    } catch {
      this.actionMessage.set(this.i18n.t('settings.privacy.error.toggle'));
    }
    this.saving.set(false);
    this.syncToggle();
  }

  private syncToggle(): void {
    const input = this.offlineToggle()?.nativeElement;
    if (input) {
      input.checked = this.offline();
    }
  }
}
