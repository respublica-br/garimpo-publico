package transparenciacgu_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	transparenciacgu "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-cgu"
)

func buildZIP(t *testing.T, entryName string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entryName)
	if err != nil {
		t.Fatalf("zip create %q: %v", entryName, err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatalf("zip write %q: %v", entryName, err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func encodeWin1252(t *testing.T, s string) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, r := range s {
		if r < 0x80 || (r >= 0xA0 && r <= 0xFF) {
			out.WriteByte(byte(r))
			continue
		}
		switch r {
		case 0x2013:
			out.WriteByte(0x96) // en-dash
		case 0x2014:
			out.WriteByte(0x97) // em-dash
		case 0x201C:
			out.WriteByte(0x93)
		case 0x201D:
			out.WriteByte(0x94)
		default:
			t.Fatalf("unsupported rune %q in test win1252 encoder", r)
		}
	}
	return out.Bytes()
}

func TestStreamCEISWin1252AndSnapshotDate(t *testing.T) {
	csvText := "CADASTRO;CÓDIGO DA SANÇÃO;TIPO DE PESSOA;CPF OU CNPJ DO SANCIONADO;NOME DO SANCIONADO;CATEGORIA DA SANÇÃO;DATA INÍCIO SANÇÃO;DATA FINAL SANÇÃO;DATA PUBLICAÇÃO;NÚMERO DO PROCESSO;ÓRGÃO SANCIONADOR;UF ÓRGÃO SANCIONADOR;ESFERA ÓRGÃO SANCIONADOR;FUNDAMENTAÇÃO LEGAL;OBSERVAÇÕES\n" +
		"CEIS;1001;J;12.345.678/0001-90;CONSTRUTORA SÃO JOÃO LTDA – EPP;Inidoneidade;10/01/2025;10/01/2027;12/01/2025;0001/2025;Controladoria-Geral da União;DF;Federal;Lei 14.133/2021;\"Sanção com “aspas”\"\n"

	zipBytes := buildZIP(t, "20250210_CEIS.csv", encodeWin1252(t, csvText))

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/download-de-dados/ceis": {
			Body:        zipBytes,
			ContentType: "application/zip",
		},
		"/download-de-dados/ceis/20250115": {
			Body:        buildZIP(t, "CEIS.csv", encodeWin1252(t, csvText)),
			ContentType: "application/zip",
		},
	})

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithDownloadsBaseURL(srv.URL+"/download-de-dados"),
	)

	var recs []transparenciacgu.CEISRecord
	meta, err := client.StreamCEIS(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.CEISRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCEIS: %v", err)
	}
	if meta.SnapshotDate != "2025-02-10" || meta.RowCount != 1 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if meta.Manifest.SHA256 == "" || meta.Manifest.HTTPStatus != http.StatusOK {
		t.Fatalf("expected valid manifest, got %+v", meta.Manifest)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	r := recs[0]
	if r.CPFCNPJDigits != "12345678000190" {
		t.Fatalf("CPFCNPJDigits=%q, want 12345678000190", r.CPFCNPJDigits)
	}
	if r.Nome != "CONSTRUTORA SÃO JOÃO LTDA – EPP" {
		t.Fatalf("Nome=%q", r.Nome)
	}
	if r.TipoSancao != "Inidoneidade" || r.DataInicioSancao != "10/01/2025" || r.DataFinalSancao != "10/01/2027" {
		t.Fatalf("unexpected sanction details: %+v", r)
	}
	if r.SnapshotDate != "2025-02-10" || r.SourceFile != "20250210_CEIS.csv" {
		t.Fatalf("unexpected snapshot provenance: %+v", r)
	}
	if r.Raw["OBSERVAÇÕES"] != `Sanção com “aspas”` {
		t.Fatalf("unexpected raw OBSERVAÇÕES=%q", r.Raw["OBSERVAÇÕES"])
	}

	// Explicit dated snapshot request.
	var datedRecs []transparenciacgu.CEISRecord
	datedMeta, err := client.StreamCEIS(context.Background(), transparenciacgu.SnapshotOptions{Date: "2025-01-15"}, func(r transparenciacgu.CEISRecord) error {
		datedRecs = append(datedRecs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCEIS dated: %v", err)
	}
	if datedMeta.SnapshotDate != "2025-01-15" || len(datedRecs) != 1 || datedRecs[0].SnapshotDate != "2025-01-15" {
		t.Fatalf("unexpected dated meta=%+v recs=%+v", datedMeta, datedRecs)
	}
}

func TestStreamCNEPCEPIMCEAFAcordos(t *testing.T) {
	cnepCSV := "\xef\xbb\xbfCADASTRO;CÓDIGO DA SANÇÃO;CPF OU CNPJ DO SANCIONADO;NOME DO SANCIONADO;CATEGORIA DA SANÇÃO;VALOR DA MULTA;DATA INÍCIO SANÇÃO\n" +
		"CNEP;2002;98.765.432/0001-10;EMPRESA ALFA SA;Multa Lei Anticorrupção;1.500.000,75;05/03/2025\n"

	cepimCSV := "CNPJ ENTIDADE;NOME ENTIDADE;NÚMERO CONVÊNIO;ÓRGÃO CONCEDENTE;MOTIVO DO IMPEDIMENTO\n" +
		"11.222.333/0001-44;INSTITUTO BETA;889900;Ministério da Saúde;Omissão no dever de prestar contas\n"

	ceafCSV := "CADASTRO;CÓDIGO DA SANÇÃO;CPF;NOME;CATEGORIA DA SANÇÃO;DATA PUBLICAÇÃO;ÓRGÃO DE LOTAÇÃO;UF DE LOTAÇÃO\n" +
		"CEAF;3003;***.456.789-**;FULANO DE TAL;Demissão;20/02/2025;Ministério da Fazenda;DF\n"

	acordosCSV := "ID DO ACORDO;CNPJ DO SANCIONADO;RAZÃO SOCIAL;SITUAÇÃO DO ACORDO;DATA DE INÍCIO DO ACORDO;DATA DE FIM DO ACORDO;ÓRGÃO RESPONSÁVEL\n" +
		"44;55.666.777/0001-88;EMPRESA GAMA SA;Em Execução;01/01/2024;01/01/2029;CGU\n"

	lastMod := time.Date(2025, 3, 2, 12, 0, 0, 0, time.UTC)
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dl/cnep": {
			Body:         buildZIP(t, "CNEP.csv", []byte(cnepCSV)),
			LastModified: lastMod,
		},
		"/dl/cepim": {
			Body: buildZIP(t, "20250303_CEPIM.csv", []byte(cepimCSV)),
		},
		"/dl/ceaf": {
			Body: buildZIP(t, "20250304_CEAF.csv", []byte(ceafCSV)),
		},
		"/dl/acordos-leniencia": {
			Body: []byte(acordosCSV), // also verify direct CSV fallback
		},
	})

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithDownloadsBaseURL(srv.URL+"/dl"),
		transparenciacgu.WithClock(func() time.Time {
			return time.Date(2025, 3, 5, 0, 0, 0, 0, time.UTC)
		}),
	)

	var cnep []transparenciacgu.CNEPRecord
	cnepMeta, err := client.StreamCNEP(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.CNEPRecord) error {
		cnep = append(cnep, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCNEP: %v", err)
	}
	if cnepMeta.SnapshotDate != "2025-03-02" {
		t.Fatalf("CNEP SnapshotDate=%q, want 2025-03-02 (from Last-Modified)", cnepMeta.SnapshotDate)
	}
	if len(cnep) != 1 || !cnep[0].ValorMulta.Valid || cnep[0].ValorMulta.Cents != 150000075 || cnep[0].ValorMulta.Raw != "1.500.000,75" {
		t.Fatalf("unexpected CNEP record: %+v", cnep)
	}

	var cepim []transparenciacgu.CEPIMRecord
	if _, err := client.StreamCEPIM(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.CEPIMRecord) error {
		cepim = append(cepim, r)
		return nil
	}); err != nil {
		t.Fatalf("StreamCEPIM: %v", err)
	}
	if len(cepim) != 1 || cepim[0].CNPJEntidadeDigits != "11222333000144" || cepim[0].NumeroConvenio != "889900" {
		t.Fatalf("unexpected CEPIM record: %+v", cepim)
	}

	var ceaf []transparenciacgu.CEAFRecord
	if _, err := client.StreamCEAF(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.CEAFRecord) error {
		ceaf = append(ceaf, r)
		return nil
	}); err != nil {
		t.Fatalf("StreamCEAF: %v", err)
	}
	if len(ceaf) != 1 || ceaf[0].CPF != "***.456.789-**" || ceaf[0].TipoPunicao != "Demissão" {
		t.Fatalf("unexpected CEAF record: %+v", ceaf)
	}

	var acordos []transparenciacgu.AcordoLenienciaRecord
	acordosMeta, err := client.StreamAcordosLeniencia(context.Background(), transparenciacgu.SnapshotOptions{}, func(r transparenciacgu.AcordoLenienciaRecord) error {
		acordos = append(acordos, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAcordosLeniencia: %v", err)
	}
	if acordosMeta.SnapshotDate != "2025-03-05" {
		t.Fatalf("Acordos SnapshotDate=%q, want 2025-03-05 (from clock)", acordosMeta.SnapshotDate)
	}
	if len(acordos) != 1 || acordos[0].CNPJDigits != "55666777000188" || acordos[0].IDAcordo != "44" {
		t.Fatalf("unexpected Acordos record: %+v", acordos)
	}
}

func TestStreamBulkContractErrors(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dl/ceis": {
			Body: []byte(`<!doctype html><html><body>Access Denied</body></html>`),
		},
		"/dl/cnep": {
			Body: buildZIP(t, "readme.txt", []byte("no csv here")),
		},
		"/dl/cepim": {
			Body: buildZIP(t, "wrong.csv", []byte("COLUNA_A;COLUNA_B\n1;2\n")),
		},
		"/dl/ceaf": {
			Body: []byte("PK\x03\x04corrupted"),
		},
	})

	client := transparenciacgu.New(
		newTestColetaClient(t),
		transparenciacgu.WithDownloadsBaseURL(srv.URL+"/dl"),
	)

	if _, err := client.StreamCEIS(context.Background(), transparenciacgu.SnapshotOptions{}, func(transparenciacgu.CEISRecord) error { return nil }); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("HTML-with-200 got err=%v, want ErrUnexpectedHTML", err)
	}
	if _, err := client.StreamCNEP(context.Background(), transparenciacgu.SnapshotOptions{}, func(transparenciacgu.CNEPRecord) error { return nil }); !errors.Is(err, transparenciacgu.ErrUnexpectedCSVContract) {
		t.Fatalf("ZIP without CSV got err=%v, want ErrUnexpectedCSVContract", err)
	}
	if _, err := client.StreamCEPIM(context.Background(), transparenciacgu.SnapshotOptions{}, func(transparenciacgu.CEPIMRecord) error { return nil }); !errors.Is(err, transparenciacgu.ErrUnexpectedCSVContract) {
		t.Fatalf("Missing headers got err=%v, want ErrUnexpectedCSVContract", err)
	}
	if _, err := client.StreamCEAF(context.Background(), transparenciacgu.SnapshotOptions{}, func(transparenciacgu.CEAFRecord) error { return nil }); !errors.Is(err, transparenciacgu.ErrUnexpectedCSVContract) {
		t.Fatalf("Corrupt ZIP got err=%v, want ErrUnexpectedCSVContract", err)
	}
	if _, err := client.StreamCEIS(context.Background(), transparenciacgu.SnapshotOptions{}, nil); !errors.Is(err, transparenciacgu.ErrInvalidParams) {
		t.Fatalf("Nil callback got err=%v, want ErrInvalidParams", err)
	}
}
