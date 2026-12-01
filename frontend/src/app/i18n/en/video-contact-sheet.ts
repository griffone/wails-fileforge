export const videoContactSheetEn = {
  'videoContactSheet.page.eyebrow': 'Thumbnails',
  'videoContactSheet.page.titleLead': 'Build a',
  'videoContactSheet.page.titleTail': 'contact sheet',
  'videoContactSheet.page.sub':
    'Sample frames from one video into a single preview grid. Everything runs on your device.',
  'videoContactSheet.page.localBadge': 'Local only',

  'videoContactSheet.intake.title': 'Video',
  'videoContactSheet.intake.sub': 'One video per sheet. Add a different file to replace it.',
  'videoContactSheet.intake.dropTitle': 'Drop a video to sample',
  'videoContactSheet.intake.dropHint': 'MP4, MOV, MKV or WebM. Nothing is uploaded.',
  'videoContactSheet.intake.dropAria': 'Add a video for the contact sheet',
  'videoContactSheet.intake.choose': 'Choose video',
  'videoContactSheet.intake.clear': 'Clear',
  'videoContactSheet.intake.actionsAria': 'Video actions',

  'videoContactSheet.options.title': 'Sheet options',
  'videoContactSheet.options.sub': 'Choose the grid and how often to sample a frame.',
  'videoContactSheet.options.badge': 'Up to 64 tiles',

  'videoContactSheet.grid.title': 'Grid',
  'videoContactSheet.grid.rows': 'Rows',
  'videoContactSheet.grid.cols': 'Columns',
  'videoContactSheet.grid.help':
    'Each axis accepts 1–8. The sheet can hold at most 64 tiles.',
  'videoContactSheet.grid.readout': '{tiles} tiles',
  'videoContactSheet.grid.sampled': '{samples} of {tiles} sampled',
  'videoContactSheet.grid.errorRange': 'Rows and columns must be between 1 and 8.',
  'videoContactSheet.grid.errorCap': 'A contact sheet can hold at most {max} tiles.',

  'videoContactSheet.thumb.label': 'Thumbnail width',
  'videoContactSheet.thumb.help':
    'Height follows the video aspect ratio. 80–1280 px.',
  'videoContactSheet.thumb.errorRange': 'The thumbnail width must be between 80 and 1280 px.',

  'videoContactSheet.interval.label': 'Interval (seconds)',
  'videoContactSheet.interval.help':
    'Leave 0 for even sampling across the whole clip, or enter one frame every N seconds.',
  'videoContactSheet.interval.error': 'The interval must be zero or a positive number.',

  'videoContactSheet.format.label': 'Format',
  'videoContactSheet.format.jpeg': 'JPEG',
  'videoContactSheet.format.png': 'PNG (lossless)',

  'videoContactSheet.quality.label': 'Quality',
  'videoContactSheet.quality.help': '1–100 for JPEG. Higher keeps more detail.',
  'videoContactSheet.quality.png': 'PNG is lossless, so quality is ignored.',

  'videoContactSheet.plan.tiles': 'Tiles',
  'videoContactSheet.plan.dimensions': 'Sheet size',
  'videoContactSheet.plan.labels':
    'Version 1 does not label tiles with timestamps: ffmpeg text rendering needs a font dependency, so labels are intentionally omitted.',

  'videoContactSheet.output.destination': 'Next to the original video',

  'videoContactSheet.helper.addOne': 'Add one video to start.',
  'videoContactSheet.helper.oneInput': 'Remove the extra videos; one sheet is built per job.',

  'videoContactSheet.action.rendering': 'Rendering…',
  'videoContactSheet.action.render': 'Build contact sheet',
  'videoContactSheet.action.cancel': 'Cancel',

  'videoContactSheet.results.aria': 'Contact sheet results',
  'videoContactSheet.status.waiting': 'Waiting to render',

  'videoContactSheet.error.start': 'The contact sheet could not be started.',
  'videoContactSheet.error.plan': 'The contact sheet plan could not be built.',
  'videoContactSheet.error.inspect': 'The video could not be inspected.',
  'videoContactSheet.error.status': 'The job status is unavailable.',
  'videoContactSheet.error.cancel': 'The contact sheet could not be cancelled.',
  'videoContactSheet.error.openFile': 'The contact sheet could not be opened.',
  'videoContactSheet.error.openFolder': 'The folder could not be opened.',
} as const;
