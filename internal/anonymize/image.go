package anonymize

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/h2non/bimg"
)

// Supported image inputs. Animated GIF and BMP are deliberately excluded:
// anonymising one frame of an animation would leave the other frames intact,
// and libvips has no BMP encoder to write an altered copy.
var supportedImageExtensions = []string{"jpg", "jpeg", "png", "webp", "tiff", "tif"}

const (
	imageTempDirPattern  = "fileforge-anonymize-*"
	imageTempFilePattern = ".fileforge-anonymize-*.tmp"
	imageInputListName   = "inputs.json"
	imageJPEGQuality     = 92
)

// ImageOptions describes one image anonymisation pass.
type ImageOptions struct {
	Method         string
	Strength       int
	ScoreThreshold float64
	Expand         float64
	// Format is empty to keep the source format, or jpeg, png or webp.
	Format string
}

// ImageItem is one input/output pair. Outputs are planned paths.
type ImageItem struct {
	InputPath  string
	OutputPath string
}

// ImageOutcome reports one published image and how many faces were altered.
type ImageOutcome struct {
	OutputPath string
	Width      int
	Height     int
	Faces      int
	Method     string
}

// FaceDetection is one image's detection result: the source dimensions the
// bridge reported and every face box in source pixels.
type FaceDetection struct {
	Width  int
	Height int
	Faces  []Detection
}

// NormalizeImageOptions validates one image pass. Zero values select the
// documented defaults so a request that omits an option is never ambiguous.
func NormalizeImageOptions(opts ImageOptions) (ImageOptions, *Error) {
	normalized := opts

	method, err := NormalizeMethod(opts.Method)
	if err != nil {
		return ImageOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.method must be blur or mosaic",
			Details: map[string]any{"method": opts.Method},
		}
	}
	normalized.Method = method

	if opts.Strength == 0 {
		normalized.Strength = 50
	}
	if normalized.Strength < 1 || normalized.Strength > 100 {
		return ImageOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.strength must be between 1 and 100",
			Details: map[string]any{"strength": opts.Strength},
		}
	}

	if opts.ScoreThreshold == 0 {
		normalized.ScoreThreshold = 0.6
	}
	if normalized.ScoreThreshold < 0.1 || normalized.ScoreThreshold > 0.99 {
		return ImageOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.scoreThreshold must be between 0.1 and 0.99",
			Details: map[string]any{"scoreThreshold": opts.ScoreThreshold},
		}
	}

	if normalized.Expand < 0 || normalized.Expand > 0.5 {
		return ImageOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.expand must be between 0 and 0.5",
			Details: map[string]any{"expand": opts.Expand},
		}
	}

	format := strings.ToLower(strings.TrimSpace(opts.Format))
	switch format {
	case "", "keep", "jpeg", "png", "webp":
	default:
		return ImageOptions{}, &Error{
			Code:    CodeInvalidOption,
			Message: "options.format must be keep, jpeg, png or webp",
			Details: map[string]any{"format": opts.Format},
		}
	}
	if format == "keep" {
		format = ""
	}
	normalized.Format = format

	return normalized, nil
}

// ValidateImageInput checks that inputPath is an existing regular image with a
// supported extension. It never decodes pixels.
func ValidateImageInput(inputPath string) *Error {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return &Error{Code: CodeInvalidInput, Message: "inputPath is required"}
	}

	info, err := os.Stat(trimmed)
	if err != nil {
		message := fmt.Sprintf("%s cannot be read.", filepath.Base(trimmed))
		if errors.Is(err, os.ErrNotExist) {
			message = fmt.Sprintf("%s was not found.", filepath.Base(trimmed))
		}

		return &Error{
			Code:    CodeInputNotFound,
			Message: message,
			Details: map[string]any{"inputPath": trimmed},
			Cause:   err,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return &Error{
			Code:    CodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a regular image file.", filepath.Base(trimmed)),
			Details: map[string]any{"inputPath": trimmed},
		}
	}

	extension := inputExtension(trimmed)
	if !supportsImageExtension(extension) {
		return &Error{
			Code:    CodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(trimmed), strings.Join(supportedImageExtensions, ", ")),
			Details: map[string]any{"inputPath": trimmed, "extension": extension},
		}
	}

	return nil
}

// imageItemState is what the bridge and the pixel pass reported for one item.
type imageItemState struct {
	detected bool
	scaleX   float64
	scaleY   float64
	width    int
	height   int
	cands    []Candidate
	failure  *ItemFailure
	outcome  ImageOutcome
}

// AnonymizeImages detects faces for the whole batch in one interpreter (the
// model loads once), then blurs or mosaics each image in Go and publishes it
// atomically. A no-face image is a success and is copied unchanged when the
// source format is kept.
func AnonymizeImages(
	ctx context.Context,
	runner PythonRunner,
	pythonPath, modelPath, workingDir string,
	items []ImageItem,
	opts ImageOptions,
	onProgress func(current, total int),
) ([]ImageOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, newCancelled(ctx.Err())
	}
	if runner == nil {
		runner = &ExecPythonRunner{}
	}

	normalized, optionErr := NormalizeImageOptions(opts)
	if optionErr != nil {
		return nil, optionErr
	}

	resolvedPython, pythonErr := validatePythonPath(pythonPath)
	if pythonErr != nil {
		return nil, pythonErr
	}
	resolvedModel, modelErr := validateModelPath(modelPath)
	if modelErr != nil {
		return nil, modelErr
	}
	if len(items) == 0 {
		return nil, &Error{Code: CodeInvalidInput, Message: "at least one input image is required"}
	}
	if preflightErr := preflightImageItems(items, normalized); preflightErr != nil {
		return nil, preflightErr
	}

	states, runErr, setupErr := detectImageItems(ctx, runner, resolvedPython, resolvedModel, workingDir, items, normalized.ScoreThreshold)
	if setupErr != nil {
		return nil, setupErr
	}

	if cancelledBy, cancelled := cancellationCause(ctx, runErr); cancelled {
		return nil, newCancelled(cancelledBy)
	}

	var processCause error
	if runErr != nil {
		processCause = runErr
	}

	published := make([]string, 0, len(items))
	failures := make([]ItemFailure, 0)
	for index := range items {
		if ctxErr := ctx.Err(); ctxErr != nil {
			cleanupErrors := removePublished(published)
			cancelledErr := newCancelled(ctxErr)
			if len(cleanupErrors) > 0 {
				cancelledErr.Details = map[string]any{"cleanupErrors": cleanupErrors}
			}

			return nil, cancelledErr
		}

		state := &states[index]
		if state.failure != nil {
			failures = append(failures, *state.failure)
			continue
		}
		if !state.detected {
			failure := ItemFailure{
				Index:      index,
				InputPath:  items[index].InputPath,
				OutputPath: items[index].OutputPath,
				Code:       CodeProcessFailed,
				Message:    fmt.Sprintf("The face detection engine produced no result for %s.", filepath.Base(items[index].InputPath)),
				Cause:      processCause,
			}
			failures = append(failures, failure)
			state.failure = &failure
			continue
		}

		outcome, itemFailure := anonymizeImageItem(items[index], state, normalized)
		if itemFailure != nil {
			itemFailure.Index = index
			itemFailure.InputPath = items[index].InputPath
			itemFailure.OutputPath = items[index].OutputPath
			failures = append(failures, *itemFailure)
			state.failure = itemFailure
			continue
		}

		state.outcome = *outcome
		published = append(published, outcome.OutputPath)
		if onProgress != nil {
			onProgress(index+1, len(items))
		}
	}

	outcomes := make([]ImageOutcome, 0, len(items))
	for _, state := range states {
		if state.outcome.OutputPath != "" {
			outcomes = append(outcomes, state.outcome)
		}
	}

	if len(failures) > 0 {
		return outcomes, itemFailuresError(failures, len(items))
	}

	return outcomes, nil
}

// detectImageItems runs the face detection bridge once for the whole batch and
// returns one state per input. The interpreter and model paths must already be
// validated by the caller. A workspace or bridge setup failure is returned as a
// typed error; a process failure is returned as runErr so the caller can tell a
// cancellation from a per-item failure.
func detectImageItems(
	ctx context.Context,
	runner PythonRunner,
	pythonPath, modelPath, workingDir string,
	items []ImageItem,
	scoreThreshold float64,
) ([]imageItemState, error, *Error) {
	workspace, err := os.MkdirTemp(strings.TrimSpace(workingDir), imageTempDirPattern)
	if err != nil {
		return nil, nil, &Error{Code: CodeProcessFailed, Message: "could not create the anonymization workspace", Cause: err}
	}
	defer func() {
		_ = os.RemoveAll(workspace)
	}()
	if absolute, absErr := filepath.Abs(workspace); absErr == nil {
		workspace = absolute
	}

	bridgePath := filepath.Join(workspace, bridgeFileName)
	if writeErr := os.WriteFile(bridgePath, bridgeSource, 0o644); writeErr != nil {
		return nil, nil, &Error{Code: CodeProcessFailed, Message: "could not write the anonymization bridge", Cause: writeErr}
	}
	inputListPath := filepath.Join(workspace, imageInputListName)
	inputList, marshalErr := json.Marshal(imageInputPaths(items))
	if marshalErr != nil {
		return nil, nil, &Error{Code: CodeProcessFailed, Message: "could not prepare the image list", Cause: marshalErr}
	}
	if writeErr := os.WriteFile(inputListPath, inputList, 0o644); writeErr != nil {
		return nil, nil, &Error{Code: CodeProcessFailed, Message: "could not write the image list", Cause: writeErr}
	}

	states := make([]imageItemState, len(items))
	onLine := func(rawLine string) {
		event, ok := parseBridgeEvent(rawLine)
		if !ok || event.Index < 0 || event.Index >= len(states) {
			return
		}

		state := &states[event.Index]
		item := items[event.Index]
		switch event.Event {
		case "detections":
			if state.detected || state.failure != nil {
				return
			}
			state.detected = true
			state.scaleX = event.ScaleX
			state.scaleY = event.ScaleY
			state.width = event.SourceWidth
			state.height = event.SourceHeight
			state.cands = parseCandidates(event.Candidates)
		case "error":
			if state.detected || state.failure != nil {
				return
			}
			state.failure = &ItemFailure{
				Index:      event.Index,
				InputPath:  item.InputPath,
				OutputPath: item.OutputPath,
				Code:       CodeProcessFailed,
				Message:    fmt.Sprintf("Could not detect faces in %s.", filepath.Base(item.InputPath)),
				Cause:      errors.New(boundMessage(event.Message)),
			}
		}
	}

	args := []string{
		bridgePath,
		"--model", modelPath,
		"--mode", "images",
		"--input-list", inputListPath,
		"--score-floor", fmt.Sprintf("%.4f", scoreFloor(scoreThreshold)),
		"--detect-max", fmt.Sprintf("%d", imageDetectMaxSide),
		"--threads", fmt.Sprintf("%d", threadCount()),
	}
	runErr := runner.RunPython(ctx, workspace, pythonPath, args, childEnv(pythonPath), nil, onLine)

	return states, runErr, nil
}

// DetectFaces runs the same YuNet bridge AnonymizeImages uses for one image and
// returns every face box in source pixels. It is the detection-only entry point
// for callers that need the geometry without altering pixels.
func DetectFaces(
	ctx context.Context,
	runner PythonRunner,
	pythonPath, modelPath, workingDir, inputPath string,
	scoreThreshold float64,
) (FaceDetection, *Error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return FaceDetection{}, newCancelled(ctx.Err())
	}
	if runner == nil {
		runner = &ExecPythonRunner{}
	}

	inputPath = strings.TrimSpace(inputPath)
	if inputErr := ValidateImageInput(inputPath); inputErr != nil {
		return FaceDetection{}, inputErr
	}

	threshold := scoreThreshold
	if threshold == 0 {
		threshold = 0.6
	}
	if threshold < 0.1 || threshold > 0.99 {
		return FaceDetection{}, &Error{
			Code:    CodeInvalidOption,
			Message: "scoreThreshold must be between 0.1 and 0.99",
			Details: map[string]any{"scoreThreshold": scoreThreshold},
		}
	}

	resolvedPython, pythonErr := validatePythonPath(pythonPath)
	if pythonErr != nil {
		return FaceDetection{}, pythonErr
	}
	resolvedModel, modelErr := validateModelPath(modelPath)
	if modelErr != nil {
		return FaceDetection{}, modelErr
	}

	states, runErr, setupErr := detectImageItems(ctx, runner, resolvedPython, resolvedModel, workingDir, []ImageItem{{InputPath: inputPath}}, threshold)
	if setupErr != nil {
		return FaceDetection{}, setupErr
	}
	if cancelledBy, cancelled := cancellationCause(ctx, runErr); cancelled {
		return FaceDetection{}, newCancelled(cancelledBy)
	}

	state := states[0]
	if state.failure != nil {
		return FaceDetection{}, &Error{
			Code:    state.failure.Code,
			Message: state.failure.Message,
			Details: map[string]any{"inputPath": inputPath},
			Cause:   state.failure.Cause,
		}
	}
	if !state.detected {
		return FaceDetection{}, &Error{
			Code:    CodeProcessFailed,
			Message: fmt.Sprintf("The face detection engine produced no result for %s.", filepath.Base(inputPath)),
			Details: map[string]any{"inputPath": inputPath},
			Cause:   runErr,
		}
	}

	return FaceDetection{
		Width:  state.width,
		Height: state.height,
		Faces: Decode(state.cands, DecodeOptions{
			ScoreThreshold: threshold,
			ScaleX:         state.scaleX,
			ScaleY:         state.scaleY,
		}),
	}, nil
}

// anonymizeImageItem reads one source, applies the redaction and publishes it.
func anonymizeImageItem(item ImageItem, state *imageItemState, opts ImageOptions) (*ImageOutcome, *ItemFailure) {
	payload, err := os.ReadFile(item.InputPath)
	if err != nil {
		return nil, &ItemFailure{
			Code:    CodeInvalidInput,
			Message: fmt.Sprintf("Could not read %s.", filepath.Base(item.InputPath)),
			Cause:   err,
		}
	}

	targetFormat := opts.Format
	if targetFormat == "" {
		targetFormat = sourceImageFormat(item.InputPath)
	}

	detections := Decode(state.cands, DecodeOptions{
		ScoreThreshold: opts.ScoreThreshold,
		ScaleX:         state.scaleX,
		ScaleY:         state.scaleY,
	})

	width := state.width
	height := state.height
	if width <= 0 || height <= 0 {
		if metadata, metaErr := bimg.Metadata(payload); metaErr == nil {
			width = metadata.Size.Width
			height = metadata.Size.Height
		}
	}

	if len(detections) == 0 && (opts.Format == "" || targetFormat == sourceImageFormat(item.InputPath)) {
		if publishErr := publishBytes(payload, item.OutputPath); publishErr != nil {
			return nil, itemFailureFromError(publishErr)
		}

		return &ImageOutcome{
			OutputPath: item.OutputPath,
			Width:      width,
			Height:     height,
			Faces:      0,
			Method:     opts.Method,
		}, nil
	}

	pixels, decodedWidth, decodedHeight, decodeErr := decodeImagePixels(payload)
	if decodeErr != nil {
		return nil, &ItemFailure{
			Code:    CodeInputUnsupported,
			Message: fmt.Sprintf("%s could not be decoded for anonymization.", filepath.Base(item.InputPath)),
			Cause:   decodeErr,
		}
	}
	width = decodedWidth
	height = decodedHeight

	for _, detection := range detections {
		rect := RectFor(detection, opts.Expand, width, height)
		if rect.Empty() {
			continue
		}
		minDim := detection.W
		if detection.H < minDim {
			minDim = detection.H
		}
		ApplyToNRGBA(pixels, rect, minDim, opts.Method, opts.Strength)
	}

	encoded, encodeErr := encodeImagePixels(pixels, targetFormat)
	if encodeErr != nil {
		return nil, &ItemFailure{
			Code:    CodeProcessFailed,
			Message: fmt.Sprintf("Could not encode the anonymized copy of %s.", filepath.Base(item.InputPath)),
			Cause:   encodeErr,
		}
	}

	if outputWidth, outputHeight, sizeErr := imagePixelSize(encoded); sizeErr == nil {
		if outputWidth != width || outputHeight != height {
			return nil, &ItemFailure{
				Code:    CodeVerifyFailed,
				Message: fmt.Sprintf("The anonymized copy of %s changed size.", filepath.Base(item.InputPath)),
				Cause:   fmt.Errorf("output is %dx%d, want %dx%d", outputWidth, outputHeight, width, height),
			}
		}
	}

	if publishErr := publishBytes(encoded, item.OutputPath); publishErr != nil {
		return nil, itemFailureFromError(publishErr)
	}

	return &ImageOutcome{
		OutputPath: item.OutputPath,
		Width:      width,
		Height:     height,
		Faces:      len(detections),
		Method:     opts.Method,
	}, nil
}

// preflightImageItems validates every item before Python starts: destinations
// must be safe to publish and must not overwrite an input.
func preflightImageItems(items []ImageItem, opts ImageOptions) *Error {
	inputKeys := make(map[string]int, len(items))
	for index, item := range items {
		if inputErr := ValidateImageInput(item.InputPath); inputErr != nil {
			inputErr.Details = withDetail(inputErr.Details, "index", index)
			return inputErr
		}
		key := pathKey(item.InputPath)
		if other, duplicate := inputKeys[key]; duplicate {
			return &Error{
				Code:    CodeInvalidInput,
				Message: fmt.Sprintf("input %s is planned twice.", filepath.Base(items[index].InputPath)),
				Details: map[string]any{"index": index, "duplicateIndex": other},
			}
		}
		inputKeys[key] = index
	}

	checkedDirs := make(map[string]struct{}, len(items))
	for index, item := range items {
		outputPath := strings.TrimSpace(item.OutputPath)
		if outputPath == "" {
			return &Error{
				Code:    CodeOutputInvalid,
				Message: "outputPath is required",
				Details: map[string]any{"index": index, "inputPath": item.InputPath},
			}
		}

		expectedCommand := opts.Format
		if expectedCommand == "" {
			expectedCommand = sourceImageFormat(item.InputPath)
		}
		expected := formatExtension(expectedCommand)
		if opts.Format == "" {
			// "Keep" preserves the source extension exactly, including .tif.
			expected = inputExtension(item.InputPath)
		}
		if inputExtension(outputPath) != expected {
			return &Error{
				Code:    CodeOutputInvalid,
				Message: fmt.Sprintf("outputPath must use the .%s extension", expected),
				Details: map[string]any{"index": index, "outputPath": outputPath, "format": expectedCommand},
			}
		}

		key := pathKey(outputPath)
		if inputIndex, collides := inputKeys[key]; collides {
			return &Error{
				Code:    CodeOutputInvalid,
				Message: fmt.Sprintf("output path collides with input %s.", filepath.Base(items[inputIndex].InputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath, "inputIndex": inputIndex},
			}
		}
		if _, statErr := os.Stat(outputPath); statErr == nil {
			return &Error{
				Code:    CodeOutputExists,
				Message: fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath},
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return &Error{
				Code:    CodeOutputInvalid,
				Message: fmt.Sprintf("%s cannot be accessed.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath},
				Cause:   statErr,
			}
		}

		dir := filepath.Dir(outputPath)
		if _, checked := checkedDirs[dir]; checked {
			continue
		}
		checkedDirs[dir] = struct{}{}
		if dirErr := validateOutputDir(dir); dirErr != nil {
			dirErr.Details = withDetail(dirErr.Details, "index", index)
			return dirErr
		}
	}

	return nil
}

// validateOutputDir proves the destination folder exists and is writable.
func validateOutputDir(dir string) *Error {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		trimmed = "."
	}

	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Error{Code: CodeOutputInvalid, Message: fmt.Sprintf("The output folder does not exist: %s", trimmed), Cause: err}
		}

		return &Error{Code: CodeOutputInvalid, Message: fmt.Sprintf("The output folder cannot be used: %s", trimmed), Cause: err}
	}
	if !info.IsDir() {
		return &Error{Code: CodeOutputInvalid, Message: fmt.Sprintf("%s is not a folder.", trimmed)}
	}

	probe, err := os.CreateTemp(trimmed, ".fileforge-anonymize-writecheck-*.tmp")
	if err != nil {
		return &Error{Code: CodeOutputInvalid, Message: fmt.Sprintf("The output folder is not writable: %s", trimmed), Cause: err}
	}
	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)

	return nil
}

// decodeImagePixels returns display-oriented NRGBA pixels. EXIF orientation is
// applied exactly like the bridge applies exif_transpose before detection.
func decodeImagePixels(payload []byte) (*image.NRGBA, int, int, error) {
	oriented := payload
	if metadata, err := bimg.Metadata(payload); err == nil {
		orientation := metadata.Orientation
		if orientation == 0 {
			orientation = metadata.EXIF.Orientation
		}
		if orientation > 1 {
			rotated, rotateErr := bimg.NewImage(payload).AutoRotate()
			if rotateErr != nil {
				return nil, 0, 0, fmt.Errorf("apply EXIF orientation: %w", rotateErr)
			}
			oriented = rotated
		}
	}

	decoded, _, err := image.Decode(bytes.NewReader(oriented))
	if err != nil {
		converted, convertErr := bimg.NewImage(oriented).Convert(bimg.PNG)
		if convertErr != nil {
			return nil, 0, 0, fmt.Errorf("decode image: %w", err)
		}
		decoded, err = png.Decode(bytes.NewReader(converted))
		if err != nil {
			return nil, 0, 0, fmt.Errorf("decode converted image: %w", err)
		}
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(bounds)
	draw.Draw(nrgba, bounds, decoded, bounds.Min, draw.Src)

	return nrgba, bounds.Dx(), bounds.Dy(), nil
}

// encodeImagePixels writes the altered pixels in the requested format.
func encodeImagePixels(pixels *image.NRGBA, format string) ([]byte, error) {
	normalized := strings.ToLower(strings.TrimSpace(format))
	switch normalized {
	case "png":
		var buffer bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := encoder.Encode(&buffer, pixels); err != nil {
			return nil, err
		}

		return buffer.Bytes(), nil
	case "jpeg", "jpg":
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, pixels, &jpeg.Options{Quality: imageJPEGQuality}); err != nil {
			return nil, err
		}

		return buffer.Bytes(), nil
	case "webp", "tiff", "tif":
		var pngBuffer bytes.Buffer
		if err := png.Encode(&pngBuffer, pixels); err != nil {
			return nil, err
		}
		imageType := bimg.WEBP
		if normalized != "webp" {
			imageType = bimg.TIFF
		}

		return bimg.NewImage(pngBuffer.Bytes()).Convert(imageType)
	default:
		return nil, fmt.Errorf("unsupported output format %q", format)
	}
}

// imagePixelSize reads the encoded dimensions without decoding pixels.
func imagePixelSize(payload []byte) (int, int, error) {
	metadata, err := bimg.Metadata(payload)
	if err != nil {
		return 0, 0, err
	}
	if metadata.Size.Width <= 0 || metadata.Size.Height <= 0 {
		return 0, 0, errors.New("the image has no dimensions")
	}

	return metadata.Size.Width, metadata.Size.Height, nil
}

// publishBytes writes payload next to its destination and renames it
// atomically. An existing destination is never overwritten.
func publishBytes(payload []byte, destinationPath string) *Error {
	tempFile, err := os.CreateTemp(filepath.Dir(destinationPath), imageTempFilePattern)
	if err != nil {
		return &Error{
			Code:    CodePublishFailed,
			Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)),
			Cause:   err,
		}
	}
	tempPath := tempFile.Name()
	discard := true
	defer func() {
		if discard {
			_ = os.Remove(tempPath)
		}
	}()

	if _, writeErr := tempFile.Write(payload); writeErr != nil {
		_ = tempFile.Close()
		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: writeErr}
	}
	if chmodErr := tempFile.Chmod(0o644); chmodErr != nil {
		_ = tempFile.Close()
		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: chmodErr}
	}
	if closeErr := tempFile.Close(); closeErr != nil {
		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: closeErr}
	}

	placeholder, placeholderErr := os.OpenFile(destinationPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if placeholderErr != nil {
		if errors.Is(placeholderErr, os.ErrExist) {
			return &Error{Code: CodeOutputExists, Message: fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(destinationPath))}
		}

		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: placeholderErr}
	}
	if closeErr := placeholder.Close(); closeErr != nil {
		_ = os.Remove(destinationPath)
		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: closeErr}
	}

	if renameErr := os.Rename(tempPath, destinationPath); renameErr != nil {
		_ = os.Remove(destinationPath)
		return &Error{Code: CodePublishFailed, Message: fmt.Sprintf("Could not save %s.", filepath.Base(destinationPath)), Cause: renameErr}
	}
	discard = false

	return nil
}

func removePublished(paths []string) []string {
	cleanupErrors := make([]string, 0)
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("%s: %v", path, err))
		}
	}

	return cleanupErrors
}

// itemFailureFromError adapts a publication error to the per-item failure
// shape without losing the code the tool maps to a canonical error.
func itemFailureFromError(err *Error) *ItemFailure {
	if err == nil {
		return nil
	}

	cause := err.Cause
	if cause == nil {
		cause = err
	}

	return &ItemFailure{
		Code:    err.Code,
		Message: err.Message,
		Cause:   cause,
	}
}

func itemFailuresError(failures []ItemFailure, total int) *Error {
	if len(failures) == 1 && total == 1 {
		failure := failures[0]

		return &Error{
			Code:     failure.Code,
			Message:  failure.Message,
			Cause:    failure.Cause,
			Failures: failures,
		}
	}

	return &Error{
		Code:     CodeBatchFailed,
		Message:  fmt.Sprintf("%d of %d images could not be processed.", len(failures), total),
		Failures: failures,
	}
}

func imageInputPaths(items []ImageItem) []string {
	paths := make([]string, 0, len(items))
	for _, item := range items {
		paths = append(paths, absolutePath(strings.TrimSpace(item.InputPath)))
	}

	return paths
}

func supportsImageExtension(extension string) bool {
	for _, supported := range supportedImageExtensions {
		if extension == supported {
			return true
		}
	}

	return false
}

func inputExtension(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(path)), "."))
}

// sourceImageFormat normalizes a file extension to the encoding name the pixel
// pass understands.
func sourceImageFormat(path string) string {
	switch inputExtension(path) {
	case "jpg", "jpeg":
		return "jpeg"
	case "tif":
		return "tiff"
	default:
		return inputExtension(path)
	}
}

// formatExtension maps an encoding name to the extension used in output paths.
func formatExtension(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "jpeg", "jpg":
		return "jpg"
	case "tiff":
		return "tiff"
	default:
		return strings.ToLower(strings.TrimSpace(format))
	}
}

// OutputExtension returns the extension a planned output must use. An empty
// format keeps the source extension exactly; an explicit format maps to its
// canonical extension.
func OutputExtension(format, inputPath string) string {
	if strings.TrimSpace(format) == "" {
		return inputExtension(inputPath)
	}

	return formatExtension(format)
}

func withDetail(details map[string]any, key string, value any) map[string]any {
	cloned := make(map[string]any, len(details)+1)
	for existingKey, existingValue := range details {
		cloned[existingKey] = existingValue
	}
	cloned[key] = value

	return cloned
}
