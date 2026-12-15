package pncp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

func (c *Client) getWithItemRetry(
	ctx context.Context,
	rawURL string,
	cacheDays int,
) ([]byte, bool, coleta.Manifest, error) {
	maxTries := 1 + c.itemRetryAttempts
	for attempt := 0; attempt < maxTries; attempt++ {
		cd := cacheDays
		if attempt > 0 {
			// Bypass any 404 written during a failed prior attempt in the same call.
			cd = 0
		}
		body, noContent, manifest, err := c.getRawOrNoContent(ctx, rawURL, coleta.FetchOptions{CacheDays: cd})
		if err == nil {
			return body, noContent, manifest, nil
		}
		var httpErr *coleta.HTTPError
		if !errors.As(err, &httpErr) || (httpErr.StatusCode != http.StatusForbidden && httpErr.StatusCode != http.StatusNotFound) {
			return nil, false, manifest, err
		}
		if attempt == maxTries-1 {
			return nil, false, manifest, err
		}
		if err := sleepContext(ctx, c.itemRetryDelay); err != nil {
			return nil, false, manifest, err
		}
	}
	return nil, false, coleta.Manifest{}, fmt.Errorf("pncp: exhausted item retries for %s", rawURL)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) fetchExpectedItemCount(
	ctx context.Context,
	baseCompraURL string,
	cacheDays int,
) (*int, int, *coleta.Manifest, error) {
	countURL := baseCompraURL + "/itens/quantidade"
	body, noContent, manifest, err := c.getWithItemRetry(ctx, countURL, cacheDays)
	if err != nil {
		var httpErr *coleta.HTTPError
		if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusForbidden || httpErr.StatusCode == http.StatusNotFound) {
			if m, ok := c.httpClient.Sources()[countURL]; ok {
				return nil, httpErr.StatusCode, &m, nil
			}
			return nil, httpErr.StatusCode, nil, nil
		}
		return nil, 0, nil, err
	}
	if noContent {
		return nil, http.StatusNoContent, &manifest, nil
	}

	n, parseErr := parseItemCount(body)
	if parseErr != nil {
		return nil, manifest.HTTPStatus, &manifest, fmt.Errorf("pncp: invalid /itens/quantidade payload from %s: %w", countURL, parseErr)
	}
	return &n, manifest.HTTPStatus, &manifest, nil
}

func parseItemCount(body []byte) (int, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return 0, errors.New("empty response body")
	}
	if trimmed[0] == '{' {
		var obj struct {
			Quantidade *int `json:"quantidade"`
			Total      *int `json:"total"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return 0, err
		}
		if obj.Quantidade != nil {
			return *obj.Quantidade, nil
		}
		if obj.Total != nil {
			return *obj.Total, nil
		}
		return 0, errors.New("object missing quantidade field")
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// Itens fetches all items for a procurement from
// GET /orgaos/{cnpj}/compras/{ano}/{sequencial}/itens using explicit
// tamanhoPagina pagination (default 500 to avoid PNCP's silent 10-item cap),
// validates the total retrieved count against /itens/quantidade (or ExpectedCount),
// retries intermittent 403/404 responses, and signals partial coverage explicitly
// instead of silently returning an empty list.
func (c *Client) Itens(ctx context.Context, ref CompraRef, opts ItensParams) (*ItensResult, error) {
	validRef, err := ref.Validate()
	if err != nil {
		return nil, err
	}

	pageSize := opts.TamanhoPagina
	if pageSize <= 0 {
		pageSize = c.itemPageSize
	}

	baseCompraURL := fmt.Sprintf("%s/orgaos/%s/compras/%d/%d",
		c.pncpBaseURL, validRef.CNPJ, validRef.Ano, validRef.Sequencial)

	res := &ItensResult{}

	if opts.ExpectedCount != nil {
		v := *opts.ExpectedCount
		res.ExpectedCount = &v
		res.CountVerified = true
	} else {
		expected, checkStatus, countManifest, err := c.fetchExpectedItemCount(ctx, baseCompraURL, opts.CacheDays)
		if countManifest != nil {
			res.Manifests = append(res.Manifests, *countManifest)
		}
		res.CountCheckStatus = checkStatus
		if err != nil {
			return res, err
		}
		if expected != nil {
			res.ExpectedCount = expected
			res.CountVerified = true
		}
	}

	seenItems := make(map[int]bool)
	page := 1
	var lastPageURL string
	var lastStatus int

	for {
		q := url.Values{}
		q.Set("pagina", strconv.Itoa(page))
		q.Set("tamanhoPagina", strconv.Itoa(pageSize))
		pageURL := baseCompraURL + "/itens?" + q.Encode()
		lastPageURL = pageURL

		body, noContent, manifest, err := c.getWithItemRetry(ctx, pageURL, opts.CacheDays)
		if err != nil {
			var httpErr *coleta.HTTPError
			if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusForbidden || httpErr.StatusCode == http.StatusNotFound) {
				if m, ok := c.httpClient.Sources()[pageURL]; ok {
					res.Manifests = append(res.Manifests, m)
				}
				res.RetrievedCount = len(res.Itens)
				res.Partial = true
				res.PartialStatusCode = httpErr.StatusCode
				res.PartialReason = fmt.Sprintf("HTTP %d on %s", httpErr.StatusCode, pageURL)
				return res, &PartialCoverageError{
					URL:        pageURL,
					StatusCode: httpErr.StatusCode,
					Expected:   res.ExpectedCount,
					Retrieved:  len(res.Itens),
					Reason:     res.PartialReason,
					Err:        httpErr,
				}
			}
			res.RetrievedCount = len(res.Itens)
			return res, err
		}

		res.Manifests = append(res.Manifests, manifest)
		lastStatus = manifest.HTTPStatus

		if noContent {
			if page == 1 {
				res.NoContent = true
			}
			break
		}

		pageItems, err := decodeListOrEnvelope[Item](body, "data", "itens")
		if err != nil {
			res.RetrievedCount = len(res.Itens)
			return res, fmt.Errorf("pncp: invalid /itens JSON from %s: %w", pageURL, err)
		}
		if len(pageItems) == 0 {
			break
		}

		newInPage := 0
		for _, item := range pageItems {
			if !seenItems[item.NumeroItem] {
				seenItems[item.NumeroItem] = true
				newInPage++
			}
			item.SourceURL = pageURL
			item.SourceRecord = fmt.Sprintf("%s#%d", validRef.String(), item.NumeroItem)
			res.Itens = append(res.Itens, item)
		}
		if newInPage == 0 && page > 1 {
			res.RetrievedCount = len(res.Itens)
			return res, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL)
		}

		if res.ExpectedCount != nil && len(res.Itens) >= *res.ExpectedCount {
			break
		}
		if len(pageItems) < pageSize {
			break
		}
		page++
	}

	res.RetrievedCount = len(res.Itens)

	if res.ExpectedCount != nil && res.RetrievedCount != *res.ExpectedCount {
		res.Partial = true
		res.PartialStatusCode = lastStatus
		res.PartialReason = fmt.Sprintf("item count mismatch: got %d, expected %d", res.RetrievedCount, *res.ExpectedCount)
		return res, &PartialCoverageError{
			URL:        lastPageURL,
			StatusCode: lastStatus,
			Expected:   res.ExpectedCount,
			Retrieved:  res.RetrievedCount,
			Reason:     res.PartialReason,
			Err:        fmt.Errorf("%w: got %d, want %d", ErrItemCountMismatch, res.RetrievedCount, *res.ExpectedCount),
		}
	}

	if !res.CountVerified && (res.CountCheckStatus == http.StatusForbidden || (res.CountCheckStatus == http.StatusNotFound && res.RetrievedCount == 0)) {
		res.Partial = true
		res.PartialStatusCode = res.CountCheckStatus
		res.PartialReason = fmt.Sprintf("HTTP %d on /itens/quantidade (retrieved %d)", res.CountCheckStatus, res.RetrievedCount)
		return res, &PartialCoverageError{
			URL:        baseCompraURL + "/itens/quantidade",
			StatusCode: res.CountCheckStatus,
			Retrieved:  res.RetrievedCount,
			Reason:     res.PartialReason,
			Err: &coleta.HTTPError{
				URL:        baseCompraURL + "/itens/quantidade",
				StatusCode: res.CountCheckStatus,
				Message:    http.StatusText(res.CountCheckStatus),
			},
		}
	}

	return res, nil
}

// Resultados fetches winning/homologated results for a specific item from
// GET /orgaos/{cnpj}/compras/{ano}/{sequencial}/itens/{numeroItem}/resultados,
// treating HTTP 204 as a legitimate empty result.
func (c *Client) Resultados(ctx context.Context, ref CompraRef, numeroItem int, opts ResultadosParams) (*ResultadosResult, error) {
	validRef, err := ref.Validate()
	if err != nil {
		return nil, err
	}
	if numeroItem <= 0 {
		return nil, fmt.Errorf("%w: numeroItem must be positive, got %d", ErrInvalidKey, numeroItem)
	}

	rawURL := fmt.Sprintf("%s/orgaos/%s/compras/%d/%d/itens/%d/resultados",
		c.pncpBaseURL, validRef.CNPJ, validRef.Ano, validRef.Sequencial, numeroItem)

	body, noContent, manifest, err := c.getRawOrNoContent(ctx, rawURL, coleta.FetchOptions{CacheDays: opts.CacheDays})
	if err != nil {
		return nil, err
	}
	if noContent {
		return &ResultadosResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}

	items, err := decodeListOrEnvelope[Resultado](body, "data", "resultados")
	if err != nil {
		return nil, fmt.Errorf("pncp: invalid /resultados JSON from %s: %w", rawURL, err)
	}
	for i := range items {
		items[i].SourceURL = rawURL
		if items[i].SequencialResultado > 0 {
			items[i].SourceRecord = fmt.Sprintf("%s#%d:%d", validRef.String(), numeroItem, items[i].SequencialResultado)
		} else {
			items[i].SourceRecord = fmt.Sprintf("%s#%d:%d", validRef.String(), numeroItem, i+1)
		}
	}

	return &ResultadosResult{
		Resultados: items,
		SourceURL:  rawURL,
		Manifest:   manifest,
	}, nil
}

// Arquivos fetches attached document metadata for a procurement from
// GET /orgaos/{cnpj}/compras/{ano}/{sequencial}/arquivos, treating HTTP 204
// as a legitimate empty result.
func (c *Client) Arquivos(ctx context.Context, ref CompraRef, opts ArquivosParams) (*ArquivosResult, error) {
	validRef, err := ref.Validate()
	if err != nil {
		return nil, err
	}

	rawURL := fmt.Sprintf("%s/orgaos/%s/compras/%d/%d/arquivos",
		c.pncpBaseURL, validRef.CNPJ, validRef.Ano, validRef.Sequencial)

	body, noContent, manifest, err := c.getRawOrNoContent(ctx, rawURL, coleta.FetchOptions{CacheDays: opts.CacheDays})
	if err != nil {
		return nil, err
	}
	if noContent {
		return &ArquivosResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}

	items, err := decodeListOrEnvelope[Arquivo](body, "documentos", "data", "arquivos")
	if err != nil {
		return nil, fmt.Errorf("pncp: invalid /arquivos JSON from %s: %w", rawURL, err)
	}
	for i := range items {
		items[i].SourceURL = rawURL
		if items[i].SequencialDocumento > 0 {
			items[i].SourceRecord = fmt.Sprintf("%s/arquivos/%d", validRef.String(), items[i].SequencialDocumento)
		} else {
			items[i].SourceRecord = fmt.Sprintf("%s/arquivos#%d", validRef.String(), i+1)
		}
	}

	return &ArquivosResult{
		Arquivos:  items,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
