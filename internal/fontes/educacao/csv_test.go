package educacao

import (
	"bytes"
	"strings"
	"testing"
)

func toLatin1(s string) []byte {
	var out []byte
	for _, r := range s {
		if r <= 0xFF {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func TestCSVRowReaderEncodings(t *testing.T) {
	t.Run("UTF-8 with BOM and NUL bytes", func(t *testing.T) {
		raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("NO_MUNICIPIO;SG_UF;OBS\nSão Paulo\x00;SP;Educação\n\nParaná;PR;.\n")...)
		rr, err := newCSVRowReader(bytes.NewReader(raw), EncodingAuto)
		if err != nil {
			t.Fatalf("newCSVRowReader: %v", err)
		}

		row1, ok, err := rr.Next()
		if err != nil || !ok {
			t.Fatalf("row1 ok=%v err=%v", ok, err)
		}
		if got := FirstField(row1, "no_municipio"); got != "São Paulo" {
			t.Fatalf("got %q, want São Paulo", got)
		}
		if got := FirstField(row1, "OBS"); got != "Educação" {
			t.Fatalf("got %q, want Educação", got)
		}

		row2, ok, err := rr.Next()
		if err != nil || !ok {
			t.Fatalf("row2 ok=%v err=%v", ok, err)
		}
		if got := FirstField(row2, "NO_MUNICIPIO"); got != "Paraná" {
			t.Fatalf("got %q, want Paraná", got)
		}
		if got := FirstField(row2, "OBS"); got != "" {
			t.Fatalf("expected sentinel '.' to clean to empty, got %q", got)
		}

		if _, ok, err := rr.Next(); err != nil || ok {
			t.Fatalf("expected EOF, got ok=%v err=%v", ok, err)
		}
	})

	t.Run("ISO-8859-1 and Windows-1252 auto-detected", func(t *testing.T) {
		latin1 := toLatin1("CO_MUNICIPIO;NO_MUNICIPIO;NO_ENTIDADE\r\n3550308;São Paulo;Colégio Conceição\r\n4106902;Curitiba;Escola João XXIII\r\n")
		// Inject Windows-1252 en-dash (0x96) between Escola and Jo.
		latin1 = bytes.Replace(latin1, []byte("Escola "), []byte{'E', 's', 'c', 'o', 'l', 'a', ' ', 0x96, ' '}, 1)

		rr, err := newCSVRowReader(bytes.NewReader(latin1), EncodingAuto)
		if err != nil {
			t.Fatalf("newCSVRowReader: %v", err)
		}

		row1, ok, err := rr.Next()
		if err != nil || !ok {
			t.Fatalf("row1 ok=%v err=%v", ok, err)
		}
		if got := FirstField(row1, "NO_MUNICIPIO"); got != "São Paulo" {
			t.Fatalf("got %q, want São Paulo", got)
		}
		if got := FirstField(row1, "NO_ENTIDADE"); got != "Colégio Conceição" {
			t.Fatalf("got %q, want Colégio Conceição", got)
		}

		row2, ok, err := rr.Next()
		if err != nil || !ok {
			t.Fatalf("row2 ok=%v err=%v", ok, err)
		}
		if got := FirstField(row2, "NO_ENTIDADE"); got != "Escola – João XXIII" {
			t.Fatalf("got %q, want %q", got, "Escola – João XXIII")
		}
	})

	t.Run("explicit Latin1 without trailing newline", func(t *testing.T) {
		latin1 := toLatin1("MUNICIPIO;VALOR\nAmapá;100,00")
		rr, err := newCSVRowReader(bytes.NewReader(latin1), EncodingLatin1)
		if err != nil {
			t.Fatalf("newCSVRowReader: %v", err)
		}
		row, ok, err := rr.Next()
		if err != nil || !ok {
			t.Fatalf("row ok=%v err=%v", ok, err)
		}
		if got := FirstField(row, "MUNICIPIO"); got != "Amapá" {
			t.Fatalf("got %q, want Amapá", got)
		}
	})
}

func TestCleanFieldAndNormalizers(t *testing.T) {
	for _, s := range []string{"", " ", ".", "-", "--", "#NULO#", "#NE#", "N/A", "Sem informação", "Não informado"} {
		if got := CleanField(s); got != "" {
			t.Fatalf("CleanField(%q) = %q, want empty", s, got)
		}
	}
	if got := normalizeCNPJ("46.395.000/0001-39"); got != "46395000000139" {
		t.Fatalf("normalizeCNPJ = %q", got)
	}
	if got := normalizeCodigoIBGE("3550308"); got != "3550308" {
		t.Fatalf("normalizeCodigoIBGE = %q", got)
	}
	if got := parseOptionalInt("125.0"); got != 125 {
		t.Fatalf("parseOptionalInt(125.0) = %d", got)
	}
	if got := strings.TrimSpace(CleanField("  EMEF Teste  ")); got != "EMEF Teste" {
		t.Fatalf("CleanField = %q", got)
	}
}
