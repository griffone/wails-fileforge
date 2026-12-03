# Audio chapters

`tool.audio.chapters` splits a long recording into one file per chapter. The
source is never modified: every chapter is written into a collision-safe
`<stem>_chapters/` folder next to the input (or inside the chosen output
folder).

## Modes

| Mode | Boundary source |
| --- | --- |
| `silence` | `ffmpeg -af silencedetect`; each detected pause becomes one cut at its midpoint |
| `fixed` | one boundary every `minutes` minutes |
| `metadata` | the chapter marks already embedded in the file (`ffprobe -show_chapters`) |

Silence mode runs:

```sh
ffmpeg -hide_banner -nostats -nostdin -i input \
  -af silencedetect=noise=-35dB:d=0.8 -f null -
```

`silence_start:` and `silence_end:` are parsed from the log. A silence that runs
to the end of the file has no `silence_end:`; it is closed at the source
duration. Pauses shorter than `minSilence` are ignored by ffmpeg, and results
shorter than `minChapter` are merged into the neighbouring chapter (metadata
marks are never merged, because they are exact).

## Options

| Key | Default | Meaning |
| --- | --- | --- |
| `mode` | `silence` | `silence`, `fixed` or `metadata` |
| `noiseDb` | `-35` | silencedetect threshold in dBFS |
| `minSilence` | `0.8` | shortest pause that counts, in seconds |
| `minChapter` | `30` | shorter results merge into a neighbour |
| `minutes` | `10` | fixed-mode interval |
| `padIndex` | `2` | zero-padded width of `{index}` |
| `naming` | `{name} - {index}` | `{name}` is the source stem; `{index}` is 1-based. `{index:04}` overrides the width. |
| `format` | `keep` | keep the source container, or a supported target format |

## Cut accuracy

Chapters are stream-copied:

```sh
ffmpeg -ss START -to END -i input -map 0:a:0 -map_metadata 0 \
  -map_chapters -1 -c copy -avoid_negative_ts make_zero output
```

`-ss` and `-to` are input options, so `-to` is an absolute source position and
the process seeks without decoding from zero. With stream copy, a cut lands on
the nearest keyframe; for formats with frequent frames (MP3/AAC) the boundary
moves by milliseconds, and for sparse keyframes it can move by a fraction of a
second. The plan says this explicitly. Choosing a different `format` forces a
re-encode and produces frame-accurate cuts; the plan names the encoder and the
strategy changes to `re-encode`.

## Limits and typed errors

- 12 hours per input (`AUDIO_CHAPTERS_DURATION_LIMIT`).
- 500 chapters (`AUDIO_CHAPTERS_COUNT_LIMIT`).
- 10,000 silences (`AUDIO_CHAPTERS_DETECTION_LIMIT`).
- No detected silence is a failure, not an empty success
  (`AUDIO_CHAPTERS_NONE_FOUND`); metadata mode without marks is
  `AUDIO_CHAPTERS_NO_METADATA`.
- Unreadable duration, invalid mode/options/naming and a plan/execution
  mismatch have their own `AUDIO_CHAPTERS_*` codes.

## Verification

Each chapter is probed with ffprobe: it must expose an audio stream and a
positive duration, otherwise the item fails with
`AUDIO_CHAPTERS_VERIFY_FAILED`. The per-input summary records the chapter count
and the difference between the sum of chapter durations and the source duration.
That difference is advisory: stream copy can shift a boundary to a keyframe.
