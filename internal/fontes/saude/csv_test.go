package saude

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func TestStreamEstabelecimentosCSV_Win1252SemicolonAndIBGE6(t *testing.T) {
	// Windows-1252 bytes: "S\xe3o Paulo", "Cl\xednica M\xe9dica \x96 Sa\xfade"
	win1252CSV := "\n" +
		"CO_CNES;CO_MUNICIPIO_GESTOR;CO_UF;NU_CNPJ_MANTENEDORA;NO_RAZAO_SOCIAL;NO_FANTASIA;TP_UNIDADE;ST_ATEND_SUS\r\n" +
		"12345;355030;35;46395000000139;PREFEITURA MUNICIPAL DE S\xe3O PAULO;Cl\xednica M\xe9dica \x96 Sa\xfade;02;S\r\n" +
		";;;;;;;\r\n" +
		"2077485;3550308;;60746948000112;HOSPITAL DAS CLINICAS;HCFMUSP;05;S\r\n"

	manifest := coleta.Manifest{
		URL:    "https://dadosabertos.saude.gov.br/cnes/tbEstabelecimento.csv",
		SHA256: "abc123",
	}

	var got []Estabelecimento
	err := StreamEstabelecimentosCSV(
		context.Background(),
		strings.NewReader(win1252CSV),
		&manifest,
		func(est Estabelecimento) error {
			got = append(got, est)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamEstabelecimentosCSV error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 records, got %d", len(got))
	}

	first := got[0]
	if first.CodigoCNES != "0012345" {
		t.Fatalf("first.CodigoCNES = %q, want 0012345", first.CodigoCNES)
	}
	if first.CodigoIBGE6 != "355030" || first.CodigoIBGE7 != "" || first.CodigoMunicipio != "355030" {
		t.Fatalf("first IBGE = (%q, %q, %q), want (355030, \"\", 355030)", first.CodigoIBGE6, first.CodigoIBGE7, first.CodigoMunicipio)
	}
	if first.NomeFantasia != "Clínica Médica – Saúde" {
		t.Fatalf("first.NomeFantasia = %q, want Windows-1252 decoded UTF-8", first.NomeFantasia)
	}
	if first.SiglaUF != "SP" || first.CodigoUF != "35" {
		t.Fatalf("first UF = (%q, %q), want (35, SP)", first.CodigoUF, first.SiglaUF)
	}
	if first.SourceURL != manifest.URL || first.SourceRecord != "csv:line:3" {
		t.Fatalf("first provenance = (%q, %q)", first.SourceURL, first.SourceRecord)
	}
	if first.Manifest == nil || first.Manifest.SHA256 != "abc123" {
		t.Fatalf("first.Manifest = %+v", first.Manifest)
	}

	second := got[1]
	if second.CodigoIBGE6 != "355030" || second.CodigoIBGE7 != "3550308" {
		t.Fatalf("second IBGE = (%q, %q), want (355030, 3550308)", second.CodigoIBGE6, second.CodigoIBGE7)
	}
	if second.CodigoUF != "35" || second.SiglaUF != "SP" {
		t.Fatalf("second UF inferred = (%q, %q), want (35, SP)", second.CodigoUF, second.SiglaUF)
	}
}

func TestFetchEstabelecimentosCSV_WithColetatestAndUTF8BOMComma(t *testing.T) {
	csvBody := "\xef\xbb\xbfcodigo_cnes,codigo_municipio,codigo_uf,numero_cnpj,nome_fantasia\n" +
		"2077485,3550308,35,46395000000139,\"UBS, SÃO PAULO\"\n"

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dataset/cnes.csv": {
			Body:        []byte(csvBody),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"cnes-csv-v1"`,
		},
	})

	hc := newTestColetaClient(t, coleta.WithReuseCache(true))
	client := NewClient(hc, WithBaseURL(srv.URL))

	var records []Estabelecimento
	manifest, err := client.FetchEstabelecimentosCSV(
		context.Background(),
		srv.URL+"/dataset/cnes.csv",
		coleta.FetchOptions{License: "CC BY 4.0"},
		func(est Estabelecimento) error {
			records = append(records, est)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("FetchEstabelecimentosCSV error: %v", err)
	}
	if manifest.SHA256 == "" || manifest.License != "CC BY 4.0" || manifest.CacheReused {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].NomeFantasia != "UBS, SÃO PAULO" {
		t.Fatalf("NomeFantasia = %q", records[0].NomeFantasia)
	}
	if records[0].CodigoIBGE6 != "355030" || records[0].CodigoIBGE7 != "3550308" {
		t.Fatalf("IBGE = (%q, %q)", records[0].CodigoIBGE6, records[0].CodigoIBGE7)
	}

	// Second call reuses cache via coleta.Client.
	var cachedRecords []Estabelecimento
	manifest2, err := client.FetchEstabelecimentosCSV(
		context.Background(),
		srv.URL+"/dataset/cnes.csv",
		coleta.FetchOptions{},
		func(est Estabelecimento) error {
			cachedRecords = append(cachedRecords, est)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("cached FetchEstabelecimentosCSV error: %v", err)
	}
	if !manifest2.CacheReused || manifest2.SHA256 != manifest.SHA256 {
		t.Fatalf("expected cache reuse manifest, got %+v", manifest2)
	}
	if len(cachedRecords) != 1 {
		t.Fatalf("expected 1 cached record, got %d", len(cachedRecords))
	}
}

func TestCSVReaderDirectAndErrors(t *testing.T) {
	if _, err := NewCSVReader(nil); !errors.Is(err, ErrEmptyCSV) {
		t.Fatalf("NewCSVReader(nil) = %v, want ErrEmptyCSV", err)
	}
	if _, err := NewCSVReader(strings.NewReader("   \n\r\n")); !errors.Is(err, ErrEmptyCSV) {
		t.Fatalf("NewCSVReader(blank) = %v, want ErrEmptyCSV", err)
	}

	m := coleta.Manifest{URL: "https://example.invalid/cnes.csv", SHA256: "deadbeef"}
	r, err := NewCSVReader(
		strings.NewReader("CO_CNES;NO_FANTASIA\n2077485;A, B\n"),
		WithDelimiter(';'),
		WithManifest(m),
	)
	if err != nil {
		t.Fatalf("NewCSVReader error: %v", err)
	}
	if r.Delimiter() != ';' {
		t.Fatalf("Delimiter = %q, want ';'", r.Delimiter())
	}
	if hdr := r.Header(); len(hdr) != 2 || hdr[0] != "CO_CNES" {
		t.Fatalf("Header = %v", hdr)
	}
	if gotM := r.Manifest(); gotM == nil || gotM.SHA256 != "deadbeef" {
		t.Fatalf("Manifest = %+v", gotM)
	}

	row, err := r.Next()
	if err != nil {
		t.Fatalf("Next error: %v", err)
	}
	if row.Get("co_cnes") != "2077485" || row.Map()["NO_FANTASIA"] != "A, B" {
		t.Fatalf("unexpected row values: %+v", row.Map())
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, got %v", err)
	}

	// Callback error and context cancellation propagation.
	sentinel := errors.New("stop")
	err = StreamEstabelecimentosCSV(
		context.Background(),
		strings.NewReader("CO_CNES;CODUFMUN\n2077485;355030\n"),
		nil,
		func(Estabelecimento) error { return sentinel },
	)
	if !errors.Is(err, sentinel) {
		t.Fatalf("callback error = %v, want sentinel", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = StreamEstabelecimentosCSV(
		ctx,
		strings.NewReader("CO_CNES;CODUFMUN\n2077485;355030\n"),
		nil,
		func(Estabelecimento) error { return nil },
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ctx err = %v, want context.Canceled", err)
	}
}
