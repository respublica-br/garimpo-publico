package transparenciamunicipal

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestValidateCodigoIBGEAndUF(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		input string
		want  string
		uf    string
		hasUF bool
	}{
		{input: "3550308", want: "3550308", uf: "SP", hasUF: true},
		{input: " 4205407 ", want: "4205407", uf: "SC", hasUF: true},
		{input: "5300108", want: "5300108", uf: "DF", hasUF: true},
		{input: "9999999", want: "9999999", uf: "", hasUF: false},
	}

	for _, tc := range validCases {
		got, err := ValidateCodigoIBGE(tc.input)
		if err != nil {
			t.Fatalf("ValidateCodigoIBGE(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("ValidateCodigoIBGE(%q) = %q, want %q", tc.input, got, tc.want)
		}
		uf, ok := UFDoCodigoIBGE(tc.input)
		if ok != tc.hasUF || uf != tc.uf {
			t.Fatalf("UFDoCodigoIBGE(%q) = (%q, %v), want (%q, %v)", tc.input, uf, ok, tc.uf, tc.hasUF)
		}
	}

	invalidCases := []string{"", "355030", "35503089", "355030A", "0000000", "35.5030"}
	for _, input := range invalidCases {
		if _, err := ValidateCodigoIBGE(input); !errors.Is(err, ErrInvalidCodigoIBGE) {
			t.Fatalf("ValidateCodigoIBGE(%q) error = %v, want ErrInvalidCodigoIBGE", input, err)
		}
	}
}

func TestDiretorioMunicipalAndAvaliarCobertura(t *testing.T) {
	t.Parallel()

	dir := NewDiretorioMunicipal()

	entries := []InstanciaMunicipal{
		{
			CodigoIBGE:        "3550308",
			Municipio:         "São Paulo",
			Casa:              "camara",
			Fornecedor:        FornecedorSAPL,
			BaseURL:           "https://sapl.saopaulo.sp.leg.br/",
			StatusCobertura:   CoberturaConfirmada,
			ModulosSuportados: []string{"parlamentares", "materias", "sessoes"},
			VerificadoEm:      "2026-12-14",
		},
		{
			CodigoIBGE:      "4205407",
			Municipio:       "Florianópolis",
			Casa:            "prefeitura",
			Fornecedor:      FornecedorIPM,
			BaseURL:         "https://florianopolis.atende.net/transparencia/",
			StatusCobertura: CoberturaParcial,
		},
		{
			CodigoIBGE:      "5208707",
			Municipio:       "Goiânia",
			Casa:            "prefeitura",
			Fornecedor:      FornecedorProprio,
			BaseURL:         "https://acessoainformacao.goiania.go.gov.br",
			StatusCobertura: CoberturaBloqueada,
			Observacao:      "HTTP 403 automatizado; requer acesso formal via LAI",
		},
		{
			CodigoIBGE:      "4106902",
			Municipio:       "Curitiba",
			Casa:            "camara",
			Fornecedor:      FornecedorSAPL,
			StatusCobertura: CoberturaIndisponivel,
		},
	}

	for _, e := range entries {
		if err := dir.Registrar(e); err != nil {
			t.Fatalf("Registrar(%s) unexpected error: %v", e.CodigoIBGE, err)
		}
	}

	// Update existing entry with same CodigoIBGE + Fornecedor + Casa.
	if err := dir.Registrar(InstanciaMunicipal{
		CodigoIBGE:      "4205407",
		Municipio:       "Florianópolis",
		Casa:            "prefeitura",
		Fornecedor:      FornecedorIPM,
		BaseURL:         "https://florianopolis.atende.net/transparencia",
		StatusCobertura: CoberturaConfirmada,
	}); err != nil {
		t.Fatalf("Registrar update error: %v", err)
	}

	gotSC := dir.ListarPorUF("sc")
	if len(gotSC) != 1 || gotSC[0].StatusCobertura != CoberturaConfirmada || gotSC[0].UF != "SC" {
		t.Fatalf("ListarPorUF(sc) = %+v", gotSC)
	}

	gotSAPL := dir.ListarPorFornecedor(FornecedorSAPL)
	if len(gotSAPL) != 2 || gotSAPL[0].CodigoIBGE != "3550308" || gotSAPL[1].CodigoIBGE != "4106902" {
		t.Fatalf("ListarPorFornecedor(sapl) = %+v", gotSAPL)
	}

	spInst, ok, err := dir.BuscarPorIBGEFornecedor("3550308", FornecedorSAPL)
	if err != nil || !ok || spInst.BaseURL != "https://sapl.saopaulo.sp.leg.br" {
		t.Fatalf("BuscarPorIBGEFornecedor = (%+v, %v, %v)", spInst, ok, err)
	}

	// Evaluate coverage against targets including one unmapped IBGE code ("2927408" Salvador/BA)
	// and a duplicate target to test deduplication.
	rel, err := dir.AvaliarCobertura([]string{"3550308", "4205407", "5208707", "4106902", "2927408", "3550308"})
	if err != nil {
		t.Fatalf("AvaliarCobertura error: %v", err)
	}

	if rel.TotalAlvos != 5 {
		t.Fatalf("TotalAlvos = %d, want 5", rel.TotalAlvos)
	}
	if len(rel.Confirmados) != 2 {
		t.Fatalf("Confirmados = %v, want 2 codes", rel.Confirmados)
	}
	if len(rel.Bloqueados) != 1 || rel.Bloqueados[0] != "5208707" {
		t.Fatalf("Bloqueados = %v, want [5208707]", rel.Bloqueados)
	}
	if len(rel.Indisponiveis) != 1 || rel.Indisponiveis[0] != "4106902" {
		t.Fatalf("Indisponiveis = %v, want [4106902]", rel.Indisponiveis)
	}
	if len(rel.SemRegistro) != 1 || rel.SemRegistro[0] != "2927408" {
		t.Fatalf("SemRegistro = %v, want [2927408]", rel.SemRegistro)
	}
	if rel.PorFornecedor[FornecedorSAPL] != 2 || rel.PorFornecedor[FornecedorIPM] != 1 {
		t.Fatalf("PorFornecedor = %+v", rel.PorFornecedor)
	}
}

func TestDiretorioRegistrarValidation(t *testing.T) {
	t.Parallel()

	dir := NewDiretorioMunicipal()
	if err := dir.Registrar(InstanciaMunicipal{
		CodigoIBGE:      "3550308",
		Fornecedor:      FornecedorFiorilli,
		StatusCobertura: CoberturaConfirmada, // Missing BaseURL
	}); !errors.Is(err, ErrInvalidParams) && !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected validation error for missing BaseURL, got %v", err)
	}

	if err := dir.Registrar(InstanciaMunicipal{
		CodigoIBGE:      "3550308",
		Fornecedor:      Fornecedor("desconhecido"),
		BaseURL:         "https://example.gov.br",
		StatusCobertura: CoberturaNaoVerificada,
	}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for unknown fornecedor, got %v", err)
	}
}

func TestContratosDespesasValidationAndCobertura(t *testing.T) {
	t.Parallel()

	contrato := ContratoMunicipal{
		CodigoIBGE:           "3541406", // Presidente Prudente/SP or Potim/SP
		Municipio:            "Potim",
		UF:                   "SP",
		FornecedorPortal:     FornecedorFiorilli,
		IDContrato:           "CT-2026-001",
		Numero:               "001/2026",
		Ano:                  2026,
		Objeto:               "Aquisição de merenda escolar",
		NomeContratado:       "Distribuidora Vale Ltda",
		DocumentoContratado:  "12345678000199",
		ValorInicialCentavos: 15000000,
		ValorAtualCentavos:   15000000,
		DataAssinatura:       "2026-02-10",
		SourceURL:            "https://transparencia.potim.sp.gov.br/transparencia/versaoJson/DadosAbertos/",
	}
	if err := contrato.Validate(); err != nil {
		t.Fatalf("contrato.Validate() error: %v", err)
	}

	rawContrato, err := json.Marshal(contrato)
	if err != nil {
		t.Fatalf("json.Marshal(contrato) error: %v", err)
	}
	var decodedContrato ContratoMunicipal
	if err := json.Unmarshal(rawContrato, &decodedContrato); err != nil {
		t.Fatalf("json.Unmarshal(contrato) error: %v", err)
	}
	if decodedContrato.CodigoIBGE != "3541406" || decodedContrato.ValorInicialCentavos != 15000000 {
		t.Fatalf("round-trip contrato mismatch: %+v", decodedContrato)
	}

	despesa := DespesaMunicipal{
		CodigoIBGE:             "4204202",
		Municipio:              "Chapecó",
		UF:                     "SC",
		FornecedorPortal:       FornecedorBetha,
		IDDespesa:              "EMP-99",
		Exercicio:              2026,
		NumeroEmpenho:          "99/2026",
		Fase:                   "pagamento",
		Data:                   "2026-03-01",
		NomeFavorecido:         "Fornecedor Sul S.A.",
		ValorEmpenhadoCentavos: 500000,
		ValorLiquidadoCentavos: 500000,
		ValorPagoCentavos:      500000,
	}
	if err := despesa.Validate(); err != nil {
		t.Fatalf("despesa.Validate() error: %v", err)
	}

	invalidContrato := ContratoMunicipal{CodigoIBGE: "123", IDContrato: "1"}
	if err := invalidContrato.Validate(); !errors.Is(err, ErrInvalidCodigoIBGE) {
		t.Fatalf("invalidContrato.Validate() = %v, want ErrInvalidCodigoIBGE", err)
	}

	invalidDespesa := DespesaMunicipal{CodigoIBGE: "4204202", Exercicio: 0, NumeroEmpenho: "1"}
	if err := invalidDespesa.Validate(); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("invalidDespesa.Validate() = %v, want ErrInvalidParams", err)
	}

	covContratos, err := AvaliarCoberturaContratos(
		[]string{"3541406", "4204202"},
		[]ContratoMunicipal{
			contrato,
			{CodigoIBGE: "3550308", IDContrato: "extra-1", Numero: "2/2026", Ano: 2026},
			{CodigoIBGE: "", IDContrato: "sem-ibge"},
		},
	)
	if err != nil {
		t.Fatalf("AvaliarCoberturaContratos error: %v", err)
	}
	if len(covContratos.Cobertos) != 1 || covContratos.Cobertos[0] != "3541406" {
		t.Fatalf("Cobertos = %v, want [3541406]", covContratos.Cobertos)
	}
	if len(covContratos.Descobertos) != 1 || covContratos.Descobertos[0] != "4204202" {
		t.Fatalf("Descobertos = %v, want [4204202]", covContratos.Descobertos)
	}
	if len(covContratos.ExtrasForaAlvo) != 1 || covContratos.ExtrasForaAlvo[0] != "3550308" {
		t.Fatalf("ExtrasForaAlvo = %v, want [3550308]", covContratos.ExtrasForaAlvo)
	}
	if covContratos.RegistrosSemCodigo != 1 {
		t.Fatalf("RegistrosSemCodigo = %d, want 1", covContratos.RegistrosSemCodigo)
	}

	covDespesas, err := AvaliarCoberturaDespesas([]string{"4204202", "3541406"}, []DespesaMunicipal{despesa})
	if err != nil {
		t.Fatalf("AvaliarCoberturaDespesas error: %v", err)
	}
	if covDespesas.ContagemPorCodigo["4204202"] != 1 || len(covDespesas.Descobertos) != 1 {
		t.Fatalf("covDespesas = %+v", covDespesas)
	}
}
