package netguard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"fileforge-desktop/internal/models"
)

// OfflineError is returned before a blocked request can dial or a blocked child
// process can spawn. It names the action and host so the user can tell what the
// toggle stopped.
type OfflineError struct {
	Host    string
	Purpose string
}

func (e *OfflineError) Error() string {
	if e == nil {
		return "offline mode blocked a network request"
	}
	purpose := strings.TrimSpace(e.Purpose)
	if purpose == "" {
		purpose = "connection"
	}
	if host := strings.TrimSpace(e.Host); host != "" {
		return fmt.Sprintf("offline mode blocked %s to %s", purpose, host)
	}

	return fmt.Sprintf("offline mode blocked %s", purpose)
}

// IsOffline reports whether err was produced by the offline gate.
func IsOffline(err error) bool {
	var target *OfflineError

	return errors.As(err, &target)
}

// EnsureOnline returns an OfflineError when Offline mode is on. Call it before
// spawning a network-capable child process; the HTTP transport calls it too.
func EnsureOnline(purpose, host string) error {
	if !Offline() {
		return nil
	}

	return &OfflineError{Host: host, Purpose: purpose}
}

// HostFromURL returns only the host of raw, lowercased, with no scheme, port,
// user info, path, query or fragment. The log can therefore never store a URL.
func HostFromURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}

	return strings.ToLower(parsed.Hostname())
}

// ClientOptions configures a guarded HTTP client.
type ClientOptions struct {
	Purpose string
	Timeout time.Duration
	// Base overrides the transport. Tests use it; production leaves it nil.
	Base http.RoundTripper
}

// NewClient returns an http.Client whose transport is guarded and recorded.
func NewClient(opts ClientOptions) *http.Client {
	base := opts.Base
	if base == nil {
		base = http.DefaultTransport
	}

	return &http.Client{
		Timeout:   opts.Timeout,
		Transport: NewTransport(base, opts.Purpose),
	}
}

// Transport enforces the offline gate before a round trip and records the host,
// purpose and response bytes. Redirects are separate requests and are recorded
// separately.
type Transport struct {
	base    http.RoundTripper
	purpose string
}

// NewTransport wraps base with the guard. A nil base uses http.DefaultTransport.
func NewTransport(base http.RoundTripper, purpose string) *Transport {
	if base == nil {
		base = http.DefaultTransport
	}
	if typed, ok := base.(*http.Transport); ok {
		clone := typed.Clone()
		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
			Control:   controlDial,
		}
		clone.DialContext = dialer.DialContext
		base = clone
	}

	return &Transport{base: base, purpose: normalizePurpose(purpose)}
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := HostFromURL(req.URL.String())
	if err := EnsureOnline(t.purpose, host); err != nil {
		return nil, err
	}

	response, err := t.base.RoundTrip(req)
	if err != nil {
		recordOperation(req.Context(), host, t.purpose, 0, SourceGo)
		return nil, err
	}

	if response.Body == nil {
		recordOperation(req.Context(), host, t.purpose, 0, SourceGo)
		return response, nil
	}
	response.Body = &countingBody{
		ReadCloser: response.Body,
		ctx:        req.Context(),
		host:       host,
		purpose:    t.purpose,
	}

	return response, nil
}

// controlDial is the defense-in-depth backstop: even if a request somehow
// bypasses the RoundTripper gate, Offline mode refuses a non-loopback TCP
// connection at the dialer.
func controlDial(_ string, address string, _ syscall.RawConn) error {
	if !Offline() {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if isLoopbackHost(host) {
		return nil
	}

	return &OfflineError{Host: host}
}

func isLoopbackHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	ip := net.ParseIP(trimmed)

	return ip != nil && ip.IsLoopback()
}

type countingBody struct {
	io.ReadCloser
	ctx     context.Context
	host    string
	purpose string
	bytes   int64
	once    sync.Once
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.bytes += int64(n)
	if errors.Is(err, io.EOF) {
		b.finish()
	}

	return n, err
}

func (b *countingBody) Close() error {
	b.finish()

	return b.ReadCloser.Close()
}

func (b *countingBody) finish() {
	b.once.Do(func() {
		recordOperation(b.ctx, b.host, b.purpose, b.bytes, SourceGo)
	})
}

// RecordChildProcess records a network-capable child process at spawn time. The
// URL itself is never stored, only its host; the byte count stays zero because
// FileForge cannot observe the child's traffic.
func RecordChildProcess(ctx context.Context, rawURL, purpose string) {
	recordOperation(ctx, HostFromURL(rawURL), purpose, 0, SourceChildProcess)
}

func recordOperation(ctx context.Context, host, purpose string, bytes int64, source string) {
	if strings.TrimSpace(host) == "" {
		return
	}

	currentGuard.record(models.PrivacyEntry{
		Host:    host,
		Purpose: purpose,
		Bytes:   bytes,
		Source:  source,
	})

	if receipt := ReceiptFrom(ctx); receipt != nil {
		receipt.record(source == SourceChildProcess)
	}
}

// ErrResponseTooLarge is returned by GetBytes when the body exceeds its limit.
var ErrResponseTooLarge = errors.New("netguard: response is larger than the allowed limit")

// GetBytes fetches rawURL through the guard and returns at most maxBytes. It is
// used for small auxiliary payloads such as a remote image embedded in a
// Markdown document.
func GetBytes(ctx context.Context, rawURL, purpose string, maxBytes int64, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	return GetBytesWithClient(ctx, NewClient(ClientOptions{Purpose: purpose, Timeout: timeout}), rawURL, maxBytes)
}

// GetBytesWithClient is GetBytes with a caller-owned client, so a document with
// many remote images reuses one guarded connection pool.
func GetBytesWithClient(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	if client == nil {
		return nil, errors.New("netguard: GetBytesWithClient needs a client")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("netguard: %s returned status %d", HostFromURL(rawURL), response.StatusCode)
	}

	limit := maxBytes
	if limit <= 0 {
		limit = 20 << 20
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, ErrResponseTooLarge
	}

	return body, nil
}
