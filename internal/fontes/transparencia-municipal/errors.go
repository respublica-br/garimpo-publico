// Package transparenciamunicipal provides Go clients and municipal transparency
// record types for Brazilian municipal portals and legislative instances (SAPL),
// with explicit coverage tracking by 7-digit IBGE municipality code.
package transparenciamunicipal

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidConfig indicates a nil or misconfigured client.
	ErrInvalidConfig = errors.New("transparenciamunicipal: invalid client configuration")

	// ErrInvalidParams indicates missing, malformed, or out-of-range query or record parameters.
	ErrInvalidParams = errors.New("transparenciamunicipal: invalid parameters")

	// ErrInvalidCodigoIBGE indicates a malformed 7-digit IBGE municipality code.
	ErrInvalidCodigoIBGE = errors.New("transparenciamunicipal: invalid IBGE municipality code")

	// ErrPaginationCycle indicates a repeated page URL or cross-origin next link during DRF pagination.
	ErrPaginationCycle = errors.New("transparenciamunicipal: pagination cycle detected")

	// ErrEndpointUnavailable indicates an optional SAPL REST endpoint is disabled or absent (HTTP 404 or 501).
	ErrEndpointUnavailable = errors.New("transparenciamunicipal: endpoint unavailable")
)

// UnavailableError wraps an underlying HTTP error when a SAPL module endpoint
// returns HTTP 404 or 501 on a target instance.
type UnavailableError struct {
	Endpoint string
	Err      error
}

// Error implements error.
func (e *UnavailableError) Error() string {
	if e.Endpoint != "" {
		return fmt.Sprintf("transparenciamunicipal: endpoint %s unavailable: %v", e.Endpoint, e.Err)
	}
	return fmt.Sprintf("transparenciamunicipal: endpoint unavailable: %v", e.Err)
}

// Unwrap returns the underlying error (typically *coleta.HTTPError).
func (e *UnavailableError) Unwrap() error {
	return e.Err
}

// Is reports whether target matches ErrEndpointUnavailable.
func (e *UnavailableError) Is(target error) bool {
	return target == ErrEndpointUnavailable
}
