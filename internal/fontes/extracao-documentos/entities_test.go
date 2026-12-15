package extracaodocumentos

import (
	"reflect"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

func TestExtractEntities(t *testing.T) {
	text := `
TERMO ADITIVO AO CONTRATO Nº 045/2026
Contratante: Banco do Brasil S.A., CNPJ 00.000.000/0001-91.
Contratada: Empresa Alfa Ltda, CNPJ 26.637.142/0001-58 (repetido 26637142000158),
filial alfanumérica 12.abc.345/01de-35 e CNPJ inválido 11.111.111/1111-11 (ignorar).
Raiz isolada 26.637.142 não deve entrar como CNPJ completo.
Representante legal: CPF 123.456.789-09, segundo signatário 98765432100.
CPFs inválidos ou mascarados: 111.111.111-11, ***.456.789-**, 123.456.789-00.
Processo Judicial: 1001051-87.2025.4.01.3201 (e compacto 10004389020265020042).
CNJ inválido: 0000000-00.2025.4.01.3201.
Valores: R$ 1.234.567,89; aditivo de R$500,5; teto de R$ 2,5 milhões;
glosa de -R$ 42,10; parcela de 150,00 reais; repetido R$ 1.234.567,89.
Datas: assinado em 14/12/2026, publicado em 1º de janeiro de 2025 e vigência até 29/02/2024.
Datas inválidas ignoradas: 31/02/2026 e 29/02/2025.
`

	got := ExtractEntities(text)

	wantCNPJs := []identificadores.CNPJ{
		"00000000000191",
		"26637142000158",
		"12ABC34501DE35",
	}
	if !reflect.DeepEqual(got.CNPJs, wantCNPJs) {
		t.Errorf("CNPJs = %v, want %v", got.CNPJs, wantCNPJs)
	}

	wantCPFs := []identificadores.CPF{
		"12345678909",
		"98765432100",
	}
	if !reflect.DeepEqual(got.CPFs, wantCPFs) {
		t.Errorf("CPFs = %v, want %v", got.CPFs, wantCPFs)
	}

	wantCNJs := []identificadores.CNJ{
		"10010518720254013201",
		"10004389020265020042",
	}
	if !reflect.DeepEqual(got.CNJs, wantCNJs) {
		t.Errorf("CNJs = %v, want %v", got.CNJs, wantCNJs)
	}

	wantValores := []MonetaryValue{
		{Raw: "R$ 1.234.567,89", Centavos: 123456789},
		{Raw: "R$500,5", Centavos: 50050},
		{Raw: "R$ 2,5 milhões", Centavos: 250000000},
		{Raw: "-R$ 42,10", Centavos: -4210},
		{Raw: "150,00 reais", Centavos: 15000},
	}
	if !reflect.DeepEqual(got.Valores, wantValores) {
		t.Errorf("Valores = %+v, want %+v", got.Valores, wantValores)
	}

	wantDatas := []DateBR{
		{Raw: "14/12/2026", ISO: "2026-12-14"},
		{Raw: "1º de janeiro de 2025", ISO: "2025-01-01"},
		{Raw: "29/02/2024", ISO: "2024-02-29"},
	}
	if !reflect.DeepEqual(got.Datas, wantDatas) {
		t.Errorf("Datas = %+v, want %+v", got.Datas, wantDatas)
	}
}

func TestExtractEntities_Empty(t *testing.T) {
	got := ExtractEntities("")
	if len(got.CNPJs) != 0 || len(got.CPFs) != 0 || len(got.CNJs) != 0 || len(got.Valores) != 0 || len(got.Datas) != 0 {
		t.Errorf("ExtractEntities(\"\") = %+v, want empty", got)
	}
}
