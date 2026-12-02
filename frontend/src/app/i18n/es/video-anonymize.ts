export const videoAnonymizeEs = {
  'videoAnonymize.page.eyebrow': 'VIDEO',
  'videoAnonymize.page.titleLead': 'Anonimizar',
  'videoAnonymize.page.titleTail': 'Rostros en video',
  'videoAnonymize.page.sub':
    'Difumina o aplica mosaico a los rostros de un video con un modelo ONNX fijado, conservando la pista de audio. Todo se ejecuta en este equipo.',
  'videoAnonymize.page.localBadge': 'Solo local',
  'videoAnonymize.pack.engineFallback': 'Motor de detección de rostros',
  'videoAnonymize.pack.modelFallback': 'Modelo de detección de rostros',
  'videoAnonymize.pack.checkErrorTitle':
    'No se pudo comprobar el paquete de detección de rostros.',
  'videoAnonymize.pack.checkErrorDetail':
    'Vuelve a comprobarlo o ejecuta Instalar / reparar en Ajustes.',
  'videoAnonymize.pack.needsRepairTitle':
    'El paquete de detección de rostros necesita reparación.',
  'videoAnonymize.pack.missingTitle':
    'El paquete de detección de rostros no está instalado.',
  'videoAnonymize.pack.detail':
    'Descarga una vez un modelo pequeño de detección de rostros ({size}) y se ejecuta por completo en este equipo.',
  'videoAnonymize.pack.size': 'unos 225 KB',
  'videoAnonymize.pack.install': 'Instalar paquete de rostros ({size})',
  'videoAnonymize.pack.installFailed':
    'No se pudo iniciar la instalación del paquete. Inténtalo de nuevo o usa Ajustes.',
  'videoAnonymize.pack.cancel': 'Cancelar instalación',
  'videoAnonymize.pack.cancelling': 'Cancelando…',
  'videoAnonymize.pack.progressAria':
    'Progreso de instalación del paquete de rostros',
  'videoAnonymize.pack.badge.checking': 'Comprobando paquete…',
  'videoAnonymize.pack.badge.ready': 'Paquete listo',
  'videoAnonymize.pack.badge.missing': 'Paquete ausente',
  'videoAnonymize.pack.openSettings': 'Abrir Ajustes',
  'videoAnonymize.pack.recheck': 'Comprobar de nuevo',
  'videoAnonymize.pack.rechecking': 'Comprobando…',
  'videoAnonymize.intake.title': 'Video',
  'videoAnonymize.intake.sub': 'Arrastra un video o elígelo en tu equipo.',
  'videoAnonymize.intake.dropTitle': 'Arrastra un video aquí',
  'videoAnonymize.intake.dropAria': 'Arrastra o elige un video para anonimizar',
  'videoAnonymize.intake.actionsAria': 'Acciones de selección de video',
  'videoAnonymize.intake.choose': 'Elegir un video',
  'videoAnonymize.intake.clear': 'Vaciar',
  'videoAnonymize.notice.filesOne': 'No se añadió 1 archivo.',
  'videoAnonymize.notice.filesMany': 'No se añadieron {count} archivos.',
  'videoAnonymize.notice.extensionOne': 'El formato {extension} no es compatible.',
  'videoAnonymize.notice.extensionsMany':
    'Los formatos {head} y {tail} no son compatibles.',
  'videoAnonymize.notice.single':
    'Procesa un video por vez; la canalización decodifica todos los fotogramas.',
  'videoAnonymize.output.title': 'Salida',
  'videoAnonymize.output.sub':
    'Elige cada cuántos fotogramas se detectan rostros y cómo se ocultan.',
  'videoAnonymize.field.frameStep': 'Intervalo de detección',
  'videoAnonymize.field.frameStepAria': 'Detectar rostros cada N fotogramas',
  'videoAnonymize.field.frameStepHelp':
    'La detección se ejecuta cada N fotogramas y las cajas se interpolan entre ellos. Un valor mayor es más rápido y puede omitir un rostro que aparece entre muestras.',
  'videoAnonymize.field.method': 'Método',
  'videoAnonymize.method.blur': 'Difuminar',
  'videoAnonymize.method.mosaic': 'Mosaico',
  'videoAnonymize.field.methodHelp':
    'Difuminar suaviza todo el rostro. El mosaico lo sustituye por bloques de color.',
  'videoAnonymize.field.strength': 'Intensidad',
  'videoAnonymize.field.strengthAria': 'Intensidad de anonimización',
  'videoAnonymize.field.strengthHelp':
    'Escala el radio de desenfoque o el bloque del mosaico según el tamaño del rostro detectado.',
  'videoAnonymize.field.scoreThreshold': 'Confianza de detección',
  'videoAnonymize.field.scoreThresholdAria':
    'Umbral de confianza de detección de rostros',
  'videoAnonymize.field.scoreThresholdHelp':
    'Los valores bajos detectan más rostros y más falsos positivos; los altos omiten más rostros.',
  'videoAnonymize.field.expand': 'Margen',
  'videoAnonymize.field.expandAria': 'Margen de expansión alrededor de cada rostro',
  'videoAnonymize.field.expandHelp':
    'Amplía cada caja esta fracción del tamaño del rostro antes de ocultarlo.',
  'videoAnonymize.caps.title': 'Límites de esta versión',
  'videoAnonymize.caps.body':
    'Hasta 10 minutos, 60 fps y 1920 × 1080. Los videos más grandes o más largos se rechazan al planificar en lugar de ejecutarse durante horas.',
  'videoAnonymize.threat.title': 'Qué protege y qué no',
  'videoAnonymize.threat.body':
    'La anonimización de rostros reduce la probabilidad de reconocimiento, pero no es una garantía. Los rostros de menos de unos 10 px, ocluidos, girados o con poca luz pueden pasar desapercibidos. La salida es un archivo nuevo y el original no se modifica.',
  'videoAnonymize.threat.sampling':
    'La detección se ejecuta cada {step} fotogramas, así que un rostro que aparece entre muestras puede pasar desapercibido.',
  'videoAnonymize.threat.audio':
    'La pista de audio se copia sin cambios, así que las voces no se anonimizan.',
  'videoAnonymize.helper.addVideo': 'Añade un video.',
  'videoAnonymize.helper.checking': 'Comprobando el paquete de detección…',
  'videoAnonymize.helper.notReady':
    'El motor o el modelo de detección de rostros no está instalado. Usa Instalar paquete de rostros.',
  'videoAnonymize.action.anonymize': 'Anonimizar video',
  'videoAnonymize.action.anonymizeOne': 'Anonimizar 1 video',
  'videoAnonymize.action.anonymizing': 'Anonimizando…',
  'videoAnonymize.action.cancel': 'Cancelar',
  'videoAnonymize.destination.original': 'Junto al video',
  'videoAnonymize.progress.aria': 'Progreso de anonimización del video',
  'videoAnonymize.status.waiting': 'Esperando para empezar',
  'videoAnonymize.error.start': 'No se pudo iniciar la anonimización.',
  'videoAnonymize.error.plan': 'No se pudo planificar la salida.',
  'videoAnonymize.error.cancel': 'No se pudo cancelar el trabajo.',
  'videoAnonymize.error.openFile': 'No se pudo abrir el archivo.',
  'videoAnonymize.error.openFolder': 'No se pudo abrir la carpeta.',
  'videoAnonymize.error.status': 'No se pudo leer el estado del trabajo.',
  'videoAnonymize.error.inspect': 'No se pudieron leer los metadatos del video.',
} as const;
