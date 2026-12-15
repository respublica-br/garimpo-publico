package pncp

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

func (p AtasParams) queryValues() (url.Values, error) {
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("dataInicial", start)
	q.Set("dataFinal", end)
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

// Atas queries Price Registration Records from GET /atas across all pages
// (unless MaxPages is set), treating HTTP 204 as a legitimate empty result and
// preserving every page's coleta.Manifest.
func (c *Client) Atas(ctx context.Context, params AtasParams) (*AtasResult, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}

	var out []Ata
	endpoint := c.consultaBaseURL + "/atas"
	meta, err := paginateConsulta(ctx, c, endpoint, q, params.Pagina, params.TamanhoPagina, params.MaxPages, params.CacheDays, func(pageURL string, items []Ata) error {
		for _, item := range items {
			item.SourceURL = pageURL
			item.SourceRecord = ataSourceRecord(item)
			out = append(out, item)
		}
		return nil
	})

	res := &AtasResult{
		Atas:           out,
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

func (p ContratosParams) queryValues() (url.Values, error) {
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("dataInicial", start)
	q.Set("dataFinal", end)
	if cnpj := sanitizeDigits(p.CNPJOrgao); cnpj != "" {
		if len(cnpj) != 14 {
			return nil, fmt.Errorf("%w: cnpjOrgao must have 14 digits, got %q", ErrInvalidParams, p.CNPJOrgao)
		}
		q.Set("cnpjOrgao", cnpj)
	}
	addIfNonEmpty(q, "codigoUnidadeAdministrativa", p.CodigoUnidadeAdministrativa)
	if p.UsuarioID > 0 {
		q.Set("usuarioId", strconv.Itoa(p.UsuarioID))
	}
	return q, nil
}

// Contratos queries public contracts from GET /contratos across all pages
// (unless MaxPages is set), treating HTTP 204 as a legitimate empty result and
// preserving every page's coleta.Manifest.
func (c *Client) Contratos(ctx context.Context, params ContratosParams) (*ContratosResult, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}

	var out []Contrato
	endpoint := c.consultaBaseURL + "/contratos"
	meta, err := paginateConsulta(ctx, c, endpoint, q, params.Pagina, params.TamanhoPagina, params.MaxPages, params.CacheDays, func(pageURL string, items []Contrato) error {
		for _, item := range items {
			item.SourceURL = pageURL
			item.SourceRecord = contratoSourceRecord(item)
			out = append(out, item)
		}
		return nil
	})

	res := &ContratosResult{
		Contratos:      out,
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

func (p PCAParams) queryValues() (string, url.Values, error) {
	if p.AnoPCA <= 0 {
		return "", nil, fmt.Errorf("%w: anoPca must be positive", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("anoPca", strconv.Itoa(p.AnoPCA))
	addIfNonEmpty(q, "codigoClassificacaoSuperior", p.CodigoClassificacaoSuperior)

	path := "/pca/"
	if p.IDUsuario > 0 {
		path = "/pca/usuario"
		q.Set("idUsuario", strconv.Itoa(p.IDUsuario))
	}
	return path, q, nil
}

// PCA queries Annual Procurement Plans from GET /pca/ (or GET /pca/usuario when
// IDUsuario > 0) across all pages (unless MaxPages is set), treating HTTP 204 as
// a legitimate empty result and preserving every page's coleta.Manifest.
func (c *Client) PCA(ctx context.Context, params PCAParams) (*PCAResult, error) {
	path, q, err := params.queryValues()
	if err != nil {
		return nil, err
	}

	var out []PCA
	endpoint := c.consultaBaseURL + path
	meta, err := paginateConsulta(ctx, c, endpoint, q, params.Pagina, params.TamanhoPagina, params.MaxPages, params.CacheDays, func(pageURL string, items []PCA) error {
		for _, item := range items {
			if len(item.Itens) == 0 && len(item.Lista) > 0 {
				item.Itens = item.Lista
			}
			item.SourceURL = pageURL
			item.SourceRecord = pcaSourceRecord(item)
			out = append(out, item)
		}
		return nil
	})

	res := &PCAResult{
		PCAs:           out,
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

func ataSourceRecord(a Ata) string {
	if a.NumeroControlePNCPAta != "" {
		return a.NumeroControlePNCPAta
	}
	if a.NumeroControlePNCP != "" {
		return a.NumeroControlePNCP
	}
	if a.CNPJOrgao != "" || a.NumeroAtaRegistroPreco != "" {
		return fmt.Sprintf("%s/%s/%d", sanitizeDigits(a.CNPJOrgao), a.NumeroAtaRegistroPreco, a.AnoAta)
	}
	return ""
}

func contratoSourceRecord(c Contrato) string {
	if c.NumeroControlePNCP != "" {
		return c.NumeroControlePNCP
	}
	if c.OrgaoEntidade.CNPJ != "" || c.NumeroContratoEmpenho != "" {
		return fmt.Sprintf("%s/%s/%d", sanitizeDigits(c.OrgaoEntidade.CNPJ), c.NumeroContratoEmpenho, c.AnoContrato)
	}
	return ""
}

func pcaSourceRecord(p PCA) string {
	if p.IDPCAPNCP != "" {
		return p.IDPCAPNCP
	}
	if p.OrgaoEntidadeCNPJ != "" || p.CodigoUnidade != "" {
		return fmt.Sprintf("%s/%s/%d", sanitizeDigits(p.OrgaoEntidadeCNPJ), p.CodigoUnidade, p.AnoPCA)
	}
	return ""
}
