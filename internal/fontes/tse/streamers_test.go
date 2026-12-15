package tse

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func fixtureRoutesFromTestdata(t *testing.T) map[string]coletatest.Fixture {
	t.Helper()
	return map[string]coletatest.Fixture{
		"/consulta_cand/consulta_cand_2022.zip": {
			File:        filepath.Join("testdata", "consulta_cand_2022.zip"),
			ETag:        `"cand-2022-v1"`,
			ContentType: "application/zip",
		},
		"/bem_candidato/bem_candidato_2022.zip": {
			File:        filepath.Join("testdata", "bem_candidato_2022.zip"),
			ETag:        `"bem-2022-v1"`,
			ContentType: "application/zip",
		},
		"/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_2022.zip": {
			File:        filepath.Join("testdata", "prestacao_de_contas_eleitorais_candidatos_2022.zip"),
			ETag:        `"contas-2022-v1"`,
			ContentType: "application/zip",
		},
		"/prestacao_contas/prestacao_final_2014.zip": {
			File:        filepath.Join("testdata", "prestacao_final_2014.zip"),
			ETag:        `"contas-2014-v1"`,
			ContentType: "application/zip",
		},
		"/votacao_candidato_munzona/votacao_candidato_munzona_2022.zip": {
			File:        filepath.Join("testdata", "votacao_candidato_munzona_2022.zip"),
			ETag:        `"res-2022-v1"`,
			ContentType: "application/zip",
		},
		"/perfil_eleitorado/perfil_eleitorado_2022.zip": {
			File:        filepath.Join("testdata", "perfil_eleitorado_2022.zip"),
			ETag:        `"ele-2022-v1"`,
			ContentType: "application/zip",
		},
		"/municipio_tse_ibge/municipio_tse_ibge.zip": {
			File:        filepath.Join("testdata", "municipio_tse_ibge.zip"),
			ETag:        `"mun-v1"`,
			ContentType: "application/zip",
		},
	}
}

func TestStreamersWithRangeServer(t *testing.T) {
	ctx := context.Background()
	srv := coletatest.NewFixtureServer(t, fixtureRoutesFromTestdata(t))
	hc := newTestColetaClient(t)
	client := NewClient(hc, WithCDNBaseURL(srv.URL))

	t.Run("StreamCandidatos", func(t *testing.T) {
		var cands []Candidato
		err := client.StreamCandidatos(ctx, 2022, func(c Candidato) error {
			cands = append(cands, c)
			return nil
		})
		if err != nil {
			t.Fatalf("StreamCandidatos: %v", err)
		}
		if len(cands) != 2 {
			t.Fatalf("got %d candidates, want 2 (AC should be ignored in favor of BRASIL)", len(cands))
		}
		if cands[0].CPF != "" {
			t.Errorf("expected masked CPF (-4) to be empty, got %q", cands[0].CPF)
		}
		if cands[0].Nome != "JOÃO DA SILVA" {
			t.Errorf("expected NUL-stripped Latin-1 name 'JOÃO DA SILVA', got %q", cands[0].Nome)
		}
		if !cands[0].Eleito || cands[0].Resultado != "Eleito por QP" {
			t.Errorf("unexpected result: %+v", cands[0])
		}
		if cands[1].Eleito || cands[1].Resultado != "Suplente" || cands[1].Turno != 0 {
			t.Errorf("unexpected second candidate: %+v", cands[1])
		}
	})

	t.Run("StreamBens", func(t *testing.T) {
		var bens []BemCandidato
		err := client.StreamBens(ctx, 2022, func(b BemCandidato) error {
			bens = append(bens, b)
			return nil
		})
		if err != nil {
			t.Fatalf("StreamBens: %v", err)
		}
		if len(bens) != 2 {
			t.Fatalf("got %d bens, want 2", len(bens))
		}
		if bens[0].ValorCents != 125000050 {
			t.Errorf("bens[0].ValorCents = %d, want 125000050", bens[0].ValorCents)
		}
		if bens[1].ValorCents != 0 || bens[1].Descricao != "" {
			t.Errorf("expected sentinel cleanup on bens[1], got %+v", bens[1])
		}
	})

	t.Run("StreamReceitas", func(t *testing.T) {
		var recs []Receita
		err := client.StreamReceitas(ctx, 2022, func(r Receita) error {
			recs = append(recs, r)
			return nil
		})
		if err != nil {
			t.Fatalf("StreamReceitas: %v", err)
		}
		if len(recs) != 5 {
			t.Fatalf("got %d receitas, want 5", len(recs))
		}
		wantClasses := []RevenueClass{
			RevenueFEFC,
			RevenueFundoPartidario,
			RevenuePessoaFisica,
			RevenueRecursosProprios,
			RevenueOutros,
		}
		for i, want := range wantClasses {
			if recs[i].Classificacao != want {
				t.Errorf("recs[%d].Classificacao = %q, want %q", i, recs[i].Classificacao, want)
			}
		}
		if recs[2].ValorCents != 123456 {
			t.Errorf("recs[2].ValorCents = %d, want 123456", recs[2].ValorCents)
		}
	})

	t.Run("StreamDespesas", func(t *testing.T) {
		var desps []Despesa
		err := client.StreamDespesas(ctx, 2022, func(d Despesa) error {
			desps = append(desps, d)
			return nil
		})
		if err != nil {
			t.Fatalf("StreamDespesas: %v", err)
		}
		if len(desps) != 1 {
			t.Fatalf("got %d despesas, want 1", len(desps))
		}
		if desps[0].FornecedorNome != "GRÁFICA AÇÃO LTDA" || desps[0].ValorCents != 456789 {
			t.Errorf("unexpected despesa: %+v", desps[0])
		}
	})

	t.Run("StreamReceitasAndDespesas2014AliasesAndStoreMethod", func(t *testing.T) {
		var recs []Receita
		if err := client.StreamReceitas(ctx, 2014, func(r Receita) error {
			recs = append(recs, r)
			return nil
		}); err != nil {
			t.Fatalf("StreamReceitas(2014): %v", err)
		}
		if len(recs) != 1 || recs[0].SQCandidato != "250000000123" || recs[0].ValorCents != 250000 {
			t.Errorf("unexpected 2014 receita: %+v", recs)
		}

		var desps []Despesa
		if err := client.StreamDespesas(ctx, 2014, func(d Despesa) error {
			desps = append(desps, d)
			return nil
		}); err != nil {
			t.Fatalf("StreamDespesas(2014): %v", err)
		}
		if len(desps) != 1 || desps[0].FornecedorNome != "INDÚSTRIA GRÁFICA" || desps[0].ValorCents != 100000 {
			t.Errorf("unexpected 2014 despesa: %+v", desps)
		}
	})

	t.Run("StreamResultados", func(t *testing.T) {
		var res []Resultado
		if err := client.StreamResultados(ctx, 2022, func(r Resultado) error {
			res = append(res, r)
			return nil
		}); err != nil {
			t.Fatalf("StreamResultados: %v", err)
		}
		if len(res) != 1 || res[0].Votos != 12345 || !res[0].Eleito {
			t.Errorf("unexpected resultado: %+v", res)
		}
	})

	t.Run("StreamEleitorado", func(t *testing.T) {
		var eles []Eleitorado
		if err := client.StreamEleitorado(ctx, 2022, func(e Eleitorado) error {
			eles = append(eles, e)
			return nil
		}); err != nil {
			t.Fatalf("StreamEleitorado: %v", err)
		}
		if len(eles) != 1 || eles[0].Quantidade != 1500 || eles[0].Municipio != "SÃO PAULO" {
			t.Errorf("unexpected eleitorado: %+v", eles)
		}
	})

	t.Run("StreamMunicipiosIBGE", func(t *testing.T) {
		var muns []MunicipioIBGE
		if err := client.StreamMunicipiosIBGE(ctx, func(m MunicipioIBGE) error {
			muns = append(muns, m)
			return nil
		}); err != nil {
			t.Fatalf("StreamMunicipiosIBGE: %v", err)
		}
		if len(muns) != 2 || muns[0].CodigoIBGE != "3550308" || muns[1].NomeIBGE != "Porto Alegre" {
			t.Errorf("unexpected municipios: %+v", muns)
		}
	})

	sources := hc.Sources()
	candManifest, ok := sources[client.CandidatesURL(2022)]
	if !ok {
		t.Fatalf("expected manifest recorded for %s", client.CandidatesURL(2022))
	}
	if candManifest.License != DataLicense || candManifest.SHA256 == "" {
		t.Errorf("unexpected manifest: %+v", candManifest)
	}
}

func TestFallbackWithoutRangeAnd404Unavailable(t *testing.T) {
	ctx := context.Background()
	candBytes, err := os.ReadFile(filepath.Join("testdata", "consulta_cand_2022.zip"))
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}

	// Server without Accept-Ranges support (forces Get + archive/zip.NewReader fallback).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/consulta_cand/consulta_cand_2022.zip" {
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(candBytes)
			}
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithCDNBaseURL(srv.URL))

	var count int
	if err := client.StreamCandidatos(ctx, 2022, func(c Candidato) error {
		count++
		return nil
	}); err != nil {
		t.Fatalf("fallback StreamCandidatos: %v", err)
	}
	if count != 2 {
		t.Fatalf("got %d candidates, want 2", count)
	}

	// 404 must return ErrPackageUnavailable (never zero).
	err = client.StreamCandidatos(ctx, 2026, func(c Candidato) error {
		t.Fatal("callback must not be called on 404")
		return nil
	})
	if !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("expected ErrPackageUnavailable on 404, got %v", err)
	}

	// Accounts 404 across all fallback URLs must return ErrPackageUnavailable.
	err = client.StreamReceitas(ctx, 2026, func(r Receita) error {
		return nil
	})
	if !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("expected ErrPackageUnavailable on accounts 404, got %v", err)
	}
}

func TestAccountsFallbackOnPrimary404(t *testing.T) {
	ctx := context.Background()
	// Serve 2022 accounts under the historical fallback name instead of primary.
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/prestacao_contas/prestacao_final_2022.zip": {
			File:        filepath.Join("testdata", "prestacao_de_contas_eleitorais_candidatos_2022.zip"),
			ContentType: "application/zip",
		},
	})
	hc := newTestColetaClient(t)
	client := NewClient(hc, WithCDNBaseURL(srv.URL))

	var count int
	if err := client.StreamReceitas(ctx, 2022, func(r Receita) error {
		count++
		return nil
	}); err != nil {
		t.Fatalf("StreamReceitas fallback: %v", err)
	}
	if count != 5 {
		t.Fatalf("got %d receitas, want 5", count)
	}
}

func TestParseZIP64Extra(t *testing.T) {
	extra := make([]byte, 28)
	binary.LittleEndian.PutUint16(extra[0:2], 0x0001)
	binary.LittleEndian.PutUint16(extra[2:4], 24)
	binary.LittleEndian.PutUint64(extra[4:12], 5_000_000_000)
	binary.LittleEndian.PutUint64(extra[12:20], 1_000_000_000)
	binary.LittleEndian.PutUint64(extra[20:28], 4_500_000_000)

	comp, uncomp, off := parseZIP64Extra(extra, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF)
	if comp != 1_000_000_000 || uncomp != 5_000_000_000 || off != 4_500_000_000 {
		t.Fatalf("unexpected ZIP64 extra values: comp=%d uncomp=%d off=%d", comp, uncomp, off)
	}
}
