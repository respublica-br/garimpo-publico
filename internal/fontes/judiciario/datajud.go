package judiciario

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

// SearchByCNJ looks up a single judicial process by its 20-digit CNJ number
// (formatted or unformatted) in the specified DataJud tribunal index.
func (c *Client) SearchByCNJ(ctx context.Context, tribunal, numeroCNJ string) (*Processo, coleta.Manifest, error) {
	cnj, err := parseCNJ(numeroCNJ)
	if err != nil {
		return nil, coleta.Manifest{}, err
	}

	res, err := c.SearchPage(ctx, SearchParams{
		Tribunal:       tribunal,
		NumeroProcesso: cnj.String(),
		Size:           1,
	})
	if err != nil {
		return nil, coleta.Manifest{}, err
	}
	if len(res.Processos) == 0 {
		return nil, res.Manifest, fmt.Errorf("%w: %s in %s", ErrProcessoNotFound, cnj.String(), res.Tribunal)
	}

	proc := res.Processos[0]
	return &proc, res.Manifest, nil
}

// SearchPage executes a single _search request against the DataJud tribunal
// index using params (including an optional SearchAfter cursor).
func (c *Client) SearchPage(ctx context.Context, params SearchParams) (*SearchResult, error) {
	endpoint, err := c.SearchEndpoint(params.Tribunal)
	if err != nil {
		return nil, err
	}

	body, err := c.buildSearchBody(params)
	if err != nil {
		return nil, err
	}

	var raw esSearchResponse
	manifest, err := c.postJSON(ctx, endpoint, body, &raw)
	if err != nil {
		return nil, err
	}

	slug, _ := normalizeTribunal(params.Tribunal)
	processos := make([]Processo, len(raw.Hits.Hits))
	var nextCursor []json.RawMessage
	for i, hit := range raw.Hits.Hits {
		proc := hit.Source
		proc.ID = hit.ID
		proc.Index = hit.Index
		proc.SourceURL = endpoint
		proc.Sort = cloneRawMessages(hit.Sort)
		processos[i] = proc
		if i == len(raw.Hits.Hits)-1 && len(hit.Sort) > 0 {
			nextCursor = cloneRawMessages(hit.Sort)
		}
	}

	return &SearchResult{
		Tribunal:        slug,
		SourceURL:       endpoint,
		Total:           raw.Hits.Total.Value,
		TotalRelation:   raw.Hits.Total.Relation,
		Processos:       processos,
		NextSearchAfter: nextCursor,
		Manifest:        manifest,
		Manifests:       []coleta.Manifest{manifest},
	}, nil
}

// Search executes a DataJud _search query and automatically follows
// search_after cursors across pages until exhausted or MaxPages is reached.
func (c *Client) Search(ctx context.Context, params SearchParams) (*SearchResult, error) {
	if params.MaxPages < 0 {
		return nil, fmt.Errorf("%w: maxPages must not be negative", ErrInvalidParams)
	}

	pageSize := c.effectivePageSize(params.Size)
	if params.Size < 0 || pageSize > MaxPageSize {
		return nil, fmt.Errorf("%w: size must be between 1 and %d", ErrInvalidParams, MaxPageSize)
	}

	current := params
	current.Size = pageSize
	current.SearchAfter = cloneRawMessages(params.SearchAfter)

	var combined SearchResult
	seenCursors := make(map[string]bool)
	pages := 0

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		page, err := c.SearchPage(ctx, current)
		if err != nil {
			return nil, err
		}

		if pages == 0 {
			combined.Tribunal = page.Tribunal
			combined.SourceURL = page.SourceURL
			combined.Total = page.Total
			combined.TotalRelation = page.TotalRelation
			combined.Manifest = page.Manifest
		}
		combined.Manifests = append(combined.Manifests, page.Manifest)
		combined.Processos = append(combined.Processos, page.Processos...)
		combined.NextSearchAfter = cloneRawMessages(page.NextSearchAfter)

		pages++
		if shouldStopSearchAfter(len(page.Processos), pageSize, page.NextSearchAfter, pages, params.MaxPages) {
			break
		}

		cursorKey := cursorSignature(page.NextSearchAfter)
		if seenCursors[cursorKey] {
			return nil, fmt.Errorf("%w: %s", ErrPaginationCycle, cursorKey)
		}
		seenCursors[cursorKey] = true
		current.SearchAfter = cloneRawMessages(page.NextSearchAfter)
	}

	return &combined, nil
}

// IterSearch returns a lazy Go iterator over processes matching params,
// paginating automatically via Elasticsearch search_after.
func (c *Client) IterSearch(ctx context.Context, params SearchParams) iter.Seq2[Processo, error] {
	return func(yield func(Processo, error) bool) {
		var zero Processo
		if params.MaxPages < 0 {
			yield(zero, fmt.Errorf("%w: maxPages must not be negative", ErrInvalidParams))
			return
		}

		pageSize := c.effectivePageSize(params.Size)
		if params.Size < 0 || pageSize > MaxPageSize {
			yield(zero, fmt.Errorf("%w: size must be between 1 and %d", ErrInvalidParams, MaxPageSize))
			return
		}

		current := params
		current.Size = pageSize
		current.SearchAfter = cloneRawMessages(params.SearchAfter)

		seenCursors := make(map[string]bool)
		pages := 0

		for {
			if err := ctx.Err(); err != nil {
				yield(zero, err)
				return
			}

			page, err := c.SearchPage(ctx, current)
			if err != nil {
				yield(zero, err)
				return
			}

			for _, proc := range page.Processos {
				if !yield(proc, nil) {
					return
				}
			}

			pages++
			if shouldStopSearchAfter(len(page.Processos), pageSize, page.NextSearchAfter, pages, params.MaxPages) {
				return
			}

			cursorKey := cursorSignature(page.NextSearchAfter)
			if seenCursors[cursorKey] {
				yield(zero, fmt.Errorf("%w: %s", ErrPaginationCycle, cursorKey))
				return
			}
			seenCursors[cursorKey] = true
			current.SearchAfter = cloneRawMessages(page.NextSearchAfter)
		}
	}
}

func (c *Client) effectivePageSize(requested int) int {
	if requested > 0 {
		return requested
	}
	if c.pageSize > 0 {
		return c.pageSize
	}
	return DefaultPageSize
}

func (c *Client) buildSearchBody(params SearchParams) (map[string]any, error) {
	if params.Size < 0 || params.Size > MaxPageSize {
		return nil, fmt.Errorf("%w: size must be between 1 and %d", ErrInvalidParams, MaxPageSize)
	}
	size := c.effectivePageSize(params.Size)

	var query map[string]any
	if params.RawQuery != nil {
		query = params.RawQuery
	} else {
		var err error
		query, err = buildESQuery(params)
		if err != nil {
			return nil, err
		}
	}

	body := map[string]any{
		"size":  size,
		"query": query,
		"sort": []map[string]any{
			{"@timestamp": map[string]string{"order": "asc"}},
		},
	}
	if len(params.SearchAfter) > 0 {
		body["search_after"] = params.SearchAfter
	}
	return body, nil
}

func buildESQuery(params SearchParams) (map[string]any, error) {
	var must []map[string]any

	if rawCNJ := strings.TrimSpace(params.NumeroProcesso); rawCNJ != "" {
		cnj, err := parseCNJ(rawCNJ)
		if err != nil {
			return nil, err
		}
		must = append(must, map[string]any{
			"match": map[string]any{
				"numeroProcesso": cnj.String(),
			},
		})
	}

	if params.ClasseCodigo < 0 {
		return nil, fmt.Errorf("%w: classeCodigo must not be negative", ErrInvalidParams)
	}
	if params.ClasseCodigo > 0 {
		must = append(must, map[string]any{
			"term": map[string]any{
				"classe.codigo": params.ClasseCodigo,
			},
		})
	}
	if name := strings.TrimSpace(params.ClasseNome); name != "" {
		must = append(must, map[string]any{
			"match": map[string]any{
				"classe.nome": name,
			},
		})
	}

	if params.AssuntoCodigo < 0 {
		return nil, fmt.Errorf("%w: assuntoCodigo must not be negative", ErrInvalidParams)
	}
	if params.AssuntoCodigo > 0 {
		must = append(must, map[string]any{
			"term": map[string]any{
				"assuntos.codigo": params.AssuntoCodigo,
			},
		})
	}
	if name := strings.TrimSpace(params.AssuntoNome); name != "" {
		must = append(must, map[string]any{
			"match": map[string]any{
				"assuntos.nome": name,
			},
		})
	}

	if params.OrgaoJulgadorCodigo < 0 {
		return nil, fmt.Errorf("%w: orgaoJulgadorCodigo must not be negative", ErrInvalidParams)
	}
	if params.OrgaoJulgadorCodigo > 0 {
		must = append(must, map[string]any{
			"term": map[string]any{
				"orgaoJulgador.codigo": params.OrgaoJulgadorCodigo,
			},
		})
	}

	if grau := strings.TrimSpace(params.Grau); grau != "" {
		must = append(must, map[string]any{
			"term": map[string]any{
				"grau": grau,
			},
		})
	}

	if r, err := buildDateRangeClause("dataAjuizamento", params.AjuizamentoDesde, params.AjuizamentoAte); err != nil {
		return nil, err
	} else if r != nil {
		must = append(must, r)
	}

	if r, err := buildDateRangeClause("dataHoraUltimaAtualizacao", params.AtualizacaoDesde, params.AtualizacaoAte); err != nil {
		return nil, err
	} else if r != nil {
		must = append(must, r)
	}

	if len(must) == 0 {
		if params.MatchAll {
			return map[string]any{"match_all": map[string]any{}}, nil
		}
		return nil, fmt.Errorf("%w: at least one search filter or MatchAll=true is required", ErrInvalidParams)
	}
	if len(must) == 1 {
		return must[0], nil
	}
	return map[string]any{
		"bool": map[string]any{
			"must": must,
		},
	}, nil
}

func buildDateRangeClause(field, sinceRaw, untilRaw string) (map[string]any, error) {
	since := strings.TrimSpace(sinceRaw)
	until := strings.TrimSpace(untilRaw)
	if since == "" && until == "" {
		return nil, nil
	}

	var sinceTime, untilTime time.Time
	var hasSince, hasUntil bool
	if since != "" {
		t, err := parseFlexibleDateTime(since)
		if err != nil {
			return nil, fmt.Errorf("%w: %s start date %q: %v", ErrInvalidParams, field, sinceRaw, err)
		}
		sinceTime = t
		hasSince = true
	}
	if until != "" {
		t, err := parseFlexibleDateTime(until)
		if err != nil {
			return nil, fmt.Errorf("%w: %s end date %q: %v", ErrInvalidParams, field, untilRaw, err)
		}
		untilTime = t
		hasUntil = true
	}
	if hasSince && hasUntil && sinceTime.After(untilTime) {
		return nil, fmt.Errorf("%w: %s start date (%s) must not be after end date (%s)", ErrInvalidParams, field, since, until)
	}

	bounds := make(map[string]string, 2)
	if hasSince {
		bounds["gte"] = since
	}
	if hasUntil {
		bounds["lte"] = until
	}
	return map[string]any{
		"range": map[string]any{
			field: bounds,
		},
	}, nil
}

func parseFlexibleDateTime(val string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, val); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("expected YYYY-MM-DD or RFC3339")
}

func parseCNJ(raw string) (identificadores.CNJ, error) {
	cnj, err := identificadores.ParseCNJ(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidCNJ, err)
	}
	return cnj, nil
}

func normalizeTribunal(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if slug == "" {
		return "", fmt.Errorf("%w: tribunal must not be empty", ErrInvalidParams)
	}
	for i := 0; i < len(slug); i++ {
		ch := slug[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			continue
		}
		return "", fmt.Errorf("%w: invalid tribunal alias %q", ErrInvalidParams, raw)
	}
	return slug, nil
}

func shouldStopSearchAfter(hitCount, pageSize int, nextCursor []json.RawMessage, pages, maxPages int) bool {
	if hitCount == 0 || len(nextCursor) == 0 {
		return true
	}
	if maxPages > 0 && pages >= maxPages {
		return true
	}
	return hitCount < pageSize
}

func cursorSignature(cursor []json.RawMessage) string {
	b, _ := json.Marshal(cursor)
	return string(b)
}

func cloneRawMessages(src []json.RawMessage) []json.RawMessage {
	if len(src) == 0 {
		return nil
	}
	out := make([]json.RawMessage, len(src))
	for i, item := range src {
		out[i] = slices.Clone(item)
	}
	return out
}
