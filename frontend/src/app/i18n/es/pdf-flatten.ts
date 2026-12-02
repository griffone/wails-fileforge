/**
 * Página de aplanado PDF: bloqueo de campos y aplanado visual de anotaciones.
 */
export const pdfFlattenEs = {
  'pdfFlatten.page.eyebrow': 'PDF · Aplanar',
  'pdfFlatten.page.titleLead': 'Bloquear campos o',
  'pdfFlatten.page.titleTail': 'aplanar anotaciones',
  'pdfFlatten.page.sub':
    'Elige exactamente qué ocurre: los campos quedan como solo lectura, o Ghostscript dibuja las apariencias de las anotaciones en la página y elimina los objetos de anotación.',
  'pdfFlatten.output.sub': 'Escribe <nombre>_flattened.pdf. Se verifican la cantidad de páginas y las dimensiones.',
  'pdfFlatten.action.idle': 'Agrega PDFs para continuar',
  'pdfFlatten.action.one': 'Aplanar PDF',
  'pdfFlatten.action.many': 'Aplanar {count} PDFs',
  'pdfFlatten.action.busy': 'Aplanando…',
  'pdfFlatten.helper.addOne': 'Agrega al menos un PDF.',

  'pdfFlatten.mode.label': 'Modo',
  'pdfFlatten.mode.lock': 'Bloquear campos',
  'pdfFlatten.mode.lock.help':
    'pdfcpu marca todos los campos AcroForm como solo lectura. Los campos siguen siendo contenedores interactivos; nada se integra en la página. Requiere un PDF con campos de formulario.',
  'pdfFlatten.mode.annotations': 'Aplanado visual',
  'pdfFlatten.mode.annotations.help':
    'Ghostscript redibuja la página con -dPreserveAnnots=false: las apariencias de las anotaciones pasan al contenido y los objetos de anotación se eliminan. Las anotaciones de enlace y de widget no se conservan. Es un aplanado visual/de impresión.',
  'pdfFlatten.mode.both': 'Bloquear y aplanar visualmente',
  'pdfFlatten.mode.both.help':
    'Bloquea los campos primero y luego ejecuta la pasada de Ghostscript. El PDF final no tiene campos interactivos ni objetos de anotación.',

  'pdfFlatten.note.honesty':
    'pdfcpu no tiene un aplanado AcroForm estilo Acrobat (issue #1321). "Bloquear campos" nunca afirma aplanar. "Aplanado visual" es explícito sobre el redibujado con Ghostscript.',
  'pdfFlatten.note.verification':
    'FileForge verifica la cantidad de páginas y las dimensiones, que el conteo de anotaciones sea cero en un aplanado visual, y que los campos bloqueados se reabran como solo lectura. No aplica OCR al resultado.',
  'pdfFlatten.badge.lock': 'Campos como solo lectura',
  'pdfFlatten.badge.annotations': 'Aplanado visual',
  'pdfFlatten.badge.both': 'Bloqueo + aplanado visual',

  'pdfFlatten.result.method.lock': 'Campos bloqueados',
  'pdfFlatten.result.method.ghostscript': 'Anotaciones aplanadas visualmente',
  'pdfFlatten.result.method.lock+ghostscript': 'Campos bloqueados y anotaciones aplanadas visualmente',
  'pdfFlatten.result.annotations': 'Quedan {count} objetos de anotación',
  'pdfFlatten.result.fields': '{count} campos de formulario',
} as const;
