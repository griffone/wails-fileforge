export const checksumEs = {
  'checksum.eyebrow': 'Integridad',
  'checksum.titleLead': 'Calcula y verifica',
  'checksum.titleTail': 'cada archivo',
  'checksum.sub':
    'Escribe archivos sha256sum compatibles o comprueba tus archivos contra una lista existente. Todo se ejecuta en tu equipo.',
  'checksum.localBadge': 'Solo local',

  'checksum.intake.title': 'Archivos',
  'checksum.intake.sub':
    'Hasta 100 archivos por trabajo. Cada archivo se lee en bloques acotados.',
  'checksum.intake.dropTitle': 'Suelta archivos para calcular su hash',
  'checksum.intake.dropHint': 'Cualquier tipo de archivo. Nada se sube a internet.',
  'checksum.intake.dropAria': 'Agregar archivos para calcular checksums',
  'checksum.intake.choose': 'Elegir archivos',
  'checksum.intake.clear': 'Limpiar',
  'checksum.intake.limit': 'Hasta {count} archivos por trabajo.',
  'checksum.intake.overLimit':
    '{selected} archivos seleccionados. Quita {over} para respetar el límite de {limit} archivos.',

  'checksum.notice.rejectedOne': 'Se omitió {name}.',
  'checksum.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'checksum.notice.duplicateOne': '{name} ya está en la lista.',
  'checksum.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'checksum.options.title': 'Opciones de checksum',
  'checksum.options.sub': 'Elige qué escribir o verificar.',

  'checksum.mode.label': 'Modo',
  'checksum.mode.generate.label': 'Generar',
  'checksum.mode.generate.hint': 'Escribe un archivo con cada huella',
  'checksum.mode.verify.label': 'Verificar',
  'checksum.mode.verify.hint': 'Compara los archivos con archivos existentes',

  'checksum.algorithm.label': 'Algoritmo',
  'checksum.algorithm.help':
    'SHA-256 es el predeterminado. SHA-1 y MD5 existen para listas de checksums antiguas.',
  'checksum.algorithm.sha256.label': 'SHA-256',
  'checksum.algorithm.sha256.hint': 'Recomendado',
  'checksum.algorithm.sha1.label': 'SHA-1',
  'checksum.algorithm.sha1.hint': 'Heredado',
  'checksum.algorithm.md5.label': 'MD5',
  'checksum.algorithm.md5.hint': 'Heredado',

  'checksum.sidecar.writeLabel':
    'Escribir un archivo de checksum junto a cada archivo',
  'checksum.sidecar.writeHelp':
    'Se llama <nombre>.<algoritmo> y usa el formato sha256sum, así `sha256sum -c` puede comprobarlo.',
  'checksum.sidecar.offHelp': 'La huella solo aparece en los resultados.',
  'checksum.sidecar.digestOnly': 'Solo huella',
  'checksum.sidecar.explicitLabel': 'Archivo de checksums',
  'checksum.sidecar.explicitHelp':
    'Déjalo vacío para leer <nombre>.<algoritmo> junto a cada archivo.',
  'checksum.sidecar.choose': 'Elegir archivo de checksums',
  'checksum.sidecar.clear': 'Usar el archivo junto a cada archivo',

  'checksum.plan.title': 'Archivos a escribir',
  'checksum.plan.sub': 'Revisa los archivos de checksum antes de ejecutar.',
  'checksum.plan.titleDigest': 'Archivos a calcular',
  'checksum.plan.subDigest':
    'No se escribe nada; cada huella aparece en los resultados.',
  'checksum.plan.titleVerify': 'Checksums a leer',
  'checksum.plan.subVerify':
    'Cada archivo se compara con estos checksums. No se escribe nada.',
  'checksum.destination.original': 'Junto a cada original',
  'checksum.destination.convention': 'Junto a cada archivo (predeterminado)',

  'checksum.badge.summary': '{value} · {detail}',

  'checksum.action.idle': 'Generar checksums',
  'checksum.action.generateOne': 'Generar checksum',
  'checksum.action.generateMany': 'Generar {count} checksums',
  'checksum.action.verify': 'Verificar checksums',
  'checksum.action.verifyOne': 'Verificar checksum',
  'checksum.action.verifyMany': 'Verificar {count} checksums',
  'checksum.action.busy': 'Procesando…',
  'checksum.action.cancel': 'Cancelar',

  'checksum.helper.addFile':
    'Agrega archivos para calcular o verificar sus checksums.',
  'checksum.helper.overLimit':
    'Quita archivos para respetar el límite por trabajo.',

  'checksum.status.waiting': 'En cola…',
  'checksum.error.start': 'No se pudo iniciar el trabajo de checksums.',
  'checksum.error.plan': 'No se pudo preparar el plan de checksums.',
  'checksum.error.inspect': 'No se pudieron leer los archivos seleccionados.',
  'checksum.error.status': 'El estado del trabajo no está disponible.',
  'checksum.error.cancel': 'No se pudo cancelar el trabajo.',
  'checksum.error.openFile': 'No se pudo abrir el archivo.',
  'checksum.error.openFolder': 'No se pudo mostrar el archivo.',

  'checksum.results.title': 'Huellas',
  'checksum.results.sub': 'El verificador recalculó cada huella de esta lista.',
  'checksum.results.aria': 'Checksums por archivo',
  'checksum.results.copy': 'Copiar la huella de {name}',
  'checksum.results.copied': 'Huella copiada.',
  'checksum.results.copyFailed': 'No se pudo copiar la huella.',
  'checksum.results.expected': 'Esperado {digest}',
  'checksum.results.verified': 'Verificado',
  'checksum.results.mismatch': 'No coincide',
  'checksum.results.failed': 'Falló',
};
