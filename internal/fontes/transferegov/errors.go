package transferegov

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidParams indicates missing, malformed, or unsupported query parameters.
	ErrInvalidParams = errors.New("transferegov: invalid parameters")

	// ErrUnknownFilter indicates a filter parameter not present in an endpoint's allowlist.
	// Transferegov endpoints silently ignore unknown query parameters and return HTTP 200
	// with the full table; this error prevents silent unfiltered scans.
	ErrUnknownFilter = errors.New("transferegov: unknown filter parameter")

	// ErrInvalidDateRange indicates a missing, malformed, or inverted date range.
	ErrInvalidDateRange = errors.New("transferegov: invalid date range")

	// ErrPaginationCycle indicates a repeated page URL or stalled pagination loop.
	ErrPaginationCycle = errors.New("transferegov: pagination cycle detected")

	// ErrPartialCoverage indicates incomplete data collection (for example, truncated
	// pagination, count mismatch against expected total, or MaxPages cutoff).
	ErrPartialCoverage = errors.New("transferegov: partial coverage")

	// ErrUnfilteredDump indicates a response whose total or accumulated record count
	// exceeded the configured safety threshold, signaling a likely ignored filter.
	ErrUnfilteredDump = errors.New("transferegov: unfiltered full-table dump detected")

	// ErrDeprecatedHost indicates an attempt to target the retiring legacy PostgREST host
	// (api.transferegov.gestao.gov.br) instead of api-publica.transferegov.gestao.gov.br.
	ErrDeprecatedHost = errors.New("transferegov: deprecated PostgREST host is not supported")
)

type unknownFilterError struct {
	Endpoint string
	Key      string
}

func (e *unknownFilterError) Error() string {
	return fmt.Sprintf("transferegov: unknown filter %q for endpoint %s", e.Key, e.Endpoint)
}

func (e *unknownFilterError) Is(target error) bool {
	return target == ErrUnknownFilter || target == ErrInvalidParams
}

// PartialCoverageError describes an incomplete collection where retrieved records
// do not cover the expected total or pagination was capped/truncated.
type PartialCoverageError struct {
	Module    string
	Endpoint  string
	URL       string
	Expected  *int
	Retrieved int
	Reason    string
	Err       error
}

// Error implements error.
func (e *PartialCoverageError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("transferegov: partial coverage on %s/%s (%s)", e.Module, e.Endpoint, e.Reason)
	}
	if e.Expected != nil {
		return fmt.Sprintf("transferegov: partial coverage on %s/%s (retrieved %d of %d expected)",
			e.Module, e.Endpoint, e.Retrieved, *e.Expected)
	}
	return fmt.Sprintf("transferegov: partial coverage on %s/%s (retrieved %d)", e.Module, e.Endpoint, e.Retrieved)
}

// Unwrap returns the underlying cause when present.
func (e *PartialCoverageError) Unwrap() error {
	return e.Err
}

// Is reports whether target matches ErrPartialCoverage.
func (e *PartialCoverageError) Is(target error) bool {
	return target == ErrPartialCoverage
}
