import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF conformance page. */
export const PDF_CONFORMANCE_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfConformance.page.eyebrow',
  titleLead: 'pdfConformance.page.titleLead',
  titleTail: 'pdfConformance.page.titleTail',
  sub: 'pdfConformance.page.sub',
  outputSub: 'pdfConformance.output.sub',
  actionIdle: 'pdfConformance.action.idle',
  actionOne: 'pdfConformance.action.one',
  actionMany: 'pdfConformance.action.many',
  actionBusy: 'pdfConformance.action.busy',
  helperAddOne: 'pdfConformance.helper.addOne',
};
