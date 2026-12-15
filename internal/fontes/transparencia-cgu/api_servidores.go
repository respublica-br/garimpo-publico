package transparenciacgu

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Servidores queries GET /api-de-dados/servidores with automatic pagination.
func (c *Client) Servidores(ctx context.Context, params ServidoresParams) (*ServidoresResult, error) {
	q := url.Values{}
	if raw := strings.TrimSpace(params.CPF); raw != "" {
		digits := sanitizeDigits(raw)
		if len(digits) != 11 {
			return nil, fmt.Errorf("%w: cpf must have 11 digits, got %q", ErrInvalidParams, params.CPF)
		}
		q.Set("cpf", digits)
	}
	addIfNonEmpty(q, "nome", params.Nome)
	addIfNonEmpty(q, "orgaoServidorLotacao", params.OrgaoServidorLotacao)
	addIfNonEmpty(q, "orgaoServidorExercicio", params.OrgaoServidorExercicio)
	if params.TipoServidor > 0 {
		q.Set("tipoServidor", strconv.Itoa(params.TipoServidor))
	}
	if params.SituacaoServidor > 0 {
		q.Set("situacaoServidor", strconv.Itoa(params.SituacaoServidor))
	}

	items, meta, err := collectPaginated(ctx, c, "/servidores", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *ServidorRegistro, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ServidoresResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

// ServidoresRemuneracao queries GET /api-de-dados/servidores/remuneracao with automatic pagination.
func (c *Client) ServidoresRemuneracao(ctx context.Context, params ServidoresRemuneracaoParams) (*ServidoresRemuneracaoResult, error) {
	q := url.Values{}
	var hasIdentifier bool
	if raw := strings.TrimSpace(params.CPF); raw != "" {
		digits := sanitizeDigits(raw)
		if len(digits) != 11 {
			return nil, fmt.Errorf("%w: cpf must have 11 digits, got %q", ErrInvalidParams, params.CPF)
		}
		q.Set("cpf", digits)
		hasIdentifier = true
	}
	if params.ID > 0 {
		q.Set("id", strconv.FormatInt(params.ID, 10))
		hasIdentifier = true
	}
	if !hasIdentifier {
		return nil, fmt.Errorf("%w: cpf or id is required for /servidores/remuneracao", ErrInvalidParams)
	}

	mesAno, err := normalizeMesAno(params.MesAno)
	if err != nil {
		return nil, err
	}
	q.Set("mesAno", mesAno)

	items, meta, err := collectPaginated(ctx, c, "/servidores/remuneracao", q, params.Pagina, params.MaxPages, params.CacheDays, func(item *ServidorRemuneracao, pageURL string) {
		item.SourceURL = pageURL
	})
	return &ServidoresRemuneracaoResult{
		Items:     items,
		NoContent: meta.NoContent,
		Manifests: meta.Manifests,
	}, err
}

func normalizeMesAno(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: mesAno is required (expected YYYYMM or YYYY-MM)", ErrInvalidParams)
	}
	compact := strings.ReplaceAll(s, "-", "")
	compact = strings.ReplaceAll(compact, "/", "")
	if len(compact) != 6 || !isASCIIDigits(compact) {
		return "", fmt.Errorf("%w: invalid mesAno %q (expected YYYYMM or YYYY-MM)", ErrInvalidParams, raw)
	}
	month, err := strconv.Atoi(compact[4:6])
	if err != nil || month < 1 || month > 12 {
		return "", fmt.Errorf("%w: invalid month in mesAno %q", ErrInvalidParams, raw)
	}
	return compact, nil
}
