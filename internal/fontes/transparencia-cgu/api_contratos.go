package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Contratos queries GET /api-de-dados/contratos with automatic pagination.
// At least CodigoOrgao or DataInicial+DataFinal must be supplied.
func (c *Client) Contratos(ctx context.Context, params ContratosParams) (*ContratosResult, error) {
	start, end, err := normalizeAPIDateRange(params.DataInicial, params.DataFinal)
	if err != nil {
		return nil, err
	}
	org := strings.TrimSpace(params.CodigoOrgao)
	if org == "" && start == "" {
		return nil, fmt.Errorf("%w: codigoOrgao or dataInicial/dataFinal is required for /contratos", ErrInvalidParams)
	}

	q := url.Values{}
	addIfNonEmpty(q, "codigoOrgao", org)
	addIfNonEmpty(q, "dataInicial", start)
	addIfNonEmpty(q, "dataFinal", end)

	items, meta, err := collectPaginated(ctx, c, "/contratos", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *Contrato, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ContratosResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// ContratosPorCPFCNPJ queries GET /api-de-dados/contratos/cpf-cnpj with automatic pagination.
func (c *Client) ContratosPorCPFCNPJ(ctx context.Context, params ContratosCPFCNPJParams) (*ContratosResult, error) {
	digits := sanitizeDigits(params.CPFCNPJ)
	if len(digits) != 11 && len(digits) != 14 {
		return nil, fmt.Errorf("%w: cpfCnpj must have 11 (CPF) or 14 (CNPJ) digits, got %q", ErrInvalidParams, params.CPFCNPJ)
	}

	q := url.Values{}
	q.Set("cpfCnpj", digits)

	items, meta, err := collectPaginated(ctx, c, "/contratos/cpf-cnpj", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *Contrato, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ContratosResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// ContratoPorID fetches a single contract from GET /api-de-dados/contratos/id?id={id}.
func (c *Client) ContratoPorID(ctx context.Context, id int64, cacheDays int) (*ContratoResult, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: contrato id must be positive", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("id", strconv.FormatInt(id, 10))
	rawURL := c.apiBaseURL + "/contratos/id?" + q.Encode()

	var item Contrato
	noContent, manifest, err := c.getAPIJSON(ctx, rawURL, cacheDays, &item)
	if err != nil {
		return nil, err
	}
	if noContent {
		return &ContratoResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}
	item.SourceURL = rawURL
	return &ContratoResult{
		Contrato:  &item,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
