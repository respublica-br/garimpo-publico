package receitacnpj

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"golang.org/x/text/encoding/charmap"
)

const (
	eocdTailSize    int64 = 256 * 1024
	rangeWindowSize int64 = 16 * 1024 * 1024
)

var (
	sigEOCD      = []byte{0x50, 0x4b, 0x05, 0x06}
	sigZIP64Loc  = []byte{0x50, 0x4b, 0x06, 0x07}
	sigZIP64EOCD = []byte{0x50, 0x4b, 0x06, 0x06}
	sigCDHeader  = []byte{0x50, 0x4b, 0x01, 0x02}
	sigLocHeader = []byte{0x50, 0x4b, 0x03, 0x04}
)

type zipEntry struct {
	Name        string
	Method      uint16
	CRC32       uint32
	CompSize    uint64
	UncompSize  uint64
	LocalOffset uint64
}

func (c *Client) fetchOptsForSnapshot(snapshot string) (coleta.FetchOptions, error) {
	year, err := snapshotYear(snapshot)
	if err != nil {
		return coleta.FetchOptions{}, err
	}
	cacheDays := c.httpClient.HistoricalCacheDays(year)
	if c.hasCacheDays {
		cacheDays = c.cacheDays
	}
	return coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   DataLicense,
		Frequency: DataFrequency,
	}, nil
}

func (c *Client) streamZIPArchive(ctx context.Context, url, snapshot string, fn func(entryName string, r io.Reader) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}

	fetchOpts, err := c.fetchOptsForSnapshot(snapshot)
	if err != nil {
		return err
	}

	meta, err := c.httpClient.Head(ctx, url, fetchOpts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return fmt.Errorf("%w: %s", ErrPackageUnavailable, url)
		}
		var httpErr *coleta.HTTPError
		if !errors.As(err, &httpErr) || (httpErr.StatusCode != http.StatusMethodNotAllowed && httpErr.StatusCode != http.StatusNotImplemented) {
			return err
		}
		meta = nil
	}

	if meta != nil && meta.ContentLength > 0 && !strings.EqualFold(meta.AcceptRanges, "none") {
		if strings.EqualFold(meta.AcceptRanges, "bytes") || c.supportsRangeProbe(ctx, url, meta.ContentLength, fetchOpts) {
			return c.streamRemoteZIPRange(ctx, url, meta, fetchOpts, fn)
		}
	}
	return c.streamZIPFallback(ctx, url, fetchOpts, fn)
}

func (c *Client) supportsRangeProbe(ctx context.Context, url string, contentLength int64, fetchOpts coleta.FetchOptions) bool {
	if contentLength < 4 {
		return false
	}
	rc, err := c.httpClient.RangeStream(ctx, url, 0, 1, fetchOpts)
	if err != nil {
		return false
	}
	buf, readErr := io.ReadAll(io.LimitReader(rc, 3))
	_ = rc.Close()
	return readErr == nil && len(buf) == 2
}

func (c *Client) streamRemoteZIPRange(
	ctx context.Context,
	url string,
	meta *coleta.HeadMeta,
	fetchOpts coleta.FetchOptions,
	fn func(entryName string, r io.Reader) error,
) error {
	entries, err := c.fetchRemoteZIPDirectory(ctx, url, meta.ContentLength, fetchOpts)
	if err != nil {
		return err
	}

	selected, err := selectRFBEntries(entries)
	if err != nil {
		return err
	}

	for _, entry := range selected {
		rc, err := c.openRemoteZIPEntry(ctx, url, entry, fetchOpts)
		if err != nil {
			return err
		}
		callErr := fn(entry.Name, rc)
		closeErr := rc.Close()
		if callErr != nil {
			return callErr
		}
		if closeErr != nil {
			return closeErr
		}
	}

	c.recordRemoteManifest(url, meta, selected)
	return nil
}

func (c *Client) streamZIPFallback(
	ctx context.Context,
	url string,
	fetchOpts coleta.FetchOptions,
	fn func(entryName string, r io.Reader) error,
) error {
	resp, err := c.httpClient.Get(ctx, url, fetchOpts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return fmt.Errorf("%w: %s", ErrPackageUnavailable, url)
		}
		return err
	}

	zr, err := zip.NewReader(bytes.NewReader(resp.Body), int64(len(resp.Body)))
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrUnsupportedZIP, url, err)
	}

	entries := make([]zipEntry, 0, len(zr.File))
	byName := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		entries = append(entries, zipEntry{
			Name:       zf.Name,
			Method:     zf.Method,
			CRC32:      zf.CRC32,
			CompSize:   zf.CompressedSize64,
			UncompSize: zf.UncompressedSize64,
		})
		byName[zf.Name] = zf
	}

	selected, err := selectRFBEntries(entries)
	if err != nil {
		return err
	}

	for _, entry := range selected {
		zf := byName[entry.Name]
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("receitacnpj: open zip entry %q: %w", entry.Name, err)
		}
		callErr := fn(entry.Name, rc)
		closeErr := rc.Close()
		if callErr != nil {
			return callErr
		}
		if closeErr != nil {
			return closeErr
		}
	}

	m := resp.Manifest
	m.License = DataLicense
	m.Frequency = DataFrequency
	c.httpClient.RecordSource(m)
	return nil
}

func (c *Client) fetchRemoteZIPDirectory(ctx context.Context, url string, size int64, fetchOpts coleta.FetchOptions) ([]zipEntry, error) {
	tailSize := min(size, eocdTailSize)
	tailStart := size - tailSize
	tail, err := c.httpClient.RangeGet(ctx, url, tailStart, size-1, fetchOpts)
	if err != nil {
		return nil, err
	}

	eocdPos := bytes.LastIndex(tail, sigEOCD)
	if eocdPos < 0 || eocdPos+22 > len(tail) {
		return nil, fmt.Errorf("%w: EOCD not found in %s", ErrUnsupportedZIP, url)
	}

	cdSize := uint64(binary.LittleEndian.Uint32(tail[eocdPos+12 : eocdPos+16]))
	cdOffset := uint64(binary.LittleEndian.Uint32(tail[eocdPos+16 : eocdPos+20]))

	if cdOffset == 0xFFFFFFFF || cdSize == 0xFFFFFFFF {
		locPos := eocdPos - 20
		if locPos < 0 || !bytes.Equal(tail[locPos:locPos+4], sigZIP64Loc) {
			return nil, fmt.Errorf("%w: ZIP64 locator missing in %s", ErrUnsupportedZIP, url)
		}
		z64Offset := binary.LittleEndian.Uint64(tail[locPos+8 : locPos+16])
		var z64EOCD []byte
		if z64Offset >= uint64(tailStart) && z64Offset+56 <= uint64(tailStart)+uint64(len(tail)) {
			rel := int(z64Offset - uint64(tailStart))
			z64EOCD = tail[rel : rel+56]
		} else {
			z64EOCD, err = c.httpClient.RangeGet(ctx, url, int64(z64Offset), int64(z64Offset)+55, fetchOpts)
			if err != nil {
				return nil, err
			}
		}
		if len(z64EOCD) < 56 || !bytes.Equal(z64EOCD[:4], sigZIP64EOCD) {
			return nil, fmt.Errorf("%w: invalid ZIP64 EOCD in %s", ErrUnsupportedZIP, url)
		}
		cdSize = binary.LittleEndian.Uint64(z64EOCD[40:48])
		cdOffset = binary.LittleEndian.Uint64(z64EOCD[48:56])
	}

	if cdSize == 0 {
		return nil, nil
	}

	cd, err := c.httpClient.RangeGet(ctx, url, int64(cdOffset), int64(cdOffset+cdSize-1), fetchOpts)
	if err != nil {
		return nil, err
	}

	var entries []zipEntry
	pos := 0
	for pos+46 <= len(cd) && bytes.Equal(cd[pos:pos+4], sigCDHeader) {
		method := binary.LittleEndian.Uint16(cd[pos+10 : pos+12])
		crc32Val := binary.LittleEndian.Uint32(cd[pos+16 : pos+20])
		compSize := uint64(binary.LittleEndian.Uint32(cd[pos+20 : pos+24]))
		uncompSize := uint64(binary.LittleEndian.Uint32(cd[pos+24 : pos+28]))
		fnameLen := int(binary.LittleEndian.Uint16(cd[pos+28 : pos+30]))
		extraLen := int(binary.LittleEndian.Uint16(cd[pos+30 : pos+32]))
		commentLen := int(binary.LittleEndian.Uint16(cd[pos+32 : pos+34]))
		localOffset := uint64(binary.LittleEndian.Uint32(cd[pos+42 : pos+46]))

		nextPos := pos + 46 + fnameLen + extraLen + commentLen
		if nextPos > len(cd) {
			return nil, fmt.Errorf("%w: truncated central directory entry in %s", ErrUnsupportedZIP, url)
		}

		name := decodeZIPName(cd[pos+46 : pos+46+fnameLen])
		extra := cd[pos+46+fnameLen : pos+46+fnameLen+extraLen]

		if compSize == 0xFFFFFFFF || uncompSize == 0xFFFFFFFF || localOffset == 0xFFFFFFFF {
			compSize, uncompSize, localOffset = parseZIP64Extra(extra, compSize, uncompSize, localOffset)
		}

		entries = append(entries, zipEntry{
			Name:        name,
			Method:      method,
			CRC32:       crc32Val,
			CompSize:    compSize,
			UncompSize:  uncompSize,
			LocalOffset: localOffset,
		})
		pos = nextPos
	}

	return entries, nil
}

func decodeZIPName(b []byte) string {
	decoded, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return strings.ReplaceAll(string(b), "\x00", "")
	}
	return strings.ReplaceAll(string(decoded), "\x00", "")
}

func parseZIP64Extra(extra []byte, compSize, uncompSize, localOffset uint64) (uint64, uint64, uint64) {
	ep := 0
	for ep+4 <= len(extra) {
		headerID := binary.LittleEndian.Uint16(extra[ep : ep+2])
		dataSize := int(binary.LittleEndian.Uint16(extra[ep+2 : ep+4]))
		if ep+4+dataSize > len(extra) {
			break
		}
		if headerID == 0x0001 {
			edata := extra[ep+4 : ep+4+dataSize]
			idx := 0
			if uncompSize == 0xFFFFFFFF && idx+8 <= len(edata) {
				uncompSize = binary.LittleEndian.Uint64(edata[idx : idx+8])
				idx += 8
			}
			if compSize == 0xFFFFFFFF && idx+8 <= len(edata) {
				compSize = binary.LittleEndian.Uint64(edata[idx : idx+8])
				idx += 8
			}
			if localOffset == 0xFFFFFFFF && idx+8 <= len(edata) {
				localOffset = binary.LittleEndian.Uint64(edata[idx : idx+8])
			}
			break
		}
		ep += 4 + dataSize
	}
	return compSize, uncompSize, localOffset
}

func (c *Client) openRemoteZIPEntry(ctx context.Context, url string, entry zipEntry, fetchOpts coleta.FetchOptions) (io.ReadCloser, error) {
	lheader, err := c.httpClient.RangeGet(ctx, url, int64(entry.LocalOffset), int64(entry.LocalOffset)+29, fetchOpts)
	if err != nil {
		return nil, err
	}
	if len(lheader) < 30 || !bytes.Equal(lheader[:4], sigLocHeader) {
		return nil, fmt.Errorf("%w: invalid local file header for %q in %s", ErrUnsupportedZIP, entry.Name, url)
	}

	lfLen := uint64(binary.LittleEndian.Uint16(lheader[26:28]))
	leLen := uint64(binary.LittleEndian.Uint16(lheader[28:30]))
	dataStart := int64(entry.LocalOffset + 30 + lfLen + leLen)

	var rawReader io.ReadCloser
	if entry.CompSize == 0 {
		rawReader = io.NopCloser(bytes.NewReader(nil))
	} else {
		rawReader = &rangeWindowReader{
			ctx:        ctx,
			client:     c.httpClient,
			url:        url,
			fetchOpts:  fetchOpts,
			cursor:     dataStart,
			end:        dataStart + int64(entry.CompSize) - 1,
			windowSize: rangeWindowSize,
		}
	}

	switch entry.Method {
	case 0:
		return rawReader, nil
	case 8:
		return &flateCloseReader{
			flateReader: flate.NewReader(rawReader),
			underlying:  rawReader,
		}, nil
	default:
		_ = rawReader.Close()
		return nil, fmt.Errorf("%w: compression method %d for %q", ErrUnsupportedZIP, entry.Method, entry.Name)
	}
}

type flateCloseReader struct {
	flateReader io.ReadCloser
	underlying  io.Closer
}

func (f *flateCloseReader) Read(p []byte) (int, error) {
	return f.flateReader.Read(p)
}

func (f *flateCloseReader) Close() error {
	err1 := f.flateReader.Close()
	err2 := f.underlying.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

type rangeWindowReader struct {
	ctx        context.Context
	client     *coleta.Client
	url        string
	fetchOpts  coleta.FetchOptions
	cursor     int64
	end        int64
	windowSize int64

	current   io.ReadCloser
	remaining int64
}

func (r *rangeWindowReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if r.current == nil {
			if r.cursor > r.end {
				return 0, io.EOF
			}
			chunkEnd := r.cursor + r.windowSize - 1
			if chunkEnd > r.end {
				chunkEnd = r.end
			}
			rc, err := r.client.RangeStream(r.ctx, r.url, r.cursor, chunkEnd, r.fetchOpts)
			if err != nil {
				return 0, err
			}
			r.current = rc
			r.remaining = chunkEnd - r.cursor + 1
		}

		buf := p
		if int64(len(buf)) > r.remaining {
			buf = p[:r.remaining]
		}
		n, err := r.current.Read(buf)
		r.cursor += int64(n)
		r.remaining -= int64(n)

		if err == io.EOF || r.remaining <= 0 {
			closeErr := r.current.Close()
			r.current = nil
			r.remaining = 0
			if n > 0 {
				return n, nil
			}
			if closeErr != nil && err == io.EOF {
				return 0, closeErr
			}
			if r.cursor > r.end {
				return 0, io.EOF
			}
			continue
		}
		return n, err
	}
}

func (r *rangeWindowReader) Close() error {
	if r.current != nil {
		err := r.current.Close()
		r.current = nil
		return err
	}
	return nil
}

// selectRFBEntries filters out directories and non-data files (RFB ZIP archives
// contain positional CSV data with suffixes like .EMPRECSV, .ESTABELE, .SOCIOCSV,
// .CNAECSV, .MUNICCSV, .D50308, or .csv).
func selectRFBEntries(entries []zipEntry) ([]zipEntry, error) {
	selected := make([]zipEntry, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name, "/") {
			continue
		}
		lower := strings.ToLower(e.Name)
		if strings.HasPrefix(lower, "__macosx/") ||
			strings.HasSuffix(lower, ".ds_store") ||
			strings.Contains(lower, "leiame") ||
			strings.Contains(lower, "readme") {
			continue
		}
		selected = append(selected, e)
	}
	if len(selected) == 0 {
		return nil, ErrNoMatchingEntry
	}
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].Name < selected[j].Name
	})
	return selected, nil
}

func (c *Client) recordRemoteManifest(url string, meta *coleta.HeadMeta, selected []zipEntry) {
	type entryFingerprint struct {
		Name     string `json:"name"`
		CRC32    uint32 `json:"crc32"`
		CompSize uint64 `json:"compSize"`
	}
	type fingerprintPayload struct {
		URL          string             `json:"url"`
		Size         int64              `json:"size"`
		ETag         string             `json:"etag,omitempty"`
		LastModified string             `json:"lastModified,omitempty"`
		Entries      []entryFingerprint `json:"entries"`
	}

	fps := make([]entryFingerprint, 0, len(selected))
	for _, e := range selected {
		fps = append(fps, entryFingerprint{
			Name:     e.Name,
			CRC32:    e.CRC32,
			CompSize: e.CompSize,
		})
	}
	payloadBytes, _ := json.Marshal(fingerprintPayload{
		URL:          url,
		Size:         meta.ContentLength,
		ETag:         meta.ETag,
		LastModified: meta.LastModified,
		Entries:      fps,
	})
	sum := sha256.Sum256(payloadBytes)

	c.httpClient.RecordSource(coleta.Manifest{
		URL:           url,
		HTTPStatus:    meta.HTTPStatus,
		FetchedAt:     meta.FetchedAt,
		SHA256:        hex.EncodeToString(sum[:]),
		ETag:          meta.ETag,
		LastModified:  meta.LastModified,
		License:       DataLicense,
		Frequency:     DataFrequency,
		ContentLength: meta.ContentLength,
	})
}
