import { DOCUMENT_EDITOR_TOOL, type ToolDefinition } from '../../config/tools';
import { fileExtension, fileName, formatCount } from '../../utils/format';

const IMAGE_EXTENSIONS = new Set([
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'bmp',
  'tiff',
  'tif',
  'avif',
  'heic',
  'heif',
]);

const VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm', 'avi']);

const AUDIO_EXTENSIONS = new Set([
  'mp3',
  'wav',
  'flac',
  'ogg',
  'm4a',
  'aac',
  'opus',
  'wma',
  'aiff',
]);

const MARKDOWN_EXTENSIONS = new Set(['md', 'markdown']);

/** Document formats the Markdown exporter reads. DOCX also has its own route. */
const DOCUMENT_EXTENSIONS = new Set(['docx', 'epub', 'html', 'htm', 'txt']);

/**
 * Archive formats the extractor reads natively or through a typed refusal.
 * `gz` is the `.tar.gz` tail; a single-stream `.gz` is refused by the extractor
 * with `EXTRACT_FORMAT_UNSUPPORTED`, which is still the correct destination.
 */
const ARCHIVE_EXTENSIONS = new Set(['zip', '7z', 'rar', 'tar', 'tgz', 'gz']);

export interface DropFileSummary {
  total: number;
  /** Names shown in the overlay (at most four). */
  names: string[];
  /** Files hidden behind a "+ N more" row. */
  more: number;
  /** Uppercase, de-duplicated extensions in first-seen order. */
  extensions: string[];
  countLabel: string;
  typeLabel: string;
  /** Files no tool can handle. */
  unsupported: number;
}

export function isSupportedDropPath(path: string): boolean {
  const extension = extensionOf(path);
  return (
    IMAGE_EXTENSIONS.has(extension) ||
    VIDEO_EXTENSIONS.has(extension) ||
    AUDIO_EXTENSIONS.has(extension) ||
    MARKDOWN_EXTENSIONS.has(extension) ||
    DOCUMENT_EXTENSIONS.has(extension) ||
    ARCHIVE_EXTENSIONS.has(extension) ||
    extension === 'pdf' ||
    extension === 'ffdoc'
  );
}

export function summarizeDropFiles(paths: readonly string[]): DropFileSummary {
  const names = paths.slice(0, 4).map((path) => fileName(path) || path);
  const extensions: string[] = [];
  let unsupported = 0;

  for (const path of paths) {
    const extension = extensionOf(path);
    const label = extension ? extension.toUpperCase() : 'FILE';
    if (!extensions.includes(label)) {
      extensions.push(label);
    }
    if (!isSupportedDropPath(path)) {
      unsupported += 1;
    }
  }

  return {
    total: paths.length,
    names,
    more: Math.max(0, paths.length - names.length),
    extensions,
    countLabel: formatCount(paths.length, 'file'),
    typeLabel: extensions.length > 0 ? extensions.join(' · ') : 'No files',
    unsupported,
  };
}

/**
 * Maps the dropped files to the tools that can open them, preserving the
 * registry order. Merge tools only appear when there is something to merge.
 *
 * The document editor is not part of the conversion tool registry, so it is
 * appended as the last candidate: `.ffdoc` is its input and it sits after every
 * tool in the navigation model too.
 */
export function recommendDropTools(
  paths: readonly string[],
  tools: readonly ToolDefinition[],
): ToolDefinition[] {
  let imageCount = 0;
  let pdfCount = 0;
  let videoCount = 0;
  let audioCount = 0;
  let markdownCount = 0;
  let documentCount = 0;
  let docxCount = 0;
  let archiveCount = 0;
  let ffdocCount = 0;

  for (const path of paths) {
    const extension = extensionOf(path);
    if (IMAGE_EXTENSIONS.has(extension)) {
      imageCount += 1;
    } else if (VIDEO_EXTENSIONS.has(extension)) {
      videoCount += 1;
    } else if (AUDIO_EXTENSIONS.has(extension)) {
      audioCount += 1;
    } else if (MARKDOWN_EXTENSIONS.has(extension)) {
      markdownCount += 1;
    } else if (DOCUMENT_EXTENSIONS.has(extension)) {
      documentCount += 1;
      if (extension === 'docx') {
        docxCount += 1;
      }
    } else if (ARCHIVE_EXTENSIONS.has(extension)) {
      archiveCount += 1;
    } else if (extension === 'pdf') {
      pdfCount += 1;
    } else if (extension === 'ffdoc') {
      ffdocCount += 1;
    }
  }

  const routes = new Set<string>();

  if (imageCount > 0) {
    routes.add('/image-converter');
    routes.add('/image-crop');
    routes.add('/image-annotate');
    routes.add('/image-compress');
    routes.add('/image-watermark');
    routes.add('/image-ocr');
    routes.add('/image-background');
    routes.add('/image-upscale');
    routes.add('/image-resize');
    routes.add('/image-anonymize');
    routes.add('/pdf-from-images');
  }

  if (pdfCount > 0) {
    if (pdfCount >= 2) {
      routes.add('/pdf-merge');
    }
    routes.add('/pdf-split');
    routes.add('/pdf-crop');
    routes.add('/pdf-optimize');
    routes.add('/pdf-rotate');
    routes.add('/pdf-remove-pages');
    routes.add('/pdf-reorder');
    routes.add('/pdf-extract-images');
    routes.add('/pdf-to-images');
    routes.add('/pdf-to-docx');
    routes.add('/pdf-stamp');
    routes.add('/pdf-nup');
    routes.add('/pdf-forms');
    routes.add('/pdf-protect');
    routes.add('/pdf-flatten');
    routes.add('/pdf-conformance');
    routes.add('/pdf-einvoice');
  }

  if (markdownCount > 0) {
    routes.add('/doc-md-to-pdf');
    routes.add('/doc-to-markdown');
  }

  if (docxCount > 0) {
    routes.add('/doc-docx-to-pdf');
  }

  if (documentCount > 0) {
    routes.add('/doc-to-markdown');
  }

  if (videoCount > 0) {
    routes.add('/video-convert');
    routes.add('/video-trim');
    if (videoCount >= 2) {
      routes.add('/video-merge');
    }
    routes.add('/video-transcribe');
    routes.add('/video-audio-sync');
    routes.add('/video-gif');
    routes.add('/video-contact-sheet');
    routes.add('/video-anonymize');
  }

  if (audioCount > 0) {
    routes.add('/audio-extract');
    routes.add('/audio-convert');
    routes.add('/audio-normalize');
    routes.add('/audio-chapters');
    routes.add('/audio-tags');
  }

  if (archiveCount > 0) {
    routes.add('/archive-extract');
  }

  if (ffdocCount > 0) {
    routes.add('/document-editor');
  }

  const candidates = tools.some((tool) => tool.route === DOCUMENT_EDITOR_TOOL.route)
    ? tools
    : [...tools, DOCUMENT_EDITOR_TOOL];

  return candidates.filter((tool) => routes.has(tool.route));
}

function extensionOf(path: string): string {
  return fileExtension(path).toLowerCase();
}
