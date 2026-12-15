package trabalho

// CadastroTipo identifies the official MTE registry from which an employer record originates.
type CadastroTipo string

const (
	// CadastroPrincipal represents the main Cadastro de Empregadores ("Lista Suja"
	// do trabalho análogo à escravidão).
	CadastroPrincipal CadastroTipo = "PRINCIPAL"

	// CadastroCEAC represents the Cadastro de Empregadores em Ajustamento de Conduta
	// (Portaria Interministerial nº 18/2024, art. 6º).
	CadastroCEAC CadastroTipo = "CEAC"
)

// EmpregadorListaSuja represents a single employer entry from a dated snapshot of the
// Cadastro de Empregadores ("Lista Suja") or CEAC, preserving provenance metadata.
type EmpregadorListaSuja struct {
	Cadastro                CadastroTipo `json:"cadastro,omitempty"`
	ID                      string       `json:"id,omitempty"`
	Ano                     int          `json:"ano,omitempty"`
	UF                      string       `json:"uf,omitempty"`
	Municipio               string       `json:"municipio,omitempty"`
	Empregador              string       `json:"empregador,omitempty"`
	CNPJCPF                 string       `json:"cnpjCpf,omitempty"`
	Estabelecimento         string       `json:"estabelecimento,omitempty"`
	CNAE                    string       `json:"cnae,omitempty"`
	TrabalhadoresEnvolvidos int          `json:"trabalhadoresEnvolvidos"`
	DecisaoAdministrativa   string       `json:"decisaoAdministrativa,omitempty"`
	DataInclusao            string       `json:"dataInclusao,omitempty"`
	SnapshotAt              string       `json:"snapshotAt,omitempty"`
	SourceURL               string       `json:"sourceUrl,omitempty"`
	SourceRecord            string       `json:"sourceRecord,omitempty"`
}

// ListaSujaParams configures filtering and cache behavior when querying Lista Suja or CEAC.
type ListaSujaParams struct {
	CPFCNPJ          string
	Empregador       string
	UF               string
	Municipio        string
	MinTrabalhadores int
	CacheDays        int
}

// SerieNovoCAGED represents a tabular Novo CAGED record aggregating admissions and
// dismissals by competence, IBGE municipality code, and CNAE.
type SerieNovoCAGED struct {
	Competencia   string `json:"competencia,omitempty"`
	Ano           int    `json:"ano,omitempty"`
	Mes           int    `json:"mes,omitempty"`
	UF            string `json:"uf,omitempty"`
	MunicipioIBGE string `json:"municipioIbge,omitempty"`
	Municipio     string `json:"municipio,omitempty"`
	CNAE          string `json:"cnae,omitempty"`
	CNAESecao     string `json:"cnaeSecao,omitempty"`
	CNAEDescricao string `json:"cnaeDescricao,omitempty"`
	Admissoes     int    `json:"admissoes"`
	Desligamentos int    `json:"desligamentos"`
	Saldo         int    `json:"saldo"`
	SnapshotAt    string `json:"snapshotAt,omitempty"`
	SourceURL     string `json:"sourceUrl,omitempty"`
	SourceRecord  string `json:"sourceRecord,omitempty"`
}

// NovoCAGEDParams configures filtering, period selection, and cache behavior for Novo CAGED.
type NovoCAGEDParams struct {
	Ano           int
	Mes           int
	UF            string
	MunicipioIBGE string
	CNAE          string
	CacheDays     int
}

// ParseOptions configures fallback provenance and period metadata when parsing
// streams directly with ParseListaSujaWithOptions or ParseNovoCAGEDWithOptions.
type ParseOptions struct {
	Cadastro   CadastroTipo
	SnapshotAt string
	SourceURL  string
	Ano        int
	Mes        int
}
