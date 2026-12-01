package netguard

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/jsonstore"
)

func configureGuard(t *testing.T, capacity int, now func() time.Time) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "privacy.json")
	if err := Configure(Config{
		Path:      path,
		Capacity:  capacity,
		Retention: DefaultRetentionDays * 24 * time.Hour,
		Now:       now,
	}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	t.Cleanup(func() {
		_ = SetOffline(false)
		_ = Configure(Config{})
	})

	return path
}

type fakeRoundTripper struct {
	calls int32
	body  string
}

func (f *fakeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	atomic.AddInt32(&f.calls, 1)

	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Request:    req,
	}, nil
}

func TestOfflineGateBlocksBeforeTheRoundTrip(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)
	if err := SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	base := &fakeRoundTripper{body: "ok"}
	client := NewClient(ClientOptions{Purpose: PurposeUpdate, Timeout: time.Second, Base: base})

	_, err := client.Get("https://example.com/releases?token=secret")
	if err == nil || !IsOffline(err) {
		t.Fatalf("expected an offline error, got %v", err)
	}
	if atomic.LoadInt32(&base.calls) != 0 {
		t.Fatalf("the offline gate must not dial: calls=%d", base.calls)
	}
	if entries := Entries(); len(entries) != 0 {
		t.Fatalf("a blocked request must not be recorded as egress: %#v", entries)
	}
}

func TestAllowedRequestIsRecordedWithHostPurposeAndBytes(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)

	base := &fakeRoundTripper{body: "hello"}
	client := NewClient(ClientOptions{Purpose: PurposeToolDownload, Timeout: time.Second, Base: base})

	response, err := client.Get("https://user:pass@downloads.example.com:8443/tool.tar.gz?token=secret")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if _, readErr := io.ReadAll(response.Body); readErr != nil {
		t.Fatalf("read body: %v", readErr)
	}
	_ = response.Body.Close()

	entries := Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %#v", entries)
	}
	entry := entries[0]
	if entry.Host != "downloads.example.com" || entry.Purpose != PurposeToolDownload {
		t.Fatalf("entry = %#v", entry)
	}
	if entry.Source != SourceGo || entry.Bytes != int64(len("hello")) {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestRingBufferKeepsTheNewestEntries(t *testing.T) {
	configureGuard(t, 3, time.Now)

	for _, host := range []string{"one.example", "two.example", "three.example", "four.example", "five.example"} {
		recordOperation(context.Background(), host, PurposeUpdate, 0, SourceGo)
	}

	entries := Entries()
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want the capacity 3", len(entries))
	}
	if entries[0].Host != "five.example" || entries[1].Host != "four.example" || entries[2].Host != "three.example" {
		t.Fatalf("newest-first order broken: %#v", entries)
	}
}

func TestRetentionDropsEntriesOlderThanNinetyDays(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	current := now
	configureGuard(t, DefaultCapacity, func() time.Time { return current })

	recordOperation(context.Background(), "old.example", PurposeUpdate, 0, SourceGo)
	current = now.Add(91 * 24 * time.Hour)
	recordOperation(context.Background(), "new.example", PurposeUpdate, 0, SourceGo)

	entries := Entries()
	if len(entries) != 1 || entries[0].Host != "new.example" {
		t.Fatalf("old entries must be pruned: %#v", entries)
	}
}

func TestHostFromURLKeepsOnlyTheHost(t *testing.T) {
	host := HostFromURL("https://user:pass@example.com:8443/a/b/c.mp4?token=secret#frag")
	if host != "example.com" {
		t.Fatalf("host = %q", host)
	}
}

func TestLogNeverStoresAURLPathQueryOrCredential(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)

	base := &fakeRoundTripper{body: "ok"}
	client := NewClient(ClientOptions{Purpose: PurposeRemoteImage, Timeout: time.Second, Base: base})
	response, err := client.Get("https://user:pass@images.example.com:8443/private/photo.png?token=secret#frag")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()

	payload, err := json.Marshal(Entries())
	if err != nil {
		t.Fatalf("marshal entries: %v", err)
	}
	serialized := string(payload)
	for _, secret := range []string{"user", "pass", "8443", "/private/photo", "photo.png", "token=secret", "?"} {
		if strings.Contains(serialized, secret) {
			t.Fatalf("log leaked %q: %s", secret, serialized)
		}
	}
	if !strings.Contains(serialized, `"images.example.com"`) {
		t.Fatalf("host missing: %s", serialized)
	}
}

func TestChildProcessIsAttributedNeverMeasured(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)

	receipt := NewReceipt()
	ctx := WithReceipt(context.Background(), receipt)
	RecordChildProcess(ctx, "https://www.youtube.com/watch?v=abc&t=42&list=secret", PurposeWebDownload)

	summary := receipt.Summary()
	if !summary.Used || summary.Operations != 1 || !summary.AttributedOnly {
		t.Fatalf("summary = %#v", summary)
	}

	entries := Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %#v", entries)
	}
	entry := entries[0]
	if entry.Host != "www.youtube.com" || entry.Source != SourceChildProcess || entry.Bytes != 0 {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestMixedReceiptIsNotAttributedOnly(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)

	receipt := NewReceipt()
	ctx := WithReceipt(context.Background(), receipt)
	base := &fakeRoundTripper{body: "ok"}
	client := NewClient(ClientOptions{Purpose: PurposeRemoteImage, Timeout: time.Second, Base: base})
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://images.example.com/a.png", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	RecordChildProcess(ctx, "https://downloads.example.com/x", PurposeWebDownload)

	summary := receipt.Summary()
	if !summary.Used || summary.Operations != 2 || summary.AttributedOnly {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestOfflineModePersistsWithTheLog(t *testing.T) {
	path := configureGuard(t, DefaultCapacity, time.Now)
	if err := SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	recordOperation(context.Background(), "persist.example", PurposeUpdate, 0, SourceGo)

	var state persistedState
	if err := jsonstore.Load(path, &state); err != nil {
		t.Fatalf("load: %v", err)
	}
	if !state.Offline {
		t.Fatal("offline mode was not persisted")
	}
	if len(state.Entries) != 1 || state.Entries[0].Host != "persist.example" {
		t.Fatalf("entries = %#v", state.Entries)
	}

	if err := Configure(Config{Path: path}); err != nil {
		t.Fatalf("reconfigure: %v", err)
	}
	if !Offline() {
		t.Fatal("offline mode was not loaded")
	}
	_ = SetOffline(false)
}

func TestControlDialAllowsLoopbackAndBlocksPublicHosts(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)
	if err := SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	if err := controlDial("tcp", "127.0.0.1:8080", nil); err != nil {
		t.Fatalf("loopback must stay reachable: %v", err)
	}
	err := controlDial("tcp", "93.184.216.34:443", nil)
	if err == nil || !IsOffline(err) {
		t.Fatalf("expected the dialer backstop to block, got %v", err)
	}
}

func TestReceiptDefaultsToNoNetwork(t *testing.T) {
	summary := NewReceipt().Summary()
	if summary.Used || summary.Operations != 0 || summary.AttributedOnly {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestSnapshotDoesNotAliasTheLog(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)
	recordOperation(context.Background(), "example.com", PurposeUpdate, 4, SourceGo)

	state := Snapshot(2)
	if len(state.Entries) != 1 || state.Entries[0].Host != "example.com" || state.QueuedDownloads != 2 {
		t.Fatalf("state = %#v", state)
	}

	entries := Entries()
	entries[0].Host = "tampered.example"
	if fresh := Entries(); fresh[0].Host != "example.com" {
		t.Fatalf("the snapshot leaked the guard slice: %#v", fresh)
	}
}

func TestGetBytesRecordsTheHostAndBytes(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("image"))
	}))
	defer server.Close()

	receipt := NewReceipt()
	ctx := WithReceipt(context.Background(), receipt)
	body, err := GetBytes(ctx, server.URL+"/private/photo.png?token=secret", PurposeRemoteImage, 1024, time.Second)
	if err != nil {
		t.Fatalf("get bytes: %v", err)
	}
	if string(body) != "image" {
		t.Fatalf("body = %q", body)
	}

	entries := Entries()
	if len(entries) != 1 || entries[0].Host != "127.0.0.1" || entries[0].Purpose != PurposeRemoteImage {
		t.Fatalf("entries = %#v", entries)
	}
	if entries[0].Bytes != int64(len("image")) {
		t.Fatalf("bytes = %d", entries[0].Bytes)
	}
	summary := receipt.Summary()
	if !summary.Used || summary.Operations != 1 || summary.AttributedOnly {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestGetBytesOfflineNeverReachesTheServer(t *testing.T) {
	configureGuard(t, DefaultCapacity, time.Now)
	if err := SetOffline(true); err != nil {
		t.Fatalf("set offline: %v", err)
	}

	var called int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&called, 1)
		_, _ = w.Write([]byte("image"))
	}))
	defer server.Close()

	_, err := GetBytes(context.Background(), server.URL+"/photo.png", PurposeRemoteImage, 1024, time.Second)
	if err == nil || !IsOffline(err) {
		t.Fatalf("expected NETWORK_OFFLINE, got %v", err)
	}
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("the offline gate must not reach the server")
	}
}

func TestModelsEntryShapeHasNoURLFields(t *testing.T) {
	entry := models.PrivacyEntry{Host: "example.com", Purpose: PurposeUpdate, Source: SourceGo}
	payload, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, forbidden := range []string{"url", "path", "query", "file"} {
		if strings.Contains(strings.ToLower(string(payload)), forbidden) {
			t.Fatalf("entry exposes %q: %s", forbidden, payload)
		}
	}
}
