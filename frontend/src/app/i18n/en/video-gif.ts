export const videoGifEn = {
  'videoGif.page.eyebrow': 'GIF',
  'videoGif.page.titleLead': 'Export a clip',
  'videoGif.page.titleTail': 'as a GIF',
  'videoGif.page.sub':
    'Pick a range, preview it and export an animated GIF with a two-pass palette. Everything runs on your device.',
  'videoGif.page.localBadge': 'Local only',

  'videoGif.intake.title': 'Video',
  'videoGif.intake.sub': 'One video per export. Add a different file to replace it.',
  'videoGif.intake.dropTitle': 'Drop a video to export',
  'videoGif.intake.dropHint': 'MP4, MOV, MKV or WebM. Nothing is uploaded.',
  'videoGif.intake.dropAria': 'Add a video for the GIF export',
  'videoGif.intake.choose': 'Choose video',
  'videoGif.intake.clear': 'Clear',
  'videoGif.intake.actionsAria': 'Video actions',

  'videoGif.options.title': 'GIF options',
  'videoGif.options.sub': 'Trade quality and frame rate against file size.',
  'videoGif.options.badge': 'GIF re-encodes',

  'videoGif.time.start': 'Start',
  'videoGif.time.duration': 'Duration',
  'videoGif.time.help':
    'Use seconds or mm:ss. The clip is capped at 120 seconds.',
  'videoGif.time.errorInvalid': 'Use seconds or mm:ss.',
  'videoGif.time.errorStart': 'The start must be before the end of the video.',
  'videoGif.time.errorDuration': 'The duration must be greater than zero.',
  'videoGif.time.errorCap': 'The duration cannot exceed {max} seconds.',

  'videoGif.fps.label': 'Frame rate',
  'videoGif.fps.help': '12 fps is a good default. 5–30 fps is accepted.',

  'videoGif.width.label': 'Width',
  'videoGif.width.help': 'Height follows the video aspect ratio. 160–1280 px.',

  'videoGif.dither.label': 'Dithering',
  'videoGif.dither.help':
    'Error diffusion keeps gradients smooth; Bayer compresses better; none is best for flat art.',
  'videoGif.dither.sierra': 'Sierra 2-4A',
  'videoGif.dither.bayer': 'Bayer',
  'videoGif.dither.none': 'None',

  'videoGif.loop.label': 'Loop count',
  'videoGif.loop.help': '0 loops forever. 1 plays twice, and so on.',

  'videoGif.caps.aria': 'GIF limits',
  'videoGif.caps.duration': 'Max 120 s',
  'videoGif.caps.fps': '5–30 fps',
  'videoGif.caps.width': '160–1280 px',
  'videoGif.caps.estimate': 'Estimated size',
  'videoGif.caps.estimateUnknown': 'Waiting for the plan',
  'videoGif.caps.longClip': 'Over 30 s',
  'videoGif.caps.note':
    'The estimate assumes a dithered GIF; real size depends on motion and colors. GIF cannot be stream-copied, so the export is always a re-encode and never lossless.',

  'videoGif.output.destination': 'Next to the original video',

  'videoGif.clip.title': 'Clip range',
  'videoGif.clip.sub': 'Drag the handles to choose the fragment to export.',

  'videoGif.helper.addOne': 'Add one video to start.',
  'videoGif.helper.oneInput': 'Remove the extra videos; one GIF is exported per job.',

  'videoGif.action.exporting': 'Exporting…',
  'videoGif.action.export': 'Export GIF',
  'videoGif.action.cancel': 'Cancel',

  'videoGif.results.aria': 'GIF export results',
  'videoGif.status.waiting': 'Waiting to export',
  'videoGif.fileDuration': '{duration} s',

  'videoGif.error.start': 'The GIF export could not be started.',
  'videoGif.error.plan': 'The GIF plan could not be built.',
  'videoGif.error.inspect': 'The video could not be inspected.',
  'videoGif.error.status': 'The job status is unavailable.',
  'videoGif.error.cancel': 'The export could not be cancelled.',
  'videoGif.error.openFile': 'The GIF could not be opened.',
  'videoGif.error.openFolder': 'The folder could not be opened.',
} as const;
