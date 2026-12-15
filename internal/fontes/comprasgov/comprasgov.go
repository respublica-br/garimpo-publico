// Package comprasgov provides a Go client for the Compras.gov.br Open Data API
// (dadosabertos.compras.gov.br) backed by an auditable coleta.Client.
//
// Scope boundary: this package covers CATMAT, CATSER, Pesquisa de Preço, ARP
// (atas and itens), UASG/Órgão, Fornecedores, and PGC. The "Contratações PNCP"
// module is explicitly excluded because it belongs to github.com/respublica-br/garimpo-publico/internal/fontes/pncp.
package comprasgov

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the Compras.gov.br Open Data API.
	DefaultBaseURL = "https://dadosabertos.compras.gov.br"

	// DefaultPageSize is the default tamanhoPagina sent on paginated queries.
	DefaultPageSize = 100

	// DefaultMaxCATMATResults is the default safety cap for CATMAT queries to
	// detect ignored filters that return the full ~340k item universe.
	DefaultMaxCATMATResults = 10000

	// MaxARPWindowDays is the maximum allowed vigência window in days for ARP queries.
	MaxARPWindowDays = 365
)

var (
	// ErrUnfilteredCATMAT indicates a CATMAT query without any filter or a server
	// response whose size indicates the filter was ignored (full catalog dump).
	ErrUnfilteredCATMAT = errors.New("comprasgov: unfiltered CATMAT query or response")

	// ErrMissingCatalogCode indicates PesquisaPrecos was called without a positive codigoItemCatalogo.
	ErrMissingCatalogCode = errors.New("comprasgov: codigoItemCatalogo must be positive")

	// ErrInvalidPesquisaTipo indicates an unsupported PesquisaPrecosTipo value.
	ErrInvalidPesquisaTipo = errors.New("comprasgov: invalid pesquisa precos tipo")

	// ErrInvalidARPWindow indicates missing, malformed, inverted, or >365-day ARP vigência bounds.
	ErrInvalidARPWindow = errors.New("comprasgov: ARP vigencia window must span 0 to 365 days")

	// ErrMissingStatusParam indicates UASGs or Orgaos was called without statusUasg/statusOrgao,
	// which causes the Compras.gov.br API to return HTTP 404.
	ErrMissingStatusParam = errors.New("comprasgov: status parameter is required to avoid HTTP 404")

	// ErrPaginationStalled indicates the API reported remaining pages but returned an empty page.
	ErrPaginationStalled = errors.New("comprasgov: pagination stalled on empty page")
)

// Client accesses the Compras.gov.br Open Data API using an underlying auditable coleta.Client.
type Client struct {
	httpClient       *coleta.Client
	baseURL          string
	pageSize         int
	maxCATMATResults int
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the Compras.gov.br Open Data API base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithPageSize sets the default tamanhoPagina used by paginated queries.
func WithPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.pageSize = n
		}
	}
}

// WithMaxCATMATResults sets the default safety threshold for CATMAT total/returned
// records when detecting ignored filters.
func WithMaxCATMATResults(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.maxCATMATResults = n
		}
	}
}

// NewClient constructs a Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("comprasgov: httpClient must not be nil")
	}
	c := &Client{
		httpClient:       httpClient,
		baseURL:          DefaultBaseURL,
		pageSize:         DefaultPageSize,
		maxCATMATResults: DefaultMaxCATMATResults,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Bool returns a pointer to v, useful for optional or required *bool filter parameters
// such as statusUasg and statusOrgao.
func Bool(v bool) *bool {
	return &v
}

type listEnvelope[T any] struct {
	Resultado        []T    `json:"resultado"`
	TotalRegistros   int    `json:"totalRegistros"`
	TotalPaginas     int    `json:"totalPaginas"`
	PaginasRestantes int    `json:"paginasRestantes"`
	DataHoraConsulta string `json:"dataHoraConsulta,omitempty"`
	TimeZoneAtual    string `json:"timeZoneAtual,omitempty"`
}

func paginate[T any](
	ctx context.Context,
	c *Client,
	endpointPath string,
	baseQuery url.Values,
	startPage int,
	pageSize int,
	maxPages int,
	opts coleta.FetchOptions,
	onPage func(pageURL string, page int, env listEnvelope[T]) error,
) ([]coleta.Manifest, error) {
	page := startPage
	if page <= 0 {
		page = 1
	}
	size := pageSize
	if size <= 0 {
		size = c.pageSize
	}

	var manifests []coleta.Manifest
	pagesFetched := 0

	for {
		q := cloneValues(baseQuery)
		q.Set("pagina", strconv.Itoa(page))
		q.Set("tamanhoPagina", strconv.Itoa(size))

		pageURL := fmt.Sprintf("%s%s?%s", c.baseURL, endpointPath, q.Encode())
		var env listEnvelope[T]
		manifest, err := c.httpClient.GetJSON(ctx, pageURL, opts, &env)
		if err != nil {
			return manifests, err
		}
		manifests = append(manifests, manifest)
		pagesFetched++

		if err := onPage(pageURL, page, env); err != nil {
			return manifests, err
		}

		if maxPages > 0 && pagesFetched >= maxPages {
			break
		}

		hasMore := env.PaginasRestantes > 0 || (env.TotalPaginas > 0 && page < env.TotalPaginas)
		if !hasMore {
			break
		}
		if len(env.Resultado) == 0 {
			return manifests, fmt.Errorf("%w: page %d returned 0 items with paginasRestantes=%d", ErrPaginationStalled, page, env.PaginasRestantes)
		}

		page++
	}

	return manifests, nil
}

func cloneValues(src url.Values) url.Values {
	dst := make(url.Values, len(src)+2)
	for k, v := range src {
		cp := make([]string, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
}

func addIfPositive(q url.Values, key string, val int) {
	if val > 0 {
		q.Set(key, strconv.Itoa(val))
	}
}

func addIfBoolPtr(q url.Values, key string, val *bool) {
	if val != nil {
		q.Set(key, strconv.FormatBool(*val))
	}
}

func fallbackRecordID(primary string, page, idx int) string {
	if s := strings.TrimSpace(primary); s != "" {
		return s
	}
	return fmt.Sprintf("p%d:%d", page, idx+1)
}
