/**
 * Spanish overlays for every workbench destination. Keys mirror `en/tools.ts`
 * and stay id-based so `ToolRegistryService` can resolve them at runtime.
 */
export const toolsEs = {
  'tools.workspace.home.name': 'Inicio',
  'tools.workspace.home.navName': 'Inicio',
  'tools.workspace.home.description':
    'Busca en el área de trabajo, abre una herramienta y continúa donde lo dejaste.',

  'tools.tool.image.convert.name': 'Convertir imagen',
  'tools.tool.image.convert.navName': 'Convertir',
  'tools.tool.image.convert.description':
    'Convierte imágenes PNG, JPG, WebP, AVIF y GIF; lee HEIC/HEIF en modo individual o por lotes.',

  'tools.tool.image.crop.name': 'Recortar imagen',
  'tools.tool.image.crop.navName': 'Recortar',
  'tools.tool.image.crop.description':
    'Recorta una imagen a una proporción predefinida o a una región personalizada con vista previa en vivo.',

  'tools.tool.image.annotate.name': 'Anotar imagen',
  'tools.tool.image.annotate.navName': 'Anotar',
  'tools.tool.image.annotate.description':
    'Añade texto, flechas y cajas, y luego difumina o censura regiones antes de exportar.',

  'tools.tool.image.compress.name': 'Comprimir imagen',
  'tools.tool.image.compress.navName': 'Comprimir',
  'tools.tool.image.compress.description':
    'Comprime imágenes a un tamaño de archivo objetivo con reducción de escala opcional, incluida la salida AVIF y la entrada HEIC.',

  'tools.tool.image.watermark.name': 'Marca de agua',
  'tools.tool.image.watermark.navName': 'Marca de agua',
  'tools.tool.image.watermark.description':
    'Aplica marcas de agua con texto o un logo en nueve posiciones, con opacidad y mosaico.',

  'tools.tool.image.ocr.name': 'OCR de imagen',
  'tools.tool.image.ocr.navName': 'OCR',
  'tools.tool.image.ocr.description':
    'Extrae texto de imágenes con Tesseract local y, si lo deseas, genera un PDF con texto buscable.',

  'tools.tool.image.background.name': 'Quitar fondo',
  'tools.tool.image.background.navName': 'Quitar fondo',
  'tools.tool.image.background.description':
    'Elimina fondos de imágenes localmente y guarda un PNG transparente o un color elegido.',

  'tools.tool.image.resize.name': 'Cambiar tamaño',
  'tools.tool.image.resize.navName': 'Tamaño',
  'tools.tool.image.resize.description':
    'Cambia el tamaño de las imágenes a un valor predefinido, un porcentaje o un tamaño exacto, incluida la salida AVIF y la entrada HEIC.',

  'tools.tool.image.upscale.name': 'Ampliar imagen',
  'tools.tool.image.upscale.navName': 'Ampliar',
  'tools.tool.image.upscale.description':
    'Amplía imágenes 2x o 4x localmente con un paquete opcional de modelos ONNX.',

  'tools.tool.image.anonymize.name': 'Anonimizar rostros',
  'tools.tool.image.anonymize.navName': 'Anonimizar',
  'tools.tool.image.anonymize.description':
    'Difumina o aplica mosaico a los rostros detectados en imágenes localmente con un modelo ONNX fijado.',

  'tools.tool.pdf.merge.name': 'Unir PDF',
  'tools.tool.pdf.merge.navName': 'Unir',
  'tools.tool.pdf.merge.description':
    'Combina varios archivos PDF en un solo documento en el orden que elijas.',

  'tools.tool.pdf.split.name': 'Dividir PDF',
  'tools.tool.pdf.split.navName': 'Dividir',
  'tools.tool.pdf.split.description':
    'Divide un PDF en páginas, rangos, bloques de páginas o marcadores.',

  'tools.tool.pdf.crop.name': 'Recortar PDF',
  'tools.tool.pdf.crop.navName': 'Recortar',
  'tools.tool.pdf.crop.description':
    'Recorta páginas PDF con márgenes predefinidos o valores personalizados, individual o por lotes.',

  'tools.tool.pdf.optimize.name': 'Optimizar PDF',
  'tools.tool.pdf.optimize.navName': 'Optimizar',
  'tools.tool.pdf.optimize.description':
    'Comprime PDF y edita el título, el autor y los metadatos del documento.',

  'tools.tool.pdf.ocr.name': 'OCR de PDF',
  'tools.tool.pdf.ocr.navName': 'OCR',
  'tools.tool.pdf.ocr.description':
    'Haz que los PDF escaneados sean buscables con OCR local y un archivo de texto adjunto.',

  'tools.tool.pdf.rotate.name': 'Rotar PDF',
  'tools.tool.pdf.rotate.navName': 'Rotar',
  'tools.tool.pdf.rotate.description':
    'Rota todas las páginas o una selección 90, 180 o 270 grados',

  'tools.tool.pdf.remove_pages.name': 'Eliminar páginas de PDF',
  'tools.tool.pdf.remove_pages.navName': 'Eliminar páginas',
  'tools.tool.pdf.remove_pages.description':
    'Elimina las páginas seleccionadas y conserva el resto del documento',

  'tools.tool.pdf.reorder.name': 'Reordenar páginas de PDF',
  'tools.tool.pdf.reorder.navName': 'Reordenar',
  'tools.tool.pdf.reorder.description':
    'Reescribe el orden de páginas con una especificación explícita, o invierte el documento',

  'tools.tool.pdf.extract_images.name': 'Extraer imágenes de PDF',
  'tools.tool.pdf.extract_images.navName': 'Extraer imágenes',
  'tools.tool.pdf.extract_images.description':
    'Extrae las imágenes incrustadas a una carpeta con nombres sin colisiones',

  'tools.tool.doc.md_to_pdf.name': 'Markdown → PDF',
  'tools.tool.doc.md_to_pdf.navName': 'Markdown',
  'tools.tool.doc.md_to_pdf.description':
    'Convierte Markdown a PDF con encabezado y pie de página opcionales.',

  'tools.tool.doc.docx_to_pdf.name': 'DOCX → PDF',
  'tools.tool.doc.docx_to_pdf.navName': 'DOCX',
  'tools.tool.doc.docx_to_pdf.description':
    'Convierte documentos DOCX a PDF en modo individual o por lotes.',

  'tools.tool.doc.to_markdown.name': 'Documento → Markdown',
  'tools.tool.doc.to_markdown.navName': 'Exportar a Markdown',
  'tools.tool.doc.to_markdown.description':
    'Exporta documentos DOCX, PDF, HTML, EPUB y TXT a Markdown con un informe de fidelidad.',

  'tools.docs.editor.name': 'Editor de documentos',
  'tools.docs.editor.navName': 'Editor',
  'tools.docs.editor.description':
    'Redacta y da formato a un documento, guárdalo como archivo y expórtalo a Markdown, DOCX o PDF.',

  'tools.tool.video.convert.name': 'Convertir video',
  'tools.tool.video.convert.navName': 'Convertir',
  'tools.tool.video.convert.description':
    'Convierte videos MP4, MOV, MKV y WebM con progreso y tiempo restante en vivo.',

  'tools.tool.video.trim.name': 'Recortar video',
  'tools.tool.video.trim.navName': 'Recortar',
  'tools.tool.video.trim.description':
    'Recorta videos individuales o por lotes según la hora de inicio y fin que definas.',

  'tools.tool.video.merge.name': 'Unir video',
  'tools.tool.video.merge.navName': 'Unir',
  'tools.tool.video.merge.description':
    'Combina clips de video en un solo archivo en el orden que elijas.',

  'tools.tool.video.transcribe.name': 'Transcribir video',
  'tools.tool.video.transcribe.navName': 'Transcribir',
  'tools.tool.video.transcribe.description':
    'Transcribe video y audio localmente con Whisper. Sin subidas.',

  'tools.tool.video.audio_sync.name': 'Audio en video',
  'tools.tool.video.audio_sync.navName': 'Audio sync',
  'tools.tool.video.audio_sync.description':
    'Reemplaza o repara la pista de audio de un video con una fuente grabada aparte y mantén el video intacto.',

  'tools.tool.web.download.name': 'Descargar contenido',
  'tools.tool.web.download.navName': 'Descargar',
  'tools.tool.web.download.description':
    'Descarga un enlace como video MP4 o como pista de audio MP3.',

  'tools.tool.video.gif.name': 'Exportar GIF',
  'tools.tool.video.gif.navName': 'GIF',
  'tools.tool.video.gif.description':
    'Exporta un fragmento como GIF animado con paleta en dos pasadas.',

  'tools.tool.video.contact_sheet.name': 'Hoja de contactos',
  'tools.tool.video.contact_sheet.navName': 'Contactos',
  'tools.tool.video.contact_sheet.description':
    'Organiza cuadros muestreados de un video en una sola grilla de vista previa.',

  'tools.tool.video.anonymize.name': 'Anonimizar rostros en video',
  'tools.tool.video.anonymize.navName': 'Anonimizar',
  'tools.tool.video.anonymize.description':
    'Difumina o aplica mosaico a los rostros detectados en un video localmente, conservando la pista de audio.',

  'tools.tool.audio.extract.name': 'Extraer audio',
  'tools.tool.audio.extract.navName': 'Extraer',
  'tools.tool.audio.extract.description':
    'Extrae la pista de audio de un vídeo o archivo de audio como mp3, m4a, opus, wav o flac',

  'tools.tool.audio.convert.name': 'Convertir audio',
  'tools.tool.audio.convert.navName': 'Convertir',
  'tools.tool.audio.convert.description':
    'Convierte archivos de audio entre mp3, m4a, opus, wav y flac',

  'tools.tool.audio.normalize.name': 'Normalizar audio',
  'tools.tool.audio.normalize.navName': 'Normalizar',
  'tools.tool.audio.normalize.description':
    'Normalización de sonoridad EBU R128 en dos pasadas para objetivos de streaming, difusión o pódcast',

  'tools.tool.audio.chapters.name': 'Capítulos de audio',
  'tools.tool.audio.chapters.navName': 'Capítulos',
  'tools.tool.audio.chapters.description':
    'Divide una grabación larga en archivos de capítulo por silencio, intervalo fijo o marcas de capítulo incrustadas',

  'tools.tool.audio.tags.name': 'Etiquetas de audio',
  'tools.tool.audio.tags.navName': 'Etiquetas',
  'tools.tool.audio.tags.description':
    'Lee metadatos de audio en un archivo JSON o escribe una copia con las etiquetas de texto editadas',

  'tools.tool.pdf.images.name': 'Imágenes a PDF',
  'tools.tool.pdf.images.navName': 'Imágenes a PDF',
  'tools.tool.pdf.images.description':
    'Coloca varias imágenes en una cuadrícula de página y exporta un solo PDF.',

  'tools.tool.pdf.to_docx.name': 'PDF a DOCX',
  'tools.tool.pdf.to_docx.navName': 'A DOCX',
  'tools.tool.pdf.to_docx.description':
    'Convierte un PDF en un DOCX editable conservando fuentes, grosor, colores, imágenes, tablas y diseño de página.',

  'tools.tool.pdf.stamp.name': 'Sello PDF',
  'tools.tool.pdf.stamp.navName': 'Sello',
  'tools.tool.pdf.stamp.description':
    'Agrega números de página, numeración Bates, marcas de agua o un sello de imagen a las páginas del PDF.',

  'tools.tool.pdf.nup.name': 'N-up de PDF',
  'tools.tool.pdf.nup.navName': 'N-up',
  'tools.tool.pdf.nup.description':
    'Coloca varias páginas en una hoja o impone un folleto plegado.',

  'tools.tool.pdf.forms.name': 'Formularios de PDF',
  'tools.tool.pdf.forms.navName': 'Formularios',
  'tools.tool.pdf.forms.description':
    'Lee, completa y bloquea campos AcroForm, con importación JSON y valores CSV por lotes.',

  'tools.tool.pdf.protect.name': 'Proteger PDF',
  'tools.tool.pdf.protect.navName': 'Proteger',
  'tools.tool.pdf.protect.description':
    'Cifra con AES-128 o AES-256, quita el cifrado o define permisos de impresión, copia, modificación y anotación.',

  'tools.tool.pdf.flatten.name': 'Aplanar PDF',
  'tools.tool.pdf.flatten.navName': 'Aplanar',
  'tools.tool.pdf.flatten.description':
    'Bloquea los campos de formulario como solo lectura o aplana visualmente las anotaciones en la página con Ghostscript.',

  'tools.tool.pdf.conformance.name': 'Conformidad PDF',
  'tools.tool.pdf.conformance.navName': 'Conformidad',
  'tools.tool.pdf.conformance.description':
    'Comprueba la preparación para PDF/A y PDF/UA y ejecuta la validación autoritativa de veraPDF cuando está instalado.',

  'tools.tool.pdf.einvoice.name': 'Inspector de facturas electrónicas',
  'tools.tool.pdf.einvoice.navName': 'Factura electrónica',
  'tools.tool.pdf.einvoice.description':
    'Inspecciona el XML de factura Factur-X o ZUGFeRD dentro de un PDF: perfil, partes, totales y aritmética.',

  'tools.system.status.name': 'Estado del sistema',
  'tools.system.status.navName': 'Estado',
  'tools.system.status.description':
    'Inspecciona las herramientas registradas, las dependencias del entorno y el estado del backend.',

  'tools.system.insights.name': 'Estadísticas',
  'tools.system.insights.navName': 'Estadísticas',
  'tools.system.insights.description':
    'Consulta lo que produjiste, el espacio que ahorraste y el rendimiento de cada herramienta, todo en este equipo.',

  'tools.system.automations.name': 'Automatizaciones',
  'tools.system.automations.navName': 'Automatizaciones',
  'tools.system.automations.description':
    'Vigila una carpeta y ejecuta una receta cuando llega un archivo.',

  'tools.system.duplicates.name': 'Análisis de biblioteca',
  'tools.system.duplicates.navName': 'Duplicados',
  'tools.system.duplicates.description':
    'Analiza carpetas para encontrar duplicados exactos, imágenes y videos similares, archivos grandes o archivos dañados.',

  'tools.system.settings.name': 'Configuración',
  'tools.system.settings.navName': 'Ajustes',
  'tools.system.settings.description':
    'Define la carpeta de salida predeterminada, el tema y las preferencias del historial.',

  'tools.tool.files.archive.name': 'Crear archivo',
  'tools.tool.files.archive.navName': 'Crear archivo',
  'tools.tool.files.archive.description':
    'Empaqueta archivos y carpetas en un archivo ZIP, TAR, TAR.GZ o 7z con salida a prueba de colisiones y cifrado AES-256 opcional.',

  'tools.tool.files.extract.name': 'Extraer archivo',
  'tools.tool.files.extract.navName': 'Extraer',
  'tools.tool.files.extract.description':
    'Extrae archivos ZIP, TAR, TAR.GZ, 7z y RAR en una carpeta nueva o verifica su integridad sin escribir nada.',

  'tools.tool.files.checksum.name': 'Checksum',
  'tools.tool.files.checksum.navName': 'Checksum',
  'tools.tool.files.checksum.description':
    'Escribe archivos SHA-256, SHA-1 o MD5 y verifica tus archivos contra ellos.',

  'tools.tool.files.rename.name': 'Renombrado por lotes',
  'tools.tool.files.rename.navName': 'Renombrar',
  'tools.tool.files.rename.description':
    'Renombra archivos en el lugar con una plantilla, contadores y tokens de metadatos.',

  'tools.tool.pdf.to_images.name': 'PDF a imágenes',
  'tools.tool.pdf.to_images.navName': 'A imágenes',
  'tools.tool.pdf.to_images.description':
    'Convierte las páginas de un PDF en imágenes PNG o JPEG con la resolución que elijas.',

  'tools.recipe.email_pdf.name': 'PDF por email',
  'tools.recipe.email_pdf.navName': 'PDF por email',
  'tools.recipe.email_pdf.description':
    'Une uno o varios PDF y comprime el resultado a un tamaño fácil de enviar por correo electrónico.',

  'tools.recipe.web_image_set.name': 'Set de imágenes web',
  'tools.recipe.web_image_set.navName': 'Set web',
  'tools.recipe.web_image_set.description':
    'Exporta variantes WebP y JPEG adaptables con un paquete ZIP y un fragmento srcset listo para pegar.',

  'tools.recipe.social_clip.name': 'Clip social',
  'tools.recipe.social_clip.navName': 'Clip social',
  'tools.recipe.social_clip.description':
    'Codifica un video como MP4 y WebM y exporta un fotograma de portada, listo para redes sociales.',

  'tools.recipe.clean_scan.name': 'Escaneo limpio',
  'tools.recipe.clean_scan.navName': 'Escaneo limpio',
  'tools.recipe.clean_scan.description':
    'Convierte un PDF escaneado en un PDF con texto buscable y un archivo de texto local.',

  'tools.recipe.burned_subtitles.name': 'Subtítulos incrustados',
  'tools.recipe.burned_subtitles.navName': 'Subtítulos',
  'tools.recipe.burned_subtitles.description':
    'Transcribe un video localmente e incrusta subtítulos sincronizados en un nuevo MP4.',

  'tools.recipe.archive_document.name': 'Documento de archivo',
  'tools.recipe.archive_document.navName': 'Archivo',
  'tools.recipe.archive_document.description':
    'Convierte un DOCX en un archivo PDF/A-2 e informa su SHA-256 para guardarlo a largo plazo.',

  'tools.recipe.id_photo.name': 'Foto de documento',
  'tools.recipe.id_photo.navName': 'Foto ID',
  'tools.recipe.id_photo.description':
    'Convierte un retrato en una foto de documento a 300 DPI para el preajuste elegido y una hoja de impresión de 10 × 15 cm. Es una guía, no una garantía de aceptación por la autoridad emisora.',

  'tools.recipe.scan_to_pdf.name': 'Escaneos a PDF',
  'tools.recipe.scan_to_pdf.navName': 'Escaneos a PDF',
  'tools.recipe.scan_to_pdf.description':
    'Convierte un conjunto de imágenes escaneadas en un PDF buscable, con cada imagen en su propia página.',
};
