package identificadores

import (
	"errors"
	"testing"
)

func TestParseCPF_Valid(t *testing.T) {
	tests := []struct {
		input         string
		want          string
		wantFormatted string
		wantMasked    string
	}{
		{
			input:         "123.456.789-09",
			want:          "12345678909",
			wantFormatted: "123.456.789-09",
			wantMasked:    "***.456.789-**",
		},
		{
			input:         "  98765432100  ",
			want:          "98765432100",
			wantFormatted: "987.654.321-00",
			wantMasked:    "***.654.321-**",
		},
		{
			input:         "00000019100",
			want:          "00000019100",
			wantFormatted: "000.000.191-00",
			wantMasked:    "***.000.191-**",
		},
	}

	for _, tc := range tests {
		got, status, err := ClassifyCPF(tc.input)
		if err != nil {
			t.Fatalf("ClassifyCPF(%q) unexpected error: %v", tc.input, err)
		}
		if status != CPFValid || status.String() != "valid" {
			t.Errorf("status = %v (%q), want CPFValid", status, status.String())
		}
		if got.String() != tc.want {
			t.Errorf("String() = %q, want %q", got.String(), tc.want)
		}
		if got.Formatted() != tc.wantFormatted {
			t.Errorf("Formatted() = %q, want %q", got.Formatted(), tc.wantFormatted)
		}
		if got.Masked() != tc.wantMasked {
			t.Errorf("Masked() = %q, want %q", got.Masked(), tc.wantMasked)
		}
		if got.IsZero() {
			t.Errorf("IsZero() = true, want false")
		}

		parsed, err := ParseCPF(tc.input)
		if err != nil || parsed != got {
			t.Errorf("ParseCPF(%q) = (%q, %v), want (%q, nil)", tc.input, parsed, err, got)
		}
	}
}

func TestParseCPF_Classification(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantStatus CPFStatus
		wantLabel  string
		wantErr    error
	}{
		{"empty", "", CPFEmpty, "empty", ErrEmpty},
		{"whitespace", "  \t\n ", CPFEmpty, "empty", ErrEmpty},

		{"sentinel -4", "-4", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel -4 padded", "  -4  ", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel -1", "-1", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel -3", "-3", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel #NULO#", "#NULO#", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel #nulo", "#nulo", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel #NE#", "#NE#", CPFSentinel, "sentinel", ErrSentinelCPF},
		{"sentinel #NE", "#NE", CPFSentinel, "sentinel", ErrSentinelCPF},

		{"masked asterisks plain", "***123456**", CPFMasked, "masked", ErrMaskedCPF},
		{"masked asterisks formatted", "***.123.456-**", CPFMasked, "masked", ErrMaskedCPF},
		{"masked bullets", "•••.123.456-••", CPFMasked, "masked", ErrMaskedCPF},
		{"masked X formatted", "XXX.123.456-XX", CPFMasked, "masked", ErrMaskedCPF},
		{"masked x lowercase", "xxx123456xx", CPFMasked, "masked", ErrMaskedCPF},
		{"masked middle", "123.***.***-09", CPFMasked, "masked", ErrMaskedCPF},
		{"masked hashes", "###.###.###-##", CPFMasked, "masked", ErrMaskedCPF},

		{"invalid check digits", "123.456.789-90", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid all zeros", "000.000.000-00", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid all ones", "111.111.111-11", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid short numeric", "123456789", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid non-digits", "alex", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid swapped separators", "987-654-321.00", CPFInvalid, "invalid", ErrInvalidCPF},
		{"invalid spaces inside", "123 456 789 09", CPFInvalid, "invalid", ErrInvalidCPF},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, status, err := ClassifyCPF(tc.input)
			if got != "" {
				t.Errorf("ClassifyCPF(%q) returned non-empty CPF %q", tc.input, got)
			}
			if status != tc.wantStatus || status.String() != tc.wantLabel {
				t.Errorf("status = %v (%q), want %v (%q)", status, status.String(), tc.wantStatus, tc.wantLabel)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}

			if _, err2 := ParseCPF(tc.input); !errors.Is(err2, tc.wantErr) {
				t.Errorf("ParseCPF(%q) err = %v, want %v", tc.input, err2, tc.wantErr)
			}
		})
	}
}

func TestCPF_NamespacedKeyAndZero(t *testing.T) {
	cpf, err := ParseCPF("123.456.789-09")
	if err != nil {
		t.Fatalf("ParseCPF failed: %v", err)
	}

	k1 := cpf.NamespacedKey("tse")
	k2 := cpf.NamespacedKey("tse")
	k3 := cpf.NamespacedKey("camara")

	if len(k1) != 64 {
		t.Errorf("expected 64-char SHA-256 hex digest, got len %d (%q)", len(k1), k1)
	}
	if k1 != k2 {
		t.Errorf("NamespacedKey not deterministic: %q != %q", k1, k2)
	}
	if k1 == k3 {
		t.Errorf("different namespaces produced identical keys: %q", k1)
	}

	var zero CPF
	if !zero.IsZero() || zero.Formatted() != "" || zero.Masked() != "" || zero.NamespacedKey("tse") != "" {
		t.Errorf("unexpected zero CPF behavior")
	}
	if unknown := CPFStatus(99).String(); unknown != "unknown" {
		t.Errorf("CPFStatus(99).String() = %q, want \"unknown\"", unknown)
	}
}
