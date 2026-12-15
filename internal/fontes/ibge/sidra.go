package ibge

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// SIDRA queries IBGE Agregados API v3 and returns flattened values with query
// metadata (agregado, variável, período, nível) and coleta provenance preserved.
func (c *Client) SIDRA(ctx context.Context, query SIDRAQuery) (*SIDRAResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	norm, rawURL, err := c.buildSIDRAURL(query)
	if err != nil {
		return nil, err
	}

	var vars []SIDRAVariavel
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: query.CacheDays}, &vars)
	if err != nil {
		return nil, err
	}
	if len(vars) == 0 {
		return nil, fmt.Errorf("ibge: sidra retornou lista de variaveis vazia para agregado %s", norm.Agregado)
	}

	valores := flattenSIDRA(norm, vars)
	return &SIDRAResult{
		Agregado:      norm.Agregado,
		Variavel:      norm.Variavel,
		Periodos:      norm.Periodos,
		Nivel:         norm.Nivel,
		Localidades:   norm.Localidades,
		Classificacao: norm.Classificacao,
		Valores:       valores,
		Variaveis:     vars,
		SourceURL:     rawURL,
		Manifest:      manifest,
	}, nil
}

func (c *Client) buildSIDRAURL(query SIDRAQuery) (SIDRAQuery, string, error) {
	agregado, err := validatePathSegment("agregado", query.Agregado)
	if err != nil {
		return SIDRAQuery{}, "", err
	}
	periodos, err := validatePathSegment("periodos", query.Periodos)
	if err != nil {
		return SIDRAQuery{}, "", err
	}
	variavel, err := validatePathSegment("variavel", query.Variavel)
	if err != nil {
		return SIDRAQuery{}, "", err
	}

	nivel, locExpr, err := normalizeSIDRALocalidades(query.Nivel, query.Localidades)
	if err != nil {
		return SIDRAQuery{}, "", err
	}

	params := url.Values{}
	params.Set("localidades", locExpr)
	classif := strings.TrimSpace(query.Classificacao)
	if classif != "" {
		params.Set("classificacao", classif)
	}

	rawURL := fmt.Sprintf(
		"%s/%s/periodos/%s/variaveis/%s?%s",
		c.sidraBaseURL,
		url.PathEscape(agregado),
		url.PathEscape(periodos),
		url.PathEscape(variavel),
		params.Encode(),
	)

	return SIDRAQuery{
		Agregado:      agregado,
		Variavel:      variavel,
		Periodos:      periodos,
		Nivel:         nivel,
		Localidades:   locExpr,
		Classificacao: classif,
		CacheDays:     query.CacheDays,
	}, rawURL, nil
}

func normalizeSIDRALocalidades(rawNivel, rawLocs string) (string, string, error) {
	nivel := strings.ToUpper(strings.TrimSpace(rawNivel))
	locs := strings.TrimSpace(rawLocs)

	// Allow caller to pass "N6[3550308]" directly in Localidades when Nivel is empty.
	if nivel == "" && strings.Contains(locs, "[") && strings.HasSuffix(locs, "]") {
		openIdx := strings.IndexByte(locs, '[')
		prefix := strings.ToUpper(strings.TrimSpace(locs[:openIdx]))
		inner := strings.TrimSpace(locs[openIdx+1 : len(locs)-1])
		if prefix != "" && inner != "" {
			return prefix, prefix + "[" + inner + "]", nil
		}
	}

	if nivel == "" {
		return "", "", fmt.Errorf("ibge: nivel territorial SIDRA obrigatorio (ex: N1, N3, N6)")
	}
	if strings.ContainsAny(nivel, "[]/?# \t\r\n") {
		return "", "", fmt.Errorf("ibge: nivel territorial SIDRA invalido %q", rawNivel)
	}
	if locs == "" {
		locs = "all"
	}
	if strings.HasPrefix(strings.ToUpper(locs), nivel+"[") && strings.HasSuffix(locs, "]") {
		return nivel, nivel + locs[len(nivel):], nil
	}
	return nivel, nivel + "[" + locs + "]", nil
}

func flattenSIDRA(query SIDRAQuery, vars []SIDRAVariavel) []SIDRAValor {
	var out []SIDRAValor
	for _, v := range vars {
		varID := strings.TrimSpace(v.ID)
		if varID == "" {
			varID = query.Variavel
		}
		for _, res := range v.Resultados {
			for _, s := range res.Series {
				nivelID := strings.TrimSpace(s.Localidade.Nivel.ID)
				if nivelID == "" {
					nivelID = query.Nivel
				}
				periods := make([]string, 0, len(s.Serie))
				for p := range s.Serie {
					periods = append(periods, p)
				}
				slices.Sort(periods)
				for _, p := range periods {
					out = append(out, SIDRAValor{
						Agregado:       query.Agregado,
						VariavelID:     varID,
						Variavel:       v.Variavel,
						Unidade:        v.Unidade,
						Periodo:        p,
						NivelID:        nivelID,
						Nivel:          s.Localidade.Nivel.Nome,
						LocalidadeID:   s.Localidade.ID,
						LocalidadeNome: s.Localidade.Nome,
						Classificacoes: slices.Clone(res.Classificacoes),
						Valor:          s.Serie[p],
					})
				}
			}
		}
	}
	return out
}

func validatePathSegment(name, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("ibge: %s obrigatorio", name)
	}
	if strings.ContainsAny(trimmed, "/\\?# \t\r\n") || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("ibge: %s invalido %q", name, value)
	}
	return trimmed, nil
}
