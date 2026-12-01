import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF n-up page. */
export const PDF_NUP_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfNup.page.eyebrow',
  titleLead: 'pdfNup.page.titleLead',
  titleTail: 'pdfNup.page.titleTail',
  sub: 'pdfNup.page.sub',
  outputSub: 'pdfNup.output.sub',
  actionIdle: 'pdfNup.action.idle',
  actionOne: 'pdfNup.action.one',
  actionMany: 'pdfNup.action.many',
  actionBusy: 'pdfNup.action.busy',
  helperAddOne: 'pdfNup.helper.addOne',
};
