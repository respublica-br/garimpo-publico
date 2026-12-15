package pncp

import (
	"fmt"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// CompraRef identifies a procurement (contratação) in PNCP by organ CNPJ, year,
// and sequential number.
type CompraRef struct {
	CNPJ       string `json:"cnpj"`
	Ano        int    `json:"ano"`
	Sequencial int    `json:"sequencial"`
}

// String returns the canonical slash-separated key "{cnpj}/{ano}/{sequencial}".
func (r CompraRef) String() string {
	return fmt.Sprintf("%s/%d/%d", sanitizeDigits(r.CNPJ), r.Ano, r.Sequencial)
}

// OrgaoEntidade represents the public agency responsible for a procurement,
// contract, or price registration record.
type OrgaoEntidade struct {
	CNPJ        string `json:"cnpj"`
	RazaoSocial string `json:"razaoSocial"`
	PoderID     string `json:"poderId,omitempty"`
	EsferaID    string `json:"esferaId,omitempty"`
}

// UnidadeOrgao represents the purchasing unit within an OrgaoEntidade.
type UnidadeOrgao struct {
	CodigoUnidade string `json:"codigoUnidade"`
	NomeUnidade   string `json:"nomeUnidade"`
	CodigoIBGE    string `json:"codigoIbge,omitempty"`
	MunicipioNome string `json:"municipioNome,omitempty"`
	UFNome        string `json:"ufNome,omitempty"`
	UFSigla       string `json:"ufSigla,omitempty"`
}

// AmparoLegal represents the statutory basis for a procurement.
type AmparoLegal struct {
	Codigo    int    `json:"codigo,omitempty"`
	Nome      string `json:"nome,omitempty"`
	Descricao string `json:"descricao,omitempty"`
}

// Contratacao represents a procurement record returned by /contratacoes/publicacao,
// /contratacoes/atualizacao, or /orgaos/{cnpj}/compras/{ano}/{sequencial}.
type Contratacao struct {
	NumeroControlePNCP       string        `json:"numeroControlePNCP"`
	NumeroCompra             string        `json:"numeroCompra,omitempty"`
	AnoCompra                int           `json:"anoCompra"`
	SequencialCompra         int           `json:"sequencialCompra"`
	Processo                 string        `json:"processo,omitempty"`
	NumeroProcesso           string        `json:"numeroProcesso,omitempty"`
	ObjetoCompra             string        `json:"objetoCompra,omitempty"`
	InformacaoComplementar   string        `json:"informacaoComplementar,omitempty"`
	ModalidadeID             int           `json:"modalidadeId,omitempty"`
	ModalidadeNome           string        `json:"modalidadeNome,omitempty"`
	ModoDisputaID            int           `json:"modoDisputaId,omitempty"`
	ModoDisputaNome          string        `json:"modoDisputaNome,omitempty"`
	TipoInstrumentoConvNome  string        `json:"tipoInstrumentoConvocatorioNome,omitempty"`
	SituacaoCompraID         int           `json:"situacaoCompraId,omitempty"`
	SituacaoCompraNome       string        `json:"situacaoCompraNome,omitempty"`
	SRP                      bool          `json:"srp,omitempty"`
	OrcamentoSigiloso        bool          `json:"orcamentoSigiloso,omitempty"`
	ValorTotalEstimado       *float64      `json:"valorTotalEstimado,omitempty"`
	ValorTotalHomologado     *float64      `json:"valorTotalHomologado,omitempty"`
	DataPublicacaoPNCP       string        `json:"dataPublicacaoPncp,omitempty"`
	DataAtualizacao          string        `json:"dataAtualizacao,omitempty"`
	DataAtualizacaoGlobal    string        `json:"dataAtualizacaoGlobal,omitempty"`
	DataAberturaProposta     string        `json:"dataAberturaProposta,omitempty"`
	DataEncerramentoProposta string        `json:"dataEncerramentoProposta,omitempty"`
	LinkSistemaOrigem        string        `json:"linkSistemaOrigem,omitempty"`
	OrgaoEntidade            OrgaoEntidade `json:"orgaoEntidade"`
	UnidadeOrgao             UnidadeOrgao  `json:"unidadeOrgao"`
	AmparoLegal              *AmparoLegal  `json:"amparoLegal,omitempty"`
	SourceURL                string        `json:"sourceUrl,omitempty"`
	SourceRecord             string        `json:"sourceRecord,omitempty"`
}

// Ref returns the CompraRef for this procurement.
func (c Contratacao) Ref() (CompraRef, error) {
	if c.OrgaoEntidade.CNPJ != "" && c.AnoCompra > 0 && c.SequencialCompra > 0 {
		return CompraRef{
			CNPJ:       c.OrgaoEntidade.CNPJ,
			Ano:        c.AnoCompra,
			Sequencial: c.SequencialCompra,
		}.Validate()
	}
	if c.NumeroControlePNCP != "" {
		return ParseNumeroControlePNCP(c.NumeroControlePNCP)
	}
	return CompraRef{}, ErrInvalidKey
}

// ContratacoesParams configures query filters for ContratacoesPorPublicacao
// and ContratacoesPorAtualizacao.
type ContratacoesParams struct {
	DataInicial                 string
	DataFinal                   string
	CodigoModalidadeContratacao int
	CodigoModoDisputa           int
	UF                          string
	CodigoMunicipioIBGE         string
	CNPJ                        string
	CodigoUnidadeAdministrativa string
	IDUsuario                   int
	Pagina                      int
	TamanhoPagina               int
	MaxPages                    int
	CacheDays                   int
}

// ContratacoesResult holds paginated procurement records and all page manifests.
type ContratacoesResult struct {
	Contratacoes   []Contratacao     `json:"contratacoes"`
	TotalRegistros int               `json:"totalRegistros"`
	TotalPaginas   int               `json:"totalPaginas"`
	NoContent      bool              `json:"noContent,omitempty"`
	Manifests      []coleta.Manifest `json:"manifests"`
}

// ContratacaoResult holds a single procurement record and its manifest.
type ContratacaoResult struct {
	Contratacao *Contratacao    `json:"contratacao,omitempty"`
	NoContent   bool            `json:"noContent,omitempty"`
	SourceURL   string          `json:"sourceUrl"`
	Manifest    coleta.Manifest `json:"manifest"`
}

// Item represents an individual procurement item from /itens.
type Item struct {
	NumeroItem             int      `json:"numeroItem"`
	Descricao              string   `json:"descricao,omitempty"`
	MaterialOuServico      string   `json:"materialOuServico,omitempty"`
	MaterialOuServicoNome  string   `json:"materialOuServicoNome,omitempty"`
	TipoBeneficioID        int      `json:"tipoBeneficioId,omitempty"`
	TipoBeneficioNome      string   `json:"tipoBeneficioNome,omitempty"`
	CriterioJulgamentoID   int      `json:"criterioJulgamentoId,omitempty"`
	CriterioJulgamentoNome string   `json:"criterioJulgamentoNome,omitempty"`
	SituacaoCompraItem     int      `json:"situacaoCompraItem,omitempty"`
	SituacaoCompraItemNome string   `json:"situacaoCompraItemNome,omitempty"`
	UnidadeMedida          string   `json:"unidadeMedida,omitempty"`
	Quantidade             *float64 `json:"quantidade,omitempty"`
	ValorUnitarioEstimado  *float64 `json:"valorUnitarioEstimado,omitempty"`
	ValorTotal             *float64 `json:"valorTotal,omitempty"`
	OrcamentoSigiloso      bool     `json:"orcamentoSigiloso,omitempty"`
	ItemCategoriaID        int      `json:"itemCategoriaId,omitempty"`
	ItemCategoriaNome      string   `json:"itemCategoriaNome,omitempty"`
	CatalogoCodigo         string   `json:"codigoCatalogo,omitempty"`
	CodigoProduto          string   `json:"codigoProduto,omitempty"`
	DataInclusao           string   `json:"dataInclusao,omitempty"`
	DataAtualizacao        string   `json:"dataAtualizacao,omitempty"`
	TemResultado           bool     `json:"temResultado,omitempty"`
	SourceURL              string   `json:"sourceUrl,omitempty"`
	SourceRecord           string   `json:"sourceRecord,omitempty"`
}

// ItensParams configures pagination and count verification for Itens.
type ItensParams struct {
	ExpectedCount *int
	TamanhoPagina int
	CacheDays     int
}

// ItensResult holds procurement items, count validation metadata, partial
// coverage status, and all manifests collected during the operation.
type ItensResult struct {
	Itens             []Item            `json:"itens"`
	ExpectedCount     *int              `json:"expectedCount,omitempty"`
	RetrievedCount    int               `json:"retrievedCount"`
	CountVerified     bool              `json:"countVerified"`
	CountCheckStatus  int               `json:"countCheckStatus,omitempty"`
	NoContent         bool              `json:"noContent,omitempty"`
	Partial           bool              `json:"partial,omitempty"`
	PartialStatusCode int               `json:"partialStatusCode,omitempty"`
	PartialReason     string            `json:"partialReason,omitempty"`
	Manifests         []coleta.Manifest `json:"manifests"`
}

// Resultado represents a winning/homologated bid result for a procurement item.
type Resultado struct {
	NumeroItem                  int      `json:"numeroItem"`
	SequencialResultado         int      `json:"sequencialResultado,omitempty"`
	TipoPessoaID                int      `json:"tipoPessoaId,omitempty"`
	NIFornecedor                string   `json:"niFornecedor,omitempty"`
	NomeRazaoSocialFornecedor   string   `json:"nomeRazaoSocialFornecedor,omitempty"`
	PorteEmpresaID              int      `json:"porteEmpresaId,omitempty"`
	PorteEmpresaNome            string   `json:"porteEmpresaNome,omitempty"`
	QuantidadeHomologada        *float64 `json:"quantidadeHomologada,omitempty"`
	ValorUnitarioHomologado     *float64 `json:"valorUnitarioHomologado,omitempty"`
	ValorTotalHomologado        *float64 `json:"valorTotalHomologado,omitempty"`
	PercentualDesconto          *float64 `json:"percentualDesconto,omitempty"`
	DataResultado               string   `json:"dataResultado,omitempty"`
	DataCancelamento            string   `json:"dataCancelamento,omitempty"`
	OrdemClassificacaoSRP       int      `json:"ordemClassificacaoSrp,omitempty"`
	SituacaoCompraItemResultado string   `json:"situacaoCompraItemResultadoNome,omitempty"`
	NumeroControlePNCPCompra    string   `json:"numeroControlePNCPCompra,omitempty"`
	SourceURL                   string   `json:"sourceUrl,omitempty"`
	SourceRecord                string   `json:"sourceRecord,omitempty"`
}

// ResultadosParams configures per-request options for Resultados.
type ResultadosParams struct {
	CacheDays int
}

// ResultadosResult holds item results and provenance manifest.
type ResultadosResult struct {
	Resultados []Resultado     `json:"resultados"`
	NoContent  bool            `json:"noContent,omitempty"`
	SourceURL  string          `json:"sourceUrl"`
	Manifest   coleta.Manifest `json:"manifest"`
}

// Ata represents a Price Registration Record (Ata de Registro de Preços)
// returned by /api/consulta/v1/atas.
type Ata struct {
	NumeroControlePNCPAta    string `json:"numeroControlePNCPAta,omitempty"`
	NumeroControlePNCP       string `json:"numeroControlePNCP,omitempty"`
	NumeroControlePNCPCompra string `json:"numeroControlePNCPCompra,omitempty"`
	NumeroAtaRegistroPreco   string `json:"numeroAtaRegistroPreco,omitempty"`
	AnoAta                   int    `json:"anoAta,omitempty"`
	DataAssinatura           string `json:"dataAssinatura,omitempty"`
	DataVigenciaInicio       string `json:"dataVigenciaInicio,omitempty"`
	DataVigenciaFim          string `json:"dataVigenciaFim,omitempty"`
	DataPublicacaoPNCP       string `json:"dataPublicacaoPncp,omitempty"`
	DataAtualizacao          string `json:"dataAtualizacao,omitempty"`
	DataCancelamento         string `json:"dataCancelamento,omitempty"`
	Cancelado                bool   `json:"cancelado,omitempty"`
	ObjetoContratacao        string `json:"objetoContratacao,omitempty"`
	CNPJOrgao                string `json:"cnpjOrgao,omitempty"`
	NomeOrgao                string `json:"nomeOrgao,omitempty"`
	CodigoUnidadeOrgao       string `json:"codigoUnidadeOrgao,omitempty"`
	NomeUnidadeOrgao         string `json:"nomeUnidadeOrgao,omitempty"`
	SourceURL                string `json:"sourceUrl,omitempty"`
	SourceRecord             string `json:"sourceRecord,omitempty"`
}

// AtasParams configures query filters for GET /api/consulta/v1/atas.
type AtasParams struct {
	DataInicial                 string
	DataFinal                   string
	CNPJ                        string
	CodigoUnidadeAdministrativa string
	IDUsuario                   int
	Pagina                      int
	TamanhoPagina               int
	MaxPages                    int
	CacheDays                   int
}

// AtasResult holds paginated atas and all page manifests.
type AtasResult struct {
	Atas           []Ata             `json:"atas"`
	TotalRegistros int               `json:"totalRegistros"`
	TotalPaginas   int               `json:"totalPaginas"`
	NoContent      bool              `json:"noContent,omitempty"`
	Manifests      []coleta.Manifest `json:"manifests"`
}

// Contrato represents a public contract or commitment note returned by
// /api/consulta/v1/contratos.
type Contrato struct {
	NumeroControlePNCP        string        `json:"numeroControlePNCP,omitempty"`
	NumeroControlePNCPCompra  string        `json:"numeroControlePNCPCompra,omitempty"`
	NumeroContratoEmpenho     string        `json:"numeroContratoEmpenho,omitempty"`
	AnoContrato               int           `json:"anoContrato,omitempty"`
	SequencialContrato        int           `json:"sequencialContrato,omitempty"`
	Processo                  string        `json:"processo,omitempty"`
	ObjetoContrato            string        `json:"objetoContrato,omitempty"`
	TipoContratoID            int           `json:"tipoContratoId,omitempty"`
	TipoContratoNome          string        `json:"tipoContratoNome,omitempty"`
	CategoriaProcessoID       int           `json:"categoriaProcessoId,omitempty"`
	CategoriaProcessoNome     string        `json:"categoriaProcessoNome,omitempty"`
	NIFornecedor              string        `json:"niFornecedor,omitempty"`
	NomeRazaoSocialFornecedor string        `json:"nomeRazaoSocialFornecedor,omitempty"`
	TipoPessoaFornecedor      string        `json:"tipoPessoa,omitempty"`
	ValorInicial              *float64      `json:"valorInicial,omitempty"`
	ValorGlobal               *float64      `json:"valorGlobal,omitempty"`
	ValorParcela              *float64      `json:"valorParcela,omitempty"`
	NumeroParcelas            int           `json:"numeroParcelas,omitempty"`
	DataAssinatura            string        `json:"dataAssinatura,omitempty"`
	DataVigenciaInicio        string        `json:"dataVigenciaInicio,omitempty"`
	DataVigenciaFim           string        `json:"dataVigenciaFim,omitempty"`
	DataPublicacaoPNCP        string        `json:"dataPublicacaoPncp,omitempty"`
	DataAtualizacao           string        `json:"dataAtualizacao,omitempty"`
	Receita                   bool          `json:"receita,omitempty"`
	OrgaoEntidade             OrgaoEntidade `json:"orgaoEntidade"`
	UnidadeOrgao              UnidadeOrgao  `json:"unidadeOrgao"`
	SourceURL                 string        `json:"sourceUrl,omitempty"`
	SourceRecord              string        `json:"sourceRecord,omitempty"`
}

// ContratosParams configures query filters for GET /api/consulta/v1/contratos.
type ContratosParams struct {
	DataInicial                 string
	DataFinal                   string
	CNPJOrgao                   string
	CodigoUnidadeAdministrativa string
	UsuarioID                   int
	Pagina                      int
	TamanhoPagina               int
	MaxPages                    int
	CacheDays                   int
}

// ContratosResult holds paginated contracts and all page manifests.
type ContratosResult struct {
	Contratos      []Contrato        `json:"contratos"`
	TotalRegistros int               `json:"totalRegistros"`
	TotalPaginas   int               `json:"totalPaginas"`
	NoContent      bool              `json:"noContent,omitempty"`
	Manifests      []coleta.Manifest `json:"manifests"`
}

// Arquivo represents a document attached to a procurement.
type Arquivo struct {
	SequencialDocumento int    `json:"sequencialDocumento"`
	Titulo              string `json:"titulo,omitempty"`
	TituloDocumento     string `json:"tituloDocumento,omitempty"`
	TipoDocumentoID     int    `json:"tipoDocumentoId,omitempty"`
	TipoDocumentoNome   string `json:"tipoDocumentoNome,omitempty"`
	URL                 string `json:"url,omitempty"`
	URI                 string `json:"uri,omitempty"`
	DataPublicacaoPNCP  string `json:"dataPublicacaoPncp,omitempty"`
	DataInclusao        string `json:"dataInclusao,omitempty"`
	StatusAtivo         *bool  `json:"statusAtivo,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// ArquivosParams configures per-request options for Arquivos.
type ArquivosParams struct {
	CacheDays int
}

// ArquivosResult holds procurement files metadata and provenance manifest.
type ArquivosResult struct {
	Arquivos  []Arquivo       `json:"arquivos"`
	NoContent bool            `json:"noContent,omitempty"`
	SourceURL string          `json:"sourceUrl"`
	Manifest  coleta.Manifest `json:"manifest"`
}

// PCAItem represents a planned item inside an Annual Procurement Plan (PCA).
type PCAItem struct {
	NumeroItem                  int      `json:"numeroItem"`
	CodigoItem                  string   `json:"codigoItem,omitempty"`
	DescricaoItem               string   `json:"descricaoItem,omitempty"`
	QuantidadeEstimada          *float64 `json:"quantidadeEstimada,omitempty"`
	ValorUnitario               *float64 `json:"valorUnitario,omitempty"`
	ValorTotal                  *float64 `json:"valorTotal,omitempty"`
	ValorOrcamentoExercicio     *float64 `json:"valorOrcamentoExercicio,omitempty"`
	CategoriaItemPCANome        string   `json:"categoriaItemPcaNome,omitempty"`
	ClassificacaoCatalogoID     int      `json:"classificacaoCatalogoId,omitempty"`
	ClassificacaoSuperiorCodigo string   `json:"classificacaoSuperiorCodigo,omitempty"`
	ClassificacaoSuperiorNome   string   `json:"classificacaoSuperiorNome,omitempty"`
	UnidadeRequisitante         string   `json:"unidadeRequisitante,omitempty"`
	UnidadeFornecimento         string   `json:"unidadeFornecimento,omitempty"`
	DataDesejada                string   `json:"dataDesejada,omitempty"`
}

// PCA represents an Annual Procurement Plan (Plano de Contratações Anual) record
// returned by /api/consulta/v1/pca/ or /api/consulta/v1/pca/usuario.
type PCA struct {
	IDPCAPNCP                string    `json:"idPcaPncp,omitempty"`
	AnoPCA                   int       `json:"anoPca,omitempty"`
	OrgaoEntidadeCNPJ        string    `json:"orgaoEntidadeCnpj,omitempty"`
	OrgaoEntidadeRazaoSocial string    `json:"orgaoEntidadeRazaoSocial,omitempty"`
	CodigoUnidade            string    `json:"codigoUnidade,omitempty"`
	NomeUnidade              string    `json:"nomeUnidade,omitempty"`
	DataPublicacaoPNCP       string    `json:"dataPublicacaoPncp,omitempty"`
	DataAtualizacao          string    `json:"dataAtualizacao,omitempty"`
	Itens                    []PCAItem `json:"itens,omitempty"`
	Lista                    []PCAItem `json:"Lista,omitempty"`
	SourceURL                string    `json:"sourceUrl,omitempty"`
	SourceRecord             string    `json:"sourceRecord,omitempty"`
}

// PCAParams configures query filters for PCA.
type PCAParams struct {
	AnoPCA                      int
	CodigoClassificacaoSuperior string
	IDUsuario                   int
	Pagina                      int
	TamanhoPagina               int
	MaxPages                    int
	CacheDays                   int
}

// PCAResult holds paginated PCA records and all page manifests.
type PCAResult struct {
	PCAs           []PCA             `json:"pcas"`
	TotalRegistros int               `json:"totalRegistros"`
	TotalPaginas   int               `json:"totalPaginas"`
	NoContent      bool              `json:"noContent,omitempty"`
	Manifests      []coleta.Manifest `json:"manifests"`
}
