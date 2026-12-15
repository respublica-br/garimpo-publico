package transparenciaestadual

import (
	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// DatasetKind narrows CKAN dataset searches to a specific state transparency topic.
type DatasetKind string

const (
	// KindAll matches any dataset matching the search query without topic restriction.
	KindAll DatasetKind = ""

	// KindDespesas targets state expenditure (despesas / empenhos / pagamentos) datasets.
	KindDespesas DatasetKind = "despesas"

	// KindContratos targets state contract (contratos) datasets.
	KindContratos DatasetKind = "contratos"
)

// SearchParams configures a CKAN dataset search on a state open data portal.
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
	UF        string            `json:"uf,omitempty"`
	Count     int               `json:"count"`
	Packages  []ckan.Package    `json:"packages"`
	SourceURL string            `json:"sourceUrl,omitempty"`
	Manifest  coleta.Manifest   `json:"manifest,omitzero"`
	Manifests []coleta.Manifest `json:"manifests,omitempty"`
}

// Despesa represents a single state expenditure CSV row with monetary values
// in exact int64 centavos and full provenance fields.
type Despesa struct {
	UF                   string            `json:"uf,omitempty"`
	Exercicio            int               `json:"exercicio,omitempty"`
	CodigoOrgao          string            `json:"codigoOrgao,omitempty"`
	NomeOrgao            string            `json:"nomeOrgao,omitempty"`
	CodigoUnidadeGestora string            `json:"codigoUnidadeGestora,omitempty"`
	NomeUnidadeGestora   string            `json:"nomeUnidadeGestora,omitempty"`
	NumeroEmpenho        string            `json:"numeroEmpenho,omitempty"`
	NumeroDocumento      string            `json:"numeroDocumento,omitempty"`
	Data                 string            `json:"data,omitempty"`
	Fase                 string            `json:"fase,omitempty"`
	Funcao               string            `json:"funcao,omitempty"`
	Subfuncao            string            `json:"subfuncao,omitempty"`
	Programa             string            `json:"programa,omitempty"`
	ElementoDespesa      string            `json:"elementoDespesa,omitempty"`
	FonteRecurso         string            `json:"fonteRecurso,omitempty"`
	ModalidadeLicitacao  string            `json:"modalidadeLicitacao,omitempty"`
	FavorecidoDocumento  string            `json:"favorecidoDocumento,omitempty"`
	FavorecidoNome       string            `json:"favorecidoNome,omitempty"`
	Historico            string            `json:"historico,omitempty"`
	ValorEmpenhadoCents  int64             `json:"valorEmpenhadoCents"`
	HasValorEmpenhado    bool              `json:"hasValorEmpenhado"`
	ValorEmpenhadoTexto  string            `json:"valorEmpenhadoTexto,omitempty"`
	ValorLiquidadoCents  int64             `json:"valorLiquidadoCents"`
	HasValorLiquidado    bool              `json:"hasValorLiquidado"`
	ValorLiquidadoTexto  string            `json:"valorLiquidadoTexto,omitempty"`
	ValorPagoCents       int64             `json:"valorPagoCents"`
	HasValorPago         bool              `json:"hasValorPago"`
	ValorPagoTexto       string            `json:"valorPagoTexto,omitempty"`
	ValorCents           int64             `json:"valorCents"`
	HasValor             bool              `json:"hasValor"`
	ValorTexto           string            `json:"valorTexto,omitempty"`
	DatasetID            string            `json:"datasetId,omitempty"`
	ResourceID           string            `json:"resourceId,omitempty"`
	ResourceName         string            `json:"resourceName,omitempty"`
	SourceURL            string            `json:"sourceUrl,omitempty"`
	SourceRecord         string            `json:"sourceRecord,omitempty"`
	RowNumber            int               `json:"rowNumber,omitempty"`
	Extras               map[string]string `json:"extras,omitempty"`
}

// Contrato represents a single state contract CSV row with monetary values in
// exact int64 centavos and full provenance fields.
type Contrato struct {
	UF                   string            `json:"uf,omitempty"`
	Exercicio            int               `json:"exercicio,omitempty"`
	CodigoOrgao          string            `json:"codigoOrgao,omitempty"`
	NomeOrgao            string            `json:"nomeOrgao,omitempty"`
	CodigoUnidadeGestora string            `json:"codigoUnidadeGestora,omitempty"`
	NomeUnidadeGestora   string            `json:"nomeUnidadeGestora,omitempty"`
	NumeroContrato       string            `json:"numeroContrato,omitempty"`
	NumeroProcesso       string            `json:"numeroProcesso,omitempty"`
	NumeroLicitacao      string            `json:"numeroLicitacao,omitempty"`
	ModalidadeLicitacao  string            `json:"modalidadeLicitacao,omitempty"`
	TipoInstrumento      string            `json:"tipoInstrumento,omitempty"`
	Objeto               string            `json:"objeto,omitempty"`
	Situacao             string            `json:"situacao,omitempty"`
	ContratadoDocumento  string            `json:"contratadoDocumento,omitempty"`
	ContratadoNome       string            `json:"contratadoNome,omitempty"`
	DataAssinatura       string            `json:"dataAssinatura,omitempty"`
	DataInicioVigencia   string            `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia      string            `json:"dataFimVigencia,omitempty"`
	DataPublicacao       string            `json:"dataPublicacao,omitempty"`
	ValorInicialCents    int64             `json:"valorInicialCents"`
	HasValorInicial      bool              `json:"hasValorInicial"`
	ValorInicialTexto    string            `json:"valorInicialTexto,omitempty"`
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
