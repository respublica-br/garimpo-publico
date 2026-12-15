package senado

import (
	"context"
	"net/url"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type votacaoParlamentarEnvelope struct {
	VotacaoParlamentar struct {
		Parlamentar struct {
			Codigo   string `json:"Codigo"`
			Nome     string `json:"Nome"`
			Votacoes struct {
				Votacao FlexList[Votacao] `json:"Votacao"`
			} `json:"Votacoes"`
		} `json:"Parlamentar"`
	} `json:"VotacaoParlamentar"`
}

// VotacoesSenador fetches /senador/{codigo}/votacoes.json using FlexList.
func (c *Client) VotacoesSenador(ctx context.Context, codigo string, cacheDays int) (*VotacoesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := validateCodigo(codigo)
	if err != nil {
		return nil, err
	}

	rawURL := c.legisBaseURL + "/senador/" + url.PathEscape(code) + "/votacoes.json"
	var env votacaoParlamentarEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, err
	}

	p := env.VotacaoParlamentar.Parlamentar
	return &VotacoesResult{
		Codigo:    p.Codigo,
		Nome:      p.Nome,
		Votacoes:  []Votacao(p.Votacoes.Votacao),
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
