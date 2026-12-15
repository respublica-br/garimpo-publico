package cep_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/cep"
)

func TestStreamCNEFEOfficialFormat(t *testing.T) {
	t.Parallel()

	csvData := "\xef\xbb\xbf" +
		"COD_UNICO_ENDERECO;COD_UF;COD_MUNICIPIO;COD_SETOR;CEP;DSC_LOCALIDADE;NOM_TIPO_SEGLOGR;NOM_TITULO_SEGLOGR;NOM_SEGLOGR;NUM_ENDERECO;LATITUDE;LONGITUDE\n" +
		"1001;35;3550308;355030805000001;01001000;SÉ;PRAÇA;;DA SÉ;68;-23,5503099;-46,6342173\n" +
		"1002;35;3550308;355030805000002;01310-100;BELA VISTA;AVENIDA;DOUTOR;ARNALDO;455;-23,555555;-46,670000\n" +
		"\n" +
		"1003;35;3550308;355030805000003;;ZONA RURAL;ESTRADA;;MUNICIPAL;S/N;;\n"

	var got []cep.Address
	err := cep.StreamCNEFE(context.Background(), strings.NewReader(csvData), func(a cep.Address) error {
		got = append(got, a)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamCNEFE: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d rows, want 3", len(got))
	}

	first := got[0]
	if first.IBGE != "3550308" || first.UF != "SP" || first.CEP != "01001000" {
		t.Fatalf("unexpected first identifiers: %+v", first)
	}
	if first.Logradouro != "PRAÇA DA SÉ" || first.Numero != "68" || first.Bairro != "SÉ" {
		t.Fatalf("unexpected first address text: %+v", first)
	}
	if first.SetorCensitario != "355030805000001" || first.Provider != cep.ProviderCNEFE {
		t.Fatalf("unexpected first metadata: %+v", first)
	}
	if !first.HasCoordinates() || *first.Latitude != -23.5503099 || *first.Longitude != -46.6342173 {
		t.Fatalf("unexpected first coordinates: lat=%v lon=%v", first.Latitude, first.Longitude)
	}

	second := got[1]
	if second.CEP != "01310100" || second.Logradouro != "AVENIDA DOUTOR ARNALDO" || second.Bairro != "BELA VISTA" {
		t.Fatalf("unexpected second address: %+v", second)
	}

	third := got[2]
	if third.CEP != "" || third.Logradouro != "ESTRADA MUNICIPAL" || third.HasCoordinates() {
		t.Fatalf("unexpected third rural address: %+v", third)
	}
}

func TestNewCNEFEReaderCommaAndWindows1252(t *testing.T) {
	t.Parallel()

	// Windows-1252 encoded "São Paulo" (0xE3 = 'ã') and "Praça da Sé" (0xE7 = 'ç', 0xE9 = 'é')
	win1252Body := append(
		[]byte("IBGE,CEP,LOGRADOURO,BAIRRO,MUNICIPIO,UF,LATITUDE,LONGITUDE\n"),
		[]byte("1600303,68900000,Pra\xe7a da S\xe9,Central,S\xe3o Paulo,AP,0.0,-51.0664\n")...,
	)

	reader, err := cep.NewCNEFEReader(
		strings.NewReader(string(win1252Body)),
		cep.WithEncoding(cep.EncodingAuto),
	)
	if err != nil {
		t.Fatalf("NewCNEFEReader: %v", err)
	}
	if reader.Delimiter() != ',' {
		t.Fatalf("Delimiter() = %q, want ','", reader.Delimiter())
	}
	if len(reader.Header()) != 8 {
		t.Fatalf("Header len = %d, want 8", len(reader.Header()))
	}

	addr, err := reader.Next()
	if err != nil {
		t.Fatalf("Next(): %v", err)
	}
	if addr.IBGE != "1600303" || addr.CEP != "68900000" || addr.UF != "AP" {
		t.Fatalf("unexpected identifiers: %+v", addr)
	}
	if addr.Logradouro != "Praça da Sé" || addr.Cidade != "São Paulo" || addr.Bairro != "Central" {
		t.Fatalf("unexpected Windows-1252 decoded text: %+v", addr)
	}
	if !addr.HasCoordinates() || *addr.Latitude != 0.0 || *addr.Longitude != -51.0664 {
		t.Fatalf("unexpected equator coordinates: lat=%v lon=%v", addr.Latitude, addr.Longitude)
	}
	if reader.Line() != 2 {
		t.Fatalf("Line() = %d, want 2", reader.Line())
	}

	if _, err := reader.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, got %v", err)
	}
}

func TestStreamCNEFEErrorsAndEarlyStop(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	if err := cep.StreamCNEFE(ctx, strings.NewReader("CEP;LOGRADOURO\n"), nil); !errors.Is(err, cep.ErrNilCallback) {
		t.Fatalf("nil callback: got %v, want %v", err, cep.ErrNilCallback)
	}

	if _, err := cep.NewCNEFEReader(nil); !errors.Is(err, cep.ErrEmptyCSV) {
		t.Fatalf("nil reader: got %v, want %v", err, cep.ErrEmptyCSV)
	}

	if _, err := cep.NewCNEFEReader(strings.NewReader("  \n\n")); !errors.Is(err, cep.ErrEmptyCSV) {
		t.Fatalf("blank CSV: got %v, want %v", err, cep.ErrEmptyCSV)
	}

	if _, err := cep.NewCNEFEReader(strings.NewReader("FOO;BAR\n1;2\n")); !errors.Is(err, cep.ErrInvalidCSVHeader) {
		t.Fatalf("invalid header: got %v, want %v", err, cep.ErrInvalidCSVHeader)
	}

	badCoord := "COD_MUNICIPIO;CEP;LOGRADOURO;BAIRRO;LATITUDE;LONGITUDE\n" +
		"3550308;01001000;PRACA DA SE;SE;not-a-float;-46.63\n"
	if err := cep.StreamCNEFE(ctx, strings.NewReader(badCoord), func(cep.Address) error { return nil }); err == nil {
		t.Fatal("expected error for invalid latitude")
	}

	twoRows := "COD_MUNICIPIO;CEP;LOGRADOURO;BAIRRO;LATITUDE;LONGITUDE\n" +
		"3550308;01001000;PRACA DA SE;SE;-23.55;-46.63\n" +
		"3550308;01310100;AV PAULISTA;BELA VISTA;-23.56;-46.65\n"
	stopErr := errors.New("stop early")
	count := 0
	err := cep.StreamCNEFE(ctx, strings.NewReader(twoRows), func(cep.Address) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("early stop: count=%d err=%v, want count=1 err=%v", count, err, stopErr)
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := cep.StreamCNEFE(canceledCtx, strings.NewReader(twoRows), func(cep.Address) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context: got %v, want %v", err, context.Canceled)
	}
}
