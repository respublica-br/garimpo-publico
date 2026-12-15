package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// DespesasPorFavorecido queries GET /api-de-dados/despesas/documentos-por-favorecido
// with automatic pagination. CodigoPessoa accepts a CNPJ, CPF, or UG code.
func (c *Client) DespesasPorFavorecido(ctx context.Context, params DespesasFavorecidoParams) (*DespesasResult, error) {
	pessoa := normalizeFavorecidoCode(params.CodigoPessoa)
	if pessoa == "" {
		return nil, fmt.Errorf("%w: codigoPessoa is required for /despesas/documentos-por-favorecido", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("codigoPessoa", pessoa)
	if params.Fase < 0 || params.Fase > 3 {
		return nil, fmt.Errorf("%w: fase must be 1 (empenho), 2 (liquidacao), or 3 (pagamento)", ErrInvalidParams)
	}
	if params.Fase > 0 {
		q.Set("fase", strconv.Itoa(params.Fase))
	}
	if strings.TrimSpace(params.DataEmissao) != "" {
		d, err := normalizeAPIDate(params.DataEmissao)
		if err != nil {
			return nil, err
		}
		q.Set("dataEmissao", d)
	}

	items, meta, err := collectPaginated(ctx, c, "/despesas/documentos-por-favorecido", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *DespesaDocumento, pageURL string) {
		item.SourceURL = pageURL
	})
	return &DespesasResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// DespesasDocumentos queries GET /api-de-dados/despesas/documentos with automatic pagination.
func (c *Client) DespesasDocumentos(ctx context.Context, params DespesasDocumentosParams) (*DespesasResult, error) {
	ug := strings.TrimSpace(params.UnidadeGestora)
	gestao := strings.TrimSpace(params.Gestao)
	if ug == "" || gestao == "" {
		return nil, fmt.Errorf("%w: unidadeGestora and gestao are required for /despesas/documentos", ErrInvalidParams)
	}
	if params.Fase < 1 || params.Fase > 3 {
		return nil, fmt.Errorf("%w: fase must be 1 (empenho), 2 (liquidacao), or 3 (pagamento)", ErrInvalidParams)
	}
	dataEmissao, err := normalizeAPIDate(params.DataEmissao)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("unidadeGestora", ug)
	q.Set("gestao", gestao)
	q.Set("dataEmissao", dataEmissao)
	q.Set("fase", strconv.Itoa(params.Fase))

	items, meta, err := collectPaginated(ctx, c, "/despesas/documentos", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *DespesaDocumento, pageURL string) {
		item.SourceURL = pageURL
	})
	return &DespesasResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// DespesaDocumentoPorCodigo fetches a single SIAFI document from
// GET /api-de-dados/despesas/documentos/{codigo}.
func (c *Client) DespesaDocumentoPorCodigo(ctx context.Context, codigo string, cacheDays int) (*DespesaDocumentoResult, error) {
	trimmed := strings.TrimSpace(codigo)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: codigo documento must not be empty", ErrInvalidParams)
	}
	rawURL := c.apiBaseURL + "/despesas/documentos/" + url.PathEscape(trimmed)

	var item DespesaDocumento
	noContent, manifest, err := c.getAPIJSON(ctx, rawURL, cacheDays, &item)
	if err != nil {
		return nil, err
	}
	if noContent {
		return &DespesaDocumentoResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}
	item.SourceURL = rawURL
	return &DespesaDocumentoResult{
		Documento: &item,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func normalizeFavorecidoCode(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.ContainsAny(trimmed, "./-") {
		digits := sanitizeDigits(trimmed)
		if len(digits) == 11 || len(digits) == 14 {
			return digits
		}
	}
	return trimmed
}
