package pncp

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

func (p ContratacoesParams) queryValues() (url.Values, error) {
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}
	if p.CodigoModalidadeContratacao <= 0 {
		return nil, fmt.Errorf("%w: codigoModalidadeContratacao must be positive", ErrInvalidParams)
	}

	q := url.Values{}
	q.Set("dataInicial", start)
	q.Set("dataFinal", end)
	q.Set("codigoModalidadeContratacao", strconv.Itoa(p.CodigoModalidadeContratacao))
	if p.CodigoModoDisputa > 0 {
		q.Set("codigoModoDisputa", strconv.Itoa(p.CodigoModoDisputa))
	}
	if uf := strings.ToUpper(strings.TrimSpace(p.UF)); uf != "" {
		q.Set("uf", uf)
	}
	addIfNonEmpty(q, "codigoMunicipioIbge", p.CodigoMunicipioIBGE)
	if cnpj := sanitizeDigits(p.CNPJ); cnpj != "" {
		if len(cnpj) != 14 {
			return nil, fmt.Errorf("%w: cnpj must have 14 digits, got %q", ErrInvalidParams, p.CNPJ)
		}
		q.Set("cnpj", cnpj)
	}
	addIfNonEmpty(q, "codigoUnidadeAdministrativa", p.CodigoUnidadeAdministrativa)
	if p.IDUsuario > 0 {
		q.Set("idUsuario", strconv.Itoa(p.IDUsuario))
	}
	return q, nil
}

func (c *Client) fetchContratacoes(ctx context.Context, path string, params ContratacoesParams) (*ContratacoesResult, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}

	var out []Contratacao
	endpoint := c.consultaBaseURL + path
	meta, err := paginateConsulta(ctx, c, endpoint, q, params.Pagina, params.TamanhoPagina, params.MaxPages, params.CacheDays, func(pageURL string, items []Contratacao) error {
		for _, item := range items {
			item.SourceURL = pageURL
			item.SourceRecord = contratacaoSourceRecord(item)
			out = append(out, item)
		}
		return nil
	})

	res := &ContratacoesResult{
		Contratacoes:   out,
		TotalRegistros: meta.TotalRegistros,
		TotalPaginas:   meta.TotalPaginas,
		NoContent:      meta.NoContent,
		Manifests:      meta.Manifests,
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

// ContratacoesPorPublicacao queries GET /contratacoes/publicacao across all pages
// (unless MaxPages is set), treating HTTP 204 as a legitimate empty result and
// preserving every page's coleta.Manifest.
func (c *Client) ContratacoesPorPublicacao(ctx context.Context, params ContratacoesParams) (*ContratacoesResult, error) {
	return c.fetchContratacoes(ctx, "/contratacoes/publicacao", params)
}

// ContratacoesPorAtualizacao queries GET /contratacoes/atualizacao across all pages
// (unless MaxPages is set), treating HTTP 204 as a legitimate empty result and
// preserving every page's coleta.Manifest.
func (c *Client) ContratacoesPorAtualizacao(ctx context.Context, params ContratacoesParams) (*ContratacoesResult, error) {
	return c.fetchContratacoes(ctx, "/contratacoes/atualizacao", params)
}

// Contratacao fetches a single procurement from
// GET /orgaos/{cnpj}/compras/{ano}/{sequencial}.
func (c *Client) Contratacao(ctx context.Context, ref CompraRef, cacheDays int) (*ContratacaoResult, error) {
	validRef, err := ref.Validate()
	if err != nil {
		return nil, err
	}

	rawURL := fmt.Sprintf("%s/orgaos/%s/compras/%d/%d",
		c.consultaBaseURL, validRef.CNPJ, validRef.Ano, validRef.Sequencial)

	var item Contratacao
	noContent, manifest, err := c.getJSONOrNoContent(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &item)
	if err != nil {
		return nil, err
	}
	if noContent {
		return &ContratacaoResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}

	item.SourceURL = rawURL
	if rec := contratacaoSourceRecord(item); rec != "" {
		item.SourceRecord = rec
	} else {
		item.SourceRecord = validRef.String()
	}

	return &ContratacaoResult{
		Contratacao: &item,
		SourceURL:   rawURL,
		Manifest:    manifest,
	}, nil
}

func contratacaoSourceRecord(c Contratacao) string {
	if c.NumeroControlePNCP != "" {
		return c.NumeroControlePNCP
	}
	if ref, err := c.Ref(); err == nil {
		return ref.String()
	}
	return ""
}
