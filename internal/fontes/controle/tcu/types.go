package tcu

// Acordao represents a record from TCU's annual Acórdãos CSV dataset.
type Acordao struct {
	Key            string `json:"key,omitempty"`
	Tipo           string `json:"tipo,omitempty"`
	Titulo         string `json:"titulo,omitempty"`
	NumeroAcordao  string `json:"numeroAcordao,omitempty"`
	AnoAcordao     int    `json:"anoAcordao,omitempty"`
	Colegiado      string `json:"colegiado,omitempty"`
	NumeroAta      string `json:"numeroAta,omitempty"`
	DataSessao     string `json:"dataSessao,omitempty"`
	NumeroProcesso string `json:"numeroProcesso,omitempty"`
	TipoProcesso   string `json:"tipoProcesso,omitempty"`
	Relator        string `json:"relator,omitempty"`
	Situacao       string `json:"situacao,omitempty"`
	Unidade        string `json:"unidade,omitempty"`
	Entidade       string `json:"entidade,omitempty"`
	Interessados   string `json:"interessados,omitempty"`
	Sumario        string `json:"sumario,omitempty"`
	TextoAcordao   string `json:"textoAcordao,omitempty"`
	Relatorio      string `json:"relatorio,omitempty"`
	Voto           string `json:"voto,omitempty"`
	Quorum         string `json:"quorum,omitempty"`
	Year           int    `json:"year,omitempty"`
	SourceURL      string `json:"sourceUrl,omitempty"`
	SourceRecord   string `json:"sourceRecord,omitempty"`
}

// JurisprudenciaSelecionada represents a record from TCU's Jurisprudência Selecionada CSV dataset.
type JurisprudenciaSelecionada struct {
	Key             string `json:"key,omitempty"`
	NumeroAcordao   string `json:"numeroAcordao,omitempty"`
	AnoAcordao      int    `json:"anoAcordao,omitempty"`
	Colegiado       string `json:"colegiado,omitempty"`
	DataSessao      string `json:"dataSessao,omitempty"`
	Relator         string `json:"relator,omitempty"`
	NumeroProcesso  string `json:"numeroProcesso,omitempty"`
	TipoProcesso    string `json:"tipoProcesso,omitempty"`
	Area            string `json:"area,omitempty"`
	Tema            string `json:"tema,omitempty"`
	Subtema         string `json:"subtema,omitempty"`
	Indexacao       string `json:"indexacao,omitempty"`
	Enunciado       string `json:"enunciado,omitempty"`
	Excerto         string `json:"excerto,omitempty"`
	ReferenciaLegal string `json:"referenciaLegal,omitempty"`
	Publicacao      string `json:"publicacao,omitempty"`
	Year            int    `json:"year,omitempty"`
	SourceURL       string `json:"sourceUrl,omitempty"`
	SourceRecord    string `json:"sourceRecord,omitempty"`
}

// Sumula represents a record from TCU's Súmulas CSV dataset.
type Sumula struct {
	Key             string `json:"key,omitempty"`
	Numero          string `json:"numero,omitempty"`
	Titulo          string `json:"titulo,omitempty"`
	Enunciado       string `json:"enunciado,omitempty"`
	Data            string `json:"data,omitempty"`
	VigenteRaw      string `json:"vigenteRaw,omitempty"`
	Vigente         bool   `json:"vigente"`
	Area            string `json:"area,omitempty"`
	Tema            string `json:"tema,omitempty"`
	Subtema         string `json:"subtema,omitempty"`
	Indexacao       string `json:"indexacao,omitempty"`
	ReferenciaLegal string `json:"referenciaLegal,omitempty"`
	Precedentes     string `json:"precedentes,omitempty"`
	Year            int    `json:"year,omitempty"`
	SourceURL       string `json:"sourceUrl,omitempty"`
	SourceRecord    string `json:"sourceRecord,omitempty"`
}

// RespostaConsulta represents a record from TCU's Respostas a Consultas CSV dataset.
type RespostaConsulta struct {
	Key            string `json:"key,omitempty"`
	NumeroAcordao  string `json:"numeroAcordao,omitempty"`
	AnoAcordao     int    `json:"anoAcordao,omitempty"`
	Colegiado      string `json:"colegiado,omitempty"`
	DataSessao     string `json:"dataSessao,omitempty"`
	Relator        string `json:"relator,omitempty"`
	NumeroProcesso string `json:"numeroProcesso,omitempty"`
	Consulente     string `json:"consulente,omitempty"`
	Area           string `json:"area,omitempty"`
	Tema           string `json:"tema,omitempty"`
	Subtema        string `json:"subtema,omitempty"`
	Indexacao      string `json:"indexacao,omitempty"`
	Enunciado      string `json:"enunciado,omitempty"`
	Excerto        string `json:"excerto,omitempty"`
	Year           int    `json:"year,omitempty"`
	SourceURL      string `json:"sourceUrl,omitempty"`
	SourceRecord   string `json:"sourceRecord,omitempty"`
}

// LicitanteInidoneo represents an entry in TCU's Licitantes Inidôneos registry
// (Art. 46 of Law 8.443/1992 — bar on participating in federal public bidding).
// Strictly distinct from Inabilitado and ContaIrregular.
type LicitanteInidoneo struct {
	CPFCNPJ             string `json:"cpfCnpj,omitempty"`
	Nome                string `json:"nome,omitempty"`
	UF                  string `json:"uf,omitempty"`
	Processo            string `json:"processo,omitempty"`
	Deliberacao         string `json:"deliberacao,omitempty"`
	DataTransitoJulgado string `json:"dataTransitoJulgado,omitempty"`
	DataInicio          string `json:"dataInicio,omitempty"`
	DataFinal           string `json:"dataFinal,omitempty"`
	Observacao          string `json:"observacao,omitempty"`
	SnapshotAt          string `json:"snapshotAt,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// Inabilitado represents an entry in TCU's Inabilitados para Cargo em Comissão
// registry (Art. 60 of Law 8.443/1992 — natural persons barred from commissioned
// offices or positions of trust). Strictly distinct from LicitanteInidoneo and
// ContaIrregular.
type Inabilitado struct {
	CPF                 string `json:"cpf,omitempty"`
	Nome                string `json:"nome,omitempty"`
	UF                  string `json:"uf,omitempty"`
	Processo            string `json:"processo,omitempty"`
	Deliberacao         string `json:"deliberacao,omitempty"`
	DataTransitoJulgado string `json:"dataTransitoJulgado,omitempty"`
	DataInicio          string `json:"dataInicio,omitempty"`
	DataFinal           string `json:"dataFinal,omitempty"`
	Observacao          string `json:"observacao,omitempty"`
	SnapshotAt          string `json:"snapshotAt,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// ContaIrregular represents an entry in TCU's CADIRREG (Cadastro de Contas
// Julgadas Irregulares). Strictly distinct from LicitanteInidoneo and Inabilitado.
type ContaIrregular struct {
	CPFCNPJ             string `json:"cpfCnpj,omitempty"`
	Nome                string `json:"nome,omitempty"`
	UF                  string `json:"uf,omitempty"`
	Municipio           string `json:"municipio,omitempty"`
	CargoFuncao         string `json:"cargoFuncao,omitempty"`
	Entidade            string `json:"entidade,omitempty"`
	Processo            string `json:"processo,omitempty"`
	Deliberacao         string `json:"deliberacao,omitempty"`
	DataJulgamento      string `json:"dataJulgamento,omitempty"`
	DataTransitoJulgado string `json:"dataTransitoJulgado,omitempty"`
	DataFinal           string `json:"dataFinal,omitempty"`
	Situacao            string `json:"situacao,omitempty"`
	SnapshotAt          string `json:"snapshotAt,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// LicitantesInidoneosParams configures queries against the Licitantes Inidôneos registry.
type LicitantesInidoneosParams struct {
	CPFCNPJ   string
	Nome      string
	UF        string
	CacheDays int
}

// InabilitadosParams configures queries against the Inabilitados registry.
type InabilitadosParams struct {
	CPF       string
	Nome      string
	UF        string
	CacheDays int
}

// ContasIrregularesParams configures queries against the CADIRREG (Contas Irregulares) registry.
type ContasIrregularesParams struct {
	CPFCNPJ   string
	Nome      string
	UF        string
	CacheDays int
}
