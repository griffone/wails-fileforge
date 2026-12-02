// Package anonymize detects faces with a pinned ONNX model in the managed
// Python environment and blurs or mosaics them locally.
//
// Detection runs in Python because onnxruntime is only available there; the
// anchor decode, non-maximum suppression and the pixel work run in Go so they
// are unit-testable without a model. Nothing leaves the machine.
package anonymize

import "fmt"

// Stable error codes shared by the image and video tools. The first five are
// the user-facing family; the rest are the same validation and publication
// failures the other managed engines report.
const (
	CodeRuntimeUnavailable = "ANONYMIZE_RUNTIME_UNAVAILABLE"
	CodeModelUnavailable   = "ANONYMIZE_MODEL_UNAVAILABLE"
	CodeInputUnsupported   = "ANONYMIZE_INPUT_UNSUPPORTED"
	CodeProcessFailed      = "ANONYMIZE_PROCESS_FAILED"
	CodeCancelled          = "ANONYMIZE_CANCELLED"

	CodeInvalidInput  = "ANONYMIZE_INPUT_INVALID"
	CodeInputNotFound = "ANONYMIZE_INPUT_NOT_FOUND"
	CodeInvalidOption = "ANONYMIZE_OPTION_INVALID"
	CodeOutputInvalid = "ANONYMIZE_OUTPUT_INVALID"
	CodeOutputExists  = "ANONYMIZE_OUTPUT_ALREADY_EXISTS"
	CodeVerifyFailed  = "ANONYMIZE_VERIFY_FAILED"
	CodePublishFailed = "ANONYMIZE_PUBLISH_FAILED"
	CodeBatchFailed   = "ANONYMIZE_BATCH_FAILED"
	CodeLimitExceeded = "ANONYMIZE_LIMIT_EXCEEDED"
)

// Error is a typed failure with a stable ANONYMIZE_* code. A batch with some
// failed items also carries Failures.
type Error struct {
	Code     string
	Message  string
	Details  map[string]any
	Cause    error
	Failures []ItemFailure
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

// ItemFailure is one per-item failure reported by the bridge, by publication or
// by the pixel pass. Message is user-facing; Cause keeps the raw error.
type ItemFailure struct {
	Index      int
	InputPath  string
	OutputPath string
	Code       string
	Message    string
	Cause      error
}
