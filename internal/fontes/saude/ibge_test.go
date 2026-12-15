package saude

import (
	"errors"
	"testing"
)

func TestNormalizeUF(t *testing.T) {
	tests := []struct {
		in      string
		code    string
		sigla   string
		wantErr bool
	}{
		{in: "SP", code: "35", sigla: "SP"},
		{in: " sp ", code: "35", sigla: "SP"},
		{in: "35", code: "35", sigla: "SP"},
		{in: "53", code: "53", sigla: "DF"},
		{in: "df", code: "53", sigla: "DF"},
		{in: "", wantErr: true},
		{in: "XX", wantErr: true},
		{in: "99", wantErr: true},
	}

	for _, tc := range tests {
		code, sigla, err := NormalizeUF(tc.in)
		if tc.wantErr {
			if !errors.Is(err, ErrInvalidUF) {
				t.Fatalf("NormalizeUF(%q) err = %v, want ErrInvalidUF", tc.in, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeUF(%q) unexpected error: %v", tc.in, err)
		}
		if code != tc.code || sigla != tc.sigla {
			t.Fatalf("NormalizeUF(%q) = (%q, %q), want (%q, %q)", tc.in, code, sigla, tc.code, tc.sigla)
		}
	}
}

func TestNormalizeIBGE(t *testing.T) {
	tests := []struct {
		in      string
		code6   string
		code7   string
		wantErr bool
	}{
		{in: "3550308", code6: "355030", code7: "3550308"},
		{in: " 355030 ", code6: "355030", code7: ""},
		{in: "2201919", code6: "220191", code7: "2201919"}, // historical exception
		{in: "3550309", wantErr: true},                     // bad check digit
		{in: "9900011", wantErr: true},                     // invalid UF
		{in: "3500004", wantErr: true},                     // zero municipality sequence
		{in: "35503", wantErr: true},                       // too short
		{in: "35503081", wantErr: true},                    // too long
		{in: "35503A8", wantErr: true},                     // non-digit
	}

	for _, tc := range tests {
		c6, c7, err := NormalizeIBGE(tc.in)
		if tc.wantErr {
			if !errors.Is(err, ErrInvalidIBGE) {
				t.Fatalf("NormalizeIBGE(%q) err = %v, want ErrInvalidIBGE", tc.in, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeIBGE(%q) unexpected error: %v", tc.in, err)
		}
		if c6 != tc.code6 || c7 != tc.code7 {
			t.Fatalf("NormalizeIBGE(%q) = (%q, %q), want (%q, %q)", tc.in, c6, c7, tc.code6, tc.code7)
		}
	}
}

func TestIBGE7To6(t *testing.T) {
	got, err := IBGE7To6("3550308")
	if err != nil {
		t.Fatalf("IBGE7To6(3550308) unexpected error: %v", err)
	}
	if got != "355030" {
		t.Fatalf("IBGE7To6(3550308) = %q, want 355030", got)
	}

	if _, err := IBGE7To6("355030"); !errors.Is(err, ErrInvalidIBGE) {
		t.Fatalf("IBGE7To6(355030) err = %v, want ErrInvalidIBGE", err)
	}
}

func TestNormalizeCNES(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "2077485", want: "2077485"},
		{in: " 12345 ", want: "0012345"},
		{in: "1", want: "0000001"},
		{in: "0000000", wantErr: true},
		{in: "", wantErr: true},
		{in: "12345678", wantErr: true},
		{in: "123A5", wantErr: true},
	}

	for _, tc := range tests {
		got, err := NormalizeCNES(tc.in)
		if tc.wantErr {
			if !errors.Is(err, ErrInvalidCNES) {
				t.Fatalf("NormalizeCNES(%q) err = %v, want ErrInvalidCNES", tc.in, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeCNES(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeCNES(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
