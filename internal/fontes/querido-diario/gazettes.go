package queridodiario

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type gazettesAPIResponse struct {
	TotalGazettes int       `json:"total_gazettes"`
	Total         int       `json:"total"`
	Gazettes      []Gazette `json:"gazettes"`
}

func (r gazettesAPIResponse) totalCount() int {
	if r.TotalGazettes > 0 {
		return r.TotalGazettes
	}
	return r.Total
}

type commonSearchFields struct {
	TerritoryIDs     []string
	PublishedSince   string
	PublishedUntil   string
	ScrapedSince     string
	ScrapedUntil     string
	QueryString      string
	ExcerptSize      int
	NumberOfExcerpts int
	PreTags          []string
	PostTags         []string
	SortBy           SortOrder
	Offset           int
	Size             int
	MaxPages         int
}

func (c *Client) buildSearchQueryValues(f commonSearchFields) (url.Values, int, error) {
	if f.Offset < 0 {
		return nil, 0, fmt.Errorf("%w: offset must be >= 0, got %d", ErrInvalidParams, f.Offset)
	}
	if f.Size < 0 {
		return nil, 0, fmt.Errorf("%w: size must be >= 0, got %d", ErrInvalidParams, f.Size)
	}
	if f.MaxPages < 0 {
		return nil, 0, fmt.Errorf("%w: max_pages must be >= 0, got %d", ErrInvalidParams, f.MaxPages)
	}
	if f.ExcerptSize < 0 {
		return nil, 0, fmt.Errorf("%w: excerpt_size must be >= 0, got %d", ErrInvalidParams, f.ExcerptSize)
	}
	if f.NumberOfExcerpts < 0 {
		return nil, 0, fmt.Errorf("%w: number_of_excerpts must be >= 0, got %d", ErrInvalidParams, f.NumberOfExcerpts)
	}

	territoryIDs, err := validateTerritoryIDs(f.TerritoryIDs)
	if err != nil {
		return nil, 0, err
	}
	pubSince, pubUntil, err := validateDateRange(f.PublishedSince, f.PublishedUntil, "published")
	if err != nil {
		return nil, 0, err
	}
	scrSince, scrUntil, err := validateDateTimeRange(f.ScrapedSince, f.ScrapedUntil, "scraped")
	if err != nil {
		return nil, 0, err
	}
	sortBy, err := validateSortOrder(f.SortBy)
	if err != nil {
		return nil, 0, err
	}

	q := url.Values{}
	for _, id := range territoryIDs {
		q.Add("territory_ids", id)
	}
	if pubSince != "" {
		q.Set("published_since", pubSince)
	}
	if pubUntil != "" {
		q.Set("published_until", pubUntil)
	}
	if scrSince != "" {
		q.Set("scraped_since", scrSince)
	}
	if scrUntil != "" {
		q.Set("scraped_until", scrUntil)
	}
	if qs := strings.TrimSpace(f.QueryString); qs != "" {
		q.Set("querystring", qs)
	}
	if f.ExcerptSize > 0 {
		q.Set("excerpt_size", strconv.Itoa(f.ExcerptSize))
	}
	if f.NumberOfExcerpts > 0 {
		q.Set("number_of_excerpts", strconv.Itoa(f.NumberOfExcerpts))
	}
	for _, tag := range f.PreTags {
		if tag != "" {
			q.Add("pre_tags", tag)
		}
	}
	for _, tag := range f.PostTags {
		if tag != "" {
			q.Add("post_tags", tag)
		}
	}
	if sortBy != "" {
		q.Set("sort_by", string(sortBy))
	}

	pageSize := c.effectivePageSize(f.Size)
	return q, pageSize, nil
}

func (q GazettesQuery) commonFields() commonSearchFields {
	return commonSearchFields{
		TerritoryIDs:     q.TerritoryIDs,
		PublishedSince:   q.PublishedSince,
		PublishedUntil:   q.PublishedUntil,
		ScrapedSince:     q.ScrapedSince,
		ScrapedUntil:     q.ScrapedUntil,
		QueryString:      q.QueryString,
		ExcerptSize:      q.ExcerptSize,
		NumberOfExcerpts: q.NumberOfExcerpts,
		PreTags:          q.PreTags,
		PostTags:         q.PostTags,
		SortBy:           q.SortBy,
		Offset:           q.Offset,
		Size:             q.Size,
		MaxPages:         q.MaxPages,
	}
}

func (c *Client) gazetteFetcher(baseParams url.Values, cacheDays int) offsetPageFetcher[Gazette] {
	return func(ctx context.Context, offset, size int) (int, []Gazette, string, coleta.Manifest, error) {
		params := cloneURLValues(baseParams)
		params.Set("offset", strconv.Itoa(offset))
		params.Set("size", strconv.Itoa(size))

		pageURL := c.buildURL("/gazettes", params)
		var payload gazettesAPIResponse
		manifest, err := c.getJSON(ctx, pageURL, cacheDays, &payload)
		if err != nil {
			return 0, nil, pageURL, manifest, err
		}
		return payload.totalCount(), payload.Gazettes, pageURL, manifest, nil
	}
}

// Gazettes queries /gazettes with automatic offset pagination starting at
// query.Offset until all matching gazettes are retrieved or query.MaxPages is reached.
func (c *Client) Gazettes(ctx context.Context, query GazettesQuery) (*GazettesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	baseParams, pageSize, err := c.buildSearchQueryValues(query.commonFields())
	if err != nil {
		return nil, err
	}

	var items []Gazette
	total, sourceURLs, manifests, err := paginateOffset(
		ctx,
		query.Offset,
		pageSize,
		query.MaxPages,
		c.gazetteFetcher(baseParams, query.CacheDays),
		func(pageURL string, g Gazette) error {
			g.SourceURL = pageURL
			items = append(items, g)
			return nil
		},
	)

	res := &GazettesResult{
		TotalGazettes: total,
		Gazettes:      items,
		SourceURLs:    sourceURLs,
		Manifests:     manifests,
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

// GazettesPage fetches a single page from /gazettes at query.Offset with query.Size.
func (c *Client) GazettesPage(ctx context.Context, query GazettesQuery) (*GazettesResult, error) {
	query.MaxPages = 1
	return c.Gazettes(ctx, query)
}

// IterGazettes lazily streams matching gazettes across /gazettes pages.
func (c *Client) IterGazettes(ctx context.Context, query GazettesQuery) iter.Seq2[Gazette, error] {
	if err := c.ensureReady(); err != nil {
		return singleErrorIter[Gazette](err)
	}

	baseParams, pageSize, err := c.buildSearchQueryValues(query.commonFields())
	if err != nil {
		return singleErrorIter[Gazette](err)
	}

	return iterOffset(
		ctx,
		query.Offset,
		pageSize,
		query.MaxPages,
		c.gazetteFetcher(baseParams, query.CacheDays),
		func(pageURL string, g Gazette) Gazette {
			g.SourceURL = pageURL
			return g
		},
	)
}

// DownloadGazetteText downloads the extracted plain-text file referenced by
// gazette.TxtURL (or gazette.FileRawTXT) through the underlying *coleta.Client.
func (c *Client) DownloadGazetteText(ctx context.Context, gazette Gazette, opts ...coleta.FetchOptions) (*GazetteTextResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	textURL := gazette.TextURL()
	if textURL == "" {
		return nil, fmt.Errorf("%w: gazette has no txt_url or file_raw_txt", ErrInvalidParams)
	}
	validURL, err := validateHTTPURL(textURL)
	if err != nil {
		return nil, err
	}

	fetchOpts := c.effectiveFetchOptions(0, firstFetchOption(opts))
	if fetchOpts.Accept == "" {
		fetchOpts.Accept = "text/plain; charset=utf-8, text/plain, */*"
	}

	resp, err := c.httpClient.Get(ctx, validURL, fetchOpts)
	if err != nil {
		return nil, err
	}
	return &GazetteTextResult{
		Text:      string(resp.Body),
		Body:      resp.Body,
		SourceURL: validURL,
		Manifest:  resp.Manifest,
	}, nil
}

// DownloadGazetteFile downloads the original gazette file referenced by
// gazette.URL (typically a PDF) through the underlying *coleta.Client.
func (c *Client) DownloadGazetteFile(ctx context.Context, gazette Gazette, opts ...coleta.FetchOptions) (*coleta.Response, error) {
	return c.DownloadURL(ctx, gazette.URL, opts...)
}

// DownloadURL fetches rawURL through the underlying *coleta.Client, preserving
// local SHA-256 caching, conditional revalidation, rate limiting, and manifests.
func (c *Client) DownloadURL(ctx context.Context, rawURL string, opts ...coleta.FetchOptions) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	validURL, err := validateHTTPURL(rawURL)
	if err != nil {
		return nil, err
	}

	fetchOpts := c.effectiveFetchOptions(0, firstFetchOption(opts))
	return c.httpClient.Get(ctx, validURL, fetchOpts)
}

func cloneURLValues(src url.Values) url.Values {
	dst := make(url.Values, len(src)+2)
	for k, v := range src {
		dst[k] = append([]string(nil), v...)
	}
	return dst
}

func singleErrorIter[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}
