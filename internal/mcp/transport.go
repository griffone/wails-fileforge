package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// cancelledNotificationMethod is the MCP cancellation notification. It never
// receives a response.
const cancelledNotificationMethod = "notifications/cancelled"

// rpcWriter serializes every stdout write. Progress notifications are emitted
// from the job goroutine while the request goroutine writes the final response,
// so the mutex is what keeps one JSON object per line.
type rpcWriter struct {
	mu     sync.Mutex
	writer *bufio.Writer
}

func newRPCWriter(out interface{ Write([]byte) (int, error) }) *rpcWriter {
	return &rpcWriter{writer: bufio.NewWriter(out)}
}

func (w *rpcWriter) write(payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if _, err := w.writer.Write(encoded); err != nil {
		return err
	}
	if err := w.writer.WriteByte('\n'); err != nil {
		return err
	}

	return w.writer.Flush()
}

func (w *rpcWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()

	_ = w.writer.Flush()
}

type progressNotificationParams struct {
	ProgressToken any     `json:"progressToken"`
	Progress      float64 `json:"progress"`
	Total         float64 `json:"total,omitempty"`
	Message       string  `json:"message,omitempty"`
}

type progressNotification struct {
	JSONRPC string                     `json:"jsonrpc"`
	Method  string                     `json:"method"`
	Params  progressNotificationParams `json:"params"`
}

func (w *rpcWriter) notifyProgress(token any, progress, total float64, message string) error {
	if token == nil {
		return nil
	}

	return w.write(progressNotification{
		JSONRPC: "2.0",
		Method:  "notifications/progress",
		Params: progressNotificationParams{
			ProgressToken: token,
			Progress:      progress,
			Total:         total,
			Message:       message,
		},
	})
}

// inflightRequest is one tools/call running in its own goroutine. The
// cancellation notification only needs to cancel the context; the handler
// cancels the engine job when its wait returns.
type inflightRequest struct {
	key    string
	cancel context.CancelFunc

	mu      sync.Mutex
	running bool
}

func newInflightRequest(key string, cancel context.CancelFunc) *inflightRequest {
	return &inflightRequest{key: key, cancel: cancel, running: true}
}

// cancelNow reports whether this call is the first cancellation for the
// request. Repeated cancellation notifications are ignored like the spec says.
func (r *inflightRequest) cancelNow() bool {
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return false
	}
	r.running = false
	r.mu.Unlock()

	r.cancel()

	return true
}

func (r *inflightRequest) cancelled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return !r.running
}

// inflightRegistry tracks request IDs that are still able to be cancelled.
type inflightRegistry struct {
	mu       sync.Mutex
	requests map[string]*inflightRequest
}

func newInflightRegistry() *inflightRegistry {
	return &inflightRegistry{requests: make(map[string]*inflightRequest)}
}

func (r *inflightRegistry) add(request *inflightRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.requests[request.key] = request
}

func (r *inflightRegistry) remove(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.requests, key)
}

func (r *inflightRegistry) cancel(key string) bool {
	r.mu.Lock()
	request := r.requests[key]
	r.mu.Unlock()

	if request == nil {
		return false
	}

	return request.cancelNow()
}

// requestIDKey is the map key for a JSON-RPC id. The id has already passed
// normalizeID, so the compact raw form is stable for the same client value.
func requestIDKey(id json.RawMessage) string {
	return string(bytes.TrimSpace(id))
}

// toolCallMeta carries the client's progress token and the serialized writer
// for one tools/call. Handlers read the meta from the context so the existing
// handler signature stays unchanged.
type toolCallMeta struct {
	progressToken any
	emit          func(token any, progress, total float64, message string) error

	mu           sync.Mutex
	lastProgress float64
	started      bool
	closed       bool
	pending      sync.WaitGroup
}

type toolCallMetaKey struct{}

func withToolCallMeta(ctx context.Context, meta *toolCallMeta) context.Context {
	if meta == nil {
		return ctx
	}

	return context.WithValue(ctx, toolCallMetaKey{}, meta)
}

func toolCallMetaFromContext(ctx context.Context) *toolCallMeta {
	meta, _ := ctx.Value(toolCallMetaKey{}).(*toolCallMeta)

	return meta
}

// reportProgress emits at most one notification per increase. The MCP spec
// requires every progress value to be greater than the previous one, and the
// engine can replay a coalesced value after a retry.
func (m *toolCallMeta) reportProgress(progress, total float64, message string) {
	if m == nil || m.emit == nil || m.progressToken == nil {
		return
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if !m.started {
		m.started = true
		m.lastProgress = -1
	}
	if progress <= m.lastProgress {
		m.mu.Unlock()
		return
	}
	m.lastProgress = progress
	m.pending.Add(1)
	m.mu.Unlock()

	defer m.pending.Done()

	_ = m.emit(m.progressToken, progress, total, message)
}

// closeProgress stops accepting new notifications and waits for an in-flight
// write, so the final response is always the last line for this request.
func (m *toolCallMeta) closeProgress() {
	if m == nil {
		return
	}

	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()

	m.pending.Wait()
}

// decodeProgressToken accepts the spec's string or integer token. Anything
// else is ignored instead of failing the request.
func decodeProgressToken(meta json.RawMessage) any {
	trimmed := bytes.TrimSpace(meta)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}

	var payload struct {
		ProgressToken json.RawMessage `json:"progressToken"`
	}
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil
	}

	value := bytes.TrimSpace(payload.ProgressToken)
	if len(value) == 0 {
		return nil
	}

	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var token any
	if err := decoder.Decode(&token); err != nil {
		return nil
	}
	switch token.(type) {
	case string, json.Number:
		return token
	default:
		return nil
	}
}

// cancellationParams is the notifications/cancelled payload.
type cancellationParams struct {
	RequestID json.RawMessage `json:"requestId"`
	Reason    string          `json:"reason"`
}

func decodeCancellation(params json.RawMessage) (json.RawMessage, string, error) {
	var payload cancellationParams
	if err := json.Unmarshal(params, &payload); err != nil {
		return nil, "", fmt.Errorf("malformed cancellation: %w", err)
	}

	return payload.RequestID, strings.TrimSpace(payload.Reason), nil
}
