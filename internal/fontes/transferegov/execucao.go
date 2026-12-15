package transferegov

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

var allowedEmpenhosFilters = []string{
	"id_plano_acao",
	"nr_convenio",
	"nr_instrumento",
	"numero_empenho",
	"nr_empenho",
	"cnpj_favorecido",
	"cnpj_beneficiario",
	"ug_emitente",
	"ano_empenho",
	"situacao",
	"data_inicial",
	"data_final",
}

var allowedRepassesFilters = []string{
	"id_plano_acao",
	"nr_convenio",
	"nr_instrumento",
	"numero_empenho",
	"nr_empenho",
	"cnpj_favorecido",
	"cnpj_beneficiario",
	"situacao",
	"data_inicial",
	"data_final",
}

func (p EmpenhosParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJFavorecido)
	if err != nil {
		return nil, err
	}
	if err := validateYear(p.AnoEmpenho); err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "id_plano_acao", p.IDPlanoAcao)
	addIfNonEmpty(q, "nr_convenio", p.NumeroInstrumento)
	addIfNonEmpty(q, "numero_empenho", p.NumeroEmpenho)
	addIfNonEmpty(q, "cnpj_favorecido", cnpj)
	addIfNonEmpty(q, "ug_emitente", p.UnidadeGestora)
	if p.AnoEmpenho > 0 {
		q.Set("ano_empenho", strconv.Itoa(p.AnoEmpenho))
	}
	addIfNonEmpty(q, "situacao", p.Situacao)
	addIfNonEmpty(q, "data_inicial", start)
	addIfNonEmpty(q, "data_final", end)
	return q, nil
}

func (p RepassesParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJFavorecido)
	if err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "id_plano_acao", p.IDPlanoAcao)
	addIfNonEmpty(q, "nr_convenio", p.NumeroInstrumento)
	addIfNonEmpty(q, "numero_empenho", p.NumeroEmpenho)
	addIfNonEmpty(q, "cnpj_favorecido", cnpj)
	addIfNonEmpty(q, "situacao", p.Situacao)
	addIfNonEmpty(q, "data_inicial", start)
	addIfNonEmpty(q, "data_final", end)
	return q, nil
}

func (c *Client) streamEmpenhosInModule(
	ctx context.Context,
	module, endpoint string,
	params EmpenhosParams,
	fn func(Empenho) error,
) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          module,
		Endpoint:        endpoint,
		Query:           q,
		AllowedFilters:  allowedEmpenhosFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (Empenho, error) {
		var item Empenho
		if err := json.Unmarshal(raw, &item); err != nil {
			return Empenho{}, fmt.Errorf("transferegov: decode empenho: %w", err)
		}
		item.Module = module
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord(module+":empenho", item.NumeroEmpenho, item.ID)
		return item, nil
	}, fn)
}

func (c *Client) streamRepassesInModule(
	ctx context.Context,
	module, endpoint string,
	params RepassesParams,
	fn func(Repasse) error,
) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          module,
		Endpoint:        endpoint,
		Query:           q,
		AllowedFilters:  allowedRepassesFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (Repasse, error) {
		var item Repasse
		if err := json.Unmarshal(raw, &item); err != nil {
			return Repasse{}, fmt.Errorf("transferegov: decode repasse: %w", err)
		}
		item.Module = module
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord(module+":repasse", item.NumeroOrdemBancaria, item.NumeroDocumento, item.ID)
		return item, nil
	}, fn)
}

// StreamEmpenhosEspeciais streams budgetary commitments for special transfers
// from GET /especiais/empenhos-especiais page by page.
func (c *Client) StreamEmpenhosEspeciais(ctx context.Context, params EmpenhosParams, fn func(Empenho) error) (*Coverage, error) {
	return c.streamEmpenhosInModule(ctx, ModuleEspeciais, "/empenhos-especiais", params, fn)
}

// EmpenhosEspeciais queries GET /especiais/empenhos-especiais across all pages.
func (c *Client) EmpenhosEspeciais(ctx context.Context, params EmpenhosParams) (*EmpenhosResult, error) {
	var items []Empenho
	cov, err := c.StreamEmpenhosEspeciais(ctx, params, func(item Empenho) error {
		items = append(items, item)
		return nil
	})
	res := &EmpenhosResult{Empenhos: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamRepassesEspeciais streams payment/bank orders for special transfers from
// GET /especiais/ordens-pagamentos-ordens-bancarias-especiais page by page.
func (c *Client) StreamRepassesEspeciais(ctx context.Context, params RepassesParams, fn func(Repasse) error) (*Coverage, error) {
	return c.streamRepassesInModule(ctx, ModuleEspeciais, "/ordens-pagamentos-ordens-bancarias-especiais", params, fn)
}

// RepassesEspeciais queries GET /especiais/ordens-pagamentos-ordens-bancarias-especiais
// across all pages.
func (c *Client) RepassesEspeciais(ctx context.Context, params RepassesParams) (*RepassesResult, error) {
	var items []Repasse
	cov, err := c.StreamRepassesEspeciais(ctx, params, func(item Repasse) error {
		items = append(items, item)
		return nil
	})
	res := &RepassesResult{Repasses: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamEmpenhosInstrumento streams budgetary commitments for convênios and
// transfer instruments from GET /discricionarias/empenhos page by page.
func (c *Client) StreamEmpenhosInstrumento(ctx context.Context, params EmpenhosParams, fn func(Empenho) error) (*Coverage, error) {
	return c.streamEmpenhosInModule(ctx, ModuleDiscricionarias, "/empenhos", params, fn)
}

// EmpenhosInstrumento queries GET /discricionarias/empenhos across all pages.
func (c *Client) EmpenhosInstrumento(ctx context.Context, params EmpenhosParams) (*EmpenhosResult, error) {
	var items []Empenho
	cov, err := c.StreamEmpenhosInstrumento(ctx, params, func(item Empenho) error {
		items = append(items, item)
		return nil
	})
	res := &EmpenhosResult{Empenhos: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamDesembolsosInstrumento streams disbursements (repasses) for convênios and
// transfer instruments from GET /discricionarias/desembolsos page by page.
func (c *Client) StreamDesembolsosInstrumento(ctx context.Context, params RepassesParams, fn func(Repasse) error) (*Coverage, error) {
	return c.streamRepassesInModule(ctx, ModuleDiscricionarias, "/desembolsos", params, fn)
}

// DesembolsosInstrumento queries GET /discricionarias/desembolsos across all pages.
func (c *Client) DesembolsosInstrumento(ctx context.Context, params RepassesParams) (*RepassesResult, error) {
	var items []Repasse
	cov, err := c.StreamDesembolsosInstrumento(ctx, params, func(item Repasse) error {
		items = append(items, item)
		return nil
	})
	res := &RepassesResult{Repasses: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}
