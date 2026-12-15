package economia

import "errors"

var (
	// ErrInvalidParams indicates missing or invalid query parameters.
	ErrInvalidParams = errors.New("economia: invalid parameters")

	// ErrEmptyCSV indicates an input stream contained no CSV header or data.
	ErrEmptyCSV = errors.New("economia: empty CSV input")

	// ErrInvalidRecord indicates a malformed CSV or JSON record.
	ErrInvalidRecord = errors.New("economia: invalid record")

	// ErrMissingColumn indicates a required CSV column was not found in the header.
	ErrMissingColumn = errors.New("economia: missing required CSV column")
)
