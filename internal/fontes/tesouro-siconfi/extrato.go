package siconfi

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// ExtratoEntregas fetches the filing/submission ledger from /extrato_entregas
// for a given entity (id_ente) and reference year (an_referencia).
func (c *Client) ExtratoEntregas(ctx context.Context, query ExtratoEntregasQuery) (*ExtratoEntregasResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	idEnte, err := normalizeIDEnte(query.IDEnte)
	if err != nil {
		return nil, err
	}
	if query.AnoReferencia <= 0 {
		return nil, fmt.Errorf("%w: an_referencia must be positive", ErrInvalidParams)
	}

	q := url.Values{}
	q.Set("id_ente", idEnte)
	q.Set("an_referencia", strconv.Itoa(query.AnoReferencia))

	items, manifests, hasMore, err := paginate(ctx, c, "/extrato_entregas", q, query.Offset, query.MaxPages, query.CacheDays, func(item *Entrega, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &ExtratoEntregasResult{
		Entregas:  items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}
