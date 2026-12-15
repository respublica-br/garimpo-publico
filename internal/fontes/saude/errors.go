package saude

import "errors"

var (
	// ErrNilClient indicates a Client method was called with a nil Client or nil *coleta.Client.
	ErrNilClient = errors.New("saude: client requires a non-nil *coleta.Client")

	// ErrEmptyFilter indicates Estabelecimentos was called without CodigoIBGE or UF
	// and without AllowUnfiltered enabled.
	ErrEmptyFilter = errors.New("saude: at least one filter (CodigoIBGE or UF) is required")

	// ErrInvalidIBGE indicates a malformed or unknown IBGE municipality code.
	ErrInvalidIBGE = errors.New("saude: invalid IBGE municipality code (expected 6 or 7 digits)")

	// ErrInvalidUF indicates an unknown Brazilian state abbreviation or IBGE UF code.
	ErrInvalidUF = errors.New("saude: invalid UF code or abbreviation")

	// ErrInvalidCNES indicates a malformed CNES establishment code.
	ErrInvalidCNES = errors.New("saude: invalid CNES code (expected 1 to 7 digits)")

	// ErrEmptyCSV indicates an input stream contained no CSV header or records.
	ErrEmptyCSV = errors.New("saude: empty CSV input")

	// ErrPaginationStalled indicates paginated retrieval failed to advance safely.
	ErrPaginationStalled = errors.New("saude: pagination stalled")
)
