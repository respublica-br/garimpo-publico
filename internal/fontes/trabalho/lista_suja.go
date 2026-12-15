package trabalho

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

func (c *Client) fetchListaSujaPayload(ctx context.Context, rawURL string, cacheDays int) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   DataLicenseListaSuja,
		Frequency: "semiannual",
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %s", ErrDatasetUnavailable, rawURL)
		}
		return nil, err
	}
	return resp, nil
}

// StreamListaSuja fetches and streams the official Cadastro de Empregadores
// ("Lista Suja" do trabalho análogo à escravidão) snapshot, preserving dated
// snapshot metadata and coleta.Manifest provenance.
func (c *Client) StreamListaSuja(ctx context.Context, fn func(EmpregadorListaSuja) error) (coleta.Manifest, error) {
	return c.streamListaSuja(ctx, c.ListaSujaURL(), ParseOptions{Cadastro: CadastroPrincipal}, 0, fn)
}

// ListaSuja fetches and optionally filters the main Cadastro de Empregadores snapshot.
func (c *Client) ListaSuja(ctx context.Context, params ListaSujaParams) ([]EmpregadorListaSuja, coleta.Manifest, error) {
	var out []EmpregadorListaSuja
	manifest, err := c.streamListaSuja(ctx, c.ListaSujaURL(), ParseOptions{Cadastro: CadastroPrincipal}, params.CacheDays, func(item EmpregadorListaSuja) error {
		if !matchesListaSujaParams(item, params) {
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

// StreamCEAC fetches and streams the Cadastro de Empregadores em Ajustamento de
// Conduta (CEAC, Portaria Interministerial nº 18/2024, art. 6º), kept strictly
// separated from the main Cadastro de Empregadores.
func (c *Client) StreamCEAC(ctx context.Context, fn func(EmpregadorListaSuja) error) (coleta.Manifest, error) {
	return c.streamListaSuja(ctx, c.CEACURL(), ParseOptions{Cadastro: CadastroCEAC}, 0, fn)
}

// CEAC fetches and optionally filters the CEAC snapshot.
func (c *Client) CEAC(ctx context.Context, params ListaSujaParams) ([]EmpregadorListaSuja, coleta.Manifest, error) {
	var out []EmpregadorListaSuja
	manifest, err := c.streamListaSuja(ctx, c.CEACURL(), ParseOptions{Cadastro: CadastroCEAC}, params.CacheDays, func(item EmpregadorListaSuja) error {
		if !matchesListaSujaParams(item, params) {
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

// StreamListaSujaURL fetches and streams a Lista Suja or CEAC payload (CSV, ZIP,
// or JSON) from an explicit URL, using opts for default Cadastro, SnapshotAt,
// and cache settings.
func (c *Client) StreamListaSujaURL(ctx context.Context, rawURL string, opts ParseOptions, cacheDays int, fn func(EmpregadorListaSuja) error) (coleta.Manifest, error) {
	return c.streamListaSuja(ctx, rawURL, opts, cacheDays, fn)
}

func (c *Client) streamListaSuja(
	ctx context.Context,
	rawURL string,
	opts ParseOptions,
	cacheDays int,
	fn func(EmpregadorListaSuja) error,
) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	resp, err := c.fetchListaSujaPayload(ctx, rawURL, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if opts.SnapshotAt == "" {
		opts.SnapshotAt = resp.Manifest.FetchedAt
	}
	if opts.SourceURL == "" {
		opts.SourceURL = rawURL
	}
	if err := parseListaSujaBytes(resp.Body, opts, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseListaSuja streams EmpregadorListaSuja records directly from r (CSV, JSON,
// or ZIP) with default CadastroPrincipal provenance.
func ParseListaSuja(r io.Reader, fn func(EmpregadorListaSuja) error) error {
	return ParseListaSujaWithOptions(r, ParseOptions{Cadastro: CadastroPrincipal}, fn)
}

// ParseListaSujaWithOptions streams EmpregadorListaSuja records directly from r
// (CSV, JSON, or ZIP) using opts as fallback metadata.
func ParseListaSujaWithOptions(r io.Reader, opts ParseOptions, fn func(EmpregadorListaSuja) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	if r == nil {
		return fmt.Errorf("%w: nil reader", ErrUnsupportedFormat)
	}
	kind, br, err := inspectStream(r)
	if err != nil {
		return err
	}
	switch kind {
	case payloadZIP:
		data, err := io.ReadAll(br)
		if err != nil {
			return fmt.Errorf("trabalho: read ZIP payload: %w", err)
		}
		return ParseListaSujaZIP(bytes.NewReader(data), int64(len(data)), opts, fn)
	case payloadJSON:
		return streamListaSujaJSON(br, opts, fn)
	default:
		return streamListaSujaCSV(br, opts, fn)
	}
}

// ParseListaSujaZIP streams EmpregadorListaSuja records from a ZIP archive via io.ReaderAt.
func ParseListaSujaZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(EmpregadorListaSuja) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamZIPReaderAt(r, size, func(entry io.Reader) error {
		return ParseListaSujaWithOptions(entry, opts, fn)
	})
}

func parseListaSujaBytes(body []byte, opts ParseOptions, fn func(EmpregadorListaSuja) error) error {
	if len(body) >= 4 && bytes.Equal(body[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		return ParseListaSujaZIP(bytes.NewReader(body), int64(len(body)), opts, fn)
	}
	return ParseListaSujaWithOptions(bytes.NewReader(body), opts, fn)
}

func streamListaSujaJSON(r io.Reader, opts ParseOptions, fn func(EmpregadorListaSuja) error) error {
	rowIdx := 0
	return streamJSONRecords(r, func(item *EmpregadorListaSuja, envelopeSnapshot string) {
		rowIdx++
		if item.Cadastro == "" {
			item.Cadastro = firstCadastro(opts.Cadastro, CadastroPrincipal)
		}
		item.UF = strings.ToUpper(strings.TrimSpace(item.UF))
		item.Municipio = strings.TrimSpace(item.Municipio)
		item.Empregador = strings.TrimSpace(item.Empregador)
		item.CNPJCPF = strings.TrimSpace(item.CNPJCPF)
		item.Estabelecimento = strings.TrimSpace(item.Estabelecimento)
		item.CNAE = strings.TrimSpace(item.CNAE)
		item.SnapshotAt = firstNonEmpty(item.SnapshotAt, envelopeSnapshot, opts.SnapshotAt)
		item.SourceURL = firstNonEmpty(item.SourceURL, opts.SourceURL)
		item.SourceRecord = firstNonEmpty(item.SourceRecord, item.CNPJCPF, item.ID, fmt.Sprintf("lista-suja:%d", rowIdx))
	}, fn)
}

func streamListaSujaCSV(r io.Reader, opts ParseOptions, fn func(EmpregadorListaSuja) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	defaultCadastro := firstCadastro(opts.Cadastro, CadastroPrincipal)
	defaultSnapshot := firstNonEmpty(reader.snapshotDate, opts.SnapshotAt)

	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}

		id := row.get("ID", "CODIGO", "SEQ", "ITEM")
		uf := strings.ToUpper(row.get("UF", "SG_UF", "ESTADO"))
		municipio := row.get("MUNICIPIO", "NM_MUNICIPIO", "NOME_MUNICIPIO", "CIDADE")
		empregador := row.get("EMPREGADOR", "NOME_EMPREGADOR", "RAZAO_SOCIAL", "NOME")
		cnpjCPF := row.get("CNPJ_CPF", "CPF_CNPJ", "CPFCNPJ", "CNPJCPF", "CNPJ", "CPF", "DOCUMENTO")
		estabelecimento := row.get("ESTABELECIMENTO", "NOME_FANTASIA", "FAZENDA", "LOCAL")
		cnae := row.get("CNAE", "CODIGO_CNAE", "COD_CNAE", "CNAE_PRINCIPAL")

		// Skip footer/totalizer lines that carry no employer identity or location.
		if cnpjCPF == "" && uf == "" && municipio == "" && (empregador == "" || isTotalizerLabel(empregador)) {
			continue
		}

		rowIdx++
		ano, _ := strconv.Atoi(row.get("ANO", "ANO_INCLUSAO", "ANO_DECISAO"))
		trabalhadores, _ := parseIntTolerant(row.get(
			"TRABALHADORES_ENVOLVIDOS",
			"QTDE_TRABALHADORES",
			"QTD_TRABALHADORES",
			"QT_TRABALHADORES",
			"NUM_TRABALHADORES",
			"TRABALHADORES",
			"TRABALHADORES_RESGATADOS",
		))
		decisao := row.get(
			"DECISAO_ADMINISTRATIVA",
			"DECISAO_ADMINISTRATIVA_DE_PROCEDENCIA",
			"DATA_DECISAO",
			"DECISAO",
		)
		inclusao := row.get(
			"DATA_INCLUSAO",
			"INCLUSAO_NO_CADASTRO",
			"INCLUSAO_NO_CADASTRO_DE_EMPREGADORES",
			"INCLUSAO",
		)
		cadastro := parseCadastroTipo(row.get("CADASTRO", "TIPO_CADASTRO"), defaultCadastro)
		snapshot := firstNonEmpty(
			row.get("SNAPSHOT_AT", "SNAPSHOT", "DATA_SNAPSHOT", "DATA_ATUALIZACAO", "ATUALIZADO_EM"),
			defaultSnapshot,
		)

		item := EmpregadorListaSuja{
			Cadastro:                cadastro,
			ID:                      id,
			Ano:                     ano,
			UF:                      uf,
			Municipio:               municipio,
			Empregador:              empregador,
			CNPJCPF:                 cnpjCPF,
			Estabelecimento:         estabelecimento,
			CNAE:                    cnae,
			TrabalhadoresEnvolvidos: trabalhadores,
			DecisaoAdministrativa:   decisao,
			DataInclusao:            inclusao,
			SnapshotAt:              snapshot,
			SourceURL:               opts.SourceURL,
			SourceRecord:            firstNonEmpty(cnpjCPF, id, fmt.Sprintf("lista-suja:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func isTotalizerLabel(s string) bool {
	norm := normalizeSearchText(s)
	return norm == "TOTAL" || strings.HasPrefix(norm, "TOTAL ") || strings.HasPrefix(norm, "TOTAL:") || norm == "SUBTOTAL"
}

func firstCadastro(a, b CadastroTipo) CadastroTipo {
	if a != "" {
		return a
	}
	return b
}

func parseCadastroTipo(raw string, fallback CadastroTipo) CadastroTipo {
	norm := normalizeSearchText(raw)
	switch {
	case norm == "":
		return fallback
	case strings.Contains(norm, "CEAC") || strings.Contains(norm, "AJUSTAMENTO"):
		return CadastroCEAC
	case strings.Contains(norm, "PRINCIPAL") || strings.Contains(norm, "LISTA SUJA") || strings.Contains(norm, "CADASTRO DE EMPREGADORES"):
		return CadastroPrincipal
	default:
		return CadastroTipo(strings.ToUpper(strings.TrimSpace(raw)))
	}
}

func matchesListaSujaParams(item EmpregadorListaSuja, params ListaSujaParams) bool {
	if docFilter := strings.TrimSpace(params.CPFCNPJ); docFilter != "" {
		wantDigits := digitsOnly(docFilter)
		gotDigits := digitsOnly(item.CNPJCPF)
		if wantDigits != "" {
			if gotDigits != wantDigits {
				return false
			}
		} else if !strings.EqualFold(strings.TrimSpace(item.CNPJCPF), docFilter) {
			return false
		}
	}
	if ufFilter := strings.TrimSpace(params.UF); ufFilter != "" {
		if !strings.EqualFold(strings.TrimSpace(item.UF), ufFilter) {
			return false
		}
	}
	if empFilter := normalizeSearchText(params.Empregador); empFilter != "" {
		if !strings.Contains(normalizeSearchText(item.Empregador), empFilter) {
			return false
		}
	}
	if munFilter := normalizeSearchText(params.Municipio); munFilter != "" {
		if !strings.Contains(normalizeSearchText(item.Municipio), munFilter) {
			return false
		}
	}
	if params.MinTrabalhadores > 0 && item.TrabalhadoresEnvolvidos < params.MinTrabalhadores {
		return false
	}
	return true
}
