/**
 * Audio-in-video sync editor copy. English is the source of truth for keys;
 * the Spanish twin mirrors every entry.
 */
export const videoAudioSyncEn = {
  'videoAudioSync.page.eyebrow': 'Video audio',
  'videoAudioSync.page.title': 'Audio in Video',
  'videoAudioSync.page.sub':
    'Replace or repair a camera track with a separately recorded source. The video stream is copied; only the audio is rebuilt.',
  'videoAudioSync.page.localBadge': 'Local only',

  'videoAudioSync.editor.title': 'Alignment',
  'videoAudioSync.editor.sub':
    'Drag the source lane or type the offset. Detect measures it from the audio itself.',

  'videoAudioSync.mode.aria': 'Assembly mode',
  'videoAudioSync.mode.replace': 'Replace',
  'videoAudioSync.mode.sections': 'Sections',

  'videoAudioSync.detect.action': 'Detect',
  'videoAudioSync.detect.running': 'Measuring…',
  'videoAudioSync.detect.again': 'Measure again',
  'videoAudioSync.detect.failed': 'Detection failed.',

  'videoAudioSync.confidence.high': 'High confidence',
  'videoAudioSync.confidence.medium': 'Medium confidence',
  'videoAudioSync.confidence.low': 'Could not measure',
  'videoAudioSync.confidence.none': 'Not measured',

  'videoAudioSync.residual.head': 'Head',
  'videoAudioSync.residual.middle': 'Middle',
  'videoAudioSync.residual.tail': 'Tail',

  'videoAudioSync.drift.line':
    '{ppm} ppm — long recordings drift; re-sync by sections',
  'videoAudioSync.drift.action': 'Switch to sections',

  'videoAudioSync.offset.ms': 'Offset (ms)',
  'videoAudioSync.offset.readout': '{seconds} s · {frames}',
  'videoAudioSync.offset.frameOne': 'frame',
  'videoAudioSync.offset.frameMany': 'frames',
  'videoAudioSync.offset.nudgeAria': 'Nudge the offset',
  'videoAudioSync.offset.back1ms': '-1 ms',
  'videoAudioSync.offset.forward1ms': '+1 ms',
  'videoAudioSync.offset.back10ms': '-10 ms',
  'videoAudioSync.offset.forward10ms': '+10 ms',
  'videoAudioSync.offset.backFrame': '-1 frame',
  'videoAudioSync.offset.forwardFrame': '+1 frame',
  'videoAudioSync.offset.frameSnap': 'Snap to frames',
  'videoAudioSync.offset.frameSnapHelp':
    'Drags and nudges land on whole frames at {fps} fps.',
  'videoAudioSync.offset.frameSnapUnknown':
    'Frame rate unknown; drags use a 1 ms grid.',
  'videoAudioSync.offset.sourceStart': 'Source start (s)',
  'videoAudioSync.offset.sourceStartHelp':
    'Trim the source head before it is placed.',
  'videoAudioSync.offset.signNote':
    'Positive means the recording started after the video, so the source is placed later on the timeline.',

  'videoAudioSync.earCheck.label': 'I checked the sync by ear',
  'videoAudioSync.earCheck.help':
    'Detection could not measure this pair. Listen to the preview before exporting.',

  'videoAudioSync.timeline.aria': 'Audio alignment timeline',
  'videoAudioSync.timeline.reference': 'Camera',
  'videoAudioSync.timeline.source': 'Source',
  'videoAudioSync.timeline.noAudio': 'No audio',
  'videoAudioSync.timeline.emptyVideo': 'Load a video',
  'videoAudioSync.timeline.noSource': 'Add a source',
  'videoAudioSync.timeline.loading': 'Loading…',
  'videoAudioSync.timeline.emptySections': 'No segments',
  'videoAudioSync.timeline.position': 'At {time}',
  'videoAudioSync.timeline.duration': 'Length {time}',
  'videoAudioSync.timeline.measuring': 'Reading waveforms…',
  'videoAudioSync.timeline.hint':
    'Drag the source lane to align. Arrows nudge, Shift 10 ms, Alt 1 ms, Ctrl+wheel zooms.',

  'videoAudioSync.preview.live': 'Live preview',
  'videoAudioSync.preview.stop': 'Stop preview',
  'videoAudioSync.preview.liveStage': 'Live mix',
  'videoAudioSync.preview.renderStage': 'Rendered 8 s',
  'videoAudioSync.preview.render': 'Render 8 s',
  'videoAudioSync.preview.rendering': 'Rendering…',
  'videoAudioSync.preview.empty':
    'Load a video and a source to preview the mix.',
  'videoAudioSync.preview.liveUnavailable':
    'Live preview is unavailable for these files. Render 8 s plays the real mix.',
  'videoAudioSync.preview.renderFailed':
    'The preview could not be rendered.',

  'videoAudioSync.intake.title': 'Media',
  'videoAudioSync.intake.sub':
    'The video keeps its picture; the sources supply the sound.',
  'videoAudioSync.intake.videoTitle': 'Video',
  'videoAudioSync.intake.videoDropTitle': 'Drop the video',
  'videoAudioSync.intake.videoDropHint': 'MP4, MOV, MKV or WebM',
  'videoAudioSync.intake.videoDropAria': 'Drop or choose the video',
  'videoAudioSync.intake.chooseVideo': 'Choose video',
  'videoAudioSync.intake.rejectedVideo':
    'Skipped {names}: only video files are accepted.',
  'videoAudioSync.intake.sourcesTitle': 'Audio sources',
  'videoAudioSync.intake.sourcesSub':
    'Recordings made separately from the camera.',
  'videoAudioSync.intake.chooseSources': 'Choose sources',
  'videoAudioSync.intake.sourcesDropTitle': 'Drop audio sources',
  'videoAudioSync.intake.sourcesDropHint':
    'WAV, M4A, MP3, FLAC, AAC, OGG or OPUS',
  'videoAudioSync.intake.sourcesDropAria': 'Drop or choose audio sources',
  'videoAudioSync.intake.sourceInUse': 'In use',
  'videoAudioSync.intake.sourceIdle': 'Available',
  'videoAudioSync.intake.removeSource': 'Remove {name}',
  'videoAudioSync.intake.sourcesEmpty':
    'No sources yet. Add the recording made by the other device.',
  'videoAudioSync.intake.sourceNoAudio': 'No audio stream',
  'videoAudioSync.intake.sourceReading': 'Reading…',
  'videoAudioSync.intake.sourceCountOne': 'source',
  'videoAudioSync.intake.sourceCountMany': 'sources',
  'videoAudioSync.intake.rejectedSources':
    'Skipped {names}: only audio files are accepted as sources.',

  'videoAudioSync.sections.title': 'Segments',
  'videoAudioSync.sections.sub':
    'Place a source block per span; gaps keep the camera track.',
  'videoAudioSync.sections.add': 'Add at playhead',
  'videoAudioSync.sections.empty':
    'No segments yet. Put the playhead where the sound changes and add a block.',
  'videoAudioSync.sections.columnRange': 'Video span',
  'videoAudioSync.sections.columnSource': 'Source',
  'videoAudioSync.sections.columnSourceStart': 'Source start',
  'videoAudioSync.sections.columnGain': 'Gain (dB)',
  'videoAudioSync.sections.columnFade': 'Fade (ms)',
  'videoAudioSync.sections.columnConfidence': 'Confidence',
  'videoAudioSync.sections.columnActions': 'Actions',
  'videoAudioSync.sections.startAria': 'Segment {index} start',
  'videoAudioSync.sections.endAria': 'Segment {index} end',
  'videoAudioSync.sections.sourceAria': 'Segment {index} source',
  'videoAudioSync.sections.sourceStartAria': 'Segment {index} source start',
  'videoAudioSync.sections.gainAria': 'Segment {index} gain',
  'videoAudioSync.sections.fadeAria': 'Segment {index} fade',
  'videoAudioSync.sections.removeAria': 'Remove segment {index}',
  'videoAudioSync.sections.detecting': 'Measuring…',
  'videoAudioSync.sections.notMeasured': '—',
  'videoAudioSync.sections.missingSource': 'Missing source',
  'videoAudioSync.sections.errorEnd': 'End must be after start.',
  'videoAudioSync.sections.errorRange': 'This span is outside the video.',
  'videoAudioSync.sections.errorSource': 'Choose a source.',
  'videoAudioSync.sections.errorSourceMissing':
    'This source is no longer loaded.',
  'videoAudioSync.sections.errorOverlap': 'Overlaps the previous segment.',
  'videoAudioSync.sections.hint':
    'Segments may leave gaps. Each block carries its own source and offset.',
  'videoAudioSync.sections.dragHint':
    'Drag the selected segment block or its edges on the timeline; each row detects and keeps its own offset.',

  'videoAudioSync.output.title': 'Output audio',
  'videoAudioSync.output.sub':
    'The picture is untouched; this is the new soundtrack.',
  'videoAudioSync.output.original': 'Original camera audio',
  'videoAudioSync.output.originalAria': 'Original camera audio',
  'videoAudioSync.output.original_remove': 'Remove',
  'videoAudioSync.output.original_keep': 'Keep',
  'videoAudioSync.output.original_duck': 'Duck',
  'videoAudioSync.output.originalHelp':
    'Remove replaces the camera track; Keep mixes both; Duck lowers the camera under the source.',
  'videoAudioSync.output.duckGain': 'Duck level (dB)',
  'videoAudioSync.output.duckGainHelp':
    'Applied to the camera track when Duck is selected.',
  'videoAudioSync.output.sourceGain': 'Source level (dB)',
  'videoAudioSync.output.sourceGainHelp':
    'Gain applied to every source block.',
  'videoAudioSync.output.bitrate': 'Audio bitrate',
  'videoAudioSync.output.bitrateHelp': 'AAC at 48 kHz.',
  'videoAudioSync.output.normalize': 'Normalize loudness',
  'videoAudioSync.output.normalizeHelp':
    'Two-pass EBU R128 on the final mix.',
  'videoAudioSync.output.container': 'Container',
  'videoAudioSync.output.containerHelp':
    'The video stream is copied; the plan picks the container.',
  'videoAudioSync.output.containerUnknown': 'From the plan',
  'videoAudioSync.output.destinationEach': 'Same folder as the video',
  'videoAudioSync.output.useOriginalFolders': 'Use the video folder',

  'videoAudioSync.action.export': 'Export synced video',
  'videoAudioSync.action.exporting': 'Exporting…',
  'videoAudioSync.action.cancel': 'Cancel',

  'videoAudioSync.helper.needVideo': 'Add a video to start.',
  'videoAudioSync.helper.needSource':
    'Add one audio source to measure the offset.',
  'videoAudioSync.helper.needSections':
    'Add at least one segment to export.',
  'videoAudioSync.helper.needEarCheck':
    'Tick "I checked the sync by ear" to export a low-confidence result.',

  'videoAudioSync.progress.aria': 'Export progress',
  'videoAudioSync.status.waiting': 'Waiting to start…',

  'videoAudioSync.error.start': 'The export could not be started.',
  'videoAudioSync.error.plan': 'The export could not be planned.',
  'videoAudioSync.error.inspect': 'The output files could not be read.',
  'videoAudioSync.error.status': 'The job status is no longer available.',
  'videoAudioSync.error.cancel': 'The job could not be cancelled.',
  'videoAudioSync.error.openFile': 'The file could not be opened.',
  'videoAudioSync.error.openFolder': 'The folder could not be opened.',
  'videoAudioSync.error.probe': 'The video metadata could not be read.',
} as const;
