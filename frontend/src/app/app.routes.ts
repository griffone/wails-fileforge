import { Routes } from '@angular/router';
import { Home } from './components/home/home';
import type { DocumentEditor } from './components/document-editor/document-editor';

/**
 * Every tool page is a lazy route so the initial bundle only carries the shell.
 * Home stays eager: it is the landing route and must paint without waiting for
 * a chunk.
 */
export const routes: Routes = [
  { path: '', component: Home },
  {
    path: 'image-converter',
    loadComponent: () =>
      import('./components/image-converter/image-converter').then(
        (m) => m.ImageConverter,
      ),
  },
  {
    path: 'tool-catalog',
    loadComponent: () =>
      import('./components/tool-catalog/tool-catalog').then(
        (m) => m.ToolCatalog,
      ),
  },
  {
    path: 'settings',
    loadComponent: () =>
      import('./components/settings/settings').then((m) => m.Settings),
  },
  {
    path: 'automations',
    loadComponent: () =>
      import('./components/automations/automations').then((m) => m.Automations),
  },
  {
    path: 'duplicates',
    loadComponent: () =>
      import('./components/duplicates/duplicates').then((m) => m.Duplicates),
  },
  {
    path: 'insights',
    loadComponent: () =>
      import('./components/insights/insights').then((m) => m.Insights),
  },
  {
    path: 'image-crop',
    loadComponent: () =>
      import('./components/image-crop/image-crop').then((m) => m.ImageCrop),
  },
  {
    path: 'image-annotate',
    loadComponent: () =>
      import('./components/image-annotate/image-annotate').then(
        (m) => m.ImageAnnotate,
      ),
  },
  {
    path: 'image-compress',
    loadComponent: () =>
      import('./components/image-compress/image-compress').then(
        (m) => m.ImageCompress,
      ),
  },
  {
    path: 'image-watermark',
    loadComponent: () =>
      import('./components/image-watermark/image-watermark').then(
        (m) => m.ImageWatermark,
      ),
  },
  {
    path: 'image-ocr',
    loadComponent: () =>
      import('./components/image-ocr/image-ocr').then((m) => m.ImageOcr),
  },
  {
    path: 'image-background',
    loadComponent: () =>
      import('./components/image-background/image-background').then(
        (m) => m.ImageBackground,
      ),
  },
  {
    path: 'image-upscale',
    loadComponent: () =>
      import('./components/image-upscale/image-upscale').then(
        (m) => m.ImageUpscale,
      ),
  },
  {
    path: 'image-resize',
    loadComponent: () =>
      import('./components/image-resize/image-resize').then(
        (m) => m.ImageResize,
      ),
  },
  {
    path: 'image-anonymize',
    loadComponent: () =>
      import('./components/image-anonymize/image-anonymize').then(
        (m) => m.ImageAnonymize,
      ),
  },
  {
    path: 'pdf-merge',
    loadComponent: () =>
      import('./components/pdf-merge/pdf-merge').then((m) => m.PdfMerge),
  },
  {
    path: 'pdf-split',
    loadComponent: () =>
      import('./components/pdf-split/pdf-split').then((m) => m.PdfSplit),
  },
  {
    path: 'pdf-crop',
    loadComponent: () =>
      import('./components/pdf-crop/pdf-crop').then((m) => m.PdfCrop),
  },
  {
    path: 'pdf-optimize',
    loadComponent: () =>
      import('./components/pdf-optimize/pdf-optimize').then(
        (m) => m.PdfOptimize,
      ),
  },
  {
    path: 'pdf-ocr',
    loadComponent: () =>
      import('./components/pdf-ocr/pdf-ocr').then((m) => m.PdfOcr),
  },
  {
    path: 'pdf-rotate',
    loadComponent: () =>
      import('./components/pdf-page-ops/pdf-rotate').then((m) => m.PdfRotate),
  },
  {
    path: 'pdf-remove-pages',
    loadComponent: () =>
      import('./components/pdf-page-ops/pdf-remove-pages').then(
        (m) => m.PdfRemovePages,
      ),
  },
  {
    path: 'pdf-reorder',
    loadComponent: () =>
      import('./components/pdf-page-ops/pdf-reorder').then(
        (m) => m.PdfReorder,
      ),
  },
  {
    path: 'pdf-extract-images',
    loadComponent: () =>
      import('./components/pdf-page-ops/pdf-extract-images').then(
        (m) => m.PdfExtractImages,
      ),
  },
  {
    path: 'pdf-stamp',
    loadComponent: () =>
      import('./components/pdf-stamp/pdf-stamp').then((m) => m.PdfStamp),
  },
  {
    path: 'pdf-nup',
    loadComponent: () =>
      import('./components/pdf-nup/pdf-nup').then((m) => m.PdfNUp),
  },
  {
    path: 'pdf-forms',
    loadComponent: () =>
      import('./components/pdf-forms/pdf-forms').then((m) => m.PdfForms),
  },
  {
    path: 'pdf-protect',
    loadComponent: () =>
      import('./components/pdf-protect/pdf-protect').then((m) => m.PdfProtect),
  },
  {
    path: 'pdf-flatten',
    loadComponent: () =>
      import('./components/pdf-flatten/pdf-flatten').then((m) => m.PdfFlatten),
  },
  {
    path: 'pdf-conformance',
    loadComponent: () =>
      import('./components/pdf-conformance/pdf-conformance').then(
        (m) => m.PdfConformance,
      ),
  },
  {
    path: 'pdf-einvoice',
    loadComponent: () =>
      import('./components/pdf-einvoice/pdf-einvoice').then(
        (m) => m.PdfEinvoice,
      ),
  },
  {
    path: 'pdf-to-docx',
    loadComponent: () =>
      import('./components/pdf-to-docx/pdf-to-docx').then(
        (m) => m.PdfToDocx,
      ),
  },
  {
    path: 'pdf-to-images',
    loadComponent: () =>
      import('./components/pdf-to-images/pdf-to-images').then(
        (m) => m.PdfToImages,
      ),
  },
  {
    path: 'pdf-from-images',
    loadComponent: () =>
      import('./components/pdf-from-images/pdf-from-images').then(
        (m) => m.PdfFromImages,
      ),
  },
  {
    path: 'doc-md-to-pdf',
    loadComponent: () =>
      import('./components/doc-md-to-pdf/doc-md-to-pdf').then(
        (m) => m.DocMdToPdf,
      ),
  },
  {
    path: 'doc-docx-to-pdf',
    loadComponent: () =>
      import('./components/doc-docx-to-pdf/doc-docx-to-pdf').then(
        (m) => m.DocDocxToPdf,
      ),
  },
  {
    path: 'doc-to-markdown',
    loadComponent: () =>
      import('./components/doc-to-markdown/doc-to-markdown').then(
        (m) => m.DocToMarkdown,
      ),
  },
  {
    path: 'document-editor',
    loadComponent: () =>
      import('./components/document-editor/document-editor').then(
        (m) => m.DocumentEditor,
      ),
    // The page owns the unsaved-changes modal, so the guard delegates to it.
    canDeactivate: [(component: DocumentEditor) => component.canLeave()],
  },
  {
    path: 'video-convert',
    loadComponent: () =>
      import('./components/video-convert/video-convert').then(
        (m) => m.VideoConvert,
      ),
  },
  {
    path: 'video-trim',
    loadComponent: () =>
      import('./components/video-trim/video-trim').then((m) => m.VideoTrim),
  },
  {
    path: 'video-merge',
    loadComponent: () =>
      import('./components/video-merge/video-merge').then((m) => m.VideoMerge),
  },
  {
    path: 'video-transcribe',
    loadComponent: () =>
      import('./components/video-transcribe/video-transcribe').then(
        (m) => m.VideoTranscribe,
      ),
  },
  {
    path: 'video-audio-sync',
    loadComponent: () =>
      import('./components/video-audio-sync/video-audio-sync').then(
        (m) => m.VideoAudioSync,
      ),
  },
  {
    path: 'video-gif',
    loadComponent: () =>
      import('./components/video-gif/video-gif').then((m) => m.VideoGif),
  },
  {
    path: 'video-contact-sheet',
    loadComponent: () =>
      import('./components/video-contact-sheet/video-contact-sheet').then(
        (m) => m.VideoContactSheet,
      ),
  },
  {
    path: 'video-anonymize',
    loadComponent: () =>
      import('./components/video-anonymize/video-anonymize').then(
        (m) => m.VideoAnonymize,
      ),
  },
  {
    path: 'web-download',
    loadComponent: () =>
      import('./components/web-download/web-download').then(
        (m) => m.WebDownload,
      ),
  },
  {
    path: 'audio-extract',
    loadComponent: () =>
      import('./components/audio/audio-extract').then((m) => m.AudioExtract),
  },
  {
    path: 'audio-convert',
    loadComponent: () =>
      import('./components/audio/audio-convert').then((m) => m.AudioConvert),
  },
  {
    path: 'audio-normalize',
    loadComponent: () =>
      import('./components/audio/audio-normalize').then(
        (m) => m.AudioNormalize,
      ),
  },
  {
    path: 'audio-chapters',
    loadComponent: () =>
      import('./components/audio-chapters/audio-chapters').then(
        (m) => m.AudioChapters,
      ),
  },
  {
    path: 'audio-tags',
    loadComponent: () =>
      import('./components/audio-tags/audio-tags').then((m) => m.AudioTags),
  },
  {
    path: 'archive-create',
    loadComponent: () =>
      import('./components/archive-create/archive-create').then(
        (m) => m.ArchiveCreate,
      ),
  },
  {
    path: 'archive-extract',
    loadComponent: () =>
      import('./components/archive-extract/archive-extract').then(
        (m) => m.ArchiveExtract,
      ),
  },
  {
    path: 'checksum',
    loadComponent: () =>
      import('./components/checksum/checksum').then((m) => m.Checksum),
  },
  {
    path: 'rename',
    loadComponent: () =>
      import('./components/rename/rename').then((m) => m.Rename),
  },
  {
    path: 'recipe/email-pdf',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.email_pdf' },
  },
  {
    path: 'recipe/web-image-set',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.web_image_set' },
  },
  {
    path: 'recipe/social-clip',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.social_clip' },
  },
  {
    path: 'recipe/clean-scan',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.clean_scan' },
  },
  {
    path: 'recipe/burned-subtitles',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.burned_subtitles' },
  },
  {
    path: 'recipe/archive-document',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.archive_document' },
  },
  {
    path: 'recipe/id-photo',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.id_photo' },
  },
  {
    path: 'recipe/scan-to-pdf',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
    data: { recipeId: 'recipe.scan_to_pdf' },
  },
  {
    path: 'recipe/user/:recipeId',
    loadComponent: () =>
      import('./components/recipe-run/recipe-run').then((m) => m.RecipeRun),
  },
  { path: '**', redirectTo: '' },
];
