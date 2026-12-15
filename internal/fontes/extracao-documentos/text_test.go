package extracaodocumentos

import (
	"errors"
	"testing"
)

func TestExtractTXT(t *testing.T) {
	input := append([]byte{0xEF, 0xBB, 0xBF}, []byte("  Linha 1\r\n\r\n\r\nLinha   2\t\tcom   espaços  \r\n")...)
	got, err := ExtractTXT(input)
	if err != nil {
		t.Fatalf("ExtractTXT unexpected error: %v", err)
	}
	want := "Linha 1\n\nLinha 2 com espaços"
	if got != want {
		t.Errorf("ExtractTXT() = %q, want %q", got, want)
	}

	if _, err := ExtractTXT([]byte{0x00, 0x01, 0x02}); !errors.Is(err, ErrInvalidEncoding) {
		t.Errorf("ExtractTXT(binary) err = %v, want ErrInvalidEncoding", err)
	}
}

func TestExtractHTML(t *testing.T) {
	rawHTML := `<!DOCTYPE html>
<html>
<head>
  <title>Edital 01/2026</title>
  <style>.hidden { display: none; }</style>
  <script>alert("ignore me");</script>
</head>
<body>
  <!-- comentário interno -->
  <h1>Pregão Eletrônico n&ordm; 12/2026</h1>
  <p>Empresa contratada: &Aacute;lfa &amp; Beta Ltda &nbsp; CNPJ 26.637.142/0001-58</p>
  <table>
    <tr><td>Item 1</td><td>R$ 1.250,00</td></tr>
  </table>
  <p>Escaped literal: &lt;script&gt;não executar&lt;/script&gt;</p>
</body>
</html>`

	got, err := ExtractHTML([]byte(rawHTML))
	if err != nil {
		t.Fatalf("ExtractHTML unexpected error: %v", err)
	}

	want := "Edital 01/2026\nPregão Eletrônico nº 12/2026\nEmpresa contratada: Álfa & Beta Ltda CNPJ 26.637.142/0001-58\nItem 1 R$ 1.250,00\nEscaped literal: <script>não executar</script>"
	if got != want {
		t.Errorf("ExtractHTML() =\n%q\nwant:\n%q", got, want)
	}
}

func TestExtractHTML_InvalidUTF8(t *testing.T) {
	if _, err := ExtractHTML([]byte{0xFF, 0xFE, '<', 'p', '>'}); !errors.Is(err, ErrInvalidEncoding) {
		t.Errorf("ExtractHTML(invalid utf8) err = %v, want ErrInvalidEncoding", err)
	}
}
