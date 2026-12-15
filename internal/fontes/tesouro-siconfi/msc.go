package siconfi

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// MSC fetches Matriz de Saldos Contábeis rows from /msc_patrimonial,
// /msc_orcamentaria, or /msc_controle according to query.Natureza.
func (c *Client) MSC(ctx context.Context, query MSCQuery) (*MSCResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	endpointPath, minClass, maxClass, err := resolveMSCEndpoint(query.Natureza)
	if err != nil {
		return nil, err
	}
	idEnte, err := normalizeIDEnte(query.IDEnte)
	if err != nil {
		return nil, err
	}
	if query.AnoReferencia <= 0 {
		return nil, fmt.Errorf("%w: an_referencia must be positive", ErrInvalidParams)
	}
	if query.MesReferencia < 1 || query.MesReferencia > 12 {
		return nil, fmt.Errorf("%w: me_referencia must be between 1 and 12, got %d", ErrInvalidParams, query.MesReferencia)
	}
	if query.ClasseConta < minClass || query.ClasseConta > maxClass {
		return nil, fmt.Errorf("%w: classe_conta for %s must be between %d and %d, got %d", ErrInvalidParams, query.Natureza, minClass, maxClass, query.ClasseConta)
	}

	tipoMatriz := strings.ToUpper(strings.TrimSpace(query.TipoMatriz))
	if tipoMatriz == "" {
		tipoMatriz = "MSCC"
	}
	if tipoMatriz != "MSCC" && tipoMatriz != "MSCE" {
		return nil, fmt.Errorf("%w: co_tipo_matriz must be MSCC or MSCE, got %q", ErrInvalidParams, query.TipoMatriz)
	}

	idTV := strings.TrimSpace(query.IDTV)
	switch idTV {
	case "beginning_balance", "period_change", "ending_balance":
	default:
		return nil, fmt.Errorf("%w: id_tv must be beginning_balance, period_change, or ending_balance, got %q", ErrInvalidParams, query.IDTV)
	}

	q := url.Values{}
	q.Set("id_ente", idEnte)
	q.Set("an_referencia", strconv.Itoa(query.AnoReferencia))
	q.Set("me_referencia", strconv.Itoa(query.MesReferencia))
	q.Set("co_tipo_matriz", tipoMatriz)
	q.Set("classe_conta", strconv.Itoa(query.ClasseConta))
	q.Set("id_tv", idTV)

	items, manifests, hasMore, err := paginate(ctx, c, endpointPath, q, query.Offset, query.MaxPages, query.CacheDays, func(item *MSCItem, pageURL string) {
		item.SourceURL = pageURL
	})
	if err != nil {
		return nil, err
	}
	return &MSCResult{
		Natureza:  query.Natureza,
		Items:     items,
		HasMore:   hasMore,
		Manifests: manifests,
	}, nil
}

func resolveMSCEndpoint(natureza MSCNatureza) (path string, minClass, maxClass int, err error) {
	switch natureza {
	case MSCPatrimonial:
		return "/msc_patrimonial", 1, 4, nil
	case MSCOrcamentaria:
		return "/msc_orcamentaria", 5, 6, nil
	case MSCControle:
		return "/msc_controle", 7, 8, nil
	default:
		return "", 0, 0, fmt.Errorf("%w: invalid MSC natureza %q", ErrInvalidParams, natureza)
	}
}
