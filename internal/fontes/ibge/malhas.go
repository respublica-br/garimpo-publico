package ibge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Malha fetches a territorial mesh from IBGE Malhas API v3 in GeoJSON,
// TopoJSON, or SVG format, validating the payload and preserving provenance.
func (c *Client) Malha(ctx context.Context, query MalhaQuery) (*MalhaResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	scope, err := normalizeMalhaScope(query.Scope)
	if err != nil {
		return nil, err
	}
	codigo, err := validatePathSegment("codigo", query.Codigo)
	if err != nil {
		return nil, err
	}
	formato, err := normalizeMalhaFormat(query.Formato)
	if err != nil {
		return nil, err
	}

	params := url.Values{}
	params.Set("formato", string(formato))
	if intra := strings.TrimSpace(query.Intrarregiao); intra != "" {
		params.Set("intrarregiao", intra)
	}
	if qual := strings.TrimSpace(query.Qualidade); qual != "" {
		params.Set("qualidade", qual)
	}

	rawURL := fmt.Sprintf(
		"%s/%s/%s?%s",
		c.malhasBaseURL,
		string(scope),
		url.PathEscape(codigo),
		params.Encode(),
	)

	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		Accept:    string(formato),
		CacheDays: query.CacheDays,
	})
	if err != nil {
		return nil, err
	}
	if err := validateMalhaPayload(formato, resp.Body); err != nil {
		return nil, err
	}

	return &MalhaResult{
		Scope:       scope,
		Codigo:      codigo,
		Formato:     formato,
		ContentType: string(formato),
		Data:        resp.Body,
		SourceURL:   rawURL,
		Manifest:    resp.Manifest,
	}, nil
}

func normalizeMalhaScope(scope MalhaScope) (MalhaScope, error) {
	raw := strings.ToLower(strings.TrimSpace(string(scope)))
	switch raw {
	case "pais", "paises":
		return MalhaPais, nil
	case "regiao", "regioes":
		return MalhaRegiao, nil
	case "uf", "ufs", "estado", "estados":
		return MalhaUF, nil
	case "municipio", "municipios":
		return MalhaMunicipio, nil
	case "mesorregiao", "mesorregioes":
		return MalhaMesorregiao, nil
	case "microrregiao", "microrregioes":
		return MalhaMicrorregiao, nil
	case "regiao-imediata", "regioes-imediatas":
		return MalhaRegiaoImediata, nil
	case "regiao-intermediaria", "regioes-intermediarias":
		return MalhaRegiaoIntermediaria, nil
	default:
		return "", fmt.Errorf("ibge: escopo de malha invalido %q", scope)
	}
}

func normalizeMalhaFormat(formato MalhaFormat) (MalhaFormat, error) {
	raw := strings.ToLower(strings.TrimSpace(string(formato)))
	switch MalhaFormat(raw) {
	case "", MalhaGeoJSON:
		return MalhaGeoJSON, nil
	case MalhaTopoJSON:
		return MalhaTopoJSON, nil
	case MalhaSVG:
		return MalhaSVG, nil
	default:
		return "", fmt.Errorf("ibge: formato de malha invalido %q", formato)
	}
}

func validateMalhaPayload(formato MalhaFormat, body []byte) error {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return fmt.Errorf("ibge: malha retornou payload vazio")
	}
	lower := bytes.ToLower(trimmed[:min(len(trimmed), 256)])
	if bytes.Contains(lower, []byte("<!doctype html")) || bytes.Contains(lower, []byte("<html")) {
		return fmt.Errorf("ibge: malha retornou HTML inesperado")
	}

	switch formato {
	case MalhaGeoJSON, MalhaTopoJSON:
		if trimmed[0] != '{' || !json.Valid(trimmed) {
			return fmt.Errorf("ibge: malha %s retornou JSON invalido", formato)
		}
	case MalhaSVG:
		if !bytes.Contains(bytes.ToLower(trimmed), []byte("<svg")) {
			return fmt.Errorf("ibge: malha SVG sem elemento <svg>")
		}
	}
	return nil
}
