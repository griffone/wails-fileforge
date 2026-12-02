export const videoAnonymizeEn = {
  'videoAnonymize.page.eyebrow': 'VIDEO',
  'videoAnonymize.page.titleLead': 'Anonymize',
  'videoAnonymize.page.titleTail': 'Faces in Video',
  'videoAnonymize.page.sub':
    'Blur or mosaic faces across a video with a pinned ONNX model, keeping the audio track. Everything runs on this machine.',
  'videoAnonymize.page.localBadge': 'Local only',
  'videoAnonymize.pack.engineFallback': 'Face detection engine',
  'videoAnonymize.pack.modelFallback': 'Face detection model',
  'videoAnonymize.pack.checkErrorTitle':
    'The face detection pack could not be checked.',
  'videoAnonymize.pack.checkErrorDetail':
    'Recheck the pack, or run Install / repair in Settings.',
  'videoAnonymize.pack.needsRepairTitle': 'The face detection pack needs repair.',
  'videoAnonymize.pack.missingTitle': 'The face detection pack is not installed.',
  'videoAnonymize.pack.detail':
    'It downloads a small face detection model once ({size}) and runs entirely on this machine.',
  'videoAnonymize.pack.size': 'about 225 KB',
  'videoAnonymize.pack.install': 'Install face pack ({size})',
  'videoAnonymize.pack.installFailed':
    'The face pack install could not start. Try again or use Settings.',
  'videoAnonymize.pack.cancel': 'Cancel install',
  'videoAnonymize.pack.cancelling': 'Cancelling…',
  'videoAnonymize.pack.progressAria': 'Face pack install progress',
  'videoAnonymize.pack.badge.checking': 'Checking pack…',
  'videoAnonymize.pack.badge.ready': 'Pack ready',
  'videoAnonymize.pack.badge.missing': 'Pack missing',
  'videoAnonymize.pack.openSettings': 'Open Settings',
  'videoAnonymize.pack.recheck': 'Recheck',
  'videoAnonymize.pack.rechecking': 'Rechecking…',
  'videoAnonymize.intake.title': 'Video',
  'videoAnonymize.intake.sub': 'Drop one video or choose it from your computer.',
  'videoAnonymize.intake.dropTitle': 'Drop a video here',
  'videoAnonymize.intake.dropAria': 'Drop or choose a video to anonymize',
  'videoAnonymize.intake.actionsAria': 'Video selection actions',
  'videoAnonymize.intake.choose': 'Choose a video',
  'videoAnonymize.intake.clear': 'Clear',
  'videoAnonymize.notice.filesOne': "1 file wasn't added.",
  'videoAnonymize.notice.filesMany': "{count} files weren't added.",
  'videoAnonymize.notice.extensionOne': "{extension} isn't supported.",
  'videoAnonymize.notice.extensionsMany':
    "{head} and {tail} aren't supported.",
  'videoAnonymize.notice.single':
    'Process one video at a time; the pipeline decodes every frame.',
  'videoAnonymize.output.title': 'Output',
  'videoAnonymize.output.sub':
    'Choose how often faces are sampled and how they are hidden.',
  'videoAnonymize.field.frameStep': 'Detection interval',
  'videoAnonymize.field.frameStepAria': 'Detect faces every N frames',
  'videoAnonymize.field.frameStepHelp':
    'Detection runs every N frames and boxes are interpolated in between. A larger value is faster and can miss a face that appears between samples.',
  'videoAnonymize.field.method': 'Method',
  'videoAnonymize.method.blur': 'Blur',
  'videoAnonymize.method.mosaic': 'Mosaic',
  'videoAnonymize.field.methodHelp':
    'Blur softens the whole face. Mosaic replaces it with colour blocks.',
  'videoAnonymize.field.strength': 'Strength',
  'videoAnonymize.field.strengthAria': 'Anonymisation strength',
  'videoAnonymize.field.strengthHelp':
    'Scales the blur radius or mosaic block from the detected face size.',
  'videoAnonymize.field.scoreThreshold': 'Detection confidence',
  'videoAnonymize.field.scoreThresholdAria': 'Face detection confidence threshold',
  'videoAnonymize.field.scoreThresholdHelp':
    'Lower values detect more faces and more false positives; higher values miss more faces.',
  'videoAnonymize.field.expand': 'Margin',
  'videoAnonymize.field.expandAria': 'Expansion margin around each face',
  'videoAnonymize.field.expandHelp':
    'Expands each box by this fraction of the face size before hiding it.',
  'videoAnonymize.caps.title': 'Limits for this version',
  'videoAnonymize.caps.body':
    'Up to 10 minutes, 60 fps and 1920 × 1080. Larger or longer videos are rejected at planning time instead of running for hours.',
  'videoAnonymize.threat.title': 'What this protects and what it does not',
  'videoAnonymize.threat.body':
    'Face anonymisation reduces the chance of recognition; it is not a guarantee. Faces smaller than about 10 px, occluded, turned away or in poor light can be missed. The output is a new file and the original is untouched.',
  'videoAnonymize.threat.sampling':
    'Detection runs every {step} frames, so a face that appears between samples can be missed.',
  'videoAnonymize.threat.audio':
    'The audio track is copied unchanged, so voices are not anonymized.',
  'videoAnonymize.helper.addVideo': 'Add one video.',
  'videoAnonymize.helper.checking': 'Checking the face detection pack…',
  'videoAnonymize.helper.notReady':
    'The face detection engine or model is not installed. Use Install face pack above.',
  'videoAnonymize.action.anonymize': 'Anonymize video',
  'videoAnonymize.action.anonymizeOne': 'Anonymize 1 video',
  'videoAnonymize.action.anonymizing': 'Anonymizing…',
  'videoAnonymize.action.cancel': 'Cancel',
  'videoAnonymize.destination.original': 'Next to the video',
  'videoAnonymize.progress.aria': 'Video anonymisation progress',
  'videoAnonymize.status.waiting': 'Waiting to start',
  'videoAnonymize.error.start': 'The anonymisation could not start.',
  'videoAnonymize.error.plan': 'The output could not be planned.',
  'videoAnonymize.error.cancel': 'The job could not be cancelled.',
  'videoAnonymize.error.openFile': 'The file could not be opened.',
  'videoAnonymize.error.openFolder': 'The folder could not be opened.',
  'videoAnonymize.error.status': 'The job status could not be read.',
  'videoAnonymize.error.inspect': 'The video metadata could not be read.',
} as const;
