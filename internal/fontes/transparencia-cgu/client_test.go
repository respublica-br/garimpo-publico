package transparenciacgu_test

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
	transparenciacgu "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-cgu"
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

func TestNewPanicsOnNilColeta(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when httpClient is nil")
		}
	}()
	transparenciacgu.New(nil)
}

func TestMissingAPIKeyReturnsErrWithoutNetworkCall(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithAPIBaseURL(srv.URL),
	)

	_, err := client.CEIS(context.Background(), transparenciacgu.SancoesParams{})
	if !errors.Is(err, transparenciacgu.ErrMissingAPIKey) {
		t.Fatalf("got err=%v, want ErrMissingAPIKey", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls when API key is missing, got %d", hits.Load())
	}
}

func TestHeadersSentOnAPIAndDownloads(t *testing.T) {
	var gotAPIUserAgent, gotAPIKey string
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIUserAgent = r.Header.Get("User-Agent")
		gotAPIKey = r.Header.Get(transparenciacgu.APIKeyHeader)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer apiSrv.Close()

	var gotDLUserAgent, gotDLKey string
	dlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotDLUserAgent = r.Header.Get("User-Agent")
		gotDLKey = r.Header.Get(transparenciacgu.APIKeyHeader)
		_, _ = w.Write(buildZIP(t, "20250115_CEIS.csv", []byte("CPF OU CNPJ DO SANCIONADO;NOME DO SANCIONADO\n12345678000190;EMPRESA X\n")))
	}))
	defer dlSrv.Close()

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithAPIKey("secret-cgu-key"),
		transparenciacgu.WithAPIBaseURL(apiSrv.URL),
		transparenciacgu.WithDownloadsBaseURL(dlSrv.URL),
		transparenciacgu.WithUserAgent("garimpo-publico/1.0 (+contato@respublica.org.br)"),
	)

	if _, err := client.CEIS(context.Background(), transparenciacgu.SancoesParams{}); err != nil {
		t.Fatalf("CEIS: %v", err)
	}
	if gotAPIUserAgent != "garimpo-publico/1.0 (+contato@respublica.org.br)" {
		t.Fatalf("API User-Agent=%q", gotAPIUserAgent)
	}
	if gotAPIKey != "secret-cgu-key" {
		t.Fatalf("API key header=%q", gotAPIKey)
	}

	if _, err := client.StreamCEIS(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.CEISRecord) error {
		return nil
	}); err != nil {
		t.Fatalf("StreamCEIS: %v", err)
	}
	if gotDLUserAgent != "garimpo-publico/1.0 (+contato@respublica.org.br)" {
		t.Fatalf("Download User-Agent=%q", gotDLUserAgent)
	}
	if gotDLKey != "" {
		t.Fatalf("expected no API key header on bulk download, got %q", gotDLKey)
	}
}

func TestHTTPErrorStatusesAndHTML200(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		checkPred func(error) bool
		wantHTML  bool
	}{
		{
			name:      "401 unauthorized",
			status:    http.StatusUnauthorized,
			body:      `{"error":"invalid key"}`,
			checkPred: transparenciacgu.IsUnauthorized,
		},
		{
			name:      "403 forbidden waf",
			status:    http.StatusForbidden,
			body:      `<html><body>Blocked</body></html>`,
			checkPred: transparenciacgu.IsForbidden,
		},
		{
			name:      "429 rate limited",
			status:    http.StatusTooManyRequests,
			body:      `rate limit exceeded`,
			checkPred: transparenciacgu.IsRateLimited,
		},
		{
			name:      "404 not found",
			status:    http.StatusNotFound,
			body:      `not found`,
			checkPred: transparenciacgu.IsNotFound,
		},
		{
			name:     "200 html waf block",
			status:   http.StatusOK,
			body:     `<!doctype html><html><body>WAF challenge</body></html>`,
			wantHTML: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
				"/ceis": {
					Status: tc.status,
					Body:   []byte(tc.body),
				},
			})

			client := transparenciacgu.NewClient(
				newTestColetaClient(t),
				transparenciacgu.WithAPIKey("test-key"),
				transparenciacgu.WithAPIBaseURL(srv.URL),
				transparenciacgu.WithClock(func() time.Time {
					return time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
				}),
			)

			_, err := client.CEIS(context.Background(), transparenciacgu.SancoesParams{})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if tc.wantHTML {
				if !errors.Is(err, coleta.ErrUnexpectedHTML) {
					t.Fatalf("got err=%v, want coleta.ErrUnexpectedHTML", err)
				}
				return
			}

			var httpErr *coleta.HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("got err=%T (%v), want *coleta.HTTPError", err, err)
			}
			if httpErr.StatusCode != tc.status {
				t.Fatalf("StatusCode=%d, want %d", httpErr.StatusCode, tc.status)
			}
			if !tc.checkPred(err) {
				t.Fatalf("predicate returned false for err=%v", err)
			}
		})
	}
}
