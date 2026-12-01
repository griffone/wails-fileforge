/**
 * PDF stamp page: page numbers, Bates numbering, watermarks and image stamps.
 *
 * The live example is built from the same options the backend receives, so the
 * copy never promises a format the tool cannot render.
 */
export const pdfStampEn = {
  'pdfStamp.page.eyebrow': 'PDF · Stamp',
  'pdfStamp.page.titleLead': 'Page numbers,',
  'pdfStamp.page.titleTail': 'Bates and stamps',
  'pdfStamp.page.sub':
    'Number pages, add a Bates sequence, watermark the page or place a signature. Text stays vector; verification checks the page structure, not OCR.',
  'pdfStamp.output.sub':
    'Every PDF keeps its pages and size; the stamp is drawn on the selected pages.',
  'pdfStamp.action.idle': 'Add PDFs to stamp',
  'pdfStamp.action.one': 'Stamp PDF',
  'pdfStamp.action.many': 'Stamp {count} PDFs',
  'pdfStamp.action.busy': 'Stamping…',
  'pdfStamp.helper.addOne': 'Add at least one PDF.',
  'pdfStamp.badge.allPages': 'All pages',

  'pdfStamp.field.mode': 'Mode',
  'pdfStamp.mode.pageNumbers.label': 'Page numbers',
  'pdfStamp.mode.pageNumbers.hint': '%p and %P',
  'pdfStamp.mode.bates.label': 'Bates',
  'pdfStamp.mode.bates.hint': 'Sequential legal numbers',
  'pdfStamp.mode.watermark.label': 'Watermark',
  'pdfStamp.mode.watermark.hint': 'Text or image behind',
  'pdfStamp.mode.imageStamp.label': 'Image stamp',
  'pdfStamp.mode.imageStamp.hint': 'Signature on top',

  'pdfStamp.field.anchor': 'Position',
  'pdfStamp.field.anchorHelp': 'The mark sits at the chosen page corner or edge.',
  'pdfStamp.anchor.tl': 'Top left',
  'pdfStamp.anchor.tc': 'Top center',
  'pdfStamp.anchor.tr': 'Top right',
  'pdfStamp.anchor.l': 'Left',
  'pdfStamp.anchor.c': 'Center',
  'pdfStamp.anchor.r': 'Right',
  'pdfStamp.anchor.bl': 'Bottom left',
  'pdfStamp.anchor.bc': 'Bottom center',
  'pdfStamp.anchor.br': 'Bottom right',

  'pdfStamp.example.label': 'Example',
  'pdfStamp.example.noImage': 'Choose an image',

  'pdfStamp.field.textFormat': 'Text format',
  'pdfStamp.field.textFormatPlaceholder': 'Page %p of %P',
  'pdfStamp.field.textFormatHelp':
    '%p is the page number and %P the page count. Text without a token is printed unchanged on every selected page.',
  'pdfStamp.format.required': 'Enter the text to print, for example %p or Page %p of %P.',
  'pdfStamp.format.unsupported':
    'Only %p and %P expand. Remove any other percent token.',
  'pdfStamp.field.startNumber': 'Start number',
  'pdfStamp.field.startNumberHelp':
    'The first selected page receives this number; the rest continue from it.',
  'pdfStamp.field.fontSize': 'Font size',
  'pdfStamp.field.fontSizeHelp': 'Between 4 and 144 points.',
  'pdfStamp.field.prefix': 'Prefix',
  'pdfStamp.field.suffix': 'Suffix',
  'pdfStamp.field.separator': 'Separator',
  'pdfStamp.field.padding': 'Digits',
  'pdfStamp.field.paddingHelp': 'Zero-padding width, from 1 to 12.',
  'pdfStamp.field.text': 'Watermark text',
  'pdfStamp.field.textPlaceholder': 'CONFIDENTIAL',
  'pdfStamp.text.required': 'Enter the watermark text or choose an image.',
  'pdfStamp.field.placement': 'Placement',
  'pdfStamp.placement.watermark': 'Behind the content',
  'pdfStamp.placement.stamp': 'On top of the content',
  'pdfStamp.field.rotation': 'Rotation',
  'pdfStamp.field.rotationHelp': 'Degrees, from -180 to 180.',
  'pdfStamp.field.diagonal': 'Follow the page diagonal',
  'pdfStamp.field.repeat': 'Repeat across the page',
  'pdfStamp.field.repeatHelp':
    'Repeats the text in a 3×3 grid. Images are placed once.',
  'pdfStamp.field.x': 'Horizontal position',
  'pdfStamp.field.y': 'Vertical position',
  'pdfStamp.field.positionHelp':
    '0,0 is the lower-left corner and 1,1 the upper-right corner.',
  'pdfStamp.field.scale': 'Scale',
  'pdfStamp.field.scaleHelp': 'Fraction of the page width, from 0.01 to 1.',
  'pdfStamp.field.color': 'Color',
  'pdfStamp.field.opacity': 'Opacity',
  'pdfStamp.field.opacityHelp': '0 is invisible and 1 is fully opaque.',
  'pdfStamp.field.margin': 'Margin',
  'pdfStamp.field.marginHelp': 'Distance from the page edge, in points.',

  'pdfStamp.image.label': 'Image',
  'pdfStamp.image.choose': 'Choose image',
  'pdfStamp.image.clear': 'Remove',
  'pdfStamp.image.none': 'No image selected',
  'pdfStamp.image.help': 'PNG or JPEG, up to 20 MB. A transparent PNG works for a drawn signature.',
  'pdfStamp.image.required': 'Choose a PNG or JPEG image.',
  'pdfStamp.image.invalid': 'The stamp image must be a PNG or JPEG file.',

  'pdfStamp.note.verification':
    'FileForge verifies the page count, the page size and that the content changed. It does not OCR the result to prove the text is present.',
} as const;
