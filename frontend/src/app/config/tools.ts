import {
  Activity,
  Anvil,
  Archive,
  ArchiveRestore,
  ArrowUpDown,
  Captions,
  ChartNoAxesColumn,
  Combine,
  Crop,
  Download,
  Eraser,
  FileCode,
  FileImage,
  FileMinus,
  FilePen,
  FileText,
  FileType,
  Frame,
  Gauge,
  Hash,
  House,
  Image as ImageIcon,
  ImageUpscale,
  Images,
  Layers,
  LayoutGrid,
  Minimize2,
  PenTool,
  RotateCw,
  ScanText,
  Scissors,
  ScanSearch,
  Scaling,
  ScanFace,
  ShieldCheck,
  Stamp,
  Settings2,
  Timer,
  Video,
  Workflow,
  type LucideIconData,
} from 'lucide-angular';

export type ToolCategory =
  | 'workspace'
  | 'insights'
  | 'image'
  | 'pdf'
  | 'docs'
  | 'files'
  | 'video'
  | 'audio'
  | 'system';

/** Sidebar groups include every tool category plus the curated recipes. */
export type NavGroupId = ToolCategory | 'recipes';

/** A single destination in the workbench: a tool, Home or System Status. */
export interface ToolDefinition {
  /** Stable identifier; tool ids mirror the backend toolId values. */
  id: string;
  /** Full product name. */
  name: string;
  /** Short label used by the navigation rail. */
  navName: string;
  /** One sentence describing only capabilities that actually exist. */
  description: string;
  /** Absolute route path, always starting with a slash. */
  route: string;
  category: ToolCategory;
  icon: LucideIconData;
  /** File types or output formats the tool works with. */
  formats: string[];
  /** Extra search terms for the command palette and home search. */
  keywords: string[];
}

export interface ToolCategoryDefinition {
  id: ToolCategory;
  label: string;
}

export interface NavGroup {
  id: NavGroupId;
  label: string;
  items: readonly ToolDefinition[];
}

export const TOOL_CATEGORIES: readonly ToolCategoryDefinition[] = [
  { id: 'workspace', label: 'Workspace' },
  { id: 'insights', label: 'Insights' },
  { id: 'image', label: 'Image' },
  { id: 'pdf', label: 'PDF' },
  { id: 'docs', label: 'Documents' },
  { id: 'files', label: 'Files' },
  { id: 'video', label: 'Video' },
  { id: 'audio', label: 'Audio' },
  { id: 'system', label: 'System' },
];

export const HOME_TOOL: ToolDefinition = {
  id: 'workspace.home',
  name: 'Home',
  navName: 'Home',
  description: 'Search the workbench, open a tool and pick up where you left off.',
  route: '/',
  category: 'workspace',
  icon: House,
  formats: [],
  keywords: ['home', 'start', 'overview', 'search', 'recent', 'workbench'],
};

/**
 * Local analytics dashboard. It aggregates the metrics the app already records
 * on this machine; it is not a conversion tool and never appears as a Home card.
 */
export const INSIGHTS_TOOL: ToolDefinition = {
  id: 'system.insights',
  name: 'Insights',
  navName: 'Insights',
  description:
    'See what you produced, the space you saved and how every tool performed, all on this device.',
  route: '/insights',
  category: 'insights',
  icon: ChartNoAxesColumn,
  formats: [],
  keywords: [
    'insights',
    'statistics',
    'stats',
    'dashboard',
    'activity',
    'metrics',
    'reports',
    'space saved',
    'time saved',
  ],
};

/**
 * Rich text document editor. It sits with the Documents tools in the rail but
 * is not a conversion tool, so it never appears in `TOOLS`, the Home grid or
 * the conversion counts.
 */
export const DOCUMENT_EDITOR_TOOL: ToolDefinition = {
  id: 'docs.editor',
  name: 'Document Editor',
  navName: 'Editor',
  description:
    'Write and format a document, save it as a file and export it to Markdown, DOCX or PDF.',
  route: '/document-editor',
  category: 'docs',
  icon: FilePen,
  formats: ['FFDOC', 'MD', 'DOCX', 'PDF'],
  keywords: [
    'document',
    'editor',
    'write',
    'notes',
    'word',
    'docx',
    'markdown',
    'pdf',
  ],
};

export const SYSTEM_TOOL: ToolDefinition = {
  id: 'system.status',
  name: 'System Status',
  navName: 'Status',
  description: 'Inspect registered tools, runtime dependencies and backend health.',
  route: '/tool-catalog',
  category: 'system',
  icon: Activity,
  formats: [],
  keywords: ['status', 'health', 'catalog', 'tools', 'runtime', 'dependencies', 'diagnostics'],
};

export const SETTINGS_TOOL: ToolDefinition = {
  id: 'system.settings',
  name: 'Settings',
  navName: 'Settings',
  description: 'Set the default output folder, theme and history preferences.',
  route: '/settings',
  category: 'system',
  icon: Settings2,
  formats: [],
  keywords: ['settings', 'preferences', 'output folder', 'theme', 'history'],
};

export const AUTOMATION_TOOL: ToolDefinition = {
  id: 'system.automations',
  name: 'Automations',
  navName: 'Automations',
  description: 'Watch a folder and run a recipe when a file arrives.',
  route: '/automations',
  category: 'system',
  icon: Workflow,
  formats: [],
  keywords: ['automation', 'watch', 'folder', 'rule', 'recipe'],
};

/**
 * Library scan page. It is a folder-level report, not a tool: no file drop,
 * no job queue and no plan card. Read-only by design.
 */
export const DUPLICATES_TOOL: ToolDefinition = {
  id: 'system.duplicates',
  name: 'Library Scan',
  navName: 'Duplicates',
  description:
    'Scan folders for exact duplicates, similar images and videos, big files or broken files.',
  route: '/duplicates',
  category: 'system',
  icon: ScanSearch,
  formats: [],
  keywords: [
    'duplicates',
    'duplicate',
    'copy',
    'identical',
    'hash',
    'similar',
    'perceptual',
    'dhash',
    'images',
    'videos',
    'big files',
    'large files',
    'broken',
    'corrupt',
    'decode',
    'probe',
    'space',
    'wasted',
    'scan',
  ],
};

/** The thirty conversion tools. Ids mirror the backend toolId contract. */
export const TOOLS: readonly ToolDefinition[] = [
  {
    id: 'tool.image.convert',
    name: 'Image Convert',
    navName: 'Convert',
    description: 'Convert PNG, JPG, WebP, AVIF and GIF images; read HEIC/HEIF in single or batch mode.',
    route: '/image-converter',
    category: 'image',
    icon: ImageIcon,
    formats: ['PNG', 'JPG', 'WebP', 'AVIF', 'HEIC'],
    keywords: ['image', 'convert', 'format', 'png', 'jpg', 'jpeg', 'webp', 'gif', 'avif', 'heic', 'heif', 'quality'],
  },
  {
    id: 'tool.image.crop',
    name: 'Image Crop',
    navName: 'Crop',
    description: 'Crop an image to a ratio preset or a custom region with a live preview.',
    route: '/image-crop',
    category: 'image',
    icon: Crop,
    formats: ['PNG', 'JPG', 'WebP'],
    keywords: ['image', 'crop', 'ratio', 'region', 'preview', 'trim'],
  },
  {
    id: 'tool.image.annotate',
    name: 'Image Annotate',
    navName: 'Annotate',
    description: 'Add text, arrows and boxes, then blur or redact regions before export.',
    route: '/image-annotate',
    category: 'image',
    icon: PenTool,
    formats: ['PNG', 'JPG', 'WebP'],
    keywords: ['image', 'annotate', 'text', 'arrow', 'box', 'blur', 'redact', 'markup'],
  },
  {
    id: 'tool.image.compress',
    name: 'Image Compress',
    navName: 'Compress',
    description: 'Compress images to a target file size with optional downscaling, including AVIF output and HEIC input.',
    route: '/image-compress',
    category: 'image',
    icon: Minimize2,
    formats: ['PNG', 'JPG', 'WebP', 'AVIF', 'HEIC'],
    keywords: [
      'image',
      'compress',
      'target size',
      'size limit',
      'shrink',
      'smaller',
      'avif',
      'heic',
      'downscale',
      'optimize',
    ],
  },
  {
    id: 'tool.image.watermark',
    name: 'Image Watermark',
    navName: 'Watermark',
    description: 'Watermark images with text or a logo at nine anchors, with opacity and tiling.',
    route: '/image-watermark',
    category: 'image',
    icon: Stamp,
    formats: ['PNG', 'JPG', 'WebP'],
    keywords: [
      'image',
      'watermark',
      'text watermark',
      'logo',
      'anchor',
      'opacity',
      'tile',
      'tiled',
      'brand',
    ],
  },
  {
    id: 'tool.image.ocr',
    name: 'Image OCR',
    navName: 'Image OCR',
    description:
      'Extract text from images with local Tesseract and optionally write a searchable PDF.',
    route: '/image-ocr',
    category: 'image',
    icon: ScanText,
    formats: ['TXT', 'PDF'],
    keywords: [
      'image',
      'text',
      'extract text',
      'screenshot',
      'scan',
      'tesseract',
      'searchable',
    ],
  },
  {
    id: 'tool.image.background',
    name: 'Remove Background',
    navName: 'Remove BG',
    description:
      'Remove image backgrounds locally and save a transparent PNG or a chosen color.',
    route: '/image-background',
    category: 'image',
    icon: Eraser,
    formats: ['PNG'],
    keywords: [
      'image',
      'background',
      'remove background',
      'transparent',
      'cutout',
      'subject',
      'product photo',
      'rembg',
    ],
  },
  {
    id: 'tool.image.upscale',
    name: 'Upscale Image',
    navName: 'Upscale',
    description:
      'Enlarge images 2x or 4x locally with an optional ONNX model pack.',
    route: '/image-upscale',
    category: 'image',
    icon: ImageUpscale,
    formats: ['PNG', 'JPG', 'WebP'],
    keywords: [
      'image',
      'upscale',
      'enlarge',
      '2x',
      '4x',
      'resolution',
      'real-esrgan',
      'onnx',
    ],
  },
  {
    id: 'tool.image.resize',
    name: 'Image Resize',
    navName: 'Resize',
    description: 'Resize images to a preset, a percentage or an exact size, including AVIF output and HEIC input.',
    route: '/image-resize',
    category: 'image',
    icon: Scaling,
    formats: ['PNG', 'JPG', 'WebP', 'AVIF', 'HEIC'],
    keywords: [
      'image',
      'resize',
      'scale',
      'dimensions',
      'preset',
      'avif',
      'heic',
      'percent',
      'thumbnail',
      'batch',
    ],
  },
  {
    id: 'tool.image.anonymize',
    name: 'Anonymize Faces',
    navName: 'Anonymize',
    description:
      'Blur or mosaic detected faces in images locally with a pinned ONNX model.',
    route: '/image-anonymize',
    category: 'image',
    icon: ScanFace,
    formats: ['PNG', 'JPG', 'WebP', 'TIFF'],
    keywords: [
      'image',
      'face',
      'faces',
      'anonymize',
      'anonymise',
      'blur',
      'mosaic',
      'privacy',
      'gdpr',
    ],
  },
  {
    id: 'tool.pdf.merge',
    name: 'PDF Merge',
    navName: 'Merge',
    description: 'Combine several PDF files into one document in the order you choose.',
    route: '/pdf-merge',
    category: 'pdf',
    icon: Combine,
    formats: ['PDF'],
    keywords: ['pdf', 'merge', 'combine', 'join', 'append', 'order'],
  },
  {
    id: 'tool.pdf.split',
    name: 'PDF Split',
    navName: 'Split',
    description: 'Split a PDF into separate pages, ranges, page chunks or bookmarks.',
    route: '/pdf-split',
    category: 'pdf',
    icon: Scissors,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'split',
      'pages',
      'ranges',
      'extract',
      'chunks',
      'bookmarks',
    ],
  },
  {
    id: 'tool.pdf.crop',
    name: 'PDF Crop',
    navName: 'Crop',
    description: 'Crop PDF pages with margin presets or custom values, single or batch.',
    route: '/pdf-crop',
    category: 'pdf',
    icon: Frame,
    formats: ['PDF'],
    keywords: ['pdf', 'crop', 'margins', 'presets', 'batch'],
  },
  {
    id: 'tool.pdf.optimize',
    name: 'PDF Optimize',
    navName: 'Optimize',
    description: 'Compress PDFs and edit title, author and document metadata.',
    route: '/pdf-optimize',
    category: 'pdf',
    icon: Gauge,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'optimize',
      'compress',
      'metadata',
      'title',
      'author',
      'subject',
      'keywords',
      'creator',
    ],
  },
  {
    id: 'tool.pdf.ocr',
    name: 'PDF OCR',
    navName: 'OCR',
    description: 'Make scanned PDFs searchable with local OCR and a text sidecar.',
    route: '/pdf-ocr',
    category: 'pdf',
    icon: ScanText,
    formats: ['PDF', 'TXT'],
    keywords: ['pdf', 'ocr', 'scan', 'searchable', 'text', 'tesseract', 'recognize'],
  },
  {
    id: 'tool.pdf.rotate',
    name: 'PDF Rotate',
    navName: 'Rotate',
    description: 'Rotate all pages or a page selection by 90, 180 or 270 degrees',
    route: '/pdf-rotate',
    category: 'pdf',
    icon: RotateCw,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'rotate',
      'rotation',
      'turn',
      'pages',
      'angle',
      '90',
      '180',
      '270',
    ],
  },
  {
    id: 'tool.pdf.remove_pages',
    name: 'PDF Remove Pages',
    navName: 'Remove pages',
    description: 'Delete selected pages and keep the rest of the document',
    route: '/pdf-remove-pages',
    category: 'pdf',
    icon: FileMinus,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'pages',
      'delete',
      'remove',
      'remove pages',
      'delete pages',
      'drop pages',
    ],
  },
  {
    id: 'tool.pdf.reorder',
    name: 'PDF Reorder Pages',
    navName: 'Reorder',
    description: 'Rewrite the page order from an explicit spec, or reverse the document',
    route: '/pdf-reorder',
    category: 'pdf',
    icon: ArrowUpDown,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'reorder',
      'order',
      'pages',
      'reverse',
      'move pages',
      'sort pages',
    ],
  },
  {
    id: 'tool.pdf.extract_images',
    name: 'PDF Extract Images',
    navName: 'Extract images',
    description: 'Extract embedded images into a folder with collision-safe names',
    route: '/pdf-extract-images',
    category: 'pdf',
    icon: Images,
    formats: ['PNG', 'JPG', 'JPEG', 'TIF', 'TIFF', 'JP2'],
    keywords: [
      'pdf',
      'images',
      'extract',
      'extract images',
      'pictures',
      'photos',
      'folder',
    ],
  },
  {
    id: 'tool.pdf.to_images',
    name: 'PDF to Images',
    navName: 'To images',
    description: 'Render PDF pages as PNG or JPEG images at a chosen resolution.',
    route: '/pdf-to-images',
    category: 'pdf',
    icon: FileImage,
    formats: ['PNG', 'JPG'],
    keywords: [
      'pdf',
      'images',
      'render',
      'rasterize',
      'png',
      'jpeg',
      'jpg',
      'dpi',
      'pages',
      'extract pages',
    ],
  },
  {
    id: 'tool.doc.md_to_pdf',
    name: 'Markdown → PDF',
    navName: 'Markdown',
    description: 'Render Markdown to PDF with an optional header and footer.',
    route: '/doc-md-to-pdf',
    category: 'docs',
    icon: FileText,
    formats: ['MD', 'PDF'],
    keywords: ['markdown', 'md', 'pdf', 'document', 'header', 'footer', 'render'],
  },
  {
    id: 'tool.doc.docx_to_pdf',
    name: 'DOCX → PDF',
    navName: 'DOCX',
    description: 'Convert DOCX documents to PDF in single or batch mode.',
    route: '/doc-docx-to-pdf',
    category: 'docs',
    icon: FileType,
    formats: ['DOCX', 'PDF'],
    keywords: ['docx', 'word', 'pdf', 'document', 'convert', 'batch'],
  },
  {
    id: 'tool.doc.to_markdown',
    name: 'Document → Markdown',
    navName: 'Markdown export',
    description:
      'Export DOCX, PDF, HTML, EPUB and TXT documents to Markdown with a fidelity report.',
    route: '/doc-to-markdown',
    category: 'docs',
    icon: FileCode,
    formats: ['DOCX', 'PDF', 'HTML', 'EPUB', 'TXT', 'MD'],
    keywords: [
      'markdown',
      'md',
      'docx',
      'word',
      'pdf',
      'html',
      'epub',
      'txt',
      'document',
      'export',
      'ocr',
      'fidelity',
    ],
  },
  {
    id: 'tool.video.convert',
    name: 'Video Convert',
    navName: 'Convert',
    description: 'Convert MP4, MOV, MKV and WebM videos with live progress and ETA.',
    route: '/video-convert',
    category: 'video',
    icon: Video,
    formats: ['MP4', 'MOV', 'MKV', 'WebM'],
    keywords: ['video', 'convert', 'mp4', 'mov', 'mkv', 'webm', 'codec'],
  },
  {
    id: 'tool.video.trim',
    name: 'Video Trim',
    navName: 'Trim',
    description: 'Trim single or batch videos to the start and end time you set.',
    route: '/video-trim',
    category: 'video',
    icon: Timer,
    formats: ['MP4', 'MOV', 'MKV', 'WebM'],
    keywords: ['video', 'trim', 'cut', 'start', 'end', 'clip'],
  },
  {
    id: 'tool.video.merge',
    name: 'Video Merge',
    navName: 'Merge',
    description: 'Join video clips into one file in the order you choose.',
    route: '/video-merge',
    category: 'video',
    icon: Layers,
    formats: ['MP4', 'MOV', 'MKV', 'WebM'],
    keywords: ['video', 'merge', 'join', 'concat', 'clips', 'order'],
  },
  {
    id: 'tool.video.transcribe',
    name: 'Video Transcribe',
    navName: 'Transcribe',
    description: 'Transcribe video and audio locally with Whisper. No uploads.',
    route: '/video-transcribe',
    category: 'video',
    icon: Captions,
    formats: ['SRT', 'VTT', 'TXT'],
    keywords: ['video', 'audio', 'transcribe', 'whisper', 'subtitles', 'srt', 'vtt'],
  },
  {
    id: 'tool.video.audio_sync',
    name: 'Audio in Video',
    navName: 'Audio Sync',
    description:
      'Replace or repair a video audio track with a separately recorded source and keep the video untouched.',
    route: '/video-audio-sync',
    category: 'video',
    icon: Captions,
    formats: ['MP4', 'MKV'],
    keywords: ['video', 'audio', 'sync', 'align', 'offset', 'replace', 'track', 'recorder'],
  },
  {
    id: 'tool.web.download',
    name: 'Download Media',
    navName: 'Download',
    description: 'Download a link as an MP4 video or an MP3 audio track.',
    route: '/web-download',
    category: 'video',
    icon: Download,
    formats: ['MP4', 'MP3'],
    keywords: ['download', 'url', 'link', 'youtube', 'video', 'audio', 'mp3', 'mp4'],
  },
  {
    id: 'tool.video.gif',
    name: 'GIF Export',
    navName: 'GIF',
    description: 'Export a clip as an animated GIF with a two-pass palette.',
    route: '/video-gif',
    category: 'video',
    icon: FileImage,
    formats: ['GIF'],
    keywords: ['gif', 'clip', 'animation', 'palette', 'loop', 'ffmpeg'],
  },
  {
    id: 'tool.video.contact_sheet',
    name: 'Contact Sheet',
    navName: 'Contact sheet',
    description: 'Tile sampled frames from a video into one preview grid.',
    route: '/video-contact-sheet',
    category: 'video',
    icon: LayoutGrid,
    formats: ['JPG', 'PNG'],
    keywords: ['contact', 'sheet', 'thumbnail', 'tile', 'storyboard', 'grid'],
  },
  {
    id: 'tool.video.anonymize',
    name: 'Anonymize Faces in Video',
    navName: 'Anonymize',
    description:
      'Blur or mosaic detected faces across a video locally, keeping the audio track.',
    route: '/video-anonymize',
    category: 'video',
    icon: ScanFace,
    formats: ['MP4'],
    keywords: [
      'video',
      'face',
      'faces',
      'anonymize',
      'anonymise',
      'blur',
      'mosaic',
      'privacy',
      'track',
    ],
  },
  {
    id: 'tool.audio.extract',
    name: 'Extract Audio',
    navName: 'Extract',
    description:
      'Extract the audio track from a video or audio file as mp3, m4a, opus, wav or flac',
    route: '/audio-extract',
    category: 'audio',
    icon: Captions,
    formats: ['MP3', 'M4A', 'OPUS', 'WAV', 'FLAC'],
    keywords: [
      'audio',
      'extract',
      'extract audio',
      'audio track',
      'soundtrack',
      'rip audio',
      'video',
      'mp3',
      'm4a',
      'opus',
      'wav',
      'flac',
    ],
  },
  {
    id: 'tool.audio.convert',
    name: 'Audio Convert',
    navName: 'Convert',
    description: 'Convert audio files between mp3, m4a, opus, wav and flac',
    route: '/audio-convert',
    category: 'audio',
    icon: FileType,
    formats: ['MP3', 'M4A', 'OPUS', 'WAV', 'FLAC'],
    keywords: [
      'audio',
      'convert',
      'format',
      'codec',
      'mp3',
      'm4a',
      'opus',
      'wav',
      'flac',
      'bitrate',
    ],
  },
  {
    id: 'tool.audio.normalize',
    name: 'Normalize Audio',
    navName: 'Normalize',
    description:
      'Two-pass EBU R128 loudness normalization to streaming, broadcast or podcast targets',
    route: '/audio-normalize',
    category: 'audio',
    icon: Gauge,
    formats: ['MP3', 'M4A', 'OPUS', 'WAV', 'FLAC'],
    keywords: [
      'audio',
      'normalize',
      'normalise',
      'loudness',
      'lufs',
      'ebu r128',
      'volume',
      'true peak',
      'streaming',
      'broadcast',
      'podcast',
    ],
  },
  {
    id: 'tool.audio.chapters',
    name: 'Audio Chapters',
    navName: 'Chapters',
    description:
      'Split a long recording into chapter files by silence, a fixed interval, or embedded chapter marks',
    route: '/audio-chapters',
    category: 'audio',
    icon: Layers,
    formats: ['MP3', 'M4A', 'OPUS', 'WAV', 'FLAC'],
    keywords: [
      'audio',
      'chapters',
      'split',
      'audiobook',
      'podcast',
      'silence',
      'silencedetect',
      'fixed interval',
      'chapter marks',
      'ffmpeg',
    ],
  },
  {
    id: 'tool.audio.tags',
    name: 'Audio Tags',
    navName: 'Tags',
    description:
      'Read audio metadata into a JSON sidecar, or write a copy with edited text tags',
    route: '/audio-tags',
    category: 'audio',
    icon: FileText,
    formats: ['MP3', 'M4A', 'FLAC', 'OGG'],
    keywords: [
      'audio',
      'tags',
      'metadata',
      'id3',
      'vorbis comment',
      'title',
      'artist',
      'album',
      'track',
      'cover art',
      'ffmpeg',
    ],
  },
  {
    id: 'tool.pdf.images',
    name: 'Images to PDF',
    navName: 'Images to PDF',
    description: 'Place several images on a page grid and export one PDF.',
    route: '/pdf-from-images',
    category: 'pdf',
    icon: LayoutGrid,
    formats: ['PDF'],
    keywords: ['images', 'photos', 'pdf', 'grid', 'layout', 'album'],
  },
  {
    id: 'tool.pdf.to_docx',
    name: 'PDF to DOCX',
    navName: 'To DOCX',
    description: 'Convert a PDF into an editable DOCX while preserving fonts, weight, colors, images, tables and page layout.',
    route: '/pdf-to-docx',
    category: 'pdf',
    icon: FileType,
    formats: ['DOCX'],
    keywords: ['pdf', 'docx', 'word', 'layout', 'fidelity', 'editable'],
  },
  {
    id: 'tool.pdf.stamp',
    name: 'PDF Stamp',
    navName: 'Stamp',
    description: 'Add page numbers, Bates numbering, watermarks or an image stamp to PDF pages.',
    route: '/pdf-stamp',
    category: 'pdf',
    icon: Stamp,
    formats: ['PDF'],
    keywords: [
      'pdf',
      'stamp',
      'page numbers',
      'bates',
      'watermark',
      'signature',
      'numbering',
    ],
  },
  {
    id: 'tool.pdf.nup',
    name: 'PDF N-up',
    navName: 'N-up',
    description: 'Place several pages on one sheet or impose a folded booklet.',
    route: '/pdf-nup',
    category: 'pdf',
    icon: Layers,
    formats: ['PDF'],
    keywords: ['pdf', 'n-up', 'impose', 'booklet', 'sheet', 'pages', 'fold'],
  },
  {
    id: 'tool.pdf.forms',
    name: 'PDF Forms',
    navName: 'Forms',
    description: 'Read, fill and lock AcroForm fields, with JSON import and CSV batch values.',
    route: '/pdf-forms',
    category: 'pdf',
    icon: FileText,
    formats: ['PDF', 'JSON', 'CSV'],
    keywords: ['pdf', 'forms', 'acroform', 'fill', 'fields', 'lock', 'csv'],
  },
  {
    id: 'tool.pdf.protect',
    name: 'PDF Protect',
    navName: 'Protect',
    description: 'Encrypt with AES-128 or AES-256, remove encryption, or set print, copy, modify and annotate permissions.',
    route: '/pdf-protect',
    category: 'pdf',
    icon: Frame,
    formats: ['PDF'],
    keywords: ['pdf', 'protect', 'encrypt', 'decrypt', 'password', 'permissions', 'aes'],
  },
  {
    id: 'tool.pdf.flatten',
    name: 'PDF Flatten',
    navName: 'Flatten',
    description: 'Lock form fields read-only or visually flatten annotations into the page with Ghostscript.',
    route: '/pdf-flatten',
    category: 'pdf',
    icon: Scaling,
    formats: ['PDF'],
    keywords: ['pdf', 'flatten', 'lock', 'annotations', 'fields', 'ghostscript'],
  },
  {
    id: 'tool.pdf.conformance',
    name: 'PDF Conformance',
    navName: 'Conformance',
    description:
      'Check PDF/A and PDF/UA readiness, and run veraPDF authoritative validation when it is installed.',
    route: '/pdf-conformance',
    category: 'pdf',
    icon: ShieldCheck,
    formats: ['PDF', 'JSON'],
    keywords: [
      'pdf',
      'pdfa',
      'pdfua',
      'conformance',
      'accessibility',
      'verapdf',
    ],
  },
  {
    id: 'tool.pdf.einvoice',
    name: 'E-Invoice Inspector',
    navName: 'E-Invoice',
    description:
      'Inspect the Factur-X or ZUGFeRD invoice XML inside a PDF: profile, parties, totals and arithmetic.',
    route: '/pdf-einvoice',
    category: 'pdf',
    icon: FileText,
    formats: ['PDF', 'XML', 'JSON'],
    keywords: [
      'pdf',
      'einvoice',
      'e-invoice',
      'factur-x',
      'zugferd',
      'cii',
      'en16931',
      'invoice',
    ],
  },
  {
    id: 'tool.files.rename',
    name: 'Batch Rename',
    navName: 'Rename',
    description:
      'Rename files in place with a template, counters and metadata tokens.',
    route: '/rename',
    category: 'files',
    icon: FilePen,
    formats: ['{name}', '{counter}', '{date}', '{ext}'],
    keywords: [
      'rename',
      'batch',
      'template',
      'counter',
      'sequence',
      'exif',
      'bulk',
      'filename',
    ],
  },
  {
    id: 'tool.files.archive',
    name: 'Create Archive',
    navName: 'Create archive',
    description:
      'Pack files and folders into a ZIP, TAR, TAR.GZ or 7z archive, with collision-safe output and optional AES-256 encryption.',
    route: '/archive-create',
    category: 'files',
    icon: Archive,
    formats: ['ZIP', 'TAR', 'TAR.GZ', '7z'],
    keywords: [
      'archive',
      'zip',
      'tar',
      'gz',
      '7z',
      'compress',
      'backup',
      'encrypt',
      'password',
    ],
  },
  {
    id: 'tool.files.extract',
    name: 'Extract Archive',
    navName: 'Extract',
    description:
      'Extract ZIP, TAR, TAR.GZ, 7z and RAR archives into a new folder or integrity-test them without writing anything.',
    route: '/archive-extract',
    category: 'files',
    icon: ArchiveRestore,
    formats: ['ZIP', 'TAR', 'TAR.GZ', '7z', 'RAR'],
    keywords: [
      'archive',
      'extract',
      'unzip',
      'untar',
      '7z',
      'rar',
      'integrity',
      'test',
    ],
  },
  {
    id: 'tool.files.checksum',
    name: 'Checksum',
    navName: 'Checksum',
    description: 'Write SHA-256, SHA-1 or MD5 sidecars and verify files against them.',
    route: '/checksum',
    category: 'files',
    icon: Hash,
    formats: ['SHA-256', 'SHA-1', 'MD5'],
    keywords: [
      'checksum',
      'hash',
      'sha256',
      'sha1',
      'md5',
      'verify',
      'integrity',
      'sidecar',
      'sha256sum',
      'shasum',
    ],
  },
];

/** Home, Insights, every tool, the document editor, then System Status, Automations, Duplicates and Settings: the full 51-entry navigation model. */
export const NAVIGATION: readonly ToolDefinition[] = [
  HOME_TOOL,
  INSIGHTS_TOOL,
  ...TOOLS,
  DOCUMENT_EDITOR_TOOL,
  SYSTEM_TOOL,
  AUTOMATION_TOOL,
  DUPLICATES_TOOL,
  SETTINGS_TOOL,
];

export const NAV_GROUPS: readonly NavGroup[] = TOOL_CATEGORIES.map((category) => ({
  id: category.id,
  label: category.label,
  items: NAVIGATION.filter((item) => item.category === category.id),
}));

/**
 * Destinations pinned above the rail groups, in display order. Every id is
 * resolved against `NAVIGATION`, so renaming a tool updates the rail too.
 */
export const PRIMARY_NAV_IDS: readonly string[] = [
  HOME_TOOL.id,
  SETTINGS_TOOL.id,
  SYSTEM_TOOL.id,
  AUTOMATION_TOOL.id,
  DUPLICATES_TOOL.id,
];

/**
 * Collapsible rail groups in display order. Workspace and System are absent
 * because pinning leaves them empty; Insights stays a group with one item.
 */
export const COLLAPSIBLE_NAV_GROUP_IDS: readonly NavGroupId[] = [
  'image',
  'pdf',
  'docs',
  'files',
  'video',
  'audio',
  'insights',
  'recipes',
];

/**
 * Normalises a router URL into the canonical route form used by the registry:
 * strips query/hash, guarantees a leading slash and removes a trailing slash.
 */
export function normalizeToolRoute(route: string | null | undefined): string {
  if (!route) {
    return '/';
  }

  const [path] = route.split(/[?#]/);
  const trimmed = path?.trim() ?? '';

  if (trimmed === '' || trimmed === '/') {
    return '/';
  }

  const withLeadingSlash = trimmed.startsWith('/') ? trimmed : `/${trimmed}`;
  return withLeadingSlash.replace(/\/+$/, '') || '/';
}

/** Brand mark shared by the shell and the empty states. */
export const BRAND_ICON: LucideIconData = Anvil;
