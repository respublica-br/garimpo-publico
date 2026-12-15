package dou

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"
)

// StreamZIP streams all XML entries inside a DOU ZIP archive, invoking fn for
// each parsed Article with Article.SourceFile populated from the ZIP entry name.
// Non-XML entries and directories are skipped.
func StreamZIP(r io.ReaderAt, size int64, fn func(Article) error) error {
	if r == nil {
		return ErrNilReader
	}
	if fn == nil {
		return ErrNilCallback
	}
	if size < 0 {
		return fmt.Errorf("%w: negative size %d", ErrInvalidZIP, size)
	}

	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidZIP, err)
	}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		if !strings.EqualFold(path.Ext(f.Name), ".xml") {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: open entry %q: %v", ErrInvalidZIP, f.Name, err)
		}

		parseErr := ParseXML(rc, func(a Article) error {
			a.SourceFile = f.Name
			return fn(a)
		})
		closeErr := rc.Close()
		if parseErr != nil {
			return fmt.Errorf("dou: parse ZIP entry %q: %w", f.Name, parseErr)
		}
		if closeErr != nil {
			return fmt.Errorf("%w: close entry %q: %v", ErrInvalidZIP, f.Name, closeErr)
		}
	}

	return nil
}

// ParseZIP is a convenience wrapper around StreamZIP for in-memory ZIP payloads.
func ParseZIP(data []byte, fn func(Article) error) error {
	return StreamZIP(bytes.NewReader(data), int64(len(data)), fn)
}
