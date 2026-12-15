// Package transparenciaestadual provides an explicit per-UF coverage catalog and
// a unified CKAN v3 client with streaming CSV/ZIP parsers for Brazilian state
// executive transparency portals on top of github.com/respublica-br/garimpo-publico/internal/fontes/coleta and
// github.com/respublica-br/garimpo-publico/internal/fontes/ckan.
//
// Because Brazilian state executives do not share a single transparency portal,
// API, or schema, this package models each UF's verified access mechanism and
// limitations explicitly via StateCoverage instead of assuming uniform
// national coverage.
package transparenciaestadual

import (
	"slices"
	"strings"
)

// CoverageStatus classifies how completely a state executive portal exposes
// machine-readable transparency datasets.
type CoverageStatus string

const (
	// CoverageComplete indicates public CKAN, bulk download, or documented API
	// access covering core state spending/contract datasets.
	CoverageComplete CoverageStatus = "COMPLETE"

	// CoveragePartial indicates restricted thematic scope, heterogeneous schemas
	// across datasets, or an unimplemented non-CKAN portal.
	CoveragePartial CoverageStatus = "PARTIAL"

	// CoverageUnavailable indicates no verified public machine-readable bulk
	// download or API has been mapped yet for this UF.
	CoverageUnavailable CoverageStatus = "UNAVAILABLE"
)

// ConfidenceLevel expresses how strongly a state's StateCoverage entry has been
// verified in repository documentation and connector inspection.
type ConfidenceLevel string

const (
	// ConfidenceHigh indicates direct connector verification against live records.
	ConfidenceHigh ConfidenceLevel = "HIGH"

	// ConfidenceMedium indicates confirmed portal mechanism (CKAN, custom API,
	// or open-data portal) documented in repository surveys.
	ConfidenceMedium ConfidenceLevel = "MEDIUM"

	// ConfidenceLow indicates preliminary or unverified status pending full audit.
	ConfidenceLow ConfidenceLevel = "LOW"
)

// AccessMethod describes the primary machine-readable access mechanism exposed
// by a state executive transparency portal.
type AccessMethod string

const (
	AccessCKAN         AccessMethod = "CKAN"
	AccessAPI          AccessMethod = "API"
	AccessBulkDownload AccessMethod = "BULK_DOWNLOAD"
	AccessPanelOnly    AccessMethod = "PANEL_ONLY"
	AccessBlocked      AccessMethod = "BLOCKED"
	AccessUnmapped     AccessMethod = "UNMAPPED"
)

// DataDomain identifies a thematic dataset family tracked by state portals.
type DataDomain string

const (
	DomainDespesas   DataDomain = "DESPESAS"
	DomainEmpenhos   DataDomain = "EMPENHOS"
	DomainPagamentos DataDomain = "PAGAMENTOS"
	DomainContratos  DataDomain = "CONTRATOS"
	DomainLicitacoes DataDomain = "LICITACOES"
	DomainFolha      DataDomain = "FOLHA"
	DomainSancoes    DataDomain = "SANCOES"
	DomainReceitas   DataDomain = "RECEITAS"
	DomainConvenios  DataDomain = "CONVENIOS"
)

// StateCoverage documents the explicit coverage, access mechanism, CKAN base
// URL (when applicable), and known limitations for a single Brazilian UF.
type StateCoverage struct {
	UF               string          `json:"uf"`
	Name             string          `json:"name"`
	PortalName       string          `json:"portalName,omitempty"`
	PortalURL        string          `json:"portalUrl,omitempty"`
	CKANBaseURL      string          `json:"ckanBaseUrl,omitempty"`
	Implemented      bool            `json:"implemented"`
	Status           CoverageStatus  `json:"status"`
	Confidence       ConfidenceLevel `json:"confidence"`
	AccessMethod     AccessMethod    `json:"accessMethod"`
	Domains          []DataDomain    `json:"domains,omitempty"`
	License          string          `json:"license,omitempty"`
	HasRecipientName bool            `json:"hasRecipientName"`
	HasRecipientDoc  bool            `json:"hasRecipientDoc"`
	Limitation       string          `json:"limitation,omitempty"`
	LAIPath          string          `json:"laiPath,omitempty"`
	SourceNote       string          `json:"sourceNote,omitempty"`
}

// SupportsCKAN reports whether this UF exposes a CKAN v3 portal URL configured
// for use with the unified CKAN client.
func (c StateCoverage) SupportsCKAN() bool {
	return c.AccessMethod == AccessCKAN && c.CKANBaseURL != "" && c.Status != CoverageUnavailable
}

// SupportsBulkCollection reports whether the state portal offers an automatable
// public CKAN, API, or bulk-download path.
func (c StateCoverage) SupportsBulkCollection() bool {
	if c.Status == CoverageUnavailable {
		return false
	}
	switch c.AccessMethod {
	case AccessCKAN, AccessAPI, AccessBulkDownload:
		return true
	default:
		return false
	}
}

// HasGap reports whether coverage is incomplete, unmapped, or not yet
// implemented in this repository.
func (c StateCoverage) HasGap() bool {
	return !c.Implemented || c.Status != CoverageComplete
}

func (c StateCoverage) clone() StateCoverage {
	out := c
	out.Domains = slices.Clone(c.Domains)
	return out
}

// CatalogSummary aggregates counts across Catalog() without claiming uniform
// national coverage.
type CatalogSummary struct {
	TotalStates     int `json:"totalStates"`
	Implemented     int `json:"implemented"`
	CKANSupported   int `json:"ckanSupported"`
	Complete        int `json:"complete"`
	Partial         int `json:"partial"`
	Unavailable     int `json:"unavailable"`
	BulkAutomatable int `json:"bulkAutomatable"`
}

// Summarize computes explicit per-status counts over a slice of StateCoverage.
func Summarize(items []StateCoverage) CatalogSummary {
	var s CatalogSummary
	s.TotalStates = len(items)
	for _, item := range items {
		if item.Implemented {
			s.Implemented++
		}
		if item.SupportsCKAN() {
			s.CKANSupported++
		}
		if item.SupportsBulkCollection() {
			s.BulkAutomatable++
		}
		switch item.Status {
		case CoverageComplete:
			s.Complete++
		case CoveragePartial:
			s.Partial++
		case CoverageUnavailable:
			s.Unavailable++
		}
	}
	return s
}

// Catalog returns the explicit per-UF state coverage registry documented by this
// module. Callers should inspect each StateCoverage instead of assuming uniform
// national coverage.
func Catalog() []StateCoverage {
	out := make([]StateCoverage, len(defaultCatalog))
	for i, item := range defaultCatalog {
		out[i] = item.clone()
	}
	return out
}

// Lookup finds a state in Catalog by two-letter UF code (e.g. "BA", "mg") or
// state name (e.g. "Bahia"), ignoring case and surrounding whitespace.
func Lookup(ufOrName string) (StateCoverage, bool) {
	norm := normalizeLookupKey(ufOrName)
	if norm == "" {
		return StateCoverage{}, false
	}
	for _, item := range defaultCatalog {
		if normalizeLookupKey(item.UF) == norm || normalizeLookupKey(item.Name) == norm {
			return item.clone(), true
		}
	}
	return StateCoverage{}, false
}

// CKANStates returns all UFs in Catalog() that support the unified CKAN client.
func CKANStates() []StateCoverage {
	var out []StateCoverage
	for _, item := range defaultCatalog {
		if item.SupportsCKAN() {
			out = append(out, item.clone())
		}
	}
	return out
}

// ByAccessMethod returns all states matching method.
func ByAccessMethod(method AccessMethod) []StateCoverage {
	var out []StateCoverage
	for _, item := range defaultCatalog {
		if item.AccessMethod == method {
			out = append(out, item.clone())
		}
	}
	return out
}

func normalizeLookupKey(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		r = foldAccent(r)
		if r >= 'a' && r <= 'z' {
			r = r - 'a' + 'A'
		}
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

var defaultCatalog = []StateCoverage{
	{
		UF:               "BA",
		Name:             "Bahia",
		PortalName:       "Dados Abertos da Bahia",
		PortalURL:        "https://dados.ba.gov.br",
		CKANBaseURL:      "https://dados.ba.gov.br",
		Implemented:      true,
		Status:           CoveragePartial,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessCKAN,
		Domains:          []DataDomain{DomainDespesas, DomainContratos, DomainLicitacoes},
		HasRecipientName: true,
		HasRecipientDoc:  true,
		Limitation:       "Portal CKAN estadual com conjuntos heterogêneos por órgão/tema; disponibilidade de CPF/CNPJ e nome do favorecido varia conforme o recurso.",
		SourceNote:       "CKAN estadual confirmado em docs/README.md e ckan.",
	},
	{
		UF:               "SC",
		Name:             "Santa Catarina",
		PortalName:       "Dados Abertos de Santa Catarina",
		PortalURL:        "https://dados.sc.gov.br",
		CKANBaseURL:      "https://dados.sc.gov.br",
		Implemented:      true,
		Status:           CoveragePartial,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessCKAN,
		Domains:          []DataDomain{DomainDespesas, DomainContratos, DomainLicitacoes, DomainFolha},
		HasRecipientName: true,
		HasRecipientDoc:  true,
		Limitation:       "Portal CKAN estadual com organização temática variável; validar colunas de cada recurso CSV antes da ingestão.",
		SourceNote:       "CKAN estadual confirmado em docs/README.md.",
	},
	{
		UF:               "ES",
		Name:             "Espírito Santo",
		PortalName:       "Portal de Dados Abertos do Espírito Santo",
		PortalURL:        "https://dados.es.gov.br",
		CKANBaseURL:      "https://dados.es.gov.br",
		Implemented:      true,
		Status:           CoverageComplete,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessCKAN,
		Domains:          []DataDomain{DomainDespesas, DomainEmpenhos, DomainContratos, DomainReceitas, DomainFolha},
		HasRecipientName: true,
		HasRecipientDoc:  true,
		Limitation:       "Esquema e formato (CSV ou ZIP anual) variam conforme o conjunto publicado no CKAN estadual.",
		SourceNote:       "CKAN estadual confirmado em docs/README.md e levantamento de transparências.",
	},
	{
		UF:               "MG",
		Name:             "Minas Gerais",
		PortalName:       "Portal de Dados Abertos de Minas Gerais",
		PortalURL:        "https://dados.mg.gov.br",
		CKANBaseURL:      "https://dados.mg.gov.br",
		Implemented:      true,
		Status:           CoveragePartial,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessCKAN,
		Domains:          []DataDomain{DomainDespesas, DomainContratos, DomainLicitacoes, DomainFolha},
		HasRecipientName: true,
		HasRecipientDoc:  true,
		Limitation:       "Portal CKAN estadual; parte da execução orçamentária detalhada pode exigir consulta complementar ao Portal da Transparência MG.",
		SourceNote:       "CKAN estadual confirmado em docs/README.md.",
	},
	{
		UF:           "RJ",
		Name:         "Rio de Janeiro",
		Implemented:  false,
		Status:       CoveragePartial,
		Confidence:   ConfidenceMedium,
		AccessMethod: AccessCKAN,
		Domains:      []DataDomain{DomainLicitacoes},
		License:      "PDDL",
		Limitation:   "CKAN confirmado para preços de licitação/ARP (licença PDDL); URL base e cobertura de execução de despesas estaduais ainda não integradas.",
		SourceNote:   "Levantamento registrado em docs/README.md.",
	},
	{
		UF:           "SE",
		Name:         "Sergipe",
		Implemented:  false,
		Status:       CoveragePartial,
		Confidence:   ConfidenceMedium,
		AccessMethod: AccessAPI,
		Domains:      []DataDomain{DomainDespesas, DomainContratos},
		Limitation:   "Possui API JSON própria documentada (não CKAN); conector específico ainda não implementado neste módulo.",
		SourceNote:   "API JSON documentada registrada em README.md e docs/README.md.",
	},
	{
		UF:               "RS",
		Name:             "Rio Grande do Sul",
		PortalName:       "Portal da Transparência RS",
		PortalURL:        "https://www.transparencia.rs.gov.br/",
		Implemented:      false,
		Status:           CoveragePartial,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessBulkDownload,
		Domains:          []DataDomain{DomainDespesas, DomainContratos, DomainLicitacoes, DomainFolha, DomainSancoes, DomainConvenios},
		HasRecipientName: true,
		HasRecipientDoc:  true,
		Limitation:       "Portal próprio com área de dados abertos (sem API CKAN); conector específico ainda não implementado.",
		SourceNote:       "Portal verificado no levantamento geral de fontes públicas.",
	},
	{
		UF:           "SP",
		Name:         "São Paulo",
		Implemented:  false,
		Status:       CoveragePartial,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBulkDownload,
		Domains:      []DataDomain{DomainDespesas, DomainContratos, DomainFolha},
		Limitation:   "Portal estadual próprio sem CKAN unificado verificado neste módulo; mapeamento de endpoints e conector específico pendentes.",
		LAIPath:      "Solicitar base estruturada de despesas/contratos via SIC-SP / Portal da Transparência SP.",
	},
	{
		UF:           "PR",
		Name:         "Paraná",
		Implemented:  false,
		Status:       CoveragePartial,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBulkDownload,
		Domains:      []DataDomain{DomainDespesas, DomainContratos, DomainFolha},
		Limitation:   "Portal estadual próprio sem CKAN unificado verificado neste módulo; conector específico pendente.",
		LAIPath:      "Solicitar base estruturada via e-SIC / Controladoria-Geral do Estado do Paraná.",
	},
	{
		UF:           "AC",
		Name:         "Acre",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "AL",
		Name:         "Alagoas",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "AM",
		Name:         "Amazonas",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "AP",
		Name:         "Amapá",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "CE",
		Name:         "Ceará",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "DF",
		Name:         "Distrito Federal",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do GDF ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via ParticipaDF / e-SIC DF.",
	},
	{
		UF:           "GO",
		Name:         "Goiás",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "MA",
		Name:         "Maranhão",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "MS",
		Name:         "Mato Grosso do Sul",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "MT",
		Name:         "Mato Grosso",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "PA",
		Name:         "Pará",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "PB",
		Name:         "Paraíba",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "PE",
		Name:         "Pernambuco",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "PI",
		Name:         "Piauí",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "RN",
		Name:         "Rio Grande do Norte",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "RO",
		Name:         "Rondônia",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "RR",
		Name:         "Roraima",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
	{
		UF:           "TO",
		Name:         "Tocantins",
		Implemented:  false,
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessUnmapped,
		Limitation:   "Mapeamento do portal de transparência do executivo estadual ainda não concluído neste módulo.",
		LAIPath:      "Solicitar exportação estruturada (CSV/JSON) via e-SIC estadual.",
	},
}
