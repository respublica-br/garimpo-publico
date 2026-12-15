package ibge

import (
	"fmt"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Regiao represents an IBGE Grande Região (e.g. Norte, Sudeste).
type Regiao struct {
	ID    int    `json:"id"`
	Sigla string `json:"sigla"`
	Nome  string `json:"nome"`
}

// UF represents a Brazilian Federative Unit (Estado or DF) in Localidades v1.
type UF struct {
	ID     int    `json:"id"`
	Sigla  string `json:"sigla"`
	Nome   string `json:"nome"`
	Regiao Regiao `json:"regiao"`
}

// Mesorregiao represents an IBGE mesoregion.
type Mesorregiao struct {
	ID   int    `json:"id"`
	Nome string `json:"nome"`
	UF   UF     `json:"UF"`
}

// Microrregiao represents an IBGE microregion.
type Microrregiao struct {
	ID          int         `json:"id"`
	Nome        string      `json:"nome"`
	Mesorregiao Mesorregiao `json:"mesorregiao"`
}

// RegiaoIntermediaria represents an IBGE intermediate geographic region.
type RegiaoIntermediaria struct {
	ID   int    `json:"id"`
	Nome string `json:"nome"`
	UF   UF     `json:"UF"`
}

// RegiaoImediata represents an IBGE immediate geographic region.
type RegiaoImediata struct {
	ID                  int                 `json:"id"`
	Nome                string              `json:"nome"`
	RegiaoIntermediaria RegiaoIntermediaria `json:"regiao-intermediaria"`
}

// Municipio represents an IBGE municipality in Localidades v1.
type Municipio struct {
	ID             int             `json:"id"`
	Nome           string          `json:"nome"`
	Microrregiao   *Microrregiao   `json:"microrregiao,omitempty"`
	RegiaoImediata *RegiaoImediata `json:"regiao-imediata,omitempty"`
}

// Codigo7 returns the 7-digit IBGE municipality code formatted with leading zeros.
func (m Municipio) Codigo7() string {
	return fmt.Sprintf("%07d", m.ID)
}

// Codigo6 returns the 6-digit DATASUS municipality code (first 6 digits of Codigo7).
func (m Municipio) Codigo6() (string, error) {
	return IBGE7To6(m.Codigo7())
}

// UF returns the municipality's UF from either Microrregiao or RegiaoImediata.
func (m Municipio) UF() (UF, bool) {
	if m.Microrregiao != nil && (m.Microrregiao.Mesorregiao.UF.ID != 0 || m.Microrregiao.Mesorregiao.UF.Sigla != "") {
		return m.Microrregiao.Mesorregiao.UF, true
	}
	if m.RegiaoImediata != nil && (m.RegiaoImediata.RegiaoIntermediaria.UF.ID != 0 || m.RegiaoImediata.RegiaoIntermediaria.UF.Sigla != "") {
		return m.RegiaoImediata.RegiaoIntermediaria.UF, true
	}
	return UF{}, false
}

// Distrito represents an IBGE district in Localidades v1.
type Distrito struct {
	ID        int       `json:"id"`
	Nome      string    `json:"nome"`
	Municipio Municipio `json:"municipio"`
}

// RegioesResult holds the fetched IBGE regions and provenance metadata.
type RegioesResult struct {
	Regioes   []Regiao
	SourceURL string
	Manifest  coleta.Manifest
}

// UFsResult holds the fetched IBGE federative units and provenance metadata.
type UFsResult struct {
	UFs       []UF
	SourceURL string
	Manifest  coleta.Manifest
}

// MunicipiosResult holds the fetched IBGE municipalities and provenance metadata.
type MunicipiosResult struct {
	Municipios []Municipio
	SourceURL  string
	Manifest   coleta.Manifest
}

// DistritosResult holds the fetched IBGE districts and provenance metadata.
type DistritosResult struct {
	Distritos []Distrito
	SourceURL string
	Manifest  coleta.Manifest
}

// SIDRAQuery configures a query against the IBGE Agregados (SIDRA) API v3.
type SIDRAQuery struct {
	// Agregado is the SIDRA aggregate table ID (e.g. "4714").
	Agregado string
	// Variavel is the variable ID or "all" (e.g. "9324").
	Variavel string
	// Periodos is the period expression (e.g. "2022", "2021|2022", "-1").
	Periodos string
	// Nivel is the territorial level (e.g. "N1", "N3", "N6"). Optional if
	// Localidades already uses the "NX[...]" syntax.
	Nivel string
	// Localidades filters the territorial units (e.g. "3550308", "35,33", "all",
	// or "N6[3550308]"). Defaults to "all" when Nivel is set.
	Localidades string
	// Classificacao is an optional classification filter (e.g. "2[4,5]").
	Classificacao string
	// CacheDays optionally enables fresh cache reuse via coleta.FetchOptions.
	CacheDays int
}

// SIDRANivel describes the territorial level of a SIDRA locality.
type SIDRANivel struct {
	ID   string `json:"id"`
	Nome string `json:"nome"`
}

// SIDRALocalidade describes a territorial unit in a SIDRA response.
type SIDRALocalidade struct {
	ID    string     `json:"id"`
	Nivel SIDRANivel `json:"nivel"`
	Nome  string     `json:"nome"`
}

// SIDRAClassificacao describes a classification category attached to a SIDRA series.
type SIDRAClassificacao struct {
	ID        string            `json:"id"`
	Nome      string            `json:"nome"`
	Categoria map[string]string `json:"categoria"`
}

// SIDRASerie pairs a locality with its period-to-value map.
type SIDRASerie struct {
	Localidade SIDRALocalidade   `json:"localidade"`
	Serie      map[string]string `json:"serie"`
}

// SIDRAResultado groups series for a combination of classification categories.
type SIDRAResultado struct {
	Classificacoes []SIDRAClassificacao `json:"classificacoes"`
	Series         []SIDRASerie         `json:"series"`
}

// SIDRAVariavel represents one variable entry in the IBGE Agregados v3 JSON payload.
type SIDRAVariavel struct {
	ID         string           `json:"id"`
	Variavel   string           `json:"variavel"`
	Unidade    string           `json:"unidade"`
	Resultados []SIDRAResultado `json:"resultados"`
}

// SIDRAValor is a flattened SIDRA observation preserving query metadata
// (agregado, variável, período, nível) alongside the reported value.
type SIDRAValor struct {
	Agregado       string               `json:"agregado"`
	VariavelID     string               `json:"variavelId"`
	Variavel       string               `json:"variavel"`
	Unidade        string               `json:"unidade,omitempty"`
	Periodo        string               `json:"periodo"`
	NivelID        string               `json:"nivelId"`
	Nivel          string               `json:"nivel,omitempty"`
	LocalidadeID   string               `json:"localidadeId"`
	LocalidadeNome string               `json:"localidadeNome"`
	Classificacoes []SIDRAClassificacao `json:"classificacoes,omitempty"`
	Valor          string               `json:"valor"`
}

// SIDRAResult holds the parsed SIDRA values, query metadata, and provenance.
type SIDRAResult struct {
	Agregado      string
	Variavel      string
	Periodos      string
	Nivel         string
	Localidades   string
	Classificacao string
	Valores       []SIDRAValor
	Variaveis     []SIDRAVariavel
	SourceURL     string
	Manifest      coleta.Manifest
}

// MalhaScope identifies the territorial endpoint segment in IBGE Malhas v3.
type MalhaScope string

const (
	MalhaPais                MalhaScope = "paises"
	MalhaRegiao              MalhaScope = "regioes"
	MalhaUF                  MalhaScope = "estados"
	MalhaMunicipio           MalhaScope = "municipios"
	MalhaMesorregiao         MalhaScope = "mesorregioes"
	MalhaMicrorregiao        MalhaScope = "microrregioes"
	MalhaRegiaoImediata      MalhaScope = "regioes-imediatas"
	MalhaRegiaoIntermediaria MalhaScope = "regioes-intermediarias"
)

// MalhaFormat identifies the output format MIME type supported by IBGE Malhas v3.
type MalhaFormat string

const (
	MalhaGeoJSON  MalhaFormat = "application/vnd.geo+json"
	MalhaTopoJSON MalhaFormat = "application/json"
	MalhaSVG      MalhaFormat = "image/svg+xml"
)

// MalhaQuery configures a territorial mesh request against IBGE Malhas API v3.
type MalhaQuery struct {
	// Scope selects the territorial type (e.g. MalhaMunicipio, MalhaUF, MalhaRegiao, MalhaPais).
	Scope MalhaScope
	// Codigo is the territorial code or UF abbreviation (e.g. "3550308", "35", "SP", "BR").
	Codigo string
	// Formato selects GeoJSON, TopoJSON, or SVG (defaults to MalhaGeoJSON).
	Formato MalhaFormat
	// Intrarregiao optionally requests internal subdivisions (e.g. "municipio", "UF").
	Intrarregiao string
	// Qualidade optionally selects mesh resolution ("minima", "intermediaria", "maxima").
	Qualidade string
	// CacheDays optionally enables fresh cache reuse via coleta.FetchOptions.
	CacheDays int
}

// MalhaResult holds the raw territorial mesh payload and provenance metadata.
type MalhaResult struct {
	Scope       MalhaScope
	Codigo      string
	Formato     MalhaFormat
	ContentType string
	Data        []byte
	SourceURL   string
	Manifest    coleta.Manifest
}
