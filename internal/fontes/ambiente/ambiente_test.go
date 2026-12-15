package ambiente_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ambiente"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T, opts ...coleta.Option) *coleta.Client {
	t.Helper()
	baseOpts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(time.Millisecond),
		coleta.WithMaxDelay(5 * time.Millisecond),
		coleta.WithMaxAttempts(2),
	}
	baseOpts = append(baseOpts, opts...)
	c, err := coleta.NewClient(baseOpts...)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return c
}

// toWin1252 converts selected Portuguese runes into Windows-1252 bytes for encoding tests.
func toWin1252(s string) []byte {
	var out []byte
	for _, r := range s {
		switch r {
		case 'ã':
			out = append(out, 0xE3)
		case 'é':
			out = append(out, 0xE9)
		case 'ç':
			out = append(out, 0xE7)
		case 'õ':
			out = append(out, 0xF5)
		case '€':
			out = append(out, 0x80)
		default:
			if r < 128 {
				out = append(out, byte(r))
			} else {
				out = append(out, '?')
			}
		}
	}
	return out
}

func makeZipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestStreamAutosInfracao_IBAMA_CSV_And_Manifest(t *testing.T) {
	csvWin1252 := toWin1252(
		"NUM_AUTO_INFRACAO;SER_AUTO_INFRACAO;NUM_PROCESSO;NOME_INFRATOR;CPF_CNPJ_INFRATOR;COD_MUNICIPIO;MUNICIPIO;UF;VAL_AUTO_INFRACAO;DAT_HORA_AUTO_INFRACAO;DES_ENQUADRAMENTO;DES_INFRACAO;STATUS_DEBITO\n" +
			"901234;E;02001.001234/2024-11;Madeireira Xingu Ltda;12.345.678/0001-99;1507300.0;São Félix do Xingu;pa;R$ 1.250.340,75;15/03/2024 10:30;Art. 50 Decreto 6.514/2008;Desmatamento ilegal;Em cobrança\n" +
			"901235;E;02001.001235/2024-88;João da Silva;***.456.789-**;5107909;Sinop;MT;500,00;2024-04-02;Art. 43;Queimada sem autorização;Sem informação\n",
	)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		ambiente.DefaultIBAMAAutosPath: {
			Body:        csvWin1252,
			ContentType: "text/csv; charset=windows-1252",
			ETag:        `"ibama-autos-v1"`,
		},
	})

	cacheDir := t.TempDir()
	hc := newTestColetaClient(t, coleta.WithCacheDir(cacheDir))
	client := ambiente.NewClient(hc, ambiente.WithBaseURL(srv.URL))

	var got []ambiente.AutoInfracao
	manifest, err := client.StreamAutosInfracao(context.Background(), ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
		got = append(got, a)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAutosInfracao: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 records, got %d", len(got))
	}

	if manifest.HTTPStatus != http.StatusOK || manifest.SHA256 == "" || manifest.License != ambiente.LicenseIBAMA {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	expectedURL := srv.URL + ambiente.DefaultIBAMAAutosPath
	if manifest.URL != expectedURL {
		t.Fatalf("manifest URL = %q, want %q", manifest.URL, expectedURL)
	}

	r0 := got[0]
	if r0.Orgao != ambiente.OrgaoIBAMA {
		t.Errorf("r0.Orgao = %q, want IBAMA", r0.Orgao)
	}
	if r0.NumeroAuto != "901234" || r0.Serie != "E" {
		t.Errorf("r0 auto/serie = %q/%q", r0.NumeroAuto, r0.Serie)
	}
	if r0.CPFCNPJ != "12345678000199" || r0.CPFCNPJMascarado {
		t.Errorf("r0 cpfCnpj = %q (masked=%v)", r0.CPFCNPJ, r0.CPFCNPJMascarado)
	}
	if r0.MunicipioIBGE != "1507300" || r0.Municipio != "São Félix do Xingu" || r0.UF != "PA" {
		t.Errorf("r0 location = %q / %q / %q", r0.MunicipioIBGE, r0.Municipio, r0.UF)
	}
	if r0.ValorMultaCents != 125034075 || !r0.ValorMultaValido {
		t.Errorf("r0 valor = %d (valid=%v), want 125034075", r0.ValorMultaCents, r0.ValorMultaValido)
	}
	if r0.DataAuto != "2024-03-15" || r0.DataAutoRaw != "15/03/2024 10:30" {
		t.Errorf("r0 data = %q (raw=%q)", r0.DataAuto, r0.DataAutoRaw)
	}
	if r0.Manifest.SHA256 != manifest.SHA256 || r0.SourceURL != expectedURL {
		t.Errorf("r0 provenance mismatch: manifest=%+v sourceURL=%q", r0.Manifest, r0.SourceURL)
	}

	r1 := got[1]
	if r1.CPFCNPJ != "***.456.789-**" || !r1.CPFCNPJMascarado {
		t.Errorf("r1 masked CPF = %q (masked=%v)", r1.CPFCNPJ, r1.CPFCNPJMascarado)
	}
	if r1.ValorMultaCents != 50000 || r1.DataAuto != "2024-04-02" || r1.Situacao != "" {
		t.Errorf("r1 unexpected fields: %+v", r1)
	}

	// Verify offline cache reuse preserves exact SHA256 and sets CacheReused.
	offlineHC := newTestColetaClient(t, coleta.WithCacheDir(cacheDir), coleta.WithOffline(true))
	offlineClient := ambiente.NewClient(offlineHC, ambiente.WithBaseURL(srv.URL))
	var cached []ambiente.AutoInfracao
	cachedManifest, err := offlineClient.StreamAutosInfracao(context.Background(), ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
		cached = append(cached, a)
		return nil
	})
	if err != nil {
		t.Fatalf("offline StreamAutosInfracao: %v", err)
	}
	if !cachedManifest.CacheReused || cachedManifest.SHA256 != manifest.SHA256 || len(cached) != 2 {
		t.Fatalf("offline cache mismatch: manifest=%+v count=%d", cachedManifest, len(cached))
	}
}

func TestStreamAutosInfracao_ICMBio_JSON_CKAN(t *testing.T) {
	ckanJSON := `{
		"success": true,
		"result": {
			"resource_id": "icmbio-ai-2024",
			"records": [
				{
					"numero_auto": "ICMBIO-7788",
					"autuado": "Fazenda Norte S.A.",
					"cpf_cnpj": "98.765.432/0001-10",
					"codigo_ibge": 1500602,
					"municipio": "Altamira",
					"uf": "pa",
					"valor_multa": 250000.50,
					"data_auto": "2024-06-10T14:00:00Z",
					"unidade": "PARNA Serra do Pardo"
				},
				{
					"numero_auto": "ICMBIO-7789",
					"autuado": "Garimpo Clandestino",
					"cpf_cnpj": "XXX.111.222-XX",
					"codigo_ibge": "1302603",
					"municipio": "Manaus",
					"uf": "AM",
					"valor_multa": 1.5e6,
					"data_auto": "11/06/2024"
				}
			]
		}
	}`

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		ambiente.DefaultICMBioAutosPath: {
			Body:        []byte(ckanJSON),
			ContentType: "application/json",
		},
	})

	hc := newTestColetaClient(t)
	client := ambiente.NewClient(hc, ambiente.WithBaseURL(srv.URL))

	items, manifest, err := client.AutosInfracao(context.Background(), ambiente.AutosInfracaoParams{
		Orgao: ambiente.OrgaoICMBio,
		UF:    "PA",
	})
	if err != nil {
		t.Fatalf("AutosInfracao: %v", err)
	}
	if manifest.License != ambiente.LicenseICMBio {
		t.Errorf("manifest.License = %q, want %q", manifest.License, ambiente.LicenseICMBio)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 filtered item for UF=PA, got %d", len(items))
	}
	if items[0].ValorMultaCents != 25000050 || items[0].MunicipioIBGE != "1500602" || items[0].DataAuto != "2024-06-10" {
		t.Errorf("unexpected item[0]: %+v", items[0])
	}

	// Verify unfiltered stream parses scientific notation & masked XXX CPF.
	var all []ambiente.AutoInfracao
	_, err = client.StreamAutosInfracao(context.Background(), ambiente.OrgaoICMBio, func(a ambiente.AutoInfracao) error {
		all = append(all, a)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAutosInfracao ICMBio: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 items, got %d", len(all))
	}
	if all[1].ValorMultaCents != 150000000 || !all[1].CPFCNPJMascarado {
		t.Errorf("unexpected item[1]: %+v", all[1])
	}
}

func TestStreamAreasEmbargadas_IBAMA_CSV_And_ICMBio_GeoJSON(t *testing.T) {
	ibamaCSV := "\ufeff" +
		"NUM_TAD,NUM_AUTO_INFRACAO,NOME_EMBARGADO,CPF_CNPJ_EMBARGADO,COD_MUNICIPIO,MUNICIPIO,UF,QTD_AREA_DESMATADA,DAT_EMBARGO,VAL_AUTO_INFRACAO,GEOMETRIA\n" +
		"TAD-100,901234,Agropecuária Sul,11222333000181,5107909,Sinop,MT,142.50,2024-05-01,\"1.000,00\",\"POLYGON((-55.5 -11.8,-55.4 -11.8,-55.4 -11.7,-55.5 -11.8))\"\n" +
		"TAD-101,901235,Fulano,Sem informação,1507300,São Félix do Xingu,PA,10.0,02/05/2024,-,\n"

	icmbioGeoJSON := `{
		"type": "FeatureCollection",
		"features": [
			{
				"type": "Feature",
				"properties": {
					"num_termo": "EMB-ICMBIO-01",
					"num_auto_infracao": "AI-88",
					"autuado": "Mineradora Tapajós",
					"cpf_cnpj": "44.555.666/0001-77",
					"cod_ibge": "1503606",
					"municipio": "Itaituba",
					"uf": "PA",
					"area_embargada_ha": "85.2",
					"data_embargo": "20/07/2024",
					"data_auto": "19/07/2024",
					"valor_multa": "42500.00",
					"cod_uc": "0000001234",
					"nome_uc": "FLONA do Tapajós",
					"bioma": "Amazônia"
				},
				"geometry": {
					"type": "Point",
					"coordinates": [-55.1234, -4.5678]
				}
			}
		]
	}`

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		ambiente.DefaultIBAMAAreasEmbargadasPath: {
			Body:        []byte(ibamaCSV),
			ContentType: "text/csv",
		},
		ambiente.DefaultICMBioAreasEmbargadasPath: {
			Body:        []byte(icmbioGeoJSON),
			ContentType: "application/geo+json",
		},
	})

	hc := newTestColetaClient(t)
	client := ambiente.NewClient(hc,
		ambiente.WithIBAMABaseURL(srv.URL),
		ambiente.WithICMBioBaseURL(srv.URL),
	)

	ibamaItems, ibamaManifest, err := client.AreasEmbargadas(context.Background(), ambiente.AreasEmbargadasParams{
		Orgao:         ambiente.OrgaoIBAMA,
		MunicipioIBGE: "5107909",
	})
	if err != nil {
		t.Fatalf("AreasEmbargadas IBAMA: %v", err)
	}
	if len(ibamaItems) != 1 {
		t.Fatalf("expected 1 IBAMA area for 5107909, got %d", len(ibamaItems))
	}
	if ibamaItems[0].NumeroTermo != "TAD-100" || ibamaItems[0].ValorMultaCents != 100000 || !strings.HasPrefix(ibamaItems[0].Geometria, "POLYGON(") {
		t.Errorf("unexpected IBAMA area: %+v", ibamaItems[0])
	}
	if ibamaItems[0].Manifest.SHA256 != ibamaManifest.SHA256 {
		t.Errorf("missing manifest provenance on record")
	}

	icmbioItems, _, err := client.AreasEmbargadas(context.Background(), ambiente.AreasEmbargadasParams{
		Orgao:    ambiente.OrgaoICMBio,
		CodigoUC: "0000001234",
	})
	if err != nil {
		t.Fatalf("AreasEmbargadas ICMBio: %v", err)
	}
	if len(icmbioItems) != 1 {
		t.Fatalf("expected 1 ICMBio area, got %d", len(icmbioItems))
	}
	got := icmbioItems[0]
	if got.CPFCNPJ != "44555666000177" || got.MunicipioIBGE != "1503606" || got.ValorMultaCents != 4250000 {
		t.Errorf("unexpected ICMBio fields: %+v", got)
	}
	if got.DataEmbargo != "2024-07-20" || got.DataAuto != "2024-07-19" {
		t.Errorf("unexpected dates: embargo=%q auto=%q", got.DataEmbargo, got.DataAuto)
	}
	if got.Latitude != "-4.5678" || got.Longitude != "-55.1234" || !strings.Contains(got.Geometria, `"Point"`) {
		t.Errorf("unexpected geometry: lat=%q lon=%q geom=%q", got.Latitude, got.Longitude, got.Geometria)
	}
}

func TestStreamZIPPayload(t *testing.T) {
	zipBytes := makeZipBytes(t, map[string][]byte{
		"ignore.pdf": []byte("pdf"),
		"autos.csv": []byte(
			"numero_auto;cpf_cnpj;codigo_ibge;uf;valor_multa;data_auto\n" +
				"A1;12345678901;3550308;SP;150,25;2024-01-10\n",
		),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/bulk/autos.zip": {
			Body:        zipBytes,
			ContentType: "application/zip",
		},
	})

	hc := newTestColetaClient(t)
	client := ambiente.New(hc, ambiente.WithBaseURL(srv.URL))

	var items []ambiente.AutoInfracao
	manifest, err := client.StreamAutosInfracaoURL(context.Background(), srv.URL+"/bulk/autos.zip", ambiente.OrgaoIBAMA, 0, func(a ambiente.AutoInfracao) error {
		items = append(items, a)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAutosInfracaoURL ZIP: %v", err)
	}
	if manifest.HTTPStatus != http.StatusOK || len(items) != 1 {
		t.Fatalf("expected 1 ZIP record, got %d (manifest=%+v)", len(items), manifest)
	}
	if items[0].ValorMultaCents != 15025 || items[0].MunicipioIBGE != "3550308" {
		t.Errorf("unexpected ZIP item: %+v", items[0])
	}
}

func TestStandaloneStreamingParsers_FormatsAndEarlyStop(t *testing.T) {
	t.Run("JSON array and early stop", func(t *testing.T) {
		payload := `[{"numero_auto":"1","valor_multa":"100,00"},{"numero_auto":"2","valor_multa":"200,00"}]`
		stopErr := errors.New("stop early")
		count := 0
		err := ambiente.ParseAutosInfracao(strings.NewReader(payload), ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
			count++
			if count == 1 {
				return stopErr
			}
			return nil
		})
		if !errors.Is(err, stopErr) || count != 1 {
			t.Fatalf("expected stopErr at count=1, got err=%v count=%d", err, count)
		}
	})

	t.Run("NDJSON", func(t *testing.T) {
		ndjson := "{\"numero_termo\":\"T1\",\"uf\":\"pa\"}\n{\"numero_termo\":\"T2\",\"uf\":\"am\"}\n"
		var items []ambiente.AreaEmbargada
		err := ambiente.ParseAreasEmbargadasJSON(strings.NewReader(ndjson), ambiente.OrgaoICMBio, func(e ambiente.AreaEmbargada) error {
			items = append(items, e)
			return nil
		})
		if err != nil {
			t.Fatalf("ParseAreasEmbargadasJSON NDJSON: %v", err)
		}
		if len(items) != 2 || items[0].UF != "PA" || items[1].UF != "AM" {
			t.Fatalf("unexpected NDJSON items: %+v", items)
		}
	})

	t.Run("CSV auto delimiter comma and explicit parsers", func(t *testing.T) {
		csvData := "numero_auto,uf,valor_multa,data_auto\nAUTO-9,ro,75.50,05/08/2024\n"
		var items []ambiente.AutoInfracao
		if err := ambiente.ParseAutosInfracaoCSV(strings.NewReader(csvData), ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
			items = append(items, a)
			return nil
		}); err != nil {
			t.Fatalf("ParseAutosInfracaoCSV: %v", err)
		}
		if len(items) != 1 || items[0].UF != "RO" || items[0].ValorMultaCents != 7550 || items[0].DataAuto != "2024-08-05" {
			t.Fatalf("unexpected CSV items: %+v", items)
		}
	})
}

func TestMoneyParsing(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"1.234,56", 123456, false},
		{"R$ 1.234,56", 123456, false},
		{"-R$ 50,00", -5000, false},
		{"1234.50", 123450, false},
		{"10.5", 1050, false},
		{"1.000", 100000, false},
		{"100.500", 10050000, false},
		{"10,500", 1050, false},
		{"10,505", 0, true},
		{"abc", 0, true},
		{"9223372036854775807", 0, true},
	}
	for _, tc := range cases {
		got, err := ambiente.ParseCentavos(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseCentavos(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && got != tc.want {
			t.Errorf("ParseCentavos(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}

	cents, valid, err := ambiente.ParseOptionalCentavos("Sem informação")
	if err != nil || valid || cents != 0 {
		t.Errorf("ParseOptionalCentavos sentinel = (%d, %v, %v)", cents, valid, err)
	}
}

func TestErrorsAndEdgeCases(t *testing.T) {
	ctx := context.Background()

	var nilClient *ambiente.Client
	if _, err := nilClient.StreamAutosInfracao(ctx, ambiente.OrgaoIBAMA, func(ambiente.AutoInfracao) error { return nil }); !errors.Is(err, ambiente.ErrNilClient) {
		t.Errorf("expected ErrNilClient, got %v", err)
	}

	hc := newTestColetaClient(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case ambiente.DefaultIBAMAAutosPath:
			w.WriteHeader(http.StatusNotFound)
		case ambiente.DefaultICMBioAutosPath:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>WAF block</body></html>"))
		case "/bad.zip":
			_, _ = w.Write(makeZipBytes(t, map[string][]byte{"readme.md": []byte("no data")}))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := ambiente.NewClient(hc, ambiente.WithBaseURL(srv.URL))

	if _, err := client.StreamAutosInfracao(ctx, ambiente.OrgaoIBAMA, nil); !errors.Is(err, ambiente.ErrNilCallback) {
		t.Errorf("expected ErrNilCallback, got %v", err)
	}
	if _, err := client.StreamAutosInfracao(ctx, ambiente.Orgao("UNKNOWN"), func(ambiente.AutoInfracao) error { return nil }); !errors.Is(err, ambiente.ErrInvalidOrgao) {
		t.Errorf("expected ErrInvalidOrgao, got %v", err)
	}
	if _, err := client.StreamAutosInfracao(ctx, ambiente.OrgaoIBAMA, func(ambiente.AutoInfracao) error { return nil }); !errors.Is(err, ambiente.ErrPackageUnavailable) {
		t.Errorf("expected ErrPackageUnavailable on 404, got %v", err)
	}
	if _, err := client.StreamAutosInfracao(ctx, ambiente.OrgaoICMBio, func(ambiente.AutoInfracao) error { return nil }); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Errorf("expected ErrUnexpectedHTML on HTML payload, got %v", err)
	}
	if _, err := client.StreamAreasEmbargadasURL(ctx, srv.URL+"/bad.zip", ambiente.OrgaoIBAMA, 0, func(ambiente.AreaEmbargada) error { return nil }); !errors.Is(err, ambiente.ErrNoDataEntry) {
		t.Errorf("expected ErrNoDataEntry on ZIP without CSV/JSON, got %v", err)
	}
	if err := ambiente.ParseAutosInfracao(strings.NewReader("valor_multa\nnao_numerico\n"), ambiente.OrgaoIBAMA, func(ambiente.AutoInfracao) error { return nil }); !errors.Is(err, ambiente.ErrInvalidMoney) {
		t.Errorf("expected ErrInvalidMoney, got %v", err)
	}
}
