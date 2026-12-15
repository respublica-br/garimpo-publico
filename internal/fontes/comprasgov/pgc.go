package comprasgov

import (
	"context"
	"net/url"
	"strconv"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const pgcEndpoint = "/modulo-pgc/1_consultarPgcDetalhe"

// PGCParams configures query filters for GET /modulo-pgc/1_consultarPgcDetalhe.
type PGCParams struct {
	Orgao               string
	AnoPCAProjetoCompra int
	CodigoUASG          string
	CodigoItem          int
	Pagina              int
	TamanhoPagina       int
	MaxPages            int
	CacheDays           int
}

func (p PGCParams) queryValues() url.Values {
	q := url.Values{}
	addIfNonEmpty(q, "orgao", p.Orgao)
	addIfPositive(q, "anoPcaProjetoCompra", p.AnoPCAProjetoCompra)
	addIfNonEmpty(q, "codigoUasg", p.CodigoUASG)
	addIfPositive(q, "codigoItem", p.CodigoItem)
	return q
}

// PGCItem represents a procurement planning item from GET /modulo-pgc/1_consultarPgcDetalhe.
type PGCItem struct {
	IDContratacaoPNCP     string  `json:"idContratacaoPncp,omitempty"`
	NumeroControlePNCPPCA string  `json:"numeroControlePncpPca,omitempty"`
	Orgao                 string  `json:"orgao,omitempty"`
	NomeOrgao             string  `json:"nomeOrgao,omitempty"`
	CodigoUASG            string  `json:"codigoUasg,omitempty"`
	NomeUASG              string  `json:"nomeUasg,omitempty"`
	AnoPCAProjetoCompra   int     `json:"anoPcaProjetoCompra"`
	NumeroDFD             string  `json:"numeroDfd,omitempty"`
	CategoriaItem         string  `json:"categoriaItem,omitempty"`
	CodigoItem            int     `json:"codigoItem,omitempty"`
	DescricaoItem         string  `json:"descricaoItem,omitempty"`
	UnidadeFornecimento   string  `json:"unidadeFornecimento,omitempty"`
	QuantidadeEstimada    float64 `json:"quantidadeEstimada,omitempty"`
	ValorUnitarioEstimado float64 `json:"valorUnitarioEstimado,omitempty"`
	ValorTotalEstimado    float64 `json:"valorTotalEstimado,omitempty"`
	DataDesejada          string  `json:"dataDesejada,omitempty"`
	DataHoraAtualizacao   string  `json:"dataHoraAtualizacao,omitempty"`
	SourceURL             string  `json:"sourceUrl,omitempty"`
	SourceRecord          string  `json:"sourceRecord,omitempty"`
}

// PGC fetches Annual Procurement Plan (PCA/PGC) items from GET /modulo-pgc/1_consultarPgcDetalhe.
func (c *Client) PGC(ctx context.Context, params PGCParams) ([]PGCItem, []coleta.Manifest, error) {
	var out []PGCItem
	manifests, err := paginate(
		ctx,
		c,
		pgcEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[PGCItem]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := item.IDContratacaoPNCP
				if rec == "" {
					rec = item.NumeroControlePNCPPCA
				}
				if rec == "" && item.CodigoItem > 0 {
					rec = strconv.Itoa(item.CodigoItem)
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
