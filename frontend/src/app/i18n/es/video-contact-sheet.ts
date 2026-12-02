export const videoContactSheetEs = {
  'videoContactSheet.page.eyebrow': 'Miniaturas',
  'videoContactSheet.page.titleLead': 'Crea una',
  'videoContactSheet.page.titleTail': 'hoja de contactos',
  'videoContactSheet.page.sub':
    'Muestrea cuadros de un video en una sola grilla de vista previa. Todo se ejecuta en tu equipo.',
  'videoContactSheet.page.localBadge': 'Solo local',

  'videoContactSheet.intake.title': 'Video',
  'videoContactSheet.intake.sub': 'Un video por hoja. Agrega otro archivo para reemplazarlo.',
  'videoContactSheet.intake.dropTitle': 'Suelta un video para muestrear',
  'videoContactSheet.intake.dropHint': 'MP4, MOV, MKV o WebM. Nada se sube.',
  'videoContactSheet.intake.dropAria': 'Agregar un video para la hoja de contactos',
  'videoContactSheet.intake.choose': 'Elegir video',
  'videoContactSheet.intake.clear': 'Limpiar',
  'videoContactSheet.intake.actionsAria': 'Acciones del video',

  'videoContactSheet.options.title': 'Opciones de la hoja',
  'videoContactSheet.options.sub': 'Elige la grilla y cada cuánto muestrear un cuadro.',
  'videoContactSheet.options.badge': 'Hasta 64 celdas',

  'videoContactSheet.grid.title': 'Grilla',
  'videoContactSheet.grid.rows': 'Filas',
  'videoContactSheet.grid.cols': 'Columnas',
  'videoContactSheet.grid.help':
    'Cada eje acepta de 1 a 8. La hoja puede tener como máximo 64 celdas.',
  'videoContactSheet.grid.readout': '{tiles} celdas',
  'videoContactSheet.grid.sampled': '{samples} de {tiles} muestreadas',
  'videoContactSheet.grid.errorRange': 'Las filas y columnas deben estar entre 1 y 8.',
  'videoContactSheet.grid.errorCap': 'La hoja de contactos puede tener como máximo {max} celdas.',

  'videoContactSheet.thumb.label': 'Ancho de miniatura',
  'videoContactSheet.thumb.help':
    'La altura sigue la proporción del video. De 80 a 1280 px.',
  'videoContactSheet.thumb.errorRange': 'El ancho de miniatura debe estar entre 80 y 1280 px.',

  'videoContactSheet.interval.label': 'Intervalo (segundos)',
  'videoContactSheet.interval.help':
    'Deja 0 para muestrear de forma uniforme todo el clip, o escribe un cuadro cada N segundos.',
  'videoContactSheet.interval.error': 'El intervalo debe ser cero o un número positivo.',

  'videoContactSheet.format.label': 'Formato',
  'videoContactSheet.format.jpeg': 'JPEG',
  'videoContactSheet.format.png': 'PNG (sin pérdida)',

  'videoContactSheet.quality.label': 'Calidad',
  'videoContactSheet.quality.help': 'De 1 a 100 para JPEG. Más alto conserva más detalle.',
  'videoContactSheet.quality.png': 'PNG no tiene pérdida, así que la calidad se ignora.',

  'videoContactSheet.plan.tiles': 'Celdas',
  'videoContactSheet.plan.dimensions': 'Tamaño de la hoja',
  'videoContactSheet.plan.labels':
    'La versión 1 no etiqueta las celdas con horarios: el texto de ffmpeg requiere una dependencia de fuentes, así que las etiquetas se omiten a propósito.',

  'videoContactSheet.output.destination': 'Junto al video original',

  'videoContactSheet.helper.addOne': 'Agrega un video para empezar.',
  'videoContactSheet.helper.oneInput': 'Quita los videos extra; se crea una hoja por trabajo.',

  'videoContactSheet.action.rendering': 'Generando…',
  'videoContactSheet.action.render': 'Crear hoja de contactos',
  'videoContactSheet.action.cancel': 'Cancelar',

  'videoContactSheet.results.aria': 'Resultados de la hoja de contactos',
  'videoContactSheet.status.waiting': 'Esperando para generar',

  'videoContactSheet.error.start': 'No se pudo iniciar la hoja de contactos.',
  'videoContactSheet.error.plan': 'No se pudo construir el plan de la hoja de contactos.',
  'videoContactSheet.error.inspect': 'No se pudo inspeccionar el video.',
  'videoContactSheet.error.status': 'El estado del trabajo no está disponible.',
  'videoContactSheet.error.cancel': 'No se pudo cancelar la hoja de contactos.',
  'videoContactSheet.error.openFile': 'No se pudo abrir la hoja de contactos.',
  'videoContactSheet.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
