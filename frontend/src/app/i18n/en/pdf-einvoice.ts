/**
 * E-invoice inspector page: Factur-X and ZUGFeRD structural inspection.
 */
export const pdfEinvoiceEn = {
  'pdfEinvoice.page.eyebrow': 'PDF · E-Invoice',
  'pdfEinvoice.page.titleLead': 'Inspect Factur-X and',
  'pdfEinvoice.page.titleTail': 'ZUGFeRD invoices',
  'pdfEinvoice.page.sub':
    'Read the CII invoice embedded in a PDF: profile, parties, line items, tax breakdown and totals. The result is a structural inspection, not an EN 16931 certification.',
  'pdfEinvoice.output.sub':
    'Writes <name>_invoice.json next to the PDF. The input PDF is never modified.',
  'pdfEinvoice.action.idle': 'Add PDFs to continue',
  'pdfEinvoice.action.one': 'Inspect e-invoice',
  'pdfEinvoice.action.many': 'Inspect e-invoices on {count} PDFs',
  'pdfEinvoice.action.busy': 'Working…',
  'pdfEinvoice.helper.addOne': 'Add at least one PDF.',
  'pdfEinvoice.badge': 'JSON report',

  'pdfEinvoice.note.structural':
    'Structural and arithmetic inspection only; this is not an EN 16931 or Schematron certification.',

  'pdfEinvoice.results.title': 'Results',
  'pdfEinvoice.results.sub':
    'The parsed invoice, its totals, and every check with the numbers it used.',
  'pdfEinvoice.results.verdict.valid': 'Arithmetic consistent',
  'pdfEinvoice.results.verdict.invalid': 'Checks failed',
  'pdfEinvoice.results.meta': '{profile} · {attachment}',
  'pdfEinvoice.results.invoice': 'Invoice',
  'pdfEinvoice.results.number': 'Invoice number',
  'pdfEinvoice.results.issueDate': 'Issue date',
  'pdfEinvoice.results.seller': 'Seller',
  'pdfEinvoice.results.buyer': 'Buyer',
  'pdfEinvoice.results.currency': 'Currency',
  'pdfEinvoice.results.profile': 'Profile',
  'pdfEinvoice.results.totals': 'Totals',
  'pdfEinvoice.results.lineTotal': 'Line total',
  'pdfEinvoice.results.taxBasis': 'Tax basis',
  'pdfEinvoice.results.taxTotal': 'Tax total',
  'pdfEinvoice.results.grandTotal': 'Grand total',
  'pdfEinvoice.results.prepaid': 'Prepaid',
  'pdfEinvoice.results.duePayable': 'Due payable',
  'pdfEinvoice.results.taxes': 'Tax breakdown',
  'pdfEinvoice.results.lines': 'Line items',
  'pdfEinvoice.results.checks': 'Checks',
  'pdfEinvoice.results.check': 'Check',
  'pdfEinvoice.results.status': 'Status',
  'pdfEinvoice.results.reason': 'Reason',
  'pdfEinvoice.results.checkNumbers': 'Expected {expected} · actual {actual}',

  'pdfEinvoice.tax.category': 'Category',
  'pdfEinvoice.tax.rate': 'Rate',
  'pdfEinvoice.tax.basis': 'Basis',
  'pdfEinvoice.tax.calculated': 'Calculated',
  'pdfEinvoice.line.id': 'Line',
  'pdfEinvoice.line.name': 'Description',
  'pdfEinvoice.line.quantity': 'Quantity',
  'pdfEinvoice.line.unitPrice': 'Unit price',
  'pdfEinvoice.line.total': 'Line total',

  'pdfEinvoice.pdfa3.present': 'PDF/A-3 wrapper',
  'pdfEinvoice.pdfa3.missing': 'No PDF/A-3 wrapper',

  'pdfEinvoice.profile.minimum': 'MINIMUM',
  'pdfEinvoice.profile.basic-wl': 'BASIC WL',
  'pdfEinvoice.profile.basic': 'BASIC',
  'pdfEinvoice.profile.en16931': 'EN 16931',
  'pdfEinvoice.profile.extended': 'EXTENDED',
  'pdfEinvoice.profile.unknown': 'Unknown',

  'pdfEinvoice.status.pass': 'Pass',
  'pdfEinvoice.status.fail': 'Fail',
  'pdfEinvoice.status.warn': 'Warn',
} as const;
