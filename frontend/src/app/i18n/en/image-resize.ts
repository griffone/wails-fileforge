export const imageResizeEn = {
  'imageResize.eyebrow': 'Resize',
  'imageResize.titleLead': 'Resize images',
  'imageResize.titleTail': 'without losing the originals',
  'imageResize.sub':
    'Scale images to a preset, a percentage or an exact size. Originals are never touched and nothing is uploaded.',
  'imageResize.localBadge': 'Local only',

  'imageResize.intake.title': 'Images',
  'imageResize.intake.sub': 'Up to 500 images per job.',
  'imageResize.intake.dropTitle': 'Drop images to resize',
  'imageResize.intake.dropHint': 'PNG · JPG · WebP · GIF · BMP · TIFF',
  'imageResize.intake.dropAria': 'Add images to resize',
  'imageResize.intake.choose': 'Choose images',
  'imageResize.intake.clear': 'Clear',
  'imageResize.intake.actionsAria': 'Image selection actions',
  'imageResize.intake.limit': 'Up to {count} images per job.',
  'imageResize.intake.overLimit':
    '{selected} images selected. Remove {over} to stay within the {limit}-image limit.',

  'imageResize.options.title': 'Resize options',
  'imageResize.options.sub': 'Choose how the new size is calculated.',

  'imageResize.mode.label': 'Mode',
  'imageResize.mode.longestEdge.label': 'Longest edge',
  'imageResize.mode.longestEdge.hint': 'Preset widths and heights',
  'imageResize.mode.percent.label': 'Percent',
  'imageResize.mode.percent.hint': 'Scale by a percentage',
  'imageResize.mode.exact.label': 'Exact size',
  'imageResize.mode.exact.hint': 'Fit inside a width × height box',

  'imageResize.longestEdge.label': 'Longest edge',
  'imageResize.longestEdge.help':
    'The longer side becomes this many pixels; the other side keeps the aspect ratio.',
  'imageResize.longestEdge.error':
    'Enter a longest edge between 16 and 20000 pixels.',

  'imageResize.percent.label': 'Percentage',
  'imageResize.percent.help':
    'A value between 1 and 400. 50 makes the image half its current size.',
  'imageResize.percent.error': 'Enter a percentage between 1 and 400.',

  'imageResize.exact.label': 'Size',
  'imageResize.exact.width': 'Width',
  'imageResize.exact.height': 'Height',
  'imageResize.exact.help':
    'Both sides are limited to 20000 pixels and 100 megapixels in total.',
  'imageResize.exact.error': 'Enter a width and a height between 1 and 20000.',
  'imageResize.exact.square': 'Square 1080',
  'imageResize.exact.share': 'Link 1200×630',

  'imageResize.fit.label': 'Fit',
  'imageResize.fit.contain.label': 'Contain',
  'imageResize.fit.contain.hint': 'Whole image, aspect kept',
  'imageResize.fit.cover.label': 'Cover',
  'imageResize.fit.cover.hint': 'Fill the box and crop',
  'imageResize.fit.stretch.label': 'Stretch',
  'imageResize.fit.stretch.hint': 'Exactly the box, aspect ignored',

  'imageResize.upscale.label': "Don't enlarge smaller images",
  'imageResize.upscale.help':
    'Images already at or below the target are copied through without resampling.',

  'imageResize.format.label': 'Format',
  'imageResize.format.keep.label': 'Keep',
  'imageResize.format.keep.hint': 'Same as the source',
  'imageResize.format.png.label': 'PNG',
  'imageResize.format.png.hint': 'Lossless',
  'imageResize.format.jpeg.label': 'JPEG',
  'imageResize.format.jpeg.hint': 'Smaller files',
  'imageResize.format.webp.label': 'WebP',
  'imageResize.format.webp.hint': 'Small and sharp',

  'imageResize.quality.label': 'Quality',
  'imageResize.quality.help': 'Between 1 and 100. Applies to JPEG and WebP.',

  'imageResize.metadata.label': 'Remove metadata',
  'imageResize.metadata.help':
    'Strips EXIF, GPS and camera data from the new file. A copied-through image keeps its metadata.',

  'imageResize.action.idle': 'Resize images',
  'imageResize.action.one': 'Resize image',
  'imageResize.action.many': 'Resize {count} images',
  'imageResize.action.busy': 'Resizing…',

'imageResize.action.cancel': 'Cancel',

  'imageResize.helper.addImage': 'Add images to resize their dimensions.',

  'imageResize.destination.original': 'Next to each original',

  'imageResize.plan.title': 'Resize plan',
  'imageResize.plan.sub': 'Review the new dimensions before running.',
  'imageResize.plan.unchanged': 'Copied through',
  'imageResize.plan.upscaled': 'Enlarged',

  'imageResize.status.waiting': 'Queued…',
  'imageResize.error.start': "Couldn't start the resize job.",
  'imageResize.error.plan': "Couldn't build the resize plan.",
  'imageResize.error.inspect': "Couldn't read the selected images.",
  'imageResize.error.status': 'The job status is unavailable.',
  'imageResize.error.cancel': "Couldn't cancel the job.",
  'imageResize.error.openFile': "Couldn't open the file.",
  'imageResize.error.openFolder': "Couldn't reveal the file.",

  'imageResize.results.aria': 'Resized images',

  'imageResize.format.avif.label': 'AVIF',
  'imageResize.format.avif.hint': 'Royalty-free, very small',
  'imageResize.format.unavailable': '(unavailable in this build)',
  'imageResize.avifQuality.label': 'AVIF quality',
  'imageResize.avifQuality.help': '1–100; the default is 60. AVIF 50–65 is comparable to JPEG 80–85.',
  'imageResize.avifSpeed.label': 'AVIF speed',
  'imageResize.avifSpeed.help': '0–8; higher is faster and larger. The default is 4.',
} as const;
