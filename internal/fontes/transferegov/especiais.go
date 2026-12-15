package transferegov

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var allowedProgramasEspeciaisFilters = []string{
	"ano_programa",
	"cod_programa",
	"cod_orgao_sup_programa",
	"situacao_programa",
}

var allowedPlanosAcaoFilters = []string{
	"cnpj_beneficiario",
	"codigo_ibge",
	"uf",
	"ano_emenda_parlamentar",
	"ano",
	"id_programa",
	"codigo_plano_acao",
	"id_plano_acao",
	"numero_emenda",
	"nome_parlamentar",
	"situacao_plano_acao",
}

var allowedEmendasEspeciaisFilters = []string{
	"cnpj_beneficiario",
	"codigo_ibge",
	"uf",
	"ano_emenda",
	"numero_emenda",
	"codigo_parlamentar",
	"nome_parlamentar",
	"id_plano_acao",
	"situacao",
}

func (p ProgramasEspeciaisParams) queryValues() (url.Values, error) {
	if err := validateYear(p.Ano); err != nil {
		return nil, err
	}
	q := url.Values{}
	if p.Ano > 0 {
		q.Set("ano_programa", strconv.Itoa(p.Ano))
	}
	addIfNonEmpty(q, "cod_programa", p.CodigoPrograma)
	addIfNonEmpty(q, "cod_orgao_sup_programa", p.CodigoOrgao)
	addIfNonEmpty(q, "situacao_programa", p.Situacao)
	return q, nil
}

func (p PlanosAcaoParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJ)
	if err != nil {
		return nil, err
	}
	ibge, err := validateIBGE(p.CodigoIBGE)
	if err != nil {
		return nil, err
	}
	uf, err := validateUF(p.UF)
	if err != nil {
		return nil, err
	}
	if err := validateYear(p.Ano); err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "cnpj_beneficiario", cnpj)
	addIfNonEmpty(q, "codigo_ibge", ibge)
	addIfNonEmpty(q, "uf", uf)
	if p.Ano > 0 {
		q.Set("ano_emenda_parlamentar", strconv.Itoa(p.Ano))
	}
	addIfNonEmpty(q, "id_programa", p.IDPrograma)
	addIfNonEmpty(q, "codigo_plano_acao", p.CodigoPlanoAcao)
	addIfNonEmpty(q, "numero_emenda", p.NumeroEmenda)
	addIfNonEmpty(q, "nome_parlamentar", p.NomeParlamentar)
	addIfNonEmpty(q, "situacao_plano_acao", p.Situacao)
	return q, nil
}

func (p EmendasEspeciaisParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJ)
	if err != nil {
		return nil, err
	}
	ibge, err := validateIBGE(p.CodigoIBGE)
	if err != nil {
		return nil, err
	}
	uf, err := validateUF(p.UF)
	if err != nil {
		return nil, err
	}
	if err := validateYear(p.AnoEmenda); err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "cnpj_beneficiario", cnpj)
	addIfNonEmpty(q, "codigo_ibge", ibge)
	addIfNonEmpty(q, "uf", uf)
	if p.AnoEmenda > 0 {
		q.Set("ano_emenda", strconv.Itoa(p.AnoEmenda))
	}
	addIfNonEmpty(q, "numero_emenda", p.NumeroEmenda)
	addIfNonEmpty(q, "codigo_parlamentar", p.CodigoParlamentar)
	addIfNonEmpty(q, "nome_parlamentar", p.NomeParlamentar)
	addIfNonEmpty(q, "id_plano_acao", p.IDPlanoAcao)
	addIfNonEmpty(q, "situacao", p.Situacao)
	return q, nil
}

// StreamProgramasEspeciais streams special transfer programs from
// GET /especiais/programas-especiais page by page.
func (c *Client) StreamProgramasEspeciais(ctx context.Context, params ProgramasEspeciaisParams, fn func(ProgramaEspecial) error) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          ModuleEspeciais,
		Endpoint:        "/programas-especiais",
		Query:           q,
		AllowedFilters:  allowedProgramasEspeciaisFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (ProgramaEspecial, error) {
		var item ProgramaEspecial
		if err := json.Unmarshal(raw, &item); err != nil {
			return ProgramaEspecial{}, fmt.Errorf("transferegov: decode programa_especial: %w", err)
		}
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord("especiais:programa", item.CodigoPrograma, item.ID)
		return item, nil
	}, fn)
}

// ProgramasEspeciais queries GET /especiais/programas-especiais across all pages.
func (c *Client) ProgramasEspeciais(ctx context.Context, params ProgramasEspeciaisParams) (*ProgramasEspeciaisResult, error) {
	var items []ProgramaEspecial
	cov, err := c.StreamProgramasEspeciais(ctx, params, func(item ProgramaEspecial) error {
		items = append(items, item)
		return nil
	})
	res := &ProgramasEspeciaisResult{Programas: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

func (c *Client) streamPlanosAcaoInModule(
	ctx context.Context,
	module, endpoint string,
	params PlanosAcaoParams,
	fn func(PlanoAcao) error,
) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          module,
		Endpoint:        endpoint,
		Query:           q,
		AllowedFilters:  allowedPlanosAcaoFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (PlanoAcao, error) {
		var item PlanoAcao
		if err := json.Unmarshal(raw, &item); err != nil {
			return PlanoAcao{}, fmt.Errorf("transferegov: decode plano_acao: %w", err)
		}
		item.Module = module
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord(module+":plano_acao", item.CodigoPlanoAcao, item.ID)
		return item, nil
	}, fn)
}

// StreamPlanosAcaoEspeciais streams Transferências Especiais (Emendas Pix) action
// plans from GET /especiais/planos-acao-especiais page by page.
func (c *Client) StreamPlanosAcaoEspeciais(ctx context.Context, params PlanosAcaoParams, fn func(PlanoAcao) error) (*Coverage, error) {
	return c.streamPlanosAcaoInModule(ctx, ModuleEspeciais, "/planos-acao-especiais", params, fn)
}

// PlanosAcaoEspeciais queries GET /especiais/planos-acao-especiais across all pages.
func (c *Client) PlanosAcaoEspeciais(ctx context.Context, params PlanosAcaoParams) (*PlanosAcaoResult, error) {
	var items []PlanoAcao
	cov, err := c.StreamPlanosAcaoEspeciais(ctx, params, func(item PlanoAcao) error {
		items = append(items, item)
		return nil
	})
	res := &PlanosAcaoResult{PlanosAcao: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// PlanoAcaoEspecialPorID fetches a single special transfer action plan from
// GET /especiais/planos-acao-especiais?id_plano_acao={id}.
func (c *Client) PlanoAcaoEspecialPorID(ctx context.Context, id string, cacheDays int) (*PlanoAcaoResult, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, fmt.Errorf("%w: id_plano_acao must not be empty", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("id_plano_acao", cleanID)
	rawURL := c.baseURL + "/" + ModuleEspeciais + "/planos-acao-especiais?" + q.Encode()

	item, noContent, manifest, err := fetchSingleOrFirst[PlanoAcao](ctx, c, rawURL, cacheDays)
	if err != nil {
		return nil, err
	}
	if noContent || item == nil {
		return &PlanoAcaoResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}
	item.Module = ModuleEspeciais
	item.SourceURL = rawURL
	item.SourceRecord = buildSourceRecord(ModuleEspeciais+":plano_acao", item.CodigoPlanoAcao, item.ID, cleanID)
	return &PlanoAcaoResult{
		PlanoAcao: item,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// StreamEmendasEspeciais streams parliamentary special transfer amendments (Emendas Pix)
// from GET /especiais/emendas-especiais page by page.
func (c *Client) StreamEmendasEspeciais(ctx context.Context, params EmendasEspeciaisParams, fn func(EmendaEspecial) error) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          ModuleEspeciais,
		Endpoint:        "/emendas-especiais",
		Query:           q,
		AllowedFilters:  allowedEmendasEspeciaisFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (EmendaEspecial, error) {
		var item EmendaEspecial
		if err := json.Unmarshal(raw, &item); err != nil {
			return EmendaEspecial{}, fmt.Errorf("transferegov: decode emenda_especial: %w", err)
		}
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord("especiais:emenda", item.NumeroEmenda, item.ID, item.IDPlanoAcao)
		return item, nil
	}, fn)
}

// EmendasEspeciais queries GET /especiais/emendas-especiais across all pages.
func (c *Client) EmendasEspeciais(ctx context.Context, params EmendasEspeciaisParams) (*EmendasEspeciaisResult, error) {
	var items []EmendaEspecial
	cov, err := c.StreamEmendasEspeciais(ctx, params, func(item EmendaEspecial) error {
		items = append(items, item)
		return nil
	})
	res := &EmendasEspeciaisResult{Emendas: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}
