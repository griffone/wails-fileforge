# Face anonymisation (images and video)

`tool.image.anonymize` and `tool.video.anonymize` detect faces with a pinned
ONNX model inside the managed Python environment and blur or mosaic them. A
small model is downloaded once with the rest of the toolchain, and every pixel
is computed on this machine. Nothing is uploaded and no identity is computed.

## What this protects and what it does not

Face anonymisation reduces the chance of recognition; it is not a guarantee.
Faces smaller than about 10 px, occluded, turned away or in poor light can be
missed. The output is a new file and the original is untouched.

That sentence is the same in the UI (both pages) and here. "Blurred faces" is
not "anonymous": the result reports how many faces were detected, never that
the output is anonymous. For video, detection samples every N frames, so a face
that appears between samples can be missed; the page states that next to the
verdict. The audio track is copied unchanged, so voices are not anonymised.

## Pinned model

| Field | Value |
| --- | --- |
| Model | YuNet from the OpenCV Zoo, OpenCV 5.x export |
| File | `face_detection_yunet_2026may.onnx` |
| Source | <https://github.com/opencv/opencv_zoo/raw/26cc381e4d2594bb9f47a26eb8fd96c94a13660d/models/face_detection_yunet/face_detection_yunet_2026may.onnx> |
| Revision | commit `26cc381e4d2594bb9f47a26eb8fd96c94a13660d` |
| Size | 229,738 bytes |
| SHA-256 | `ebafce4e3c118d6554634be5c27ab333b4c047a9a8c3faf1d7cf93101c22f0f0` |
| Licence | MIT (model directory, Copyright (c) 2020 Shiqi Yu) |

The artifact is a Git LFS file. Its LFS pointer publishes the same oid and size
shown above, and the bytes downloaded from the commit-pinned URL were hashed
locally to confirm both before they were recorded in
`internal/toolchain/platform.go`. The installer verifies the exact size and
SHA-256 and refuses anything else; the model is not bundled with the
installers.

The 2026may export has a dynamic `[1,3,H,W]` input, so the bridge feeds each
image at its own padded size instead of stretching it to a fixed square. The
model directory is MIT-licensed; the zoo repository root is Apache-2.0 and
does not apply to the weights.

## Detection pipeline

1. The embedded `anonymize_bridge.py` loads the model once per process.
2. Images are resized to fit 1280 px on the longest side (video samples to 640
   px), keeping the aspect ratio. The frame is padded up to a multiple of 32
   with black. It is fed as raw BGR floats in 0-255, NCHW `[1,3,H,W]`, with no
   normalisation, matching the ONNX export.
3. For each stride 8/16/32 the bridge emits anchors above a conservative score
   floor as compact rows: `[stride, row, column, cls, obj, dx, dy, logW, logH]`.
4. Go computes `score = sqrt(clip(cls) * clip(obj))`, drops rows below the
   request threshold, decodes `cx = (column + dx) * stride`,
   `cy = (row + dy) * stride`, `w = exp(logW) * stride`,
   `h = exp(logH) * stride`, scales to the source image and applies
   non-maximum suppression at IoU 0.3.
5. Go expands each box by the configured margin and blurs or mosaics it.

The anchor decode, suppression and pixel work live in Go and are unit-tested
with synthetic rows; the ONNX model is the only Python-specific part.

## Blur and mosaic

Both methods derive their size from the detected face, never from a fixed pixel
radius:

- Blur radius = `round(min(faceWidth, faceHeight) × strength / 200)`, minimum 1.
- Mosaic block = `round(min(faceWidth, faceHeight) × strength / 250)`, minimum 2.

With the default strength 50, a 100 px face gets a 25 px blur radius or a 20 px
mosaic block. Only pixels inside the expanded box are written, so the rest of
the image is byte-identical. `expand` is the fraction of the face size added on
every side (0.15 by default, 0 to 0.5).

## Images

- Options: `method` (`blur` default, `mosaic`), `strength` (1-100, default 50),
  `scoreThreshold` (0.1-0.99, default 0.6), `expand` (0-0.5, default 0.15),
  `format` (keep the source by default; `jpeg`, `png` or `webp` to convert).
- Output: `<stem>_anon.<ext>` next to each input (or in the chosen folder),
  never overwriting an existing file.
- A batch can hold up to 500 images. The bridge runs once for the batch, so the
  model loads once.
- No face detected is a success with `faces: 0`; when the format is kept, the
  output is a byte-for-byte copy of the input.
- Details per item: `faces`, `width`, `height`, `method`.
- Supported inputs: JPG, PNG, WebP, TIFF. Animated GIF and BMP are excluded
  because hiding one frame of an animation would leave the others intact, and
  libvips has no BMP encoder for an altered copy.

## Video

Two passes, both local:

1. **Detect.** ffmpeg decodes the video, selects every `frameStep` frames
   (default 3, 1-10), scales them down and streams raw rgb24 frames to the
   Python bridge. The bridge emits one detection list per sampled frame.
2. **Blur and encode.** ffmpeg decodes every frame at full resolution; Go
   interpolates boxes linearly between samples (matched by IoU, held stable
   when a box has no match), blurs or mosaics the frame and writes it to a
   second ffmpeg process. That encoder uses `libx264`, `-crf 20`, and
   `-c:a copy` with `+faststart`, so the audio stream is preserved.

Output is `<stem>_anon.mp4`. Details: `frames`, `sampledFrames`, `faces`
(the maximum number of faces seen in one sampled frame), `durationSeconds`.

Limits for this version, rejected at plan time with an actionable message:

| Limit | Value |
| --- | --- |
| Duration | 10 minutes |
| Frame rate | 60 fps |
| Resolution | 1920 × 1080, or 1080 × 1920 for portrait video (same pixel budget) |

The output duration and the audio stream are verified after encoding; a
mismatch is a typed error, not a silent success.

## Errors

| Code | Meaning |
| --- | --- |
| `ANONYMIZE_RUNTIME_UNAVAILABLE` | the managed ONNX environment is missing or incomplete |
| `ANONYMIZE_MODEL_UNAVAILABLE` | the pinned model is missing or incomplete |
| `ANONYMIZE_INPUT_UNSUPPORTED` | the input is not an image or video this tool can read |
| `ANONYMIZE_PROCESS_FAILED` | the detection bridge, ffmpeg or the pixel pass failed |
| `ANONYMIZE_CANCELLED` | the job was cancelled; published output is removed |
| `ANONYMIZE_LIMIT_EXCEEDED` | the video is longer, larger or faster than the caps |
| `ANONYMIZE_VERIFY_FAILED` | the output dimensions, duration or audio stream did not match |
| `ANONYMIZE_OUTPUT_ALREADY_EXISTS` | the planned output path already exists |

Cancelling kills the interpreter and the ffmpeg processes and leaves no partial
output. A failed image item does not discard the successful items in the same
batch; the result reports each failure separately.
