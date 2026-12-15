package transporte

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	prfIDAliases = []string{
		"ID", "ID ACIDENTE", "CODIGO",
	}
	prfDataAliases = []string{
		"DATA INVERSA", "DATA", "DT ACIDENTE", "DATA ACIDENTE",
	}
	prfDiaSemanaAliases = []string{
		"DIA SEMANA", "DIA DA SEMANA",
	}
	prfHorarioAliases = []string{
		"HORARIO", "HORA", "HR ACIDENTE",
	}
	prfUFAliases = []string{
		"UF", "SIGLA UF", "SG UF",
	}
	prfBRAliases = []string{
		"BR", "RODOVIA", "NR BR",
	}
	prfKMAliases = []string{
		"KM", "NR KM",
	}
	prfMunicipioAliases = []string{
		"MUNICIPIO", "NOME MUNICIPIO", "NOM MUNICIPIO", "CIDADE",
	}
	prfMunicipioIBGEAliases = []string{
		"CODIGO IBGE", "COD IBGE", "MUNICIPIO IBGE", "COD MUNICIPIO", "CODIGO MUNICIPIO", "IBGE",
	}
	prfCausaAliases = []string{
		"CAUSA ACIDENTE", "CAUSA PRINCIPAL", "CAUSA",
	}
	prfTipoAcidenteAliases = []string{
		"TIPO ACIDENTE", "TIPO",
	}
	prfClassificacaoAliases = []string{
		"CLASSIFICACAO ACIDENTE", "CLASSIFICACAO",
	}
	prfFaseDiaAliases = []string{
		"FASE DIA", "FASE DO DIA",
	}
	prfSentidoViaAliases = []string{
		"SENTIDO VIA", "SENTIDO",
	}
	prfCondicaoMetAliases = []string{
		"CONDICAO METEREOLOGICA", "CONDICAO METEOROLOGICA", "CLIMA",
	}
	prfTipoPistaAliases = []string{
		"TIPO PISTA",
	}
	prfTracadoViaAliases = []string{
		"TRACADO VIA",
	}
	prfUsoSoloAliases = []string{
		"USO SOLO",
	}
	prfPessoasAliases = []string{
		"PESSOAS", "QT PESSOAS",
	}
	prfMortosAliases = []string{
		"MORTOS", "OBITOS", "QT MORTOS",
	}
	prfFeridosLevesAliases = []string{
		"FERIDOS LEVES", "QT FERIDOS LEVES",
	}
	prfFeridosGravesAliases = []string{
		"FERIDOS GRAVES", "QT FERIDOS GRAVES",
	}
	prfIlesosAliases = []string{
		"ILESOS", "QT ILESOS",
	}
	prfIgnoradosAliases = []string{
		"IGNORADOS", "QT IGNORADOS",
	}
	prfFeridosAliases = []string{
		"FERIDOS", "QT FERIDOS",
	}
	prfVeiculosAliases = []string{
		"VEICULOS", "QT VEICULOS",
	}
	prfLatitudeAliases = []string{
		"LATITUDE", "LAT",
	}
	prfLongitudeAliases = []string{
		"LONGITUDE", "LON", "LONG",
	}
	prfRegionalAliases = []string{
		"REGIONAL", "SUPERINTENDENCIA",
	}
	prfDelegaciaAliases = []string{
		"DELEGACIA",
	}
	prfUOPAliases = []string{
		"UOP",
	}
	prfTipoVeiculoAliases = []string{
		"TIPO VEICULO",
	}
	prfMarcaVeiculoAliases = []string{
		"MARCA", "MARCA VEICULO",
	}
	prfTipoEnvolvidoAliases = []string{
		"TIPO ENVOLVIDO",
	}
	prfEstadoFisicoAliases = []string{
		"ESTADO FISICO",
	}
)

// ParseAcidentesPRF streams PRF highway accident records from r, automatically
// detecting CSV or ZIP payloads.
func ParseAcidentesPRF(r io.Reader, fn func(AcidentePRF) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamReaderOrZIP(r, func(entry io.Reader, _ string) error {
		return streamCSV_PRF(entry, "", nil, fn)
	})
}

// ParseAcidentesPRFCSV streams PRF highway accident records directly from a CSV reader.
func ParseAcidentesPRFCSV(r io.Reader, fn func(AcidentePRF) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamCSV_PRF(r, "", nil, fn)
}

// ParseAcidentesPRFZIP streams PRF highway accident records from a ZIP archive reader.
func ParseAcidentesPRFZIP(r io.ReaderAt, size int64, fn func(AcidentePRF) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamZIPReader(r, size, func(entry io.Reader, _ string) error {
		return streamCSV_PRF(entry, "", nil, fn)
	})
}

// StreamAcidentesPRF fetches and streams PRF highway accident records for ano
// (and optional mes, 1..12 or 0 for annual consolidated data), preserving
// coleta.Manifest provenance on each record.
func (c *Client) StreamAcidentesPRF(ctx context.Context, ano, mes int, fn func(AcidentePRF) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	rawURL, err := c.PRFAcidentesURL(ano, mes)
	if err != nil {
		return coleta.Manifest{}, err
	}
	return c.StreamAcidentesPRFURL(ctx, rawURL, c.httpClient.HistoricalCacheDays(ano), fn)
}

// StreamAcidentesPRFURL fetches and streams PRF highway accident records (CSV or ZIP)
// from an explicit URL, preserving coleta.Manifest provenance on each record.
func (c *Client) StreamAcidentesPRFURL(ctx context.Context, rawURL string, cacheDays int, fn func(AcidentePRF) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: empty URL", ErrInvalidParams)
	}

	resp, err := c.fetchPayload(ctx, rawURL, LicensePRF, "monthly", cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	err = streamBytesOrZIP(resp.Body, func(r io.Reader, _ string) error {
		return streamCSV_PRF(r, rawURL, &resp.Manifest, fn)
	})
	if err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// AcidentesPRF fetches and optionally filters PRF highway accident records.
func (c *Client) AcidentesPRF(ctx context.Context, params PRFParams) ([]AcidentePRF, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	targetURL := strings.TrimSpace(params.URL)
	cacheDays := params.CacheDays
	if targetURL == "" {
		var err error
		targetURL, err = c.PRFAcidentesURL(params.Ano, params.Mes)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
		if cacheDays == 0 && params.Ano > 0 {
			cacheDays = c.httpClient.HistoricalCacheDays(params.Ano)
		}
	}

	var out []AcidentePRF
	manifest, err := c.StreamAcidentesPRFURL(ctx, targetURL, cacheDays, func(item AcidentePRF) error {
		if !matchesPRFFilter(params, item) {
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

func streamCSV_PRF(r io.Reader, sourceURL string, manifest *coleta.Manifest, fn func(AcidentePRF) error) error {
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
		item := mapToAcidentePRF(row, sourceURL, rowIdx)
		if manifest != nil {
			item.Manifest = *manifest
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func mapToAcidentePRF(row csvRow, sourceURL string, rowIdx int) AcidentePRF {
	id := row.get(prfIDAliases...)
	dataISO, dataRaw := normalizeDate(row.get(prfDataAliases...))
	pessoas, _ := parseIntFlexible(row.get(prfPessoasAliases...))
	mortos, _ := parseIntFlexible(row.get(prfMortosAliases...))
	feridosLeves, _ := parseIntFlexible(row.get(prfFeridosLevesAliases...))
	feridosGraves, _ := parseIntFlexible(row.get(prfFeridosGravesAliases...))
	ilesos, _ := parseIntFlexible(row.get(prfIlesosAliases...))
	ignorados, _ := parseIntFlexible(row.get(prfIgnoradosAliases...))
	feridos, hasFeridos := parseIntFlexible(row.get(prfFeridosAliases...))
	if !hasFeridos && (feridosLeves > 0 || feridosGraves > 0) {
		feridos = feridosLeves + feridosGraves
	}
	veiculos, _ := parseIntFlexible(row.get(prfVeiculosAliases...))

	return AcidentePRF{
		ID:                    id,
		Data:                  dataISO,
		DataRaw:               dataRaw,
		DiaSemana:             row.get(prfDiaSemanaAliases...),
		Horario:               row.get(prfHorarioAliases...),
		UF:                    normalizeUF(row.get(prfUFAliases...)),
		BR:                    normalizeBR(row.get(prfBRAliases...)),
		KM:                    normalizeDecimalString(row.get(prfKMAliases...)),
		Municipio:             row.get(prfMunicipioAliases...),
		MunicipioIBGE:         normalizeMunicipioIBGE(row.get(prfMunicipioIBGEAliases...)),
		CausaAcidente:         row.get(prfCausaAliases...),
		TipoAcidente:          row.get(prfTipoAcidenteAliases...),
		ClassificacaoAcidente: row.get(prfClassificacaoAliases...),
		FaseDia:               row.get(prfFaseDiaAliases...),
		SentidoVia:            row.get(prfSentidoViaAliases...),
		CondicaoMeteorologica: row.get(prfCondicaoMetAliases...),
		TipoPista:             row.get(prfTipoPistaAliases...),
		TracadoVia:            row.get(prfTracadoViaAliases...),
		UsoSolo:               row.get(prfUsoSoloAliases...),
		Pessoas:               pessoas,
		Mortos:                mortos,
		FeridosLeves:          feridosLeves,
		FeridosGraves:         feridosGraves,
		Ilesos:                ilesos,
		Ignorados:             ignorados,
		Feridos:               feridos,
		Veiculos:              veiculos,
		Latitude:              normalizeDecimalString(row.get(prfLatitudeAliases...)),
		Longitude:             normalizeDecimalString(row.get(prfLongitudeAliases...)),
		Regional:              row.get(prfRegionalAliases...),
		Delegacia:             row.get(prfDelegaciaAliases...),
		UOP:                   row.get(prfUOPAliases...),
		TipoVeiculo:           row.get(prfTipoVeiculoAliases...),
		MarcaVeiculo:          row.get(prfMarcaVeiculoAliases...),
		TipoEnvolvido:         row.get(prfTipoEnvolvidoAliases...),
		EstadoFisico:          row.get(prfEstadoFisicoAliases...),
		SourceURL:             sourceURL,
		SourceRecord:          firstNonEmpty(id, fmt.Sprintf("prf:acidente:%d", rowIdx)),
	}
}

func matchesPRFFilter(params PRFParams, item AcidentePRF) bool {
	if !matchesFoldFilter(params.UF, item.UF) {
		return false
	}
	if strings.TrimSpace(params.BR) != "" {
		if normalizeBR(params.BR) != item.BR {
			return false
		}
	}
	if !matchesContainsFoldFilter(params.Municipio, item.Municipio) {
		return false
	}
	if !matchesIBGEFilter(params.MunicipioIBGE, item.MunicipioIBGE) {
		return false
	}
	if !matchesContainsFoldFilter(params.Classificacao, item.ClassificacaoAcidente) {
		return false
	}
	return true
}
