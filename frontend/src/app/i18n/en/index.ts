import { activityEn } from './activity';
import { audioToolsEn } from './audio-tools';
import { audioChaptersEn } from './audio-chapters';
import { audioTagsEn } from './audio-tags';

import { automationsEn } from './automations';
import { categoriesEn } from './categories';
import { archiveCreateEn } from './archive-create';
import { archiveExtractEn } from './archive-extract';
import { checksumEn } from './checksum';
import { commonEn } from './common';
import { contextMenuEn } from './context-menu';
import { destinationPresetsEn } from './destination-presets';
import { docDocxToPdfEn } from './doc-docx-to-pdf';
import { docMdToPdfEn } from './doc-md-to-pdf';
import { docToMarkdownEn } from './doc-to-markdown';
import { documentEditorEn } from './document-editor';
import { duplicatesEn } from './duplicates';
import { fileDropEn } from './file-drop';
import { fileQueueEn } from './file-queue';
import { globalDropEn } from './global-drop';
import { homeEn } from './home';
import { imageAnnotateEn } from './image-annotate';
import { imageBackgroundEn } from './image-background';
import { imageResizeEn } from './image-resize';
import { imageAnonymizeEn } from './image-anonymize';
import { imageUpscaleEn } from './image-upscale';
import { imageCompressEn } from './image-compress';
import { imageConverterEn } from './image-converter';
import { imageCropEn } from './image-crop';
import { imageOcrEn } from './image-ocr';
import { imageWatermarkEn } from './image-watermark';
import { insightsEn } from './insights';
import { jobCardEn } from './job-card';
import { outputPlanEn } from './output-plan-card';
import { paletteEn } from './palette';
import { presetBarEn } from './preset-bar';
import { pdfCropEn } from './pdf-crop';
import { pdfFromImagesEn } from './pdf-from-images';
import { pdfFlattenEn } from './pdf-flatten';
import { pdfFormsEn } from './pdf-forms';
import { pdfConformanceEn } from './pdf-conformance';
import { pdfEinvoiceEn } from './pdf-einvoice';
import { pdfProtectEn } from './pdf-protect';
import { pdfMergeEn } from './pdf-merge';
import { pdfOcrEn } from './pdf-ocr';
import { pdfOptimizeEn } from './pdf-optimize';
import { pdfPageOpsEn } from './pdf-page-ops';
import { pdfRendererEn } from './pdf-renderer';
import { pdfSplitEn } from './pdf-split';
import { pdfNupEn } from './pdf-nup';
import { pdfStampEn } from './pdf-stamp';
import { pdfToDocxEn } from './pdf-to-docx';
import { pdfToImagesEn } from './pdf-to-images';
import { recipeRunEn } from './recipe-run';
import { recipesEn } from './recipes';
import { renameEn } from './rename';
import { resultCardEn } from './result-card';
import { settingsEn } from './settings';
import { shellEn } from './shell';
import { shortcutsEn } from './shortcuts';
import { toastEn } from './toast';
import { toolCatalogEn } from './tool-catalog';
import { toolErrorEn } from './tool-error';
import { toolchainEn } from './toolchain';
import { windowEn } from './window';
import { toolsEn } from './tools';
import { videoConvertEn } from './video-convert';
import { videoMergeEn } from './video-merge';
import { videoTargetEn } from './video-target';
import { videoAudioSyncEn } from './video-audio-sync';
import { videoTranscribeEn } from './video-transcribe';
import { videoClipEn } from './video-clip';
import { videoContactSheetEn } from './video-contact-sheet';
import { videoAnonymizeEn } from './video-anonymize';
import { videoGifEn } from './video-gif';
import { videoTrimEn } from './video-trim';
import { webDownloadEn } from './web-download';

export const en = {
  ...commonEn,
  ...contextMenuEn,
  ...destinationPresetsEn,
  ...audioToolsEn,
  ...audioChaptersEn,
  ...audioTagsEn,
  ...automationsEn,
  ...duplicatesEn,
  ...docDocxToPdfEn,
  ...docMdToPdfEn,
  ...docToMarkdownEn,
  ...documentEditorEn,
  ...shellEn,
  ...shortcutsEn,
  ...settingsEn,
  ...categoriesEn,
  ...archiveCreateEn,
  ...archiveExtractEn,
  ...checksumEn,
  ...renameEn,
  ...toolsEn,
  ...paletteEn,
  ...homeEn,
  ...insightsEn,
  ...imageConverterEn,
  ...imageCropEn,
  ...imageAnnotateEn,
  ...imageCompressEn,
  ...imageWatermarkEn,
  ...imageOcrEn,
  ...imageBackgroundEn,
  ...imageUpscaleEn,
  ...imageResizeEn,
  ...imageAnonymizeEn,
  ...pdfMergeEn,
  ...pdfSplitEn,
  ...pdfNupEn,
  ...pdfStampEn,
  ...pdfCropEn,
  ...pdfPageOpsEn,
  ...pdfOptimizeEn,
  ...pdfOcrEn,
  ...pdfToDocxEn,
  ...pdfToImagesEn,
  ...pdfFromImagesEn,
  ...pdfFlattenEn,
  ...pdfFormsEn,
  ...pdfConformanceEn,
  ...pdfEinvoiceEn,
  ...pdfProtectEn,
  ...recipesEn,
  ...recipeRunEn,
  ...fileDropEn,
  ...fileQueueEn,
  ...outputPlanEn,
  ...presetBarEn,
  ...jobCardEn,
  ...resultCardEn,
  ...toolErrorEn,
  ...activityEn,
  ...globalDropEn,
  ...toastEn,
  ...toolCatalogEn,
  ...toolchainEn,
  ...videoConvertEn,
  ...videoTrimEn,
  ...videoGifEn,
  ...videoContactSheetEn,
  ...videoAnonymizeEn,
  ...videoClipEn,
  ...videoMergeEn,
  ...videoTargetEn,
  ...videoTranscribeEn,
  ...videoAudioSyncEn,
  ...webDownloadEn,
  ...pdfRendererEn,
  ...windowEn,
} as const;

export type TranslationKey = keyof typeof en;
