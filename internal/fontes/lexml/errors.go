package lexml

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	// ErrInvalidParams indicates missing or invalid query or pagination parameters.
	ErrInvalidParams = errors.New("lexml: invalid parameters")

	// ErrInvalidURN indicates a missing or malformed LexML URN.
	ErrInvalidURN = errors.New("lexml: invalid URN")

	// ErrUnexpectedResponse indicates an empty, HTML, or non-SRU XML payload.
	ErrUnexpectedResponse = errors.New("lexml: unexpected SRU response")

	// ErrSRUDiagnostic indicates one or more diagnostics reported by the SRU server.
	ErrSRUDiagnostic = errors.New("lexml: SRU diagnostic")
)

// DiagnosticError wraps SRU diagnostics returned inside an XML searchRetrieveResponse.
type DiagnosticError struct {
	URL         string
	Diagnostics []Diagnostic
	Manifest    coleta.Manifest
}

// Error implements error.
func (e *DiagnosticError) Error() string {
	if len(e.Diagnostics) == 0 {
		return fmt.Sprintf("lexml: SRU diagnostic for %s", e.URL)
	}
	d := e.Diagnostics[0]
	var parts []string
	if d.Message != "" {
		parts = append(parts, d.Message)
	}
	if d.Details != "" {
		parts = append(parts, d.Details)
	}
	if d.URI != "" {
		parts = append(parts, d.URI)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("lexml: SRU diagnostic for %s", e.URL)
	}
	return fmt.Sprintf("lexml: SRU diagnostic for %s: %s", e.URL, strings.Join(parts, " — "))
}

// Unwrap returns ErrSRUDiagnostic.
func (e *DiagnosticError) Unwrap() error {
	return ErrSRUDiagnostic
}
