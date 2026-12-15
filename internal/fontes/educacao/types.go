package educacao

import (
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Encoding selects how CSV byte streams are decoded before parsing.
type Encoding int

const (
	// EncodingAuto detects UTF-8 (with or without BOM) vs. ISO-8859-1/Windows-1252 per line.
	EncodingAuto Encoding = iota
	// EncodingUTF8 treats the stream as UTF-8 (stripping an optional BOM and NUL bytes).
	EncodingUTF8
	// EncodingLatin1 decodes ISO-8859-1/Windows-1252 bytes into UTF-8 on the fly.
	EncodingLatin1
)

// Proveniencia records auditable origin metadata for parsed or fetched records.
type Proveniencia struct {
	Fonte     string           `json:"fonte"`
	Conjunto  string           `json:"conjunto,omitempty"`
	Exercicio int              `json:"exercicio,omitempty"`
	SourceURL string           `json:"sourceUrl,omitempty"`
	Arquivo   string           `json:"arquivo,omitempty"`
	Manifest  *coleta.Manifest `json:"manifest,omitempty"`
}

// ParseOptions configures standalone CSV/ZIP streaming parsers.
type ParseOptions struct {
	Exercicio int
	SourceURL string
	Arquivo   string
	Manifest  *coleta.Manifest
	Encoding  Encoding
}

// ProgramaFNDE identifies an official FNDE transfer program.
type ProgramaFNDE string

const (
	// ProgramaPNAE is the Programa Nacional de Alimentação Escolar.
	ProgramaPNAE ProgramaFNDE = "PNAE"
	// ProgramaPNATE is the Programa Nacional de Apoio ao Transporte do Escolar.
	ProgramaPNATE ProgramaFNDE = "PNATE"
	// ProgramaPDDE is the Programa Dinheiro Direto na Escola.
	ProgramaPDDE ProgramaFNDE = "PDDE"
)

// ParseProgramaFNDE normalizes and validates a FNDE program name (PNAE, PNATE, PDDE).
func ParseProgramaFNDE(raw string) (ProgramaFNDE, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case string(ProgramaPNAE):
		return ProgramaPNAE, nil
	case string(ProgramaPNATE):
		return ProgramaPNATE, nil
	case string(ProgramaPDDE):
		return ProgramaPDDE, nil
	default:
		return "", fmt.Errorf("%w: unsupported FNDE program %q (expected PNAE, PNATE, or PDDE)", ErrInvalidParams, raw)
	}
}

// MatriculasCenso holds basic education enrollment counts from the INEP Censo Escolar.
type MatriculasCenso struct {
	Total                   int `json:"total"`
	Infantil                int `json:"infantil,omitempty"`
	Creche                  int `json:"creche,omitempty"`
	PreEscola               int `json:"preEscola,omitempty"`
	Fundamental             int `json:"fundamental,omitempty"`
	FundamentalAnosIniciais int `json:"fundamentalAnosIniciais,omitempty"`
	FundamentalAnosFinais   int `json:"fundamentalAnosFinais,omitempty"`
	Medio                   int `json:"medio,omitempty"`
	Profissional            int `json:"profissional,omitempty"`
	EJA                     int `json:"eja,omitempty"`
	Especial                int `json:"especial,omitempty"`
}

// EscolaCenso represents a single school record from INEP Censo Escolar microdata.
type EscolaCenso struct {
	Ano                   int             `json:"ano,omitempty"`
	CodigoINEP            string          `json:"codigoInep"`
	Nome                  string          `json:"nome"`
	CodigoUF              string          `json:"codigoUf,omitempty"`
	UF                    string          `json:"uf,omitempty"`
	CodigoIBGE            string          `json:"codigoIbge"`
	Municipio             string          `json:"municipio,omitempty"`
	Dependencia           string          `json:"dependencia,omitempty"`
	DependenciaCodigo     string          `json:"dependenciaCodigo,omitempty"`
	Localizacao           string          `json:"localizacao,omitempty"`
	LocalizacaoCodigo     string          `json:"localizacaoCodigo,omitempty"`
	SituacaoFuncionamento string          `json:"situacaoFuncionamento,omitempty"`
	SituacaoCodigo        string          `json:"situacaoCodigo,omitempty"`
	Matriculas            MatriculasCenso `json:"matriculas"`
	DocentesBasica        int             `json:"docentesBasica,omitempty"`
	TurmasBasica          int             `json:"turmasBasica,omitempty"`
	Proveniencia          Proveniencia    `json:"proveniencia"`
}

// ResumoMunicipalCenso aggregates schools and enrollments by IBGE municipality.
type ResumoMunicipalCenso struct {
	Ano              int             `json:"ano,omitempty"`
	CodigoIBGE       string          `json:"codigoIbge"`
	Municipio        string          `json:"municipio,omitempty"`
	UF               string          `json:"uf,omitempty"`
	CodigoUF         string          `json:"codigoUf,omitempty"`
	TotalEscolas     int             `json:"totalEscolas"`
	EscolasAtivas    int             `json:"escolasAtivas"`
	EscolasFederal   int             `json:"escolasFederal"`
	EscolasEstadual  int             `json:"escolasEstadual"`
	EscolasMunicipal int             `json:"escolasMunicipal"`
	EscolasPrivada   int             `json:"escolasPrivada"`
	EscolasUrbana    int             `json:"escolasUrbana"`
	EscolasRural     int             `json:"escolasRural"`
	Matriculas       MatriculasCenso `json:"matriculas"`
	DocentesTotal    int             `json:"docentesTotal"`
	TurmasTotal      int             `json:"turmasTotal"`
	Proveniencia     Proveniencia    `json:"proveniencia"`
}

// CensoQuery configures filtering and fetching for INEP Censo Escolar queries.
type CensoQuery struct {
	Ano          int
	CodigoIBGE   string
	UF           string
	ApenasAtivas bool
	URL          string
	CacheDays    int
}

// CensoEscolasResult holds filtered Censo Escolar school records with coleta provenance.
type CensoEscolasResult struct {
	Escolas   []EscolaCenso   `json:"escolas"`
	Manifest  coleta.Manifest `json:"manifest"`
	SourceURL string          `json:"sourceUrl"`
}

// CensoMunicipiosResult holds municipal Censo Escolar aggregations with coleta provenance.
type CensoMunicipiosResult struct {
	Municipios   []ResumoMunicipalCenso `json:"municipios"`
	TotalEscolas int                    `json:"totalEscolas"`
	Manifest     coleta.Manifest        `json:"manifest"`
	SourceURL    string                 `json:"sourceUrl"`
}

// RepasseFNDE represents a single FNDE transfer record (PNAE, PNATE, or PDDE)
// with monetary values stored in exact integer centavos (int64).
type RepasseFNDE struct {
	Programa          ProgramaFNDE `json:"programa"`
	Ano               int          `json:"ano,omitempty"`
	Mes               int          `json:"mes,omitempty"`
	Parcela           string       `json:"parcela,omitempty"`
	DataPagamento     string       `json:"dataPagamento,omitempty"`
	OrdemBancaria     string       `json:"ordemBancaria,omitempty"`
	UF                string       `json:"uf,omitempty"`
	CodigoIBGE        string       `json:"codigoIbge,omitempty"`
	Municipio         string       `json:"municipio,omitempty"`
	CNPJ              string       `json:"cnpj,omitempty"`
	Entidade          string       `json:"entidade,omitempty"`
	Esfera            string       `json:"esfera,omitempty"`
	CodigoINEP        string       `json:"codigoInep,omitempty"`
	Escola            string       `json:"escola,omitempty"`
	Modalidade        string       `json:"modalidade,omitempty"`
	Destinacao        string       `json:"destinacao,omitempty"`
	AlunosAtendidos   int          `json:"alunosAtendidos,omitempty"`
	ValorCusteioCents int64        `json:"valorCusteioCents,omitempty"`
	ValorCapitalCents int64        `json:"valorCapitalCents,omitempty"`
	ValorCents        int64        `json:"valorCents"`
	ValorRaw          string       `json:"valorRaw,omitempty"`
	Proveniencia      Proveniencia `json:"proveniencia"`
}

// ResumoMunicipalFNDE aggregates FNDE transfers by IBGE municipality (or UF/municipality name).
type ResumoMunicipalFNDE struct {
	Programa           ProgramaFNDE `json:"programa"`
	Ano                int          `json:"ano,omitempty"`
	CodigoIBGE         string       `json:"codigoIbge,omitempty"`
	Municipio          string       `json:"municipio,omitempty"`
	UF                 string       `json:"uf,omitempty"`
	QuantidadeRepasses int          `json:"quantidadeRepasses"`
	TotalValorCents    int64        `json:"totalValorCents"`
	TotalCusteioCents  int64        `json:"totalCusteioCents,omitempty"`
	TotalCapitalCents  int64        `json:"totalCapitalCents,omitempty"`
	CNPJs              []string     `json:"cnpjs,omitempty"`
	Proveniencia       Proveniencia `json:"proveniencia"`
}

// FNDEQuery configures filtering and fetching for FNDE transfer queries.
type FNDEQuery struct {
	Programa   ProgramaFNDE
	Ano        int
	CodigoIBGE string
	UF         string
	CNPJ       string
	URL        string
	CacheDays  int
}

// FNDERepassesResult holds filtered FNDE transfer records with total centavos and provenance.
type FNDERepassesResult struct {
	Repasses        []RepasseFNDE   `json:"repasses"`
	TotalValorCents int64           `json:"totalValorCents"`
	Manifest        coleta.Manifest `json:"manifest"`
	SourceURL       string          `json:"sourceUrl"`
}

// FNDEMunicipiosResult holds municipal FNDE transfer aggregations with provenance.
type FNDEMunicipiosResult struct {
	Municipios      []ResumoMunicipalFNDE `json:"municipios"`
	TotalRepasses   int                   `json:"totalRepasses"`
	TotalValorCents int64                 `json:"totalValorCents"`
	Manifest        coleta.Manifest       `json:"manifest"`
	SourceURL       string                `json:"sourceUrl"`
}
