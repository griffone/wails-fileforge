export const pdfToImagesEn = {
  'pdfToImages.eyebrow': 'PDF',
  'pdfToImages.titleLead': 'Render pages',
  'pdfToImages.titleTail': 'to images',
  'pdfToImages.sub':
    'Turn PDF pages into PNG or JPEG images at the resolution you choose. Rendering runs locally with poppler.',
  'pdfToImages.localBadge': 'Local only',

  'pdfToImages.intake.title': 'PDF files',
  'pdfToImages.intake.sub':
    'Up to 500 pages per PDF. Every selected page becomes its own image.',
  'pdfToImages.intake.overCap':
    'At least one PDF has more pages than the 500-page per-file limit. Select a smaller page range.',

  'pdfToImages.options.title': 'Render options',
  'pdfToImages.options.sub': 'Choose the format and resolution.',

  'pdfToImages.dpi.label': 'Resolution',
  'pdfToImages.dpi.72.hint': 'Screen',
  'pdfToImages.dpi.150.hint': 'Default',
  'pdfToImages.dpi.300.hint': 'Print',
  'pdfToImages.dpi.600.hint': 'Maximum',

  'pdfToImages.format.label': 'Format',
  'pdfToImages.format.png.label': 'PNG',
  'pdfToImages.format.png.hint': 'Lossless',
  'pdfToImages.format.jpeg.label': 'JPEG',
  'pdfToImages.format.jpeg.hint': 'Smaller files',

  'pdfToImages.quality.label': 'JPEG quality',
  'pdfToImages.quality.help':
    'Between 1 and 100. Higher keeps more detail and makes larger files.',

  'pdfToImages.colorMode.label': 'Color',
  'pdfToImages.colorMode.color.label': 'Color',
  'pdfToImages.colorMode.gray.label': 'Grayscale',

  'pdfToImages.transparent.label': 'Transparent background (PNG)',
  'pdfToImages.transparent.help':
    'The white page background becomes transparent. Antialiased edges keep a light fringe.',
  'pdfToImages.transparent.unsupported': 'Transparency is only available for PNG.',

  'pdfToImages.estimate': 'Estimated image data: {size}',
  'pdfToImages.pageCap': '{count} pages selected; a job renders at most 500 pages per PDF.',

  'pdfToImages.action.idle': 'Render pages',
  'pdfToImages.action.one': 'Render page',
  'pdfToImages.action.many': 'Render {count} pages',
  'pdfToImages.action.busy': 'Rendering…',
  'pdfToImages.helper.addOne': 'Add PDFs to render their pages as images.',

  'pdfToImages.results.title': 'Pages by file',
  'pdfToImages.results.sub': 'Every input keeps its own page list, even when one fails.',
  'pdfToImages.results.aria': 'Rendered pages grouped by input',
  'pdfToImages.results.count': '{count} pages',
  'pdfToImages.results.failed': '{count} failed',
} as const;
