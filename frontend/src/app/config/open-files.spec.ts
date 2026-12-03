import {
  OPEN_FILE_ROUTES,
  UNKNOWN_OPEN_FILE_ROUTE,
  routeForOpenFile,
} from './open-files';

describe('routeForOpenFile', () => {
  const cases: ReadonlyArray<readonly [string, string]> = [
    ['/home/me/invoice.ffdoc', '/document-editor'],
    ['/home/me/report.PDF', '/pdf-optimize'],
    ['/home/me/photo.png', '/image-converter'],
    ['/home/me/photo.jpg', '/image-converter'],
    ['/home/me/photo.jpeg', '/image-converter'],
    ['/home/me/photo.webp', '/image-converter'],
    ['/home/me/photo.avif', '/image-converter'],
    ['/home/me/photo.heic', '/image-converter'],
    ['/home/me/photo.heif', '/image-converter'],
    ['/home/me/photo.gif', '/image-converter'],
    ['/home/me/photo.bmp', '/image-converter'],
    ['/home/me/photo.tiff', '/image-converter'],
    ['/home/me/clip.mp4', '/video-convert'],
    ['/home/me/clip.mov', '/video-convert'],
    ['/home/me/clip.mkv', '/video-convert'],
    ['/home/me/clip.webm', '/video-convert'],
    ['/home/me/clip.avi', '/video-convert'],
    ['/home/me/song.mp3', '/audio-convert'],
    ['/home/me/song.wav', '/audio-convert'],
    ['/home/me/song.flac', '/audio-convert'],
    ['/home/me/song.ogg', '/audio-convert'],
    ['/home/me/song.m4a', '/audio-convert'],
    ['/home/me/song.aac', '/audio-convert'],
    ['/home/me/song.opus', '/audio-convert'],
    ['/home/me/song.wma', '/audio-convert'],
    ['/home/me/song.aiff', '/audio-convert'],
    ['/home/me/notes.md', '/doc-md-to-pdf'],
    ['/home/me/notes.docx', '/doc-docx-to-pdf'],
    ['/home/me/book.epub', '/doc-to-markdown'],
    ['/home/me/page.html', '/doc-to-markdown'],
    ['/home/me/page.htm', '/doc-to-markdown'],
    ['/home/me/page.txt', '/doc-to-markdown'],
    ['/home/me/bundle.zip', '/archive-extract'],
    ['/home/me/bundle.7z', '/archive-extract'],
    ['/home/me/bundle.rar', '/archive-extract'],
    ['/home/me/bundle.tar', '/archive-extract'],
    ['/home/me/bundle.tgz', '/archive-extract'],
    ['/home/me/bundle.tar.gz', '/archive-extract'],
    ['C:\\Users\\me\\report.PDF', '/pdf-optimize'],
    ['  /home/me/space.pdf  ', '/pdf-optimize'],
    ['/home/me/unknown.xyz', UNKNOWN_OPEN_FILE_ROUTE],
    ['/home/me/no-extension', UNKNOWN_OPEN_FILE_ROUTE],
    ['/home/me/.pdf', UNKNOWN_OPEN_FILE_ROUTE],
  ];

  for (const [path, route] of cases) {
    it(`maps ${path} to ${route}`, () => {
      expect(routeForOpenFile(path)).toBe(route);
    });
  }

  it('covers the shared table without dead entries', () => {
    expect(Object.keys(OPEN_FILE_ROUTES).length).toBe(38);
    for (const [extension, route] of Object.entries(OPEN_FILE_ROUTES)) {
      expect(routeForOpenFile(`/tmp/file.${extension}`)).toBe(route);
    }
  });
});
