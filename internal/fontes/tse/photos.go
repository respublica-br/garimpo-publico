package tse

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// DefaultMaxPhotoBytes is the maximum allowed uncompressed size for a single candidate photo.
const DefaultMaxPhotoBytes = 400_000

var (
	jpegMagic   = []byte{0xff, 0xd8, 0xff}
	photoNameRe = regexp.MustCompile(`(?i)^F[A-Z]{2}(\d+)(?:_div)?\.jpe?g$`)
)

// CandidatePhoto holds a validated official candidate JPEG image extracted from a TSE photo archive.
type CandidatePhoto struct {
	Year        int    `json:"year"`
	UF          string `json:"uf"`
	SQCandidato string `json:"sqCandidato"`
	EntryName   string `json:"entryName"`
	ContentType string `json:"contentType"`
	Data        []byte `json:"-"`
	CRC32       uint32 `json:"crc32"`
	SourceURL   string `json:"sourceUrl"`
}

type selectedPhotoEntry struct {
	sq    string
	entry zipEntry
}

// FetchPhotos downloads and returns official candidate photos for year and UF indexed by SQCandidato.
// If sqCandidatos is empty or nil, all valid candidate photos in the archive are returned.
func (c *Client) FetchPhotos(ctx context.Context, year int, uf string, sqCandidatos []string) (map[string]CandidatePhoto, error) {
	photos := make(map[string]CandidatePhoto)
	err := c.StreamPhotos(ctx, year, uf, sqCandidatos, func(photo CandidatePhoto) error {
		photos[photo.SQCandidato] = photo
		return nil
	})
	if err != nil {
		return nil, err
	}
	return photos, nil
}

// StreamPhotos streams validated official candidate JPEG photos from the TSE archive for year and UF.
// When sqCandidatos is non-empty, only matching candidate sequence IDs are fetched and emitted;
// when nil or empty, all valid candidate photos in the archive are emitted.
func (c *Client) StreamPhotos(ctx context.Context, year int, uf string, sqCandidatos []string, fn func(CandidatePhoto) error) error {
	if c.httpClient == nil {
		return ErrNilClient
	}

	cleanUF := strings.ToUpper(strings.TrimSpace(uf))
	wanted := make(map[string]struct{}, len(sqCandidatos))
	for _, sq := range sqCandidatos {
		if trimmed := strings.TrimSpace(sq); trimmed != "" {
			wanted[trimmed] = struct{}{}
		}
	}
	if len(sqCandidatos) > 0 && len(wanted) == 0 {
		return nil
	}

	fetchOpts := coleta.FetchOptions{
		License: DataLicense,
	}
	if year > 0 {
		fetchOpts.CacheDays = c.httpClient.HistoricalCacheDays(year)
	}

	url := c.PhotosURL(year, cleanUF)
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

	if meta != nil && strings.EqualFold(meta.AcceptRanges, "bytes") && meta.ContentLength > 0 {
		return c.streamPhotosRange(ctx, url, year, cleanUF, meta, fetchOpts, wanted, fn)
	}
	return c.streamPhotosFallback(ctx, url, year, cleanUF, fetchOpts, wanted, fn)
}

func (c *Client) streamPhotosRange(
	ctx context.Context,
	url string,
	year int,
	uf string,
	meta *coleta.HeadMeta,
	fetchOpts coleta.FetchOptions,
	wanted map[string]struct{},
	fn func(CandidatePhoto) error,
) error {
	entries, err := c.fetchRemoteZIPDirectory(ctx, url, meta.ContentLength, fetchOpts)
	if err != nil {
		return err
	}

	selected := selectPhotoEntries(entries, wanted)
	zipSelected := make([]zipEntry, 0, len(selected))
	for _, item := range selected {
		rc, err := c.openRemoteZIPEntry(ctx, url, item.entry, fetchOpts)
		if err != nil {
			return err
		}
		photo, readErr := readAndValidatePhoto(rc, year, uf, item, url)
		closeErr := rc.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		if err := fn(photo); err != nil {
			return err
		}
		zipSelected = append(zipSelected, item.entry)
	}

	c.recordRemoteManifest(url, meta, zipSelected)
	return nil
}

func (c *Client) streamPhotosFallback(
	ctx context.Context,
	url string,
	year int,
	uf string,
	fetchOpts coleta.FetchOptions,
	wanted map[string]struct{},
	fn func(CandidatePhoto) error,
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

	for _, item := range selectPhotoEntries(entries, wanted) {
		zf := byName[item.entry.Name]
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("tse: open zip entry %q: %w", item.entry.Name, err)
		}
		photo, readErr := readAndValidatePhoto(rc, year, uf, item, url)
		closeErr := rc.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		if err := fn(photo); err != nil {
			return err
		}
	}
	return nil
}

func selectPhotoEntries(entries []zipEntry, wanted map[string]struct{}) []selectedPhotoEntry {
	selected := make([]selectedPhotoEntry, 0)
	for _, entry := range entries {
		if entry.UncompSize > DefaultMaxPhotoBytes {
			continue
		}
		base := path.Base(strings.ReplaceAll(entry.Name, "\\", "/"))
		matches := photoNameRe.FindStringSubmatch(base)
		if len(matches) != 2 {
			continue
		}
		sq := matches[1]
		if len(wanted) > 0 {
			if _, ok := wanted[sq]; !ok {
				continue
			}
		}
		selected = append(selected, selectedPhotoEntry{sq: sq, entry: entry})
	}
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].sq != selected[j].sq {
			return selected[i].sq < selected[j].sq
		}
		return selected[i].entry.Name < selected[j].entry.Name
	})
	return selected
}

func readAndValidatePhoto(r io.Reader, year int, uf string, item selectedPhotoEntry, sourceURL string) (CandidatePhoto, error) {
	data, err := io.ReadAll(io.LimitReader(r, DefaultMaxPhotoBytes+1))
	if err != nil {
		return CandidatePhoto{}, fmt.Errorf("tse: read photo %q: %w", item.entry.Name, err)
	}
	if len(data) > DefaultMaxPhotoBytes {
		return CandidatePhoto{}, fmt.Errorf("%w: %s exceeds %d bytes", ErrInvalidPhoto, item.entry.Name, DefaultMaxPhotoBytes)
	}
	if crc32.ChecksumIEEE(data) != item.entry.CRC32 {
		return CandidatePhoto{}, fmt.Errorf("%w: %s crc32 mismatch", ErrInvalidPhoto, item.entry.Name)
	}
	if !bytes.HasPrefix(data, jpegMagic) {
		return CandidatePhoto{}, fmt.Errorf("%w: %s is not a valid JPEG", ErrInvalidPhoto, item.entry.Name)
	}
	return CandidatePhoto{
		Year:        year,
		UF:          uf,
		SQCandidato: item.sq,
		EntryName:   item.entry.Name,
		ContentType: "image/jpeg",
		Data:        data,
		CRC32:       item.entry.CRC32,
		SourceURL:   sourceURL,
	}, nil
}
