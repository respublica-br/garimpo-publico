package identificadores

import "testing"

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		{"spaces and punctuation only", "   --- ... / ,  ", ""},
		{"simple lowercase", "joão da silva", "JOAO DA SILVA"},
		{"uppercase portuguese", "JOSÉ ANTÔNIO CORRÊA DE SÁ", "JOSE ANTONIO CORREA DE SA"},
		{"cedilla and tilde", "Conceição & Ação Social — S/A", "CONCEICAO ACAO SOCIAL S A"},
		{"extra whitespace and tabs", "  Maria\t\tde   Lourdes\nSouza  ", "MARIA DE LOURDES SOUZA"},
		{"company suffixes and punctuation", "Empresa Alpha-Beta, Ltda. (ME)", "EMPRESA ALPHA BETA LTDA ME"},
		{"apostrophe and hyphen", "Pedro D'Ávila-Junior", "PEDRO D AVILA JUNIOR"},
		{"digits and ordinals", "1º Tabelionato de Notas — 2ª Vara", "1 TABELIONATO DE NOTAS 2 VARA"},
		{"nfd combining marks", "Joa\u0303o da Conceic\u0327a\u0303o", "JOAO DA CONCEICAO"},
		{"ligatures and latin extended", "Ægir Œuvre Straße Łódź", "AEGIR OEUVRE STRASSE LODZ"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeName(tc.input)
			if got != tc.want {
				t.Errorf("NormalizeName(%q) = %q, want %q", tc.input, got, tc.want)
			}
			// Idempotence check
			if again := NormalizeName(got); again != got {
				t.Errorf("NormalizeName is not idempotent: NormalizeName(%q) = %q", got, again)
			}
		})
	}
}
