package coleta_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestGetCacheHitMissAndFreshness(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprintf(w, "payload-%d", n)
	}))
	t.Cleanup(srv.Close)

	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	cacheDir := t.TempDir()
	client, err := coleta.NewClient(
		coleta.WithCacheDir(cacheDir),
		coleta.WithClock(clock),
		coleta.WithLicense("MIT"),
		coleta.WithFrequency("daily"),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	url := srv.URL + "/data.txt"

	// First fetch -> cache miss, hits server.
	resp1, err := client.Get(ctx, url, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("Get #1: %v", err)
	}
	if string(resp1.Body) != "payload-1" {
		t.Fatalf("got body %q, want payload-1", resp1.Body)
	}
	if resp1.Manifest.CacheReused {
		t.Fatalf("expected CacheReused=false on initial fetch")
	}
	if resp1.Manifest.HTTPStatus != http.StatusOK {
		t.Fatalf("got HTTPStatus=%d, want 200", resp1.Manifest.HTTPStatus)
	}
	if resp1.Manifest.License != "MIT" || resp1.Manifest.Frequency != "daily" {
		t.Fatalf("unexpected provenance: %+v", resp1.Manifest)
	}
	if resp1.Manifest.FetchedAt != "2026-05-10T12:00:00Z" {
		t.Fatalf("unexpected FetchedAt: %q", resp1.Manifest.FetchedAt)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 server hit, got %d", hits.Load())
	}

	// Second fetch within CacheDays -> cache hit, no server hit.
	mu.Lock()
	now = now.Add(24 * time.Hour)
	mu.Unlock()

	resp2, err := client.Get(ctx, url, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("Get #2: %v", err)
	}
	if string(resp2.Body) != "payload-1" {
		t.Fatalf("got body %q, want payload-1", resp2.Body)
	}
	if !resp2.Manifest.CacheReused {
		t.Fatalf("expected CacheReused=true on cache hit")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected still 1 server hit, got %d", hits.Load())
	}

	// WithReviewHistory forces revalidation even within CacheDays.
	reviewClient, err := coleta.NewClient(
		coleta.WithCacheDir(cacheDir),
		coleta.WithClock(clock),
		coleta.WithReviewHistory(true),
	)
	if err != nil {
		t.Fatalf("NewClient(review): %v", err)
	}
	resp3, err := reviewClient.Get(ctx, url, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("Get #3 (review): %v", err)
	}
	if string(resp3.Body) != "payload-2" || hits.Load() != 2 {
		t.Fatalf("expected revalidation to hit server; body=%q hits=%d", resp3.Body, hits.Load())
	}
}

func TestGetCacheCorruption(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/ok.txt": {Body: []byte("original-content")},
	})

	cacheDir := t.TempDir()
	client, err := coleta.NewClient(coleta.WithCacheDir(cacheDir))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	url := srv.URL + "/ok.txt"
	if _, err := client.Get(context.Background(), url, coleta.FetchOptions{CacheDays: 10}); err != nil {
		t.Fatalf("initial Get: %v", err)
	}

	// Corrupt cached body file on disk.
	bodyPath := filepath.Join(cacheDir, sha256Hex([]byte(url)))
	if err := os.WriteFile(bodyPath, []byte("tampered"), 0o644); err != nil {
		t.Fatalf("tamper cache: %v", err)
	}

	_, err = client.Get(context.Background(), url, coleta.FetchOptions{CacheDays: 10})
	if !errors.Is(err, coleta.ErrCacheCorrupted) {
		t.Fatalf("got err=%v, want ErrCacheCorrupted", err)
	}
}

func TestGetOfflineMode(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cached.txt": {Body: []byte("cached-body")},
	})

	cacheDir := t.TempDir()
	onlineClient, err := coleta.NewClient(coleta.WithCacheDir(cacheDir))
	if err != nil {
		t.Fatalf("NewClient(online): %v", err)
	}
	if _, err := onlineClient.Get(context.Background(), srv.URL+"/cached.txt", coleta.FetchOptions{}); err != nil {
		t.Fatalf("online Get: %v", err)
	}

	offlineClient, err := coleta.NewClient(
		coleta.WithCacheDir(cacheDir),
		coleta.WithOffline(true),
	)
	if err != nil {
		t.Fatalf("NewClient(offline): %v", err)
	}

	// Cached URL succeeds offline.
	resp, err := offlineClient.Get(context.Background(), srv.URL+"/cached.txt", coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("offline Get cached: %v", err)
	}
	if string(resp.Body) != "cached-body" || !resp.Manifest.CacheReused {
		t.Fatalf("unexpected offline response: %+v", resp)
	}

	// Uncached URL fails with ErrCacheMissing.
	_, err = offlineClient.Get(context.Background(), srv.URL+"/missing.txt", coleta.FetchOptions{})
	if !errors.Is(err, coleta.ErrCacheMissing) {
		t.Fatalf("got err=%v, want ErrCacheMissing", err)
	}
}

func TestGetConditional304NotModified(t *testing.T) {
	t.Parallel()

	lastMod := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	var seenIfNoneMatch string
	var seenIfModSince string
	var callCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callCount.Add(1)
		if n == 1 {
			w.Header().Set("ETag", `"etag-1"`)
			w.Header().Set("Last-Modified", lastMod.Format(http.TimeFormat))
			_, _ = w.Write([]byte("stable-body"))
			return
		}
		seenIfNoneMatch = r.Header.Get("If-None-Match")
		seenIfModSince = r.Header.Get("If-Modified-Since")
		w.WriteHeader(http.StatusNotModified)
	}))
	t.Cleanup(srv.Close)

	now := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	client, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithClock(clock),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	url := srv.URL + "/resource"
	resp1, err := client.Get(context.Background(), url, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("Get #1: %v", err)
	}
	if resp1.Manifest.FetchedAt != "2026-05-01T08:00:00Z" {
		t.Fatalf("unexpected FetchedAt #1: %q", resp1.Manifest.FetchedAt)
	}

	now = now.Add(2 * time.Hour)
	resp2, err := client.Get(context.Background(), url, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("Get #2 (304): %v", err)
	}
	if seenIfNoneMatch != `"etag-1"` {
		t.Fatalf("If-None-Match=%q, want %q", seenIfNoneMatch, `"etag-1"`)
	}
	if seenIfModSince != lastMod.Format(http.TimeFormat) {
		t.Fatalf("If-Modified-Since=%q, want %q", seenIfModSince, lastMod.Format(http.TimeFormat))
	}
	if string(resp2.Body) != "stable-body" {
		t.Fatalf("got body=%q, want stable-body", resp2.Body)
	}
	if resp2.Manifest.FetchedAt != "2026-05-01T10:00:00Z" {
		t.Fatalf("expected updated FetchedAt on 304, got %q", resp2.Manifest.FetchedAt)
	}
}

func TestGet404CachedAndNeverEmpty(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not here"))
	}))
	t.Cleanup(srv.Close)

	cacheDir := t.TempDir()
	client, err := coleta.NewClient(coleta.WithCacheDir(cacheDir))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	url := srv.URL + "/absent"
	resp, err := client.Get(context.Background(), url, coleta.FetchOptions{CacheDays: 30})
	if resp != nil {
		t.Fatalf("expected nil Response on 404, got %+v", resp)
	}
	if !coleta.IsNotFound(err) {
		t.Fatalf("expected IsNotFound(err)=true, got %v", err)
	}

	// Subsequent fetch within CacheDays reuses cached 404 without hitting server, still returns *HTTPError.
	resp2, err := client.Get(context.Background(), url, coleta.FetchOptions{CacheDays: 30})
	if resp2 != nil {
		t.Fatalf("expected nil Response on cached 404, got %+v", resp2)
	}
	if !coleta.IsNotFound(err) {
		t.Fatalf("expected IsNotFound(err)=true on cached 404, got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 server hit for cached 404, got %d", hits.Load())
	}
}

func TestRetry429RetryAfterAnd503(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		switch n {
		case 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("rate limited"))
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
		default:
			_, _ = w.Write([]byte("recovered"))
		}
	}))
	t.Cleanup(srv.Close)

	client, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(5*time.Millisecond),
		coleta.WithMaxDelay(20*time.Millisecond),
		coleta.WithMaxAttempts(4),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	resp, err := client.Get(context.Background(), srv.URL+"/flaky", coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("Get after retries: %v", err)
	}
	if string(resp.Body) != "recovered" {
		t.Fatalf("got body %q, want recovered", resp.Body)
	}
	if attempts.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts.Load())
	}
}

func TestGetJSONRejectsHTMLAndInvalidJSON(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/ok.json": {
			Body:        []byte(`{"id":42,"name":"TSE"}`),
			ContentType: "application/json",
		},
		"/html-200.json": {
			Body:        []byte("  <!DOCTYPE html><html><body>WAF block</body></html>"),
			ContentType: "text/html",
		},
		"/bad.json": {
			Body:        []byte(`{"id":`),
			ContentType: "application/json",
		},
	})

	client, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	var out struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	m, err := client.GetJSON(context.Background(), srv.URL+"/ok.json", coleta.FetchOptions{}, &out)
	if err != nil {
		t.Fatalf("GetJSON(ok): %v", err)
	}
	if out.ID != 42 || out.Name != "TSE" || m.HTTPStatus != http.StatusOK {
		t.Fatalf("unexpected GetJSON result: out=%+v manifest=%+v", out, m)
	}

	_, err = client.GetJSON(context.Background(), srv.URL+"/html-200.json", coleta.FetchOptions{}, &out)
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("expected ErrUnexpectedHTML, got %v", err)
	}

	_, err = client.GetJSON(context.Background(), srv.URL+"/bad.json", coleta.FetchOptions{}, &out)
	if err == nil || errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("expected JSON unmarshal error, got %v", err)
	}
}

func TestHeadRangeGetAndRangeStream(t *testing.T) {
	t.Parallel()

	payload := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	lastMod := time.Date(2026, 3, 20, 15, 30, 0, 0, time.UTC)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/archive.zip": {
			Body:         payload,
			ContentType:  "application/zip",
			ETag:         `"zip-etag"`,
			LastModified: lastMod,
		},
	})

	client, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(5*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	url := srv.URL + "/archive.zip"

	meta, err := client.Head(ctx, url, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if meta.ContentLength != int64(len(payload)) {
		t.Fatalf("ContentLength=%d, want %d", meta.ContentLength, len(payload))
	}
	if meta.AcceptRanges != "bytes" {
		t.Fatalf("AcceptRanges=%q, want bytes", meta.AcceptRanges)
	}
	if meta.ETag != `"zip-etag"` {
		t.Fatalf("ETag=%q, want %q", meta.ETag, `"zip-etag"`)
	}

	// Head 404 returns *HTTPError.
	_, err = client.Head(ctx, srv.URL+"/missing.zip", coleta.FetchOptions{})
	if !coleta.IsNotFound(err) {
		t.Fatalf("Head 404: got %v, want IsNotFound", err)
	}

	// RangeGet [10, 15] -> "ABCDEF".
	chunk, err := client.RangeGet(ctx, url, 10, 15, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("RangeGet: %v", err)
	}
	if string(chunk) != "ABCDEF" {
		t.Fatalf("RangeGet got %q, want ABCDEF", chunk)
	}

	// RangeStream [2, 5] -> "2345".
	rc, err := client.RangeStream(ctx, url, 2, 5, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("RangeStream: %v", err)
	}
	streamed, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("ReadAll(RangeStream): %v", err)
	}
	if string(streamed) != "2345" {
		t.Fatalf("RangeStream got %q, want 2345", streamed)
	}
}

func TestHistoricalCacheDays(t *testing.T) {
	t.Parallel()

	clock := func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }
	client, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithClock(clock),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if got := client.HistoricalCacheDays(2026); got != 0 {
		t.Fatalf("2026 -> %d, want 0", got)
	}
	if got := client.HistoricalCacheDays(2025); got != 0 {
		t.Fatalf("2025 -> %d, want 0", got)
	}
	if got := client.HistoricalCacheDays(2024); got != 365 {
		t.Fatalf("2024 -> %d, want 365", got)
	}
}

func TestConcurrentGetAndSourcesRace(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/a": {Body: []byte("alpha")},
		"/b": {Body: []byte("beta")},
		"/c": {Body: []byte("gamma")},
	})

	client, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithRateLimit(1000, 100),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	paths := []string{"/a", "/b", "/c"}
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			p := paths[idx%len(paths)]
			if _, err := client.Get(context.Background(), srv.URL+p, coleta.FetchOptions{CacheDays: 1}); err != nil {
				t.Errorf("concurrent Get(%s): %v", p, err)
			}
			_ = client.Sources()
		}(i)
	}
	wg.Wait()

	sources := client.Sources()
	if len(sources) != 3 {
		t.Fatalf("expected 3 recorded sources, got %d", len(sources))
	}
}
