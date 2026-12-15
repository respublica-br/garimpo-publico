package extracaodocumentos

import (
	"reflect"
	"testing"
)

func TestDetectScripts(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{name: "empty", text: "", want: nil},
		{name: "numbers and punctuation only", text: "123.456/0001-99 — 10,00", want: nil},
		{name: "portuguese latin", text: "Pregão Eletrônico nº 15/2026 — Órgão Público", want: []string{"Latin"}},
		{name: "cyrillic homoglyph attack", text: "Empresa АВС Ltda", want: []string{"Cyrillic", "Latin"}}, // А, В, С are Cyrillic U+0410, U+0412, U+0421
		{name: "greek and latin", text: "Anexo α e β do Contrato", want: []string{"Greek", "Latin"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectScripts(tc.text)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("DetectScripts(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
