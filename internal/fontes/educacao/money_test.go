package educacao

import (
	"errors"
	"math"
	"testing"
)

func TestParseCents(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		want      int64
		wantValid bool
		wantErr   bool
	}{
		{name: "brazilian standard", raw: "1.234,56", want: 123456, wantValid: true},
		{name: "brazilian currency prefix", raw: "R$ 12.345,67", want: 1234567, wantValid: true},
		{name: "brazilian negative", raw: "-500,00", want: -50000, wantValid: true},
		{name: "brazilian negative before R$", raw: "- R$ 42,5", want: -4250, wantValid: true},
		{name: "brazilian zero", raw: "0,00", want: 0, wantValid: true},
		{name: "brazilian thousands no decimals", raw: "1.000", want: 100000, wantValid: true},
		{name: "brazilian millions no decimals", raw: "1.000.000", want: 100000000, wantValid: true},
		{name: "dot decimal", raw: "1234.56", want: 123456, wantValid: true},
		{name: "dot decimal 1 digit", raw: "10.5", want: 1050, wantValid: true},
		{name: "plain integer", raw: "250", want: 25000, wantValid: true},
		{name: "trailing zero subcent", raw: "10,2500", want: 1025, wantValid: true},
		{name: "empty", raw: "   ", wantValid: false},
		{name: "sentinel dash", raw: "-", wantValid: false},
		{name: "sentinel double dash", raw: "--", wantValid: false},
		{name: "sentinel sem info", raw: "Sem informação", wantValid: false},
		{name: "sentinel nao se aplica", raw: "Não se aplica", wantValid: false},
		{name: "subcent non-zero", raw: "10,123", wantErr: true},
		{name: "invalid text", raw: "abc", wantErr: true},
		{name: "multiple commas", raw: "1,2,3", wantErr: true},
		{name: "overflow", raw: "99999999999999999999,00", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, valid, err := ParseCents(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %d (valid=%v)", tc.raw, got, valid)
				}
				if !errors.Is(err, ErrInvalidMoney) {
					t.Fatalf("expected ErrInvalidMoney, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if valid != tc.wantValid {
				t.Fatalf("valid=%v, want %v", valid, tc.wantValid)
			}
			if got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestFormatCents(t *testing.T) {
	if got := FormatCents(123456); got != "1234.56" {
		t.Fatalf("FormatCents(123456) = %q, want 1234.56", got)
	}
	if got := FormatCents(-5); got != "-0.05" {
		t.Fatalf("FormatCents(-5) = %q, want -0.05", got)
	}
	if got := FormatCents(math.MinInt64); got != "-92233720368547758.08" {
		t.Fatalf("FormatCents(MinInt64) = %q", got)
	}
}
