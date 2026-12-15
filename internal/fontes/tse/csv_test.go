package tse

import (
	"bytes"
	"io"
	"testing"
)

func TestParseBrazilianCents(t *testing.T) {
	valid := []struct {
		in   string
		want int64
	}{
		{"0", 0},
		{"0,00", 0},
		{"1", 100},
		{"10,5", 1050},
		{"1.234,56", 123456},
		{"1.250.000,50", 125000050},
		{"-1.234,56", -123456},
		{",50", 50},
		{"10,5000", 1050},
		{"19,99", 1999},
	}
	for _, tc := range valid {
		got, err := ParseBrazilianCents(tc.in)
		if err != nil {
			t.Errorf("ParseBrazilianCents(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseBrazilianCents(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"-",
		"abc",
		"10,123",
		"10,1,2",
		"99999999999999999999999999",
	}
	for _, in := range invalid {
		if _, err := ParseBrazilianCents(in); err == nil {
			t.Errorf("ParseBrazilianCents(%q) expected error, got nil", in)
		}
	}
}

func TestCleanField(t *testing.T) {
	sentinels := []string{"", " ", "#NULO", "#NULO#", "#NE", "#NE#", "-1", "-3", "-4", "  -4  "}
	for _, s := range sentinels {
		if got := CleanField(s); got != "" {
			t.Errorf("CleanField(%q) = %q, want empty", s, got)
		}
	}
	if got := CleanField("  JOÃO  "); got != "JOÃO" {
		t.Errorf("CleanField(\"  JOÃO  \") = %q, want %q", got, "JOÃO")
	}
}

func TestClassifyRevenue(t *testing.T) {
	cases := []struct {
		origin string
		source string
		want   RevenueClass
	}{
		{"Recursos de partido político", "Fundo Especial de Financiamento de Campanha", RevenueFEFC},
		{"FEFC", "", RevenueFEFC},
		{"Recursos de partido político", "Fundo Partidário", RevenueFundoPartidario},
		{"Recursos de pessoas físicas", "Outros Recursos", RevenuePessoaFisica},
		{"Financiamento Coletivo", "", RevenuePessoaFisica},
		{"Recursos próprios", "Outros Recursos", RevenueRecursosProprios},
		{"Rendimentos de aplicações financeiras", "Outros Recursos", RevenueOutros},
		{"#NULO#", "-1", RevenueOutros},
	}
	for _, tc := range cases {
		if got := ClassifyRevenue(tc.origin, tc.source); got != tc.want {
			t.Errorf("ClassifyRevenue(%q, %q) = %q, want %q", tc.origin, tc.source, got, tc.want)
		}
	}
}

func TestLatin1ReaderSmallReadsAndNUL(t *testing.T) {
	// "SÃO\x00 PAULO" in Latin-1: S, 0xC3 (Ã), O, 0x00, ' ', P, A, U, L, O
	raw := []byte{'S', 0xC3, 'O', 0x00, ' ', 'P', 'A', 'U', 'L', 'O'}
	r := newLatin1Reader(bytes.NewReader(raw))

	var out []byte
	buf := make([]byte, 1) // 1-byte reads force multi-byte UTF-8 boundary handling
	for {
		n, err := r.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read error: %v", err)
		}
	}
	if got, want := string(out), "SÃO PAULO"; got != want {
		t.Fatalf("decoded = %q, want %q", got, want)
	}
}
