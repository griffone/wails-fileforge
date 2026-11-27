/**
 * Spanish copy for the audio-in-video sync editor. Keys mirror
 * `en/video-audio-sync.ts`, which is the source of truth.
 */
export const videoAudioSyncEs = {
  'videoAudioSync.page.eyebrow': 'Audio del video',
  'videoAudioSync.page.title': 'Audio en video',
  'videoAudioSync.page.sub':
    'Reemplaza o repara la pista de la cámara con una fuente grabada aparte. El video se copia; solo se reconstruye el audio.',
  'videoAudioSync.page.localBadge': 'Solo local',

  'videoAudioSync.editor.title': 'Alineación',
  'videoAudioSync.editor.sub':
    'Arrastra la pista de la fuente o escribe el desplazamiento. Detectar lo mide a partir del audio.',

  'videoAudioSync.mode.aria': 'Modo de armado',
  'videoAudioSync.mode.replace': 'Reemplazar',
  'videoAudioSync.mode.sections': 'Secciones',

  'videoAudioSync.detect.action': 'Detectar',
  'videoAudioSync.detect.running': 'Midiendo…',
  'videoAudioSync.detect.again': 'Medir de nuevo',
  'videoAudioSync.detect.failed': 'La detección falló.',

  'videoAudioSync.confidence.high': 'Confianza alta',
  'videoAudioSync.confidence.medium': 'Confianza media',
  'videoAudioSync.confidence.low': 'No se pudo medir',
  'videoAudioSync.confidence.none': 'Sin medir',

  'videoAudioSync.residual.head': 'Inicio',
  'videoAudioSync.residual.middle': 'Centro',
  'videoAudioSync.residual.tail': 'Final',

  'videoAudioSync.drift.line':
    '{ppm} ppm — las grabaciones largas derivan; resincroniza por secciones',
  'videoAudioSync.drift.action': 'Cambiar a secciones',

  'videoAudioSync.offset.ms': 'Desplazamiento (ms)',
  'videoAudioSync.offset.readout': '{seconds} s · {frames}',
  'videoAudioSync.offset.frameOne': 'fotograma',
  'videoAudioSync.offset.frameMany': 'fotogramas',
  'videoAudioSync.offset.nudgeAria': 'Ajustar el desplazamiento',
  'videoAudioSync.offset.back1ms': '-1 ms',
  'videoAudioSync.offset.forward1ms': '+1 ms',
  'videoAudioSync.offset.back10ms': '-10 ms',
  'videoAudioSync.offset.forward10ms': '+10 ms',
  'videoAudioSync.offset.backFrame': '-1 fotograma',
  'videoAudioSync.offset.forwardFrame': '+1 fotograma',
  'videoAudioSync.offset.frameSnap': 'Ajustar a fotogramas',
  'videoAudioSync.offset.frameSnapHelp':
    'Los arrastres y ajustes caen en fotogramas enteros a {fps} fps.',
  'videoAudioSync.offset.frameSnapUnknown':
    'Frecuencia de fotogramas desconocida; los arrastres usan una rejilla de 1 ms.',
  'videoAudioSync.offset.sourceStart': 'Inicio de la fuente (s)',
  'videoAudioSync.offset.sourceStartHelp':
    'Recorta el inicio de la fuente antes de colocarla.',
  'videoAudioSync.offset.signNote':
    'Positivo significa que la grabación empezó después del video, así que la fuente se coloca más tarde en la línea de tiempo.',

  'videoAudioSync.earCheck.label': 'Revisé la sincronización de oído',
  'videoAudioSync.earCheck.help':
    'La detección no pudo medir este par. Escucha la vista previa antes de exportar.',

  'videoAudioSync.timeline.aria': 'Línea de tiempo de alineación de audio',
  'videoAudioSync.timeline.reference': 'Cámara',
  'videoAudioSync.timeline.source': 'Fuente',
  'videoAudioSync.timeline.noAudio': 'Sin audio',
  'videoAudioSync.timeline.emptyVideo': 'Carga un video',
  'videoAudioSync.timeline.noSource': 'Agrega una fuente',
  'videoAudioSync.timeline.loading': 'Cargando…',
  'videoAudioSync.timeline.emptySections': 'Sin segmentos',
  'videoAudioSync.timeline.position': 'En {time}',
  'videoAudioSync.timeline.duration': 'Duración {time}',
  'videoAudioSync.timeline.measuring': 'Leyendo formas de onda…',
  'videoAudioSync.timeline.hint':
    'Arrastra la pista de la fuente para alinear. Flechas ajustan, Shift 10 ms, Alt 1 ms, Ctrl+rueda acerca.',

  'videoAudioSync.preview.live': 'Vista previa en vivo',
  'videoAudioSync.preview.stop': 'Detener vista previa',
  'videoAudioSync.preview.liveStage': 'Mezcla en vivo',
  'videoAudioSync.preview.renderStage': '8 s renderizados',
  'videoAudioSync.preview.render': 'Renderizar 8 s',
  'videoAudioSync.preview.rendering': 'Renderizando…',
  'videoAudioSync.preview.empty':
    'Carga un video y una fuente para previsualizar la mezcla.',
  'videoAudioSync.preview.liveUnavailable':
    'La vista previa en vivo no está disponible para estos archivos. Renderizar 8 s reproduce la mezcla real.',
  'videoAudioSync.preview.renderFailed':
    'No se pudo renderizar la vista previa.',

  'videoAudioSync.intake.title': 'Medios',
  'videoAudioSync.intake.sub':
    'El video conserva la imagen; las fuentes aportan el sonido.',
  'videoAudioSync.intake.videoTitle': 'Video',
  'videoAudioSync.intake.videoDropTitle': 'Suelta el video',
  'videoAudioSync.intake.videoDropHint': 'MP4, MOV, MKV o WebM',
  'videoAudioSync.intake.videoDropAria': 'Suelta o elige el video',
  'videoAudioSync.intake.chooseVideo': 'Elegir video',
  'videoAudioSync.intake.rejectedVideo':
    'Se omitieron {names}: solo se aceptan archivos de video.',
  'videoAudioSync.intake.sourcesTitle': 'Fuentes de audio',
  'videoAudioSync.intake.sourcesSub':
    'Grabaciones hechas aparte de la cámara.',
  'videoAudioSync.intake.chooseSources': 'Elegir fuentes',
  'videoAudioSync.intake.sourcesDropTitle': 'Suelta fuentes de audio',
  'videoAudioSync.intake.sourcesDropHint':
    'WAV, M4A, MP3, FLAC, AAC, OGG u OPUS',
  'videoAudioSync.intake.sourcesDropAria': 'Suelta o elige fuentes de audio',
  'videoAudioSync.intake.sourceInUse': 'En uso',
  'videoAudioSync.intake.sourceIdle': 'Disponible',
  'videoAudioSync.intake.removeSource': 'Quitar {name}',
  'videoAudioSync.intake.sourcesEmpty':
    'Todavía no hay fuentes. Agrega la grabación del otro dispositivo.',
  'videoAudioSync.intake.sourceNoAudio': 'Sin pista de audio',
  'videoAudioSync.intake.sourceReading': 'Leyendo…',
  'videoAudioSync.intake.sourceCountOne': 'fuente',
  'videoAudioSync.intake.sourceCountMany': 'fuentes',
  'videoAudioSync.intake.rejectedSources':
    'Se omitieron {names}: solo se aceptan archivos de audio como fuentes.',

  'videoAudioSync.sections.title': 'Segmentos',
  'videoAudioSync.sections.sub':
    'Coloca un bloque de fuente por tramo; los huecos conservan la pista de la cámara.',
  'videoAudioSync.sections.add': 'Agregar en el cursor',
  'videoAudioSync.sections.empty':
    'Todavía no hay segmentos. Lleva el cursor donde cambia el sonido y agrega un bloque.',
  'videoAudioSync.sections.columnRange': 'Tramo del video',
  'videoAudioSync.sections.columnSource': 'Fuente',
  'videoAudioSync.sections.columnSourceStart': 'Inicio de fuente',
  'videoAudioSync.sections.columnGain': 'Ganancia (dB)',
  'videoAudioSync.sections.columnFade': 'Fundido (ms)',
  'videoAudioSync.sections.columnConfidence': 'Confianza',
  'videoAudioSync.sections.columnActions': 'Acciones',
  'videoAudioSync.sections.startAria': 'Inicio del segmento {index}',
  'videoAudioSync.sections.endAria': 'Fin del segmento {index}',
  'videoAudioSync.sections.sourceAria': 'Fuente del segmento {index}',
  'videoAudioSync.sections.sourceStartAria':
    'Inicio de fuente del segmento {index}',
  'videoAudioSync.sections.gainAria': 'Ganancia del segmento {index}',
  'videoAudioSync.sections.fadeAria': 'Fundido del segmento {index}',
  'videoAudioSync.sections.removeAria': 'Quitar el segmento {index}',
  'videoAudioSync.sections.detecting': 'Midiendo…',
  'videoAudioSync.sections.notMeasured': '—',
  'videoAudioSync.sections.missingSource': 'Fuente faltante',
  'videoAudioSync.sections.errorEnd': 'El fin debe ser posterior al inicio.',
  'videoAudioSync.sections.errorRange': 'Este tramo queda fuera del video.',
  'videoAudioSync.sections.errorSource': 'Elige una fuente.',
  'videoAudioSync.sections.errorSourceMissing':
    'Esta fuente ya no está cargada.',
  'videoAudioSync.sections.errorOverlap':
    'Se superpone con el segmento anterior.',
  'videoAudioSync.sections.hint':
    'Los segmentos pueden dejar huecos. Cada bloque lleva su propia fuente y desplazamiento.',
  'videoAudioSync.sections.dragHint':
    'Arrastra el bloque del segmento seleccionado o sus bordes en la línea de tiempo; cada fila detecta y conserva su propio desplazamiento.',

  'videoAudioSync.output.title': 'Audio de salida',
  'videoAudioSync.output.sub':
    'La imagen no se toca; esta es la nueva banda sonora.',
  'videoAudioSync.output.original': 'Audio original de la cámara',
  'videoAudioSync.output.originalAria': 'Audio original de la cámara',
  'videoAudioSync.output.original_remove': 'Quitar',
  'videoAudioSync.output.original_keep': 'Mantener',
  'videoAudioSync.output.original_duck': 'Atenuar',
  'videoAudioSync.output.originalHelp':
    'Quitar reemplaza la pista de la cámara; Mantener mezcla ambas; Atenuar baja la cámara bajo la fuente.',
  'videoAudioSync.output.duckGain': 'Nivel de atenuación (dB)',
  'videoAudioSync.output.duckGainHelp':
    'Se aplica a la pista de la cámara cuando se elige Atenuar.',
  'videoAudioSync.output.sourceGain': 'Nivel de la fuente (dB)',
  'videoAudioSync.output.sourceGainHelp':
    'Ganancia aplicada a cada bloque de fuente.',
  'videoAudioSync.output.bitrate': 'Tasa de bits del audio',
  'videoAudioSync.output.bitrateHelp': 'AAC a 48 kHz.',
  'videoAudioSync.output.normalize': 'Normalizar volumen',
  'videoAudioSync.output.normalizeHelp':
    'EBU R128 de dos pasadas sobre la mezcla final.',
  'videoAudioSync.output.container': 'Contenedor',
  'videoAudioSync.output.containerHelp':
    'El video se copia; el plan elige el contenedor.',
  'videoAudioSync.output.containerUnknown': 'Según el plan',
  'videoAudioSync.output.destinationEach': 'Misma carpeta que el video',
  'videoAudioSync.output.useOriginalFolders': 'Usar la carpeta del video',

  'videoAudioSync.action.export': 'Exportar video sincronizado',
  'videoAudioSync.action.exporting': 'Exportando…',
  'videoAudioSync.action.cancel': 'Cancelar',

  'videoAudioSync.helper.needVideo': 'Agrega un video para empezar.',
  'videoAudioSync.helper.needSource':
    'Agrega una fuente de audio para medir el desplazamiento.',
  'videoAudioSync.helper.needSections':
    'Agrega al menos un segmento para exportar.',
  'videoAudioSync.helper.needEarCheck':
    'Marca "Revisé la sincronización de oído" para exportar un resultado de baja confianza.',

  'videoAudioSync.progress.aria': 'Progreso de la exportación',
  'videoAudioSync.status.waiting': 'Esperando para empezar…',

  'videoAudioSync.error.start': 'No se pudo iniciar la exportación.',
  'videoAudioSync.error.plan': 'No se pudo planificar la exportación.',
  'videoAudioSync.error.inspect': 'No se pudieron leer los archivos de salida.',
  'videoAudioSync.error.status': 'El estado del trabajo ya no está disponible.',
  'videoAudioSync.error.cancel': 'No se pudo cancelar el trabajo.',
  'videoAudioSync.error.openFile': 'No se pudo abrir el archivo.',
  'videoAudioSync.error.openFolder': 'No se pudo abrir la carpeta.',
  'videoAudioSync.error.probe': 'No se pudieron leer los metadatos del video.',
} as const;
