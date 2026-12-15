package educacao

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func buildTestZIP(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestParseCensoEscolarCSVLegacyAndModern(t *testing.T) {
	csvData := strings.Join([]string{
		"NU_ANO_CENSO;CO_ENTIDADE;NO_ENTIDADE;CO_UF;SG_UF;CO_MUNICIPIO;NO_MUNICIPIO;TP_DEPENDENCIA;TP_LOCALIZACAO;TP_SITUACAO_FUNCIONAMENTO;QT_MAT_BAS;QT_MAT_INF;QT_MAT_INF_CRE;QT_MAT_INF_PRE;QT_MAT_FUND;QT_MAT_FUND_AI;QT_MAT_FUND_AF;QT_MAT_MED;QT_MAT_PROF;QT_MAT_EJA;QT_MAT_ESP;QT_DOC_BAS;QT_TUR_BAS",
		"2024;35000018;EMEF Paulo Freire;35;SP;3550308;São Paulo;3;1;1;520;0;0;0;520;300;220;0;0;0;12;28;18",
		"2024;35000026;EE Rui Barbosa;35;SP;3550308;São Paulo;2;1;2;0;0;0;0;0;0;0;0;0;0;0;0;0",
	}, "\n")

	var escolas []EscolaCenso
	err := ParseCensoEscolarCSV(strings.NewReader(csvData), ParseOptions{SourceURL: "local://test"}, func(e EscolaCenso) error {
		escolas = append(escolas, e)
		return nil
	})
	if err != nil {
		t.Fatalf("ParseCensoEscolarCSV: %v", err)
	}
	if len(escolas) != 2 {
		t.Fatalf("got %d escolas, want 2", len(escolas))
	}

	e := escolas[0]
	if e.CodigoINEP != "35000018" || e.CodigoIBGE != "3550308" || e.UF != "SP" {
		t.Fatalf("unexpected identifiers: %+v", e)
	}
	if e.Dependencia != "municipal" || e.Localizacao != "urbana" || e.SituacaoFuncionamento != "em_atividade" {
		t.Fatalf("unexpected classifications: dep=%q loc=%q sit=%q", e.Dependencia, e.Localizacao, e.SituacaoFuncionamento)
	}
	if e.Matriculas.Total != 520 || e.Matriculas.FundamentalAnosIniciais != 300 || e.Matriculas.Especial != 12 {
		t.Fatalf("unexpected enrollments: %+v", e.Matriculas)
	}
	if e.DocentesBasica != 28 || e.TurmasBasica != 18 {
		t.Fatalf("unexpected docentes/turmas: %d/%d", e.DocentesBasica, e.TurmasBasica)
	}
	if e.Proveniencia.Fonte != "INEP" || e.Proveniencia.Conjunto != "censo_escolar" {
		t.Fatalf("unexpected provenance: %+v", e.Proveniencia)
	}

	// Legacy column aliases.
	legacyLatin1 := toLatin1("ANO_CENSO;PK_COD_ENTIDADE;NO_ENTIDADE;SG_UF;FK_COD_MUNICIPIO;NO_MUNICIPIO;ID_DEPENDENCIA_ADM;ID_LOCALIZACAO;DESC_SITUACAO_FUNCIONAMENTO;QT_MAT_INF_CRE;QT_MAT_INF_PRE\n2019;33000111;Creche Municipal Beija-Flor;RJ;3304557;Rio de Janeiro;3;1;1;40;60\n")
	var legacy []EscolaCenso
	err = ParseCensoEscolarCSV(bytes.NewReader(legacyLatin1), ParseOptions{}, func(e EscolaCenso) error {
		legacy = append(legacy, e)
		return nil
	})
	if err != nil {
		t.Fatalf("ParseCensoEscolarCSV legacy: %v", err)
	}
	if len(legacy) != 1 {
		t.Fatalf("got %d legacy escolas, want 1", len(legacy))
	}
	if legacy[0].Ano != 2019 || legacy[0].CodigoINEP != "33000111" || legacy[0].CodigoIBGE != "3304557" {
		t.Fatalf("unexpected legacy escola: %+v", legacy[0])
	}
	if legacy[0].Matriculas.Infantil != 100 || legacy[0].Matriculas.Total != 100 {
		t.Fatalf("expected inferred infantil=100 total=100, got %+v", legacy[0].Matriculas)
	}
}

func TestClientCensoEscolarZIPAndAggregation(t *testing.T) {
	censoCSV := toLatin1(strings.Join([]string{
		"NU_ANO_CENSO;CO_ENTIDADE;NO_ENTIDADE;CO_UF;SG_UF;CO_MUNICIPIO;NO_MUNICIPIO;TP_DEPENDENCIA;TP_LOCALIZACAO;TP_SITUACAO_FUNCIONAMENTO;QT_MAT_BAS;QT_MAT_INF;QT_MAT_FUND;QT_MAT_MED;QT_DOC_BAS;QT_TUR_BAS",
		"2024;35000018;EMEF Alpha;35;SP;3550308;São Paulo;3;1;1;400;0;400;0;20;14",
		"2024;35000026;EE Beta;35;SP;3550308;São Paulo;2;1;1;600;0;200;400;30;18",
		"2024;35000034;Escola Rural Gama;35;SP;3550308;São Paulo;3;2;2;0;0;0;0;0;0",
		"2024;33000099;Colégio Delta;33;RJ;3304557;Rio de Janeiro;4;1;1;250;50;200;0;15;10",
	}, "\n"))

	zipPayload := buildTestZIP(t, map[string][]byte{
		"__MACOSX/._microdados_ed_basica_2024.csv":                          []byte("junk"),
		"microdados_censo_escolar_2024/dados/suplemento_cursos.csv":         []byte("CO_ENTIDADE;NO_CURSO\n35000018;Tecnico\n"),
		"microdados_censo_escolar_2024/dados/microdados_ed_basica_2024.csv": censoCSV,
		"microdados_censo_escolar_2024/dicionario.xlsx":                     []byte("binary"),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/microdados_censo_escolar_2024.zip": {
			Body:         zipPayload,
			ContentType:  "application/zip",
			ETag:         `"censo-2024-v1"`,
			LastModified: time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC),
		},
		"/censo_plain.csv": {
			Body:        censoCSV,
			ContentType: "text/csv; charset=iso-8859-1",
		},
	})

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}

	client := NewClient(hc, WithBaseURL(srv.URL))
	ctx := context.Background()

	// 1. Filtered school query (SP, active only).
	res, err := client.CensoEscolar(ctx, CensoQuery{
		Ano:          2024,
		CodigoIBGE:   "3550308",
		ApenasAtivas: true,
	})
	if err != nil {
		t.Fatalf("CensoEscolar: %v", err)
	}
	if len(res.Escolas) != 2 {
		t.Fatalf("got %d active schools in 3550308, want 2", len(res.Escolas))
	}
	if res.Manifest.SHA256 == "" || res.SourceURL != srv.URL+"/microdados_censo_escolar_2024.zip" {
		t.Fatalf("unexpected manifest/sourceURL: %+v %q", res.Manifest, res.SourceURL)
	}
	if res.Escolas[0].Proveniencia.Arquivo != "microdados_censo_escolar_2024/dados/microdados_ed_basica_2024.csv" {
		t.Fatalf("unexpected Arquivo provenance: %q", res.Escolas[0].Proveniencia.Arquivo)
	}

	// 2. Municipal aggregation across all municipalities.
	agg, err := client.CensoEscolarPorMunicipio(ctx, CensoQuery{Ano: 2024, CacheDays: 1})
	if err != nil {
		t.Fatalf("CensoEscolarPorMunicipio: %v", err)
	}
	if !agg.Manifest.CacheReused {
		t.Fatalf("expected CacheReused=true on cached second request")
	}
	if agg.TotalEscolas != 4 || len(agg.Municipios) != 2 {
		t.Fatalf("got %d total schools / %d municipalities, want 4 / 2", agg.TotalEscolas, len(agg.Municipios))
	}
	// Sorted by CodigoIBGE: 3304557 first, 3550308 second.
	rj := agg.Municipios[0]
	sp := agg.Municipios[1]
	if rj.CodigoIBGE != "3304557" || rj.EscolasPrivada != 1 || rj.Matriculas.Total != 250 {
		t.Fatalf("unexpected RJ summary: %+v", rj)
	}
	if sp.CodigoIBGE != "3550308" || sp.TotalEscolas != 3 || sp.EscolasAtivas != 2 || sp.EscolasMunicipal != 2 || sp.EscolasEstadual != 1 || sp.EscolasRural != 1 {
		t.Fatalf("unexpected SP summary: %+v", sp)
	}
	if sp.Matriculas.Total != 1000 || sp.DocentesTotal != 50 || sp.TurmasTotal != 32 {
		t.Fatalf("unexpected SP enrollment/teacher/class totals: %+v", sp)
	}

	// 3. Direct URL plain CSV response.
	plainRes, err := client.CensoEscolar(ctx, CensoQuery{
		URL: srv.URL + "/censo_plain.csv",
		UF:  "RJ",
	})
	if err != nil {
		t.Fatalf("CensoEscolar plain CSV: %v", err)
	}
	if len(plainRes.Escolas) != 1 || plainRes.Escolas[0].UF != "RJ" {
		t.Fatalf("unexpected plain CSV result: %+v", plainRes.Escolas)
	}

	// 4. 404 maps to ErrPackageUnavailable AND coleta.IsNotFound.
	_, err = client.CensoEscolar(ctx, CensoQuery{Ano: 1999})
	if !errors.Is(err, ErrPackageUnavailable) || !coleta.IsNotFound(err) {
		t.Fatalf("expected ErrPackageUnavailable + IsNotFound, got %v", err)
	}
}

func TestCensoValidationAndNilClient(t *testing.T) {
	var nilClient *Client
	if _, err := nilClient.CensoEscolar(context.Background(), CensoQuery{Ano: 2024}); !errors.Is(err, ErrNilClient) {
		t.Fatalf("expected ErrNilClient, got %v", err)
	}

	hc, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	c := NewClient(hc)
	if _, err := c.StreamCensoEscolar(context.Background(), CensoQuery{Ano: 2024}, nil); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for nil callback, got %v", err)
	}
	if _, err := c.CensoEscolar(context.Background(), CensoQuery{}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for missing Ano/URL, got %v", err)
	}
}
