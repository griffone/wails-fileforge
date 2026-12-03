# Audio tags

`tool.audio.tags` reads and edits text metadata. It supports MP3, M4A, FLAC and
Ogg (Vorbis/Opus). The input is never modified.

## Read mode

Read mode runs one ffprobe call per file:

```sh
ffprobe -v error -show_format -show_streams -of json input
```

The fields exposed are title, artist, album, album artist, track, disc, genre,
date/year, comment, composer, and whether cover art exists. Values are written
to `<stem>_tags.json` next to the input (or in the chosen folder) and are also
returned in the job item details. Tags may live on the format (MP3/FLAC/M4A) or
on the audio stream (Ogg/Opus), so both are read; format values win when a
container reports the same key twice.

## Write mode

Write mode copies every stream and replaces only the requested text tags:

```sh
ffmpeg -i input -map 0 -map_metadata 0 -c copy \
  -metadata title="..." -metadata artist="..." output
```

The output is `<stem>_tagged.<ext>`. A file whose current values already match
the request is skipped with `changed:false` and no output file is written.

| Option field | ffmpeg `-metadata` key | Notes |
| --- | --- | --- |
| `title` | `title` | all containers |
| `artist` | `artist` | all containers |
| `album` | `album` | all containers |
| `albumArtist` | `album_artist` | MP3 TPE2, M4A aART, Vorbis ALBUMARTIST |
| `track` | `track` | `/total` suffix is preserved if supplied |
| `disc` | `disc` | M4A maps this to the disk atom |
| `genre` | `genre` | all containers |
| `date` | `date` | `year` is accepted as an alias |
| `comment` | `comment` | all containers |
| `composer` | `composer` | all containers |

ffmpeg maps these canonical keys to the container atoms (ID3 frames, MP4
atoms, Vorbis comments). A field written with a different raw key than the one
ffprobe reports is still verified through this mapping.

Cover art is read and reported, not written in v1. Each container expresses it
differently (attached picture stream, `covr` atom, `METADATA_BLOCK_PICTURE`
comment) and replacing it needs container-specific mapping; `-map 0` preserves
an existing picture on the copy.

## Batch and JSON import

- `fields` applies the same values to every queued file.
- `perFile` maps a file path or base name to its own field object. It is the
  shape produced by exporting read results, and it accepts either
  `{ "file.mp3": { ... } }` or an exported `{ path, tags: { ... } }` sidecar.

The UI's JSON import/export uses `perFile`. `fields` and `perFile` are mutually
exclusive.

## Limits and typed errors

- 1,000 files per job (`AUDIO_TAGS_INPUT_LIMIT`).
- 4,096 characters per value (`AUDIO_TAGS_VALUE_TOO_LONG`).
- Unknown field (`AUDIO_TAGS_FIELD_INVALID`), missing values
  (`AUDIO_TAGS_FIELDS_REQUIRED`), missing import entry
  (`AUDIO_TAGS_IMPORT_MISSING`), unsupported container
  (`AUDIO_TAGS_UNSUPPORTED_CONTAINER`).

## Verification

After writing to a temp file, the engine re-reads it with ffprobe and compares
every requested field. Track and disc values compare by their numeric prefix so
`3` and `3/12` are the same track. A mismatch fails the item with
`AUDIO_TAGS_VERIFY_FAILED` and the temp file is discarded; the destination is
only published after a clean round-trip.
