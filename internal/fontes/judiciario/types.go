package judiciario

import (
	"encoding/json"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

// CodigoNome represents a TPU or system code paired with its human-readable name.
type CodigoNome struct {
	Codigo int    `json:"codigo"`
	Nome   string `json:"nome"`
}

// OrgaoJulgador identifies the judging body and its IBGE municipality code.
type OrgaoJulgador struct {
	Codigo              int    `json:"codigo"`
	Nome                string `json:"nome"`
	CodigoMunicipioIBGE int    `json:"codigoMunicipioIBGE,omitempty"`
}

// OrgaoJulgadorMovimento identifies the judging body attached to a specific movement.
type OrgaoJulgadorMovimento struct {
	CodigoOrgao int    `json:"codigoOrgao"`
	NomeOrgao   string `json:"nomeOrgao"`
}

// ComplementoTabelado represents a structured movement complement from the CNJ TPU.
type ComplementoTabelado struct {
	Codigo    int    `json:"codigo"`
	Valor     int    `json:"valor"`
	Nome      string `json:"nome"`
	Descricao string `json:"descricao"`
}

// Movimento represents a coded judicial movement (TPU) recorded for a process.
type Movimento struct {
	Codigo                int                     `json:"codigo"`
	Nome                  string                  `json:"nome"`
	DataHora              string                  `json:"dataHora"`
	ComplementosTabelados []ComplementoTabelado   `json:"complementosTabelados,omitempty"`
	OrgaoJulgador         *OrgaoJulgadorMovimento `json:"orgaoJulgador,omitempty"`
}

// Processo holds the public process metadata and movements returned by DataJud.
// The public DataJud API does not expose party or lawyer names, so those fields
// are intentionally omitted.
type Processo struct {
	ID                        string            `json:"-"`
	Index                     string            `json:"-"`
	NumeroProcesso            string            `json:"numeroProcesso"`
	Tribunal                  string            `json:"tribunal"`
	Grau                      string            `json:"grau"`
	NivelSigilo               int               `json:"nivelSigilo"`
	DataAjuizamento           string            `json:"dataAjuizamento,omitempty"`
	DataHoraUltimaAtualizacao string            `json:"dataHoraUltimaAtualizacao,omitempty"`
	Timestamp                 string            `json:"@timestamp,omitempty"`
	Classe                    *CodigoNome       `json:"classe,omitempty"`
	Sistema                   *CodigoNome       `json:"sistema,omitempty"`
	Formato                   *CodigoNome       `json:"formato,omitempty"`
	OrgaoJulgador             *OrgaoJulgador    `json:"orgaoJulgador,omitempty"`
	Assuntos                  []CodigoNome      `json:"assuntos,omitempty"`
	Movimentos                []Movimento       `json:"movimentos,omitempty"`
	SourceURL                 string            `json:"-"`
	Sort                      []json.RawMessage `json:"-"`
}

// CNJ parses and normalizes NumeroProcesso as a validated 20-digit CNJ identifier.
func (p Processo) CNJ() (identificadores.CNJ, error) {
	return identificadores.ParseCNJ(p.NumeroProcesso)
}

// SearchParams configures a DataJud _search query against a tribunal index.
type SearchParams struct {
	// Tribunal is the lowercase DataJud index alias (e.g., "tjsp", "trf1", "stj", "tre-sp").
	Tribunal string

	// NumeroProcesso filters by a 20-digit CNJ number (formatted or unformatted).
	NumeroProcesso string

	// ClasseCodigo filters by TPU procedural class code (classe.codigo).
	ClasseCodigo int

	// ClasseNome filters by procedural class name (classe.nome).
	ClasseNome string

	// AssuntoCodigo filters by TPU subject code (assuntos.codigo).
	AssuntoCodigo int

	// AssuntoNome filters by subject name (assuntos.nome).
	AssuntoNome string

	// OrgaoJulgadorCodigo filters by judging body code (orgaoJulgador.codigo).
	OrgaoJulgadorCodigo int

	// Grau filters by instance/degree (e.g., "G1", "G2", "SUP").
	Grau string

	// AjuizamentoDesde and AjuizamentoAte bound dataAjuizamento (YYYY-MM-DD or RFC3339).
	AjuizamentoDesde string
	AjuizamentoAte   string

	// AtualizacaoDesde and AtualizacaoAte bound dataHoraUltimaAtualizacao (YYYY-MM-DD or RFC3339).
	AtualizacaoDesde string
	AtualizacaoAte   string

	// MatchAll allows querying all documents in the tribunal index when no filter is set.
	MatchAll bool

	// Size sets the page size (1..10000). Zero defaults to the client's page size.
	Size int

	// SearchAfter passes the Elasticsearch search_after cursor from a previous page.
	SearchAfter []json.RawMessage

	// MaxPages caps automatic pagination in Search/IterSearch. Zero means no cap.
	MaxPages int

	// RawQuery overrides the generated Elasticsearch "query" object when non-nil.
	RawQuery map[string]any
}

// SearchResult contains decoded processes and provenance manifests from DataJud.
type SearchResult struct {
	Tribunal        string
	SourceURL       string
	Total           int64
	TotalRelation   string
	Processos       []Processo
	NextSearchAfter []json.RawMessage
	Manifest        coleta.Manifest
	Manifests       []coleta.Manifest
}

type esSearchResponse struct {
	Took     int  `json:"took"`
	TimedOut bool `json:"timed_out"`
	Hits     struct {
		Total struct {
			Value    int64  `json:"value"`
			Relation string `json:"relation"`
		} `json:"total"`
		Hits []esHit `json:"hits"`
	} `json:"hits"`
}

type esHit struct {
	Index  string            `json:"_index"`
	ID     string            `json:"_id"`
	Source Processo          `json:"_source"`
	Sort   []json.RawMessage `json:"sort"`
}
