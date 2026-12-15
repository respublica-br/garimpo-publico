package anp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia/anp"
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
	anp.NewClient(nil)
}

func TestStreamCSVAndFetchCSV(t *testing.T) {
	csvUTF8 := "\xEF\xBB\xBFRegião - Sigla;Estado - Sigla;Município;Revenda;CNPJ da Revenda;Nome da Rua;Número Rua;Complemento;Bairro;Cep;Produto;Data da Coleta;Valor de Venda;Valor de Compra;Unidade de Medida;Bandeira\n" +
		"SE;SP;SAO PAULO;AUTO POSTO MODELO LTDA;12.345.678/0001-90;AV PAULISTA;1000;;BELA VISTA;01310-100;GASOLINA;15/01/2026;5,899;5,1234;R$ / litro;BRANCA\n" +
		"S;PR;CURITIBA;REVENDEDORA GAS SUL;98.765.432/0001-10;RUA XV;200;LOJA 1;CENTRO;80020-310;GLP;16/01/2026;105,00;;R$ / 13 kg;ULTRAGAZ\n"

	latin1Bytes, err := charmap.Windows1252.NewEncoder().Bytes([]byte(strings.TrimPrefix(csvUTF8, "\xEF\xBB\xBF")))
	if err != nil {
		t.Fatalf("encode windows-1252: %v", err)
	}

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/series/ca-2026-01.csv": {
			ContentType: "text/csv; charset=windows-1252",
			Body:        latin1Bytes,
		},
	})

	client := anp.NewClient(newTestColetaClient(t), anp.WithBaseURL(srv.URL))
	records, manifest, err := client.ParseCSVURL(context.Background(), "/series/ca-2026-01.csv", coleta.FetchOptions{
		Frequency: "semanal",
	})
	if err != nil {
		t.Fatalf("ParseCSVURL: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || manifest.SHA256 == "" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}

	r0 := records[0]
	if r0.Regiao != "SE" || r0.Estado != "SP" || r0.Municipio != "SAO PAULO" {
		t.Fatalf("unexpected geo fields: %+v", r0)
	}
	if r0.ValorVenda.Centavos != 590 || !r0.ValorVenda.HasSubCentavos || r0.ValorVenda.Raw != "5,899" {
		t.Fatalf("ValorVenda = %+v, want 590 centavos with sub-centavo raw '5,899'", r0.ValorVenda)
	}
	if r0.ValorCompra == nil || r0.ValorCompra.Centavos != 512 || !r0.ValorCompra.HasSubCentavos || r0.ValorCompra.Raw != "5,1234" {
		t.Fatalf("ValorCompra = %+v, want 512 centavos with raw '5,1234'", r0.ValorCompra)
	}
	if r0.Data.IsZero() || r0.Data.Format("2006-01-02") != "2026-01-15" {
		t.Fatalf("Data = %v, want 2026-01-15", r0.Data)
	}
	if r0.SourceRecord != "12345678000190|GASOLINA|15/01/2026" {
		t.Fatalf("SourceRecord = %q", r0.SourceRecord)
	}

	r1 := records[1]
	if r1.ValorVenda.Centavos != 10500 || r1.ValorVenda.HasSubCentavos {
		t.Fatalf("r1 ValorVenda = %+v, want 10500 exact", r1.ValorVenda)
	}
	if r1.ValorCompra != nil {
		t.Fatalf("r1 ValorCompra = %v, want nil", r1.ValorCompra)
	}
}

func TestStreamCSVStopOnCallbackError(t *testing.T) {
	csvData := "Produto,Valor de Venda\nGASOLINA,\"5,89\"\nETANOL,\"3,99\"\n"
	sentinel := errors.New("stop early")
	count := 0
	err := anp.StreamCSV(strings.NewReader(csvData), "local.csv", func(rec anp.PriceRecord) error {
		count++
		return sentinel
	})
	if !errors.Is(err, sentinel) || count != 1 {
		t.Fatalf("err=%v count=%d, want sentinel and count=1", err, count)
	}
}

func TestRevendedoresAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/combustivel":
			if got := r.URL.Query().Get("cnpj"); got != "12345678000190" {
				t.Fatalf("cnpj query = %q, want 12345678000190", got)
			}
			_, _ = w.Write([]byte(`[{
				"cnpj": "12345678000190",
				"razaoSocial": "AUTO POSTO MODELO LTDA",
				"codigoSimp": 998877,
				"numeroAutorizacao": "PR-123/2024",
				"municipio": "CURITIBA",
				"uf": "PR",
				"distribuidora": "BRANCA",
				"latitude": -25.4284,
				"longitude": "-49.2733"
			}]`))
		case "/v1/glp":
			if got := r.URL.Query().Get("uf"); got != "SP" {
				t.Fatalf("uf query = %q, want SP", got)
			}
			_, _ = w.Write([]byte(`{"data": [{
				"cnpj": "64330988000130",
				"razaoSocial": "GAS EXEMPLO LTDA",
				"classe": "III",
				"uf": "SP"
			}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := anp.NewClient(newTestColetaClient(t), anp.WithBaseURL(srv.URL))

	res, manifest, err := client.Revendedores(context.Background(), anp.RevendedorParams{
		Tipo: anp.TipoCombustivel,
		CNPJ: "12.345.678/0001-90",
	})
	if err != nil {
		t.Fatalf("Revendedores combustivel: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || len(res) != 1 {
		t.Fatalf("got %d resellers, manifest=%+v", len(res), manifest)
	}
	if string(res[0].CodigoSIMP) != "998877" || res[0].SourceRecord != "998877" {
		t.Fatalf("unexpected reseller: %+v", res[0])
	}

	glpRes, _, err := client.Revendedores(context.Background(), anp.RevendedorParams{
		Tipo: anp.TipoGLP,
		UF:   "sp",
	})
	if err != nil {
		t.Fatalf("Revendedores glp: %v", err)
	}
	if len(glpRes) != 1 || glpRes[0].Classe != "III" || glpRes[0].SourceRecord != "64330988000130" {
		t.Fatalf("unexpected GLP reseller: %+v", glpRes)
	}

	_, _, err = client.Revendedores(context.Background(), anp.RevendedorParams{Tipo: "invalido"})
	if !errors.Is(err, anp.ErrInvalidRevendedorTipo) {
		t.Fatalf("got err=%v, want ErrInvalidRevendedorTipo", err)
	}
}
