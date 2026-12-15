package tcu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const sancoesLicense = "Dados Abertos TCU"

func (c *Client) fetchSancoesPayload(
	ctx context.Context,
	rawURL string,
	cacheDays int,
) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   sancoesLicense,
		Frequency: "daily",
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %s", ErrPackageUnavailable, rawURL)
		}
		return nil, err
	}
	return resp, nil
}

// StreamLicitantesInidoneos fetches and streams TCU's Licitantes Inidôneos list
// (Art. 46 of Law 8.443/1992), preserving dated snapshot and coleta.Manifest provenance.
func (c *Client) StreamLicitantesInidoneos(ctx context.Context, fn func(LicitanteInidoneo) error) (coleta.Manifest, error) {
	return c.streamLicitantesInidoneos(ctx, 0, fn)
}

func (c *Client) streamLicitantesInidoneos(ctx context.Context, cacheDays int, fn func(LicitanteInidoneo) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	rawURL := c.LicitantesInidoneosURL()
	resp, err := c.fetchSancoesPayload(ctx, rawURL, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := parseLicitantesInidoneosBytes(resp.Body, resp.Manifest.FetchedAt, rawURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// LicitantesInidoneos fetches and optionally filters TCU's Licitantes Inidôneos list.
func (c *Client) LicitantesInidoneos(ctx context.Context, params LicitantesInidoneosParams) ([]LicitanteInidoneo, coleta.Manifest, error) {
	var out []LicitanteInidoneo
	manifest, err := c.streamLicitantesInidoneos(ctx, params.CacheDays, func(item LicitanteInidoneo) error {
		if !matchesDocumentFilter(params.CPFCNPJ, item.CPFCNPJ) {
			return nil
		}
		if !matchesTextFilter(params.Nome, item.Nome) {
			return nil
		}
		if !matchesExactUpperFilter(params.UF, item.UF) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// ParseLicitantesInidoneos streams LicitanteInidoneo records directly from r (CSV or JSON).
func ParseLicitantesInidoneos(r io.Reader, fn func(LicitanteInidoneo) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("tcu: read licitantes inidoneos: %w", err)
	}
	return parseLicitantesInidoneosBytes(body, "", "", fn)
}

func parseLicitantesInidoneosBytes(body []byte, defaultSnapshot, sourceURL string, fn func(LicitanteInidoneo) error) error {
	if looksLikeJSON(body) {
		items, snapshot, err := decodeSancoesJSON[LicitanteInidoneo](body)
		if err != nil {
			return err
		}
		snap := firstNonEmpty(snapshot, defaultSnapshot)
		for i, item := range items {
			item.SnapshotAt = firstNonEmpty(item.SnapshotAt, snap)
			item.SourceURL = firstNonEmpty(item.SourceURL, sourceURL)
			item.SourceRecord = firstNonEmpty(item.SourceRecord, item.CPFCNPJ, item.Processo, fmt.Sprintf("inidoneo:%d", i+1))
			if err := fn(item); err != nil {
				return err
			}
		}
		return nil
	}

	return streamCSVOrZIP(body, func(r io.Reader) error {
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
			doc := row.get("CPFCNPJ", "CPF_CNPJ", "CNPJ_CPF", "CPF", "CNPJ", "DOCUMENTO")
			proc := row.get("PROCESSO", "NUMPROCESSO", "NUMERO_PROCESSO")
			item := LicitanteInidoneo{
				CPFCNPJ:             doc,
				Nome:                row.get("NOME", "RAZAO_SOCIAL", "LICITANTE", "RESPONSAVEL"),
				UF:                  row.get("UF", "SG_UF"),
				Processo:            proc,
				Deliberacao:         row.get("DELIBERACAO", "ACORDAO", "NUMACORDAO"),
				DataTransitoJulgado: row.get("DATATRANSITOJULGADO", "DATA_TRANSITO_JULGADO", "TRANSITO_JULGADO"),
				DataInicio:          row.get("DATAINICIO", "DATA_INICIO", "INICIO_INIDONEIDADE", "DATA_PUBLICACAO"),
				DataFinal:           row.get("DATAFINAL", "DATA_FINAL", "FIM_INIDONEIDADE", "DATA_FIM"),
				Observacao:          row.get("OBSERVACAO", "OBS"),
				SnapshotAt:          firstNonEmpty(row.get("SNAPSHOT_AT", "DATA_ATUALIZACAO", "DATA_SNAPSHOT"), defaultSnapshot),
				SourceURL:           sourceURL,
				SourceRecord:        firstNonEmpty(doc, proc, fmt.Sprintf("inidoneo:%d", rowIdx)),
			}
			if err := fn(item); err != nil {
				return err
			}
		}
	})
}

// StreamInabilitados fetches and streams TCU's Inabilitados para Cargo em Comissão list
// (Art. 60 of Law 8.443/1992), preserving dated snapshot and coleta.Manifest provenance.
func (c *Client) StreamInabilitados(ctx context.Context, fn func(Inabilitado) error) (coleta.Manifest, error) {
	return c.streamInabilitados(ctx, 0, fn)
}

func (c *Client) streamInabilitados(ctx context.Context, cacheDays int, fn func(Inabilitado) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	rawURL := c.InabilitadosURL()
	resp, err := c.fetchSancoesPayload(ctx, rawURL, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := parseInabilitadosBytes(resp.Body, resp.Manifest.FetchedAt, rawURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// Inabilitados fetches and optionally filters TCU's Inabilitados registry.
func (c *Client) Inabilitados(ctx context.Context, params InabilitadosParams) ([]Inabilitado, coleta.Manifest, error) {
	var out []Inabilitado
	manifest, err := c.streamInabilitados(ctx, params.CacheDays, func(item Inabilitado) error {
		if !matchesDocumentFilter(params.CPF, item.CPF) {
			return nil
		}
		if !matchesTextFilter(params.Nome, item.Nome) {
			return nil
		}
		if !matchesExactUpperFilter(params.UF, item.UF) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// ParseInabilitados streams Inabilitado records directly from r (CSV or JSON).
func ParseInabilitados(r io.Reader, fn func(Inabilitado) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("tcu: read inabilitados: %w", err)
	}
	return parseInabilitadosBytes(body, "", "", fn)
}

func parseInabilitadosBytes(body []byte, defaultSnapshot, sourceURL string, fn func(Inabilitado) error) error {
	if looksLikeJSON(body) {
		items, snapshot, err := decodeSancoesJSON[Inabilitado](body)
		if err != nil {
			return err
		}
		snap := firstNonEmpty(snapshot, defaultSnapshot)
		for i, item := range items {
			item.SnapshotAt = firstNonEmpty(item.SnapshotAt, snap)
			item.SourceURL = firstNonEmpty(item.SourceURL, sourceURL)
			item.SourceRecord = firstNonEmpty(item.SourceRecord, item.CPF, item.Processo, fmt.Sprintf("inabilitado:%d", i+1))
			if err := fn(item); err != nil {
				return err
			}
		}
		return nil
	}

	return streamCSVOrZIP(body, func(r io.Reader) error {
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
			cpf := row.get("CPF", "CPFCNPJ", "CPF_CNPJ", "DOCUMENTO")
			proc := row.get("PROCESSO", "NUMPROCESSO", "NUMERO_PROCESSO")
			item := Inabilitado{
				CPF:                 cpf,
				Nome:                row.get("NOME", "RESPONSAVEL"),
				UF:                  row.get("UF", "SG_UF"),
				Processo:            proc,
				Deliberacao:         row.get("DELIBERACAO", "ACORDAO", "NUMACORDAO"),
				DataTransitoJulgado: row.get("DATATRANSITOJULGADO", "DATA_TRANSITO_JULGADO", "TRANSITO_JULGADO"),
				DataInicio:          row.get("DATAINICIO", "DATA_INICIO", "DATA_PUBLICACAO"),
				DataFinal:           row.get("DATAFINAL", "DATA_FINAL", "DATA_FIM"),
				Observacao:          row.get("OBSERVACAO", "OBS"),
				SnapshotAt:          firstNonEmpty(row.get("SNAPSHOT_AT", "DATA_ATUALIZACAO", "DATA_SNAPSHOT"), defaultSnapshot),
				SourceURL:           sourceURL,
				SourceRecord:        firstNonEmpty(cpf, proc, fmt.Sprintf("inabilitado:%d", rowIdx)),
			}
			if err := fn(item); err != nil {
				return err
			}
		}
	})
}

// StreamContasIrregulares fetches and streams TCU's CADIRREG (Contas Julgadas Irregulares) list,
// preserving dated snapshot and coleta.Manifest provenance.
func (c *Client) StreamContasIrregulares(ctx context.Context, fn func(ContaIrregular) error) (coleta.Manifest, error) {
	return c.streamContasIrregulares(ctx, 0, fn)
}

func (c *Client) streamContasIrregulares(ctx context.Context, cacheDays int, fn func(ContaIrregular) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	rawURL := c.ContasIrregularesURL()
	resp, err := c.fetchSancoesPayload(ctx, rawURL, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := parseContasIrregularesBytes(resp.Body, resp.Manifest.FetchedAt, rawURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ContasIrregulares fetches and optionally filters TCU's CADIRREG (Contas Julgadas Irregulares) registry.
func (c *Client) ContasIrregulares(ctx context.Context, params ContasIrregularesParams) ([]ContaIrregular, coleta.Manifest, error) {
	var out []ContaIrregular
	manifest, err := c.streamContasIrregulares(ctx, params.CacheDays, func(item ContaIrregular) error {
		if !matchesDocumentFilter(params.CPFCNPJ, item.CPFCNPJ) {
			return nil
		}
		if !matchesTextFilter(params.Nome, item.Nome) {
			return nil
		}
		if !matchesExactUpperFilter(params.UF, item.UF) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// ParseContasIrregulares streams ContaIrregular records directly from r (CSV or JSON).
func ParseContasIrregulares(r io.Reader, fn func(ContaIrregular) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("tcu: read contas irregulares: %w", err)
	}
	return parseContasIrregularesBytes(body, "", "", fn)
}

func parseContasIrregularesBytes(body []byte, defaultSnapshot, sourceURL string, fn func(ContaIrregular) error) error {
	if looksLikeJSON(body) {
		items, snapshot, err := decodeSancoesJSON[ContaIrregular](body)
		if err != nil {
			return err
		}
		snap := firstNonEmpty(snapshot, defaultSnapshot)
		for i, item := range items {
			item.SnapshotAt = firstNonEmpty(item.SnapshotAt, snap)
			item.SourceURL = firstNonEmpty(item.SourceURL, sourceURL)
			item.SourceRecord = firstNonEmpty(item.SourceRecord, item.CPFCNPJ, item.Processo, fmt.Sprintf("cadirreg:%d", i+1))
			if err := fn(item); err != nil {
				return err
			}
		}
		return nil
	}

	return streamCSVOrZIP(body, func(r io.Reader) error {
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
			doc := row.get("CPFCNPJ", "CPF_CNPJ", "CNPJ_CPF", "CPF", "CNPJ", "DOCUMENTO")
			proc := row.get("PROCESSO", "NUMPROCESSO", "NUMERO_PROCESSO")
			item := ContaIrregular{
				CPFCNPJ:             doc,
				Nome:                row.get("NOME", "RESPONSAVEL"),
				UF:                  row.get("UF", "SG_UF"),
				Municipio:           row.get("MUNICIPIO"),
				CargoFuncao:         row.get("CARGOFUNCAO", "CARGO_FUNCAO", "CARGO", "FUNCAO"),
				Entidade:            row.get("ENTIDADE", "ORGAO", "UNIDADE"),
				Processo:            proc,
				Deliberacao:         row.get("DELIBERACAO", "ACORDAO", "NUMACORDAO"),
				DataJulgamento:      row.get("DATAJULGAMENTO", "DATA_JULGAMENTO", "DATA_SESSAO"),
				DataTransitoJulgado: row.get("DATATRANSITOJULGADO", "DATA_TRANSITO_JULGADO", "TRANSITO_JULGADO"),
				DataFinal:           row.get("DATAFINAL", "DATA_FINAL", "DATA_LIMITE"),
				Situacao:            row.get("SITUACAO", "STATUS"),
				SnapshotAt:          firstNonEmpty(row.get("SNAPSHOT_AT", "DATA_ATUALIZACAO", "DATA_SNAPSHOT"), defaultSnapshot),
				SourceURL:           sourceURL,
				SourceRecord:        firstNonEmpty(doc, proc, fmt.Sprintf("cadirreg:%d", rowIdx)),
			}
			if err := fn(item); err != nil {
				return err
			}
		}
	})
}

func looksLikeJSON(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	return len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{')
}

type sancoesEnvelope[T any] struct {
	SnapshotAt  string `json:"snapshotAt,omitempty"`
	DataGeracao string `json:"dataGeracao,omitempty"`
	Items       []T    `json:"items,omitempty"`
	Dados       []T    `json:"dados,omitempty"`
	Resultado   []T    `json:"resultado,omitempty"`
	Registros   []T    `json:"registros,omitempty"`
}

func decodeSancoesJSON[T any](body []byte) ([]T, string, error) {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 {
		return nil, "", nil
	}
	if trimmed[0] == '[' {
		var items []T
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, "", fmt.Errorf("%w: invalid JSON array: %v", ErrUnsupportedFormat, err)
		}
		return items, "", nil
	}
	var env sancoesEnvelope[T]
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, "", fmt.Errorf("%w: invalid JSON object: %v", ErrUnsupportedFormat, err)
	}
	snap := firstNonEmpty(env.SnapshotAt, env.DataGeracao)
	switch {
	case len(env.Items) > 0:
		return env.Items, snap, nil
	case len(env.Dados) > 0:
		return env.Dados, snap, nil
	case len(env.Resultado) > 0:
		return env.Resultado, snap, nil
	case len(env.Registros) > 0:
		return env.Registros, snap, nil
	default:
		return nil, snap, nil
	}
}
