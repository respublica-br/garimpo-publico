package transparenciacgu

import (
	"errors"
	"net/http"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	// ErrMissingAPIKey indicates that a REST API endpoint was called without configuring an API key via WithAPIKey.
	ErrMissingAPIKey = errors.New("transparenciacgu: API key is required for REST API requests")

	// ErrInvalidParams indicates missing or invalid query or snapshot parameters.
	ErrInvalidParams = errors.New("transparenciacgu: invalid parameters")

	// ErrPaginationCycle indicates a repeated URL or stalled pagination loop.
	ErrPaginationCycle = errors.New("transparenciacgu: pagination cycle detected")

	// ErrUnexpectedCSVContract indicates an invalid, empty, or unexpected CSV/ZIP bulk download structure.
	ErrUnexpectedCSVContract = errors.New("transparenciacgu: unexpected CSV/ZIP structure")
)

// IsUnauthorized reports whether err is or wraps a *coleta.HTTPError with HTTP 401.
func IsUnauthorized(err error) bool {
	return hasHTTPStatus(err, http.StatusUnauthorized)
}

// IsForbidden reports whether err is or wraps a *coleta.HTTPError with HTTP 403.
func IsForbidden(err error) bool {
	return hasHTTPStatus(err, http.StatusForbidden)
}

// IsRateLimited reports whether err is or wraps a *coleta.HTTPError with HTTP 429.
func IsRateLimited(err error) bool {
	return hasHTTPStatus(err, http.StatusTooManyRequests)
}

// IsNotFound reports whether err is or wraps a *coleta.HTTPError with HTTP 404.
func IsNotFound(err error) bool {
	return coleta.IsNotFound(err)
}

func hasHTTPStatus(err error, status int) bool {
	var httpErr *coleta.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == status
}
