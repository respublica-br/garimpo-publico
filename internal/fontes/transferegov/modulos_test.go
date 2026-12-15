package transferegov_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
)

func TestFundoAFundoAndTEDUse1000BulkPageSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("tamanho_da_pagina"); got != "1000" {
			t.Fatalf("path %s tamanho_da_pagina = %q, want 1000", r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/fundoafundo/planos-acao":
			_, _ = w.Write([]byte(`{"data":[{"id_plano_acao":"FAF-1","codigo_plano_acao":"FAF-2025-1","cnpj_beneficiario":"12345678000195","valor_total":"90.000,00"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		case "/ted/termos-execucao-descentralizada":
			_, _ = w.Write([]byte(`{"data":[{"id_ted":"TED-1","numero_ted":"000001/2025","ug_descentralizadora":"150001","ug_recebedora":"153001","ano":2025,"valor_firmado":"250.000,00","valor_descentralizado":125000.00}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	faf, err := client.PlanosAcaoFundoAFundo(ctx, transferegov.PlanosAcaoParams{Ano: 2025})
	if err != nil || len(faf.PlanosAcao) != 1 || faf.PlanosAcao[0].ValorTotal.Cents != 9000000 {
		t.Fatalf("PlanosAcaoFundoAFundo got (%+v, %v)", faf, err)
	}
	if faf.PlanosAcao[0].Module != transferegov.ModuleFundoAFundo {
		t.Fatalf("unexpected module: %q", faf.PlanosAcao[0].Module)
	}

	ted, err := client.TermosExecucaoDescentralizada(ctx, transferegov.TEDParams{Ano: 2025})
	if err != nil || len(ted.Termos) != 1 || ted.Termos[0].ValorFirmado.Cents != 25000000 || ted.Termos[0].ValorDescentralizado.Cents != 12500000 {
		t.Fatalf("TermosExecucaoDescentralizada got (%+v, %v)", ted, err)
	}
}

func TestQueryModuleValidatesFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/especiais/relatorios-gestao-especiais" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"RG-1","id_plano_acao":"PA-1","situacao":"Aprovado"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	// Unknown filter rejected locally.
	_, err := client.QueryModule(ctx, transferegov.ModuleRequest{
		Module:         transferegov.ModuleEspeciais,
		Endpoint:       "/relatorios-gestao-especiais",
		Filters:        map[string]string{"bad_key": "123"},
		AllowedFilters: []string{"id_plano_acao"},
	})
	if !errors.Is(err, transferegov.ErrUnknownFilter) {
		t.Fatalf("got err=%v, want ErrUnknownFilter", err)
	}

	// Known filter succeeds and preserves provenance.
	res, err := client.QueryModule(ctx, transferegov.ModuleRequest{
		Module:         transferegov.ModuleEspeciais,
		Endpoint:       "/relatorios-gestao-especiais",
		Filters:        map[string]string{"id_plano_acao": "PA-1"},
		AllowedFilters: []string{"id_plano_acao"},
	})
	if err != nil || len(res.Items) != 1 || !res.Complete {
		t.Fatalf("QueryModule got (%+v, %v)", res, err)
	}
	if res.Items[0].SourceRecord != "especiais:relatorios-gestao-especiais:RG-1" {
		t.Fatalf("unexpected SourceRecord: %q", res.Items[0].SourceRecord)
	}
}
