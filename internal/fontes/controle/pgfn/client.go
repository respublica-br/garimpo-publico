// Package pgfn provides streaming parsers and a coleta-backed client for
// Procuradoria-Geral da Fazenda Nacional (PGFN) quarterly open data packages
// covering Dívida Ativa da União (Não Previdenciária), Previdenciária, and FGTS.
//
// It preserves explicit enforceability (Exigibilidade) metadata so that
// guaranteed, suspended, parcelado, or extinguished entries are never collapsed
// into collectable debt ("devedor exigível").
package pgfn

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for PGFN Open Data quarterly ZIP packages.
	DefaultBaseURL = "https://dadosabertos.pgfn.gov.br"

	// DataLicense records the PGFN open data license metadata.
	DataLicense = "Dados Abertos PGFN"
)

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("pgfn: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("pgfn: callback must not be nil")

	// ErrInvalidYear indicates a non-positive year.
	ErrInvalidYear = errors.New("pgfn: year must be positive")

	// ErrInvalidQuarter indicates a quarter outside 1..4.
	ErrInvalidQuarter = errors.New("pgfn: quarter must be between 1 and 4")

	// ErrInvalidBase indicates an unsupported PGFN debt registry base.
	ErrInvalidBase = errors.New("pgfn: unsupported PGFN base")

	// ErrPackageUnavailable indicates that the requested quarterly package returned HTTP 404.
	ErrPackageUnavailable = errors.New("pgfn: quarterly package unavailable (HTTP 404)")

	// ErrUnsupportedZIP indicates a malformed or unreadable ZIP package.
	ErrUnsupportedZIP = errors.New("pgfn: invalid or unsupported ZIP archive")

	// ErrNoMatchingCSV indicates that a ZIP archive contained no CSV/TXT data files.
	ErrNoMatchingCSV = errors.New("pgfn: no CSV entry found in ZIP archive")
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the PGFN Open Data base URL (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// Client streams and parses PGFN Dívida Ativa open data packages using an auditable *coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
}

// NewClient constructs a PGFN Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient: httpClient,
		baseURL:    DefaultBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	return nil
}

// PackageURL returns the quarterly ZIP package URL for year, quarter (1..4), and base.
func (c *Client) PackageURL(year, quarter int, base Base) (string, error) {
	if year <= 0 {
		return "", ErrInvalidYear
	}
	if quarter < 1 || quarter > 4 {
		return "", ErrInvalidQuarter
	}
	fileStem, ok := baseZipStem(base)
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidBase, base)
	}
	return fmt.Sprintf("%s/%d_trimestre_%02d/Dados_abertos_%s.zip", c.baseURL, year, quarter, fileStem), nil
}

func baseZipStem(base Base) (string, bool) {
	switch base {
	case BaseNaoPrevidenciario:
		return "Nao_Previdenciario", true
	case BasePrevidenciario:
		return "Previdenciario", true
	case BaseFGTS:
		return "FGTS", true
	default:
		return "", false
	}
}
