export const toolErrorEn = {
  'toolError.outputExists.title': 'A file with that name already exists.',
  'toolError.outputExists.description':
    "FileForge won't overwrite it. Choose another name or folder.",
  'toolError.outputDirUnusable.title': "That folder can't be used.",
  'toolError.outputDirUnusable.description':
    'Choose a folder you can write to.',
  'toolError.inputNotFound.title': "That file couldn't be found.",
  'toolError.inputNotFound.description':
    'It may have been moved or deleted. Add it again.',
  'toolError.formatUnsupported.title': "That format isn't supported.",
  'toolError.formatUnsupported.description':
    'Choose a supported format or a different file.',
  'toolError.offline.title': 'Offline mode blocked this action.',
  'toolError.offline.description': 'Turn off Offline mode in Settings → Privacy to allow the request.',
  'toolError.dependencyMissing.title': 'A required tool is missing.',
  'toolError.dependencyMissing.description':
    'Install the missing dependency and try again.',
  'toolError.protectedInput.title': 'This PDF is password-protected.',
  'toolError.protectedInput.description':
    'Open it once with the password, save an unlocked copy, and add that file instead.',
  'toolError.cancelled.title': 'Cancelled.',
  'toolError.cancelled.description': 'No files were changed.',
  'toolError.noBookmarks.title': 'This PDF has no bookmarks.',
  'toolError.noBookmarks.description':
    'Choose Every page, Page ranges, Selected pages or Pages per file instead.',
  'toolError.unclassified.title': 'This error was not classified.',
  'toolError.unclassified.description':
    'Open Details for the technical cause. FileForge will not retry it automatically.',
  'toolError.checksumMismatch.title': 'Checksum mismatch.',
  'toolError.checksumMismatch.description':
    'This file does not match the expected digest. It may have changed or be damaged.',
  'toolError.sidecarMissing.title': 'No checksum file was found.',
  'toolError.sidecarMissing.description':
    'Generate a sidecar first, or choose the checksum file that lists these files.',
  'toolError.sidecarInvalid.title': "That checksum file can't be used.",
  'toolError.sidecarInvalid.description':
    'It has no usable digest line for this file. Choose another checksum file.',
  'toolError.generic.title': 'Something went wrong.',
} as const;
