package receitacnpj

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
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

func buildSyntheticZIP(t *testing.T, entries map[string]string, method uint16) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: method,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("CreateHeader(%q): %v", name, err)
		}
		encoded := encodeWin1252(t, content)
		if _, err := w.Write(encoded); err != nil {
			t.Fatalf("Write(%q): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip.Close: %v", err)
	}
	return buf.Bytes()
}

func TestStreamersWithRangeServer(t *testing.T) {
	ctx := context.Background()
	const snap = "2025-03"

	routes := make(map[string]coletatest.Fixture)

	// Build 10 shards for Empresas, Estabelecimentos, and Socios.
	for shard := 0; shard < ShardCount; shard++ {
		empLine := fmt.Sprintf(
			"\"0000000%d\";\"EMPRESA AÇÃO %d LTDA\";\"2062\";\"49\";\"%d500,50\";\"01\";\"\"\n",
			shard, shard, shard+1,
		)
		routes[fmt.Sprintf("/%s/Empresas%d.zip", snap, shard)] = coletatest.Fixture{
			Body: buildSyntheticZIP(t, map[string]string{
				"__MACOSX/._ignore": "ignored",
				"LEIAME.txt":        "ignored readme",
				fmt.Sprintf("K3241.K03200Y%d.EMPRECSV", shard): empLine,
			}, zip.Deflate),
			ETag:        fmt.Sprintf(`"emp-%d"`, shard),
			ContentType: "application/zip",
		}

		estLine := fmt.Sprintf(
			"\"0000000%d\";\"0001\";\"91\";\"1\";\"FANTASIA %d\";\"02\";\"20200115\";\"00\";\"\";\"105\";\"20150310\";\"6201501\";\"6202300,6209100\";\"RUA\";\"DAS FLORES\";\"100\";\"SALA 2\";\"CENTRO\";\"80010000\";\"PR\";\"7535\";\"41\";\"33334444\";\"\";\"\";\"41\";\"33335555\";\"contato@exemplo.br\";\"\";\"00000000\"\n",
			shard, shard,
		)
		routes[fmt.Sprintf("/%s/Estabelecimentos%d.zip", snap, shard)] = coletatest.Fixture{
			Body: buildSyntheticZIP(t, map[string]string{
				fmt.Sprintf("K3241.K03200Y%d.ESTABELE", shard): estLine,
			}, zip.Deflate),
			ETag:        fmt.Sprintf(`"est-%d"`, shard),
			ContentType: "application/zip",
		}

		socLine := fmt.Sprintf(
			"\"0000000%d\";\"2\";\"JOÃO SÓCIO %d\";\"***123456**\";\"49\";\"20190501\";\"105\";\"***654321**\";\"MARIA REP\";\"05\";\"5\"\n",
			shard, shard,
		)
		routes[fmt.Sprintf("/%s/Socios%d.zip", snap, shard)] = coletatest.Fixture{
			Body: buildSyntheticZIP(t, map[string]string{
				fmt.Sprintf("K3241.K03200Y%d.SOCIOCSV", shard): socLine,
			}, zip.Deflate),
			ETag:        fmt.Sprintf(`"soc-%d"`, shard),
			ContentType: "application/zip",
		}
	}

	routes["/"+snap+"/Simples.zip"] = coletatest.Fixture{
		Body: buildSyntheticZIP(t, map[string]string{
			"F.K03200$W.SIMPLES.CSV.D50308": "\"00000001\";\"S\";\"20200101\";\"00000000\";\"N\";\"00000000\";\"00000000\"\n\"00000002\";\"S\";\"20210101\";\"00000000\";\"S\";\"20210101\";\"00000000\"\n",
		}, zip.Deflate),
		ETag:        `"simples-v1"`,
		ContentType: "application/zip",
	}

	dominios := map[DominioKind]struct {
		code string
		desc string
	}{
		DominioCNAE:         {"6201501", "Desenvolvimento de programas de computador sob encomenda"},
		DominioMunicipio:    {"7535", "CURITIBA"},
		DominioNatureza:     {"2062", "Sociedade Empresária Limitada"},
		DominioQualificacao: {"49", "Sócio-Administrador"},
		DominioPais:         {"105", "BRASIL"},
		DominioMotivo:       {"00", "SEM MOTIVO"},
	}
	for kind, row := range dominios {
		routes[fmt.Sprintf("/%s/%s.zip", snap, kind)] = coletatest.Fixture{
			Body: buildSyntheticZIP(t, map[string]string{
				fmt.Sprintf("F.K03200$Z.D50308.%sCSV", kind): fmt.Sprintf("\"%s\";\"%s\"\n", row.code, row.desc),
			}, zip.Deflate),
			ContentType: "application/zip",
		}
	}

	srv := coletatest.NewFixtureServer(t, routes)
	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	t.Run("StreamEmpresas", func(t *testing.T) {
		var emps []Empresa
		if err := client.StreamEmpresas(ctx, snap, func(e Empresa) error {
			emps = append(emps, e)
			return nil
		}); err != nil {
			t.Fatalf("StreamEmpresas: %v", err)
		}
		if len(emps) != 10 {
			t.Fatalf("got %d empresas, want 10", len(emps))
		}
		if emps[0].Snapshot != snap || emps[0].CNPJBasico != "00000000" {
			t.Errorf("unexpected emps[0]: %+v", emps[0])
		}
		if emps[0].RazaoSocial != "EMPRESA AÇÃO 0 LTDA" {
			t.Errorf("RazaoSocial = %q, want EMPRESA AÇÃO 0 LTDA", emps[0].RazaoSocial)
		}
		if emps[0].CapitalSocialCents != 150050 || emps[0].CapitalSocialRaw != "1500,50" {
			t.Errorf("capital = (%d, %q), want (150050, \"1500,50\")", emps[0].CapitalSocialCents, emps[0].CapitalSocialRaw)
		}
		if emps[9].CapitalSocialCents != 1050050 {
			t.Errorf("emps[9].CapitalSocialCents = %d, want 1050050", emps[9].CapitalSocialCents)
		}
	})

	t.Run("StreamEstabelecimentos", func(t *testing.T) {
		var ests []Estabelecimento
		if err := client.StreamEstabelecimentos(ctx, snap, func(e Estabelecimento) error {
			ests = append(ests, e)
			return nil
		}); err != nil {
			t.Fatalf("StreamEstabelecimentos: %v", err)
		}
		if len(ests) != 10 {
			t.Fatalf("got %d estabelecimentos, want 10", len(ests))
		}
		e := ests[3]
		if e.CNPJ != "00000003000191" || !e.IsMatriz() || !e.IsAtiva() {
			t.Errorf("unexpected estabelecimento identity/status: %+v", e)
		}
		if e.MunicipioRFB != "7535" || e.UF != "PR" || e.DataSituacaoEspecial != "" {
			t.Errorf("unexpected location/date: %+v", e)
		}
		if !slices.Equal(e.CNAEsSecundarios, []string{"6202300", "6209100"}) {
			t.Errorf("CNAEsSecundarios = %v, want [6202300 6209100]", e.CNAEsSecundarios)
		}
	})

	t.Run("StreamSociosPreservesMaskedCPF", func(t *testing.T) {
		var socios []Socio
		if err := client.StreamSocios(ctx, snap, func(s Socio) error {
			socios = append(socios, s)
			return nil
		}); err != nil {
			t.Fatalf("StreamSocios: %v", err)
		}
		if len(socios) != 10 {
			t.Fatalf("got %d socios, want 10", len(socios))
		}
		if socios[0].CPFCNPJSocio != "***123456**" {
			t.Errorf("masked CPF altered: got %q, want %q", socios[0].CPFCNPJSocio, "***123456**")
		}
		if socios[0].RepresentanteLegalCPF != "***654321**" {
			t.Errorf("masked rep CPF altered: got %q, want %q", socios[0].RepresentanteLegalCPF, "***654321**")
		}
		if socios[0].NomeSocio != "JOÃO SÓCIO 0" {
			t.Errorf("NomeSocio = %q, want JOÃO SÓCIO 0", socios[0].NomeSocio)
		}
	})

	t.Run("StreamSimples", func(t *testing.T) {
		var rows []Simples
		if err := client.StreamSimples(ctx, snap, func(s Simples) error {
			rows = append(rows, s)
			return nil
		}); err != nil {
			t.Fatalf("StreamSimples: %v", err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d simples rows, want 2", len(rows))
		}
		if !rows[0].IsOptanteSimples() || rows[0].IsOptanteMEI() || rows[0].DataExclusaoSimples != "" {
			t.Errorf("unexpected simples[0]: %+v", rows[0])
		}
		if !rows[1].IsOptanteSimples() || !rows[1].IsOptanteMEI() {
			t.Errorf("unexpected simples[1]: %+v", rows[1])
		}
	})

	t.Run("StreamDominios", func(t *testing.T) {
		check := func(name string, fn func(context.Context, string, func(Dominio) error) error, wantCode, wantDesc string) {
			t.Helper()
			var items []Dominio
			if err := fn(ctx, snap, func(d Dominio) error {
				items = append(items, d)
				return nil
			}); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(items) != 1 || items[0].Codigo != wantCode || items[0].Descricao != wantDesc || items[0].Snapshot != snap {
				t.Errorf("%s got %+v, want (%s, %s, %s)", name, items, wantCode, wantDesc, snap)
			}
		}
		check("CNAEs", client.StreamCNAEs, "6201501", "Desenvolvimento de programas de computador sob encomenda")
		check("Municipios", client.StreamMunicipios, "7535", "CURITIBA")
		check("Naturezas", client.StreamNaturezas, "2062", "Sociedade Empresária Limitada")
		check("Qualificacoes", client.StreamQualificacoes, "49", "Sócio-Administrador")
		check("Paises", client.StreamPaises, "105", "BRASIL")
		check("Motivos", client.StreamMotivos, "00", "SEM MOTIVO")
	})

	t.Run("ProvenanceManifests", func(t *testing.T) {
		sources := client.Sources()
		u, _ := client.SimplesURL(snap)
		m, ok := sources[u]
		if !ok {
			t.Fatalf("expected manifest recorded for %s", u)
		}
		if m.License != DataLicense || m.Frequency != DataFrequency || m.SHA256 == "" {
			t.Errorf("unexpected manifest: %+v", m)
		}
	})
}

func TestFallbackStoredZIPAndErrors(t *testing.T) {
	ctx := context.Background()
	const snap = "2025-03"

	storedZIP := buildSyntheticZIP(t, map[string]string{
		"CNAES.csv": "\"4711302\";\"Comércio varejista\"\n",
	}, zip.Store)
	badRowZIP := buildSyntheticZIP(t, map[string]string{
		"EMPRE.csv": "\"00000001\";\"INCOMPLETA\"\n",
	}, zip.Deflate)
	badMoneyZIP := buildSyntheticZIP(t, map[string]string{
		"EMPRE.csv": "\"00000001\";\"OK\";\"2062\";\"49\";\"NAO_NUM\";\"01\";\"\"\n",
	}, zip.Deflate)
	emptyEntryZIP := buildSyntheticZIP(t, map[string]string{
		"LEIAME.txt": "somente readme",
	}, zip.Deflate)

	// Server without Accept-Ranges (forces Get + archive/zip fallback).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/2025-03/Cnaes.zip":
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(storedZIP)
			}
		case "/2025-03/Empresas0.zip":
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(badRowZIP)
			}
		case "/2025-03/Empresas1.zip":
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(badMoneyZIP)
			}
		case "/2025-03/Empresas2.zip":
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(emptyEntryZIP)
			}
		case "/2025-03/Empresas3.zip":
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write([]byte("not a zip"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL), WithCacheDays(7))

	var cnaes []Dominio
	if err := client.StreamCNAEs(ctx, snap, func(d Dominio) error {
		cnaes = append(cnaes, d)
		return nil
	}); err != nil {
		t.Fatalf("fallback StreamCNAEs: %v", err)
	}
	if len(cnaes) != 1 || cnaes[0].Descricao != "Comércio varejista" {
		t.Fatalf("unexpected cnaes: %+v", cnaes)
	}

	if err := client.StreamEmpresasShard(ctx, snap, 0, func(Empresa) error { return nil }); !errors.Is(err, ErrMalformedRecord) {
		t.Errorf("badRow err = %v, want ErrMalformedRecord", err)
	}
	if err := client.StreamEmpresasShard(ctx, snap, 1, func(Empresa) error { return nil }); !errors.Is(err, ErrInvalidMonetaryValue) {
		t.Errorf("badMoney err = %v, want ErrInvalidMonetaryValue", err)
	}
	if err := client.StreamEmpresasShard(ctx, snap, 2, func(Empresa) error { return nil }); !errors.Is(err, ErrNoMatchingEntry) {
		t.Errorf("emptyEntry err = %v, want ErrNoMatchingEntry", err)
	}
	if err := client.StreamEmpresasShard(ctx, snap, 3, func(Empresa) error { return nil }); !errors.Is(err, ErrUnsupportedZIP) {
		t.Errorf("corruptZIP err = %v, want ErrUnsupportedZIP", err)
	}
	if err := client.StreamEmpresasShard(ctx, snap, 4, func(Empresa) error { return nil }); !errors.Is(err, ErrPackageUnavailable) {
		t.Errorf("404 err = %v, want ErrPackageUnavailable", err)
	}

	sentinelErr := errors.New("stop early")
	if err := client.StreamCNAEs(ctx, snap, func(Dominio) error { return sentinelErr }); !errors.Is(err, sentinelErr) {
		t.Errorf("callback err = %v, want sentinelErr", err)
	}

	if err := client.StreamEmpresas(ctx, snap, nil); !errors.Is(err, ErrNilCallback) {
		t.Errorf("nil callback err = %v, want ErrNilCallback", err)
	}
	if err := NewClient(nil).StreamEmpresas(ctx, snap, func(Empresa) error { return nil }); !errors.Is(err, ErrNilClient) {
		t.Errorf("nil client err = %v, want ErrNilClient", err)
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

func TestStreamersRangeProbeWithoutAcceptRangesHeader(t *testing.T) {
	payload := buildSyntheticZIP(t, map[string]string{
		"K3241.K03200Y0.D50315.EMPRECSV": "\"12345678\";\"EMPRESA PROBE\";\"2062\";\"49\";\"100,00\";\"01\";\"\"\n",
	}, zip.Deflate)

	var sawFullGet bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2026-12/Empresas0.zip" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodHead {
			// Omit Accept-Ranges intentionally (like RFB WebDAV), only expose Content-Length.
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		rangeHdr := r.Header.Get("Range")
		if rangeHdr == "" {
			sawFullGet = true
			http.Error(w, "full GET should not be called when Range works", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, "Empresas0.zip", time.Unix(0, 0), bytes.NewReader(payload))
	}))
	t.Cleanup(srv.Close)

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))

	var got []Empresa
	if err := client.StreamEmpresasShard(context.Background(), "2026-12", 0, func(e Empresa) error {
		got = append(got, e)
		return nil
	}); err != nil {
		t.Fatalf("StreamEmpresasShard: %v", err)
	}
	if sawFullGet {
		t.Fatal("expected range streaming without full GET")
	}
	if len(got) != 1 || got[0].CNPJBasico != "12345678" || got[0].CapitalSocialCents != 10000 {
		t.Fatalf("unexpected empresas: %+v", got)
	}
}
