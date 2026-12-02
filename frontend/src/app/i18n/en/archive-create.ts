export const archiveCreateEn = {
  'archiveCreate.eyebrow': 'Files',
  'archiveCreate.titleLead': 'Pack files into',
  'archiveCreate.titleTail': 'one archive',
  'archiveCreate.sub':
    'Create a ZIP, TAR, TAR.GZ or 7z archive from files and folders. The archive is verified before it appears, and nothing is uploaded.',
  'archiveCreate.localBadge': 'Local only',

  'archiveCreate.intake.title': 'Files and folders',
  'archiveCreate.intake.sub':
    'Add the files you want to pack. Adding a folder archives its contents with the folder structure preserved.',
  'archiveCreate.intake.dropTitle': 'Drop files to archive',
  'archiveCreate.intake.dropHint': 'or choose files and folders below',
  'archiveCreate.intake.dropAria': 'Add files to the archive queue',
  'archiveCreate.intake.chooseFiles': 'Add files',
  'archiveCreate.intake.chooseFolder': 'Add folder',
  'archiveCreate.intake.clear': 'Clear',
  'archiveCreate.intake.count': '{count} selected',
  'archiveCreate.intake.limit': 'Up to {count} queue entries per archive.',
  'archiveCreate.intake.overLimit': '{selected} selected; the limit is {limit}. Remove some entries.',

  'archiveCreate.notice.rejectedOne': '1 file was not added.',
  'archiveCreate.notice.rejectedMany': '{count} files were not added.',
  'archiveCreate.notice.duplicateOne': '1 item was already in the queue.',
  'archiveCreate.notice.duplicateMany': '{count} items were already in the queue.',

  'archiveCreate.options.title': 'Archive options',
  'archiveCreate.options.sub':
    'Pick a format. Symlinks and hidden entries are handled honestly, and the plan states what was skipped.',
  'archiveCreate.options.includeHidden': 'Include hidden files and folders',
  'archiveCreate.options.followSymlinks': 'Follow symbolic links to files',
  'archiveCreate.options.symlinkHelp':
    'Symlinks are skipped by default. Following them archives the target content, never the link itself.',

  'archiveCreate.format.label': 'Format',
  'archiveCreate.format.zip.label': 'ZIP',
  'archiveCreate.format.zip.hint': 'Opens everywhere. AES-256 when the engine is installed.',
  'archiveCreate.format.tar.label': 'TAR',
  'archiveCreate.format.tar.hint': 'Uncompressed POSIX archive for tooling.',
  'archiveCreate.format.targz.label': 'TAR.GZ',
  'archiveCreate.format.targz.hint': 'Compressed TAR; standard gzip level.',
  'archiveCreate.format.7z.label': '7z',
  'archiveCreate.format.7z.hint': 'Smaller archives and header encryption. Needs 7-Zip.',

  'archiveCreate.engine.hint':
    '7z and AES-256 ZIP need 7-Zip installed. ZIP, TAR and TAR.GZ work without it.',
  'archiveCreate.engine.required': 'Install 7-Zip to create a 7z archive.',

  'archiveCreate.level.label': 'Compression level',
  'archiveCreate.level.help':
    '0 stores files without compression. Higher levels are slower and smaller.',
  'archiveCreate.level.store': '0 — Store (no compression)',
  'archiveCreate.level.value': '{level} — Compress',
  'archiveCreate.level.default': 'default',

  'archiveCreate.password.label': 'Password (optional)',
  'archiveCreate.password.placeholder': 'Password',
  'archiveCreate.password.confirm': 'Confirm password',
  'archiveCreate.password.zipHelp':
    'AES-256 encryption. Leave empty for an unencrypted archive. The password is never saved or logged.',
  'archiveCreate.password.sevenZipHelp':
    'AES-256 encryption. Leave empty for an unencrypted archive. The password is never saved or logged.',
  'archiveCreate.password.encryptHeaders': 'Also encrypt file names (7z headers)',
  'archiveCreate.password.mismatch': 'The two passwords do not match.',

  'archiveCreate.destination.default': 'Next to the first input',
  'archiveCreate.destination.useInput': 'Use the input folder',

  'archiveCreate.plan.title': 'Archive',
  'archiveCreate.plan.sub': '{format} · level {level}',

  'archiveCreate.summary.aria': 'Archive plan summary',
  'archiveCreate.summary.entries': '{count} entries',
  'archiveCreate.summary.entriesLabel': 'Entries',
  'archiveCreate.summary.size': '{size} uncompressed',
  'archiveCreate.summary.sizeLabel': 'Size',
  'archiveCreate.summary.encrypted': 'AES-256 encrypted',
  'archiveCreate.summary.securityLabel': 'Security',

  'archiveCreate.helper.add': 'Add at least one file or folder to plan the archive.',
  'archiveCreate.helper.overLimit': 'Remove entries until the queue fits the limit.',

  'archiveCreate.action.busy': 'Creating archive…',
  'archiveCreate.action.idle': 'Create archive',
  'archiveCreate.action.one': 'Create archive from 1 item',
  'archiveCreate.action.many': 'Create archive from {count} items',
  'archiveCreate.action.cancel': 'Cancel',

  'archiveCreate.status.waiting': 'Waiting for the archive job…',

  'archiveCreate.results.aria': 'Archive results',

  'archiveCreate.error.start': 'The archive job could not be started.',
  'archiveCreate.error.plan': 'The archive plan failed.',
  'archiveCreate.error.inspect': 'The selected paths could not be inspected.',
  'archiveCreate.error.status': 'The job status could not be read.',
  'archiveCreate.error.cancel': 'The job could not be cancelled.',
  'archiveCreate.error.openFile': 'The archive could not be opened.',
  'archiveCreate.error.openFolder': 'The folder could not be opened.',
} as const;
