/**
 * PDF flatten page: field locking and Ghostscript annotation flattening.
 */
export const pdfFlattenEn = {
  'pdfFlatten.page.eyebrow': 'PDF · Flatten',
  'pdfFlatten.page.titleLead': 'Lock fields or',
  'pdfFlatten.page.titleTail': 'flatten annotations',
  'pdfFlatten.page.sub':
    'Choose exactly what happens: fields become read-only, or Ghostscript draws annotation appearances into the page and removes the annotation objects.',
  'pdfFlatten.output.sub': 'Writes <name>_flattened.pdf. The page count and dimensions are verified.',
  'pdfFlatten.action.idle': 'Add PDFs to continue',
  'pdfFlatten.action.one': 'Flatten PDF',
  'pdfFlatten.action.many': 'Flatten {count} PDFs',
  'pdfFlatten.action.busy': 'Flattening…',
  'pdfFlatten.helper.addOne': 'Add at least one PDF.',

  'pdfFlatten.mode.label': 'Mode',
  'pdfFlatten.mode.lock': 'Lock fields',
  'pdfFlatten.mode.lock.help':
    'pdfcpu marks every AcroForm field read-only. The fields remain interactive containers; nothing is baked into the page. Requires a PDF with form fields.',
  'pdfFlatten.mode.annotations': 'Visual flatten',
  'pdfFlatten.mode.annotations.help':
    'Ghostscript redraws the page with -dPreserveAnnots=false: annotation appearances become page content and the annotation objects are removed. Link and widget annotations are not preserved. This is a visual/print flatten.',
  'pdfFlatten.mode.both': 'Lock and visual flatten',
  'pdfFlatten.mode.both.help':
    'Locks the fields first, then runs the Ghostscript pass. The final PDF has no interactive fields and no annotation objects.',

  'pdfFlatten.note.honesty':
    'pdfcpu has no Acrobat-style AcroForm flatten (issue #1321). "Lock fields" never claims to flatten. "Visual flatten" is honest about redrawing the page through Ghostscript.',
  'pdfFlatten.note.verification':
    'FileForge verifies the page count and dimensions, that the annotation count is zero in a visual flatten, and that locked fields reopen as read-only. It does not OCR the result.',
  'pdfFlatten.badge.lock': 'Fields read-only',
  'pdfFlatten.badge.annotations': 'Visual flatten',
  'pdfFlatten.badge.both': 'Lock + visual flatten',

  'pdfFlatten.result.method.lock': 'Fields locked',
  'pdfFlatten.result.method.ghostscript': 'Annotations flattened visually',
  'pdfFlatten.result.method.lock+ghostscript': 'Fields locked, annotations flattened visually',
  'pdfFlatten.result.annotations': '{count} annotation objects left',
  'pdfFlatten.result.fields': '{count} form fields',
} as const;
