import type { TranslationKey } from '../en';
import type { DictionaryValue } from '../types';

import { activityEs } from './activity';
import { audioToolsEs } from './audio-tools';
import { audioChaptersEs } from './audio-chapters';
import { audioTagsEs } from './audio-tags';

import { automationsEs } from './automations';
import { categoriesEs } from './categories';
import { archiveCreateEs } from './archive-create';
import { archiveExtractEs } from './archive-extract';
import { checksumEs } from './checksum';
import { commonEs } from './common';
import { contextMenuEs } from './context-menu';
import { destinationPresetsEs } from './destination-presets';
import { docDocxToPdfEs } from './doc-docx-to-pdf';
import { docMdToPdfEs } from './doc-md-to-pdf';
import { docToMarkdownEs } from './doc-to-markdown';
import { documentEditorEs } from './document-editor';
import { duplicatesEs } from './duplicates';
import { fileDropEs } from './file-drop';
import { fileQueueEs } from './file-queue';
import { globalDropEs } from './global-drop';
import { homeEs } from './home';
import { imageAnnotateEs } from './image-annotate';
import { imageBackgroundEs } from './image-background';
import { imageResizeEs } from './image-resize';
import { imageAnonymizeEs } from './image-anonymize';
import { imageUpscaleEs } from './image-upscale';
import { imageCompressEs } from './image-compress';
import { imageConverterEs } from './image-converter';
import { imageCropEs } from './image-crop';
import { imageOcrEs } from './image-ocr';
import { imageWatermarkEs } from './image-watermark';
import { insightsEs } from './insights';
import { jobCardEs } from './job-card';
import { outputPlanEs } from './output-plan-card';
import { paletteEs } from './palette';
import { presetBarEs } from './preset-bar';
import { pdfCropEs } from './pdf-crop';
import { pdfFromImagesEs } from './pdf-from-images';
import { pdfFlattenEs } from './pdf-flatten';
import { pdfFormsEs } from './pdf-forms';
import { pdfConformanceEs } from './pdf-conformance';
import { pdfEinvoiceEs } from './pdf-einvoice';
import { pdfProtectEs } from './pdf-protect';
import { pdfMergeEs } from './pdf-merge';
import { pdfOcrEs } from './pdf-ocr';
import { pdfOptimizeEs } from './pdf-optimize';
import { pdfPageOpsEs } from './pdf-page-ops';
import { pdfRendererEs } from './pdf-renderer';
import { pdfSplitEs } from './pdf-split';
import { pdfNupEs } from './pdf-nup';
import { pdfStampEs } from './pdf-stamp';
import { pdfToDocxEs } from './pdf-to-docx';
import { pdfToImagesEs } from './pdf-to-images';
import { recipeRunEs } from './recipe-run';
import { recipesEs } from './recipes';
import { renameEs } from './rename';
import { resultCardEs } from './result-card';
import { settingsEs } from './settings';
import { shellEs } from './shell';
import { shortcutsEs } from './shortcuts';
import { toastEs } from './toast';
import { toolCatalogEs } from './tool-catalog';
import { toolErrorEs } from './tool-error';
import { toolchainEs } from './toolchain';
import { windowEs } from './window';
import { toolsEs } from './tools';
import { videoConvertEs } from './video-convert';
import { videoMergeEs } from './video-merge';
import { videoTargetEs } from './video-target';
import { videoAudioSyncEs } from './video-audio-sync';
import { videoTranscribeEs } from './video-transcribe';
import { videoClipEs } from './video-clip';
import { videoContactSheetEs } from './video-contact-sheet';
import { videoAnonymizeEs } from './video-anonymize';
import { videoGifEs } from './video-gif';
import { videoTrimEs } from './video-trim';
import { webDownloadEs } from './web-download';

export const es: Record<TranslationKey, DictionaryValue> = {
  ...commonEs,
  ...contextMenuEs,
  ...destinationPresetsEs,
  ...audioToolsEs,
  ...audioChaptersEs,
  ...audioTagsEs,
  ...automationsEs,
  ...duplicatesEs,
  ...docDocxToPdfEs,
  ...docMdToPdfEs,
  ...docToMarkdownEs,
  ...documentEditorEs,
  ...shellEs,
  ...shortcutsEs,
  ...settingsEs,
  ...categoriesEs,
  ...archiveCreateEs,
  ...archiveExtractEs,
  ...checksumEs,
  ...renameEs,
  ...toolsEs,
  ...paletteEs,
  ...homeEs,
  ...insightsEs,
  ...imageConverterEs,
  ...imageCropEs,
  ...imageAnnotateEs,
  ...imageCompressEs,
  ...imageWatermarkEs,
  ...imageOcrEs,
  ...imageBackgroundEs,
  ...imageUpscaleEs,
  ...imageResizeEs,
  ...imageAnonymizeEs,
  ...pdfMergeEs,
  ...pdfSplitEs,
  ...pdfNupEs,
  ...pdfStampEs,
  ...pdfCropEs,
  ...pdfPageOpsEs,
  ...pdfOptimizeEs,
  ...pdfOcrEs,
  ...pdfToDocxEs,
  ...pdfToImagesEs,
  ...pdfFromImagesEs,
  ...pdfFlattenEs,
  ...pdfFormsEs,
  ...pdfConformanceEs,
  ...pdfEinvoiceEs,
  ...pdfProtectEs,
  ...recipesEs,
  ...recipeRunEs,
  ...fileDropEs,
  ...fileQueueEs,
  ...outputPlanEs,
  ...presetBarEs,
  ...jobCardEs,
  ...resultCardEs,
  ...toolErrorEs,
  ...activityEs,
  ...globalDropEs,
  ...toastEs,
  ...toolCatalogEs,
  ...toolchainEs,
  ...videoConvertEs,
  ...videoTrimEs,
  ...videoGifEs,
  ...videoContactSheetEs,
  ...videoAnonymizeEs,
  ...videoClipEs,
  ...videoMergeEs,
  ...videoTargetEs,
  ...videoTranscribeEs,
  ...videoAudioSyncEs,
  ...webDownloadEs,
  ...pdfRendererEs,
  ...windowEs,
};
