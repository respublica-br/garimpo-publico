package dou

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the INLABS DOU portal.
	DefaultBaseURL = "https://inlabs.in.gov.br"
)

// ZIPURLBuilder constructs the ZIP download URL from a base URL, ISO date
// (YYYY-MM-DD), and normalized DOU section.
type ZIPURLBuilder func(baseURL, date string, section Section) string

// DefaultZIPURL builds a path-based daily ZIP URL: "<baseURL>/<YYYY-MM-DD>-<SECTION>.zip".
func DefaultZIPURL(baseURL, date string, section Section) string {
	return fmt.Sprintf("%s/%s-%s.zip", strings.TrimRight(strings.TrimSpace(baseURL), "/"), date, section)
}

// INLABSQueryURL builds the INLABS query-based download URL:
// "<baseURL>/index.php?p=<YYYY-MM-DD>&dl=<YYYY-MM-DD>-<SECTION>.zip".
func INLABSQueryURL(baseURL, date string, section Section) string {
	return fmt.Sprintf("%s/index.php?p=%s&dl=%s-%s.zip", strings.TrimRight(strings.TrimSpace(baseURL), "/"), date, date, section)
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the INLABS base URL (useful for mirrors and test servers).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithHeaders sets default HTTP headers sent on every request (for example,
// an authenticated INLABS session Cookie header).
func WithHeaders(headers map[string]string) Option {
	return func(c *Client) {
		if len(headers) > 0 {
			c.headers = maps.Clone(headers)
		}
	}
}

// WithZIPURLBuilder overrides how FetchZIP builds the daily ZIP URL from baseURL,
// ISO date, and section.
func WithZIPURLBuilder(builder ZIPURLBuilder) Option {
	return func(c *Client) {
		if builder != nil {
			c.zipURLBuilder = builder
		}
	}
}

// Client downloads and streams daily DOU ZIP archives using an auditable *coleta.Client.
type Client struct {
	httpClient    *coleta.Client
	baseURL       string
	headers       map[string]string
	zipURLBuilder ZIPURLBuilder
}

// NewClient constructs a DOU Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:    httpClient,
		baseURL:       DefaultBaseURL,
		zipURLBuilder: DefaultZIPURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return errors.New("dou: client requires a non-nil *coleta.Client")
	}
	return nil
}

// FetchZIP downloads the daily DOU ZIP archive for opts.Date and opts.Section
// using the underlying *coleta.Client and streams every XML article to fn.
func (c *Client) FetchZIP(ctx context.Context, opts FetchOptions, fn func(Article) error) (*FetchMeta, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, ErrNilCallback
	}

	section, err := ValidateSection(opts.Section)
	if err != nil {
		return nil, err
	}
	isoDate, err := normalizeInputDate(opts.Date)
	if err != nil {
		return nil, err
	}

	builder := c.zipURLBuilder
	if builder == nil {
		builder = DefaultZIPURL
	}
	rawURL := builder(c.baseURL, isoDate, section)
	opts.Date = isoDate
	opts.Section = section
	return c.fetchAndStreamZIP(ctx, rawURL, opts, fn)
}

// FetchZIPURL downloads a DOU ZIP archive from an explicit rawURL using the
// underlying *coleta.Client and streams every XML article to fn.
func (c *Client) FetchZIPURL(ctx context.Context, rawURL string, opts FetchOptions, fn func(Article) error) (*FetchMeta, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, ErrNilCallback
	}
	trimmedURL := strings.TrimSpace(rawURL)
	if trimmedURL == "" {
		return nil, errors.New("dou: URL must not be empty")
	}

	if opts.Section != "" {
		sec, err := ValidateSection(opts.Section)
		if err != nil {
			return nil, err
		}
		opts.Section = sec
	}
	if opts.Date != "" {
		isoDate, err := normalizeInputDate(opts.Date)
		if err != nil {
			return nil, err
		}
		opts.Date = isoDate
	}

	return c.fetchAndStreamZIP(ctx, trimmedURL, opts, fn)
}

func (c *Client) fetchAndStreamZIP(ctx context.Context, rawURL string, opts FetchOptions, fn func(Article) error) (*FetchMeta, error) {
	headers := c.mergedHeaders(opts.Headers)
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: opts.CacheDays,
		Accept:    "application/zip, application/octet-stream, */*",
		Headers:   headers,
	})
	if err != nil {
		return nil, err
	}

	if looksLikeHTML(resp.Body) {
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedHTML, rawURL)
	}

	meta := &FetchMeta{
		Date:      opts.Date,
		Section:   opts.Section,
		SourceURL: rawURL,
		Manifest:  resp.Manifest,
	}

	err = StreamZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), func(a Article) error {
		a.SourceURL = rawURL
		if a.Section == "" && opts.Section != "" {
			a.Section = opts.Section
		}
		if a.PubDate == "" && opts.Date != "" {
			a.PubDate = opts.Date
		}
		meta.ArticleCount++
		return fn(a)
	})
	if err != nil {
		return meta, err
	}

	return meta, nil
}

func (c *Client) mergedHeaders(override map[string]string) map[string]string {
	if len(c.headers) == 0 && len(override) == 0 {
		return nil
	}
	out := make(map[string]string, len(c.headers)+len(override))
	for k, v := range c.headers {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

func normalizeInputDate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: empty date", ErrInvalidDate)
	}
	for _, layout := range []string{"2006-01-02", "02/01/2006", "20060102"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrInvalidDate, raw)
}

var htmlMagicPrefixes = [][]byte{
	[]byte("<!doctype html"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range htmlMagicPrefixes {
		if bytes.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
