package tse

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

func (c *Client) streamCSVRows(ctx context.Context, url string, year int, prefixes []string, fn func(CSVRow) error) error {
	return c.streamZIPCSV(ctx, url, year, prefixes, func(_ string, r io.Reader) error {
		reader, err := newCSVRowReader(r)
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
			if err := fn(row); err != nil {
				return err
			}
		}
	})
}

func (c *Client) streamCSVRowsWithFallbacks(ctx context.Context, urls []string, year int, prefixes []string, fn func(CSVRow) error) error {
	var lastErr error
	for _, url := range urls {
		err := c.streamCSVRows(ctx, url, year, prefixes, fn)
		if err == nil {
			return nil
		}
		if errors.Is(err, ErrPackageUnavailable) {
			lastErr = err
			continue
		}
		return err
	}
	if lastErr != nil {
		return lastErr
	}
	return ErrPackageUnavailable
}

// StreamCandidatos streams candidate registration records for year from consulta_cand.
func (c *Client) StreamCandidatos(ctx context.Context, year int, fn func(Candidato) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	return c.streamCSVRows(ctx, c.CandidatesURL(year), year, []string{"consulta_cand"}, func(row CSVRow) error {
		rawResult := FirstField(row, "DS_SIT_TOT_TURNO", "DESC_SIT_TOT_TURNO", "DESC_SIT_CAND_TOT")
		resultLabel, elected := normalizeResult(rawResult)
		return fn(Candidato{
			Year:                year,
			SQCandidato:         FirstField(row, "SQ_CANDIDATO", "SEQUENCIAL_CANDIDATO", "Sequencial Candidato"),
			CPF:                 FirstField(row, "NR_CPF_CANDIDATO", "CPF_CANDIDATO", "CPF candidato", "CPF do candidato"),
			Nome:                FirstField(row, "NM_CANDIDATO", "NOME_CANDIDATO", "Nome candidato"),
			NomeUrna:            FirstField(row, "NM_URNA_CANDIDATO", "NOME_URNA_CANDIDATO"),
			Numero:              FirstField(row, "NR_CANDIDATO", "NUMERO_CANDIDATO", "NR_CAND", "Número candidato", "Numero candidato"),
			CargoCodigo:         FirstField(row, "CD_CARGO", "COD_CARGO"),
			Cargo:               FirstField(row, "DS_CARGO", "DESCRICAO_CARGO", "Cargo"),
			Partido:             FirstField(row, "SG_PARTIDO", "SIGLA_PARTIDO", "Sigla Partido", "Sigla  Partido"),
			UF:                  FirstField(row, "SG_UF", "UF", "SG_UE_SUPERIOR"),
			MunicipioCodigo:     FirstField(row, "SG_UE", "SIGLA_UE", "CD_MUNICIPIO", "Número UE", "Numero UE", "Sigla da UE"),
			Municipio:           FirstField(row, "NM_UE", "DS_UE", "DESCRICAO_UE", "NM_MUNICIPIO", "Município", "Municipio", "Nome da UE"),
			SituacaoCandidatura: FirstField(row, "DS_SITUACAO_CANDIDATURA"),
			DetalheSituacao:     FirstField(row, "DS_DETALHE_SITUACAO_CAND"),
			Resultado:           resultLabel,
			Eleito:              elected,
			Turno:               parseOptionalInt(FirstField(row, "NR_TURNO", "NUM_TURNO")),
		})
	})
}

// StreamBens streams declared candidate assets for year from bem_candidato.
func (c *Client) StreamBens(ctx context.Context, year int, fn func(BemCandidato) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	return c.streamCSVRows(ctx, c.AssetsURL(year), year, []string{"bem_candidato"}, func(row CSVRow) error {
		valCents, err := parseOptionalCents(FirstField(row, "VR_BEM_CANDIDATO", "VR_BEM", "VALOR_BEM"))
		if err != nil {
			return err
		}
		return fn(BemCandidato{
			Year:        year,
			SQCandidato: FirstField(row, "SQ_CANDIDATO", "SEQUENCIAL_CANDIDATO", "Sequencial Candidato"),
			UF:          FirstField(row, "SG_UF", "UF"),
			Ordem:       parseOptionalInt(FirstField(row, "NR_ORDEM_CANDIDATO", "NR_ORDEM_BEM_CANDIDATO", "SQ_ORDEM")),
			TipoCodigo:  FirstField(row, "CD_TIPO_BEM_CANDIDATO", "CD_TIPO_BEM"),
			Tipo:        FirstField(row, "DS_TIPO_BEM_CANDIDATO", "DS_TIPO_BEM"),
			Descricao:   FirstField(row, "DS_BEM_CANDIDATO", "DS_BEM"),
			ValorCents:  valCents,
		})
	})
}

// StreamReceitas streams candidate campaign revenue records for year, trying the
// year-specific accounts URL and historical fallbacks on 404.
func (c *Client) StreamReceitas(ctx context.Context, year int, fn func(Receita) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	prefixes := []string{"receitas_candidatos", "receitas"}
	return c.streamCSVRowsWithFallbacks(ctx, c.AccountsCandidateURLs(year), year, prefixes, func(row CSVRow) error {
		valCents, err := parseOptionalCents(FirstField(row, "VR_RECEITA", "VALOR_RECEITA", "Valor receita"))
		if err != nil {
			return err
		}
		origin := FirstField(row, "DS_ORIGEM_RECEITA", "DESC_ORIGEM_RECEITA", "TIPO_RECEITA", "Tipo receita", "DS_TITULO")
		source := FirstField(row, "DS_FONTE_RECEITA", "DS_FONTE_RECURSO", "FONTE_RECURSO", "Fonte recurso", "DS_ESP_RECURSO")
		return fn(Receita{
			Year:                    year,
			SQCandidato:             FirstField(row, "SQ_CANDIDATO", "SEQUENCIAL_CANDIDATO", "Sequencial Candidato"),
			UF:                      FirstField(row, "SG_UF", "UF", "SG_UE_SUPERIOR"),
			Partido:                 FirstField(row, "SG_PARTIDO", "SIGLA_PARTIDO", "Sigla Partido", "Sigla  Partido"),
			Cargo:                   FirstField(row, "DS_CARGO", "DESCRICAO_CARGO", "Cargo"),
			DoadorCPFCNPJ:           FirstField(row, "NR_CPF_CNPJ_DOADOR", "CPF_CNPJ_DOADOR"),
			DoadorNome:              FirstField(row, "NM_DOADOR_RFB", "NM_DOADOR", "NOME_DOADOR"),
			DoadorOriginarioCPFCNPJ: FirstField(row, "NR_CPF_CNPJ_DOADOR_ORIGINARIO"),
			DoadorOriginarioNome:    FirstField(row, "NM_DOADOR_ORIGINARIO_RFB", "NM_DOADOR_ORIGINARIO"),
			Origem:                  origin,
			Fonte:                   source,
			Classificacao:           ClassifyRevenue(origin, source),
			Data:                    FirstField(row, "DT_RECEITA", "DATA_RECEITA"),
			ValorCents:              valCents,
		})
	})
}

// StreamDespesas streams candidate campaign expense records for year, kept
// strictly separate from revenues and parliamentary quota (CEAP/CEAPS).
func (c *Client) StreamDespesas(ctx context.Context, year int, fn func(Despesa) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	prefixes := []string{"despesas_contratadas_candidatos", "despesas_candidatos", "despesas"}
	return c.streamCSVRowsWithFallbacks(ctx, c.AccountsCandidateURLs(year), year, prefixes, func(row CSVRow) error {
		valCents, err := parseOptionalCents(FirstField(row, "VR_DESPESA_CONTRATADA", "VR_DESPESA", "VALOR_DESPESA", "VR_PAGAMENTO", "Valor despesa"))
		if err != nil {
			return err
		}
		return fn(Despesa{
			Year:              year,
			SQCandidato:       FirstField(row, "SQ_CANDIDATO", "SEQUENCIAL_CANDIDATO", "Sequencial Candidato"),
			UF:                FirstField(row, "SG_UF", "UF", "SG_UE_SUPERIOR"),
			Partido:           FirstField(row, "SG_PARTIDO", "SIGLA_PARTIDO", "Sigla Partido", "Sigla  Partido"),
			Cargo:             FirstField(row, "DS_CARGO", "DESCRICAO_CARGO", "Cargo"),
			FornecedorCPFCNPJ: FirstField(row, "NR_CPF_CNPJ_FORNECEDOR", "CPF_CNPJ_FORNECEDOR", "CD_CPF_CNPJ_FORNECEDOR", "CPF/CNPJ do fornecedor"),
			FornecedorNome:    FirstField(row, "NM_FORNECEDOR_RFB", "NM_FORNECEDOR", "NOME_FORNECEDOR", "Nome do fornecedor (Receita Federal)", "Nome do fornecedor"),
			Categoria:         FirstField(row, "DS_ORIGEM_DESPESA", "DS_TIPO_DESPESA", "DESC_TIPO_DESPESA", "TIPO_DESPESA", "Tipo despesa", "DS_TITULO"),
			Descricao:         FirstField(row, "DS_DESPESA", "DESCRICAO_DESPESA"),
			Data:              FirstField(row, "DT_DESPESA", "DATA_DESPESA"),
			Documento:         FirstField(row, "NR_DOCUMENTO", "NUMERO_DOCUMENTO"),
			ValorCents:        valCents,
		})
	})
}

// StreamResultados streams voting results by municipality and electoral zone for year.
func (c *Client) StreamResultados(ctx context.Context, year int, fn func(Resultado) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	return c.streamCSVRows(ctx, c.ResultsURL(year), year, []string{"votacao_candidato_munzona"}, func(row CSVRow) error {
		rawSit := FirstField(row, "DS_SIT_TOT_TURNO", "DESC_SIT_TOT_TURNO", "DESC_SIT_CAND_TOT")
		sitLabel, elected := normalizeResult(rawSit)
		return fn(Resultado{
			Year:                year,
			Turno:               parseOptionalInt(FirstField(row, "NR_TURNO", "NUM_TURNO")),
			SQCandidato:         FirstField(row, "SQ_CANDIDATO", "SEQUENCIAL_CANDIDATO", "Sequencial Candidato"),
			NumeroCandidato:     FirstField(row, "NR_CANDIDATO", "NUMERO_CANDIDATO"),
			NomeCandidato:       FirstField(row, "NM_CANDIDATO", "NOME_CANDIDATO"),
			NomeUrna:            FirstField(row, "NM_URNA_CANDIDATO", "NOME_URNA_CANDIDATO"),
			CargoCodigo:         FirstField(row, "CD_CARGO", "COD_CARGO"),
			Cargo:               FirstField(row, "DS_CARGO", "DESCRICAO_CARGO"),
			Partido:             FirstField(row, "SG_PARTIDO", "SIGLA_PARTIDO"),
			UF:                  FirstField(row, "SG_UF", "UF"),
			MunicipioCodigo:     FirstField(row, "CD_MUNICIPIO", "SG_UE", "SIGLA_UE"),
			Municipio:           FirstField(row, "NM_MUNICIPIO", "NM_UE"),
			Zona:                parseOptionalInt(FirstField(row, "NR_ZONA", "NUM_ZONA")),
			Votos:               parseOptionalInt64(FirstField(row, "QT_VOTOS_NOMINAIS_VALIDOS", "QT_VOTOS_NOMINAIS", "QTD_VOTOS_NOMINAIS")),
			SituacaoTotalizacao: sitLabel,
			Eleito:              elected,
		})
	})
}

// StreamEleitorado streams electorate profile records for year from perfil_eleitorado.
func (c *Client) StreamEleitorado(ctx context.Context, year int, fn func(Eleitorado) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	return c.streamCSVRows(ctx, c.ElectorateURL(year), year, []string{"perfil_eleitorado"}, func(row CSVRow) error {
		return fn(Eleitorado{
			Year:            year,
			UF:              FirstField(row, "SG_UF", "UF"),
			MunicipioCodigo: FirstField(row, "CD_MUNICIPIO", "COD_MUNICIPIO"),
			Municipio:       FirstField(row, "NM_MUNICIPIO", "NOME_MUNICIPIO"),
			Zona:            parseOptionalInt(FirstField(row, "NR_ZONA", "NUM_ZONA")),
			Genero:          FirstField(row, "DS_GENERO", "DESC_GENERO"),
			FaixaEtaria:     FirstField(row, "DS_FAIXA_ETARIA", "DESC_FAIXA_ETARIA"),
			Escolaridade:    FirstField(row, "DS_GRAU_ESCOLARIDADE", "DESC_GRAU_ESCOLARIDADE"),
			EstadoCivil:     FirstField(row, "DS_ESTADO_CIVIL", "DESC_ESTADO_CIVIL"),
			Quantidade:      parseOptionalInt64(FirstField(row, "QT_ELEITORES_PERFIL", "QTD_ELEITORES_PERFIL", "QT_ELEITORES")),
		})
	})
}

// StreamMunicipiosIBGE streams the official TSE x IBGE municipality crosswalk.
func (c *Client) StreamMunicipiosIBGE(ctx context.Context, fn func(MunicipioIBGE) error) error {
	if fn == nil {
		return errors.New("tse: callback must not be nil")
	}
	prefixes := []string{"municipio_tse_ibge", "correspondencia", ""}
	return c.streamCSVRows(ctx, c.MunicipalityCrosswalkURL(), 0, prefixes, func(row CSVRow) error {
		return fn(MunicipioIBGE{
			UF:         FirstField(row, "SG_UF", "UF"),
			CodigoTSE:  FirstField(row, "CD_MUNICIPIO_TSE", "CD_MUNICIPIO", "COD_MUNICIPIO_TSE"),
			NomeTSE:    FirstField(row, "NM_MUNICIPIO_TSE", "NM_MUNICIPIO", "NOME_MUNICIPIO_TSE"),
			CodigoIBGE: FirstField(row, "CD_MUNICIPIO_IBGE", "CD_IBGE", "COD_MUNICIPIO_IBGE"),
			NomeIBGE:   FirstField(row, "NM_MUNICIPIO_IBGE", "NOME_MUNICIPIO_IBGE"),
		})
	})
}

func parseOptionalCents(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := ParseBrazilianCents(raw)
	if err != nil {
		return 0, fmt.Errorf("tse: invalid monetary value %q: %w", raw, err)
	}
	return v, nil
}

func normalizeResult(raw string) (string, bool) {
	cleaned := CleanField(raw)
	upper := strings.ToUpper(cleaned)
	switch upper {
	case "ELEITO POR QP":
		return "Eleito por QP", true
	case "ELEITO POR MÉDIA", "ELEITO POR MEDIA":
		return "Eleito por média", true
	case "ELEITO":
		return "Eleito", true
	case "2º TURNO", "SEGUNDO TURNO":
		return "2º turno", false
	case "SUPLENTE":
		return "Suplente", false
	case "NÃO ELEITO", "NAO ELEITO":
		return "Não eleito", false
	default:
		return cleaned, false
	}
}
