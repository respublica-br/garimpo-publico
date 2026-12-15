package sinapisicro_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia/sinapisicro"
	"golang.org/x/text/encoding/charmap"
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

func TestNewClientPanicsOnNil(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on nil httpClient")
		}
	}()
	sinapisicro.NewClient(nil)
}

func TestSINAPIPreambleAndMultiUF(t *testing.T) {
	// Test single-UF Caixa-style CSV with preamble metadata (Latin-1).
	caixaCSV := strings.Join([]string{
		"SINAPI - SISTEMA NACIONAL DE PESQUISA DE CUSTOS E INDICES DA CONSTRUCAO CIVIL",
		"UF: PR | MÊS DE REFERÊNCIA: 03/2026 | DESONERADO",
		"",
		"CODIGO DO INSUMO;DESCRICAO DO INSUMO;UNIDADE;ORIGEM DE PREÇO;PRECO MEDIANO R$",
		"1379;CIMENTO PORTLAND CP II-32;KG;C;0,99",
		"88316;SERVENTE COM ENCARGOS COMPLEMENTARES;H;CR;23,654",
	}, "\n")

	latin1Bytes, err := charmap.Windows1252.NewEncoder().Bytes([]byte(caixaCSV))
	if err != nil {
		t.Fatalf("encode windows-1252: %v", err)
	}

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/sinapi/pr_202603_desonerado.csv": {
			ContentType: "text/csv; charset=windows-1252",
			Body:        latin1Bytes,
		},
	})

	client := sinapisicro.NewClient(newTestColetaClient(t), sinapisicro.WithBaseURL(srv.URL))
	records, manifest, err := client.ParseSINAPICSVURL(context.Background(), "/sinapi/pr_202603_desonerado.csv", sinapisicro.SINAPIDefaults{}, coleta.FetchOptions{
		Frequency: "mensal",
	})
	if err != nil {
		t.Fatalf("ParseSINAPICSVURL: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || len(records) != 2 {
		t.Fatalf("got %d records, manifest=%+v", len(records), manifest)
	}

	r0 := records[0]
	if r0.Tipo != sinapisicro.TipoInsumo || r0.UF != "PR" || r0.MesReferencia != 3 || r0.AnoReferencia != 2026 || r0.Referencia != "2026-03" || !r0.Desonerado {
		t.Fatalf("unexpected r0 metadata: %+v", r0)
	}
	if r0.PrecoMediano.Centavos != 99 || r0.OrigemPreco != "C" {
		t.Fatalf("unexpected r0 price/origem: %+v", r0)
	}
	if r0.SourceRecord != "1379|PR|2026-03|desonerado" {
		t.Fatalf("r0.SourceRecord = %q", r0.SourceRecord)
	}

	r1 := records[1]
	if r1.PrecoMediano.Centavos != 2365 || !r1.PrecoMediano.HasSubCentavos || r1.PrecoMediano.Raw != "23,654" {
		t.Fatalf("r1.PrecoMediano = %+v, want 2365 with raw '23,654'", r1.PrecoMediano)
	}

	// Test multi-UF composition CSV with explicit UF, Mes/Ano, and Desonerado columns.
	multiCSV := "\xEF\xBB\xBFCodigo da Composicao,Descricao da Composicao,Unidade,Origem Preco,Preco Mediano,UF,Competencia,Desonerado\n" +
		"97141,ALVENARIA DE VEDACAO,M2,AS,\"89,50\",SP,2026-02,Não\n" +
		"97141,ALVENARIA DE VEDACAO,M2,AS,\"84,10\",SP,2026-02,Sim\n"
	compRecs, err := sinapisicro.ParseSINAPICSV(strings.NewReader(multiCSV), "local", sinapisicro.SINAPIDefaults{})
	if err != nil {
		t.Fatalf("ParseSINAPICSV: %v", err)
	}
	if len(compRecs) != 2 {
		t.Fatalf("got %d compRecs, want 2", len(compRecs))
	}
	if compRecs[0].Tipo != sinapisicro.TipoComposicao || compRecs[0].Desonerado || compRecs[0].PrecoMediano.Centavos != 8950 {
		t.Fatalf("unexpected compRecs[0]: %+v", compRecs[0])
	}
	if !compRecs[1].Desonerado || compRecs[1].PrecoMediano.Centavos != 8410 {
		t.Fatalf("unexpected compRecs[1]: %+v", compRecs[1])
	}
}

func TestSICROStreamAndFetchCSV(t *testing.T) {
	sicroCSV := strings.Join([]string{
		"DNIT - SICRO - SISTEMA DE CUSTOS REFERENCIAIS DE OBRAS",
		"UF: MG | Competência: 01/2026 | Não Desonerado",
		"Codigo;Descricao;Unidade;Custo Unitario;CHP;CHI;Tipo",
		"5914635;Escavação, carga e transporte de material de 1ª categoria;m3;14,87;;;Composicao",
		"E9010;Escavadeira hidráulica sobre esteiras 21 t;h;;298,45;112,30;Equipamento",
	}, "\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/sicro/mg_202601.csv": {
			ContentType: "text/csv; charset=utf-8",
			Body:        []byte(sicroCSV),
		},
	})

	client := sinapisicro.NewClient(newTestColetaClient(t), sinapisicro.WithBaseURL(srv.URL))
	records, manifest, err := client.ParseSICROCSVURL(context.Background(), "/sicro/mg_202601.csv", sinapisicro.SICRODefaults{}, coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("ParseSICROCSVURL: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || len(records) != 2 {
		t.Fatalf("got %d records, manifest=%+v", len(records), manifest)
	}

	s0 := records[0]
	if s0.UF != "MG" || s0.MesReferencia != 1 || s0.AnoReferencia != 2026 || s0.Desonerado {
		t.Fatalf("unexpected s0 metadata: %+v", s0)
	}
	if s0.CustoUnitario.Centavos != 1487 || s0.SourceRecord != "5914635|MG|2026-01|onerado" {
		t.Fatalf("unexpected s0 cost/id: %+v", s0)
	}

	s1 := records[1]
	if s1.Tipo != "Equipamento" || s1.CustoUnitario.Centavos != 29845 || s1.CustoHorarioProdutivo.Centavos != 29845 || s1.CustoHorarioImprodutivo.Centavos != 11230 {
		t.Fatalf("unexpected s1 equipment record: %+v", s1)
	}
}

func TestSICROEquipmentOnlyAndErrors(t *testing.T) {
	equipCSV := "Codigo;Descricao;Unidade;CHP;CHI\nE9010;Escavadeira hidráulica;h;298,45;112,30\n"
	recs, err := sinapisicro.ParseSICROCSV(strings.NewReader(equipCSV), "equip.csv", sinapisicro.SICRODefaults{
		UF:            "BA",
		MesReferencia: 4,
		AnoReferencia: 2026,
		Desonerado:    sinapisicro.Bool(true),
	})
	if err != nil {
		t.Fatalf("ParseSICROCSV equipment: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d recs, want 1", len(recs))
	}
	if recs[0].CustoUnitario.Centavos != 29845 || recs[0].CustoHorarioProdutivo.Centavos != 29845 || recs[0].CustoHorarioImprodutivo.Centavos != 11230 {
		t.Fatalf("unexpected equipment costs: %+v", recs[0])
	}
	if recs[0].UF != "BA" || recs[0].Referencia != "2026-04" || !recs[0].Desonerado {
		t.Fatalf("unexpected defaults propagation: %+v", recs[0])
	}

	sentinel := errors.New("abort")
	err = sinapisicro.StreamSINAPICSV(strings.NewReader("Codigo,Descricao,Preco Mediano\n1,A,\"1,00\"\n"), "x", sinapisicro.SINAPIDefaults{}, func(sinapisicro.SINAPIRecord) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("got err=%v, want sentinel", err)
	}
}
