package transferegov_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
)

func TestEmpenhosAndRepassesEspeciaisAndInstrumento(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/especiais/empenhos-especiais":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0,
				"data": [{
					"id_empenho": "EMP-1",
					"numero_empenho": "2025NE000123",
					"ano_empenho": 2025,
					"id_plano_acao": "PA-1",
					"cnpj_favorecido": "46.395.000/0001-39",
					"valor_empenhado": "350.000,00",
					"valor_liquidado": 350000.00,
					"valor_pago": "350000.00"
				}]
			}`))
		case "/especiais/ordens-pagamentos-ordens-bancarias-especiais":
			// Exercise raw JSON array pagination with short-page termination.
			switch r.URL.Query().Get("pagina") {
			case "1":
				_, _ = w.Write([]byte(`[
					{"id_ordem_bancaria":"OB-1","numero_ordem_bancaria":"2025OB000010","id_plano_acao":"PA-1","cnpj_favorecido":"46395000000139","valor_ordem_bancaria":"175.000,00"},
					{"id_ordem_bancaria":"OB-2","numero_ordem_bancaria":"2025OB000011","id_plano_acao":"PA-1","cnpj_favorecido":"46395000000139","valor_ordem_bancaria":175000.00}
				]`))
			case "2":
				_, _ = w.Write([]byte(`[
					{"id_ordem_bancaria":"OB-3","numero_ordem_bancaria":"2025OB000012","id_plano_acao":"PA-1","valor_ordem_bancaria":"100,00"}
				]`))
			}
		case "/discricionarias/empenhos":
			_, _ = w.Write([]byte(`{"data":[{"id_empenho":"DE-1","numero_empenho":"2025NE999","nr_convenio":"900001/2025","vl_empenhado":"80.000,50"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		case "/discricionarias/desembolsos":
			_, _ = w.Write([]byte(`{"data":[{"id_desembolso":"DD-1","numero_documento":"2025OB999","nr_convenio":"900001/2025","vl_desembolso":"40.000,25"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	empEsp, err := client.EmpenhosEspeciais(ctx, transferegov.EmpenhosParams{IDPlanoAcao: "PA-1"})
	if err != nil || len(empEsp.Empenhos) != 1 || empEsp.Empenhos[0].ValorEmpenhado.Cents != 35000000 {
		t.Fatalf("EmpenhosEspeciais got (%+v, %v)", empEsp, err)
	}

	repEsp, err := client.RepassesEspeciais(ctx, transferegov.RepassesParams{
		IDPlanoAcao:   "PA-1",
		TamanhoPagina: 2,
	})
	if err != nil || len(repEsp.Repasses) != 3 || !repEsp.Complete || repEsp.PagesFetched != 2 {
		t.Fatalf("RepassesEspeciais got (%+v, %v)", repEsp, err)
	}
	if repEsp.Repasses[0].ValorRepasse.Cents != 17500000 || repEsp.Repasses[2].ValorRepasse.Cents != 10000 {
		t.Fatalf("unexpected repasse centavos: %+v", repEsp.Repasses)
	}

	empInst, err := client.EmpenhosInstrumento(ctx, transferegov.EmpenhosParams{NumeroInstrumento: "900001/2025"})
	if err != nil || len(empInst.Empenhos) != 1 || empInst.Empenhos[0].ValorEmpenhado.Cents != 8000050 {
		t.Fatalf("EmpenhosInstrumento got (%+v, %v)", empInst, err)
	}

	desInst, err := client.DesembolsosInstrumento(ctx, transferegov.RepassesParams{NumeroInstrumento: "900001/2025"})
	if err != nil || len(desInst.Repasses) != 1 || desInst.Repasses[0].ValorRepasse.Cents != 4000025 {
		t.Fatalf("DesembolsosInstrumento got (%+v, %v)", desInst, err)
	}
}
