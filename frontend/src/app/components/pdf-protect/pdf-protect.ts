import { Component, computed, signal } from '@angular/core';
import {
  FolderOpen,
  LucideAngularModule,
  ShieldCheck,
  TriangleAlert,
  X,
} from 'lucide-angular';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard } from '../tool-flow/result-card';
import {
  PdfPageOpsToolPage,
  pdfPageOpsDeps,
} from '../pdf-page-ops/pdf-page-ops-tool-page';
import { PDF_PROTECT_COPY } from './pdf-protect-copy';

const PDF_PROTECT_TOOL_ID = 'tool.pdf.protect';

export type ProtectMode = 'encrypt' | 'decrypt' | 'permissions';
export type ProtectEncryption = 'aes-128' | 'aes-256';
export type ProtectPermission =
  | 'print'
  | 'copy'
  | 'modify'
  | 'annotate';

export const PROTECT_ENCRYPTIONS: readonly ProtectEncryption[] = [
  'aes-256',
  'aes-128',
];

export const PROTECT_PERMISSIONS: readonly ProtectPermission[] = [
  'print',
  'copy',
  'modify',
  'annotate',
];

/**
 * PDF encryption, decryption and permissions. Passwords live in signals only:
 * the page opts out of remembered options and the last-request snapshot, and it
 * clears every password field once the run reaches a terminal state.
 */
@Component({
  selector: 'app-pdf-protect',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './pdf-protect.html',
  styleUrls: ['./pdf-protect.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfProtect extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly mode = signal<ProtectMode>('encrypt');
  readonly encryption = signal<ProtectEncryption>('aes-256');
  readonly userPassword = signal('');
  readonly confirmPassword = signal('');
  readonly ownerPassword = signal('');
  readonly permissions = signal<Record<ProtectPermission, boolean>>({
    print: true,
    copy: false,
    modify: false,
    annotate: false,
  });

  readonly encryptEncryptions = PROTECT_ENCRYPTIONS;
  readonly protectPermissions = PROTECT_PERMISSIONS;

  readonly passwordsMatch = computed(
    () => this.userPassword() === this.confirmPassword(),
  );

  readonly confirmVisible = computed(() => this.mode() === 'encrypt');

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_PROTECT_TOOL_ID,
      route: '/pdf-protect',
      copy: PDF_PROTECT_COPY,
      verbPast: 'protected',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
      rememberOptions: false,
    });
  }

  modeLabel(mode: ProtectMode): string {
    return this.i18n.t(`pdfProtect.mode.${mode}`);
  }

  modeHelp(mode: ProtectMode): string {
    return this.i18n.t(`pdfProtect.mode.${mode}.help`);
  }

  encryptionLabel(encryption: ProtectEncryption): string {
    return this.i18n.t(
      encryption === 'aes-128'
        ? 'pdfProtect.encryption.aes128'
        : 'pdfProtect.encryption.aes256',
    );
  }

  selectMode(mode: ProtectMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  selectEncryption(encryption: ProtectEncryption): void {
    if (this.encryption() === encryption) {
      return;
    }
    this.encryption.set(encryption);
    this.refreshPlanForOptions();
  }

  permissionLabel(permission: ProtectPermission): string {
    return this.i18n.t(`pdfProtect.permissions.${permission}`);
  }

  isPermissionChecked(permission: ProtectPermission): boolean {
    return this.permissions()[permission];
  }

  onPermissionToggle(permission: ProtectPermission, event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.permissions.set({ ...this.permissions(), [permission]: checked });
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onUserPassword(event: Event): void {
    this.userPassword.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    if (this.mode() !== 'encrypt') {
      this.refreshPlanForOptions();
    }
  }

  onConfirmPassword(event: Event): void {
    this.confirmPassword.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
  }

  onOwnerPassword(event: Event): void {
    this.ownerPassword.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    if (this.mode() === 'permissions') {
      this.refreshPlanForOptions();
    }
  }

  passwordAutocomplete(): string {
    return this.mode() === 'encrypt' ? 'new-password' : 'current-password';
  }

  override async run(): Promise<void> {
    await super.run();
    // The request already copied the values; nothing keeps them in the page.
    this.userPassword.set('');
    this.confirmPassword.set('');
    this.ownerPassword.set('');
  }

  override outputBadge(): string {
    return this.i18n.t(`pdfProtect.badge.${this.mode()}`);
  }

  protected override toolBlocked(): boolean {
    switch (this.mode()) {
      case 'encrypt':
        return (
          this.userPassword().length === 0 ||
          this.userPassword() !== this.confirmPassword()
        );
      case 'decrypt':
        return this.userPassword().length === 0;
      case 'permissions':
        return this.ownerPassword().length === 0;
    }
  }

  protected override extraHelper(): string {
    if (
      this.mode() === 'encrypt' &&
      this.userPassword().length > 0 &&
      this.userPassword() !== this.confirmPassword()
    ) {
      return this.i18n.t('pdfProtect.password.confirmMismatch');
    }
    if (this.mode() === 'encrypt' && this.userPassword().length === 0) {
      return this.i18n.t('pdfProtect.password.required');
    }
    if (this.mode() === 'permissions' && this.ownerPassword().length === 0) {
      return this.i18n.t('pdfProtect.password.ownerRequired');
    }

    return '';
  }

  protected defaultOptions(): Record<string, unknown> {
    return {};
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return stored;
  }

  protected applyOptions(_options: Record<string, unknown>): void {
    // Passwords are never restored; this page remembers nothing.
    this.userPassword.set('');
    this.confirmPassword.set('');
    this.ownerPassword.set('');
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    if (this.mode() === 'decrypt') {
      return {
        mode: 'decrypt',
        userPassword: this.userPassword(),
      };
    }

    const options: Record<string, unknown> = {
      mode: this.mode(),
      encryption: this.encryption(),
      permissions: { ...this.permissions() },
    };
    if (this.mode() === 'encrypt') {
      options['userPassword'] = this.userPassword();
      if (this.ownerPassword().length > 0) {
        options['ownerPassword'] = this.ownerPassword();
      }
    } else {
      options['ownerPassword'] = this.ownerPassword();
      if (this.userPassword().length > 0) {
        options['userPassword'] = this.userPassword();
      }
    }

    return options;
  }
}
