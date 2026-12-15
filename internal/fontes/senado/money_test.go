package senado

import (
	"encoding/json"
	"testing"
)

func TestParseCents(t *testing.T) {
	tests := []struct {
		raw       string
		brazilian bool
		want      int64
		wantErr   bool
	}{
		{raw: "3500.50", want: 350050},
		{raw: "-450.25", want: -45025},
		{raw: "100", want: 10000},
		{raw: "100.5", want: 10050},
		{raw: "0.00", want: 0},
		{raw: "12.3000", want: 1230},
		{raw: "1.234,56", brazilian: true, want: 123456},
		{raw: "-150,25", brazilian: true, want: -15025},
		{raw: "12.345", wantErr: true},
		{raw: "", wantErr: true},
		{raw: "abc", wantErr: true},
		{raw: "1e5", wantErr: true},
	}

	for _, tc := range tests {
		got, err := parseCents(tc.raw, tc.brazilian)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseCents(%q, %v) = %d, want error", tc.raw, tc.brazilian, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseCents(%q, %v) unexpected error: %v", tc.raw, tc.brazilian, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseCents(%q, %v) = %d, want %d", tc.raw, tc.brazilian, got, tc.want)
		}
	}
}

func TestRawNumberUnmarshal(t *testing.T) {
	type box struct {
		A RawNumber `json:"a"`
		B RawNumber `json:"b"`
	}
	var b box
	if err := json.Unmarshal([]byte(`{"a": -450.25, "b": "1234.50"}`), &b); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.A != "-450.25" {
		t.Errorf("A = %q, want %q", b.A, "-450.25")
	}
	if b.B != "1234.50" {
		t.Errorf("B = %q, want %q", b.B, "1234.50")
	}
}
