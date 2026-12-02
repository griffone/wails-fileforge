package anonymize

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/execx"
)

// The bridge is embedded and written into the per-run workspace. It only runs
// inference: anchor decode and the pixel work happen in Go.
//
//go:embed anonymize_bridge.py
var bridgeSource []byte

const (
	bridgeFileName = "anonymize_bridge.py"

	// minimumModelBytes rejects an empty or truncated ONNX file before an
	// interpreter starts. The toolchain installer verifies the exact size and
	// SHA-256; the engine keeps a conservative floor.
	minimumModelBytes int64 = 128 << 10

	stderrTailLines  = 60
	stderrTailBytes  = 8 * 1024
	scannerMaxBytes  = 4 * 1024 * 1024
	maxCauseRunes    = 300
	maxCandidatesRow = 6_000

	// Detection maxima. Images keep more detail because a group photo can hold
	// small faces; video samples are scaled down for throughput.
	imageDetectMaxSide = 1280
	videoDetectMaxSide = 640
)

// PythonRunner runs the embedded bridge and streams its stdout lines. The
// engine owns parsing and publication; the runner only executes Python.
//
// Contract: onLine is invoked serially from a single goroutine, never
// concurrently, and RunPython returns only after the process is drained.
type PythonRunner interface {
	RunPython(ctx context.Context, dir, pythonPath string, args []string, env []string, stdin io.Reader, onLine func(string)) error
}

// PythonCommandError keeps the bounded stderr tail next to the process error.
type PythonCommandError struct {
	Err    error
	Stderr string
}

func (e *PythonCommandError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return e.Stderr
	}
	if strings.TrimSpace(e.Stderr) == "" {
		return e.Err.Error()
	}

	return fmt.Sprintf("%v: %s", e.Err, e.Stderr)
}

func (e *PythonCommandError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// ExecPythonRunner runs the real interpreter through execx, so cancellation
// kills the whole process tree.
type ExecPythonRunner struct{}

func (r *ExecPythonRunner) RunPython(ctx context.Context, dir, pythonPath string, args []string, env []string, stdin io.Reader, onLine func(string)) error {
	result, err := execx.Run(ctx, execx.Command{
		Path:            pythonPath,
		Args:            args,
		Dir:             dir,
		Env:             env,
		Stdin:           stdin,
		Stdout:          onLine,
		StderrTailLines: stderrTailLines,
		StderrTailBytes: stderrTailBytes,
		ScanMaxToken:    scannerMaxBytes,
	})
	if err != nil {
		return &PythonCommandError{Err: err, Stderr: result.Stderr}
	}

	return nil
}

// bridgeEvent is one JSON line emitted by anonymize_bridge.py.
type bridgeEvent struct {
	Event        string      `json:"event"`
	Index        int         `json:"index"`
	Total        int         `json:"total"`
	Message      string      `json:"message"`
	SourceWidth  int         `json:"sourceWidth"`
	SourceHeight int         `json:"sourceHeight"`
	ScaleX       float64     `json:"scaleX"`
	ScaleY       float64     `json:"scaleY"`
	Candidates   [][]float64 `json:"candidates"`
}

// parseBridgeEvent decodes one JSON line. Any line that is not a well-formed
// bridge event is ignored, so stray interpreter output never fails a batch.
func parseBridgeEvent(rawLine string) (bridgeEvent, bool) {
	line := strings.TrimSpace(rawLine)
	if line == "" || !strings.HasPrefix(line, "{") {
		return bridgeEvent{}, false
	}

	var event bridgeEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return bridgeEvent{}, false
	}

	return event, true
}

// parseCandidates converts the compact wire shape into typed rows. A malformed
// row is skipped instead of shifting every later candidate.
func parseCandidates(rows [][]float64) []Candidate {
	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		if len(row) != 9 {
			continue
		}
		candidates = append(candidates, Candidate{
			Stride: int(row[0]),
			Row:    int(row[1]),
			Col:    int(row[2]),
			Cls:    row[3],
			Obj:    row[4],
			BX:     row[5],
			BY:     row[6],
			BW:     row[7],
			BH:     row[8],
		})
	}

	return candidates
}

// scoreFloor keeps every anchor that could still pass the requested threshold
// after the Go-side clamp, with headroom. It is deliberately below the user
// threshold so the Go testable decoder owns the real decision.
func scoreFloor(threshold float64) float64 {
	floor := threshold * 0.5
	if floor < 0.02 {
		return 0.02
	}

	return floor
}

// childEnv builds the child environment from os.Environ(), dropping Python's
// ambient import hooks and bounding onnxruntime threads.
func childEnv(pythonPath string) []string {
	isManaged := func(key string) bool {
		switch strings.ToUpper(key) {
		case "PYTHONNOUSERSITE", "OMP_NUM_THREADS", "PATH", "PYTHONPATH", "PYTHONHOME", "PYTHONSTARTUP":
			return true
		default:
			return false
		}
	}

	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		key, _, found := strings.Cut(entry, "=")
		if !found || isManaged(key) {
			continue
		}
		env = append(env, entry)
	}

	pathValue := filepath.Dir(pythonPath)
	if inherited := os.Getenv("PATH"); inherited != "" {
		pathValue += string(os.PathListSeparator) + inherited
	}

	return append(env,
		"PYTHONNOUSERSITE=1",
		"OMP_NUM_THREADS="+strconv.Itoa(threadCount()),
		"PATH="+pathValue,
	)
}

// threadCount keeps onnxruntime from claiming every core of a busy desktop.
func threadCount() int {
	threads := runtime.NumCPU() / 2
	if threads < 1 {
		return 1
	}

	return threads
}

// validatePythonPath checks the managed interpreter before anything starts.
func validatePythonPath(pythonPath string) (string, *Error) {
	trimmed := strings.TrimSpace(pythonPath)
	if trimmed == "" {
		return "", &Error{
			Code:    CodeRuntimeUnavailable,
			Message: "the face detection Python interpreter is not configured",
		}
	}

	resolved := absolutePath(trimmed)
	info, err := os.Stat(resolved)
	if err != nil {
		return "", &Error{
			Code:    CodeRuntimeUnavailable,
			Message: fmt.Sprintf("the face detection Python interpreter was not found: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
			Cause:   err,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &Error{
			Code:    CodeRuntimeUnavailable,
			Message: fmt.Sprintf("the face detection Python interpreter is not a file: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
		}
	}

	return resolved, nil
}

// validateModelPath checks the pinned model before anything starts.
func validateModelPath(modelPath string) (string, *Error) {
	trimmed := strings.TrimSpace(modelPath)
	if trimmed == "" {
		return "", &Error{
			Code:    CodeModelUnavailable,
			Message: "the face detection model is not configured",
		}
	}

	resolved := absolutePath(trimmed)
	info, err := os.Stat(resolved)
	if err != nil {
		return "", &Error{
			Code:    CodeModelUnavailable,
			Message: fmt.Sprintf("the face detection model was not found: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
			Cause:   err,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &Error{
			Code:    CodeModelUnavailable,
			Message: fmt.Sprintf("the face detection model is not a file: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
		}
	}
	if info.Size() < minimumModelBytes {
		return "", &Error{
			Code:    CodeModelUnavailable,
			Message: fmt.Sprintf("the face detection model is incomplete: %s", resolved),
			Details: map[string]any{"modelPath": resolved, "sizeBytes": info.Size()},
		}
	}

	return resolved, nil
}

// cancellationCause reports whether a failed run was cancelled. A nil run error
// is a successful run even when the context was cancelled afterwards.
func cancellationCause(ctx context.Context, runErr error) (error, bool) {
	if runErr == nil {
		return nil, false
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err(), true
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return runErr, true
	}

	return nil, false
}

func newCancelled(cause error) *Error {
	return &Error{
		Code:    CodeCancelled,
		Message: "anonymization was canceled",
		Cause:   cause,
	}
}

// boundMessage keeps a bridge error readable without letting a traceback-sized
// string reach the response.
func boundMessage(message string) string {
	text := strings.TrimSpace(message)
	if text == "" {
		return "unknown face detection error"
	}

	runes := []rune(text)
	if len(runes) <= maxCauseRunes {
		return text
	}

	return string(runes[:maxCauseRunes]) + "..."
}

func absolutePath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}

	return path
}

// pathKey normalizes a path for collision checks; Windows folds case.
func pathKey(path string) string {
	cleaned := filepath.Clean(strings.TrimSpace(path))
	if absolute, err := filepath.Abs(cleaned); err == nil {
		cleaned = absolute
	}
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}

	return cleaned
}
