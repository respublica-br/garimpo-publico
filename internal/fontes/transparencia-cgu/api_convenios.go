package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Convenios queries GET /api-de-dados/convenios with automatic pagination.
func (c *Client) Convenios(ctx context.Context, params ConveniosParams) (*ConveniosResult, error) {
	q := url.Values{}
	addIfNonEmpty(q, "codigoOrgao", params.CodigoOrgao)
	if uf := strings.ToUpper(strings.TrimSpace(params.UF)); uf != "" {
		q.Set("uf", uf)
	}
	addIfNonEmpty(q, "codigoIBGE", params.CodigoIBGE)
	addIfNonEmpty(q, "numero", params.Numero)
	addIfNonEmpty(q, "situacao", params.Situacao)
	addIfNonEmpty(q, "tipoInstrumento", params.TipoInstrumento)

	for _, pair := range []struct {
		startKey, endKey, startVal, endVal string
	}{
		{"dataInicial", "dataFinal", params.DataInicial, params.DataFinal},
		{"dataUltimaLiberacaoInicial", "dataUltimaLiberacaoFinal", params.DataUltimaLiberacaoInicial, params.DataUltimaLiberacaoFinal},
		{"dataVigenciaInicial", "dataVigenciaFinal", params.DataVigenciaInicial, params.DataVigenciaFinal},
	} {
		s, e, err := normalizeAPIDateRange(pair.startVal, pair.endVal)
		if err != nil {
			return nil, err
		}
		addIfNonEmpty(q, pair.startKey, s)
		addIfNonEmpty(q, pair.endKey, e)
	}

	items, meta, err := collectPaginated(ctx, c, "/convenios", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *Convenio, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ConveniosResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// ConveniosPorNumero queries GET /api-de-dados/convenios/numero with automatic pagination.
func (c *Client) ConveniosPorNumero(ctx context.Context, params ConveniosNumeroParams) (*ConveniosResult, error) {
	num := strings.TrimSpace(params.Numero)
	if num == "" {
		return nil, fmt.Errorf("%w: numero is required for /convenios/numero", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("numero", num)

	items, meta, err := collectPaginated(ctx, c, "/convenios/numero", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *Convenio, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ConveniosResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// ConvenioPorID fetches a single agreement from GET /api-de-dados/convenios/id?id={id}.
func (c *Client) ConvenioPorID(ctx context.Context, id int64, cacheDays int) (*ConvenioResult, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: convenio id must be positive", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("id", strconv.FormatInt(id, 10))
	rawURL := c.apiBaseURL + "/convenios/id?" + q.Encode()

	var item Convenio
	noContent, manifest, err := c.getAPIJSON(ctx, rawURL, cacheDays, &item)
	if err != nil {
		return nil, err
	}
	if noContent {
		return &ConvenioResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}
	item.SourceURL = rawURL
	return &ConvenioResult{
		Convenio:  &item,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
