export const renameEs = {
  'rename.eyebrow': 'Renombrar',
  'rename.titleLead': 'Renombra archivos',
  'rename.titleTail': 'con una plantilla',
  'rename.sub':
    'Construye el nombre nuevo con tokens, revisa cada cambio y confirma antes de renombrar en el lugar. Todo se ejecuta en tu equipo.',
  'rename.localBadge': 'Solo local',

  'rename.intake.title': 'Archivos',
  'rename.intake.sub':
    'Todos los archivos deben estar en la misma carpeta. Renombrar nunca mueve un archivo a otra carpeta.',
  'rename.intake.dropTitle': 'Suelta archivos para renombrar',
  'rename.intake.dropHint': 'Cualquier tipo de archivo. Nada se sube.',
  'rename.intake.dropAria': 'Agregar archivos para renombrar',
  'rename.intake.choose': 'Elegir archivos',
  'rename.intake.clear': 'Limpiar',
  'rename.intake.actionsAria': 'Acciones de archivos',

  'rename.notice.rejectedOne': '{name} se omitió.',
  'rename.notice.rejectedMany': '{count} archivos se omitieron.',
  'rename.notice.duplicateOne': '{name} ya está en la lista.',
  'rename.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'rename.options.title': 'Plantilla',
  'rename.options.sub':
    'Escribe un nombre e inserta tokens donde corresponda un valor.',
  'rename.options.badge': 'Revisar primero',

  'rename.template.label': 'Plantilla del nombre nuevo',
  'rename.template.placeholder': 'p. ej. {date}-{name}-{counter}',
  'rename.template.help':
    'El texto literal se mantiene tal como se escribe. {ext} incluye el punto, así que {name}{ext} conserva el nombre original.',

  'rename.tokens.label': 'Insertar un token',
  'rename.tokens.insert': 'Insertar {token}',
  'rename.tokens.help':
    'Los tokens se insertan en el cursor. Los tokens desconocidos se rechazan antes de renombrar cualquier archivo.',

  'rename.token.name': '{name}',
  'rename.token.nameHint': 'Nombre original sin la extensión',
  'rename.token.ext': '{ext}',
  'rename.token.extHint': 'Extensión original, incluido el punto',
  'rename.token.counter': '{counter}',
  'rename.token.counterHint':
    'Contador que sigue el inicio, el paso y el relleno',
  'rename.token.date': '{date}',
  'rename.token.dateHint': 'Fecha de modificación del archivo (AAAA-MM-DD)',
  'rename.token.time': '{time}',
  'rename.token.timeHint': 'Hora de modificación del archivo (HH-MM-SS)',
  'rename.token.exifDate': '{exifDate}',
  'rename.token.exifDateHint':
    'Fecha EXIF de captura, o la fecha de modificación con una advertencia',
  'rename.token.exifModel': '{exifModel}',
  'rename.token.exifModelHint':
    'Modelo de cámara EXIF, limpiado para usarlo en un nombre de archivo',
  'rename.token.width': '{width}',
  'rename.token.widthHint':
    'Ancho de la imagen en píxeles, o 0 con una advertencia',
  'rename.token.height': '{height}',
  'rename.token.heightHint':
    'Alto de la imagen en píxeles, o 0 con una advertencia',
  'rename.token.hash8': '{hash8}',
  'rename.token.hash8Hint':
    'Los primeros 8 caracteres hexadecimales del digest SHA-256',

  'rename.counter.start': 'Inicio',
  'rename.counter.step': 'Paso',
  'rename.counter.pad': 'Relleno',
  'rename.counter.help':
    'El contador sigue el orden de la lista de archivos. El relleno agrega ceros a la izquierda.',

  'rename.case.label': 'Mayúsculas y minúsculas',
  'rename.case.keep': 'Mantener como se escribe',
  'rename.case.lower': 'minúsculas',
  'rename.case.upper': 'MAYÚSCULAS',

  'rename.normalize.label': 'Normalización Unicode',
  'rename.normalize.help':
    'NFC es el valor predeterminado. La normalización cambia acentos codificados como caracteres combinables, nunca las letras visibles.',
  'rename.normalize.nfc': 'NFC (predeterminado)',
  'rename.normalize.nfd': 'NFD',
  'rename.normalize.none': 'No normalizar',

  'rename.preview.title': 'Vista previa',
  'rename.preview.sub':
    'Cada archivo muestra su nombre actual y el nombre que recibirá.',
  'rename.preview.aria': 'Vista previa del renombrado',
  'rename.preview.loading': 'Comprobando nombres…',
  'rename.preview.empty':
    'Agrega archivos y una plantilla para ver los nombres nuevos.',
  'rename.preview.changed': 'Se renombra',
  'rename.preview.unchanged': 'Sin cambios',
  'rename.preview.caseOnly': 'Solo cambia mayúsculas',
  'rename.preview.collisionOne': '1 conflicto',
  'rename.preview.collisionMany': '{count} conflictos',

  'rename.helper.addFile':
    'Agrega al menos un archivo para iniciar la vista previa.',
  'rename.helper.addTemplate': 'Escribe una plantilla o inserta un token.',
  'rename.helper.planning': 'Comprobando los nombres en esta carpeta…',
  'rename.helper.collisions':
    'Resuelve todos los conflictos antes de ejecutar. Ningún archivo se sobrescribirá.',
  'rename.helper.unchanged':
    'Todos los archivos ya tienen este nombre, así que no hay nada que renombrar.',

  'rename.action.busy': 'Renombrando…',
  'rename.action.planning': 'Comprobando nombres…',
  'rename.action.idle': 'Renombrar archivos',
  'rename.action.one': 'Renombrar 1 archivo',
  'rename.action.many': 'Renombrar {count} archivos',
  'rename.action.cancel': 'Cancelar',

  'rename.confirm.title': '¿Renombrar archivos en el lugar?',
  'rename.confirm.body':
    'Se renombrarán {files} en su carpeta actual. La vista previa es el plan exacto.',
  'rename.confirm.inPlace':
    'Los archivos se renombran en el lugar. No se copia nada ni se mueve a otra carpeta. Puedes deshacerlo desde Ajustes → Papelera e historial.',
  'rename.confirm.cancel': 'Volver',
  'rename.confirm.run': 'Renombrar {files}',

  'rename.results.aria': 'Resultados del renombrado',
  'rename.status.waiting': 'Esperando para renombrar',
  'rename.error.start': 'No se pudo iniciar el renombrado.',
  'rename.error.plan': 'No se pudo construir la vista previa.',
  'rename.error.planTitle': 'Este renombrado todavía no puede ejecutarse.',
  'rename.error.inspect': 'No se pudo inspeccionar un archivo.',
  'rename.error.status': 'El estado del trabajo no está disponible.',
  'rename.error.cancel': 'No se pudo cancelar el renombrado.',
  'rename.error.openFile': 'No se pudo abrir el archivo.',
  'rename.error.openFolder': 'No se pudo abrir la carpeta.',

  'rename.problem.templateRequired': 'Agrega una plantilla antes de renombrar.',
  'rename.problem.templateInvalid': 'La plantilla tiene una llave sin cerrar.',
  'rename.problem.tokenUnknown':
    'La plantilla contiene un token que no existe.',
  'rename.problem.nameEmpty':
    'La plantilla produjo un nombre de archivo vacío.',
  'rename.problem.nameInvalid':
    'El nombre contiene caracteres o separadores que un nombre de archivo no puede usar.',
  'rename.problem.nameReserved':
    'El nombre es un nombre de dispositivo reservado de Windows.',
  'rename.problem.nameTooLong': 'El nombre supera los 255 bytes.',
  'rename.problem.targetExists':
    'Ya existe un archivo con el nombre nuevo en esta carpeta.',
  'rename.problem.duplicateTarget':
    'Dos archivos recibirían el mismo nombre nuevo.',
  'rename.problem.duplicateInput': 'El mismo archivo se agregó dos veces.',
  'rename.problem.mixedDirectories':
    'Todos los archivos deben estar en la misma carpeta.',
  'rename.problem.inputRequired': 'Agrega al menos un archivo.',
  'rename.problem.inputNotFound': 'No se encontró un archivo.',
  'rename.problem.inputUnsupported':
    'Solo se pueden renombrar archivos regulares.',
  'rename.problem.optionInvalid': 'Una de las opciones no es válida.',
  'rename.problem.caseInvalid':
    'La opción de mayúsculas y minúsculas no es válida.',
  'rename.problem.normalizeInvalid':
    'La opción de normalización no es válida.',
  'rename.problem.counterInvalid':
    'Los valores del contador no son válidos.',
  'rename.problem.planNotConfirmed':
    'Revisa y confirma la vista previa antes de ejecutar.',
  'rename.problem.planStale':
    'Los archivos o las opciones cambiaron desde la vista previa. Revísala de nuevo.',
  'rename.problem.sourceChanged':
    'Un archivo cambió desde la vista previa. Vuelve a planificar el renombrado.',
  'rename.problem.execution': 'No se pudo renombrar un archivo.',
  'rename.problem.verifyFailed': 'No se pudo verificar el renombrado.',
  'rename.problem.cancelled': 'El renombrado se canceló.',
  'rename.problem.planMismatch':
    'El plan no coincide con estos archivos. Vuelve a planificar el renombrado.',
  'rename.problem.hashFailed':
    'No se pudo leer un archivo para el token {hash8}.',
} as const;
