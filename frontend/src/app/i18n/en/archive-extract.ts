export const archiveExtractEn = {
  'archiveExtract.eyebrow': 'Files',
  'archiveExtract.titleLead': 'Open an archive',
  'archiveExtract.titleTail': 'without surprises',
  'archiveExtract.sub':
    'Extract into a new folder or verify the archive first. The format is read from the file content, every path is checked against traversal, and nothing is uploaded.',
  'archiveExtract.localBadge': 'Local only',

  'archiveExtract.intake.title': 'Archive',
  'archiveExtract.intake.sub':
    'ZIP, TAR, TAR.GZ, 7z and RAR are recognised by content, not by name. Split volumes are supported with 7-Zip.',
  'archiveExtract.intake.badge': 'One archive',
  'archiveExtract.intake.dropTitle': 'Drop an archive',
  'archiveExtract.intake.dropHint': 'or choose one file below',
  'archiveExtract.intake.dropAria': 'Choose the archive to extract',
  'archiveExtract.intake.choose': 'Choose archive',
  'archiveExtract.intake.clear': 'Clear',

  'archiveExtract.notice.rejectedOne': '1 file was not added.',
  'archiveExtract.notice.rejectedMany': '{count} files were not added.',
  'archiveExtract.notice.duplicateOne': 'That archive is already selected.',
  'archiveExtract.notice.duplicateMany': 'Those archives are already selected.',

  'archiveExtract.engine.hint':
    '7z, RAR, split volumes and encrypted ZIP need 7-Zip installed. ZIP, TAR and TAR.GZ extract without it.',

  'archiveExtract.options.title': 'Extraction options',
  'archiveExtract.options.sub':
    'Extract writes a new folder. Test reads every entry and writes nothing.',
  'archiveExtract.mode.label': 'Mode',
  'archiveExtract.mode.extract.label': 'Extract',
  'archiveExtract.mode.extract.hint': 'Write the files into a new folder.',
  'archiveExtract.mode.test.label': 'Test integrity',
  'archiveExtract.mode.test.hint': 'Read every entry and prove its checksum.',

  'archiveExtract.password.label': 'Password',
  'archiveExtract.password.placeholder': 'Only for encrypted archives',
  'archiveExtract.password.help':
    'Used only when the archive is encrypted. It is never saved, logged or written to history.',

  'archiveExtract.summary.aria': 'Archive plan summary',
  'archiveExtract.summary.formatLabel': 'Format',
  'archiveExtract.summary.entriesLabel': 'Entries',
  'archiveExtract.summary.sizeLabel': 'Uncompressed',
  'archiveExtract.summary.entries': '{count} entries',
  'archiveExtract.summary.files': '{count} files',
  'archiveExtract.summary.size': '{size}',

  'archiveExtract.plan.title': 'Destination',
  'archiveExtract.plan.titleTest': 'Integrity test',
  'archiveExtract.plan.sub': 'Extracts into a new folder; existing files are never overwritten.',
  'archiveExtract.plan.subTest': 'Reads every entry and writes nothing.',

  'archiveExtract.destination.none': 'Nothing is written in test mode',
  'archiveExtract.destination.pending': 'Choose an archive to see the destination',

  'archiveExtract.warnings.title': 'Plan warnings',

  'archiveExtract.helper.add': 'Choose one archive to plan the job.',

  'archiveExtract.action.busy': 'Working…',
  'archiveExtract.action.idle': 'Choose an archive',
  'archiveExtract.action.extract': 'Extract archive',
  'archiveExtract.action.test': 'Test archive integrity',
  'archiveExtract.action.cancel': 'Cancel',

  'archiveExtract.status.waiting': 'Waiting for the archive job…',

  'archiveExtract.results.aria': 'Archive results',

  'archiveExtract.error.start': 'The archive job could not be started.',
  'archiveExtract.error.plan': 'The archive plan failed.',
  'archiveExtract.error.inspect': 'The selected path could not be inspected.',
  'archiveExtract.error.status': 'The job status could not be read.',
  'archiveExtract.error.cancel': 'The job could not be cancelled.',
  'archiveExtract.error.openFile': 'The file could not be opened.',
  'archiveExtract.error.openFolder': 'The folder could not be opened.',
} as const;
