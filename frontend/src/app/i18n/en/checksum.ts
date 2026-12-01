export const checksumEn = {
  'checksum.eyebrow': 'Integrity',
  'checksum.titleLead': 'Hash and verify',
  'checksum.titleTail': 'every file',
  'checksum.sub':
    'Write sha256sum-compatible sidecars or check files against an existing checksum list. This runs entirely on your device.',
  'checksum.localBadge': 'Local only',

  'checksum.intake.title': 'Files',
  'checksum.intake.sub':
    'Up to 100 files per job. Every file is read in bounded chunks.',
  'checksum.intake.dropTitle': 'Drop files to hash',
  'checksum.intake.dropHint': 'Any file type. Nothing is uploaded.',
  'checksum.intake.dropAria': 'Add files to checksum',
  'checksum.intake.choose': 'Choose files',
  'checksum.intake.clear': 'Clear',
  'checksum.intake.limit': 'Up to {count} files per job.',
  'checksum.intake.overLimit':
    '{selected} files selected. Remove {over} to stay within the {limit}-file limit.',

  'checksum.notice.rejectedOne': '{name} skipped.',
  'checksum.notice.rejectedMany': '{count} files skipped.',
  'checksum.notice.duplicateOne': '{name} is already in the list.',
  'checksum.notice.duplicateMany': '{count} files are already in the list.',

  'checksum.options.title': 'Checksum options',
  'checksum.options.sub': 'Choose what to write or verify.',

  'checksum.mode.label': 'Mode',
  'checksum.mode.generate.label': 'Generate',
  'checksum.mode.generate.hint': 'Write a sidecar with each digest',
  'checksum.mode.verify.label': 'Verify',
  'checksum.mode.verify.hint': 'Check files against existing sidecars',

  'checksum.algorithm.label': 'Algorithm',
  'checksum.algorithm.help':
    'SHA-256 is the default. SHA-1 and MD5 exist for legacy checksum lists.',
  'checksum.algorithm.sha256.label': 'SHA-256',
  'checksum.algorithm.sha256.hint': 'Recommended',
  'checksum.algorithm.sha1.label': 'SHA-1',
  'checksum.algorithm.sha1.hint': 'Legacy',
  'checksum.algorithm.md5.label': 'MD5',
  'checksum.algorithm.md5.hint': 'Legacy',

  'checksum.sidecar.writeLabel': 'Write a sidecar file next to each file',
  'checksum.sidecar.writeHelp':
    'Named <name>.<algorithm> in sha256sum format, so `sha256sum -c` can check it.',
  'checksum.sidecar.offHelp': 'The digest is reported in the results only.',
  'checksum.sidecar.digestOnly': 'Digest only',
  'checksum.sidecar.explicitLabel': 'Checksum file',
  'checksum.sidecar.explicitHelp':
    'Leave empty to read <name>.<algorithm> next to each file.',
  'checksum.sidecar.choose': 'Choose checksum file',
  'checksum.sidecar.clear': 'Use the sidecar next to each file',

  'checksum.plan.title': 'Sidecars to write',
  'checksum.plan.sub': 'Review the sidecar files before running.',
  'checksum.plan.titleDigest': 'Files to hash',
  'checksum.plan.subDigest':
    'Nothing is written; every digest appears in the results.',
  'checksum.plan.titleVerify': 'Checksums to read',
  'checksum.plan.subVerify':
    'Each file is compared against these sidecars. Nothing is written.',
  'checksum.destination.original': 'Next to each original',
  'checksum.destination.convention': 'Next to each file (default)',

  'checksum.badge.summary': '{value} · {detail}',

  'checksum.action.idle': 'Generate checksums',
  'checksum.action.generateOne': 'Generate checksum',
  'checksum.action.generateMany': 'Generate {count} checksums',
  'checksum.action.verify': 'Verify checksums',
  'checksum.action.verifyOne': 'Verify checksum',
  'checksum.action.verifyMany': 'Verify {count} checksums',
  'checksum.action.busy': 'Working…',
  'checksum.action.cancel': 'Cancel',

  'checksum.helper.addFile':
    'Add files to compute or verify their checksums.',
  'checksum.helper.overLimit':
    'Remove files to stay within the per-job limit.',

  'checksum.status.waiting': 'Queued…',
  'checksum.error.start': "Couldn't start the checksum job.",
  'checksum.error.plan': "Couldn't build the checksum plan.",
  'checksum.error.inspect': "Couldn't read the selected files.",
  'checksum.error.status': 'The job status is unavailable.',
  'checksum.error.cancel': "Couldn't cancel the job.",
  'checksum.error.openFile': "Couldn't open the file.",
  'checksum.error.openFolder': "Couldn't reveal the file.",

  'checksum.results.title': 'Digests',
  'checksum.results.sub': 'Every digest below was recomputed by the verifier.',
  'checksum.results.aria': 'Per-file checksums',
  'checksum.results.copy': 'Copy digest for {name}',
  'checksum.results.copied': 'Digest copied.',
  'checksum.results.copyFailed': "Couldn't copy the digest.",
  'checksum.results.expected': 'Expected {digest}',
  'checksum.results.verified': 'Verified',
  'checksum.results.mismatch': 'Mismatch',
  'checksum.results.failed': 'Failed',
} as const;
