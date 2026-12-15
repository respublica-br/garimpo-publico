package queridodiario

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// SortOrder controls ordering on /gazettes and /themed_excerpts queries.
type SortOrder string

const (
	// SortByRelevance orders results by full-text search relevance.
	SortByRelevance SortOrder = "relevance"

	// SortByDescendingDate orders results from newest to oldest publication date.
	SortByDescendingDate SortOrder = "descending_date"

	// SortByAscendingDate orders results from oldest to newest publication date.
	SortByAscendingDate SortOrder = "ascending_date"
)

// CoverageLevel represents a city's scraping coverage level in Querido Diário.
// The API may encode level as either a JSON string ("3") or a JSON number (3).
type CoverageLevel string

// UnmarshalJSON decodes either a JSON string or JSON number into CoverageLevel.
func (l *CoverageLevel) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*l = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*l = CoverageLevel(strings.TrimSpace(s))
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(data, &num); err != nil {
		return fmt.Errorf("queridodiario: invalid coverage level %s: %w", trimmed, err)
	}
	*l = CoverageLevel(num.String())
	return nil
}

// Gazette represents an official municipal gazette item returned by /gazettes.
// Note: Extracted TXT content is not an official primary source; always verify
// against the original gazette URL.
type Gazette struct {
	TerritoryID    string   `json:"territory_id"`
	TerritoryName  string   `json:"territory_name"`
	StateCode      string   `json:"state_code"`
	Date           string   `json:"date"`
	ScrapedAt      string   `json:"scraped_at,omitempty"`
	URL            string   `json:"url"`
	TxtURL         string   `json:"txt_url,omitempty"`
	FileRawTXT     string   `json:"file_raw_txt,omitempty"`
	Excerpts       []string `json:"excerpts,omitempty"`
	Edition        string   `json:"edition,omitempty"`
	IsExtraEdition bool     `json:"is_extra_edition,omitempty"`
	Power          string   `json:"power,omitempty"`
	FileChecksum   string   `json:"file_checksum,omitempty"`
	FilePath       string   `json:"file_path,omitempty"`
	SourceURL      string   `json:"-"`
}

// TextURL returns the best available extracted plain-text URL for the gazette
// (preferring TxtURL and falling back to FileRawTXT).
func (g Gazette) TextURL() string {
	if u := strings.TrimSpace(g.TxtURL); u != "" {
		return u
	}
	return strings.TrimSpace(g.FileRawTXT)
}

// GazettesQuery configures filters and pagination for /gazettes requests.
type GazettesQuery struct {
	TerritoryIDs     []string
	PublishedSince   string
	PublishedUntil   string
	ScrapedSince     string
	ScrapedUntil     string
	QueryString      string
	ExcerptSize      int
	NumberOfExcerpts int
	PreTags          []string
	PostTags         []string
	SortBy           SortOrder
	Offset           int
	Size             int
	MaxPages         int
	CacheDays        int
}

// GazettesResult holds paginated gazette search results and per-page manifests.
type GazettesResult struct {
	TotalGazettes int
	Gazettes      []Gazette
	SourceURLs    []string
	Manifests     []coleta.Manifest
}

// GazetteTextResult holds the downloaded plain-text content of a gazette and
// its auditable provenance manifest.
type GazetteTextResult struct {
	Text      string
	Body      []byte
	SourceURL string
	Manifest  coleta.Manifest
}

// City represents a municipality indexed by Querido Diário (/cities).
type City struct {
	TerritoryID     string        `json:"territory_id"`
	TerritoryName   string        `json:"territory_name"`
	StateCode       string        `json:"state_code"`
	PublicationURLs []string      `json:"publication_urls,omitempty"`
	Level           CoverageLevel `json:"level,omitempty"`
	IsCapital       bool          `json:"is_capital,omitempty"`
	SourceURL       string        `json:"-"`
}

// CitiesQuery configures optional filters for /cities requests.
type CitiesQuery struct {
	CityName  string
	Levels    []string
	CacheDays int
}

// CitiesResult holds the municipalities returned by /cities and provenance metadata.
type CitiesResult struct {
	Cities    []City
	SourceURL string
	Manifest  coleta.Manifest
}

// CityResult holds a single municipality returned by /cities/{territory_id}.
type CityResult struct {
	City      City
	SourceURL string
	Manifest  coleta.Manifest
}

// ThemesResult holds the thematic categories returned by /themes.
type ThemesResult struct {
	Themes    []string
	SourceURL string
	Manifest  coleta.Manifest
}

// ThemedExcerpt represents a classified excerpt returned by /themed_excerpts.
type ThemedExcerpt struct {
	TerritoryID    string   `json:"territory_id"`
	TerritoryName  string   `json:"territory_name"`
	StateCode      string   `json:"state_code"`
	Date           string   `json:"date"`
	ScrapedAt      string   `json:"scraped_at,omitempty"`
	URL            string   `json:"url"`
	TxtURL         string   `json:"txt_url,omitempty"`
	FileRawTXT     string   `json:"file_raw_txt,omitempty"`
	Excerpt        string   `json:"excerpt,omitempty"`
	Subthemes      []string `json:"subthemes,omitempty"`
	Entities       []string `json:"entities,omitempty"`
	Edition        string   `json:"edition,omitempty"`
	IsExtraEdition bool     `json:"is_extra_edition,omitempty"`
	Power          string   `json:"power,omitempty"`
	SourceURL      string   `json:"-"`
}

// ThemedExcerptsQuery configures filters and pagination for /themed_excerpts.
type ThemedExcerptsQuery struct {
	Theme            string
	Subthemes        []string
	Entities         []string
	TerritoryIDs     []string
	PublishedSince   string
	PublishedUntil   string
	ScrapedSince     string
	ScrapedUntil     string
	QueryString      string
	ExcerptSize      int
	NumberOfExcerpts int
	PreTags          []string
	PostTags         []string
	SortBy           SortOrder
	Offset           int
	Size             int
	MaxPages         int
	CacheDays        int
}

// ThemedExcerptsResult holds paginated themed excerpts and per-page manifests.
type ThemedExcerptsResult struct {
	TotalExcerpts int
	Excerpts      []ThemedExcerpt
	SourceURLs    []string
	Manifests     []coleta.Manifest
}

// CompanyEntity represents a corporate entity record returned by /companies/entities.
type CompanyEntity struct {
	CNPJ                string   `json:"cnpj,omitempty"`
	CNPJBasico          string   `json:"cnpj_basico,omitempty"`
	RazaoSocial         string   `json:"razao_social,omitempty"`
	NomeFantasia        string   `json:"nome_fantasia,omitempty"`
	TerritoryID         string   `json:"territory_id,omitempty"`
	TerritoryName       string   `json:"territory_name,omitempty"`
	StateCode           string   `json:"state_code,omitempty"`
	Date                string   `json:"date,omitempty"`
	URL                 string   `json:"url,omitempty"`
	TxtURL              string   `json:"txt_url,omitempty"`
	Excerpt             string   `json:"excerpt,omitempty"`
	Entities            []string `json:"entities,omitempty"`
	SituacaoCadastral   string   `json:"situacao_cadastral,omitempty"`
	DataInicioAtividade string   `json:"data_inicio_atividade,omitempty"`
	CNAEFiscal          string   `json:"cnae_fiscal,omitempty"`
	CNAEFiscalDescricao string   `json:"cnae_fiscal_descricao,omitempty"`
	UF                  string   `json:"uf,omitempty"`
	Municipio           string   `json:"municipio,omitempty"`
	SourceURL           string   `json:"-"`
}

// CompanyEntitiesQuery configures filters and pagination for /companies/entities.
type CompanyEntitiesQuery struct {
	CNPJ           string
	Query          string
	TerritoryIDs   []string
	PublishedSince string
	PublishedUntil string
	Offset         int
	Size           int
	MaxPages       int
	CacheDays      int
}

// CompanyEntitiesResult holds paginated company entity records and manifests.
type CompanyEntitiesResult struct {
	TotalEntities int
	Entities      []CompanyEntity
	SourceURLs    []string
	Manifests     []coleta.Manifest
}

// CompanyPartner represents a partner/administrator entry in /companies/{cnpj}.
type CompanyPartner struct {
	Nome                 string `json:"nome_socio,omitempty"`
	NomeAlternativo      string `json:"nome,omitempty"`
	Qualificacao         string `json:"qualificacao_socio,omitempty"`
	QualificacaoCodigo   string `json:"codigo_qualificacao_socio,omitempty"`
	DataEntradaSociedade string `json:"data_entrada_sociedade,omitempty"`
	IdentificadorSocio   string `json:"identificador_socio,omitempty"`
	CPFCNPJSocio         string `json:"cnpj_cpf_do_socio,omitempty"`
	FaixaEtaria          string `json:"faixa_etaria,omitempty"`
}

// Company represents detailed corporate metadata returned by /companies/{cnpj}.
type Company struct {
	CNPJ                  string           `json:"cnpj,omitempty"`
	CNPJBasico            string           `json:"cnpj_basico,omitempty"`
	RazaoSocial           string           `json:"razao_social,omitempty"`
	NomeFantasia          string           `json:"nome_fantasia,omitempty"`
	SituacaoCadastral     string           `json:"situacao_cadastral,omitempty"`
	DataSituacaoCadastral string           `json:"data_situacao_cadastral,omitempty"`
	DataInicioAtividade   string           `json:"data_inicio_atividade,omitempty"`
	CNAEFiscal            string           `json:"cnae_fiscal,omitempty"`
	CNAEFiscalDescricao   string           `json:"cnae_fiscal_descricao,omitempty"`
	NaturezaJuridica      string           `json:"natureza_juridica,omitempty"`
	Porte                 string           `json:"porte,omitempty"`
	CapitalSocial         json.Number      `json:"capital_social,omitempty"`
	Logradouro            string           `json:"logradouro,omitempty"`
	Numero                string           `json:"numero,omitempty"`
	Complemento           string           `json:"complemento,omitempty"`
	Bairro                string           `json:"bairro,omitempty"`
	CEP                   string           `json:"cep,omitempty"`
	UF                    string           `json:"uf,omitempty"`
	Municipio             string           `json:"municipio,omitempty"`
	CodigoMunicipioIBGE   string           `json:"codigo_municipio_ibge,omitempty"`
	Partners              []CompanyPartner `json:"qsa,omitempty"`
	PartnersAlt           []CompanyPartner `json:"partners,omitempty"`
	GazetteMentions       int              `json:"gazette_mentions,omitempty"`
	SourceURL             string           `json:"-"`
}

// CompanyResult holds the response from /companies/{cnpj} and its manifest.
type CompanyResult struct {
	Company   Company
	SourceURL string
	Manifest  coleta.Manifest
}
