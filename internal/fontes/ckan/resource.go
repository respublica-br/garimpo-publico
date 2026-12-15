package ckan

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ResourceShow fetches metadata for a single resource by ID via resource_show.
func (c *Client) ResourceShow(ctx context.Context, id string, opts ...coleta.FetchOptions) (*Resource, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: resource id must not be empty", ErrInvalidParams)
	}

	query := url.Values{"id": {trimmed}}
	var res Resource
	rawURL, manifest, err := c.callAction(ctx, "resource_show", query, firstFetchOption(opts), &res)
	if err != nil {
		return nil, err
	}
	res.SourceURL = rawURL
	res.Manifest = manifest
	return &res, nil
}

// DownloadResource fetches res.URL via the underlying *coleta.Client, preserving
// local SHA-256 caching, conditional revalidation, manifest recording, and retries.
// If an API key is configured, it is sent only when res.URL shares the same origin
// (scheme and host) as the CKAN portal base URL.
func (c *Client) DownloadResource(ctx context.Context, res Resource, opts ...coleta.FetchOptions) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := strings.TrimSpace(res.URL)
	if rawURL == "" {
		return nil, fmt.Errorf("%w: resource %q has an empty URL", ErrInvalidResourceURL, res.ID)
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return nil, fmt.Errorf("%w: %q", ErrInvalidResourceURL, res.URL)
	}

	sameOrigin := c.baseOrigin != nil &&
		strings.EqualFold(parsedURL.Scheme, c.baseOrigin.Scheme) &&
		strings.EqualFold(parsedURL.Host, c.baseOrigin.Host)

	fetchOpts := c.effectiveFetchOptions(firstFetchOption(opts), sameOrigin)
	return c.httpClient.Get(ctx, rawURL, fetchOpts)
}

// OpenResource downloads res through DownloadResource (backed by *coleta.Client
// caching, checksums, manifests, and retries) and returns a stream reader
// alongside its auditable coleta.Manifest. Callers must close the returned ReadCloser.
func (c *Client) OpenResource(ctx context.Context, res Resource, opts ...coleta.FetchOptions) (io.ReadCloser, coleta.Manifest, error) {
	resp, err := c.DownloadResource(ctx, res, opts...)
	if err != nil {
		return nil, coleta.Manifest{}, err
	}
	return io.NopCloser(bytes.NewReader(resp.Body)), resp.Manifest, nil
}
