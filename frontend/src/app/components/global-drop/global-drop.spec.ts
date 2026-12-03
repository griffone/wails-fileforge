import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { GlobalDrop } from './global-drop';
import { DropIntakeService } from '../../services/drop-intake.service';
import { GlobalDropService } from '../../services/global-drop.service';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';

describe('GlobalDrop', () => {
  let fixture: ComponentFixture<GlobalDrop>;
  let drop: GlobalDropService;
  let intake: DropIntakeService;
  let router: Router;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    await TestBed.configureTestingModule({
      imports: [GlobalDrop],
      providers: [provideRouter([])],
    }).compileComponents();

    drop = TestBed.inject(GlobalDropService);
    intake = TestBed.inject(DropIntakeService);
    router = TestBed.inject(Router);
    fixture = TestBed.createComponent(GlobalDrop);
    fixture.detectChanges();
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    fixture.destroy();
  });

  function show(paths: string[]): void {
    drop.show(paths);
    fixture.detectChanges();
  }

  function cardNames(): string[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll('.drop-card-name') as NodeListOf<HTMLElement>,
    ).map((element) => element.textContent?.trim() ?? '');
  }

  function text(selector: string): string {
    return (
      (fixture.nativeElement.querySelector(selector) as HTMLElement | null)?.textContent?.trim() ??
      ''
    );
  }

  it('recommends the image tools for images', () => {
    show(['/tmp/photo.png', '/tmp/scan.jpg']);

    expect(cardNames()).toEqual([
      'Image Convert',
      'Image Crop',
      'Image Annotate',
      'Image Compress',
      'Image Watermark',
      'Image OCR',
      'Remove Background',
      'Upscale Image',
      'Image Resize',
      'Anonymize Faces',
      'Images to PDF',
    ]);
    expect(text('.drop-files-count')).toBe('2 files');
    expect(text('.drop-files-types')).toBe('PNG · JPG');
  });

  it('recommends Resize and Anonymize for AVIF and HEIC inputs', () => {
    show(['/tmp/photo.avif', '/tmp/scan.heic']);

    expect(cardNames()).toContain('Image Resize');
    expect(cardNames()).toContain('Anonymize Faces');
    expect(text('.drop-files-types')).toBe('AVIF · HEIC');
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('only offers PDF Merge when there are at least two PDFs', () => {
    show(['/tmp/one.pdf']);
    expect(cardNames()).toEqual([
      'PDF Split',
      'PDF Crop',
      'PDF Optimize',
      'PDF Rotate',
      'PDF Remove Pages',
      'PDF Reorder Pages',
      'PDF Extract Images',
      'PDF to Images',
      'PDF to DOCX',
      'PDF Stamp',
      'PDF N-up',
      'PDF Forms',
      'PDF Protect',
      'PDF Flatten',
      'PDF Conformance',
      'E-Invoice Inspector',
    ]);

    show(['/tmp/one.pdf', '/tmp/two.pdf']);
    expect(cardNames()).toEqual([
      'PDF Merge',
      'PDF Split',
      'PDF Crop',
      'PDF Optimize',
      'PDF Rotate',
      'PDF Remove Pages',
      'PDF Reorder Pages',
      'PDF Extract Images',
      'PDF to Images',
      'PDF to DOCX',
      'PDF Stamp',
      'PDF N-up',
      'PDF Forms',
      'PDF Protect',
      'PDF Flatten',
      'PDF Conformance',
      'E-Invoice Inspector',
    ]);
  });

  it('recommends the document tools for Markdown, DOCX and other documents', () => {
    show(['/tmp/notes.md']);
    expect(cardNames()).toEqual(['Markdown → PDF', 'Document → Markdown']);

    show(['/tmp/letter.docx']);
    expect(cardNames()).toEqual(['DOCX → PDF', 'Document → Markdown']);

    show(['/tmp/book.epub']);
    expect(cardNames()).toEqual(['Document → Markdown']);
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('only offers Video Merge when there are at least two videos', () => {
    show(['/tmp/clip.mp4']);
    expect(cardNames()).toEqual([
      'Video Convert',
      'Video Trim',
      'Video Transcribe',
      'Audio in Video',
      'GIF Export',
      'Contact Sheet',
      'Anonymize Faces in Video',
    ]);

    show(['/tmp/clip.mp4', '/tmp/clip.webm']);
    expect(cardNames()).toEqual([
      'Video Convert',
      'Video Trim',
      'Video Merge',
      'Video Transcribe',
      'Audio in Video',
      'GIF Export',
      'Contact Sheet',
      'Anonymize Faces in Video',
    ]);
  });

  it('recognises AVI as a video input', () => {
    show(['/tmp/clip.avi']);

    expect(cardNames()).toContain('GIF Export');
    expect(cardNames()).toContain('Contact Sheet');
    expect(cardNames()).toContain('Anonymize Faces in Video');
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('recommends the audio tools for audio files', () => {
    show(['/tmp/song.mp3', '/tmp/voice.wav']);

    expect(cardNames()).toEqual([
      'Extract Audio',
      'Audio Convert',
      'Normalize Audio',
      'Audio Chapters',
      'Audio Tags',
    ]);
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('recommends archive extraction for archives', () => {
    show(['/tmp/bundle.zip']);

    expect(cardNames()).toEqual(['Extract Archive']);
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('recommends archive extraction for TAR, TGZ and gzipped TAR inputs', () => {
    show(['/tmp/bundle.tar', '/tmp/bundle.tgz', '/tmp/bundle.tar.gz']);

    expect(cardNames()).toEqual(['Extract Archive']);
    expect(text('.drop-files-types')).toBe('TAR · TGZ · GZ');
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('counts supported and unsupported files in the same drop', () => {
    show(['/tmp/bundle.tgz', '/tmp/notes.xyz']);

    expect(cardNames()).toEqual(['Extract Archive']);
    expect(text('.drop-files-warning')).toBe('1 unsupported');
  });

  it('recognises .htm as a document input', () => {
    show(['/tmp/page.htm']);

    expect(cardNames()).toEqual(['Document → Markdown']);
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('recommends the audio tools for WMA and AIFF inputs', () => {
    show(['/tmp/song.wma', '/tmp/song.aiff']);

    expect(cardNames()).toEqual([
      'Extract Audio',
      'Audio Convert',
      'Normalize Audio',
      'Audio Chapters',
      'Audio Tags',
    ]);
    expect(text('.drop-files-types')).toBe('WMA · AIFF');
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('recommends the document editor for .ffdoc files', () => {
    show(['/tmp/letter.ffdoc']);

    expect(cardNames()).toEqual(['Document Editor']);
    expect(fixture.nativeElement.querySelector('.drop-files-warning')).toBeNull();
  });

  it('combines the relevant tools for mixed file types', () => {
    show(['/tmp/photo.png', '/tmp/one.pdf', '/tmp/notes.md', '/tmp/clip.mp4']);

    expect(cardNames()).toEqual([
      'Image Convert',
      'Image Crop',
      'Image Annotate',
      'Image Compress',
      'Image Watermark',
      'Image OCR',
      'Remove Background',
      'Upscale Image',
      'Image Resize',
      'Anonymize Faces',
      'PDF Split',
      'PDF Crop',
      'PDF Optimize',
      'PDF Rotate',
      'PDF Remove Pages',
      'PDF Reorder Pages',
      'PDF Extract Images',
      'PDF to Images',
      'Markdown → PDF',
      'Document → Markdown',
      'Video Convert',
      'Video Trim',
      'Video Transcribe',
      'Audio in Video',
      'GIF Export',
      'Contact Sheet',
      'Anonymize Faces in Video',
      'Images to PDF',
      'PDF to DOCX',
      'PDF Stamp',
      'PDF N-up',
      'PDF Forms',
      'PDF Protect',
      'PDF Flatten',
      'PDF Conformance',
      'E-Invoice Inspector',
    ]);
  });

  it('summarises the first four names and collapses the rest', () => {
    show(['/tmp/one.png', '/tmp/two.png', '/tmp/three.png', '/tmp/four.png', '/tmp/five.png']);

    const names = Array.from(
      fixture.nativeElement.querySelectorAll('.drop-file-name') as NodeListOf<HTMLElement>,
    ).map((element) => element.textContent?.trim() ?? '');

    expect(names).toEqual(['one.png', 'two.png', 'three.png', 'four.png', '+ 1 more']);
  });

  it('trims, de-duplicates and ignores blanks before summarising', () => {
    show([' /tmp/a.png ', '/tmp/a.png', '', '   ', '/tmp/b.png']);

    expect(drop.paths()).toEqual(['/tmp/a.png', '/tmp/b.png']);
    expect(text('.drop-files-count')).toBe('2 files');
  });

  it('queues the paths and navigates when a tool card is clicked', () => {
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    show(['/tmp/one.pdf', '/tmp/two.pdf']);

    (fixture.nativeElement.querySelector('.drop-card') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(intake.take('/pdf-merge')).toEqual(['/tmp/one.pdf', '/tmp/two.pdf']);
    expect(navigate).toHaveBeenCalledWith('/pdf-merge');
    expect(drop.open()).toBeFalse();
  });

  it('closes from the close button', () => {
    show(['/tmp/photo.png']);

    (fixture.nativeElement.querySelector('.drop-close') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(drop.open()).toBeFalse();
    expect(fixture.nativeElement.querySelector('.drop-backdrop')).toBeNull();
  });

  it('closes on a backdrop click but not on a panel click', () => {
    show(['/tmp/photo.png']);

    (fixture.nativeElement.querySelector('#global-drop') as HTMLElement).click();
    fixture.detectChanges();
    expect(drop.open()).toBeTrue();

    (fixture.nativeElement.querySelector('.drop-backdrop') as HTMLElement).click();
    fixture.detectChanges();
    expect(drop.open()).toBeFalse();
  });

  it('closes with Escape', () => {
    show(['/tmp/photo.png']);

    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
    );
    fixture.detectChanges();

    expect(drop.open()).toBeFalse();
  });

  it('shows an empty state for unsupported files', () => {
    show(['/tmp/notes.xyz', '/tmp/archive.bin']);

    expect(fixture.nativeElement.querySelector('.drop-card')).toBeNull();
    expect(text('.drop-empty-title')).toBe('No tool handles these files yet.');
    expect(text('.drop-files-warning')).toBe('2 unsupported');

    (fixture.nativeElement.querySelector('.drop-empty .btn') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(drop.open()).toBeFalse();
  });

  it('renders the overlay and empty state in Spanish', () => {
    TestBed.inject(I18nService).setLocale('es');
    show(['/tmp/notes.xyz', '/tmp/archive.bin']);

    expect(text('.eyebrow')).toBe('SOLTAR PARA ABRIR');
    expect(text('.drop-title')).toBe('¿Qué quieres hacer?');
    expect(text('.drop-files-warning')).toBe('2 sin soporte');
    expect(text('.drop-empty-title')).toBe(
      'Ninguna herramienta admite estos archivos todavía.',
    );
    expect(text('.drop-empty-hint')).toBe(
      'Prueba con imágenes, PDF, Markdown, DOCX, audio, archivos comprimidos o videos.',
    );
    expect(text('.drop-empty .btn')).toBe('Cerrar');
    expect(
      fixture.nativeElement
        .querySelector('.drop-close')
        .getAttribute('aria-label'),
    ).toBe('Cerrar el panel de archivos');
  });

  it('marks the panel as a native drop target', () => {
    show(['/tmp/photo.png']);

    const panel = fixture.nativeElement.querySelector('#global-drop') as HTMLElement;
    expect(panel.hasAttribute('data-file-drop-target')).toBeTrue();
    expect(panel.getAttribute('role')).toBe('dialog');
  });
});
