package identificadores

import (
	"errors"
	"testing"
)

func TestParseIBGE_Valid(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      string
		wantUFCod string
		wantUF    string
		wantCode6 string
	}{
		{"Sao Paulo", "3550308", "3550308", "35", "SP", "355030"},
		{"Brasilia padded", " 5300108 ", "5300108", "53", "DF", "530010"},
		{"Rio de Janeiro", "3304557", "3304557", "33", "RJ", "330455"},
		{"Belo Horizonte (dv 0)", "3106200", "3106200", "31", "MG", "310620"},
		{"Alta Floresta d'Oeste (RO)", "1100015", "1100015", "11", "RO", "110001"},
		{"Porto Alegre (RS)", "4314902", "4314902", "43", "RS", "431490"},
		{"Recife (PE)", "2611606", "2611606", "26", "PE", "261160"},
		{"Boa Esperanca do Norte (MT)", "5101837", "5101837", "51", "MT", "510183"},
		// Official historical IBGE check-digit exceptions:
		{"exception 2201919", "2201919", "2201919", "22", "PI", "220191"},
		{"exception 2201988", "2201988", "2201988", "22", "PI", "220198"},
		{"exception 2202251", "2202251", "2202251", "22", "PI", "220225"},
		{"exception 2611533", "2611533", "2611533", "26", "PE", "261153"},
		{"exception 3117836", "3117836", "3117836", "31", "MG", "311783"},
		{"exception 3152131", "3152131", "3152131", "31", "MG", "315213"},
		{"exception 4305871", "4305871", "4305871", "43", "RS", "430587"},
		{"exception 5203939", "5203939", "5203939", "52", "GO", "520393"},
		{"exception 5203962", "5203962", "5203962", "52", "GO", "520396"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseIBGE(tc.input)
			if err != nil {
				t.Fatalf("ParseIBGE(%q) unexpected error: %v", tc.input, err)
			}
			if got.String() != tc.want {
				t.Errorf("String() = %q, want %q", got.String(), tc.want)
			}
			if got.UFCode() != tc.wantUFCod {
				t.Errorf("UFCode() = %q, want %q", got.UFCode(), tc.wantUFCod)
			}
			if got.UF() != tc.wantUF {
				t.Errorf("UF() = %q, want %q", got.UF(), tc.wantUF)
			}
			if got.Code6() != tc.wantCode6 {
				t.Errorf("Code6() = %q, want %q", got.Code6(), tc.wantCode6)
			}
			if got.IsZero() {
				t.Errorf("IsZero() = true, want false")
			}
		})
	}
}

func TestParseIBGE_Errors(t *testing.T) {
	for _, empty := range []string{"", "   "} {
		if _, err := ParseIBGE(empty); !errors.Is(err, ErrEmpty) {
			t.Errorf("ParseIBGE(%q) = %v, want ErrEmpty", empty, err)
		}
	}

	invalid := []string{
		"355030",   // 6-digit DATASUS code
		"35503081", // 8 digits
		"355030A",  // non-digit
		"35.503-0", // punctuation
		"3400010",  // UF 34 does not exist
		"9900010",  // UF 99 does not exist
		"0000010",  // UF 00 does not exist
		"3500008",  // municipality sequence 0000
		"3550309",  // wrong check digit
		"5300109",  // wrong check digit
		"-4",       // sentinel
	}

	for _, in := range invalid {
		if _, err := ParseIBGE(in); !errors.Is(err, ErrInvalidIBGE) {
			t.Errorf("ParseIBGE(%q) = %v, want ErrInvalidIBGE", in, err)
		}
	}
}

func TestIBGE_ZeroValue(t *testing.T) {
	var m IBGE
	if !m.IsZero() || m.String() != "" || m.UFCode() != "" || m.UF() != "" || m.Code6() != "" {
		t.Errorf("unexpected zero IBGE outputs")
	}
}
