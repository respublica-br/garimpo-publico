package transparenciamunicipal

import (
	"net/url"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Parlamentar represents a councilor or state deputy returned by SAPL
// /api/parlamentares/parlamentar/.
type Parlamentar struct {
	ID              int64  `json:"id"`
	NomeCompleto    string `json:"nome_completo"`
	NomeParlamentar string `json:"nome_parlamentar"`
	Sexo            string `json:"sexo,omitempty"`
	DataNascimento  string `json:"data_nascimento,omitempty"`
	Ativo           bool   `json:"ativo"`
	Biografia       string `json:"biografia,omitempty"`
	Fotografia      string `json:"fotografia,omitempty"`
	Email           string `json:"email,omitempty"`
	Telefone        string `json:"telefone,omitempty"`
	NumeroGabinete  string `json:"numero_gabinete,omitempty"`
	Municipio       string `json:"municipio,omitempty"`
	UF              string `json:"uf,omitempty"`
	CodigoIBGE      string `json:"codigo_ibge,omitempty"`
	SourceURL       string `json:"source_url,omitempty"`
}

// MateriaLegislativa represents a legislative bill or proposition returned by SAPL
// /api/materia/materialegislativa/.
type MateriaLegislativa struct {
	ID               int64   `json:"id"`
	Tipo             int64   `json:"tipo"`
	Numero           int     `json:"numero"`
	Ano              int     `json:"ano"`
	NumeroProtocolo  *int    `json:"numero_protocolo,omitempty"`
	DataApresentacao string  `json:"data_apresentacao,omitempty"`
	DataPublicacao   string  `json:"data_publicacao,omitempty"`
	Ementa           string  `json:"ementa,omitempty"`
	TextoOriginal    string  `json:"texto_original,omitempty"`
	EmTramitacao     bool    `json:"em_tramitacao"`
	RegimeTramitacao *int64  `json:"regime_tramitacao,omitempty"`
	Apelido          string  `json:"apelido,omitempty"`
	Indexacao        string  `json:"indexacao,omitempty"`
	Observacao       string  `json:"observacao,omitempty"`
	Autores          []int64 `json:"autores,omitempty"`
	CodigoIBGE       string  `json:"codigo_ibge,omitempty"`
	SourceURL        string  `json:"source_url,omitempty"`
}

// SessaoPlenaria represents a plenary session returned by SAPL
// /api/sessao/sessaoplenaria/.
type SessaoPlenaria struct {
	ID                int64  `json:"id"`
	Legislatura       int64  `json:"legislatura"`
	SessaoLegislativa int64  `json:"sessao_legislativa"`
	Tipo              int64  `json:"tipo"`
	Numero            int    `json:"numero"`
	DataInicio        string `json:"data_inicio,omitempty"`
	DataFim           string `json:"data_fim,omitempty"`
	HoraInicio        string `json:"hora_inicio,omitempty"`
	HoraFim           string `json:"hora_fim,omitempty"`
	Iniciada          bool   `json:"iniciada"`
	Finalizada        bool   `json:"finalizada"`
	Pauta             string `json:"pauta,omitempty"`
	Ata               string `json:"ata,omitempty"`
	URLAudio          string `json:"url_audio,omitempty"`
	URLVideo          string `json:"url_video,omitempty"`
	TemaSolene        string `json:"tema_solene,omitempty"`
	CodigoIBGE        string `json:"codigo_ibge,omitempty"`
	SourceURL         string `json:"source_url,omitempty"`
}

// SAPLPaginationParams configures common DRF pagination, caching, and custom filters
// across SAPL list endpoints.
type SAPLPaginationParams struct {
	Page      int
	PageSize  int
	MaxPages  int
	Ordering  string
	CacheDays int
	Extra     url.Values
}

// ParlamentaresParams configures filters for /api/parlamentares/parlamentar/.
type ParlamentaresParams struct {
	SAPLPaginationParams
	Ativo           *bool
	NomeParlamentar string
	NomeCompleto    string
}

// MateriasParams configures filters for /api/materia/materialegislativa/.
type MateriasParams struct {
	SAPLPaginationParams
	Tipo                   int64
	Numero                 int
	Ano                    int
	EmTramitacao           *bool
	DataApresentacaoInicio string
	DataApresentacaoFim    string
}

// SessoesParams configures filters for /api/sessao/sessaoplenaria/.
type SessoesParams struct {
	SAPLPaginationParams
	Legislatura int64
	Tipo        int64
	Numero      int
	DataInicio  string
	DataFim     string
	Iniciada    *bool
	Finalizada  *bool
}

// SAPLPage represents a single Django REST Framework page returned by a SAPL endpoint.
type SAPLPage[T any] struct {
	Count      int             `json:"count"`
	Next       string          `json:"next,omitempty"`
	Previous   string          `json:"previous,omitempty"`
	Results    []T             `json:"results"`
	CodigoIBGE string          `json:"codigo_ibge,omitempty"`
	SourceURL  string          `json:"source_url"`
	Manifest   coleta.Manifest `json:"manifest"`
}

// SAPLResult aggregates one or more DRF pages retrieved from a SAPL endpoint.
type SAPLResult[T any] struct {
	Count      int               `json:"count"`
	Results    []T               `json:"results"`
	HasMore    bool              `json:"has_more"`
	NextURL    string            `json:"next_url,omitempty"`
	CodigoIBGE string            `json:"codigo_ibge,omitempty"`
	SourceURLs []string          `json:"source_urls"`
	Manifests  []coleta.Manifest `json:"manifests"`
}

type drfPaginationLinks struct {
	Next     string `json:"next"`
	Previous string `json:"previous"`
}

type drfPaginationMeta struct {
	Links        drfPaginationLinks `json:"links"`
	TotalEntries int                `json:"total_entries"`
	Page         int                `json:"page"`
	TotalPages   int                `json:"total_pages"`
}

type drfPageResponse[T any] struct {
	Count      int                `json:"count"`
	Next       string             `json:"next"`
	Previous   string             `json:"previous"`
	Results    []T                `json:"results"`
	Pagination *drfPaginationMeta `json:"pagination,omitempty"`
}

func (r drfPageResponse[T]) nextLink() string {
	if r.Next != "" {
		return r.Next
	}
	if r.Pagination != nil {
		return r.Pagination.Links.Next
	}
	return ""
}

func (r drfPageResponse[T]) previousLink() string {
	if r.Previous != "" {
		return r.Previous
	}
	if r.Pagination != nil {
		return r.Pagination.Links.Previous
	}
	return ""
}

func (r drfPageResponse[T]) totalCount() int {
	if r.Count > 0 {
		return r.Count
	}
	if r.Pagination != nil && r.Pagination.TotalEntries > 0 {
		return r.Pagination.TotalEntries
	}
	return 0
}
