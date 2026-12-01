import { JobError } from './wails';
import type { TranslationKey } from '../i18n';

export type ToolErrorAction =
  | 'retry'
  | 'chooseFolder'
  | 'changeName'
  | 'changeFormat'
  | 'installDependency'
  | 'none';

export type ToolErrorKind =
  | 'outputExists'
  | 'outputDirUnusable'
  | 'inputNotFound'
  | 'formatUnsupported'
  | 'dependencyMissing'
  | 'cancelled'
  | 'noBookmarks'
  | 'protectedInput'
  | 'checksumMismatch'
  | 'offline'
  | 'sidecarMissing'
  | 'sidecarInvalid'
  | 'unclassified'
  | 'generic';

export interface ToolErrorCopy {
  kind: ToolErrorKind;
  title: string;
  description: string;
  action: ToolErrorAction;
  technical?: string;
}

type ToolErrorSeed = Omit<ToolErrorCopy, 'technical'>;

const OUTPUT_EXISTS: ToolErrorSeed = {
  kind: 'outputExists',
  title: 'A file with that name already exists.',
  description:
    "FileForge won't overwrite it. Choose another name or folder.",
  action: 'changeName',
};

const OUTPUT_DIR_UNUSABLE: ToolErrorSeed = {
  kind: 'outputDirUnusable',
  title: "That folder can't be used.",
  description: 'Choose a folder you can write to.',
  action: 'chooseFolder',
};

const INPUT_NOT_FOUND: ToolErrorSeed = {
  kind: 'inputNotFound',
  title: "That file couldn't be found.",
  description: 'It may have been moved or deleted. Add it again.',
  action: 'none',
};

const FORMAT_UNSUPPORTED: ToolErrorSeed = {
  kind: 'formatUnsupported',
  title: "That format isn't supported.",
  description: 'Choose a supported format or a different file.',
  action: 'changeFormat',
};

const DEPENDENCY_MISSING: ToolErrorSeed = {
  kind: 'dependencyMissing',
  title: 'A required tool is missing.',
  description: 'Install the missing dependency and try again.',
  action: 'installDependency',
};

const CANCELLED: ToolErrorSeed = {
  kind: 'cancelled',
  title: 'Cancelled.',
  description: 'No files were changed.',
  action: 'none',
};

const NO_BOOKMARKS: ToolErrorSeed = {
  kind: 'noBookmarks',
  title: 'This PDF has no bookmarks.',
  description:
    'Choose Every page, Page ranges, Selected pages or Pages per file instead.',
  action: 'none',
};

const PROTECTED_INPUT: ToolErrorSeed = {
  kind: 'protectedInput',
  title: 'This PDF is password-protected.',
  description:
    'Open it once with the password, save an unlocked copy, and add that file instead.',
  action: 'none',
};

/**
 * A digest that does not match is deterministic: the bytes on disk are not the
 * bytes the checksum file describes. Retrying the same input cannot fix it, so
 * the copy offers no retry action.
 */
const OFFLINE: ToolErrorSeed = {
  kind: 'offline',
  title: 'Offline mode blocked this action.',
  description: 'Turn off Offline mode in Settings → Privacy to allow the request.',
  action: 'none',
};

const CHECKSUM_MISMATCH: ToolErrorSeed = {
  kind: 'checksumMismatch',
  title: 'Checksum mismatch.',
  description:
    'This file does not match the expected digest. It may have changed or be damaged.',
  action: 'none',
};

const SIDECAR_MISSING: ToolErrorSeed = {
  kind: 'sidecarMissing',
  title: 'No checksum file was found.',
  description:
    'Generate a sidecar first, or choose the checksum file that lists these files.',
  action: 'none',
};

const SIDECAR_INVALID: ToolErrorSeed = {
  kind: 'sidecarInvalid',
  title: "That checksum file can't be used.",
  description:
    'It has no usable digest line for this file. Choose another checksum file.',
  action: 'none',
};

/**
 * The backend returns ERROR_UNCLASSIFIED when no canonical family applies. It is
 * explicitly deterministic: never promise a retry, because the job engine will
 * not try again automatically.
 */
const UNCLASSIFIED: ToolErrorSeed = {
  kind: 'unclassified',
  title: 'This error was not classified.',
  description:
    'Open Details for the technical cause. FileForge will not retry it automatically.',
  action: 'none',
};

const GENERIC_DESCRIPTION =
  'Try again. If it keeps happening, open Details.';

const OUTPUT_EXISTS_CODES = [
  '*OUTPUT_EXISTS',
  '*OUTPUT_ALREADY_EXISTS',
  '*OUTPUT_COLLIDES_INPUT',
  'IMAGE_OUTPUT_SAME_AS_INPUT',
  '*OUTPUT_SAME_AS_INPUT',
];

const OUTPUT_DIR_CODES = [
  '*OUTPUT_DIR_NOT_FOUND',
  '*OUTPUT_DIR_NOT_DIRECTORY',
  '*OUTPUT_DIR_NOT_WRITABLE',
  '*OUTPUT_DIR_INVALID',
];

const INPUT_NOT_FOUND_CODES = ['*INPUT_NOT_FOUND', '*NOT_FOUND'];

const FORMAT_CODES = [
  '*UNSUPPORTED',
  '*UNSUPPORTED_FORMAT',
  '*FORMAT_INVALID',
  '*FORMAT_MISMATCH',
];

const DEPENDENCY_CODES = [
  'RUNTIME_DEP_MISSING',
  '*RUNTIME*',
  '*DEPENDENCY*',
];

const CANCELLED_CODES = [
  'CANCELLED_BY_USER',
  '*CANCELLED*',
  '*CANCELED*',
];

const UNCLASSIFIED_CODES = ['ERROR_UNCLASSIFIED'];

/**
 * Checksum failures are resolved by detail code before the generic patterns:
 * `*MISSING` and `*INVALID` are handled by other seeds, but these three carry
 * specific recovery copy.
 */
const CHECKSUM_MISMATCH_CODES = ['CHECKSUM_MISMATCH'];
const SIDECAR_MISSING_CODES = ['CHECKSUM_SIDECAR_MISSING'];
const SIDECAR_INVALID_CODES = [
  'CHECKSUM_SIDECAR_INVALID',
  'CHECKSUM_SIDECAR_ENTRY_MISSING',
  'CHECKSUM_SIDECAR_PATH_INVALID',
];

function globMatch(value: string, pattern: string): boolean {
  if (pattern.startsWith('*') && pattern.endsWith('*') && pattern.length > 2) {
    return value.includes(pattern.slice(1, -1));
  }
  if (pattern.startsWith('*')) {
    return value.endsWith(pattern.slice(1));
  }
  if (pattern.endsWith('*')) {
    return value.startsWith(pattern.slice(0, -1));
  }
  return value === pattern;
}

function matchesAny(value: string, patterns: string[]): boolean {
  return patterns.some((pattern) => globMatch(value, pattern));
}

function seedForCode(code: string): ToolErrorSeed | null {
  if (matchesAny(code, ['NETWORK_OFFLINE'])) {
    return OFFLINE;
  }
  if (matchesAny(code, CHECKSUM_MISMATCH_CODES)) {
    return CHECKSUM_MISMATCH;
  }
  if (matchesAny(code, SIDECAR_MISSING_CODES)) {
    return SIDECAR_MISSING;
  }
  if (matchesAny(code, SIDECAR_INVALID_CODES)) {
    return SIDECAR_INVALID;
  }
  if (matchesAny(code, UNCLASSIFIED_CODES)) {
    return UNCLASSIFIED;
  }
  if (matchesAny(code, ['*PROTECTED*'])) {
    return PROTECTED_INPUT;
  }
  if (matchesAny(code, OUTPUT_EXISTS_CODES)) {
    return OUTPUT_EXISTS;
  }
  if (matchesAny(code, OUTPUT_DIR_CODES)) {
    return OUTPUT_DIR_UNUSABLE;
  }
  if (matchesAny(code, INPUT_NOT_FOUND_CODES)) {
    return INPUT_NOT_FOUND;
  }
  if (matchesAny(code, ['*NO_BOOKMARKS*'])) {
    return NO_BOOKMARKS;
  }
  if (matchesAny(code, FORMAT_CODES)) {
    return FORMAT_UNSUPPORTED;
  }
  if (matchesAny(code, DEPENDENCY_CODES)) {
    return DEPENDENCY_MISSING;
  }
  if (matchesAny(code, CANCELLED_CODES)) {
    return CANCELLED;
  }
  return null;
}

function seedForMessage(message: string): ToolErrorSeed | null {
  if (/already exists|overwrite|same as (the )?input/i.test(message)) {
    return OUTPUT_EXISTS;
  }
  if (
    /output (directory|folder)|not a directory|permission denied|access denied|read-only file system|not writable|no such directory/i.test(
      message,
    )
  ) {
    return OUTPUT_DIR_UNUSABLE;
  }
  if (/no such file|not found|does not exist|missing input/i.test(message)) {
    return INPUT_NOT_FOUND;
  }
  if (
    /unsupported|invalid format|format (mismatch|not supported)|unknown format/i.test(
      message,
    )
  ) {
    return FORMAT_UNSUPPORTED;
  }
  if (/cancell?ed|aborted by user/i.test(message)) {
    return CANCELLED;
  }
  if (
    /runtime|dependenc|not installed|ffmpeg not found/i.test(
      message,
    )
  ) {
    return DEPENDENCY_MISSING;
  }
  return null;
}

/**
 * Raw OS/ffmpeg/Go messages contain paths, exec output or stack traces. Those
 * should never be the primary explanation; the Details disclosure keeps them.
 */
export function looksTechnicalMessage(message: string): boolean {
  if (!message) {
    return false;
  }
  if (/\b(exec|execve|exit status|ffmpeg|ghostscript|panic|goroutine)\b/i.test(message)) {
    return true;
  }
  if (/(^|[\s("'`])(?:\/(?:[^\s/]+\/)+|[a-zA-Z]:\\[^\s]*)/.test(message)) {
    return true;
  }
  return message.length > 220;
}

/**
 * Turns a backend JobError into plain-language copy with a recovery action.
 * Resolution order: detail_code, canonical code, then message patterns.
 */
export function describeToolError(
  error?: JobError | null,
  fallback?: string,
): ToolErrorCopy {
  const message =
    typeof error?.message === 'string' ? error.message.trim() : '';
  const codes = [error?.detail_code, error?.code].filter(
    (code): code is string =>
      typeof code === 'string' && code.trim().length > 0,
  );

  const technical = [
    ...new Set(
      [...codes, message].filter((part): part is string => !!part),
    ),
  ].join(' · ');

  for (const code of codes) {
    const seed = seedForCode(code.trim().toUpperCase());
    if (seed) {
      return { ...seed, technical: technical || undefined };
    }
  }

  if (message) {
    const seed = seedForMessage(message);
    if (seed) {
      return { ...seed, technical: technical || undefined };
    }
  }

  const fallbackText = typeof fallback === 'string' ? fallback.trim() : '';
  const description =
    message && !looksTechnicalMessage(message)
      ? message
      : fallbackText || GENERIC_DESCRIPTION;

  return {
    kind: 'generic',
    title: 'Something went wrong.',
    description,
    action: 'retry',
    technical: technical || fallbackText || undefined,
  };
}

/**
 * Swaps the plain-language title and description for translated copy.
 *
 * Generic errors keep their description: it is either a backend message or a
 * caller fallback and is treated as technical detail. Recovery actions and the
 * technical trail are locale-independent and pass through untouched.
 */
export function localizeToolError(
  translate: (key: TranslationKey) => string,
  copy: ToolErrorCopy,
): ToolErrorCopy {
  const title = translate(`toolError.${copy.kind}.title` as TranslationKey);
  const description =
    copy.kind === 'generic'
      ? copy.description
      : translate(`toolError.${copy.kind}.description` as TranslationKey);

  return { ...copy, title, description };
}
