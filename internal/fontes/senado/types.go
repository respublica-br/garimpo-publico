package senado

import "github.com/respublica-br/garimpo-publico/internal/fontes/coleta"

// CoverageStatus describes whether an individualized endpoint published data.
type CoverageStatus string

const (
	// CoverageCollected indicates the endpoint returned 200 OK with valid data.
	CoverageCollected CoverageStatus = "collected"
	// CoverageUnavailable indicates the endpoint returned HTTP 404 (not zero spending).
	CoverageUnavailable CoverageStatus = "unavailable"
)

// IdentificacaoParlamentar holds the core identification fields for a senator.
type IdentificacaoParlamentar struct {
	CodigoParlamentar       string `json:"CodigoParlamentar"`
	NomeParlamentar         string `json:"NomeParlamentar"`
	NomeCompletoParlamentar string `json:"NomeCompletoParlamentar,omitempty"`
	SexoParlamentar         string `json:"SexoParlamentar,omitempty"`
	FormaTratamento         string `json:"FormaTratamento,omitempty"`
	UrlFotoParlamentar      string `json:"UrlFotoParlamentar,omitempty"`
	UrlPaginaParlamentar    string `json:"UrlPaginaParlamentar,omitempty"`
	EmailParlamentar        string `json:"EmailParlamentar,omitempty"`
	SiglaPartidoParlamentar string `json:"SiglaPartidoParlamentar,omitempty"`
	UfParlamentar           string `json:"UfParlamentar,omitempty"`
}

// DadosBasicosParlamentar holds biographical details returned by /senador/{codigo}.json.
type DadosBasicosParlamentar struct {
	DataNascimento      string `json:"DataNascimento,omitempty"`
	Naturalidade        string `json:"Naturalidade,omitempty"`
	UfNaturalidade      string `json:"UfNaturalidade,omitempty"`
	EnderecoParlamentar string `json:"EnderecoParlamentar,omitempty"`
}

// Legislatura describes a legislative term window.
type Legislatura struct {
	NumeroLegislatura string `json:"NumeroLegislatura"`
	DataInicio        string `json:"DataInicio"`
	DataFim           string `json:"DataFim"`
}

// Exercicio describes an active period within a mandate.
type Exercicio struct {
	CodigoExercicio           string `json:"CodigoExercicio"`
	DataInicio                string `json:"DataInicio"`
	DataFim                   string `json:"DataFim,omitempty"`
	SiglaCausaAfastamento     string `json:"SiglaCausaAfastamento,omitempty"`
	DescricaoCausaAfastamento string `json:"DescricaoCausaAfastamento,omitempty"`
	DataLeitura               string `json:"DataLeitura,omitempty"`
}

// ExerciciosList wraps the XML-mirrored Exercicios container.
type ExerciciosList struct {
	Exercicio FlexList[Exercicio] `json:"Exercicio"`
}

// Suplente describes an alternate senator associated with a mandate.
type Suplente struct {
	DescricaoParticipacao string `json:"DescricaoParticipacao,omitempty"`
	CodigoParlamentar     string `json:"CodigoParlamentar,omitempty"`
	NomeParlamentar       string `json:"NomeParlamentar,omitempty"`
}

// SuplentesList wraps the XML-mirrored Suplentes container.
type SuplentesList struct {
	Suplente FlexList[Suplente] `json:"Suplente"`
}

// Mandato describes a senator's mandate and its exercise periods.
type Mandato struct {
	CodigoMandato                string         `json:"CodigoMandato"`
	UfParlamentar                string         `json:"UfParlamentar,omitempty"`
	DescricaoParticipacao        string         `json:"DescricaoParticipacao,omitempty"`
	PrimeiraLegislaturaDoMandato *Legislatura   `json:"PrimeiraLegislaturaDoMandato,omitempty"`
	SegundaLegislaturaDoMandato  *Legislatura   `json:"SegundaLegislaturaDoMandato,omitempty"`
	Exercicios                   ExerciciosList `json:"Exercicios"`
	Suplentes                    SuplentesList  `json:"Suplentes"`
}

// ParlamentarAtual represents an entry in /senador/lista/atual.json.
type ParlamentarAtual struct {
	IdentificacaoParlamentar IdentificacaoParlamentar `json:"IdentificacaoParlamentar"`
	Mandato                  *Mandato                 `json:"Mandato,omitempty"`
}

// SenadoresAtuaisResult holds the validated current senators list and provenance.
type SenadoresAtuaisResult struct {
	Senadores []ParlamentarAtual
	SourceURL string
	Manifest  coleta.Manifest
}

// ParlamentarDetalhe represents the detail payload of /senador/{codigo}.json.
type ParlamentarDetalhe struct {
	IdentificacaoParlamentar IdentificacaoParlamentar `json:"IdentificacaoParlamentar"`
	DadosBasicosParlamentar  *DadosBasicosParlamentar `json:"DadosBasicosParlamentar,omitempty"`
}

// SenadorResult holds a single senator's profile and provenance.
type SenadorResult struct {
	Parlamentar ParlamentarDetalhe
	SourceURL   string
	Manifest    coleta.Manifest
}

// PartidoInfo describes a political party in affiliation records.
type PartidoInfo struct {
	CodigoPartido string `json:"CodigoPartido,omitempty"`
	SiglaPartido  string `json:"SiglaPartido"`
	NomePartido   string `json:"NomePartido,omitempty"`
}

// Filiacao describes a senator's party affiliation period.
type Filiacao struct {
	Partido         PartidoInfo `json:"Partido"`
	DataFiliacao    string      `json:"DataFiliacao"`
	DataDesfiliacao string      `json:"DataDesfiliacao,omitempty"`
}

// FiliacoesResult holds a senator's party affiliations and provenance.
type FiliacoesResult struct {
	Codigo    string
	Nome      string
	Filiacoes []Filiacao
	SourceURL string
	Manifest  coleta.Manifest
}

// MandatosResult holds a senator's mandates and provenance.
type MandatosResult struct {
	Codigo    string
	Nome      string
	Mandatos  []Mandato
	SourceURL string
	Manifest  coleta.Manifest
}

// MateriasParams configures query parameters for /materia/pesquisa/lista.json.
type MateriasParams struct {
	Sigla             string
	Numero            string
	Ano               int
	Tramitando        string
	CodigoParlamentar string
	NomeAutor         string
	DataInicio        string
	DataFim           string
	PalavraChave      string
	CacheDays         int
}

// Materia represents a legislative bill/process from /materia/pesquisa/lista.json.
type Materia struct {
	Codigo                 string `json:"Codigo"`
	IdentificacaoProcesso  string `json:"IdentificacaoProcesso,omitempty"`
	DescricaoIdentificacao string `json:"DescricaoIdentificacao,omitempty"`
	Sigla                  string `json:"Sigla,omitempty"`
	Numero                 string `json:"Numero,omitempty"`
	Ano                    string `json:"Ano,omitempty"`
	Ementa                 string `json:"Ementa,omitempty"`
	Autor                  string `json:"Autor,omitempty"`
	Data                   string `json:"Data,omitempty"`
	Tramitando             string `json:"Tramitando,omitempty"`
	UrlDetalheMateria      string `json:"UrlDetalheMateria,omitempty"`
}

// MateriasResult holds legislative bills matching a search and provenance.
type MateriasResult struct {
	Materias  []Materia
	SourceURL string
	Manifest  coleta.Manifest
}

// MateriaVotacao identifies the bill associated with a vote.
type MateriaVotacao struct {
	Codigo                 string `json:"Codigo,omitempty"`
	Sigla                  string `json:"Sigla,omitempty"`
	Numero                 string `json:"Numero,omitempty"`
	Ano                    string `json:"Ano,omitempty"`
	Ementa                 string `json:"Ementa,omitempty"`
	DescricaoIdentificacao string `json:"DescricaoIdentificacao,omitempty"`
}

// Votacao represents a senator's vote record from /senador/{codigo}/votacoes.json.
type Votacao struct {
	CodigoSessao        string          `json:"CodigoSessao,omitempty"`
	SiglaCasa           string          `json:"SiglaCasa,omitempty"`
	CodigoSessaoVotacao string          `json:"CodigoSessaoVotacao,omitempty"`
	SequencialSessao    string          `json:"SequencialSessao,omitempty"`
	DataSessao          string          `json:"DataSessao,omitempty"`
	HoraInicio          string          `json:"HoraInicio,omitempty"`
	DescricaoVotacao    string          `json:"DescricaoVotacao,omitempty"`
	Resultado           string          `json:"Resultado,omitempty"`
	SiglaDescricaoVoto  string          `json:"SiglaDescricaoVoto,omitempty"`
	DescricaoVoto       string          `json:"DescricaoVoto,omitempty"`
	Materia             *MateriaVotacao `json:"Materia,omitempty"`
}

// VotacoesResult holds a senator's vote records and provenance.
type VotacoesResult struct {
	Codigo    string
	Nome      string
	Votacoes  []Votacao
	SourceURL string
	Manifest  coleta.Manifest
}

// DespesaCEAPS represents a normalized CEAPS expense record with integer cents.
// Negative ValorReembolsadoCents values represent reversals (estornos).
type DespesaCEAPS struct {
	ID                    string
	Ano                   int
	Mes                   int
	Senador               string
	CodSenador            string
	TipoDespesa           string
	CpfCnpj               string
	Fornecedor            string
	Documento             string
	TipoDocumento         string
	Data                  string
	Detalhamento          string
	ValorReembolsadoCents int64
}

// CEAPSResult holds annual CEAPS expenses and provenance.
type CEAPSResult struct {
	Year      int
	Despesas  []DespesaCEAPS
	SourceURL string
	Manifest  coleta.Manifest
}

// StreamCEAPSResult holds metadata and provenance for a streamed CEAPS CSV.
type StreamCEAPSResult struct {
	Year      int
	Count     int
	SourceURL string
	Manifest  coleta.Manifest
}

// RecursoUtilizado represents an individual resource expense in integer cents.
type RecursoUtilizado struct {
	Ano        int
	Tipo       string
	ValorCents int64
}

// RecursosUtilizadosResult holds individualized resource coverage and expenses.
// Status is CoverageUnavailable when the endpoint returns HTTP 404.
type RecursosUtilizadosResult struct {
	Codigo    string
	Year      int
	Status    CoverageStatus
	Reason    string
	Recursos  []RecursoUtilizado
	SourceURL string
	Manifest  coleta.Manifest
}
