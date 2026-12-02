export const archiveCreateEs = {
  'archiveCreate.eyebrow': 'Archivos',
  'archiveCreate.titleLead': 'Empaqueta archivos en',
  'archiveCreate.titleTail': 'un solo archivo',
  'archiveCreate.sub':
    'Crea un archivo ZIP, TAR, TAR.GZ o 7z a partir de archivos y carpetas. El archivo se verifica antes de aparecer y nada se sube a internet.',
  'archiveCreate.localBadge': 'Solo local',

  'archiveCreate.intake.title': 'Archivos y carpetas',
  'archiveCreate.intake.sub':
    'Agrega los archivos que quieres empaquetar. Al agregar una carpeta se archiva su contenido conservando la estructura.',
  'archiveCreate.intake.dropTitle': 'Suelta archivos para archivarlos',
  'archiveCreate.intake.dropHint': 'o elige archivos y carpetas abajo',
  'archiveCreate.intake.dropAria': 'Agregar archivos a la cola del archivo',
  'archiveCreate.intake.chooseFiles': 'Agregar archivos',
  'archiveCreate.intake.chooseFolder': 'Agregar carpeta',
  'archiveCreate.intake.clear': 'Limpiar',
  'archiveCreate.intake.count': '{count} seleccionados',
  'archiveCreate.intake.limit': 'Hasta {count} entradas por archivo.',
  'archiveCreate.intake.overLimit': '{selected} seleccionados; el límite es {limit}. Quita algunas entradas.',

  'archiveCreate.notice.rejectedOne': 'No se agregó 1 archivo.',
  'archiveCreate.notice.rejectedMany': 'No se agregaron {count} archivos.',
  'archiveCreate.notice.duplicateOne': '1 elemento ya estaba en la cola.',
  'archiveCreate.notice.duplicateMany': '{count} elementos ya estaban en la cola.',

  'archiveCreate.options.title': 'Opciones del archivo',
  'archiveCreate.options.sub':
    'Elige un formato. Los enlaces simbólicos y los archivos ocultos se tratan con honestidad, y el plan indica qué se omitió.',
  'archiveCreate.options.includeHidden': 'Incluir archivos y carpetas ocultos',
  'archiveCreate.options.followSymlinks': 'Seguir enlaces simbólicos a archivos',
  'archiveCreate.options.symlinkHelp':
    'Los enlaces simbólicos se omiten por defecto. Al seguirlos se archiva el contenido destino, nunca el enlace.',

  'archiveCreate.format.label': 'Formato',
  'archiveCreate.format.zip.label': 'ZIP',
  'archiveCreate.format.zip.hint': 'Se abre en todas partes. AES-256 si el motor está instalado.',
  'archiveCreate.format.tar.label': 'TAR',
  'archiveCreate.format.tar.hint': 'Archivo POSIX sin comprimir para herramientas.',
  'archiveCreate.format.targz.label': 'TAR.GZ',
  'archiveCreate.format.targz.hint': 'TAR comprimido; nivel gzip estándar.',
  'archiveCreate.format.7z.label': '7z',
  'archiveCreate.format.7z.hint': 'Archivos más chicos y cifrado de encabezados. Requiere 7-Zip.',

  'archiveCreate.engine.hint':
    '7z y ZIP con AES-256 requieren 7-Zip instalado. ZIP, TAR y TAR.GZ funcionan sin él.',
  'archiveCreate.engine.required': 'Instala 7-Zip para crear un archivo 7z.',

  'archiveCreate.level.label': 'Nivel de compresión',
  'archiveCreate.level.help':
    '0 guarda sin comprimir. Los niveles altos son más lentos y producen archivos más chicos.',
  'archiveCreate.level.store': '0 — Guardar (sin compresión)',
  'archiveCreate.level.value': '{level} — Comprimir',
  'archiveCreate.level.default': 'predeterminado',

  'archiveCreate.password.label': 'Contraseña (opcional)',
  'archiveCreate.password.placeholder': 'Contraseña',
  'archiveCreate.password.confirm': 'Confirmar contraseña',
  'archiveCreate.password.zipHelp':
    'Cifrado AES-256. Déjala vacía para un archivo sin cifrar. La contraseña nunca se guarda ni se registra.',
  'archiveCreate.password.sevenZipHelp':
    'Cifrado AES-256. Déjala vacía para un archivo sin cifrar. La contraseña nunca se guarda ni se registra.',
  'archiveCreate.password.encryptHeaders': 'Cifrar también los nombres de archivo (encabezados 7z)',
  'archiveCreate.password.mismatch': 'Las dos contraseñas no coinciden.',

  'archiveCreate.destination.default': 'Junto a la primera entrada',
  'archiveCreate.destination.useInput': 'Usar la carpeta de entrada',

  'archiveCreate.plan.title': 'Archivo',
  'archiveCreate.plan.sub': '{format} · nivel {level}',

  'archiveCreate.summary.aria': 'Resumen del plan del archivo',
  'archiveCreate.summary.entries': '{count} entradas',
  'archiveCreate.summary.entriesLabel': 'Entradas',
  'archiveCreate.summary.size': '{size} sin comprimir',
  'archiveCreate.summary.sizeLabel': 'Tamaño',
  'archiveCreate.summary.encrypted': 'Cifrado AES-256',
  'archiveCreate.summary.securityLabel': 'Seguridad',

  'archiveCreate.helper.add': 'Agrega al menos un archivo o carpeta para planificar el archivo.',
  'archiveCreate.helper.overLimit': 'Quita entradas hasta que la cola entre en el límite.',

  'archiveCreate.action.busy': 'Creando archivo…',
  'archiveCreate.action.idle': 'Crear archivo',
  'archiveCreate.action.one': 'Crear archivo con 1 elemento',
  'archiveCreate.action.many': 'Crear archivo con {count} elementos',
  'archiveCreate.action.cancel': 'Cancelar',

  'archiveCreate.status.waiting': 'Esperando el trabajo de archivo…',

  'archiveCreate.results.aria': 'Resultados del archivo',

  'archiveCreate.error.start': 'No se pudo iniciar el trabajo de archivo.',
  'archiveCreate.error.plan': 'Falló el plan del archivo.',
  'archiveCreate.error.inspect': 'No se pudieron inspeccionar las rutas elegidas.',
  'archiveCreate.error.status': 'No se pudo leer el estado del trabajo.',
  'archiveCreate.error.cancel': 'No se pudo cancelar el trabajo.',
  'archiveCreate.error.openFile': 'No se pudo abrir el archivo.',
  'archiveCreate.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
