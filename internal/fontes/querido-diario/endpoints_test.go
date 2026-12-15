package queridodiario_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	queridodiario "github.com/respublica-br/garimpo-publico/internal/fontes/querido-diario"
)

func TestCitiesAndCity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cities":
			q := r.URL.Query()
			if q.Get("city_name") == "São Paulo" && slices.Equal(q["levels"], []string{"3"}) {
				_, _ = w.Write([]byte(`{
					"cities": [
						{
							"territory_id": "3550308",
							"territory_name": "São Paulo",
							"state_code": "SP",
							"publication_urls": ["https://diariooficial.prefeitura.sp.gov.br/"],
							"level": "3",
							"is_capital": true
						}
					]
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"cities": [
					{"territory_id": "3550308", "territory_name": "São Paulo", "state_code": "SP", "level": "3"},
					{"territory_id": "4314902", "territory_name": "Porto Alegre", "state_code": "RS", "level": 2}
				]
			}`))
		case "/cities/3550308":
			_, _ = w.Write([]byte(`{
				"city": {
					"territory_id": "3550308",
					"territory_name": "São Paulo",
					"state_code": "SP",
					"publication_urls": ["https://diariooficial.prefeitura.sp.gov.br/"],
					"level": "3",
					"is_capital": true
				}
			}`))
		case "/cities/4314902":
			_, _ = w.Write([]byte(`{
				"territory_id": "4314902",
				"territory_name": "Porto Alegre",
				"state_code": "RS",
				"level": 2,
				"is_capital": true
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL))
	ctx := context.Background()

	// Unfiltered Cities
	all, err := c.Cities(ctx)
	if err != nil {
		t.Fatalf("Cities: %v", err)
	}
	if len(all.Cities) != 2 {
		t.Fatalf("len(Cities) = %d, want 2", len(all.Cities))
	}
	if all.Cities[0].Level != "3" || all.Cities[1].Level != "2" {
		t.Errorf("levels = [%q, %q], want [3, 2]", all.Cities[0].Level, all.Cities[1].Level)
	}

	// Filtered Cities
	filtered, err := c.Cities(ctx, queridodiario.CitiesQuery{CityName: "São Paulo", Levels: []string{"3"}})
	if err != nil {
		t.Fatalf("Cities filtered: %v", err)
	}
	if len(filtered.Cities) != 1 || !filtered.Cities[0].IsCapital {
		t.Errorf("unexpected filtered cities: %+v", filtered.Cities)
	}

	// Wrapped City response
	sp, err := c.City(ctx, "3550308")
	if err != nil {
		t.Fatalf("City(3550308): %v", err)
	}
	if sp.City.TerritoryName != "São Paulo" || len(sp.City.PublicationURLs) != 1 {
		t.Errorf("unexpected City(3550308): %+v", sp.City)
	}

	// Flat City response
	poa, err := c.City(ctx, "4314902")
	if err != nil {
		t.Fatalf("City(4314902): %v", err)
	}
	if poa.City.TerritoryName != "Porto Alegre" || poa.City.Level != "2" {
		t.Errorf("unexpected City(4314902): %+v", poa.City)
	}

	// 404 City
	_, err = c.City(ctx, "9999999")
	if !coleta.IsNotFound(err) {
		t.Errorf("City(9999999) error = %v, want IsNotFound", err)
	}
}

func TestThemesAndThemedExcerpts(t *testing.T) {
	var arrayThemes bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/themes":
			if arrayThemes {
				_, _ = w.Write([]byte(`["Educação","Meio Ambiente"]`))
				return
			}
			_, _ = w.Write([]byte(`{"themes":["Educação","Tecnologias na Educação","Diários dos Municípios"]}`))
		case "/themed_excerpts":
			q := r.URL.Query()
			if q.Get("themes") != "Educação" {
				t.Fatalf("expected themes=Educação, got %q", q.Get("themes"))
			}
			switch q.Get("offset") {
			case "0":
				_, _ = w.Write([]byte(`{
					"total_excerpts": 3,
					"excerpts": [
						{
							"territory_id": "3550308",
							"territory_name": "São Paulo",
							"state_code": "SP",
							"date": "2024-05-10",
							"url": "https://cdn.example.org/sp.pdf",
							"txt_url": "https://cdn.example.org/sp.txt",
							"excerpt": "Aquisição de merenda escolar",
							"subthemes": ["Alimentação escolar"],
							"entities": ["SME"],
							"power": "executive"
						},
						{
							"territory_id": "3550308",
							"territory_name": "São Paulo",
							"state_code": "SP",
							"date": "2024-05-11",
							"url": "https://cdn.example.org/sp2.pdf",
							"excerpt": "Reforma de escola municipal",
							"subthemes": ["Infraestrutura escolar"]
						}
					]
				}`))
			case "2":
				_, _ = w.Write([]byte(`{
					"total_excerpts": 3,
					"excerpts": [
						{
							"territory_id": "3550308",
							"territory_name": "São Paulo",
							"state_code": "SP",
							"date": "2024-05-12",
							"url": "https://cdn.example.org/sp3.pdf",
							"excerpt": "Concurso para professores"
						}
					]
				}`))
			default:
				t.Fatalf("unexpected offset %q", q.Get("offset"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL))
	ctx := context.Background()

	// Wrapped themes
	themesRes, err := c.Themes(ctx)
	if err != nil {
		t.Fatalf("Themes: %v", err)
	}
	if !slices.Equal(themesRes.Themes, []string{"Educação", "Tecnologias na Educação", "Diários dos Municípios"}) {
		t.Errorf("Themes = %v", themesRes.Themes)
	}

	// Root JSON array themes (on fresh client without cache)
	arrayThemes = true
	c2 := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL))
	themesArr, err := c2.Themes(ctx)
	if err != nil {
		t.Fatalf("Themes array: %v", err)
	}
	if !slices.Equal(themesArr.Themes, []string{"Educação", "Meio Ambiente"}) {
		t.Errorf("Themes array = %v", themesArr.Themes)
	}

	// Paginated ThemedExcerpts
	exRes, err := c.ThemedExcerpts(ctx, queridodiario.ThemedExcerptsQuery{
		Theme:          "Educação",
		Subthemes:      []string{"Alimentação escolar"},
		Entities:       []string{"SME"},
		TerritoryIDs:   []string{"3550308"},
		PublishedSince: "2024-05-01",
		PublishedUntil: "2024-05-31",
		Size:           2,
	})
	if err != nil {
		t.Fatalf("ThemedExcerpts: %v", err)
	}
	if exRes.TotalExcerpts != 3 || len(exRes.Excerpts) != 3 {
		t.Fatalf("got total=%d len=%d, want 3/3", exRes.TotalExcerpts, len(exRes.Excerpts))
	}
	if len(exRes.Manifests) != 2 {
		t.Errorf("len(Manifests) = %d, want 2", len(exRes.Manifests))
	}

	// IterThemedExcerpts
	var iterated int
	for _, iterErr := range c.IterThemedExcerpts(ctx, queridodiario.ThemedExcerptsQuery{Theme: "Educação", Size: 2}) {
		if iterErr != nil {
			t.Fatalf("IterThemedExcerpts: %v", iterErr)
		}
		iterated++
	}
	if iterated != 3 {
		t.Errorf("iterated = %d, want 3", iterated)
	}
}

func TestCompaniesAvailableAndUnavailable(t *testing.T) {
	srvAvailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/companies/entities":
			q := r.URL.Query()
			if q.Get("cnpj") != "12345678000195" {
				t.Fatalf("expected sanitized cnpj, got %q", q.Get("cnpj"))
			}
			_, _ = w.Write([]byte(`{
				"total_entities": 1,
				"entities": [
					{
						"cnpj": "12345678000195",
						"razao_social": "EMPRESA EXEMPLO LTDA",
						"territory_id": "3550308",
						"territory_name": "São Paulo",
						"state_code": "SP",
						"date": "2024-05-10",
						"excerpt": "Contrato com EMPRESA EXEMPLO LTDA"
					}
				]
			}`))
		case "/companies/12345678000195":
			_, _ = w.Write([]byte(`{
				"cnpj": "12345678000195",
				"razao_social": "EMPRESA EXEMPLO LTDA",
				"nome_fantasia": "EXEMPLO",
				"uf": "SP",
				"municipio": "SÃO PAULO",
				"capital_social": 100000.50,
				"qsa": [
					{"nome_socio": "FULANO DE TAL", "qualificacao_socio": "Sócio-Administrador"}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvAvailable.Close()

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srvAvailable.URL))
	ctx := context.Background()

	ents, err := c.CompanyEntities(ctx, queridodiario.CompanyEntitiesQuery{
		CNPJ:         "12.345.678/0001-95",
		Query:        "contrato",
		TerritoryIDs: []string{"3550308"},
	})
	if err != nil {
		t.Fatalf("CompanyEntities: %v", err)
	}
	if ents.TotalEntities != 1 || len(ents.Entities) != 1 || ents.Entities[0].RazaoSocial != "EMPRESA EXEMPLO LTDA" {
		t.Errorf("unexpected CompanyEntities: %+v", ents)
	}

	comp, err := c.Company(ctx, "12.345.678/0001-95")
	if err != nil {
		t.Fatalf("Company: %v", err)
	}
	if comp.Company.RazaoSocial != "EMPRESA EXEMPLO LTDA" || len(comp.Company.Partners) != 1 {
		t.Errorf("unexpected Company: %+v", comp.Company)
	}

	// Unavailable deployment (404 / 501)
	srvUnavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/companies/entities" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte(`{"detail":"Not implemented"}`))
	}))
	defer srvUnavailable.Close()

	cUnavail := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srvUnavailable.URL))

	_, err = cUnavail.CompanyEntities(ctx, queridodiario.CompanyEntitiesQuery{})
	if !errors.Is(err, queridodiario.ErrEndpointUnavailable) {
		t.Errorf("CompanyEntities 404 = %v, want ErrEndpointUnavailable", err)
	}
	if !coleta.IsNotFound(err) {
		t.Errorf("CompanyEntities 404 should also satisfy coleta.IsNotFound, got %v", err)
	}

	_, err = cUnavail.Company(ctx, "12345678000195")
	if !errors.Is(err, queridodiario.ErrEndpointUnavailable) {
		t.Errorf("Company 501 = %v, want ErrEndpointUnavailable", err)
	}
}
