package identificadores

import (
	"errors"
	"testing"
)

func TestParseCNJ_Valid(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		want          string
		wantFormatted string
		wantSeq       string
		wantDigits    string
		wantYear      string
		wantSegment   string
		wantCourt     string
		wantOrigin    string
	}{
		{
			name:          "federal justice formatted",
			input:         "1001051-87.2025.4.01.3201",
			want:          "10010518720254013201",
			wantFormatted: "1001051-87.2025.4.01.3201",
			wantSeq:       "1001051",
			wantDigits:    "87",
			wantYear:      "2025",
			wantSegment:   "4",
			wantCourt:     "01",
			wantOrigin:    "3201",
		},
		{
			name:          "federal justice unformatted padded",
			input:         "  10010518720254013201  ",
			want:          "10010518720254013201",
			wantFormatted: "1001051-87.2025.4.01.3201",
			wantSeq:       "1001051",
			wantDigits:    "87",
			wantYear:      "2025",
			wantSegment:   "4",
			wantCourt:     "01",
			wantOrigin:    "3201",
		},
		{
			name:          "labor justice",
			input:         "1000438-90.2026.5.02.0042",
			want:          "10004389020265020042",
			wantFormatted: "1000438-90.2026.5.02.0042",
			wantSeq:       "1000438",
			wantDigits:    "90",
			wantYear:      "2026",
			wantSegment:   "5",
			wantCourt:     "02",
			wantOrigin:    "0042",
		},
		{
			name:          "state justice",
			input:         "5064043-74.2025.8.21.7000",
			want:          "50640437420258217000",
			wantFormatted: "5064043-74.2025.8.21.7000",
			wantSeq:       "5064043",
			wantDigits:    "74",
			wantYear:      "2025",
			wantSegment:   "8",
			wantCourt:     "21",
			wantOrigin:    "7000",
		},
		{
			name:          "TSE",
			input:         "0600347-67.2026.6.00.0000",
			want:          "06003476720266000000",
			wantFormatted: "0600347-67.2026.6.00.0000",
			wantSeq:       "0600347",
			wantDigits:    "67",
			wantYear:      "2026",
			wantSegment:   "6",
			wantCourt:     "00",
			wantOrigin:    "0000",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCNJ(tc.input)
			if err != nil {
				t.Fatalf("ParseCNJ(%q) unexpected error: %v", tc.input, err)
			}
			if got.String() != tc.want {
				t.Errorf("String() = %q, want %q", got.String(), tc.want)
			}
			if got.Formatted() != tc.wantFormatted {
				t.Errorf("Formatted() = %q, want %q", got.Formatted(), tc.wantFormatted)
			}
			if got.Sequential() != tc.wantSeq ||
				got.CheckDigits() != tc.wantDigits ||
				got.Year() != tc.wantYear ||
				got.Segment() != tc.wantSegment ||
				got.Court() != tc.wantCourt ||
				got.Origin() != tc.wantOrigin {
				t.Errorf("CNJ components mismatch for %q", got)
			}
			if got.IsZero() {
				t.Errorf("IsZero() = true, want false")
			}
		})
	}
}

func TestParseCNJ_Errors(t *testing.T) {
	for _, empty := range []string{"", "  \t "} {
		if _, err := ParseCNJ(empty); !errors.Is(err, ErrEmpty) {
			t.Errorf("ParseCNJ(%q) = %v, want ErrEmpty", empty, err)
		}
	}

	invalid := []string{
		"1001051-87.2025.4.01.320",   // too short
		"1001051-87.2025.4.01.32011", // too long
		"1001051.87-2025.4.01.3201",  // swapped separators
		"1001051-88.2025.4.01.3201",  // invalid check digits
		"0000100-69.2008.0.00.0000",  // invalid segment 0
		"0000100-41.2008.4.07.0000",  // invalid TRF 07
		"0000100-03.2008.8.00.0000",  // invalid TJ 00
		"AAAAAAA-AA.AAAA.A.AA.AAAA",  // letters
	}
	for _, in := range invalid {
		if _, err := ParseCNJ(in); !errors.Is(err, ErrInvalidCNJ) {
			t.Errorf("ParseCNJ(%q) = %v, want ErrInvalidCNJ", in, err)
		}
	}
}

func TestCNJ_ZeroValue(t *testing.T) {
	var c CNJ
	if !c.IsZero() || c.String() != "" || c.Formatted() != "" ||
		c.Sequential() != "" || c.CheckDigits() != "" ||
		c.Year() != "" || c.Segment() != "" || c.Court() != "" || c.Origin() != "" {
		t.Errorf("unexpected zero CNJ outputs")
	}
}
