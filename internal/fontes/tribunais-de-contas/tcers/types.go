package tcers

import (
	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// DatasetKind narrows CKAN dataset searches to a specific LicitaCon topic.
type DatasetKind string

const (
	// KindAll matches any dataset matching the search query without topic restriction.
	KindAll DatasetKind = ""

	// KindLicitacoes targets procurement (licitações) datasets.
	KindLicitacoes DatasetKind = "licitacoes"

	// KindContratos targets contract (contratos) datasets.
	KindContratos DatasetKind = "contratos"
)

// SearchParams configures a CKAN dataset search on dados.tce.rs.gov.br.
type SearchParams struct {
	Query        string
	FQ           string
	Year         int
	Kind         DatasetKind
	Rows         int
	Start        int
	Sort         string
	FetchOptions coleta.FetchOptions
}

// SearchResult holds matching CKAN packages and coleta provenance metadata.
type SearchResult struct {
	Count     int               `json:"count"`
	Packages  []ckan.Package    `json:"packages"`
	SourceURL string            `json:"sourceUrl,omitempty"`
	Manifest  coleta.Manifest   `json:"manifest,omitzero"`
	Manifests []coleta.Manifest `json:"manifests,omitempty"`
}

// Licitacao represents a single TCE-RS LicitaCon procurement CSV row with
// monetary values in exact int64 centavos and full provenance fields.
type Licitacao struct {
	CodigoOrgao          string            `json:"codigoOrgao,omitempty"`
	NomeOrgao            string            `json:"nomeOrgao,omitempty"`
	CNPJOrgao            string            `json:"cnpjOrgao,omitempty"`
	CodigoMunicipioIBGE  string            `json:"codigoMunicipioIbge,omitempty"`
	NomeMunicipio        string            `json:"nomeMunicipio,omitempty"`
	Esfera               string            `json:"esfera,omitempty"`
	Ano                  int               `json:"ano,omitempty"`
	Numero               string            `json:"numero,omitempty"`
	NumeroProcesso       string            `json:"numeroProcesso,omitempty"`
	AnoProcesso          int               `json:"anoProcesso,omitempty"`
	Modalidade           string            `json:"modalidade,omitempty"`
	CodigoModalidade     string            `json:"codigoModalidade,omitempty"`
	TipoObjeto           string            `json:"tipoObjeto,omitempty"`
	Objeto               string            `json:"objeto,omitempty"`
	Situacao             string            `json:"situacao,omitempty"`
	DataAbertura         string            `json:"dataAbertura,omitempty"`
	DataHomologacao      string            `json:"dataHomologacao,omitempty"`
	DataAdjudicacao      string            `json:"dataAdjudicacao,omitempty"`
	DataPublicacao       string            `json:"dataPublicacao,omitempty"`
	ValorEstimadoCents   int64             `json:"valorEstimadoCents"`
	HasValorEstimado     bool              `json:"hasValorEstimado"`
	ValorEstimadoTexto   string            `json:"valorEstimadoTexto,omitempty"`
	ValorHomologadoCents int64             `json:"valorHomologadoCents"`
	HasValorHomologado   bool              `json:"hasValorHomologado"`
	ValorHomologadoTexto string            `json:"valorHomologadoTexto,omitempty"`
	CPFCNPJVencedor      string            `json:"cpfCnpjVencedor,omitempty"`
	NomeVencedor         string            `json:"nomeVencedor,omitempty"`
	LinkOrigem           string            `json:"linkOrigem,omitempty"`
	DatasetID            string            `json:"datasetId,omitempty"`
	ResourceID           string            `json:"resourceId,omitempty"`
	ResourceName         string            `json:"resourceName,omitempty"`
	SourceURL            string            `json:"sourceUrl,omitempty"`
	SourceRecord         string            `json:"sourceRecord,omitempty"`
	RowNumber            int               `json:"rowNumber,omitempty"`
	Extras               map[string]string `json:"extras,omitempty"`
}

// Contrato represents a single TCE-RS LicitaCon contract CSV row with
// monetary values in exact int64 centavos and full provenance fields.
type Contrato struct {
	CodigoOrgao          string            `json:"codigoOrgao,omitempty"`
	NomeOrgao            string            `json:"nomeOrgao,omitempty"`
	CNPJOrgao            string            `json:"cnpjOrgao,omitempty"`
	CodigoMunicipioIBGE  string            `json:"codigoMunicipioIbge,omitempty"`
	NomeMunicipio        string            `json:"nomeMunicipio,omitempty"`
	Esfera               string            `json:"esfera,omitempty"`
	NumeroContrato       string            `json:"numeroContrato,omitempty"`
	AnoContrato          int               `json:"anoContrato,omitempty"`
	TipoInstrumento      string            `json:"tipoInstrumento,omitempty"`
	NumeroLicitacao      string            `json:"numeroLicitacao,omitempty"`
	AnoLicitacao         int               `json:"anoLicitacao,omitempty"`
	ModalidadeLicitacao  string            `json:"modalidadeLicitacao,omitempty"`
	NumeroProcesso       string            `json:"numeroProcesso,omitempty"`
	Objeto               string            `json:"objeto,omitempty"`
	Situacao             string            `json:"situacao,omitempty"`
	ContratadoDocumento  string            `json:"contratadoDocumento,omitempty"`
	ContratadoNome       string            `json:"contratadoNome,omitempty"`
	DataInicioVigencia   string            `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia      string            `json:"dataFimVigencia,omitempty"`
	DataAssinatura       string            `json:"dataAssinatura,omitempty"`
	ValorContratoCents   int64             `json:"valorContratoCents"`
	HasValorContrato     bool              `json:"hasValorContrato"`
	ValorContratoTexto   string            `json:"valorContratoTexto,omitempty"`
	ValorAtualizadoCents int64             `json:"valorAtualizadoCents"`
	HasValorAtualizado   bool              `json:"hasValorAtualizado"`
	ValorAtualizadoTexto string            `json:"valorAtualizadoTexto,omitempty"`
	LinkOrigem           string            `json:"linkOrigem,omitempty"`
	DatasetID            string            `json:"datasetId,omitempty"`
	ResourceID           string            `json:"resourceId,omitempty"`
	ResourceName         string            `json:"resourceName,omitempty"`
	SourceURL            string            `json:"sourceUrl,omitempty"`
	SourceRecord         string            `json:"sourceRecord,omitempty"`
	RowNumber            int               `json:"rowNumber,omitempty"`
	Extras               map[string]string `json:"extras,omitempty"`
}
