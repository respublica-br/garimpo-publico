package ambiente

import (
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Orgao identifies the federal environmental agency publishing the dataset.
type Orgao string

const (
	// OrgaoIBAMA represents Instituto Brasileiro do Meio Ambiente e dos Recursos Naturais Renováveis.
	OrgaoIBAMA Orgao = "IBAMA"

	// OrgaoICMBio represents Instituto Chico Mendes de Conservação da Biodiversidade.
	OrgaoICMBio Orgao = "ICMBIO"
)

// ParseOrgao normalizes a raw agency identifier into OrgaoIBAMA or OrgaoICMBio.
func ParseOrgao(raw string) (Orgao, error) {
	norm := strings.ToUpper(strings.TrimSpace(raw))
	norm = strings.NewReplacer("-", "", "_", "", " ", "").Replace(norm)
	switch norm {
	case "IBAMA":
		return OrgaoIBAMA, nil
	case "ICMBIO":
		return OrgaoICMBio, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidOrgao, raw)
	}
}

// AutoInfracao represents an environmental infraction notice (auto de infração)
// issued by IBAMA or ICMBio, preserving monetary fines in exact integer cents
// (int64), document masking status, IBGE municipality code, date, and coleta.Manifest provenance.
type AutoInfracao struct {
	Orgao            Orgao           `json:"orgao"`
	NumeroAuto       string          `json:"numeroAuto"`
	Serie            string          `json:"serie,omitempty"`
	NumeroProcesso   string          `json:"numeroProcesso,omitempty"`
	Autuado          string          `json:"autuado,omitempty"`
	CPFCNPJ          string          `json:"cpfCnpj,omitempty"`
	CPFCNPJMascarado bool            `json:"cpfCnpjMascarado,omitempty"`
	MunicipioIBGE    string          `json:"municipioIbge,omitempty"`
	Municipio        string          `json:"municipio,omitempty"`
	UF               string          `json:"uf,omitempty"`
	ValorMultaCents  int64           `json:"valorMultaCents"`
	ValorMultaRaw    string          `json:"valorMultaRaw,omitempty"`
	ValorMultaValido bool            `json:"valorMultaValido,omitempty"`
	DataAuto         string          `json:"dataAuto,omitempty"`
	DataAutoRaw      string          `json:"dataAutoRaw,omitempty"`
	Enquadramento    string          `json:"enquadramento,omitempty"`
	TipoInfracao     string          `json:"tipoInfracao,omitempty"`
	Descricao        string          `json:"descricao,omitempty"`
	Situacao         string          `json:"situacao,omitempty"`
	Unidade          string          `json:"unidade,omitempty"`
	Latitude         string          `json:"latitude,omitempty"`
	Longitude        string          `json:"longitude,omitempty"`
	SourceURL        string          `json:"sourceUrl,omitempty"`
	SourceRecord     string          `json:"sourceRecord,omitempty"`
	Manifest         coleta.Manifest `json:"manifest,omitempty"`
}

// AreaEmbargada represents an embargoed environmental area (termo de embargo /
// área embargada) published by IBAMA or ICMBio, preserving document masking
// status, IBGE municipality code, UF, optional fine value in cents (int64),
// dates, spatial references (coordinates/WKT/GeoJSON), and coleta.Manifest provenance.
type AreaEmbargada struct {
	Orgao            Orgao           `json:"orgao"`
	NumeroTermo      string          `json:"numeroTermo"`
	NumeroAuto       string          `json:"numeroAuto,omitempty"`
	NumeroProcesso   string          `json:"numeroProcesso,omitempty"`
	Autuado          string          `json:"autuado,omitempty"`
	CPFCNPJ          string          `json:"cpfCnpj,omitempty"`
	CPFCNPJMascarado bool            `json:"cpfCnpjMascarado,omitempty"`
	MunicipioIBGE    string          `json:"municipioIbge,omitempty"`
	Municipio        string          `json:"municipio,omitempty"`
	UF               string          `json:"uf,omitempty"`
	AreaEmbargadaHa  string          `json:"areaEmbargadaHa,omitempty"`
	DataEmbargo      string          `json:"dataEmbargo,omitempty"`
	DataEmbargoRaw   string          `json:"dataEmbargoRaw,omitempty"`
	DataAuto         string          `json:"dataAuto,omitempty"`
	DataAutoRaw      string          `json:"dataAutoRaw,omitempty"`
	ValorMultaCents  int64           `json:"valorMultaCents,omitempty"`
	ValorMultaRaw    string          `json:"valorMultaRaw,omitempty"`
	ValorMultaValido bool            `json:"valorMultaValido,omitempty"`
	Situacao         string          `json:"situacao,omitempty"`
	Unidade          string          `json:"unidade,omitempty"`
	CodigoUC         string          `json:"codigoUc,omitempty"`
	NomeUC           string          `json:"nomeUc,omitempty"`
	Bioma            string          `json:"bioma,omitempty"`
	Descricao        string          `json:"descricao,omitempty"`
	Latitude         string          `json:"latitude,omitempty"`
	Longitude        string          `json:"longitude,omitempty"`
	Geometria        string          `json:"geometria,omitempty"`
	SourceURL        string          `json:"sourceUrl,omitempty"`
	SourceRecord     string          `json:"sourceRecord,omitempty"`
	Manifest         coleta.Manifest `json:"manifest,omitempty"`
}

// AutosInfracaoParams configures queries and filters for AutosInfracao.
type AutosInfracaoParams struct {
	Orgao         Orgao
	URL           string
	CPFCNPJ       string
	MunicipioIBGE string
	UF            string
	CacheDays     int
}

// AreasEmbargadasParams configures queries and filters for AreasEmbargadas.
type AreasEmbargadasParams struct {
	Orgao         Orgao
	URL           string
	CPFCNPJ       string
	MunicipioIBGE string
	UF            string
	CodigoUC      string
	CacheDays     int
}
