package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Emendas queries GET /api-de-dados/emendas with automatic pagination.
func (c *Client) Emendas(ctx context.Context, params EmendasParams) (*EmendasResult, error) {
	q := url.Values{}
	addIfNonEmpty(q, "codigoEmenda", params.CodigoEmenda)
	addIfNonEmpty(q, "numeroEmenda", params.NumeroEmenda)
	addIfNonEmpty(q, "nomeAutor", params.NomeAutor)
	addIfNonEmpty(q, "codigoAutor", params.CodigoAutor)
	addIfNonEmpty(q, "tipoEmenda", params.TipoEmenda)
	if params.Ano < 0 {
		return nil, fmt.Errorf("%w: ano must be positive", ErrInvalidParams)
	}
	if params.Ano > 0 {
		q.Set("ano", strconv.Itoa(params.Ano))
	}

	items, meta, err := collectPaginated(ctx, c, "/emendas", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *Emenda, pageURL string) {
		item.SourceURL = pageURL
	})
	return &EmendasResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}
