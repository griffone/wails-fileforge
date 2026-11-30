import { Component, input, output } from '@angular/core';
import { LucideAngularModule, SlidersHorizontal } from 'lucide-angular';

import {
  FONT_FAMILIES,
  ORIENTATIONS,
  PAGE_SIZES,
  type DocumentSettings,
  type FontFamily,
  type Orientation,
  type PageSize,
  normalizeSettings,
} from './document-model';

const PAGE_LABELS: Record<PageSize, string> = {
  a4: 'A4 · 210 × 297 mm',
  letter: 'Letter · 8.5 × 11 in',
  legal: 'Legal · 8.5 × 14 in',
};

const FONT_LABELS: Record<FontFamily, string> = {
  sans: 'Sans · Archivo',
  serif: 'Serif · Instrument',
  mono: 'Mono · Plex',
};

/**
 * Page setup panel. Emits normalized settings on every change; the parent
 * applies them live to the paper and marks the document dirty.
 */
@Component({
  selector: 'app-document-page-setup',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './document-page-setup.html',
  styleUrl: './document-page-setup.css',
})
export class DocumentPageSetup {
  readonly settings = input.required<DocumentSettings>();
  readonly settingsChange = output<DocumentSettings>();

  readonly icon = SlidersHorizontal;
  readonly pageSizes = PAGE_SIZES;
  readonly orientations = ORIENTATIONS;
  readonly fontFamilies = FONT_FAMILIES;
  readonly pageLabel = (size: PageSize): string => PAGE_LABELS[size];
  readonly fontLabel = (family: FontFamily): string => FONT_LABELS[family];
  readonly marginFields = [
    { side: 'top', label: 'Top' },
    { side: 'right', label: 'Right' },
    { side: 'bottom', label: 'Bottom' },
    { side: 'left', label: 'Left' },
  ] as const;

  protected onPageSize(event: Event): void {
    const value = (event.target as HTMLSelectElement).value as PageSize;
    this.patch({ pageSize: value });
  }

  protected onOrientation(orientation: Orientation): void {
    this.patch({ orientation });
  }

  protected onMargin(side: keyof DocumentSettings['marginsMm'], event: Event): void {
    const value = readNumber(event, this.settings().marginsMm[side]);
    this.patch({
      marginsMm: { ...this.settings().marginsMm, [side]: value },
    });
  }

  protected onFontFamily(event: Event): void {
    const value = (event.target as HTMLSelectElement).value as FontFamily;
    this.patch({ fontFamily: value });
  }

  protected onFontSize(event: Event): void {
    this.patch({
      fontSizePt: readNumber(event, this.settings().fontSizePt),
    });
  }

  protected onLineHeight(event: Event): void {
    this.patch({
      lineHeight: readNumber(event, this.settings().lineHeight),
    });
  }

  protected onText(
    field: 'title' | 'headerText' | 'footerText',
    event: Event,
  ): void {
    this.patch({ [field]: (event.target as HTMLInputElement).value });
  }

  private patch(patch: Partial<DocumentSettings>): void {
    this.settingsChange.emit(
      normalizeSettings({ ...this.settings(), ...patch }),
    );
  }
}

function readNumber(event: Event, fallback: number): number {
  const input = event.target as HTMLInputElement;
  const value = input.valueAsNumber;
  return Number.isFinite(value) ? value : fallback;
}
