package cep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBrasilAPIBaseURL is the default base URL for BrasilAPI CEP v2.
	DefaultBrasilAPIBaseURL = "https://brasilapi.com.br"

	// DefaultViaCEPBaseURL is the default base URL for ViaCEP.
	DefaultViaCEPBaseURL = "https://viacep.com.br"

	// DefaultCacheDays is the default cache TTL in days passed to coleta.Client.
	DefaultCacheDays = 30
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBrasilAPIBaseURL overrides the BrasilAPI base URL (without trailing /api/cep/v2).
func WithBrasilAPIBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.brasilAPIBaseURL = trimmed
		}
	}
}

// WithViaCEPBaseURL overrides the ViaCEP base URL (without trailing /ws).
func WithViaCEPBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.viaCEPBaseURL = trimmed
		}
	}
}

// WithProviders sets the ordered fallback chain of CEP providers.
// By default, Client queries ProviderBrasilAPI followed by ProviderViaCEP.
func WithProviders(providers ...Provider) Option {
	return func(c *Client) {
		c.providers = slices.Clone(providers)
	}
}

// WithCacheDays overrides the CacheDays passed to coleta.FetchOptions (default 30).
func WithCacheDays(days int) Option {
	return func(c *Client) {
		if days >= 0 {
			c.cacheDays = days
			c.hasCacheDays = true
		}
	}
}

// WithFetchOptions sets default coleta.FetchOptions used on CEP lookup requests.
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *Client) {
		c.fetchOpts = cloneFetchOptions(opts)
		if opts.CacheDays > 0 {
			c.cacheDays = opts.CacheDays
			c.hasCacheDays = true
		}
	}
}

// Client performs auditable CEP lookups with configurable provider fallback
// and local caching via *coleta.Client.
type Client struct {
	httpClient       *coleta.Client
	brasilAPIBaseURL string
	viaCEPBaseURL    string
	providers        []Provider
	cacheDays        int
	hasCacheDays     bool
	fetchOpts        coleta.FetchOptions
}

// NewClient constructs a CEP Client backed by httpClient.
// By default, lookups query BrasilAPI (/api/cep/v2/{cep}) and fall back to
// ViaCEP (/ws/{cep}/json/) on errors or not-found responses.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:       httpClient,
		brasilAPIBaseURL: DefaultBrasilAPIBaseURL,
		viaCEPBaseURL:    DefaultViaCEPBaseURL,
		providers:        []Provider{ProviderBrasilAPI, ProviderViaCEP},
		cacheDays:        DefaultCacheDays,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Lookup validates and normalizes rawCEP, then queries configured providers in
// order using the client's default FetchOptions, returning the resolved Address
// and its auditable coleta.Manifest.
func (c *Client) Lookup(ctx context.Context, rawCEP string) (Address, coleta.Manifest, error) {
	return c.LookupWithOptions(ctx, rawCEP, coleta.FetchOptions{})
}

// LookupWithOptions validates and normalizes rawCEP, then queries configured
// providers in order with per-call FetchOptions overrides.
func (c *Client) LookupWithOptions(ctx context.Context, rawCEP string, opts coleta.FetchOptions) (Address, coleta.Manifest, error) {
	if c == nil || c.httpClient == nil {
		return Address{}, coleta.Manifest{}, ErrNilClient
	}
	if ctx == nil {
		ctx = context.Background()
	}

	code, err := Normalize(rawCEP)
	if err != nil {
		return Address{}, coleta.Manifest{}, err
	}
	if len(c.providers) == 0 {
		return Address{}, coleta.Manifest{}, ErrNoProviders
	}

	mergedOpts := c.mergeFetchOptions(opts)

	var errs []error
	allNotFound := true

	for _, provider := range c.providers {
		if err := ctx.Err(); err != nil {
			return Address{}, coleta.Manifest{}, err
		}

		var (
			addr     Address
			manifest coleta.Manifest
			pErr     error
		)
		switch provider {
		case ProviderBrasilAPI:
			addr, manifest, pErr = c.lookupBrasilAPI(ctx, code, mergedOpts)
		case ProviderViaCEP:
			addr, manifest, pErr = c.lookupViaCEP(ctx, code, mergedOpts)
		default:
			pErr = fmt.Errorf("cep: unsupported provider %q", provider)
		}

		if pErr == nil {
			return addr, manifest, nil
		}
		if ctx.Err() != nil {
			return Address{}, coleta.Manifest{}, ctx.Err()
		}

		var nf notFoundError
		if !errors.As(pErr, &nf) {
			allNotFound = false
		}
		errs = append(errs, pErr)
	}

	if allNotFound {
		return Address{}, coleta.Manifest{}, fmt.Errorf("%w: %s", ErrCEPNotFound, code)
	}
	return Address{}, coleta.Manifest{}, errors.Join(errs...)
}

func (c *Client) mergeFetchOptions(override coleta.FetchOptions) coleta.FetchOptions {
	out := cloneFetchOptions(c.fetchOpts)
	if c.hasCacheDays || out.CacheDays == 0 {
		out.CacheDays = c.cacheDays
	}
	if override.CacheDays > 0 {
		out.CacheDays = override.CacheDays
	}
	if override.Accept != "" {
		out.Accept = override.Accept
	}
	if override.License != "" {
		out.License = override.License
	}
	if override.Frequency != "" {
		out.Frequency = override.Frequency
	}
	if len(override.Headers) > 0 {
		if out.Headers == nil {
			out.Headers = make(map[string]string, len(override.Headers))
		}
		maps.Copy(out.Headers, override.Headers)
	}
	return out
}

func cloneFetchOptions(src coleta.FetchOptions) coleta.FetchOptions {
	dst := src
	if src.Headers != nil {
		dst.Headers = maps.Clone(src.Headers)
	}
	return dst
}

func (c *Client) lookupBrasilAPI(ctx context.Context, code string, opts coleta.FetchOptions) (Address, coleta.Manifest, error) {
	rawURL := c.brasilAPIBaseURL + "/api/cep/v2/" + code
	var payload brasilAPIResponse
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &payload)
	if err != nil {
		if coleta.IsNotFound(err) {
			return Address{}, coleta.Manifest{}, notFoundError{provider: ProviderBrasilAPI, err: err}
		}
		return Address{}, coleta.Manifest{}, fmt.Errorf("cep: brasilapi %s: %w", code, err)
	}

	if strings.TrimSpace(payload.CEP) == "" &&
		strings.TrimSpace(payload.State) == "" &&
		strings.TrimSpace(payload.City) == "" &&
		strings.TrimSpace(payload.Street) == "" {
		return Address{}, coleta.Manifest{}, fmt.Errorf("cep: brasilapi %s returned empty payload", code)
	}

	cepNorm := code
	if strings.TrimSpace(payload.CEP) != "" {
		if n, nErr := Normalize(payload.CEP); nErr == nil {
			cepNorm = n
		}
	}

	var lat, lon *float64
	if payload.Location != nil && payload.Location.Coordinates != nil {
		lat = payload.Location.Coordinates.Latitude.val
		lon = payload.Location.Coordinates.Longitude.val
	}

	addr := Address{
		CEP:        cepNorm,
		Logradouro: strings.TrimSpace(payload.Street),
		Bairro:     strings.TrimSpace(payload.Neighborhood),
		Cidade:     strings.TrimSpace(payload.City),
		UF:         strings.ToUpper(strings.TrimSpace(payload.State)),
		Latitude:   lat,
		Longitude:  lon,
		Provider:   ProviderBrasilAPI,
		SourceURL:  rawURL,
	}
	return addr, manifest, nil
}

func (c *Client) lookupViaCEP(ctx context.Context, code string, opts coleta.FetchOptions) (Address, coleta.Manifest, error) {
	rawURL := c.viaCEPBaseURL + "/ws/" + code + "/json/"
	var payload viaCEPResponse
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &payload)
	if err != nil {
		if coleta.IsNotFound(err) {
			return Address{}, coleta.Manifest{}, notFoundError{provider: ProviderViaCEP, err: err}
		}
		return Address{}, coleta.Manifest{}, fmt.Errorf("cep: viacep %s: %w", code, err)
	}

	if bool(payload.Erro) {
		return Address{}, coleta.Manifest{}, notFoundError{provider: ProviderViaCEP}
	}

	if strings.TrimSpace(payload.CEP) == "" &&
		strings.TrimSpace(payload.Localidade) == "" &&
		strings.TrimSpace(payload.UF) == "" &&
		strings.TrimSpace(payload.Logradouro) == "" {
		return Address{}, coleta.Manifest{}, fmt.Errorf("cep: viacep %s returned empty payload", code)
	}

	cepNorm := code
	if strings.TrimSpace(payload.CEP) != "" {
		if n, nErr := Normalize(payload.CEP); nErr == nil {
			cepNorm = n
		}
	}

	addr := Address{
		CEP:         cepNorm,
		Logradouro:  strings.TrimSpace(payload.Logradouro),
		Complemento: strings.TrimSpace(payload.Complemento),
		Bairro:      strings.TrimSpace(payload.Bairro),
		Cidade:      strings.TrimSpace(payload.Localidade),
		UF:          strings.ToUpper(strings.TrimSpace(payload.UF)),
		IBGE:        strings.TrimSpace(payload.IBGE),
		DDD:         strings.TrimSpace(payload.DDD),
		Provider:    ProviderViaCEP,
		SourceURL:   rawURL,
	}
	return addr, manifest, nil
}

type notFoundError struct {
	provider Provider
	err      error
}

func (e notFoundError) Error() string {
	if e.err != nil {
		return fmt.Sprintf("cep: %s not found: %v", e.provider, e.err)
	}
	return fmt.Sprintf("cep: %s not found", e.provider)
}

func (e notFoundError) Unwrap() error {
	return e.err
}

type brasilAPIResponse struct {
	CEP          string `json:"cep"`
	State        string `json:"state"`
	City         string `json:"city"`
	Neighborhood string `json:"neighborhood"`
	Street       string `json:"street"`
	Service      string `json:"service"`
	Location     *struct {
		Type        string `json:"type"`
		Coordinates *struct {
			Longitude flexFloat `json:"longitude"`
			Latitude  flexFloat `json:"latitude"`
		} `json:"coordinates"`
	} `json:"location"`
}

type viaCEPResponse struct {
	CEP         string   `json:"cep"`
	Logradouro  string   `json:"logradouro"`
	Complemento string   `json:"complemento"`
	Unidade     string   `json:"unidade"`
	Bairro      string   `json:"bairro"`
	Localidade  string   `json:"localidade"`
	UF          string   `json:"uf"`
	IBGE        string   `json:"ibge"`
	GIA         string   `json:"gia"`
	DDD         string   `json:"ddd"`
	SIAFI       string   `json:"siafi"`
	Erro        flexBool `json:"erro"`
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*b = false
		return nil
	}
	var rawBool bool
	if err := json.Unmarshal(data, &rawBool); err == nil {
		*b = flexBool(rawBool)
		return nil
	}
	var rawStr string
	if err := json.Unmarshal(data, &rawStr); err == nil {
		rawStr = strings.TrimSpace(strings.ToLower(rawStr))
		switch rawStr {
		case "", "false", "0":
			*b = false
			return nil
		case "true", "1":
			*b = true
			return nil
		default:
			return fmt.Errorf("invalid boolean string %q", rawStr)
		}
	}
	return fmt.Errorf("invalid boolean value %s", trimmed)
}

type flexFloat struct {
	val *float64
}

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		f.val = nil
		return nil
	}
	var num float64
	if err := json.Unmarshal(data, &num); err == nil {
		f.val = &num
		return nil
	}
	var rawStr string
	if err := json.Unmarshal(data, &rawStr); err == nil {
		rawStr = strings.TrimSpace(rawStr)
		if rawStr == "" || strings.EqualFold(rawStr, "null") {
			f.val = nil
			return nil
		}
		rawStr = strings.ReplaceAll(rawStr, ",", ".")
		parsed, err := strconv.ParseFloat(rawStr, 64)
		if err != nil {
			return fmt.Errorf("invalid coordinate %q: %w", rawStr, err)
		}
		f.val = &parsed
		return nil
	}
	return fmt.Errorf("invalid coordinate value %s", trimmed)
}
