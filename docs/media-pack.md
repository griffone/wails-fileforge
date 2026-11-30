# Media pack: URL downloads, audio extraction ranges, audio-in-video sync

Three capabilities that share one media toolchain: `yt-dlp` for network sources,
`ffmpeg` for decoding and muxing, and a purpose-built analysis package for
audio alignment.

- **Download Media** (`tool.web.download`) turns links into local MP4 or MP3 files.
- **Extract Audio** (`tool.audio.extract`) gained an optional time range.
- **Audio in Video** (`tool.video.audio_sync`) replaces or rebuilds a video's audio
  track from separately recorded audio, with measured sync confidence.

Everything is local once the media is on disk. The only network access in the
whole pack is the download itself.

## Dependencies

| Component | Required by | Notes |
| --- | --- | --- |
| `yt-dlp` | Download | Installed into the managed Python environment as `yt-dlp[default,deno]` |
| Deno | Download | JavaScript runtime. Without it YouTube returns a reduced format list (often nothing above 360p) in current yt-dlp releases |
| `ffmpeg` / `ffprobe` | All three | Also merges the separate video and audio streams the download produces |

All three are managed from **Settings → Tools & Models**. The downloader is the
only tool that degrades when Deno is missing; the other two keep working.

A system `yt-dlp` on `PATH` is used when the managed one is absent, so an
existing installation keeps working without a reinstall.

## Download Media

1. Paste one or more links and add them to the queue. A playlist URL is expanded
   into its entries, each as its own queue row.
2. The app probes every link (`yt-dlp -J`) and lists the resolutions that link
   really offers, with estimated sizes, plus the available audio bitrates.
3. Each row chooses its own kind and quality:

   | Row kind | Quality choices |
   | --- | --- |
   | MP4 video | Best available, or one entry per real height |
   | MP3 audio | Best VBR, or 320 / 256 / 192 / 128 kbps |

4. Run. Progress is reported per item from yt-dlp's own progress stream, and the
   result card opens or reveals the produced file.

Output names follow `Title [videoId].ext`, sanitised and collision-safe. The
planned path is shown before running and is the exact path the download writes.

### Codec policy

"MP4" means the container, not the codecs. FileForge prefers the compatibility
pair (H.264 video, AAC audio) when the link offers it, falls back to any MP4
stream, and finally to anything available at that height. The row label shows the
codec when it is known, and warns when only VP9/AV1 is available, because those
files play in the app and in modern browsers but not everywhere.

The format selector is always a policy (`bv*[height<=N]…` with fallbacks), never
a hardcoded format id, so it keeps working when a site changes its formats.

### What it does not do

- No cookies, no account login, no DRM. Age-restricted or member-only content
  fails with the site's message.
- Playlists are expanded only when their URL is pasted explicitly; a watch URL
  with a list parameter downloads the single video.
- The tool is intentionally not exposed through MCP. The MCP server works under a
  folder allowlist and a network fetcher does not fit that consent model.

## Extract Audio with a range

Extract Audio accepts an optional `startTime` / `endTime` on the source video.
Leave both empty for the whole file. The range is validated against the probed
duration; an end past the duration is clamped with a plan warning, and a start
past the duration is rejected instead of producing an empty file.

The progress bar counts the range, not the whole file, so a 10-second range from
a two-hour recording finishes at 100 % in seconds.

## Audio in Video

One page, two modes. The video stream is always copied; only audio is rebuilt.

### Sign convention

`offset` is **where the recording's t = 0 sits on the video timeline**:

- The recorder started 2 s **after** the camera → `offset = +2`: the recording is
  placed 2 s into the video and its whole length is kept.
- The recorder started 2 s **before** the camera → `offset = −2`: the first 2 s of
  the recording happen before the video starts and are trimmed away.

Equivalently, `recordingTime = videoTime − offset`.

### Measuring the offset

**Detect** runs the alignment analysis:

1. Both files are decoded once, front to back, to mono 1 kHz. Nothing is seeked
   per window, because a seek inside a long file introduces a systematic
   packet-boundary bias that would show up as a constant offset error.
2. A 100 Hz loudness envelope of both files is cross-correlated over the full lag
   range. This finds the offset even when one recording started minutes before
   the other.
3. Three windows (head, middle, tail) of the decoded signal are correlated with
   phase weighting (GCC-PHAT) around the coarse answer, with sub-sample peak
   interpolation.
4. The reported offset is the middle window's, which halves the worst error when
   the clocks drift. The other windows' deviations are shown as residuals.

The page reports:

| Reading | Meaning |
| --- | --- |
| Confidence ≥ 0.8 | Sharp, consistent peak across windows |
| Confidence 0.5–0.8 | Match found, but verify by ear |
| Confidence < 0.5 | **Could not measure.** The offset is a guess; export asks you to confirm |

The three residual chips (head / middle / tail) are the automated version of the
edit-room check: if they disagree by more than a few milliseconds, a single offset
is not enough. That is what the drift line reports, in ppm (1 ppm ≈ 3.6 ms per
hour). FileForge measures and reports drift; it does not silently stretch audio.

### Sections: the answer to drift

Phone and consumer recorders drift against a camera clock by tens of ppm. Over a
two-hour recording that is enough to leave sync at the end while looking perfect
at the start. No single offset fixes it, and the professional answer is to
re-sync in segments.

Sections mode splits the video timeline into blocks. Each block picks a source, a
source start, its own gain and a fade, and each block can be detected on its own.
Gaps keep the original audio (when kept) or stay silent.

### Preview

Two kinds of preview, both local:

- **Live**: the video plays with the sources synchronized on the fly, re-synced
  whenever an element drifts more than 40 ms. Dragging the offset is audible
  immediately.
- **Rendered 8 s**: the current plan is rendered around the playhead as a short
  640 px file and played back. This is the ground truth of what the export will
  contain, including crossfades and gains.

### Export

- Video stream copied (`-c:v copy`), frame timing passed through, never re-encoded.
- Audio: AAC at the chosen bitrate, 48 kHz stereo, `aresample=async=1:first_pts=0`
  to avoid timestamp seams.
- The audio is padded or trimmed to the exact video duration, so the file never
  ends early.
- 15 ms crossfades at section joints avoid clicks.
- Optional EBU R128 two-pass loudness normalization of the final mix.
- Original audio can be removed, kept, or ducked (default −18 dB).
- Container is `mp4` when the video codec fits there, otherwise `mkv` with a plan
  warning naming the codec.

### Limits

- Up to 100 sections per job.
- Analysis refuses files longer than 6 hours per side (memory), with a clear
  message instead of an out-of-memory crash.
- No lip-sync or face detection: the measurement is waveform based.
- Drift correction (stretching one side to match) is not applied automatically;
  use sections when the drift is measurable.

## CLI examples

```bash
# Download one video at a real height and one audio as MP3, in one run
fileforge-cli run tool tool.web.download \
  --input "https://www.youtube.com/watch?v=ID" \
  --out ./downloads \
  --option 'items=[{"url":"https://www.youtube.com/watch?v=ID","title":"Talk","id":"ID","ext":"mp4","kind":"video","maxHeight":1080}]'

# Extract 2 s to 4 s as MP3
fileforge-cli run tool tool.audio.extract --input talk.mp4 --out ./audio \
  --option format=mp3 --option startTime=2 --option endTime=4

# Replace camera audio with an external recorder, starting 1.5 s into the video
fileforge-cli run tool tool.video.audio_sync --input talk.mp4 --out ./synced \
  --option mode=replace --option sourcePath=recorder.wav --option offsetSeconds=1.5 \
  --option originalAudio=remove --option audioBitrateKbps=192

# Assemble audio by sections
fileforge-cli run tool tool.video.audio_sync --input talk.mp4 --out ./synced \
  --option mode=sections \
  --option 'segments=[{"videoStart":0,"videoEnd":60,"sourcePath":"take1.wav","sourceStart":0,"gainDb":0,"fadeMs":15}]'
```

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| Only low resolutions offered | Deno missing | Settings → Tools & Models → Install / repair |
| `Unsupported URL` | Site not handled by yt-dlp | Update the toolchain; some sites require cookies, which are not supported |
| `HTTP Error 403` from YouTube | Network or IP rejected by the site | Try another network; this is not an app defect |
| Download plays video but no sound | The selected format was video-only and no audio stream matched | Choose another height; the app always requests an audio stream when one exists |
| Detect says "could not measure" | No shared sound between the files | Align manually with the waveform or pick a window with overlapping audio |
