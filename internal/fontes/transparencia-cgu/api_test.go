package transparenciacgu_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	transparenciacgu "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-cgu"
)

func TestAPIPaginationAllEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(transparenciacgu.APIKeyHeader) != "api-key-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		pagina := r.URL.Query().Get("pagina")

		switch r.URL.Path {
		case "/ceis":
			switch pagina {
			case "1":
				_, _ = w.Write([]byte(`[{"id":1,"dataInicioSancao":"01/01/2025","sancionado":{"nome":"EMPRESA A","codigoFormatado":"12.345.678/0001-90"},"tipoSancao":{"descricaoResumida":"Inidoneidade"}}]`))
			case "2":
				_, _ = w.Write([]byte(`[{"id":2,"dataInicioSancao":"02/01/2025","sancionado":{"nome":"EMPRESA B","codigoFormatado":"98.765.432/0001-10"}}]`))
			default:
				_, _ = w.Write([]byte(`[]`))
			}

		case "/cnep":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":10,"valorMulta":"250.000,50","sancionado":{"nome":"PUNIDA LTDA"}}]`))
			} else {
				w.WriteHeader(http.StatusNoContent)
			}

		case "/cepim":
			if r.URL.Query().Get("cnpjSancionado") != "11222333000144" {
				t.Fatalf("unexpected cnpjSancionado=%q", r.URL.Query().Get("cnpjSancionado"))
			}
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":20,"motivo":"Irregularidade","pessoaJuridica":{"cnpjFormatado":"11.222.333/0001-44","nome":"OSC TESTE"}}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/ceaf":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":30,"sancionado":{"nome":"SERVIDOR X","codigoFormatado":"***.111.222-**"},"tipoPunicao":"Demissão","fundamentacao":[{"codigo":"132","descricao":"Improbidade"}]}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/contratos":
			if r.URL.Query().Get("codigoOrgao") != "26000" || r.URL.Query().Get("dataInicial") != "01/01/2025" || r.URL.Query().Get("dataFinal") != "31/01/2025" {
				t.Fatalf("unexpected /contratos query: %s", r.URL.RawQuery)
			}
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":100,"numero":"001/2025","valorInicialCompra":100000.50,"valorFinalCompra":"125.000,75"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/contratos/cpf-cnpj":
			if r.URL.Query().Get("cpfCnpj") != "12345678000190" {
				t.Fatalf("unexpected cpfCnpj=%q", r.URL.Query().Get("cpfCnpj"))
			}
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":101,"numero":"002/2025","valorInicialCompra":"50.000,00"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/contratos/id":
			if r.URL.Query().Get("id") != "100" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"id":100,"numero":"001/2025","objeto":"Serviços de TI","valorFinalCompra":"125.000,75"}`))

		case "/convenios":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":200,"tipoInstrumento":"Convênio","valor":"1.000.000,00","valorLiberado":"500.000,00"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/convenios/numero":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"id":201,"tipoInstrumento":{"codigo":"1","descricao":"Termo de Fomento"},"valor":"200.000,00"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/convenios/id":
			_, _ = w.Write([]byte(`{"id":200,"situacao":"Em Execução","valor":"1.000.000,00"}`))

		case "/emendas":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"codigoEmenda":"202500010001","ano":2025,"nomeAutor":"PARLAMENTAR A","valorEmpenhado":"1.234.567,89","valorPago":"234.567,89"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/despesas/documentos-por-favorecido":
			if r.URL.Query().Get("codigoPessoa") != "12345678000190" || r.URL.Query().Get("fase") != "3" || r.URL.Query().Get("dataEmissao") != "15/01/2025" {
				t.Fatalf("unexpected /despesas/documentos-por-favorecido query: %s", r.URL.RawQuery)
			}
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"documento":"2025OB000123","fase":"Pagamento","codigoFavorecido":"12345678000190","valor":"98.765,43"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/despesas/documentos":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"documento":"2025NE000456","fase":"Empenho","valor":"10.000,00"}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/despesas/documentos/2025OB000123":
			_, _ = w.Write([]byte(`{"documento":"2025OB000123","fase":"Pagamento","valor":"98.765,43"}`))

		case "/servidores":
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"servidor":{"id":999,"cpfDescaracterizado":"***.123.456-**","nome":"MARIA SILVA"}}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		case "/servidores/remuneracao":
			if r.URL.Query().Get("mesAno") != "202501" {
				t.Fatalf("unexpected mesAno=%q", r.URL.Query().Get("mesAno"))
			}
			if pagina == "1" {
				_, _ = w.Write([]byte(`[{"servidor":{"id":999,"nome":"MARIA SILVA"},"remuneracoesDTO":[{"mesAno":"01/2025","remuneracaoBasicaBruta":"15.000,00","valorTotalRemuneracaoAposDeducoes":"11.200,50"}]}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithAPIKey("api-key-123"),
		transparenciacgu.WithAPIBaseURL(srv.URL),
	)
	ctx := context.Background()

	// CEIS multi-page + MaxPages check
	ceisRes, err := client.CEIS(ctx, transparenciacgu.SancoesParams{})
	if err != nil {
		t.Fatalf("CEIS: %v", err)
	}
	if len(ceisRes.Items) != 2 || len(ceisRes.Manifests) != 3 {
		t.Fatalf("CEIS items=%d manifests=%d, want 2 and 3", len(ceisRes.Items), len(ceisRes.Manifests))
	}
	ceisBounded, err := client.CEIS(ctx, transparenciacgu.SancoesParams{MaxPages: 1})
	if err != nil || len(ceisBounded.Items) != 1 || len(ceisBounded.Manifests) != 1 {
		t.Fatalf("CEIS MaxPages=1: items=%d manifests=%d err=%v", len(ceisBounded.Items), len(ceisBounded.Manifests), err)
	}

	// CNEP (ends with 204)
	cnepRes, err := client.CNEP(ctx, transparenciacgu.SancoesParams{})
	if err != nil || len(cnepRes.Items) != 1 || cnepRes.Items[0].ValorMulta.Cents != 25000050 {
		t.Fatalf("CNEP: %+v err=%v", cnepRes, err)
	}

	// CEPIM
	cepimRes, err := client.CEPIM(ctx, transparenciacgu.CEPIMParams{CNPJ: "11.222.333/0001-44"})
	if err != nil || len(cepimRes.Items) != 1 {
		t.Fatalf("CEPIM: %+v err=%v", cepimRes, err)
	}

	// CEAF
	ceafRes, err := client.CEAF(ctx, transparenciacgu.CEAFParams{})
	if err != nil || len(ceafRes.Items) != 1 || ceafRes.Items[0].TipoPunicao.Descricao != "Demissão" {
		t.Fatalf("CEAF: %+v err=%v", ceafRes, err)
	}

	// Contratos
	contratosRes, err := client.Contratos(ctx, transparenciacgu.ContratosParams{
		CodigoOrgao: "26000",
		DataInicial: "2025-01-01",
		DataFinal:   "2025-01-31",
	})
	if err != nil || len(contratosRes.Items) != 1 || contratosRes.Items[0].ValorInicialCompra.Cents != 10000050 || contratosRes.Items[0].ValorFinalCompra.Cents != 12500075 {
		t.Fatalf("Contratos: %+v err=%v", contratosRes, err)
	}
	contratosCNPJ, err := client.ContratosPorCPFCNPJ(ctx, transparenciacgu.ContratosCPFCNPJParams{CPFCNPJ: "12.345.678/0001-90"})
	if err != nil || len(contratosCNPJ.Items) != 1 || contratosCNPJ.Items[0].ValorInicialCompra.Cents != 5000000 {
		t.Fatalf("ContratosPorCPFCNPJ: %+v err=%v", contratosCNPJ, err)
	}
	contratoID, err := client.ContratoPorID(ctx, 100, 0)
	if err != nil || contratoID.Contrato == nil || contratoID.Contrato.ID != 100 {
		t.Fatalf("ContratoPorID: %+v err=%v", contratoID, err)
	}

	// Convênios
	convRes, err := client.Convenios(ctx, transparenciacgu.ConveniosParams{UF: "df"})
	if err != nil || len(convRes.Items) != 1 || convRes.Items[0].TipoInstrumento.Descricao != "Convênio" || convRes.Items[0].Valor.Cents != 100000000 {
		t.Fatalf("Convenios: %+v err=%v", convRes, err)
	}
	convNum, err := client.ConveniosPorNumero(ctx, transparenciacgu.ConveniosNumeroParams{Numero: "889900"})
	if err != nil || len(convNum.Items) != 1 || convNum.Items[0].TipoInstrumento.Codigo != "1" {
		t.Fatalf("ConveniosPorNumero: %+v err=%v", convNum, err)
	}
	convID, err := client.ConvenioPorID(ctx, 200, 0)
	if err != nil || convID.Convenio == nil || convID.Convenio.ID != 200 {
		t.Fatalf("ConvenioPorID: %+v err=%v", convID, err)
	}

	// Emendas
	emRes, err := client.Emendas(ctx, transparenciacgu.EmendasParams{Ano: 2025})
	if err != nil || len(emRes.Items) != 1 || emRes.Items[0].ValorEmpenhado.Cents != 123456789 || emRes.Items[0].ValorEmpenhado.Raw != "1.234.567,89" {
		t.Fatalf("Emendas: %+v err=%v", emRes, err)
	}

	// Despesas
	despFav, err := client.DespesasPorFavorecido(ctx, transparenciacgu.DespesasFavorecidoParams{
		CodigoPessoa: "12.345.678/0001-90",
		Fase:         3,
		DataEmissao:  "2025-01-15",
	})
	if err != nil || len(despFav.Items) != 1 || despFav.Items[0].Valor.Cents != 9876543 {
		t.Fatalf("DespesasPorFavorecido: %+v err=%v", despFav, err)
	}
	despDocs, err := client.DespesasDocumentos(ctx, transparenciacgu.DespesasDocumentosParams{
		UnidadeGestora: "153038",
		Gestao:         "15229",
		DataEmissao:    "15/01/2025",
		Fase:           1,
	})
	if err != nil || len(despDocs.Items) != 1 || despDocs.Items[0].Valor.Cents != 1000000 {
		t.Fatalf("DespesasDocumentos: %+v err=%v", despDocs, err)
	}
	despCod, err := client.DespesaDocumentoPorCodigo(ctx, "2025OB000123", 0)
	if err != nil || despCod.Documento == nil || despCod.Documento.Documento != "2025OB000123" {
		t.Fatalf("DespesaDocumentoPorCodigo: %+v err=%v", despCod, err)
	}

	// Servidores
	servRes, err := client.Servidores(ctx, transparenciacgu.ServidoresParams{Nome: "MARIA SILVA"})
	if err != nil || len(servRes.Items) != 1 || servRes.Items[0].Servidor.ID != 999 {
		t.Fatalf("Servidores: %+v err=%v", servRes, err)
	}
	remRes, err := client.ServidoresRemuneracao(ctx, transparenciacgu.ServidoresRemuneracaoParams{ID: 999, MesAno: "2025-01"})
	if err != nil || len(remRes.Items) != 1 || len(remRes.Items[0].RemuneracoesDTO) != 1 || remRes.Items[0].RemuneracoesDTO[0].ValorTotalRemuneracaoAposDeducoes.Cents != 1120050 {
		t.Fatalf("ServidoresRemuneracao: %+v err=%v", remRes, err)
	}
}

func TestAPIParamValidationAndEmpty204(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithAPIKey("api-key-123"),
		transparenciacgu.WithAPIBaseURL(srv.URL),
	)
	ctx := context.Background()

	// 204 on page 1 -> NoContent: true, no error
	res, err := client.CEIS(ctx, transparenciacgu.SancoesParams{})
	if err != nil {
		t.Fatalf("CEIS 204: %v", err)
	}
	if !res.NoContent || len(res.Items) != 0 || len(res.Manifests) != 1 {
		t.Fatalf("unexpected 204 result: %+v", res)
	}

	badCalls := []struct {
		name string
		fn   func() error
	}{
		{"invalid codigoSancionado", func() error {
			_, err := client.CEIS(ctx, transparenciacgu.SancoesParams{CodigoSancionado: "123"})
			return err
		}},
		{"inverted date range", func() error {
			_, err := client.CEIS(ctx, transparenciacgu.SancoesParams{DataInicial: "2025-02-01", DataFinal: "2025-01-01"})
			return err
		}},
		{"single bound date range", func() error {
			_, err := client.CNEP(ctx, transparenciacgu.SancoesParams{DataInicial: "2025-01-01"})
			return err
		}},
		{"invalid CEPIM CNPJ", func() error {
			_, err := client.CEPIM(ctx, transparenciacgu.CEPIMParams{CNPJ: "12345"})
			return err
		}},
		{"invalid CEAF CPF", func() error {
			_, err := client.CEAF(ctx, transparenciacgu.CEAFParams{CPF: "123"})
			return err
		}},
		{"missing contratos filter", func() error {
			_, err := client.Contratos(ctx, transparenciacgu.ContratosParams{})
			return err
		}},
		{"invalid contratos cpfCnpj", func() error {
			_, err := client.ContratosPorCPFCNPJ(ctx, transparenciacgu.ContratosCPFCNPJParams{CPFCNPJ: "999"})
			return err
		}},
		{"missing despesas codigoPessoa", func() error {
			_, err := client.DespesasPorFavorecido(ctx, transparenciacgu.DespesasFavorecidoParams{})
			return err
		}},
		{"invalid despesas fase", func() error {
			_, err := client.DespesasPorFavorecido(ctx, transparenciacgu.DespesasFavorecidoParams{CodigoPessoa: "12345678000190", Fase: 9})
			return err
		}},
		{"missing servidores remuneracao id/cpf", func() error {
			_, err := client.ServidoresRemuneracao(ctx, transparenciacgu.ServidoresRemuneracaoParams{MesAno: "202501"})
			return err
		}},
		{"invalid mesAno", func() error {
			_, err := client.ServidoresRemuneracao(ctx, transparenciacgu.ServidoresRemuneracaoParams{ID: 1, MesAno: "202513"})
			return err
		}},
	}

	for _, tc := range badCalls {
		if err := tc.fn(); !errors.Is(err, transparenciacgu.ErrInvalidParams) {
			t.Errorf("%s: got err=%v, want ErrInvalidParams", tc.name, err)
		}
	}
}
