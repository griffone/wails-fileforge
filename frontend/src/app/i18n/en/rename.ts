export const renameEn = {
  'rename.eyebrow': 'Rename',
  'rename.titleLead': 'Rename files',
  'rename.titleTail': 'with a template',
  'rename.sub':
    'Build the new name from tokens, preview every change and confirm before anything is renamed in place. This runs entirely on your device.',
  'rename.localBadge': 'Local only',

  'rename.intake.title': 'Files',
  'rename.intake.sub':
    'Every file must be in the same folder. Rename never moves a file to another folder.',
  'rename.intake.dropTitle': 'Drop files to rename',
  'rename.intake.dropHint': 'Any file type. Nothing is uploaded.',
  'rename.intake.dropAria': 'Add files to rename',
  'rename.intake.choose': 'Choose files',
  'rename.intake.clear': 'Clear',
  'rename.intake.actionsAria': 'File actions',

  'rename.notice.rejectedOne': '{name} skipped.',
  'rename.notice.rejectedMany': '{count} files skipped.',
  'rename.notice.duplicateOne': '{name} is already in the list.',
  'rename.notice.duplicateMany': '{count} files are already in the list.',

  'rename.options.title': 'Template',
  'rename.options.sub': 'Type a name and insert tokens where a value belongs.',
  'rename.options.badge': 'Preview first',

  'rename.template.label': 'New name template',
  'rename.template.placeholder': 'e.g. {date}-{name}-{counter}',
  'rename.template.help':
    'Literal text stays as typed. {ext} includes the dot, so {name}{ext} keeps the original file name.',

  'rename.tokens.label': 'Insert a token',
  'rename.tokens.insert': 'Insert {token}',
  'rename.tokens.help':
    'Tokens insert at the caret. Unknown tokens are rejected before any file is renamed.',

  'rename.token.name': '{name}',
  'rename.token.nameHint': 'Original file name without its extension',
  'rename.token.ext': '{ext}',
  'rename.token.extHint': 'Original extension, including the dot',
  'rename.token.counter': '{counter}',
  'rename.token.counterHint': 'Counter that follows the start, step and padding',
  'rename.token.date': '{date}',
  'rename.token.dateHint': 'File modification date (YYYY-MM-DD)',
  'rename.token.time': '{time}',
  'rename.token.timeHint': 'File modification time (HH-MM-SS)',
  'rename.token.exifDate': '{exifDate}',
  'rename.token.exifDateHint':
    'EXIF capture date, or the modification date with a warning',
  'rename.token.exifModel': '{exifModel}',
  'rename.token.exifModelHint':
    'EXIF camera model, cleaned for use in a file name',
  'rename.token.width': '{width}',
  'rename.token.widthHint': 'Image width in pixels, or 0 with a warning',
  'rename.token.height': '{height}',
  'rename.token.heightHint': 'Image height in pixels, or 0 with a warning',
  'rename.token.hash8': '{hash8}',
  'rename.token.hash8Hint': 'First 8 hex characters of the SHA-256 digest',

  'rename.counter.start': 'Start',
  'rename.counter.step': 'Step',
  'rename.counter.pad': 'Padding',
  'rename.counter.help':
    'The counter follows the order of the file list. Padding fills with leading zeros.',

  'rename.case.label': 'Letter case',
  'rename.case.keep': 'Keep as typed',
  'rename.case.lower': 'lowercase',
  'rename.case.upper': 'UPPERCASE',

  'rename.normalize.label': 'Unicode normalization',
  'rename.normalize.help':
    'NFC is the default. Normalization changes accents encoded as combining characters, never the visible letters.',
  'rename.normalize.nfc': 'NFC (default)',
  'rename.normalize.nfd': 'NFD',
  'rename.normalize.none': 'Do not normalize',

  'rename.preview.title': 'Preview',
  'rename.preview.sub':
    'Every file shows its current name and the name it will get.',
  'rename.preview.aria': 'Rename preview',
  'rename.preview.loading': 'Checking names…',
  'rename.preview.empty':
    'Add files and a template to see the new names.',
  'rename.preview.changed': 'Renamed',
  'rename.preview.unchanged': 'No change',
  'rename.preview.caseOnly': 'Case-only change',
  'rename.preview.collisionOne': '1 collision',
  'rename.preview.collisionMany': '{count} collisions',

  'rename.helper.addFile': 'Add at least one file to start the preview.',
  'rename.helper.addTemplate': 'Type a template or insert a token.',
  'rename.helper.planning': 'Checking the names against this folder…',
  'rename.helper.collisions':
    'Resolve every collision before running. No file will be overwritten.',
  'rename.helper.unchanged':
    'Every file already has this name, so there is nothing to rename.',

  'rename.action.busy': 'Renaming…',
  'rename.action.planning': 'Checking names…',
  'rename.action.idle': 'Rename files',
  'rename.action.one': 'Rename 1 file',
  'rename.action.many': 'Rename {count} files',
  'rename.action.cancel': 'Cancel',

  'rename.confirm.title': 'Rename files in place?',
  'rename.confirm.body':
    'This will rename {files} in their current folder. The preview is the exact plan.',
  'rename.confirm.inPlace':
    'Files are renamed in place. Nothing is copied and nothing is moved to another folder. You can undo from Settings → Trash and history.',
  'rename.confirm.cancel': 'Go back',
  'rename.confirm.run': 'Rename {files}',

  'rename.results.aria': 'Rename results',
  'rename.status.waiting': 'Waiting to rename',
  'rename.error.start': 'The rename could not be started.',
  'rename.error.plan': 'The preview could not be built.',
  'rename.error.planTitle': 'This rename cannot run yet.',
  'rename.error.inspect': 'A file could not be inspected.',
  'rename.error.status': 'The job status is unavailable.',
  'rename.error.cancel': 'The rename could not be cancelled.',
  'rename.error.openFile': 'The file could not be opened.',
  'rename.error.openFolder': 'The folder could not be opened.',

  'rename.problem.templateRequired': 'Add a template before renaming.',
  'rename.problem.templateInvalid': 'The template has an unclosed brace.',
  'rename.problem.tokenUnknown':
    'The template contains a token that does not exist.',
  'rename.problem.nameEmpty': 'The template produced an empty file name.',
  'rename.problem.nameInvalid':
    'The name contains characters or separators a file name cannot use.',
  'rename.problem.nameReserved':
    'The name is a reserved Windows device name.',
  'rename.problem.nameTooLong': 'The name is longer than 255 bytes.',
  'rename.problem.targetExists':
    'A file with the new name already exists in this folder.',
  'rename.problem.duplicateTarget': 'Two files would get the same new name.',
  'rename.problem.duplicateInput': 'The same file was added twice.',
  'rename.problem.mixedDirectories': 'All files must be in the same folder.',
  'rename.problem.inputRequired': 'Add at least one file.',
  'rename.problem.inputNotFound': 'A file could not be found.',
  'rename.problem.inputUnsupported': 'Only regular files can be renamed.',
  'rename.problem.optionInvalid': 'One of the options is not valid.',
  'rename.problem.caseInvalid': 'The letter case option is not valid.',
  'rename.problem.normalizeInvalid':
    'The normalization option is not valid.',
  'rename.problem.counterInvalid': 'The counter values are not valid.',
  'rename.problem.planNotConfirmed':
    'Review and confirm the preview before running.',
  'rename.problem.planStale':
    'The files or settings changed since the preview. Review it again.',
  'rename.problem.sourceChanged':
    'A file changed since the preview. Plan the rename again.',
  'rename.problem.execution': 'A file could not be renamed.',
  'rename.problem.verifyFailed': 'The rename could not be verified.',
  'rename.problem.cancelled': 'The rename was cancelled.',
  'rename.problem.planMismatch':
    'The plan does not match these files. Plan the rename again.',
  'rename.problem.hashFailed':
    'A file could not be read for the {hash8} token.',
} as const;
