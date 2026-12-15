package ibge

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// IBGE7To6 converts a 7-digit IBGE municipality code (e.g. "3550308") into
// the 6-digit DATASUS municipality code (e.g. "355030") by dropping the check digit.
func IBGE7To6(code7 string) (string, error) {
	trimmed := strings.TrimSpace(code7)
	if len(trimmed) != 7 {
		return "", fmt.Errorf("ibge: codigo IBGE deve ter 7 digitos, obtido %q", code7)
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return "", fmt.Errorf("ibge: codigo IBGE invalido %q", code7)
		}
	}
	return trimmed[:6], nil
}

// Regioes fetches all Brazilian macro-regions from /regioes.
func (c *Client) Regioes(ctx context.Context) (*RegioesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.localidadesBaseURL + "/regioes"
	var rows []Regiao
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &rows)
	if err != nil {
		return nil, err
	}
	if err := validateLocalidadeItems("regioes", rows, func(r Regiao) (int, string) { return r.ID, r.Nome }); err != nil {
		return nil, err
	}

	return &RegioesResult{
		Regioes:   rows,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// UFs fetches all Brazilian Federative Units from /estados.
func (c *Client) UFs(ctx context.Context) (*UFsResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.localidadesBaseURL + "/estados"
	var rows []UF
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &rows)
	if err != nil {
		return nil, err
	}
	if err := validateLocalidadeItems("estados", rows, func(u UF) (int, string) { return u.ID, u.Nome }); err != nil {
		return nil, err
	}

	return &UFsResult{
		UFs:       rows,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// Municipios fetches all Brazilian municipalities from /municipios.
func (c *Client) Municipios(ctx context.Context) (*MunicipiosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.localidadesBaseURL + "/municipios"
	return c.fetchMunicipios(ctx, rawURL)
}

// MunicipiosPorUF fetches municipalities for a specific UF (sigla such as "SP"
// or IBGE code such as "35") from /estados/{UF}/municipios.
func (c *Client) MunicipiosPorUF(ctx context.Context, uf string) (*MunicipiosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	ufCode, err := normalizeUFParam(uf)
	if err != nil {
		return nil, err
	}

	rawURL := c.localidadesBaseURL + "/estados/" + url.PathEscape(ufCode) + "/municipios"
	return c.fetchMunicipios(ctx, rawURL)
}

func (c *Client) fetchMunicipios(ctx context.Context, rawURL string) (*MunicipiosResult, error) {
	var rows []Municipio
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &rows)
	if err != nil {
		return nil, err
	}
	if err := validateLocalidadeItems("municipios", rows, func(m Municipio) (int, string) { return m.ID, m.Nome }); err != nil {
		return nil, err
	}

	return &MunicipiosResult{
		Municipios: rows,
		SourceURL:  rawURL,
		Manifest:   manifest,
	}, nil
}

// Distritos fetches all Brazilian districts from /distritos.
func (c *Client) Distritos(ctx context.Context) (*DistritosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.localidadesBaseURL + "/distritos"
	var rows []Distrito
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &rows)
	if err != nil {
		return nil, err
	}
	if err := validateLocalidadeItems("distritos", rows, func(d Distrito) (int, string) { return d.ID, d.Nome }); err != nil {
		return nil, err
	}

	return &DistritosResult{
		Distritos: rows,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func validateLocalidadeItems[T any](kind string, rows []T, keyFn func(T) (int, string)) error {
	if len(rows) == 0 {
		return fmt.Errorf("ibge: %s retornou lista vazia", kind)
	}
	seen := make(map[int]struct{}, len(rows))
	for _, row := range rows {
		id, nome := keyFn(row)
		if id <= 0 {
			return fmt.Errorf("ibge: %s contem registro com id invalido %d", kind, id)
		}
		if strings.TrimSpace(nome) == "" {
			return fmt.Errorf("ibge: %s contem registro %d com nome vazio", kind, id)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("ibge: %s contem id duplicado %d", kind, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func normalizeUFParam(uf string) (string, error) {
	trimmed := strings.TrimSpace(uf)
	if trimmed == "" {
		return "", fmt.Errorf("ibge: uf vazia")
	}
	if strings.ContainsAny(trimmed, "/\\?# \t\r\n") || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("ibge: uf invalida %q", uf)
	}
	return strings.ToUpper(trimmed), nil
}
