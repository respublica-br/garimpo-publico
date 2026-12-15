package senado

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type listaParlamentarEnvelope struct {
	ListaParlamentarEmExercicio struct {
		Parlamentares struct {
			Parlamentar FlexList[ParlamentarAtual] `json:"Parlamentar"`
		} `json:"Parlamentares"`
	} `json:"ListaParlamentarEmExercicio"`
}

type detalheParlamentarEnvelope struct {
	DetalheParlamentar struct {
		Parlamentar ParlamentarDetalhe `json:"Parlamentar"`
	} `json:"DetalheParlamentar"`
}

type filiacaoParlamentarEnvelope struct {
	FiliacaoParlamentar struct {
		Parlamentar struct {
			Codigo    string `json:"Codigo"`
			Nome      string `json:"Nome"`
			Filiacoes struct {
				Filiacao FlexList[Filiacao] `json:"Filiacao"`
			} `json:"Filiacoes"`
		} `json:"Parlamentar"`
	} `json:"FiliacaoParlamentar"`
}

type mandatoParlamentarEnvelope struct {
	MandatoParlamentar struct {
		Parlamentar struct {
			Codigo   string `json:"Codigo"`
			Nome     string `json:"Nome"`
			Mandatos struct {
				Mandato FlexList[Mandato] `json:"Mandato"`
			} `json:"Mandatos"`
		} `json:"Parlamentar"`
	} `json:"MandatoParlamentar"`
}

// SenadoresAtuais fetches /senador/lista/atual.json and validates both the
// minimum senator count floor (default 70) and uniqueness of CodigoParlamentar.
func (c *Client) SenadoresAtuais(ctx context.Context) (*SenadoresAtuaisResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.legisBaseURL + "/senador/lista/atual.json"
	var env listaParlamentarEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &env)
	if err != nil {
		return nil, err
	}

	rows := env.ListaParlamentarEmExercicio.Parlamentares.Parlamentar
	if len(rows) < c.minSenadores {
		return nil, fmt.Errorf("senado: cadastro atual incompleto (%d < %d)", len(rows), c.minSenadores)
	}

	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(row.IdentificacaoParlamentar.CodigoParlamentar)
		if id == "" {
			return nil, fmt.Errorf("senado: cadastro atual com CodigoParlamentar vazio")
		}
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("senado: CodigoParlamentar duplicado %q", id)
		}
		seen[id] = struct{}{}
	}

	return &SenadoresAtuaisResult{
		Senadores: []ParlamentarAtual(rows),
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// Senador fetches /senador/{codigo}.json.
func (c *Client) Senador(ctx context.Context, codigo string, cacheDays int) (*SenadorResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := validateCodigo(codigo)
	if err != nil {
		return nil, err
	}

	rawURL := c.legisBaseURL + "/senador/" + url.PathEscape(code) + ".json"
	var env detalheParlamentarEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(env.DetalheParlamentar.Parlamentar.IdentificacaoParlamentar.CodigoParlamentar) == "" {
		return nil, fmt.Errorf("senado: resposta invalida para senador %q", code)
	}

	return &SenadorResult{
		Parlamentar: env.DetalheParlamentar.Parlamentar,
		SourceURL:   rawURL,
		Manifest:    manifest,
	}, nil
}

// Filiacoes fetches /senador/{codigo}/filiacoes.json using FlexList.
func (c *Client) Filiacoes(ctx context.Context, codigo string, cacheDays int) (*FiliacoesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := validateCodigo(codigo)
	if err != nil {
		return nil, err
	}

	rawURL := c.legisBaseURL + "/senador/" + url.PathEscape(code) + "/filiacoes.json"
	var env filiacaoParlamentarEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, err
	}

	p := env.FiliacaoParlamentar.Parlamentar
	return &FiliacoesResult{
		Codigo:    p.Codigo,
		Nome:      p.Nome,
		Filiacoes: []Filiacao(p.Filiacoes.Filiacao),
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// Mandatos fetches /senador/{codigo}/mandatos.json using FlexList for Mandato and Exercicio.
func (c *Client) Mandatos(ctx context.Context, codigo string, cacheDays int) (*MandatosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := validateCodigo(codigo)
	if err != nil {
		return nil, err
	}

	rawURL := c.legisBaseURL + "/senador/" + url.PathEscape(code) + "/mandatos.json"
	var env mandatoParlamentarEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, err
	}

	p := env.MandatoParlamentar.Parlamentar
	return &MandatosResult{
		Codigo:    p.Codigo,
		Nome:      p.Nome,
		Mandatos:  []Mandato(p.Mandatos.Mandato),
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func validateCodigo(codigo string) (string, error) {
	code := strings.TrimSpace(codigo)
	if code == "" {
		return "", fmt.Errorf("senado: codigo do parlamentar vazio")
	}
	return code, nil
}
