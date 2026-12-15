package receitacnpj

import (
	"context"
	"fmt"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

// LookupCNPJ queries the Minha Receita API (or a custom self-hosted instance
// configured via WithMinhaReceitaBaseURL) for a single 14-character CNPJ.
//
// This method is intended exclusively for ad-hoc point lookups and enrichment,
// never for bulk ingestion. For full monthly datasets, use the Stream* methods.
func (c *Client) LookupCNPJ(ctx context.Context, rawCNPJ string) (*MinhaReceitaCNPJ, coleta.Manifest, error) {
	if c == nil || c.httpClient == nil {
		return nil, coleta.Manifest{}, ErrNilClient
	}

	parsed, err := identificadores.ParseFullCNPJ(rawCNPJ)
	if err != nil {
		return nil, coleta.Manifest{}, fmt.Errorf("%w: %w", ErrInvalidCNPJ, err)
	}

	lookupURL := c.MinhaReceitaURL(parsed.String())
	var out MinhaReceitaCNPJ
	manifest, err := c.httpClient.GetJSON(ctx, lookupURL, coleta.FetchOptions{
		License:   DataLicense,
		Frequency: DataFrequency,
	}, &out)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, coleta.Manifest{}, fmt.Errorf("%w: %s", ErrCNPJNotFound, parsed.String())
		}
		return nil, manifest, err
	}

	out.Manifest = manifest
	return &out, manifest, nil
}
