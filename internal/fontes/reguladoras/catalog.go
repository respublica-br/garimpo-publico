// Package reguladoras provides a unified catalog, CKAN dataset discovery
// client, and streaming CSV/ZIP parsers for Brazilian federal regulatory
// agencies (ANEEL, ANATEL, ANS, ANVISA, ANP, ANTT, ANTAQ, ANAC, ANA) built on
// github.com/respublica-br/garimpo-publico/internal/fontes/coleta and github.com/respublica-br/garimpo-publico/internal/fontes/ckan.
package reguladoras

import (
	"fmt"
	"slices"
	"strings"
)

// AgencyCode identifies a Brazilian federal regulatory agency in the catalog.
type AgencyCode string

const (
	// ANEEL is the Agência Nacional de Energia Elétrica.
	ANEEL AgencyCode = "ANEEL"
	// ANATEL is the Agência Nacional de Telecomunicações.
	ANATEL AgencyCode = "ANATEL"
	// ANS is the Agência Nacional de Saúde Suplementar.
	ANS AgencyCode = "ANS"
	// ANVISA is the Agência Nacional de Vigilância Sanitária.
	ANVISA AgencyCode = "ANVISA"
	// ANP is the Agência Nacional do Petróleo, Gás Natural e Biocombustíveis.
	ANP AgencyCode = "ANP"
	// ANTT is the Agência Nacional de Transportes Terrestres.
	ANTT AgencyCode = "ANTT"
	// ANTAQ is the Agência Nacional de Transportes Aquaviários.
	ANTAQ AgencyCode = "ANTAQ"
	// ANAC is the Agência Nacional de Aviação Civil.
	ANAC AgencyCode = "ANAC"
	// ANA is the Agência Nacional de Águas e Saneamento Básico.
	ANA AgencyCode = "ANA"
)

// AccessMethod describes the primary public data distribution mechanism of an agency.
type AccessMethod string

const (
	AccessCKAN         AccessMethod = "CKAN"
	AccessBulkDownload AccessMethod = "BULK_DOWNLOAD"
	AccessAPI          AccessMethod = "API"
	AccessPanelOnly    AccessMethod = "PANEL_ONLY"
)

// RecordKind classifies the regulatory record domain of a dataset or CSV stream.
type RecordKind string

const (
	// KindOutorga represents authorizations, grants, concessions, licenses, or permits.
	KindOutorga RecordKind = "OUTORGA"
	// KindSancao represents sanctions, infraction notices, fines, or penalties.
	KindSancao RecordKind = "SANCAO"
	// KindTarifa represents regulated tariffs, rates, fares, or toll tables.
	KindTarifa RecordKind = "TARIFA"
)

// AgencyInfo documents the official portal, CKAN support, licensing, and known
// operational limitations of a Brazilian federal regulatory agency.
type AgencyInfo struct {
	Code         AgencyCode   `json:"code"`
	Name         string       `json:"name"`
	Sector       string       `json:"sector"`
	PortalURL    string       `json:"portalUrl"`
	CKANURL      string       `json:"ckanUrl,omitempty"`
	AccessMethod AccessMethod `json:"accessMethod"`
	SupportsCKAN bool         `json:"supportsCkan"`
	WAFProtected bool         `json:"wafProtected,omitempty"`
	License      string       `json:"license,omitempty"`
	CrossModule  string       `json:"crossModule,omitempty"`
	RecordKinds  []RecordKind `json:"recordKinds,omitempty"`
	Limitation   string       `json:"limitation,omitempty"`
	SourceNote   string       `json:"sourceNote,omitempty"`
}

// SupportsKind reports whether the agency catalog entry covers kind.
func (a AgencyInfo) SupportsKind(kind RecordKind) bool {
	return slices.Contains(a.RecordKinds, kind)
}

func (a AgencyInfo) clone() AgencyInfo {
	out := a
	out.RecordKinds = slices.Clone(a.RecordKinds)
	return out
}

var agencyCatalog = []AgencyInfo{
	{
		Code:         ANEEL,
		Name:         "Agência Nacional de Energia Elétrica",
		Sector:       "Energia elétrica",
		PortalURL:    "https://dadosabertos.aneel.gov.br",
		CKANURL:      "https://dadosabertos.aneel.gov.br",
		AccessMethod: AccessCKAN,
		SupportsCKAN: true,
		License:      "ODbL",
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		SourceNote:   "SIGA/empreendimentos de geração, agentes (NumCPFCNPJ), outorgas desde 2015, tarifas e autos de infração via CKAN.",
	},
	{
		Code:         ANATEL,
		Name:         "Agência Nacional de Telecomunicações",
		Sector:       "Telecomunicações",
		PortalURL:    "https://www.anatel.gov.br/dadosabertos",
		AccessMethod: AccessBulkDownload,
		SupportsCKAN: false,
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Publicação direta em ZIP/CSV de painéis de dados (sem CKAN ativo; evitar conjunto antigo de SCM congelado em 2020 no dados.gov.br).",
		SourceNote:   "Prestadoras de serviços de telecomunicações (CNPJ/CPF, Fistel, serviço, processo SEI), PADO/sanções e planos/tarifas.",
	},
	{
		Code:         ANS,
		Name:         "Agência Nacional de Saúde Suplementar",
		Sector:       "Saúde suplementar",
		PortalURL:    "https://dadosabertos.ans.gov.br",
		CKANURL:      "https://dadosabertos.ans.gov.br",
		AccessMethod: AccessCKAN,
		SupportsCKAN: true,
		CrossModule:  "saude",
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		SourceNote:   "Operadoras ativas/canceladas (registro ANS e CNPJ), penalidades e reajustes; dados assistenciais ficam em github.com/respublica-br/garimpo-publico/internal/fontes/saude.",
	},
	{
		Code:         ANVISA,
		Name:         "Agência Nacional de Vigilância Sanitária",
		Sector:       "Vigilância sanitária",
		PortalURL:    "https://dados.anvisa.gov.br/dados/",
		AccessMethod: AccessBulkDownload,
		SupportsCKAN: false,
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Diretório direto de CSVs volumosos (centenas de MB a GB), sem API CKAN v3 própria.",
		SourceNote:   "Autorizações de Funcionamento de Empresas (AFE), medicamentos, infrações/sanções e listas CMED.",
	},
	{
		Code:         ANP,
		Name:         "Agência Nacional do Petróleo, Gás Natural e Biocombustíveis",
		Sector:       "Petróleo, gás natural e biocombustíveis",
		PortalURL:    "https://www.gov.br/anp/pt-br/centrais-de-conteudo/dados-abertos",
		AccessMethod: AccessBulkDownload,
		SupportsCKAN: false,
		CrossModule:  "precos-referencia",
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Arquivos CSV e API de revendedores sem CKAN próprio; séries comparativas de preços ficam em github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia.",
		SourceNote:   "Autorizações/outorgas de agentes econômicos, autos de infração e tarifas de transporte.",
	},
	{
		Code:         ANTT,
		Name:         "Agência Nacional de Transportes Terrestres",
		Sector:       "Transportes terrestres",
		PortalURL:    "https://dados.antt.gov.br",
		CKANURL:      "https://dados.antt.gov.br",
		AccessMethod: AccessCKAN,
		SupportsCKAN: true,
		WAFProtected: true,
		License:      "CC-BY-4.0",
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Portal CKAN protegido por WAF que pode rejeitar clientes automatizados ('Request Rejected'); não contornar WAF.",
		SourceNote:   "Autorizações de passageiros, SIFAMA/penalidades ferroviárias e praças/tarifas de pedágio.",
	},
	{
		Code:         ANTAQ,
		Name:         "Agência Nacional de Transportes Aquaviários",
		Sector:       "Transportes aquaviários",
		PortalURL:    "https://web3.antaq.gov.br/ea/sense/index.html",
		AccessMethod: AccessPanelOnly,
		SupportsCKAN: false,
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Estatístico Aquaviário em painel Qlik; sem CKAN ativo nem API programática oficial confirmada.",
		SourceNote:   "Outorgas portuárias/TUP, empresas de navegação e autos de infração quando exportados em CSV.",
	},
	{
		Code:         ANAC,
		Name:         "Agência Nacional de Aviação Civil",
		Sector:       "Aviação civil",
		PortalURL:    "https://sistemas.anac.gov.br/dadosabertos",
		AccessMethod: AccessBulkDownload,
		SupportsCKAN: false,
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Repositório aberto em diretórios CSV/ZIP sem Action API CKAN v3 própria.",
		SourceNote:   "RAB (aeronaves), aeródromos, empresas aéreas, tarifas aéreas e autuações em CSV/ZIP.",
	},
	{
		Code:         ANA,
		Name:         "Agência Nacional de Águas e Saneamento Básico",
		Sector:       "Recursos hídricos e saneamento básico",
		PortalURL:    "https://dadosabertos.ana.gov.br",
		AccessMethod: AccessBulkDownload,
		SupportsCKAN: false,
		RecordKinds:  []RecordKind{KindOutorga, KindSancao, KindTarifa},
		Limitation:   "Portal ArcGIS Hub com downloads CSV/GeoJSON, sem Action API CKAN v3 nativa confirmada.",
		SourceNote:   "Outorgas de direito de uso de recursos hídricos, fiscalização/sanções e cobrança pelo uso da água.",
	},
}

// Catalog returns a copy of the complete catalog of supported federal regulatory agencies.
func Catalog() []AgencyInfo {
	out := make([]AgencyInfo, len(agencyCatalog))
	for i, info := range agencyCatalog {
		out[i] = info.clone()
	}
	return out
}

// LookupAgency looks up an agency in Catalog() by code (case-insensitive).
func LookupAgency(code AgencyCode) (AgencyInfo, bool) {
	normalized := AgencyCode(strings.ToUpper(strings.TrimSpace(string(code))))
	for _, info := range agencyCatalog {
		if info.Code == normalized {
			return info.clone(), true
		}
	}
	return AgencyInfo{}, false
}

// ParseAgencyCode validates and normalizes a raw agency code string.
func ParseAgencyCode(raw string) (AgencyCode, error) {
	normalized := AgencyCode(strings.ToUpper(strings.TrimSpace(raw)))
	if normalized == "" {
		return "", fmt.Errorf("%w: empty agency code", ErrUnknownAgency)
	}
	if info, ok := LookupAgency(normalized); ok {
		return info.Code, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownAgency, raw)
}

// CKANAgencies returns the subset of Catalog() agencies that expose a native CKAN v3 portal.
func CKANAgencies() []AgencyInfo {
	var out []AgencyInfo
	for _, info := range agencyCatalog {
		if info.SupportsCKAN && info.CKANURL != "" {
			out = append(out, info.clone())
		}
	}
	return out
}
