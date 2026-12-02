export const toolErrorEs = {
  'toolError.outputExists.title': 'Ya existe un archivo con ese nombre.',
  'toolError.outputExists.description':
    'FileForge no lo sobrescribirá. Elige otro nombre o carpeta.',
  'toolError.outputDirUnusable.title': 'Esa carpeta no se puede usar.',
  'toolError.outputDirUnusable.description':
    'Elige una carpeta en la que puedas escribir.',
  'toolError.inputNotFound.title': 'No se encontró ese archivo.',
  'toolError.inputNotFound.description':
    'Puede que se haya movido o eliminado. Agrégalo de nuevo.',
  'toolError.formatUnsupported.title': 'Ese formato no es compatible.',
  'toolError.formatUnsupported.description':
    'Elige un formato compatible o un archivo distinto.',
  'toolError.offline.title': 'El modo sin conexión bloqueó esta acción.',
  'toolError.offline.description': 'Desactiva el modo sin conexión en Ajustes → Privacidad para permitir la solicitud.',
  'toolError.dependencyMissing.title': 'Falta una herramienta necesaria.',
  'toolError.dependencyMissing.description':
    'Instala la dependencia que falta y vuelve a intentarlo.',
  'toolError.protectedInput.title': 'Este PDF está protegido con contraseña.',
  'toolError.protectedInput.description':
    'Ábrelo una vez con la contraseña, guarda una copia desbloqueada y agrega ese archivo.',
  'toolError.cancelled.title': 'Cancelado.',
  'toolError.cancelled.description': 'No se modificó ningún archivo.',
  'toolError.noBookmarks.title': 'Este PDF no tiene marcadores.',
  'toolError.noBookmarks.description':
    'Elige Todas las páginas, Rangos de páginas, Páginas seleccionadas o Páginas por archivo.',
  'toolError.unclassified.title': 'Este error no se pudo clasificar.',
  'toolError.unclassified.description':
    'Abre Detalles para ver la causa técnica. FileForge no lo reintentará automáticamente.',
  'toolError.checksumMismatch.title': 'La huella no coincide.',
  'toolError.checksumMismatch.description':
    'Este archivo no coincide con la huella esperada. Puede haber cambiado o estar dañado.',
  'toolError.sidecarMissing.title': 'No se encontró el archivo de checksums.',
  'toolError.sidecarMissing.description':
    'Genera primero un archivo de checksum o elige el archivo que lista estos archivos.',
  'toolError.sidecarInvalid.title': 'Ese archivo de checksums no se puede usar.',
  'toolError.sidecarInvalid.description':
    'No tiene una línea de huella usable para este archivo. Elige otro archivo de checksums.',
  'toolError.generic.title': 'Algo salió mal.',
} as const;
