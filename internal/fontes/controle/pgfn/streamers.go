package pgfn

import (
	"bytes"
	"context"
	"fmt"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// StreamDividaAtiva downloads and streams a quarterly PGFN package (ZIP or CSV)
// for year, quarter (1..4), and base, returning the recorded coleta.Manifest.
func (c *Client) StreamDividaAtiva(ctx context.Context, year, quarter int, base Base, fn func(Inscricao) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	pkgURL, err := c.PackageURL(year, quarter, base)
	if err != nil {
		return coleta.Manifest{}, err
	}
	return c.streamURL(ctx, pkgURL, base, year, quarter, c.httpClient.HistoricalCacheDays(year), fn)
}

// StreamNaoPrevidenciario streams quarterly Dívida Ativa da União (Não Previdenciária) records.
func (c *Client) StreamNaoPrevidenciario(ctx context.Context, year, quarter int, fn func(Inscricao) error) (coleta.Manifest, error) {
	return c.StreamDividaAtiva(ctx, year, quarter, BaseNaoPrevidenciario, fn)
}

// StreamPrevidenciario streams quarterly Dívida Ativa Previdenciária records.
func (c *Client) StreamPrevidenciario(ctx context.Context, year, quarter int, fn func(Inscricao) error) (coleta.Manifest, error) {
	return c.StreamDividaAtiva(ctx, year, quarter, BasePrevidenciario, fn)
}

// StreamFGTS streams quarterly Dívida Ativa do FGTS records.
func (c *Client) StreamFGTS(ctx context.Context, year, quarter int, fn func(Inscricao) error) (coleta.Manifest, error) {
	return c.StreamDividaAtiva(ctx, year, quarter, BaseFGTS, fn)
}

// StreamURL downloads and streams a PGFN ZIP or CSV payload from an explicit URL.
func (c *Client) StreamURL(ctx context.Context, rawURL string, base Base, cacheDays int, fn func(Inscricao) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	if _, ok := baseZipStem(base); !ok {
		return coleta.Manifest{}, fmt.Errorf("%w: %q", ErrInvalidBase, base)
	}
	return c.streamURL(ctx, rawURL, base, 0, 0, cacheDays, fn)
}

func (c *Client) streamURL(ctx context.Context, rawURL string, base Base, year, quarter, cacheDays int, fn func(Inscricao) error) (coleta.Manifest, error) {
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   DataLicense,
		Frequency: "quarterly",
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return coleta.Manifest{}, fmt.Errorf("%w: %s", ErrPackageUnavailable, rawURL)
		}
		return coleta.Manifest{}, err
	}

	if len(resp.Body) >= 4 && bytes.Equal(resp.Body[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		if err := parseZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), base, year, quarter, rawURL, fn); err != nil {
			return resp.Manifest, err
		}
		return resp.Manifest, nil
	}

	if err := parseCSV(bytes.NewReader(resp.Body), base, year, quarter, rawURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}
