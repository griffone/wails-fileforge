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
import { FileQueue } from '../tool-flow/file-queue';
import { ResultCard } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { fileName } from '../../utils/format';
import type { TranslationKey } from '../../i18n';
import { AUDIO_TAGS_COPY } from '../audio/audio-copy';
import { AudioToolPage, audioToolPageDeps } from '../audio/audio-tool-page';

const AUDIO_TAGS_TOOL_ID = 'tool.audio.tags';

export const TAG_FIELD_KEYS = [
  'title',
  'artist',
  'album',
  'albumArtist',
  'track',
  'disc',
  'genre',
  'date',
  'comment',
  'composer',
] as const;

export type TagFieldKey = (typeof TAG_FIELD_KEYS)[number];

const TAG_FIELD_LABELS: Record<TagFieldKey, TranslationKey> = {
  title: 'audioTags.field.title',
  artist: 'audioTags.field.artist',
  album: 'audioTags.field.album',
  albumArtist: 'audioTags.field.albumArtist',
  track: 'audioTags.field.track',
  disc: 'audioTags.field.disc',
  genre: 'audioTags.field.genre',
  date: 'audioTags.field.date',
  comment: 'audioTags.field.comment',
  composer: 'audioTags.field.composer',
};

/** The containers the backend reads and writes. */
export const TAG_INPUT_EXTENSIONS: ReadonlySet<string> = new Set([
  'mp3',
  'm4a',
  'flac',
  'ogg',
  'opus',
]);

export const TAG_INPUT_ACCEPT = '.mp3,.m4a,.flac,.ogg,.opus,audio/*';

export type TagMode = 'read' | 'write';

export interface TagResultRow {
  path: string;
  name: string;
  title: string;
  artist: string;
  album: string;
  track: string;
  date: string;
  cover: boolean;
}

export interface TagSkippedRow {
  path: string;
  name: string;
}

function emptyFields(): Record<TagFieldKey, string> {
  return {
    title: '',
    artist: '',
    album: '',
    albumArtist: '',
    track: '',
    disc: '',
    genre: '',
    date: '',
    comment: '',
    composer: '',
  };
}

function detailText(
  details: Record<string, unknown> | null | undefined,
  key: string,
): string {
  const value = details?.[key];
  return typeof value === 'string' ? value : '';
}

function nonEmptyFields(
  fields: Record<TagFieldKey, string>,
): Record<string, string> {
  const values: Record<string, string> = {};
  for (const key of TAG_FIELD_KEYS) {
    const value = fields[key].trim();
    if (value) {
      values[key] = value;
    }
  }
  return values;
}

function normalizeImportedFields(raw: unknown): Record<string, string> | null {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return null;
  }
  const values: Record<string, string> = {};
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    if (!(TAG_FIELD_KEYS as readonly string[]).includes(key)) {
      continue;
    }
    if (typeof value === 'string' && value.trim()) {
      values[key] = value.trim();
    }
  }
  return values;
}

/**
 * Parses either `{ "file.mp3": { title: "..." } }` or an exported read sidecar
 * (`{ path, tags: {...} }`) into a per-file map keyed by base name.
 */
export function parseTagImport(
  parsed: unknown,
): Record<string, Record<string, string>> | null {
  if (Array.isArray(parsed)) {
    const entries: Record<string, Record<string, string>> = {};
    for (const item of parsed) {
      const entry = parseTagImport(item);
      if (!entry) {
        continue;
      }
      Object.assign(entries, entry);
    }
    return Object.keys(entries).length > 0 ? entries : null;
  }
  if (!parsed || typeof parsed !== 'object') {
    return null;
  }

  const record = parsed as Record<string, unknown>;
  if (typeof record['path'] === 'string' && record['tags']) {
    const fields = normalizeImportedFields(record['tags']);
    return fields && Object.keys(fields).length > 0
      ? { [fileName(record['path'])]: fields }
      : null;
  }

  const entries: Record<string, Record<string, string>> = {};
  for (const [name, value] of Object.entries(record)) {
    const fields = normalizeImportedFields(value);
    if (fields && Object.keys(fields).length > 0) {
      entries[fileName(name)] = fields;
    }
  }
  return Object.keys(entries).length > 0 ? entries : null;
}

/**
 * Tag reader and editor.
 *
 * Read mode writes a JSON sidecar and shows the values in a table. Write mode
 * applies one batch of fields to every queued file, or a per-file JSON import,
 * and never touches the input: the backend writes <stem>_tagged.<ext>.
 */
@Component({
  selector: 'app-audio-tags',
  standalone: true,
  imports: [
    LucideAngularModule,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    ResultCard,
    JobCard,
  ],
  templateUrl: './audio-tags.html',
  styleUrls: ['../audio/audio-tools.css', './audio-tags.css'],
})
export class AudioTags extends AudioToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly tagFields = TAG_FIELD_KEYS;

  readonly tagMode = signal<TagMode>('read');
  readonly fields = signal<Record<TagFieldKey, string>>(emptyFields());
  readonly importText = signal('');
  readonly importError = signal('');
  readonly imported = signal<Record<string, Record<string, string>> | null>(
    null,
  );

  readonly usingImport = computed(() => this.imported() !== null);
  readonly importedCount = computed(
    () => Object.keys(this.imported() ?? {}).length,
  );

  readonly readRows = computed<TagResultRow[]>(() => {
    if (this.tagMode() !== 'read') {
      return [];
    }
    const rows: TagResultRow[] = [];
    for (const item of this.terminalJob()?.items ?? []) {
      if (!item.success || !item.details) {
        continue;
      }
      rows.push({
        path: item.outputPath || item.inputPath,
        name: fileName(item.inputPath),
        title: detailText(item.details, 'title'),
        artist: detailText(item.details, 'artist'),
        album: detailText(item.details, 'album'),
        track: detailText(item.details, 'track'),
        date: detailText(item.details, 'date'),
        cover: item.details['coverArt'] === true,
      });
    }
    return rows;
  });

  readonly skippedRows = computed<TagSkippedRow[]>(() => {
    const rows: TagSkippedRow[] = [];
    for (const item of this.terminalJob()?.items ?? []) {
      if (item.details?.['changed'] !== false) {
        continue;
      }
      rows.push({ path: item.inputPath, name: fileName(item.inputPath) });
    }
    return rows;
  });

  readonly planSkipped = computed(() => {
    const value = this.plan()?.effectiveOptions?.['skipped'];
    return typeof value === 'number' && Number.isFinite(value) ? value : 0;
  });

  readonly planFileCount = computed(() => this.plan()?.outputs.length ?? 0);

  readonly hasBatchFields = computed(
    () => Object.keys(nonEmptyFields(this.fields())).length > 0,
  );

  constructor() {
    super(audioToolPageDeps(), {
      toolId: AUDIO_TAGS_TOOL_ID,
      route: '/audio-tags',
      copy: AUDIO_TAGS_COPY,
      verbPast: 'tagged',
      acceptAttribute: TAG_INPUT_ACCEPT,
      acceptedExtensions: TAG_INPUT_EXTENSIONS,
      optionsSchemaVersion: 1,
    });
  }

  outputBadge(): string {
    return this.tagMode() === 'write'
      ? this.i18n.t('audioTags.mode.write.title')
      : this.i18n.t('audioTags.mode.read.title');
  }

  fieldLabel(key: TagFieldKey): string {
    return this.i18n.t(TAG_FIELD_LABELS[key]);
  }

  fieldValue(key: TagFieldKey): string {
    return this.fields()[key];
  }

  modeLabel(mode: TagMode): string {
    return mode === 'write'
      ? this.i18n.t('audioTags.mode.write.title')
      : this.i18n.t('audioTags.mode.read.title');
  }

  modeHint(mode: TagMode): string {
    return mode === 'write'
      ? this.i18n.t('audioTags.mode.write.hint')
      : this.i18n.t('audioTags.mode.read.hint');
  }

  selectMode(mode: TagMode): void {
    if (mode === this.tagMode()) {
      return;
    }
    this.tagMode.set(mode);
    this.refreshPlanForOptions();
  }

  onFieldInput(key: TagFieldKey, event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.fields.update((current) => ({ ...current, [key]: value }));
    if (this.usingImport()) {
      this.imported.set(null);
    }
    this.refreshPlanForOptions();
  }

  onImportInput(event: Event): void {
    this.importText.set(
      (event.target as HTMLTextAreaElement | null)?.value ?? '',
    );
    this.importError.set('');
  }

  applyImport(): void {
    const text = this.importText().trim();
    if (!text) {
      this.imported.set(null);
      this.importError.set('');
      this.refreshPlanForOptions();
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(text);
    } catch {
      this.imported.set(null);
      this.importError.set(this.i18n.t('audioTags.import.error'));
      this.clearPlanForOptions();
      return;
    }
    const entries = parseTagImport(parsed);
    if (!entries) {
      this.imported.set(null);
      this.importError.set(this.i18n.t('audioTags.import.error'));
      this.clearPlanForOptions();
      return;
    }
    this.imported.set(entries);
    this.importError.set('');
    this.refreshPlanForOptions();
  }

  clearImport(): void {
    this.imported.set(null);
    this.importText.set('');
    this.importError.set('');
    this.refreshPlanForOptions();
  }

  exportCurrent(): void {
    const payload: Record<string, Record<string, string>> = {};
    if (this.usingImport()) {
      for (const [name, values] of Object.entries(this.imported() ?? {})) {
        payload[name] = values;
      }
    } else {
      const values = nonEmptyFields(this.fields());
      if (Object.keys(values).length > 0) {
        for (const path of this.selectedPaths()) {
          payload[fileName(path)] = values;
        }
      }
    }
    this.importText.set(JSON.stringify(payload, null, 2));
    this.importError.set('');
  }

  override primaryLabel(): string {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t(this.copy.actionBusy);
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t(this.copy.actionIdle);
    }
    if (this.tagMode() === 'write') {
      return count === 1
        ? this.i18n.t('audioTags.action.writeOne')
        : this.i18n.t('audioTags.action.writeMany', { count });
    }
    return count === 1
      ? this.i18n.t('audioTags.action.readOne')
      : this.i18n.t('audioTags.action.readMany', { count });
  }

  protected override extraHelper(): string {
    return this.tagMode() === 'write' &&
      !this.hasBatchFields() &&
      !this.usingImport()
      ? this.i18n.t('audioTags.helper.writeEmpty')
      : '';
  }

  protected override toolBlocked(): boolean {
    if (this.tagMode() === 'read') {
      return false;
    }
    return !this.hasBatchFields() && !this.usingImport();
  }

  protected buildOptions(): Record<string, unknown> {
    if (this.tagMode() === 'write') {
      return this.writeOptions();
    }
    return { mode: 'read' };
  }

  protected defaultOptions(): Record<string, unknown> {
    return { mode: 'read' };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return stored['mode'] === 'write' ? { mode: 'write' } : { mode: 'read' };
  }

  protected applyOptions(options: Record<string, unknown>): void {
    this.tagMode.set(options['mode'] === 'write' ? 'write' : 'read');
  }

  protected currentOptions(): Record<string, unknown> {
    return { mode: this.tagMode() };
  }

  private writeOptions(): Record<string, unknown> {
    if (this.usingImport()) {
      return { mode: 'write', perFile: this.imported() };
    }
    return { mode: 'write', fields: nonEmptyFields(this.fields()) };
  }
}
