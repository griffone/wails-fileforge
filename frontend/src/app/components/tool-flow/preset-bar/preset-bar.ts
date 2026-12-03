import {
  Component,
  EventEmitter,
  Input,
  OnInit,
  Output,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  Download,
  LucideAngularModule,
  Save,
  Trash2,
  Upload,
  Wand2,
} from 'lucide-angular';

import { I18nService } from '../../../services/i18n.service';
import {
  ImportPresetsResponse,
  PresetResponse,
  ToolPreset,
  Wails,
} from '../../../services/wails';
import { NON_REMEMBERED_TOOL_IDS } from '../../../utils/tool-options';

/** Option keys that must never be written to a preset, mirrored from Go. */
const PASSWORD_OPTION_KEYS: ReadonlySet<string> = new Set([
  'password',
  'userPassword',
  'ownerPassword',
]);

/** Export default filename; the backend only reads the text, not the path. */
const EXPORT_FILENAME = 'fileforge-presets.ffpreset.json';

type NameMode = 'idle' | 'save' | 'rename';

/**
 * Named option presets for one tool page.
 *
 * The page owns its form state: it passes the tool's current option values in
 * `currentOptions` and receives the validated values of an applied preset in
 * `apply`. Applying only re-plans; it never submits a job.
 *
 * Password safety is enforced on both sides of the bridge: this component
 * hides saving for a non-remembered tool or a password-shaped key, and the Go
 * store rejects either case even if a caller bypasses the UI.
 */
@Component({
  selector: 'app-preset-bar',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './preset-bar.html',
  styleUrl: './preset-bar.css',
})
export class PresetBarComponent implements OnInit {
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  /** Tool whose presets are listed. */
  @Input({ required: true }) toolId = '';
  /** Current option values the page would send to the planner. */
  @Input({ required: true }) currentOptions: Record<string, unknown> = {};
  /** True while a job is running; applying or saving does not disturb it. */
  @Input() busy = false;

  /** Emits the validated options of the applied preset. */
  @Output() apply = new EventEmitter<Record<string, unknown>>();

  readonly saveIcon = Save;
  readonly applyIcon = Wand2;
  readonly deleteIcon = Trash2;
  readonly exportIcon = Download;
  readonly importIcon = Upload;

  readonly presets = signal<ToolPreset[]>([]);
  readonly selectedId = signal<string>('');
  readonly loading = signal(false);
  readonly saving = signal(false);
  readonly nameMode = signal<NameMode>('idle');
  readonly nameDraft = signal('');
  readonly deleteArmed = signal(false);
  readonly importOverwrite = signal(false);
  readonly importSummary = signal<ImportPresetsResponse | null>(null);
  readonly message = signal<{ tone: 'status' | 'error'; text: string } | null>(
    null,
  );

  /** Saving is refused for a tool that handles a password. */
  readonly toolBlocked = computed(
    () => this.toolId.length > 0 && NON_REMEMBERED_TOOL_IDS.has(this.toolId),
  );

  /** A password-shaped key in the current values also blocks saving. */
  readonly passwordKeyPresent = computed(() => {
    const options = this.currentOptions ?? {};
    return Object.keys(options).some((key) => PASSWORD_OPTION_KEYS.has(key));
  });

  readonly saveBlocked = computed(
    () => this.toolBlocked() || this.passwordKeyPresent(),
  );

  readonly selectedPreset = computed<ToolPreset | null>(
    () => this.presets().find((preset) => preset.id === this.selectedId()) ?? null,
  );

  readonly canApply = computed(
    () => this.selectedPreset() !== null && !this.loading(),
  );

  ngOnInit(): void {
    void this.refresh();
  }

  /** Reloads the tool's presets and keeps a valid selection when possible. */
  async refresh(): Promise<void> {
    this.loading.set(true);
    const response = await this.wailsService.listPresets(this.toolId);
    this.loading.set(false);

    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.presets.set(response.presets);
    const selected = this.selectedId();
    if (selected && !response.presets.some((preset) => preset.id === selected)) {
      this.selectedId.set('');
    }
  }

  onSelect(event: Event): void {
    this.selectedId.set((event.target as HTMLSelectElement | null)?.value ?? '');
    this.deleteArmed.set(false);
    this.message.set(null);
  }

  onNameInput(event: Event): void {
    this.nameDraft.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  beginSave(): void {
    if (this.saveBlocked()) {
      return;
    }
    this.nameMode.set('save');
    this.nameDraft.set('');
    this.deleteArmed.set(false);
    this.message.set(null);
  }

  beginRename(): void {
    const preset = this.selectedPreset();
    if (!preset) {
      return;
    }
    this.nameMode.set('rename');
    this.nameDraft.set(preset.name);
    this.deleteArmed.set(false);
    this.message.set(null);
  }

  cancelName(): void {
    this.nameMode.set('idle');
    this.nameDraft.set('');
  }

  /** Saves the current options under the drafted name, or renames in place. */
  async submitName(): Promise<void> {
    const name = this.nameDraft().trim();
    if (!name || this.saving()) {
      return;
    }

    const mode = this.nameMode();
    this.saving.set(true);
    const response =
      mode === 'rename' && this.selectedPreset()
        ? await this.wailsService.renamePreset(this.selectedId(), name)
        : await this.wailsService.savePreset({
            toolId: this.toolId,
            name,
            options: this.currentOptions,
          });
    this.saving.set(false);

    this.finishNameAction(mode, response, name);
  }

  private finishNameAction(
    mode: NameMode,
    response: PresetResponse,
    name: string,
  ): void {
    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.nameMode.set('idle');
    this.nameDraft.set('');
    if (response.preset) {
      this.selectedId.set(response.preset.id);
    }
    this.message.set({
      tone: 'status',
      text:
        mode === 'rename'
          ? this.i18n.t('presetBar.renamed', { name })
          : this.i18n.t('presetBar.saved', { name }),
    });
    void this.refresh();
  }

  /** Applies the selected preset; the page updates its form and re-plans. */
  async applySelected(): Promise<void> {
    const preset = this.selectedPreset();
    if (!preset || this.loading()) {
      return;
    }

    const response = await this.wailsService.applyPreset(
      this.toolId,
      preset.id,
    );
    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.apply.emit(response.options);
    this.message.set({
      tone: 'status',
      text: this.i18n.t('presetBar.applied', { name: preset.name }),
    });
  }

  armDelete(): void {
    if (!this.selectedPreset()) {
      return;
    }
    this.deleteArmed.set(true);
    this.message.set(null);
  }

  cancelDelete(): void {
    this.deleteArmed.set(false);
  }

  async confirmDelete(): Promise<void> {
    const preset = this.selectedPreset();
    if (!preset || this.saving()) {
      return;
    }

    this.saving.set(true);
    const response = await this.wailsService.deletePreset(preset.id);
    this.saving.set(false);
    this.deleteArmed.set(false);

    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.selectedId.set('');
    this.message.set({
      tone: 'status',
      text: this.i18n.t('presetBar.deleted', { name: preset.name }),
    });
    void this.refresh();
  }

  /** Exports this tool's presets through the native save dialog. */
  async exportPresets(): Promise<void> {
    if (this.presets().length === 0) {
      this.message.set({
        tone: 'error',
        text: this.i18n.t('presetBar.exportEmpty'),
      });
      return;
    }

    const path = await this.wailsService.saveFileDialog(EXPORT_FILENAME);
    if (!path) {
      return;
    }

    const response = await this.wailsService.exportPresets(path, this.toolId);
    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.message.set({
      tone: 'status',
      text: this.i18n.t('presetBar.exported', { count: response.exported }),
    });
  }

  /** Imports a shared preset file through the native open dialog. */
  async importPresets(): Promise<void> {
    const path = await this.wailsService.openImportFileDialog();
    if (!path) {
      return;
    }

    const response = await this.wailsService.importPresets(
      path,
      this.importOverwrite(),
    );
    this.importSummary.set(response);

    if (!response.success) {
      this.message.set({ tone: 'error', text: response.message });
      return;
    }

    this.message.set(null);
    await this.refresh();
  }

  setImportOverwrite(event: Event): void {
    const target = event.target;
    if (target instanceof HTMLInputElement) {
      this.importOverwrite.set(target.checked);
    }
  }

  /** Cancels an inline name or confirmation row with Escape. */
  onEscape(event: Event): void {
    if (this.nameMode() !== 'idle') {
      event.preventDefault();
      this.cancelName();
      return;
    }
    if (this.deleteArmed()) {
      event.preventDefault();
      this.cancelDelete();
    }
  }
}
