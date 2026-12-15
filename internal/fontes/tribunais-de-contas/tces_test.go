package tces

import (
	"errors"
	"testing"
)

func TestCatalogLookupAndByUF(t *testing.T) {
	catalog := Catalog()
	if len(catalog) == 0 {
		t.Fatal("Catalog() returned empty slice")
	}

	// Ensure Catalog returns defensive copies.
	orig := catalog[0].Code
	catalog[0].Code = "MUTATED"
	fresh := Catalog()
	if fresh[0].Code != orig {
		t.Fatalf("Catalog() did not return defensive copy: got %q want %q", fresh[0].Code, orig)
	}

	rs, ok := Lookup("tcers")
	if !ok {
		t.Fatal("Lookup(\"tcers\") failed")
	}
	if rs.Code != "TCE-RS" || !rs.Implemented || rs.Status != CoveragePartial {
		t.Fatalf("unexpected TCE-RS CoverageInfo: %+v", rs)
	}
	if !rs.SupportsBulkCollection() {
		t.Fatal("TCE-RS should support bulk collection")
	}
	if !rs.HasGap() {
		t.Fatal("TCE-RS is CoveragePartial (licitações/contratos only) so HasGap() should be true")
	}

	rs2, ok := Lookup("tce-rs")
	if !ok || rs2.Code != "TCE-RS" {
		t.Fatalf("Lookup(\"tce-rs\") failed: %+v, %v", rs2, ok)
	}

	if _, ok := Lookup("TCE-XX"); ok {
		t.Fatal("expected unknown court lookup to fail")
	}

	sp := ByUF("sp")
	if len(sp) != 2 {
		t.Fatalf("ByUF(\"sp\") len = %d, want 2 (TCE-SP and TCM-SP)", len(sp))
	}

	ba := ByUF("BA")
	if len(ba) != 1 || ba[0].Code != "TCM-BA" || ba[0].Status != CoverageUnavailable {
		t.Fatalf("unexpected ByUF(\"BA\"): %+v", ba)
	}
	if ba[0].SupportsBulkCollection() {
		t.Fatal("TCM-BA (CAPTCHA) must not report SupportsBulkCollection() == true")
	}
	if ba[0].LAIPath == "" {
		t.Fatal("TCM-BA should document LAIPath")
	}

	summary := Summarize(fresh)
	if summary.TotalTribunals != len(fresh) {
		t.Fatalf("summary.TotalTribunals = %d, want %d", summary.TotalTribunals, len(fresh))
	}
	if summary.Implemented != 1 {
		t.Fatalf("summary.Implemented = %d, want 1", summary.Implemented)
	}
	if summary.Unavailable == 0 || summary.NotApplicable != 1 {
		t.Fatalf("unexpected summary breakdown: %+v", summary)
	}
}

func TestParseCentavos(t *testing.T) {
	tests := []struct {
		raw  string
		want int64
	}{
		{"0", 0},
		{"0,00", 0},
		{"100", 10000},
		{"1.234,56", 123456},
		{"R$ 1.234,56", 123456},
		{"-R$ 50,5", -5050},
		{"R$ -10,25", -1025},
		{"1234.56", 123456},
		{"1.234.567", 123456700},
		{"5,899", 590},
		{"5,894", 589},
		{",50", 50},
	}

	for _, tc := range tests {
		got, err := ParseCentavos(tc.raw)
		if err != nil {
			t.Fatalf("ParseCentavos(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ParseCentavos(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	invalid := []string{"", "   ", "R$", "abc", "1,2,3", "1,2.3", "99999999999999999999"}
	for _, raw := range invalid {
		if _, err := ParseCentavos(raw); !errors.Is(err, ErrInvalidMoney) {
			t.Fatalf("ParseCentavos(%q) err = %v, want ErrInvalidMoney", raw, err)
		}
	}
}

func TestParseOptionalCentavos(t *testing.T) {
	for _, empty := range []string{"", "  ", "-", "NULL", "n/a"} {
		cents, ok, err := ParseOptionalCentavos(empty)
		if err != nil || ok || cents != 0 {
			t.Fatalf("ParseOptionalCentavos(%q) = (%d, %v, %v), want (0, false, nil)", empty, cents, ok, err)
		}
	}

	cents, ok, err := ParseOptionalCentavos("0,00")
	if err != nil || !ok || cents != 0 {
		t.Fatalf("ParseOptionalCentavos(\"0,00\") = (%d, %v, %v), want (0, true, nil)", cents, ok, err)
	}
}
