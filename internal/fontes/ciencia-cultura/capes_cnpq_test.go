package cienciacultura

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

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

func TestParseCAPESProgramasCSVStreaming(t *testing.T) {
	csvUTF8 := "AN_BASE;CD_PROGRAMA_IES;NM_PROGRAMA_IES;SG_ENTIDADE_ENSINO;NM_ENTIDADE_ENSINO;NR_CNPJ_IES;SG_UF_PROGRAMA;NM_MUNICIPIO_PROGRAMA_IES;CD_MUNICIPIO_PROGRAMA_IES;NM_GRANDE_AREA_CONHECIMENTO;NM_AREA_AVALIACAO;NM_MODALIDADE_PROGRAMA;NM_GRAU_PROGRAMA;CD_CONCEITO_PROGRAMA;DS_DEPENDENCIA_ADMINISTRATIVA;CD_SITUACAO_PROGRAMA\n" +
		"2023;33002010001P0;Ciência da Computação;USP;Universidade de São Paulo;63.025.530/0001-04;sp;São Paulo;3550308;Ciências Exatas e da Terra;Ciência da Computação;Acadêmico;Mestrado/Doutorado;7;Pública Estadual;EM FUNCIONAMENTO\n" +
		"2023;31001017001P1;História Social;UFRJ;Universidade Federal do Rio de Janeiro;-;RJ;Rio de Janeiro;3304557;Ciências Humanas;História;Acadêmico;Doutorado;6;Pública Federal;EM FUNCIONAMENTO\n"

	// Encode as ISO-8859-1 to exercise automatic encoding detection.
	latin1Bytes := toLatin1(csvUTF8)
	manifest := coleta.Manifest{
		URL:        "https://dadosabertos.capes.gov.br/programas_2023.csv",
		HTTPStatus: http.StatusOK,
		SHA256:     "abc123",
	}

	var got []ProgramaCAPES
	err := ParseProgramasCAPESCSV(bytes.NewReader(latin1Bytes), ParseOptions{
		Manifest: &manifest,
		Arquivo:  "programas_2023.csv",
	}, func(p ProgramaCAPES) error {
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("ParseProgramasCAPESCSV failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d programs, want 2", len(got))
	}
	if got[0].CodigoPrograma != "33002010001P0" || got[0].NomePrograma != "Ciência da Computação" || got[0].UF != "SP" {
		t.Fatalf("unexpected program[0]: %+v", got[0])
	}
	if got[0].CNPJIES != "63025530000104" || got[0].CodigoIBGE != "3550308" || got[0].Conceito != "7" {
		t.Fatalf("unexpected normalized program[0] fields: %+v", got[0])
	}
	if got[0].Proveniencia.Manifest == nil || got[0].Proveniencia.Manifest.SHA256 != "abc123" || got[0].Proveniencia.SourceURL != manifest.URL {
		t.Fatalf("provenance not preserved: %+v", got[0].Proveniencia)
	}
	if got[1].CNPJIES != "" {
		t.Fatalf("expected empty CNPJIES for sentinel '-', got %q", got[1].CNPJIES)
	}
}

func TestParseBolsasCSV_CAPESAndCNPq(t *testing.T) {
	t.Run("CAPES semicolon with BOM and masked CPF", func(t *testing.T) {
		csvData := "\xef\xbb\xbfAN_BASE;CD_PROGRAMA_IES;NM_PROGRAMA_IES;NM_MODALIDADE_BOLSA;NM_NIVEL;NM_BOLSISTA;CD_CPF_BOLSISTA;SG_ENTIDADE_ENSINO;NM_ENTIDADE_ENSINO;SG_UF_PROGRAMA;NM_MUNICIPIO_PROGRAMA_IES;QT_MENSALIDADES;CD_MOEDA;VL_PAGO\n" +
			"2024;33002010001P0;Ciência da Computação;Demanda Social;Doutorado;Ana Clara Souza;***.456.789-**;USP;Universidade de São Paulo;SP;São Paulo;12;BRL;R$ 37.200,00\n" +
			"2024;33002010001P0;Ciência da Computação;Demanda Social;Mestrado;Pedro Lima;123.456.789-00;USP;Universidade de São Paulo;SP;São Paulo;6;BRL;12.600,00\n"

		manifest := coleta.Manifest{URL: "https://dadosabertos.capes.gov.br/bolsas_2024.csv", SHA256: "capes-sha"}
		var bolsas []Bolsa
		err := ParseBolsasCSV(strings.NewReader(csvData), ParseOptions{Manifest: &manifest}, func(b Bolsa) error {
			bolsas = append(bolsas, b)
			return nil
		})
		if err != nil {
			t.Fatalf("ParseBolsasCSV failed: %v", err)
		}
		if len(bolsas) != 2 {
			t.Fatalf("got %d bolsas, want 2", len(bolsas))
		}
		if bolsas[0].Fonte != FonteCAPES || !bolsas[0].CPFMascarado || bolsas[0].CPF != "***.456.789-**" {
			t.Fatalf("unexpected masked CPF handling: %+v", bolsas[0])
		}
		if bolsas[0].ValorCents != 3720000 || bolsas[0].QuantidadeMeses != 12 {
			t.Fatalf("unexpected valor/meses: %+v", bolsas[0])
		}
		if bolsas[1].CPFMascarado || bolsas[1].CPF != "12345678900" || bolsas[1].ValorCents != 1260000 {
			t.Fatalf("unexpected unmasked bolsa[1]: %+v", bolsas[1])
		}
		if bolsas[0].Proveniencia.Manifest == nil || bolsas[0].Proveniencia.Manifest.SHA256 != "capes-sha" {
			t.Fatalf("manifest missing in bolsa provenance")
		}
	})

	t.Run("CNPq comma-delimited with accented headers", func(t *testing.T) {
		csvData := "Ano Referência,Processo,Linha de Fomento,Chamada,Modalidade,Nível,Beneficiário,CPF,Instituição Destino,UF,Município,Grande Área,Título Projeto,Data Início,Data Término,Valor Pago\n" +
			"2024,301234/2024-5,Produtividade em Pesquisa,Chamada CNPq 09/2023,PQ,1A,Carlos Mendes,***987654**,Universidade Federal de Minas Gerais,MG,Belo Horizonte,Engenharias,\"Otimização de Redes Elétricas\",2024-03-01,2027-02-28,13200.50\n"

		var bolsas []Bolsa
		err := ParseBolsasCSV(strings.NewReader(csvData), ParseOptions{}, func(b Bolsa) error {
			bolsas = append(bolsas, b)
			return nil
		})
		if err != nil {
			t.Fatalf("ParseBolsasCSV CNPq failed: %v", err)
		}
		if len(bolsas) != 1 {
			t.Fatalf("got %d bolsas, want 1", len(bolsas))
		}
		b := bolsas[0]
		if b.Fonte != FonteCNPq || b.Processo != "301234/2024-5" || b.Nivel != "1A" {
			t.Fatalf("unexpected CNPq bolsa: %+v", b)
		}
		if !b.CPFMascarado || b.ValorCents != 1320050 || b.TituloProjeto != "Otimização de Redes Elétricas" {
			t.Fatalf("unexpected CNPq parsed fields: %+v", b)
		}
	})
}

func TestClientCAPESAndCNPqWithFixtureServer(t *testing.T) {
	programasCSV := "AN_BASE;CD_PROGRAMA_IES;NM_PROGRAMA_IES;SG_ENTIDADE_ENSINO;SG_UF_PROGRAMA;CD_CONCEITO_PROGRAMA\n" +
		"2023;33002010001P0;Ciência da Computação;USP;SP;7\n" +
		"2023;41001010001P2;Agronomia;UEL;PR;5\n"

	bolsasCSV := "ANO_REFERENCIA;NR_PROCESSO;LINHA_FOMENTO;MODALIDADE;NIVEL;BENEFICIARIO;CPF;INSTITUICAO_DESTINO;UF;VALOR_PAGO\n" +
		"2023;140001/2023-1;Doutorado no País;GD;Doutorado;Julia Costa;***111222**;UNICAMP;SP;28800.00\n" +
		"2023;140002/2023-8;Mestrado no País;GM;Mestrado;Lucas Alves;***333444**;UFRGS;RS;15000.00\n"
	bolsasZip := makeZipBytes(t, map[string][]byte{
		"__MACOSX/._ignore.csv": []byte("garbage"),
		"cnpq_bolsas_2023.csv":  []byte(bolsasCSV),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/capes/programas_2023.csv": {
			Body:         []byte(programasCSV),
			ContentType:  "text/csv; charset=utf-8",
			ETag:         `"capes-2023"`,
			LastModified: time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC),
		},
		"/cnpq/bolsas_2023.zip": {
			Body:        bolsasZip,
			ContentType: "application/zip",
			ETag:        `"cnpq-2023"`,
		},
	})

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithReuseCache(true),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient failed: %v", err)
	}
	client := NewClient(hc)

	progRes, err := client.ProgramasCAPES(context.Background(), ProgramasQuery{
		URL: srv.URL + "/capes/programas_2023.csv",
		UF:  "SP",
	})
	if err != nil {
		t.Fatalf("ProgramasCAPES failed: %v", err)
	}
	if len(progRes.Programas) != 1 || progRes.Programas[0].CodigoPrograma != "33002010001P0" {
		t.Fatalf("unexpected filtered programs: %+v", progRes.Programas)
	}
	if progRes.Manifest.SHA256 == "" || progRes.Programas[0].Proveniencia.Manifest == nil {
		t.Fatalf("missing coleta.Manifest provenance")
	}

	// Second request reuses cache cleanly and preserves SHA-256.
	progCached, err := client.ProgramasCAPES(context.Background(), ProgramasQuery{
		URL: srv.URL + "/capes/programas_2023.csv",
	})
	if err != nil {
		t.Fatalf("cached ProgramasCAPES failed: %v", err)
	}
	if !progCached.Manifest.CacheReused || progCached.Manifest.SHA256 != progRes.Manifest.SHA256 || len(progCached.Programas) != 2 {
		t.Fatalf("unexpected cached result: reused=%v len=%d", progCached.Manifest.CacheReused, len(progCached.Programas))
	}

	bolsasRes, err := client.Bolsas(context.Background(), BolsasQuery{
		URL: srv.URL + "/cnpq/bolsas_2023.zip",
		UF:  "SP",
	})
	if err != nil {
		t.Fatalf("Bolsas ZIP failed: %v", err)
	}
	if len(bolsasRes.Bolsas) != 1 || bolsasRes.TotalValorCents != 2880000 {
		t.Fatalf("unexpected ZIP bolsas result: %+v", bolsasRes)
	}
	if bolsasRes.Bolsas[0].Proveniencia.Arquivo != "cnpq_bolsas_2023.csv" || bolsasRes.Bolsas[0].Proveniencia.Manifest.SHA256 == "" {
		t.Fatalf("unexpected ZIP provenance: %+v", bolsasRes.Bolsas[0].Proveniencia)
	}
}

func TestCSVErrorsAndEarlyStop(t *testing.T) {
	if err := ParseBolsasCSV(strings.NewReader(""), ParseOptions{}, func(Bolsa) error { return nil }); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("expected ErrInvalidCSV on empty stream, got %v", err)
	}
	if err := ParseBolsasCSV(strings.NewReader("col1;col2\na;b\n"), ParseOptions{}, func(Bolsa) error { return nil }); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("expected ErrInvalidCSV on missing headers, got %v", err)
	}
	if err := ParseProgramasCAPESCSV(strings.NewReader("col1;col2\na;b\n"), ParseOptions{}, func(ProgramaCAPES) error { return nil }); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("expected ErrInvalidCSV on missing CAPES headers, got %v", err)
	}

	stopErr := errors.New("stop early")
	csvData := "AN_BASE;CD_PROGRAMA_IES;NM_PROGRAMA_IES\n2024;1;Prog A\n2024;2;Prog B\n"
	count := 0
	err := ParseProgramasCAPESCSV(strings.NewReader(csvData), ParseOptions{}, func(ProgramaCAPES) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("expected callback error after 1 row, got count=%d err=%v", count, err)
	}

	client := NewClient(newTestColetaClient(t))
	if _, err := client.Bolsas(context.Background(), BolsasQuery{}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for empty URL, got %v", err)
	}
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{})
	if _, err := client.ProgramasCAPES(context.Background(), ProgramasQuery{URL: srv.URL + "/missing.csv"}); !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("expected ErrPackageUnavailable on 404, got %v", err)
	}
}
