package camara_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/camara"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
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

func TestDeputadosPaginationAndProvenance(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados": {
			File:        "testdata/deputados_page1.json",
			ContentType: "application/json",
		},
		"/deputados-page-2": {
			File:        "testdata/deputados_page2.json",
			ContentType: "application/json",
		},
	})

	client := camara.NewClient(
		newTestColetaClient(t),
		camara.WithBaseURL(srv.URL),
		camara.WithMinDeputados(3),
	)

	deps, manifests, err := client.Deputados(context.Background())
	if err != nil {
		t.Fatalf("Deputados: %v", err)
	}
	if len(deps) != 3 {
		t.Fatalf("got %d deputados, want 3", len(deps))
	}
	if len(manifests) != 2 {
		t.Fatalf("got %d manifests, want 2", len(manifests))
	}
	if deps[0].ID != 204554 || deps[0].SourceURL == "" || deps[0].SourceRecord != "204554" {
		t.Fatalf("unexpected first deputy provenance: %+v", deps[0])
	}
	if deps[2].ID != 220593 || deps[2].SourceURL != srv.URL+"/deputados-page-2" {
		t.Fatalf("unexpected third deputy provenance: %+v", deps[2])
	}
}

func TestDeputadosPaginationCycle(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados": {
			Body: []byte(`{"dados":[{"id":1,"nome":"A"}],"links":[{"rel":"next","href":"/deputados-page-2"}]}`),
		},
		"/deputados-page-2": {
			Body: []byte(`{"dados":[{"id":2,"nome":"B"}],"links":[{"rel":"next","href":"/deputados?itens=100"}]}`),
		},
	})

	client := camara.NewClient(
		newTestColetaClient(t),
		camara.WithBaseURL(srv.URL),
		camara.WithMinDeputados(1),
	)

	_, _, err := client.Deputados(context.Background())
	if !errors.Is(err, camara.ErrPaginationCycle) {
		t.Fatalf("got err=%v, want ErrPaginationCycle", err)
	}
}

func TestDeputadosDuplicateID(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados": {
			Body: []byte(`{"dados":[{"id":1,"nome":"A"}],"links":[{"rel":"next","href":"/deputados-page-2"}]}`),
		},
		"/deputados-page-2": {
			Body: []byte(`{"dados":[{"id":1,"nome":"A"}],"links":[]}`),
		},
	})

	client := camara.NewClient(
		newTestColetaClient(t),
		camara.WithBaseURL(srv.URL),
		camara.WithMinDeputados(1),
	)

	_, _, err := client.Deputados(context.Background())
	if !errors.Is(err, camara.ErrDuplicateDeputado) {
		t.Fatalf("got err=%v, want ErrDuplicateDeputado", err)
	}
}

func TestDeputadosSanityFloor(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados": {
			File:        "testdata/deputados_page1.json",
			ContentType: "application/json",
		},
		"/deputados-page-2": {
			File:        "testdata/deputados_page2.json",
			ContentType: "application/json",
		},
	})

	// Default minDeputados is 400, fixture has 3.
	client := camara.NewClient(newTestColetaClient(t), camara.WithBaseURL(srv.URL))

	_, _, err := client.Deputados(context.Background())
	if !errors.Is(err, camara.ErrIncompleteRegistry) {
		t.Fatalf("got err=%v, want ErrIncompleteRegistry", err)
	}
}

func TestDeputadosHTTPErrorNeverEmpty(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados": {
			Status: http.StatusInternalServerError,
			Body:   []byte("internal error"),
		},
	})

	client := camara.NewClient(
		newTestColetaClient(t),
		camara.WithBaseURL(srv.URL),
		camara.WithMinDeputados(0),
	)

	deps, _, err := client.Deputados(context.Background())
	if err == nil {
		t.Fatal("expected HTTP error, got nil")
	}
	if len(deps) != 0 {
		t.Fatalf("expected nil/empty deps on error, got %d", len(deps))
	}
}

func TestDeputadoHistoricoLegislatura(t *testing.T) {
	hits := 0
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/deputados/204554": {
			File:        "testdata/deputado_204554.json",
			ContentType: "application/json",
		},
		"/deputados/204554/historico": {
			File:        "testdata/historico_204554.json",
			ContentType: "application/json",
		},
		"/legislaturas/57": {
			File:        "testdata/legislatura_57.json",
			ContentType: "application/json",
		},
	})
	_ = hits

	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithClock(func() time.Time { return now }),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}

	client := camara.NewClient(hc, camara.WithBaseURL(srv.URL))

	det, mDet, err := client.Deputado(context.Background(), 204554, 0)
	if err != nil {
		t.Fatalf("Deputado: %v", err)
	}
	if det.NomeCivil != "ABILIO JACQUES BRUNINI MOUMER" || det.CPF != "12345678900" {
		t.Fatalf("unexpected DeputadoDetalhe: %+v", det)
	}
	if det.DataNascimento != "1984-01-31" || det.MunicipioNascimento != "Cuiabá" || det.UFNascimento != "MT" {
		t.Fatalf("unexpected birth fields: %+v", det)
	}
	if det.UltimoStatus.SiglaPartido != "PL" || mDet.URL == "" {
		t.Fatalf("unexpected UltimoStatus or manifest: %+v %+v", det.UltimoStatus, mDet)
	}

	hist, mHist, err := client.Historico(context.Background(), 204554, 0)
	if err != nil {
		t.Fatalf("Historico: %v", err)
	}
	if len(hist) != 2 || mHist.URL == "" {
		t.Fatalf("unexpected Historico: len=%d manifest=%+v", len(hist), mHist)
	}

	leg, mLeg, err := client.Legislatura(context.Background(), 57)
	if err != nil {
		t.Fatalf("Legislatura: %v", err)
	}
	if leg.DataInicio != "2023-02-01" || leg.DataFim != "2027-01-31" || mLeg.CacheReused {
		t.Fatalf("unexpected Legislatura first fetch: %+v %+v", leg, mLeg)
	}

	// Second call within 365 days must reuse local cache.
	leg2, mLeg2, err := client.Legislatura(context.Background(), 57)
	if err != nil {
		t.Fatalf("Legislatura cached: %v", err)
	}
	if !mLeg2.CacheReused || leg2.ID != 57 {
		t.Fatalf("expected CacheReused=true on second Legislatura call, got %+v", mLeg2)
	}
}

func TestAffiliationsFromHistory(t *testing.T) {
	legislatures := map[int]camara.Legislatura{
		57: {ID: 57, DataInicio: "2023-02-01", DataFim: "2027-01-31"},
	}

	history := []camara.HistoricoItem{
		// Before legislature start -> ignored
		{IDLegislatura: 57, SiglaPartido: "OLD", DataHora: "2023-01-15T10:00"},
		// Start of term
		{IDLegislatura: 57, SiglaPartido: "PL", DataHora: "2023-02-01T10:00"},
		// Same party again later -> no split
		{IDLegislatura: 57, SiglaPartido: "PL", DataHora: "2023-06-01T10:00"},
		// Same-day conflict: two distinct parties on 2024-03-10
		{IDLegislatura: 57, SiglaPartido: "PL", DataHora: "2024-03-10T09:00"},
		{IDLegislatura: 57, SiglaPartido: "UNIÃO", DataHora: "2024-03-10T18:00"},
		// Future event after today -> ignored
		{IDLegislatura: 57, SiglaPartido: "MDB", DataHora: "2026-01-01T10:00"},
	}

	got := camara.AffiliationsFromHistory(history, legislatures, "2025-05-01")
	want := []camara.Affiliation{
		{Start: "2023-02-01", End: "2024-03-09", Party: "PL"},
		{Start: "2024-03-10", End: "2024-03-10", Party: camara.UnknownParty},
		{Start: "2024-03-11", End: "2027-01-31", Party: "UNIÃO"},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d affiliations (%+v), want %d (%+v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("affiliation[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestMandateFromHistory(t *testing.T) {
	legislatures := map[int]camara.Legislatura{
		56: {ID: 56, DataInicio: "2019-02-01", DataFim: "2023-01-31"},
		57: {ID: 57, DataInicio: "2023-02-01", DataFim: "2027-01-31"},
	}

	t.Run("active mandate uses legislature end", func(t *testing.T) {
		history := []camara.HistoricoItem{
			{IDLegislatura: 56, Situacao: "Exercício", DataHora: "2019-02-01T10:00"},
			{IDLegislatura: 57, Situacao: "Exercício", DataHora: "2023-02-01T10:00"},
		}
		m := camara.MandateFromHistory(history, legislatures, "2025-05-01")
		if m == nil || m.Start != "2023-02-01" || m.End != "2027-01-31" || !m.Partial {
			t.Fatalf("unexpected mandate: %+v", m)
		}
	})

	t.Run("definitive exit truncates end", func(t *testing.T) {
		history := []camara.HistoricoItem{
			{IDLegislatura: 57, Situacao: "Exercício", DataHora: "2023-02-01T10:00"},
			{IDLegislatura: 57, Situacao: "Vacância", DataHora: "2024-12-31T15:00", DescricaoStatus: "Afastamento definitivo - Renúncia"},
		}
		m := camara.MandateFromHistory(history, legislatures, "2025-05-01")
		if m == nil || m.Start != "2023-02-01" || m.End != "2024-12-31" || !m.Partial {
			t.Fatalf("unexpected mandate: %+v", m)
		}
	})

	t.Run("no exercise returns nil", func(t *testing.T) {
		history := []camara.HistoricoItem{
			{IDLegislatura: 57, Situacao: "Suplência", DataHora: "2023-02-01T10:00"},
		}
		if m := camara.MandateFromHistory(history, legislatures, "2025-05-01"); m != nil {
			t.Fatalf("expected nil mandate, got %+v", m)
		}
	})
}
