package receitacnpj

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func encodeWin1252(t *testing.T, s string) []byte {
	t.Helper()
	b, err := charmap.Windows1252.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatalf("encode Windows-1252 %q: %v", s, err)
	}
	return b
}

func TestStreamPositionalCSV(t *testing.T) {
	// Include UTF-8 BOM + Windows-1252 chars (ação, €) + NUL byte + lazy quote + blank line.
	rawText := "\"00000001\";\"EMPRESA A\x00ÇÃO \u20ac\";\"2062\";\"50\";\"1.000,50\";\"01\";\"\"\n\n\"00000002\";\"CIA \"BETA\" LTDA\";\"2062\";\"49\";\"0,00\";\"05\";\"\"\n"
	encoded := encodeWin1252(t, rawText)
	payload := append([]byte("\xef\xbb\xbf"), encoded...)

	var rows [][]string
	err := streamPositionalCSV(bytes.NewReader(payload), 7, func(rec []string) error {
		cp := make([]string, len(rec))
		copy(cp, rec)
		rows = append(rows, cp)
		return nil
	})
	if err != nil {
		t.Fatalf("streamPositionalCSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0][0] != "00000001" {
		t.Errorf("rows[0][0] = %q, want 00000001 (BOM stripped)", rows[0][0])
	}
	if rows[0][1] != "EMPRESA AÇÃO €" {
		t.Errorf("rows[0][1] = %q, want %q", rows[0][1], "EMPRESA AÇÃO €")
	}
	if rows[1][1] != `CIA "BETA" LTDA` {
		t.Errorf("rows[1][1] = %q, want %q", rows[1][1], `CIA "BETA" LTDA`)
	}

	// Fewer columns than required must fail with ErrMalformedRecord.
	err = streamPositionalCSV(bytes.NewReader([]byte("a;b;c\n")), 7, func(rec []string) error {
		return nil
	})
	if !errors.Is(err, ErrMalformedRecord) {
		t.Fatalf("short row err = %v, want ErrMalformedRecord", err)
	}
}

func TestParseBrazilianCents(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"0,00", 0},
		{"1000,00", 100000},
		{"1.234.567,89", 123456789},
		{"1000", 100000},
		{"10,5", 1050},
		{"10,500", 1050},
		{"-12,34", -1234},
		{"+99,01", 9901},
	}
	for _, tc := range cases {
		got, err := ParseBrazilianCents(tc.in)
		if err != nil {
			t.Errorf("ParseBrazilianCents(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseBrazilianCents(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}

	bad := []string{"", "abc", "10,123", "10,1,2", "-", ","}
	for _, in := range bad {
		if _, err := ParseBrazilianCents(in); !errors.Is(err, ErrInvalidMonetaryValue) {
			t.Errorf("ParseBrazilianCents(%q) err = %v, want ErrInvalidMonetaryValue", in, err)
		}
	}
}

func TestCleanDateAndSplitCNAEs(t *testing.T) {
	if got := cleanDate("00000000"); got != "" {
		t.Errorf("cleanDate(00000000) = %q, want empty", got)
	}
	if got := cleanDate(" 0 "); got != "" {
		t.Errorf("cleanDate(0) = %q, want empty", got)
	}
	if got := cleanDate(" 20240115 "); got != "20240115" {
		t.Errorf("cleanDate(20240115) = %q, want 20240115", got)
	}

	cnaes := splitCNAEs(" 4711302 , , 4712100,6201501 ")
	want := []string{"4711302", "4712100", "6201501"}
	if !slices.Equal(cnaes, want) {
		t.Errorf("splitCNAEs = %v, want %v", cnaes, want)
	}
	if got := splitCNAEs("   "); got != nil {
		t.Errorf("splitCNAEs(blank) = %v, want nil", got)
	}
}
