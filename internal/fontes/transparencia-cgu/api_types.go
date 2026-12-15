package transparenciacgu

import (
	"bytes"
	"encoding/json"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// PessoaDTO represents a natural person or legal entity returned by CGU REST endpoints.
type PessoaDTO struct {
	ID                    int64  `json:"id,omitempty"`
	CPFFormatado          string `json:"cpfFormatado,omitempty"`
	CNPJFormatado         string `json:"cnpjFormatado,omitempty"`
	NumeroInscricaoSocial string `json:"numeroInscricaoSocial,omitempty"`
	Nome                  string `json:"nome,omitempty"`
	RazaoSocialReceita    string `json:"razaoSocialReceita,omitempty"`
	NomeFantasiaReceita   string `json:"nomeFantasiaReceita,omitempty"`
	Tipo                  string `json:"tipo,omitempty"`
}

// SancionadoDTO represents the sanctioned entity summary returned by CEIS/CNEP/CEAF.
type SancionadoDTO struct {
	Nome            string `json:"nome,omitempty"`
	CodigoFormatado string `json:"codigoFormatado,omitempty"`
}

// TipoSancaoDTO describes the sanction category on CEIS/CNEP.
type TipoSancaoDTO struct {
	Codigo            string `json:"codigo,omitempty"`
	DescricaoResumida string `json:"descricaoResumida,omitempty"`
	DescricaoPortal   string `json:"descricaoPortal,omitempty"`
}

// FonteSancaoDTO describes the source authority contact on CEIS/CNEP.
type FonteSancaoDTO struct {
	NomeExibicao    string `json:"nomeExibicao,omitempty"`
	TelefoneContato string `json:"telefoneContato,omitempty"`
	EnderecoContato string `json:"enderecoContato,omitempty"`
}

// OrgaoSancionadorDTO describes the sanctioning agency on CEIS/CNEP.
type OrgaoSancionadorDTO struct {
	Nome    string `json:"nome,omitempty"`
	SiglaUF string `json:"siglaUf,omitempty"`
	Poder   string `json:"poder,omitempty"`
	Esfera  string `json:"esfera,omitempty"`
}

// LegislacaoDTO describes the statutory basis of a sanction.
type LegislacaoDTO struct {
	Codigo                      string `json:"codigo,omitempty"`
	FundamentacaoLegal          string `json:"fundamentacaoLegal,omitempty"`
	DescricaoFundamentacaoLegal string `json:"descricaoFundamentacaoLegal,omitempty"`
}

// CodigoDescricao holds a generic code/description pair returned by CGU APIs.
// It also unmarshals a bare JSON string into Descricao.
type CodigoDescricao struct {
	Codigo    string `json:"codigo,omitempty"`
	Descricao string `json:"descricao,omitempty"`
}

// UnmarshalJSON accepts either a JSON object or a bare string.
func (c *CodigoDescricao) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*c = CodigoDescricao{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*c = CodigoDescricao{Descricao: s}
		return nil
	}
	type alias CodigoDescricao
	var a alias
	if err := json.Unmarshal(trimmed, &a); err != nil {
		return err
	}
	*c = CodigoDescricao(a)
	return nil
}

// OrgaoDTO represents a federal agency/organ object in CGU REST responses.
type OrgaoDTO struct {
	CodigoSIAFI    string `json:"codigoSIAFI,omitempty"`
	Codigo         string `json:"codigo,omitempty"`
	CNPJ           string `json:"cnpj,omitempty"`
	Sigla          string `json:"sigla,omitempty"`
	Nome           string `json:"nome,omitempty"`
	DescricaoPoder string `json:"descricaoPoder,omitempty"`
}

// OrgaoMaximoDTO represents a top-level ministry/organ in CGU REST responses.
type OrgaoMaximoDTO struct {
	Codigo string `json:"codigo,omitempty"`
	Sigla  string `json:"sigla,omitempty"`
	Nome   string `json:"nome,omitempty"`
}

// UnidadeGestoraDTO represents a purchasing or managing unit (UG).
type UnidadeGestoraDTO struct {
	Codigo         string          `json:"codigo,omitempty"`
	Nome           string          `json:"nome,omitempty"`
	DescricaoPoder string          `json:"descricaoPoder,omitempty"`
	OrgaoVinculado *OrgaoDTO       `json:"orgaoVinculado,omitempty"`
	OrgaoMaximo    *OrgaoMaximoDTO `json:"orgaoMaximo,omitempty"`
}

// SancoesParams configures paginated queries to /ceis and /cnep.
type SancoesParams struct {
	CodigoSancionado string
	NomeSancionado   string
	OrgaoSancionador string
	DataInicial      string
	DataFinal        string
	Pagina           int
	MaxPages         int
	CacheDays        int
}

// CEISAPIItem represents a record returned by GET /api-de-dados/ceis.
type CEISAPIItem struct {
	ID                         int64                `json:"id"`
	DataReferencia             string               `json:"dataReferencia,omitempty"`
	DataInicioSancao           string               `json:"dataInicioSancao,omitempty"`
	DataFimSancao              string               `json:"dataFimSancao,omitempty"`
	DataPublicacaoSancao       string               `json:"dataPublicacaoSancao,omitempty"`
	DataTransitadoJulgado      string               `json:"dataTransitadoJulgado,omitempty"`
	DataOrigemInformacao       string               `json:"dataOrigemInformacao,omitempty"`
	TipoSancao                 *TipoSancaoDTO       `json:"tipoSancao,omitempty"`
	FonteSancao                *FonteSancaoDTO      `json:"fonteSancao,omitempty"`
	OrgaoSancionador           *OrgaoSancionadorDTO `json:"orgaoSancionador,omitempty"`
	Sancionado                 *SancionadoDTO       `json:"sancionado,omitempty"`
	Pessoa                     *PessoaDTO           `json:"pessoa,omitempty"`
	NumeroProcesso             string               `json:"numeroProcesso,omitempty"`
	AbrangenciaDecisaoJudicial string               `json:"abrangenciaDefinidaDecisaoJudicial,omitempty"`
	InformacoesAdicionais      string               `json:"informacoesAdicionaisDoOrgaoSancionador,omitempty"`
	TextoPublicacao            string               `json:"textoPublicacao,omitempty"`
	LinkPublicacao             string               `json:"linkPublicacao,omitempty"`
	Legislacao                 *LegislacaoDTO       `json:"legislacao,omitempty"`
	SourceURL                  string               `json:"sourceUrl,omitempty"`
}

// CEISResult holds paginated /ceis items and provenance manifests.
type CEISResult struct {
	Items     []CEISAPIItem
	NoContent bool
	Manifests []coleta.Manifest
}

// CNEPAPIItem represents a record returned by GET /api-de-dados/cnep.
type CNEPAPIItem struct {
	ID                         int64                `json:"id"`
	DataReferencia             string               `json:"dataReferencia,omitempty"`
	DataInicioSancao           string               `json:"dataInicioSancao,omitempty"`
	DataFimSancao              string               `json:"dataFimSancao,omitempty"`
	DataPublicacaoSancao       string               `json:"dataPublicacaoSancao,omitempty"`
	DataTransitadoJulgado      string               `json:"dataTransitadoJulgado,omitempty"`
	DataOrigemInformacao       string               `json:"dataOrigemInformacao,omitempty"`
	ValorMulta                 Money                `json:"valorMulta"`
	TipoSancao                 *TipoSancaoDTO       `json:"tipoSancao,omitempty"`
	FonteSancao                *FonteSancaoDTO      `json:"fonteSancao,omitempty"`
	OrgaoSancionador           *OrgaoSancionadorDTO `json:"orgaoSancionador,omitempty"`
	Sancionado                 *SancionadoDTO       `json:"sancionado,omitempty"`
	Pessoa                     *PessoaDTO           `json:"pessoa,omitempty"`
	NumeroProcesso             string               `json:"numeroProcesso,omitempty"`
	AbrangenciaDecisaoJudicial string               `json:"abrangenciaDefinidaDecisaoJudicial,omitempty"`
	InformacoesAdicionais      string               `json:"informacoesAdicionaisDoOrgaoSancionador,omitempty"`
	TextoPublicacao            string               `json:"textoPublicacao,omitempty"`
	LinkPublicacao             string               `json:"linkPublicacao,omitempty"`
	Legislacao                 *LegislacaoDTO       `json:"legislacao,omitempty"`
	SourceURL                  string               `json:"sourceUrl,omitempty"`
}

// CNEPResult holds paginated /cnep items and provenance manifests.
type CNEPResult struct {
	Items     []CNEPAPIItem
	NoContent bool
	Manifests []coleta.Manifest
}

// CEPIMParams configures paginated queries to /cepim.
type CEPIMParams struct {
	CNPJ                  string
	NomeSancionado        string
	OrgaoEntidadeConvenio string
	Pagina                int
	MaxPages              int
	CacheDays             int
}

// ConvenioResumoDTO summarizes the agreement associated with a CEPIM record.
type ConvenioResumoDTO struct {
	Codigo string `json:"codigo,omitempty"`
	Objeto string `json:"objeto,omitempty"`
	Numero string `json:"numero,omitempty"`
}

// CEPIMAPIItem represents a record returned by GET /api-de-dados/cepim.
type CEPIMAPIItem struct {
	ID             int64              `json:"id"`
	DataReferencia string             `json:"dataReferencia,omitempty"`
	Motivo         string             `json:"motivo,omitempty"`
	OrgaoSuperior  *OrgaoDTO          `json:"orgaoSuperior,omitempty"`
	OrgaoMaximo    *OrgaoMaximoDTO    `json:"orgaoMaximo,omitempty"`
	PessoaJuridica *PessoaDTO         `json:"pessoaJuridica,omitempty"`
	Convenio       *ConvenioResumoDTO `json:"convenio,omitempty"`
	SourceURL      string             `json:"sourceUrl,omitempty"`
}

// CEPIMResult holds paginated /cepim items and provenance manifests.
type CEPIMResult struct {
	Items     []CEPIMAPIItem
	NoContent bool
	Manifests []coleta.Manifest
}

// CEAFParams configures paginated queries to /ceaf.
type CEAFParams struct {
	CPF              string
	NomeSancionado   string
	OrgaoSancionador string
	DataInicial      string
	DataFinal        string
	Pagina           int
	MaxPages         int
	CacheDays        int
}

// OrgaoLotacaoDTO represents the employing organ in CEAF.
type OrgaoLotacaoDTO struct {
	CodigoSIAFI string `json:"codigoSIAFI,omitempty"`
	Nome        string `json:"nome,omitempty"`
	Sigla       string `json:"sigla,omitempty"`
	SiglaUF     string `json:"siglaUf,omitempty"`
}

// CEAFAPIItem represents a record returned by GET /api-de-dados/ceaf.
type CEAFAPIItem struct {
	ID             int64             `json:"id"`
	DataReferencia string            `json:"dataReferencia,omitempty"`
	DataPublicacao string            `json:"dataPublicacao,omitempty"`
	Sancionado     *SancionadoDTO    `json:"sancionado,omitempty"`
	Pessoa         *PessoaDTO        `json:"pessoa,omitempty"`
	TipoPunicao    *CodigoDescricao  `json:"tipoPunicao,omitempty"`
	OrgaoLotacao   *OrgaoLotacaoDTO  `json:"orgaoLotacao,omitempty"`
	CargoEfetivo   string            `json:"cargoEfetivo,omitempty"`
	CargoComissao  string            `json:"cargoComissao,omitempty"`
	NumeroProcesso string            `json:"numeroProcesso,omitempty"`
	Portaria       string            `json:"portaria,omitempty"`
	PaginaDOU      string            `json:"paginaDou,omitempty"`
	SecaoDOU       string            `json:"secaoDou,omitempty"`
	Fundamentacao  []CodigoDescricao `json:"fundamentacao,omitempty"`
	SourceURL      string            `json:"sourceUrl,omitempty"`
}

// CEAFResult holds paginated /ceaf items and provenance manifests.
type CEAFResult struct {
	Items     []CEAFAPIItem
	NoContent bool
	Manifests []coleta.Manifest
}

// ContratosParams configures paginated queries to /contratos.
type ContratosParams struct {
	CodigoOrgao string
	DataInicial string
	DataFinal   string
	Pagina      int
	MaxPages    int
	CacheDays   int
}

// ContratosCPFCNPJParams configures paginated queries to /contratos/cpf-cnpj.
type ContratosCPFCNPJParams struct {
	CPFCNPJ   string
	Pagina    int
	MaxPages  int
	CacheDays int
}

// CompraContratoDTO describes the procurement linked to a federal contract.
type CompraContratoDTO struct {
	Numero             string `json:"numero,omitempty"`
	Objeto             string `json:"objeto,omitempty"`
	NumeroProcesso     string `json:"numeroProcesso,omitempty"`
	ContatoResponsavel string `json:"contatoResponsavel,omitempty"`
}

// Contrato represents a federal contract returned by /contratos endpoints.
type Contrato struct {
	ID                    int64              `json:"id"`
	Numero                string             `json:"numero,omitempty"`
	Objeto                string             `json:"objeto,omitempty"`
	NumeroProcesso        string             `json:"numeroProcesso,omitempty"`
	FundamentoLegal       string             `json:"fundamentoLegal,omitempty"`
	Compra                *CompraContratoDTO `json:"compra,omitempty"`
	SituacaoContrato      string             `json:"situacaoContrato,omitempty"`
	ModalidadeCompra      string             `json:"modalidadeCompra,omitempty"`
	UnidadeGestora        *UnidadeGestoraDTO `json:"unidadeGestora,omitempty"`
	UnidadeGestoraCompras *UnidadeGestoraDTO `json:"unidadeGestoraCompras,omitempty"`
	DataAssinatura        string             `json:"dataAssinatura,omitempty"`
	DataPublicacaoDOU     string             `json:"dataPublicacaoDOU,omitempty"`
	DataInicioVigencia    string             `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia       string             `json:"dataFimVigencia,omitempty"`
	Fornecedor            *PessoaDTO         `json:"fornecedor,omitempty"`
	ValorInicialCompra    Money              `json:"valorInicialCompra"`
	ValorFinalCompra      Money              `json:"valorFinalCompra"`
	SourceURL             string             `json:"sourceUrl,omitempty"`
}

// ContratosResult holds paginated contract records and provenance manifests.
type ContratosResult struct {
	Items     []Contrato
	NoContent bool
	Manifests []coleta.Manifest
}

// ContratoResult holds a single contract lookup result.
type ContratoResult struct {
	Contrato  *Contrato
	NoContent bool
	SourceURL string
	Manifest  coleta.Manifest
}

// ConveniosParams configures paginated queries to /convenios.
type ConveniosParams struct {
	CodigoOrgao                string
	UF                         string
	CodigoIBGE                 string
	DataInicial                string
	DataFinal                  string
	DataUltimaLiberacaoInicial string
	DataUltimaLiberacaoFinal   string
	DataVigenciaInicial        string
	DataVigenciaFinal          string
	Numero                     string
	Situacao                   string
	TipoInstrumento            string
	Pagina                     int
	MaxPages                   int
	CacheDays                  int
}

// ConveniosNumeroParams configures paginated queries to /convenios/numero.
type ConveniosNumeroParams struct {
	Numero    string
	Pagina    int
	MaxPages  int
	CacheDays int
}

// DimConvenioDTO describes core agreement attributes.
type DimConvenioDTO struct {
	Numero          string `json:"numero,omitempty"`
	Ano             int    `json:"ano,omitempty"`
	Objeto          string `json:"objeto,omitempty"`
	Situacao        string `json:"situacao,omitempty"`
	TipoInstrumento string `json:"tipoInstrumento,omitempty"`
}

// UFDTO represents a Brazilian state.
type UFDTO struct {
	Sigla string `json:"sigla,omitempty"`
	Nome  string `json:"nome,omitempty"`
}

// MunicipioDTO represents a municipality with IBGE code.
type MunicipioDTO struct {
	CodigoIBGE string `json:"codigoIBGE,omitempty"`
	NomeIBGE   string `json:"nomeIBGE,omitempty"`
	UF         *UFDTO `json:"uf,omitempty"`
}

// Convenio represents a federal agreement/transfer returned by /convenios endpoints.
type Convenio struct {
	ID                     int64              `json:"id"`
	DimConvenio            *DimConvenioDTO    `json:"dimConvenio,omitempty"`
	NumeroOriginal         string             `json:"numeroOriginal,omitempty"`
	Situacao               string             `json:"situacao,omitempty"`
	TipoInstrumento        *CodigoDescricao   `json:"tipoInstrumento,omitempty"`
	Objeto                 string             `json:"objeto,omitempty"`
	NumeroProcesso         string             `json:"numeroProcesso,omitempty"`
	Orgao                  *OrgaoDTO          `json:"orgao,omitempty"`
	UnidadeGestora         *UnidadeGestoraDTO `json:"unidadeGestora,omitempty"`
	Convenente             *PessoaDTO         `json:"convenente,omitempty"`
	Municipio              *MunicipioDTO      `json:"municipio,omitempty"`
	Funcao                 *CodigoDescricao   `json:"funcao,omitempty"`
	Subfuncao              *CodigoDescricao   `json:"subfuncao,omitempty"`
	DataInicioVigencia     string             `json:"dataInicioVigencia,omitempty"`
	DataFinalVigencia      string             `json:"dataFinalVigencia,omitempty"`
	DataPublicacao         string             `json:"dataPublicacao,omitempty"`
	DataAssinatura         string             `json:"dataAssinatura,omitempty"`
	DataUltimaLiberacao    string             `json:"dataUltimaLiberacao,omitempty"`
	Valor                  Money              `json:"valor"`
	ValorLiberado          Money              `json:"valorLiberado"`
	ValorContrapartida     Money              `json:"valorContrapartida"`
	ValorDaUltimaLiberacao Money              `json:"valorDaUltimaLiberacao"`
	SourceURL              string             `json:"sourceUrl,omitempty"`
}

// ConveniosResult holds paginated agreement records and provenance manifests.
type ConveniosResult struct {
	Items     []Convenio
	NoContent bool
	Manifests []coleta.Manifest
}

// ConvenioResult holds a single agreement lookup result.
type ConvenioResult struct {
	Convenio  *Convenio
	NoContent bool
	SourceURL string
	Manifest  coleta.Manifest
}

// EmendasParams configures paginated queries to /emendas.
type EmendasParams struct {
	CodigoEmenda string
	NumeroEmenda string
	NomeAutor    string
	CodigoAutor  string
	Ano          int
	TipoEmenda   string
	Pagina       int
	MaxPages     int
	CacheDays    int
}

// Emenda represents a parliamentary amendment returned by GET /api-de-dados/emendas.
type Emenda struct {
	CodigoEmenda        string `json:"codigoEmenda,omitempty"`
	Ano                 int    `json:"ano,omitempty"`
	TipoEmenda          string `json:"tipoEmenda,omitempty"`
	Autor               string `json:"autor,omitempty"`
	NomeAutor           string `json:"nomeAutor,omitempty"`
	NumeroEmenda        string `json:"numeroEmenda,omitempty"`
	LocalidadeDoGasto   string `json:"localidadeDoGasto,omitempty"`
	Funcao              string `json:"funcao,omitempty"`
	Subfuncao           string `json:"subfuncao,omitempty"`
	ValorEmpenhado      Money  `json:"valorEmpenhado"`
	ValorLiquidado      Money  `json:"valorLiquidado"`
	ValorPago           Money  `json:"valorPago"`
	ValorRestoInscrito  Money  `json:"valorRestoInscrito"`
	ValorRestoCancelado Money  `json:"valorRestoCancelado"`
	ValorRestoPago      Money  `json:"valorRestoPago"`
	SourceURL           string `json:"sourceUrl,omitempty"`
}

// EmendasResult holds paginated parliamentary amendment records and provenance manifests.
type EmendasResult struct {
	Items     []Emenda
	NoContent bool
	Manifests []coleta.Manifest
}

// DespesasFavorecidoParams configures paginated queries to /despesas/documentos-por-favorecido.
type DespesasFavorecidoParams struct {
	CodigoPessoa string
	Fase         int
	DataEmissao  string
	Pagina       int
	MaxPages     int
	CacheDays    int
}

// DespesasDocumentosParams configures paginated queries to /despesas/documentos.
type DespesasDocumentosParams struct {
	UnidadeGestora string
	Gestao         string
	DataEmissao    string
	Fase           int
	Pagina         int
	MaxPages       int
	CacheDays      int
}

// DespesaDocumento represents a SIAFI budget execution document (empenho/liquidação/pagamento).
type DespesaDocumento struct {
	Data                string `json:"data,omitempty"`
	Documento           string `json:"documento,omitempty"`
	DocumentoResumido   string `json:"documentoResumido,omitempty"`
	Observacao          string `json:"observacao,omitempty"`
	Funcao              string `json:"funcao,omitempty"`
	Subfuncao           string `json:"subfuncao,omitempty"`
	Programa            string `json:"programa,omitempty"`
	Acao                string `json:"acao,omitempty"`
	LinguagemCidada     string `json:"linguagemCidada,omitempty"`
	CodigoFavorecido    string `json:"codigoFavorecido,omitempty"`
	NomeFavorecido      string `json:"nomeFavorecido,omitempty"`
	UFFavorecido        string `json:"ufFavorecido,omitempty"`
	Orgao               string `json:"orgao,omitempty"`
	CodigoOrgao         string `json:"codigoOrgao,omitempty"`
	OrgaoSuperior       string `json:"orgaoSuperior,omitempty"`
	CodigoOrgaoSuperior string `json:"codigoOrgaoSuperior,omitempty"`
	UnidadeGestora      string `json:"unidadeGestora,omitempty"`
	CodigoUG            string `json:"codigoUg,omitempty"`
	Gestao              string `json:"gestao,omitempty"`
	CodigoGestao        string `json:"codigoGestao,omitempty"`
	Categoria           string `json:"categoria,omitempty"`
	Grupo               string `json:"grupo,omitempty"`
	Elemento            string `json:"elemento,omitempty"`
	Modalidade          string `json:"modalidade,omitempty"`
	Especie             string `json:"especie,omitempty"`
	Fase                string `json:"fase,omitempty"`
	Valor               Money  `json:"valor"`
	SourceURL           string `json:"sourceUrl,omitempty"`
}

// DespesasResult holds paginated SIAFI expense documents and provenance manifests.
type DespesasResult struct {
	Items     []DespesaDocumento
	NoContent bool
	Manifests []coleta.Manifest
}

// DespesaDocumentoResult holds a single SIAFI expense document lookup result.
type DespesaDocumentoResult struct {
	Documento *DespesaDocumento
	NoContent bool
	SourceURL string
	Manifest  coleta.Manifest
}

// ServidoresParams configures paginated queries to /servidores.
type ServidoresParams struct {
	CPF                    string
	Nome                   string
	OrgaoServidorLotacao   string
	OrgaoServidorExercicio string
	TipoServidor           int
	SituacaoServidor       int
	Pagina                 int
	MaxPages               int
	CacheDays              int
}

// ServidoresRemuneracaoParams configures paginated queries to /servidores/remuneracao.
type ServidoresRemuneracaoParams struct {
	CPF       string
	ID        int64
	MesAno    string
	Pagina    int
	MaxPages  int
	CacheDays int
}

// OrgaoServidorDTO describes the agency of a federal public servant.
type OrgaoServidorDTO struct {
	Codigo string `json:"codigo,omitempty"`
	Nome   string `json:"nome,omitempty"`
	Sigla  string `json:"sigla,omitempty"`
}

// FuncaoServidorDTO describes a servant's position/function.
type FuncaoServidorDTO struct {
	CodigoFuncaoCargo    string `json:"codigoFuncaoCargo,omitempty"`
	DescricaoFuncaoCargo string `json:"descricaoFuncaoCargo,omitempty"`
}

// ServidorDTO describes core servant registration fields.
type ServidorDTO struct {
	ID                       int64              `json:"id,omitempty"`
	CPFDescaracterizado      string             `json:"cpfDescaracterizado,omitempty"`
	Nome                     string             `json:"nome,omitempty"`
	TipoServidor             string             `json:"tipoServidor,omitempty"`
	Situacao                 string             `json:"situacao,omitempty"`
	OrgaoServidorLotacao     *OrgaoServidorDTO  `json:"orgaoServidorLotacao,omitempty"`
	OrgaoServidorExercicio   *OrgaoServidorDTO  `json:"orgaoServidorExercicio,omitempty"`
	EstadoExercicio          *UFDTO             `json:"estadoExercicio,omitempty"`
	Funcao                   *FuncaoServidorDTO `json:"funcao,omitempty"`
	CodigoMatriculaFormatado string             `json:"codigoMatriculaFormatado,omitempty"`
}

// FichaCargoDTO holds career/position details for a servant.
type FichaCargoDTO struct {
	Nome                        string `json:"nome,omitempty"`
	Cargo                       string `json:"cargo,omitempty"`
	ClasseCargo                 string `json:"classeCargo,omitempty"`
	PadraoCargo                 string `json:"padraoCargo,omitempty"`
	NivelCargo                  string `json:"nivelCargo,omitempty"`
	RegimeJuridico              string `json:"regimeJuridico,omitempty"`
	JornadaTrabalho             string `json:"jornadaTrabalho,omitempty"`
	DataIngressoCargo           string `json:"dataIngressoCargo,omitempty"`
	DataPublicacaoIngressoOrgao string `json:"dataPublicacaoIngressoOrgao,omitempty"`
	SituacaoServidor            string `json:"situacaoServidor,omitempty"`
	UorgLotacao                 string `json:"uorgLotacao,omitempty"`
	OrgaoLotacao                string `json:"orgaoLotacao,omitempty"`
	UorgExercicio               string `json:"uorgExercicio,omitempty"`
	OrgaoExercicio              string `json:"orgaoExercicio,omitempty"`
}

// ServidorRegistro represents a record returned by GET /api-de-dados/servidores.
type ServidorRegistro struct {
	Servidor            *ServidorDTO    `json:"servidor,omitempty"`
	FichasCargoEfetivo  []FichaCargoDTO `json:"fichasCargoEfetivo,omitempty"`
	FichasFuncao        []FichaCargoDTO `json:"fichasFuncao,omitempty"`
	FichasMilitar       []FichaCargoDTO `json:"fichasMilitar,omitempty"`
	FichasAposentadoria []FichaCargoDTO `json:"fichasAposentadoria,omitempty"`
	SourceURL           string          `json:"sourceUrl,omitempty"`
}

// ServidoresResult holds paginated servant records and provenance manifests.
type ServidoresResult struct {
	Items     []ServidorRegistro
	NoContent bool
	Manifests []coleta.Manifest
}

// RemuneracaoMensalDTO holds monthly remuneration figures for a federal servant.
type RemuneracaoMensalDTO struct {
	MesAno                            string `json:"mesAno,omitempty"`
	MesAnoPorExtenso                  string `json:"mesAnoPorExtenso,omitempty"`
	RemuneracaoBasicaBruta            Money  `json:"remuneracaoBasicaBruta"`
	GratificacaoNatalina              Money  `json:"gratificacaoNatalina"`
	Ferias                            Money  `json:"ferias"`
	OutrasRemuneracoesEventuais       Money  `json:"outrasRemuneracoesEventuais"`
	IRRF                              Money  `json:"irrf"`
	PSSRpps                           Money  `json:"pssRpps"`
	DemaisDeducoes                    Money  `json:"demaisDeducoes"`
	TotalDeducoes                     Money  `json:"totalDeducoes"`
	ValorTotalRemuneracaoAposDeducoes Money  `json:"valorTotalRemuneracaoAposDeducoes"`
	VerbasIndenizatoriasCivil         Money  `json:"verbasIndenizatoriasCivil"`
	VerbasIndenizatoriasMilitar       Money  `json:"verbasIndenizatoriasMilitar"`
}

// ServidorRemuneracao represents a record returned by GET /api-de-dados/servidores/remuneracao.
type ServidorRemuneracao struct {
	Servidor        *ServidorDTO           `json:"servidor,omitempty"`
	RemuneracoesDTO []RemuneracaoMensalDTO `json:"remuneracoesDTO,omitempty"`
	SourceURL       string                 `json:"sourceUrl,omitempty"`
}

// ServidoresRemuneracaoResult holds paginated servant remuneration records and manifests.
type ServidoresRemuneracaoResult struct {
	Items     []ServidorRemuneracao
	NoContent bool
	Manifests []coleta.Manifest
}
