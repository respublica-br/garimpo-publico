package educacao

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ParseFNDERepassesCSV streams semicolon-delimited FNDE transfer CSV rows
// (PNAE, PNATE, or PDDE) from r and invokes fn for each parsed record with
// exact int64 centavos and provenance.
func ParseFNDERepassesCSV(r io.Reader, programa ProgramaFNDE, opts ParseOptions, fn func(RepasseFNDE) error) error {
	if r == nil {
		return fmt.Errorf("%w: reader must not be nil", ErrInvalidParams)
	}
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	prog, err := ParseProgramaFNDE(string(programa))
	if err != nil {
		return err
	}

	reader, err := newCSVRowReader(r, opts.Encoding)
	if err != nil {
		return err
	}

	for {
		row, ok, err := reader.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}

		repasse, err := parseRepasseFNDERow(row, prog, opts)
		if err != nil {
			return err
		}
		if repasse.Entidade == "" && repasse.CNPJ == "" && repasse.CodigoIBGE == "" && repasse.Municipio == "" && repasse.ValorRaw == "" && repasse.ValorCents == 0 {
			continue
		}
		if err := fn(repasse); err != nil {
			return err
		}
	}
}

// ParseFNDERepassesZIP streams FNDE transfer CSV file(s) inside a ZIP archive
// provided by r and size, invoking fn for each parsed record.
func ParseFNDERepassesZIP(r io.ReaderAt, size int64, programa ProgramaFNDE, opts ParseOptions, fn func(RepasseFNDE) error) error {
	if r == nil || size <= 0 {
		return fmt.Errorf("%w: ZIP reader and positive size are required", ErrInvalidParams)
	}
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	prog, err := ParseProgramaFNDE(string(programa))
	if err != nil {
		return err
	}

	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: open ZIP archive: %v", ErrInvalidCSV, err)
	}

	prefixes := []string{strings.ToLower(string(prog)), "repasse", "fnde"}
	return streamZIPFiles(zr, prefixes, func(entryName string, rc io.Reader) error {
		entryOpts := opts
		if entryOpts.Arquivo == "" {
			entryOpts.Arquivo = entryName
		}
		return ParseFNDERepassesCSV(rc, prog, entryOpts, fn)
	})
}

// AggregateFNDERepassesPorMunicipio streams FNDE transfer CSV rows from r,
// applying optional filters from filter, and returns per-municipality summaries
// sorted by CodigoIBGE alongside total transfer count and total centavos.
func AggregateFNDERepassesPorMunicipio(r io.Reader, programa ProgramaFNDE, opts ParseOptions, filter FNDEQuery) ([]ResumoMunicipalFNDE, int, int64, error) {
	prog, err := ParseProgramaFNDE(string(programa))
	if err != nil {
		return nil, 0, 0, err
	}
	acc := newFNDEMunicipioAccumulator(filter)
	if err := ParseFNDERepassesCSV(r, prog, opts, acc.add); err != nil {
		return nil, 0, 0, err
	}
	return acc.results(), acc.totalRepasses, acc.totalValorCents, nil
}

// StreamFNDERepasses fetches an FNDE transfer dataset (CSV or ZIP) via coleta,
// streams records matching query, and returns the coleta.Manifest.
func (c *Client) StreamFNDERepasses(ctx context.Context, query FNDEQuery, fn func(RepasseFNDE) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	prog, err := ParseProgramaFNDE(string(query.Programa))
	if err != nil {
		return coleta.Manifest{}, err
	}

	targetURL := strings.TrimSpace(query.URL)
	if targetURL == "" {
		if query.Ano <= 0 {
			return coleta.Manifest{}, fmt.Errorf("%w: Ano or URL is required for FNDE %s", ErrInvalidParams, prog)
		}
		targetURL = c.FNDERepasseURL(prog, query.Ano)
	}

	resp, err := c.fetchPayload(ctx, targetURL, query.Ano, query.CacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}

	manifest := resp.Manifest
	opts := ParseOptions{
		Exercicio: query.Ano,
		SourceURL: targetURL,
		Manifest:  &manifest,
	}

	filter := normalizeFNDEFilter(query)
	emit := func(repasse RepasseFNDE) error {
		if !matchesFNDEFilter(repasse, filter) {
			return nil
		}
		return fn(repasse)
	}

	if looksLikeZIP(resp.Body) {
		if err := ParseFNDERepassesZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), prog, opts, emit); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseFNDERepassesCSV(bytes.NewReader(resp.Body), prog, opts, emit); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// FNDERepasses fetches and returns FNDE transfer records matching query,
// including total value in centavos and coleta provenance.
func (c *Client) FNDERepasses(ctx context.Context, query FNDEQuery) (*FNDERepassesResult, error) {
	var repasses []RepasseFNDE
	var totalCents int64
	manifest, err := c.StreamFNDERepasses(ctx, query, func(r RepasseFNDE) error {
		repasses = append(repasses, r)
		totalCents += r.ValorCents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &FNDERepassesResult{
		Repasses:        repasses,
		TotalValorCents: totalCents,
		Manifest:        manifest,
		SourceURL:       manifest.URL,
	}, nil
}

// FNDERepassesPorMunicipio fetches FNDE transfer records in streaming mode and
// aggregates transfers and centavos by IBGE municipality.
func (c *Client) FNDERepassesPorMunicipio(ctx context.Context, query FNDEQuery) (*FNDEMunicipiosResult, error) {
	acc := newFNDEMunicipioAccumulator(query)
	manifest, err := c.StreamFNDERepasses(ctx, query, acc.add)
	if err != nil {
		return nil, err
	}
	return &FNDEMunicipiosResult{
		Municipios:      acc.results(),
		TotalRepasses:   acc.totalRepasses,
		TotalValorCents: acc.totalValorCents,
		Manifest:        manifest,
		SourceURL:       manifest.URL,
	}, nil
}

func parseRepasseFNDERow(row CSVRow, programa ProgramaFNDE, opts ParseOptions) (RepasseFNDE, error) {
	ano := parseOptionalInt(FirstField(row, "ANO", "NU_ANO", "AN_EXERCICIO", "EXERCICIO", "ANO_REPASSE"))
	if ano == 0 {
		ano = opts.Exercicio
	}

	custeioRaw := FirstField(row, "VL_CUSTEIO", "VALOR_CUSTEIO", "VR_CUSTEIO")
	custeioCents, custeioValid, err := ParseCents(custeioRaw)
	if err != nil {
		return RepasseFNDE{}, fmt.Errorf("parse custeio: %w", err)
	}

	capitalRaw := FirstField(row, "VL_CAPITAL", "VALOR_CAPITAL", "VR_CAPITAL")
	capitalCents, capitalValid, err := ParseCents(capitalRaw)
	if err != nil {
		return RepasseFNDE{}, fmt.Errorf("parse capital: %w", err)
	}

	valorRaw := FirstField(row, "VL_REPASSE", "VR_REPASSE", "VL_PAGO", "VALOR_PAGO", "VL_TOTAL", "VALOR_REPASSE", "VALOR")
	valorCents, valorValid, err := ParseCents(valorRaw)
	if err != nil {
		return RepasseFNDE{}, fmt.Errorf("parse valor: %w", err)
	}
	if !valorValid && (custeioValid || capitalValid) {
		valorCents = custeioCents + capitalCents
		valorRaw = FormatCents(valorCents)
	}

	return RepasseFNDE{
		Programa:          programa,
		Ano:               ano,
		Mes:               parseOptionalInt(FirstField(row, "MES", "NU_MES", "ME_REPASSE", "MES_REPASSE")),
		Parcela:           FirstField(row, "PARCELA", "NU_PARCELA", "NR_PARCELA"),
		DataPagamento:     FirstField(row, "DT_PAGAMENTO", "DATA_PAGAMENTO", "DT_REPASSE", "DATA_REPASSE"),
		OrdemBancaria:     FirstField(row, "ORDEM_BANCARIA", "NU_OB", "NR_OB", "NU_ORDEM_BANCARIA"),
		UF:                strings.ToUpper(FirstField(row, "SG_UF", "UF")),
		CodigoIBGE:        normalizeCodigoIBGE(FirstField(row, "CO_MUNICIPIO_IBGE", "COD_MUNICIPIO_IBGE", "CO_MUNICIPIO", "CD_MUNICIPIO", "IBGE", "CODIGO_IBGE")),
		Municipio:         FirstField(row, "NO_MUNICIPIO", "NM_MUNICIPIO", "MUNICIPIO"),
		CNPJ:              normalizeCNPJ(FirstField(row, "NU_CNPJ", "NR_CNPJ", "CNPJ_ENTIDADE", "CNPJ_UEX", "CNPJ")),
		Entidade:          FirstField(row, "NO_ENTIDADE", "NM_ENTIDADE", "NOME_ENTIDADE", "ENTIDADE", "NO_UEX", "RAZAO_SOCIAL"),
		Esfera:            FirstField(row, "ESFERA_GOVERNO", "ESFERA", "TP_ENTIDADE", "TIPO_ENTIDADE"),
		CodigoINEP:        digitsOnlyOrRaw(FirstField(row, "CO_ESCOLA", "CO_ENTIDADE", "COD_INEP", "CODIGO_INEP")),
		Escola:            FirstField(row, "NO_ESCOLA", "NOME_ESCOLA", "ESCOLA"),
		Modalidade:        FirstField(row, "MODALIDADE_ENSINO", "DS_MODALIDADE", "MODALIDADE", "ETAPA_ENSINO", "ETAPA"),
		Destinacao:        FirstField(row, "DESTINACAO", "DS_DESTINACAO", "PROGRAMA_ACAO", "ACAO"),
		AlunosAtendidos:   parseOptionalInt(FirstField(row, "ALUNOS_ATENDIDOS", "QT_ALUNOS", "NU_ALUNOS", "QTD_ALUNOS")),
		ValorCusteioCents: custeioCents,
		ValorCapitalCents: capitalCents,
		ValorCents:        valorCents,
		ValorRaw:          valorRaw,
		Proveniencia: Proveniencia{
			Fonte:     "FNDE",
			Conjunto:  string(programa),
			Exercicio: ano,
			SourceURL: opts.SourceURL,
			Arquivo:   opts.Arquivo,
			Manifest:  opts.Manifest,
		},
	}, nil
}

func normalizeFNDEFilter(q FNDEQuery) FNDEQuery {
	q.CodigoIBGE = normalizeCodigoIBGE(q.CodigoIBGE)
	q.UF = strings.ToUpper(strings.TrimSpace(q.UF))
	q.CNPJ = normalizeCNPJ(q.CNPJ)
	return q
}

func matchesFNDEFilter(r RepasseFNDE, f FNDEQuery) bool {
	if f.CodigoIBGE != "" && r.CodigoIBGE != f.CodigoIBGE {
		return false
	}
	if f.UF != "" && !strings.EqualFold(r.UF, f.UF) {
		return false
	}
	if f.CNPJ != "" && r.CNPJ != f.CNPJ {
		return false
	}
	return true
}

type fndeMunicipioAccumulator struct {
	filter          FNDEQuery
	byKey           map[string]*ResumoMunicipalFNDE
	cnpjsByKey      map[string]map[string]struct{}
	totalRepasses   int
	totalValorCents int64
}

func newFNDEMunicipioAccumulator(filter FNDEQuery) *fndeMunicipioAccumulator {
	return &fndeMunicipioAccumulator{
		filter:     normalizeFNDEFilter(filter),
		byKey:      make(map[string]*ResumoMunicipalFNDE),
		cnpjsByKey: make(map[string]map[string]struct{}),
	}
}

func (a *fndeMunicipioAccumulator) add(r RepasseFNDE) error {
	if !matchesFNDEFilter(r, a.filter) {
		return nil
	}

	key := r.CodigoIBGE
	if key == "" {
		key = r.UF + "|" + strings.ToUpper(r.Municipio)
	}

	m, ok := a.byKey[key]
	if !ok {
		m = &ResumoMunicipalFNDE{
			Programa:     r.Programa,
			Ano:          r.Ano,
			CodigoIBGE:   r.CodigoIBGE,
			Municipio:    r.Municipio,
			UF:           r.UF,
			Proveniencia: r.Proveniencia,
		}
		a.byKey[key] = m
		a.cnpjsByKey[key] = make(map[string]struct{})
	} else {
		if m.Municipio == "" {
			m.Municipio = r.Municipio
		}
		if m.UF == "" {
			m.UF = r.UF
		}
	}

	a.totalRepasses++
	a.totalValorCents += r.ValorCents
	m.QuantidadeRepasses++
	m.TotalValorCents += r.ValorCents
	m.TotalCusteioCents += r.ValorCusteioCents
	m.TotalCapitalCents += r.ValorCapitalCents
	if r.CNPJ != "" {
		a.cnpjsByKey[key][r.CNPJ] = struct{}{}
	}
	return nil
}

func (a *fndeMunicipioAccumulator) results() []ResumoMunicipalFNDE {
	out := make([]ResumoMunicipalFNDE, 0, len(a.byKey))
	for key, item := range a.byKey {
		if set := a.cnpjsByKey[key]; len(set) > 0 {
			cnpjs := make([]string, 0, len(set))
			for cnpj := range set {
				cnpjs = append(cnpjs, cnpj)
			}
			sort.Strings(cnpjs)
			item.CNPJs = cnpjs
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CodigoIBGE != out[j].CodigoIBGE {
			return out[i].CodigoIBGE < out[j].CodigoIBGE
		}
		if out[i].UF != out[j].UF {
			return out[i].UF < out[j].UF
		}
		return out[i].Municipio < out[j].Municipio
	})
	return out
}
