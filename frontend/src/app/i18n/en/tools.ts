/**
 * Navigation overlays for every workbench destination.
 *
 * English values are the canonical strings from `config/tools.ts` and
 * `config/recipes.ts`; ids stay identical to the registry ids.
 */
export const toolsEn = {
  'tools.workspace.home.name': 'Home',
  'tools.workspace.home.navName': 'Home',
  'tools.workspace.home.description':
    'Search the workbench, open a tool and pick up where you left off.',

  'tools.tool.image.convert.name': 'Image Convert',
  'tools.tool.image.convert.navName': 'Convert',
  'tools.tool.image.convert.description':
    'Convert PNG, JPG, WebP, AVIF and GIF images; read HEIC/HEIF in single or batch mode.',

  'tools.tool.image.crop.name': 'Image Crop',
  'tools.tool.image.crop.navName': 'Crop',
  'tools.tool.image.crop.description':
    'Crop an image to a ratio preset or a custom region with a live preview.',

  'tools.tool.image.annotate.name': 'Image Annotate',
  'tools.tool.image.annotate.navName': 'Annotate',
  'tools.tool.image.annotate.description':
    'Add text, arrows and boxes, then blur or redact regions before export.',

  'tools.tool.image.compress.name': 'Image Compress',
  'tools.tool.image.compress.navName': 'Compress',
  'tools.tool.image.compress.description':
    'Compress images to a target file size with optional downscaling, including AVIF output and HEIC input.',

  'tools.tool.image.watermark.name': 'Image Watermark',
  'tools.tool.image.watermark.navName': 'Watermark',
  'tools.tool.image.watermark.description':
    'Watermark images with text or a logo at nine anchors, with opacity and tiling.',

  'tools.tool.image.ocr.name': 'Image OCR',
  'tools.tool.image.ocr.navName': 'Image OCR',
  'tools.tool.image.ocr.description':
    'Extract text from images with local Tesseract and optionally write a searchable PDF.',

  'tools.tool.image.background.name': 'Remove Background',
  'tools.tool.image.background.navName': 'Remove BG',
  'tools.tool.image.background.description':
    'Remove image backgrounds locally and save a transparent PNG or a chosen color.',

  'tools.tool.image.resize.name': 'Image Resize',
  'tools.tool.image.resize.navName': 'Resize',
  'tools.tool.image.resize.description':
    'Resize images to a preset, a percentage or an exact size, including AVIF output and HEIC input.',

  'tools.tool.image.upscale.name': 'Upscale Image',
  'tools.tool.image.upscale.navName': 'Upscale',
  'tools.tool.image.upscale.description':
    'Enlarge images 2x or 4x locally with an optional ONNX model pack.',

  'tools.tool.image.anonymize.name': 'Anonymize Faces',
  'tools.tool.image.anonymize.navName': 'Anonymize',
  'tools.tool.image.anonymize.description':
    'Blur or mosaic detected faces in images locally with a pinned ONNX model.',

  'tools.tool.pdf.merge.name': 'PDF Merge',
  'tools.tool.pdf.merge.navName': 'Merge',
  'tools.tool.pdf.merge.description':
    'Combine several PDF files into one document in the order you choose.',

  'tools.tool.pdf.split.name': 'PDF Split',
  'tools.tool.pdf.split.navName': 'Split',
  'tools.tool.pdf.split.description':
    'Split a PDF into separate pages, ranges, page chunks or bookmarks.',

  'tools.tool.pdf.crop.name': 'PDF Crop',
  'tools.tool.pdf.crop.navName': 'Crop',
  'tools.tool.pdf.crop.description':
    'Crop PDF pages with margin presets or custom values, single or batch.',

  'tools.tool.pdf.optimize.name': 'PDF Optimize',
  'tools.tool.pdf.optimize.navName': 'Optimize',
  'tools.tool.pdf.optimize.description':
    'Compress PDFs and edit title, author and document metadata.',

  'tools.tool.pdf.ocr.name': 'PDF OCR',
  'tools.tool.pdf.ocr.navName': 'OCR',
  'tools.tool.pdf.ocr.description':
    'Make scanned PDFs searchable with local OCR and a text sidecar.',

  'tools.tool.pdf.rotate.name': 'PDF Rotate',
  'tools.tool.pdf.rotate.navName': 'Rotate',
  'tools.tool.pdf.rotate.description':
    'Rotate all pages or a page selection by 90, 180 or 270 degrees',

  'tools.tool.pdf.remove_pages.name': 'PDF Remove Pages',
  'tools.tool.pdf.remove_pages.navName': 'Remove pages',
  'tools.tool.pdf.remove_pages.description':
    'Delete selected pages and keep the rest of the document',

  'tools.tool.pdf.reorder.name': 'PDF Reorder Pages',
  'tools.tool.pdf.reorder.navName': 'Reorder',
  'tools.tool.pdf.reorder.description':
    'Rewrite the page order from an explicit spec, or reverse the document',

  'tools.tool.pdf.extract_images.name': 'PDF Extract Images',
  'tools.tool.pdf.extract_images.navName': 'Extract images',
  'tools.tool.pdf.extract_images.description':
    'Extract embedded images into a folder with collision-safe names',

  'tools.tool.doc.md_to_pdf.name': 'Markdown → PDF',
  'tools.tool.doc.md_to_pdf.navName': 'Markdown',
  'tools.tool.doc.md_to_pdf.description':
    'Render Markdown to PDF with an optional header and footer.',

  'tools.tool.doc.docx_to_pdf.name': 'DOCX → PDF',
  'tools.tool.doc.docx_to_pdf.navName': 'DOCX',
  'tools.tool.doc.docx_to_pdf.description':
    'Convert DOCX documents to PDF in single or batch mode.',

  'tools.tool.doc.to_markdown.name': 'Document → Markdown',
  'tools.tool.doc.to_markdown.navName': 'Markdown export',
  'tools.tool.doc.to_markdown.description':
    'Export DOCX, PDF, HTML, EPUB and TXT documents to Markdown with a fidelity report.',

  'tools.docs.editor.name': 'Document Editor',
  'tools.docs.editor.navName': 'Editor',
  'tools.docs.editor.description':
    'Write and format a document, save it as a file and export it to Markdown, DOCX or PDF.',

  'tools.tool.video.convert.name': 'Video Convert',
  'tools.tool.video.convert.navName': 'Convert',
  'tools.tool.video.convert.description':
    'Convert MP4, MOV, MKV and WebM videos with live progress and ETA.',

  'tools.tool.video.trim.name': 'Video Trim',
  'tools.tool.video.trim.navName': 'Trim',
  'tools.tool.video.trim.description':
    'Trim single or batch videos to the start and end time you set.',

  'tools.tool.video.merge.name': 'Video Merge',
  'tools.tool.video.merge.navName': 'Merge',
  'tools.tool.video.merge.description':
    'Join video clips into one file in the order you choose.',

  'tools.tool.video.transcribe.name': 'Video Transcribe',
  'tools.tool.video.transcribe.navName': 'Transcribe',
  'tools.tool.video.transcribe.description':
    'Transcribe video and audio locally with Whisper. No uploads.',

  'tools.tool.video.audio_sync.name': 'Audio in Video',
  'tools.tool.video.audio_sync.navName': 'Audio Sync',
  'tools.tool.video.audio_sync.description':
    'Replace or repair a video audio track with a separately recorded source and keep the video untouched.',

  'tools.tool.video.gif.name': 'GIF Export',
  'tools.tool.video.gif.navName': 'GIF',
  'tools.tool.video.gif.description':
    'Export a clip as an animated GIF with a two-pass palette.',

  'tools.tool.video.contact_sheet.name': 'Contact Sheet',
  'tools.tool.video.contact_sheet.navName': 'Contact sheet',
  'tools.tool.video.contact_sheet.description':
    'Tile sampled frames from a video into one preview grid.',

  'tools.tool.video.anonymize.name': 'Anonymize Faces in Video',
  'tools.tool.video.anonymize.navName': 'Anonymize',
  'tools.tool.video.anonymize.description':
    'Blur or mosaic detected faces across a video locally, keeping the audio track.',

  'tools.tool.web.download.name': 'Download Media',
  'tools.tool.web.download.navName': 'Download',
  'tools.tool.web.download.description':
    'Download a link as an MP4 video or an MP3 audio track.',

  'tools.tool.audio.extract.name': 'Extract Audio',
  'tools.tool.audio.extract.navName': 'Extract',
  'tools.tool.audio.extract.description':
    'Extract the audio track from a video or audio file as mp3, m4a, opus, wav or flac',

  'tools.tool.audio.convert.name': 'Audio Convert',
  'tools.tool.audio.convert.navName': 'Convert',
  'tools.tool.audio.convert.description':
    'Convert audio files between mp3, m4a, opus, wav and flac',

  'tools.tool.audio.normalize.name': 'Normalize Audio',
  'tools.tool.audio.normalize.navName': 'Normalize',
  'tools.tool.audio.normalize.description':
    'Two-pass EBU R128 loudness normalization to streaming, broadcast or podcast targets',

  'tools.tool.audio.chapters.name': 'Audio Chapters',
  'tools.tool.audio.chapters.navName': 'Chapters',
  'tools.tool.audio.chapters.description':
    'Split a long recording into chapter files by silence, a fixed interval, or embedded chapter marks',

  'tools.tool.audio.tags.name': 'Audio Tags',
  'tools.tool.audio.tags.navName': 'Tags',
  'tools.tool.audio.tags.description':
    'Read audio metadata into a JSON sidecar, or write a copy with edited text tags',

  'tools.tool.pdf.images.name': 'Images to PDF',
  'tools.tool.pdf.images.navName': 'Images to PDF',
  'tools.tool.pdf.images.description':
    'Place several images on a page grid and export one PDF.',

  'tools.tool.pdf.to_docx.name': 'PDF to DOCX',
  'tools.tool.pdf.to_docx.navName': 'To DOCX',
  'tools.tool.pdf.to_docx.description':
    'Convert a PDF into an editable DOCX while preserving fonts, weight, colors, images, tables and page layout.',

  'tools.tool.pdf.stamp.name': 'PDF Stamp',
  'tools.tool.pdf.stamp.navName': 'Stamp',
  'tools.tool.pdf.stamp.description':
    'Add page numbers, Bates numbering, watermarks or an image stamp to PDF pages.',

  'tools.tool.pdf.nup.name': 'PDF N-up',
  'tools.tool.pdf.nup.navName': 'N-up',
  'tools.tool.pdf.nup.description':
    'Place several pages on one sheet or impose a folded booklet.',

  'tools.tool.pdf.forms.name': 'PDF Forms',
  'tools.tool.pdf.forms.navName': 'Forms',
  'tools.tool.pdf.forms.description':
    'Read, fill and lock AcroForm fields, with JSON import and CSV batch values.',

  'tools.tool.pdf.protect.name': 'PDF Protect',
  'tools.tool.pdf.protect.navName': 'Protect',
  'tools.tool.pdf.protect.description':
    'Encrypt with AES-128 or AES-256, remove encryption, or set print, copy, modify and annotate permissions.',

  'tools.tool.pdf.flatten.name': 'PDF Flatten',
  'tools.tool.pdf.flatten.navName': 'Flatten',
  'tools.tool.pdf.flatten.description':
    'Lock form fields read-only or visually flatten annotations into the page with Ghostscript.',

  'tools.tool.pdf.conformance.name': 'PDF Conformance',
  'tools.tool.pdf.conformance.navName': 'Conformance',
  'tools.tool.pdf.conformance.description':
    'Check PDF/A and PDF/UA readiness, and run veraPDF authoritative validation when it is installed.',

  'tools.tool.pdf.einvoice.name': 'E-Invoice Inspector',
  'tools.tool.pdf.einvoice.navName': 'E-Invoice',
  'tools.tool.pdf.einvoice.description':
    'Inspect the Factur-X or ZUGFeRD invoice XML inside a PDF: profile, parties, totals and arithmetic.',

  'tools.system.status.name': 'System Status',
  'tools.system.status.navName': 'Status',
  'tools.system.status.description':
    'Inspect registered tools, runtime dependencies and backend health.',

  'tools.system.insights.name': 'Insights',
  'tools.system.insights.navName': 'Insights',
  'tools.system.insights.description':
    'See what you produced, the space you saved and how every tool performed, all on this device.',

  'tools.system.automations.name': 'Automations',
  'tools.system.automations.navName': 'Automations',
  'tools.system.automations.description':
    'Watch a folder and run a recipe when a file arrives.',

  'tools.system.duplicates.name': 'Library Scan',
  'tools.system.duplicates.navName': 'Duplicates',
  'tools.system.duplicates.description':
    'Scan folders for exact duplicates, similar images and videos, big files or broken files.',

  'tools.system.settings.name': 'Settings',
  'tools.system.settings.navName': 'Settings',
  'tools.system.settings.description':
    'Set the default output folder, theme and history preferences.',

  'tools.tool.files.archive.name': 'Create Archive',
  'tools.tool.files.archive.navName': 'Create archive',
  'tools.tool.files.archive.description':
    'Pack files and folders into a ZIP, TAR, TAR.GZ or 7z archive, with collision-safe output and optional AES-256 encryption.',

  'tools.tool.files.extract.name': 'Extract Archive',
  'tools.tool.files.extract.navName': 'Extract',
  'tools.tool.files.extract.description':
    'Extract ZIP, TAR, TAR.GZ, 7z and RAR archives into a new folder or integrity-test them without writing anything.',

  'tools.tool.files.checksum.name': 'Checksum',
  'tools.tool.files.checksum.navName': 'Checksum',
  'tools.tool.files.checksum.description':
    'Write SHA-256, SHA-1 or MD5 sidecars and verify files against them.',

  'tools.tool.files.rename.name': 'Batch Rename',
  'tools.tool.files.rename.navName': 'Rename',
  'tools.tool.files.rename.description':
    'Rename files in place with a template, counters and metadata tokens.',

  'tools.tool.pdf.to_images.name': 'PDF to Images',
  'tools.tool.pdf.to_images.navName': 'To images',
  'tools.tool.pdf.to_images.description':
    'Render PDF pages as PNG or JPEG images at a chosen resolution.',

  'tools.recipe.email_pdf.name': 'Email PDF',
  'tools.recipe.email_pdf.navName': 'Email PDF',
  'tools.recipe.email_pdf.description':
    'Merge one or more PDFs and compress the result to a size that is easy to send by email.',

  'tools.recipe.web_image_set.name': 'Web image set',
  'tools.recipe.web_image_set.navName': 'Web image set',
  'tools.recipe.web_image_set.description':
    'Export responsive WebP and JPEG variants with a ZIP bundle and a ready-to-paste srcset snippet.',

  'tools.recipe.social_clip.name': 'Social clip',
  'tools.recipe.social_clip.navName': 'Social clip',
  'tools.recipe.social_clip.description':
    'Encode one video as MP4 and WebM and export a poster frame, ready for social uploads.',

  'tools.recipe.clean_scan.name': 'Clean scan',
  'tools.recipe.clean_scan.navName': 'Clean scan',
  'tools.recipe.clean_scan.description':
    'Turn a scanned PDF into a searchable PDF with a local text sidecar.',

  'tools.recipe.burned_subtitles.name': 'Burned-in subtitles',
  'tools.recipe.burned_subtitles.navName': 'Burned-in subtitles',
  'tools.recipe.burned_subtitles.description':
    'Transcribe a video locally and burn synchronized subtitles into a new MP4.',

  'tools.recipe.archive_document.name': 'Archive document',
  'tools.recipe.archive_document.navName': 'Archive document',
  'tools.recipe.archive_document.description':
    'Turn a DOCX into a PDF/A-2 file and report its SHA-256 for long-term storage.',

  'tools.recipe.id_photo.name': 'ID photo',
  'tools.recipe.id_photo.navName': 'ID photo',
  'tools.recipe.id_photo.description':
    'Turn one portrait into a 300 DPI ID photo for a chosen document preset plus a 10 × 15 cm print sheet. Guidance, not a guarantee of acceptance by the issuing authority.',

  'tools.recipe.scan_to_pdf.name': 'Scan to PDF',
  'tools.recipe.scan_to_pdf.navName': 'Scan to PDF',
  'tools.recipe.scan_to_pdf.description':
    'Turn a set of scanned images into one searchable PDF, with every image on its own page.',
} as const;
