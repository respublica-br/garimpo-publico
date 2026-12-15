package comprasgov

import (
	"context"
	"net/url"
	"strconv"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const catserEndpoint = "/modulo-servico/6_consultarItemServico"

// CATSERParams configures query filters for GET /modulo-servico/6_consultarItemServico.
type CATSERParams struct {
	CodigoServico           int
	CodigoSecao             int
	CodigoDivisao           int
	CodigoGrupo             int
	CodigoClasse            int
	CodigoSubclasse         int
	CodigoCPC               int
	ExclusivoCentralCompras *bool
	StatusServico           *bool
	Pagina                  int
	TamanhoPagina           int
	MaxPages                int
	CacheDays               int
}

func (p CATSERParams) queryValues() url.Values {
	q := url.Values{}
	addIfPositive(q, "codigoServico", p.CodigoServico)
	addIfPositive(q, "codigoSecao", p.CodigoSecao)
	addIfPositive(q, "codigoDivisao", p.CodigoDivisao)
	addIfPositive(q, "codigoGrupo", p.CodigoGrupo)
	addIfPositive(q, "codigoClasse", p.CodigoClasse)
	addIfPositive(q, "codigoSubclasse", p.CodigoSubclasse)
	addIfPositive(q, "codigoCpc", p.CodigoCPC)
	addIfBoolPtr(q, "exclusivoCentralCompras", p.ExclusivoCentralCompras)
	addIfBoolPtr(q, "statusServico", p.StatusServico)
	return q
}

// CATSERItem represents a service catalog item from GET /modulo-servico/6_consultarItemServico.
type CATSERItem struct {
	CodigoSecao             int    `json:"codigoSecao"`
	NomeSecao               string `json:"nomeSecao"`
	CodigoDivisao           int    `json:"codigoDivisao"`
	NomeDivisao             string `json:"nomeDivisao"`
	CodigoGrupo             int    `json:"codigoGrupo"`
	NomeGrupo               string `json:"nomeGrupo"`
	CodigoClasse            int    `json:"codigoClasse"`
	NomeClasse              string `json:"nomeClasse"`
	CodigoSubclasse         int    `json:"codigoSubclasse"`
	NomeSubclasse           string `json:"nomeSubclasse"`
	CodigoServico           int    `json:"codigoServico"`
	NomeServico             string `json:"nomeServico"`
	CodigoCPC               int    `json:"codigoCpc"`
	ExclusivoCentralCompras bool   `json:"exclusivoCentralCompras"`
	StatusServico           bool   `json:"statusServico"`
	DataHoraAtualizacao     string `json:"dataHoraAtualizacao,omitempty"`
	SourceURL               string `json:"sourceUrl,omitempty"`
	SourceRecord            string `json:"sourceRecord,omitempty"`
}

// CATSER fetches service catalog items from GET /modulo-servico/6_consultarItemServico.
func (c *Client) CATSER(ctx context.Context, params CATSERParams) ([]CATSERItem, []coleta.Manifest, error) {
	var out []CATSERItem
	manifests, err := paginate(
		ctx,
		c,
		catserEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[CATSERItem]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := ""
				if item.CodigoServico > 0 {
					rec = strconv.Itoa(item.CodigoServico)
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
