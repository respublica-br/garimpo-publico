package transferegov

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var allowedTEDFilters = []string{
	"numero_ted",
	"nr_ted",
	"ug_descentralizadora",
	"ug_recebedora",
	"ano",
	"situacao",
	"data_inicial",
	"data_final",
}

func (p TEDParams) queryValues() (url.Values, error) {
	if err := validateYear(p.Ano); err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	addIfNonEmpty(q, "numero_ted", p.NumeroTED)
	addIfNonEmpty(q, "ug_descentralizadora", p.CodigoUnidadeDescentralizadora)
	addIfNonEmpty(q, "ug_recebedora", p.CodigoUnidadeRecebedora)
	if p.Ano > 0 {
		q.Set("ano", strconv.Itoa(p.Ano))
	}
	addIfNonEmpty(q, "situacao", p.Situacao)
	addIfNonEmpty(q, "data_inicial", start)
	addIfNonEmpty(q, "data_final", end)
	return q, nil
}

// StreamPlanosAcaoFundoAFundo streams Fundo a Fundo action plans from
// GET /fundoafundo/planos-acao using the 1000-row bulk default page size.
func (c *Client) StreamPlanosAcaoFundoAFundo(ctx context.Context, params PlanosAcaoParams, fn func(PlanoAcao) error) (*Coverage, error) {
	return c.streamPlanosAcaoInModule(ctx, ModuleFundoAFundo, "/planos-acao", params, fn)
}

// PlanosAcaoFundoAFundo queries GET /fundoafundo/planos-acao across all pages.
func (c *Client) PlanosAcaoFundoAFundo(ctx context.Context, params PlanosAcaoParams) (*PlanosAcaoResult, error) {
	var items []PlanoAcao
	cov, err := c.StreamPlanosAcaoFundoAFundo(ctx, params, func(item PlanoAcao) error {
		items = append(items, item)
		return nil
	})
	res := &PlanosAcaoResult{PlanosAcao: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamTermosExecucaoDescentralizada streams Termos de Execução Descentralizada
// (TED) from GET /ted/termos-execucao-descentralizada using the 1000-row bulk
// default page size.
func (c *Client) StreamTermosExecucaoDescentralizada(ctx context.Context, params TEDParams, fn func(TED) error) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          ModuleTED,
		Endpoint:        "/termos-execucao-descentralizada",
		Query:           q,
		AllowedFilters:  allowedTEDFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (TED, error) {
		var item TED
		if err := json.Unmarshal(raw, &item); err != nil {
			return TED{}, fmt.Errorf("transferegov: decode ted: %w", err)
		}
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord("ted:termo", item.NumeroTED, item.ID)
		return item, nil
	}, fn)
}

// TermosExecucaoDescentralizada queries GET /ted/termos-execucao-descentralizada
// across all pages.
func (c *Client) TermosExecucaoDescentralizada(ctx context.Context, params TEDParams) (*TEDResult, error) {
	var items []TED
	cov, err := c.StreamTermosExecucaoDescentralizada(ctx, params, func(item TED) error {
		items = append(items, item)
		return nil
	})
	res := &TEDResult{Termos: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamModule streams generic JSON object records from any endpoint in one of
// the five Transferegov API modules, validating Filters locally against
// req.AllowedFilters (or the endpoint's built-in allowlist when known) so
// unknown query parameters never trigger silent full-table scans.
func (c *Client) StreamModule(ctx context.Context, req ModuleRequest, fn func(RawRecord) error) (*Coverage, error) {
	allowed := req.AllowedFilters
	if len(allowed) == 0 {
		allowed = knownEndpointFilters(req.Module, req.Endpoint)
	}
	spec := querySpec{
		Module:          strings.TrimSpace(req.Module),
		Endpoint:        strings.TrimSpace(req.Endpoint),
		Query:           url.Values{},
		AllowedFilters:  allowed,
		ExtraFilters:    req.Filters,
		Pagina:          req.Pagina,
		TamanhoPagina:   req.TamanhoPagina,
		MaxPages:        req.MaxPages,
		MaxResults:      req.MaxResults,
		AllowUnfiltered: req.AllowUnfiltered,
		StrictCoverage:  req.StrictCoverage,
		CacheDays:       req.CacheDays,
	}
	prefix := spec.Module + ":" + strings.TrimPrefix(spec.Endpoint, "/")
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (RawRecord, error) {
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			return RawRecord{}, fmt.Errorf("transferegov: decode raw record: %w", err)
		}
		var id string
		for _, k := range []string{"id", "id_plano_acao", "nr_convenio", "numero_empenho", "numero_ted"} {
			if v, ok := fields[k]; ok && v != nil {
				id = fmt.Sprint(v)
				break
			}
		}
		return RawRecord{
			Fields:       fields,
			SourceURL:    pageURL,
			SourceRecord: buildSourceRecord(prefix, id),
		}, nil
	}, fn)
}

// QueryModule executes a validated generic module query and returns all
// RawRecord items with explicit Coverage.
func (c *Client) QueryModule(ctx context.Context, req ModuleRequest) (*RawResult, error) {
	var items []RawRecord
	cov, err := c.StreamModule(ctx, req, func(rec RawRecord) error {
		items = append(items, rec)
		return nil
	})
	res := &RawResult{Items: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

func knownEndpointFilters(module, endpoint string) []string {
	ep := "/" + strings.TrimPrefix(strings.TrimSpace(endpoint), "/")
	switch module {
	case ModuleEspeciais:
		switch ep {
		case "/programas-especiais":
			return allowedProgramasEspeciaisFilters
		case "/planos-acao-especiais":
			return allowedPlanosAcaoFilters
		case "/emendas-especiais":
			return allowedEmendasEspeciaisFilters
		case "/empenhos-especiais":
			return allowedEmpenhosFilters
		case "/ordens-pagamentos-ordens-bancarias-especiais":
			return allowedRepassesFilters
		}
	case ModuleDiscricionarias:
		switch ep {
		case "/instrumentos":
			return allowedInstrumentosFilters
		case "/propostas":
			return allowedPropostasFilters
		case "/empenhos":
			return allowedEmpenhosFilters
		case "/desembolsos":
			return allowedRepassesFilters
		}
	case ModuleParcerias:
		switch ep {
		case "/parcerias":
			return allowedInstrumentosFilters
		case "/propostas":
			return allowedPropostasFilters
		}
	case ModuleFundoAFundo:
		if ep == "/planos-acao" {
			return allowedPlanosAcaoFilters
		}
	case ModuleTED:
		if ep == "/termos-execucao-descentralizada" {
			return allowedTEDFilters
		}
	}
	return nil
}
