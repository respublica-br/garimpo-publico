package ckan

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// DatastoreSearch queries a CKAN DataStore resource table via datastore_search.
func (c *Client) DatastoreSearch(ctx context.Context, params DatastoreSearchParams) (*DatastoreSearchResult, error) {
	resourceID := strings.TrimSpace(params.ResourceID)
	if resourceID == "" {
		return nil, fmt.Errorf("%w: resource_id must not be empty", ErrInvalidParams)
	}
	if params.Limit < 0 {
		return nil, fmt.Errorf("%w: limit must not be negative (%d)", ErrInvalidParams, params.Limit)
	}
	if params.Offset < 0 {
		return nil, fmt.Errorf("%w: offset must not be negative (%d)", ErrInvalidParams, params.Offset)
	}

	query := url.Values{"resource_id": {resourceID}}
	if params.Q != "" {
		query.Set("q", params.Q)
	}
	if len(params.Filters) > 0 {
		encoded, err := json.Marshal(params.Filters)
		if err != nil {
			return nil, fmt.Errorf("%w: encode filters: %v", ErrInvalidParams, err)
		}
		query.Set("filters", string(encoded))
	}
	if params.Limit > 0 {
		query.Set("limit", strconv.Itoa(params.Limit))
	}
	if params.Offset > 0 {
		query.Set("offset", strconv.Itoa(params.Offset))
	}
	if len(params.Fields) > 0 {
		query.Set("fields", strings.Join(params.Fields, ","))
	}
	if params.Sort != "" {
		query.Set("sort", params.Sort)
	}
	if params.Distinct {
		query.Set("distinct", "true")
	}

	var res DatastoreSearchResult
	rawURL, manifest, err := c.callAction(ctx, "datastore_search", query, &params.FetchOptions, &res)
	if err != nil {
		return nil, err
	}

	if res.ResourceID == "" {
		res.ResourceID = resourceID
	}
	if res.Offset == 0 && params.Offset > 0 {
		res.Offset = params.Offset
	}
	if res.Limit == 0 && params.Limit > 0 {
		res.Limit = params.Limit
	}
	res.SourceURL = rawURL
	res.Manifest = manifest
	res.Manifests = []coleta.Manifest{manifest}
	return &res, nil
}

// DatastoreSearchAll automatically paginates through datastore_search starting
// at params.Offset and collects all matching records into a single result.
func (c *Client) DatastoreSearchAll(ctx context.Context, params DatastoreSearchParams) (*DatastoreSearchResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(params.ResourceID) == "" {
		return nil, fmt.Errorf("%w: resource_id must not be empty", ErrInvalidParams)
	}
	if params.Limit < 0 {
		return nil, fmt.Errorf("%w: limit must not be negative (%d)", ErrInvalidParams, params.Limit)
	}
	if params.Offset < 0 {
		return nil, fmt.Errorf("%w: offset must not be negative (%d)", ErrInvalidParams, params.Offset)
	}
	if params.Limit == 0 {
		params.Limit = c.pageSize
	}

	var combined *DatastoreSearchResult
	cur := params

	for {
		page, err := c.DatastoreSearch(ctx, cur)
		if err != nil {
			return nil, err
		}
		if combined == nil {
			combined = &DatastoreSearchResult{
				ResourceID:   page.ResourceID,
				Fields:       page.Fields,
				Records:      make([]map[string]any, 0, len(page.Records)),
				Total:        page.Total,
				Limit:        page.Limit,
				Offset:       page.Offset,
				IncludeTotal: page.IncludeTotal,
				Links:        page.Links,
				SourceURL:    page.SourceURL,
				Manifest:     page.Manifest,
				Manifests:    make([]coleta.Manifest, 0, 1),
			}
		}
		combined.Records = append(combined.Records, page.Records...)
		combined.Manifests = append(combined.Manifests, page.Manifest)

		if !page.HasNext() {
			break
		}
		cur = page.NextParams(cur)
	}

	return combined, nil
}

// IterDatastoreRecords returns an iterator that streams records from datastore_search
// across paginated requests.
func (c *Client) IterDatastoreRecords(ctx context.Context, params DatastoreSearchParams) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		if err := c.ensureReady(); err != nil {
			yield(nil, err)
			return
		}
		if strings.TrimSpace(params.ResourceID) == "" {
			yield(nil, fmt.Errorf("%w: resource_id must not be empty", ErrInvalidParams))
			return
		}
		if params.Limit < 0 {
			yield(nil, fmt.Errorf("%w: limit must not be negative (%d)", ErrInvalidParams, params.Limit))
			return
		}
		if params.Offset < 0 {
			yield(nil, fmt.Errorf("%w: offset must not be negative (%d)", ErrInvalidParams, params.Offset))
			return
		}
		if params.Limit == 0 {
			params.Limit = c.pageSize
		}

		cur := params
		for {
			page, err := c.DatastoreSearch(ctx, cur)
			if err != nil {
				yield(nil, err)
				return
			}
			for _, rec := range page.Records {
				if !yield(rec, nil) {
					return
				}
			}
			if !page.HasNext() {
				return
			}
			cur = page.NextParams(cur)
		}
	}
}
