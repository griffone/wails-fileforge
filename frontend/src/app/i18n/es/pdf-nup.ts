/**
 * Página N-up de PDF: varias páginas por hoja, con imposición de folleto.
 */
export const pdfNupEs = {
  'pdfNup.page.eyebrow': 'PDF · N-up',
  'pdfNup.page.titleLead': 'Más páginas',
  'pdfNup.page.titleTail': 'por hoja',
  'pdfNup.page.sub':
    'Coloca 2, 4, 6, 8, 9 o 16 páginas en una hoja, o impone un folleto plegado con relleno en blanco y el orden correcto.',
  'pdfNup.output.sub':
    'Cada PDF se impone en el papel elegido; se verifican la cantidad de páginas y el tamaño de salida.',
  'pdfNup.action.idle': 'Agrega PDFs para imponer',
  'pdfNup.action.one': 'Imponer PDF',
  'pdfNup.action.many': 'Imponer {count} PDFs',
  'pdfNup.action.busy': 'Imponiendo…',
  'pdfNup.helper.addOne': 'Agrega al menos un PDF.',

  'pdfNup.perSheet.label': 'Páginas por hoja',
  'pdfNup.perSheet.value': '{count} por hoja',
  'pdfNup.perSheet.help':
    'Los folletos admiten 2, 4, 6 u 8 páginas por hoja. 9 y 16 son solo para grilla.',
  'pdfNup.paper.label': 'Papel',
  'pdfNup.paper.A4': 'A4',
  'pdfNup.paper.Letter': 'Letter',
  'pdfNup.paper.A3': 'A3',
  'pdfNup.paper.A5': 'A5',
  'pdfNup.orientation.label': 'Orientación',
  'pdfNup.orientation.portrait': 'Vertical',
  'pdfNup.orientation.landscape': 'Horizontal',
  'pdfNup.border.label': 'Dibujar líneas de corte',
  'pdfNup.border.help':
    'Agrega bordes de celda (grilla) o guías de plegado y corte (folleto).',
  'pdfNup.booklet.label': 'Imposición de folleto',
  'pdfNup.booklet.help':
    'Reordena las páginas para un pliego plegado y rellena la última hoja con páginas en blanco.',
  'pdfNup.binding.label': 'Encuadernado',
  'pdfNup.binding.long': 'Borde largo',
  'pdfNup.binding.short': 'Borde corto',
  'pdfNup.binding.help': 'El borde por el que se encuadernan los pliegos.',
  'pdfNup.output.label': 'Salida',
  'pdfNup.output.pages': '{count} páginas',
  'pdfNup.output.unknown': 'Agrega PDFs para ver la cantidad de páginas',
  'pdfNup.output.help':
    'Se estima con las páginas inspeccionadas; el servidor lo vuelve a comprobar.',
  'pdfNup.badge.value': '{count} por hoja',
  'pdfNup.badge.detail': '{paper} · {orientation}',
  'pdfNup.note.verification':
    'FileForge verifica la cantidad de páginas y el tamaño del papel después de imponer. No renderiza las hojas para demostrar la disposición del contenido.',
} as const;
