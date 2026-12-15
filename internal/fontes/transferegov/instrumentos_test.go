package transferegov_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
)

func TestInstrumentosPaginationAndCentavos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/discricionarias/instrumentos" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("cnpj_proponente") != "00394494000136" || q.Get("uf") != "RS" || q.Get("tamanho_da_pagina") != "2" {
			t.Fatalf("unexpected query params: %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 3,
				"totalPaginas": 2,
				"paginasRestantes": 1,
				"data": [
					{
						"id_instrumento": "101",
						"nr_convenio": "900001/2025",
						"nr_proposta": "001234/2025",
						"modalidade": "Convênio",
						"situacao": "Em Execução",
						"objeto": "Pavimentação urbana",
						"cnpj_proponente": "00.394.494/0001-36",
						"nm_proponente": "Município Exemplo",
						"codigo_ibge": "4314902",
						"uf": "rs",
						"ano": 2025,
						"vl_global_conv": "150.000,50",
						"vl_repasse_conv": 140000.00,
						"vl_contrapartida_conv": "10000.50",
						"vl_empenhado_conv": 140000.00,
						"vl_desembolsado_conv": "70.000,00"
					},
					{
						"id_instrumento": "102",
						"nr_convenio": "900002/2025",
						"modalidade": "Contrato de Repasse",
						"cnpj_proponente": "00394494000136",
						"ano": "2025",
						"vl_global_conv": 50000
					}
				]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 3,
				"totalPaginas": 2,
				"paginasRestantes": 0,
				"data": [
					{
						"id_instrumento": "103",
						"nr_convenio": "900003/2025",
						"cnpj_proponente": "00394494000136",
						"ano": 2025,
						"vl_global_conv": "1.234,56"
					}
				]
			}`))
		default:
			t.Fatalf("unexpected page %q", q.Get("pagina"))
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	res, err := client.Instrumentos(context.Background(), transferegov.InstrumentosParams{
		CNPJ:          "00.394.494/0001-36",
		UF:            "rs",
		TamanhoPagina: 2,
	})
	if err != nil {
		t.Fatalf("Instrumentos: %v", err)
	}
	if len(res.Instrumentos) != 3 {
		t.Fatalf("got %d instrumentos, want 3", len(res.Instrumentos))
	}
	if !res.Complete || res.Partial || res.Retrieved != 3 || res.PagesFetched != 2 {
		t.Fatalf("unexpected coverage: %+v", res.Coverage)
	}
	if res.Expected == nil || *res.Expected != 3 {
		t.Fatalf("expected Expected=3, got %v", res.Expected)
	}
	assertManifestsValid(t, res.Manifests, 2)

	first := res.Instrumentos[0]
	if first.CNPJConvenente != "00394494000136" || first.UF != "RS" {
		t.Fatalf("unexpected normalized fields: %+v", first)
	}
	if first.ValorGlobal.Cents != 15000050 || first.ValorRepasse.Cents != 14000000 || first.ValorContrapartida.Cents != 1000050 || first.ValorDesembolsado.Cents != 7000000 {
		t.Fatalf("unexpected centavos: global=%+v repasse=%+v contra=%+v desemb=%+v",
			first.ValorGlobal, first.ValorRepasse, first.ValorContrapartida, first.ValorDesembolsado)
	}
	if first.SourceRecord != "discricionarias:instrumento:900001/2025" || first.SourceURL == "" {
		t.Fatalf("missing provenance: %+v", first)
	}
}

func TestInstrumentosMaxPagesAndPartialCoverageError(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/discricionarias/instrumentos": {
			ContentType: "application/json",
			Body: []byte(`{
				"totalRegistros": 5,
				"totalPaginas": 3,
				"paginasRestantes": 2,
				"data": [
					{"id_instrumento": "1", "nr_convenio": "1/2025"},
					{"id_instrumento": "2", "nr_convenio": "2/2025"}
				]
			}`),
		},
	})

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))

	// Non-strict MaxPages returns partial result with explicit Partial=true.
	res, err := client.Instrumentos(context.Background(), transferegov.InstrumentosParams{
		UF:            "MG",
		TamanhoPagina: 2,
		MaxPages:      1,
	})
	if err != nil {
		t.Fatalf("non-strict MaxPages returned err=%v", err)
	}
	if res.Complete || !res.Partial || res.PartialReason != "max_pages_limit_reached" || len(res.Instrumentos) != 2 {
		t.Fatalf("unexpected partial coverage: %+v", res.Coverage)
	}

	// StrictCoverage returns ErrPartialCoverage.
	_, err = client.Instrumentos(context.Background(), transferegov.InstrumentosParams{
		UF:             "MG",
		TamanhoPagina:  2,
		MaxPages:       1,
		StrictCoverage: true,
	})
	if !errors.Is(err, transferegov.ErrPartialCoverage) {
		t.Fatalf("strict MaxPages err=%v, want ErrPartialCoverage", err)
	}
}

func TestInstrumentosUnexpectedTruncationReturnsPartialCoverage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 5,
				"totalPaginas": 2,
				"paginasRestantes": 1,
				"data": [{"id_instrumento": "1", "nr_convenio": "1/2025"}]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{"totalRegistros": 5, "totalPaginas": 2, "paginasRestantes": 0, "data": []}`))
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	res, err := client.Instrumentos(context.Background(), transferegov.InstrumentosParams{UF: "BA"})
	if !errors.Is(err, transferegov.ErrPartialCoverage) {
		t.Fatalf("expected ErrPartialCoverage on truncated count, got err=%v", err)
	}
	if len(res.Instrumentos) != 1 || !res.Partial || res.Complete {
		t.Fatalf("expected partial result preserved, got %+v", res)
	}
}

func TestInstrumentoPorNumeroAndParceriasAndPropostas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/discricionarias/instrumentos":
			if r.URL.Query().Get("nr_convenio") != "912345" {
				t.Fatalf("unexpected nr_convenio: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"data":[{"id_instrumento":"99","nr_convenio":"912345","vl_global_conv":"500,00"}]}`))
		case "/parcerias/parcerias":
			_, _ = w.Write([]byte(`{"data":[{"id_parceria":"201","nr_parceria":"P-201","cnpj_parceiro":"11222333000181","valor_global":1200.50}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		case "/discricionarias/propostas":
			_, _ = w.Write([]byte(`{"data":[{"id_proposta":"301","nr_proposta":"000301/2025","vl_global_prop":"75000.00"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		case "/parcerias/propostas":
			_, _ = w.Write([]byte(`{"data":[{"id_proposta":"401","nr_proposta":"000401/2025","vl_repasse_prop":"30.000,00"}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	single, err := client.InstrumentoPorNumero(ctx, "912345", 0)
	if err != nil {
		t.Fatalf("InstrumentoPorNumero: %v", err)
	}
	if single.Instrumento == nil || single.Instrumento.ValorGlobal.Cents != 50000 || single.Manifest.SHA256 == "" {
		t.Fatalf("unexpected single instrumento: %+v", single)
	}

	parcerias, err := client.Parcerias(ctx, transferegov.InstrumentosParams{CNPJ: "11222333000181"})
	if err != nil || len(parcerias.Instrumentos) != 1 || parcerias.Instrumentos[0].Module != transferegov.ModuleParcerias {
		t.Fatalf("Parcerias got (%+v, %v)", parcerias, err)
	}

	props, err := client.Propostas(ctx, transferegov.PropostasParams{Ano: 2025})
	if err != nil || len(props.Propostas) != 1 || props.Propostas[0].ValorGlobal.Cents != 7500000 {
		t.Fatalf("Propostas got (%+v, %v)", props, err)
	}

	propsP, err := client.PropostasParcerias(ctx, transferegov.PropostasParams{Ano: 2025})
	if err != nil || len(propsP.Propostas) != 1 || propsP.Propostas[0].ValorRepasse.Cents != 3000000 {
		t.Fatalf("PropostasParcerias got (%+v, %v)", propsP, err)
	}
}
