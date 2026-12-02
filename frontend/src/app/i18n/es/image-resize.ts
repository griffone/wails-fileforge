export const imageResizeEs = {
  'imageResize.eyebrow': 'Redimensionar',
  'imageResize.titleLead': 'Cambia el tamaño de tus imágenes',
  'imageResize.titleTail': 'sin tocar los originales',
  'imageResize.sub':
    'Escala imágenes a un tamaño predefinido, un porcentaje o un tamaño exacto. Los originales no se modifican y nada se sube a internet.',
  'imageResize.localBadge': 'Solo local',

  'imageResize.intake.title': 'Imágenes',
  'imageResize.intake.sub': 'Hasta 500 imágenes por trabajo.',
  'imageResize.intake.dropTitle': 'Suelta imágenes para redimensionar',
  'imageResize.intake.dropHint': 'PNG · JPG · WebP · GIF · BMP · TIFF',
  'imageResize.intake.dropAria': 'Agregar imágenes para redimensionar',
  'imageResize.intake.choose': 'Elegir imágenes',
  'imageResize.intake.clear': 'Limpiar',
  'imageResize.intake.actionsAria': 'Acciones de selección de imágenes',
  'imageResize.intake.limit': 'Hasta {count} imágenes por trabajo.',
  'imageResize.intake.overLimit':
    '{selected} imágenes seleccionadas. Quita {over} para respetar el límite de {limit} imágenes.',

  'imageResize.options.title': 'Opciones de tamaño',
  'imageResize.options.sub': 'Elige cómo se calcula el nuevo tamaño.',

  'imageResize.mode.label': 'Modo',
  'imageResize.mode.longestEdge.label': 'Lado mayor',
  'imageResize.mode.longestEdge.hint': 'Anchos y altos predefinidos',
  'imageResize.mode.percent.label': 'Porcentaje',
  'imageResize.mode.percent.hint': 'Escala por porcentaje',
  'imageResize.mode.exact.label': 'Tamaño exacto',
  'imageResize.mode.exact.hint': 'Encaja en una caja de ancho × alto',

  'imageResize.longestEdge.label': 'Lado mayor',
  'imageResize.longestEdge.help':
    'El lado más largo pasa a tener estos píxeles; el otro conserva la proporción.',
  'imageResize.longestEdge.error':
    'Ingresa un lado mayor de entre 16 y 20000 píxeles.',

  'imageResize.percent.label': 'Porcentaje',
  'imageResize.percent.help':
    'Un valor entre 1 y 400. Con 50 la imagen queda a la mitad.',
  'imageResize.percent.error': 'Ingresa un porcentaje entre 1 y 400.',

  'imageResize.exact.label': 'Tamaño',
  'imageResize.exact.width': 'Ancho',
  'imageResize.exact.height': 'Alto',
  'imageResize.exact.help':
    'Cada lado se limita a 20000 píxeles y 100 megapíxeles en total.',
  'imageResize.exact.error': 'Ingresa un ancho y un alto entre 1 y 20000.',
  'imageResize.exact.square': 'Cuadrada 1080',
  'imageResize.exact.share': 'Enlace 1200×630',

  'imageResize.fit.label': 'Ajuste',
  'imageResize.fit.contain.label': 'Contener',
  'imageResize.fit.contain.hint': 'Imagen completa, proporción intacta',
  'imageResize.fit.cover.label': 'Cubrir',
  'imageResize.fit.cover.hint': 'Llena la caja y recorta',
  'imageResize.fit.stretch.label': 'Estirar',
  'imageResize.fit.stretch.hint': 'Exactamente la caja, sin proporción',

  'imageResize.upscale.label': 'No ampliar imágenes más pequeñas',
  'imageResize.upscale.help':
    'Las imágenes que ya están en el tamaño objetivo se copian sin volver a muestrear.',

  'imageResize.format.label': 'Formato',
  'imageResize.format.keep.label': 'Mantener',
  'imageResize.format.keep.hint': 'El mismo del origen',
  'imageResize.format.png.label': 'PNG',
  'imageResize.format.png.hint': 'Sin pérdida',
  'imageResize.format.jpeg.label': 'JPEG',
  'imageResize.format.jpeg.hint': 'Archivos más pequeños',
  'imageResize.format.webp.label': 'WebP',
  'imageResize.format.webp.hint': 'Pequeño y nítido',

  'imageResize.quality.label': 'Calidad',
  'imageResize.quality.help': 'Entre 1 y 100. Aplica a JPEG y WebP.',

  'imageResize.metadata.label': 'Quitar metadatos',
  'imageResize.metadata.help':
    'Elimina EXIF, GPS y datos de cámara del archivo nuevo. Una imagen copiada sin cambios conserva sus metadatos.',

  'imageResize.action.idle': 'Redimensionar imágenes',
  'imageResize.action.one': 'Redimensionar imagen',
  'imageResize.action.many': 'Redimensionar {count} imágenes',
  'imageResize.action.busy': 'Redimensionando…',

'imageResize.action.cancel': 'Cancelar',

  'imageResize.helper.addImage':
    'Agrega imágenes para cambiar sus dimensiones.',

  'imageResize.destination.original': 'Junto a cada original',

  'imageResize.plan.title': 'Plan de tamaño',
  'imageResize.plan.sub': 'Revisa las nuevas dimensiones antes de ejecutar.',
  'imageResize.plan.unchanged': 'Copiada sin cambios',
  'imageResize.plan.upscaled': 'Ampliada',

  'imageResize.status.waiting': 'En cola…',
  'imageResize.error.start': 'No se pudo iniciar el trabajo de tamaño.',
  'imageResize.error.plan': 'No se pudo preparar el plan de tamaño.',
  'imageResize.error.inspect': 'No se pudieron leer las imágenes seleccionadas.',
  'imageResize.error.status': 'El estado del trabajo no está disponible.',
  'imageResize.error.cancel': 'No se pudo cancelar el trabajo.',
  'imageResize.error.openFile': 'No se pudo abrir el archivo.',
  'imageResize.error.openFolder': 'No se pudo mostrar el archivo.',

  'imageResize.results.aria': 'Imágenes redimensionadas',

  'imageResize.format.avif.label': 'AVIF',
  'imageResize.format.avif.hint': 'Sin regalías, muy pequeño',
  'imageResize.format.unavailable': '(no disponible en esta compilación)',
  'imageResize.avifQuality.label': 'Calidad AVIF',
  'imageResize.avifQuality.help': 'De 1 a 100; el valor predeterminado es 60. AVIF 50–65 equivale a JPEG 80–85.',
  'imageResize.avifSpeed.label': 'Velocidad AVIF',
  'imageResize.avifSpeed.help': 'De 0 a 8; más alto es más rápido y genera archivos más grandes. El valor predeterminado es 4.',
};
