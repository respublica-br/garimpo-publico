package cienciacultura

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ParseProgramasCAPESCSV streams a CAPES graduate program CSV from r and invokes fn
// for each parsed ProgramaCAPES, attaching provenance from opts (including *coleta.Manifest).
func ParseProgramasCAPESCSV(r io.Reader, opts ParseOptions, fn func(ProgramaCAPES) error) error {
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	reader, err := newCSVRowReader(r, opts.Encoding, opts.Delimiter)
	if err != nil {
		return err
	}
	if len(reader.index) == 0 {
		return fmt.Errorf("%w: empty CSV header", ErrInvalidCSV)
	}
	if !hasAnyColumn(reader.index, "CD_PROGRAMA_IES", "CD_PROGRAMA", "CODIGO_PROGRAMA", "COD_PROGRAMA", "NM_PROGRAMA_IES", "NM_PROGRAMA", "NOME_PROGRAMA", "PROGRAMA") {
		return fmt.Errorf("%w: missing expected CAPES program header columns", ErrInvalidCSV)
	}

	conjunto := opts.Conjunto
	if conjunto == "" {
		conjunto = "programas"
	}
	sourceURL := opts.SourceURL
	if sourceURL == "" && opts.Manifest != nil {
		sourceURL = opts.Manifest.URL
	}

	for {
		row, ok, err := reader.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}

		ano := parseOptionalInt(FirstField(row, "AN_BASE", "ANO_BASE", "ANO", "AN_REFERENCIA"))
		if ano == 0 {
			ano = opts.Exercicio
		}

		rec := ProgramaCAPES{
			Ano:                       ano,
			CodigoPrograma:            FirstField(row, "CD_PROGRAMA_IES", "CD_PROGRAMA", "CODIGO_PROGRAMA", "COD_PROGRAMA"),
			NomePrograma:              FirstField(row, "NM_PROGRAMA_IES", "NM_PROGRAMA", "NOME_PROGRAMA", "PROGRAMA"),
			SiglaIES:                  FirstField(row, "SG_ENTIDADE_ENSINO", "SG_IES", "SIGLA_IES", "SIGLA_ENTIDADE"),
			NomeIES:                   FirstField(row, "NM_ENTIDADE_ENSINO", "NM_IES", "NOME_IES", "ENTIDADE_ENSINO", "INSTITUICAO"),
			CNPJIES:                   normalizeDocument(FirstField(row, "NR_CNPJ_IES", "CD_CNPJ_IES", "CNPJ_IES", "CNPJ")),
			UF:                        strings.ToUpper(FirstField(row, "SG_UF_PROGRAMA", "SG_UF_IES", "SG_UF", "UF")),
			Municipio:                 FirstField(row, "NM_MUNICIPIO_PROGRAMA_IES", "NM_MUNICIPIO", "MUNICIPIO"),
			CodigoIBGE:                normalizeCodigoIBGE(FirstField(row, "CD_MUNICIPIO_PROGRAMA_IES", "CD_MUNICIPIO", "CO_MUNICIPIO", "CODIGO_IBGE")),
			GrandeArea:                FirstField(row, "NM_GRANDE_AREA_CONHECIMENTO", "GRANDE_AREA"),
			AreaAvaliacao:             FirstField(row, "NM_AREA_AVALIACAO", "AREA_AVALIACAO"),
			AreaConhecimento:          FirstField(row, "NM_AREA_CONHECIMENTO", "NM_AREA_BASICA", "AREA_CONHECIMENTO"),
			Modalidade:                FirstField(row, "NM_MODALIDADE_PROGRAMA", "DS_MODALIDADE_PROGRAMA", "MODALIDADE"),
			Grau:                      FirstField(row, "NM_GRAU_PROGRAMA", "DS_GRAU_ACADEMICO", "GRAU"),
			Conceito:                  FirstField(row, "CD_CONCEITO_PROGRAMA", "CONCEITO", "NOTA_PROGRAMA"),
			DependenciaAdministrativa: FirstField(row, "DS_DEPENDENCIA_ADMINISTRATIVA", "DEPENDENCIA_ADMINISTRATIVA"),
			Situacao:                  FirstField(row, "CD_SITUACAO_PROGRAMA", "DS_SITUACAO_PROGRAMA", "SITUACAO"),
			Proveniencia: Proveniencia{
				Fonte:     string(FonteCAPES),
				Conjunto:  conjunto,
				Exercicio: ano,
				SourceURL: sourceURL,
				Arquivo:   opts.Arquivo,
				Manifest:  opts.Manifest,
			},
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
}

// ParseProgramasCAPESZIP streams all CSV entries inside zipPayload and invokes fn
// for each parsed ProgramaCAPES.
func ParseProgramasCAPESZIP(zipPayload []byte, opts ParseOptions, fn func(ProgramaCAPES) error) error {
	zr, err := zip.NewReader(bytes.NewReader(zipPayload), int64(len(zipPayload)))
	if err != nil {
		return fmt.Errorf("%w: open ZIP: %v", ErrInvalidCSV, err)
	}
	return streamZIPFiles(zr, func(entryName string, r io.Reader) error {
		entryOpts := opts
		entryOpts.Arquivo = entryName
		return ParseProgramasCAPESCSV(r, entryOpts, fn)
	})
}

// ParseBolsasCSV streams a CAPES or CNPq fellowship/grant CSV from r and invokes fn
// for each parsed Bolsa, preserving exact centavos (int64) and coleta.Manifest provenance.
func ParseBolsasCSV(r io.Reader, opts ParseOptions, fn func(Bolsa) error) error {
	if fn == nil {
		return fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	reader, err := newCSVRowReader(r, opts.Encoding, opts.Delimiter)
	if err != nil {
		return err
	}
	if len(reader.index) == 0 {
		return fmt.Errorf("%w: empty CSV header", ErrInvalidCSV)
	}
	if !hasAnyColumn(reader.index,
		"NM_BENEFICIARIO", "NM_BOLSISTA", "BENEFICIARIO", "BOLSISTA",
		"NM_MODALIDADE_BOLSA", "DS_MODALIDADE", "MODALIDADE", "MODALIDADE_PAGAMENTO",
		"NM_PROGRAMA_IES", "NM_PROGRAMA", "PROGRAMA", "LINHA_FOMENTO",
		"NR_PROCESSO", "PROCESSO", "CD_PROCESSO",
		"VL_TOTAL_PAGO", "VL_PAGO", "VL_BOLSA", "VL_BOLSISTA_PAGAMENTO", "VALOR_PAGO", "VALOR_TOTAL", "VALOR",
	) {
		return fmt.Errorf("%w: missing expected CAPES/CNPq bolsa header columns", ErrInvalidCSV)
	}

	fonte := opts.Fonte
	if fonte == "" {
		fonte = inferBolsaFonte(reader.index)
	}
	conjunto := opts.Conjunto
	if conjunto == "" {
		conjunto = "bolsas"
	}
	sourceURL := opts.SourceURL
	if sourceURL == "" && opts.Manifest != nil {
		sourceURL = opts.Manifest.URL
	}

	for {
		row, ok, err := reader.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}

		ano := parseOptionalInt(FirstField(row, "AN_BASE", "ANO_BASE", "ANO_REFERENCIA", "ANO"))
		if ano == 0 {
			ano = opts.Exercicio
		}
		cpf, masked := parseCPF(FirstField(row, "NR_CPF", "CD_CPF_BOLSISTA", "CPF_BENEFICIARIO", "CPF_BOLSISTA", "CPF"))
		valorRaw := FirstField(row, "VL_TOTAL_PAGO", "VL_PAGO", "VL_BOLSA", "VL_BOLSISTA_PAGAMENTO", "VALOR_PAGO", "VALOR_TOTAL", "VALOR")
		valorCents, _, err := ParseCents(valorRaw)
		if err != nil {
			return err
		}

		rec := Bolsa{
			Fonte:            fonte,
			Ano:              ano,
			Processo:         FirstField(row, "NR_PROCESSO", "PROCESSO", "CD_PROCESSO"),
			CodigoPrograma:   FirstField(row, "CD_PROGRAMA_IES", "CD_PROGRAMA", "CODIGO_PROGRAMA"),
			Programa:         FirstField(row, "NM_PROGRAMA_IES", "NM_PROGRAMA", "PROGRAMA", "LINHA_FOMENTO", "DS_PROGRAMA"),
			Chamada:          FirstField(row, "DS_CHAMADA", "CHAMADA", "EDITAL"),
			Modalidade:       FirstField(row, "NM_MODALIDADE_BOLSA", "DS_MODALIDADE", "MODALIDADE", "MODALIDADE_PAGAMENTO"),
			Nivel:            FirstField(row, "NM_NIVEL", "DS_NIVEL_BOLSA", "CATEGORIA_NIVEL", "NIVEL"),
			Beneficiario:     FirstField(row, "NM_BENEFICIARIO", "NM_BOLSISTA", "BENEFICIARIO", "BOLSISTA"),
			CPF:              cpf,
			CPFMascarado:     masked,
			SiglaIES:         FirstField(row, "SG_ENTIDADE_ENSINO", "SG_IES", "SIGLA_INSTITUICAO", "SIGLA_IES"),
			Instituicao:      FirstField(row, "NM_ENTIDADE_ENSINO", "NM_IES", "INSTITUICAO_DESTINO", "INSTITUICAO", "ENTIDADE_ENSINO"),
			UF:               strings.ToUpper(FirstField(row, "SG_UF_PROGRAMA", "SG_UF_IES", "SG_UF", "UF")),
			Municipio:        FirstField(row, "NM_MUNICIPIO_PROGRAMA_IES", "NM_MUNICIPIO", "MUNICIPIO", "CIDADE"),
			CodigoIBGE:       normalizeCodigoIBGE(FirstField(row, "CD_MUNICIPIO", "CO_MUNICIPIO", "CODIGO_IBGE")),
			GrandeArea:       FirstField(row, "NM_GRANDE_AREA_CONHECIMENTO", "GRANDE_AREA"),
			AreaConhecimento: FirstField(row, "NM_AREA_CONHECIMENTO", "NM_AREA_AVALIACAO", "AREA_CONHECIMENTO"),
			TituloProjeto:    FirstField(row, "NM_TITULO_PROJETO", "TITULO_PROJETO", "TITULO", "PROJETO"),
			DataInicio:       FirstField(row, "DT_INICIO", "DATA_INICIO", "INICIO"),
			DataTermino:      FirstField(row, "DT_TERMINO", "DT_FIM", "DATA_TERMINO", "TERMINO"),
			QuantidadeMeses:  parseOptionalInt(FirstField(row, "QT_MESES_PAGOS", "QT_MENSALIDADES", "QTD_MENSALIDADES", "MESES")),
			Moeda:            FirstField(row, "CD_MOEDA", "DS_MOEDA", "MOEDA"),
			ValorCents:       valorCents,
			ValorRaw:         valorRaw,
			Proveniencia: Proveniencia{
				Fonte:     string(fonte),
				Conjunto:  conjunto,
				Exercicio: ano,
				SourceURL: sourceURL,
				Arquivo:   opts.Arquivo,
				Manifest:  opts.Manifest,
			},
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
}

// ParseBolsasZIP streams all CSV entries inside zipPayload and invokes fn for each parsed Bolsa.
func ParseBolsasZIP(zipPayload []byte, opts ParseOptions, fn func(Bolsa) error) error {
	zr, err := zip.NewReader(bytes.NewReader(zipPayload), int64(len(zipPayload)))
	if err != nil {
		return fmt.Errorf("%w: open ZIP: %v", ErrInvalidCSV, err)
	}
	return streamZIPFiles(zr, func(entryName string, r io.Reader) error {
		entryOpts := opts
		entryOpts.Arquivo = entryName
		return ParseBolsasCSV(r, entryOpts, fn)
	})
}

// StreamProgramasCAPES downloads a CAPES graduate program CSV/ZIP from query.URL via
// *coleta.Client and streams matching records to fn, preserving coleta.Manifest provenance.
func (c *Client) StreamProgramasCAPES(ctx context.Context, query ProgramasQuery, fn func(ProgramaCAPES) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	rawURL := strings.TrimSpace(query.URL)
	if rawURL == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: query.URL must not be empty", ErrInvalidParams)
	}

	resp, err := c.fetchCSVPayload(ctx, rawURL, query.Ano, query.CacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}

	manifest := resp.Manifest
	opts := ParseOptions{
		Fonte:     FonteCAPES,
		Conjunto:  "programas",
		Exercicio: query.Ano,
		SourceURL: rawURL,
		Manifest:  &manifest,
		Encoding:  query.Encoding,
		Delimiter: query.Delimiter,
	}

	filterFn := func(p ProgramaCAPES) error {
		if !matchProgramaQuery(p, query) {
			return nil
		}
		return fn(p)
	}

	if looksLikeZIP(resp.Body) {
		if err := ParseProgramasCAPESZIP(resp.Body, opts, filterFn); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseProgramasCAPESCSV(bytes.NewReader(resp.Body), opts, filterFn); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// ProgramasCAPES fetches, parses, and filters CAPES graduate programs from query.URL.
func (c *Client) ProgramasCAPES(ctx context.Context, query ProgramasQuery) (*ProgramasResult, error) {
	var programas []ProgramaCAPES
	manifest, err := c.StreamProgramasCAPES(ctx, query, func(p ProgramaCAPES) error {
		programas = append(programas, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ProgramasResult{
		Programas: programas,
		Manifest:  manifest,
		SourceURL: strings.TrimSpace(query.URL),
	}, nil
}

// StreamBolsas downloads a CAPES or CNPq fellowship CSV/ZIP from query.URL via
// *coleta.Client and streams matching records to fn, preserving coleta.Manifest provenance.
func (c *Client) StreamBolsas(ctx context.Context, query BolsasQuery, fn func(Bolsa) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	rawURL := strings.TrimSpace(query.URL)
	if rawURL == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: query.URL must not be empty", ErrInvalidParams)
	}

	resp, err := c.fetchCSVPayload(ctx, rawURL, query.Ano, query.CacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}

	manifest := resp.Manifest
	opts := ParseOptions{
		Fonte:     query.Fonte,
		Conjunto:  "bolsas",
		Exercicio: query.Ano,
		SourceURL: rawURL,
		Manifest:  &manifest,
		Encoding:  query.Encoding,
		Delimiter: query.Delimiter,
	}

	filterFn := func(b Bolsa) error {
		if !matchBolsaQuery(b, query) {
			return nil
		}
		return fn(b)
	}

	if looksLikeZIP(resp.Body) {
		if err := ParseBolsasZIP(resp.Body, opts, filterFn); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseBolsasCSV(bytes.NewReader(resp.Body), opts, filterFn); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// Bolsas fetches, parses, and filters CAPES/CNPq fellowship records from query.URL.
func (c *Client) Bolsas(ctx context.Context, query BolsasQuery) (*BolsasResult, error) {
	var bolsas []Bolsa
	var totalValor int64
	manifest, err := c.StreamBolsas(ctx, query, func(b Bolsa) error {
		bolsas = append(bolsas, b)
		totalValor += b.ValorCents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &BolsasResult{
		Bolsas:          bolsas,
		TotalValorCents: totalValor,
		Manifest:        manifest,
		SourceURL:       strings.TrimSpace(query.URL),
	}, nil
}

func (c *Client) fetchCSVPayload(ctx context.Context, rawURL string, ano int, cacheDays int) (*coleta.Response, error) {
	if cacheDays < 0 {
		cacheDays = 0
	} else if cacheDays == 0 && ano > 0 {
		cacheDays = c.httpClient.HistoricalCacheDays(ano)
	}
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: cacheDays,
	})
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %w", ErrPackageUnavailable, err)
		}
		return nil, err
	}
	return resp, nil
}

func hasAnyColumn(index map[string]int, names ...string) bool {
	for _, name := range names {
		if _, ok := index[strings.ToUpper(strings.TrimSpace(name))]; ok {
			return true
		}
		if _, ok := index[foldHeaderKey(name)]; ok {
			return true
		}
	}
	return false
}

func inferBolsaFonte(index map[string]int) Fonte {
	if hasAnyColumn(index, "CD_PROGRAMA_IES", "NM_PROGRAMA_IES", "AN_BASE", "SG_ENTIDADE_ENSINO", "VL_BOLSISTA_PAGAMENTO") {
		return FonteCAPES
	}
	if hasAnyColumn(index, "NR_PROCESSO", "PROCESSO", "CHAMADA", "LINHA_FOMENTO", "INSTITUICAO_DESTINO") {
		return FonteCNPq
	}
	return FonteCAPES
}

func matchProgramaQuery(p ProgramaCAPES, q ProgramasQuery) bool {
	if q.Ano > 0 && p.Ano != q.Ano {
		return false
	}
	if q.UF != "" && !strings.EqualFold(p.UF, strings.TrimSpace(q.UF)) {
		return false
	}
	if q.Municipio != "" && !strings.EqualFold(p.Municipio, strings.TrimSpace(q.Municipio)) {
		return false
	}
	if q.CodigoPrograma != "" && !strings.EqualFold(p.CodigoPrograma, strings.TrimSpace(q.CodigoPrograma)) {
		return false
	}
	if q.AreaAvaliacao != "" && !strings.EqualFold(p.AreaAvaliacao, strings.TrimSpace(q.AreaAvaliacao)) {
		return false
	}
	if q.GrandeArea != "" && !strings.EqualFold(p.GrandeArea, strings.TrimSpace(q.GrandeArea)) {
		return false
	}
	if q.Conceito != "" && !strings.EqualFold(p.Conceito, strings.TrimSpace(q.Conceito)) {
		return false
	}
	if q.Modalidade != "" && !strings.EqualFold(p.Modalidade, strings.TrimSpace(q.Modalidade)) {
		return false
	}
	if q.Grau != "" && !strings.EqualFold(p.Grau, strings.TrimSpace(q.Grau)) {
		return false
	}
	return true
}

func matchBolsaQuery(b Bolsa, q BolsasQuery) bool {
	if q.Fonte != "" && b.Fonte != q.Fonte {
		return false
	}
	if q.Ano > 0 && b.Ano != q.Ano {
		return false
	}
	if q.UF != "" && !strings.EqualFold(b.UF, strings.TrimSpace(q.UF)) {
		return false
	}
	if q.Municipio != "" && !strings.EqualFold(b.Municipio, strings.TrimSpace(q.Municipio)) {
		return false
	}
	if q.Programa != "" && !strings.EqualFold(b.Programa, strings.TrimSpace(q.Programa)) && !strings.EqualFold(b.CodigoPrograma, strings.TrimSpace(q.Programa)) {
		return false
	}
	if q.Modalidade != "" && !strings.EqualFold(b.Modalidade, strings.TrimSpace(q.Modalidade)) {
		return false
	}
	if q.Nivel != "" && !strings.EqualFold(b.Nivel, strings.TrimSpace(q.Nivel)) {
		return false
	}
	if q.CPF != "" {
		wantCPF, _ := parseCPF(q.CPF)
		if !strings.EqualFold(b.CPF, wantCPF) {
			return false
		}
	}
	if q.Instituicao != "" && !strings.EqualFold(b.Instituicao, strings.TrimSpace(q.Instituicao)) && !strings.EqualFold(b.SiglaIES, strings.TrimSpace(q.Instituicao)) {
		return false
	}
	return true
}
