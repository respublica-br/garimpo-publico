package receitacnpj

import "github.com/respublica-br/garimpo-publico/internal/fontes/coleta"

// DominioKind identifies one of the RFB CNPJ domain reference tables.
type DominioKind string

const (
	// DominioCNAE identifies Cnaes.zip (CNAE 7-digit activity codes).
	DominioCNAE DominioKind = "Cnaes"
	// DominioMunicipio identifies Municipios.zip (RFB/TOM municipality codes, not IBGE).
	DominioMunicipio DominioKind = "Municipios"
	// DominioNatureza identifies Naturezas.zip (legal nature codes).
	DominioNatureza DominioKind = "Naturezas"
	// DominioQualificacao identifies Qualificacoes.zip (partner/representative qualification codes).
	DominioQualificacao DominioKind = "Qualificacoes"
	// DominioPais identifies Paises.zip (country codes).
	DominioPais DominioKind = "Paises"
	// DominioMotivo identifies Motivos.zip (registration status reason codes).
	DominioMotivo DominioKind = "Motivos"
)

// RFB Estabelecimento matriz/filial codes.
const (
	MatrizFilialMatriz = "1"
	MatrizFilialFilial = "2"
)

// RFB Estabelecimento cadastral status codes.
const (
	SituacaoNula     = "01"
	SituacaoAtiva    = "02"
	SituacaoSuspensa = "03"
	SituacaoInapta   = "04"
	SituacaoBaixada  = "08"
)

// RFB Socio identifier codes.
const (
	SocioPessoaJuridica = "1"
	SocioPessoaFisica   = "2"
	SocioEstrangeiro    = "3"
)

// RFB Empresa size (porte) codes.
const (
	PorteNaoInformado        = "00"
	PorteMicroEmpresa        = "01"
	PorteEmpresaPequenoPorte = "03"
	PorteDemais              = "05"
)

// Empresa represents a legal entity record from RFB Empresas{0..9}.zip.
type Empresa struct {
	Snapshot                  string
	CNPJBasico                string
	RazaoSocial               string
	NaturezaJuridica          string
	QualificacaoResponsavel   string
	CapitalSocialCents        int64
	CapitalSocialRaw          string
	Porte                     string
	EnteFederativoResponsavel string
}

// Estabelecimento represents an establishment (headquarters or branch) record
// from RFB Estabelecimentos{0..9}.zip.
// Note: MunicipioRFB is the RFB/TOM code, not the 7-digit IBGE municipality code.
type Estabelecimento struct {
	Snapshot                  string
	CNPJ                      string
	CNPJBasico                string
	CNPJOrdem                 string
	CNPJDV                    string
	IdentificadorMatrizFilial string
	NomeFantasia              string
	SituacaoCadastral         string
	DataSituacaoCadastral     string
	MotivoSituacaoCadastral   string
	CidadeExterior            string
	Pais                      string
	DataInicioAtividade       string
	CNAEFiscalPrincipal       string
	CNAEsSecundarios          []string
	TipoLogradouro            string
	Logradouro                string
	Numero                    string
	Complemento               string
	Bairro                    string
	CEP                       string
	UF                        string
	MunicipioRFB              string
	DDD1                      string
	Telefone1                 string
	DDD2                      string
	Telefone2                 string
	DDDFax                    string
	Fax                       string
	Email                     string
	SituacaoEspecial          string
	DataSituacaoEspecial      string
}

// IsMatriz reports whether the establishment is the headquarters ("1").
func (e Estabelecimento) IsMatriz() bool {
	return e.IdentificadorMatrizFilial == MatrizFilialMatriz
}

// IsAtiva reports whether the establishment has active cadastral status ("02").
func (e Estabelecimento) IsAtiva() bool {
	return e.SituacaoCadastral == SituacaoAtiva
}

// Socio represents a partner/shareholder (QSA) record from RFB Socios{0..9}.zip.
// CPFCNPJSocio and RepresentanteLegalCPF preserve RFB masking (e.g. "***123456**")
// verbatim without attempting to unmask or complete the CPF.
type Socio struct {
	Snapshot                  string
	CNPJBasico                string
	IdentificadorSocio        string
	NomeSocio                 string
	CPFCNPJSocio              string
	QualificacaoSocio         string
	DataEntradaSociedade      string
	Pais                      string
	RepresentanteLegalCPF     string
	NomeRepresentante         string
	QualificacaoRepresentante string
	FaixaEtaria               string
}

// Simples represents a Simples Nacional / MEI tax regime record from RFB Simples.zip.
type Simples struct {
	Snapshot            string
	CNPJBasico          string
	OpcaoSimples        string
	DataOpcaoSimples    string
	DataExclusaoSimples string
	OpcaoMEI            string
	DataOpcaoMEI        string
	DataExclusaoMEI     string
}

// IsOptanteSimples reports whether OpcaoSimples is "S".
func (s Simples) IsOptanteSimples() bool {
	return s.OpcaoSimples == "S"
}

// IsOptanteMEI reports whether OpcaoMEI is "S".
func (s Simples) IsOptanteMEI() bool {
	return s.OpcaoMEI == "S"
}

// Dominio represents a code-description entry from one of the RFB domain tables
// (Cnaes, Municipios, Naturezas, Qualificacoes, Paises, Motivos).
type Dominio struct {
	Snapshot  string
	Codigo    string
	Descricao string
}

// MinhaReceitaCNAE represents a secondary CNAE entry returned by Minha Receita.
type MinhaReceitaCNAE struct {
	Codigo    int    `json:"codigo"`
	Descricao string `json:"descricao"`
}

// MinhaReceitaSocio represents a partner (QSA) entry returned by Minha Receita.
type MinhaReceitaSocio struct {
	IdentificadorDeSocio                 int     `json:"identificador_de_socio"`
	NomeSocio                            string  `json:"nome_socio"`
	CNPJCPFDoSocio                       string  `json:"cnpj_cpf_do_socio"`
	CodigoQualificacaoSocio              int     `json:"codigo_qualificacao_socio"`
	QualificacaoSocio                    string  `json:"qualificacao_socio"`
	DataEntradaSociedade                 string  `json:"data_entrada_sociedade"`
	CodigoPais                           *int    `json:"codigo_pais"`
	Pais                                 *string `json:"pais"`
	CPFRepresentanteLegal                string  `json:"cpf_representante_legal"`
	NomeRepresentanteLegal               string  `json:"nome_representante_legal"`
	CodigoQualificacaoRepresentanteLegal *int    `json:"codigo_qualificacao_representante_legal"`
	QualificacaoRepresentanteLegal       string  `json:"qualificacao_representante_legal"`
	CodigoFaixaEtaria                    int     `json:"codigo_faixa_etaria"`
	FaixaEtaria                          string  `json:"faixa_etaria"`
}

// MinhaReceitaCNPJ represents the JSON payload returned by GET https://minhareceita.org/{cnpj}
// for point lookups.
type MinhaReceitaCNPJ struct {
	CNPJ                               string              `json:"cnpj"`
	IdentificadorMatrizFilial          int                 `json:"identificador_matriz_filial"`
	DescricaoIdentificadorMatrizFilial string              `json:"descricao_identificador_matriz_filial"`
	NomeFantasia                       string              `json:"nome_fantasia"`
	SituacaoCadastral                  int                 `json:"situacao_cadastral"`
	DescricaoSituacaoCadastral         string              `json:"descricao_situacao_cadastral"`
	DataSituacaoCadastral              string              `json:"data_situacao_cadastral"`
	MotivoSituacaoCadastral            int                 `json:"motivo_situacao_cadastral"`
	DescricaoMotivoSituacaoCadastral   string              `json:"descricao_motivo_situacao_cadastral"`
	NomeCidadeNoExterior               string              `json:"nome_cidade_no_exterior"`
	CodigoPais                         *int                `json:"codigo_pais"`
	Pais                               *string             `json:"pais"`
	DataInicioAtividade                string              `json:"data_inicio_atividade"`
	CNAEFiscal                         int                 `json:"cnae_fiscal"`
	CNAEFiscalDescricao                string              `json:"cnae_fiscal_descricao"`
	CNAEsSecundarios                   []MinhaReceitaCNAE  `json:"cnaes_secundarios"`
	DescricaoTipoDeLogradouro          string              `json:"descricao_tipo_de_logradouro"`
	Logradouro                         string              `json:"logradouro"`
	Numero                             string              `json:"numero"`
	Complemento                        string              `json:"complemento"`
	Bairro                             string              `json:"bairro"`
	CEP                                string              `json:"cep"`
	UF                                 string              `json:"uf"`
	CodigoMunicipio                    int                 `json:"codigo_municipio"`
	CodigoMunicipioIBGE                int                 `json:"codigo_municipio_ibge"`
	Municipio                          string              `json:"municipio"`
	DDDTelefone1                       string              `json:"ddd_telefone_1"`
	DDDTelefone2                       string              `json:"ddd_telefone_2"`
	DDDFax                             string              `json:"ddd_fax"`
	Email                              *string             `json:"email"`
	SituacaoEspecial                   string              `json:"situacao_especial"`
	DataSituacaoEspecial               *string             `json:"data_situacao_especial"`
	RazaoSocial                        string              `json:"razao_social"`
	NaturezaJuridica                   string              `json:"natureza_juridica"`
	CodigoNaturezaJuridica             int                 `json:"codigo_natureza_juridica"`
	QualificacaoDoResponsavel          int                 `json:"qualificacao_do_responsavel"`
	CapitalSocial                      float64             `json:"capital_social"`
	Porte                              string              `json:"porte"`
	CodigoPorte                        int                 `json:"codigo_porte"`
	EnteFederativoResponsavel          string              `json:"ente_federativo_responsavel"`
	OpcaoPeloSimples                   *bool               `json:"opcao_pelo_simples"`
	DataOpcaoPeloSimples               *string             `json:"data_opcao_pelo_simples"`
	DataExclusaoPeloSimples            *string             `json:"data_exclusao_pelo_simples"`
	OpcaoPeloMEI                       *bool               `json:"opcao_pelo_mei"`
	DataOpcaoPeloMEI                   *string             `json:"data_opcao_pelo_mei"`
	DataExclusaoPeloMEI                *string             `json:"data_exclusao_pelo_mei"`
	QSA                                []MinhaReceitaSocio `json:"qsa"`
	Manifest                           coleta.Manifest     `json:"-"`
}
