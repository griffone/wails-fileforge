# Duplicates, similarity and storage scans

The Library page (`/duplicates`) answers four different questions about a set
of folders. Every mode is read-only: the scanner opens files, reports what it
found and never deletes, moves, renames or writes anything. That is the whole
product boundary; there is no cleanup action hidden behind a confirmation.

| Mode | Question | Work |
| --- | --- | --- |
| Exact duplicates | Which files are byte-identical? | SHA-256 over size-colliding candidates |
| Similar images | Which pictures look the same after a resize or recompression? | 64-bit dHash + Hamming distance |
| Similar videos | Which videos contain the same sampled frames? | 8 frames per video, 64-bit dHash each |
| Big files | Where is the space going? | size walk + top N + per-folder rollup |
| Broken files | Which files fail to decode? | image, PDF and media probes with typed reasons |

Exact mode is the original scanner and is unchanged. It still buckets by byte
size before hashing, so a file with a unique size is never read.

## Perceptual hash (dHash)

A dHash is 64 bits computed from a 9×8 grayscale thumbnail:

1. Decode and scale the image through bimg/libvips (the same engine as every
   image tool), so HEIC and AVIF work without a second decoder.
2. Read the 9×8 grid as luminance.
3. For each row and each of the 8 horizontal neighbours, set a bit when the
   left pixel is brighter than the right one.

Two hashes are compared with the Hamming distance: the number of differing
bits, from 0 (identical structure) to 64. A pair is grouped when the distance is
at or below `maxDistance`.

`maxDistance` defaults to **5**, accepts **0–16** and is enforced by the plan
and the scanner. Zero only groups identical hashes. Raising the threshold finds
more candidates and more false positives; the UI says so next to the slider and
the plan repeats it above 5.

### Grouping

Pairs under the threshold are unioned with a disjoint-set structure. Each group
reports:

- the representative: the largest member, which is the copy worth keeping;
- every member with its distance to the representative;
- the total wasted bytes: the sum of all member sizes minus the
  representative's size.

Members are ordered by distance and then path. Groups are ordered by member
count (descending) and then representative path. The same inputs produce the
same report regardless of worker count; the tests compare two serialized runs.

### Videos

A video has no single frame, so similar-videos mode samples eight timestamps
across the container duration (`(i + 0.5) × duration / 8`), hashes each 9×8
frame and scores a pair by the **best** frame pair (the lowest Hamming
distance). The matched timestamps are reported for every non-representative
member. A trimmed or re-encoded copy therefore matches: the sampled frames
still contain the same picture.

Frame extraction is one `ffmpeg` pass per video writing raw 9×8 grayscale
frames, so no temporary images are created. `ffprobe` reads the duration. If
either binary is missing, the mode warns and reports no groups instead of
calling every video broken.

## Caps

| Cap | Value | Why |
| --- | --- | --- |
| Files walked per scan | 500,000 (exact mode keeps 20,000) | memory and predictable runtime |
| Similar-image candidates | 5,000 per run | O(n²): 12,497,500 pair comparisons |
| Similar-video candidates | 500 per run | O(n²) over 8×8 frame pairs |
| Hashing budget | 20 GiB of source bytes | bound the reads; for videos the container size is the proxy |
| Image probe read | 256 MiB per image | larger files get `image_too_large`, not "corrupt" |
| Big-file rows | 100 by default, 10,000 maximum | report size, not a full listing |

The plan (`PreviewScan`) shows the effective caps and the worst-case comparison
count before a scan starts. Caps that stop a walk are reported as warnings, so a
partial report never pretends to be complete.

## Storage probes

`bigFiles` reads sizes only. It reports the top N files by size and a rollup per
immediate folder over every scanned file (count and bytes). Empty files are
included in the walk and the rollup.

`brokenFiles` chooses a probe from the extension:

| Kind | Probe | Failure reasons |
| --- | --- | --- |
| Image | strict decode for PNG/JPEG/GIF, then bimg for every format | `image_decode_failed`, `image_too_large`, `empty_file`, `unreadable` |
| PDF | `pdfcpu validate` | `pdf_invalid`, `pdf_encrypted` |
| Video/audio | `ffprobe` stream probe | `media_probe_failed`, `media_no_stream`, `probe_timeout` |
| Anything else | not probed | — |

Every failure carries a reason code and a bounded message with the underlying
error. The scanner never reports a bare "corrupt" and never guesses a cause.
An encrypted PDF is a reason, not a broken file: the scanner cannot validate it
without the password, and it says so. When ffprobe is unavailable, media files
are skipped with a scan warning rather than reported as broken.

## What this does not do

- It does not delete, move or clean anything. Exact duplicates have no cleanup
  action either; the organize automation is a separate, previewed feature.
- dHash is not a content digest. Flat images (a solid colour, a smooth gradient)
  collapse to similar hashes; the distance is always shown so a group can be
  judged, and the threshold can be lowered to 0.
- Similarity is not semantic. Two different photos of the same scene may be
  far apart, and two unrelated flat graphics may be close.
- A successful decode probe proves the file decodes today, not that every pixel
  is correct. PDF validation checks structure, not visual fidelity.
- The hashing budget counts source bytes. A video's container size is a proxy
  for decode work, not the bytes ffmpeg actually read.

## Verification

`internal/duplicates` tests cover:

- a resized/recompressed image and its original group while an unrelated
  gradient does not;
- a known pair merging at its measured distance and separating one bit below;
- a trimmed, re-encoded video matching its source (`ffmpeg` generated fixture,
  skipped in `-short` and when the media pack is absent);
- a truncated PNG and an invalid PDF reporting typed reasons;
- filesystem snapshots before and after each mode proving no file was created,
  moved or deleted;
- byte-identical serialized reports across two runs with different worker
  counts.
