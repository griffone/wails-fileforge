import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF protect page. */
export const PDF_PROTECT_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfProtect.page.eyebrow',
  titleLead: 'pdfProtect.page.titleLead',
  titleTail: 'pdfProtect.page.titleTail',
  sub: 'pdfProtect.page.sub',
  outputSub: 'pdfProtect.output.sub',
  actionIdle: 'pdfProtect.action.idle',
  actionOne: 'pdfProtect.action.one',
  actionMany: 'pdfProtect.action.many',
  actionBusy: 'pdfProtect.action.busy',
  helperAddOne: 'pdfProtect.helper.addOne',
};
