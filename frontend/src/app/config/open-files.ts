/**
 * Extension → tool route table for files opened by the operating system.
 * Keep it in sync with `internal/app/openfiles.go`; the two tests assert their
 * own side so a missed extension fails the build instead of opening the wrong
 * page.
 */
export const OPEN_FILE_ROUTES: Readonly<Record<string, string>> = {
  ffdoc: '/document-editor',
  pdf: '/pdf-optimize',

  png: '/image-converter',
  jpg: '/image-converter',
  jpeg: '/image-converter',
  webp: '/image-converter',
  avif: '/image-converter',
  heic: '/image-converter',
  heif: '/image-converter',
  gif: '/image-converter',
  bmp: '/image-converter',
  tiff: '/image-converter',

  mp4: '/video-convert',
  mov: '/video-convert',
  mkv: '/video-convert',
  webm: '/video-convert',
  avi: '/video-convert',

  mp3: '/audio-convert',
  wav: '/audio-convert',
  flac: '/audio-convert',
  ogg: '/audio-convert',
  m4a: '/audio-convert',
  aac: '/audio-convert',
  opus: '/audio-convert',
  wma: '/audio-convert',
  aiff: '/audio-convert',

  md: '/doc-md-to-pdf',
  docx: '/doc-docx-to-pdf',
  epub: '/doc-to-markdown',
  html: '/doc-to-markdown',
  htm: '/doc-to-markdown',
  txt: '/doc-to-markdown',

  zip: '/archive-extract',
  '7z': '/archive-extract',
  rar: '/archive-extract',
  tar: '/archive-extract',
  tgz: '/archive-extract',
  // gz covers .tar.gz, which the extractor reads natively. A bare single
  // stream .gz is refused there with a typed error instead of a silent
  // wrong page.
  gz: '/archive-extract',
};

/** The catalog is the honest destination when no tool accepts the extension. */
export const UNKNOWN_OPEN_FILE_ROUTE = '/tool-catalog';

export const OPEN_FILES_EVENT = 'app/open-files';
export const OPEN_FILES_READY_EVENT = 'app/open-files-ready';

/**
 * Maps a path to the tool that accepts it. The extension is compared
 * case-insensitively; a path without a dot falls back to the catalog.
 */
export function routeForOpenFile(path: string): string {
  const trimmed = typeof path === 'string' ? path.trim() : '';
  const slash = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  const name = slash >= 0 ? trimmed.slice(slash + 1) : trimmed;
  const dot = name.lastIndexOf('.');

  if (dot <= 0 || dot === name.length - 1) {
    return UNKNOWN_OPEN_FILE_ROUTE;
  }

  const extension = name.slice(dot + 1).toLowerCase();
  return OPEN_FILE_ROUTES[extension] ?? UNKNOWN_OPEN_FILE_ROUTE;
}
