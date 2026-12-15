package economia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

type chunkReader struct {
	data []byte
	pos  int
	step int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.pos >= len(c.data) {
		return 0, io.EOF
	}
	end := c.pos + c.step
	if end > len(c.data) {
		end = len(c.data)
	}
	n := copy(p, c.data[c.pos:end])
	c.pos += n
	return n, nil
}

func TestStreamCSVEncodingAndDelimiters(t *testing.T) {
	t.Parallel()

	// Windows-1252 bytes: "Ação" (0xE7, 0xE3), "Líquido" (0xED), Euro "€" (0x80)
	win1252Payload := append([]byte("Município;Descrição;Valor\n"),
		[]byte("S\xe3o Paulo;A\xe7\xe3o \x80;1.234,56\n")...,
	)

	var rows []CSVRow
	err := StreamCSV(context.Background(), &chunkReader{data: win1252Payload, step: 7}, func(r CSVRow) error {
		rows = append(rows, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCSV win1252: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if got := rows[0].Get("municipio"); got != "São Paulo" {
		t.Fatalf("got municipio %q, want %q", got, "São Paulo")
	}
	if got := rows[0].Get("DESCRICAO"); got != "Ação €" {
		t.Fatalf("got descricao %q, want %q", got, "Ação €")
	}
	val, ok, err := rows[0].GetFloat("Valor")
	if err != nil || !ok || val != 1234.56 {
		t.Fatalf("got float (%v, %v, %v), want (1234.56, true, nil)", val, ok, err)
	}

	// UTF-8 BOM + comma delimiter + blank line
	utf8BOMPayload := "\xEF\xBB\xBF\"Date\",\"Value, BRL\",\"Label\"\n\n2024-05-01,10.25,\"IPCA\"\n"
	var count int
	err = StreamCSV(context.Background(), strings.NewReader(utf8BOMPayload), func(r CSVRow) error {
		count++
		dt, ok, err := r.GetDate("date")
		if err != nil || !ok {
			t.Fatalf("GetDate: %v %v", ok, err)
		}
		if !dt.Equal(time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("unexpected date %v", dt)
		}
		v, ok, err := r.GetFloat("value, brl")
		if err != nil || !ok || v != 10.25 {
			t.Fatalf("GetFloat: %v %v %v", v, ok, err)
		}
		return nil
	})
	if err != nil || count != 1 {
		t.Fatalf("StreamCSV BOM comma: count=%d err=%v", count, err)
	}
}

func TestStreamCVMCotas(t *testing.T) {
	t.Parallel()

	// Legacy layout + RCVM 175 layout
	legacyCSV := strings.Join([]string{
		"TP_FUNDO;CNPJ_FUNDO;DT_COMPTC;VL_TOTAL;VL_QUOTA;VL_PATRIM_LIQ;CAPTC_DIA;RESG_DIA;NR_COTST",
		"FI;00.017.024/0001-53;2024-01-02;1000000.50;12.3456789;995000.25;5000.00;1200.50;142",
	}, "\n")

	var cotas []CVMCota
	if err := StreamCVMCotas(context.Background(), strings.NewReader(legacyCSV), func(c CVMCota) error {
		cotas = append(cotas, c)
		return nil
	}); err != nil {
		t.Fatalf("StreamCVMCotas legacy: %v", err)
	}
	if len(cotas) != 1 {
		t.Fatalf("got %d cotas, want 1", len(cotas))
	}
	c := cotas[0]
	if c.TipoFundo != "FI" || c.CNPJFundo != "00.017.024/0001-53" || c.NumCotistas != 142 {
		t.Fatalf("unexpected legacy cota: %+v", c)
	}
	if c.ValorQuota != 12.3456789 || c.PatrimonioLiquido != 995000.25 || c.CaptacaoDia != 5000 || c.ResgateDia != 1200.5 {
		t.Fatalf("unexpected numeric fields: %+v", c)
	}

	rcvm175CSV := strings.Join([]string{
		"TP_FUNDO_CLASSE;CNPJ_FUNDO_CLASSE;ID_SUBCLASSE;DT_COMPTC;VL_TOTAL;VL_QUOTA;VL_PATRIM_LIQ;CAPTC_DIA;RESG_DIA;NR_COTST",
		"FIF;12.345.678/0001-99;SUB-1;2024-06-15;250000.00;1.54321;249000.00;0.00;0.00;10",
	}, "\n")

	cotas = nil
	if err := StreamCVMCotas(context.Background(), strings.NewReader(rcvm175CSV), func(c CVMCota) error {
		cotas = append(cotas, c)
		return nil
	}); err != nil {
		t.Fatalf("StreamCVMCotas RCVM175: %v", err)
	}
	if len(cotas) != 1 || cotas[0].TipoFundo != "FIF" || cotas[0].IDSubclasse != "SUB-1" {
		t.Fatalf("unexpected RCVM175 cota: %+v", cotas)
	}

	// Missing column
	badCSV := "TP_FUNDO;CNPJ_FUNDO\nFI;00.000.000/0001-00\n"
	if err := StreamCVMCotas(context.Background(), strings.NewReader(badCSV), func(CVMCota) error { return nil }); !errors.Is(err, ErrMissingColumn) {
		t.Fatalf("got err %v, want ErrMissingColumn", err)
	}
}

func TestStreamCVMDemonstrativo(t *testing.T) {
	t.Parallel()

	dfpCSV := strings.Join([]string{
		"CNPJ_CIA;DT_REFER;VERSAO;DENOM_CIA;CD_CVM;GRUPO_DFP;MOEDA;ESCALA_MOEDA;ORDEM_EXERC;DT_FIM_EXERC;CD_CONTA;DS_CONTA;VL_CONTA;ST_CONTA_FIXA",
		"33.000.167/0001-01;2023-12-31;1;PETROBRAS;009512;DF Consolidado - Balanço Patrimonial Ativo;REAL;MIL;ÚLTIMO;2023-12-31;1;Ativo Total;1050882000.00;S",
		"33.000.167/0001-01;2023-12-31;1;PETROBRAS;009512;DF Consolidado - DRE;REAL;MIL;ÚLTIMO;2023-12-31;3.02;Custo dos Bens;-254321,50;S",
	}, "\n")

	var contas []CVMConta
	err := StreamCVMDemonstrativo(context.Background(), strings.NewReader(dfpCSV), func(c CVMConta) error {
		contas = append(contas, c)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCVMDemonstrativo: %v", err)
	}
	if len(contas) != 2 {
		t.Fatalf("got %d contas, want 2", len(contas))
	}
	if contas[0].CodigoCVM != "009512" || contas[0].Valor != 1050882000 || !contas[0].ValorValid {
		t.Fatalf("unexpected conta[0]: %+v", contas[0])
	}
	if contas[1].Valor != -254321.50 || !contas[1].ValorValid {
		t.Fatalf("unexpected conta[1]: %+v", contas[1])
	}
}

func TestStreamComexStat(t *testing.T) {
	t.Parallel()

	// Bulk MDIC EXP/IMP NCM layout
	bulkCSV := strings.Join([]string{
		`"CO_ANO";"CO_MES";"CO_NCM";"CO_UNID";"CO_PAIS";"SG_UF_NCM";"CO_VIA";"CO_URF";"QT_ESTAT";"KG_LIQUIDO";"VL_FOB"`,
		`"2024";"01";"12019000";"10";"160";"MT";"01";"0817600";"500000";"500000";"245000123"`,
		`"2024";"02";"26011100";"10";"160";"MG";"01";"0717600";"1200000";"1200000";"110000500"`,
	}, "\n")

	var recs []ComexStatRegistro
	err := StreamComexStat(context.Background(), strings.NewReader(bulkCSV), func(r ComexStatRegistro) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamComexStat bulk: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}
	if recs[0].Ano != 2024 || recs[0].Mes != 1 || recs[0].NCM != "12019000" || recs[0].UF != "MT" || recs[0].ValorFOB != 245000123 {
		t.Fatalf("unexpected bulk[0]: %+v", recs[0])
	}
	if !recs[1].Periodo.Equal(time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected periodo[1]: %v", recs[1].Periodo)
	}

	// Portal Portuguese export + municipal fields
	portalCSV := strings.Join([]string{
		`"Ano";"Mês";"Código NCM";"SH4";"CO_MUN";"UF";"Quilograma Líquido";"Valor FOB (US$)"`,
		`"2024";"03. Março";"09011110";"0901";"3550308";"SP";"1.500,50";"12.345,67"`,
	}, "\n")

	recs = nil
	err = StreamComexStat(context.Background(), strings.NewReader(portalCSV), func(r ComexStatRegistro) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamComexStat portal: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d portal records, want 1", len(recs))
	}
	if recs[0].Mes != 3 || recs[0].SH4 != "0901" || recs[0].Municipio != "3550308" || recs[0].KgLiquido != 1500.5 || recs[0].ValorFOB != 12345.67 {
		t.Fatalf("unexpected portal[0]: %+v", recs[0])
	}

	// Invalid month
	badMonth := "CO_ANO;CO_MES;VL_FOB\n2024;13;100\n"
	if err := StreamComexStat(context.Background(), strings.NewReader(badMonth), func(ComexStatRegistro) error { return nil }); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("got err %v, want ErrInvalidRecord", err)
	}
}

func TestStreamSerieCSVAndFetchCSV(t *testing.T) {
	t.Parallel()

	csvPayload := []byte("CO_ANO;CO_MES;CO_NCM;VL_FOB\n2024;01;12019000;1000.50\n2024;02;12019000;2000.75\n")
	var pontos []PontoCSV
	err := StreamSerieCSV(
		context.Background(),
		strings.NewReader(string(csvPayload)),
		SerieCSVSpec{
			YearColumn:  "CO_ANO",
			MonthColumn: "CO_MES",
			ValueColumn: "VL_FOB",
			LabelColumn: "CO_NCM",
		},
		func(p PontoCSV) error {
			pontos = append(pontos, p)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamSerieCSV: %v", err)
	}
	if len(pontos) != 2 || pontos[0].Label != "12019000" || pontos[1].Valor != 2000.75 {
		t.Fatalf("unexpected pontos: %+v", pontos)
	}

	// FetchCSV with coletatest + Manifest SHA-256 verification
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados/comex/EXP_2024.csv": {
			Body:        csvPayload,
			ContentType: "text/csv",
		},
	})

	client := NewClient(newTestColetaClient(t))
	var rowsSeen int
	manifest, err := client.FetchCSV(context.Background(), srv.URL+"/dados/comex/EXP_2024.csv", 1, func(r CSVRow) error {
		rowsSeen++
		return nil
	})
	if err != nil {
		t.Fatalf("FetchCSV: %v", err)
	}
	if rowsSeen != 2 {
		t.Fatalf("got %d rows, want 2", rowsSeen)
	}
	sum := sha256.Sum256(csvPayload)
	if manifest.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("got sha256 %q, want %q", manifest.SHA256, hex.EncodeToString(sum[:]))
	}
}

func TestStreamCancellationAndEarlyStop(t *testing.T) {
	t.Parallel()

	payload := "DT_COMPTC;CNPJ_FUNDO;VL_QUOTA\n2024-01-02;00.000.000/0001-00;1.1\n2024-01-03;00.000.000/0001-00;1.2\n"

	// Early callback error
	errStop := errors.New("stop early")
	err := StreamCVMCotas(context.Background(), strings.NewReader(payload), func(CVMCota) error {
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Fatalf("got err %v, want errStop", err)
	}

	// Cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = StreamCSV(ctx, strings.NewReader(payload), func(CSVRow) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err %v, want context.Canceled", err)
	}
}
