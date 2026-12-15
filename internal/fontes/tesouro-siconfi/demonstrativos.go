package siconfi

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// RREO fetches Relatório Resumido da Execução Orçamentária rows from /rreo
// with automatic offset/hasMore pagination.
func (c *Client) RREO(ctx context.Context, query RREOQuery) (*RREOResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	idEnte, err := normalizeIDEnte(query.IDEnte)
	if err != nil {
		return nil, err
	}
	if query.AnoExercicio <= 0 {
		return nil, fmt.Errorf("%w: an_exercicio must be positive", ErrInvalidParams)
	}
	if query.Periodo < 1 || query.Periodo > 6 {
		return nil, fmt.Errorf("%w: nr_periodo for RREO must be between 1 and 6, got %d", ErrInvalidParams, query.Periodo)
	}

	tipo := strings.TrimSpace(query.TipoDemonstrativo)
	if tipo == "" {
		tipo = "RREO"
	}
	if tipo != "RREO" && tipo != "RREO Simplificado" {
		return nil, fmt.Errorf("%w: co_tipo_demonstrativo for RREO must be %q or %q, got %q", ErrInvalidParams, "RREO", "RREO Simplificado", query.TipoDemonstrativo)
	}

	esfera, err := normalizeOptionalEsfera(query.Esfera)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("an_exercicio", strconv.Itoa(query.AnoExercicio))
	q.Set("nr_periodo", strconv.Itoa(query.Periodo))
	q.Set("co_tipo_demonstrativo", tipo)
	q.Set("id_ente", idEnte)
	addIfNonEmpty(q, "no_anexo", query.Anexo)
	addIfNonEmpty(q, "co_esfera", esfera)

	items, manifests, hasMore, err := paginate(ctx, c, "/rreo", q, query.Offset, query.MaxPages, query.CacheDays, func(item *DemonstrativoItem, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &RREOResult{
		Items:     items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}

// RGF fetches Relatório de Gestão Fiscal rows from /rgf with automatic
// offset/hasMore pagination.
func (c *Client) RGF(ctx context.Context, query RGFQuery) (*RGFResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	idEnte, err := normalizeIDEnte(query.IDEnte)
	if err != nil {
		return nil, err
	}
	if query.AnoExercicio <= 0 {
		return nil, fmt.Errorf("%w: an_exercicio must be positive", ErrInvalidParams)
	}

	periodicidade := strings.ToUpper(strings.TrimSpace(query.Periodicidade))
	if periodicidade == "" {
		periodicidade = "Q"
	}
	switch periodicidade {
	case "Q":
		if query.Periodo < 1 || query.Periodo > 3 {
			return nil, fmt.Errorf("%w: nr_periodo for quadrimestral RGF must be between 1 and 3, got %d", ErrInvalidParams, query.Periodo)
		}
	case "S":
		if query.Periodo < 1 || query.Periodo > 2 {
			return nil, fmt.Errorf("%w: nr_periodo for semestral RGF must be between 1 and 2, got %d", ErrInvalidParams, query.Periodo)
		}
	default:
		return nil, fmt.Errorf("%w: in_periodicidade must be Q or S, got %q", ErrInvalidParams, query.Periodicidade)
	}

	tipo := strings.TrimSpace(query.TipoDemonstrativo)
	if tipo == "" {
		tipo = "RGF"
	}
	if tipo != "RGF" && tipo != "RGF Simplificado" {
		return nil, fmt.Errorf("%w: co_tipo_demonstrativo for RGF must be %q or %q, got %q", ErrInvalidParams, "RGF", "RGF Simplificado", query.TipoDemonstrativo)
	}

	poder := strings.ToUpper(strings.TrimSpace(query.Poder))
	switch poder {
	case "E", "L", "J", "M", "D":
	default:
		return nil, fmt.Errorf("%w: co_poder must be one of E, L, J, M, D, got %q", ErrInvalidParams, query.Poder)
	}

	esfera, err := normalizeOptionalEsfera(query.Esfera)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("an_exercicio", strconv.Itoa(query.AnoExercicio))
	q.Set("in_periodicidade", periodicidade)
	q.Set("nr_periodo", strconv.Itoa(query.Periodo))
	q.Set("co_tipo_demonstrativo", tipo)
	q.Set("co_poder", poder)
	q.Set("id_ente", idEnte)
	addIfNonEmpty(q, "no_anexo", query.Anexo)
	addIfNonEmpty(q, "co_esfera", esfera)

	items, manifests, hasMore, err := paginate(ctx, c, "/rgf", q, query.Offset, query.MaxPages, query.CacheDays, func(item *DemonstrativoItem, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &RGFResult{
		Items:     items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}

// DCA fetches Declaração de Contas Anuais rows from /dca with automatic
// offset/hasMore pagination.
func (c *Client) DCA(ctx context.Context, query DCAQuery) (*DCAResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	idEnte, err := normalizeIDEnte(query.IDEnte)
	if err != nil {
		return nil, err
	}
	if query.AnoExercicio <= 0 {
		return nil, fmt.Errorf("%w: an_exercicio must be positive", ErrInvalidParams)
	}

	q := url.Values{}
	q.Set("an_exercicio", strconv.Itoa(query.AnoExercicio))
	q.Set("id_ente", idEnte)
	addIfNonEmpty(q, "no_anexo", query.Anexo)

	items, manifests, hasMore, err := paginate(ctx, c, "/dca", q, query.Offset, query.MaxPages, query.CacheDays, func(item *DemonstrativoItem, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &DCAResult{
		Items:     items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}

func normalizeOptionalEsfera(esfera string) (string, error) {
	trimmed := strings.ToUpper(strings.TrimSpace(esfera))
	if trimmed == "" {
		return "", nil
	}
	switch trimmed {
	case "M", "E", "D", "U":
		return trimmed, nil
	default:
		return "", fmt.Errorf("%w: co_esfera must be one of M, E, D, U, got %q", ErrInvalidParams, esfera)
	}
}
