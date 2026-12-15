package receitacnpj

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func TestParseSnapshot(t *testing.T) {
	valid := []string{"2024-01", " 2025-03 ", "2026-12"}
	for _, s := range valid {
		got, err := ParseSnapshot(s)
		if err != nil {
			t.Errorf("ParseSnapshot(%q) unexpected error: %v", s, err)
		}
		if len(got) != 7 {
			t.Errorf("ParseSnapshot(%q) = %q, want 7 chars", s, got)
		}
	}

	invalid := []string{"", "2025", "2025-3", "2025-00", "2025-13", "2025-03-01", "abcd-01", "2025/03"}
	for _, s := range invalid {
		if _, err := ParseSnapshot(s); !errors.Is(err, ErrInvalidSnapshot) {
			t.Errorf("ParseSnapshot(%q) err = %v, want ErrInvalidSnapshot", s, err)
		}
	}
}

func TestURLBuilders(t *testing.T) {
	if got, want := SnapshotsIndexURL(), DefaultBaseURL+"/"; got != want {
		t.Fatalf("SnapshotsIndexURL() = %q, want %q", got, want)
	}

	snapBase, err := SnapshotBaseURL("2025-03")
	if err != nil || snapBase != DefaultBaseURL+"/2025-03" {
		t.Fatalf("SnapshotBaseURL = (%q, %v)", snapBase, err)
	}

	u, err := EmpresasURL("2025-03", 0)
	if err != nil || u != DefaultBaseURL+"/2025-03/Empresas0.zip" {
		t.Fatalf("EmpresasURL = (%q, %v)", u, err)
	}
	u, err = EstabelecimentosURL("2025-03", 9)
	if err != nil || u != DefaultBaseURL+"/2025-03/Estabelecimentos9.zip" {
		t.Fatalf("EstabelecimentosURL = (%q, %v)", u, err)
	}
	u, err = SociosURL("2025-03", 4)
	if err != nil || u != DefaultBaseURL+"/2025-03/Socios4.zip" {
		t.Fatalf("SociosURL = (%q, %v)", u, err)
	}
	u, err = SimplesURL("2025-03")
	if err != nil || u != DefaultBaseURL+"/2025-03/Simples.zip" {
		t.Fatalf("SimplesURL = (%q, %v)", u, err)
	}
	u, err = DominioURL("2025-03", DominioCNAE)
	if err != nil || u != DefaultBaseURL+"/2025-03/Cnaes.zip" {
		t.Fatalf("DominioURL = (%q, %v)", u, err)
	}

	if got, want := MinhaReceitaURL("00000000000191"), DefaultMinhaReceitaBaseURL+"/00000000000191"; got != want {
		t.Fatalf("MinhaReceitaURL = %q, want %q", got, want)
	}

	custom := NewClient(nil,
		WithBaseURL("https://mirror.example.org/cnpj/"),
		WithMinhaReceitaBaseURL("http://localhost:8000/"),
	)
	if got, want := custom.SnapshotsIndexURL(), "https://mirror.example.org/cnpj/"; got != want {
		t.Fatalf("custom.SnapshotsIndexURL() = %q, want %q", got, want)
	}
	if u, err := custom.EmpresasURL("2025-03", 2); err != nil || u != "https://mirror.example.org/cnpj/2025-03/Empresas2.zip" {
		t.Fatalf("custom.EmpresasURL = (%q, %v)", u, err)
	}
	if got, want := custom.MinhaReceitaURL("00000000000191"), "http://localhost:8000/00000000000191"; got != want {
		t.Fatalf("custom.MinhaReceitaURL = %q, want %q", got, want)
	}

	if _, err := EmpresasURL("2025-03", -1); !errors.Is(err, ErrInvalidShard) {
		t.Errorf("shard -1 err = %v, want ErrInvalidShard", err)
	}
	if _, err := EmpresasURL("2025-03", 10); !errors.Is(err, ErrInvalidShard) {
		t.Errorf("shard 10 err = %v, want ErrInvalidShard", err)
	}
	if _, err := DominioURL("2025-03", DominioKind("Invalid")); !errors.Is(err, ErrInvalidDominio) {
		t.Errorf("invalid dominio err = %v, want ErrInvalidDominio", err)
	}
}

func TestDiscoverAndLatestSnapshot(t *testing.T) {
	ctx := context.Background()
	indexHTML := []byte(`<!doctype html>
<html><body>
<a href="../">Parent Directory</a>
<a href="2025-03/">2025-03/</a>
<a href="/dados/cnpj/dados_abertos_cnpj/2024-11/">2024-11/</a>
<a href="https://arquivos.receitafederal.gov.br/dados/cnpj/dados_abertos_cnpj/2024-12/?C=M;O=A">2024-12/</a>
<a href="2025-03/">2025-03 duplicate</a>
<a href="2025-03-01/">daily-not-monthly</a>
<a href="leiame.txt">leiame.txt</a>
</body></html>`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/": {
			Body:        indexHTML,
			ContentType: "text/html; charset=utf-8",
		},
		"/empty/": {
			Body:        []byte(`<html><body><a href="../">Parent</a></body></html>`),
			ContentType: "text/html; charset=utf-8",
		},
	})

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
		coleta.WithBaseDelay(time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}

	client := NewClient(hc, WithBaseURL(srv.URL))
	got, err := client.DiscoverSnapshots(ctx)
	if err != nil {
		t.Fatalf("DiscoverSnapshots: %v", err)
	}
	want := []string{"2024-11", "2024-12", "2025-03"}
	if !slices.Equal(got, want) {
		t.Fatalf("DiscoverSnapshots = %v, want %v", got, want)
	}

	latest, err := client.LatestSnapshot(ctx)
	if err != nil {
		t.Fatalf("LatestSnapshot: %v", err)
	}
	if latest != "2025-03" {
		t.Fatalf("LatestSnapshot = %q, want %q", latest, "2025-03")
	}

	emptyClient := NewClient(hc, WithBaseURL(srv.URL+"/empty"))
	if _, err := emptyClient.DiscoverSnapshots(ctx); !errors.Is(err, ErrNoSnapshots) {
		t.Fatalf("empty DiscoverSnapshots err = %v, want ErrNoSnapshots", err)
	}

	notFoundClient := NewClient(hc, WithBaseURL(srv.URL+"/missing"))
	if _, err := notFoundClient.DiscoverSnapshots(ctx); !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("missing DiscoverSnapshots err = %v, want ErrPackageUnavailable", err)
	}

	if _, err := NewClient(nil).DiscoverSnapshots(ctx); !errors.Is(err, ErrNilClient) {
		t.Fatalf("nil client err = %v, want ErrNilClient", err)
	}

	_ = http.StatusOK
}
