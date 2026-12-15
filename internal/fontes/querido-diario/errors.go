package queridodiario

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidConfig indicates a nil or misconfigured Client.
	ErrInvalidConfig = errors.New("queridodiario: invalid client configuration")

	// ErrInvalidParams indicates missing, malformed, or out-of-range query parameters.
	ErrInvalidParams = errors.New("queridodiario: invalid parameters")

	// ErrPaginationCycle indicates a repeated page URL or stalled pagination offset.
	ErrPaginationCycle = errors.New("queridodiario: pagination cycle detected")

	// ErrEndpointUnavailable indicates an optional API module (such as /companies)
	// is not enabled or available on the target Querido Diário API deployment.
	ErrEndpointUnavailable = errors.New("queridodiario: endpoint unavailable")
)

// UnavailableError wraps an underlying HTTP error when an optional endpoint
// (e.g. /companies/entities or /companies/{cnpj}) is unavailable (HTTP 404 or 501).
type UnavailableError struct {
	Endpoint string
	Err      error
}

// Error implements error.
func (e *UnavailableError) Error() string {
	if e.Endpoint != "" {
		return fmt.Sprintf("queridodiario: endpoint %s unavailable: %v", e.Endpoint, e.Err)
	}
	return fmt.Sprintf("queridodiario: endpoint unavailable: %v", e.Err)
}

// Unwrap returns the underlying error (typically *coleta.HTTPError).
func (e *UnavailableError) Unwrap() error {
	return e.Err
}

// Is reports whether target matches ErrEndpointUnavailable.
func (e *UnavailableError) Is(target error) bool {
	return target == ErrEndpointUnavailable
}
