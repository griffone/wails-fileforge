/**
 * Página de conformidad PDF: preparación PDF/A y PDF/UA, con veraPDF opcional.
 */
export const pdfConformanceEs = {
  'pdfConformance.page.eyebrow': 'PDF · Conformidad',
  'pdfConformance.page.titleLead': 'Comprobar la preparación',
  'pdfConformance.page.titleTail': 'PDF/A y PDF/UA',
  'pdfConformance.page.sub':
    'Inspecciona la estructura, las fuentes, el etiquetado y la identificación XMP de un PDF y escribe un informe JSON. Si veraPDF está instalado, ejecuta el validador autoritativo.',
  'pdfConformance.output.sub':
    'Escribe <nombre>_conformance.json junto al PDF. El PDF de entrada nunca se modifica.',
  'pdfConformance.action.idle': 'Agrega PDFs para continuar',
  'pdfConformance.action.one': 'Comprobar conformidad',
  'pdfConformance.action.many': 'Comprobar conformidad en {count} PDFs',
  'pdfConformance.action.busy': 'Procesando…',
  'pdfConformance.helper.addOne': 'Agrega al menos un PDF.',

  'pdfConformance.profile.label': 'Perfil',
  'pdfConformance.profile.help':
    'El perfil es el estándar objetivo. El informe sigue indicando qué solo pudo comprobarse de forma aproximada.',
  'pdfConformance.profile.pdfa-1b': 'PDF/A-1b',
  'pdfConformance.profile.pdfa-2b': 'PDF/A-2b',
  'pdfConformance.profile.pdfa-3b': 'PDF/A-3b',
  'pdfConformance.profile.pdfa-4': 'PDF/A-4',
  'pdfConformance.profile.pdfua-1': 'PDF/UA-1',

  'pdfConformance.mode.label': 'Modo de comprobación',
  'pdfConformance.mode.readiness': 'Preparación',
  'pdfConformance.mode.readiness.help':
    'Inspección integrada: identificador XMP, intención de salida, fuentes incrustadas, cifrado, etiquetado, idioma y texto alternativo de figuras. Sin binarios externos.',
  'pdfConformance.mode.authoritative': 'Autoritativo',
  'pdfConformance.mode.authoritative.help':
    'Ejecuta veraPDF con el perfil seleccionado y asigna sus reglas fallidas. Requiere Java 8-21.',
  'pdfConformance.mode.authoritative.unavailable':
    'veraPDF no está instalado, por lo que el modo autoritativo no está disponible. Instala Java 8-21 y la CLI de veraPDF para habilitarlo.',
  'pdfConformance.note.readiness':
    'El resultado integrado es una comprobación de preparación, no una certificación; solo el modo autoritativo con veraPDF ejecuta el validador de referencia.',

  'pdfConformance.results.title': 'Resultados',
  'pdfConformance.results.sub':
    'Estado por comprobación y, en modo autoritativo, las reglas fallidas de veraPDF.',
  'pdfConformance.results.meta': '{profile} · {mode}',
  'pdfConformance.results.check': 'Comprobación',
  'pdfConformance.results.status': 'Estado',
  'pdfConformance.results.reason': 'Motivo',
  'pdfConformance.results.failedRules': '{count} reglas fallidas',
  'pdfConformance.results.noFailedRules': 'Sin reglas fallidas.',
  'pdfConformance.results.verdict.ready': 'Apto',
  'pdfConformance.results.verdict.notReady': 'No apto',
  'pdfConformance.results.verdict.compliant': 'Conforme',
  'pdfConformance.results.verdict.nonCompliant': 'No conforme',
  'pdfConformance.results.ruleContext': 'Contexto: {context}',

  'pdfConformance.status.pass': 'Correcto',
  'pdfConformance.status.fail': 'Falla',
  'pdfConformance.status.warn': 'Advertencia',
  'pdfConformance.status.unknown': 'Desconocido',
} as const;
