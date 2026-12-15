package pgfn_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/pgfn"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(0),
		coleta.WithMaxDelay(0),
		coleta.WithMaxAttempts(2),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func makeZIPBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestStreamQuarterlyZIPPreservesExigibilidade(t *testing.T) {
	// Latin-1 encoded CSV in SP + UTF-8 BOM CSV in RJ + README file that must be skipped.
	spCSV := []byte("CPF_CNPJ;TIPO_PESSOA;TIPO_DEVEDOR;NOME_DEVEDOR;UF_UNIDADE_RESPONSAVEL;UNIDADE_RESPONSAVEL;NUMERO_INSCRICAO;TIPO_SITUACAO_INSCRICAO;SITUACAO_INSCRICAO;RECEITA_PRINCIPAL;DATA_INSCRICAO;INDICADOR_AJUIZADO;VALOR_CONSOLIDADO\n" +
		"12.345.678/0001-90;Pessoa jur\xeddica;Principal;EMPRESA EXIGIVEL LTDA;SP;PRFN3;80123456789;Em cobran\xe7a;ATIVA AJUIZADA;IRPJ;15/01/2023;SIM;12.345,67\n" +
		"98.765.432/0001-10;Pessoa jur\xeddica;Principal;EMPRESA GARANTIDA SA;SP;PRFN3;80123456790;Garantia;GARANTIDA POR SEGURO GARANTIA;COFINS;20/03/2023;SIM;50000.00\n" +
		"11.222.333/0001-44;Pessoa jur\xeddica;Principal;EMPRESA SUSPENSA LTDA;SP;PRFN3;80123456791;Suspenso por decis\xe3o judicial;SUSPENSA POR DECISAO JUDICIAL;CSLL;10/05/2023;NAO;9876,50\n")

	rjCSV := []byte("\xef\xbb\xbfCPF_CNPJ;TIPO_PESSOA;TIPO_DEVEDOR;NOME_DEVEDOR;UF_UNIDADE_RESPONSAVEL;UNIDADE_RESPONSAVEL;NUMERO_INSCRICAO;TIPO_SITUACAO_INSCRICAO;SITUACAO_INSCRICAO;RECEITA_PRINCIPAL;DATA_INSCRICAO;INDICADOR_AJUIZADO;VALOR_CONSOLIDADO\n" +
		"***.444.555-**;Pessoa física;Corresponsável;JOÃO PARCELADO;RJ;PRFN2;70987654321;Benefício Fiscal;EM PARCELAMENTO;Multa;01/08/2022;NAO;1000.05\n" +
		"55.666.777/0001-88;Pessoa jurídica;Principal;EMPRESA EXTINTA LTDA;RJ;PRFN2;70987654322;Extinta;EXTINTA POR LIQUIDACAO;PIS;02/09/2021;N;0,00\n" +
		"66.777.888/0001-99;Pessoa jurídica;Principal;EMPRESA ANALISE LTDA;RJ;PRFN2;70987654323;Em análise administrativa;AGUARDANDO CONFERENCIA;IPI;03/10/2024;NAO;250,00\n")

	naoPrevZIP := makeZIPBytes(t, map[string][]byte{
		"LEIA_ME.txt":             []byte("Notas metodológicas"),
		"arquivo_lai_SIDA_SP.csv": spCSV,
		"arquivo_lai_SIDA_RJ.csv": rjCSV,
	})

	fgtsCSV := []byte("CPF_CNPJ;TIPO_PESSOA;TIPO_DEVEDOR;NOME_DEVEDOR;UF_UNIDADE_RESPONSAVEL;UNIDADE_RESPONSAVEL;NUMERO_INSCRICAO;TIPO_SITUACAO_INSCRICAO;SITUACAO_INSCRICAO;RECEITA_PRINCIPAL;DATA_INSCRICAO;INDICADOR_AJUIZADO;VALOR_CONSOLIDADO\n" +
		"22.333.444/0001-55;Pessoa jurídica;Principal;EMPRESA FGTS LTDA;MG;PRFN6;FGTS2024001;Em cobrança;ATIVA NAO AJUIZADA;FGTS;05/02/2024;NAO;4321.10\n")

	prevZIP := makeZIPBytes(t, map[string][]byte{
		"arquivo_lai_PREV_RS.csv": []byte("CPF_CNPJ;TIPO_PESSOA;TIPO_DEVEDOR;NOME_DEVEDOR;UF_UNIDADE_RESPONSAVEL;UNIDADE_RESPONSAVEL;NUMERO_INSCRICAO;TIPO_SITUACAO_INSCRICAO;SITUACAO_INSCRICAO;RECEITA_PRINCIPAL;DATA_INSCRICAO;INDICADOR_AJUIZADO;VALOR_CONSOLIDADO\n33.444.555/0001-66;Pessoa jurídica;Principal;EMPRESA PREV LTDA;RS;PRFN4;PREV2024001;Em cobrança;ATIVA AJUIZADA;INSS;12/04/2024;SIM;999,99\n"),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/2024_trimestre_02/Dados_abertos_Nao_Previdenciario.zip": {Body: naoPrevZIP, ContentType: "application/zip"},
		"/2024_trimestre_02/Dados_abertos_Previdenciario.zip":     {Body: prevZIP, ContentType: "application/zip"},
		"/2024_trimestre_02/Dados_abertos_FGTS.zip":               {Body: fgtsCSV, ContentType: "text/csv"},
	})

	client := pgfn.NewClient(newTestColetaClient(t), pgfn.WithBaseURL(srv.URL))
	ctx := context.Background()

	var rows []pgfn.Inscricao
	manifest, err := client.StreamNaoPrevidenciario(ctx, 2024, 2, func(item pgfn.Inscricao) error {
		rows = append(rows, item)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamNaoPrevidenciario: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || manifest.SHA256 == "" {
		t.Fatalf("invalid manifest: %+v", manifest)
	}
	if len(rows) != 6 {
		t.Fatalf("got %d rows, want 6", len(rows))
	}

	// Deterministic entry order: RJ then SP.
	byInscricao := make(map[string]pgfn.Inscricao, len(rows))
	for _, r := range rows {
		byInscricao[r.NumeroInscricao] = r
		if r.Base != pgfn.BaseNaoPrevidenciario || r.Ano != 2024 || r.Trimestre != 2 {
			t.Fatalf("unexpected metadata on row %q: base=%q ano=%d tri=%d", r.NumeroInscricao, r.Base, r.Ano, r.Trimestre)
		}
		if r.SourceURL == "" || r.SourceRecord == "" {
			t.Fatalf("missing provenance on row %q", r.NumeroInscricao)
		}
	}

	exigivel := byInscricao["80123456789"]
	if exigivel.Exigibilidade != pgfn.ExigibilidadeExigivel || !exigivel.IsExigivel() {
		t.Fatalf("expected ExigibilidadeExigivel, got %q", exigivel.Exigibilidade)
	}
	if exigivel.ValorConsolidadoCents != 1234567 || exigivel.ValorConsolidadoTexto != "12.345,67" {
		t.Fatalf("unexpected valor on exigivel: cents=%d texto=%q", exigivel.ValorConsolidadoCents, exigivel.ValorConsolidadoTexto)
	}
	if !exigivel.IndicadorAjuizado || exigivel.TipoPessoa != "Pessoa jurídica" {
		t.Fatalf("unexpected fields on exigivel: %+v", exigivel)
	}

	garantido := byInscricao["80123456790"]
	if garantido.Exigibilidade != pgfn.ExigibilidadeGarantido || garantido.IsExigivel() {
		t.Fatalf("garantido must NOT be treated as exigivel, got %q", garantido.Exigibilidade)
	}
	if garantido.ValorConsolidadoCents != 5000000 || garantido.ValorConsolidadoTexto != "50000.00" {
		t.Fatalf("unexpected valor on garantido: cents=%d texto=%q", garantido.ValorConsolidadoCents, garantido.ValorConsolidadoTexto)
	}

	suspenso := byInscricao["80123456791"]
	if suspenso.Exigibilidade != pgfn.ExigibilidadeSuspenso || suspenso.IsExigivel() {
		t.Fatalf("suspenso must NOT be treated as exigivel, got %q", suspenso.Exigibilidade)
	}

	parcelado := byInscricao["70987654321"]
	if parcelado.Exigibilidade != pgfn.ExigibilidadeParcelado || parcelado.IsExigivel() {
		t.Fatalf("parcelado must NOT be treated as exigivel, got %q", parcelado.Exigibilidade)
	}
	if parcelado.ValorConsolidadoCents != 100005 || parcelado.IndicadorAjuizado {
		t.Fatalf("unexpected parcelado fields: %+v", parcelado)
	}

	extinto := byInscricao["70987654322"]
	if extinto.Exigibilidade != pgfn.ExigibilidadeExtinto || extinto.IsExigivel() {
		t.Fatalf("extinto must NOT be treated as exigivel, got %q", extinto.Exigibilidade)
	}

	desconhecida := byInscricao["70987654323"]
	if desconhecida.Exigibilidade != pgfn.ExigibilidadeDesconhecida || desconhecida.IsExigivel() {
		t.Fatalf("unknown status must NOT default to exigivel, got %q", desconhecida.Exigibilidade)
	}

	// Test Previdenciario and FGTS streams.
	var prevRows []pgfn.Inscricao
	if _, err := client.StreamPrevidenciario(ctx, 2024, 2, func(i pgfn.Inscricao) error {
		prevRows = append(prevRows, i)
		return nil
	}); err != nil {
		t.Fatalf("StreamPrevidenciario: %v", err)
	}
	if len(prevRows) != 1 || prevRows[0].Base != pgfn.BasePrevidenciario || prevRows[0].ValorConsolidadoCents != 99999 {
		t.Fatalf("unexpected prevRows: %+v", prevRows)
	}

	var fgtsRows []pgfn.Inscricao
	if _, err := client.StreamFGTS(ctx, 2024, 2, func(i pgfn.Inscricao) error {
		fgtsRows = append(fgtsRows, i)
		return nil
	}); err != nil {
		t.Fatalf("StreamFGTS: %v", err)
	}
	if len(fgtsRows) != 1 || fgtsRows[0].Base != pgfn.BaseFGTS || fgtsRows[0].ValorConsolidadoCents != 432110 {
		t.Fatalf("unexpected fgtsRows: %+v", fgtsRows)
	}
}

func TestDirectParsersAndValueParsing(t *testing.T) {
	csvData := "CPF_CNPJ;NOME_DEVEDOR;NUMERO_INSCRICAO;TIPO_SITUACAO_INSCRICAO;SITUACAO_INSCRICAO;VALOR_CONSOLIDADO\n" +
		"12345678000190;TESTE;INS-1;Em cobrança;ATIVA;1.000,50\n"

	var parsed []pgfn.Inscricao
	if err := pgfn.ParseCSV(strings.NewReader(csvData), pgfn.BaseFGTS, func(i pgfn.Inscricao) error {
		parsed = append(parsed, i)
		return nil
	}); err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	if len(parsed) != 1 || parsed[0].ValorConsolidadoCents != 100050 || parsed[0].Base != pgfn.BaseFGTS {
		t.Fatalf("unexpected ParseCSV result: %+v", parsed)
	}

	zipData := makeZIPBytes(t, map[string][]byte{"dados.csv": []byte(csvData)})
	var zipParsed []pgfn.Inscricao
	if err := pgfn.ParseZIP(bytes.NewReader(zipData), int64(len(zipData)), pgfn.BasePrevidenciario, func(i pgfn.Inscricao) error {
		zipParsed = append(zipParsed, i)
		return nil
	}); err != nil {
		t.Fatalf("ParseZIP: %v", err)
	}
	if len(zipParsed) != 1 || zipParsed[0].Base != pgfn.BasePrevidenciario {
		t.Fatalf("unexpected ParseZIP result: %+v", zipParsed)
	}

	cases := []struct {
		raw  string
		want int64
	}{
		{"0", 0},
		{"0,00", 0},
		{"1.234,56", 123456},
		{"1234,56", 123456},
		{"1234.56", 123456},
		{"1234.5", 123450},
		{"-500,25", -50025},
		{"R$ 2.500,00", 250000},
		{"1.000.000", 100000000},
	}
	for _, tc := range cases {
		got, err := pgfn.ParseValorCents(tc.raw)
		if err != nil {
			t.Fatalf("ParseValorCents(%q): %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ParseValorCents(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	for _, bad := range []string{"", "abc", "12,345", "12.345"} {
		if _, err := pgfn.ParseValorCents(bad); err == nil {
			t.Fatalf("ParseValorCents(%q) expected error, got nil", bad)
		}
	}
}

func TestPGFNErrors(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{})
	nilClient := pgfn.NewClient(nil)
	if _, err := nilClient.StreamFGTS(context.Background(), 2024, 1, func(pgfn.Inscricao) error { return nil }); !errors.Is(err, pgfn.ErrNilClient) {
		t.Fatalf("got err=%v, want ErrNilClient", err)
	}

	client := pgfn.NewClient(newTestColetaClient(t), pgfn.WithBaseURL(srv.URL))
	if _, err := client.StreamFGTS(context.Background(), 0, 1, func(pgfn.Inscricao) error { return nil }); !errors.Is(err, pgfn.ErrInvalidYear) {
		t.Fatalf("got err=%v, want ErrInvalidYear", err)
	}
	if _, err := client.StreamFGTS(context.Background(), 2024, 5, func(pgfn.Inscricao) error { return nil }); !errors.Is(err, pgfn.ErrInvalidQuarter) {
		t.Fatalf("got err=%v, want ErrInvalidQuarter", err)
	}
	if _, err := client.StreamDividaAtiva(context.Background(), 2024, 1, pgfn.Base("OTHER"), func(pgfn.Inscricao) error { return nil }); !errors.Is(err, pgfn.ErrInvalidBase) {
		t.Fatalf("got err=%v, want ErrInvalidBase", err)
	}
	if _, err := client.StreamFGTS(context.Background(), 2024, 1, nil); !errors.Is(err, pgfn.ErrNilCallback) {
		t.Fatalf("got err=%v, want ErrNilCallback", err)
	}
	if _, err := client.StreamFGTS(context.Background(), 2024, 1, func(pgfn.Inscricao) error { return nil }); !errors.Is(err, pgfn.ErrPackageUnavailable) {
		t.Fatalf("got err=%v, want ErrPackageUnavailable", err)
	}
}
