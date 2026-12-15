package cienciacultura

import "errors"

var (
	// ErrNilClient indicates that a Client was constructed or used without a *coleta.Client.
	ErrNilClient = errors.New("cienciacultura: coleta client must not be nil")

	// ErrInvalidParams indicates missing or invalid query or parser parameters.
	ErrInvalidParams = errors.New("cienciacultura: invalid parameters")

	// ErrPaginationCycle indicates a repeated URL while following SALIC HAL pagination links.
	ErrPaginationCycle = errors.New("cienciacultura: pagination cycle detected")

	// ErrPackageUnavailable indicates that the requested remote dataset or endpoint was not found (HTTP 404).
	ErrPackageUnavailable = errors.New("cienciacultura: resource unavailable")

	// ErrInvalidCSV indicates a malformed, empty-header, or unreadable CSV/ZIP payload.
	ErrInvalidCSV = errors.New("cienciacultura: invalid CSV payload")

	// ErrInvalidMoney indicates an unparseable or out-of-range monetary value.
	ErrInvalidMoney = errors.New("cienciacultura: invalid monetary value")
)
