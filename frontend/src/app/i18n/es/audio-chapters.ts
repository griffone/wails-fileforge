/**
 * Spanish copy for the chapter splitter. Keys mirror `en/audio-chapters.ts`.
 */
export const audioChaptersEs = {
  'audioChapters.page.eyebrow': 'AUDIO',
  'audioChapters.page.titleLead': 'Dividir en',
  'audioChapters.page.titleTail': 'capítulos',
  'audioChapters.page.sub':
    'Divide una grabación larga en archivos de capítulo por silencios detectados, un intervalo fijo o las marcas de capítulo que ya tiene el archivo. Todo se ejecuta en este equipo.',
  'audioChapters.intake.title': 'Grabación',
  'audioChapters.intake.sub':
    'Suelta uno o varios archivos de audio, o elígelos desde tu equipo.',
  'audioChapters.intake.dropTitle': 'Suelta audio aquí',
  'audioChapters.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioChapters.intake.dropAria':
    'Suelta o elige archivos de audio para dividir en capítulos',
  'audioChapters.output.sub':
    'Elige cómo se encuentran los límites y revisa el plan de capítulos.',
  'audioChapters.mode.aria': 'Modo de detección de capítulos',
  'audioChapters.mode.silence.title': 'Silencio',
  'audioChapters.mode.silence.hint': 'Corta en el medio de cada pausa.',
  'audioChapters.mode.fixed.title': 'Intervalo fijo',
  'audioChapters.mode.fixed.hint': 'Un capítulo cada N minutos.',
  'audioChapters.mode.metadata.title': 'Marcas de capítulo',
  'audioChapters.mode.metadata.hint':
    'Usa los capítulos que ya están incrustados en el archivo.',
  'audioChapters.option.noiseDb.label': 'Umbral de silencio (dB)',
  'audioChapters.option.noiseDb.help':
    'Todo lo que suene más bajo cuenta como silencio. -35 dB funciona para la mayoría del habla.',
  'audioChapters.option.minSilence.label': 'Silencio mínimo (s)',
  'audioChapters.option.minSilence.help': 'Las pausas más cortas se ignoran.',
  'audioChapters.option.minChapter.label': 'Capítulo mínimo (s)',
  'audioChapters.option.minChapter.help':
    'Los resultados más cortos se fusionan con el capítulo vecino.',
  'audioChapters.option.minutes.label': 'Minutos por capítulo',
  'audioChapters.option.minutes.help':
    'El modo fijo coloca un límite cada N minutos.',
  'audioChapters.option.padIndex.label': 'Dígitos del índice',
  'audioChapters.option.naming.label': 'Plantilla de nombre',
  'audioChapters.option.naming.help':
    'Usa {name} para el nombre de origen y {index} para el número de capítulo.',
  'audioChapters.option.error':
    'Introduce un valor dentro del rango permitido.',
  'audioChapters.option.namingError':
    'La plantilla debe contener {index} y solo puede usar {name} e {index}.',
  'audioChapters.preview.title': 'Plan de capítulos',
  'audioChapters.preview.sub': 'El plan se actualiza al cambiar una opción.',
  'audioChapters.preview.chapters': 'Capítulos',
  'audioChapters.preview.cut': 'Estrategia de corte',
  'audioChapters.preview.cutStreamCopy': 'Copia de flujo',
  'audioChapters.preview.cutReencode': 'Recodificar',
  'audioChapters.preview.destination': 'Destino',
  'audioChapters.preview.nextToOriginal': 'Junto a cada original',
  'audioChapters.preview.change': 'Elegir carpeta',
  'audioChapters.preview.empty':
    'Añade un archivo para ver el plan de capítulos.',
  'audioChapters.results.title': 'Capítulos',
  'audioChapters.results.sub':
    'Cada capítulo escrito con sus límites planificados.',
  'audioChapters.results.row': 'Capítulo {index} · {start} → {end}',
  'audioChapters.results.summaryOne': '1 capítulo escrito',
  'audioChapters.results.summaryMany': '{count} capítulos escritos',
  'audioChapters.action.idle': 'Dividir en capítulos',
  'audioChapters.action.one': 'Dividir 1 archivo en capítulos',
  'audioChapters.action.many': 'Dividir {count} archivos en capítulos',
  'audioChapters.action.busy': 'Dividiendo…',
  'audioChapters.helper.addOne': 'Añade al menos un archivo de audio.',
  'audioChapters.error.start': 'No se pudo iniciar la división en capítulos.',
  'audioChapters.error.plan': 'No se pudo crear el plan de capítulos.',
  'audioChapters.error.cancel': 'No se pudo cancelar el trabajo.',
  'audioChapters.error.openFile': 'No se pudo abrir el archivo.',
  'audioChapters.error.openFolder': 'No se pudo abrir la carpeta.',
  'audioChapters.error.status': 'No se pudo leer el estado del trabajo.',
  'audioChapters.error.inspect': 'No se pudieron leer los tamaños de archivo.',
};
