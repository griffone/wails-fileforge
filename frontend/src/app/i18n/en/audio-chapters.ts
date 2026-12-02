/**
 * Copy for the chapter splitter.
 */
export const audioChaptersEn = {
  'audioChapters.page.eyebrow': 'AUDIO',
  'audioChapters.page.titleLead': 'Split into',
  'audioChapters.page.titleTail': 'chapters',
  'audioChapters.page.sub':
    'Cut a long recording into chapter files by detected silence, a fixed interval, or the chapter marks already in the file. Everything runs on this machine.',
  'audioChapters.intake.title': 'Recording',
  'audioChapters.intake.sub':
    'Drop one or more audio files, or choose them from your computer.',
  'audioChapters.intake.dropTitle': 'Drop audio here',
  'audioChapters.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioChapters.intake.dropAria':
    'Drop or choose audio files to split into chapters',
  'audioChapters.output.sub':
    'Choose how boundaries are found and check the chapter plan.',
  'audioChapters.mode.aria': 'Chapter detection mode',
  'audioChapters.mode.silence.title': 'Silence',
  'audioChapters.mode.silence.hint': 'Cut in the middle of every pause.',
  'audioChapters.mode.fixed.title': 'Fixed interval',
  'audioChapters.mode.fixed.hint': 'One chapter every N minutes.',
  'audioChapters.mode.metadata.title': 'Chapter marks',
  'audioChapters.mode.metadata.hint':
    'Use the chapters already embedded in the file.',
  'audioChapters.option.noiseDb.label': 'Silence threshold (dB)',
  'audioChapters.option.noiseDb.help':
    'Anything quieter than this counts as silence. -35 dB works for most speech.',
  'audioChapters.option.minSilence.label': 'Minimum silence (s)',
  'audioChapters.option.minSilence.help':
    'Pauses shorter than this are ignored.',
  'audioChapters.option.minChapter.label': 'Minimum chapter (s)',
  'audioChapters.option.minChapter.help':
    'Shorter results are merged into the neighbouring chapter.',
  'audioChapters.option.minutes.label': 'Minutes per chapter',
  'audioChapters.option.minutes.help':
    'Fixed mode places a boundary every N minutes.',
  'audioChapters.option.padIndex.label': 'Index digits',
  'audioChapters.option.naming.label': 'File name template',
  'audioChapters.option.naming.help':
    'Use {name} for the source name and {index} for the chapter number.',
  'audioChapters.option.error': 'Enter a value within the allowed range.',
  'audioChapters.option.namingError':
    'The template must contain {index} and may only use {name} and {index}.',
  'audioChapters.preview.title': 'Chapter plan',
  'audioChapters.preview.sub': 'The plan refreshes when an option changes.',
  'audioChapters.preview.chapters': 'Chapters',
  'audioChapters.preview.cut': 'Cut strategy',
  'audioChapters.preview.cutStreamCopy': 'Stream copy',
  'audioChapters.preview.cutReencode': 'Re-encode',
  'audioChapters.preview.destination': 'Destination',
  'audioChapters.preview.nextToOriginal': 'Next to each original',
  'audioChapters.preview.change': 'Choose folder',
  'audioChapters.preview.empty': 'Add a file to see the chapter plan.',
  'audioChapters.results.title': 'Chapters',
  'audioChapters.results.sub':
    'Every written chapter with its planned boundaries.',
  'audioChapters.results.row': 'Chapter {index} · {start} → {end}',
  'audioChapters.results.summaryOne': '1 chapter written',
  'audioChapters.results.summaryMany': '{count} chapters written',
  'audioChapters.action.idle': 'Split into chapters',
  'audioChapters.action.one': 'Split 1 file into chapters',
  'audioChapters.action.many': 'Split {count} files into chapters',
  'audioChapters.action.busy': 'Splitting…',
  'audioChapters.helper.addOne': 'Add at least one audio file.',
  'audioChapters.error.start': 'The chapter split could not start.',
  'audioChapters.error.plan': 'The chapter plan could not be built.',
  'audioChapters.error.cancel': 'The job could not be cancelled.',
  'audioChapters.error.openFile': 'The file could not be opened.',
  'audioChapters.error.openFolder': 'The folder could not be opened.',
  'audioChapters.error.status': 'The job status could not be read.',
  'audioChapters.error.inspect': 'File sizes could not be read.',
};
