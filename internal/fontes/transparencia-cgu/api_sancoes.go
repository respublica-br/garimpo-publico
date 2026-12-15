package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

func (p SancoesParams) queryValues() (url.Values, error) {
	q := url.Values{}
	if doc := strings.TrimSpace(p.CodigoSancionado); doc != "" {
		digits := sanitizeDigits(doc)
		if len(digits) != 11 && len(digits) != 14 {
			return nil, fmt.Errorf("%w: codigoSancionado must have 11 (CPF) or 14 (CNPJ) digits, got %q", ErrInvalidParams, p.CodigoSancionado)
		}
		q.Set("codigoSancionado", digits)
	}
	addIfNonEmpty(q, "nomeSancionado", p.NomeSancionado)
	addIfNonEmpty(q, "orgaoSancionador", p.OrgaoSancionador)
	start, end, err := normalizeAPIDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}
	addIfNonEmpty(q, "dataInicial", start)
	addIfNonEmpty(q, "dataFinal", end)
	return q, nil
}

// CEIS queries GET /api-de-dados/ceis with automatic pagination (pagina=1,2,...).
func (c *Client) CEIS(ctx context.Context, params SancoesParams) (*CEISResult, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	items, meta, err := collectPaginated(ctx, c, "/ceis", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *CEISAPIItem, pageURL string) {
		item.SourceURL = pageURL
	})
	res := &CEISResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}
	return res, err
}

// CNEP queries GET /api-de-dados/cnep with automatic pagination (pagina=1,2,...).
func (c *Client) CNEP(ctx context.Context, params SancoesParams) (*CNEPResult, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	items, meta, err := collectPaginated(ctx, c, "/cnep", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *CNEPAPIItem, pageURL string) {
		item.SourceURL = pageURL
	})
	res := &CNEPResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}
	return res, err
}

// CEPIM queries GET /api-de-dados/cepim with automatic pagination (pagina=1,2,...).
func (c *Client) CEPIM(ctx context.Context, params CEPIMParams) (*CEPIMResult, error) {
	q := url.Values{}
	if raw := strings.TrimSpace(params.CNPJ); raw != "" {
		digits := sanitizeDigits(raw)
		if len(digits) != 14 {
			return nil, fmt.Errorf("%w: cnpj must have 14 digits, got %q", ErrInvalidParams, params.CNPJ)
		}
		q.Set("cnpjSancionado", digits)
	}
	addIfNonEmpty(q, "nomeSancionado", params.NomeSancionado)
	addIfNonEmpty(q, "orgaoEntidadeConvenio", params.OrgaoEntidadeConvenio)

	items, meta, err := collectPaginated(ctx, c, "/cepim", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *CEPIMAPIItem, pageURL string) {
		item.SourceURL = pageURL
	})
	res := &CEPIMResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}
	return res, err
}

// CEAF queries GET /api-de-dados/ceaf with automatic pagination (pagina=1,2,...).
func (c *Client) CEAF(ctx context.Context, params CEAFParams) (*CEAFResult, error) {
	q := url.Values{}
	if raw := strings.TrimSpace(params.CPF); raw != "" {
		digits := sanitizeDigits(raw)
		if len(digits) != 11 {
			return nil, fmt.Errorf("%w: cpf must have 11 digits, got %q", ErrInvalidParams, params.CPF)
		}
		q.Set("cpfSancionado", digits)
	}
	addIfNonEmpty(q, "nomeSancionado", params.NomeSancionado)
	addIfNonEmpty(q, "orgaoSancionador", params.OrgaoSancionador)
	start, end, err := normalizeAPIDateRange(params.DataInicial, params.DataFinal)
	if err != nil {
		return nil, err
	}
	addIfNonEmpty(q, "dataInicial", start)
	addIfNonEmpty(q, "dataFinal", end)

	items, meta, err := collectPaginated(ctx, c, "/ceaf", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *CEAFAPIItem, pageURL string) {
		item.SourceURL = pageURL
	})
	res := &CEAFResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}
	return res, err
}
