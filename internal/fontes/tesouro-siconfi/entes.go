package siconfi

import (
	"context"
	"net/url"
)

// Entes fetches all federated entities (União, states, DF, and municipalities)
// from /entes with automatic offset/hasMore pagination.
func (c *Client) Entes(ctx context.Context) (*EntesResult, error) {
	return c.EntesWithQuery(ctx, EntesQuery{})
}

// EntesWithQuery fetches federated entities from /entes using optional pagination
// and caching parameters.
func (c *Client) EntesWithQuery(ctx context.Context, query EntesQuery) (*EntesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	items, manifests, hasMore, err := paginate(ctx, c, "/entes", url.Values{}, query.Offset, query.MaxPages, query.CacheDays, func(item *Ente, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &EntesResult{
		Entes:     items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}
