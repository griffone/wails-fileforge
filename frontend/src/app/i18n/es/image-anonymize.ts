export const imageAnonymizeEs = {
  'imageAnonymize.page.eyebrow': 'IMAGEN',
  'imageAnonymize.page.titleLead': 'Anonimizar',
  'imageAnonymize.page.titleTail': 'Rostros',
  'imageAnonymize.page.sub':
    'Difumina o aplica mosaico a los rostros detectados por un modelo ONNX fijado. La detección y los píxeles permanecen en este equipo.',
  'imageAnonymize.page.localBadge': 'Solo local',
  'imageAnonymize.pack.engineFallback': 'Motor de detección de rostros',
  'imageAnonymize.pack.modelFallback': 'Modelo de detección de rostros',
  'imageAnonymize.pack.checkErrorTitle':
    'No se pudo comprobar el paquete de detección de rostros.',
  'imageAnonymize.pack.checkErrorDetail':
    'Vuelve a comprobarlo o ejecuta Instalar / reparar en Ajustes.',
  'imageAnonymize.pack.needsRepairTitle':
    'El paquete de detección de rostros necesita reparación.',
  'imageAnonymize.pack.missingTitle':
    'El paquete de detección de rostros no está instalado.',
  'imageAnonymize.pack.detail':
    'Descarga una vez un modelo pequeño de detección de rostros ({size}) y se ejecuta por completo en este equipo.',
  'imageAnonymize.pack.size': 'unos 225 KB',
  'imageAnonymize.pack.install': 'Instalar paquete de rostros ({size})',
  'imageAnonymize.pack.installFailed':
    'No se pudo iniciar la instalación del paquete. Inténtalo de nuevo o usa Ajustes.',
  'imageAnonymize.pack.cancel': 'Cancelar instalación',
  'imageAnonymize.pack.cancelling': 'Cancelando…',
  'imageAnonymize.pack.progressAria':
    'Progreso de instalación del paquete de rostros',
  'imageAnonymize.pack.badge.checking': 'Comprobando paquete…',
  'imageAnonymize.pack.badge.ready': 'Paquete listo',
  'imageAnonymize.pack.badge.missing': 'Paquete ausente',
  'imageAnonymize.pack.openSettings': 'Abrir Ajustes',
  'imageAnonymize.pack.recheck': 'Comprobar de nuevo',
  'imageAnonymize.pack.rechecking': 'Comprobando…',
  'imageAnonymize.intake.title': 'Imágenes',
  'imageAnonymize.intake.sub': 'Arrastra imágenes o elígelas en tu equipo.',
  'imageAnonymize.intake.dropTitle': 'Arrastra imágenes aquí',
  'imageAnonymize.intake.dropAria': 'Arrastra o elige imágenes para anonimizar',
  'imageAnonymize.intake.actionsAria': 'Acciones de selección de imágenes',
  'imageAnonymize.intake.choose': 'Elegir archivos',
  'imageAnonymize.intake.clear': 'Vaciar',
  'imageAnonymize.intake.batchNote':
    'Se aplican el mismo método y la misma intensidad a todas las imágenes.',
  'imageAnonymize.notice.filesOne': 'No se añadió 1 archivo.',
  'imageAnonymize.notice.filesMany': 'No se añadieron {count} archivos.',
  'imageAnonymize.notice.extensionOne': 'El formato {extension} no es compatible.',
  'imageAnonymize.notice.extensionsMany':
    'Los formatos {head} y {tail} no son compatibles.',
  'imageAnonymize.output.title': 'Salida',
  'imageAnonymize.output.sub':
    'Elige cómo ocultar los rostros y dónde se guardan los archivos nuevos.',
  'imageAnonymize.field.method': 'Método',
  'imageAnonymize.method.blur': 'Difuminar',
  'imageAnonymize.method.mosaic': 'Mosaico',
  'imageAnonymize.field.methodHelp':
    'Difuminar suaviza todo el rostro. El mosaico lo sustituye por bloques de color.',
  'imageAnonymize.field.strength': 'Intensidad',
  'imageAnonymize.field.strengthAria': 'Intensidad de anonimización',
  'imageAnonymize.field.strengthHelp':
    'Escala el radio de desenfoque o el bloque del mosaico según el tamaño del rostro detectado. 50 es un valor equilibrado.',
  'imageAnonymize.field.scoreThreshold': 'Confianza de detección',
  'imageAnonymize.field.scoreThresholdAria':
    'Umbral de confianza de detección de rostros',
  'imageAnonymize.field.scoreThresholdHelp':
    'Los valores bajos detectan más rostros y más falsos positivos; los altos omiten más rostros.',
  'imageAnonymize.field.expand': 'Margen',
  'imageAnonymize.field.expandAria': 'Margen de expansión alrededor de cada rostro',
  'imageAnonymize.field.expandHelp':
    'Amplía cada caja esta fracción del tamaño del rostro antes de ocultarlo, para cubrir pelo y mentón.',
  'imageAnonymize.threat.title': 'Qué protege y qué no',
  'imageAnonymize.threat.body':
    'La anonimización de rostros reduce la probabilidad de reconocimiento, pero no es una garantía. Los rostros de menos de unos 10 px, ocluidos, girados o con poca luz pueden pasar desapercibidos. La salida es un archivo nuevo y el original no se modifica.',
  'imageAnonymize.preview.title': 'Original y resultado',
  'imageAnonymize.preview.before': 'Original',
  'imageAnonymize.preview.after': 'Resultado',
  'imageAnonymize.preview.loading': 'Cargando la comparación…',
  'imageAnonymize.preview.unavailable':
    'No se pudo cargar la comparación. Abre el archivo de resultado.',
  'imageAnonymize.helper.addImage': 'Añade al menos una imagen.',
  'imageAnonymize.helper.checking': 'Comprobando el paquete de detección…',
  'imageAnonymize.helper.notReady':
    'El motor o el modelo de detección de rostros no está instalado. Usa Instalar paquete de rostros.',
  'imageAnonymize.action.anonymize': 'Anonimizar rostros',
  'imageAnonymize.action.anonymizeOne': 'Anonimizar 1 imagen',
  'imageAnonymize.action.anonymizeMany': 'Anonimizar {count} imágenes',
  'imageAnonymize.action.anonymizing': 'Anonimizando…',
  'imageAnonymize.action.cancel': 'Cancelar',
  'imageAnonymize.destination.original': 'Junto a cada imagen',
  'imageAnonymize.progress.aria': 'Progreso de anonimización',
  'imageAnonymize.status.waiting': 'Esperando para empezar',
  'imageAnonymize.error.start': 'No se pudo iniciar la anonimización.',
  'imageAnonymize.error.plan': 'No se pudo planificar la salida.',
  'imageAnonymize.error.cancel': 'No se pudo cancelar el trabajo.',
  'imageAnonymize.error.openFile': 'No se pudo abrir el archivo.',
  'imageAnonymize.error.openFolder': 'No se pudo abrir la carpeta.',
  'imageAnonymize.error.status': 'No se pudo leer el estado del trabajo.',
  'imageAnonymize.error.inspect': 'No se pudieron leer los tamaños de archivo.',
  'imageAnonymize.error.preview': 'No se pudo cargar la comparación.',
} as const;
