// Package camara provides a Go client for the Brazilian Chamber of Deputies
// (Câmara dos Deputados) Open Data API v2 and annual CEAP expense archives.
package camara

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the Câmara API v2.
	DefaultBaseURL = "https://dadosabertos.camara.leg.br/api/v2"

	// DefaultCotasBaseURL is the default base URL for annual CEAP archives.
	DefaultCotasBaseURL = "https://www.camara.leg.br/cotas"

	// DefaultMinDeputados is the default sanity floor for the current deputies registry.
	DefaultMinDeputados = 400

	// UnknownParty is used when party attribution cannot be determined without ambiguity.
	UnknownParty = "Sem atribuição verificável"

	defaultPageItems = 100
)

var (
	// ErrPaginationCycle indicates a repeated URL while following links[rel="next"].
	ErrPaginationCycle = errors.New("camara: pagination cycle detected")

	// ErrDuplicateDeputado indicates a repeated deputy ID across paginated results.
	ErrDuplicateDeputado = errors.New("camara: duplicate deputado id in pagination")

	// ErrIncompleteRegistry indicates fewer deputies than the configured minimum floor.
	ErrIncompleteRegistry = errors.New("camara: incomplete deputado registry")

	// ErrCEAPContract indicates missing required columns or unexpected archive layout in CEAP CSV.
	ErrCEAPContract = errors.New("camara: CEAP contract changed")

	// ErrEmptyCEAP indicates a CEAP CSV file with no data rows.
	ErrEmptyCEAP = errors.New("camara: empty CEAP dataset")

	// ErrInvalidCompetence indicates a CEAP row whose numAno/numMes does not match the requested year.
	ErrInvalidCompetence = errors.New("camara: invalid CEAP competence")
)

// Client accesses the Câmara dos Deputados Open Data API v2 and annual CEAP archives
// using an underlying auditable coleta.Client.
type Client struct {
	httpClient   *coleta.Client
	baseURL      string
	cotasBaseURL string
	minDeputados int
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the Câmara API v2 base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithCotasBaseURL overrides the base URL used to download annual CEAP zip archives.
func WithCotasBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.cotasBaseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithMinDeputados sets the minimum expected number of deputies returned by Deputados.
func WithMinDeputados(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.minDeputados = n
		}
	}
}

// NewClient constructs a Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("camara: httpClient must not be nil")
	}
	c := &Client{
		httpClient:   httpClient,
		baseURL:      DefaultBaseURL,
		cotasBaseURL: DefaultCotasBaseURL,
		minDeputados: DefaultMinDeputados,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

type apiLink struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

type listEnvelope[T any] struct {
	Dados []T       `json:"dados"`
	Links []apiLink `json:"links"`
}

type itemEnvelope[T any] struct {
	Dados T         `json:"dados"`
	Links []apiLink `json:"links"`
}

func nextLink(currentURL string, links []apiLink) (string, error) {
	for _, l := range links {
		if l.Rel == "next" && strings.TrimSpace(l.Href) != "" {
			href := strings.TrimSpace(l.Href)
			base, err := url.Parse(currentURL)
			if err != nil {
				return href, nil
			}
			ref, err := url.Parse(href)
			if err != nil {
				return "", fmt.Errorf("camara: invalid next link %q: %w", href, err)
			}
			return base.ResolveReference(ref).String(), nil
		}
	}
	return "", nil
}

func paginate[T any](
	ctx context.Context,
	httpClient *coleta.Client,
	startURL string,
	opts coleta.FetchOptions,
	onPage func(pageURL string, items []T) error,
) ([]coleta.Manifest, error) {
	visited := make(map[string]bool)
	var manifests []coleta.Manifest

	currentURL := startURL
	for currentURL != "" {
		if visited[currentURL] {
			return manifests, fmt.Errorf("%w: %s", ErrPaginationCycle, currentURL)
		}
		visited[currentURL] = true

		var env listEnvelope[T]
		manifest, err := httpClient.GetJSON(ctx, currentURL, opts, &env)
		if err != nil {
			return manifests, err
		}
		manifests = append(manifests, manifest)

		if err := onPage(currentURL, env.Dados); err != nil {
			return manifests, err
		}

		next, err := nextLink(currentURL, env.Links)
		if err != nil {
			return manifests, err
		}
		currentURL = next
	}

	return manifests, nil
}

func officialURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") {
		return "https://" + strings.TrimPrefix(trimmed, "http://")
	}
	return trimmed
}
