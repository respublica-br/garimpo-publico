package reguladoras

import (
	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Provenance records the regulatory agency, source dataset/resource, URL, row
// coordinates, and optional coleta.Manifest for every parsed record.
type Provenance struct {
	Agency       AgencyCode       `json:"agency"`
	DatasetID    string           `json:"datasetId,omitempty"`
	ResourceID   string           `json:"resourceId,omitempty"`
	SourceURL    string           `json:"sourceUrl,omitempty"`
	SourceRecord string           `json:"sourceRecord"`
	RowNumber    int              `json:"rowNumber"`
	FetchedAt    string           `json:"fetchedAt,omitempty"`
	Manifest     *coleta.Manifest `json:"manifest,omitempty"`
}

// Outorga represents a regulatory authorization, grant, concession, license, or permit
// parsed from an agency CSV/ZIP dataset.
type Outorga struct {
	Agency         AgencyCode `json:"agency"`
	CNPJ           string     `json:"cnpj,omitempty"`
	CNPJRaw        string     `json:"cnpjRaw,omitempty"`
	CPFCNPJ        string     `json:"cpfCnpj,omitempty"`
	RazaoSocial    string     `json:"razaoSocial,omitempty"`
	Ato            string     `json:"ato,omitempty"`
	TipoAto        string     `json:"tipoAto,omitempty"`
	NumeroAto      string     `json:"numeroAto,omitempty"`
	DataAto        string     `json:"dataAto,omitempty"`
	Processo       string     `json:"processo,omitempty"`
	TipoOutorga    string     `json:"tipoOutorga,omitempty"`
	Servico        string     `json:"servico,omitempty"`
	CodigoOutorga  string     `json:"codigoOutorga,omitempty"`
	Empreendimento string     `json:"empreendimento,omitempty"`
	Situacao       string     `json:"situacao,omitempty"`
	UF             string     `json:"uf,omitempty"`
	Municipio      string     `json:"municipio,omitempty"`
	DataInicio     string     `json:"dataInicio,omitempty"`
	DataFim        string     `json:"dataFim,omitempty"`
	Provenance     Provenance `json:"provenance"`
}

// Sancao represents a regulatory sanction, fine, infraction notice, or penalty
// parsed from an agency CSV/ZIP dataset.
type Sancao struct {
	Agency          AgencyCode `json:"agency"`
	CNPJ            string     `json:"cnpj,omitempty"`
	CNPJRaw         string     `json:"cnpjRaw,omitempty"`
	CPFCNPJ         string     `json:"cpfCnpj,omitempty"`
	RazaoSocial     string     `json:"razaoSocial,omitempty"`
	Ato             string     `json:"ato,omitempty"`
	TipoAto         string     `json:"tipoAto,omitempty"`
	NumeroAto       string     `json:"numeroAto,omitempty"`
	DataAto         string     `json:"dataAto,omitempty"`
	Processo        string     `json:"processo,omitempty"`
	TipoSancao      string     `json:"tipoSancao,omitempty"`
	Motivo          string     `json:"motivo,omitempty"`
	Situacao        string     `json:"situacao,omitempty"`
	ValorMultaCents *int64     `json:"valorMultaCents,omitempty"`
	ValorMultaRaw   string     `json:"valorMultaRaw,omitempty"`
	UF              string     `json:"uf,omitempty"`
	Municipio       string     `json:"municipio,omitempty"`
	DataInicio      string     `json:"dataInicio,omitempty"`
	DataFim         string     `json:"dataFim,omitempty"`
	Provenance      Provenance `json:"provenance"`
}

// Tarifa represents a regulated tariff, rate, fare, or toll entry parsed from
// an agency CSV/ZIP dataset.
type Tarifa struct {
	Agency           AgencyCode `json:"agency"`
	CNPJ             string     `json:"cnpj,omitempty"`
	CNPJRaw          string     `json:"cnpjRaw,omitempty"`
	CPFCNPJ          string     `json:"cpfCnpj,omitempty"`
	RazaoSocial      string     `json:"razaoSocial,omitempty"`
	Ato              string     `json:"ato,omitempty"`
	TipoAto          string     `json:"tipoAto,omitempty"`
	NumeroAto        string     `json:"numeroAto,omitempty"`
	DataAto          string     `json:"dataAto,omitempty"`
	Processo         string     `json:"processo,omitempty"`
	TipoTarifa       string     `json:"tipoTarifa,omitempty"`
	Categoria        string     `json:"categoria,omitempty"`
	Unidade          string     `json:"unidade,omitempty"`
	ValorTarifaCents *int64     `json:"valorTarifaCents,omitempty"`
	ValorTarifaRaw   string     `json:"valorTarifaRaw,omitempty"`
	Moeda            string     `json:"moeda,omitempty"`
	UF               string     `json:"uf,omitempty"`
	Municipio        string     `json:"municipio,omitempty"`
	VigenciaInicio   string     `json:"vigenciaInicio,omitempty"`
	VigenciaFim      string     `json:"vigenciaFim,omitempty"`
	Provenance       Provenance `json:"provenance"`
}

// ParseOptions configures streaming CSV parsing and provenance enrichment.
type ParseOptions struct {
	Agency     AgencyCode
	DatasetID  string
	ResourceID string
	SourceURL  string
	FetchedAt  string
	Manifest   *coleta.Manifest
	Delimiter  rune
}

// DiscoveryParams configures CKAN dataset discovery for a regulatory agency.
type DiscoveryParams struct {
	Query        string
	FQ           string
	Kind         RecordKind
	Rows         int
	Start        int
	Sort         string
	AllPages     bool
	FetchOptions coleta.FetchOptions
}

// DiscoveredResource pairs a CKAN Resource with its parent package metadata and
// inferred RecordKind (when detectable from metadata).
type DiscoveredResource struct {
	Agency       AgencyCode    `json:"agency"`
	PackageID    string        `json:"packageId"`
	PackageName  string        `json:"packageName"`
	PackageTitle string        `json:"packageTitle"`
	LicenseID    string        `json:"licenseId,omitempty"`
	Kind         RecordKind    `json:"kind,omitempty"`
	Resource     ckan.Resource `json:"resource"`
}

// DiscoveryResult holds CKAN packages and flattened resources discovered for an agency.
type DiscoveryResult struct {
	Agency    AgencyInfo           `json:"agency"`
	Count     int                  `json:"count"`
	Packages  []ckan.Package       `json:"packages"`
	Resources []DiscoveredResource `json:"resources"`
	SourceURL string               `json:"sourceUrl,omitempty"`
	Manifest  coleta.Manifest      `json:"manifest"`
	Manifests []coleta.Manifest    `json:"manifests,omitempty"`
}
