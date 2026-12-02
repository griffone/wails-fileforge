/**
 * PDF forms page: list, fill and lock AcroForm fields.
 */
export const pdfFormsEn = {
  'pdfForms.page.eyebrow': 'PDF · Forms',
  'pdfForms.page.titleLead': 'Read and fill',
  'pdfForms.page.titleTail': 'form fields',
  'pdfForms.page.sub':
    'Read the AcroForm fields, fill them by name, import a pdfcpu JSON form or fill a batch from CSV, then lock the result read-only.',
  'pdfForms.output.sub':
    'Fill writes a new PDF; list writes a form JSON sidecar. The input is never modified.',
  'pdfForms.action.idle': 'Add PDFs to continue',
  'pdfForms.action.one': 'Run forms operation',
  'pdfForms.action.many': 'Run forms operation on {count} PDFs',
  'pdfForms.action.busy': 'Working…',
  'pdfForms.action.readFields': 'Read fields',
  'pdfForms.helper.addOne': 'Add at least one PDF.',

  'pdfForms.mode.label': 'Operation',
  'pdfForms.mode.list': 'List fields',
  'pdfForms.mode.list.help': 'Writes <name>_form.json next to the PDF and shows the fields here.',
  'pdfForms.mode.fill': 'Fill fields',
  'pdfForms.mode.fill.help': 'Writes <name>_filled.pdf with the values below.',
  'pdfForms.mode.lock': 'Lock fields',
  'pdfForms.mode.lock.help':
    'Writes <name>_locked.pdf with every field read-only. The fields stay interactive containers.',
  'pdfForms.fields.title': 'Fields',
  'pdfForms.fields.sub': 'Read the fields first; the table uses the type each field declares.',
  'pdfForms.fields.empty': 'No fields read yet.',
  'pdfForms.fields.loading': 'Reading fields…',
  'pdfForms.fields.value': 'Value',
  'pdfForms.fields.flags': 'Flags',
  'pdfForms.fields.count': '{count} fields',
  'pdfForms.field.required': 'Required',
  'pdfForms.field.readOnly': 'Read-only',
  'pdfForms.field.options': 'Options: {options}',
  'pdfForms.field.page': 'Page {page}',
  'pdfForms.field.type.text': 'Text',
  'pdfForms.field.type.date': 'Date',
  'pdfForms.field.type.checkbox': 'Checkbox',
  'pdfForms.field.type.radio': 'Radio',
  'pdfForms.field.type.combo': 'Combo',
  'pdfForms.field.type.list': 'List',
  'pdfForms.fill.needValues': 'Enter at least one value, or import a form JSON.',
  'pdfForms.fill.lock': 'Lock the fields after filling',
  'pdfForms.fill.lock.help':
    'Every field becomes read-only in the same pass, not only the fields this request changed.',
  'pdfForms.lock.notice': 'Locking does not flatten the field appearances; use PDF Flatten for that.',

  'pdfForms.json.title': 'Form JSON',
  'pdfForms.json.sub':
    'Export the current values as pdfcpu form JSON, or paste a JSON document and import it into the table.',
  'pdfForms.json.export': 'Export values',
  'pdfForms.json.import': 'Import values',
  'pdfForms.json.placeholder': '{"header":{},"forms":[...]}',
  'pdfForms.json.exported': 'Form JSON exported.',
  'pdfForms.json.imported': 'Imported {count} values.',
  'pdfForms.json.invalid': 'That text is not a pdfcpu form JSON document.',
  'pdfForms.json.noFields': 'Read the fields before exporting values.',

  'pdfForms.csv.note':
    'Batch CSV: the first row is the header. A leading "file" column matches each row to an input by name; otherwise row N applies to input N. An empty cell or "-" leaves that field unchanged.',

  'pdfForms.badge.list': 'Read fields',
  'pdfForms.badge.fill': 'Fill fields',
  'pdfForms.badge.lock': 'Lock fields',
  'pdfForms.note.verification':
    'After filling, FileForge re-reads the output and compares every requested value field by field. It does not claim that a viewer renders the appearance the same way.',
} as const;
