package siconfi_test

import (
	"encoding/json"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/tesouro-siconfi"
)

func TestValorUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantValid  bool
		wantExact  bool
		wantCents  int64
		wantRaw    string
		shouldFail bool
	}{
		{
			name:      "integer JSON number",
			input:     `1500`,
			wantValid: true,
			wantExact: true,
			wantCents: 150000,
			wantRaw:   "1500",
		},
		{
			name:      "two decimal JSON number",
			input:     `1234.56`,
			wantValid: true,
			wantExact: true,
			wantCents: 123456,
			wantRaw:   "1234.56",
		},
		{
			name:      "one decimal negative JSON number",
			input:     `-900.5`,
			wantValid: true,
			wantExact: true,
			wantCents: -90050,
			wantRaw:   "-900.5",
		},
		{
			name:      "trailing zero beyond cents remains exact",
			input:     `100.500`,
			wantValid: true,
			wantExact: true,
			wantCents: 10050,
			wantRaw:   "100.500",
		},
		{
			name:      "sub-cent decimal preserves raw string",
			input:     `48.1234`,
			wantValid: true,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "48.1234",
		},
		{
			name:      "sub-cent decimal JSON string preserves raw",
			input:     `"0.005"`,
			wantValid: true,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "0.005",
		},
		{
			name:      "Brazilian formatted string",
			input:     `"R$ 1.234,56"`,
			wantValid: true,
			wantExact: true,
			wantCents: 123456,
			wantRaw:   "R$ 1.234,56",
		},
		{
			name:      "Brazilian negative string",
			input:     `"-500,05"`,
			wantValid: true,
			wantExact: true,
			wantCents: -50005,
			wantRaw:   "-500,05",
		},
		{
			name:      "scientific notation exact cents",
			input:     `1.5e4`,
			wantValid: true,
			wantExact: true,
			wantCents: 1500000,
			wantRaw:   "1.5e4",
		},
		{
			name:      "scientific notation sub-cent",
			input:     `1.234e-1`,
			wantValid: true,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "1.234e-1",
		},
		{
			name:      "null value",
			input:     `null`,
			wantValid: false,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "",
		},
		{
			name:      "empty string",
			input:     `""`,
			wantValid: false,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "",
		},
		{
			name:      "dash sentinel",
			input:     `"-"`,
			wantValid: false,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "-",
		},
		{
			name:      "int64 overflow preserves raw",
			input:     `99999999999999999999.12`,
			wantValid: true,
			wantExact: false,
			wantCents: 0,
			wantRaw:   "99999999999999999999.12",
		},
		{
			name:       "non-numeric string fails",
			input:      `"abc"`,
			shouldFail: true,
		},
		{
			name:       "json object fails",
			input:      `{"a":1}`,
			shouldFail: true,
		},
		{
			name:       "json bool fails",
			input:      `true`,
			shouldFail: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var v siconfi.Valor
			err := json.Unmarshal([]byte(tc.input), &v)
			if tc.shouldFail {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.input, v)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unmarshal(%s): %v", tc.input, err)
			}
			if v.Valid != tc.wantValid || v.ExactCents != tc.wantExact || v.Cents != tc.wantCents || v.Raw != tc.wantRaw {
				t.Fatalf("got %+v, want valid=%v exact=%v cents=%d raw=%q", v, tc.wantValid, tc.wantExact, tc.wantCents, tc.wantRaw)
			}
			if gotCents, ok := v.Int64Cents(); ok != (tc.wantValid && tc.wantExact) || (ok && gotCents != tc.wantCents) {
				t.Fatalf("Int64Cents() = (%d, %v), want (%d, %v)", gotCents, ok, tc.wantCents, tc.wantValid && tc.wantExact)
			}
			if v.String() != tc.wantRaw {
				t.Fatalf("String() = %q, want %q", v.String(), tc.wantRaw)
			}
		})
	}
}
