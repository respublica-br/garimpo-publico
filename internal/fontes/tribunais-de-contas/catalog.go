// Package tces provides common coverage, confidence, provenance, and monetary
// primitives shared across subnational Tribunal de Contas connectors in
// github.com/respublica-br/garimpo-publico/internal/fontes/tribunais-de-contas.
//
// Because Brazil's 32 subnational audit courts (TCEs and TCMs) do not share a
// unified schema, access mechanism, or completeness guarantee, this package
// models each court's actual coverage and limitations explicitly via
// CoverageInfo rather than pretending uniform national coverage.
package tces

import (
	"slices"
	"strings"
)

// CoverageStatus classifies how completely a Tribunal de Contas publishes
// downloadable machine-readable municipal or state spending/procurement data.
type CoverageStatus string

const (
	// CoverageComplete indicates public bulk download or API access covering the
	// documented jurisdiction with recipient/supplier identification.
	CoverageComplete CoverageStatus = "COMPLETE"

	// CoveragePartial indicates restricted scope or missing key fields (for
	// example: procurement/contracts only without general execution payments,
	// CNPJ without recipient name, name without CNPJ, or browser-only downloads).
	CoveragePartial CoverageStatus = "PARTIAL"

	// CoverageUnavailable indicates no public machine-readable bulk download
	// or API is available without bypassing CAPTCHA, login, discretionary API
	// keys, or unstructured PDFs.
	CoverageUnavailable CoverageStatus = "UNAVAILABLE"

	// CoverageNotApplicable indicates the jurisdiction has no municipalities
	// (for example, Distrito Federal / TCDF).
	CoverageNotApplicable CoverageStatus = "NOT_APPLICABLE"
)

// ConfidenceLevel expresses how strongly a court's CoverageInfo has been
// verified in code and data inspection.
type ConfidenceLevel string

const (
	// ConfidenceHigh indicates direct connector verification or downloaded and
	// audited records against the official source.
	ConfidenceHigh ConfidenceLevel = "HIGH"

	// ConfidenceMedium indicates confirmed official bulk/API documentation or
	// third-party verified client, pending full connector/reconciliation here.
	ConfidenceMedium ConfidenceLevel = "MEDIUM"

	// ConfidenceLow indicates secondary survey status where bulk/API download
	// has not yet been independently verified.
	ConfidenceLow ConfidenceLevel = "LOW"
)

// AccessMethod describes the primary mechanism exposed by the court portal.
type AccessMethod string

const (
	AccessCKAN          AccessMethod = "CKAN"
	AccessAPI           AccessMethod = "API"
	AccessBulkDownload  AccessMethod = "BULK_DOWNLOAD"
	AccessBrowserOnly   AccessMethod = "BROWSER_ONLY"
	AccessPanelOnly     AccessMethod = "PANEL_ONLY"
	AccessBlocked       AccessMethod = "BLOCKED"
	AccessNotApplicable AccessMethod = "NOT_APPLICABLE"
)

// DataDomain identifies a thematic dataset family published by a court.
type DataDomain string

const (
	DomainDespesas   DataDomain = "DESPESAS"
	DomainEmpenhos   DataDomain = "EMPENHOS"
	DomainPagamentos DataDomain = "PAGAMENTOS"
	DomainLicitacoes DataDomain = "LICITACOES"
	DomainContratos  DataDomain = "CONTRATOS"
	DomainReceitas   DataDomain = "RECEITAS"
	DomainPessoal    DataDomain = "PESSOAL"
)

// CoverageInfo documents the explicit coverage, confidence, access mechanism,
// and known limitations/LAI paths for a single Tribunal de Contas.
type CoverageInfo struct {
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	Subpackage        string          `json:"subpackage,omitempty"`
	Implemented       bool            `json:"implemented"`
	UF                string          `json:"uf"`
	Scope             string          `json:"scope"`
	Status            CoverageStatus  `json:"status"`
	Confidence        ConfidenceLevel `json:"confidence"`
	AccessMethod      AccessMethod    `json:"accessMethod"`
	Domains           []DataDomain    `json:"domains,omitempty"`
	MunicipalityCount int             `json:"municipalityCount,omitempty"`
	YearStart         int             `json:"yearStart,omitempty"`
	YearEnd           int             `json:"yearEnd,omitempty"`
	HasRecipientName  bool            `json:"hasRecipientName"`
	HasRecipientDoc   bool            `json:"hasRecipientDoc"`
	PortalURL         string          `json:"portalUrl,omitempty"`
	Limitation        string          `json:"limitation,omitempty"`
	LAIPath           string          `json:"laiPath,omitempty"`
	SourceNote        string          `json:"sourceNote,omitempty"`
}

// SupportsBulkCollection reports whether the court offers an automatable public
// bulk or API path without CAPTCHA, login, discretionary keys, or panel-only UI.
func (c CoverageInfo) SupportsBulkCollection() bool {
	if c.Status == CoverageUnavailable || c.Status == CoverageNotApplicable {
		return false
	}
	switch c.AccessMethod {
	case AccessCKAN, AccessAPI, AccessBulkDownload:
		return true
	default:
		return false
	}
}

// HasGap reports whether coverage is incomplete, blocked, or not yet
// implemented in this repository.
func (c CoverageInfo) HasGap() bool {
	return !c.Implemented || c.Status != CoverageComplete
}

func (c CoverageInfo) clone() CoverageInfo {
	out := c
	out.Domains = slices.Clone(c.Domains)
	return out
}

// CatalogSummary aggregates counts across Catalog() without claiming a
// homogeneous national dataset.
type CatalogSummary struct {
	TotalTribunals  int `json:"totalTribunals"`
	Implemented     int `json:"implemented"`
	Complete        int `json:"complete"`
	Partial         int `json:"partial"`
	Unavailable     int `json:"unavailable"`
	NotApplicable   int `json:"notApplicable"`
	BulkAutomatable int `json:"bulkAutomatable"`
}

// Summarize computes explicit per-status counts over a slice of CoverageInfo.
func Summarize(items []CoverageInfo) CatalogSummary {
	var s CatalogSummary
	s.TotalTribunals = len(items)
	for _, item := range items {
		if item.Implemented {
			s.Implemented++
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
		case CoverageNotApplicable:
			s.NotApplicable++
		}
	}
	return s
}

// Catalog returns the explicit per-court coverage registry documented by this
// module. Callers should inspect each CoverageInfo instead of assuming
// uniform national coverage.
func Catalog() []CoverageInfo {
	out := make([]CoverageInfo, len(defaultCatalog))
	for i, item := range defaultCatalog {
		out[i] = item.clone()
	}
	return out
}

// Lookup finds a tribunal in Catalog by court code (e.g. "TCE-RS") or
// subpackage name (e.g. "tcers"), ignoring case, spaces, underscores, and hyphens.
func Lookup(code string) (CoverageInfo, bool) {
	norm := normalizeCourtKey(code)
	if norm == "" {
		return CoverageInfo{}, false
	}
	for _, item := range defaultCatalog {
		if normalizeCourtKey(item.Code) == norm || (item.Subpackage != "" && normalizeCourtKey(item.Subpackage) == norm) {
			return item.clone(), true
		}
	}
	return CoverageInfo{}, false
}

// ByUF returns all tribunals covering the given two-letter state code (e.g. "RS", "SP").
func ByUF(uf string) []CoverageInfo {
	target := strings.ToUpper(strings.TrimSpace(uf))
	if target == "" {
		return nil
	}
	var matches []CoverageInfo
	for _, item := range defaultCatalog {
		if strings.EqualFold(item.UF, target) {
			matches = append(matches, item.clone())
		}
	}
	return matches
}

func normalizeCourtKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	replacer := strings.NewReplacer("-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

var defaultCatalog = []CoverageInfo{
	{
		Code:              "TCE-RS",
		Name:              "Tribunal de Contas do Estado do Rio Grande do Sul",
		Subpackage:        "tcers",
		Implemented:       true,
		UF:                "RS",
		Scope:             "state_and_municipal",
		Status:            CoveragePartial,
		Confidence:        ConfidenceHigh,
		AccessMethod:      AccessCKAN,
		Domains:           []DataDomain{DomainLicitacoes, DomainContratos},
		MunicipalityCount: 497,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://dados.tce.rs.gov.br/",
		Limitation:        "O portal CKAN LicitaCon cobre licitações e contratos do estado e dos 497 municípios gaúchos; pagamentos orçamentários gerais fora de contratos exigem consulta complementar.",
		SourceNote:        "CKAN oficial do TCE-RS (LicitaCon).",
	},
	{
		Code:              "TCE-PR",
		Name:              "Tribunal de Contas do Estado do Paraná",
		Subpackage:        "tcepr",
		Implemented:       false,
		UF:                "PR",
		Scope:             "municipal",
		Status:            CoverageComplete,
		Confidence:        ConfidenceMedium,
		AccessMethod:      AccessBulkDownload,
		Domains:           []DataDomain{DomainLicitacoes, DomainContratos, DomainDespesas},
		MunicipalityCount: 399,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://pit.tce.pr.gov.br/Dados/DadosConsulta/Consulta",
		Limitation:        "Conector tcepr ainda não implementado neste módulo.",
		SourceNote:        "PIT gerado semanalmente das remessas do SIM-AM.",
	},
	{
		Code:             "TCE-PE",
		Name:             "Tribunal de Contas do Estado de Pernambuco",
		Subpackage:       "tcepe",
		Implemented:      false,
		UF:               "PE",
		Scope:            "state_and_municipal",
		Status:           CoverageComplete,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessAPI,
		Domains:          []DataDomain{DomainDespesas, DomainLicitacoes, DomainContratos, DomainPessoal},
		YearStart:        2011,
		HasRecipientName: true,
		HasRecipientDoc:  true,
		PortalURL:        "https://www.tce.pe.gov.br/internet/index.php/dados-abertos",
		Limitation:       "Conector tcepe ainda não implementado neste módulo.",
		SourceNote:       "SAGRES / dados abertos (ZIP BAK/XML + API XML/JSON/HTML).",
	},
	{
		Code:             "TCE-ES",
		Name:             "Tribunal de Contas do Estado do Espírito Santo",
		Subpackage:       "tcees",
		Implemented:      false,
		UF:               "ES",
		Scope:            "municipal",
		Status:           CoverageComplete,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessCKAN,
		Domains:          []DataDomain{DomainDespesas, DomainEmpenhos, DomainReceitas, DomainPessoal, DomainContratos},
		YearStart:        2013,
		YearEnd:          2026,
		HasRecipientName: true,
		HasRecipientDoc:  true,
		PortalURL:        "https://dados.es.gov.br/dataset/despesas-municipios",
		Limitation:       "Conector tcees ainda não implementado neste módulo.",
		SourceNote:       "ZIPs anuais no portal CKAN estadual.",
	},
	{
		Code:              "TCE-PB",
		Name:              "Tribunal de Contas do Estado da Paraíba",
		Subpackage:        "tcepb",
		Implemented:       false,
		UF:                "PB",
		Scope:             "municipal",
		Status:            CoverageComplete,
		Confidence:        ConfidenceMedium,
		AccessMethod:      AccessBulkDownload,
		Domains:           []DataDomain{DomainDespesas, DomainLicitacoes, DomainPessoal},
		MunicipalityCount: 223,
		YearStart:         2003,
		YearEnd:           2026,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://sagresonline.tce.pb.gov.br/",
		Limitation:        "Conector tcepb ainda não implementado neste módulo.",
		SourceNote:        "Arquivos SAGRES nos servidores do TCE.",
	},
	{
		Code:              "TCE-MG",
		Name:              "Tribunal de Contas do Estado de Minas Gerais",
		Subpackage:        "tcemg",
		Implemented:       false,
		UF:                "MG",
		Scope:             "municipal",
		Status:            CoveragePartial,
		Confidence:        ConfidenceMedium,
		AccessMethod:      AccessBrowserOnly,
		Domains:           []DataDomain{DomainDespesas, DomainLicitacoes, DomainContratos},
		MunicipalityCount: 853,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://dadosabertos.tce.mg.gov.br/",
		Limitation:        "Download pelo navegador segundo levantamento Orçamento Brasileiro; conector tcemg ainda não implementado.",
		SourceNote:        "Dados abertos SICOM.",
	},
	{
		Code:              "TCE-SP",
		Name:              "Tribunal de Contas do Estado de São Paulo",
		Subpackage:        "tcesp",
		Implemented:       false,
		UF:                "SP",
		Scope:             "municipal_except_capital",
		Status:            CoverageComplete,
		Confidence:        ConfidenceLow,
		AccessMethod:      AccessBulkDownload,
		Domains:           []DataDomain{DomainDespesas},
		MunicipalityCount: 644,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://transparencia.tce.sp.gov.br/",
		Limitation:        "Não cobre a capital (responsabilidade do TCM-SP); conector tcesp ainda não implementado.",
	},
	{
		Code:              "TCM-SP",
		Name:              "Tribunal de Contas do Município de São Paulo",
		Subpackage:        "tcmsp",
		Implemented:       false,
		UF:                "SP",
		Scope:             "capital_only",
		Status:            CoverageComplete,
		Confidence:        ConfidenceMedium,
		AccessMethod:      AccessBulkDownload,
		Domains:           []DataDomain{DomainDespesas, DomainEmpenhos, DomainLicitacoes, DomainContratos},
		MunicipalityCount: 1,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://iris.tcm.sp.gov.br/despesas.html",
		Limitation:        "Cobre apenas o município de São Paulo; conector tcmsp ainda não implementado.",
	},
	{
		Code:              "TCE-CE",
		Name:              "Tribunal de Contas do Estado do Ceará",
		Subpackage:        "tcece",
		Implemented:       false,
		UF:                "CE",
		Scope:             "municipal",
		Status:            CoveragePartial,
		Confidence:        ConfidenceMedium,
		AccessMethod:      AccessAPI,
		Domains:           []DataDomain{DomainLicitacoes, DomainContratos},
		MunicipalityCount: 184,
		YearStart:         2008,
		YearEnd:           2026,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://municipios-licitacoes.tce.ce.gov.br/",
		Limitation:        "Conector tcece ainda não implementado neste módulo.",
	},
	{
		Code:              "TCE-AM",
		Name:              "Tribunal de Contas do Estado do Amazonas",
		Subpackage:        "tceam",
		Implemented:       false,
		UF:                "AM",
		Scope:             "municipal",
		Status:            CoverageComplete,
		Confidence:        ConfidenceLow,
		AccessMethod:      AccessAPI,
		Domains:           []DataDomain{DomainDespesas},
		MunicipalityCount: 62,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		Limitation:        "API mês a mês por prefeitura ainda não verificada diretamente nem implementada.",
	},
	{
		Code:              "TCE-TO",
		Name:              "Tribunal de Contas do Estado do Tocantins",
		Subpackage:        "tceto",
		Implemented:       false,
		UF:                "TO",
		Scope:             "municipal",
		Status:            CoverageComplete,
		Confidence:        ConfidenceLow,
		AccessMethod:      AccessBulkDownload,
		Domains:           []DataDomain{DomainDespesas, DomainLicitacoes, DomainContratos},
		MunicipalityCount: 139,
		YearStart:         2013,
		YearEnd:           2026,
		HasRecipientName:  true,
		HasRecipientDoc:   true,
		PortalURL:         "https://www.tceto.tc.br/",
		Limitation:        "Planilha por município/ano (Sicap/LCO); conector tceto ainda não implementado.",
	},
	{
		Code:              "TCE-SC",
		Name:              "Tribunal de Contas do Estado de Santa Catarina",
		UF:                "SC",
		Scope:             "municipal",
		Status:            CoveragePartial,
		Confidence:        ConfidenceLow,
		AccessMethod:      AccessPanelOnly,
		Domains:           []DataDomain{DomainDespesas},
		MunicipalityCount: 295,
		HasRecipientName:  true,
		HasRecipientDoc:   false,
		PortalURL:         "https://www.tcesc.tc.br/informacoes-sobre-o-desempenho-da-gestao-dos-municipios-catarinenses-estao-disponiveis-no-farol",
		Limitation:        "Painel Farol (e-Sfinge); download em massa/API não verificado.",
		LAIPath:           "Solicitar exportação em massa das remessas do e-Sfinge via ouvidoria/e-SIC do TCE-SC.",
	},
	{
		Code:              "TCE-AC",
		Name:              "Tribunal de Contas do Estado do Acre",
		UF:                "AC",
		Scope:             "municipal",
		Status:            CoveragePartial,
		Confidence:        ConfidenceLow,
		AccessMethod:      AccessPanelOnly,
		Domains:           []DataDomain{DomainDespesas},
		MunicipalityCount: 22,
		YearStart:         2022,
		YearEnd:           2026,
		HasRecipientName:  true,
		HasRecipientDoc:   false,
		Limitation:        "Apenas painel web; download em massa/API não verificado.",
		LAIPath:           "Solicitar base estruturada de despesas municipais via e-SIC do TCE-AC.",
	},
	{
		Code:             "TCE-RN",
		Name:             "Tribunal de Contas do Estado do Rio Grande do Norte",
		Subpackage:       "tcern",
		Implemented:      false,
		UF:               "RN",
		Scope:            "municipal",
		Status:           CoveragePartial,
		Confidence:       ConfidenceMedium,
		AccessMethod:     AccessAPI,
		Domains:          []DataDomain{DomainDespesas},
		HasRecipientName: false,
		HasRecipientDoc:  true,
		PortalURL:        "https://apidadosabertos.tce.rn.gov.br/",
		Limitation:       "Despesa publicada apenas com CPF/CNPJ, sem nome do recebedor (requer cruzamento com Receita CNPJ).",
	},
	{
		Code:             "TCE-RJ",
		Name:             "Tribunal de Contas do Estado do Rio de Janeiro",
		Subpackage:       "tcerj",
		Implemented:      false,
		UF:               "RJ",
		Scope:            "municipal_except_capital",
		Status:           CoveragePartial,
		Confidence:       ConfidenceLow,
		AccessMethod:     AccessAPI,
		Domains:          []DataDomain{DomainDespesas},
		HasRecipientName: false,
		HasRecipientDoc:  true,
		Limitation:       "Apenas CNPJ do recebedor sem nome; capital (TCM-RJ) em fonte separada.",
	},
	{
		Code:             "TCE-MA",
		Name:             "Tribunal de Contas do Estado do Maranhão",
		Subpackage:       "tcema",
		Implemented:      false,
		UF:               "MA",
		Scope:            "municipal",
		Status:           CoveragePartial,
		Confidence:       ConfidenceLow,
		AccessMethod:     AccessAPI,
		Domains:          []DataDomain{DomainDespesas},
		YearStart:        2023,
		HasRecipientName: false,
		HasRecipientDoc:  true,
		Limitation:       "Desde 2023 publica apenas CPF/CNPJ sem nome do recebedor.",
	},
	{
		Code:             "TCE-PI",
		Name:             "Tribunal de Contas do Estado do Piauí",
		Subpackage:       "tcepi",
		Implemented:      false,
		UF:               "PI",
		Scope:            "municipal",
		Status:           CoveragePartial,
		Confidence:       ConfidenceLow,
		AccessMethod:     AccessBulkDownload,
		Domains:          []DataDomain{DomainDespesas},
		HasRecipientName: true,
		HasRecipientDoc:  false,
		Limitation:       "Publica apenas total anual por nome, sem CNPJ do recebedor.",
	},
	{
		Code:         "TCM-BA",
		Name:         "Tribunal de Contas dos Municípios do Estado da Bahia",
		UF:           "BA",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Consulta protegida por CAPTCHA; sem download em massa ou API pública.",
		LAIPath:      "Pedido LAI junto ao TCM-BA solicitando tabelas de despesas/contratos municipais em formato aberto.",
	},
	{
		Code:         "TCM-GO",
		Name:         "Tribunal de Contas dos Municípios do Estado de Goiás",
		UF:           "GO",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "API restrita por chave discricionária concedida pelo tribunal.",
		LAIPath:      "Solicitar acesso à API ou exportação em massa via e-SIC/LAI do TCM-GO.",
	},
	{
		Code:         "TCM-PA",
		Name:         "Tribunal de Contas dos Municípios do Estado do Pará",
		UF:           "PA",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Consulta protegida por CAPTCHA; sem download em massa público.",
		LAIPath:      "Pedido LAI junto ao TCM-PA solicitando dados de despesas municipais em CSV/JSON.",
	},
	{
		Code:         "TCE-RO",
		Name:         "Tribunal de Contas do Estado de Rondônia",
		UF:           "RO",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Acesso exige login; sem download em massa anônimo.",
		LAIPath:      "Pedido LAI ao TCE-RO solicitando dados abertos sem exigência de autenticação individual.",
	},
	{
		Code:         "TCE-MT",
		Name:         "Tribunal de Contas do Estado de Mato Grosso",
		UF:           "MT",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Painel sem recebedor; dados brutos exigem ofício e senha.",
		LAIPath:      "Pedido LAI ao TCE-MT solicitando dispensa de ofício para base aberta de pagamentos.",
	},
	{
		Code:         "TCE-SE",
		Name:         "Tribunal de Contas do Estado de Sergipe",
		UF:           "SE",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessPanelOnly,
		Limitation:   "Disponibiliza apenas painéis interativos sem download em massa.",
		LAIPath:      "Pedido LAI ao TCE-SE solicitando exportação em formato aberto.",
	},
	{
		Code:         "TCE-RR",
		Name:         "Tribunal de Contas do Estado de Roraima",
		UF:           "RR",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Publicação limitada a PDFs.",
		LAIPath:      "Pedido LAI ao TCE-RR solicitando dados estruturados (CSV/JSON) conforme art. 8º §3º da LAI.",
	},
	{
		Code:         "TCE-AP",
		Name:         "Tribunal de Contas do Estado do Amapá",
		UF:           "AP",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Publicação limitada a PDF por município/mês.",
		LAIPath:      "Pedido LAI ao TCE-AP solicitando dados estruturados em formato aberto.",
	},
	{
		Code:         "TCE-MS",
		Name:         "Tribunal de Contas do Estado de Mato Grosso do Sul",
		UF:           "MS",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Não publica gastos detalhados das prefeituras em dados abertos.",
		LAIPath:      "Pedido LAI ao TCE-MS solicitando remessas de despesas municipais.",
	},
	{
		Code:         "TCE-AL",
		Name:         "Tribunal de Contas do Estado de Alagoas",
		UF:           "AL",
		Scope:        "municipal",
		Status:       CoverageUnavailable,
		Confidence:   ConfidenceLow,
		AccessMethod: AccessBlocked,
		Limitation:   "Sistema antigo fora do ar segundo levantamento Orçamento Brasileiro.",
		LAIPath:      "Pedido LAI ao TCE-AL solicitando repositório alternativo de despesas municipais.",
	},
	{
		Code:         "TCDF",
		Name:         "Tribunal de Contas do Distrito Federal",
		UF:           "DF",
		Scope:        "district_no_municipalities",
		Status:       CoverageNotApplicable,
		Confidence:   ConfidenceHigh,
		AccessMethod: AccessNotApplicable,
		Limitation:   "O Distrito Federal não possui municípios; despesas distritais são cobertas por portais do GDF.",
	},
}
