import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF flatten page. */
export const PDF_FLATTEN_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfFlatten.page.eyebrow',
  titleLead: 'pdfFlatten.page.titleLead',
  titleTail: 'pdfFlatten.page.titleTail',
  sub: 'pdfFlatten.page.sub',
  outputSub: 'pdfFlatten.output.sub',
  actionIdle: 'pdfFlatten.action.idle',
  actionOne: 'pdfFlatten.action.one',
  actionMany: 'pdfFlatten.action.many',
  actionBusy: 'pdfFlatten.action.busy',
  helperAddOne: 'pdfFlatten.helper.addOne',
};
