package siconfi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/tesouro-siconfi"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
		coleta.WithMaxDelay(5*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestClientNilGuard(t *testing.T) {
	ctx := context.Background()
	c := siconfi.NewClient(nil)

	if _, err := c.Entes(ctx); err == nil {
		t.Fatal("expected error for nil *coleta.Client on Entes")
	}
	if _, err := c.ExtratoEntregas(ctx, siconfi.ExtratoEntregasQuery{IDEnte: "3550308", AnoReferencia: 2024}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on ExtratoEntregas")
	}
	if _, err := c.RREO(ctx, siconfi.RREOQuery{IDEnte: "3550308", AnoExercicio: 2024, Periodo: 1}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on RREO")
	}
	if _, err := c.RGF(ctx, siconfi.RGFQuery{IDEnte: "3550308", AnoExercicio: 2024, Periodo: 1, Poder: "E"}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on RGF")
	}
	if _, err := c.DCA(ctx, siconfi.DCAQuery{IDEnte: "3550308", AnoExercicio: 2024}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on DCA")
	}
	if _, err := c.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCPatrimonial,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 1,
		ClasseConta:   1,
		IDTV:          "ending_balance",
	}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on MSC")
	}
}

func TestEntesFixtureAndPagination(t *testing.T) {
	ctx := context.Background()

	t.Run("fixture single page", func(t *testing.T) {
		body := []byte(`{
			"items": [
				{
					"cod_ibge": 3550308,
					"ente": "São Paulo",
					"capital": "1",
					"regiao": "SE",
					"uf": "SP",
					"esfera": "M",
					"exercicio": 2024,
					"populacao": 11451999,
					"cnpj": "46395000000139"
				}
			],
			"hasMore": false,
			"limit": 5000,
			"offset": 0,
			"count": 1
		}`)
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/entes": {Body: body, ContentType: "application/json"},
		})
		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL+"/"))

		res, err := client.Entes(ctx)
		if err != nil {
			t.Fatalf("Entes: %v", err)
		}
		if len(res.Entes) != 1 || res.Entes[0].CodIBGE != 3550308 || res.Entes[0].Capital != "1" {
			t.Fatalf("unexpected entes: %+v", res.Entes)
		}
		if res.HasMore || len(res.Manifests) != 1 || res.Manifests[0].SHA256 == "" {
			t.Fatalf("unexpected provenance: hasMore=%v manifests=%+v", res.HasMore, res.Manifests)
		}
		if res.Entes[0].SourceURL != srv.URL+"/entes?offset=0" {
			t.Fatalf("unexpected sourceUrl: %q", res.Entes[0].SourceURL)
		}
	})

	t.Run("multi-page offset pagination", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/entes" {
				http.NotFound(w, r)
				return
			}
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("offset") {
			case "0":
				_, _ = w.Write([]byte(`{
					"items": [
						{"cod_ibge": 1, "ente": "União", "capital": null, "esfera": "U", "exercicio": 2024},
						{"cod_ibge": 35, "ente": "São Paulo", "capital": 0, "uf": "SP", "esfera": "E", "exercicio": 2024}
					],
					"hasMore": true,
					"limit": 2,
					"offset": 0,
					"count": 2
				}`))
			case "2":
				_, _ = w.Write([]byte(`{
					"items": [
						{"cod_ibge": 3550308, "ente": "São Paulo", "capital": "1", "uf": "SP", "esfera": "M", "exercicio": 2024, "populacao": 11451999}
					],
					"hasMore": false,
					"limit": 2,
					"offset": 2,
					"count": 1
				}`))
			default:
				http.Error(w, "unexpected offset", http.StatusBadRequest)
			}
		}))
		t.Cleanup(srv.Close)

		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
		res, err := client.Entes(ctx)
		if err != nil {
			t.Fatalf("Entes: %v", err)
		}
		if calls.Load() != 2 || len(res.Entes) != 3 || len(res.Manifests) != 2 {
			t.Fatalf("calls=%d len(entes)=%d len(manifests)=%d", calls.Load(), len(res.Entes), len(res.Manifests))
		}
		if res.Entes[0].SourceURL != srv.URL+"/entes?offset=0" || res.Entes[2].SourceURL != srv.URL+"/entes?offset=2" {
			t.Fatalf("unexpected sourceURLs: %q, %q", res.Entes[0].SourceURL, res.Entes[2].SourceURL)
		}
	})
}

func TestExtratoEntregas(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/extrato_entregas" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("id_ente") != "3550308" || q.Get("an_referencia") != "2024" {
			http.Error(w, "missing params", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{
					"exercicio": 2024,
					"cod_ibge": 3550308,
					"populacao": 11451999,
					"instituicao": "Prefeitura Municipal de São Paulo - SP",
					"entregavel": "RREO",
					"periodo": 6,
					"periodicidade": "B",
					"status_relatorio": "HO",
					"data_status": "2025-01-30T14:22:10Z",
					"forma_envio": "I",
					"tipo_relatorio": "S"
				}
			],
			"hasMore": false,
			"offset": 0,
			"count": 1
		}`))
	}))
	t.Cleanup(srv.Close)

	client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
	res, err := client.ExtratoEntregas(ctx, siconfi.ExtratoEntregasQuery{
		IDEnte:        " 3550308 ",
		AnoReferencia: 2024,
	})
	if err != nil {
		t.Fatalf("ExtratoEntregas: %v", err)
	}
	if len(res.Entregas) != 1 || res.Entregas[0].Entregavel != "RREO" || res.Entregas[0].StatusRelatorio != "HO" {
		t.Fatalf("unexpected entregas: %+v", res.Entregas)
	}

	if _, err := client.ExtratoEntregas(ctx, siconfi.ExtratoEntregasQuery{IDEnte: "abc", AnoReferencia: 2024}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for non-numeric id_ente, got %v", err)
	}
	if _, err := client.ExtratoEntregas(ctx, siconfi.ExtratoEntregasQuery{IDEnte: "3550308", AnoReferencia: 0}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for zero year, got %v", err)
	}
}

func TestRREO(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rreo" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("an_exercicio") != "2024" ||
			q.Get("nr_periodo") != "6" ||
			q.Get("co_tipo_demonstrativo") != "RREO" ||
			q.Get("no_anexo") != "RREO-Anexo 01" ||
			q.Get("co_esfera") != "M" ||
			q.Get("id_ente") != "3550308" {
			http.Error(w, "unexpected query: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("offset") {
		case "0":
			_, _ = w.Write([]byte(`{
				"items": [
					{
						"exercicio": 2024,
						"demonstrativo": "RREO",
						"periodo": 6,
						"periodicidade": "B",
						"instituicao": "Prefeitura Municipal de São Paulo - SP",
						"cod_ibge": 3550308,
						"uf": "SP",
						"populacao": 11451999,
						"anexo": "RREO-Anexo 01",
						"esfera": "M",
						"rotulo": "Padrão",
						"coluna": "PREVISÃO ATUALIZADA (a)",
						"cod_conta": "ReceitasExcetoIntraOrcamentarias",
						"conta": "RECEITAS (EXCETO INTRA-ORÇAMENTÁRIAS) (I)",
						"valor": 1122334455.67
					}
				],
				"hasMore": true,
				"offset": 0,
				"count": 1
			}`))
		case "1":
			_, _ = w.Write([]byte(`{
				"items": [
					{
						"exercicio": 2024,
						"demonstrativo": "RREO",
						"periodo": 6,
						"periodicidade": "B",
						"instituicao": "Prefeitura Municipal de São Paulo - SP",
						"cod_ibge": 3550308,
						"uf": "SP",
						"anexo": "RREO-Anexo 01",
						"esfera": "M",
						"coluna": "% REALIZADO",
						"cod_conta": "PercentualRealizado",
						"conta": "% REALIZADO SOBRE A PREVISÃO",
						"valor": 97.4512
					}
				],
				"hasMore": false,
				"offset": 1,
				"count": 1
			}`))
		default:
			http.Error(w, "bad offset", http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)

	client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
	res, err := client.RREO(ctx, siconfi.RREOQuery{
		AnoExercicio: 2024,
		Periodo:      6,
		Anexo:        "RREO-Anexo 01",
		Esfera:       "m",
		IDEnte:       "3550308",
	})
	if err != nil {
		t.Fatalf("RREO: %v", err)
	}
	if len(res.Items) != 2 || len(res.Manifests) != 2 {
		t.Fatalf("unexpected counts: items=%d manifests=%d", len(res.Items), len(res.Manifests))
	}
	if !res.Items[0].Valor.ExactCents || res.Items[0].Valor.Cents != 112233445567 {
		t.Fatalf("unexpected exact valor: %+v", res.Items[0].Valor)
	}
	if res.Items[1].Valor.ExactCents || !res.Items[1].Valor.Valid || res.Items[1].Valor.Raw != "97.4512" {
		t.Fatalf("unexpected fractional valor: %+v", res.Items[1].Valor)
	}

	if _, err := client.RREO(ctx, siconfi.RREOQuery{AnoExercicio: 2024, Periodo: 7, IDEnte: "3550308"}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for periodo=7, got %v", err)
	}
	if _, err := client.RREO(ctx, siconfi.RREOQuery{AnoExercicio: 2024, Periodo: 1, TipoDemonstrativo: "OUTRO", IDEnte: "3550308"}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for invalid TipoDemonstrativo, got %v", err)
	}
}

func TestRGFAndDCA(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rgf":
			q := r.URL.Query()
			if q.Get("an_exercicio") != "2024" ||
				q.Get("in_periodicidade") != "Q" ||
				q.Get("nr_periodo") != "3" ||
				q.Get("co_tipo_demonstrativo") != "RGF" ||
				q.Get("co_poder") != "E" ||
				q.Get("id_ente") != "35" {
				http.Error(w, "unexpected rgf query: "+r.URL.RawQuery, http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{
				"items": [
					{
						"exercicio": 2024,
						"demonstrativo": "RGF",
						"periodo": 3,
						"periodicidade": "Q",
						"instituicao": "Governo do Estado de São Paulo",
						"cod_ibge": 35,
						"uf": "SP",
						"anexo": "RGF-Anexo 01",
						"esfera": "E",
						"poder": "E",
						"coluna": "% sobre a RCL Ajustada",
						"cod_conta": "DespesaComPessoalTotal",
						"conta": "DESPESA TOTAL COM PESSOAL - DTP",
						"valor": 43.8721
					}
				],
				"hasMore": false
			}`))
		case "/dca":
			q := r.URL.Query()
			if q.Get("an_exercicio") != "2023" ||
				q.Get("no_anexo") != "DCA-Anexo I-AB" ||
				q.Get("id_ente") != "3550308" {
				http.Error(w, "unexpected dca query: "+r.URL.RawQuery, http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{
				"items": [
					{
						"exercicio": 2023,
						"demonstrativo": "DCA",
						"instituicao": "Prefeitura Municipal de São Paulo - SP",
						"cod_ibge": 3550308,
						"uf": "SP",
						"anexo": "DCA-Anexo I-AB",
						"coluna": "Saldo do Exercício",
						"cod_conta": "AtivoCirculante",
						"conta": "Ativo Circulante",
						"valor": "45000000.10"
					}
				],
				"hasMore": false
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))

	rgf, err := client.RGF(ctx, siconfi.RGFQuery{
		AnoExercicio: 2024,
		Periodo:      3,
		Poder:        "e",
		IDEnte:       "35",
	})
	if err != nil {
		t.Fatalf("RGF: %v", err)
	}
	if len(rgf.Items) != 1 || rgf.Items[0].Poder != "E" || rgf.Items[0].Valor.Raw != "43.8721" || rgf.Items[0].Valor.ExactCents {
		t.Fatalf("unexpected rgf result: %+v", rgf.Items)
	}

	dca, err := client.DCA(ctx, siconfi.DCAQuery{
		AnoExercicio: 2023,
		Anexo:        "DCA-Anexo I-AB",
		IDEnte:       "3550308",
	})
	if err != nil {
		t.Fatalf("DCA: %v", err)
	}
	if len(dca.Items) != 1 || !dca.Items[0].Valor.ExactCents || dca.Items[0].Valor.Cents != 4500000010 {
		t.Fatalf("unexpected dca result: %+v", dca.Items)
	}

	if _, err := client.RGF(ctx, siconfi.RGFQuery{AnoExercicio: 2024, Periodicidade: "S", Periodo: 3, Poder: "E", IDEnte: "35"}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for semestral periodo=3, got %v", err)
	}
	if _, err := client.RGF(ctx, siconfi.RGFQuery{AnoExercicio: 2024, Periodo: 1, Poder: "X", IDEnte: "35"}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for invalid poder, got %v", err)
	}
}

func TestMSC(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		switch r.URL.Path {
		case "/msc_patrimonial":
			if q.Get("co_tipo_matriz") != "MSCC" || q.Get("classe_conta") != "1" || q.Get("id_tv") != "ending_balance" {
				http.Error(w, "bad patrimonial query", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{
				"items": [{
					"tipo_matriz": "MSCC",
					"cod_ibge": 3550308,
					"classe_conta": 1,
					"conta_contabil": "111110100",
					"poder_orgao": "10131",
					"financeiro_permanente": 1,
					"ano_fonte_recursos": 2024,
					"fonte_recursos": "1500000",
					"tipo_valor": "ending_balance",
					"valor": 250000.75,
					"natureza_conta": "D",
					"mes_referencia": 1,
					"exercicio": 2024,
					"entrada_msc": 1
				}],
				"hasMore": false
			}`))
		case "/msc_orcamentaria":
			if q.Get("co_tipo_matriz") != "MSCE" || q.Get("classe_conta") != "6" || q.Get("id_tv") != "period_change" {
				http.Error(w, "bad orcamentaria query", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{
				"items": [{
					"tipo_matriz": "MSCE",
					"cod_ibge": 3550308,
					"classe_conta": 6,
					"conta_contabil": "622130100",
					"funcao": "12",
					"subfuncao": "361",
					"natureza_despesa": "33903000",
					"tipo_valor": "period_change",
					"valor": -1000.50,
					"natureza_conta": "C",
					"mes_referencia": 12,
					"exercicio": 2024
				}],
				"hasMore": false
			}`))
		case "/msc_controle":
			if q.Get("classe_conta") != "7" || q.Get("id_tv") != "beginning_balance" {
				http.Error(w, "bad controle query", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{
				"items": [{
					"tipo_matriz": "MSCC",
					"cod_ibge": 3550308,
					"classe_conta": 7,
					"conta_contabil": "711100000",
					"tipo_valor": "beginning_balance",
					"valor": 500,
					"natureza_conta": "D",
					"mes_referencia": 1,
					"exercicio": 2024
				}],
				"hasMore": false
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))

	pat, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCPatrimonial,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 1,
		ClasseConta:   1,
		IDTV:          "ending_balance",
	})
	if err != nil {
		t.Fatalf("MSC patrimonial: %v", err)
	}
	if len(pat.Items) != 1 || pat.Items[0].Valor.Cents != 25000075 || pat.Items[0].FinanceiroPermanente != "1" {
		t.Fatalf("unexpected patrimonial: %+v", pat.Items)
	}

	orc, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCOrcamentaria,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 12,
		TipoMatriz:    "msce",
		ClasseConta:   6,
		IDTV:          "period_change",
	})
	if err != nil {
		t.Fatalf("MSC orcamentaria: %v", err)
	}
	if len(orc.Items) != 1 || orc.Items[0].Valor.Cents != -100050 || orc.Items[0].Funcao != "12" {
		t.Fatalf("unexpected orcamentaria: %+v", orc.Items)
	}

	ctrl, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCControle,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 1,
		ClasseConta:   7,
		IDTV:          "beginning_balance",
	})
	if err != nil {
		t.Fatalf("MSC controle: %v", err)
	}
	if len(ctrl.Items) != 1 || ctrl.Items[0].Valor.Cents != 50000 || ctrl.Natureza != siconfi.MSCControle {
		t.Fatalf("unexpected controle: %+v", ctrl)
	}

	// Validation errors
	if _, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCPatrimonial,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 1,
		ClasseConta:   5,
		IDTV:          "ending_balance",
	}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for classe_conta=5 on patrimonial, got %v", err)
	}
	if _, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCOrcamentaria,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 13,
		ClasseConta:   5,
		IDTV:          "ending_balance",
	}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for month 13, got %v", err)
	}
	if _, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCControle,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 1,
		ClasseConta:   7,
		IDTV:          "invalid",
	}); !errors.Is(err, siconfi.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for invalid id_tv, got %v", err)
	}
}

func TestPaginationGuardsAndErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("stalled empty page with hasMore true", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/entes": {
				Body:        []byte(`{"items": [], "hasMore": true, "offset": 0, "count": 0}`),
				ContentType: "application/json",
			},
		})
		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
		_, err := client.Entes(ctx)
		if !errors.Is(err, siconfi.ErrPaginationStalled) {
			t.Fatalf("expected ErrPaginationStalled, got %v", err)
		}
	})

	t.Run("max pages cap sets HasMore true", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"items": [{"cod_ibge": 3550308, "ente": "São Paulo"}],
				"hasMore": true
			}`))
		}))
		t.Cleanup(srv.Close)

		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL), siconfi.WithMaxPages(2))
		res, err := client.Entes(ctx)
		if err != nil {
			t.Fatalf("Entes with maxPages: %v", err)
		}
		if !res.HasMore || len(res.Entes) != 2 || len(res.Manifests) != 2 {
			t.Fatalf("expected truncated 2-page result, got hasMore=%v len=%d manifests=%d", res.HasMore, len(res.Entes), len(res.Manifests))
		}
	})

	t.Run("HTTP 404 propagates coleta.HTTPError", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{})
		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
		_, err := client.Entes(ctx)
		var httpErr *coleta.HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
			t.Fatalf("expected *coleta.HTTPError 404, got %v", err)
		}
	})

	t.Run("HTML 200 payload rejected", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/entes": {
				Body:        []byte(`<!doctype html><html><body>WAF block</body></html>`),
				ContentType: "text/html",
			},
		})
		client := siconfi.NewClient(newTestColetaClient(t), siconfi.WithBaseURL(srv.URL))
		_, err := client.Entes(ctx)
		if !errors.Is(err, coleta.ErrUnexpectedHTML) {
			t.Fatalf("expected coleta.ErrUnexpectedHTML, got %v", err)
		}
	})
}
