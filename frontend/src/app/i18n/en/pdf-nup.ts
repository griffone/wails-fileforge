/**
 * PDF n-up page: several pages per sheet, with optional booklet imposition.
 */
export const pdfNupEn = {
  'pdfNup.page.eyebrow': 'PDF · N-up',
  'pdfNup.page.titleLead': 'More pages',
  'pdfNup.page.titleTail': 'per sheet',
  'pdfNup.page.sub':
    'Place 2, 4, 6, 8, 9 or 16 pages on one sheet, or impose a folded booklet with blank padding and the right page order.',
  'pdfNup.output.sub':
    'Every PDF is imposed on the chosen paper; the page count and the output size are verified.',
  'pdfNup.action.idle': 'Add PDFs to impose',
  'pdfNup.action.one': 'Impose PDF',
  'pdfNup.action.many': 'Impose {count} PDFs',
  'pdfNup.action.busy': 'Imposing…',
  'pdfNup.helper.addOne': 'Add at least one PDF.',

  'pdfNup.perSheet.label': 'Pages per sheet',
  'pdfNup.perSheet.value': '{count}-up',
  'pdfNup.perSheet.help':
    'Booklets support 2, 4, 6 or 8 pages per sheet. 9 and 16 are grid only.',
  'pdfNup.paper.label': 'Paper',
  'pdfNup.paper.A4': 'A4',
  'pdfNup.paper.Letter': 'Letter',
  'pdfNup.paper.A3': 'A3',
  'pdfNup.paper.A5': 'A5',
  'pdfNup.orientation.label': 'Orientation',
  'pdfNup.orientation.portrait': 'Portrait',
  'pdfNup.orientation.landscape': 'Landscape',
  'pdfNup.border.label': 'Draw cut lines',
  'pdfNup.border.help': 'Adds cell borders (grid) or fold and cut guides (booklet).',
  'pdfNup.booklet.label': 'Booklet imposition',
  'pdfNup.booklet.help':
    'Reorders the pages for a folded signature and pads the last sheet with blanks.',
  'pdfNup.binding.label': 'Binding',
  'pdfNup.binding.long': 'Long edge',
  'pdfNup.binding.short': 'Short edge',
  'pdfNup.binding.help': 'The edge the folded sheets are bound along.',
  'pdfNup.output.label': 'Output',
  'pdfNup.output.pages': '{count} pages',
  'pdfNup.output.unknown': 'Add PDFs to see the page count',
  'pdfNup.output.help':
    'Estimated from the inspected page counts; the server re-checks it.',
  'pdfNup.badge.value': '{count}-up',
  'pdfNup.badge.detail': '{paper} · {orientation}',
  'pdfNup.note.verification':
    'FileForge verifies the output page count and the paper size after imposing. It does not render the sheets to prove the content layout.',
} as const;
