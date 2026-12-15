package transporte

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func buildZIP(t testing.TB, files map[string][]byte) []byte {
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

func toLatin1(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r <= 0xFF {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func newTestColetaClient(t testing.TB, extra ...coleta.Option) *coleta.Client {
	t.Helper()
	opts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
		coleta.WithMaxDelay(5 * time.Millisecond),
	}
	opts = append(opts, extra...)
	c, err := coleta.NewClient(opts...)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return c
}

func TestANACRAB_CSVAndFilters(t *testing.T) {
	csvPayload := strings.Join([]string{
		"Atualizado em: 14/04/2026",
		"MARCA;PROPRIETARIO;NR_CNPJ_CPF_PROPRIETARIO;NM_OPERADOR;NR_CNPJ_CPF_OPERADOR;DS_MODELO;NM_FABRICANTE;NR_SERIE;CD_CLS;CD_TIPO;NR_ANO_FABRICACAO;NR_ASSENTOS;NR_PMD;SG_UF;SITUACAO_AERONAVEGABILIDADE;DT_MATRICULA;DT_VALIDADE_CVA",
		"pt-abc;Taxi Aéreo Brasil Ltda;12.345.678/0001-95;Operadora Sul S/A;98.765.432/0001-10;C208B;CESSNA;208B1234;TPP;C208;2018;12;3969,0;SP;Regular;15/03/2018;2027-05-01",
		"PR-XYZ;João Silva;***.123.456-**;João Silva;***.123.456-**;R44 II;ROBINSON;14500;TPP;R44;2020;4;1134;MG;Cancelada;2020-07-10;N/A",
	}, "\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		DefaultANACRABPath: {
			Body:        append([]byte("\xef\xbb\xbf"), []byte(csvPayload)...),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"rab-v1"`,
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	all, manifest, err := client.RAB(context.Background(), RABParams{})
	if err != nil {
		t.Fatalf("client.RAB error: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 RAB records, got %d", len(all))
	}
	if manifest.HTTPStatus != http.StatusOK || manifest.License != LicenseANAC || manifest.ETag != `"rab-v1"` {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	first := all[0]
	if first.Matricula != "PT-ABC" ||
		first.Proprietario != "Taxi Aéreo Brasil Ltda" ||
		first.CPFCNPJProprietario != "12345678000195" ||
		first.CPFCNPJProprietarioMascarado ||
		first.Operador != "Operadora Sul S/A" ||
		first.CPFCNPJOperador != "98765432000110" ||
		first.Modelo != "C208B" ||
		first.Fabricante != "CESSNA" ||
		first.AnoFabricacao != 2018 ||
		first.Assentos != 12 ||
		first.PesoMaximoDecolagem != "3969.0" ||
		first.UF != "SP" ||
		first.Situacao != "Regular" ||
		first.DataMatricula != "2018-03-15" ||
		first.ValidadeCVA != "2027-05-01" ||
		first.Manifest.SHA256 != manifest.SHA256 {
		t.Fatalf("unexpected first RAB record: %+v", first)
	}

	second := all[1]
	if !second.CPFCNPJProprietarioMascarado || second.CPFCNPJProprietario != "***.123.456-**" {
		t.Fatalf("expected masked CPF preserved, got %q (masked=%v)", second.CPFCNPJProprietario, second.CPFCNPJProprietarioMascarado)
	}
	if second.ValidadeCVA != "" {
		t.Fatalf("expected N/A ValidadeCVA cleaned to empty, got %q", second.ValidadeCVA)
	}

	// Filter by matricula without hyphen and by operator CNPJ.
	byMat, _, err := client.RAB(context.Background(), RABParams{Matricula: "ptabc"})
	if err != nil || len(byMat) != 1 || byMat[0].Matricula != "PT-ABC" {
		t.Fatalf("unexpected matricula filter result: %+v, err=%v", byMat, err)
	}
	byOperDoc, _, err := client.RAB(context.Background(), RABParams{CPFCNPJ: "98.765.432/0001-10"})
	if err != nil || len(byOperDoc) != 1 || byOperDoc[0].Matricula != "PT-ABC" {
		t.Fatalf("unexpected operator CPF/CNPJ filter result: %+v, err=%v", byOperDoc, err)
	}
	byMasked, _, err := client.RAB(context.Background(), RABParams{CPFCNPJ: "***.123.456-**"})
	if err != nil || len(byMasked) != 1 || byMasked[0].Matricula != "PR-XYZ" {
		t.Fatalf("unexpected masked CPF filter result: %+v, err=%v", byMasked, err)
	}
}

func TestANACRAB_ZIPAndPipeStreaming(t *testing.T) {
	latin1CSV := toLatin1("MARCA,PROPRIETARIO,MODELO,SITUACAO\nPP-VOO,Aviação São Paulo,A320,Operação Regular\n")
	zipBytes := buildZIP(t, map[string][]byte{
		"__MACOSX/._dados.csv": []byte("ignored"),
		"dados_rab.csv":        latin1CSV,
	})

	// Test ParseRAB with non-seekable io.PipeReader.
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write(zipBytes)
		_ = pw.Close()
	}()

	var got []AeronaveRAB
	if err := ParseRAB(pr, func(a AeronaveRAB) error {
		got = append(got, a)
		return nil
	}); err != nil {
		t.Fatalf("ParseRAB pipe zip error: %v", err)
	}
	if len(got) != 1 || got[0].Proprietario != "Aviação São Paulo" || got[0].Situacao != "Operação Regular" {
		t.Fatalf("unexpected piped ZIP record: %+v", got)
	}

	// Test ParseRABZIP directly.
	var gotDirect []AeronaveRAB
	if err := ParseRABZIP(bytes.NewReader(zipBytes), int64(len(zipBytes)), func(a AeronaveRAB) error {
		gotDirect = append(gotDirect, a)
		return nil
	}); err != nil {
		t.Fatalf("ParseRABZIP error: %v", err)
	}
	if len(gotDirect) != 1 || gotDirect[0].Matricula != "PP-VOO" {
		t.Fatalf("unexpected ParseRABZIP result: %+v", gotDirect)
	}
}

func TestPRFAcidentes_ZIPAndFilters(t *testing.T) {
	prfCSV := toLatin1(strings.Join([]string{
		"id;data_inversa;dia_semana;horario;uf;br;km;municipio;codigo_ibge;causa_acidente;tipo_acidente;classificacao_acidente;fase_dia;sentido_via;condicao_metereologica;tipo_pista;tracado_via;uso_solo;pessoas;mortos;feridos_leves;feridos_graves;ilesos;ignorados;feridos;veiculos;latitude;longitude;regional;delegacia;uop",
		"1001;2024-03-15;sexta-feira;18:20:00;MG;381;452,5;Belo Horizonte;3106200.0;Velocidade Incompatível;Colisão traseira;Com Vítimas Feridas;Anoitecer;Crescente;Chuva;Dupla;Curva;Urbano;3;0;2;0;1;0;2;2;-19,9167;-43,9345;SPRF-MG;DEL01;UOP02",
		"1002;16/03/2024;sábado;06:10:00;SP;116;12,0;São Paulo;3550308;Ultrapassagem Indevida;Colisão frontal;Com Vítimas Fatais;Amanhecer;Decrescente;Céu Claro;Simples;Reta;Rural;2;1;0;1;0;0;1;2;-23,5505;-46,6333;SPRF-SP;DEL02;UOP01",
	}, "\n"))

	zipMonthly := buildZIP(t, map[string][]byte{
		"acidentes2024.csv": prfCSV,
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados-abertos/acidentes-2024-03.zip": {
			Body:        zipMonthly,
			ContentType: "application/zip",
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	items, manifest, err := client.AcidentesPRF(context.Background(), PRFParams{
		Ano:           2024,
		Mes:           3,
		UF:            "MG",
		BR:            "BR-381",
		MunicipioIBGE: "3106200",
	})
	if err != nil {
		t.Fatalf("client.AcidentesPRF error: %v", err)
	}
	if manifest.License != LicensePRF || manifest.SHA256 != sha256HexBytes(zipMonthly) {
		t.Fatalf("unexpected PRF manifest: %+v", manifest)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 filtered PRF record, got %d", len(items))
	}
	got := items[0]
	if got.ID != "1001" ||
		got.Data != "2024-03-15" ||
		got.BR != "381" ||
		got.KM != "452.5" ||
		got.MunicipioIBGE != "3106200" ||
		got.CondicaoMeteorologica != "Chuva" ||
		got.Latitude != "-19.9167" ||
		got.Longitude != "-43.9345" ||
		got.Feridos != 2 ||
		got.Manifest.SHA256 != manifest.SHA256 {
		t.Fatalf("unexpected PRF record: %+v", got)
	}

	// Validate period validation.
	if _, err := client.PRFAcidentesURL(1999, 0); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for year 1999, got %v", err)
	}
	if _, err := client.PRFAcidentesURL(2024, 13); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for month 13, got %v", err)
	}
}

func TestFrotaMunicipio_WideAndLongFormats(t *testing.T) {
	wideCSV := strings.Join([]string{
		"ANO;MES;UF;COD_MUNICIPIO;MUNICIPIO;AUTOMOVEL;CAMINHAO;MOTOCICLETA;ONIBUS;TOTAL",
		"2025;1;SP;3550308.0;São Paulo;6.120.500;150.200;1.300.000;42.100;7.612.800",
		"2025;1;RJ;3304557;Rio de Janeiro;2.100.000;45.000;480.000;21.000;2.646.000",
	}, "\n")

	longCSV := strings.Join([]string{
		"ORGAO,ANO,MES,UF,CODIGO_IBGE,MUNICIPIO,TIPO_VEICULO,QUANTIDADE",
		"DNIT,2025,2,BA,2927408,Salvador,AUTOMOVEL,710000",
		"DNIT,2025,2,BA,2927408,Salvador,CAMINHAO,22500",
	}, "\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dataset/frota-de-veiculos/frota-municipios-2025-01.csv": {
			Body:        []byte(wideCSV),
			ContentType: "text/csv",
		},
		"/dataset/frota-de-veiculos/frota-municipios-2025-02.csv": {
			Body:        []byte(longCSV),
			ContentType: "text/csv",
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	wideItems, wideManifest, err := client.FrotaMunicipio(context.Background(), FrotaParams{
		Ano:           2025,
		Mes:           1,
		MunicipioIBGE: "3550308",
		TipoVeiculo:   "MOTOCICLETA",
	})
	if err != nil {
		t.Fatalf("client.FrotaMunicipio wide error: %v", err)
	}
	if wideManifest.License != LicenseSENATRAN {
		t.Fatalf("expected LicenseSENATRAN, got %q", wideManifest.License)
	}
	if len(wideItems) != 1 {
		t.Fatalf("expected 1 wide frota item, got %d", len(wideItems))
	}
	w := wideItems[0]
	if w.Competencia != "2025-01" ||
		w.MunicipioIBGE != "3550308" ||
		w.Total != 7612800 ||
		w.PorTipo["AUTOMOVEL"] != 6120500 ||
		w.PorTipo["MOTOCICLETA"] != 1300000 ||
		w.Manifest.SHA256 != wideManifest.SHA256 {
		t.Fatalf("unexpected wide frota item: %+v", w)
	}

	// Test DNIT long format with WithDNITBaseURL / Orgao: "DNIT".
	dnitClient := NewClient(hc, WithDNITBaseURL(srv.URL))
	longItems, dnitManifest, err := dnitClient.FrotaMunicipio(context.Background(), FrotaParams{
		Orgao:       "DNIT",
		Ano:         2025,
		Mes:         2,
		TipoVeiculo: "CAMINHAO",
	})
	if err != nil {
		t.Fatalf("client.FrotaMunicipio long error: %v", err)
	}
	if dnitManifest.License != LicenseDNIT {
		t.Fatalf("expected LicenseDNIT, got %q", dnitManifest.License)
	}
	if len(longItems) != 1 {
		t.Fatalf("expected 1 long frota item, got %d", len(longItems))
	}
	l := longItems[0]
	if l.Orgao != "DNIT" || l.MunicipioIBGE != "2927408" || l.TipoVeiculo != "CAMINHAO" || l.Total != 22500 {
		t.Fatalf("unexpected long frota item: %+v", l)
	}

	// Test wide CSV without TOTAL column (auto-sums PorTipo).
	noTotalCSV := "UF;COD_MUNICIPIO;MUNICIPIO;AUTOMOVEL;ONIBUS\nSC;4205407;Florianópolis;250000;3500\n"
	var noTotal []FrotaMunicipio
	if err := ParseFrotaMunicipio(strings.NewReader(noTotalCSV), func(f FrotaMunicipio) error {
		noTotal = append(noTotal, f)
		return nil
	}); err != nil {
		t.Fatalf("ParseFrotaMunicipio no-total error: %v", err)
	}
	if len(noTotal) != 1 || noTotal[0].Total != 253500 {
		t.Fatalf("expected auto-summed total 253500, got %+v", noTotal)
	}
}

func TestClient_CacheRevalidationAndOffline(t *testing.T) {
	cacheDir := t.TempDir()
	csvBody := []byte("MARCA;PROPRIETARIO;MODELO;SITUACAO\nPT-TST;Empresa Teste;E110;Regular\n")
	lastMod := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)

	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("If-None-Match") == `"rab-etag"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"rab-etag"`)
		w.Header().Set("Last-Modified", lastMod.Format(http.TimeFormat))
		_, _ = w.Write(csvBody)
	}))
	defer srv.Close()

	hc1 := newTestColetaClient(t, coleta.WithCacheDir(cacheDir))
	c1 := NewClient(hc1, WithBaseURL(srv.URL))

	recs1, m1, err := c1.RAB(context.Background(), RABParams{})
	if err != nil || len(recs1) != 1 || m1.CacheReused {
		t.Fatalf("initial fetch failed: len=%d m=%+v err=%v", len(recs1), m1, err)
	}

	// Revalidation returns 304 Not Modified while preserving SHA256.
	recs2, m2, err := c1.RAB(context.Background(), RABParams{})
	if err != nil || len(recs2) != 1 || m2.SHA256 != m1.SHA256 || hits != 2 {
		t.Fatalf("304 revalidation failed: hits=%d len=%d m=%+v err=%v", hits, len(recs2), m2, err)
	}

	// Offline replay succeeds with CacheReused=true.
	hcOffline := newTestColetaClient(t, coleta.WithCacheDir(cacheDir), coleta.WithOffline(true))
	cOffline := NewClient(hcOffline, WithBaseURL(srv.URL))
	recs3, m3, err := cOffline.RAB(context.Background(), RABParams{})
	if err != nil || len(recs3) != 1 || !m3.CacheReused || !recs3[0].Manifest.CacheReused {
		t.Fatalf("offline replay failed: len=%d m=%+v err=%v", len(recs3), m3, err)
	}
}

func TestClient_ErrorCases(t *testing.T) {
	emptyZIP := buildZIP(t, map[string][]byte{
		"readme.pdf": []byte("%PDF-1.4"),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/html": {
			Body:        []byte("<!doctype html><html><body>Manutenção</body></html>"),
			ContentType: "text/html",
		},
		"/empty.zip": {
			Body:        emptyZIP,
			ContentType: "application/zip",
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	// Nil client / nil callback guards.
	var nilClient *Client
	if _, err := nilClient.StreamRAB(context.Background(), func(AeronaveRAB) error { return nil }); !errors.Is(err, ErrNilClient) {
		t.Fatalf("expected ErrNilClient, got %v", err)
	}
	if _, err := client.StreamRAB(context.Background(), nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("expected ErrNilCallback, got %v", err)
	}
	if err := ParseAcidentesPRF(strings.NewReader(""), nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("expected ErrNilCallback on ParseAcidentesPRF, got %v", err)
	}

	// HTML-with-200 rejection.
	if _, err := client.StreamRABURL(context.Background(), srv.URL+"/html", 0, func(AeronaveRAB) error { return nil }); !errors.Is(err, ErrUnexpectedHTML) || !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("expected ErrUnexpectedHTML wrapping coleta.ErrUnexpectedHTML, got %v", err)
	}

	// 404 -> ErrPackageUnavailable.
	if _, _, err := client.AcidentesPRF(context.Background(), PRFParams{Ano: 2024}); !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("expected ErrPackageUnavailable on 404, got %v", err)
	}

	// ZIP without CSV/TXT -> ErrNoDataEntry.
	if _, err := client.StreamAcidentesPRFURL(context.Background(), srv.URL+"/empty.zip", 0, func(AcidentePRF) error { return nil }); !errors.Is(err, ErrNoDataEntry) {
		t.Fatalf("expected ErrNoDataEntry, got %v", err)
	}

	// Callback error stops streaming early.
	sentinel := errors.New("stop early")
	csv := "MARCA;PROPRIETARIO\nPT-111;A\nPT-222;B\n"
	count := 0
	err := ParseRABCSV(strings.NewReader(csv), func(AeronaveRAB) error {
		count++
		return sentinel
	})
	if !errors.Is(err, sentinel) || count != 1 {
		t.Fatalf("expected early stop with sentinel error and count=1, got count=%d err=%v", count, err)
	}
}
