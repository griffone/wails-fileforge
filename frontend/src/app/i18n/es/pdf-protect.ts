/**
 * Página de protección PDF: cifrado, descifrado y permisos.
 */
export const pdfProtectEs = {
  'pdfProtect.page.eyebrow': 'PDF · Proteger',
  'pdfProtect.page.titleLead': 'Cifrar, desbloquear',
  'pdfProtect.page.titleTail': 'o definir permisos',
  'pdfProtect.page.sub':
    'Aplica cifrado AES, elimina el cifrado con la contraseña de usuario, o cambia los permisos de impresión, copia, modificación y anotaciones.',
  'pdfProtect.output.sub':
    'Cifrar y permisos escriben <nombre>_protected.pdf; descifrar escribe <nombre>_unlocked.pdf.',
  'pdfProtect.action.idle': 'Agrega PDFs para continuar',
  'pdfProtect.action.one': 'Ejecutar protección',
  'pdfProtect.action.many': 'Ejecutar protección en {count} PDFs',
  'pdfProtect.action.busy': 'Procesando…',
  'pdfProtect.helper.addOne': 'Agrega al menos un PDF.',

  'pdfProtect.mode.label': 'Operación',
  'pdfProtect.mode.encrypt': 'Cifrar',
  'pdfProtect.mode.encrypt.help': 'Agrega una contraseña de usuario y el conjunto de permisos elegido.',
  'pdfProtect.mode.decrypt': 'Quitar cifrado',
  'pdfProtect.mode.decrypt.help':
    'Requiere la contraseña de usuario actual. Una contraseña incorrecta es un error.',
  'pdfProtect.mode.permissions': 'Cambiar permisos',
  'pdfProtect.mode.permissions.help':
    'Conserva las contraseñas actuales y reescribe los permisos. pdfcpu requiere la contraseña de propietario.',

  'pdfProtect.encryption.label': 'Cifrado',
  'pdfProtect.encryption.aes256': 'AES-256',
  'pdfProtect.encryption.aes128': 'AES-128',
  'pdfProtect.encryption.help': 'Ambos son AES; 256 bits es el valor predeterminado y la opción más fuerte.',

  'pdfProtect.password.user': 'Contraseña de usuario',
  'pdfProtect.password.user.help': 'La contraseña que un lector pide al abrir el PDF.',
  'pdfProtect.password.confirm': 'Confirmar contraseña de usuario',
  'pdfProtect.password.owner': 'Contraseña de propietario',
  'pdfProtect.password.owner.help':
    'Opcional al cifrar: vacía significa que la contraseña de usuario también es la de propietario. Obligatoria para cambiar permisos.',
  'pdfProtect.password.notStored':
    'Las contraseñas se usan solo para esta ejecución. FileForge no las guarda, no las recuerda entre ejecuciones y no las escribe en registros, historial, eventos de trabajo ni en el registro de auditoría de MCP.',
  'pdfProtect.password.required': 'Ingresa una contraseña de usuario.',
  'pdfProtect.password.confirmMismatch': 'Las dos contraseñas de usuario no coinciden.',
  'pdfProtect.password.ownerRequired': 'Ingresa la contraseña de propietario para cambiar permisos.',

  'pdfProtect.permissions.label': 'Permisos',
  'pdfProtect.permissions.print': 'Permitir impresión',
  'pdfProtect.permissions.copy': 'Permitir copiar texto y gráficos',
  'pdfProtect.permissions.modify': 'Permitir modificar el contenido',
  'pdfProtect.permissions.annotate': 'Permitir anotaciones y rellenar formularios',
  'pdfProtect.permissions.help':
    'Si no seleccionas ninguno, el documento niega los cuatro. Son indicadores PDF, no un sistema DRM.',

  'pdfProtect.warning.permissions':
    'Los permisos son indicadores PDF orientativos. Un lector conforme debería respetarlos, pero FileForge no puede obligar a un lector o herramienta concreta.',
  'pdfProtect.warning.irreversible':
    'Guarda las contraseñas en un lugar seguro. Sin ellas el archivo cifrado no se puede volver a abrir.',

  'pdfProtect.badge.encrypt': 'Cifrado AES',
  'pdfProtect.badge.decrypt': 'Quitar cifrado',
  'pdfProtect.badge.permissions': 'Indicadores de permisos',
  'pdfProtect.note.verification':
    'FileForge verifica la salida: solo debe abrirse con la contraseña, la cantidad de páginas debe coincidir y los permisos escritos se leen de vuelta. No prueba un lector de terceros.',
} as const;
