package saude

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// FlexString unmarshals JSON strings, numbers, booleans, or null into a trimmed string.
type FlexString string

// UnmarshalJSON implements json.Unmarshaler for FlexString.
func (f *FlexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = FlexString(strings.TrimSpace(s))
		return nil
	}
	if bytes.Equal(trimmed, []byte("true")) {
		*f = "true"
		return nil
	}
	if bytes.Equal(trimmed, []byte("false")) {
		*f = "false"
		return nil
	}
	*f = FlexString(string(trimmed))
	return nil
}

// String returns the string value of f.
func (f FlexString) String() string {
	return string(f)
}

// Estabelecimento represents a health facility registered in CNES (OpenDataSUS API
// or DATASUS/CNES tabular CSV datasets).
type Estabelecimento struct {
	CodigoCNES                       string           `json:"codigo_cnes"`
	NomeRazaoSocial                  string           `json:"nome_razao_social,omitempty"`
	NomeFantasia                     string           `json:"nome_fantasia,omitempty"`
	NumeroCNPJ                       string           `json:"numero_cnpj,omitempty"`
	NumeroCNPJEntidade               string           `json:"numero_cnpj_entidade,omitempty"`
	CodigoUF                         string           `json:"codigo_uf,omitempty"`
	SiglaUF                          string           `json:"sigla_uf,omitempty"`
	CodigoMunicipio                  string           `json:"codigo_municipio,omitempty"`
	CodigoIBGE6                      string           `json:"codigo_ibge_6,omitempty"`
	CodigoIBGE7                      string           `json:"codigo_ibge_7,omitempty"`
	CodigoTipoUnidade                string           `json:"codigo_tipo_unidade,omitempty"`
	DescricaoTipoUnidade             string           `json:"descricao_tipo_unidade,omitempty"`
	EsferaAdministrativa             string           `json:"codigo_esfera_administrativa,omitempty"`
	NaturezaJuridica                 string           `json:"codigo_natureza_juridica,omitempty"`
	TipoGestao                       string           `json:"tipo_gestao,omitempty"`
	Endereco                         string           `json:"endereco_estabelecimento,omitempty"`
	Numero                           string           `json:"numero_estabelecimento,omitempty"`
	Complemento                      string           `json:"complemento_estabelecimento,omitempty"`
	Bairro                           string           `json:"bairro_estabelecimento,omitempty"`
	CEP                              string           `json:"codigo_cep_estabelecimento,omitempty"`
	Telefone                         string           `json:"numero_telefone_estabelecimento,omitempty"`
	Email                            string           `json:"endereco_email_estabelecimento,omitempty"`
	Latitude                         string           `json:"latitude_estabelecimento_decimo_grau,omitempty"`
	Longitude                        string           `json:"longitude_estabelecimento_decimo_grau,omitempty"`
	EstabelecimentoFazAtendimentoSUS string           `json:"estabelecimento_faz_atendimento_sus,omitempty"`
	IndicadorAtendimentoSUS          string           `json:"indicador_estabelecimento_faz_atendimento_sus,omitempty"`
	DataAtualizacao                  string           `json:"data_atualizacao,omitempty"`
	SourceURL                        string           `json:"sourceUrl,omitempty"`
	SourceRecord                     string           `json:"sourceRecord,omitempty"`
	Manifest                         *coleta.Manifest `json:"manifest,omitempty"`
}

type apiEstabelecimento struct {
	CodigoCNES                       FlexString `json:"codigo_cnes"`
	NomeRazaoSocial                  FlexString `json:"nome_razao_social"`
	NomeFantasia                     FlexString `json:"nome_fantasia"`
	NumeroCNPJ                       FlexString `json:"numero_cnpj"`
	NumeroCNPJEntidade               FlexString `json:"numero_cnpj_entidade"`
	CodigoUF                         FlexString `json:"codigo_uf"`
	SiglaUF                          FlexString `json:"sigla_uf"`
	CodigoMunicipio                  FlexString `json:"codigo_municipio"`
	CodigoTipoUnidade                FlexString `json:"codigo_tipo_unidade"`
	DescricaoTipoUnidade             FlexString `json:"descricao_tipo_unidade"`
	EsferaAdministrativa             FlexString `json:"codigo_esfera_administrativa"`
	NaturezaJuridica                 FlexString `json:"codigo_natureza_juridica"`
	TipoGestao                       FlexString `json:"tipo_gestao"`
	Endereco                         FlexString `json:"endereco_estabelecimento"`
	Numero                           FlexString `json:"numero_estabelecimento"`
	Complemento                      FlexString `json:"complemento_estabelecimento"`
	Bairro                           FlexString `json:"bairro_estabelecimento"`
	CEP                              FlexString `json:"codigo_cep_estabelecimento"`
	Telefone                         FlexString `json:"numero_telefone_estabelecimento"`
	Email                            FlexString `json:"endereco_email_estabelecimento"`
	Latitude                         FlexString `json:"latitude_estabelecimento_decimo_grau"`
	Longitude                        FlexString `json:"longitude_estabelecimento_decimo_grau"`
	EstabelecimentoFazAtendimentoSUS FlexString `json:"estabelecimento_faz_atendimento_sus"`
	IndicadorAtendimentoSUS          FlexString `json:"indicador_estabelecimento_faz_atendimento_sus"`
	DataAtualizacao                  FlexString `json:"data_atualizacao"`
}

func (a apiEstabelecimento) toEstabelecimento(sourceURL, sourceRecord string, manifest *coleta.Manifest) Estabelecimento {
	est := Estabelecimento{
		CodigoCNES:                       a.CodigoCNES.String(),
		NomeRazaoSocial:                  a.NomeRazaoSocial.String(),
		NomeFantasia:                     a.NomeFantasia.String(),
		NumeroCNPJ:                       a.NumeroCNPJ.String(),
		NumeroCNPJEntidade:               a.NumeroCNPJEntidade.String(),
		CodigoUF:                         a.CodigoUF.String(),
		SiglaUF:                          a.SiglaUF.String(),
		CodigoMunicipio:                  a.CodigoMunicipio.String(),
		CodigoTipoUnidade:                a.CodigoTipoUnidade.String(),
		DescricaoTipoUnidade:             a.DescricaoTipoUnidade.String(),
		EsferaAdministrativa:             a.EsferaAdministrativa.String(),
		NaturezaJuridica:                 a.NaturezaJuridica.String(),
		TipoGestao:                       a.TipoGestao.String(),
		Endereco:                         a.Endereco.String(),
		Numero:                           a.Numero.String(),
		Complemento:                      a.Complemento.String(),
		Bairro:                           a.Bairro.String(),
		CEP:                              a.CEP.String(),
		Telefone:                         a.Telefone.String(),
		Email:                            a.Email.String(),
		Latitude:                         a.Latitude.String(),
		Longitude:                        a.Longitude.String(),
		EstabelecimentoFazAtendimentoSUS: a.EstabelecimentoFazAtendimentoSUS.String(),
		IndicadorAtendimentoSUS:          a.IndicadorAtendimentoSUS.String(),
		DataAtualizacao:                  a.DataAtualizacao.String(),
		SourceURL:                        sourceURL,
		SourceRecord:                     sourceRecord,
		Manifest:                         manifest,
	}
	if est.EstabelecimentoFazAtendimentoSUS == "" && est.IndicadorAtendimentoSUS != "" {
		est.EstabelecimentoFazAtendimentoSUS = est.IndicadorAtendimentoSUS
	}
	est.enrich()
	return est
}

func (e *Estabelecimento) enrich() {
	if cnes, err := NormalizeCNES(e.CodigoCNES); err == nil {
		e.CodigoCNES = cnes
	} else {
		e.CodigoCNES = strings.TrimSpace(e.CodigoCNES)
	}

	e.CodigoMunicipio = strings.TrimSpace(e.CodigoMunicipio)
	if e.CodigoMunicipio != "" {
		if c6, c7, err := NormalizeIBGE(e.CodigoMunicipio); err == nil {
			e.CodigoIBGE6 = c6
			if c7 != "" {
				e.CodigoIBGE7 = c7
			}
		}
	}

	ufRaw := strings.TrimSpace(e.CodigoUF)
	if ufRaw == "" {
		ufRaw = strings.TrimSpace(e.SiglaUF)
	}
	if ufRaw == "" && len(e.CodigoIBGE6) >= 2 {
		ufRaw = e.CodigoIBGE6[:2]
	}
	if ufRaw != "" {
		if code, sigla, err := NormalizeUF(ufRaw); err == nil {
			e.CodigoUF = code
			e.SiglaUF = sigla
		}
	}

	if e.SourceRecord == "" && e.CodigoCNES != "" {
		e.SourceRecord = "cnes:" + e.CodigoCNES
	}
}

// EstabelecimentosParams configures query filters and pagination for OpenDataSUS
// GET /cnes/estabelecimentos.
type EstabelecimentosParams struct {
	// CodigoIBGE filters by municipality using a 6-digit DATASUS or 7-digit IBGE code.
	// OpenDataSUS receives the 6-digit DATASUS code in codigo_municipio unless
	// PreserveIBGE7Query is true.
	CodigoIBGE         string
	PreserveIBGE7Query bool

	// UF filters by 2-letter state abbreviation (e.g. "SP") or 2-digit IBGE state code (e.g. "35").
	UF string

	// CodigoTipoUnidade optionally filters by CNES facility type code.
	CodigoTipoUnidade int

	// Limit sets the page size (defaults to Client's configured page size, 20).
	Limit int

	// Offset sets the initial pagination offset (defaults to 0).
	Offset int

	// MaxPages caps the number of fetched pages (0 fetches all available pages).
	MaxPages int

	// AllowUnfiltered permits querying without CodigoIBGE or UF.
	AllowUnfiltered bool

	// FetchOptions configures coleta caching, headers, and manifest metadata.
	FetchOptions coleta.FetchOptions
}

// EstabelecimentosResult holds paginated CNES establishments along with all
// per-page coleta.Manifest provenance records.
type EstabelecimentosResult struct {
	Estabelecimentos []Estabelecimento `json:"estabelecimentos"`
	Manifests        []coleta.Manifest `json:"manifests"`
	SourceURLs       []string          `json:"sourceUrls"`
}

// EstabelecimentoResult holds a single CNES establishment and its coleta.Manifest.
type EstabelecimentoResult struct {
	Estabelecimento Estabelecimento `json:"estabelecimento"`
	Manifest        coleta.Manifest `json:"manifest"`
	SourceURL       string          `json:"sourceUrl"`
}

func fallbackRecordID(cnes string, offset, idx int) string {
	if s := strings.TrimSpace(cnes); s != "" {
		return "cnes:" + s
	}
	return "offset:" + strconv.Itoa(offset) + ":" + strconv.Itoa(idx+1)
}
