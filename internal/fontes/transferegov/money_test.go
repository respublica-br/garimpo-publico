package transferegov_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
)

func TestParseMoneyAndUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name      string
		jsonInput string
		wantCents int64
		wantValid bool
		wantErr   bool
	}{
		{name: "json integer", jsonInput: `1500`, wantCents: 150000, wantValid: true},
		{name: "json float exact", jsonInput: `19.99`, wantCents: 1999, wantValid: true},
		{name: "json large exact", jsonInput: `1000000.05`, wantCents: 100000005, wantValid: true},
		{name: "json negative", jsonInput: `-42.10`, wantCents: -4210, wantValid: true},
		{name: "br string", jsonInput: `"1.234,56"`, wantCents: 123456, wantValid: true},
		{name: "br currency string", jsonInput: `"R$ 2.500,00"`, wantCents: 250000, wantValid: true},
		{name: "br negative string", jsonInput: `"-R$ 500,05"`, wantCents: -50005, wantValid: true},
		{name: "dot decimal string", jsonInput: `"1234.56"`, wantCents: 123456, wantValid: true},
		{name: "dot one digit frac", jsonInput: `"10.5"`, wantCents: 1050, wantValid: true},
		{name: "zero string", jsonInput: `"0,00"`, wantCents: 0, wantValid: true},
		{name: "null", jsonInput: `null`, wantCents: 0, wantValid: false},
		{name: "empty string", jsonInput: `""`, wantCents: 0, wantValid: false},
		{name: "dash sentinel", jsonInput: `"-"`, wantCents: 0, wantValid: false},
		{name: "nao informado sentinel", jsonInput: `"Não informado"`, wantCents: 0, wantValid: false},
		{name: "sem informacao sentinel", jsonInput: `"Sem informação"`, wantCents: 0, wantValid: false},
		{name: "br thousands no decimals", jsonInput: `"10.000"`, wantCents: 1000000, wantValid: true},
		{name: "subcent br comma non-zero", jsonInput: `"10,123"`, wantErr: true},
		{name: "subcent json number non-zero", jsonInput: `10.123`, wantErr: true},
		{name: "subcent 4-digit non-zero", jsonInput: `"10.1234"`, wantErr: true},
		{name: "subcent trailing zero ok", jsonInput: `"10.1200"`, wantCents: 1012, wantValid: true},
		{name: "overflow", jsonInput: `"99999999999999999999.00"`, wantErr: true},
		{name: "boolean rejected", jsonInput: `true`, wantErr: true},
		{name: "object rejected", jsonInput: `{"a":1}`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var m transferegov.Money
			err := json.Unmarshal([]byte(tc.jsonInput), &m)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.jsonInput, m)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.jsonInput, err)
			}
			if m.Valid != tc.wantValid || m.Cents != tc.wantCents {
				t.Fatalf("got Valid=%v Cents=%d, want Valid=%v Cents=%d", m.Valid, m.Cents, tc.wantValid, tc.wantCents)
			}
		})
	}
}

func TestMoneyHelpersAndFormat(t *testing.T) {
	c1, err := transferegov.ParseBrazilianCents("1.000,00")
	if err != nil || c1 != 100000 {
		t.Fatalf("ParseBrazilianCents got (%d, %v), want (100000, nil)", c1, err)
	}
	c2, err := transferegov.ParseDecimalCents("1000.05")
	if err != nil || c2 != 100005 {
		t.Fatalf("ParseDecimalCents got (%d, %v), want (100005, nil)", c2, err)
	}
	if got := transferegov.FormatCents(-123405); got != "-1234.05" {
		t.Fatalf("FormatCents(-123405) = %q, want -1234.05", got)
	}
	m := transferegov.Money{Cents: 25099, Valid: true}
	if m.String() != "250.99" {
		t.Fatalf("Money.String() = %q, want 250.99", m.String())
	}
	if (transferegov.Money{}).String() != "" {
		t.Fatalf("invalid Money.String() should be empty")
	}
	if _, err := transferegov.ParseMoney("abc"); err == nil || !strings.Contains(err.Error(), "transferegov") {
		t.Fatalf("expected transferegov error for invalid string, got %v", err)
	}
}
