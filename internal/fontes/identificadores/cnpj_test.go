package identificadores

import (
	"errors"
	"testing"
)

func TestParseCNPJ_FullNumericAndAlphanumeric(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		want          string
		wantFormatted string
		wantRoot      string
		wantOrder     string
		wantDigits    string
		wantMatriz    bool
		wantAlpha     bool
	}{
		{
			name:          "numeric formatted",
			input:         "26.637.142/0001-58",
			want:          "26637142000158",
			wantFormatted: "26.637.142/0001-58",
			wantRoot:      "26637142",
			wantOrder:     "0001",
			wantDigits:    "58",
			wantMatriz:    true,
			wantAlpha:     false,
		},
		{
			name:          "numeric unformatted with spaces",
			input:         "  74221325000130  ",
			want:          "74221325000130",
			wantFormatted: "74.221.325/0001-30",
			wantRoot:      "74221325",
			wantOrder:     "0001",
			wantDigits:    "30",
			wantMatriz:    true,
			wantAlpha:     false,
		},
		{
			name:          "banco do brasil zero root",
			input:         "00.000.000/0001-91",
			want:          "00000000000191",
			wantFormatted: "00.000.000/0001-91",
			wantRoot:      "00000000",
			wantOrder:     "0001",
			wantDigits:    "91",
			wantMatriz:    true,
			wantAlpha:     false,
		},
		{
			name:          "filial order over 0300",
			input:         "00.360.305/0301-00",
			want:          "00360305030100",
			wantFormatted: "00.360.305/0301-00",
			wantRoot:      "00360305",
			wantOrder:     "0301",
			wantDigits:    "00",
			wantMatriz:    false,
			wantAlpha:     false,
		},
		{
			name:          "alphanumeric formatted uppercase",
			input:         "12.ABC.345/01DE-35",
			want:          "12ABC34501DE35",
			wantFormatted: "12.ABC.345/01DE-35",
			wantRoot:      "12ABC345",
			wantOrder:     "01DE",
			wantDigits:    "35",
			wantMatriz:    false,
			wantAlpha:     true,
		},
		{
			name:          "alphanumeric lowercase normalized to uppercase",
			input:         "19.ja2.ko8/z001-51",
			want:          "19JA2KO8Z00151",
			wantFormatted: "19.JA2.KO8/Z001-51",
			wantRoot:      "19JA2KO8",
			wantOrder:     "Z001",
			wantDigits:    "51",
			wantMatriz:    false,
			wantAlpha:     true,
		},
		{
			name:          "alphanumeric unformatted",
			input:         "SCRCN1NI000130",
			want:          "SCRCN1NI000130",
			wantFormatted: "SC.RCN.1NI/0001-30",
			wantRoot:      "SCRCN1NI",
			wantOrder:     "0001",
			wantDigits:    "30",
			wantMatriz:    true,
			wantAlpha:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCNPJ(tc.input)
			if err != nil {
				t.Fatalf("ParseCNPJ(%q) unexpected error: %v", tc.input, err)
			}
			if got.String() != tc.want {
				t.Errorf("String() = %q, want %q", got.String(), tc.want)
			}
			if got.Formatted() != tc.wantFormatted {
				t.Errorf("Formatted() = %q, want %q", got.Formatted(), tc.wantFormatted)
			}
			if !got.IsFull() || got.IsRoot() || got.IsZero() {
				t.Errorf("unexpected flags: IsFull=%v IsRoot=%v IsZero=%v", got.IsFull(), got.IsRoot(), got.IsZero())
			}
			if got.Root().String() != tc.wantRoot {
				t.Errorf("Root() = %q, want %q", got.Root(), tc.wantRoot)
			}
			if got.Order() != tc.wantOrder {
				t.Errorf("Order() = %q, want %q", got.Order(), tc.wantOrder)
			}
			if got.CheckDigits() != tc.wantDigits {
				t.Errorf("CheckDigits() = %q, want %q", got.CheckDigits(), tc.wantDigits)
			}
			if got.IsMatriz() != tc.wantMatriz {
				t.Errorf("IsMatriz() = %v, want %v", got.IsMatriz(), tc.wantMatriz)
			}
			if got.IsAlphanumeric() != tc.wantAlpha {
				t.Errorf("IsAlphanumeric() = %v, want %v", got.IsAlphanumeric(), tc.wantAlpha)
			}

			full, err := ParseFullCNPJ(tc.input)
			if err != nil || full != got {
				t.Errorf("ParseFullCNPJ(%q) = (%q, %v), want (%q, nil)", tc.input, full, err, got)
			}
		})
	}
}

func TestParseCNPJ_Roots(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		want          string
		wantFormatted string
		wantAlpha     bool
	}{
		{
			name:          "numeric plain root",
			input:         "26637142",
			want:          "26637142",
			wantFormatted: "26.637.142",
			wantAlpha:     false,
		},
		{
			name:          "numeric formatted root",
			input:         " 26.637.142 ",
			want:          "26637142",
			wantFormatted: "26.637.142",
			wantAlpha:     false,
		},
		{
			name:          "zero root (Banco do Brasil)",
			input:         "00.000.000",
			want:          "00000000",
			wantFormatted: "00.000.000",
			wantAlpha:     false,
		},
		{
			name:          "alphanumeric lowercase root",
			input:         "12.abc.345",
			want:          "12ABC345",
			wantFormatted: "12.ABC.345",
			wantAlpha:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCNPJ(tc.input)
			if err != nil {
				t.Fatalf("ParseCNPJ(%q) unexpected error: %v", tc.input, err)
			}
			if got.String() != tc.want {
				t.Errorf("String() = %q, want %q", got.String(), tc.want)
			}
			if got.Formatted() != tc.wantFormatted {
				t.Errorf("Formatted() = %q, want %q", got.Formatted(), tc.wantFormatted)
			}
			if !got.IsRoot() || got.IsFull() || got.IsZero() {
				t.Errorf("unexpected flags: IsRoot=%v IsFull=%v IsZero=%v", got.IsRoot(), got.IsFull(), got.IsZero())
			}
			if got.IsMatriz() {
				t.Errorf("root must not report IsMatriz() == true")
			}
			if got.Order() != "" || got.CheckDigits() != "" {
				t.Errorf("root must return empty Order/CheckDigits, got %q / %q", got.Order(), got.CheckDigits())
			}
			if got.IsAlphanumeric() != tc.wantAlpha {
				t.Errorf("IsAlphanumeric() = %v, want %v", got.IsAlphanumeric(), tc.wantAlpha)
			}
			if got.Root().String() != tc.want {
				t.Errorf("Root() = %q, want %q", got.Root(), tc.want)
			}

			root, err := ParseCNPJRoot(tc.input)
			if err != nil {
				t.Fatalf("ParseCNPJRoot(%q) unexpected error: %v", tc.input, err)
			}
			if root.String() != tc.want || root.Formatted() != tc.wantFormatted || root.IsAlphanumeric() != tc.wantAlpha || root.IsZero() {
				t.Errorf("ParseCNPJRoot mismatch: %+v", root)
			}

			if _, err := ParseFullCNPJ(tc.input); !errors.Is(err, ErrInvalidCNPJ) {
				t.Errorf("ParseFullCNPJ(%q) error = %v, want ErrInvalidCNPJ", tc.input, err)
			}
		})
	}
}

func TestParseCNPJ_Errors(t *testing.T) {
	emptyInputs := []string{"", "   ", "\t\n"}
	for _, in := range emptyInputs {
		if _, err := ParseCNPJ(in); !errors.Is(err, ErrEmpty) {
			t.Errorf("ParseCNPJ(%q) = %v, want ErrEmpty", in, err)
		}
		if _, err := ParseFullCNPJ(in); !errors.Is(err, ErrEmpty) {
			t.Errorf("ParseFullCNPJ(%q) = %v, want ErrEmpty", in, err)
		}
		if _, err := ParseCNPJRoot(in); !errors.Is(err, ErrEmpty) {
			t.Errorf("ParseCNPJRoot(%q) = %v, want ErrEmpty", in, err)
		}
	}

	invalidInputs := []string{
		"123",
		"123456789",
		"12.345678",
		"12-345-678",
		"26.637.142/0000-77",
		"26.637.142/0001-85",
		"WE.0PP.M5F/0001-92",
		"11.111.111/1111-11",
		"26-637-142.0001/58",
		"AAAAAAAAAAAAAA",
		"-4",
		"***123456**",
	}
	for _, in := range invalidInputs {
		if _, err := ParseCNPJ(in); !errors.Is(err, ErrInvalidCNPJ) {
			t.Errorf("ParseCNPJ(%q) = %v, want ErrInvalidCNPJ", in, err)
		}
	}

	if _, err := ParseCNPJRoot("26.637.142/0001-58"); !errors.Is(err, ErrInvalidCNPJ) {
		t.Errorf("ParseCNPJRoot on full CNPJ = %v, want ErrInvalidCNPJ", err)
	}
}

func TestCNPJ_ZeroValue(t *testing.T) {
	var c CNPJ
	if !c.IsZero() || c.IsRoot() || c.IsFull() || c.IsMatriz() || c.IsAlphanumeric() {
		t.Errorf("unexpected zero CNPJ flags")
	}
	if c.Root() != "" || c.Order() != "" || c.CheckDigits() != "" || c.Formatted() != "" || c.String() != "" {
		t.Errorf("unexpected zero CNPJ outputs")
	}

	var r CNPJRoot
	if !r.IsZero() || r.IsAlphanumeric() || r.Formatted() != "" || r.String() != "" {
		t.Errorf("unexpected zero CNPJRoot outputs")
	}
}
