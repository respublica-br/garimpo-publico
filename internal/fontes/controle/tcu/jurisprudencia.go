package tcu

import (
	"context"
	"fmt"
	"io"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const jurisprudenceLicense = "Dados Abertos TCU"

func (c *Client) streamJurisprudenciaCSV(
	ctx context.Context,
	rawURL string,
	year int,
	parseFn func(r io.Reader, defaultYear int, sourceURL string) error,
) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	opts := coleta.FetchOptions{
		License:   jurisprudenceLicense,
		Frequency: "annual",
	}
	if year > 0 {
		opts.CacheDays = c.httpClient.HistoricalCacheDays(year)
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return coleta.Manifest{}, fmt.Errorf("%w: %s", ErrPackageUnavailable, rawURL)
		}
		return coleta.Manifest{}, err
	}
	if err := streamCSVOrZIP(resp.Body, func(r io.Reader) error {
		return parseFn(r, year, rawURL)
	}); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// StreamAcordaos fetches and streams TCU's annual Acórdãos CSV for year.
func (c *Client) StreamAcordaos(ctx context.Context, year int, fn func(Acordao) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	if year <= 0 {
		return coleta.Manifest{}, ErrInvalidYear
	}
	return c.streamJurisprudenciaCSV(ctx, c.AcordaosURL(year), year, func(r io.Reader, defaultYear int, sourceURL string) error {
		return parseAcordaos(r, defaultYear, sourceURL, fn)
	})
}

// ParseAcordaos streams Acórdãos records directly from r.
func ParseAcordaos(r io.Reader, fn func(Acordao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseAcordaos(r, 0, "", fn)
}

func parseAcordaos(r io.Reader, defaultYear int, sourceURL string, fn func(Acordao) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		ano := parseOptionalInt(row.get("ANOACORDAO", "ANO_ACORDAO", "ANO"))
		year := defaultYear
		if year <= 0 {
			year = ano
		}
		key := row.get("KEY", "CHAVE", "ID")
		num := row.get("NUMACORDAO", "NUMERO_ACORDAO", "NUM_ACORDAO", "NUMERO")
		proc := row.get("NUMPROCESSO", "PROCESSO", "NUMERO_PROCESSO")
		item := Acordao{
			Key:            key,
			Tipo:           row.get("TIPO", "TIPO_DOCUMENTO"),
			Titulo:         row.get("TITULO"),
			NumeroAcordao:  num,
			AnoAcordao:     ano,
			Colegiado:      row.get("COLEGIADO"),
			NumeroAta:      row.get("NUMATA", "NUMERO_ATA", "ATA"),
			DataSessao:     row.get("DATASESSAO", "DATA_SESSAO", "DATA"),
			NumeroProcesso: proc,
			TipoProcesso:   row.get("TIPOPROCESSO", "TIPO_PROCESSO"),
			Relator:        row.get("RELATOR"),
			Situacao:       row.get("SITUACAO"),
			Unidade:        row.get("UNIDADE", "ORGAO", "UNIDADE_TECNICA"),
			Entidade:       row.get("ENTIDADE", "ORGAO_ENTIDADE"),
			Interessados:   row.get("INTERESSADOS", "RESPONSAVEIS"),
			Sumario:        row.get("SUMARIO"),
			TextoAcordao:   row.get("ACORDAO", "TEXTO_ACORDAO", "DECISAO"),
			Relatorio:      row.get("RELATORIO"),
			Voto:           row.get("VOTO"),
			Quorum:         row.get("QUORUM"),
			Year:           year,
			SourceURL:      sourceURL,
			SourceRecord:   firstNonEmpty(key, proc, fmt.Sprintf("row:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

// StreamJurisprudenciaSelecionada fetches and streams TCU's Jurisprudência Selecionada CSV.
func (c *Client) StreamJurisprudenciaSelecionada(ctx context.Context, year int, fn func(JurisprudenciaSelecionada) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	return c.streamJurisprudenciaCSV(ctx, c.JurisprudenciaSelecionadaURL(year), year, func(r io.Reader, defaultYear int, sourceURL string) error {
		return parseJurisprudenciaSelecionada(r, defaultYear, sourceURL, fn)
	})
}

// ParseJurisprudenciaSelecionada streams Jurisprudência Selecionada records directly from r.
func ParseJurisprudenciaSelecionada(r io.Reader, fn func(JurisprudenciaSelecionada) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseJurisprudenciaSelecionada(r, 0, "", fn)
}

func parseJurisprudenciaSelecionada(r io.Reader, defaultYear int, sourceURL string, fn func(JurisprudenciaSelecionada) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		ano := parseOptionalInt(row.get("ANOACORDAO", "ANO_ACORDAO", "ANO"))
		year := defaultYear
		if year <= 0 {
			year = ano
		}
		key := row.get("KEY", "CHAVE", "ID")
		proc := row.get("NUMPROCESSO", "PROCESSO", "NUMERO_PROCESSO")
		item := JurisprudenciaSelecionada{
			Key:             key,
			NumeroAcordao:   row.get("NUMACORDAO", "NUMERO_ACORDAO", "NUM_ACORDAO", "NUMERO"),
			AnoAcordao:      ano,
			Colegiado:       row.get("COLEGIADO"),
			DataSessao:      row.get("DATASESSAO", "DATA_SESSAO", "DATA"),
			Relator:         row.get("RELATOR"),
			NumeroProcesso:  proc,
			TipoProcesso:    row.get("TIPOPROCESSO", "TIPO_PROCESSO"),
			Area:            row.get("AREA"),
			Tema:            row.get("TEMA"),
			Subtema:         row.get("SUBTEMA"),
			Indexacao:       row.get("INDEXACAO"),
			Enunciado:       row.get("ENUNCIADO", "TESE"),
			Excerto:         row.get("EXCERTO", "TEXTO"),
			ReferenciaLegal: row.get("REFERENCIALEGAL", "REFERENCIA_LEGAL"),
			Publicacao:      row.get("PUBLICACAO", "INFORMATIVO"),
			Year:            year,
			SourceURL:       sourceURL,
			SourceRecord:    firstNonEmpty(key, proc, fmt.Sprintf("row:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

// StreamSumulas fetches and streams TCU's Súmulas CSV.
func (c *Client) StreamSumulas(ctx context.Context, year int, fn func(Sumula) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	return c.streamJurisprudenciaCSV(ctx, c.SumulasURL(year), year, func(r io.Reader, defaultYear int, sourceURL string) error {
		return parseSumulas(r, defaultYear, sourceURL, fn)
	})
}

// ParseSumulas streams Súmula records directly from r.
func ParseSumulas(r io.Reader, fn func(Sumula) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseSumulas(r, 0, "", fn)
}

func parseSumulas(r io.Reader, defaultYear int, sourceURL string, fn func(Sumula) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		key := row.get("KEY", "CHAVE", "ID")
		num := row.get("NUMERO", "NUMSUMULA", "NUMERO_SUMULA")
		vigenteRaw := row.get("VIGENTE", "SITUACAO", "STATUS")
		item := Sumula{
			Key:             key,
			Numero:          num,
			Titulo:          row.get("TITULO"),
			Enunciado:       row.get("ENUNCIADO", "TEXTO"),
			Data:            row.get("DATA", "DATASESSAO", "DATAAPROVACAO", "DATA_APROVACAO"),
			VigenteRaw:      vigenteRaw,
			Vigente:         parseBoolPT(vigenteRaw),
			Area:            row.get("AREA"),
			Tema:            row.get("TEMA"),
			Subtema:         row.get("SUBTEMA"),
			Indexacao:       row.get("INDEXACAO"),
			ReferenciaLegal: row.get("REFERENCIALEGAL", "REFERENCIA_LEGAL"),
			Precedentes:     row.get("PRECEDENTES"),
			Year:            defaultYear,
			SourceURL:       sourceURL,
			SourceRecord:    firstNonEmpty(key, num, fmt.Sprintf("row:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

// StreamRespostasConsultas fetches and streams TCU's Respostas a Consultas CSV.
func (c *Client) StreamRespostasConsultas(ctx context.Context, year int, fn func(RespostaConsulta) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	return c.streamJurisprudenciaCSV(ctx, c.RespostasConsultasURL(year), year, func(r io.Reader, defaultYear int, sourceURL string) error {
		return parseRespostasConsultas(r, defaultYear, sourceURL, fn)
	})
}

// ParseRespostasConsultas streams RespostaConsulta records directly from r.
func ParseRespostasConsultas(r io.Reader, fn func(RespostaConsulta) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseRespostasConsultas(r, 0, "", fn)
}

func parseRespostasConsultas(r io.Reader, defaultYear int, sourceURL string, fn func(RespostaConsulta) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		ano := parseOptionalInt(row.get("ANOACORDAO", "ANO_ACORDAO", "ANO"))
		year := defaultYear
		if year <= 0 {
			year = ano
		}
		key := row.get("KEY", "CHAVE", "ID")
		proc := row.get("NUMPROCESSO", "PROCESSO", "NUMERO_PROCESSO")
		item := RespostaConsulta{
			Key:            key,
			NumeroAcordao:  row.get("NUMACORDAO", "NUMERO_ACORDAO", "NUM_ACORDAO", "NUMERO"),
			AnoAcordao:     ano,
			Colegiado:      row.get("COLEGIADO"),
			DataSessao:     row.get("DATASESSAO", "DATA_SESSAO", "DATA"),
			Relator:        row.get("RELATOR"),
			NumeroProcesso: proc,
			Consulente:     row.get("CONSULENTE", "INTERESSADO", "ORGAO"),
			Area:           row.get("AREA"),
			Tema:           row.get("TEMA"),
			Subtema:        row.get("SUBTEMA"),
			Indexacao:      row.get("INDEXACAO"),
			Enunciado:      row.get("ENUNCIADO", "TESE", "RESPOSTA"),
			Excerto:        row.get("EXCERTO", "TEXTO"),
			Year:           year,
			SourceURL:      sourceURL,
			SourceRecord:   firstNonEmpty(key, proc, fmt.Sprintf("row:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}
