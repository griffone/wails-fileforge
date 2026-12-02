import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF stamp page. */
export const PDF_STAMP_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfStamp.page.eyebrow',
  titleLead: 'pdfStamp.page.titleLead',
  titleTail: 'pdfStamp.page.titleTail',
  sub: 'pdfStamp.page.sub',
  outputSub: 'pdfStamp.output.sub',
  actionIdle: 'pdfStamp.action.idle',
  actionOne: 'pdfStamp.action.one',
  actionMany: 'pdfStamp.action.many',
  actionBusy: 'pdfStamp.action.busy',
  helperAddOne: 'pdfStamp.helper.addOne',
};
