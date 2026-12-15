package camara

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ProposicoesParams configures query filters for GET /proposicoes.
type ProposicoesParams struct {
	IDs                    []int
	SiglaTipo              []string
	Numero                 []int
	Ano                    []int
	DataInicio             string
	DataFim                string
	DataApresentacaoInicio string
	DataApresentacaoFim    string
	IDDeputadoAutor        []int
	Keywords               []string
	Itens                  int
	Ordem                  string
	OrdenarPor             string
	CacheDays              int
}

func (p ProposicoesParams) queryString() string {
	q := url.Values{}
	addIntSlice(q, "id", p.IDs)
	addStringSlice(q, "siglaTipo", p.SiglaTipo)
	addIntSlice(q, "numero", p.Numero)
	addIntSlice(q, "ano", p.Ano)
	addIfNonEmpty(q, "dataInicio", p.DataInicio)
	addIfNonEmpty(q, "dataFim", p.DataFim)
	addIfNonEmpty(q, "dataApresentacaoInicio", p.DataApresentacaoInicio)
	addIfNonEmpty(q, "dataApresentacaoFim", p.DataApresentacaoFim)
	addIntSlice(q, "idDeputadoAutor", p.IDDeputadoAutor)
	addStringSlice(q, "keywords", p.Keywords)
	itens := p.Itens
	if itens <= 0 {
		itens = defaultPageItems
	}
	q.Set("itens", strconv.Itoa(itens))
	addIfNonEmpty(q, "ordem", p.Ordem)
	addIfNonEmpty(q, "ordenarPor", p.OrdenarPor)
	return q.Encode()
}

// Proposicao represents a legislative proposition from GET /proposicoes.
type Proposicao struct {
	ID               int    `json:"id"`
	URI              string `json:"uri"`
	SiglaTipo        string `json:"siglaTipo"`
	CodTipo          int    `json:"codTipo"`
	Numero           int    `json:"numero"`
	Ano              int    `json:"ano"`
	Ementa           string `json:"ementa"`
	DataApresentacao string `json:"dataApresentacao,omitempty"`
	SourceURL        string `json:"sourceUrl,omitempty"`
	SourceRecord     string `json:"sourceRecord,omitempty"`
}

// VotacoesParams configures query filters for GET /votacoes.
type VotacoesParams struct {
	IDs          []string
	IDProposicao []int
	IDEvento     []int
	IDOrgao      []int
	DataInicio   string
	DataFim      string
	Itens        int
	Ordem        string
	OrdenarPor   string
	CacheDays    int
}

func (p VotacoesParams) queryString() string {
	q := url.Values{}
	addStringSlice(q, "id", p.IDs)
	addIntSlice(q, "idProposicao", p.IDProposicao)
	addIntSlice(q, "idEvento", p.IDEvento)
	addIntSlice(q, "idOrgao", p.IDOrgao)
	addIfNonEmpty(q, "dataInicio", p.DataInicio)
	addIfNonEmpty(q, "dataFim", p.DataFim)
	itens := p.Itens
	if itens <= 0 {
		itens = defaultPageItems
	}
	q.Set("itens", strconv.Itoa(itens))
	addIfNonEmpty(q, "ordem", p.Ordem)
	addIfNonEmpty(q, "ordenarPor", p.OrdenarPor)
	return q.Encode()
}

// Votacao represents a voting event from GET /votacoes.
type Votacao struct {
	ID                  string `json:"id"`
	URI                 string `json:"uri"`
	Data                string `json:"data"`
	DataHoraRegistro    string `json:"dataHoraRegistro"`
	SiglaOrgao          string `json:"siglaOrgao"`
	URIOrgao            string `json:"uriOrgao"`
	URIEvento           string `json:"uriEvento"`
	ProposicaoObjeto    string `json:"proposicaoObjeto"`
	URIProposicaoObjeto string `json:"uriProposicaoObjeto"`
	Descricao           string `json:"descricao"`
	Aprovacao           *int   `json:"aprovacao"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// Proposicoes fetches and paginates GET /proposicoes via links[rel="next"] with
// cycle detection, returning source-faithful records and all page manifests.
func (c *Client) Proposicoes(ctx context.Context, params ProposicoesParams) ([]Proposicao, []coleta.Manifest, error) {
	startURL := fmt.Sprintf("%s/proposicoes?%s", c.baseURL, params.queryString())
	var out []Proposicao
	manifests, err := paginate(ctx, c.httpClient, startURL, coleta.FetchOptions{CacheDays: params.CacheDays}, func(pageURL string, items []Proposicao) error {
		for _, item := range items {
			item.SourceURL = pageURL
			item.SourceRecord = strconv.Itoa(item.ID)
			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, manifests, err
	}
	return out, manifests, nil
}

// Votacoes fetches and paginates GET /votacoes via links[rel="next"] with
// cycle detection, returning source-faithful records and all page manifests.
func (c *Client) Votacoes(ctx context.Context, params VotacoesParams) ([]Votacao, []coleta.Manifest, error) {
	startURL := fmt.Sprintf("%s/votacoes?%s", c.baseURL, params.queryString())
	var out []Votacao
	manifests, err := paginate(ctx, c.httpClient, startURL, coleta.FetchOptions{CacheDays: params.CacheDays}, func(pageURL string, items []Votacao) error {
		for _, item := range items {
			item.SourceURL = pageURL
			item.SourceRecord = item.ID
			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, manifests, err
	}
	return out, manifests, nil
}

func addIfNonEmpty(q url.Values, key, val string) {
	if strings.TrimSpace(val) != "" {
		q.Set(key, val)
	}
}

func addIntSlice(q url.Values, key string, vals []int) {
	if len(vals) == 0 {
		return
	}
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	q.Set(key, strings.Join(parts, ","))
}

func addStringSlice(q url.Values, key string, vals []string) {
	if len(vals) == 0 {
		return
	}
	q.Set(key, strings.Join(vals, ","))
}
