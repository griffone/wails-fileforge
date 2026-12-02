/**
 * Página de formularios PDF: listar, rellenar y bloquear campos AcroForm.
 */
export const pdfFormsEs = {
  'pdfForms.page.eyebrow': 'PDF · Formularios',
  'pdfForms.page.titleLead': 'Leer y rellenar',
  'pdfForms.page.titleTail': 'campos de formulario',
  'pdfForms.page.sub':
    'Lee los campos AcroForm, rellénalos por nombre, importa un formulario JSON de pdfcpu o rellena un lote desde CSV, y luego bloquea el resultado como solo lectura.',
  'pdfForms.output.sub':
    'Rellenar crea un PDF nuevo; listar escribe un archivo JSON auxiliar. El PDF original nunca se modifica.',
  'pdfForms.action.idle': 'Agrega PDFs para continuar',
  'pdfForms.action.one': 'Ejecutar operación de formulario',
  'pdfForms.action.many': 'Ejecutar operación en {count} PDFs',
  'pdfForms.action.busy': 'Procesando…',
  'pdfForms.action.readFields': 'Leer campos',
  'pdfForms.helper.addOne': 'Agrega al menos un PDF.',

  'pdfForms.mode.label': 'Operación',
  'pdfForms.mode.list': 'Listar campos',
  'pdfForms.mode.list.help': 'Escribe <nombre>_form.json junto al PDF y muestra los campos aquí.',
  'pdfForms.mode.fill': 'Rellenar campos',
  'pdfForms.mode.fill.help': 'Escribe <nombre>_filled.pdf con los valores indicados.',
  'pdfForms.mode.lock': 'Bloquear campos',
  'pdfForms.mode.lock.help':
    'Escribe <nombre>_locked.pdf con todos los campos como solo lectura. Los campos siguen siendo contenedores interactivos.',
  'pdfForms.fields.title': 'Campos',
  'pdfForms.fields.sub': 'Lee los campos primero; la tabla usa el tipo que declara cada campo.',
  'pdfForms.fields.empty': 'Todavía no se leyeron campos.',
  'pdfForms.fields.loading': 'Leyendo campos…',
  'pdfForms.fields.value': 'Valor',
  'pdfForms.fields.flags': 'Indicadores',
  'pdfForms.fields.count': '{count} campos',
  'pdfForms.field.required': 'Obligatorio',
  'pdfForms.field.readOnly': 'Solo lectura',
  'pdfForms.field.options': 'Opciones: {options}',
  'pdfForms.field.page': 'Página {page}',
  'pdfForms.field.type.text': 'Texto',
  'pdfForms.field.type.date': 'Fecha',
  'pdfForms.field.type.checkbox': 'Casilla',
  'pdfForms.field.type.radio': 'Opción única',
  'pdfForms.field.type.combo': 'Lista desplegable',
  'pdfForms.field.type.list': 'Lista',
  'pdfForms.fill.needValues': 'Ingresa al menos un valor, o importa un JSON de formulario.',
  'pdfForms.fill.lock': 'Bloquear los campos después de rellenar',
  'pdfForms.fill.lock.help':
    'Todos los campos quedan como solo lectura en la misma pasada, no solo los que cambió esta solicitud.',
  'pdfForms.lock.notice':
    'Bloquear no aplana la apariencia de los campos; para eso usa PDF Flatten.',

  'pdfForms.json.title': 'JSON del formulario',
  'pdfForms.json.sub':
    'Exporta los valores actuales como JSON de formulario de pdfcpu, o pega un documento JSON e impórtalo en la tabla.',
  'pdfForms.json.export': 'Exportar valores',
  'pdfForms.json.import': 'Importar valores',
  'pdfForms.json.placeholder': '{"header":{},"forms":[...]}',
  'pdfForms.json.exported': 'JSON del formulario exportado.',
  'pdfForms.json.imported': 'Se importaron {count} valores.',
  'pdfForms.json.invalid': 'Ese texto no es un documento JSON de formulario de pdfcpu.',
  'pdfForms.json.noFields': 'Lee los campos antes de exportar valores.',

  'pdfForms.csv.note':
    'CSV por lote: la primera fila es el encabezado. Una primera columna "file" asocia cada fila a una entrada por nombre; si no, la fila N corresponde a la entrada N. Una celda vacía o "-" deja ese campo sin cambios.',

  'pdfForms.badge.list': 'Listar campos',
  'pdfForms.badge.fill': 'Rellenar campos',
  'pdfForms.badge.lock': 'Bloquear campos',
  'pdfForms.note.verification':
    'Después de rellenar, FileForge vuelve a leer la salida y compara cada valor solicitado campo por campo. No afirma que un visor renderice la apariencia de la misma manera.',
} as const;
