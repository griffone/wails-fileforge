/**
 * Página del inspector de facturas electrónicas: inspección de Factur-X y ZUGFeRD.
 */
export const pdfEinvoiceEs = {
  'pdfEinvoice.page.eyebrow': 'PDF · Factura electrónica',
  'pdfEinvoice.page.titleLead': 'Inspeccionar facturas',
  'pdfEinvoice.page.titleTail': 'Factur-X y ZUGFeRD',
  'pdfEinvoice.page.sub':
    'Lee la factura CII incrustada en un PDF: perfil, partes, líneas, desglose de impuestos y totales. El resultado es una inspección estructural, no una certificación EN 16931.',
  'pdfEinvoice.output.sub':
    'Escribe <nombre>_invoice.json junto al PDF. El PDF de entrada nunca se modifica.',
  'pdfEinvoice.action.idle': 'Agrega PDFs para continuar',
  'pdfEinvoice.action.one': 'Inspeccionar factura electrónica',
  'pdfEinvoice.action.many': 'Inspeccionar facturas electrónicas en {count} PDFs',
  'pdfEinvoice.action.busy': 'Procesando…',
  'pdfEinvoice.helper.addOne': 'Agrega al menos un PDF.',
  'pdfEinvoice.badge': 'Informe JSON',

  'pdfEinvoice.note.structural':
    'Solo inspección estructural y aritmética; no es una certificación EN 16931 ni Schematron.',

  'pdfEinvoice.results.title': 'Resultados',
  'pdfEinvoice.results.sub':
    'La factura interpretada, sus totales y cada comprobación con los números utilizados.',
  'pdfEinvoice.results.verdict.valid': 'Aritmética consistente',
  'pdfEinvoice.results.verdict.invalid': 'Comprobaciones fallidas',
  'pdfEinvoice.results.meta': '{profile} · {attachment}',
  'pdfEinvoice.results.invoice': 'Factura',
  'pdfEinvoice.results.number': 'Número de factura',
  'pdfEinvoice.results.issueDate': 'Fecha de emisión',
  'pdfEinvoice.results.seller': 'Vendedor',
  'pdfEinvoice.results.buyer': 'Comprador',
  'pdfEinvoice.results.currency': 'Moneda',
  'pdfEinvoice.results.profile': 'Perfil',
  'pdfEinvoice.results.totals': 'Totales',
  'pdfEinvoice.results.lineTotal': 'Total de líneas',
  'pdfEinvoice.results.taxBasis': 'Base imponible',
  'pdfEinvoice.results.taxTotal': 'Total de impuestos',
  'pdfEinvoice.results.grandTotal': 'Total general',
  'pdfEinvoice.results.prepaid': 'Anticipo',
  'pdfEinvoice.results.duePayable': 'Importe a pagar',
  'pdfEinvoice.results.taxes': 'Desglose de impuestos',
  'pdfEinvoice.results.lines': 'Líneas de factura',
  'pdfEinvoice.results.checks': 'Comprobaciones',
  'pdfEinvoice.results.check': 'Comprobación',
  'pdfEinvoice.results.status': 'Estado',
  'pdfEinvoice.results.reason': 'Motivo',
  'pdfEinvoice.results.checkNumbers': 'Esperado {expected} · real {actual}',

  'pdfEinvoice.tax.category': 'Categoría',
  'pdfEinvoice.tax.rate': 'Tasa',
  'pdfEinvoice.tax.basis': 'Base',
  'pdfEinvoice.tax.calculated': 'Calculado',
  'pdfEinvoice.line.id': 'Línea',
  'pdfEinvoice.line.name': 'Descripción',
  'pdfEinvoice.line.quantity': 'Cantidad',
  'pdfEinvoice.line.unitPrice': 'Precio unitario',
  'pdfEinvoice.line.total': 'Total de línea',

  'pdfEinvoice.pdfa3.present': 'Contenedor PDF/A-3',
  'pdfEinvoice.pdfa3.missing': 'Sin contenedor PDF/A-3',

  'pdfEinvoice.profile.minimum': 'MINIMUM',
  'pdfEinvoice.profile.basic-wl': 'BASIC WL',
  'pdfEinvoice.profile.basic': 'BASIC',
  'pdfEinvoice.profile.en16931': 'EN 16931',
  'pdfEinvoice.profile.extended': 'EXTENDED',
  'pdfEinvoice.profile.unknown': 'Desconocido',

  'pdfEinvoice.status.pass': 'Correcto',
  'pdfEinvoice.status.fail': 'Falla',
  'pdfEinvoice.status.warn': 'Advertencia',
} as const;
