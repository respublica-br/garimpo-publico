package cep_test

import (
	"errors"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/cep"
)

func TestNormalizeAndValidate(t *testing.T) {
	t.Parallel()

	valid := []struct {
		raw      string
		wantNorm string
		wantFmt  string
	}{
		{"01001000", "01001000", "01001-000"},
		{"01001-000", "01001000", "01001-000"},
		{"01.001-000", "01001000", "01001-000"},
		{" 01001 000 \t\n", "01001000", "01001-000"},
		{"70040-010", "70040010", "70040-010"},
	}

	for _, tc := range valid {
		got, err := cep.Normalize(tc.raw)
		if err != nil {
			t.Fatalf("Normalize(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.wantNorm {
			t.Fatalf("Normalize(%q) = %q, want %q", tc.raw, got, tc.wantNorm)
		}
		if err := cep.Validate(tc.raw); err != nil {
			t.Fatalf("Validate(%q) unexpected error: %v", tc.raw, err)
		}
		if !cep.IsValid(tc.raw) {
			t.Fatalf("IsValid(%q) = false, want true", tc.raw)
		}
		fmtCEP, err := cep.Format(tc.raw)
		if err != nil {
			t.Fatalf("Format(%q) unexpected error: %v", tc.raw, err)
		}
		if fmtCEP != tc.wantFmt {
			t.Fatalf("Format(%q) = %q, want %q", tc.raw, fmtCEP, tc.wantFmt)
		}
	}

	invalid := []struct {
		raw     string
		wantErr error
	}{
		{"", cep.ErrEmptyCEP},
		{"   \t\n", cep.ErrEmptyCEP},
		{"0100100", cep.ErrInvalidCEP},
		{"010010001", cep.ErrInvalidCEP},
		{"01001-00A", cep.ErrInvalidCEP},
		{"01001/000", cep.ErrInvalidCEP},
		{"abcdefgh", cep.ErrInvalidCEP},
	}

	for _, tc := range invalid {
		if _, err := cep.Normalize(tc.raw); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Normalize(%q) error = %v, want %v", tc.raw, err, tc.wantErr)
		}
		if err := cep.Validate(tc.raw); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Validate(%q) error = %v, want %v", tc.raw, err, tc.wantErr)
		}
		if cep.IsValid(tc.raw) {
			t.Fatalf("IsValid(%q) = true, want false", tc.raw)
		}
		if _, err := cep.Format(tc.raw); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Format(%q) error = %v, want %v", tc.raw, err, tc.wantErr)
		}
	}
}

func TestAddressHelpers(t *testing.T) {
	t.Parallel()

	lat := -23.5503099
	lon := -46.6342173
	addr := cep.Address{
		CEP:       "01001000",
		Latitude:  &lat,
		Longitude: &lon,
	}
	if got := addr.FormattedCEP(); got != "01001-000" {
		t.Fatalf("FormattedCEP() = %q, want %q", got, "01001-000")
	}
	if !addr.HasCoordinates() {
		t.Fatal("HasCoordinates() = false, want true")
	}

	partial := cep.Address{CEP: "bad", Latitude: &lat}
	if got := partial.FormattedCEP(); got != "bad" {
		t.Fatalf("FormattedCEP() = %q, want %q", got, "bad")
	}
	if partial.HasCoordinates() {
		t.Fatal("HasCoordinates() = true for missing longitude, want false")
	}
}
