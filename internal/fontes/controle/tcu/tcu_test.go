package tcu_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/tcu"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(0),
		coleta.WithMaxDelay(0),
		coleta.WithMaxAttempts(2),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func makeZIPBytes(t *testing.T, files map[string][]byte) []byte {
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

func assertManifestOK(t *testing.T, m coleta.Manifest) {
	t.Helper()
	if m.URL == "" {
		t.Fatal("manifest URL is empty")
	}
	if m.HTTPStatus != http.StatusOK {
		t.Fatalf("manifest HTTPStatus = %d, want 200", m.HTTPStatus)
	}
	if m.SHA256 == "" {
		t.Fatal("manifest SHA256 is empty")
	}
	if m.FetchedAt == "" {
		t.Fatal("manifest FetchedAt is empty")
	}
}

func TestJurisprudenciaStreamingAndParsing(t *testing.T) {
	acordaosCSV := "\xef\xbb\xbfKEY|TIPO|TITULO|NUMACORDAO|ANOACORDAO|COLEGIADO|NUMATA|DATASESSAO|NUMPROCESSO|TIPOPROCESSO|RELATOR|SITUACAO|UNIDADE|ENTIDADE|INTERESSADOS|SUMARIO|ACORDAO|RELATORIO|VOTO|QUORUM\n" +
		"ACORDAO-COMPLETO-2024-100|ACÓRDÃO|Acórdão 100/2024|100|2024|Plenário|5/2024|14/02/2024|012.345/2023-6|Representação|Ministro A|Apreciado|SecexTCE|Órgão X|Empresa Y|\"Sumário com\nquebra de linha\"|Vistos, relatados...|Relatório...|Voto...|Ministro A e B\n"

	// Latin-1 encoded Jurisprudência Selecionada with semicolon delimiter.
	jurSelLatin1 := []byte("KEY;NUMACORDAO;ANOACORDAO;COLEGIADO;DATASESSAO;RELATOR;NUMPROCESSO;TIPOPROCESSO;AREA;TEMA;SUBTEMA;INDEXACAO;ENUNCIADO;EXCERTO;REFERENCIALEGAL;PUBLICACAO\n" +
		"JUR-1;200;2024;Primeira C\xe2mara;20/03/2024;Ministro B;001.222/2024-0;Auditoria;Licita\xe7\xe3o;Preg\xe3o;Habilita\xe7\xe3o;Edital;Enunciado de teste;Excerto de teste;Lei 14.133/2021;Boletim 500\n")

	sumulasCSV := "KEY;NUMERO;TITULO;ENUNCIADO;DATA;VIGENTE;AREA;TEMA;SUBTEMA;INDEXACAO;REFERENCIALEGAL;PRECEDENTES\n" +
		"SUM-250;250;Súmula 250;Contratação direta exige justificativa.;26/05/2010;Sim;Licitação;Dispensa;Justificativa;Preço;Lei 8.666/1993;Acórdão 1/2009\n" +
		"SUM-100;100;Súmula 100;Texto revogado.;10/10/1976;Não;Pessoal;Aposentadoria;Proventos;Revogada;CF/1967;Acórdão 2/1975\n"

	respostasCSV := "KEY|NUMACORDAO|ANOACORDAO|COLEGIADO|DATASESSAO|RELATOR|NUMPROCESSO|CONSULENTE|AREA|TEMA|SUBTEMA|INDEXACAO|ENUNCIADO|EXCERTO\n" +
		"CONS-1|350|2024|Plenário|15/05/2024|Ministro C;009.888/2024-1|Ministério da Fazenda|Finanças Públicas|Orçamento|Restos a pagar|LDO|Resposta à consulta sobre empenho.|Excerto da consulta\n"
	// Fix semicolon typo inside pipe-delimited row above:
	respostasCSV = "KEY|NUMACORDAO|ANOACORDAO|COLEGIADO|DATASESSAO|RELATOR|NUMPROCESSO|CONSULENTE|AREA|TEMA|SUBTEMA|INDEXACAO|ENUNCIADO|EXCERTO\n" +
		"CONS-1|350|2024|Plenário|15/05/2024|Ministro C|009.888/2024-1|Ministério da Fazenda|Finanças Públicas|Orçamento|Restos a pagar|LDO|Resposta à consulta sobre empenho.|Excerto da consulta\n"

	respostasZIP := makeZIPBytes(t, map[string][]byte{
		"resposta-consulta-2024.csv": []byte(respostasCSV),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/acordao/acordao-completo-2024.csv":                              {Body: []byte(acordaosCSV), ContentType: "text/csv"},
		"/jurisprudencia-selecionada/jurisprudencia-selecionada-2024.csv": {Body: jurSelLatin1, ContentType: "text/csv"},
		"/sumula/sumula.csv":                            {Body: []byte(sumulasCSV), ContentType: "text/csv"},
		"/resposta-consulta/resposta-consulta-2024.csv": {Body: respostasZIP, ContentType: "application/zip"},
	})

	client := tcu.NewClient(newTestColetaClient(t), tcu.WithBaseURL(srv.URL))
	ctx := context.Background()

	var acordaos []tcu.Acordao
	m1, err := client.StreamAcordaos(ctx, 2024, func(a tcu.Acordao) error {
		acordaos = append(acordaos, a)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAcordaos: %v", err)
	}
	assertManifestOK(t, m1)
	if len(acordaos) != 1 {
		t.Fatalf("got %d acordaos, want 1", len(acordaos))
	}
	if acordaos[0].Key != "ACORDAO-COMPLETO-2024-100" || acordaos[0].AnoAcordao != 2024 || acordaos[0].Year != 2024 {
		t.Fatalf("unexpected acordao: %+v", acordaos[0])
	}
	if !strings.Contains(acordaos[0].Sumario, "\n") {
		t.Fatalf("expected multiline sumario preserved, got %q", acordaos[0].Sumario)
	}
	if acordaos[0].SourceURL == "" || acordaos[0].SourceRecord != "ACORDAO-COMPLETO-2024-100" {
		t.Fatalf("missing provenance on acordao: %+v", acordaos[0])
	}

	var jurSel []tcu.JurisprudenciaSelecionada
	m2, err := client.StreamJurisprudenciaSelecionada(ctx, 2024, func(j tcu.JurisprudenciaSelecionada) error {
		jurSel = append(jurSel, j)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamJurisprudenciaSelecionada: %v", err)
	}
	assertManifestOK(t, m2)
	if len(jurSel) != 1 || jurSel[0].Colegiado != "Primeira Câmara" || jurSel[0].Area != "Licitação" {
		t.Fatalf("unexpected jurisprudencia selecionada: %+v", jurSel)
	}

	var sumulas []tcu.Sumula
	m3, err := client.StreamSumulas(ctx, 0, func(s tcu.Sumula) error {
		sumulas = append(sumulas, s)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamSumulas: %v", err)
	}
	assertManifestOK(t, m3)
	if len(sumulas) != 2 {
		t.Fatalf("got %d sumulas, want 2", len(sumulas))
	}
	if !sumulas[0].Vigente || sumulas[1].Vigente {
		t.Fatalf("unexpected Vigente flags: [0]=%v [1]=%v", sumulas[0].Vigente, sumulas[1].Vigente)
	}

	var respostas []tcu.RespostaConsulta
	m4, err := client.StreamRespostasConsultas(ctx, 2024, func(rc tcu.RespostaConsulta) error {
		respostas = append(respostas, rc)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRespostasConsultas: %v", err)
	}
	assertManifestOK(t, m4)
	if len(respostas) != 1 || respostas[0].Consulente != "Ministério da Fazenda" {
		t.Fatalf("unexpected respostas: %+v", respostas)
	}

	// Direct io.Reader parsing test.
	var directSumulas []tcu.Sumula
	if err := tcu.ParseSumulas(strings.NewReader(sumulasCSV), func(s tcu.Sumula) error {
		directSumulas = append(directSumulas, s)
		return nil
	}); err != nil {
		t.Fatalf("ParseSumulas: %v", err)
	}
	if len(directSumulas) != 2 || directSumulas[0].Numero != "250" {
		t.Fatalf("unexpected direct sumulas: %+v", directSumulas)
	}
}

func TestSancoesEstritamenteSeparadas(t *testing.T) {
	inidoneosCSV := "CPF_CNPJ;NOME;UF;PROCESSO;DELIBERACAO;DATA_TRANSITO_JULGADO;DATA_INICIO;DATA_FINAL;OBSERVACAO\n" +
		"12.345.678/0001-90;EMPRESA ALFA LTDA;SP;010.001/2023-1;Acórdão 100/2024-Plenário;01/03/2024;05/03/2024;05/03/2029;Fraude à licitação\n" +
		"98.765.432/0001-10;EMPRESA BETA SA;RJ;020.002/2023-2;Acórdão 200/2024-Plenário;10/04/2024;15/04/2024;15/04/2027;Conluio\n"

	inabilitadosCSV := "CPF;NOME;UF;PROCESSO;DELIBERACAO;DATA_TRANSITO_JULGADO;DATA_INICIO;DATA_FINAL;OBSERVACAO\n" +
		"***.111.222-**;FULANO DE TAL;MG;030.003/2022-3;Acórdão 300/2024-Plenário;20/05/2024;25/05/2024;25/05/2032;Art. 60 Lei 8.443/92\n"

	cadirregJSON := `{
		"dataGeracao": "2024-06-01T12:00:00Z",
		"registros": [
			{
				"cpfCnpj": "***.333.444-**",
				"nome": "BELTRANO DA SILVA",
				"uf": "BA",
				"municipio": "Salvador",
				"cargoFuncao": "Prefeito",
				"entidade": "Prefeitura Municipal",
				"processo": "040.004/2021-4",
				"deliberacao": "Acórdão 400/2024-1ª Câmara",
				"dataJulgamento": "10/02/2024",
				"dataTransitoJulgado": "01/04/2024",
				"dataFinal": "01/04/2032",
				"situacao": "Ativa"
			}
		]
	}`

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados-abertos/licitantes-inidoneos.csv": {Body: []byte(inidoneosCSV), ContentType: "text/csv"},
		"/dados-abertos/inabilitados.csv":         {Body: []byte(inabilitadosCSV), ContentType: "text/csv"},
		"/dados-abertos/contas-irregulares.csv":   {Body: []byte(cadirregJSON), ContentType: "application/json"},
	})

	client := tcu.NewClient(newTestColetaClient(t), tcu.WithBaseURL(srv.URL))
	ctx := context.Background()

	inidoneos, m1, err := client.LicitantesInidoneos(ctx, tcu.LicitantesInidoneosParams{
		CPFCNPJ: "12345678000190",
	})
	if err != nil {
		t.Fatalf("LicitantesInidoneos: %v", err)
	}
	assertManifestOK(t, m1)
	if len(inidoneos) != 1 || inidoneos[0].Nome != "EMPRESA ALFA LTDA" {
		t.Fatalf("unexpected inidoneos: %+v", inidoneos)
	}
	if inidoneos[0].SnapshotAt != m1.FetchedAt || inidoneos[0].SourceURL == "" {
		t.Fatalf("missing snapshot/provenance on inidoneo: %+v", inidoneos[0])
	}

	inabilitados, m2, err := client.Inabilitados(ctx, tcu.InabilitadosParams{UF: "MG"})
	if err != nil {
		t.Fatalf("Inabilitados: %v", err)
	}
	assertManifestOK(t, m2)
	if len(inabilitados) != 1 || inabilitados[0].CPF != "***.111.222-**" {
		t.Fatalf("unexpected inabilitados: %+v", inabilitados)
	}
	if inabilitados[0].SnapshotAt != m2.FetchedAt {
		t.Fatalf("SnapshotAt mismatch: got %q want %q", inabilitados[0].SnapshotAt, m2.FetchedAt)
	}

	contas, m3, err := client.ContasIrregulares(ctx, tcu.ContasIrregularesParams{Nome: "BELTRANO"})
	if err != nil {
		t.Fatalf("ContasIrregulares: %v", err)
	}
	assertManifestOK(t, m3)
	if len(contas) != 1 || contas[0].CargoFuncao != "Prefeito" || contas[0].Municipio != "Salvador" {
		t.Fatalf("unexpected contas irregulares: %+v", contas)
	}
	if contas[0].SnapshotAt != "2024-06-01T12:00:00Z" {
		t.Fatalf("expected snapshot from JSON dataGeracao, got %q", contas[0].SnapshotAt)
	}

	// Direct io.Reader parsing for each registry.
	var parsedInidoneos []tcu.LicitanteInidoneo
	if err := tcu.ParseLicitantesInidoneos(strings.NewReader(inidoneosCSV), func(item tcu.LicitanteInidoneo) error {
		parsedInidoneos = append(parsedInidoneos, item)
		return nil
	}); err != nil {
		t.Fatalf("ParseLicitantesInidoneos: %v", err)
	}
	if len(parsedInidoneos) != 2 {
		t.Fatalf("got %d parsed inidoneos, want 2", len(parsedInidoneos))
	}

	var parsedContas []tcu.ContaIrregular
	if err := tcu.ParseContasIrregulares(strings.NewReader(cadirregJSON), func(item tcu.ContaIrregular) error {
		parsedContas = append(parsedContas, item)
		return nil
	}); err != nil {
		t.Fatalf("ParseContasIrregulares: %v", err)
	}
	if len(parsedContas) != 1 || parsedContas[0].Entidade != "Prefeitura Municipal" {
		t.Fatalf("unexpected parsed contas: %+v", parsedContas)
	}
}

func TestErrorsAndEarlyStop(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/sumula/sumula.csv": {Body: []byte("KEY;NUMERO;ENUNCIADO;VIGENTE\nS1;1;Texto 1;Sim\nS2;2;Texto 2;Sim\n")},
	})

	nilClient := tcu.NewClient(nil)
	if _, err := nilClient.StreamAcordaos(context.Background(), 2024, func(tcu.Acordao) error { return nil }); !errors.Is(err, tcu.ErrNilClient) {
		t.Fatalf("got err=%v, want ErrNilClient", err)
	}

	client := tcu.NewClient(newTestColetaClient(t), tcu.WithBaseURL(srv.URL))

	if _, err := client.StreamAcordaos(context.Background(), 0, func(tcu.Acordao) error { return nil }); !errors.Is(err, tcu.ErrInvalidYear) {
		t.Fatalf("got err=%v, want ErrInvalidYear", err)
	}
	if _, err := client.StreamSumulas(context.Background(), 0, nil); !errors.Is(err, tcu.ErrNilCallback) {
		t.Fatalf("got err=%v, want ErrNilCallback", err)
	}
	if _, err := client.StreamAcordaos(context.Background(), 1999, func(tcu.Acordao) error { return nil }); !errors.Is(err, tcu.ErrPackageUnavailable) {
		t.Fatalf("got err=%v, want ErrPackageUnavailable", err)
	}

	stopErr := errors.New("stop early")
	count := 0
	_, err := client.StreamSumulas(context.Background(), 0, func(tcu.Sumula) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("got err=%v count=%d, want stopErr and count=1", err, count)
	}
}
