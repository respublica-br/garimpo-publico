package educacao

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func TestParseFNDERepassesPNAEPNATEPDDE(t *testing.T) {
	t.Run("PNAE Latin-1 CSV", func(t *testing.T) {
		csvData := toLatin1(strings.Join([]string{
			"ANO;MES;PARCELA;DT_PAGAMENTO;ORDEM_BANCARIA;SG_UF;CO_MUNICIPIO_IBGE;NO_MUNICIPIO;NU_CNPJ;NO_ENTIDADE;ESFERA_GOVERNO;MODALIDADE_ENSINO;VL_REPASSE",
			"2024;03;02;15/03/2024;2024OB001234;SP;3550308;São Paulo;46.395.000/0001-39;Prefeitura Municipal de São Paulo;MUNICIPAL;FUNDAMENTAL;1.234.567,89",
		}, "\n"))

		var out []RepasseFNDE
		err := ParseFNDERepassesCSV(strings.NewReader(string(csvData)), ProgramaPNAE, ParseOptions{
			Encoding:  EncodingLatin1,
			SourceURL: "https://example.test/pnae.csv",
		}, func(r RepasseFNDE) error {
			out = append(out, r)
			return nil
		})
		if err != nil {
			t.Fatalf("ParseFNDERepassesCSV PNAE: %v", err)
		}
		if len(out) != 1 {
			t.Fatalf("got %d records, want 1", len(out))
		}
		r := out[0]
		if r.Programa != ProgramaPNAE || r.Ano != 2024 || r.Mes != 3 || r.CNPJ != "46395000000139" {
			t.Fatalf("unexpected PNAE fields: %+v", r)
		}
		if r.ValorCents != 123456789 || r.ValorRaw != "1.234.567,89" {
			t.Fatalf("unexpected valor: %d (%q)", r.ValorCents, r.ValorRaw)
		}
		if r.Proveniencia.Fonte != "FNDE" || r.Proveniencia.Conjunto != "PNAE" || r.Proveniencia.SourceURL != "https://example.test/pnae.csv" {
			t.Fatalf("unexpected provenance: %+v", r.Proveniencia)
		}
	})

	t.Run("PDDE custeio and capital fallback sum", func(t *testing.T) {
		csvData := strings.Join([]string{
			"AN_EXERCICIO;SG_UF;CO_MUNICIPIO_IBGE;NO_MUNICIPIO;CO_ESCOLA;NO_ESCOLA;CNPJ_UEX;NO_UEX;DESTINACAO;VL_CUSTEIO;VL_CAPITAL",
			"2024;MG;3106200;Belo Horizonte;31000010;EM Professora Maria;12.345.678/0001-90;Caixa Escolar Maria;PDDE Básico;10.000,50;2.500,25",
		}, "\n")

		var out []RepasseFNDE
		err := ParseFNDERepassesCSV(strings.NewReader(csvData), ProgramaPDDE, ParseOptions{}, func(r RepasseFNDE) error {
			out = append(out, r)
			return nil
		})
		if err != nil {
			t.Fatalf("ParseFNDERepassesCSV PDDE: %v", err)
		}
		if len(out) != 1 {
			t.Fatalf("got %d records, want 1", len(out))
		}
		r := out[0]
		if r.CodigoINEP != "31000010" || r.Escola != "EM Professora Maria" {
			t.Fatalf("unexpected school fields: %+v", r)
		}
		if r.ValorCusteioCents != 1000050 || r.ValorCapitalCents != 250025 || r.ValorCents != 1250075 {
			t.Fatalf("unexpected centavos: custeio=%d capital=%d total=%d", r.ValorCusteioCents, r.ValorCapitalCents, r.ValorCents)
		}
	})

	t.Run("invalid money returns ErrInvalidMoney", func(t *testing.T) {
		csvData := "ANO;UF;MUNICIPIO;VL_REPASSE\n2024;SP;São Paulo;10,123\n"
		err := ParseFNDERepassesCSV(strings.NewReader(csvData), ProgramaPNATE, ParseOptions{}, func(RepasseFNDE) error {
			return nil
		})
		if !errors.Is(err, ErrInvalidMoney) {
			t.Fatalf("expected ErrInvalidMoney, got %v", err)
		}
	})
}

func TestClientFNDERepassesAndMunicipios(t *testing.T) {
	pnaeCSV := toLatin1(strings.Join([]string{
		"ANO;MES;SG_UF;CO_MUNICIPIO_IBGE;NO_MUNICIPIO;NU_CNPJ;NO_ENTIDADE;VL_REPASSE",
		"2024;01;SP;3550308;São Paulo;46.395.000/0001-39;Prefeitura de São Paulo;50.000,00",
		"2024;02;SP;3550308;São Paulo;46.395.000/0001-39;Prefeitura de São Paulo;25.000,50",
		"2024;01;SP;3550308;São Paulo;46.384.111/0001-00;Secretaria Estadual SP;10.000,00",
		"2024;01;BA;2927408;Salvador;13.927.801/0001-49;Prefeitura de Salvador;30.000,25",
	}, "\n"))

	pnateZIP := buildTestZIP(t, map[string][]byte{
		"pnate_repasses_2024.csv": []byte(strings.Join([]string{
			"ANO;SG_UF;CO_MUNICIPIO_IBGE;NO_MUNICIPIO;NU_CNPJ;NO_ENTIDADE;ALUNOS_ATENDIDOS;VL_PAGO",
			"2024;BA;2927408;Salvador;13.927.801/0001-49;Prefeitura de Salvador;1200;45000.75",
		}, "\n")),
	})

	pddeCSV := strings.Join([]string{
		"ANO;SG_UF;CO_MUNICIPIO_IBGE;NO_MUNICIPIO;CO_ESCOLA;CNPJ_UEX;NO_UEX;VL_CUSTEIO;VL_CAPITAL",
		"2024;MG;3106200;Belo Horizonte;31000010;12.345.678/0001-90;UEx Alpha;5.000,00;1.500,00",
	}, "\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/pnae_repasses_2024.csv":  {Body: pnaeCSV, ContentType: "text/csv; charset=iso-8859-1"},
		"/pnate_repasses_2024.csv": {Body: pnateZIP, ContentType: "application/zip"},
		"/pdde_repasses_2024.csv":  {Body: []byte(pddeCSV), ContentType: "text/csv; charset=utf-8"},
	})

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}

	client := NewClient(hc, WithBaseURL(srv.URL))
	ctx := context.Background()

	// PNAE filtered by CNPJ.
	pnaeFiltered, err := client.FNDERepasses(ctx, FNDEQuery{
		Programa: ProgramaPNAE,
		Ano:      2024,
		CNPJ:     "46.395.000/0001-39",
	})
	if err != nil {
		t.Fatalf("FNDERepasses PNAE: %v", err)
	}
	if len(pnaeFiltered.Repasses) != 2 || pnaeFiltered.TotalValorCents != 7500050 {
		t.Fatalf("got %d repasses / %d cents, want 2 / 7500050", len(pnaeFiltered.Repasses), pnaeFiltered.TotalValorCents)
	}
	if pnaeFiltered.Manifest.SHA256 == "" || pnaeFiltered.Repasses[0].Proveniencia.Manifest == nil {
		t.Fatalf("missing provenance manifest")
	}

	// PNAE municipal aggregation.
	aggPNAE, err := client.FNDERepassesPorMunicipio(ctx, FNDEQuery{
		Programa: ProgramaPNAE,
		Ano:      2024,
	})
	if err != nil {
		t.Fatalf("FNDERepassesPorMunicipio PNAE: %v", err)
	}
	if aggPNAE.TotalRepasses != 4 || aggPNAE.TotalValorCents != 11500075 || len(aggPNAE.Municipios) != 2 {
		t.Fatalf("unexpected PNAE aggregation: total=%d cents=%d munis=%d", aggPNAE.TotalRepasses, aggPNAE.TotalValorCents, len(aggPNAE.Municipios))
	}
	// Sorted: 2927408 (Salvador) then 3550308 (São Paulo).
	sp := aggPNAE.Municipios[1]
	if sp.CodigoIBGE != "3550308" || sp.QuantidadeRepasses != 3 || sp.TotalValorCents != 8500050 || len(sp.CNPJs) != 2 {
		t.Fatalf("unexpected SP FNDE summary: %+v", sp)
	}

	// PNATE served as ZIP.
	pnateRes, err := client.FNDERepasses(ctx, FNDEQuery{
		Programa: ProgramaPNATE,
		Ano:      2024,
	})
	if err != nil {
		t.Fatalf("FNDERepasses PNATE: %v", err)
	}
	if len(pnateRes.Repasses) != 1 || pnateRes.TotalValorCents != 4500075 || pnateRes.Repasses[0].AlunosAtendidos != 1200 {
		t.Fatalf("unexpected PNATE result: %+v", pnateRes)
	}
	if pnateRes.Repasses[0].Proveniencia.Arquivo != "pnate_repasses_2024.csv" {
		t.Fatalf("unexpected ZIP entry Arquivo: %q", pnateRes.Repasses[0].Proveniencia.Arquivo)
	}

	// PDDE via independent WithFNDEBaseURL.
	fndeOnlyClient := NewClient(hc, WithFNDEBaseURL(srv.URL))
	pddeAgg, err := fndeOnlyClient.FNDERepassesPorMunicipio(ctx, FNDEQuery{
		Programa: ProgramaPDDE,
		Ano:      2024,
	})
	if err != nil {
		t.Fatalf("FNDERepassesPorMunicipio PDDE: %v", err)
	}
	if pddeAgg.TotalValorCents != 650000 || pddeAgg.Municipios[0].TotalCusteioCents != 500000 || pddeAgg.Municipios[0].TotalCapitalCents != 150000 {
		t.Fatalf("unexpected PDDE aggregation: %+v", pddeAgg)
	}

	// Error cases.
	if _, err := client.FNDERepasses(ctx, FNDEQuery{Programa: "FUNDEB_INVALIDO", Ano: 2024}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for invalid program, got %v", err)
	}
	if _, err := client.FNDERepasses(ctx, FNDEQuery{Programa: ProgramaPNAE, Ano: 1998}); !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("expected ErrPackageUnavailable for 404, got %v", err)
	}
}
