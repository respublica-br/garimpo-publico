package cienciacultura

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseCentsAndFormat(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantCents int64
		wantValid bool
		wantErr   bool
	}{
		{name: "brazilian currency", raw: "R$ 1.234,56", wantCents: 123456, wantValid: true},
		{name: "brazilian negative", raw: "-R$ 500,10", wantCents: -50010, wantValid: true},
		{name: "dot decimal", raw: "1234.56", wantCents: 123456, wantValid: true},
		{name: "dot decimal single frac", raw: "10.5", wantCents: 1050, wantValid: true},
		{name: "large value no float loss", raw: "1234567890123.45", wantCents: 123456789012345, wantValid: true},
		{name: "brazilian thousands no decimal", raw: "1.000", wantCents: 100000, wantValid: true},
		{name: "empty", raw: "   ", wantCents: 0, wantValid: false},
		{name: "sentinel dash", raw: "-", wantCents: 0, wantValid: false},
		{name: "sentinel nulo", raw: "#NULO#", wantCents: 0, wantValid: false},
		{name: "sentinel nao informado", raw: "Não informado", wantCents: 0, wantValid: false},
		{name: "sub-cent error", raw: "10.1234", wantErr: true},
		{name: "invalid letters", raw: "abc", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cents, valid, err := ParseCents(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidMoney) {
					t.Fatalf("expected ErrInvalidMoney for %q, got %v", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if valid != tc.wantValid || cents != tc.wantCents {
				t.Fatalf("ParseCents(%q) = (%d, %v), want (%d, %v)", tc.raw, cents, valid, tc.wantCents, tc.wantValid)
			}
		})
	}

	if got := FormatCents(123456); got != "1234.56" {
		t.Fatalf("FormatCents(123456) = %q, want 1234.56", got)
	}
	if got := FormatCents(-505); got != "-5.05" {
		t.Fatalf("FormatCents(-505) = %q, want -5.05", got)
	}
}

func TestMoneyUnmarshalJSON(t *testing.T) {
	payload := `{
		"num": 19.99,
		"intNum": 250000,
		"brStr": "R$ 150.000,75",
		"dotStr": "999.05",
		"sentinel": "-",
		"nullVal": null
	}`
	var out struct {
		Num      Money `json:"num"`
		IntNum   Money `json:"intNum"`
		BrStr    Money `json:"brStr"`
		DotStr   Money `json:"dotStr"`
		Sentinel Money `json:"sentinel"`
		NullVal  Money `json:"nullVal"`
	}
	if err := json.Unmarshal([]byte(payload), &out); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if out.Num.Cents != 1999 || !out.Num.Valid {
		t.Fatalf("unexpected num: %+v", out.Num)
	}
	if out.IntNum.Cents != 25000000 || !out.IntNum.Valid {
		t.Fatalf("unexpected intNum: %+v", out.IntNum)
	}
	if out.BrStr.Cents != 15000075 || !out.BrStr.Valid {
		t.Fatalf("unexpected brStr: %+v", out.BrStr)
	}
	if out.DotStr.Cents != 99905 || !out.DotStr.Valid {
		t.Fatalf("unexpected dotStr: %+v", out.DotStr)
	}
	if out.Sentinel.Cents != 0 || out.Sentinel.Valid {
		t.Fatalf("unexpected sentinel: %+v", out.Sentinel)
	}
	if out.NullVal.Cents != 0 || out.NullVal.Valid {
		t.Fatalf("unexpected nullVal: %+v", out.NullVal)
	}
}
