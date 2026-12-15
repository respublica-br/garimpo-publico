package ckan

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	// ErrInvalidConfig indicates invalid client construction parameters such as a nil *coleta.Client or malformed base URL.
	ErrInvalidConfig = errors.New("ckan: invalid configuration")

	// ErrInvalidParams indicates missing or invalid action parameters.
	ErrInvalidParams = errors.New("ckan: invalid parameters")

	// ErrInvalidResourceURL indicates a resource with an empty or unsupported URL.
	ErrInvalidResourceURL = errors.New("ckan: invalid resource URL")
)

// APIError represents an error returned by the CKAN Action API when success is false.
// When the CKAN error payload came inside a non-2xx HTTP response from coleta,
// Err holds the underlying *coleta.HTTPError so errors.As and coleta.IsNotFound work.
type APIError struct {
	Action     string
	URL        string
	StatusCode int
	Help       string
	Type       string
	Message    string
	Details    map[string]any
	Raw        json.RawMessage
	Err        error
}

// Error implements error.
func (e *APIError) Error() string {
	var parts []string
	if e.Type != "" {
		parts = append(parts, e.Type)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	} else if len(e.Details) > 0 {
		parts = append(parts, formatDetails(e.Details))
	}

	detail := strings.Join(parts, ": ")
	if detail == "" && len(e.Raw) > 0 {
		detail = strings.TrimSpace(string(e.Raw))
	}
	if detail == "" {
		detail = "request failed (success=false)"
	}

	if e.Action != "" {
		if e.StatusCode > 0 {
			return fmt.Sprintf("ckan: %s (HTTP %d): %s", e.Action, e.StatusCode, detail)
		}
		return fmt.Sprintf("ckan: %s: %s", e.Action, detail)
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("ckan: HTTP %d: %s", e.StatusCode, detail)
	}
	return fmt.Sprintf("ckan: %s", detail)
}

// Unwrap returns the underlying transport/HTTP error, if any.
func (e *APIError) Unwrap() error {
	return e.Err
}

// IsNotFound reports whether err represents a 404 or CKAN "Not Found Error".
func IsNotFound(err error) bool {
	if coleta.IsNotFound(err) {
		return true
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusNotFound ||
			strings.EqualFold(strings.TrimSpace(apiErr.Type), "Not Found Error")
	}
	return false
}

func buildAPIError(action, rawURL string, statusCode int, help string, rawErr json.RawMessage, cause error) *APIError {
	apiErr := &APIError{
		Action:     action,
		URL:        rawURL,
		StatusCode: statusCode,
		Help:       help,
		Raw:        append(json.RawMessage(nil), rawErr...),
		Err:        cause,
	}

	trimmed := strings.TrimSpace(string(rawErr))
	if trimmed == "" || trimmed == "null" {
		return apiErr
	}

	var strMsg string
	if err := json.Unmarshal(rawErr, &strMsg); err == nil {
		apiErr.Message = strMsg
		return apiErr
	}

	var obj map[string]any
	if err := json.Unmarshal(rawErr, &obj); err == nil {
		if t, ok := obj["__type"].(string); ok {
			apiErr.Type = t
		}
		if msg, ok := obj["message"].(string); ok {
			apiErr.Message = msg
		}
		details := make(map[string]any)
		for k, v := range obj {
			if k == "__type" || k == "message" {
				continue
			}
			details[k] = v
		}
		if len(details) > 0 {
			apiErr.Details = details
		}
	}
	return apiErr
}

func formatDetails(details map[string]any) string {
	keys := make([]string, 0, len(details))
	for k := range details {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, details[k]))
	}
	return strings.Join(parts, ", ")
}
