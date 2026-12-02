import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF forms page. */
export const PDF_FORMS_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfForms.page.eyebrow',
  titleLead: 'pdfForms.page.titleLead',
  titleTail: 'pdfForms.page.titleTail',
  sub: 'pdfForms.page.sub',
  outputSub: 'pdfForms.output.sub',
  actionIdle: 'pdfForms.action.idle',
  actionOne: 'pdfForms.action.one',
  actionMany: 'pdfForms.action.many',
  actionBusy: 'pdfForms.action.busy',
  helperAddOne: 'pdfForms.helper.addOne',
};
