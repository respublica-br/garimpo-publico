package bpscmed_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia/bpscmed"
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
	bpscmed.NewClient(nil)
}

func TestCMEDStreamAndFetchWithPreambleAndRates(t *testing.T) {
	cmedCSV := strings.Join([]string{
		"PREÇOS DE MEDICAMENTOS - CMED/ANVISA",
		"Atualizado em 10/10/2026, Licença CC-BY",
		"",
		"SUBSTÂNCIA;CNPJ;LABORATÓRIO;CÓDIGO GGREM;REGISTRO;EAN 1;EAN 2;EAN 3;PRODUTO;APRESENTAÇÃO;CLASSE TERAPÊUTICA;TIPO DE PRODUTO (STATUS DO PRODUTO);REGIME DE PREÇO;PF Sem Impostos;PF 0%;PF 12%;PF 17,5%;PF 18%;PF 20%;PMC 0%;PMC 18%;PMVG Sem Impostos;PMVG 0%;PMVG 17,5%;PMVG 18%;PMVG 18% ALC;CAP;CONFAZ 87;ICMS 0%;ANÁLISE RECURSAL;LISTA DE CONCESSÃO DE CRÉDITO TRIBUTÁRIO (PIS/COFINS);COMERCIALIZAÇÃO 2026;TARJA",
		"DIPIRONA MONOIDRATADA;12.345.678/0001-90;LABORATÓRIO EXEMPLO S.A.;501234567890123;1023400010011;7891234567890;;;NOVALGINA;500 MG COM CT BL AL PLAS INC X 20;N2B2 - ANALGÉSICOS NÃO NARCÓTICOS;Similar;Regulado;10,00;10,00;11,36;12,12;12,20;12,50;13,82;16,86;7,85;7,85;9,51;9,57;8,90;Sim;Não;Não;;Positiva;Sim;Tarja Vermelha",
		"INSULINA HUMANA;98.765.432/0001-10;BIO PHARMA LTDA;509876543210123;1099900020022;7899876543210;;;INSULINA BIO;100 UI/ML SOL INJ X 10 ML;A10A - INSULINAS;Biológico;Regulado;45,1234;45,1234;51,28;;55,03;;62,38;76,08;35,41;35,41;;43,18;;Sim;Sim;Sim;;Negativa;Sim;Tarja Vermelha (sob restrição)",
	}, "\n")

	latin1Bytes, err := charmap.Windows1252.NewEncoder().Bytes([]byte(cmedCSV))
	if err != nil {
		t.Fatalf("encode windows-1252: %v", err)
	}

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cmed/TA_PRECO_MEDICAMENTO.csv": {
			ContentType: "text/csv; charset=windows-1252",
			Body:        latin1Bytes,
		},
	})

	client := bpscmed.NewClient(newTestColetaClient(t), bpscmed.WithBaseURL(srv.URL))
	records, manifest, err := client.ParseCMEDCSVURL(context.Background(), "/cmed/TA_PRECO_MEDICAMENTO.csv", coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("ParseCMEDCSVURL: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || manifest.License != bpscmed.DefaultCMEDLicense {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(records) != 2 {
		t.Fatalf("got %d CMED records, want 2", len(records))
	}

	r0 := records[0]
	if r0.Substancia != "DIPIRONA MONOIDRATADA" || r0.CodigoGGREM != "501234567890123" || r0.SourceRecord != "501234567890123" {
		t.Fatalf("unexpected r0 ids: %+v", r0)
	}
	if r0.PFSemImpostos == nil || r0.PFSemImpostos.Centavos != 1000 {
		t.Fatalf("PFSemImpostos = %+v, want 1000", r0.PFSemImpostos)
	}
	if !r0.CAP || r0.CONFAZ87 || r0.ICMS0 || r0.ListaConcessao != "Positiva" || r0.Comercializacao != "Sim" {
		t.Fatalf("unexpected r0 flags: %+v", r0)
	}
	pmvg18, ok := r0.PMVGForAliquota("18")
	if !ok || pmvg18.Centavos != 957 {
		t.Fatalf("PMVG 18%% = (%+v, %v), want 957", pmvg18, ok)
	}
	pmvg175, ok := r0.PMVGForAliquota("17.5%")
	if !ok || pmvg175.Centavos != 951 {
		t.Fatalf("PMVG 17.5%% = (%+v, %v), want 951", pmvg175, ok)
	}
	pmvgALC, ok := r0.PMVGForAliquota("18% alc")
	if !ok || pmvgALC.Centavos != 890 {
		t.Fatalf("PMVG 18%% ALC = (%+v, %v), want 890", pmvgALC, ok)
	}

	r1 := records[1]
	if r1.PFSemImpostos == nil || r1.PFSemImpostos.Centavos != 4512 || !r1.PFSemImpostos.HasSubCentavos || r1.PFSemImpostos.Raw != "45,1234" {
		t.Fatalf("r1 PFSemImpostos = %+v, want 4512 with sub-centavo raw '45,1234'", r1.PFSemImpostos)
	}
	if !r1.CONFAZ87 || !r1.ICMS0 {
		t.Fatalf("r1 expected CONFAZ87=true and ICMS0=true")
	}
}

func TestBPSStreamAndFetchCSV(t *testing.T) {
	bpsCSV := "\xEF\xBB\xBFCódigo BR,Descrição CATMAT,Unidade de Fornecimento,Genérico,Registro Anvisa,Compra,Inserção,Fabricante,Fornecedor,CNPJ Fornecedor,Instituição,Município,UF,Modalidade,Quantidade,Preço Unitário\n" +
		"BR0267203,DIPIRONA SÓDICA 500 MG,COMPRIMIDO,Sim,1023400010011,15/02/2025,20/02/2025,LAB EXEMPLO,DISTRIBUIDORA SAUDE LTDA,11.222.333/0001-44,PREFEITURA DE MARINGÁ,MARINGÁ,pr,Pregão Eletrônico,\"10.500,5\",\"0,0845\"\n" +
		"BR0268111,AMOXICILINA 500 MG,CÁPSULA,Não,1099900020022,18/02/2025,22/02/2025,MED LAB,FORNECEDOR B,22.333.444/0001-55,HOSPITAL ESTADUAL,CURITIBA,PR,Dispensa de Licitação,500,\"0,32\"\n"

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/bps/bps_2025.csv": {
			ContentType: "text/csv; charset=utf-8",
			Body:        []byte(bpsCSV),
		},
	})

	client := bpscmed.NewClient(newTestColetaClient(t), bpscmed.WithBaseURL(srv.URL))
	records, manifest, err := client.ParseBPSCSVURL(context.Background(), "/bps/bps_2025.csv", coleta.FetchOptions{
		Frequency: "anual",
	})
	if err != nil {
		t.Fatalf("ParseBPSCSVURL: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || len(records) != 2 {
		t.Fatalf("got %d records, manifest=%+v", len(records), manifest)
	}

	b0 := records[0]
	if b0.CodigoBR != "BR0267203" || !b0.Generico || b0.UF != "PR" {
		t.Fatalf("unexpected b0: %+v", b0)
	}
	if b0.Quantidade != 10500.5 {
		t.Fatalf("b0.Quantidade = %v, want 10500.5", b0.Quantidade)
	}
	if b0.PrecoUnitario.Centavos != 8 || !b0.PrecoUnitario.HasSubCentavos || b0.PrecoUnitario.Raw != "0,0845" {
		t.Fatalf("b0.PrecoUnitario = %+v, want 8 centavos with raw '0,0845'", b0.PrecoUnitario)
	}
	if b0.SourceRecord != "BR0267203|11222333000144|15/02/2025|1" {
		t.Fatalf("b0.SourceRecord = %q", b0.SourceRecord)
	}

	b1 := records[1]
	if b1.Generico || b1.PrecoUnitario.Centavos != 32 || b1.PrecoUnitario.HasSubCentavos {
		t.Fatalf("unexpected b1: %+v", b1)
	}

	// Verify streaming stops on callback error.
	sentinel := errors.New("halt")
	err = bpscmed.StreamBPSCSV(strings.NewReader(bpsCSV), "mem", func(bpscmed.BPSRecord) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("got err=%v, want sentinel", err)
	}
}
