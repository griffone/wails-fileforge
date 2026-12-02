"""FileForge face detection bridge.

Runs the pinned YuNet ONNX model inside the shared managed ONNX virtual
environment. It performs inference only: the Go engine decodes anchors, applies
non-maximum suppression and blurs or mosaics the pixels, so all of that logic is
unit-testable without a model.

Images mode reads a JSON list of absolute paths. Frames mode reads packed
rgb24 frames from stdin (the Go engine pipes them from ffmpeg). Every stdout
line is one compact JSON event:

    {"event":"detections","index":0,"sourceWidth":2048,"sourceHeight":1150,
     "scaleX":1.0,"scaleY":1.0,
     "candidates":[[32,2,3,0.9,0.9,0.0,0.0,3.2,3.1], ...]}
    {"event":"error","index":1,"message":"..."}

Candidates are anchor rows above a conservative score floor; only the box decode
inputs are sent (stride, row, column, cls, obj, bbox dx/dy/log-width/log-height)
so thousands of anchors stay small on the wire.

Usage:
    python anonymize_bridge.py --model <onnx> --mode images \
        --input-list <json> --score-floor <float> --detect-max <px> \
        [--threads <n>]

    python anonymize_bridge.py --model <onnx> --mode frames \
        --width <px> --height <px> --frame-step <n> \
        --source-width <px> --source-height <px> --score-floor <float> \
        [--threads <n>]

No new Python dependency is introduced: onnxruntime, numpy and Pillow are the
pinned packages of the managed ONNX environment.
"""

import argparse
import json
import sys

STRIDES = (8, 16, 32)
PAD = 32
MAX_ROWS_PER_STRIDE = 6000


def emit(event, **fields):
    payload = {"event": event}
    payload.update(fields)
    print(json.dumps(payload, separators=(",", ":")), flush=True)


def fail(message):
    print(message, file=sys.stderr, flush=True)
    return 2


def load_session(model_path, threads):
    import onnxruntime as ort

    options = ort.SessionOptions()
    if threads > 0:
        options.intra_op_num_threads = threads
    session = ort.InferenceSession(
        model_path,
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    inputs = session.get_inputs()
    if len(inputs) != 1:
        raise RuntimeError("the face model must expose exactly one input")

    return session, inputs[0].name


def detect(session, input_name, rgb, detect_max, score_floor):
    """Returns candidate rows and the scale back to the source image."""
    import numpy as np
    from PIL import Image

    source_height, source_width = rgb.shape[:2]
    longest = max(source_width, source_height)
    scale = 1.0
    if longest > detect_max:
        scale = float(detect_max) / float(longest)

    content_width = max(1, int(round(source_width * scale)))
    content_height = max(1, int(round(source_height * scale)))
    if (content_width, content_height) != (source_width, source_height):
        rgb = np.array(
            Image.fromarray(rgb).resize((content_width, content_height), Image.BILINEAR),
            dtype=np.uint8,
        )

    input_width = (content_width + PAD - 1) // PAD * PAD
    input_height = (content_height + PAD - 1) // PAD * PAD
    canvas = np.zeros((input_height, input_width, 3), dtype=np.uint8)
    canvas[:content_height, :content_width] = rgb

    # YuNet takes raw BGR floats in 0-255, NCHW, no normalisation.
    tensor = np.ascontiguousarray(canvas[:, :, ::-1].transpose(2, 0, 1)[None].astype(np.float32))
    outputs = session.run(None, {input_name: tensor})
    names = [output.name for output in session.get_outputs()]
    data = dict(zip(names, outputs))

    rows = []
    for stride in STRIDES:
        cls = data["cls_%d" % stride][0, :, 0]
        obj = data["obj_%d" % stride][0, :, 0]
        bbox = data["bbox_%d" % stride][0]
        score = np.sqrt(np.clip(cls, 0.0, 1.0) * np.clip(obj, 0.0, 1.0))
        indexes = np.where(score >= score_floor)[0]
        if indexes.size == 0:
            continue
        if indexes.size > MAX_ROWS_PER_STRIDE:
            order = np.argsort(-score[indexes])[:MAX_ROWS_PER_STRIDE]
            indexes = indexes[order]

        columns = input_width // stride
        for index in indexes:
            position = int(index)
            row = position // columns
            column = position % columns
            rows.append(
                [
                    stride,
                    row,
                    column,
                    float(cls[index]),
                    float(obj[index]),
                    float(bbox[index, 0]),
                    float(bbox[index, 1]),
                    float(bbox[index, 2]),
                    float(bbox[index, 3]),
                ]
            )

    scale_x = source_width / float(content_width)
    scale_y = source_height / float(content_height)

    return rows, scale_x, scale_y


def read_image(path):
    import numpy as np
    from PIL import Image, ImageOps

    with Image.open(path) as opened:
        oriented = ImageOps.exif_transpose(opened)
        rgb = np.array(oriented.convert("RGB"), dtype=np.uint8)

    return rgb


def run_images(args, session, input_name):
    with open(args.input_list, "r", encoding="utf-8") as handle:
        paths = json.load(handle)

    total = len(paths)
    for index, path in enumerate(paths):
        try:
            rgb = read_image(path)
            rows, scale_x, scale_y = detect(
                session, input_name, rgb, args.detect_max, args.score_floor
            )
            height, width = rgb.shape[:2]
            emit(
                "detections",
                index=index,
                sourceWidth=width,
                sourceHeight=height,
                scaleX=scale_x,
                scaleY=scale_y,
                candidates=rows,
            )
        except Exception as exc:
            emit("error", index=index, message=str(exc) or exc.__class__.__name__)
        finally:
            emit("progress", index=index, total=total)

    return 0


def read_exact(stream, size):
    chunks = []
    remaining = size
    while remaining > 0:
        chunk = stream.read(remaining)
        if not chunk:
            return None
        chunks.append(chunk)
        remaining -= len(chunk)

    return b"".join(chunks)


def run_frames(args, session, input_name):
    import numpy as np

    frame_size = args.width * args.height * 3
    if frame_size <= 0:
        return fail("invalid frame dimensions")

    index = 0
    while True:
        raw = read_exact(sys.stdin.buffer, frame_size)
        if raw is None:
            break

        if index % args.frame_step == 0:
            rgb = np.frombuffer(raw, dtype=np.uint8).reshape(args.height, args.width, 3)
            rows, scale_x, scale_y = detect(
                session,
                input_name,
                rgb,
                max(args.width, args.height),
                args.score_floor,
            )
            emit(
                "detections",
                index=index,
                sourceWidth=args.source_width,
                sourceHeight=args.source_height,
                scaleX=scale_x * (args.source_width / float(args.width)),
                scaleY=scale_y * (args.source_height / float(args.height)),
                candidates=rows,
            )
        index += 1

    emit("progress", index=index, total=index)
    return 0


def main():
    parser = argparse.ArgumentParser(
        description="Detect faces locally with the managed YuNet ONNX model."
    )
    parser.add_argument("--model", required=True)
    parser.add_argument("--mode", default="images", choices=("images", "frames"))
    parser.add_argument("--input-list", default="")
    parser.add_argument("--width", type=int, default=0)
    parser.add_argument("--height", type=int, default=0)
    parser.add_argument("--frame-step", type=int, default=1)
    parser.add_argument("--source-width", type=int, default=0)
    parser.add_argument("--source-height", type=int, default=0)
    parser.add_argument("--score-floor", type=float, default=0.3)
    parser.add_argument("--detect-max", type=int, default=1280)
    parser.add_argument("--threads", type=int, default=0)
    args = parser.parse_args()

    try:
        import numpy  # noqa: F401 - fail early when the environment is broken
        import PIL  # noqa: F401
        import onnxruntime  # noqa: F401

        session, input_name = load_session(args.model, args.threads)
    except Exception as exc:  # pragma: no cover - reported through stderr
        return fail(str(exc) or exc.__class__.__name__)

    if args.mode == "frames":
        return run_frames(args, session, input_name)

    if not args.input_list:
        return fail("--input-list is required in images mode")

    return run_images(args, session, input_name)


if __name__ == "__main__":
    sys.exit(main())
