export const archiveExtractEs = {
  'archiveExtract.eyebrow': 'Archivos',
  'archiveExtract.titleLead': 'Abre un archivo',
  'archiveExtract.titleTail': 'sin sorpresas',
  'archiveExtract.sub':
    'Extrae en una carpeta nueva o verifica el archivo primero. El formato se lee del contenido, cada ruta se revisa contra traversal y nada se sube a internet.',
  'archiveExtract.localBadge': 'Solo local',

  'archiveExtract.intake.title': 'Archivo',
  'archiveExtract.intake.sub':
    'ZIP, TAR, TAR.GZ, 7z y RAR se reconocen por contenido, no por nombre. Los volúmenes divididos se admiten con 7-Zip.',
  'archiveExtract.intake.badge': 'Un archivo',
  'archiveExtract.intake.dropTitle': 'Suelta un archivo comprimido',
  'archiveExtract.intake.dropHint': 'o elige uno abajo',
  'archiveExtract.intake.dropAria': 'Elige el archivo a extraer',
  'archiveExtract.intake.choose': 'Elegir archivo',
  'archiveExtract.intake.clear': 'Limpiar',

  'archiveExtract.notice.rejectedOne': 'No se agregó 1 archivo.',
  'archiveExtract.notice.rejectedMany': 'No se agregaron {count} archivos.',
  'archiveExtract.notice.duplicateOne': 'Ese archivo ya está seleccionado.',
  'archiveExtract.notice.duplicateMany': 'Esos archivos ya están seleccionados.',

  'archiveExtract.engine.hint':
    '7z, RAR, volúmenes divididos y ZIP cifrado requieren 7-Zip instalado. ZIP, TAR y TAR.GZ se extraen sin él.',

  'archiveExtract.options.title': 'Opciones de extracción',
  'archiveExtract.options.sub':
    'Extraer escribe una carpeta nueva. Probar lee cada entrada y no escribe nada.',
  'archiveExtract.mode.label': 'Modo',
  'archiveExtract.mode.extract.label': 'Extraer',
  'archiveExtract.mode.extract.hint': 'Escribe los archivos en una carpeta nueva.',
  'archiveExtract.mode.test.label': 'Probar integridad',
  'archiveExtract.mode.test.hint': 'Lee cada entrada y comprueba su checksum.',

  'archiveExtract.password.label': 'Contraseña',
  'archiveExtract.password.placeholder': 'Solo para archivos cifrados',
  'archiveExtract.password.help':
    'Se usa solo si el archivo está cifrado. Nunca se guarda, se registra ni se escribe en el historial.',

  'archiveExtract.summary.aria': 'Resumen del plan del archivo',
  'archiveExtract.summary.formatLabel': 'Formato',
  'archiveExtract.summary.entriesLabel': 'Entradas',
  'archiveExtract.summary.sizeLabel': 'Sin comprimir',
  'archiveExtract.summary.entries': '{count} entradas',
  'archiveExtract.summary.files': '{count} archivos',
  'archiveExtract.summary.size': '{size}',

  'archiveExtract.plan.title': 'Destino',
  'archiveExtract.plan.titleTest': 'Prueba de integridad',
  'archiveExtract.plan.sub': 'Extrae en una carpeta nueva; nunca se sobrescriben archivos existentes.',
  'archiveExtract.plan.subTest': 'Lee cada entrada y no escribe nada.',

  'archiveExtract.destination.none': 'En modo prueba no se escribe nada',
  'archiveExtract.destination.pending': 'Elige un archivo para ver el destino',

  'archiveExtract.warnings.title': 'Avisos del plan',

  'archiveExtract.helper.add': 'Elige un archivo para planificar el trabajo.',

  'archiveExtract.action.busy': 'Trabajando…',
  'archiveExtract.action.idle': 'Elige un archivo',
  'archiveExtract.action.extract': 'Extraer archivo',
  'archiveExtract.action.test': 'Probar integridad del archivo',
  'archiveExtract.action.cancel': 'Cancelar',

  'archiveExtract.status.waiting': 'Esperando el trabajo de archivo…',

  'archiveExtract.results.aria': 'Resultados del archivo',

  'archiveExtract.error.start': 'No se pudo iniciar el trabajo de archivo.',
  'archiveExtract.error.plan': 'Falló el plan del archivo.',
  'archiveExtract.error.inspect': 'No se pudo inspeccionar la ruta elegida.',
  'archiveExtract.error.status': 'No se pudo leer el estado del trabajo.',
  'archiveExtract.error.cancel': 'No se pudo cancelar el trabajo.',
  'archiveExtract.error.openFile': 'No se pudo abrir el archivo.',
  'archiveExtract.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
