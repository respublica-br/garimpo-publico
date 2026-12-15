package economia

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Official BCB SGS (Sistema Gerenciador de Séries Temporais) series codes.
const (
	// SerieIPCA is BCB SGS 433: IPCA - Variação mensal (%) (IBGE).
	SerieIPCA = 433
	// SerieIPCA12Meses is BCB SGS 13522: IPCA - Acumulado 12 meses (%) (IBGE).
	SerieIPCA12Meses = 13522

	// SerieSELIC is BCB SGS 11: Taxa de juros - Selic diária (% a.d.).
	SerieSELIC = 11
	// SerieSELICMeta is BCB SGS 432: Taxa de juros - Meta Selic definida pelo Copom (% a.a.).
	SerieSELICMeta = 432
	// SerieSELICAnualizada is BCB SGS 1178: Taxa de juros - Selic anualizada base 252 (% a.a.).
	SerieSELICAnualizada = 1178
	// SerieSELICMensal is BCB SGS 4390: Taxa de juros - Selic acumulada no mês (% a.m.).
	SerieSELICMensal = 4390

	// SerieCDI is BCB SGS 12: Taxa de juros - CDI diária (% a.d.).
	SerieCDI = 12
	// SerieCDIAnualizada is BCB SGS 4389: Taxa de juros - CDI anualizada base 252 (% a.a.).
	SerieCDIAnualizada = 4389
	// SerieCDIMensal is BCB SGS 4391: Taxa de juros - CDI acumulada no mês (% a.m.).
	SerieCDIMensal = 4391

	// SeriePTAXVenda is BCB SGS 1: Taxa de câmbio - Livre - Dólar americano (venda) - diário.
	SeriePTAXVenda = 1
	// SeriePTAXCompra is BCB SGS 10813: Taxa de câmbio - Livre - Dólar americano (compra) - diário.
	SeriePTAXCompra = 10813
	// SeriePTAX is an alias for SeriePTAXVenda (BCB SGS 1).
	SeriePTAX = SeriePTAXVenda
)

// SerieQuery configures a BCB SGS time series request.
type SerieQuery struct {
	// Codigo is the numeric BCB SGS series identifier (e.g. SerieIPCA, SerieSELIC).
	Codigo int
	// DataInicial optionally filters observations on or after this date (DD/MM/YYYY).
	DataInicial time.Time
	// DataFinal optionally filters observations on or before this date (DD/MM/YYYY).
	DataFinal time.Time
	// Ultimos optionally requests only the last N observations (/dados/ultimos/{N}).
	// Cannot be combined with DataInicial or DataFinal.
	Ultimos int
	// CacheDays configures coleta local cache TTL in days (0 = always revalidate).
	CacheDays int
}

// PontoSGS represents a single observation in a BCB SGS time series.
type PontoSGS struct {
	Data     time.Time `json:"data"`
	DataRaw  string    `json:"dataRaw"`
	Valor    float64   `json:"valor"`
	ValorRaw string    `json:"valorRaw"`
	Valid    bool      `json:"valid"`
}

// SerieResult holds parsed BCB SGS time series points together with auditable provenance.
type SerieResult struct {
	Codigo    int             `json:"codigo"`
	Pontos    []PontoSGS      `json:"pontos"`
	SourceURL string          `json:"sourceUrl"`
	Manifest  coleta.Manifest `json:"manifest"`
}

// Serie fetches and parses any BCB SGS time series by code, preserving SourceURL
// and coleta.Manifest provenance.
func (c *Client) Serie(ctx context.Context, query SerieQuery) (*SerieResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL, err := c.buildSGSURL(query)
	if err != nil {
		return nil, err
	}

	var rawPoints []rawSGSPoint
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: query.CacheDays}, &rawPoints)
	if err != nil {
		return nil, err
	}

	pontos := make([]PontoSGS, 0, len(rawPoints))
	for i, rp := range rawPoints {
		pt, parseErr := parseSGSPoint(rp)
		if parseErr != nil {
			return nil, fmt.Errorf("economia: sgs serie %d row %d: %w", query.Codigo, i, parseErr)
		}
		pontos = append(pontos, pt)
	}

	return &SerieResult{
		Codigo:    query.Codigo,
		Pontos:    pontos,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// IPCA fetches the monthly IPCA variation series (BCB SGS 433).
func (c *Client) IPCA(ctx context.Context, query SerieQuery) (*SerieResult, error) {
	query.Codigo = SerieIPCA
	return c.Serie(ctx, query)
}

// SELIC fetches the daily SELIC rate series (BCB SGS 11).
func (c *Client) SELIC(ctx context.Context, query SerieQuery) (*SerieResult, error) {
	query.Codigo = SerieSELIC
	return c.Serie(ctx, query)
}

// CDI fetches the daily CDI rate series (BCB SGS 12).
func (c *Client) CDI(ctx context.Context, query SerieQuery) (*SerieResult, error) {
	query.Codigo = SerieCDI
	return c.Serie(ctx, query)
}

// PTAX fetches the daily USD PTAX sell exchange rate series (BCB SGS 1).
func (c *Client) PTAX(ctx context.Context, query SerieQuery) (*SerieResult, error) {
	query.Codigo = SeriePTAXVenda
	return c.Serie(ctx, query)
}

func (c *Client) buildSGSURL(query SerieQuery) (string, error) {
	if query.Codigo <= 0 {
		return "", fmt.Errorf("%w: codigo da serie SGS deve ser > 0, recebido %d", ErrInvalidParams, query.Codigo)
	}
	if query.Ultimos < 0 {
		return "", fmt.Errorf("%w: ultimos deve ser >= 0, recebido %d", ErrInvalidParams, query.Ultimos)
	}
	hasDates := !query.DataInicial.IsZero() || !query.DataFinal.IsZero()
	if query.Ultimos > 0 && hasDates {
		return "", fmt.Errorf("%w: ultimos nao pode ser combinado com dataInicial/dataFinal", ErrInvalidParams)
	}
	if !query.DataInicial.IsZero() && !query.DataFinal.IsZero() && query.DataFinal.Before(query.DataInicial) {
		return "", fmt.Errorf("%w: dataFinal (%s) anterior a dataInicial (%s)",
			ErrInvalidParams,
			query.DataFinal.Format("2006-01-02"),
			query.DataInicial.Format("2006-01-02"),
		)
	}

	params := url.Values{}
	params.Set("formato", "json")

	path := fmt.Sprintf("%s/dados/serie/bcdata.sgs.%d/dados", c.baseURL, query.Codigo)
	if query.Ultimos > 0 {
		path = fmt.Sprintf("%s/ultimos/%d", path, query.Ultimos)
	} else {
		if !query.DataInicial.IsZero() {
			params.Set("dataInicial", query.DataInicial.Format("02/01/2006"))
		}
		if !query.DataFinal.IsZero() {
			params.Set("dataFinal", query.DataFinal.Format("02/01/2006"))
		}
	}

	return path + "?" + params.Encode(), nil
}

type rawSGSPoint struct {
	Data  string         `json:"data"`
	Valor flexScalarText `json:"valor"`
}

type flexScalarText string

func (f *flexScalarText) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = flexScalarText(s)
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' || bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
		return fmt.Errorf("invalid scalar JSON value %s", string(trimmed))
	}
	*f = flexScalarText(string(trimmed))
	return nil
}

func parseSGSPoint(rp rawSGSPoint) (PontoSGS, error) {
	dataRaw := strings.TrimSpace(rp.Data)
	parsedDate, err := parseFlexibleDate(dataRaw)
	if err != nil {
		return PontoSGS{}, fmt.Errorf("%w: invalid date %q: %v", ErrInvalidRecord, rp.Data, err)
	}

	valorRaw := strings.TrimSpace(string(rp.Valor))
	val, valid, err := parseFlexibleFloat(valorRaw)
	if err != nil {
		return PontoSGS{}, fmt.Errorf("%w: invalid value %q: %v", ErrInvalidRecord, valorRaw, err)
	}

	return PontoSGS{
		Data:     parsedDate,
		DataRaw:  dataRaw,
		Valor:    val,
		ValorRaw: valorRaw,
		Valid:    valid,
	}, nil
}

func parseFlexibleDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	layouts := []string{
		"02/01/2006",
		"2006-01-02",
		"20060102",
		"2006-01",
		"01/2006",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date format %q", raw)
}

func parseFlexibleFloat(raw string) (float64, bool, error) {
	s := strings.TrimSpace(raw)
	if isSentinelValue(s) {
		return 0, false, nil
	}

	normalized := normalizeDecimalString(s)
	v, err := strconv.ParseFloat(normalized, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false, fmt.Errorf("invalid float %q", raw)
	}
	return v, true, nil
}

func isSentinelValue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "--", "...", "*", "na", "n/a", "null", "nan":
		return true
	default:
		return false
	}
}

func normalizeDecimalString(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")

	hasDot := strings.ContainsRune(s, '.')
	hasComma := strings.ContainsRune(s, ',')

	switch {
	case hasDot && hasComma:
		lastDot := strings.LastIndexByte(s, '.')
		lastComma := strings.LastIndexByte(s, ',')
		if lastComma > lastDot {
			// Brazilian style: 1.234,56
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			// US style: 1,234.56
			s = strings.ReplaceAll(s, ",", "")
		}
	case hasComma:
		if strings.Count(s, ",") == 1 {
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	case hasDot:
		if strings.Count(s, ".") > 1 {
			s = strings.ReplaceAll(s, ".", "")
		}
	}
	return s
}
