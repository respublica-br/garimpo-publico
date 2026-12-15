package pncp_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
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

func TestNewClientPanicsOnNilColeta(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when httpClient is nil")
		}
	}()
	pncp.NewClient(nil)
}

func TestCompraRefAndParseNumeroControlePNCP(t *testing.T) {
	ref, err := (pncp.CompraRef{
		CNPJ:       "00.394.494/0001-36",
		Ano:        2025,
		Sequencial: 42,
	}).Validate()
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if ref.CNPJ != "00394494000136" || ref.String() != "00394494000136/2025/42" {
		t.Fatalf("unexpected validated ref: %+v (%s)", ref, ref.String())
	}

	parsed, err := pncp.ParseNumeroControlePNCP("00394494000136-1-000042/2025")
	if err != nil {
		t.Fatalf("ParseNumeroControlePNCP: %v", err)
	}
	if parsed != ref {
		t.Fatalf("parsed %+v, want %+v", parsed, ref)
	}

	for _, bad := range []string{"", "00394494000136", "123-1-1/2025", "00394494000136-1-0/2025", "00394494000136-1-1/abc"} {
		if _, err := pncp.ParseNumeroControlePNCP(bad); !errors.Is(err, pncp.ErrInvalidKey) {
			t.Fatalf("ParseNumeroControlePNCP(%q) err=%v, want ErrInvalidKey", bad, err)
		}
	}
}

func TestContratacaoRef(t *testing.T) {
	c := pncp.Contratacao{
		NumeroControlePNCP: "00394494000136-1-000015/2025",
	}
	ref, err := c.Ref()
	if err != nil {
		t.Fatalf("Ref fallback: %v", err)
	}
	if ref.CNPJ != "00394494000136" || ref.Ano != 2025 || ref.Sequencial != 15 {
		t.Fatalf("unexpected ref: %+v", ref)
	}
}

func TestRejectsHTMLWith200(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/1": {
			Body:        []byte(`<!doctype html><html><body>WAF block</body></html>`),
			ContentType: "text/html",
		},
	})

	client := pncp.NewClient(
		newTestColetaClient(t),
		pncp.WithConsultaBaseURL(srv.URL),
		pncp.WithItemRetryDelay(0),
	)
	_, err := client.Contratacao(context.Background(), pncp.CompraRef{
		CNPJ:       "00394494000136",
		Ano:        2025,
		Sequencial: 1,
	}, 0)
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("got err=%v, want ErrUnexpectedHTML", err)
	}
}

func TestClientOptionsSmoke(t *testing.T) {
	c := pncp.NewClient(
		newTestColetaClient(t),
		pncp.WithConsultaBaseURL("https://example.test/consulta/"),
		pncp.WithPNCPBaseURL("https://example.test/pncp/"),
		pncp.WithConsultaPageSize(25),
		pncp.WithItemPageSize(250),
		pncp.WithItemRetryAttempts(3),
		pncp.WithItemRetryDelay(10*time.Millisecond),
	)
	if c == nil {
		t.Fatal("expected non-nil client")
	}
}
