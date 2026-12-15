package transparenciacgu

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Dataset identifies a Portal da Transparência bulk download dataset.
type Dataset string

const (
	DatasetCEIS             Dataset = "ceis"
	DatasetCNEP             Dataset = "cnep"
	DatasetCEPIM            Dataset = "cepim"
	DatasetCEAF             Dataset = "ceaf"
	DatasetAcordosLeniencia Dataset = "acordos-leniencia"
)

// SnapshotOptions configures a bulk sanctions CSV/ZIP download.
type SnapshotOptions struct {
	// Date optionally requests a specific dated snapshot (YYYY-MM-DD, YYYYMMDD, or DD/MM/YYYY).
	// When empty, fetches the latest snapshot and infers SnapshotDate from the archive filename,
	// HTTP Last-Modified header, or client clock.
	Date      string
	CacheDays int
}

// SnapshotMeta summarizes provenance and snapshot metadata for a bulk CSV/ZIP stream.
type SnapshotMeta struct {
	Dataset      Dataset         `json:"dataset"`
	SnapshotDate string          `json:"snapshotDate"`
	SourceURL    string          `json:"sourceUrl"`
	SourceFiles  []string        `json:"sourceFiles,omitempty"`
	RowCount     int             `json:"rowCount"`
	Manifest     coleta.Manifest `json:"manifest"`
}

// CEISRecord represents a row from the bulk CEIS CSV snapshot.
type CEISRecord struct {
	Cadastro               string            `json:"cadastro,omitempty"`
	CodigoSancao           string            `json:"codigoSancao,omitempty"`
	TipoPessoa             string            `json:"tipoPessoa,omitempty"`
	CPFCNPJ                string            `json:"cpfCnpj,omitempty"`
	CPFCNPJDigits          string            `json:"cpfCnpjDigits,omitempty"`
	Nome                   string            `json:"nome,omitempty"`
	NomeOrgaoSancionador   string            `json:"nomeInformadoOrgaoSancionador,omitempty"`
	RazaoSocialReceita     string            `json:"razaoSocialReceita,omitempty"`
	NomeFantasiaReceita    string            `json:"nomeFantasiaReceita,omitempty"`
	NumeroProcesso         string            `json:"numeroProcesso,omitempty"`
	TipoSancao             string            `json:"tipoSancao,omitempty"`
	DataInicioSancao       string            `json:"dataInicioSancao,omitempty"`
	DataFinalSancao        string            `json:"dataFinalSancao,omitempty"`
	DataPublicacao         string            `json:"dataPublicacao,omitempty"`
	Publicacao             string            `json:"publicacao,omitempty"`
	DetalhamentoPublicacao string            `json:"detalhamentoPublicacao,omitempty"`
	DataTransitoJulgado    string            `json:"dataTransitoJulgado,omitempty"`
	Abrangencia            string            `json:"abrangencia,omitempty"`
	OrgaoSancionador       string            `json:"orgaoSancionador,omitempty"`
	UFOrgaoSancionador     string            `json:"ufOrgaoSancionador,omitempty"`
	EsferaOrgaoSancionador string            `json:"esferaOrgaoSancionador,omitempty"`
	FundamentacaoLegal     string            `json:"fundamentacaoLegal,omitempty"`
	OrigemInformacoes      string            `json:"origemInformacoes,omitempty"`
	DataOrigemInformacoes  string            `json:"dataOrigemInformacoes,omitempty"`
	Observacoes            string            `json:"observacoes,omitempty"`
	SnapshotDate           string            `json:"snapshotDate"`
	SourceURL              string            `json:"sourceUrl"`
	SourceFile             string            `json:"sourceFile,omitempty"`
	Raw                    map[string]string `json:"raw,omitempty"`
}

// CNEPRecord represents a row from the bulk CNEP CSV snapshot.
type CNEPRecord struct {
	Cadastro               string            `json:"cadastro,omitempty"`
	CodigoSancao           string            `json:"codigoSancao,omitempty"`
	TipoPessoa             string            `json:"tipoPessoa,omitempty"`
	CPFCNPJ                string            `json:"cpfCnpj,omitempty"`
	CPFCNPJDigits          string            `json:"cpfCnpjDigits,omitempty"`
	Nome                   string            `json:"nome,omitempty"`
	NomeOrgaoSancionador   string            `json:"nomeInformadoOrgaoSancionador,omitempty"`
	RazaoSocialReceita     string            `json:"razaoSocialReceita,omitempty"`
	NomeFantasiaReceita    string            `json:"nomeFantasiaReceita,omitempty"`
	NumeroProcesso         string            `json:"numeroProcesso,omitempty"`
	TipoSancao             string            `json:"tipoSancao,omitempty"`
	DataInicioSancao       string            `json:"dataInicioSancao,omitempty"`
	DataFinalSancao        string            `json:"dataFinalSancao,omitempty"`
	DataPublicacao         string            `json:"dataPublicacao,omitempty"`
	Publicacao             string            `json:"publicacao,omitempty"`
	DetalhamentoPublicacao string            `json:"detalhamentoPublicacao,omitempty"`
	DataTransitoJulgado    string            `json:"dataTransitoJulgado,omitempty"`
	Abrangencia            string            `json:"abrangencia,omitempty"`
	OrgaoSancionador       string            `json:"orgaoSancionador,omitempty"`
	UFOrgaoSancionador     string            `json:"ufOrgaoSancionador,omitempty"`
	EsferaOrgaoSancionador string            `json:"esferaOrgaoSancionador,omitempty"`
	ValorMulta             Money             `json:"valorMulta"`
	FundamentacaoLegal     string            `json:"fundamentacaoLegal,omitempty"`
	Observacoes            string            `json:"observacoes,omitempty"`
	SnapshotDate           string            `json:"snapshotDate"`
	SourceURL              string            `json:"sourceUrl"`
	SourceFile             string            `json:"sourceFile,omitempty"`
	Raw                    map[string]string `json:"raw,omitempty"`
}

// CEPIMRecord represents a row from the bulk CEPIM CSV snapshot.
type CEPIMRecord struct {
	CNPJEntidade       string            `json:"cnpjEntidade,omitempty"`
	CNPJEntidadeDigits string            `json:"cnpjEntidadeDigits,omitempty"`
	NomeEntidade       string            `json:"nomeEntidade,omitempty"`
	NumeroConvenio     string            `json:"numeroConvenio,omitempty"`
	OrgaoConcedente    string            `json:"orgaoConcedente,omitempty"`
	MotivoImpedimento  string            `json:"motivoImpedimento,omitempty"`
	DataInicio         string            `json:"dataInicio,omitempty"`
	Observacoes        string            `json:"observacoes,omitempty"`
	SnapshotDate       string            `json:"snapshotDate"`
	SourceURL          string            `json:"sourceUrl"`
	SourceFile         string            `json:"sourceFile,omitempty"`
	Raw                map[string]string `json:"raw,omitempty"`
}

// CEAFRecord represents a row from the bulk CEAF CSV snapshot.
// Note: CPF in CEAF is commonly masked by CGU (e.g. "***.123.456-**").
type CEAFRecord struct {
	Cadastro           string            `json:"cadastro,omitempty"`
	CodigoSancao       string            `json:"codigoSancao,omitempty"`
	CPF                string            `json:"cpf,omitempty"`
	Nome               string            `json:"nome,omitempty"`
	TipoPunicao        string            `json:"tipoPunicao,omitempty"`
	DataPublicacao     string            `json:"dataPublicacao,omitempty"`
	NumeroProcesso     string            `json:"numeroProcesso,omitempty"`
	Portaria           string            `json:"portaria,omitempty"`
	PaginaDOU          string            `json:"paginaDou,omitempty"`
	SecaoDOU           string            `json:"secaoDou,omitempty"`
	OrgaoLotacao       string            `json:"orgaoLotacao,omitempty"`
	UFLotacao          string            `json:"ufLotacao,omitempty"`
	CargoEfetivo       string            `json:"cargoEfetivo,omitempty"`
	CargoComissao      string            `json:"cargoComissao,omitempty"`
	FundamentacaoLegal string            `json:"fundamentacaoLegal,omitempty"`
	SnapshotDate       string            `json:"snapshotDate"`
	SourceURL          string            `json:"sourceUrl"`
	SourceFile         string            `json:"sourceFile,omitempty"`
	Raw                map[string]string `json:"raw,omitempty"`
}

// AcordoLenienciaRecord represents a row from the bulk Acordos de Leniência CSV snapshot.
type AcordoLenienciaRecord struct {
	IDAcordo            string            `json:"idAcordo,omitempty"`
	CNPJ                string            `json:"cnpj,omitempty"`
	CNPJDigits          string            `json:"cnpjDigits,omitempty"`
	RazaoSocial         string            `json:"razaoSocial,omitempty"`
	Situacao            string            `json:"situacao,omitempty"`
	DataInicio          string            `json:"dataInicio,omitempty"`
	DataFim             string            `json:"dataFim,omitempty"`
	OrgaoResponsavel    string            `json:"orgaoResponsavel,omitempty"`
	QuantidadeProcessos string            `json:"quantidadeProcessos,omitempty"`
	TermosAcordo        string            `json:"termosAcordo,omitempty"`
	Observacoes         string            `json:"observacoes,omitempty"`
	SnapshotDate        string            `json:"snapshotDate"`
	SourceURL           string            `json:"sourceUrl"`
	SourceFile          string            `json:"sourceFile,omitempty"`
	Raw                 map[string]string `json:"raw,omitempty"`
}

// StreamCEIS downloads and streams CEIS sanctions records from the bulk CSV/ZIP endpoint
// without requiring an API key.
func (c *Client) StreamCEIS(ctx context.Context, opts SnapshotOptions, fn func(CEISRecord) error) (*SnapshotMeta, error) {
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	required := []string{"CPF OU CNPJ DO SANCIONADO", "NOME DO SANCIONADO", "CODIGO DA SANCAO"}
	return c.streamBulkDataset(ctx, DatasetCEIS, opts, required, func(row csvRow, snapDate, sourceURL, entryName string) error {
		doc := row.get("CPF OU CNPJ DO SANCIONADO", "CNPJ", "CPF")
		return fn(CEISRecord{
			Cadastro:               row.get("CADASTRO"),
			CodigoSancao:           row.get("CODIGO DA SANCAO"),
			TipoPessoa:             row.get("TIPO DE PESSOA"),
			CPFCNPJ:                doc,
			CPFCNPJDigits:          sanitizeDigitsIfUnmasked(doc),
			Nome:                   row.get("NOME DO SANCIONADO", "NOME INFORMADO PELO ORGAO SANCIONADOR"),
			NomeOrgaoSancionador:   row.get("NOME INFORMADO PELO ORGAO SANCIONADOR"),
			RazaoSocialReceita:     row.get("RAZAO SOCIAL CADASTRO RECEITA"),
			NomeFantasiaReceita:    row.get("NOME FANTASIA CADASTRO RECEITA"),
			NumeroProcesso:         row.get("NUMERO DO PROCESSO", "PROCESSO"),
			TipoSancao:             row.get("CATEGORIA DA SANCAO", "TIPO SANCAO", "TIPO DE SANCAO"),
			DataInicioSancao:       row.get("DATA INICIO SANCAO"),
			DataFinalSancao:        row.get("DATA FINAL SANCAO", "DATA FIM SANCAO"),
			DataPublicacao:         row.get("DATA PUBLICACAO"),
			Publicacao:             row.get("PUBLICACAO"),
			DetalhamentoPublicacao: row.get("DETALHAMENTO DO MEIO DE PUBLICACAO", "DETALHAMENTO"),
			DataTransitoJulgado:    row.get("DATA DO TRANSITO EM JULGADO"),
			Abrangencia:            row.get("ABRAGENCIA DEFINIDA EM DECISAO JUDICIAL", "ABRANGENCIA DEFINIDA EM DECISAO JUDICIAL", "ABRANGENCIA DA SANCAO"),
			OrgaoSancionador:       row.get("ORGAO SANCIONADOR"),
			UFOrgaoSancionador:     row.get("UF ORGAO SANCIONADOR"),
			EsferaOrgaoSancionador: row.get("ESFERA ORGAO SANCIONADOR"),
			FundamentacaoLegal:     row.get("FUNDAMENTACAO LEGAL"),
			OrigemInformacoes:      row.get("ORIGEM INFORMACOES"),
			DataOrigemInformacoes:  row.get("DATA ORIGEM INFORMACOES"),
			Observacoes:            row.get("OBSERVACOES"),
			SnapshotDate:           snapDate,
			SourceURL:              sourceURL,
			SourceFile:             entryName,
			Raw:                    row.rawMap(),
		})
	})
}

// StreamCNEP downloads and streams CNEP sanctions records from the bulk CSV/ZIP endpoint
// without requiring an API key.
func (c *Client) StreamCNEP(ctx context.Context, opts SnapshotOptions, fn func(CNEPRecord) error) (*SnapshotMeta, error) {
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	required := []string{"CPF OU CNPJ DO SANCIONADO", "NOME DO SANCIONADO", "CODIGO DA SANCAO"}
	return c.streamBulkDataset(ctx, DatasetCNEP, opts, required, func(row csvRow, snapDate, sourceURL, entryName string) error {
		doc := row.get("CPF OU CNPJ DO SANCIONADO", "CNPJ", "CPF")
		multa, err := ParseMoney(row.get("VALOR DA MULTA", "VALOR MULTA"))
		if err != nil {
			return err
		}
		return fn(CNEPRecord{
			Cadastro:               row.get("CADASTRO"),
			CodigoSancao:           row.get("CODIGO DA SANCAO"),
			TipoPessoa:             row.get("TIPO DE PESSOA"),
			CPFCNPJ:                doc,
			CPFCNPJDigits:          sanitizeDigitsIfUnmasked(doc),
			Nome:                   row.get("NOME DO SANCIONADO", "NOME INFORMADO PELO ORGAO SANCIONADOR"),
			NomeOrgaoSancionador:   row.get("NOME INFORMADO PELO ORGAO SANCIONADOR"),
			RazaoSocialReceita:     row.get("RAZAO SOCIAL CADASTRO RECEITA"),
			NomeFantasiaReceita:    row.get("NOME FANTASIA CADASTRO RECEITA"),
			NumeroProcesso:         row.get("NUMERO DO PROCESSO", "PROCESSO"),
			TipoSancao:             row.get("CATEGORIA DA SANCAO", "TIPO SANCAO", "TIPO DE SANCAO"),
			DataInicioSancao:       row.get("DATA INICIO SANCAO"),
			DataFinalSancao:        row.get("DATA FINAL SANCAO", "DATA FIM SANCAO"),
			DataPublicacao:         row.get("DATA PUBLICACAO"),
			Publicacao:             row.get("PUBLICACAO"),
			DetalhamentoPublicacao: row.get("DETALHAMENTO DO MEIO DE PUBLICACAO", "DETALHAMENTO"),
			DataTransitoJulgado:    row.get("DATA DO TRANSITO EM JULGADO"),
			Abrangencia:            row.get("ABRANGENCIA DA SANCAO", "ABRAGENCIA DEFINIDA EM DECISAO JUDICIAL", "ABRANGENCIA DEFINIDA EM DECISAO JUDICIAL"),
			OrgaoSancionador:       row.get("ORGAO SANCIONADOR"),
			UFOrgaoSancionador:     row.get("UF ORGAO SANCIONADOR"),
			EsferaOrgaoSancionador: row.get("ESFERA ORGAO SANCIONADOR"),
			ValorMulta:             multa,
			FundamentacaoLegal:     row.get("FUNDAMENTACAO LEGAL"),
			Observacoes:            row.get("OBSERVACOES"),
			SnapshotDate:           snapDate,
			SourceURL:              sourceURL,
			SourceFile:             entryName,
			Raw:                    row.rawMap(),
		})
	})
}

// StreamCEPIM downloads and streams CEPIM impeded entity records from the bulk
// CSV/ZIP endpoint without requiring an API key.
func (c *Client) StreamCEPIM(ctx context.Context, opts SnapshotOptions, fn func(CEPIMRecord) error) (*SnapshotMeta, error) {
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	required := []string{"CNPJ ENTIDADE", "NOME ENTIDADE", "CNPJ"}
	return c.streamBulkDataset(ctx, DatasetCEPIM, opts, required, func(row csvRow, snapDate, sourceURL, entryName string) error {
		cnpj := row.get("CNPJ ENTIDADE", "CNPJ", "CNPJ DO SANCIONADO")
		return fn(CEPIMRecord{
			CNPJEntidade:       cnpj,
			CNPJEntidadeDigits: sanitizeDigitsIfUnmasked(cnpj),
			NomeEntidade:       row.get("NOME ENTIDADE", "RAZAO SOCIAL", "NOME"),
			NumeroConvenio:     row.get("NUMERO CONVENIO", "CONVENIO"),
			OrgaoConcedente:    row.get("ORGAO CONCEDENTE", "ORGAO SUPERIOR"),
			MotivoImpedimento:  row.get("MOTIVO DO IMPEDIMENTO", "MOTIVO"),
			DataInicio:         row.get("DATA INICIO IMPEDIMENTO", "DATA DO IMPEDIMENTO", "DATA REFERENCIA"),
			Observacoes:        row.get("OBSERVACOES"),
			SnapshotDate:       snapDate,
			SourceURL:          sourceURL,
			SourceFile:         entryName,
			Raw:                row.rawMap(),
		})
	})
}

// StreamCEAF downloads and streams CEAF federal expulsion records from the bulk
// CSV/ZIP endpoint without requiring an API key.
func (c *Client) StreamCEAF(ctx context.Context, opts SnapshotOptions, fn func(CEAFRecord) error) (*SnapshotMeta, error) {
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	required := []string{"CPF", "NOME", "CODIGO DA SANCAO"}
	return c.streamBulkDataset(ctx, DatasetCEAF, opts, required, func(row csvRow, snapDate, sourceURL, entryName string) error {
		return fn(CEAFRecord{
			Cadastro:           row.get("CADASTRO"),
			CodigoSancao:       row.get("CODIGO DA SANCAO"),
			CPF:                row.get("CPF", "CPF DO SANCIONADO"),
			Nome:               row.get("NOME", "NOME DO SANCIONADO"),
			TipoPunicao:        row.get("CATEGORIA DA SANCAO", "TIPO DE PUNICAO", "PUNICAO", "TIPO SANCAO"),
			DataPublicacao:     row.get("DATA PUBLICACAO", "DATA DA PUNICAO"),
			NumeroProcesso:     row.get("NUMERO DO PROCESSO", "PROCESSO"),
			Portaria:           row.get("NUMERO DA PORTARIA", "PORTARIA"),
			PaginaDOU:          row.get("PAGINA DOU"),
			SecaoDOU:           row.get("SECAO DOU"),
			OrgaoLotacao:       row.get("ORGAO DE LOTACAO", "ORGAO SANCIONADOR"),
			UFLotacao:          row.get("UF DE LOTACAO", "UF ORGAO SANCIONADOR"),
			CargoEfetivo:       row.get("CARGO EFETIVO"),
			CargoComissao:      row.get("CARGO EM COMISSAO", "CARGO COMISSAO"),
			FundamentacaoLegal: row.get("FUNDAMENTACAO LEGAL"),
			SnapshotDate:       snapDate,
			SourceURL:          sourceURL,
			SourceFile:         entryName,
			Raw:                row.rawMap(),
		})
	})
}

// StreamAcordosLeniencia downloads and streams Acordos de Leniência records from
// the bulk CSV/ZIP endpoint without requiring an API key.
func (c *Client) StreamAcordosLeniencia(ctx context.Context, opts SnapshotOptions, fn func(AcordoLenienciaRecord) error) (*SnapshotMeta, error) {
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	required := []string{"ID DO ACORDO", "CNPJ DO SANCIONADO", "CNPJ", "RAZAO SOCIAL", "RAZAO SOCIAL CADASTRO RECEITA", "NOME DA EMPRESA"}
	return c.streamBulkDataset(ctx, DatasetAcordosLeniencia, opts, required, func(row csvRow, snapDate, sourceURL, entryName string) error {
		cnpj := row.get("CNPJ DO SANCIONADO", "CNPJ")
		return fn(AcordoLenienciaRecord{
			IDAcordo:            row.get("ID DO ACORDO"),
			CNPJ:                cnpj,
			CNPJDigits:          sanitizeDigitsIfUnmasked(cnpj),
			RazaoSocial:         row.get("RAZAO SOCIAL CADASTRO RECEITA", "RAZAO SOCIAL", "NOME DA EMPRESA", "NOME DO SANCIONADO"),
			Situacao:            row.get("SITUACAO DO ACORDO", "SITUACAO"),
			DataInicio:          row.get("DATA DE INICIO DO ACORDO", "DATA INICIO DO ACORDO", "DATA INICIO"),
			DataFim:             row.get("DATA DE FIM DO ACORDO", "DATA FIM DO ACORDO", "DATA FIM"),
			OrgaoResponsavel:    row.get("ORGAO RESPONSAVEL", "ORGAOS RESPONSAVEIS"),
			QuantidadeProcessos: row.get("QUANTIDADE DE PROCESSOS"),
			TermosAcordo:        row.get("TERMOS DO ACORDO"),
			Observacoes:         row.get("OBSERVACOES"),
			SnapshotDate:        snapDate,
			SourceURL:           sourceURL,
			SourceFile:          entryName,
			Raw:                 row.rawMap(),
		})
	})
}

func (c *Client) downloadURL(dataset Dataset, opts SnapshotOptions) (rawURL string, explicitDate string, err error) {
	if strings.TrimSpace(opts.Date) != "" {
		t, err := parseFlexibleDate(opts.Date)
		if err != nil {
			return "", "", err
		}
		return fmt.Sprintf("%s/%s/%s", c.downloadsBaseURL, string(dataset), t.Format("20060102")), t.Format("2006-01-02"), nil
	}
	return fmt.Sprintf("%s/%s", c.downloadsBaseURL, string(dataset)), "", nil
}

func (c *Client) streamBulkDataset(
	ctx context.Context,
	dataset Dataset,
	opts SnapshotOptions,
	requiredAnyHeader []string,
	onRow func(row csvRow, snapDate, sourceURL, entryName string) error,
) (*SnapshotMeta, error) {
	rawURL, explicitDate, err := c.downloadURL(dataset, opts)
	if err != nil {
		return nil, err
	}
	headers, err := c.baseHeaders(false)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: opts.CacheDays,
		Headers:   headers,
	})
	if err != nil {
		return nil, err
	}
	if looksLikeHTML(resp.Body) {
		return nil, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
	}
	if len(bytes.TrimSpace(resp.Body)) == 0 {
		return nil, fmt.Errorf("%w: empty payload from %s", ErrUnexpectedCSVContract, rawURL)
	}

	meta := &SnapshotMeta{
		Dataset:   dataset,
		SourceURL: rawURL,
		Manifest:  resp.Manifest,
	}

	if isZIPPayload(resp.Body) {
		zr, err := zip.NewReader(bytes.NewReader(resp.Body), int64(len(resp.Body)))
		if err != nil {
			return nil, fmt.Errorf("%w: invalid ZIP from %s: %v", ErrUnexpectedCSVContract, rawURL, err)
		}
		var csvEntries []*zip.File
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() {
				continue
			}
			if strings.HasSuffix(strings.ToLower(zf.Name), ".csv") {
				csvEntries = append(csvEntries, zf)
			}
		}
		if len(csvEntries) == 0 {
			return nil, fmt.Errorf("%w: ZIP from %s contains no CSV files", ErrUnexpectedCSVContract, rawURL)
		}

		snapDate := explicitDate
		if snapDate == "" {
			snapDate = inferSnapshotDate(csvEntries[0].Name, resp.Manifest.LastModified, c.now())
		}
		meta.SnapshotDate = snapDate

		for _, zf := range csvEntries {
			meta.SourceFiles = append(meta.SourceFiles, zf.Name)
			rc, err := zf.Open()
			if err != nil {
				return nil, fmt.Errorf("%w: open ZIP entry %q: %v", ErrUnexpectedCSVContract, zf.Name, err)
			}
			rows, streamErr := streamCSVStream(rc, requiredAnyHeader, func(row csvRow) error {
				return onRow(row, snapDate, rawURL, zf.Name)
			})
			closeErr := rc.Close()
			if streamErr != nil {
				return nil, streamErr
			}
			if closeErr != nil {
				return nil, fmt.Errorf("%w: close ZIP entry %q: %v", ErrUnexpectedCSVContract, zf.Name, closeErr)
			}
			meta.RowCount += rows
		}
		return meta, nil
	}

	// Fallback: direct CSV response (not wrapped in ZIP).
	snapDate := explicitDate
	if snapDate == "" {
		snapDate = inferSnapshotDate(path.Base(rawURL), resp.Manifest.LastModified, c.now())
	}
	meta.SnapshotDate = snapDate
	entryName := path.Base(rawURL)
	meta.SourceFiles = []string{entryName}
	rows, err := streamCSVStream(bytes.NewReader(resp.Body), requiredAnyHeader, func(row csvRow) error {
		return onRow(row, snapDate, rawURL, entryName)
	})
	if err != nil {
		return nil, err
	}
	meta.RowCount = rows
	return meta, nil
}

func streamCSVStream(r io.Reader, requiredAnyHeader []string, onRow func(csvRow) error) (int, error) {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return 0, err
	}
	if len(requiredAnyHeader) > 0 {
		matched := false
		for _, candidate := range requiredAnyHeader {
			if _, ok := reader.normIndex[normalizeHeaderKey(candidate)]; ok {
				matched = true
				break
			}
		}
		if !matched {
			return 0, fmt.Errorf("%w: missing expected columns (%s)", ErrUnexpectedCSVContract, strings.Join(requiredAnyHeader, ", "))
		}
	}

	count := 0
	for {
		row, ok, err := reader.Next()
		if err != nil {
			return count, err
		}
		if !ok {
			return count, nil
		}
		if err := onRow(row); err != nil {
			return count, err
		}
		count++
	}
}

func isZIPPayload(body []byte) bool {
	return len(body) >= 4 && body[0] == 'P' && body[1] == 'K' &&
		((body[2] == 0x03 && body[3] == 0x04) || (body[2] == 0x05 && body[3] == 0x06))
}

func inferSnapshotDate(entryName, lastModified string, fallbackNow time.Time) string {
	base := path.Base(entryName)
	if len(base) >= 8 && isASCIIDigits(base[:8]) {
		if t, err := time.Parse("20060102", base[:8]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if strings.TrimSpace(lastModified) != "" {
		if t, err := http.ParseTime(lastModified); err == nil {
			return t.UTC().Format("2006-01-02")
		}
	}
	return fallbackNow.UTC().Format("2006-01-02")
}

func sanitizeDigitsIfUnmasked(raw string) string {
	if strings.ContainsRune(raw, '*') {
		return ""
	}
	d := sanitizeDigits(raw)
	if len(d) == 11 || len(d) == 14 {
		return d
	}
	return ""
}

// ValidateDataset reports whether d is a supported bulk download dataset.
func ValidateDataset(d Dataset) error {
	switch d {
	case DatasetCEIS, DatasetCNEP, DatasetCEPIM, DatasetCEAF, DatasetAcordosLeniencia:
		return nil
	default:
		return fmt.Errorf("%w: unsupported dataset %q", ErrInvalidParams, d)
	}
}
