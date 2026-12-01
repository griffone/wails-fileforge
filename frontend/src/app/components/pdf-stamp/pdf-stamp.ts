import { Component, computed, inject, signal } from '@angular/core';
import {
  FolderOpen,
  ImagePlus,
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
import { I18nService } from '../../services/i18n.service';
import { Wails } from '../../services/wails';
import { fileName } from '../../utils/format';
import { PdfPageOpsToolPage, pdfPageOpsDeps } from '../pdf-page-ops/pdf-page-ops-tool-page';
import { validatePageSelection } from '../pdf-page-ops/pdf-page-ops-validation';
import { PDF_STAMP_COPY } from './pdf-stamp-copy';

const PDF_STAMP_TOOL_ID = 'tool.pdf.stamp';

export type StampMode = 'pageNumbers' | 'bates' | 'watermark' | 'imageStamp';
export type StampAnchor =
  | 'tl'
  | 'tc'
  | 'tr'
  | 'l'
  | 'c'
  | 'r'
  | 'bl'
  | 'bc'
  | 'br';
export type StampPlacement = 'watermark' | 'stamp';

export const STAMP_MODES: readonly StampMode[] = [
  'pageNumbers',
  'bates',
  'watermark',
  'imageStamp',
];

/** Row-major 3x3 anchor grid; the same nine anchors the backend accepts. */
export const STAMP_ANCHORS: readonly StampAnchor[] = [
  'tl',
  'tc',
  'tr',
  'l',
  'c',
  'r',
  'bl',
  'bc',
  'br',
];

const IMAGE_EXTENSIONS = /\.(png|jpe?g)$/i;

export type StampOptions = {
  mode: StampMode;
  pageSelection: string;
  anchor: StampAnchor;
  fontSize: number;
  color: string;
  opacity: number;
  margin: number;
  textFormat: string;
  startNumber: number;
  prefix: string;
  suffix: string;
  separator: string;
  padding: number;
  text: string;
  imagePath: string;
  rotation: number;
  diagonal: boolean;
  repeat: boolean;
  placement: StampPlacement;
  x: number;
  y: number;
  scale: number;
};

export function defaultStampOptions(): StampOptions {
  return {
    mode: 'pageNumbers',
    pageSelection: '',
    anchor: 'bc',
    fontSize: 10,
    color: '#000000',
    opacity: 1,
    margin: 24,
    textFormat: '%p',
    startNumber: 1,
    prefix: '',
    suffix: '',
    separator: '-',
    padding: 6,
    text: 'CONFIDENTIAL',
    imagePath: '',
    rotation: 45,
    diagonal: false,
    repeat: false,
    placement: 'stamp',
    x: 0.5,
    y: 0.5,
    scale: 0.25,
  };
}

function isMode(value: unknown): value is StampMode {
  return STAMP_MODES.includes(value as StampMode);
}

function isAnchor(value: unknown): value is StampAnchor {
  return STAMP_ANCHORS.includes(value as StampAnchor);
}

function isPlacement(value: unknown): value is StampPlacement {
  return value === 'watermark' || value === 'stamp';
}

function boundedInt(value: unknown, min: number, max: number, fallback: number): number {
  if (typeof value !== 'number' || !Number.isInteger(value) || value < min || value > max) {
    return fallback;
  }

  return value;
}

function boundedFloat(value: unknown, min: number, max: number, fallback: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < min || value > max) {
    return fallback;
  }

  return value;
}

function stringValue(value: unknown, fallback: string): string {
  return typeof value === 'string' ? value : fallback;
}

function boolValue(value: unknown, fallback: boolean): boolean {
  return typeof value === 'boolean' ? value : fallback;
}

export function normalizeStampOptions(
  stored: Record<string, unknown>,
): Partial<StampOptions> {
  const result: Partial<StampOptions> = {};
  if (isMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (typeof stored['pageSelection'] === 'string') {
    result.pageSelection = stored['pageSelection'];
  }
  if (isAnchor(stored['anchor'])) {
    result.anchor = stored['anchor'];
  }
  if (typeof stored['fontSize'] === 'number') {
    result.fontSize = boundedInt(stored['fontSize'], 4, 144, 10);
  }
  if (typeof stored['color'] === 'string' && /^#[0-9a-f]{6}$/i.test(stored['color'])) {
    result.color = stored['color'];
  }
  if (typeof stored['opacity'] === 'number') {
    result.opacity = boundedFloat(stored['opacity'], 0, 1, 1);
  }
  if (typeof stored['margin'] === 'number') {
    result.margin = boundedFloat(stored['margin'], 0, 144, 24);
  }
  if (typeof stored['textFormat'] === 'string') {
    result.textFormat = stored['textFormat'];
  }
  if (typeof stored['startNumber'] === 'number') {
    result.startNumber = boundedInt(stored['startNumber'], 1, 1_000_000_000, 1);
  }
  if (typeof stored['prefix'] === 'string') {
    result.prefix = stored['prefix'];
  }
  if (typeof stored['suffix'] === 'string') {
    result.suffix = stored['suffix'];
  }
  if (typeof stored['separator'] === 'string') {
    result.separator = stored['separator'];
  }
  if (typeof stored['padding'] === 'number') {
    result.padding = boundedInt(stored['padding'], 1, 12, 6);
  }
  if (typeof stored['text'] === 'string') {
    result.text = stored['text'];
  }
  if (typeof stored['imagePath'] === 'string') {
    result.imagePath = stored['imagePath'];
  }
  if (typeof stored['rotation'] === 'number') {
    result.rotation = boundedFloat(stored['rotation'], -180, 180, 45);
  }
  if (typeof stored['x'] === 'number') {
    result.x = boundedFloat(stored['x'], 0, 1, 0.5);
  }
  if (typeof stored['y'] === 'number') {
    result.y = boundedFloat(stored['y'], 0, 1, 0.5);
  }
  if (typeof stored['scale'] === 'number') {
    result.scale = boundedFloat(stored['scale'], 0.01, 1, 0.25);
  }
  if (isPlacement(stored['placement'])) {
    result.placement = stored['placement'];
  }
  result.diagonal = boolValue(stored['diagonal'], false);
  result.repeat = boolValue(stored['repeat'], false);
  result.imagePath = stringValue(stored['imagePath'], '');

  return result;
}

/**
 * Page numbers, Bates numbering, watermarks and image stamps. All four modes
 * share the intake, plan, run and verification pipeline of the other PDF page
 * operations; only the option form and the live example differ.
 */
@Component({
  selector: 'app-pdf-stamp',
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
  templateUrl: './pdf-stamp.html',
  styleUrls: ['./pdf-stamp.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfStamp extends PdfPageOpsToolPage {
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly imageIcon = ImagePlus;

  readonly modes = STAMP_MODES;
  readonly anchors = STAMP_ANCHORS;

  readonly mode = signal<StampMode>('pageNumbers');
  readonly pageSelection = signal('');
  readonly anchor = signal<StampAnchor>('bc');
  readonly fontSize = signal(10);
  readonly color = signal('#000000');
  readonly opacity = signal(1);
  readonly margin = signal(24);
  readonly textFormat = signal('%p');
  readonly startNumber = signal(1);
  readonly prefix = signal('');
  readonly suffix = signal('');
  readonly separator = signal('-');
  readonly padding = signal(6);
  readonly text = signal('CONFIDENTIAL');
  readonly imagePath = signal('');
  readonly rotation = signal(45);
  readonly diagonal = signal(false);
  readonly repeat = signal(false);
  readonly placement = signal<StampPlacement>('stamp');
  readonly x = signal(0.5);
  readonly y = signal(0.5);
  readonly scale = signal(0.25);

  private readonly fileDialog = inject(Wails);

  private readonly selection = computed(() =>
    validatePageSelection(this.pageSelection(), this.knownPageCounts()),
  );

  readonly pageError = computed(() =>
    this.pageSelectionMessage(this.selection()),
  );

  readonly imageError = computed(() => {
    const path = this.imagePath();
    if (this.mode() !== 'imageStamp' && path === '') {
      return '';
    }
    if (this.mode() === 'imageStamp' && path === '') {
      return this.i18n.t('pdfStamp.image.required');
    }
    if (!IMAGE_EXTENSIONS.test(path)) {
      return this.i18n.t('pdfStamp.image.invalid');
    }

    return '';
  });

  readonly textError = computed(() => {
    if (this.mode() !== 'watermark') {
      return '';
    }
    if (this.imagePath() !== '') {
      return '';
    }

    return this.text().trim() === '' ? this.i18n.t('pdfStamp.text.required') : '';
  });

  readonly formatError = computed(() => {
    if (this.mode() !== 'pageNumbers') {
      return '';
    }
    const format = this.textFormat().trim();
    if (format === '') {
      return this.i18n.t('pdfStamp.format.required');
    }
    const remainder = format.replace(/%p/g, '').replace(/%P/g, '');
    if (remainder.includes('%')) {
      return this.i18n.t('pdfStamp.format.unsupported');
    }

    return '';
  });

  readonly liveExample = computed(() => {
    switch (this.mode()) {
      case 'pageNumbers': {
        const total = this.knownPageCounts()[0] ?? 12;
        return this.interpolateFormat(this.textFormat(), this.startNumber(), total);
      }
      case 'bates': {
        const number = this.padNumber(this.startNumber(), this.padding());
        const head = this.prefix() ? `${this.prefix()}${this.separator()}` : '';
        const tail = this.suffix() ? `${this.separator()}${this.suffix()}` : '';
        return `${head}${number}${tail}`;
      }
      case 'watermark':
        if (this.imagePath() !== '') {
          return fileName(this.imagePath());
        }
        return this.text();
      case 'imageStamp':
        return this.imagePath() !== ''
          ? `${fileName(this.imagePath())} · ${Math.round(this.scale() * 100)}%`
          : this.i18n.t('pdfStamp.example.noImage');
    }
  });

  constructor() {
    super(pdfPageOpsDeps(), {
      toolId: PDF_STAMP_TOOL_ID,
      route: '/pdf-stamp',
      copy: PDF_STAMP_COPY,
      verbPast: 'stamped',
      toolLabel: 'PDF',
      optionsSchemaVersion: 1,
    });
  }

  modeLabel(mode: StampMode): string {
    return this.i18n.t(`pdfStamp.mode.${mode}.label`);
  }

  modeHint(mode: StampMode): string {
    return this.i18n.t(`pdfStamp.mode.${mode}.hint`);
  }

  selectMode(mode: StampMode): void {
    if (mode === this.mode()) {
      return;
    }

    this.mode.set(mode);
    this.applyModeDefaults(mode);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  private applyModeDefaults(mode: StampMode): void {
    switch (mode) {
      case 'pageNumbers':
        this.anchor.set('bc');
        this.fontSize.set(10);
        this.color.set('#000000');
        this.opacity.set(1);
        this.margin.set(24);
        this.placement.set('stamp');
        break;
      case 'bates':
        this.anchor.set('br');
        this.fontSize.set(10);
        this.color.set('#000000');
        this.opacity.set(1);
        this.margin.set(24);
        this.placement.set('stamp');
        break;
      case 'watermark':
        this.anchor.set('c');
        this.fontSize.set(36);
        this.color.set('#808080');
        this.opacity.set(0.2);
        this.rotation.set(45);
        this.placement.set('watermark');
        break;
      case 'imageStamp':
        this.opacity.set(1);
        this.placement.set('stamp');
        break;
    }
  }

  anchorLabel(anchor: StampAnchor): string {
    return this.i18n.t(`pdfStamp.anchor.${anchor}`);
  }

  selectAnchor(anchor: StampAnchor): void {
    if (anchor === this.anchor()) {
      return;
    }
    this.anchor.set(anchor);
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  placementLabel(placement: StampPlacement): string {
    return this.i18n.t(`pdfStamp.placement.${placement}`);
  }

  selectPlacement(placement: StampPlacement): void {
    if (placement === this.placement()) {
      return;
    }
    this.placement.set(placement);
    this.refreshPlanForOptions();
  }

  onPagesInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.pageSelection.set(value);
    this.actionMessage.set('');

    if (this.selection().issue) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }

  onTextFormatInput(event: Event): void {
    this.textFormat.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.onOptionInput();
  }

  onStartNumberInput(event: Event): void {
    this.startNumber.set(this.readInt(event, 1, 1_000_000_000, 1));
    this.onOptionInput();
  }

  onPaddingInput(event: Event): void {
    this.padding.set(this.readInt(event, 1, 12, 6));
    this.onOptionInput();
  }

  onFontSizeInput(event: Event): void {
    this.fontSize.set(this.readInt(event, 4, 144, 10));
    this.onOptionInput();
  }

  onMarginInput(event: Event): void {
    this.margin.set(this.readFloat(event, 0, 144, 24));
    this.onOptionInput();
  }

  onOpacityInput(event: Event): void {
    this.opacity.set(this.readFloat(event, 0, 1, 1));
    this.onOptionInput();
  }

  onRotationInput(event: Event): void {
    this.rotation.set(this.readFloat(event, -180, 180, 45));
    this.onOptionInput();
  }

  onColorInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    if (/^#[0-9a-f]{6}$/i.test(value)) {
      this.color.set(value);
      this.onOptionInput();
    }
  }

  onTextInput(event: Event): void {
    this.text.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.onOptionInput();
  }

  onPrefixInput(event: Event): void {
    this.prefix.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.onOptionInput();
  }

  onSuffixInput(event: Event): void {
    this.suffix.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.onOptionInput();
  }

  onSeparatorInput(event: Event): void {
    this.separator.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.onOptionInput();
  }

  onDiagonalToggle(event: Event): void {
    this.diagonal.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.onOptionInput();
  }

  onRepeatToggle(event: Event): void {
    this.repeat.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.onOptionInput();
  }

  onXInput(event: Event): void {
    this.x.set(this.readFloat(event, 0, 1, 0.5));
    this.onOptionInput();
  }

  onYInput(event: Event): void {
    this.y.set(this.readFloat(event, 0, 1, 0.5));
    this.onOptionInput();
  }

  onScaleInput(event: Event): void {
    this.scale.set(this.readFloat(event, 0.01, 1, 0.25));
    this.onOptionInput();
  }

  async chooseImage(): Promise<void> {
    const path = (await this.fileDialog.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.setImage(path);
  }

  setImage(path: string): void {
    this.actionMessage.set('');
    this.imagePath.set(path);
    if (!IMAGE_EXTENSIONS.test(path)) {
      this.clearPlanForOptions();
      return;
    }
    this.refreshPlanForOptions();
  }

  clearImage(): void {
    if (this.imagePath() === '') {
      return;
    }
    this.imagePath.set('');
    this.refreshPlanForOptions();
  }

  imageLabel(): string {
    return this.imagePath() === ''
      ? this.i18n.t('pdfStamp.image.none')
      : fileName(this.imagePath());
  }

  private onOptionInput(): void {
    this.actionMessage.set('');
    this.refreshPlanForOptions();
  }

  private readInt(event: Event, min: number, max: number, fallback: number): number {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return fallback;
    }

    return Math.min(max, Math.max(min, Math.trunc(value)));
  }

  private readFloat(event: Event, min: number, max: number, fallback: number): number {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (!Number.isFinite(value)) {
      return fallback;
    }

    return Math.min(max, Math.max(min, value));
  }

  private interpolateFormat(format: string, number: number, total: number): string {
    return format.replace(/%p/g, String(number)).replace(/%P/g, String(total));
  }

  private padNumber(value: number, padding: number): string {
    return String(value).padStart(padding, '0');
  }

  outputBadge(): string {
    const detail = this.pageSelection().trim() || this.i18n.t('pdfStamp.badge.allPages');
    return this.i18n.t('pdfPageOps.badge.summary', {
      value: this.modeLabel(this.mode()),
      detail,
    });
  }

  protected override toolBlocked(): boolean {
    return (
      this.selection().issue !== null ||
      this.imageError() !== '' ||
      this.textError() !== '' ||
      this.formatError() !== ''
    );
  }

  protected override extraHelper(): string {
    return this.pageError() || this.imageError() || this.textError() || this.formatError();
  }

  protected defaultOptions(): Record<string, unknown> {
    return { ...defaultStampOptions() };
  }

  protected normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<Record<string, unknown>> {
    return normalizeStampOptions(stored);
  }

  protected applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeStampOptions(options);
    this.mode.set(restored.mode ?? 'pageNumbers');
    this.pageSelection.set(restored.pageSelection ?? '');
    this.anchor.set(restored.anchor ?? 'bc');
    this.fontSize.set(restored.fontSize ?? 10);
    this.color.set(restored.color ?? '#000000');
    this.opacity.set(restored.opacity ?? 1);
    this.margin.set(restored.margin ?? 24);
    this.textFormat.set(restored.textFormat ?? '%p');
    this.startNumber.set(restored.startNumber ?? 1);
    this.prefix.set(restored.prefix ?? '');
    this.suffix.set(restored.suffix ?? '');
    this.separator.set(restored.separator ?? '-');
    this.padding.set(restored.padding ?? 6);
    this.text.set(restored.text ?? 'CONFIDENTIAL');
    this.imagePath.set(restored.imagePath ?? '');
    this.rotation.set(restored.rotation ?? 45);
    this.diagonal.set(restored.diagonal ?? false);
    this.repeat.set(restored.repeat ?? false);
    this.placement.set(restored.placement ?? 'stamp');
    this.x.set(restored.x ?? 0.5);
    this.y.set(restored.y ?? 0.5);
    this.scale.set(restored.scale ?? 0.25);
  }

  protected currentOptions(): Record<string, unknown> {
    return this.buildOptions();
  }

  protected buildOptions(): Record<string, unknown> {
    const shared: Record<string, unknown> = {
      mode: this.mode(),
      pageSelection: this.pageSelection().trim(),
      anchor: this.anchor(),
      fontSize: this.fontSize(),
      color: this.color(),
      opacity: this.opacity(),
      margin: this.margin(),
    };

    switch (this.mode()) {
      case 'pageNumbers':
        return {
          ...shared,
          textFormat: this.textFormat().trim(),
          startNumber: this.startNumber(),
        };
      case 'bates':
        return {
          ...shared,
          prefix: this.prefix(),
          suffix: this.suffix(),
          separator: this.separator(),
          padding: this.padding(),
          startNumber: this.startNumber(),
        };
      case 'watermark':
        return {
          ...shared,
          text: this.imagePath() === '' ? this.text() : '',
          imagePath: this.imagePath() || undefined,
          rotation: this.rotation(),
          diagonal: this.diagonal(),
          repeat: this.imagePath() === '' ? this.repeat() : false,
          placement: this.placement(),
        };
      case 'imageStamp':
        return {
          ...shared,
          imagePath: this.imagePath() || undefined,
          x: this.x(),
          y: this.y(),
          scale: this.scale(),
        };
    }
  }
}
