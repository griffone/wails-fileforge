package image

import (
	"context"
	"errors"
	"fmt"

	"fileforge-desktop/internal/anonymize"
)

// This file exposes the two managed ONNX passes the ID photo recipe composes
// (face detection and background replacement) without duplicating the pinned
// pack resolution that the Anonymize and Remove Background tools already own.
// The recipe injects its own seams for tests, so these helpers only ever run in
// production.

// DetectFaceBoxes runs the managed YuNet pass for one image and returns every
// face box in source pixels. It resolves the pinned face pack first, so a
// missing or incomplete pack is reported before Python starts.
func DetectFaceBoxes(ctx context.Context, inputPath string, scoreThreshold float64) (anonymize.FaceDetection, *anonymize.Error) {
	runtime, runtimeErr := resolveImageAnonymizeRuntime()
	if runtimeErr != nil {
		return anonymize.FaceDetection{}, runtimeErr
	}

	return anonymize.DetectFaces(ctx, nil, runtime.PythonPath, runtime.ModelPath, "", inputPath, scoreThreshold)
}

// ReplaceImageBackground replaces the background of one image with the given
// #RRGGBB color and publishes an RGB PNG. It resolves the managed RemBG pack
// first, so a missing or incomplete pack is reported before Python starts.
func ReplaceImageBackground(ctx context.Context, inputPath, outputPath, backgroundColor string) (BackgroundRemoveOutcome, *BackgroundRemoveError) {
	runtime, runtimeErr := resolveBackgroundRemoveRuntime()
	if runtimeErr != nil {
		return BackgroundRemoveOutcome{}, runtimeErr
	}

	outcomes, err := RemoveBackgrounds(
		ctx,
		nil,
		runtime.PythonPath,
		runtime.ModelPath,
		"",
		[]BackgroundRemoveItem{{InputPath: inputPath, OutputPath: outputPath}},
		BackgroundRemoveOptions{Model: runtime.Model, BackgroundColor: backgroundColor},
		nil,
	)
	if err != nil {
		var removeErr *BackgroundRemoveError
		if errors.As(err, &removeErr) {
			return BackgroundRemoveOutcome{}, removeErr
		}

		return BackgroundRemoveOutcome{}, &BackgroundRemoveError{
			Code:    BackgroundRemoveCodeProcessFailed,
			Message: "background replacement failed",
			Cause:   err,
		}
	}
	if len(outcomes) != 1 {
		return BackgroundRemoveOutcome{}, &BackgroundRemoveError{
			Code:    BackgroundRemoveCodeProcessFailed,
			Message: fmt.Sprintf("background replacement published %d outputs, want 1", len(outcomes)),
		}
	}

	return outcomes[0], nil
}
