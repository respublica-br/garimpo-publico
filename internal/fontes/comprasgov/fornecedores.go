package comprasgov

import (
	"context"
	"net/url"
	"strconv"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const fornecedorEndpoint = "/modulo-fornecedor/1_consultarFornecedor"

// FornecedoresParams configures query filters for GET /modulo-fornecedor/1_consultarFornecedor.
// Note: Compras.gov.br supplier registration is not an official sanctions database
// (use CEIS/CNEP via transparencia-cgu for sanctions).
type FornecedoresParams struct {
	NIFornecedor    string
	NomeFornecedor  string
	UF              string
	CodigoMunicipio int
	Ativo           *bool
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	CacheDays       int
}

func (p FornecedoresParams) queryValues() url.Values {
	q := url.Values{}
	addIfNonEmpty(q, "niFornecedor", p.NIFornecedor)
	addIfNonEmpty(q, "nomeFornecedor", p.NomeFornecedor)
	addIfNonEmpty(q, "uf", p.UF)
	addIfPositive(q, "codigoMunicipio", p.CodigoMunicipio)
	addIfBoolPtr(q, "ativo", p.Ativo)
	return q
}

// Fornecedor represents a supplier record from GET /modulo-fornecedor/1_consultarFornecedor.
type Fornecedor struct {
	IDFornecedor           int64  `json:"idFornecedor,omitempty"`
	NIFornecedor           string `json:"niFornecedor"`
	CNPJ                   string `json:"cnpj,omitempty"`
	CPF                    string `json:"cpf,omitempty"`
	NomeFornecedor         string `json:"nomeFornecedor"`
	TipoPessoa             string `json:"tipoPessoa,omitempty"`
	UF                     string `json:"uf,omitempty"`
	CodigoMunicipio        int    `json:"codigoMunicipio,omitempty"`
	NomeMunicipio          string `json:"nomeMunicipio,omitempty"`
	CodigoNaturezaJuridica string `json:"codigoNaturezaJuridica,omitempty"`
	NomeNaturezaJuridica   string `json:"nomeNaturezaJuridica,omitempty"`
	CodigoPorteEmpresa     int    `json:"codigoPorteEmpresa,omitempty"`
	PorteEmpresa           string `json:"porteEmpresa,omitempty"`
	Ativo                  bool   `json:"ativo"`
	DataHoraAtualizacao    string `json:"dataHoraAtualizacao,omitempty"`
	SourceURL              string `json:"sourceUrl,omitempty"`
	SourceRecord           string `json:"sourceRecord,omitempty"`
}

// Fornecedores fetches supplier records from GET /modulo-fornecedor/1_consultarFornecedor.
func (c *Client) Fornecedores(ctx context.Context, params FornecedoresParams) ([]Fornecedor, []coleta.Manifest, error) {
	var out []Fornecedor
	manifests, err := paginate(
		ctx,
		c,
		fornecedorEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[Fornecedor]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := item.NIFornecedor
				if rec == "" && item.IDFornecedor > 0 {
					rec = strconv.FormatInt(item.IDFornecedor, 10)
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
