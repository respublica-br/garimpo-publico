package transferegov

import (
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Coverage describes explicit completeness and provenance for a paginated
// Transferegov query or stream.
type Coverage struct {
	Module        string            `json:"module"`
	Endpoint      string            `json:"endpoint"`
	Expected      *int              `json:"expected,omitempty"`
	Retrieved     int               `json:"retrieved"`
	PagesFetched  int               `json:"pagesFetched"`
	TotalPages    int               `json:"totalPages,omitempty"`
	Complete      bool              `json:"complete"`
	Partial       bool              `json:"partial,omitempty"`
	PartialReason string            `json:"partialReason,omitempty"`
	NoContent     bool              `json:"noContent,omitempty"`
	Manifests     []coleta.Manifest `json:"manifests,omitempty"`
}

// RawRecord represents a generic JSON object record from any Transferegov module,
// preserving raw fields alongside explicit provenance metadata.
type RawRecord struct {
	Fields       map[string]any `json:"fields"`
	SourceURL    string         `json:"sourceUrl,omitempty"`
	SourceRecord string         `json:"sourceRecord,omitempty"`
}

// RawResult holds paginated RawRecord items with explicit Coverage and Manifests.
type RawResult struct {
	Items []RawRecord `json:"items"`
	Coverage
}

// ModuleRequest configures a validated generic query or stream against any of the
// five Transferegov API modules.
type ModuleRequest struct {
	Module          string
	Endpoint        string
	Filters         map[string]string
	AllowedFilters  []string
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	StrictCoverage  bool
	CacheDays       int
}

// Instrumento represents a federal transfer instrument (convênio, contrato de repasse,
// termo de fomento, termo de colaboração, or parceria) from /discricionarias or /parcerias.
type Instrumento struct {
	ID                    string `json:"id,omitempty"`
	Module                string `json:"module,omitempty"`
	NumeroInstrumento     string `json:"numeroInstrumento,omitempty"`
	NumeroProposta        string `json:"numeroProposta,omitempty"`
	Modalidade            string `json:"modalidade,omitempty"`
	Situacao              string `json:"situacao,omitempty"`
	Objeto                string `json:"objeto,omitempty"`
	CNPJConvenente        string `json:"cnpjConvenente,omitempty"`
	NomeConvenente        string `json:"nomeConvenente,omitempty"`
	NaturezaJuridica      string `json:"naturezaJuridica,omitempty"`
	CodigoIBGE            string `json:"codigoIbge,omitempty"`
	Municipio             string `json:"municipio,omitempty"`
	UF                    string `json:"uf,omitempty"`
	CodigoOrgaoConcedente string `json:"codigoOrgaoConcedente,omitempty"`
	NomeOrgaoConcedente   string `json:"nomeOrgaoConcedente,omitempty"`
	Ano                   int    `json:"ano,omitempty"`
	DataAssinatura        string `json:"dataAssinatura,omitempty"`
	DataPublicacao        string `json:"dataPublicacao,omitempty"`
	DataInicioVigencia    string `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia       string `json:"dataFimVigencia,omitempty"`
	ValorGlobal           Money  `json:"valorGlobal"`
	ValorRepasse          Money  `json:"valorRepasse"`
	ValorContrapartida    Money  `json:"valorContrapartida"`
	ValorEmpenhado        Money  `json:"valorEmpenhado"`
	ValorDesembolsado     Money  `json:"valorDesembolsado"`
	SourceURL             string `json:"sourceUrl,omitempty"`
	SourceRecord          string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes Transferegov snake_case or camelCase instrument fields
// and parses monetary values into exact int64 cents.
func (i *Instrumento) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	i.ID = f.str("id_instrumento", "id_parceria", "id_convenio", "id")
	i.NumeroInstrumento = f.str("nr_convenio", "nr_instrumento", "numero_instrumento", "numero_convenio", "nr_parceria", "numeroInstrumento", "numeroConvenio")
	i.NumeroProposta = f.str("nr_proposta", "numero_proposta", "id_proposta", "numeroProposta")
	i.Modalidade = f.str("modalidade", "ds_modalidade", "tipo_instrumento")
	i.Situacao = f.str("situacao", "sit_convenio", "ds_situacao", "situacao_instrumento")
	i.Objeto = f.str("objeto", "objeto_convenio", "ds_objeto")
	i.CNPJConvenente = f.cnpj("cnpj_convenente", "cnpj_proponente", "cnpj_parceiro", "identif_proponente", "cnpj", "cnpjConvenente")
	i.NomeConvenente = f.str("nome_convenente", "nm_convenente", "nome_proponente", "nm_proponente", "nome_parceiro", "nomeConvenente")
	i.NaturezaJuridica = f.str("natureza_juridica", "ds_natureza_juridica", "naturezaJuridica")
	i.CodigoIBGE = f.str("codigo_ibge", "cod_municipio_ibge", "codigo_municipio_ibge", "cod_ibge", "codigoIbge")
	i.Municipio = f.str("municipio", "nm_municipio", "municipio_proponente")
	i.UF = strings.ToUpper(f.str("uf", "sg_uf", "uf_proponente"))
	i.CodigoOrgaoConcedente = f.str("cod_orgao_concedente", "codigo_orgao_concedente", "cod_orgao_sup", "codigo_orgao", "codigoOrgaoConcedente")
	i.NomeOrgaoConcedente = f.str("nome_orgao_concedente", "nm_orgao_concedente", "desc_orgao_sup", "nome_orgao", "nomeOrgaoConcedente")
	i.DataAssinatura = f.str("dia_assin_conv", "data_assinatura", "dt_assinatura", "dataAssinatura")
	i.DataPublicacao = f.str("dia_publ_conv", "data_publicacao", "dt_publicacao", "dataPublicacao")
	i.DataInicioVigencia = f.str("dia_inic_vigenc_conv", "data_inicio_vigencia", "dt_inicio_vigencia", "dataInicioVigencia")
	i.DataFimVigencia = f.str("dia_fim_vigenc_conv", "data_fim_vigencia", "dt_fim_vigencia", "dataFimVigencia")

	if i.Ano, err = f.intVal("ano", "ano_instrumento", "ano_convenio"); err != nil {
		return fmt.Errorf("transferegov: instrumento ano: %w", err)
	}
	if i.ValorGlobal, err = f.money("vl_global_conv", "valor_global", "vl_global", "valorGlobal"); err != nil {
		return fmt.Errorf("transferegov: instrumento valorGlobal: %w", err)
	}
	if i.ValorRepasse, err = f.money("vl_repasse_conv", "valor_repasse", "vl_repasse", "valorRepasse"); err != nil {
		return fmt.Errorf("transferegov: instrumento valorRepasse: %w", err)
	}
	if i.ValorContrapartida, err = f.money("vl_contrapartida_conv", "valor_contrapartida", "vl_contrapartida", "valorContrapartida"); err != nil {
		return fmt.Errorf("transferegov: instrumento valorContrapartida: %w", err)
	}
	if i.ValorEmpenhado, err = f.money("vl_empenhado_conv", "valor_empenhado", "vl_empenhado", "valorEmpenhado"); err != nil {
		return fmt.Errorf("transferegov: instrumento valorEmpenhado: %w", err)
	}
	if i.ValorDesembolsado, err = f.money("vl_desembolsado_conv", "valor_desembolsado", "vl_desembolsado", "valorDesembolsado"); err != nil {
		return fmt.Errorf("transferegov: instrumento valorDesembolsado: %w", err)
	}
	return nil
}

// InstrumentosParams configures filter and pagination options for Instrumentos and Parcerias.
type InstrumentosParams struct {
	CNPJ                  string
	CodigoIBGE            string
	UF                    string
	Ano                   int
	NumeroInstrumento     string
	NumeroProposta        string
	CodigoOrgaoConcedente string
	Situacao              string
	Modalidade            string
	DataAssinaturaInicial string
	DataAssinaturaFinal   string
	Pagina                int
	TamanhoPagina         int
	MaxPages              int
	MaxResults            int
	AllowUnfiltered       bool
	StrictCoverage        bool
	CacheDays             int
	ExtraFilters          map[string]string
}

// InstrumentosResult holds paginated transfer instruments and explicit coverage.
type InstrumentosResult struct {
	Instrumentos []Instrumento `json:"instrumentos"`
	Coverage
}

// InstrumentoResult holds a single instrument lookup and its manifest.
type InstrumentoResult struct {
	Instrumento *Instrumento    `json:"instrumento,omitempty"`
	NoContent   bool            `json:"noContent,omitempty"`
	SourceURL   string          `json:"sourceUrl"`
	Manifest    coleta.Manifest `json:"manifest"`
}

// Proposta represents a transfer proposal submitted in /discricionarias or /parcerias.
type Proposta struct {
	ID                    string `json:"id,omitempty"`
	Module                string `json:"module,omitempty"`
	NumeroProposta        string `json:"numeroProposta,omitempty"`
	NumeroInstrumento     string `json:"numeroInstrumento,omitempty"`
	Modalidade            string `json:"modalidade,omitempty"`
	Situacao              string `json:"situacao,omitempty"`
	Objeto                string `json:"objeto,omitempty"`
	CNPJProponente        string `json:"cnpjProponente,omitempty"`
	NomeProponente        string `json:"nomeProponente,omitempty"`
	CodigoIBGE            string `json:"codigoIbge,omitempty"`
	Municipio             string `json:"municipio,omitempty"`
	UF                    string `json:"uf,omitempty"`
	CodigoOrgaoConcedente string `json:"codigoOrgaoConcedente,omitempty"`
	NomeOrgaoConcedente   string `json:"nomeOrgaoConcedente,omitempty"`
	Ano                   int    `json:"ano,omitempty"`
	DataProposta          string `json:"dataProposta,omitempty"`
	ValorGlobal           Money  `json:"valorGlobal"`
	ValorRepasse          Money  `json:"valorRepasse"`
	ValorContrapartida    Money  `json:"valorContrapartida"`
	SourceURL             string `json:"sourceUrl,omitempty"`
	SourceRecord          string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes proposal fields and exact centavo monetary values.
func (p *Proposta) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	p.ID = f.str("id_proposta", "id")
	p.NumeroProposta = f.str("nr_proposta", "numero_proposta", "id_proposta", "numeroProposta")
	p.NumeroInstrumento = f.str("nr_convenio", "nr_instrumento", "numero_instrumento", "numeroInstrumento")
	p.Modalidade = f.str("modalidade", "ds_modalidade")
	p.Situacao = f.str("sit_proposta", "situacao", "ds_situacao")
	p.Objeto = f.str("objeto_proposta", "objeto", "ds_objeto")
	p.CNPJProponente = f.cnpj("cnpj_proponente", "identif_proponente", "cnpj", "cnpjProponente")
	p.NomeProponente = f.str("nm_proponente", "nome_proponente", "nomeProponente")
	p.CodigoIBGE = f.str("codigo_ibge", "cod_municipio_ibge", "codigo_municipio_ibge", "codigoIbge")
	p.Municipio = f.str("municipio", "nm_municipio", "municipio_proponente")
	p.UF = strings.ToUpper(f.str("uf", "sg_uf", "uf_proponente"))
	p.CodigoOrgaoConcedente = f.str("cod_orgao_concedente", "codigo_orgao_concedente", "cod_orgao_sup", "codigoOrgaoConcedente")
	p.NomeOrgaoConcedente = f.str("nome_orgao_concedente", "nm_orgao_concedente", "desc_orgao_sup", "nomeOrgaoConcedente")
	p.DataProposta = f.str("dia_proposta", "data_proposta", "dt_proposta", "dataProposta")

	if p.Ano, err = f.intVal("ano_proposta", "ano"); err != nil {
		return fmt.Errorf("transferegov: proposta ano: %w", err)
	}
	if p.ValorGlobal, err = f.money("vl_global_prop", "valor_global", "vl_global", "valorGlobal"); err != nil {
		return fmt.Errorf("transferegov: proposta valorGlobal: %w", err)
	}
	if p.ValorRepasse, err = f.money("vl_repasse_prop", "valor_repasse", "vl_repasse", "valorRepasse"); err != nil {
		return fmt.Errorf("transferegov: proposta valorRepasse: %w", err)
	}
	if p.ValorContrapartida, err = f.money("vl_contrapartida_prop", "valor_contrapartida", "vl_contrapartida", "valorContrapartida"); err != nil {
		return fmt.Errorf("transferegov: proposta valorContrapartida: %w", err)
	}
	return nil
}

// PropostasParams configures query filters for Propostas.
type PropostasParams struct {
	CNPJ            string
	CodigoIBGE      string
	UF              string
	Ano             int
	NumeroProposta  string
	CodigoOrgao     string
	Situacao        string
	DataInicial     string
	DataFinal       string
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	StrictCoverage  bool
	CacheDays       int
	ExtraFilters    map[string]string
}

// PropostasResult holds paginated proposals and explicit coverage.
type PropostasResult struct {
	Propostas []Proposta `json:"propostas"`
	Coverage
}

// ProgramaEspecial represents a Transferências Especiais program from /especiais/programas-especiais.
type ProgramaEspecial struct {
	ID                   string `json:"id,omitempty"`
	CodigoPrograma       string `json:"codigoPrograma,omitempty"`
	NomePrograma         string `json:"nomePrograma,omitempty"`
	AnoPrograma          int    `json:"anoPrograma,omitempty"`
	CodigoOrgaoSuperior  string `json:"codigoOrgaoSuperior,omitempty"`
	NomeOrgaoSuperior    string `json:"nomeOrgaoSuperior,omitempty"`
	Situacao             string `json:"situacao,omitempty"`
	Modalidade           string `json:"modalidade,omitempty"`
	ValorDisponibilizado Money  `json:"valorDisponibilizado"`
	SourceURL            string `json:"sourceUrl,omitempty"`
	SourceRecord         string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes program fields and exact centavo values.
func (p *ProgramaEspecial) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	p.ID = f.str("id_programa", "id")
	p.CodigoPrograma = f.str("cod_programa", "codigo_programa", "codigoPrograma")
	p.NomePrograma = f.str("nome_programa", "nm_programa", "nomePrograma")
	p.CodigoOrgaoSuperior = f.str("cod_orgao_sup_programa", "codigo_orgao_superior", "cod_orgao", "codigoOrgaoSuperior")
	p.NomeOrgaoSuperior = f.str("nome_orgao_sup_programa", "nome_orgao_superior", "nome_orgao", "nomeOrgaoSuperior")
	p.Situacao = f.str("situacao_programa", "situacao", "ds_situacao")
	p.Modalidade = f.str("modalidade_programa", "modalidade")

	if p.AnoPrograma, err = f.intVal("ano_programa", "ano", "anoPrograma"); err != nil {
		return fmt.Errorf("transferegov: programa ano: %w", err)
	}
	if p.ValorDisponibilizado, err = f.money("vl_disponibilizado", "valor_disponibilizado", "valorDisponibilizado"); err != nil {
		return fmt.Errorf("transferegov: programa valorDisponibilizado: %w", err)
	}
	return nil
}

// ProgramasEspeciaisParams configures filters for ProgramasEspeciais.
type ProgramasEspeciaisParams struct {
	Ano             int
	CodigoPrograma  string
	CodigoOrgao     string
	Situacao        string
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	StrictCoverage  bool
	CacheDays       int
	ExtraFilters    map[string]string
}

// ProgramasEspeciaisResult holds paginated special transfer programs and coverage.
type ProgramasEspeciaisResult struct {
	Programas []ProgramaEspecial `json:"programas"`
	Coverage
}

// PlanoAcao represents an action plan (Plano de Ação) in /especiais or /fundoafundo.
type PlanoAcao struct {
	ID                    string `json:"id,omitempty"`
	Module                string `json:"module,omitempty"`
	CodigoPlanoAcao       string `json:"codigoPlanoAcao,omitempty"`
	IDPrograma            string `json:"idPrograma,omitempty"`
	CodigoPrograma        string `json:"codigoPrograma,omitempty"`
	NomePrograma          string `json:"nomePrograma,omitempty"`
	Situacao              string `json:"situacao,omitempty"`
	CNPJBeneficiario      string `json:"cnpjBeneficiario,omitempty"`
	NomeBeneficiario      string `json:"nomeBeneficiario,omitempty"`
	CodigoIBGE            string `json:"codigoIbge,omitempty"`
	Municipio             string `json:"municipio,omitempty"`
	UF                    string `json:"uf,omitempty"`
	CodigoOrgaoConcedente string `json:"codigoOrgaoConcedente,omitempty"`
	NomeOrgaoConcedente   string `json:"nomeOrgaoConcedente,omitempty"`
	Ano                   int    `json:"ano,omitempty"`
	NumeroEmenda          string `json:"numeroEmenda,omitempty"`
	CodigoParlamentar     string `json:"codigoParlamentar,omitempty"`
	NomeParlamentar       string `json:"nomeParlamentar,omitempty"`
	DataCiente            string `json:"dataCiente,omitempty"`
	ValorCusteio          Money  `json:"valorCusteio"`
	ValorInvestimento     Money  `json:"valorInvestimento"`
	ValorTotal            Money  `json:"valorTotal"`
	ValorEmpenhado        Money  `json:"valorEmpenhado"`
	ValorLiberado         Money  `json:"valorLiberado"`
	SourceURL             string `json:"sourceUrl,omitempty"`
	SourceRecord          string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes action plan fields and exact centavo amounts.
func (p *PlanoAcao) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	p.ID = f.str("id_plano_acao", "id")
	p.CodigoPlanoAcao = f.str("codigo_plano_acao", "cod_plano_acao", "id_plano_acao", "codigoPlanoAcao")
	p.IDPrograma = f.str("id_programa", "idPrograma")
	p.CodigoPrograma = f.str("cod_programa", "codigo_programa", "codigoPrograma")
	p.NomePrograma = f.str("nome_programa", "nm_programa", "nomePrograma")
	p.Situacao = f.str("situacao_plano_acao", "situacao", "ds_situacao")
	p.CNPJBeneficiario = f.cnpj("cnpj_beneficiario", "cnpj_ente", "cnpj_beneficiario_plano_acao", "cnpj", "cnpjBeneficiario")
	p.NomeBeneficiario = f.str("nome_beneficiario", "nm_beneficiario", "nome_ente", "nomeBeneficiario")
	p.CodigoIBGE = f.str("codigo_ibge", "codigo_municipio_ibge", "cod_municipio_ibge", "codigo_ibge_beneficiario", "codigoIbge")
	p.Municipio = f.str("municipio", "nome_municipio", "nm_municipio", "municipio_beneficiario")
	p.UF = strings.ToUpper(f.str("uf", "sg_uf", "uf_beneficiario"))
	p.CodigoOrgaoConcedente = f.str("codigo_orgao_concedente", "cod_orgao_concedente", "codigo_orgao", "codigoOrgaoConcedente")
	p.NomeOrgaoConcedente = f.str("nome_orgao_concedente", "nm_orgao_concedente", "nome_orgao", "nomeOrgaoConcedente")
	p.NumeroEmenda = f.str("numero_emenda", "nr_emenda", "numero_emenda_parlamentar", "numeroEmenda")
	p.CodigoParlamentar = f.str("codigo_parlamentar", "cod_parlamentar", "codigoParlamentar")
	p.NomeParlamentar = f.str("nome_parlamentar", "nm_parlamentar", "nome_autor_emenda", "nomeParlamentar")
	p.DataCiente = f.str("data_ciente", "dt_ciente", "data_ciencia", "dataCiente")

	if p.Ano, err = f.intVal("ano_emenda_parlamentar", "ano_plano_acao", "ano_emenda", "ano"); err != nil {
		return fmt.Errorf("transferegov: plano_acao ano: %w", err)
	}
	if p.ValorCusteio, err = f.money("valor_custeio_plano_acao", "vl_custeio_plano_acao", "vl_custeio", "valor_custeio", "valorCusteio"); err != nil {
		return fmt.Errorf("transferegov: plano_acao valorCusteio: %w", err)
	}
	if p.ValorInvestimento, err = f.money("valor_investimento_plano_acao", "vl_investimento_plano_acao", "vl_investimento", "valor_investimento", "valorInvestimento"); err != nil {
		return fmt.Errorf("transferegov: plano_acao valorInvestimento: %w", err)
	}
	if p.ValorTotal, err = f.money("valor_total_plano_acao", "vl_total_plano_acao", "valor_total", "vl_total", "valorTotal"); err != nil {
		return fmt.Errorf("transferegov: plano_acao valorTotal: %w", err)
	}
	if !p.ValorTotal.Valid && (p.ValorCusteio.Valid || p.ValorInvestimento.Valid) {
		p.ValorTotal = addValidMoney(p.ValorCusteio, p.ValorInvestimento)
	}
	if p.ValorEmpenhado, err = f.money("valor_empenhado", "vl_empenhado", "valorEmpenhado"); err != nil {
		return fmt.Errorf("transferegov: plano_acao valorEmpenhado: %w", err)
	}
	if p.ValorLiberado, err = f.money("valor_liberado", "vl_liberado", "valor_pago", "vl_pago", "valorLiberado"); err != nil {
		return fmt.Errorf("transferegov: plano_acao valorLiberado: %w", err)
	}
	return nil
}

// PlanosAcaoParams configures filters and pagination for PlanosAcaoEspeciais and PlanosAcaoFundoAFundo.
type PlanosAcaoParams struct {
	CNPJ            string
	CodigoIBGE      string
	UF              string
	Ano             int
	IDPrograma      string
	CodigoPlanoAcao string
	NumeroEmenda    string
	NomeParlamentar string
	Situacao        string
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	StrictCoverage  bool
	CacheDays       int
	ExtraFilters    map[string]string
}

// PlanosAcaoResult holds paginated action plans and explicit coverage.
type PlanosAcaoResult struct {
	PlanosAcao []PlanoAcao `json:"planosAcao"`
	Coverage
}

// PlanoAcaoResult holds a single action plan lookup and its manifest.
type PlanoAcaoResult struct {
	PlanoAcao *PlanoAcao      `json:"planoAcao,omitempty"`
	NoContent bool            `json:"noContent,omitempty"`
	SourceURL string          `json:"sourceUrl"`
	Manifest  coleta.Manifest `json:"manifest"`
}

// EmendaEspecial represents a parliamentary special transfer amendment (Emenda Pix)
// from /especiais/emendas-especiais.
type EmendaEspecial struct {
	ID                 string `json:"id,omitempty"`
	NumeroEmenda       string `json:"numeroEmenda,omitempty"`
	AnoEmenda          int    `json:"anoEmenda,omitempty"`
	CodigoParlamentar  string `json:"codigoParlamentar,omitempty"`
	NomeParlamentar    string `json:"nomeParlamentar,omitempty"`
	PartidoParlamentar string `json:"partidoParlamentar,omitempty"`
	UFParlamentar      string `json:"ufParlamentar,omitempty"`
	TipoEmenda         string `json:"tipoEmenda,omitempty"`
	IDPlanoAcao        string `json:"idPlanoAcao,omitempty"`
	CodigoPlanoAcao    string `json:"codigoPlanoAcao,omitempty"`
	CNPJBeneficiario   string `json:"cnpjBeneficiario,omitempty"`
	NomeBeneficiario   string `json:"nomeBeneficiario,omitempty"`
	CodigoIBGE         string `json:"codigoIbge,omitempty"`
	Municipio          string `json:"municipio,omitempty"`
	UF                 string `json:"uf,omitempty"`
	Situacao           string `json:"situacao,omitempty"`
	ValorIndicado      Money  `json:"valorIndicado"`
	ValorCusteio       Money  `json:"valorCusteio"`
	ValorInvestimento  Money  `json:"valorInvestimento"`
	ValorEmpenhado     Money  `json:"valorEmpenhado"`
	ValorPago          Money  `json:"valorPago"`
	SourceURL          string `json:"sourceUrl,omitempty"`
	SourceRecord       string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes special amendment fields and exact centavo amounts.
func (e *EmendaEspecial) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	e.ID = f.str("id_emenda", "id_emenda_especial", "id")
	e.NumeroEmenda = f.str("numero_emenda", "nr_emenda", "numero_emenda_parlamentar", "numeroEmenda")
	e.CodigoParlamentar = f.str("codigo_parlamentar", "cod_parlamentar", "codigoParlamentar")
	e.NomeParlamentar = f.str("nome_parlamentar", "nm_parlamentar", "nome_autor", "nomeParlamentar")
	e.PartidoParlamentar = f.str("partido_parlamentar", "sg_partido", "partido", "partidoParlamentar")
	e.UFParlamentar = strings.ToUpper(f.str("uf_parlamentar", "sg_uf_parlamentar", "ufParlamentar"))
	e.TipoEmenda = f.str("tipo_emenda", "ds_tipo_emenda", "tipoEmenda")
	e.IDPlanoAcao = f.str("id_plano_acao", "idPlanoAcao")
	e.CodigoPlanoAcao = f.str("codigo_plano_acao", "cod_plano_acao", "codigoPlanoAcao")
	e.CNPJBeneficiario = f.cnpj("cnpj_beneficiario", "cnpj_ente", "cnpj", "cnpjBeneficiario")
	e.NomeBeneficiario = f.str("nome_beneficiario", "nm_beneficiario", "nome_ente", "nomeBeneficiario")
	e.CodigoIBGE = f.str("codigo_ibge", "codigo_municipio_ibge", "cod_municipio_ibge", "codigoIbge")
	e.Municipio = f.str("municipio", "nome_municipio", "nm_municipio")
	e.UF = strings.ToUpper(f.str("uf", "sg_uf", "uf_beneficiario"))
	e.Situacao = f.str("situacao", "ds_situacao")

	if e.AnoEmenda, err = f.intVal("ano_emenda", "ano_emenda_parlamentar", "ano", "anoEmenda"); err != nil {
		return fmt.Errorf("transferegov: emenda anoEmenda: %w", err)
	}
	if e.ValorIndicado, err = f.money("valor_indicado", "vl_indicado", "valor_emenda", "vl_emenda", "valorIndicado"); err != nil {
		return fmt.Errorf("transferegov: emenda valorIndicado: %w", err)
	}
	if e.ValorCusteio, err = f.money("valor_custeio", "vl_custeio", "valorCusteio"); err != nil {
		return fmt.Errorf("transferegov: emenda valorCusteio: %w", err)
	}
	if e.ValorInvestimento, err = f.money("valor_investimento", "vl_investimento", "valorInvestimento"); err != nil {
		return fmt.Errorf("transferegov: emenda valorInvestimento: %w", err)
	}
	if e.ValorEmpenhado, err = f.money("valor_empenhado", "vl_empenhado", "valorEmpenhado"); err != nil {
		return fmt.Errorf("transferegov: emenda valorEmpenhado: %w", err)
	}
	if e.ValorPago, err = f.money("valor_pago", "vl_pago", "valor_repassado", "valorPago"); err != nil {
		return fmt.Errorf("transferegov: emenda valorPago: %w", err)
	}
	if !e.ValorIndicado.Valid && (e.ValorCusteio.Valid || e.ValorInvestimento.Valid) {
		e.ValorIndicado = addValidMoney(e.ValorCusteio, e.ValorInvestimento)
	}
	return nil
}

// EmendasEspeciaisParams configures filters and pagination for EmendasEspeciais.
type EmendasEspeciaisParams struct {
	CNPJ              string
	CodigoIBGE        string
	UF                string
	AnoEmenda         int
	NumeroEmenda      string
	CodigoParlamentar string
	NomeParlamentar   string
	IDPlanoAcao       string
	Situacao          string
	Pagina            int
	TamanhoPagina     int
	MaxPages          int
	MaxResults        int
	AllowUnfiltered   bool
	StrictCoverage    bool
	CacheDays         int
	ExtraFilters      map[string]string
}

// EmendasEspeciaisResult holds paginated Emendas Especiais (PIX) and coverage.
type EmendasEspeciaisResult struct {
	Emendas []EmendaEspecial `json:"emendas"`
	Coverage
}

// Empenho represents a budgetary commitment (nota de empenho) from /especiais or /discricionarias.
type Empenho struct {
	ID                string `json:"id,omitempty"`
	Module            string `json:"module,omitempty"`
	NumeroEmpenho     string `json:"numeroEmpenho,omitempty"`
	AnoEmpenho        int    `json:"anoEmpenho,omitempty"`
	IDPlanoAcao       string `json:"idPlanoAcao,omitempty"`
	NumeroInstrumento string `json:"numeroInstrumento,omitempty"`
	UnidadeGestora    string `json:"unidadeGestora,omitempty"`
	CodigoOrgao       string `json:"codigoOrgao,omitempty"`
	NomeOrgao         string `json:"nomeOrgao,omitempty"`
	CNPJFavorecido    string `json:"cnpjFavorecido,omitempty"`
	NomeFavorecido    string `json:"nomeFavorecido,omitempty"`
	DataEmissao       string `json:"dataEmissao,omitempty"`
	Situacao          string `json:"situacao,omitempty"`
	Especie           string `json:"especie,omitempty"`
	ValorEmpenhado    Money  `json:"valorEmpenhado"`
	ValorLiquidado    Money  `json:"valorLiquidado"`
	ValorPago         Money  `json:"valorPago"`
	SourceURL         string `json:"sourceUrl,omitempty"`
	SourceRecord      string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes commitment fields and exact centavo amounts.
func (e *Empenho) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	e.ID = f.str("id_empenho", "id")
	e.NumeroEmpenho = f.str("numero_empenho", "nr_empenho", "num_empenho", "numeroEmpenho")
	e.IDPlanoAcao = f.str("id_plano_acao", "idPlanoAcao")
	e.NumeroInstrumento = f.str("nr_convenio", "nr_instrumento", "numero_instrumento", "numeroInstrumento")
	e.UnidadeGestora = f.str("ug_emitente", "unidade_gestora", "cod_ug", "unidadeGestora")
	e.CodigoOrgao = f.str("codigo_orgao", "cod_orgao", "codigoOrgao")
	e.NomeOrgao = f.str("nome_orgao", "nm_orgao", "nomeOrgao")
	e.CNPJFavorecido = f.cnpj("cnpj_favorecido", "cnpj_beneficiario", "cnpj", "cnpjFavorecido")
	e.NomeFavorecido = f.str("nome_favorecido", "nm_favorecido", "nome_beneficiario", "nomeFavorecido")
	e.DataEmissao = f.str("data_emissao", "dt_emissao", "data_empenho", "dataEmissao")
	e.Situacao = f.str("situacao", "situacao_empenho", "ds_situacao")
	e.Especie = f.str("especie", "especie_empenho", "ds_especie")

	if e.AnoEmpenho, err = f.intVal("ano_empenho", "ano", "anoEmpenho"); err != nil {
		return fmt.Errorf("transferegov: empenho anoEmpenho: %w", err)
	}
	if e.ValorEmpenhado, err = f.money("valor_empenhado", "vl_empenhado", "valor_empenho", "vl_empenho", "valorEmpenhado"); err != nil {
		return fmt.Errorf("transferegov: empenho valorEmpenhado: %w", err)
	}
	if e.ValorLiquidado, err = f.money("valor_liquidado", "vl_liquidado", "valorLiquidado"); err != nil {
		return fmt.Errorf("transferegov: empenho valorLiquidado: %w", err)
	}
	if e.ValorPago, err = f.money("valor_pago", "vl_pago", "valorPago"); err != nil {
		return fmt.Errorf("transferegov: empenho valorPago: %w", err)
	}
	return nil
}

// EmpenhosParams configures filters and pagination for Empenhos endpoints.
type EmpenhosParams struct {
	IDPlanoAcao       string
	NumeroInstrumento string
	NumeroEmpenho     string
	CNPJFavorecido    string
	UnidadeGestora    string
	AnoEmpenho        int
	Situacao          string
	DataInicial       string
	DataFinal         string
	Pagina            int
	TamanhoPagina     int
	MaxPages          int
	MaxResults        int
	AllowUnfiltered   bool
	StrictCoverage    bool
	CacheDays         int
	ExtraFilters      map[string]string
}

// EmpenhosResult holds paginated commitments and explicit coverage.
type EmpenhosResult struct {
	Empenhos []Empenho `json:"empenhos"`
	Coverage
}

// Repasse represents a financial disbursement or payment order (ordem bancária /
// ordem de pagamento / desembolso) from /especiais or /discricionarias.
type Repasse struct {
	ID                  string `json:"id,omitempty"`
	Module              string `json:"module,omitempty"`
	NumeroOrdemBancaria string `json:"numeroOrdemBancaria,omitempty"`
	NumeroDocumento     string `json:"numeroDocumento,omitempty"`
	IDPlanoAcao         string `json:"idPlanoAcao,omitempty"`
	NumeroInstrumento   string `json:"numeroInstrumento,omitempty"`
	NumeroEmpenho       string `json:"numeroEmpenho,omitempty"`
	UnidadeGestora      string `json:"unidadeGestora,omitempty"`
	CNPJFavorecido      string `json:"cnpjFavorecido,omitempty"`
	NomeFavorecido      string `json:"nomeFavorecido,omitempty"`
	CodigoBanco         string `json:"codigoBanco,omitempty"`
	NumeroAgencia       string `json:"numeroAgencia,omitempty"`
	NumeroConta         string `json:"numeroConta,omitempty"`
	DataEmissao         string `json:"dataEmissao,omitempty"`
	DataPagamento       string `json:"dataPagamento,omitempty"`
	Situacao            string `json:"situacao,omitempty"`
	ValorRepasse        Money  `json:"valorRepasse"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes payment order / disbursement fields and exact centavo amount.
func (r *Repasse) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	r.ID = f.str("id_ordem_bancaria", "id_ordem_pagamento", "id_desembolso", "id")
	r.NumeroOrdemBancaria = f.str("numero_ordem_bancaria", "nr_ordem_bancaria", "numero_ob", "numeroOrdemBancaria")
	r.NumeroDocumento = f.str("numero_documento", "nr_documento", "numero_op", "numero_ordem_pagamento", "numeroDocumento")
	r.IDPlanoAcao = f.str("id_plano_acao", "idPlanoAcao")
	r.NumeroInstrumento = f.str("nr_convenio", "nr_instrumento", "numero_instrumento", "numeroInstrumento")
	r.NumeroEmpenho = f.str("numero_empenho", "nr_empenho", "numeroEmpenho")
	r.UnidadeGestora = f.str("ug_emitente", "unidade_gestora", "cod_ug", "unidadeGestora")
	r.CNPJFavorecido = f.cnpj("cnpj_favorecido", "cnpj_beneficiario", "cnpj", "cnpjFavorecido")
	r.NomeFavorecido = f.str("nome_favorecido", "nm_favorecido", "nome_beneficiario", "nomeFavorecido")
	r.CodigoBanco = f.str("codigo_banco", "banco", "cod_banco", "codigoBanco")
	r.NumeroAgencia = f.str("numero_agencia", "agencia", "nr_agencia", "numeroAgencia")
	r.NumeroConta = f.str("numero_conta", "conta", "nr_conta", "numeroConta")
	r.DataEmissao = f.str("data_emissao", "dt_emissao", "dataEmissao")
	r.DataPagamento = f.str("data_pagamento", "dt_pagamento", "data_ordem_bancaria", "dt_desembolso", "dataPagamento")
	r.Situacao = f.str("situacao", "situacao_ordem_pagamento", "ds_situacao")

	if r.ValorRepasse, err = f.money("valor_ordem_bancaria", "valor_ordem_pagamento", "valor_desembolso", "vl_desembolso", "valor_pago", "vl_pago", "valor_repasse", "vl_repasse", "valorRepasse"); err != nil {
		return fmt.Errorf("transferegov: repasse valorRepasse: %w", err)
	}
	return nil
}

// RepassesParams configures filters and pagination for Repasses / Desembolsos endpoints.
type RepassesParams struct {
	IDPlanoAcao       string
	NumeroInstrumento string
	NumeroEmpenho     string
	CNPJFavorecido    string
	Situacao          string
	DataInicial       string
	DataFinal         string
	Pagina            int
	TamanhoPagina     int
	MaxPages          int
	MaxResults        int
	AllowUnfiltered   bool
	StrictCoverage    bool
	CacheDays         int
	ExtraFilters      map[string]string
}

// RepassesResult holds paginated disbursements / payment orders and explicit coverage.
type RepassesResult struct {
	Repasses []Repasse `json:"repasses"`
	Coverage
}

// TED represents a Termo de Execução Descentralizada from /ted.
type TED struct {
	ID                             string `json:"id,omitempty"`
	NumeroTED                      string `json:"numeroTed,omitempty"`
	Situacao                       string `json:"situacao,omitempty"`
	Objeto                         string `json:"objeto,omitempty"`
	CodigoUnidadeDescentralizadora string `json:"codigoUnidadeDescentralizadora,omitempty"`
	NomeUnidadeDescentralizadora   string `json:"nomeUnidadeDescentralizadora,omitempty"`
	CodigoUnidadeRecebedora        string `json:"codigoUnidadeRecebedora,omitempty"`
	NomeUnidadeRecebedora          string `json:"nomeUnidadeRecebedora,omitempty"`
	Ano                            int    `json:"ano,omitempty"`
	DataAssinatura                 string `json:"dataAssinatura,omitempty"`
	DataInicioVigencia             string `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia                string `json:"dataFimVigencia,omitempty"`
	ValorFirmado                   Money  `json:"valorFirmado"`
	ValorDescentralizado           Money  `json:"valorDescentralizado"`
	SourceURL                      string `json:"sourceUrl,omitempty"`
	SourceRecord                   string `json:"sourceRecord,omitempty"`
}

// UnmarshalJSON decodes TED fields and exact centavo amounts.
func (t *TED) UnmarshalJSON(data []byte) error {
	f, err := decodeRawFields(data)
	if err != nil {
		return err
	}
	t.ID = f.str("id_ted", "id_termo", "id")
	t.NumeroTED = f.str("numero_ted", "nr_ted", "id_ted", "numeroTed")
	t.Situacao = f.str("situacao", "situacao_ted", "ds_situacao")
	t.Objeto = f.str("objeto", "ds_objeto", "objeto_ted")
	t.CodigoUnidadeDescentralizadora = f.str("codigo_unidade_descentralizadora", "ug_descentralizadora", "cod_ug_descentralizadora", "codigoUnidadeDescentralizadora")
	t.NomeUnidadeDescentralizadora = f.str("nome_unidade_descentralizadora", "nm_ug_descentralizadora", "nomeUnidadeDescentralizadora")
	t.CodigoUnidadeRecebedora = f.str("codigo_unidade_recebedora", "ug_recebedora", "cod_ug_recebedora", "codigoUnidadeRecebedora")
	t.NomeUnidadeRecebedora = f.str("nome_unidade_recebedora", "nm_ug_recebedora", "nomeUnidadeRecebedora")
	t.DataAssinatura = f.str("data_assinatura", "dt_assinatura", "dataAssinatura")
	t.DataInicioVigencia = f.str("data_inicio_vigencia", "dt_inicio_vigencia", "dataInicioVigencia")
	t.DataFimVigencia = f.str("data_fim_vigencia", "dt_fim_vigencia", "dataFimVigencia")

	if t.Ano, err = f.intVal("ano", "ano_ted"); err != nil {
		return fmt.Errorf("transferegov: ted ano: %w", err)
	}
	if t.ValorFirmado, err = f.money("valor_firmado", "vl_firmado", "valor_global", "vl_global", "valorFirmado"); err != nil {
		return fmt.Errorf("transferegov: ted valorFirmado: %w", err)
	}
	if t.ValorDescentralizado, err = f.money("valor_descentralizado", "vl_descentralizado", "valor_repassado", "valorDescentralizado"); err != nil {
		return fmt.Errorf("transferegov: ted valorDescentralizado: %w", err)
	}
	return nil
}

// TEDParams configures filters and pagination for TermosExecucaoDescentralizada.
type TEDParams struct {
	NumeroTED                      string
	CodigoUnidadeDescentralizadora string
	CodigoUnidadeRecebedora        string
	Ano                            int
	Situacao                       string
	DataInicial                    string
	DataFinal                      string
	Pagina                         int
	TamanhoPagina                  int
	MaxPages                       int
	MaxResults                     int
	AllowUnfiltered                bool
	StrictCoverage                 bool
	CacheDays                      int
	ExtraFilters                   map[string]string
}

// TEDResult holds paginated TED records and explicit coverage.
type TEDResult struct {
	Termos []TED `json:"termos"`
	Coverage
}
