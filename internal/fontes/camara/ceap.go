package camara

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	errSubCentPrecision = errors.New("camara: monetary value has sub-cent precision")

	requiredCEAPColumns = []string{
		"ideCadastro",
		"nuDeputadoId",
		"numAno",
		"numMes",
		"vlrLiquido",
		"ideDocumento",
		"txtDescricao",
	}
)

// UnattributedSummary counts CEAP rows without ideCadastro (e.g. party leadership expenses).
type UnattributedSummary struct {
	Records int   `json:"records"`
	Cents   int64 `json:"cents"`
}

// CEAPSummary holds coverage and provenance totals for an annual CEAP ingestion.
type CEAPSummary struct {
	Year              int                 `json:"year"`
	TotalRows         int                 `json:"totalRows"`
	AttributedRecords int                 `json:"attributedRecords"`
	AttributedCents   int64               `json:"attributedCents"`
	Unattributed      UnattributedSummary `json:"unattributed"`
	Manifest          coleta.Manifest     `json:"manifest"`
}

// CEAPRecord represents a single attributed row from an annual CEAP CSV archive.
type CEAPRecord struct {
	ID                        string `json:"id"`
	IdeCadastro               string `json:"ideCadastro"`
	MemberID                  string `json:"memberId"`
	NuDeputadoID              string `json:"nuDeputadoId"`
	Year                      int    `json:"year"`
	Month                     int    `json:"month"`
	Cents                     int64  `json:"cents"`
	Category                  string `json:"category"`
	CategoryCode              string `json:"categoryCode,omitempty"`
	PartyReported             string `json:"partyReported,omitempty"`
	State                     string `json:"state,omitempty"`
	Supplier                  string `json:"supplier,omitempty"`
	SupplierID                string `json:"supplierId,omitempty"`
	IssuedAt                  string `json:"issuedAt,omitempty"`
	DocumentID                string `json:"documentId,omitempty"`
	DocumentNumber            string `json:"documentNumber,omitempty"`
	DocumentType              string `json:"documentType,omitempty"`
	DocumentURL               string `json:"documentUrl,omitempty"`
	PortalURL                 string `json:"portalUrl"`
	GrossCents                *int64 `json:"grossCents,omitempty"`
	GrossAmountOriginal       string `json:"grossAmountOriginal,omitempty"`
	DisallowedCents           *int64 `json:"disallowedCents,omitempty"`
	DisallowedAmountOriginal  string `json:"disallowedAmountOriginal,omitempty"`
	RestitutionCents          *int64 `json:"restitutionCents,omitempty"`
	RestitutionAmountOriginal string `json:"restitutionAmountOriginal,omitempty"`
	RestitutionAt             string `json:"restitutionAt,omitempty"`
	Installment               string `json:"installment,omitempty"`
	Batch                     string `json:"batch,omitempty"`
	Reimbursement             string `json:"reimbursement,omitempty"`
	SourceURL                 string `json:"sourceUrl"`
	SourceRecord              string `json:"sourceRecord"`
}

// FetchCEAP downloads and parses the annual CEAP archive for year into memory.
// For large years, prefer StreamCEAP to process records as they are decoded.
func (c *Client) FetchCEAP(ctx context.Context, year int) ([]CEAPRecord, *CEAPSummary, error) {
	var records []CEAPRecord
	summary, err := c.StreamCEAP(ctx, year, func(rec CEAPRecord) error {
		records = append(records, rec)
		return nil
	})
	if err != nil {
		return nil, summary, err
	}
	return records, summary, nil
}

// StreamCEAP downloads Ano-{year}.csv.zip using coleta.Client.Get with
// HistoricalCacheDays(year), streams its UTF-8 BOM semicolon-delimited CSV,
// validates the column contract and competence, separates rows without
// ideCadastro into CEAPSummary.Unattributed, and invokes fn for each attributed row.
func (c *Client) StreamCEAP(ctx context.Context, year int, fn func(CEAPRecord) error) (*CEAPSummary, error) {
	sourceURL := fmt.Sprintf("%s/Ano-%d.csv.zip", c.cotasBaseURL, year)
	resp, err := c.httpClient.Get(ctx, sourceURL, coleta.FetchOptions{
		CacheDays: c.httpClient.HistoricalCacheDays(year),
	})
	if err != nil {
		return nil, err
	}

	zr, err := zip.NewReader(bytes.NewReader(resp.Body), int64(len(resp.Body)))
	if err != nil {
		return nil, fmt.Errorf("%w: open zip %s: %v", ErrCEAPContract, sourceURL, err)
	}

	var csvFiles []*zip.File
	for _, f := range zr.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			csvFiles = append(csvFiles, f)
		}
	}
	if len(csvFiles) != 1 {
		return nil, fmt.Errorf("%w: expected 1 CSV file in %s, found %d", ErrCEAPContract, sourceURL, len(csvFiles))
	}

	rc, err := csvFiles[0].Open()
	if err != nil {
		return nil, fmt.Errorf("camara: open CSV %q in %s: %w", csvFiles[0].Name, sourceURL, err)
	}
	defer rc.Close()

	br := bufio.NewReader(rc)
	if err := stripUTF8BOM(br); err != nil {
		return nil, fmt.Errorf("camara: read CSV header %s: %w", sourceURL, err)
	}

	reader := csv.NewReader(br)
	reader.Comma = ';'
	reader.ReuseRecord = true

	headerRow, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: %d", ErrEmptyCEAP, year)
		}
		return nil, fmt.Errorf("%w: read header in %s: %v", ErrCEAPContract, sourceURL, err)
	}

	headers := make([]string, len(headerRow))
	colIndex := make(map[string]int, len(headerRow))
	for i, h := range headerRow {
		clean := strings.TrimSpace(h)
		headers[i] = clean
		if _, exists := colIndex[clean]; !exists {
			colIndex[clean] = i
		}
	}

	for _, req := range requiredCEAPColumns {
		if _, ok := colIndex[req]; !ok {
			return nil, fmt.Errorf("%w: missing required column %q in %s", ErrCEAPContract, req, sourceURL)
		}
	}

	summary := &CEAPSummary{
		Year:     year,
		Manifest: resp.Manifest,
	}
	occurrences := make(map[string]int)

	for rowLine := 2; ; rowLine++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		fields, err := reader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("camara: read CSV row %d in %s: %w", rowLine, sourceURL, err)
		}
		summary.TotalRows++

		get := func(col string) string {
			idx, ok := colIndex[col]
			if !ok || idx >= len(fields) {
				return ""
			}
			return fields[idx]
		}

		amount, err := ParseCents(get("vlrLiquido"))
		if err != nil {
			return nil, fmt.Errorf("camara: row %d invalid vlrLiquido %q: %w", rowLine, get("vlrLiquido"), err)
		}

		actualYear, yearErr := strconv.Atoi(strings.TrimSpace(get("numAno")))
		month, monthErr := strconv.Atoi(strings.TrimSpace(get("numMes")))
		if yearErr != nil || monthErr != nil || actualYear != year || month < 1 || month > 12 {
			return nil, fmt.Errorf("%w: row %d has numAno=%q numMes=%q, want year=%d",
				ErrInvalidCompetence, rowLine, get("numAno"), get("numMes"), year)
		}

		ideCadastro := strings.TrimSpace(get("ideCadastro"))
		if ideCadastro == "" {
			summary.Unattributed.Records++
			summary.Unattributed.Cents += amount
			continue
		}

		fingerprint, err := hashCanonicalRow(headers, fields)
		if err != nil {
			return nil, fmt.Errorf("camara: hash row %d: %w", rowLine, err)
		}
		occurrences[fingerprint]++
		recordID := fmt.Sprintf("camara:%d:%s:%d", year, fingerprint, occurrences[fingerprint])

		grossOrig := get("vlrDocumento")
		grossCents, err := ParseAuxiliaryCents(grossOrig)
		if err != nil {
			return nil, fmt.Errorf("camara: row %d invalid vlrDocumento %q: %w", rowLine, grossOrig, err)
		}

		glosaOrig := get("vlrGlosa")
		disallowedCents, err := ParseAuxiliaryCents(glosaOrig)
		if err != nil {
			return nil, fmt.Errorf("camara: row %d invalid vlrGlosa %q: %w", rowLine, glosaOrig, err)
		}

		restOrig := get("vlrRestituicao")
		restitutionCents, err := ParseAuxiliaryCents(restOrig)
		if err != nil {
			return nil, fmt.Errorf("camara: row %d invalid vlrRestituicao %q: %w", rowLine, restOrig, err)
		}

		portalURL, err := ExpensePortalURL(get("nuDeputadoId"), get("txtNumero"), actualYear, month)
		if err != nil {
			return nil, fmt.Errorf("camara: row %d portal URL: %w", rowLine, err)
		}

		issuedAt, err := parseISODatePrefix(get("datEmissao"))
		if err != nil {
			return nil, fmt.Errorf("camara: row %d invalid datEmissao %q: %w", rowLine, get("datEmissao"), err)
		}

		rec := CEAPRecord{
			ID:                        recordID,
			IdeCadastro:               ideCadastro,
			MemberID:                  "camara:" + ideCadastro,
			NuDeputadoID:              strings.TrimSpace(get("nuDeputadoId")),
			Year:                      year,
			Month:                     month,
			Cents:                     amount,
			Category:                  get("txtDescricao"),
			CategoryCode:              get("numSubCota"),
			PartyReported:             strings.TrimSpace(get("sgPartido")),
			State:                     strings.TrimSpace(get("sgUF")),
			Supplier:                  get("txtFornecedor"),
			SupplierID:                strings.TrimSpace(get("txtCNPJCPF")),
			IssuedAt:                  issuedAt,
			DocumentID:                strings.TrimSpace(get("ideDocumento")),
			DocumentNumber:            strings.TrimSpace(get("txtNumero")),
			DocumentType:              strings.TrimSpace(get("indTipoDocumento")),
			DocumentURL:               officialURL(get("urlDocumento")),
			PortalURL:                 portalURL,
			GrossCents:                grossCents,
			GrossAmountOriginal:       strings.TrimSpace(grossOrig),
			DisallowedCents:           disallowedCents,
			DisallowedAmountOriginal:  strings.TrimSpace(glosaOrig),
			RestitutionCents:          restitutionCents,
			RestitutionAmountOriginal: strings.TrimSpace(restOrig),
			RestitutionAt:             strings.TrimSpace(get("datPagamentoRestituicao")),
			Installment:               strings.TrimSpace(get("numParcela")),
			Batch:                     strings.TrimSpace(get("numLote")),
			Reimbursement:             strings.TrimSpace(get("numRessarcimento")),
			SourceURL:                 sourceURL,
			SourceRecord:              strconv.Itoa(rowLine),
		}

		summary.AttributedRecords++
		summary.AttributedCents += amount

		if fn != nil {
			if err := fn(rec); err != nil {
				return nil, err
			}
		}
	}

	if summary.TotalRows == 0 {
		return nil, fmt.Errorf("%w: %d", ErrEmptyCEAP, year)
	}

	return summary, nil
}

// ExpensePortalURL builds the Câmara CEAP portal URL for a specific expense document.
func ExpensePortalURL(nuDeputadoID, txtNumero string, year, month int) (string, error) {
	memberID := strings.TrimSpace(nuDeputadoID)
	if !isASCIIDigits(memberID) {
		return "", fmt.Errorf("camara: invalid nuDeputadoId %q", nuDeputadoID)
	}
	if year <= 0 || month < 1 || month > 12 {
		return "", fmt.Errorf("camara: invalid period %d/%d", month, year)
	}

	period := fmt.Sprintf("%d/%d", month, year)
	params := url.Values{
		"cnpjFornecedor": {""},
		"dataFim":        {period},
		"dataInicio":     {period},
		"despesa":        {""},
		"filtroNivel1":   {"1"},
		"filtroNivel2":   {"2"},
		"filtroNivel3":   {"3"},
		"nomeFornecedor": {""},
		"nomeHospede":    {""},
		"nomePassageiro": {""},
		"nuDeputadoId":   {memberID},
		"numDocumento":   {strings.TrimSpace(txtNumero)},
		"sguf":           {""},
	}
	return "https://www.camara.leg.br/cota-parlamentar/sumarizado?" + params.Encode(), nil
}

// ParseCents parses a decimal monetary string (e.g. "123.45" or "-10.5") into
// exact integer cents without using floating-point arithmetic.
func ParseCents(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, errors.New("camara: empty monetary value")
	}

	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("camara: invalid monetary value %q", value)
	}

	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if hasDot && strings.Contains(fracPart, ".") {
		return 0, fmt.Errorf("camara: invalid monetary value %q", value)
	}
	if len(intPart)+len(fracPart) == 0 {
		return 0, fmt.Errorf("camara: invalid monetary value %q", value)
	}
	if !allDigitsOrEmpty(intPart) || !allDigitsOrEmpty(fracPart) {
		return 0, fmt.Errorf("camara: invalid monetary value %q", value)
	}

	if len(fracPart) > 2 {
		for i := 2; i < len(fracPart); i++ {
			if fracPart[i] != '0' {
				return 0, fmt.Errorf("%w: %q", errSubCentPrecision, value)
			}
		}
		fracPart = fracPart[:2]
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}

	var total int64
	for i := 0; i < len(intPart); i++ {
		d := int64(intPart[i] - '0')
		if total > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("camara: monetary value overflows int64: %q", value)
		}
		total = total*10 + d
	}
	for i := 0; i < 2; i++ {
		d := int64(fracPart[i] - '0')
		if total > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("camara: monetary value overflows int64: %q", value)
		}
		total = total*10 + d
	}

	if neg {
		return -total, nil
	}
	return total, nil
}

// ParseAuxiliaryCents parses an optional monetary string into exact integer cents.
// Empty strings and valid decimals with sub-cent fractions return nil without error
// so the caller can preserve the original string without rounding.
func ParseAuxiliaryCents(value string) (*int64, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	c, err := ParseCents(value)
	if err != nil {
		if errors.Is(err, errSubCentPrecision) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func stripUTF8BOM(br *bufio.Reader) error {
	bom, err := br.Peek(3)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, err = br.Discard(3)
		return err
	}
	return nil
}

func hashCanonicalRow(headers, fields []string) (string, error) {
	rowMap := make(map[string]string, len(headers))
	for i, h := range headers {
		val := ""
		if i < len(fields) {
			val = fields[i]
		}
		rowMap[h] = val
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rowMap); err != nil {
		return "", err
	}
	payload := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func parseISODatePrefix(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) < 10 {
		return "", fmt.Errorf("date %q too short", raw)
	}
	prefix := s[:10]
	if _, err := time.Parse("2006-01-02", prefix); err != nil {
		return "", err
	}
	return prefix, nil
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func allDigitsOrEmpty(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
