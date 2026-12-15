package transparenciacgu_test

import (
	"encoding/json"
	"testing"

	transparenciacgu "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-cgu"
)

func TestParseBrazilianCents(t *testing.T) {
	tests := []struct {
		raw     string
		want    int64
		wantErr bool
	}{
		{raw: "1.234,56", want: 123456},
		{raw: "R$ 1.234,56", want: 123456},
		{raw: "  -R$ 500,00 ", want: -50000},
		{raw: "R$ -500,00", want: -50000},
		{raw: "0,01", want: 1},
		{raw: "0,5", want: 50},
		{raw: "1000", want: 100000},
		{raw: "1.000.000", want: 100000000},
		{raw: "12,3400", want: 1234},
		{raw: "", wantErr: true},
		{raw: "12,345", wantErr: true},
		{raw: "12,34,56", wantErr: true},
		{raw: "abc", wantErr: true},
	}

	for _, tc := range tests {
		got, err := transparenciacgu.ParseBrazilianCents(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseBrazilianCents(%q): expected error, got %d", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseBrazilianCents(%q): unexpected error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseBrazilianCents(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestMoneyUnmarshalJSON(t *testing.T) {
	type payload struct {
		A transparenciacgu.Money `json:"a"`
		B transparenciacgu.Money `json:"b"`
		C transparenciacgu.Money `json:"c"`
		D transparenciacgu.Money `json:"d"`
		E transparenciacgu.Money `json:"e"`
		F transparenciacgu.Money `json:"f"`
	}

	raw := `{
		"a": "1.234.567,89",
		"b": 1500.5,
		"c": "2500.75",
		"d": "Sem informação",
		"e": "-",
		"f": null
	}`

	var p payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !p.A.Valid || p.A.Cents != 123456789 || p.A.Raw != "1.234.567,89" {
		t.Fatalf("unexpected A: %+v", p.A)
	}
	if !p.B.Valid || p.B.Cents != 150050 || p.B.Raw != "1500.5" {
		t.Fatalf("unexpected B: %+v", p.B)
	}
	if !p.C.Valid || p.C.Cents != 250075 || p.C.Raw != "2500.75" {
		t.Fatalf("unexpected C: %+v", p.C)
	}
	if p.D.Valid || p.D.Cents != 0 || p.D.Raw != "Sem informação" {
		t.Fatalf("unexpected D: %+v", p.D)
	}
	if p.E.Valid || p.E.Cents != 0 || p.E.Raw != "-" {
		t.Fatalf("unexpected E: %+v", p.E)
	}
	if p.F.Valid || p.F.Cents != 0 || p.F.Raw != "" {
		t.Fatalf("unexpected F: %+v", p.F)
	}
}
