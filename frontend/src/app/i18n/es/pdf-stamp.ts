/**
 * Página de sellos PDF: números de página, numeración Bates, marcas de agua e
 * imágenes selladas.
 */
export const pdfStampEs = {
  'pdfStamp.page.eyebrow': 'PDF · Sello',
  'pdfStamp.page.titleLead': 'Números de página,',
  'pdfStamp.page.titleTail': 'Bates y sellos',
  'pdfStamp.page.sub':
    'Numera páginas, agrega una secuencia Bates, aplica una marca de agua o coloca una firma. El texto sigue siendo vectorial; la verificación comprueba la estructura, no hace OCR.',
  'pdfStamp.output.sub':
    'Cada PDF conserva sus páginas y su tamaño; el sello se dibuja en las páginas elegidas.',
  'pdfStamp.action.idle': 'Agrega PDFs para sellar',
  'pdfStamp.action.one': 'Sellar PDF',
  'pdfStamp.action.many': 'Sellar {count} PDFs',
  'pdfStamp.action.busy': 'Sellando…',
  'pdfStamp.helper.addOne': 'Agrega al menos un PDF.',
  'pdfStamp.badge.allPages': 'Todas las páginas',

  'pdfStamp.field.mode': 'Modo',
  'pdfStamp.mode.pageNumbers.label': 'Números de página',
  'pdfStamp.mode.pageNumbers.hint': '%p y %P',
  'pdfStamp.mode.bates.label': 'Bates',
  'pdfStamp.mode.bates.hint': 'Numeración legal secuencial',
  'pdfStamp.mode.watermark.label': 'Marca de agua',
  'pdfStamp.mode.watermark.hint': 'Texto o imagen detrás',
  'pdfStamp.mode.imageStamp.label': 'Sello de imagen',
  'pdfStamp.mode.imageStamp.hint': 'Firma encima',

  'pdfStamp.field.anchor': 'Posición',
  'pdfStamp.field.anchorHelp':
    'La marca se ubica en la esquina o el borde elegido de la página.',
  'pdfStamp.anchor.tl': 'Arriba a la izquierda',
  'pdfStamp.anchor.tc': 'Arriba al centro',
  'pdfStamp.anchor.tr': 'Arriba a la derecha',
  'pdfStamp.anchor.l': 'Izquierda',
  'pdfStamp.anchor.c': 'Centro',
  'pdfStamp.anchor.r': 'Derecha',
  'pdfStamp.anchor.bl': 'Abajo a la izquierda',
  'pdfStamp.anchor.bc': 'Abajo al centro',
  'pdfStamp.anchor.br': 'Abajo a la derecha',

  'pdfStamp.example.label': 'Ejemplo',
  'pdfStamp.example.noImage': 'Elige una imagen',

  'pdfStamp.field.textFormat': 'Formato del texto',
  'pdfStamp.field.textFormatPlaceholder': 'Página %p de %P',
  'pdfStamp.field.textFormatHelp':
    '%p es el número de página y %P el total. El texto sin marcadores se imprime igual en cada página elegida.',
  'pdfStamp.format.required':
    'Escribe el texto que se imprimirá, por ejemplo %p o Página %p de %P.',
  'pdfStamp.format.unsupported':
    'Solo se expanden %p y %P. Quita cualquier otro signo de porcentaje.',
  'pdfStamp.field.startNumber': 'Número inicial',
  'pdfStamp.field.startNumberHelp':
    'La primera página elegida recibe este número y el resto continúa desde ahí.',
  'pdfStamp.field.fontSize': 'Tamaño de fuente',
  'pdfStamp.field.fontSizeHelp': 'Entre 4 y 144 puntos.',
  'pdfStamp.field.prefix': 'Prefijo',
  'pdfStamp.field.suffix': 'Sufijo',
  'pdfStamp.field.separator': 'Separador',
  'pdfStamp.field.padding': 'Dígitos',
  'pdfStamp.field.paddingHelp': 'Ancho del relleno con ceros, de 1 a 12.',
  'pdfStamp.field.text': 'Texto de la marca de agua',
  'pdfStamp.field.textPlaceholder': 'CONFIDENCIAL',
  'pdfStamp.text.required':
    'Escribe el texto de la marca de agua o elige una imagen.',
  'pdfStamp.field.placement': 'Ubicación',
  'pdfStamp.placement.watermark': 'Detrás del contenido',
  'pdfStamp.placement.stamp': 'Encima del contenido',
  'pdfStamp.field.rotation': 'Rotación',
  'pdfStamp.field.rotationHelp': 'Grados, de -180 a 180.',
  'pdfStamp.field.diagonal': 'Seguir la diagonal de la página',
  'pdfStamp.field.repeat': 'Repetir en toda la página',
  'pdfStamp.field.repeatHelp':
    'Repite el texto en una grilla de 3×3. Las imágenes se colocan una sola vez.',
  'pdfStamp.field.x': 'Posición horizontal',
  'pdfStamp.field.y': 'Posición vertical',
  'pdfStamp.field.positionHelp':
    '0,0 es la esquina inferior izquierda y 1,1 la superior derecha.',
  'pdfStamp.field.scale': 'Escala',
  'pdfStamp.field.scaleHelp': 'Fracción del ancho de la página, de 0.01 a 1.',
  'pdfStamp.field.color': 'Color',
  'pdfStamp.field.opacity': 'Opacidad',
  'pdfStamp.field.opacityHelp': '0 es invisible y 1 es totalmente opaco.',
  'pdfStamp.field.margin': 'Margen',
  'pdfStamp.field.marginHelp': 'Distancia desde el borde de la página, en puntos.',

  'pdfStamp.image.label': 'Imagen',
  'pdfStamp.image.choose': 'Elegir imagen',
  'pdfStamp.image.clear': 'Quitar',
  'pdfStamp.image.none': 'Ninguna imagen elegida',
  'pdfStamp.image.help':
    'PNG o JPEG, hasta 20 MB. Un PNG transparente sirve para una firma dibujada.',
  'pdfStamp.image.required': 'Elige una imagen PNG o JPEG.',
  'pdfStamp.image.invalid': 'La imagen del sello debe ser un archivo PNG o JPEG.',

  'pdfStamp.note.verification':
    'FileForge verifica la cantidad de páginas, el tamaño y que el contenido haya cambiado. No aplica OCR al resultado para demostrar que el texto está presente.',
} as const;
