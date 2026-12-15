package coleta

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	// ErrCacheMissing indicates that a requested resource is not present in the local cache.
	ErrCacheMissing = errors.New("coleta: cache missing")

	// ErrCacheCorrupted indicates that a cached body or manifest failed integrity validation.
	ErrCacheCorrupted = errors.New("coleta: cache corrupted")

	// ErrUnexpectedHTML indicates that an HTML payload was returned when JSON was expected.
	ErrUnexpectedHTML = errors.New("coleta: unexpected HTML response")
)

// HTTPError represents an unsuccessful HTTP response from a remote source or cached 404.
type HTTPError struct {
	URL        string
	StatusCode int
	Message    string
	Body       []byte
}

func (e *HTTPError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("coleta: HTTP %d for %s: %s", e.StatusCode, e.URL, e.Message)
	}
	return fmt.Sprintf("coleta: HTTP %d for %s", e.StatusCode, e.URL)
}

// IsNotFound reports whether err is or wraps an *HTTPError with status 404 Not Found.
func IsNotFound(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}
