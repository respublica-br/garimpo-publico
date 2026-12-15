package coleta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	defaultCacheDir    = ".cache/coleta"
	defaultUserAgent   = "respublica-br-coleta/1.0"
	defaultMaxAttempts = 6
	defaultBaseDelay   = 5 * time.Second
	defaultMaxDelay    = 60 * time.Second
	defaultHTTPTimeout = 90 * time.Second
)

// Client is an auditable HTTP client with local SHA-256 caching, conditional
// revalidation, exponential-backoff retries, and token-bucket rate limiting.
type Client struct {
	cacheDir         string
	httpClient       *http.Client
	userAgent        string
	offline          bool
	reuseCache       bool
	reviewHistory    bool
	rateRPS          float64
	rateBurst        int
	limiter          *rate.Limiter
	maxAttempts      int
	baseDelay        time.Duration
	maxDelay         time.Duration
	defaultLicense   string
	defaultFrequency string
	now              func() time.Time

	mu      sync.RWMutex
	sources map[string]Manifest
}

// NewClient constructs a Client with the supplied options and ensures the cache
// directory exists.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		cacheDir:    defaultCacheDir,
		httpClient:  &http.Client{Timeout: defaultHTTPTimeout},
		userAgent:   defaultUserAgent,
		maxAttempts: defaultMaxAttempts,
		baseDelay:   defaultBaseDelay,
		maxDelay:    defaultMaxDelay,
		now:         func() time.Time { return time.Now().UTC() },
		sources:     make(map[string]Manifest),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	if c.cacheDir == "" {
		return nil, errors.New("coleta: cache directory must not be empty")
	}
	if err := os.MkdirAll(c.cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("coleta: create cache dir %q: %w", c.cacheDir, err)
	}
	if c.rateRPS > 0 {
		burst := c.rateBurst
		if burst <= 0 {
			burst = 1
		}
		c.limiter = rate.NewLimiter(rate.Limit(c.rateRPS), burst)
	}
	return c, nil
}

// Get fetches rawURL using the local cache, conditional revalidation, retries,
// and rate limiting. Errors never produce an empty Response.
func (c *Client) Get(ctx context.Context, rawURL string, opts FetchOptions) (*Response, error) {
	bodyPath, metaPath := c.cachePaths(rawURL)

	previous, metaExists, err := readManifest(metaPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCacheCorrupted, rawURL, err)
	}

	bodyExists := fileExists(bodyPath)
	freshCache := false
	if metaExists && opts.CacheDays > 0 && !c.reviewHistory {
		if fetchedAt, parseErr := time.Parse(time.RFC3339, previous.FetchedAt); parseErr == nil {
			cutoff := c.now().UTC().Add(-time.Duration(opts.CacheDays) * 24 * time.Hour)
			freshCache = fetchedAt.After(cutoff)
		}
	}

	if c.offline || ((c.reuseCache || freshCache) && metaExists && bodyExists) {
		if !metaExists || !bodyExists {
			return nil, fmt.Errorf("%w: %s", ErrCacheMissing, rawURL)
		}
		return c.loadCachedResponse(rawURL, bodyPath, previous)
	}

	headers := make(map[string]string, len(opts.Headers)+2)
	for k, v := range opts.Headers {
		headers[k] = v
	}
	if metaExists && bodyExists {
		if previous.ETag != "" {
			headers["If-None-Match"] = previous.ETag
		}
		if previous.LastModified != "" {
			headers["If-Modified-Since"] = previous.LastModified
		}
	}

	license := firstNonEmpty(opts.License, c.defaultLicense)
	frequency := firstNonEmpty(opts.Frequency, c.defaultFrequency)

	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resp, err := c.doRequest(ctx, http.MethodGet, rawURL, opts.Accept, headers)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, err
			}
			if err := c.sleepRetry(ctx, attempt, nil); err != nil {
				return nil, err
			}
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, readErr
			}
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			m := Manifest{
				URL:           rawURL,
				HTTPStatus:    resp.StatusCode,
				FetchedAt:     c.now().UTC().Format(time.RFC3339),
				SHA256:        sha256Hex(body),
				ETag:          resp.Header.Get("ETag"),
				LastModified:  resp.Header.Get("Last-Modified"),
				License:       license,
				Frequency:     frequency,
				CacheReused:   false,
				ContentLength: int64(len(body)),
			}
			if err := writeAtomic(c.cacheDir, bodyPath, body); err != nil {
				return nil, err
			}
			if err := writeManifestAtomic(c.cacheDir, metaPath, m); err != nil {
				return nil, err
			}
			c.RecordSource(m)
			return &Response{Body: body, Manifest: m}, nil
		}

		if resp.StatusCode == http.StatusNotModified && metaExists && bodyExists {
			cachedBody, err := os.ReadFile(bodyPath)
			if err != nil {
				return nil, fmt.Errorf("%w: %s: %v", ErrCacheMissing, rawURL, err)
			}
			if sha256Hex(cachedBody) != previous.SHA256 {
				return nil, fmt.Errorf("%w: %s", ErrCacheCorrupted, rawURL)
			}
			m := previous
			m.FetchedAt = c.now().UTC().Format(time.RFC3339)
			m.CacheReused = false
			if etag := resp.Header.Get("ETag"); etag != "" {
				m.ETag = etag
			}
			if lm := resp.Header.Get("Last-Modified"); lm != "" {
				m.LastModified = lm
			}
			if license != "" {
				m.License = license
			}
			if frequency != "" {
				m.Frequency = frequency
			}
			if err := writeManifestAtomic(c.cacheDir, metaPath, m); err != nil {
				return nil, err
			}
			c.RecordSource(m)
			return &Response{Body: cachedBody, Manifest: m}, nil
		}

		if resp.StatusCode == http.StatusNotFound {
			m := Manifest{
				URL:           rawURL,
				HTTPStatus:    http.StatusNotFound,
				FetchedAt:     c.now().UTC().Format(time.RFC3339),
				SHA256:        sha256Hex(body),
				License:       license,
				Frequency:     frequency,
				CacheReused:   false,
				ContentLength: int64(len(body)),
			}
			if err := writeAtomic(c.cacheDir, bodyPath, body); err != nil {
				return nil, err
			}
			if err := writeManifestAtomic(c.cacheDir, metaPath, m); err != nil {
				return nil, err
			}
			c.RecordSource(m)
			return nil, &HTTPError{
				URL:        rawURL,
				StatusCode: http.StatusNotFound,
				Message:    resp.Status,
				Body:       body,
			}
		}

		if isRetryableStatus(resp.StatusCode) && attempt < c.maxAttempts-1 {
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		return nil, &HTTPError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
			Body:       body,
		}
	}

	return nil, fmt.Errorf("coleta: exhausted retries for %s", rawURL)
}

// GetJSON fetches rawURL with Accept: application/json (when unset), rejects
// HTML-with-200 payloads, and unmarshals the JSON body into dst.
func (c *Client) GetJSON(ctx context.Context, rawURL string, opts FetchOptions, dst any) (Manifest, error) {
	if opts.Accept == "" {
		opts.Accept = "application/json"
	}
	resp, err := c.Get(ctx, rawURL, opts)
	if err != nil {
		return Manifest{}, err
	}
	if looksLikeHTML(resp.Body) {
		return resp.Manifest, fmt.Errorf("%w: %s", ErrUnexpectedHTML, rawURL)
	}
	if err := json.Unmarshal(resp.Body, dst); err != nil {
		return resp.Manifest, fmt.Errorf("coleta: invalid JSON from %s: %w", rawURL, err)
	}
	return resp.Manifest, nil
}

// Head performs an HTTP HEAD request with retries on transient errors and
// returns *HTTPError on 404 or other non-2xx responses.
func (c *Client) Head(ctx context.Context, rawURL string, opts FetchOptions) (*HeadMeta, error) {
	if c.offline {
		return nil, fmt.Errorf("%w: HEAD unavailable in offline mode for %s", ErrCacheMissing, rawURL)
	}

	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resp, err := c.doRequest(ctx, http.MethodHead, rawURL, opts.Accept, opts.Headers)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, err
			}
			if err := c.sleepRetry(ctx, attempt, nil); err != nil {
				return nil, err
			}
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return &HeadMeta{
				URL:           rawURL,
				HTTPStatus:    resp.StatusCode,
				ContentLength: resp.ContentLength,
				AcceptRanges:  resp.Header.Get("Accept-Ranges"),
				ETag:          resp.Header.Get("ETag"),
				LastModified:  resp.Header.Get("Last-Modified"),
				FetchedAt:     c.now().UTC().Format(time.RFC3339),
			}, nil
		}

		if isRetryableStatus(resp.StatusCode) && attempt < c.maxAttempts-1 {
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		return nil, &HTTPError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
		}
	}

	return nil, fmt.Errorf("coleta: exhausted retries for HEAD %s", rawURL)
}

// RangeGet fetches a byte range [start, end] (inclusive) into memory with retries
// on transient errors and mid-stream read failures.
func (c *Client) RangeGet(ctx context.Context, rawURL string, start, end int64, opts FetchOptions) ([]byte, error) {
	rangeHeader, err := formatRangeHeader(start, end)
	if err != nil {
		return nil, err
	}
	if c.offline {
		return nil, fmt.Errorf("%w: range GET unavailable in offline mode for %s", ErrCacheMissing, rawURL)
	}

	headers := cloneHeadersWithRange(opts.Headers, rangeHeader)
	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resp, err := c.doRequest(ctx, http.MethodGet, rawURL, opts.Accept, headers)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, err
			}
			if err := c.sleepRetry(ctx, attempt, nil); err != nil {
				return nil, err
			}
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, readErr
			}
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusOK {
			return body, nil
		}

		if isRetryableStatus(resp.StatusCode) && attempt < c.maxAttempts-1 {
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		return nil, &HTTPError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
			Body:       body,
		}
	}

	return nil, fmt.Errorf("coleta: exhausted retries for range GET %s", rawURL)
}

// RangeStream opens a streaming reader for the byte range [start, end]
// (inclusive) with retries on transient errors. Caller must close the returned
// io.ReadCloser.
func (c *Client) RangeStream(ctx context.Context, rawURL string, start, end int64, opts FetchOptions) (io.ReadCloser, error) {
	rangeHeader, err := formatRangeHeader(start, end)
	if err != nil {
		return nil, err
	}
	if c.offline {
		return nil, fmt.Errorf("%w: range stream unavailable in offline mode for %s", ErrCacheMissing, rawURL)
	}

	headers := cloneHeadersWithRange(opts.Headers, rangeHeader)
	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resp, err := c.doRequest(ctx, http.MethodGet, rawURL, opts.Accept, headers)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return nil, err
			}
			if err := c.sleepRetry(ctx, attempt, nil); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusOK {
			return resp.Body, nil
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if isRetryableStatus(resp.StatusCode) && attempt < c.maxAttempts-1 {
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return nil, err
			}
			continue
		}

		return nil, &HTTPError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
			Body:       body,
		}
	}

	return nil, fmt.Errorf("coleta: exhausted retries for range stream %s", rawURL)
}

// HistoricalCacheDays returns 365 if year is strictly older than the previous
// calendar year relative to the client's clock, or 0 otherwise.
func (c *Client) HistoricalCacheDays(year int) int {
	if year < c.now().UTC().Year()-1 {
		return 365
	}
	return 0
}

// HistoricalCacheDays returns 365 if year < time.Now().UTC().Year()-1, or 0 otherwise.
func HistoricalCacheDays(year int) int {
	if year < time.Now().UTC().Year()-1 {
		return 365
	}
	return 0
}

// RecordSource records a manifest in the client's thread-safe source registry.
func (c *Client) RecordSource(m Manifest) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sources[m.URL] = m
}

// Sources returns a snapshot copy of all recorded source manifests.
func (c *Client) Sources() map[string]Manifest {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return maps.Clone(c.sources)
}

func (c *Client) cachePaths(rawURL string) (bodyPath, metaPath string) {
	sum := sha256.Sum256([]byte(rawURL))
	key := hex.EncodeToString(sum[:])
	bodyPath = filepath.Join(c.cacheDir, key)
	metaPath = bodyPath + ".json"
	return bodyPath, metaPath
}

func (c *Client) loadCachedResponse(rawURL, bodyPath string, previous Manifest) (*Response, error) {
	body, err := os.ReadFile(bodyPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCacheMissing, rawURL, err)
	}
	if sha256Hex(body) != previous.SHA256 {
		return nil, fmt.Errorf("%w: %s", ErrCacheCorrupted, rawURL)
	}
	m := previous
	m.CacheReused = true
	c.RecordSource(m)
	if m.HTTPStatus == http.StatusNotFound {
		return nil, &HTTPError{
			URL:        rawURL,
			StatusCode: http.StatusNotFound,
			Message:    "Not Found (cached)",
			Body:       body,
		}
	}
	return &Response{Body: body, Manifest: m}, nil
}

func (c *Client) doRequest(ctx context.Context, method, rawURL, accept string, headers map[string]string) (*http.Response, error) {
	if c.limiter != nil {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	} else {
		req.Header.Set("Accept", "*/*")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return c.httpClient.Do(req)
}

func (c *Client) sleepRetry(ctx context.Context, attempt int, resp *http.Response) error {
	delay := c.retryDelay(attempt, resp)
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) retryDelay(attempt int, resp *http.Response) time.Duration {
	if resp != nil {
		if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
			if secs, err := strconv.Atoi(ra); err == nil && secs >= 0 {
				d := time.Duration(secs) * time.Second
				if c.maxDelay > 0 && d > c.maxDelay {
					return c.maxDelay
				}
				return d
			}
			if t, err := http.ParseTime(ra); err == nil {
				d := t.UTC().Sub(c.now().UTC())
				if d < 0 {
					return 0
				}
				if c.maxDelay > 0 && d > c.maxDelay {
					return c.maxDelay
				}
				return d
			}
		}
	}

	delay := c.baseDelay
	for i := 0; i < attempt; i++ {
		if c.maxDelay > 0 && delay >= c.maxDelay {
			return c.maxDelay
		}
		delay *= 2
	}
	if c.maxDelay > 0 && delay > c.maxDelay {
		return c.maxDelay
	}
	return delay
}

func isRetryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func formatRangeHeader(start, end int64) (string, error) {
	if start < 0 && end <= 0 {
		return "", fmt.Errorf("coleta: invalid byte range [%d, %d]", start, end)
	}
	if start >= 0 && end >= 0 && end < start {
		return "", fmt.Errorf("coleta: invalid byte range [%d, %d]", start, end)
	}
	if start < 0 {
		return fmt.Sprintf("bytes=-%d", end), nil
	}
	if end < 0 {
		return fmt.Sprintf("bytes=%d-", start), nil
	}
	return fmt.Sprintf("bytes=%d-%d", start, end), nil
}

func cloneHeadersWithRange(src map[string]string, rangeHeader string) map[string]string {
	dst := make(map[string]string, len(src)+1)
	for k, v := range src {
		dst[k] = v
	}
	dst["Range"] = rangeHeader
	return dst
}

func readManifest(metaPath string) (Manifest, bool, error) {
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Manifest{}, false, nil
		}
		return Manifest{}, false, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, true, err
	}
	return m, true, nil
}

func writeManifestAtomic(dir, metaPath string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("coleta: marshal manifest: %w", err)
	}
	return writeAtomic(dir, metaPath, data)
}

func writeAtomic(dir, targetPath string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("coleta: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("coleta: write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("coleta: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return fmt.Errorf("coleta: rename temp file: %w", err)
	}
	cleanup = false
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var htmlPrefixes = [][]byte{
	[]byte("<!doctype"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
	[]byte("<title"),
	[]byte("<script"),
	[]byte("<style"),
	[]byte("<div"),
	[]byte("<span"),
	[]byte("<p>"),
	[]byte("<h1"),
	[]byte("<!--"),
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range htmlPrefixes {
		if bytes.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
