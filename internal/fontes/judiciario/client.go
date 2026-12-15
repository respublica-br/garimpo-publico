package judiciario

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the DataJud public API.
	DefaultBaseURL = "https://api-publica.datajud.cnj.jus.br"

	// DefaultPageSize is the default number of hits requested per _search page.
	DefaultPageSize = 100

	// MaxPageSize is the maximum Elasticsearch page size supported per _search call.
	MaxPageSize = 10000

	// DefaultUserAgent is the User-Agent header sent on DataJud requests.
	DefaultUserAgent = "respublica-br-judiciario/0.1"

	// AuthHeader is the HTTP header carrying the DataJud API key.
	AuthHeader = "Authorization"

	// APIKeyPrefix is the Authorization scheme prefix expected by DataJud.
	APIKeyPrefix = "APIKey "

	defaultHTTPTimeout = 90 * time.Second
	defaultMaxAttempts = 4
	defaultBaseDelay   = 1 * time.Second
	defaultMaxDelay    = 30 * time.Second
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the DataJud API base URL (useful for tests or mirrors).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithAPIKey sets the DataJud public API key sent in "Authorization: APIKey <key>".
func WithAPIKey(apiKey string) Option {
	return func(c *Client) {
		trimmed := strings.TrimSpace(apiKey)
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "APIKey"))
		c.apiKey = trimmed
	}
}

// WithHTTPClient sets a custom *http.Client used for DataJud POST _search requests.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.postClient = hc
		}
	}
}

// WithUserAgent sets the User-Agent header sent on DataJud requests.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimSpace(ua); trimmed != "" {
			c.userAgent = trimmed
		}
	}
}

// WithPageSize sets the default page size when SearchParams.Size <= 0.
func WithPageSize(size int) Option {
	return func(c *Client) {
		if size > 0 && size <= MaxPageSize {
			c.pageSize = size
		}
	}
}

// WithMaxAttempts sets the maximum number of attempts for transient HTTP errors.
func WithMaxAttempts(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxAttempts = n
		}
	}
}

// WithBaseDelay sets the initial exponential backoff delay between retries.
func WithBaseDelay(d time.Duration) Option {
	return func(c *Client) {
		if d >= 0 {
			c.baseDelay = d
		}
	}
}

// WithMaxDelay sets the maximum backoff delay between retries.
func WithMaxDelay(d time.Duration) Option {
	return func(c *Client) {
		if d >= 0 {
			c.maxDelay = d
		}
	}
}

// WithFetchOptions sets default coleta.FetchOptions metadata (such as License,
// Frequency, or custom Headers) recorded into generated manifests.
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *Client) {
		c.fetchOptions = cloneFetchOptions(opts)
	}
}

// WithClock overrides the clock used for manifest FetchedAt timestamps.
func WithClock(now func() time.Time) Option {
	return func(c *Client) {
		if now != nil {
			c.now = now
		}
	}
}

// Client accesses the CNJ DataJud public API and records auditable provenance
// manifests into the supplied *coleta.Client.
type Client struct {
	httpClient   *coleta.Client
	postClient   *http.Client
	baseURL      string
	apiKey       string
	userAgent    string
	pageSize     int
	maxAttempts  int
	baseDelay    time.Duration
	maxDelay     time.Duration
	fetchOptions coleta.FetchOptions
	now          func() time.Time
}

// NewClient constructs a DataJud Client backed by httpClient for source manifest recording.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:  httpClient,
		postClient:  &http.Client{Timeout: defaultHTTPTimeout},
		baseURL:     DefaultBaseURL,
		userAgent:   DefaultUserAgent,
		pageSize:    DefaultPageSize,
		maxAttempts: defaultMaxAttempts,
		baseDelay:   defaultBaseDelay,
		maxDelay:    defaultMaxDelay,
		now:         func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// BaseURL returns the configured DataJud base URL without a trailing slash.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// SearchEndpoint builds the DataJud _search URL for the given tribunal alias.
func (c *Client) SearchEndpoint(tribunal string) (string, error) {
	if err := c.ensureReady(); err != nil {
		return "", err
	}
	slug, err := normalizeTribunal(tribunal)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/api_publica_%s/_search", c.baseURL, slug), nil
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return fmt.Errorf("%w: client requires a non-nil *coleta.Client", ErrInvalidConfig)
	}
	if strings.TrimSpace(c.baseURL) == "" {
		return fmt.Errorf("%w: base URL must not be empty", ErrInvalidConfig)
	}
	return nil
}

func (c *Client) ensureAuth() error {
	if strings.TrimSpace(c.apiKey) == "" {
		return ErrMissingAPIKey
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, rawURL string, payload any, dst any) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if err := c.ensureAuth(); err != nil {
		return coleta.Manifest{}, err
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return coleta.Manifest{}, fmt.Errorf("judiciario: marshal search request: %w", err)
	}

	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return coleta.Manifest{}, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(reqBody))
		if err != nil {
			return coleta.Manifest{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set(AuthHeader, APIKeyPrefix+c.apiKey)
		if c.userAgent != "" {
			req.Header.Set("User-Agent", c.userAgent)
		}
		for k, v := range c.fetchOptions.Headers {
			req.Header.Set(k, v)
		}

		resp, err := c.postClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return coleta.Manifest{}, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return coleta.Manifest{}, err
			}
			if err := c.sleepRetry(ctx, attempt, nil); err != nil {
				return coleta.Manifest{}, err
			}
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return coleta.Manifest{}, ctx.Err()
			}
			if attempt == c.maxAttempts-1 {
				return coleta.Manifest{}, readErr
			}
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return coleta.Manifest{}, err
			}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			m := coleta.Manifest{
				URL:           rawURL,
				HTTPStatus:    resp.StatusCode,
				FetchedAt:     c.now().UTC().Format(time.RFC3339),
				SHA256:        sha256Hex(body),
				ETag:          resp.Header.Get("ETag"),
				LastModified:  resp.Header.Get("Last-Modified"),
				License:       c.fetchOptions.License,
				Frequency:     c.fetchOptions.Frequency,
				ContentLength: int64(len(body)),
			}
			c.httpClient.RecordSource(m)

			if looksLikeHTML(body) {
				return m, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
			}
			if dst != nil {
				if err := json.Unmarshal(body, dst); err != nil {
					return m, fmt.Errorf("judiciario: invalid JSON from %s: %w", rawURL, err)
				}
			}
			return m, nil
		}

		if isRetryableStatus(resp.StatusCode) && attempt < c.maxAttempts-1 {
			if err := c.sleepRetry(ctx, attempt, resp); err != nil {
				return coleta.Manifest{}, err
			}
			continue
		}

		return coleta.Manifest{}, &coleta.HTTPError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
			Body:       body,
		}
	}

	return coleta.Manifest{}, fmt.Errorf("judiciario: exhausted retries for %s", rawURL)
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

func cloneFetchOptions(src coleta.FetchOptions) coleta.FetchOptions {
	out := src
	if len(src.Headers) > 0 {
		out.Headers = maps.Clone(src.Headers)
	}
	return out
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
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
