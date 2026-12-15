package dou_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/dou"
)

const sampleINLABSXML = `<?xml version="1.0" encoding="UTF-8"?>
<xml>
  <article id="9001" name="PORTARIA_123" idOficio="5501" pubName="DO3" artType="Extrato de Contrato" pubDate="14/12/2026" artCategory="Ministério da Fazenda/Secretaria Especial" numberPage="42" pdfPage="https://www.in.gov.br/web/dou/-/extrato-9001" editionNumber="235" idMateria="88001">
    <body>
      <Identifica><![CDATA[EXTRATO DE CONTRATO Nº 42/2026 - UASG 170010]]></Identifica>
      <Data><![CDATA[13 de dezembro de 2026]]></Data>
      <Ementa><![CDATA[Contratação de serviços de auditoria.]]></Ementa>
      <Titulo><![CDATA[Extrato de Contrato]]></Titulo>
      <SubTitulo><![CDATA[Pregão Eletrônico nº 10/2026]]></SubTitulo>
      <Texto><![CDATA[<p class="identifica">EXTRATO DE CONTRATO Nº 42/2026 - UASG 170010</p><p>Processo nº 19973.100200/2026-11. CONTRATANTE: União Federal, CNPJ 00.394.460/0001-41.</p><p>CONTRATADA: <b>Alfa</b> Tecnologia Ltda, CNPJ nº 12.345.678/0001-90 e filial 12.345.678/0002-70 (repetida 12.345.678/0001-90).<br/>Valor: R$ 150.000,00 &amp; vigência de 12 meses.</p>]]></Texto>
    </body>
  </article>
</xml>`

const sampleMultiArticleElementXML = `<?xml version="1.0" encoding="UTF-8"?>
<articles>
  <article>
    <id>101</id>
    <pubName>DO1</pubName>
    <pubDate>2026-12-14</pubDate>
    <editionNumber>235</editionNumber>
    <numberPage>1</numberPage>
    <artCategory>Atos do Poder Executivo</artCategory>
    <artType>Decreto</artType>
    <Texto><p class="identifica">DECRETO Nº 12.000, DE 14 DE DEZEMBRO DE 2026</p><p>Dispõe sobre transparência (CNPJ 98765432000110).</p></Texto>
  </article>
  <article>
    <id>102</id>
    <pubName>DO2</pubName>
    <pubDate>14/12/2026</pubDate>
    <editionNumber>235</editionNumber>
    <numberPage>7</numberPage>
    <artCategory>Ministério da Saúde</artCategory>
    <artType>Portaria</artType>
    <Identifica>PORTARIA Nº 99, DE 14 DE DEZEMBRO DE 2026</Identifica>
    <Texto><![CDATA[<p>Nomear servidora para cargo em comissão.</p>]]></Texto>
  </article>
</articles>`

func buildTestZIP(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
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

func TestParseXML_INLABSAttributesAndCDATA(t *testing.T) {
	articles, err := dou.ParseXMLAll(strings.NewReader(sampleINLABSXML))
	if err != nil {
		t.Fatalf("ParseXMLAll failed: %v", err)
	}
	if len(articles) != 1 {
		t.Fatalf("expected 1 article, got %d", len(articles))
	}

	a := articles[0]
	if a.ID != "9001" || a.IDOficio != "5501" || a.IDMateria != "88001" {
		t.Errorf("unexpected IDs: %+v", a)
	}
	if a.Section != dou.SectionDO3 {
		t.Errorf("Section = %q, want DO3", a.Section)
	}
	if a.PubDate != "2026-12-14" {
		t.Errorf("PubDate = %q, want 2026-12-14", a.PubDate)
	}
	if a.Edition != "235" || a.Page != "42" {
		t.Errorf("Edition/Page = %q/%q, want 235/42", a.Edition, a.Page)
	}
	if a.Organ != "Ministério da Fazenda/Secretaria Especial" {
		t.Errorf("Organ = %q", a.Organ)
	}
	if a.ActType != "Extrato de Contrato" {
		t.Errorf("ActType = %q", a.ActType)
	}
	if a.Identifica != "EXTRATO DE CONTRATO Nº 42/2026 - UASG 170010" {
		t.Errorf("Identifica = %q", a.Identifica)
	}
	if a.ActDate != "13 de dezembro de 2026" {
		t.Errorf("ActDate = %q", a.ActDate)
	}
	if a.Ementa != "Contratação de serviços de auditoria." {
		t.Errorf("Ementa = %q", a.Ementa)
	}
	if a.Title != "Extrato de Contrato" || a.Subtitle != "Pregão Eletrônico nº 10/2026" {
		t.Errorf("Title/Subtitle = %q / %q", a.Title, a.Subtitle)
	}
	if !strings.Contains(a.BodyHTML, `<p class="identifica">`) {
		t.Errorf("BodyHTML should preserve raw HTML, got %q", a.BodyHTML)
	}
	if strings.Contains(a.BodyText, "<p") || strings.Contains(a.BodyText, "&amp;") {
		t.Errorf("BodyText should be clean plain text, got %q", a.BodyText)
	}
	if !strings.Contains(a.BodyText, "Alfa Tecnologia Ltda") {
		t.Errorf("BodyText should preserve inline words cleanly, got %q", a.BodyText)
	}
	if !strings.Contains(a.BodyText, "R$ 150.000,00 & vigência de 12 meses.") {
		t.Errorf("BodyText should decode HTML entities, got %q", a.BodyText)
	}

	wantCNPJs := []string{"00394460000141", "12345678000190", "12345678000270"}
	if len(a.CNPJs) != len(wantCNPJs) {
		t.Fatalf("CNPJs = %v, want %v", a.CNPJs, wantCNPJs)
	}
	for i := range wantCNPJs {
		if a.CNPJs[i] != wantCNPJs[i] {
			t.Errorf("CNPJs[%d] = %q, want %q", i, a.CNPJs[i], wantCNPJs[i])
		}
	}
}

func TestParseXML_ElementFallbackAndStreamingAbort(t *testing.T) {
	articles, err := dou.ParseXMLAll(strings.NewReader(sampleMultiArticleElementXML))
	if err != nil {
		t.Fatalf("ParseXMLAll failed: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("expected 2 articles, got %d", len(articles))
	}

	if articles[0].Section != dou.SectionDO1 || articles[0].PubDate != "2026-12-14" {
		t.Errorf("article 0 metadata = %+v", articles[0])
	}
	if articles[0].Identifica != "DECRETO Nº 12.000, DE 14 DE DEZEMBRO DE 2026" {
		t.Errorf("article 0 identifica fallback = %q", articles[0].Identifica)
	}
	if len(articles[0].CNPJs) != 1 || articles[0].CNPJs[0] != "98765432000110" {
		t.Errorf("article 0 CNPJs = %v", articles[0].CNPJs)
	}
	if articles[1].Section != dou.SectionDO2 || articles[1].Page != "7" {
		t.Errorf("article 1 metadata = %+v", articles[1])
	}

	stopErr := errors.New("stop early")
	seen := 0
	err = dou.ParseXML(strings.NewReader(sampleMultiArticleElementXML), func(a dou.Article) error {
		seen++
		return stopErr
	})
	if !errors.Is(err, stopErr) {
		t.Fatalf("expected stopErr, got %v", err)
	}
	if seen != 1 {
		t.Fatalf("expected streaming to stop after 1 article, saw %d", seen)
	}
}

func TestParseXML_ISO88591AndErrors(t *testing.T) {
	// ISO-8859-1 bytes for: "Portaria nº 1 – Seção"
	isoBody := []byte(`<?xml version="1.0" encoding="ISO-8859-1"?><xml><article pubName="DO1" pubDate="14/12/2026"><body><Identifica>Portaria n`)
	isoBody = append(isoBody, 0xBA) // º
	isoBody = append(isoBody, []byte(" 1 ")...)
	isoBody = append(isoBody, 0x96) // – (windows-1252)
	isoBody = append(isoBody, []byte(" Se")...)
	isoBody = append(isoBody, 0xE7, 0xE3, 'o') // ção
	isoBody = append(isoBody, []byte(`</Identifica><Texto>Texto v`)...)
	isoBody = append(isoBody, 0xE1) // á
	isoBody = append(isoBody, []byte(`lido</Texto></body></article></xml>`)...)

	articles, err := dou.ParseXMLAll(bytes.NewReader(isoBody))
	if err != nil {
		t.Fatalf("ParseXMLAll ISO-8859-1 failed: %v", err)
	}
	if len(articles) != 1 {
		t.Fatalf("expected 1 article, got %d", len(articles))
	}
	if articles[0].Identifica != "Portaria nº 1 – Seção" {
		t.Errorf("Identifica = %q, want %q", articles[0].Identifica, "Portaria nº 1 – Seção")
	}
	if articles[0].BodyText != "Texto válido" {
		t.Errorf("BodyText = %q, want %q", articles[0].BodyText, "Texto válido")
	}

	if err := dou.ParseXML(nil, func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrNilReader) {
		t.Errorf("expected ErrNilReader, got %v", err)
	}
	if err := dou.ParseXML(strings.NewReader("<xml/>"), nil); !errors.Is(err, dou.ErrNilCallback) {
		t.Errorf("expected ErrNilCallback, got %v", err)
	}
	if err := dou.ParseXML(strings.NewReader("<html><body>Login</body></html>"), func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrUnexpectedHTML) {
		t.Errorf("expected ErrUnexpectedHTML, got %v", err)
	}
	if err := dou.ParseXML(strings.NewReader("<xml><article><unclosed></xml>"), func(dou.Article) error { return nil }); err == nil {
		t.Errorf("expected XML syntax error")
	}
}

func TestCleanHTMLText(t *testing.T) {
	raw := `<style>.x{color:red}</style><script>alert(1)</script>` +
		`<p>Linha 1&nbsp;com <b>negrito</b></p>` +
		`<div>Valor &lt; 100 e a < 50<br/>Linha 2</div>` +
		`<table><tr><td>Col A</td><td>Col B</td></tr></table>`
	got := dou.CleanHTMLText(raw)
	want := "Linha 1 com negrito\nValor < 100 e a < 50\nLinha 2\nCol A Col B"
	if got != want {
		t.Errorf("CleanHTMLText =\n%q\nwant:\n%q", got, want)
	}
}

func TestExtractCNPJs(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "empty",
			text: "",
			want: nil,
		},
		{
			name: "formatted_unformatted_compact_dedup",
			text: "Empresa A (CNPJ: 12.345.678/0001-90), Empresa B 98765432/0001-10, " +
				"Empresa C 11222333000144, repetida 12345678000190, Banco 00.000.000/0001-91.",
			want: []string{"12345678000190", "98765432000110", "11222333000144", "00000000000191"},
		},
		{
			name: "alphanumeric_cnpj",
			text: "Nova entidade CNPJ 1a.2b3.4c5/0001-99 registrada.",
			want: []string{"1A2B34C5000199"},
		},
		{
			name: "ignore_process_numbers_and_boundary_overflows",
			text: "Processo SEI 25000.012345/2026-11, código 123456789012345, " +
				"prefixo 112.345.678/0001-90, sufixo 12.345.678/0001-901, " +
				"barra 12345678901234/2026, válido 33.000.167/0001-01.",
			want: []string{"33000167000101"},
		},
		{
			name: "adjacent_separated_by_comma",
			text: "CNPJs: 11.111.111/0001-11,22.222.222/0001-22",
			want: []string{"11111111000111", "22222222000122"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dou.ExtractCNPJs(tc.text)
			if len(got) != len(tc.want) {
				t.Fatalf("ExtractCNPJs(%q) = %v, want %v", tc.text, got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("got[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestStreamZIP_MultiEntryAndSkipsNonXML(t *testing.T) {
	zipBytes := buildTestZIP(t, map[string][]byte{
		"DO3/9001.xml":        []byte(sampleINLABSXML),
		"DO1_DO2/batch.xml":   []byte(sampleMultiArticleElementXML),
		"readme.txt":          []byte("ignore me"),
		"2026-12-14-DO3.pdf":  []byte("%PDF-1.4 fake"),
		"__MACOSX/._9001.xml": []byte("ignore resource fork"),
		"subdir/":             []byte{},
	})

	var got []dou.Article
	err := dou.ParseZIP(zipBytes, func(a dou.Article) error {
		got = append(got, a)
		return nil
	})
	if err != nil {
		t.Fatalf("ParseZIP failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 articles across 2 XML entries, got %d", len(got))
	}
	for _, a := range got {
		if a.SourceFile == "" {
			t.Errorf("expected non-empty SourceFile on article %+v", a)
		}
	}

	if err := dou.StreamZIP(bytes.NewReader([]byte("not a zip")), 9, func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrInvalidZIP) {
		t.Errorf("expected ErrInvalidZIP for corrupt zip, got %v", err)
	}
	if err := dou.StreamZIP(bytes.NewReader(zipBytes), -1, func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrInvalidZIP) {
		t.Errorf("expected ErrInvalidZIP for negative size, got %v", err)
	}
}

func TestClient_FetchZIP_WithColetaAndFixtureServer(t *testing.T) {
	do1ZIP := buildTestZIP(t, map[string][]byte{
		"do1-101.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?><xml><article id="101" pubName="DO1" pubDate="14/12/2026" editionNumber="235" numberPage="1" artCategory="Presidência da República" artType="Decreto"><body><Identifica>DECRETO Nº 1</Identifica><Texto><![CDATA[<p>CNPJ 00.000.000/0001-91</p>]]></Texto></body></article></xml>`),
	})
	do2ZIP := buildTestZIP(t, map[string][]byte{
		"do2-202.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?><xml><article id="202" pubName="DO2" pubDate="14/12/2026" editionNumber="235" numberPage="5" artCategory="Ministério da Gestão" artType="Portaria"><body><Identifica>PORTARIA Nº 2</Identifica><Texto><![CDATA[<p>Nomeação.</p>]]></Texto></body></article></xml>`),
	})
	do3ZIP := buildTestZIP(t, map[string][]byte{
		"do3-303.xml": []byte(sampleINLABSXML),
	})
	htmlLogin := []byte("<!DOCTYPE html><html><body><form>Login INLABS</form></body></html>")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/2026-12-14-DO1.zip": {
			Body:         do1ZIP,
			ContentType:  "application/zip",
			ETag:         `"do1-v1"`,
			LastModified: time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC),
		},
		"/2026-12-14-DO2.zip": {
			Body:        do2ZIP,
			ContentType: "application/zip",
			ETag:        `"do2-v1"`,
		},
		"/2026-12-14-DO3.zip": {
			Body:        do3ZIP,
			ContentType: "application/zip",
			ETag:        `"do3-v1"`,
		},
		"/2026-12-15-DO1.zip": {
			Body:        htmlLogin,
			ContentType: "text/html",
		},
	})

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient failed: %v", err)
	}

	client := dou.NewClient(hc, dou.WithBaseURL(srv.URL))
	ctx := context.Background()

	// Test DO1 with DD/MM/YYYY date input and conditional revalidation on 2nd call.
	var do1Articles []dou.Article
	meta1, err := client.FetchZIP(ctx, dou.FetchOptions{
		Date:    "14/12/2026",
		Section: dou.SectionDO1,
	}, func(a dou.Article) error {
		do1Articles = append(do1Articles, a)
		return nil
	})
	if err != nil {
		t.Fatalf("FetchZIP DO1 failed: %v", err)
	}
	if meta1.Date != "2026-12-14" || meta1.Section != dou.SectionDO1 || meta1.ArticleCount != 1 {
		t.Errorf("unexpected meta1: %+v", meta1)
	}
	if meta1.SourceURL != srv.URL+"/2026-12-14-DO1.zip" {
		t.Errorf("SourceURL = %q", meta1.SourceURL)
	}
	if len(do1Articles) != 1 || do1Articles[0].SourceURL != meta1.SourceURL || do1Articles[0].SourceFile != "do1-101.xml" {
		t.Errorf("unexpected article provenance: %+v", do1Articles)
	}

	// Second call hits 304 Not Modified via ETag without failing.
	var cachedCount int
	meta1Reval, err := client.FetchZIP(ctx, dou.FetchOptions{
		Date:    "20261214",
		Section: "do1",
	}, func(a dou.Article) error {
		cachedCount++
		return nil
	})
	if err != nil {
		t.Fatalf("FetchZIP DO1 revalidation failed: %v", err)
	}
	if cachedCount != 1 || meta1Reval.Manifest.SHA256 != meta1.Manifest.SHA256 {
		t.Errorf("expected revalidated manifest SHA256 match")
	}

	// Test DO2 and DO3.
	for _, sec := range []dou.Section{dou.SectionDO2, dou.SectionDO3} {
		var count int
		m, err := client.FetchZIP(ctx, dou.FetchOptions{
			Date:    "2026-12-14",
			Section: sec,
		}, func(a dou.Article) error {
			if a.Section != sec {
				t.Errorf("article section = %q, want %q", a.Section, sec)
			}
			count++
			return nil
		})
		if err != nil {
			t.Fatalf("FetchZIP %s failed: %v", sec, err)
		}
		if count != 1 || m.ArticleCount != 1 {
			t.Errorf("%s count=%d meta.ArticleCount=%d", sec, count, m.ArticleCount)
		}
	}

	// HTML login page returned with HTTP 200 must return ErrUnexpectedHTML.
	_, err = client.FetchZIP(ctx, dou.FetchOptions{
		Date:    "2026-12-15",
		Section: dou.SectionDO1,
	}, func(dou.Article) error { return nil })
	if !errors.Is(err, dou.ErrUnexpectedHTML) {
		t.Errorf("expected ErrUnexpectedHTML, got %v", err)
	}

	// Missing section / 404 returns coleta NotFound.
	_, err = client.FetchZIP(ctx, dou.FetchOptions{
		Date:    "2026-12-16",
		Section: dou.SectionDO1,
	}, func(dou.Article) error { return nil })
	if !coleta.IsNotFound(err) {
		t.Errorf("expected coleta NotFound, got %v", err)
	}

	// Validation errors.
	if _, err := client.FetchZIP(ctx, dou.FetchOptions{Date: "2026-12-14", Section: "DO9"}, func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrInvalidSection) {
		t.Errorf("expected ErrInvalidSection, got %v", err)
	}
	if _, err := client.FetchZIP(ctx, dou.FetchOptions{Date: "not-a-date", Section: dou.SectionDO1}, func(dou.Article) error { return nil }); !errors.Is(err, dou.ErrInvalidDate) {
		t.Errorf("expected ErrInvalidDate, got %v", err)
	}
	if _, err := (*dou.Client)(nil).FetchZIP(ctx, dou.FetchOptions{Date: "2026-12-14", Section: dou.SectionDO1}, func(dou.Article) error { return nil }); err == nil {
		t.Errorf("expected error on nil client")
	}
}

func TestClient_INLABSQueryBuilderHeadersAndFetchZIPURL(t *testing.T) {
	zipPayload := buildTestZIP(t, map[string][]byte{
		"item.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?><xml><article id="77"><body/></article></xml>`),
	})

	var gotCookie atomic.Value
	var gotQuery atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie.Store(r.Header.Get("Cookie"))
		gotQuery.Store(r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipPayload)
	}))
	defer srv.Close()

	hc, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("coleta.NewClient failed: %v", err)
	}

	client := dou.NewClient(
		hc,
		dou.WithBaseURL(srv.URL),
		dou.WithHeaders(map[string]string{"Cookie": "PHPSESSID=abc123"}),
		dou.WithZIPURLBuilder(dou.INLABSQueryURL),
	)

	var articles []dou.Article
	meta, err := client.FetchZIP(context.Background(), dou.FetchOptions{
		Date:    "2026-12-14",
		Section: dou.SectionDO2,
	}, func(a dou.Article) error {
		articles = append(articles, a)
		return nil
	})
	if err != nil {
		t.Fatalf("FetchZIP with INLABSQueryURL failed: %v", err)
	}
	if gotCookie.Load() != "PHPSESSID=abc123" {
		t.Errorf("Cookie = %v, want PHPSESSID=abc123", gotCookie.Load())
	}
	if gotQuery.Load() != "/index.php?p=2026-12-14&dl=2026-12-14-DO2.zip" {
		t.Errorf("RequestURI = %v", gotQuery.Load())
	}
	if len(articles) != 1 || articles[0].Section != dou.SectionDO2 || articles[0].PubDate != "2026-12-14" {
		t.Errorf("expected section/pubDate fallback from FetchOptions, got %+v", articles)
	}
	if meta.ArticleCount != 1 {
		t.Errorf("ArticleCount = %d, want 1", meta.ArticleCount)
	}

	// Test FetchZIPURL directly with per-request header override.
	var urlArticles []dou.Article
	_, err = client.FetchZIPURL(context.Background(), srv.URL+"/custom/archive.zip", dou.FetchOptions{
		Headers: map[string]string{"Cookie": "PHPSESSID=override"},
	}, func(a dou.Article) error {
		urlArticles = append(urlArticles, a)
		return nil
	})
	if err != nil {
		t.Fatalf("FetchZIPURL failed: %v", err)
	}
	if gotCookie.Load() != "PHPSESSID=override" || len(urlArticles) != 1 {
		t.Errorf("unexpected FetchZIPURL result: cookie=%v articles=%d", gotCookie.Load(), len(urlArticles))
	}
}
