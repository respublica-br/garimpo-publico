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

var censoZIPPrefixes = []string{
	"microdados_ed_basica",
	"censo_escolar",
	"escolas",
}

// ParseCensoEscolarCSV streams semicolon-delimited INEP Censo Escolar CSV rows
// from r and invokes fn for each parsed school record.
func ParseCensoEscolarCSV(r io.Reader, opts ParseOptions, fn func(EscolaCenso) error) error {
	if r == nil {
		return fmt.Errorf("%w: reader must not be nil", ErrInvalidParams)
	}
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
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

		escola := parseEscolaCensoRow(row, opts)
		if escola.CodigoINEP == "" && escola.Nome == "" && escola.CodigoIBGE == "" {
			continue
		}
		if err := fn(escola); err != nil {
			return err
		}
	}
}

// ParseCensoEscolarZIP streams the Censo Escolar CSV file(s) contained inside a
// ZIP archive provided by r and size, invoking fn for each parsed school record.
func ParseCensoEscolarZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(EscolaCenso) error) error {
	if r == nil || size <= 0 {
		return fmt.Errorf("%w: ZIP reader and positive size are required", ErrInvalidParams)
	}
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}

	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: open ZIP archive: %v", ErrInvalidCSV, err)
	}

	return streamZIPFiles(zr, censoZIPPrefixes, func(entryName string, rc io.Reader) error {
		entryOpts := opts
		if entryOpts.Arquivo == "" {
			entryOpts.Arquivo = entryName
		}
		return ParseCensoEscolarCSV(rc, entryOpts, fn)
	})
}

// AggregateCensoPorMunicipio streams INEP Censo Escolar CSV rows from r,
// applying optional filters from filter, and returns per-IBGE municipality summaries
// sorted by CodigoIBGE alongside the total matched school count.
func AggregateCensoPorMunicipio(r io.Reader, opts ParseOptions, filter CensoQuery) ([]ResumoMunicipalCenso, int, error) {
	acc := newCensoMunicipioAccumulator(filter)
	if err := ParseCensoEscolarCSV(r, opts, acc.add); err != nil {
		return nil, 0, err
	}
	return acc.results(), acc.totalEscolas, nil
}

// StreamCensoEscolar fetches the INEP Censo Escolar dataset (ZIP or CSV) via
// coleta, streams school records matching query, and returns the coleta.Manifest.
func (c *Client) StreamCensoEscolar(ctx context.Context, query CensoQuery, fn func(EscolaCenso) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	targetURL := strings.TrimSpace(query.URL)
	if targetURL == "" {
		if query.Ano <= 0 {
			return coleta.Manifest{}, fmt.Errorf("%w: Ano or URL is required for Censo Escolar", ErrInvalidParams)
		}
		targetURL = c.CensoEscolarURL(query.Ano)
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

	filter := normalizeCensoFilter(query)
	emit := func(escola EscolaCenso) error {
		if !matchesCensoFilter(escola, filter) {
			return nil
		}
		return fn(escola)
	}

	if looksLikeZIP(resp.Body) {
		if err := ParseCensoEscolarZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), opts, emit); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseCensoEscolarCSV(bytes.NewReader(resp.Body), opts, emit); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// CensoEscolar fetches and returns INEP Censo Escolar school records matching query.
func (c *Client) CensoEscolar(ctx context.Context, query CensoQuery) (*CensoEscolasResult, error) {
	var escolas []EscolaCenso
	manifest, err := c.StreamCensoEscolar(ctx, query, func(escola EscolaCenso) error {
		escolas = append(escolas, escola)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &CensoEscolasResult{
		Escolas:   escolas,
		Manifest:  manifest,
		SourceURL: manifest.URL,
	}, nil
}

// CensoEscolarPorMunicipio fetches INEP Censo Escolar data in streaming mode
// and aggregates schools and enrollments by IBGE municipality code.
func (c *Client) CensoEscolarPorMunicipio(ctx context.Context, query CensoQuery) (*CensoMunicipiosResult, error) {
	acc := newCensoMunicipioAccumulator(query)
	manifest, err := c.StreamCensoEscolar(ctx, query, acc.add)
	if err != nil {
		return nil, err
	}
	return &CensoMunicipiosResult{
		Municipios:   acc.results(),
		TotalEscolas: acc.totalEscolas,
		Manifest:     manifest,
		SourceURL:    manifest.URL,
	}, nil
}

func parseEscolaCensoRow(row CSVRow, opts ParseOptions) EscolaCenso {
	ano := parseOptionalInt(FirstField(row, "NU_ANO_CENSO", "ANO_CENSO", "ANO"))
	if ano == 0 {
		ano = opts.Exercicio
	}

	depCod := FirstField(row, "TP_DEPENDENCIA", "ID_DEPENDENCIA_ADM", "DEPENDENCIA_ADM")
	locCod := FirstField(row, "TP_LOCALIZACAO", "ID_LOCALIZACAO", "LOCALIZACAO")
	sitCod := FirstField(row, "TP_SITUACAO_FUNCIONAMENTO", "ID_SITUACAO_FUNCIONAMENTO", "DESC_SITUACAO_FUNCIONAMENTO")

	infantil := parseOptionalInt(FirstField(row, "QT_MAT_INF", "NUM_MAT_INF"))
	creche := parseOptionalInt(FirstField(row, "QT_MAT_INF_CRE", "NUM_MAT_INF_CRE"))
	preEscola := parseOptionalInt(FirstField(row, "QT_MAT_INF_PRE", "NUM_MAT_INF_PRE"))
	if infantil == 0 && (creche > 0 || preEscola > 0) {
		infantil = creche + preEscola
	}

	fundamental := parseOptionalInt(FirstField(row, "QT_MAT_FUND", "NUM_MAT_FUND"))
	fundAI := parseOptionalInt(FirstField(row, "QT_MAT_FUND_AI", "NUM_MAT_FUND_AI"))
	fundAF := parseOptionalInt(FirstField(row, "QT_MAT_FUND_AF", "NUM_MAT_FUND_AF"))
	if fundamental == 0 && (fundAI > 0 || fundAF > 0) {
		fundamental = fundAI + fundAF
	}

	medio := parseOptionalInt(FirstField(row, "QT_MAT_MED", "NUM_MAT_MED"))
	profissional := parseOptionalInt(FirstField(row, "QT_MAT_PROF", "NUM_MAT_PROF"))
	eja := parseOptionalInt(FirstField(row, "QT_MAT_EJA", "NUM_MAT_EJA"))
	especial := parseOptionalInt(FirstField(row, "QT_MAT_ESP", "NUM_MAT_ESP"))

	rawTotal := FirstField(row, "QT_MAT_BAS", "NUM_MAT_BAS", "QT_MAT_TOTAL")
	total := parseOptionalInt(rawTotal)
	if rawTotal == "" {
		total = infantil + fundamental + medio + profissional + eja
	}

	return EscolaCenso{
		Ano:                   ano,
		CodigoINEP:            digitsOnlyOrRaw(FirstField(row, "CO_ENTIDADE", "PK_COD_ENTIDADE", "COD_ENTIDADE", "CO_ESCOLA")),
		Nome:                  FirstField(row, "NO_ENTIDADE", "NO_ESCOLA", "NOME_ESCOLA"),
		CodigoUF:              digitsOnlyOrRaw(FirstField(row, "CO_UF", "FK_COD_ESTADO")),
		UF:                    strings.ToUpper(FirstField(row, "SG_UF", "UF")),
		CodigoIBGE:            normalizeCodigoIBGE(FirstField(row, "CO_MUNICIPIO", "FK_COD_MUNICIPIO", "CO_MUNICIPIO_IBGE")),
		Municipio:             FirstField(row, "NO_MUNICIPIO", "NM_MUNICIPIO", "MUNICIPIO"),
		Dependencia:           normalizeDependencia(depCod),
		DependenciaCodigo:     depCod,
		Localizacao:           normalizeLocalizacao(locCod),
		LocalizacaoCodigo:     locCod,
		SituacaoFuncionamento: normalizeSituacaoFuncionamento(sitCod),
		SituacaoCodigo:        sitCod,
		Matriculas: MatriculasCenso{
			Total:                   total,
			Infantil:                infantil,
			Creche:                  creche,
			PreEscola:               preEscola,
			Fundamental:             fundamental,
			FundamentalAnosIniciais: fundAI,
			FundamentalAnosFinais:   fundAF,
			Medio:                   medio,
			Profissional:            profissional,
			EJA:                     eja,
			Especial:                especial,
		},
		DocentesBasica: parseOptionalInt(FirstField(row, "QT_DOC_BAS", "NUM_DOC_BAS")),
		TurmasBasica:   parseOptionalInt(FirstField(row, "QT_TUR_BAS", "NUM_TUR_BAS")),
		Proveniencia: Proveniencia{
			Fonte:     "INEP",
			Conjunto:  "censo_escolar",
			Exercicio: ano,
			SourceURL: opts.SourceURL,
			Arquivo:   opts.Arquivo,
			Manifest:  opts.Manifest,
		},
	}
}

func digitsOnlyOrRaw(s string) string {
	if s == "" {
		return ""
	}
	if d := digitsOnly(s); d != "" {
		return d
	}
	return s
}

func normalizeDependencia(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "federal":
		return "federal"
	case "2", "estadual":
		return "estadual"
	case "3", "municipal":
		return "municipal"
	case "4", "privada":
		return "privada"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeLocalizacao(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "urbana":
		return "urbana"
	case "2", "rural":
		return "rural"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeSituacaoFuncionamento(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "em atividade", "em_atividade":
		return "em_atividade"
	case "2", "paralisada":
		return "paralisada"
	case "3", "extinta":
		return "extinta"
	case "4", "extinta em anos anteriores", "extinta_anos_anteriores":
		return "extinta_anos_anteriores"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeCensoFilter(q CensoQuery) CensoQuery {
	q.CodigoIBGE = normalizeCodigoIBGE(q.CodigoIBGE)
	q.UF = strings.ToUpper(strings.TrimSpace(q.UF))
	return q
}

func matchesCensoFilter(e EscolaCenso, f CensoQuery) bool {
	if f.CodigoIBGE != "" && e.CodigoIBGE != f.CodigoIBGE {
		return false
	}
	if f.UF != "" && !strings.EqualFold(e.UF, f.UF) {
		return false
	}
	if f.ApenasAtivas && e.SituacaoFuncionamento != "" && e.SituacaoFuncionamento != "em_atividade" {
		return false
	}
	return true
}

type censoMunicipioAccumulator struct {
	filter       CensoQuery
	byKey        map[string]*ResumoMunicipalCenso
	totalEscolas int
}

func newCensoMunicipioAccumulator(filter CensoQuery) *censoMunicipioAccumulator {
	return &censoMunicipioAccumulator{
		filter: normalizeCensoFilter(filter),
		byKey:  make(map[string]*ResumoMunicipalCenso),
	}
}

func (a *censoMunicipioAccumulator) add(escola EscolaCenso) error {
	if !matchesCensoFilter(escola, a.filter) {
		return nil
	}

	key := escola.CodigoIBGE
	if key == "" {
		key = escola.UF + "|" + strings.ToUpper(escola.Municipio)
	}

	m, ok := a.byKey[key]
	if !ok {
		m = &ResumoMunicipalCenso{
			Ano:          escola.Ano,
			CodigoIBGE:   escola.CodigoIBGE,
			Municipio:    escola.Municipio,
			UF:           escola.UF,
			CodigoUF:     escola.CodigoUF,
			Proveniencia: escola.Proveniencia,
		}
		a.byKey[key] = m
	} else {
		if m.Municipio == "" {
			m.Municipio = escola.Municipio
		}
		if m.UF == "" {
			m.UF = escola.UF
		}
		if m.CodigoUF == "" {
			m.CodigoUF = escola.CodigoUF
		}
	}

	a.totalEscolas++
	m.TotalEscolas++
	if escola.SituacaoFuncionamento == "em_atividade" {
		m.EscolasAtivas++
	}
	switch escola.Dependencia {
	case "federal":
		m.EscolasFederal++
	case "estadual":
		m.EscolasEstadual++
	case "municipal":
		m.EscolasMunicipal++
	case "privada":
		m.EscolasPrivada++
	}
	switch escola.Localizacao {
	case "urbana":
		m.EscolasUrbana++
	case "rural":
		m.EscolasRural++
	}

	m.Matriculas.Total += escola.Matriculas.Total
	m.Matriculas.Infantil += escola.Matriculas.Infantil
	m.Matriculas.Creche += escola.Matriculas.Creche
	m.Matriculas.PreEscola += escola.Matriculas.PreEscola
	m.Matriculas.Fundamental += escola.Matriculas.Fundamental
	m.Matriculas.FundamentalAnosIniciais += escola.Matriculas.FundamentalAnosIniciais
	m.Matriculas.FundamentalAnosFinais += escola.Matriculas.FundamentalAnosFinais
	m.Matriculas.Medio += escola.Matriculas.Medio
	m.Matriculas.Profissional += escola.Matriculas.Profissional
	m.Matriculas.EJA += escola.Matriculas.EJA
	m.Matriculas.Especial += escola.Matriculas.Especial
	m.DocentesTotal += escola.DocentesBasica
	m.TurmasTotal += escola.TurmasBasica
	return nil
}

func (a *censoMunicipioAccumulator) results() []ResumoMunicipalCenso {
	out := make([]ResumoMunicipalCenso, 0, len(a.byKey))
	for _, item := range a.byKey {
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
