package precosreferencia_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
	"golang.org/x/text/encoding/charmap"
)

func TestParseMoney(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		wantCentavos   int64
		wantSub        bool
		wantRaw        string
		wantErr        bool
		wantStringText string
	}{
		{name: "br standard", input: "R$ 1.234,56", wantCentavos: 123456, wantStringText: "R$ 1234,56"},
		{name: "br comma no prefix", input: "42,90", wantCentavos: 4290},
		{name: "br single decimal", input: "10,5", wantCentavos: 1050},
		{name: "subcentavo round up", input: "5,899", wantCentavos: 590, wantSub: true, wantRaw: "5,899", wantStringText: "5,899"},
		{name: "subcentavo round down", input: "5,894", wantCentavos: 589, wantSub: true, wantRaw: "5,894"},
		{name: "subcentavo half away from zero", input: "5,895", wantCentavos: 590, wantSub: true, wantRaw: "5,895"},
		{name: "subcentavo trailing zero exact", input: "5,890", wantCentavos: 589, wantSub: false, wantRaw: ""},
		{name: "4 decimals drug unit", input: "0,0145", wantCentavos: 1, wantSub: true, wantRaw: "0,0145"},
		{name: "negative before R$", input: "-R$ 10,50", wantCentavos: -1050, wantStringText: "-R$ 10,50"},
		{name: "negative after R$", input: "R$ -10,505", wantCentavos: -1051, wantSub: true, wantRaw: "R$ -10,505"},
		{name: "dot decimal", input: "123.45", wantCentavos: 12345},
		{name: "dot decimal subcentavo", input: "5.899", wantCentavos: 590, wantSub: true, wantRaw: "5.899"},
		{name: "multi dot thousands", input: "1.234.567", wantCentavos: 123456700},
		{name: "integer", input: "100", wantCentavos: 10000},
		{name: "leading zero", input: ",99", wantCentavos: 99},
		{name: "empty error", input: "   ", wantErr: true},
		{name: "invalid alpha", input: "R$ abc", wantErr: true},
		{name: "trailing comma", input: "10,", wantErr: true},
		{name: "dot after comma", input: "10,5.0", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := precosreferencia.ParseMoney(tc.input)
			if tc.wantErr {
				if !errors.Is(err, precosreferencia.ErrInvalidMoney) {
					t.Fatalf("ParseMoney(%q) err = %v, want ErrInvalidMoney", tc.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseMoney(%q) unexpected err: %v", tc.input, err)
			}
			if got.Centavos != tc.wantCentavos {
				t.Fatalf("ParseMoney(%q).Centavos = %d, want %d", tc.input, got.Centavos, tc.wantCentavos)
			}
			if got.HasSubCentavos != tc.wantSub {
				t.Fatalf("ParseMoney(%q).HasSubCentavos = %v, want %v", tc.input, got.HasSubCentavos, tc.wantSub)
			}
			if got.Raw != tc.wantRaw {
				t.Fatalf("ParseMoney(%q).Raw = %q, want %q", tc.input, got.Raw, tc.wantRaw)
			}
			if tc.wantStringText != "" && got.String() != tc.wantStringText {
				t.Fatalf("ParseMoney(%q).String() = %q, want %q", tc.input, got.String(), tc.wantStringText)
			}
		})
	}
}

func TestParseOptionalMoneyAndFloatBR(t *testing.T) {
	for _, empty := range []string{"", " ", "-", "--", "N/A", "NI", "Não se aplica", "*"} {
		m, err := precosreferencia.ParseOptionalMoney(empty)
		if err != nil || m != nil {
			t.Fatalf("ParseOptionalMoney(%q) = (%v, %v), want (nil, nil)", empty, m, err)
		}
	}

	m, err := precosreferencia.ParseOptionalMoney("12,34")
	if err != nil || m == nil || m.Centavos != 1234 {
		t.Fatalf("ParseOptionalMoney(12,34) = (%v, %v)", m, err)
	}

	qty, err := precosreferencia.ParseFloatBR("1.250,5")
	if err != nil || qty != 1250.5 {
		t.Fatalf("ParseFloatBR = (%v, %v), want 1250.5", qty, err)
	}
}

func TestCSVReaderUTF8BOMAndComma(t *testing.T) {
	input := "\xEF\xBB\xBFCódigo,Descrição,Preço\n1,Álcool Etílico,\"5,899\"\n\n2,Gasolina,\"6,12\"\n"
	cr, err := precosreferencia.NewCSVReader(strings.NewReader(input))
	if err != nil {
		t.Fatalf("NewCSVReader: %v", err)
	}
	if cr.Delimiter() != ',' {
		t.Fatalf("Delimiter = %q, want ','", cr.Delimiter())
	}
	hm := cr.HeaderMap()
	if idx := hm.Find("codigo"); idx != 0 {
		t.Fatalf("codigo idx = %d, want 0", idx)
	}

	var rows [][]string
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		rows = append(rows, rec)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if hm.Value(rows[0], "descricao") != "Álcool Etílico" {
		t.Fatalf("got %q, want Álcool Etílico", hm.Value(rows[0], "descricao"))
	}
}

func TestCSVReaderLatin1DelayedDetectionAndPreamble(t *testing.T) {
	// First lines are pure ASCII, then Latin-1 accented bytes appear on data rows.
	utf8Text := "TABELA DE PRECOS\nAtualizado em 2026, fonte oficial\n\nCODIGO;DESCRICAO;MUNICIPIO\n100;Cimento Portland;São Paulo\n101;Aço CA-50;Goiânia\n"
	latin1Bytes, err := charmap.Windows1252.NewEncoder().Bytes([]byte(utf8Text))
	if err != nil {
		t.Fatalf("encode windows-1252: %v", err)
	}

	var preamble []string
	cr, err := precosreferencia.NewCSVReader(
		bytes.NewReader(latin1Bytes),
		precosreferencia.WithHeaderMatcher(func(_ string, fields []string) bool {
			hm := precosreferencia.NewHeaderMap(fields)
			return hm.Find("codigo") >= 0 && hm.Find("descricao") >= 0
		}),
		precosreferencia.WithPreambleHandler(func(line string) {
			preamble = append(preamble, line)
		}),
	)
	if err != nil {
		t.Fatalf("NewCSVReader: %v", err)
	}
	if cr.Delimiter() != ';' {
		t.Fatalf("Delimiter = %q, want ';'", cr.Delimiter())
	}
	if len(preamble) != 2 {
		t.Fatalf("got %d preamble lines, want 2: %v", len(preamble), preamble)
	}

	rec1, err := cr.Read()
	if err != nil {
		t.Fatalf("Read 1: %v", err)
	}
	rec2, err := cr.Read()
	if err != nil {
		t.Fatalf("Read 2: %v", err)
	}
	hm := cr.HeaderMap()
	if got := hm.Value(rec1, "municipio"); got != "São Paulo" {
		t.Fatalf("rec1 municipio = %q, want São Paulo", got)
	}
	if got := hm.Value(rec2, "descricao"); got != "Aço CA-50" {
		t.Fatalf("rec2 descricao = %q, want Aço CA-50", got)
	}
}
