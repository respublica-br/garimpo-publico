package tse

// RevenueClass categorizes campaign revenue sources.
type RevenueClass string

const (
	// RevenueFEFC identifies Fundo Especial de Financiamento de Campanha.
	RevenueFEFC RevenueClass = "FEFC"
	// RevenueFundoPartidario identifies Fundo Partidário resources.
	RevenueFundoPartidario RevenueClass = "FundoPartidario"
	// RevenuePessoaFisica identifies individual and crowdfunding donations.
	RevenuePessoaFisica RevenueClass = "PessoaFisica"
	// RevenueRecursosProprios identifies candidate self-financing.
	RevenueRecursosProprios RevenueClass = "RecursosProprios"
	// RevenueOutros identifies all other campaign revenue sources.
	RevenueOutros RevenueClass = "Outros"
)

// Candidato represents a candidate registration record from consulta_cand.
// CPF may be empty when TSE masks it with sentinel -4.
type Candidato struct {
	Year                int
	SQCandidato         string
	CPF                 string
	Nome                string
	NomeUrna            string
	Numero              string
	CargoCodigo         string
	Cargo               string
	Partido             string
	UF                  string
	MunicipioCodigo     string
	Municipio           string
	SituacaoCandidatura string
	DetalheSituacao     string
	Resultado           string
	Eleito              bool
	Turno               int
}

// BemCandidato represents a declared asset item from bem_candidato.
type BemCandidato struct {
	Year        int
	SQCandidato string
	UF          string
	Ordem       int
	TipoCodigo  string
	Tipo        string
	Descricao   string
	ValorCents  int64
}

// Receita represents a campaign revenue record from prestação de contas de candidatos.
type Receita struct {
	Year                    int
	SQCandidato             string
	UF                      string
	Partido                 string
	Cargo                   string
	DoadorCPFCNPJ           string
	DoadorNome              string
	DoadorOriginarioCPFCNPJ string
	DoadorOriginarioNome    string
	Origem                  string
	Fonte                   string
	Classificacao           RevenueClass
	Data                    string
	ValorCents              int64
}

// Despesa represents a campaign expense record from prestação de contas de candidatos.
// Kept strictly separate from revenues and parliamentary quota (CEAP/CEAPS).
type Despesa struct {
	Year              int
	SQCandidato       string
	UF                string
	Partido           string
	Cargo             string
	FornecedorCPFCNPJ string
	FornecedorNome    string
	Categoria         string
	Descricao         string
	Data              string
	Documento         string
	ValorCents        int64
}

// Resultado represents a voting result row by municipality and electoral zone.
type Resultado struct {
	Year                int
	Turno               int
	SQCandidato         string
	NumeroCandidato     string
	NomeCandidato       string
	NomeUrna            string
	CargoCodigo         string
	Cargo               string
	Partido             string
	UF                  string
	MunicipioCodigo     string
	Municipio           string
	Zona                int
	Votos               int64
	SituacaoTotalizacao string
	Eleito              bool
}

// Eleitorado represents an aggregated electorate profile row from perfil_eleitorado.
type Eleitorado struct {
	Year            int
	UF              string
	MunicipioCodigo string
	Municipio       string
	Zona            int
	Genero          string
	FaixaEtaria     string
	Escolaridade    string
	EstadoCivil     string
	Quantidade      int64
}

// MunicipioIBGE represents a row in the official TSE x IBGE municipality crosswalk.
type MunicipioIBGE struct {
	UF         string
	CodigoTSE  string
	NomeTSE    string
	CodigoIBGE string
	NomeIBGE   string
}
