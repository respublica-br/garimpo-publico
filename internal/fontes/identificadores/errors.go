// Package identificadores provides normalized strong types, validation, and
// name-normalization helpers for Brazilian public-data identifiers (CNPJ, CPF,
// 7-digit IBGE municipality codes, and 20-digit CNJ judicial process numbers).
package identificadores

import "errors"

var (
	// ErrEmpty indicates an empty or whitespace-only identifier input.
	ErrEmpty = errors.New("identificadores: empty input")

	// ErrInvalidCNPJ indicates a malformed CNPJ or invalid check digits.
	ErrInvalidCNPJ = errors.New("identificadores: invalid CNPJ")

	// ErrInvalidCPF indicates a malformed CPF, repeated digits, or invalid check digits.
	ErrInvalidCPF = errors.New("identificadores: invalid CPF")

	// ErrMaskedCPF indicates a partially or fully masked CPF (e.g., "***123456**").
	// Callers must never invent or complete masked digits.
	ErrMaskedCPF = errors.New("identificadores: masked CPF")

	// ErrSentinelCPF indicates a source placeholder/sentinel value (e.g., "-4", "#NULO#").
	ErrSentinelCPF = errors.New("identificadores: sentinel CPF")

	// ErrInvalidIBGE indicates a malformed or invalid 7-digit IBGE municipality code.
	ErrInvalidIBGE = errors.New("identificadores: invalid IBGE municipality code")

	// ErrInvalidCNJ indicates a malformed or invalid 20-digit CNJ process number.
	ErrInvalidCNJ = errors.New("identificadores: invalid CNJ number")
)
