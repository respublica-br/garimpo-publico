package cep

import "errors"

var (
	// ErrEmptyCEP indicates an empty CEP string after trimming whitespace.
	ErrEmptyCEP = errors.New("cep: empty CEP")

	// ErrInvalidCEP indicates a CEP value that is not a valid 8-digit Brazilian postal code.
	ErrInvalidCEP = errors.New("cep: invalid CEP")

	// ErrCEPNotFound indicates that the requested CEP was not found by the configured providers.
	ErrCEPNotFound = errors.New("cep: CEP not found")

	// ErrNilClient indicates that a Client was constructed or used with a nil *coleta.Client.
	ErrNilClient = errors.New("cep: client requires a non-nil *coleta.Client")

	// ErrNoProviders indicates that no valid lookup providers are configured.
	ErrNoProviders = errors.New("cep: no lookup providers configured")

	// ErrEmptyCSV indicates that the supplied CNEFE CSV stream is empty or has no header row.
	ErrEmptyCSV = errors.New("cep: empty CNEFE CSV")

	// ErrInvalidCSVHeader indicates that the CSV header does not contain recognizable CNEFE address columns.
	ErrInvalidCSVHeader = errors.New("cep: invalid CNEFE CSV header")

	// ErrNilCallback indicates a nil callback passed to a streaming function.
	ErrNilCallback = errors.New("cep: callback must not be nil")
)
