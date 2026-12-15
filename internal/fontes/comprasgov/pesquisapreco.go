package comprasgov

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	pesquisaMaterialEndpoint = "/modulo-pesquisa-preco/1_consultarMaterial"
	pesquisaServicoEndpoint  = "/modulo-pesquisa-preco/3_consultarServico"
)

// PesquisaPrecosTipo selects between material (CATMAT) and service (CATSER) price research.
type PesquisaPrecosTipo string

const (
	// TipoMaterial queries material practiced prices (/modulo-pesquisa-preco/1_consultarMaterial).
	TipoMaterial PesquisaPrecosTipo = "material"

	// TipoServico queries service practiced prices (/modulo-pesquisa-preco/3_consultarServico).
	TipoServico PesquisaPrecosTipo = "servico"
)

// PesquisaPrecosParams configures query filters for the Pesquisa de Preço module.
// CodigoItemCatalogo is required because omitting it can cause the API to return 404.
type PesquisaPrecosParams struct {
	Tipo               PesquisaPrecosTipo
	CodigoItemCatalogo int
	Estado             string
	CodigoUASG         string
	CodigoMunicipio    int
	CodigoModalidade   int
	CodigoOrgao        int
	DataCompraInicio   string
	DataCompraFim      string
	Pagina             int
	TamanhoPagina      int
	MaxPages           int
	CacheDays          int
}

func (p PesquisaPrecosParams) endpoint() (string, error) {
	switch p.Tipo {
	case "", TipoMaterial:
		return pesquisaMaterialEndpoint, nil
	case TipoServico:
		return pesquisaServicoEndpoint, nil
	default:
		return "", fmt.Errorf("%w: %q (want %q or %q)", ErrInvalidPesquisaTipo, p.Tipo, TipoMaterial, TipoServico)
	}
}

func (p PesquisaPrecosParams) queryValues() url.Values {
	q := url.Values{}
	q.Set("codigoItemCatalogo", strconv.Itoa(p.CodigoItemCatalogo))
	addIfNonEmpty(q, "estado", strings.ToUpper(strings.TrimSpace(p.Estado)))
	addIfNonEmpty(q, "codigoUasg", p.CodigoUASG)
	addIfPositive(q, "codigoMunicipio", p.CodigoMunicipio)
	addIfPositive(q, "codigoModalidade", p.CodigoModalidade)
	addIfPositive(q, "codigoOrgao", p.CodigoOrgao)
	addIfNonEmpty(q, "dataCompraInicio", p.DataCompraInicio)
	addIfNonEmpty(q, "dataCompraFim", p.DataCompraFim)
	return q
}

// PrecoPraticado represents a practiced price record returned by Pesquisa de Preço.
type PrecoPraticado struct {
	IDCompra                  string  `json:"idCompra,omitempty"`
	IDItemCompra              int64   `json:"idItemCompra,omitempty"`
	CodigoItemCatalogo        int     `json:"codigoItemCatalogo"`
	DescricaoItem             string  `json:"descricaoItem,omitempty"`
	CodigoUnidadeFornecimento string  `json:"codigoUnidadeFornecimento,omitempty"`
	NomeUnidadeFornecimento   string  `json:"nomeUnidadeFornecimento,omitempty"`
	SiglaUnidadeMedida        string  `json:"siglaUnidadeMedida,omitempty"`
	NomeUnidadeMedida         string  `json:"nomeUnidadeMedida,omitempty"`
	Quantidade                float64 `json:"quantidade,omitempty"`
	PrecoUnitario             float64 `json:"precoUnitario"`
	ValorUnitario             float64 `json:"valorUnitario,omitempty"`
	CriterioJulgamento        string  `json:"criterioJulgamento,omitempty"`
	Forma                     string  `json:"forma,omitempty"`
	Modalidade                int     `json:"modalidade,omitempty"`
	NomeModalidade            string  `json:"nomeModalidade,omitempty"`
	CodigoUASG                string  `json:"codigoUasg,omitempty"`
	NomeUASG                  string  `json:"nomeUasg,omitempty"`
	CodigoOrgao               int     `json:"codigoOrgao,omitempty"`
	NomeOrgao                 string  `json:"nomeOrgao,omitempty"`
	Municipio                 string  `json:"municipio,omitempty"`
	Estado                    string  `json:"estado,omitempty"`
	NIFornecedor              string  `json:"niFornecedor,omitempty"`
	NomeFornecedor            string  `json:"nomeFornecedor,omitempty"`
	DataCompra                string  `json:"dataCompra,omitempty"`
	DataResultado             string  `json:"dataResultado,omitempty"`
	DataHoraAtualizacaoCompra string  `json:"dataHoraAtualizacaoCompra,omitempty"`
	SourceURL                 string  `json:"sourceUrl,omitempty"`
	SourceRecord              string  `json:"sourceRecord,omitempty"`
}

// PesquisaPrecos queries practiced prices from the Compras.gov.br Pesquisa de Preço
// module (not the frozen legacy Painel de Preços).
func (c *Client) PesquisaPrecos(ctx context.Context, params PesquisaPrecosParams) ([]PrecoPraticado, []coleta.Manifest, error) {
	if params.CodigoItemCatalogo <= 0 {
		return nil, nil, ErrMissingCatalogCode
	}
	endpoint, err := params.endpoint()
	if err != nil {
		return nil, nil, err
	}

	var out []PrecoPraticado
	manifests, err := paginate(
		ctx,
		c,
		endpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[PrecoPraticado]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := ""
				if item.IDItemCompra > 0 {
					rec = strconv.FormatInt(item.IDItemCompra, 10)
				} else if item.IDCompra != "" {
					rec = item.IDCompra
				}
				item.SourceRecord = fallbackRecordID(rec, page, i)
				out = append(out, item)
			}
			return nil
		},
	)
	if err != nil {
		return nil, manifests, err
	}
	return out, manifests, nil
}
