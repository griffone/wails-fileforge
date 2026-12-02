export const docToMarkdownEn = {
  'docToMarkdown.page.eyebrow': 'Documents',
  'docToMarkdown.page.titleLead': 'Turn documents into',
  'docToMarkdown.page.titleTail': 'Markdown',
  'docToMarkdown.page.sub':
    'Export DOCX, PDF, HTML, EPUB and TXT files to Markdown. The result lists what the conversion kept and what it lost, because the fidelity report is part of the output.',
  'docToMarkdown.page.localBadge': 'Local only',

  'docToMarkdown.intake.title': 'Documents',
  'docToMarkdown.intake.sub':
    'Add one or more documents. Each file becomes its own Markdown file next to the source, or in the folder you choose.',
  'docToMarkdown.intake.dropTitle': 'Drop documents to export',
  'docToMarkdown.intake.dropHint': 'or choose files below',
  'docToMarkdown.intake.dropAria': 'Add documents to the Markdown queue',
  'docToMarkdown.intake.choose': 'Choose files',
  'docToMarkdown.intake.clear': 'Clear',
  'docToMarkdown.intake.count': '{count} selected',
  'docToMarkdown.intake.formats': 'DOCX · PDF · HTML · EPUB · TXT',
  'docToMarkdown.intake.limit': 'Unsupported files are rejected before a job is planned.',
  'docToMarkdown.intake.unsupported':
    '{count} selected file(s) are not DOCX, PDF, HTML, EPUB or TXT. Remove them to run.',

  'docToMarkdown.notice.rejectedOne': '1 file is not a supported document.',
  'docToMarkdown.notice.rejectedMany': '{count} files are not supported documents.',
  'docToMarkdown.notice.duplicateOne': '1 document was already in the queue.',
  'docToMarkdown.notice.duplicateMany': '{count} documents were already in the queue.',

  'docToMarkdown.options.title': 'Markdown options',
  'docToMarkdown.options.sub':
    'Choose how headings and tables are written. Every change refreshes the plan before anything runs.',
  'docToMarkdown.options.headingStyle': 'Headings',
  'docToMarkdown.options.headingStyleHelp':
    'ATX uses # markers; setext underlines level 1 and 2 headings with = and -.',
  'docToMarkdown.options.headingAtx': 'ATX (# Heading)',
  'docToMarkdown.options.headingSetext': 'Setext (underline)',
  'docToMarkdown.options.tableStyle': 'Tables',
  'docToMarkdown.options.tableStyleHelp':
    'Pipe tables are standard Markdown. HTML tables keep merged cells and per-cell blocks, but raw HTML is not processed by every reader.',
  'docToMarkdown.options.tablePipe': 'Pipe table',
  'docToMarkdown.options.tableHtml': 'HTML table',
  'docToMarkdown.options.extractImages': 'Extract images to a folder',
  'docToMarkdown.options.extractImagesHelp':
    'Images are written to <name>_assets beside the Markdown and linked relatively. Identical images are written once.',
  'docToMarkdown.options.frontMatter': 'Add YAML front matter',
  'docToMarkdown.options.frontMatterHelp':
    'Adds a title and the source file name at the top of each Markdown file.',
  'docToMarkdown.options.writeReport': 'Write the fidelity report to a file',
  'docToMarkdown.options.writeReportHelp':
    'The report is always shown in the results. This also saves it as <name>.report.json.',
  'docToMarkdown.options.maxPages': 'PDF page limit',
  'docToMarkdown.options.maxPagesHelp':
    'A PDF with more pages fails before anything is written. Between 1 and 2000.',
  'docToMarkdown.options.ocrTitle': 'Scanned PDFs',
  'docToMarkdown.options.ocr': 'OCR scanned PDFs with tesseract',
  'docToMarkdown.options.ocrHelp':
    'Off by default. A PDF with no text layer is refused instead of guessed.',
  'docToMarkdown.options.ocrWarning':
    'OCR runs locally and page by page. It is slower than text extraction and recognized text can differ from the page.',
  'docToMarkdown.options.ocrMissing':
    'tesseract is not installed or has no language data. Scanned PDFs will fail until it is installed.',

  'docToMarkdown.output.title': 'Markdown output',
  'docToMarkdown.output.sub':
    'Each document keeps its name with a .md extension. A report and an assets folder can sit beside it.',
  'docToMarkdown.plan.title': 'Markdown files',
  'docToMarkdown.plan.sub': 'Headings: {heading} · Tables: {table}',
  'docToMarkdown.destination.default': 'Next to each input',
  'docToMarkdown.destination.useInput': 'Use the input folder',

  'docToMarkdown.helper.add': 'Add at least one document to plan the export.',
  'docToMarkdown.helper.unsupported': 'Remove the unsupported files to run.',
  'docToMarkdown.action.run': 'Export to Markdown',
  'docToMarkdown.action.busy': 'Exporting…',
  'docToMarkdown.action.cancel': 'Cancel',

  'docToMarkdown.status.waiting': 'Waiting for the Markdown job…',

  'docToMarkdown.report.title': 'Fidelity report',
  'docToMarkdown.report.sub':
    'What each Markdown file contains, and every loss the conversion had to accept.',
  'docToMarkdown.report.aria': 'Fidelity report per input',
  'docToMarkdown.report.format': 'Source',
  'docToMarkdown.report.headings': 'Headings',
  'docToMarkdown.report.tables': 'Tables',
  'docToMarkdown.report.images': 'Images',
  'docToMarkdown.report.imagesWritten': 'Images written',
  'docToMarkdown.report.links': 'Links',
  'docToMarkdown.report.lists': 'Lists',
  'docToMarkdown.report.codeBlocks': 'Code blocks',
  'docToMarkdown.report.pages': 'PDF pages',
  'docToMarkdown.report.ocrPages': 'OCR pages',
  'docToMarkdown.report.warnings': 'Losses and warnings',
  'docToMarkdown.report.noWarnings': 'Nothing was lost in this conversion.',
  'docToMarkdown.report.failed': 'This file failed and has no report.',
  'docToMarkdown.report.empty': 'Run an export to see the fidelity report.',

  'docToMarkdown.error.start': 'The Markdown job could not be started.',
  'docToMarkdown.error.plan': 'The Markdown plan failed.',
  'docToMarkdown.error.inspect': 'The selected documents could not be inspected.',
  'docToMarkdown.error.status': 'The job status could not be read.',
  'docToMarkdown.error.cancel': 'The job could not be cancelled.',
  'docToMarkdown.error.openFile': 'The Markdown file could not be opened.',
  'docToMarkdown.error.openFolder': 'The folder could not be opened.',
} as const;
