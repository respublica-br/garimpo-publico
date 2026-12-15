package cienciacultura

import "github.com/respublica-br/garimpo-publico/internal/fontes/coleta"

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

// Fonte identifies an official science or culture data source.
type Fonte string

const (
	// FonteSALIC represents the Sistema de Apoio às Leis de Incentivo à Cultura (Lei Rouanet).
	FonteSALIC Fonte = "SALIC"
	// FonteCAPES represents CAPES open datasets (dadosabertos.capes.gov.br).
	FonteCAPES Fonte = "CAPES"
	// FonteCNPq represents CNPq open funding and fellowship tables.
	FonteCNPq Fonte = "CNPq"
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
	Fonte     Fonte
	Conjunto  string
	Exercicio int
	SourceURL string
	Arquivo   string
	Manifest  *coleta.Manifest
	Encoding  Encoding
	Delimiter rune
}

// ProjetoSALIC represents a cultural project from the SALIC / Lei Rouanet REST API
// with monetary values stored in exact integer centavos (int64).
type ProjetoSALIC struct {
	PRONAC               string       `json:"pronac"`
	Nome                 string       `json:"nome"`
	Proponente           string       `json:"proponente,omitempty"`
	CGCCPF               string       `json:"cgccpf,omitempty"`
	UF                   string       `json:"uf,omitempty"`
	Municipio            string       `json:"municipio,omitempty"`
	Area                 string       `json:"area,omitempty"`
	Segmento             string       `json:"segmento,omitempty"`
	Mecanismo            string       `json:"mecanismo,omitempty"`
	Enquadramento        string       `json:"enquadramento,omitempty"`
	Situacao             string       `json:"situacao,omitempty"`
	AnoProjeto           int          `json:"anoProjeto,omitempty"`
	DataInicio           string       `json:"dataInicio,omitempty"`
	DataTermino          string       `json:"dataTermino,omitempty"`
	ValorSolicitadoCents int64        `json:"valorSolicitadoCents"`
	ValorAprovadoCents   int64        `json:"valorAprovadoCents"`
	ValorCaptadoCents    int64        `json:"valorCaptadoCents"`
	ValorProjetoCents    int64        `json:"valorProjetoCents,omitempty"`
	ValorPropostaCents   int64        `json:"valorPropostaCents,omitempty"`
	Proveniencia         Proveniencia `json:"proveniencia"`
}

// ProjetosQuery configures filters and pagination for GET /v1/projetos.
type ProjetosQuery struct {
	PRONAC        string
	Nome          string
	Proponente    string
	CGCCPF        string
	UF            string
	Municipio     string
	Area          string
	Segmento      string
	Mecanismo     string
	Enquadramento string
	Situacao      string
	AnoProjeto    int
	Limit         int
	Offset        int
	MaxPages      int
	CacheDays     int
}

// ProjetosResult holds paginated SALIC projects with full coleta manifest provenance.
type ProjetosResult struct {
	Projetos  []ProjetoSALIC    `json:"projetos"`
	Total     int               `json:"total"`
	Manifests []coleta.Manifest `json:"manifests"`
	SourceURL string            `json:"sourceUrl"`
}

// IncentivadorSALIC represents a donor/incentivador from the SALIC / Lei Rouanet REST API
// with monetary values stored in exact integer centavos (int64).
type IncentivadorSALIC struct {
	CGCCPF          string       `json:"cgccpf"`
	Nome            string       `json:"nome"`
	TipoPessoa      string       `json:"tipoPessoa,omitempty"`
	UF              string       `json:"uf,omitempty"`
	Municipio       string       `json:"municipio,omitempty"`
	Responsavel     string       `json:"responsavel,omitempty"`
	TotalDoadoCents int64        `json:"totalDoadoCents"`
	Proveniencia    Proveniencia `json:"proveniencia"`
}

// IncentivadoresQuery configures filters and pagination for GET /v1/incentivadores.
type IncentivadoresQuery struct {
	CGCCPF     string
	Nome       string
	TipoPessoa string
	UF         string
	Municipio  string
	PRONAC     string
	Limit      int
	Offset     int
	MaxPages   int
	CacheDays  int
}

// IncentivadoresResult holds paginated SALIC incentivadores with full coleta manifest provenance.
type IncentivadoresResult struct {
	Incentivadores []IncentivadorSALIC `json:"incentivadores"`
	Total          int                 `json:"total"`
	Manifests      []coleta.Manifest   `json:"manifests"`
	SourceURL      string              `json:"sourceUrl"`
}

// ProgramaCAPES represents a graduate program record from CAPES open CSV datasets.
type ProgramaCAPES struct {
	Ano                       int          `json:"ano,omitempty"`
	CodigoPrograma            string       `json:"codigoPrograma"`
	NomePrograma              string       `json:"nomePrograma"`
	SiglaIES                  string       `json:"siglaIes,omitempty"`
	NomeIES                   string       `json:"nomeIes,omitempty"`
	CNPJIES                   string       `json:"cnpjIes,omitempty"`
	UF                        string       `json:"uf,omitempty"`
	Municipio                 string       `json:"municipio,omitempty"`
	CodigoIBGE                string       `json:"codigoIbge,omitempty"`
	GrandeArea                string       `json:"grandeArea,omitempty"`
	AreaAvaliacao             string       `json:"areaAvaliacao,omitempty"`
	AreaConhecimento          string       `json:"areaConhecimento,omitempty"`
	Modalidade                string       `json:"modalidade,omitempty"`
	Grau                      string       `json:"grau,omitempty"`
	Conceito                  string       `json:"conceito,omitempty"`
	DependenciaAdministrativa string       `json:"dependenciaAdministrativa,omitempty"`
	Situacao                  string       `json:"situacao,omitempty"`
	Proveniencia              Proveniencia `json:"proveniencia"`
}

// ProgramasQuery configures fetching and filtering for CAPES graduate program CSV datasets.
type ProgramasQuery struct {
	URL            string
	Ano            int
	UF             string
	Municipio      string
	CodigoPrograma string
	AreaAvaliacao  string
	GrandeArea     string
	Conceito       string
	Modalidade     string
	Grau           string
	Encoding       Encoding
	Delimiter      rune
	CacheDays      int
}

// ProgramasResult holds filtered CAPES programs and their coleta manifest provenance.
type ProgramasResult struct {
	Programas []ProgramaCAPES `json:"programas"`
	Manifest  coleta.Manifest `json:"manifest"`
	SourceURL string          `json:"sourceUrl"`
}

// Bolsa represents a fellowship/grant payment or award record from CAPES or CNPq CSV datasets
// with monetary values stored in exact integer centavos (int64).
type Bolsa struct {
	Fonte            Fonte        `json:"fonte"`
	Ano              int          `json:"ano,omitempty"`
	Processo         string       `json:"processo,omitempty"`
	CodigoPrograma   string       `json:"codigoPrograma,omitempty"`
	Programa         string       `json:"programa,omitempty"`
	Chamada          string       `json:"chamada,omitempty"`
	Modalidade       string       `json:"modalidade,omitempty"`
	Nivel            string       `json:"nivel,omitempty"`
	Beneficiario     string       `json:"beneficiario,omitempty"`
	CPF              string       `json:"cpf,omitempty"`
	CPFMascarado     bool         `json:"cpfMascarado,omitempty"`
	SiglaIES         string       `json:"siglaIes,omitempty"`
	Instituicao      string       `json:"instituicao,omitempty"`
	UF               string       `json:"uf,omitempty"`
	Municipio        string       `json:"municipio,omitempty"`
	CodigoIBGE       string       `json:"codigoIbge,omitempty"`
	GrandeArea       string       `json:"grandeArea,omitempty"`
	AreaConhecimento string       `json:"areaConhecimento,omitempty"`
	TituloProjeto    string       `json:"tituloProjeto,omitempty"`
	DataInicio       string       `json:"dataInicio,omitempty"`
	DataTermino      string       `json:"dataTermino,omitempty"`
	QuantidadeMeses  int          `json:"quantidadeMeses,omitempty"`
	Moeda            string       `json:"moeda,omitempty"`
	ValorCents       int64        `json:"valorCents"`
	ValorRaw         string       `json:"valorRaw,omitempty"`
	Proveniencia     Proveniencia `json:"proveniencia"`
}

// BolsasQuery configures fetching and filtering for CAPES or CNPq fellowship CSV datasets.
type BolsasQuery struct {
	URL         string
	Fonte       Fonte
	Ano         int
	UF          string
	Municipio   string
	Programa    string
	Modalidade  string
	Nivel       string
	CPF         string
	Instituicao string
	Encoding    Encoding
	Delimiter   rune
	CacheDays   int
}

// BolsasResult holds filtered CAPES/CNPq fellowship records with total centavos and provenance.
type BolsasResult struct {
	Bolsas          []Bolsa         `json:"bolsas"`
	TotalValorCents int64           `json:"totalValorCents"`
	Manifest        coleta.Manifest `json:"manifest"`
	SourceURL       string          `json:"sourceUrl"`
}
