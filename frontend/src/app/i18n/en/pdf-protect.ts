/**
 * PDF protect page: encryption, decryption and permissions.
 */
export const pdfProtectEn = {
  'pdfProtect.page.eyebrow': 'PDF · Protect',
  'pdfProtect.page.titleLead': 'Encrypt, unlock',
  'pdfProtect.page.titleTail': 'or set permissions',
  'pdfProtect.page.sub':
    'Apply AES encryption, remove encryption with the user password, or change print, copy, modify and annotate permissions.',
  'pdfProtect.output.sub':
    'Encrypt and permissions write <name>_protected.pdf; decrypt writes <name>_unlocked.pdf.',
  'pdfProtect.action.idle': 'Add PDFs to continue',
  'pdfProtect.action.one': 'Run protect',
  'pdfProtect.action.many': 'Run protect on {count} PDFs',
  'pdfProtect.action.busy': 'Working…',
  'pdfProtect.helper.addOne': 'Add at least one PDF.',

  'pdfProtect.mode.label': 'Operation',
  'pdfProtect.mode.encrypt': 'Encrypt',
  'pdfProtect.mode.encrypt.help': 'Adds a user password and the selected permission set.',
  'pdfProtect.mode.decrypt': 'Remove encryption',
  'pdfProtect.mode.decrypt.help': 'Requires the current user password. A wrong password is an error.',
  'pdfProtect.mode.permissions': 'Change permissions',
  'pdfProtect.mode.permissions.help':
    'Keeps the current passwords and rewrites the permission flags. pdfcpu requires the owner password.',

  'pdfProtect.encryption.label': 'Encryption',
  'pdfProtect.encryption.aes256': 'AES-256',
  'pdfProtect.encryption.aes128': 'AES-128',
  'pdfProtect.encryption.help': 'Both are AES; 256-bit is the default and the stronger choice.',

  'pdfProtect.password.user': 'User password',
  'pdfProtect.password.user.help': 'The password a reader asks for when opening the PDF.',
  'pdfProtect.password.confirm': 'Confirm user password',
  'pdfProtect.password.owner': 'Owner password',
  'pdfProtect.password.owner.help':
    'Optional when encrypting: empty means the user password is also the owner password. Required to change permissions.',
  'pdfProtect.password.notStored':
    'Passwords are used for this run only. FileForge does not store them, remember them between runs, write them to logs, history, job events or the MCP audit log.',
  'pdfProtect.password.required': 'Enter a user password.',
  'pdfProtect.password.confirmMismatch': 'The two user passwords do not match.',
  'pdfProtect.password.ownerRequired': 'Enter the owner password to change permissions.',

  'pdfProtect.permissions.label': 'Permissions',
  'pdfProtect.permissions.print': 'Allow printing',
  'pdfProtect.permissions.copy': 'Allow copying text and graphics',
  'pdfProtect.permissions.modify': 'Allow modifying the content',
  'pdfProtect.permissions.annotate': 'Allow annotations and form filling',
  'pdfProtect.permissions.help':
    'When none are selected the document denies all four. These are PDF flags, not a DRM system.',

  'pdfProtect.warning.permissions':
    'Permissions are advisory PDF flags. A conforming reader should honour them, but FileForge cannot force a specific reader or tool to.',
  'pdfProtect.warning.irreversible':
    'Keep the passwords somewhere safe. Without them the encrypted file cannot be opened again.',

  'pdfProtect.badge.encrypt': 'AES encryption',
  'pdfProtect.badge.decrypt': 'Remove encryption',
  'pdfProtect.badge.permissions': 'Permission flags',
  'pdfProtect.note.verification':
    'FileForge verifies the output: it must open only with the password, the page count must match, and the written permission bits are read back. It does not test a third-party reader.',
} as const;
