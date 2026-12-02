import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the e-invoice inspector page. */
export const PDF_EINVOICE_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfEinvoice.page.eyebrow',
  titleLead: 'pdfEinvoice.page.titleLead',
  titleTail: 'pdfEinvoice.page.titleTail',
  sub: 'pdfEinvoice.page.sub',
  outputSub: 'pdfEinvoice.output.sub',
  actionIdle: 'pdfEinvoice.action.idle',
  actionOne: 'pdfEinvoice.action.one',
  actionMany: 'pdfEinvoice.action.many',
  actionBusy: 'pdfEinvoice.action.busy',
  helperAddOne: 'pdfEinvoice.helper.addOne',
};
