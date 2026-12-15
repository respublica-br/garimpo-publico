package transporte

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	rabMatriculaAliases = []string{
		"MARCA", "MATRICULA", "NR MATRICULA", "NUMERO MATRICULA", "PREFIXO",
	}
	rabProprietarioAliases = []string{
		"PROPRIETARIO", "NM PROPRIETARIO", "NOME PROPRIETARIO", "RAZAO SOCIAL PROPRIETARIO",
	}
	rabCPFCNPJPropAliases = []string{
		"NR CNPJ CPF PROPRIETARIO", "CPF CNPJ PROPRIETARIO", "CNPJ CPF PROPRIETARIO",
		"CPF OU CNPJ PROPRIETARIO", "CPF CNPJ", "CNPJ CPF", "CPF OU CNPJ", "NR CNPJ CPF",
	}
	rabOperadorAliases = []string{
		"NM OPERADOR", "OPERADOR", "NOME OPERADOR", "RAZAO SOCIAL OPERADOR",
	}
	rabCPFCNPJOperAliases = []string{
		"NR CNPJ CPF OPERADOR", "CPF CNPJ OPERADOR", "CNPJ CPF OPERADOR", "CPF OU CNPJ OPERADOR",
	}
	rabModeloAliases = []string{
		"DS MODELO", "MODELO", "NM MODELO", "MODELO AERONAVE",
	}
	rabFabricanteAliases = []string{
		"NM FABRICANTE", "FABRICANTE", "CD FABRICANTE",
	}
	rabSerieAliases = []string{
		"NR SERIE", "NUMERO SERIE", "SERIE",
	}
	rabCategoriaAliases = []string{
		"CD CLS", "CLASSE", "CATEGORIA REGISTRO", "CD CATEGORIA", "CATEGORIA", "TP OPERACAO",
	}
	rabTipoICAOAliases = []string{
		"CD TIPO", "TIPO ICAO", "CODIGO ICAO", "DESIGNACAO ICAO",
	}
	rabAnoFabAliases = []string{
		"NR ANO FABRICACAO", "ANO FABRICACAO", "ANO FAB",
	}
	rabAssentosAliases = []string{
		"NR ASSENTOS", "ASSENTOS", "QT ASSENTOS", "NUMERO MAXIMO PASSAGEIROS", "PASSAGEIROS",
	}
	rabPMDAliases = []string{
		"NR PMD", "PMD", "PESO MAXIMO DECOLAGEM", "PMD KG",
	}
	rabUFAliases = []string{
		"SG UF", "UF", "UF PROPRIETARIO", "UF OPERADOR", "ESTADO",
	}
	rabSituacaoAliases = []string{
		"SITUACAO AERONAVEGABILIDADE", "SITUACAO", "SITUACAO MATRICULA", "STATUS", "CD INTERDICAO",
	}
	rabMotivoCancelAliases = []string{
		"DS MOTIVO CANCELAMENTO", "MOTIVO CANCELAMENTO",
	}
	rabDataMatriculaAliases = []string{
		"DT MATRICULA", "DATA MATRICULA", "DT REGISTRO", "DATA REGISTRO",
	}
	rabDataCancelAliases = []string{
		"DT CANCELAMENTO", "DATA CANCELAMENTO",
	}
	rabValidadeCVAAliases = []string{
		"DT VALIDADE CVA", "VALIDADE CVA", "DT VALIDADE IAM", "VALIDADE IAM",
	}
)

// ParseRAB streams ANAC RAB aircraft records from r, automatically detecting
// CSV or ZIP payloads.
func ParseRAB(r io.Reader, fn func(AeronaveRAB) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamReaderOrZIP(r, func(entry io.Reader, _ string) error {
		return streamCSV_RAB(entry, "", nil, fn)
	})
}

// ParseRABCSV streams ANAC RAB aircraft records directly from a CSV reader.
func ParseRABCSV(r io.Reader, fn func(AeronaveRAB) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamCSV_RAB(r, "", nil, fn)
}

// ParseRABZIP streams ANAC RAB aircraft records from a ZIP archive reader.
func ParseRABZIP(r io.ReaderAt, size int64, fn func(AeronaveRAB) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamZIPReader(r, size, func(entry io.Reader, _ string) error {
		return streamCSV_RAB(entry, "", nil, fn)
	})
}

// StreamRAB fetches and streams ANAC RAB aircraft records from the configured
// ANAC RAB endpoint, preserving coleta.Manifest provenance on each record.
func (c *Client) StreamRAB(ctx context.Context, fn func(AeronaveRAB) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	return c.StreamRABURL(ctx, c.RABURL(), 0, fn)
}

// StreamRABURL fetches and streams ANAC RAB aircraft records (CSV or ZIP) from
// an explicit URL, preserving coleta.Manifest provenance on each record.
func (c *Client) StreamRABURL(ctx context.Context, rawURL string, cacheDays int, fn func(AeronaveRAB) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: empty URL", ErrInvalidParams)
	}

	resp, err := c.fetchPayload(ctx, rawURL, LicenseANAC, "daily", cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	err = streamBytesOrZIP(resp.Body, func(r io.Reader, _ string) error {
		return streamCSV_RAB(r, rawURL, &resp.Manifest, fn)
	})
	if err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// RAB fetches and optionally filters ANAC RAB aircraft records.
func (c *Client) RAB(ctx context.Context, params RABParams) ([]AeronaveRAB, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	targetURL := strings.TrimSpace(params.URL)
	if targetURL == "" {
		targetURL = c.RABURL()
	}

	var out []AeronaveRAB
	manifest, err := c.StreamRABURL(ctx, targetURL, params.CacheDays, func(item AeronaveRAB) error {
		if !matchesRABFilter(params, item) {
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

func streamCSV_RAB(r io.Reader, sourceURL string, manifest *coleta.Manifest, fn func(AeronaveRAB) error) error {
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
		item := mapToAeronaveRAB(row, sourceURL, rowIdx)
		if manifest != nil {
			item.Manifest = *manifest
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func mapToAeronaveRAB(row csvRow, sourceURL string, rowIdx int) AeronaveRAB {
	matricula := normalizeMatricula(row.get(rabMatriculaAliases...))
	propDoc, propMasked := normalizeCPFCNPJ(row.get(rabCPFCNPJPropAliases...))
	operDoc, operMasked := normalizeCPFCNPJ(row.get(rabCPFCNPJOperAliases...))
	anoFab, _ := parseIntFlexible(row.get(rabAnoFabAliases...))
	assentos, _ := parseIntFlexible(row.get(rabAssentosAliases...))
	dtMatISO, dtMatRaw := normalizeDate(row.get(rabDataMatriculaAliases...))
	dtCancISO, dtCancRaw := normalizeDate(row.get(rabDataCancelAliases...))
	dtCVAISO, dtCVARaw := normalizeDate(row.get(rabValidadeCVAAliases...))

	return AeronaveRAB{
		Matricula:                    matricula,
		Proprietario:                 row.get(rabProprietarioAliases...),
		CPFCNPJProprietario:          propDoc,
		CPFCNPJProprietarioMascarado: propMasked,
		Operador:                     row.get(rabOperadorAliases...),
		CPFCNPJOperador:              operDoc,
		CPFCNPJOperadorMascarado:     operMasked,
		Modelo:                       row.get(rabModeloAliases...),
		Fabricante:                   row.get(rabFabricanteAliases...),
		NumeroSerie:                  row.get(rabSerieAliases...),
		Categoria:                    row.get(rabCategoriaAliases...),
		TipoICAO:                     strings.ToUpper(row.get(rabTipoICAOAliases...)),
		AnoFabricacao:                anoFab,
		Assentos:                     assentos,
		PesoMaximoDecolagem:          normalizeDecimalString(row.get(rabPMDAliases...)),
		UF:                           normalizeUF(row.get(rabUFAliases...)),
		Situacao:                     row.get(rabSituacaoAliases...),
		MotivoCancelamento:           row.get(rabMotivoCancelAliases...),
		DataMatricula:                dtMatISO,
		DataMatriculaRaw:             dtMatRaw,
		DataCancelamento:             dtCancISO,
		DataCancelamentoRaw:          dtCancRaw,
		ValidadeCVA:                  dtCVAISO,
		ValidadeCVARaw:               dtCVARaw,
		SourceURL:                    sourceURL,
		SourceRecord:                 firstNonEmpty(matricula, fmt.Sprintf("anac:rab:%d", rowIdx)),
	}
}

func matchesRABFilter(params RABParams, item AeronaveRAB) bool {
	if f := normalizeMatriculaKey(params.Matricula); strings.TrimSpace(params.Matricula) != "" {
		if f == "" || f != normalizeMatriculaKey(item.Matricula) {
			return false
		}
	}
	if strings.TrimSpace(params.CPFCNPJ) != "" {
		propMatch := matchesDocFilter(params.CPFCNPJ, item.CPFCNPJProprietario, item.CPFCNPJProprietarioMascarado)
		operMatch := matchesDocFilter(params.CPFCNPJ, item.CPFCNPJOperador, item.CPFCNPJOperadorMascarado)
		if !propMatch && !operMatch {
			return false
		}
	}
	if !matchesContainsFoldFilter(params.Proprietario, item.Proprietario) {
		return false
	}
	if !matchesContainsFoldFilter(params.Operador, item.Operador) {
		return false
	}
	if !matchesContainsFoldFilter(params.Modelo, item.Modelo) {
		return false
	}
	if !matchesContainsFoldFilter(params.Situacao, item.Situacao) {
		return false
	}
	if !matchesFoldFilter(params.UF, item.UF) {
		return false
	}
	return true
}
