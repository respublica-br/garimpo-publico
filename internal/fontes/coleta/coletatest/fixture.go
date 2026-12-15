// Package coletatest provides test helpers for serving recorded HTTP fixtures
// with full support for HTTP Range, ETag, Last-Modified, and HEAD requests.
package coletatest

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"testing"
	"time"
)

// Fixture describes a recorded HTTP response served by NewFixtureServer.
type Fixture struct {
	Body         []byte
	File         string
	Status       int
	ContentType  string
	ETag         string
	LastModified time.Time
	Headers      map[string]string
}

// NewFixtureServer starts an httptest.Server serving the supplied route map.
// For 200 OK responses (or Status == 0), it delegates to http.ServeContent so
// HTTP Range, If-None-Match, If-Modified-Since, and HEAD behave like a real server.
func NewFixtureServer(t testing.TB, routes map[string]Fixture) *httptest.Server {
	t.Helper()

	type resolved struct {
		fixture Fixture
		body    []byte
	}

	compiled := make(map[string]resolved, len(routes))
	for route, f := range routes {
		body := f.Body
		if f.File != "" && len(body) == 0 {
			data, err := os.ReadFile(f.File)
			if err != nil {
				t.Fatalf("coletatest: read fixture file %q: %v", f.File, err)
			}
			body = data
		}
		compiled[route] = resolved{fixture: f, body: body}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entry, ok := compiled[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		f := entry.fixture
		for k, v := range f.Headers {
			w.Header().Set(k, v)
		}
		if f.ContentType != "" {
			w.Header().Set("Content-Type", f.ContentType)
		}
		if f.ETag != "" {
			w.Header().Set("ETag", f.ETag)
		}

		status := f.Status
		if status == 0 {
			status = http.StatusOK
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			if r.Method != http.MethodHead {
				_, _ = w.Write(entry.body)
			}
			return
		}

		name := path.Base(r.URL.Path)
		if name == "." || name == "/" {
			name = "fixture"
		}
		http.ServeContent(w, r, name, f.LastModified, bytes.NewReader(entry.body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// NewDirServer starts an httptest.Server serving files from dir with HTTP Range support.
func NewDirServer(t testing.TB, dir string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(srv.Close)
	return srv
}
