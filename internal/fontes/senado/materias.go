package senado

import (
	"context"
	"net/url"
	"strconv"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type pesquisaMateriasEnvelope struct {
	PesquisaBasicaMateria struct {
		Materias struct {
			Materia FlexList[Materia] `json:"Materia"`
		} `json:"Materias"`
	} `json:"PesquisaBasicaMateria"`
}

// Materias searches /materia/pesquisa/lista.json with the given query parameters.
func (c *Client) Materias(ctx context.Context, params MateriasParams) (*MateriasResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	q := url.Values{}
	if params.Sigla != "" {
		q.Set("sigla", params.Sigla)
	}
	if params.Numero != "" {
		q.Set("numero", params.Numero)
	}
	if params.Ano > 0 {
		q.Set("ano", strconv.Itoa(params.Ano))
	}
	if params.Tramitando != "" {
		q.Set("tramitando", params.Tramitando)
	}
	if params.CodigoParlamentar != "" {
		q.Set("codigoParlamentar", params.CodigoParlamentar)
	}
	if params.NomeAutor != "" {
		q.Set("nomeAutor", params.NomeAutor)
	}
	if params.DataInicio != "" {
		q.Set("dataInicio", params.DataInicio)
	}
	if params.DataFim != "" {
		q.Set("dataFim", params.DataFim)
	}
	if params.PalavraChave != "" {
		q.Set("palavraChave", params.PalavraChave)
	}

	rawURL := c.legisBaseURL + "/materia/pesquisa/lista.json"
	if encoded := q.Encode(); encoded != "" {
		rawURL += "?" + encoded
	}

	var env pesquisaMateriasEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: params.CacheDays}, &env)
	if err != nil {
		return nil, err
	}

	return &MateriasResult{
		Materias:  []Materia(env.PesquisaBasicaMateria.Materias.Materia),
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
