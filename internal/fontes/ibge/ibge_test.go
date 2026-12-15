package ibge_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/ibge"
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
	c := ibge.NewClient(nil)
	if _, err := c.Regioes(ctx); err == nil {
		t.Fatal("expected error for nil *coleta.Client")
	}
	if _, err := c.SIDRA(ctx, ibge.SIDRAQuery{Agregado: "4714", Variavel: "9324", Periodos: "2022", Nivel: "N6"}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on SIDRA")
	}
	if _, err := c.Malha(ctx, ibge.MalhaQuery{Scope: ibge.MalhaMunicipio, Codigo: "3550308"}); err == nil {
		t.Fatal("expected error for nil *coleta.Client on Malha")
	}
}

func TestLocalidades(t *testing.T) {
	ctx := context.Background()

	regioesJSON := []byte(`[
		{"id": 3, "sigla": "SE", "nome": "Sudeste"},
		{"id": 4, "sigla": "S", "nome": "Sul"}
	]`)
	ufsJSON := []byte(`[
		{"id": 35, "sigla": "SP", "nome": "São Paulo", "regiao": {"id": 3, "sigla": "SE", "nome": "Sudeste"}},
		{"id": 43, "sigla": "RS", "nome": "Rio Grande do Sul", "regiao": {"id": 4, "sigla": "S", "nome": "Sul"}}
	]`)
	municipiosJSON := []byte(`[
		{
			"id": 3550308,
			"nome": "São Paulo",
			"microrregiao": {
				"id": 35061,
				"nome": "São Paulo",
				"mesorregiao": {
					"id": 3515,
					"nome": "Metropolitana de São Paulo",
					"UF": {"id": 35, "sigla": "SP", "nome": "São Paulo", "regiao": {"id": 3, "sigla": "SE", "nome": "Sudeste"}}
				}
			},
			"regiao-imediata": {
				"id": 350001,
				"nome": "São Paulo",
				"regiao-intermediaria": {
					"id": 3501,
					"nome": "São Paulo",
					"UF": {"id": 35, "sigla": "SP", "nome": "São Paulo", "regiao": {"id": 3, "sigla": "SE", "nome": "Sudeste"}}
				}
			}
		},
		{
			"id": 4314902,
			"nome": "Porto Alegre",
			"regiao-imediata": {
				"id": 430001,
				"nome": "Porto Alegre",
				"regiao-intermediaria": {
					"id": 4301,
					"nome": "Porto Alegre",
					"UF": {"id": 43, "sigla": "RS", "nome": "Rio Grande do Sul", "regiao": {"id": 4, "sigla": "S", "nome": "Sul"}}
				}
			}
		}
	]`)
	municipiosSPJSON := []byte(`[
		{
			"id": 3550308,
			"nome": "São Paulo",
			"regiao-imediata": {
				"id": 350001,
				"nome": "São Paulo",
				"regiao-intermediaria": {
					"id": 3501,
					"nome": "São Paulo",
					"UF": {"id": 35, "sigla": "SP", "nome": "São Paulo", "regiao": {"id": 3, "sigla": "SE", "nome": "Sudeste"}}
				}
			}
		}
	]`)
	distritosJSON := []byte(`[
		{
			"id": 355030805,
			"nome": "São Paulo",
			"municipio": {"id": 3550308, "nome": "São Paulo"}
		}
	]`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/regioes":               {Body: regioesJSON, ContentType: "application/json"},
		"/estados":               {Body: ufsJSON, ContentType: "application/json"},
		"/municipios":            {Body: municipiosJSON, ContentType: "application/json"},
		"/estados/SP/municipios": {Body: municipiosSPJSON, ContentType: "application/json"},
		"/distritos":             {Body: distritosJSON, ContentType: "application/json"},
	})

	client := ibge.NewClient(newTestColetaClient(t), ibge.WithLocalidadesBaseURL(srv.URL+"/"))

	t.Run("Regioes", func(t *testing.T) {
		res, err := client.Regioes(ctx)
		if err != nil {
			t.Fatalf("Regioes: %v", err)
		}
		if len(res.Regioes) != 2 || res.Regioes[0].Sigla != "SE" {
			t.Fatalf("unexpected Regioes: %+v", res.Regioes)
		}
		if res.SourceURL != srv.URL+"/regioes" || res.Manifest.SHA256 == "" || res.Manifest.HTTPStatus != 200 {
			t.Errorf("missing provenance: source=%q manifest=%+v", res.SourceURL, res.Manifest)
		}
	})

	t.Run("UFs", func(t *testing.T) {
		res, err := client.UFs(ctx)
		if err != nil {
			t.Fatalf("UFs: %v", err)
		}
		if len(res.UFs) != 2 || res.UFs[1].Sigla != "RS" {
			t.Fatalf("unexpected UFs: %+v", res.UFs)
		}
		if res.SourceURL != srv.URL+"/estados" || res.Manifest.SHA256 == "" {
			t.Errorf("missing provenance: source=%q manifest=%+v", res.SourceURL, res.Manifest)
		}
	})

	t.Run("Municipios", func(t *testing.T) {
		res, err := client.Municipios(ctx)
		if err != nil {
			t.Fatalf("Municipios: %v", err)
		}
		if len(res.Municipios) != 2 {
			t.Fatalf("len(Municipios) = %d, want 2", len(res.Municipios))
		}
		sp := res.Municipios[0]
		if sp.Codigo7() != "3550308" {
			t.Errorf("Codigo7() = %q, want 3550308", sp.Codigo7())
		}
		c6, err := sp.Codigo6()
		if err != nil || c6 != "355030" {
			t.Errorf("Codigo6() = (%q, %v), want (355030, nil)", c6, err)
		}
		uf, ok := res.Municipios[1].UF()
		if !ok || uf.Sigla != "RS" {
			t.Errorf("Porto Alegre UF() = (%+v, %v), want RS", uf, ok)
		}
		if res.SourceURL != srv.URL+"/municipios" || res.Manifest.SHA256 == "" {
			t.Errorf("missing provenance")
		}
	})

	t.Run("MunicipiosPorUF", func(t *testing.T) {
		res, err := client.MunicipiosPorUF(ctx, " sp ")
		if err != nil {
			t.Fatalf("MunicipiosPorUF: %v", err)
		}
		if len(res.Municipios) != 1 || res.Municipios[0].ID != 3550308 {
			t.Fatalf("unexpected MunicipiosPorUF: %+v", res.Municipios)
		}
		if res.SourceURL != srv.URL+"/estados/SP/municipios" {
			t.Errorf("SourceURL = %q", res.SourceURL)
		}
	})

	t.Run("MunicipiosPorUF rejects invalid UF", func(t *testing.T) {
		for _, bad := range []string{"", " ", "../RS", "SP/RJ"} {
			if _, err := client.MunicipiosPorUF(ctx, bad); err == nil {
				t.Errorf("expected error for UF %q", bad)
			}
		}
	})

	t.Run("Distritos", func(t *testing.T) {
		res, err := client.Distritos(ctx)
		if err != nil {
			t.Fatalf("Distritos: %v", err)
		}
		if len(res.Distritos) != 1 || res.Distritos[0].Municipio.ID != 3550308 {
			t.Fatalf("unexpected Distritos: %+v", res.Distritos)
		}
		if res.SourceURL != srv.URL+"/distritos" || res.Manifest.SHA256 == "" {
			t.Errorf("missing provenance")
		}
	})
}

func TestLocalidadesValidationErrors(t *testing.T) {
	ctx := context.Background()
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/regioes": {Body: []byte(`[]`), ContentType: "application/json"},
		"/estados": {Body: []byte(`[{"id":35,"sigla":"SP","nome":"São Paulo"},{"id":35,"sigla":"SP","nome":"Duplicado"}]`), ContentType: "application/json"},
	})
	client := ibge.NewClient(newTestColetaClient(t), ibge.WithLocalidadesBaseURL(srv.URL))

	if _, err := client.Regioes(ctx); err == nil {
		t.Fatal("expected error for empty regioes")
	}
	if _, err := client.UFs(ctx); err == nil {
		t.Fatal("expected error for duplicate UF id")
	}
}

func TestIBGE7To6(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "3550308", want: "355030"},
		{in: " 4314902 ", want: "431490"},
		{in: "1100015", want: "110001"},
		{in: "", wantErr: true},
		{in: "355030", wantErr: true},
		{in: "35503080", wantErr: true},
		{in: "355030A", wantErr: true},
	}

	for _, tc := range cases {
		got, err := ibge.IBGE7To6(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("IBGE7To6(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("IBGE7To6(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("IBGE7To6(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSIDRA(t *testing.T) {
	ctx := context.Background()

	sidraPayload := []byte(`[
		{
			"id": "9324",
			"variavel": "População residente",
			"unidade": "Pessoas",
			"resultados": [
				{
					"classificacoes": [
						{
							"id": "2",
							"nome": "Sexo",
							"categoria": {"6794": "Total"}
						}
					],
					"series": [
						{
							"localidade": {
								"id": "3550308",
								"nivel": {"id": "N6", "nome": "Município"},
								"nome": "São Paulo - SP"
							},
							"serie": {
								"2022": "11451999",
								"2010": "11253503"
							}
						},
						{
							"localidade": {
								"id": "4314902",
								"nivel": {"id": "N6", "nome": "Município"},
								"nome": "Porto Alegre - RS"
							},
							"serie": {
								"2022": "1332845",
								"2010": "-"
							}
						}
					]
				}
			]
		}
	]`)

	var capturedPath string
	var capturedQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(sidraPayload)
	}))
	t.Cleanup(srv.Close)

	client := ibge.NewClient(newTestColetaClient(t), ibge.WithSIDRABaseURL(srv.URL))

	t.Run("preserves metadata and provenance with values", func(t *testing.T) {
		res, err := client.SIDRA(ctx, ibge.SIDRAQuery{
			Agregado:      "4714",
			Variavel:      "9324",
			Periodos:      "2010|2022",
			Nivel:         "n6",
			Localidades:   "3550308,4314902",
			Classificacao: "2[6794]",
		})
		if err != nil {
			t.Fatalf("SIDRA: %v", err)
		}

		if capturedPath != "/4714/periodos/2010|2022/variaveis/9324" {
			t.Errorf("path = %q", capturedPath)
		}
		if !strings.Contains(capturedQuery, "localidades=N6%5B3550308%2C4314902%5D") {
			t.Errorf("query missing localidades: %q", capturedQuery)
		}
		if !strings.Contains(capturedQuery, "classificacao=2%5B6794%5D") {
			t.Errorf("query missing classificacao: %q", capturedQuery)
		}

		if res.Agregado != "4714" || res.Variavel != "9324" || res.Periodos != "2010|2022" || res.Nivel != "N6" {
			t.Errorf("result query metadata mismatch: %+v", res)
		}
		if res.Manifest.SHA256 == "" || res.Manifest.HTTPStatus != 200 || res.SourceURL == "" {
			t.Errorf("missing provenance: source=%q manifest=%+v", res.SourceURL, res.Manifest)
		}

		if len(res.Valores) != 4 {
			t.Fatalf("len(Valores) = %d, want 4", len(res.Valores))
		}
		first := res.Valores[0]
		if first.Agregado != "4714" || first.VariavelID != "9324" || first.Variavel != "População residente" ||
			first.Periodo != "2010" || first.NivelID != "N6" || first.LocalidadeID != "3550308" || first.Valor != "11253503" {
			t.Errorf("unexpected first SIDRAValor: %+v", first)
		}
		if len(first.Classificacoes) != 1 || first.Classificacoes[0].Categoria["6794"] != "Total" {
			t.Errorf("missing classificacao metadata: %+v", first.Classificacoes)
		}
		// Ensure sentinel "-" is preserved verbatim.
		if res.Valores[2].LocalidadeID != "4314902" || res.Valores[2].Periodo != "2010" || res.Valores[2].Valor != "-" {
			t.Errorf("unexpected sentinel row: %+v", res.Valores[2])
		}
	})

	t.Run("accepts NX[...] syntax and defaults localidades to all", func(t *testing.T) {
		if _, err := client.SIDRA(ctx, ibge.SIDRAQuery{
			Agregado:    "4714",
			Variavel:    "9324",
			Periodos:    "2022",
			Localidades: "N3[35]",
		}); err != nil {
			t.Fatalf("SIDRA NX[...] syntax: %v", err)
		}
		if !strings.Contains(capturedQuery, "localidades=N3%5B35%5D") {
			t.Errorf("query = %q", capturedQuery)
		}

		res, err := client.SIDRA(ctx, ibge.SIDRAQuery{
			Agregado: "4714",
			Variavel: "9324",
			Periodos: "2022",
			Nivel:    "N1",
		})
		if err != nil {
			t.Fatalf("SIDRA default all: %v", err)
		}
		if res.Localidades != "N1[all]" {
			t.Errorf("Localidades = %q, want N1[all]", res.Localidades)
		}
	})

	t.Run("rejects invalid query", func(t *testing.T) {
		invalid := []ibge.SIDRAQuery{
			{Variavel: "9324", Periodos: "2022", Nivel: "N6"},
			{Agregado: "4714", Periodos: "2022", Nivel: "N6"},
			{Agregado: "4714", Variavel: "9324", Nivel: "N6"},
			{Agregado: "4714", Variavel: "9324", Periodos: "2022"},
			{Agregado: "../1", Variavel: "9324", Periodos: "2022", Nivel: "N6"},
		}
		for _, q := range invalid {
			if _, err := client.SIDRA(ctx, q); err == nil {
				t.Errorf("expected error for invalid SIDRA query %+v", q)
			}
		}
	})

	t.Run("rejects empty SIDRA variable array", func(t *testing.T) {
		emptySrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/4714/periodos/2022/variaveis/9324": {Body: []byte(`[]`), ContentType: "application/json"},
		})
		c := ibge.NewClient(newTestColetaClient(t), ibge.WithSIDRABaseURL(emptySrv.URL))
		if _, err := c.SIDRA(ctx, ibge.SIDRAQuery{
			Agregado: "4714", Variavel: "9324", Periodos: "2022", Nivel: "N6",
		}); err == nil {
			t.Fatal("expected error on empty SIDRA variable array")
		}
	})
}

func TestMalha(t *testing.T) {
	ctx := context.Background()

	geoJSON := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"codarea":"3550308"}}]}`)
	topoJSON := []byte(`{"type":"Topology","objects":{"foo":{"type":"GeometryCollection","geometries":[]}}}`)
	svgData := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><path d="M0 0h10v10z"/></svg>`)

	var lastAccept string
	var lastQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAccept = r.Header.Get("Accept")
		lastQuery = r.URL.RawQuery
		switch r.URL.Path {
		case "/municipios/3550308":
			switch r.URL.Query().Get("formato") {
			case string(ibge.MalhaGeoJSON):
				w.Header().Set("Content-Type", string(ibge.MalhaGeoJSON))
				_, _ = w.Write(geoJSON)
			case string(ibge.MalhaTopoJSON):
				w.Header().Set("Content-Type", string(ibge.MalhaTopoJSON))
				_, _ = w.Write(topoJSON)
			case string(ibge.MalhaSVG):
				w.Header().Set("Content-Type", string(ibge.MalhaSVG))
				_, _ = w.Write(svgData)
			}
		case "/estados/SP":
			w.Header().Set("Content-Type", string(ibge.MalhaGeoJSON))
			_, _ = w.Write(geoJSON)
		case "/municipios/9999999":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body>Not Found</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := ibge.NewClient(newTestColetaClient(t), ibge.WithMalhasBaseURL(srv.URL))

	t.Run("GeoJSON default format", func(t *testing.T) {
		res, err := client.Malha(ctx, ibge.MalhaQuery{
			Scope:  ibge.MalhaMunicipio,
			Codigo: "3550308",
		})
		if err != nil {
			t.Fatalf("Malha GeoJSON: %v", err)
		}
		if res.Formato != ibge.MalhaGeoJSON || lastAccept != string(ibge.MalhaGeoJSON) {
			t.Errorf("formato/accept mismatch: %q / %q", res.Formato, lastAccept)
		}
		if string(res.Data) != string(geoJSON) {
			t.Errorf("unexpected body: %s", res.Data)
		}
		if res.Manifest.SHA256 == "" || res.Manifest.HTTPStatus != 200 || res.SourceURL == "" {
			t.Errorf("missing provenance: %+v", res.Manifest)
		}
	})

	t.Run("TopoJSON with intrarregiao and qualidade", func(t *testing.T) {
		res, err := client.Malha(ctx, ibge.MalhaQuery{
			Scope:        ibge.MalhaMunicipio,
			Codigo:       "3550308",
			Formato:      ibge.MalhaTopoJSON,
			Intrarregiao: "distrito",
			Qualidade:    "intermediaria",
		})
		if err != nil {
			t.Fatalf("Malha TopoJSON: %v", err)
		}
		if res.Formato != ibge.MalhaTopoJSON || lastAccept != string(ibge.MalhaTopoJSON) {
			t.Errorf("formato/accept mismatch: %q / %q", res.Formato, lastAccept)
		}
		if !strings.Contains(lastQuery, "intrarregiao=distrito") || !strings.Contains(lastQuery, "qualidade=intermediaria") {
			t.Errorf("unexpected query: %q", lastQuery)
		}
	})

	t.Run("SVG format", func(t *testing.T) {
		res, err := client.Malha(ctx, ibge.MalhaQuery{
			Scope:   ibge.MalhaMunicipio,
			Codigo:  "3550308",
			Formato: ibge.MalhaSVG,
		})
		if err != nil {
			t.Fatalf("Malha SVG: %v", err)
		}
		if res.Formato != ibge.MalhaSVG || !strings.Contains(string(res.Data), "<svg") {
			t.Errorf("unexpected SVG response: %+v", res)
		}
	})

	t.Run("scope alias uf -> estados", func(t *testing.T) {
		res, err := client.Malha(ctx, ibge.MalhaQuery{
			Scope:  "uf",
			Codigo: "SP",
		})
		if err != nil {
			t.Fatalf("Malha uf alias: %v", err)
		}
		if res.Scope != ibge.MalhaUF {
			t.Errorf("Scope = %q, want %q", res.Scope, ibge.MalhaUF)
		}
	})

	t.Run("rejects HTML-with-200 and invalid queries", func(t *testing.T) {
		if _, err := client.Malha(ctx, ibge.MalhaQuery{Scope: ibge.MalhaMunicipio, Codigo: "9999999"}); err == nil {
			t.Fatal("expected error on HTML-with-200 payload")
		}
		if _, err := client.Malha(ctx, ibge.MalhaQuery{Scope: "invalido", Codigo: "3550308"}); err == nil {
			t.Fatal("expected error on invalid scope")
		}
		if _, err := client.Malha(ctx, ibge.MalhaQuery{Scope: ibge.MalhaMunicipio, Codigo: "3550308", Formato: "text/plain"}); err == nil {
			t.Fatal("expected error on invalid format")
		}
	})
}
