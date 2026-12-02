export const docToMarkdownEs = {
  'docToMarkdown.page.eyebrow': 'Documentos',
  'docToMarkdown.page.titleLead': 'Convierte documentos en',
  'docToMarkdown.page.titleTail': 'Markdown',
  'docToMarkdown.page.sub':
    'Exporta archivos DOCX, PDF, HTML, EPUB y TXT a Markdown. El resultado indica qué conservó la conversión y qué se perdió, porque el informe de fidelidad es parte de la salida.',
  'docToMarkdown.page.localBadge': 'Solo local',

  'docToMarkdown.intake.title': 'Documentos',
  'docToMarkdown.intake.sub':
    'Agrega uno o varios documentos. Cada archivo genera su propio Markdown junto al original o en la carpeta que elijas.',
  'docToMarkdown.intake.dropTitle': 'Suelta documentos para exportar',
  'docToMarkdown.intake.dropHint': 'o elige archivos abajo',
  'docToMarkdown.intake.dropAria': 'Agregar documentos a la cola de Markdown',
  'docToMarkdown.intake.choose': 'Elegir archivos',
  'docToMarkdown.intake.clear': 'Limpiar',
  'docToMarkdown.intake.count': '{count} seleccionados',
  'docToMarkdown.intake.formats': 'DOCX · PDF · HTML · EPUB · TXT',
  'docToMarkdown.intake.limit':
    'Los archivos no compatibles se rechazan antes de planificar el trabajo.',
  'docToMarkdown.intake.unsupported':
    '{count} archivos seleccionados no son DOCX, PDF, HTML, EPUB o TXT. Quítalos para ejecutar.',

  'docToMarkdown.notice.rejectedOne': '1 archivo no es un documento compatible.',
  'docToMarkdown.notice.rejectedMany': '{count} archivos no son documentos compatibles.',
  'docToMarkdown.notice.duplicateOne': '1 documento ya estaba en la cola.',
  'docToMarkdown.notice.duplicateMany': '{count} documentos ya estaban en la cola.',

  'docToMarkdown.options.title': 'Opciones de Markdown',
  'docToMarkdown.options.sub':
    'Elige cómo se escriben los títulos y las tablas. Cada cambio actualiza el plan antes de ejecutar.',
  'docToMarkdown.options.headingStyle': 'Títulos',
  'docToMarkdown.options.headingStyleHelp':
    'ATX usa marcadores #; setext subraya los títulos de nivel 1 y 2 con = y -.',
  'docToMarkdown.options.headingAtx': 'ATX (# Título)',
  'docToMarkdown.options.headingSetext': 'Setext (subrayado)',
  'docToMarkdown.options.tableStyle': 'Tablas',
  'docToMarkdown.options.tableStyleHelp':
    'Las tablas de tuberías son Markdown estándar. Las tablas HTML conservan celdas combinadas y bloques por celda, pero no todos los lectores procesan HTML crudo.',
  'docToMarkdown.options.tablePipe': 'Tabla de tuberías',
  'docToMarkdown.options.tableHtml': 'Tabla HTML',
  'docToMarkdown.options.extractImages': 'Extraer imágenes a una carpeta',
  'docToMarkdown.options.extractImagesHelp':
    'Las imágenes se guardan en <nombre>_assets junto al Markdown y se enlazan de forma relativa. Las imágenes idénticas se escriben una sola vez.',
  'docToMarkdown.options.frontMatter': 'Agregar front matter YAML',
  'docToMarkdown.options.frontMatterHelp':
    'Agrega un título y el nombre del archivo de origen al inicio de cada Markdown.',
  'docToMarkdown.options.writeReport': 'Guardar el informe de fidelidad en un archivo',
  'docToMarkdown.options.writeReportHelp':
    'El informe siempre se muestra en los resultados. Esta opción también lo guarda como <nombre>.report.json.',
  'docToMarkdown.options.maxPages': 'Límite de páginas del PDF',
  'docToMarkdown.options.maxPagesHelp':
    'Un PDF con más páginas falla antes de escribir nada. Entre 1 y 2000.',
  'docToMarkdown.options.ocrTitle': 'PDF escaneados',
  'docToMarkdown.options.ocr': 'Aplicar OCR a PDF escaneados con tesseract',
  'docToMarkdown.options.ocrHelp':
    'Desactivado por defecto. Un PDF sin capa de texto se rechaza en lugar de adivinarse.',
  'docToMarkdown.options.ocrWarning':
    'El OCR se ejecuta localmente y página por página. Es más lento que extraer texto y el texto reconocido puede diferir de la página.',
  'docToMarkdown.options.ocrMissing':
    'tesseract no está instalado o no tiene datos de idioma. Los PDF escaneados fallarán hasta instalarlo.',

  'docToMarkdown.output.title': 'Salida Markdown',
  'docToMarkdown.output.sub':
    'Cada documento conserva su nombre con extensión .md. Un informe y una carpeta de recursos pueden quedar junto a él.',
  'docToMarkdown.plan.title': 'Archivos Markdown',
  'docToMarkdown.plan.sub': 'Títulos: {heading} · Tablas: {table}',
  'docToMarkdown.destination.default': 'Junto a cada original',
  'docToMarkdown.destination.useInput': 'Usar la carpeta de origen',

  'docToMarkdown.helper.add': 'Agrega al menos un documento para planificar la exportación.',
  'docToMarkdown.helper.unsupported': 'Quita los archivos no compatibles para ejecutar.',
  'docToMarkdown.action.run': 'Exportar a Markdown',
  'docToMarkdown.action.busy': 'Exportando…',
  'docToMarkdown.action.cancel': 'Cancelar',

  'docToMarkdown.status.waiting': 'Esperando el trabajo de Markdown…',

  'docToMarkdown.report.title': 'Informe de fidelidad',
  'docToMarkdown.report.sub':
    'Qué contiene cada archivo Markdown y cada pérdida que la conversión tuvo que aceptar.',
  'docToMarkdown.report.aria': 'Informe de fidelidad por archivo',
  'docToMarkdown.report.format': 'Origen',
  'docToMarkdown.report.headings': 'Títulos',
  'docToMarkdown.report.tables': 'Tablas',
  'docToMarkdown.report.images': 'Imágenes',
  'docToMarkdown.report.imagesWritten': 'Imágenes escritas',
  'docToMarkdown.report.links': 'Enlaces',
  'docToMarkdown.report.lists': 'Listas',
  'docToMarkdown.report.codeBlocks': 'Bloques de código',
  'docToMarkdown.report.pages': 'Páginas del PDF',
  'docToMarkdown.report.ocrPages': 'Páginas con OCR',
  'docToMarkdown.report.warnings': 'Pérdidas y advertencias',
  'docToMarkdown.report.noWarnings': 'Esta conversión no perdió nada.',
  'docToMarkdown.report.failed': 'Este archivo falló y no tiene informe.',
  'docToMarkdown.report.empty': 'Ejecuta una exportación para ver el informe de fidelidad.',

  'docToMarkdown.error.start': 'No se pudo iniciar el trabajo de Markdown.',
  'docToMarkdown.error.plan': 'Falló el plan de Markdown.',
  'docToMarkdown.error.inspect': 'No se pudieron inspeccionar los documentos seleccionados.',
  'docToMarkdown.error.status': 'No se pudo leer el estado del trabajo.',
  'docToMarkdown.error.cancel': 'No se pudo cancelar el trabajo.',
  'docToMarkdown.error.openFile': 'No se pudo abrir el archivo Markdown.',
  'docToMarkdown.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
