// Package judiciario provides a Go client for the Brazilian Judiciary's
// public DataJud (CNJ) API, returning process metadata and TPU movements
// without inventing party or lawyer fields absent from the public index.
package judiciario

import "errors"

var (
	// ErrInvalidConfig indicates invalid client configuration such as a nil
	// *coleta.Client or an empty base URL.
	ErrInvalidConfig = errors.New("judiciario: invalid client configuration")

	// ErrMissingAPIKey indicates that no DataJud API key was configured via WithAPIKey.
	ErrMissingAPIKey = errors.New("judiciario: missing DataJud API key")

	// ErrInvalidParams indicates invalid query parameters such as an invalid
	// tribunal alias, missing search filters, or an inverted date range.
	ErrInvalidParams = errors.New("judiciario: invalid search parameters")

	// ErrInvalidCNJ indicates a malformed or invalid 20-digit CNJ process number.
	ErrInvalidCNJ = errors.New("judiciario: invalid CNJ number")

	// ErrProcessoNotFound indicates that DataJud returned zero hits for the requested process.
	ErrProcessoNotFound = errors.New("judiciario: processo not found")

	// ErrPaginationCycle indicates a repeated search_after cursor during pagination.
	ErrPaginationCycle = errors.New("judiciario: pagination cycle detected")
)
