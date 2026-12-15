package siconfi

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// FlexString unmarshals a JSON string, number, or null into a string.
// This protects against ORDS fields whose JSON type varies across endpoints
// or exercises (e.g. numeric codes returned as string or integer).
type FlexString string

// UnmarshalJSON implements json.Unmarshaler.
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
		*f = FlexString(s)
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		return fmt.Errorf("siconfi: invalid scalar value %s", string(trimmed))
	}
	*f = FlexString(string(trimmed))
	return nil
}

// FlexInt64 unmarshals a JSON integer, quoted integer string, or null into int64.
type FlexInt64 int64

// UnmarshalJSON implements json.Unmarshaler.
func (f *FlexInt64) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = 0
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		trimmed = bytes.TrimSpace([]byte(s))
		if len(trimmed) == 0 {
			*f = 0
			return nil
		}
	}
	var num int64
	if err := json.Unmarshal(trimmed, &num); err != nil {
		return fmt.Errorf("siconfi: invalid int64 value %s: %w", string(data), err)
	}
	*f = FlexInt64(num)
	return nil
}

// Ente represents a federation entity (União, state, DF, or municipality) from /entes.
type Ente struct {
	CodIBGE   int64      `json:"cod_ibge"`
	Ente      string     `json:"ente"`
	Capital   FlexString `json:"capital,omitempty"`
	Regiao    string     `json:"regiao,omitempty"`
	UF        string     `json:"uf,omitempty"`
	Esfera    string     `json:"esfera,omitempty"`
	Exercicio int        `json:"exercicio,omitempty"`
	Populacao int64      `json:"populacao,omitempty"`
	CNPJ      string     `json:"cnpj,omitempty"`
	SourceURL string     `json:"sourceUrl,omitempty"`
}

// EntesQuery configures optional pagination and cache settings for Entes (/entes).
type EntesQuery struct {
	Offset    int
	MaxPages  int
	CacheDays int
}

// EntesResult holds all federated entities fetched from /entes along with provenance.
type EntesResult struct {
	Entes     []Ente            `json:"entes"`
	HasMore   bool              `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest `json:"manifests"`
}

// Entrega represents a filing/submission record from /extrato_entregas.
type Entrega struct {
	Exercicio       int    `json:"exercicio"`
	CodIBGE         int64  `json:"cod_ibge"`
	Populacao       int64  `json:"populacao,omitempty"`
	Instituicao     string `json:"instituicao"`
	Entregavel      string `json:"entregavel"`
	Periodo         int    `json:"periodo,omitempty"`
	Periodicidade   string `json:"periodicidade,omitempty"`
	StatusRelatorio string `json:"status_relatorio,omitempty"`
	DataStatus      string `json:"data_status,omitempty"`
	FormaEnvio      string `json:"forma_envio,omitempty"`
	TipoRelatorio   string `json:"tipo_relatorio,omitempty"`
	SourceURL       string `json:"sourceUrl,omitempty"`
}

// ExtratoEntregasQuery configures parameters for /extrato_entregas.
type ExtratoEntregasQuery struct {
	IDEnte        string
	AnoReferencia int
	Offset        int
	MaxPages      int
	CacheDays     int
}

// ExtratoEntregasResult holds filing records from /extrato_entregas along with provenance.
type ExtratoEntregasResult struct {
	Entregas  []Entrega         `json:"entregas"`
	HasMore   bool              `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest `json:"manifests"`
}

// DemonstrativoItem represents an accounting line returned by /rreo, /rgf, or /dca.
type DemonstrativoItem struct {
	Exercicio     int    `json:"exercicio"`
	Demonstrativo string `json:"demonstrativo,omitempty"`
	Periodo       int    `json:"periodo,omitempty"`
	Periodicidade string `json:"periodicidade,omitempty"`
	Instituicao   string `json:"instituicao"`
	CodIBGE       int64  `json:"cod_ibge"`
	UF            string `json:"uf,omitempty"`
	Populacao     int64  `json:"populacao,omitempty"`
	Anexo         string `json:"anexo,omitempty"`
	Esfera        string `json:"esfera,omitempty"`
	Poder         string `json:"poder,omitempty"`
	Rotulo        string `json:"rotulo,omitempty"`
	Coluna        string `json:"coluna,omitempty"`
	CodConta      string `json:"cod_conta"`
	Conta         string `json:"conta"`
	Valor         Valor  `json:"valor"`
	SourceURL     string `json:"sourceUrl,omitempty"`
}

// RREOQuery configures parameters for /rreo.
type RREOQuery struct {
	AnoExercicio      int
	Periodo           int
	TipoDemonstrativo string
	Anexo             string
	Esfera            string
	IDEnte            string
	Offset            int
	MaxPages          int
	CacheDays         int
}

// RREOResult holds RREO rows from /rreo along with provenance.
type RREOResult struct {
	Items     []DemonstrativoItem `json:"items"`
	HasMore   bool                `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest   `json:"manifests"`
}

// RGFQuery configures parameters for /rgf.
type RGFQuery struct {
	AnoExercicio      int
	Periodicidade     string
	Periodo           int
	TipoDemonstrativo string
	Anexo             string
	Esfera            string
	Poder             string
	IDEnte            string
	Offset            int
	MaxPages          int
	CacheDays         int
}

// RGFResult holds RGF rows from /rgf along with provenance.
type RGFResult struct {
	Items     []DemonstrativoItem `json:"items"`
	HasMore   bool                `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest   `json:"manifests"`
}

// DCAQuery configures parameters for /dca.
type DCAQuery struct {
	AnoExercicio int
	Anexo        string
	IDEnte       string
	Offset       int
	MaxPages     int
	CacheDays    int
}

// DCAResult holds DCA rows from /dca along with provenance.
type DCAResult struct {
	Items     []DemonstrativoItem `json:"items"`
	HasMore   bool                `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest   `json:"manifests"`
}

// MSCNatureza identifies which MSC endpoint to query.
type MSCNatureza string

const (
	// MSCPatrimonial queries /msc_patrimonial (account classes 1..4).
	MSCPatrimonial MSCNatureza = "patrimonial"
	// MSCOrcamentaria queries /msc_orcamentaria (account classes 5..6).
	MSCOrcamentaria MSCNatureza = "orcamentaria"
	// MSCControle queries /msc_controle (account classes 7..8).
	MSCControle MSCNatureza = "controle"
)

// MSCItem represents a Matriz de Saldos Contábeis row returned by
// /msc_patrimonial, /msc_orcamentaria, or /msc_controle.
type MSCItem struct {
	TipoMatriz           string     `json:"tipo_matriz,omitempty"`
	CodIBGE              int64      `json:"cod_ibge"`
	ClasseConta          int        `json:"classe_conta"`
	ContaContabil        string     `json:"conta_contabil"`
	PoderOrgao           FlexString `json:"poder_orgao,omitempty"`
	FinanceiroPermanente FlexString `json:"financeiro_permanente,omitempty"`
	AnoFonteRecursos     FlexString `json:"ano_fonte_recursos,omitempty"`
	FonteRecursos        FlexString `json:"fonte_recursos,omitempty"`
	EducacaoSaude        FlexString `json:"educacao_saude,omitempty"`
	Funcao               FlexString `json:"funcao,omitempty"`
	Subfuncao            FlexString `json:"subfuncao,omitempty"`
	NaturezaDespesa      FlexString `json:"natureza_despesa,omitempty"`
	NaturezaReceita      FlexString `json:"natureza_receita,omitempty"`
	AnoInscricao         FlexString `json:"ano_inscricao,omitempty"`
	TipoValor            string     `json:"tipo_valor"`
	Valor                Valor      `json:"valor"`
	NaturezaConta        string     `json:"natureza_conta,omitempty"`
	MesReferencia        int        `json:"mes_referencia"`
	Exercicio            int        `json:"exercicio"`
	DividaConsolidada    FlexString `json:"divida_consolidada,omitempty"`
	EntradaMSC           FlexString `json:"entrada_msc,omitempty"`
	SourceURL            string     `json:"sourceUrl,omitempty"`
}

// MSCQuery configures parameters for /msc_patrimonial, /msc_orcamentaria, and /msc_controle.
type MSCQuery struct {
	Natureza      MSCNatureza
	IDEnte        string
	AnoReferencia int
	MesReferencia int
	TipoMatriz    string
	ClasseConta   int
	IDTV          string
	Offset        int
	MaxPages      int
	CacheDays     int
}

// MSCResult holds MSC rows along with provenance.
type MSCResult struct {
	Natureza  MSCNatureza       `json:"natureza"`
	Items     []MSCItem         `json:"items"`
	HasMore   bool              `json:"hasMore,omitempty"`
	Manifests []coleta.Manifest `json:"manifests"`
}
