package transporte

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	frotaOrgaoAliases = []string{
		"ORGAO", "FONTE", "ORIGEM",
	}
	frotaAnoAliases = []string{
		"ANO", "ANO REFERENCIA", "NR ANO",
	}
	frotaMesAliases = []string{
		"MES", "MES REFERENCIA", "NR MES",
	}
	frotaCompetenciaAliases = []string{
		"COMPETENCIA", "ANO MES", "DATA REFERENCIA", "REFERENCIA",
	}
	frotaUFAliases = []string{
		"UF", "SIGLA UF", "SG UF", "ESTADO",
	}
	frotaMunicipioIBGEAliases = []string{
		"COD MUNICIPIO", "CD MUNICIPIO", "COD IBGE", "CODIGO IBGE",
		"COD MUNICIPIO IBGE", "CODIGO MUNICIPIO", "CODIGO MUNICIPIO IBGE",
		"MUNICIPIO IBGE", "IBGE", "CD MUN", "COD MUN", "CO MUNICIPIO",
	}
	frotaMunicipioAliases = []string{
		"MUNICIPIO", "NOM MUNICIPIO", "NOME MUNICIPIO", "NM MUNICIPIO", "CIDADE",
	}
	frotaTipoVeiculoAliases = []string{
		"TIPO VEICULO", "TIPO DE VEICULO", "TIPO", "CATEGORIA", "ESPECIE", "ESPECIE VEICULO",
	}
	frotaTotalAliases = []string{
		"TOTAL", "FROTA", "QUANTIDADE", "QTD", "QT VEICULOS", "TOTAL VEICULOS",
	}
)

var frotaMetadataKeys = func() map[string]struct{} {
	m := make(map[string]struct{})
	for _, list := range [][]string{
		frotaOrgaoAliases,
		frotaAnoAliases,
		frotaMesAliases,
		frotaCompetenciaAliases,
		frotaUFAliases,
		frotaMunicipioIBGEAliases,
		frotaMunicipioAliases,
		frotaTipoVeiculoAliases,
		frotaTotalAliases,
	} {
		for _, alias := range list {
			m[normalizeKey(alias)] = struct{}{}
		}
	}
	return m
}()

// ParseFrotaMunicipio streams municipal vehicle fleet records from r,
// automatically detecting CSV or ZIP payloads.
func ParseFrotaMunicipio(r io.Reader, fn func(FrotaMunicipio) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamReaderOrZIP(r, func(entry io.Reader, _ string) error {
		return streamCSV_Frota(entry, "", "", nil, fn)
	})
}

// ParseFrotaMunicipioCSV streams municipal vehicle fleet records directly from a CSV reader.
func ParseFrotaMunicipioCSV(r io.Reader, fn func(FrotaMunicipio) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamCSV_Frota(r, "", "", nil, fn)
}

// ParseFrotaMunicipioZIP streams municipal vehicle fleet records from a ZIP archive reader.
func ParseFrotaMunicipioZIP(r io.ReaderAt, size int64, fn func(FrotaMunicipio) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamZIPReader(r, size, func(entry io.Reader, _ string) error {
		return streamCSV_Frota(entry, "", "", nil, fn)
	})
}

// StreamFrotaMunicipio fetches and streams SENATRAN/DNIT municipal vehicle
// fleet records for optional ano and mes (pass 0, 0 for the latest snapshot),
// preserving coleta.Manifest provenance on each record.
func (c *Client) StreamFrotaMunicipio(ctx context.Context, ano, mes int, fn func(FrotaMunicipio) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	rawURL, err := c.FrotaMunicipioURL(ano, mes)
	if err != nil {
		return coleta.Manifest{}, err
	}
	var cacheDays int
	if ano > 0 {
		cacheDays = c.httpClient.HistoricalCacheDays(ano)
	}
	return c.StreamFrotaMunicipioURL(ctx, rawURL, "SENATRAN", cacheDays, fn)
}

// StreamFrotaMunicipioURL fetches and streams SENATRAN/DNIT municipal vehicle
// fleet records (CSV or ZIP) from an explicit URL, preserving coleta.Manifest provenance.
func (c *Client) StreamFrotaMunicipioURL(ctx context.Context, rawURL string, orgao string, cacheDays int, fn func(FrotaMunicipio) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: empty URL", ErrInvalidParams)
	}

	license := LicenseSENATRAN
	if strings.EqualFold(strings.TrimSpace(orgao), "DNIT") {
		license = LicenseDNIT
	}
	resp, err := c.fetchPayload(ctx, rawURL, license, "monthly", cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	err = streamBytesOrZIP(resp.Body, func(r io.Reader, _ string) error {
		return streamCSV_Frota(r, orgao, rawURL, &resp.Manifest, fn)
	})
	if err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// FrotaMunicipio fetches and optionally filters municipal vehicle fleet records.
func (c *Client) FrotaMunicipio(ctx context.Context, params FrotaParams) ([]FrotaMunicipio, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	defaultOrgao := strings.TrimSpace(params.Orgao)
	if defaultOrgao == "" {
		defaultOrgao = "SENATRAN"
	}

	targetURL := strings.TrimSpace(params.URL)
	cacheDays := params.CacheDays
	if targetURL == "" {
		var err error
		targetURL, err = c.frotaMunicipioURL(defaultOrgao, params.Ano, params.Mes)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
		if cacheDays == 0 && params.Ano > 0 {
			cacheDays = c.httpClient.HistoricalCacheDays(params.Ano)
		}
	}

	var out []FrotaMunicipio
	manifest, err := c.StreamFrotaMunicipioURL(ctx, targetURL, defaultOrgao, cacheDays, func(item FrotaMunicipio) error {
		if !matchesFrotaFilter(params, item) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

func streamCSV_Frota(r io.Reader, defaultOrgao, sourceURL string, manifest *coleta.Manifest, fn func(FrotaMunicipio) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		item := mapToFrotaMunicipio(row, defaultOrgao, sourceURL, rowIdx)
		if manifest != nil {
			item.Manifest = *manifest
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func mapToFrotaMunicipio(row csvRow, defaultOrgao, sourceURL string, rowIdx int) FrotaMunicipio {
	orgao := strings.ToUpper(firstNonEmpty(row.get(frotaOrgaoAliases...), strings.TrimSpace(defaultOrgao)))
	ano, _ := parseIntFlexible(row.get(frotaAnoAliases...))
	mes, _ := parseIntFlexible(row.get(frotaMesAliases...))
	competencia := row.get(frotaCompetenciaAliases...)
	if competencia == "" && ano > 0 {
		if mes > 0 {
			competencia = fmt.Sprintf("%04d-%02d", ano, mes)
		} else {
			competencia = fmt.Sprintf("%04d", ano)
		}
	}

	ibge := normalizeMunicipioIBGE(row.get(frotaMunicipioIBGEAliases...))
	uf := normalizeUF(row.get(frotaUFAliases...))
	municipio := row.get(frotaMunicipioAliases...)
	tipoVeiculo := row.get(frotaTipoVeiculoAliases...)
	total, hasTotal := parseIntFlexible(row.get(frotaTotalAliases...))

	var porTipo map[string]int
	var sumTipos int
	if tipoVeiculo == "" {
		for i, colKey := range row.headers {
			if colKey == "" || i >= len(row.fields) {
				continue
			}
			if _, isMeta := frotaMetadataKeys[colKey]; isMeta {
				continue
			}
			if count, ok := parseIntFlexible(row.fields[i]); ok {
				if porTipo == nil {
					porTipo = make(map[string]int)
				}
				porTipo[colKey] = count
				sumTipos += count
			}
		}
		if !hasTotal && len(porTipo) > 0 {
			total = sumTipos
		}
	}

	return FrotaMunicipio{
		Orgao:         orgao,
		Ano:           ano,
		Mes:           mes,
		Competencia:   competencia,
		UF:            uf,
		MunicipioIBGE: ibge,
		Municipio:     municipio,
		TipoVeiculo:   tipoVeiculo,
		Total:         total,
		PorTipo:       porTipo,
		SourceURL:     sourceURL,
		SourceRecord:  firstNonEmpty(ibge, municipio, fmt.Sprintf("frota:%d", rowIdx)),
	}
}

func matchesFrotaFilter(params FrotaParams, item FrotaMunicipio) bool {
	if !matchesFoldFilter(params.Orgao, item.Orgao) {
		return false
	}
	if !matchesFoldFilter(params.UF, item.UF) {
		return false
	}
	if !matchesIBGEFilter(params.MunicipioIBGE, item.MunicipioIBGE) {
		return false
	}
	if !matchesContainsFoldFilter(params.Municipio, item.Municipio) {
		return false
	}
	if tv := strings.TrimSpace(params.TipoVeiculo); tv != "" {
		if item.TipoVeiculo != "" {
			if normalizeKey(item.TipoVeiculo) != normalizeKey(tv) {
				return false
			}
		} else if len(item.PorTipo) > 0 {
			count, ok := item.PorTipo[normalizeKey(tv)]
			if !ok || count <= 0 {
				return false
			}
		} else {
			return false
		}
	}
	return true
}
