import { Component, inject, input, output } from '@angular/core';
import { LucideAngularModule, SlidersHorizontal } from 'lucide-angular';

import { I18nService } from '../../services/i18n.service';
import {
  COVER_AUTHOR_MAX,
  COVER_DATE_MAX,
  COVER_SUBTITLE_MAX,
  COVER_TITLE_MAX,
  DEFAULT_TOC_MAX_LEVEL,
  DOCUMENT_TEMPLATES,
  FONT_FAMILIES,
  ORIENTATIONS,
  PAGE_SIZES,
  TOC_TITLE_MAX,
  applyTemplatePreset,
  normalizeSettings,
  type DocumentSettings,
  type DocumentTemplate,
  type FontFamily,
  type Orientation,
  type PageSize,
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
 *
 * The template picker applies a preset over the page and structure settings it
 * owns. The document title, header and footer belong to the user and survive a
 * preset change.
 */
@Component({
  selector: 'app-document-page-setup',
  standalone: true,
  imports: [LucideAngularModule],
  templateUrl: './document-page-setup.html',
  styleUrl: './document-page-setup.css',
})
export class DocumentPageSetup {
  readonly i18n = inject(I18nService);
  readonly settings = input.required<DocumentSettings>();
  readonly settingsChange = output<DocumentSettings>();

  readonly icon = SlidersHorizontal;
  readonly pageSizes = PAGE_SIZES;
  readonly orientations = ORIENTATIONS;
  readonly fontFamilies = FONT_FAMILIES;
  readonly templates = DOCUMENT_TEMPLATES;
  readonly tocLevels = Array.from(
    { length: DEFAULT_TOC_MAX_LEVEL },
    (_, index) => index + 1,
  );
  readonly pageLabel = (size: PageSize): string => PAGE_LABELS[size];
  readonly fontLabel = (family: FontFamily): string => FONT_LABELS[family];
  readonly templateLabel = (template: DocumentTemplate): string => {
    switch (template) {
      case 'minimal':
        return this.i18n.t('documentEditor.template.minimal');
      case 'report':
        return this.i18n.t('documentEditor.template.report');
      case 'academic':
        return this.i18n.t('documentEditor.template.academic');
      case 'letter':
        return this.i18n.t('documentEditor.template.letter');
      default:
        return this.i18n.t('documentEditor.template.none');
    }
  };
  readonly marginFields = [
    { side: 'top', label: 'Top' },
    { side: 'right', label: 'Right' },
    { side: 'bottom', label: 'Bottom' },
    { side: 'left', label: 'Left' },
  ] as const;

  readonly coverTitleMax = COVER_TITLE_MAX;
  readonly coverSubtitleMax = COVER_SUBTITLE_MAX;
  readonly coverAuthorMax = COVER_AUTHOR_MAX;
  readonly coverDateMax = COVER_DATE_MAX;
  readonly tocTitleMax = TOC_TITLE_MAX;

  protected onTemplate(event: Event): void {
    const template = (event.target as HTMLSelectElement)
      .value as DocumentTemplate;
    this.settingsChange.emit(applyTemplatePreset(this.settings(), template));
  }

  protected onPageSize(event: Event): void {
    const value = (event.target as HTMLSelectElement).value as PageSize;
    this.patch({ pageSize: value });
  }

  protected onOrientation(orientation: Orientation): void {
    this.patch({ orientation });
  }

  protected onMargin(side: keyof DocumentSettings['margins'], event: Event): void {
    const value = readNumber(event, this.settings().margins[side]);
    this.patch({
      margins: { ...this.settings().margins, [side]: value },
    });
  }

  protected onFontFamily(event: Event): void {
    const value = (event.target as HTMLSelectElement).value as FontFamily;
    this.patch({ fontFamily: value });
  }

  protected onFontSize(event: Event): void {
    this.patch({
      fontSizePT: readNumber(event, this.settings().fontSizePT),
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

  protected onSectionNumbering(event: Event): void {
    this.patch({ sectionNumbering: readChecked(event) });
  }

  protected onTocEnabled(event: Event): void {
    const toc = this.settings().tableOfContents;
    this.patch({
      tableOfContents: { ...toc, enabled: readChecked(event) },
    });
  }

  protected onTocTitle(event: Event): void {
    const toc = this.settings().tableOfContents;
    this.patch({
      tableOfContents: {
        ...toc,
        title: (event.target as HTMLInputElement).value,
      },
    });
  }

  protected onTocLevel(event: Event): void {
    const toc = this.settings().tableOfContents;
    const level = Number((event.target as HTMLSelectElement).value);
    this.patch({
      tableOfContents: {
        ...toc,
        maxLevel: Number.isFinite(level) ? level : toc.maxLevel,
      },
    });
  }

  protected onCoverEnabled(event: Event): void {
    const cover = this.settings().cover;
    this.patch({ cover: { ...cover, enabled: readChecked(event) } });
  }

  protected onCoverText(
    field: 'title' | 'subtitle' | 'author' | 'date',
    event: Event,
  ): void {
    const cover = this.settings().cover;
    this.patch({
      cover: { ...cover, [field]: (event.target as HTMLInputElement).value },
    });
  }

  /**
   * The backend rejects an enabled cover without a title. The switch stays
   * disabled until there is either a cover title or a document title to use.
   */
  protected coverUnavailable(): boolean {
    const settings = this.settings();
    return (
      !settings.cover.enabled &&
      !settings.cover.title.trim() &&
      !settings.title.trim()
    );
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

function readChecked(event: Event): boolean {
  return (event.target as HTMLInputElement).checked;
}
