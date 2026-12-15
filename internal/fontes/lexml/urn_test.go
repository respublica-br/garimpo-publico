package lexml_test

import (
	"errors"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/lexml"
)

func TestParseURN(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    lexml.URN
		wantStr string
	}{
		{
			name:  "federal law 14133",
			input: "urn:lex:br:federal:lei:2021-04-01;14133",
			want: lexml.URN{
				Raw:          "urn:lex:br:federal:lei:2021-04-01;14133",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "federal",
				DocumentType: "lei",
				Date:         "2021-04-01",
				Number:       "14133",
			},
			wantStr: "urn:lex:br:federal:lei:2021-04-01;14133",
		},
		{
			name:  "federal complementary law",
			input: "urn:lex:br:federal:lei.complementar:2000-05-04;101",
			want: lexml.URN{
				Raw:          "urn:lex:br:federal:lei.complementar:2000-05-04;101",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "federal",
				DocumentType: "lei.complementar",
				Date:         "2000-05-04",
				Number:       "101",
			},
			wantStr: "urn:lex:br:federal:lei.complementar:2000-05-04;101",
		},
		{
			name:  "senado federal resolution",
			input: "urn:lex:br:senado.federal:resolucao:2012-11-28;50",
			want: lexml.URN{
				Raw:          "urn:lex:br:senado.federal:resolucao:2012-11-28;50",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "senado.federal",
				DocumentType: "resolucao",
				Date:         "2012-11-28",
				Number:       "50",
			},
			wantStr: "urn:lex:br:senado.federal:resolucao:2012-11-28;50",
		},
		{
			name:  "stf plenario acordao",
			input: "urn:lex:br:supremo.tribunal.federal;plenario:acordao:2020-04-15;adi-6341",
			want: lexml.URN{
				Raw:          "urn:lex:br:supremo.tribunal.federal;plenario:acordao:2020-04-15;adi-6341",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "supremo.tribunal.federal;plenario",
				DocumentType: "acordao",
				Date:         "2020-04-15",
				Number:       "adi-6341",
			},
			wantStr: "urn:lex:br:supremo.tribunal.federal;plenario:acordao:2020-04-15;adi-6341",
		},
		{
			name:  "state law sao paulo",
			input: "urn:lex:br;sao.paulo:estadual:lei:2021-07-01;17380",
			want: lexml.URN{
				Raw:          "urn:lex:br;sao.paulo:estadual:lei:2021-07-01;17380",
				Country:      "br",
				State:        "sao.paulo",
				Jurisdiction: "br;sao.paulo",
				Sphere:       "estadual",
				Authority:    "estadual",
				DocumentType: "lei",
				Date:         "2021-07-01",
				Number:       "17380",
			},
			wantStr: "urn:lex:br;sao.paulo:estadual:lei:2021-07-01;17380",
		},
		{
			name:  "municipal decree campinas",
			input: "urn:lex:br;sao.paulo;campinas:municipal:decreto:2022-02-01;21900",
			want: lexml.URN{
				Raw:          "urn:lex:br;sao.paulo;campinas:municipal:decreto:2022-02-01;21900",
				Country:      "br",
				State:        "sao.paulo",
				Municipality: "campinas",
				Jurisdiction: "br;sao.paulo;campinas",
				Sphere:       "municipal",
				Authority:    "municipal",
				DocumentType: "decreto",
				Date:         "2022-02-01",
				Number:       "21900",
			},
			wantStr: "urn:lex:br;sao.paulo;campinas:municipal:decreto:2022-02-01;21900",
		},
		{
			name:  "distrito federal law",
			input: "urn:lex:br;distrito.federal:distrital:lei:2012-01-01;4770",
			want: lexml.URN{
				Raw:          "urn:lex:br;distrito.federal:distrital:lei:2012-01-01;4770",
				Country:      "br",
				State:        "distrito.federal",
				Jurisdiction: "br;distrito.federal",
				Sphere:       "distrital",
				Authority:    "distrital",
				DocumentType: "lei",
				Date:         "2012-01-01",
				Number:       "4770",
			},
			wantStr: "urn:lex:br;distrito.federal:distrital:lei:2012-01-01;4770",
		},
		{
			name:  "with version and component and uppercase input",
			input: "  URN:LEX:BR:Federal:Medida.Provisoria:2001-08-24;2200-2@2001-08-24~art1  ",
			want: lexml.URN{
				Raw:          "URN:LEX:BR:Federal:Medida.Provisoria:2001-08-24;2200-2@2001-08-24~art1",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "federal",
				DocumentType: "medida.provisoria",
				Date:         "2001-08-24",
				Number:       "2200-2",
				Version:      "2001-08-24",
				Component:    "art1",
			},
			wantStr: "urn:lex:br:federal:medida.provisoria:2001-08-24;2200-2@2001-08-24~art1",
		},
		{
			name:  "numberless descriptor",
			input: "urn:lex:br:federal:constituicao:1988-10-05",
			want: lexml.URN{
				Raw:          "urn:lex:br:federal:constituicao:1988-10-05",
				Country:      "br",
				Jurisdiction: "br",
				Sphere:       "federal",
				Authority:    "federal",
				DocumentType: "constituicao",
				Date:         "1988-10-05",
			},
			wantStr: "urn:lex:br:federal:constituicao:1988-10-05",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := lexml.ParseURN(tc.input)
			if err != nil {
				t.Fatalf("ParseURN(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("ParseURN(%q) = %+v, want %+v", tc.input, got, tc.want)
			}
			if s := got.String(); s != tc.wantStr {
				t.Errorf("URN.String() = %q, want %q", s, tc.wantStr)
			}
		})
	}
}

func TestParseURNInvalid(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"http://www.lexml.gov.br/urn/urn:lex:br:federal:lei:2021-04-01;14133",
		"urn:isbn:0451450523",
		"urn:lex:br:federal:lei",
		"urn:lex:br:federal:lei:2021-04-01;14133:extra",
		"urn:lex:br::lei:2021-04-01;14133",
		"urn:lex:br:federal::2021-04-01;14133",
		"urn:lex:br:federal:lei:",
		"urn:lex:br:federal:lei:;14133",
		"urn:lex:br:federal:lei:2021-04-01;",
		"urn:lex:br:federal:lei:2021-04-01;14133@",
		"urn:lex:br:federal:lei:2021-04-01;14133~",
		"urn:lex:br;;campinas:municipal:lei:2021-04-01;1",
		"urn:lex:br;sp;campinas;distrito:municipal:lei:2021-04-01;1",
	}

	for _, raw := range invalid {
		t.Run(raw, func(t *testing.T) {
			_, err := lexml.ParseURN(raw)
			if err == nil {
				t.Fatalf("ParseURN(%q) expected error, got nil", raw)
			}
			if !errors.Is(err, lexml.ErrInvalidURN) {
				t.Errorf("ParseURN(%q) error = %v, want ErrInvalidURN", raw, err)
			}
		})
	}
}
