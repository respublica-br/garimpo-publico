package senado_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/senado"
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

func buildSenadoresAtualPayload(count int, dupFirst bool) []byte {
	type ident struct {
		CodigoParlamentar       string `json:"CodigoParlamentar"`
		NomeParlamentar         string `json:"NomeParlamentar"`
		SiglaPartidoParlamentar string `json:"SiglaPartidoParlamentar"`
		UfParlamentar           string `json:"UfParlamentar"`
	}
	type parl struct {
		IdentificacaoParlamentar ident `json:"IdentificacaoParlamentar"`
	}

	items := make([]parl, 0, count)
	for i := 1; i <= count; i++ {
		code := fmt.Sprintf("%d", 5000+i)
		if dupFirst && i == count {
			code = "5001"
		}
		items = append(items, parl{
			IdentificacaoParlamentar: ident{
				CodigoParlamentar:       code,
				NomeParlamentar:         fmt.Sprintf("Senador %d", i),
				SiglaPartidoParlamentar: "PSD",
				UfParlamentar:           "SP",
			},
		})
	}

	payload := map[string]any{
		"ListaParlamentarEmExercicio": map[string]any{
			"Parlamentares": map[string]any{
				"Parlamentar": items,
			},
		},
	}
	data, _ := json.Marshal(payload)
	return data
}

func TestSenadoresAtuais(t *testing.T) {
	ctx := context.Background()

	t.Run("valid 72 senators with default floor 70", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/senador/lista/atual.json": {
				Body:        buildSenadoresAtualPayload(72, false),
				ContentType: "application/json",
			},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithLegisBaseURL(srv.URL))
		res, err := client.SenadoresAtuais(ctx)
		if err != nil {
			t.Fatalf("SenadoresAtuais failed: %v", err)
		}
		if len(res.Senadores) != 72 {
			t.Fatalf("len(Senadores) = %d, want 72", len(res.Senadores))
		}
		if res.SourceURL != srv.URL+"/senador/lista/atual.json" {
			t.Errorf("SourceURL = %q", res.SourceURL)
		}
		if res.Manifest.SHA256 == "" || res.Manifest.HTTPStatus != 200 {
			t.Errorf("Manifest missing provenance: %+v", res.Manifest)
		}
	})

	t.Run("rejects below sanity floor", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/senador/lista/atual.json": {
				Body:        buildSenadoresAtualPayload(69, false),
				ContentType: "application/json",
			},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithLegisBaseURL(srv.URL))
		if _, err := client.SenadoresAtuais(ctx); err == nil {
			t.Fatal("expected error when count < 70, got nil")
		}
	})

	t.Run("rejects duplicate CodigoParlamentar", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/senador/lista/atual.json": {
				Body:        buildSenadoresAtualPayload(70, true),
				ContentType: "application/json",
			},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithLegisBaseURL(srv.URL))
		if _, err := client.SenadoresAtuais(ctx); err == nil {
			t.Fatal("expected error on duplicate CodigoParlamentar, got nil")
		}
	})
}

func TestSenadorFiliacoesMandatosMateriasVotacoes(t *testing.T) {
	ctx := context.Background()
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/senador/5988.json":           {File: "testdata/senador_5988.json", ContentType: "application/json"},
		"/senador/5988/filiacoes.json": {File: "testdata/filiacoes_single.json", ContentType: "application/json"},
		"/senador/5988/mandatos.json":  {File: "testdata/mandatos_single.json", ContentType: "application/json"},
		"/materia/pesquisa/lista.json": {File: "testdata/materias.json", ContentType: "application/json"},
		"/senador/5988/votacoes.json":  {File: "testdata/votacoes_single.json", ContentType: "application/json"},
	})
	client := senado.NewClient(newTestColetaClient(t), senado.WithLegisBaseURL(srv.URL))

	sen, err := client.Senador(ctx, "5988", 0)
	if err != nil {
		t.Fatalf("Senador: %v", err)
	}
	if sen.Parlamentar.IdentificacaoParlamentar.NomeParlamentar != "Senador Exemplo" {
		t.Errorf("unexpected NomeParlamentar: %q", sen.Parlamentar.IdentificacaoParlamentar.NomeParlamentar)
	}
	if sen.Manifest.SHA256 == "" {
		t.Error("Senador missing manifest SHA256")
	}

	fil, err := client.Filiacoes(ctx, "5988", 0)
	if err != nil {
		t.Fatalf("Filiacoes: %v", err)
	}
	if len(fil.Filiacoes) != 1 || fil.Filiacoes[0].Partido.SiglaPartido != "PSD" {
		t.Fatalf("unexpected Filiacoes: %+v", fil.Filiacoes)
	}

	man, err := client.Mandatos(ctx, "5988", 0)
	if err != nil {
		t.Fatalf("Mandatos: %v", err)
	}
	if len(man.Mandatos) != 1 || len(man.Mandatos[0].Exercicios.Exercicio) != 1 {
		t.Fatalf("unexpected Mandatos: %+v", man.Mandatos)
	}

	mat, err := client.Materias(ctx, senado.MateriasParams{Sigla: "PL", Ano: 2024})
	if err != nil {
		t.Fatalf("Materias: %v", err)
	}
	if len(mat.Materias) != 1 || mat.Materias[0].Codigo != "160001" {
		t.Fatalf("unexpected Materias: %+v", mat.Materias)
	}

	vot, err := client.VotacoesSenador(ctx, "5988", 0)
	if err != nil {
		t.Fatalf("VotacoesSenador: %v", err)
	}
	if len(vot.Votacoes) != 1 || vot.Votacoes[0].SiglaDescricaoVoto != "Sim" {
		t.Fatalf("unexpected Votacoes: %+v", vot.Votacoes)
	}
}

func TestDespesasCEAPS(t *testing.T) {
	ctx := context.Background()

	t.Run("valid with negative estorno", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/despesas_ceaps/2024": {File: "testdata/ceaps_2024.json", ContentType: "application/json"},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithAdminBaseURL(srv.URL))
		res, err := client.DespesasCEAPS(ctx, 2024)
		if err != nil {
			t.Fatalf("DespesasCEAPS: %v", err)
		}
		if len(res.Despesas) != 2 {
			t.Fatalf("len(Despesas) = %d, want 2", len(res.Despesas))
		}
		if res.Despesas[0].ValorReembolsadoCents != 350050 {
			t.Errorf("Despesas[0].ValorReembolsadoCents = %d, want 350050", res.Despesas[0].ValorReembolsadoCents)
		}
		if res.Despesas[1].ValorReembolsadoCents != -45025 {
			t.Errorf("Despesas[1].ValorReembolsadoCents = %d, want -45025 (estorno)", res.Despesas[1].ValorReembolsadoCents)
		}
		if res.Manifest.SHA256 == "" || res.SourceURL == "" {
			t.Errorf("missing provenance: %+v", res)
		}
	})

	t.Run("rejects empty array", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/despesas_ceaps/2024": {Body: []byte(`[]`), ContentType: "application/json"},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithAdminBaseURL(srv.URL))
		if _, err := client.DespesasCEAPS(ctx, 2024); err == nil {
			t.Fatal("expected error for empty CEAPS array")
		}
	})

	t.Run("rejects invalid competence", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/despesas_ceaps/2024": {
				Body:        []byte(`[{"id":1,"ano":2023,"mes":13,"codSenador":5988,"valorReembolsado":10.00}]`),
				ContentType: "application/json",
			},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithAdminBaseURL(srv.URL))
		if _, err := client.DespesasCEAPS(ctx, 2024); err == nil {
			t.Fatal("expected error for invalid competence")
		}
	})

	t.Run("HTTP error never returns empty result", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/despesas_ceaps/2024": {Status: http.StatusNotFound, Body: []byte("not found")},
		})
		client := senado.NewClient(newTestColetaClient(t), senado.WithAdminBaseURL(srv.URL))
		res, err := client.DespesasCEAPS(ctx, 2024)
		if err == nil {
			t.Fatal("expected error on 404, got nil")
		}
		if res != nil {
			t.Fatalf("expected nil result on error, got %+v", res)
		}
	})
}

func TestStreamCEAPSCSV(t *testing.T) {
	ctx := context.Background()

	// Verify Accept header is */* and not application/json (avoiding HTTP 406).
	var gotAccept string
	csvSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		if gotAccept == "application/json" {
			http.Error(w, "Not Acceptable", http.StatusNotAcceptable)
			return
		}
		http.ServeFile(w, r, "testdata/ceaps_2024.csv")
	}))
	t.Cleanup(csvSrv.Close)

	client := senado.NewClient(newTestColetaClient(t))
	var rows []senado.DespesaCEAPS
	res, err := client.StreamCEAPSCSV(ctx, csvSrv.URL+"/ceaps_2024.csv", 2024, func(d senado.DespesaCEAPS) error {
		rows = append(rows, d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCEAPSCSV: %v", err)
	}
	if gotAccept != "*/*" {
		t.Errorf("Accept header = %q, want %q", gotAccept, "*/*")
	}
	if res.Count != 2 || len(rows) != 2 {
		t.Fatalf("got %d rows (res.Count=%d), want 2", len(rows), res.Count)
	}
	if rows[0].ValorReembolsadoCents != 123456 {
		t.Errorf("rows[0].ValorReembolsadoCents = %d, want 123456", rows[0].ValorReembolsadoCents)
	}
	if rows[1].ValorReembolsadoCents != -15025 {
		t.Errorf("rows[1].ValorReembolsadoCents = %d, want -15025 (estorno)", rows[1].ValorReembolsadoCents)
	}
	if res.Manifest.SHA256 == "" {
		t.Error("StreamCEAPSCSV missing manifest SHA256")
	}
}

func TestRecursosUtilizados(t *testing.T) {
	ctx := context.Background()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/5988/recursos-utilizados": {File: "testdata/recursos_2024.json", ContentType: "application/json"},
		"/9999/recursos-utilizados": {Status: http.StatusNotFound, Body: []byte(`{"statusCode":404}`)},
	})
	client := senado.NewClient(newTestColetaClient(t), senado.WithAdminBaseURL(srv.URL))

	t.Run("200 OK returns collected resources in cents", func(t *testing.T) {
		res, err := client.RecursosUtilizados(ctx, "5988", 2024)
		if err != nil {
			t.Fatalf("RecursosUtilizados: %v", err)
		}
		if res.Status != senado.CoverageCollected {
			t.Fatalf("Status = %q, want %q", res.Status, senado.CoverageCollected)
		}
		if len(res.Recursos) != 2 {
			t.Fatalf("len(Recursos) = %d, want 2", len(res.Recursos))
		}
		if res.Recursos[0].ValorCents != 425300 {
			t.Errorf("Recursos[0].ValorCents = %d, want 425300", res.Recursos[0].ValorCents)
		}
		if res.Recursos[1].ValorCents != -10050 {
			t.Errorf("Recursos[1].ValorCents = %d, want -10050", res.Recursos[1].ValorCents)
		}
	})

	t.Run("404 returns CoverageUnavailable and never zero", func(t *testing.T) {
		res, err := client.RecursosUtilizados(ctx, "9999", 2024)
		if err != nil {
			t.Fatalf("RecursosUtilizados(404) unexpected error: %v", err)
		}
		if res.Status != senado.CoverageUnavailable {
			t.Fatalf("Status = %q, want %q", res.Status, senado.CoverageUnavailable)
		}
		if len(res.Recursos) != 0 {
			t.Errorf("expected no recursos on 404, got %d", len(res.Recursos))
		}
		if res.SourceURL == "" || res.Reason == "" {
			t.Errorf("expected SourceURL and Reason on 404, got %+v", res)
		}
	})
}

func TestConcurrentClientSafety(t *testing.T) {
	ctx := context.Background()
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/senador/5988.json":        {File: "testdata/senador_5988.json", ContentType: "application/json"},
		"/9999/recursos-utilizados": {Status: http.StatusNotFound, Body: []byte(`{}`)},
	})
	client := senado.NewClient(
		newTestColetaClient(t),
		senado.WithLegisBaseURL(srv.URL),
		senado.WithAdminBaseURL(srv.URL),
	)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.Senador(ctx, "5988", 0); err != nil {
				t.Errorf("concurrent Senador: %v", err)
			}
			res, err := client.RecursosUtilizados(ctx, "9999", 2024)
			if err != nil || res.Status != senado.CoverageUnavailable {
				t.Errorf("concurrent RecursosUtilizados: err=%v, res=%+v", err, res)
			}
		}()
	}
	wg.Wait()
}
