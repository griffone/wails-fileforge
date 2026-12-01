export const videoGifEs = {
  'videoGif.page.eyebrow': 'GIF',
  'videoGif.page.titleLead': 'Exporta un fragmento',
  'videoGif.page.titleTail': 'como GIF',
  'videoGif.page.sub':
    'Elige un rango, previsualízalo y exporta un GIF animado con paleta en dos pasadas. Todo se ejecuta en tu equipo.',
  'videoGif.page.localBadge': 'Solo local',

  'videoGif.intake.title': 'Video',
  'videoGif.intake.sub': 'Un video por exportación. Agrega otro archivo para reemplazarlo.',
  'videoGif.intake.dropTitle': 'Suelta un video para exportar',
  'videoGif.intake.dropHint': 'MP4, MOV, MKV o WebM. Nada se sube.',
  'videoGif.intake.dropAria': 'Agregar un video para el GIF',
  'videoGif.intake.choose': 'Elegir video',
  'videoGif.intake.clear': 'Limpiar',
  'videoGif.intake.actionsAria': 'Acciones del video',

  'videoGif.options.title': 'Opciones del GIF',
  'videoGif.options.sub': 'Equilibra calidad y velocidad de cuadros con el tamaño.',
  'videoGif.options.badge': 'El GIF se recodifica',

  'videoGif.time.start': 'Inicio',
  'videoGif.time.duration': 'Duración',
  'videoGif.time.help':
    'Usa segundos o mm:ss. El fragmento está limitado a 120 segundos.',
  'videoGif.time.errorInvalid': 'Usa segundos o mm:ss.',
  'videoGif.time.errorStart': 'El inicio debe ser anterior al final del video.',
  'videoGif.time.errorDuration': 'La duración debe ser mayor que cero.',
  'videoGif.time.errorCap': 'La duración no puede superar {max} segundos.',

  'videoGif.fps.label': 'Velocidad de cuadros',
  'videoGif.fps.help': '12 fps es un buen valor inicial. Se aceptan de 5 a 30 fps.',

  'videoGif.width.label': 'Ancho',
  'videoGif.width.help': 'La altura sigue la proporción del video. De 160 a 1280 px.',

  'videoGif.dither.label': 'Tramado',
  'videoGif.dither.help':
    'La difusión de error mantiene suaves los degradados; Bayer comprime mejor; ninguno es ideal para arte plano.',
  'videoGif.dither.sierra': 'Sierra 2-4A',
  'videoGif.dither.bayer': 'Bayer',
  'videoGif.dither.none': 'Ninguno',

  'videoGif.loop.label': 'Repeticiones',
  'videoGif.loop.help': '0 repite infinitamente. 1 reproduce dos veces, y así sucesivamente.',

  'videoGif.caps.aria': 'Límites del GIF',
  'videoGif.caps.duration': 'Máx. 120 s',
  'videoGif.caps.fps': '5–30 fps',
  'videoGif.caps.width': '160–1280 px',
  'videoGif.caps.estimate': 'Tamaño estimado',
  'videoGif.caps.estimateUnknown': 'Esperando el plan',
  'videoGif.caps.longClip': 'Más de 30 s',
  'videoGif.caps.note':
    'La estimación supone un GIF tramado; el tamaño real depende del movimiento y los colores. GIF no admite copia directa: la exportación siempre recodifica y nunca es sin pérdida.',

  'videoGif.output.destination': 'Junto al video original',

  'videoGif.clip.title': 'Rango del fragmento',
  'videoGif.clip.sub': 'Arrastra los controles para elegir el fragmento a exportar.',

  'videoGif.helper.addOne': 'Agrega un video para empezar.',
  'videoGif.helper.oneInput': 'Quita los videos extra; se exporta un GIF por trabajo.',

  'videoGif.action.exporting': 'Exportando…',
  'videoGif.action.export': 'Exportar GIF',
  'videoGif.action.cancel': 'Cancelar',

  'videoGif.results.aria': 'Resultados de la exportación a GIF',
  'videoGif.status.waiting': 'Esperando para exportar',
  'videoGif.fileDuration': '{duration} s',

  'videoGif.error.start': 'No se pudo iniciar la exportación a GIF.',
  'videoGif.error.plan': 'No se pudo construir el plan del GIF.',
  'videoGif.error.inspect': 'No se pudo inspeccionar el video.',
  'videoGif.error.status': 'El estado del trabajo no está disponible.',
  'videoGif.error.cancel': 'No se pudo cancelar la exportación.',
  'videoGif.error.openFile': 'No se pudo abrir el GIF.',
  'videoGif.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
