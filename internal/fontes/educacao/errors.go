package educacao

import "errors"

var (
	// ErrNilClient indicates that a Client was constructed or used without a *coleta.Client.
	ErrNilClient = errors.New("educacao: coleta client must not be nil")

	// ErrInvalidParams indicates missing or invalid query or parser parameters.
	ErrInvalidParams = errors.New("educacao: invalid parameters")

	// ErrPackageUnavailable indicates that the requested remote dataset was not found (HTTP 404).
	ErrPackageUnavailable = errors.New("educacao: package unavailable")

	// ErrInvalidCSV indicates a malformed or unreadable CSV or ZIP payload.
	ErrInvalidCSV = errors.New("educacao: invalid CSV payload")

	// ErrInvalidMoney indicates an unparseable or out-of-range monetary string.
	ErrInvalidMoney = errors.New("educacao: invalid monetary value")
)
