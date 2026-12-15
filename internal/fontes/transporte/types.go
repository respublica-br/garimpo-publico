package transporte

import "github.com/respublica-br/garimpo-publico/internal/fontes/coleta"

// AeronaveRAB represents an aircraft registration record from ANAC's Registro
// Aeronáutico Brasileiro (RAB), preserving owner/operator documents (with
// masking status), aircraft model/manufacturer, registration status, dates,
// and coleta.Manifest provenance.
type AeronaveRAB struct {
	Matricula                    string          `json:"matricula"`
	Proprietario                 string          `json:"proprietario,omitempty"`
	CPFCNPJProprietario          string          `json:"cpfCnpjProprietario,omitempty"`
	CPFCNPJProprietarioMascarado bool            `json:"cpfCnpjProprietarioMascarado,omitempty"`
	Operador                     string          `json:"operador,omitempty"`
	CPFCNPJOperador              string          `json:"cpfCnpjOperador,omitempty"`
	CPFCNPJOperadorMascarado     bool            `json:"cpfCnpjOperadorMascarado,omitempty"`
	Modelo                       string          `json:"modelo,omitempty"`
	Fabricante                   string          `json:"fabricante,omitempty"`
	NumeroSerie                  string          `json:"numeroSerie,omitempty"`
	Categoria                    string          `json:"categoria,omitempty"`
	TipoICAO                     string          `json:"tipoIcao,omitempty"`
	AnoFabricacao                int             `json:"anoFabricacao,omitempty"`
	Assentos                     int             `json:"assentos,omitempty"`
	PesoMaximoDecolagem          string          `json:"pesoMaximoDecolagem,omitempty"`
	UF                           string          `json:"uf,omitempty"`
	Situacao                     string          `json:"situacao,omitempty"`
	MotivoCancelamento           string          `json:"motivoCancelamento,omitempty"`
	DataMatricula                string          `json:"dataMatricula,omitempty"`
	DataMatriculaRaw             string          `json:"dataMatriculaRaw,omitempty"`
	DataCancelamento             string          `json:"dataCancelamento,omitempty"`
	DataCancelamentoRaw          string          `json:"dataCancelamentoRaw,omitempty"`
	ValidadeCVA                  string          `json:"validadeCva,omitempty"`
	ValidadeCVARaw               string          `json:"validadeCvaRaw,omitempty"`
	SourceURL                    string          `json:"sourceUrl,omitempty"`
	SourceRecord                 string          `json:"sourceRecord,omitempty"`
	Manifest                     coleta.Manifest `json:"manifest,omitempty"`
}

// RABParams configures queries and filters for ANAC RAB aircraft records.
type RABParams struct {
	URL          string
	Matricula    string
	CPFCNPJ      string
	Proprietario string
	Operador     string
	Modelo       string
	Situacao     string
	UF           string
	CacheDays    int
}

// AcidentePRF represents a highway traffic accident record from Polícia
// Rodoviária Federal (PRF) open data (datatran/acidentes), preserving highway
// location (UF, BR, km, coordinates), victim counts, weather/road conditions,
// optional vehicle/person details, and coleta.Manifest provenance.
type AcidentePRF struct {
	ID                    string          `json:"id"`
	Data                  string          `json:"data,omitempty"`
	DataRaw               string          `json:"dataRaw,omitempty"`
	DiaSemana             string          `json:"diaSemana,omitempty"`
	Horario               string          `json:"horario,omitempty"`
	UF                    string          `json:"uf,omitempty"`
	BR                    string          `json:"br,omitempty"`
	KM                    string          `json:"km,omitempty"`
	Municipio             string          `json:"municipio,omitempty"`
	MunicipioIBGE         string          `json:"municipioIbge,omitempty"`
	CausaAcidente         string          `json:"causaAcidente,omitempty"`
	TipoAcidente          string          `json:"tipoAcidente,omitempty"`
	ClassificacaoAcidente string          `json:"classificacaoAcidente,omitempty"`
	FaseDia               string          `json:"faseDia,omitempty"`
	SentidoVia            string          `json:"sentidoVia,omitempty"`
	CondicaoMeteorologica string          `json:"condicaoMeteorologica,omitempty"`
	TipoPista             string          `json:"tipoPista,omitempty"`
	TracadoVia            string          `json:"tracadoVia,omitempty"`
	UsoSolo               string          `json:"usoSolo,omitempty"`
	Pessoas               int             `json:"pessoas,omitempty"`
	Mortos                int             `json:"mortos"`
	FeridosLeves          int             `json:"feridosLeves"`
	FeridosGraves         int             `json:"feridosGraves"`
	Ilesos                int             `json:"ilesos"`
	Ignorados             int             `json:"ignorados"`
	Feridos               int             `json:"feridos"`
	Veiculos              int             `json:"veiculos,omitempty"`
	Latitude              string          `json:"latitude,omitempty"`
	Longitude             string          `json:"longitude,omitempty"`
	Regional              string          `json:"regional,omitempty"`
	Delegacia             string          `json:"delegacia,omitempty"`
	UOP                   string          `json:"uop,omitempty"`
	TipoVeiculo           string          `json:"tipoVeiculo,omitempty"`
	MarcaVeiculo          string          `json:"marcaVeiculo,omitempty"`
	TipoEnvolvido         string          `json:"tipoEnvolvido,omitempty"`
	EstadoFisico          string          `json:"estadoFisico,omitempty"`
	SourceURL             string          `json:"sourceUrl,omitempty"`
	SourceRecord          string          `json:"sourceRecord,omitempty"`
	Manifest              coleta.Manifest `json:"manifest,omitempty"`
}

// PRFParams configures queries and filters for PRF highway accident datasets.
type PRFParams struct {
	Ano           int
	Mes           int
	URL           string
	UF            string
	BR            string
	Municipio     string
	MunicipioIBGE string
	Classificacao string
	CacheDays     int
}

// FrotaMunicipio represents a municipal vehicle fleet record from SENATRAN or
// DNIT aggregated by IBGE municipality code, supporting both wide (per-vehicle-type
// columns) and long (TipoVeiculo + Total) CSV formats and preserving coleta.Manifest.
type FrotaMunicipio struct {
	Orgao         string          `json:"orgao,omitempty"`
	Ano           int             `json:"ano,omitempty"`
	Mes           int             `json:"mes,omitempty"`
	Competencia   string          `json:"competencia,omitempty"`
	UF            string          `json:"uf,omitempty"`
	MunicipioIBGE string          `json:"municipioIbge,omitempty"`
	Municipio     string          `json:"municipio,omitempty"`
	TipoVeiculo   string          `json:"tipoVeiculo,omitempty"`
	Total         int             `json:"total"`
	PorTipo       map[string]int  `json:"porTipo,omitempty"`
	SourceURL     string          `json:"sourceUrl,omitempty"`
	SourceRecord  string          `json:"sourceRecord,omitempty"`
	Manifest      coleta.Manifest `json:"manifest,omitempty"`
}

// FrotaParams configures queries and filters for municipal fleet datasets.
type FrotaParams struct {
	Orgao         string
	Ano           int
	Mes           int
	URL           string
	UF            string
	MunicipioIBGE string
	Municipio     string
	TipoVeiculo   string
	CacheDays     int
}
