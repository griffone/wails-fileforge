import { Component, effect, signal } from '@angular/core';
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
import { PDF_FORMS_COPY } from './pdf-forms-copy';

const PDF_FORMS_TOOL_ID = 'tool.pdf.forms';

export type FormsMode = 'list' | 'fill' | 'lock';
export type FormFieldType =
  | 'text'
  | 'date'
  | 'checkbox'
  | 'radio'
  | 'combo'
  | 'list';

/** Mirrors engine.FormField in internal/pdf/engine/forms.go. */
export interface FormField {
  name: string;
  type: FormFieldType;
  value: unknown;
  options?: string[];
  required?: boolean;
  readOnly?: boolean;
  locked?: boolean;
  page?: number;
}

type PdfcpuForm = {
  textfield?: Array<{ id?: string; name?: string; value?: string }>;
  datefield?: Array<{ id?: string; name?: string; value?: string }>;
  checkbox?: Array<{ id?: string; name?: string; value?: boolean }>;
  radiobuttongroup?: Array<{ id?: string; name?: string; value?: string }>;
  combobox?: Array<{ id?: string; name?: string; value?: string }>;
  listbox?: Array<{ id?: string; name?: string; values?: string[] }>;
};

type PdfcpuFormDocument = {
  header?: Record<string, unknown>;
  forms?: PdfcpuForm[];
};

/**
 * PDF AcroForm fields: the page reads the field list from the list job's result
 * details (never re-reading the file), renders a type-appropriate input per
 * field, and fills or locks the document.
 */
@Component({
  selector: 'app-pdf-forms',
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
  templateUrl: './pdf-forms.html',
  styleUrls: ['./pdf-forms.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfForms extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly mode = signal<FormsMode>('list');
  readonly fields = signal<FormField[]>([]);
  readonly values = signal<Record<string, unknown>>({});
  readonly jsonText = signal('');
  readonly lockAfterFill = signal(false);

  private lastAdoptedJob = '';

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_FORMS_TOOL_ID,
      route: '/pdf-forms',
      copy: PDF_FORMS_COPY,
      verbPast: 'processed',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });

    effect(() => {
      const job = this.terminalJob();
      if (!job || job.jobId === this.lastAdoptedJob) {
        return;
      }
      if (this.mode() !== 'list') {
        return;
      }
      this.lastAdoptedJob = job.jobId;
      this.adoptFieldsFromJob(job);
    });
  }

  readonly fieldCountLabel = () =>
    this.i18n.t('pdfForms.fields.count', { count: this.fields().length });

  modeLabel(mode: FormsMode): string {
    return this.i18n.t(`pdfForms.mode.${mode}`);
  }

  modeHelp(mode: FormsMode): string {
    return this.i18n.t(`pdfForms.mode.${mode}.help`);
  }

  fieldTypeLabel(field: FormField): string {
    return this.i18n.t(`pdfForms.field.type.${field.type}`);
  }

  selectMode(mode: FormsMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  onLockToggle(event: Event): void {
    this.lockAfterFill.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.refreshPlanForOptions();
  }

  textValue(field: FormField): string {
    const value = this.values()[field.name];
    if (typeof value === 'string') {
      return value;
    }
    return typeof field.value === 'string' ? field.value : '';
  }

  boolValue(field: FormField): boolean {
    const value = this.values()[field.name];
    if (typeof value === 'boolean') {
      return value;
    }
    return field.value === true;
  }

  listValue(field: FormField): string[] {
    const value = this.values()[field.name];
    if (Array.isArray(value)) {
      return value.filter((entry): entry is string => typeof entry === 'string');
    }
    if (typeof value === 'string') {
      return [value];
    }
    return Array.isArray(field.value)
      ? (field.value as unknown[]).filter(
          (entry): entry is string => typeof entry === 'string',
        )
      : [];
  }

  setText(field: FormField, event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.writeValue(field.name, value);
  }

  setCheckbox(field: FormField, event: Event): void {
    this.writeValue(
      field.name,
      !!(event.target as HTMLInputElement | null)?.checked,
    );
  }

  setSelect(field: FormField, event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    this.writeValue(field.name, value);
  }

  setMultiSelect(field: FormField, event: Event): void {
    const select = event.target as HTMLSelectElement | null;
    const selected = select
      ? [...select.selectedOptions].map((option) => option.value)
      : [];
    this.writeValue(field.name, selected);
  }

  exportValues(): void {
    if (this.fields().length === 0) {
      this.actionMessage.set(this.i18n.t('pdfForms.json.noFields'));
      return;
    }

    const form: PdfcpuForm = {
      textfield: [],
      datefield: [],
      checkbox: [],
      radiobuttongroup: [],
      combobox: [],
      listbox: [],
    };
    for (const field of this.fields()) {
      switch (field.type) {
        case 'checkbox':
          form.checkbox?.push({
            name: field.name,
            id: field.name,
            value: this.boolValue(field),
          });
          break;
        case 'radio':
          form.radiobuttongroup?.push({
            name: field.name,
            id: field.name,
            value: this.textValue(field),
          });
          break;
        case 'combo':
          form.combobox?.push({
            name: field.name,
            id: field.name,
            value: this.textValue(field),
          });
          break;
        case 'list':
          form.listbox?.push({
            name: field.name,
            id: field.name,
            values: this.listValue(field),
          });
          break;
        case 'date':
          form.datefield?.push({
            name: field.name,
            id: field.name,
            value: this.textValue(field),
          });
          break;
        default:
          form.textfield?.push({
            name: field.name,
            id: field.name,
            value: this.textValue(field),
          });
      }
    }

    this.jsonText.set(
      JSON.stringify(
        { header: { source: 'fileforge' }, forms: [form] },
        null,
        2,
      ),
    );
    this.actionMessage.set(this.i18n.t('pdfForms.json.exported'));
  }

  importValues(): void {
    let parsed: PdfcpuFormDocument;
    try {
      parsed = JSON.parse(this.jsonText()) as PdfcpuFormDocument;
    } catch {
      this.actionMessage.set(this.i18n.t('pdfForms.json.invalid'));
      return;
    }

    const form = Array.isArray(parsed.forms) ? parsed.forms[0] : undefined;
    if (!form || typeof form !== 'object') {
      this.actionMessage.set(this.i18n.t('pdfForms.json.invalid'));
      return;
    }

    const imported: Record<string, unknown> = {};
    const add = (name: string | undefined, value: unknown): void => {
      if (typeof name === 'string' && name.trim() !== '') {
        imported[name.trim()] = value;
      }
    };

    for (const field of form.textfield ?? []) {
      add(field.name ?? field.id, field.value ?? '');
    }
    for (const field of form.datefield ?? []) {
      add(field.name ?? field.id, field.value ?? '');
    }
    for (const field of form.checkbox ?? []) {
      add(field.name ?? field.id, field.value === true);
    }
    for (const field of form.radiobuttongroup ?? []) {
      add(field.name ?? field.id, field.value ?? '');
    }
    for (const field of form.combobox ?? []) {
      add(field.name ?? field.id, field.value ?? '');
    }
    for (const field of form.listbox ?? []) {
      add(field.name ?? field.id, field.values ?? []);
    }

    const count = Object.keys(imported).length;
    if (count === 0) {
      this.actionMessage.set(this.i18n.t('pdfForms.json.invalid'));
      return;
    }

    this.values.set({ ...this.values(), ...imported });
    this.actionMessage.set(
      this.i18n.t('pdfForms.json.imported', { count }),
    );
    this.refreshPlanForOptions();
  }

  override outputBadge(): string {
    return this.modeLabel(this.mode());
  }

  override primaryLabel(): string {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t(this.copy.actionBusy);
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t(this.copy.actionIdle);
    }
    if (this.mode() === 'list') {
      return this.i18n.t('pdfForms.action.readFields');
    }

    return count === 1
      ? this.i18n.t(this.copy.actionOne)
      : this.i18n.t(this.copy.actionMany, { count });
  }

  protected override toolBlocked(): boolean {
    if (this.mode() !== 'fill') {
      return false;
    }
    if (this.fields().length === 0) {
      return true;
    }
    return Object.keys(this.values()).length === 0;
  }

  protected override extraHelper(): string {
    if (this.mode() === 'fill' && this.fields().length === 0) {
      return this.i18n.t('pdfForms.json.noFields');
    }
    if (this.mode() === 'fill' && Object.keys(this.values()).length === 0) {
      return this.i18n.t('pdfForms.fill.needValues');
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
    // Nothing is remembered: the field values belong to the document.
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    if (this.mode() === 'list') {
      return { mode: 'list' };
    }
    if (this.mode() === 'lock') {
      return { mode: 'lock' };
    }

    return {
      mode: 'fill',
      values: this.values(),
      lock: this.lockAfterFill(),
    };
  }

  private writeValue(name: string, value: unknown): void {
    this.values.set({ ...this.values(), [name]: value });
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  private adoptFieldsFromJob(job: {
    jobId: string;
    items?: Array<{
      success?: boolean;
      details?: Record<string, unknown> | null;
    }> | null;
  }): void {
    const item = (job.items ?? []).find(
      (entry) => entry.success && Array.isArray(entry.details?.['fields']),
    );
    const rawFields = item?.details?.['fields'];
    if (!Array.isArray(rawFields)) {
      this.fields.set([]);
      return;
    }

    const fields = rawFields
      .filter((entry): entry is Record<string, unknown> => !!entry && typeof entry === 'object')
      .map((entry) => this.toFormField(entry))
      .filter((entry): entry is FormField => entry !== null);

    this.fields.set(fields);
    this.values.set({});
  }

  private toFormField(entry: Record<string, unknown>): FormField | null {
    const name = typeof entry['name'] === 'string' ? entry['name'].trim() : '';
    if (!name) {
      return null;
    }
    const type = this.toFieldType(entry['type']);

    return {
      name,
      type,
      value: entry['value'],
      options: Array.isArray(entry['options'])
        ? (entry['options'] as unknown[]).filter(
            (option): option is string => typeof option === 'string',
          )
        : undefined,
      required: entry['required'] === true,
      readOnly: entry['readOnly'] === true,
      locked: entry['locked'] === true,
      page: typeof entry['page'] === 'number' ? entry['page'] : undefined,
    };
  }

  private toFieldType(value: unknown): FormFieldType {
    switch (value) {
      case 'checkbox':
      case 'radio':
      case 'combo':
      case 'list':
      case 'date':
        return value;
      default:
        return 'text';
    }
  }
}
