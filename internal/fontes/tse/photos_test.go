package tse

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func buildTestPhotoZIP(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func makeTestJPEG(tag byte, size int) []byte {
	data := make([]byte, size)
	data[0] = 0xff
	data[1] = 0xd8
	data[2] = 0xff
	for i := 3; i < len(data); i++ {
		data[i] = tag
	}
	return data
}

func TestFetchPhotosRangeAndSources(t *testing.T) {
	photo1 := makeTestJPEG(0x11, 64)
	photo2 := makeTestJPEG(0x22, 96)
	oversized := makeTestJPEG(0x33, DefaultMaxPhotoBytes+1)

	archive := buildTestPhotoZIP(t, map[string][]byte{
		"FSP250001610001_div.jpg": photo1,
		"FSP250001610002.jpeg":    photo2,
		"FSP250001610003_div.jpg": []byte("not-a-jpeg"),
		"FSP250001610004_div.jpg": oversized,
		"leiame.pdf":              []byte("%PDF-1.4"),
	})

	photoPath := "/eleicoes/eleicoes2022/fotos/foto_cand2022_SP_div.zip"
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		photoPath: {
			Body:        archive,
			ContentType: "application/zip",
			ETag:        `"photos-2022-sp"`,
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithPhotosBaseURL(srv.URL))

	got, err := client.FetchPhotos(context.Background(), 2022, "sp", []string{"250001610001"})
	if err != nil {
		t.Fatalf("FetchPhotos: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}

	p, ok := got["250001610001"]
	if !ok {
		t.Fatalf("missing SQCandidato 250001610001")
	}
	if !bytes.Equal(p.Data, photo1) {
		t.Fatalf("photo bytes mismatch")
	}
	if p.CRC32 != crc32.ChecksumIEEE(photo1) {
		t.Fatalf("CRC32 = %d, want %d", p.CRC32, crc32.ChecksumIEEE(photo1))
	}
	if p.UF != "SP" || p.Year != 2022 || p.ContentType != "image/jpeg" {
		t.Fatalf("unexpected photo metadata: %+v", p)
	}
	wantURL := srv.URL + photoPath
	if p.SourceURL != wantURL {
		t.Fatalf("SourceURL = %q, want %q", p.SourceURL, wantURL)
	}
	if _, recorded := hc.Sources()[wantURL]; !recorded {
		t.Fatalf("expected %q to be recorded in hc.Sources()", wantURL)
	}
}

func TestStreamPhotosAllValid(t *testing.T) {
	photo1 := makeTestJPEG(0x11, 32)
	photo2 := makeTestJPEG(0x22, 48)
	oversized := makeTestJPEG(0x33, DefaultMaxPhotoBytes+10)

	archive := buildTestPhotoZIP(t, map[string][]byte{
		"nested/FSP250001610001_div.jpg": photo1,
		"FSP250001610002.jpeg":           photo2,
		"FSP250001610004_div.jpg":        oversized,
		"leiame.pdf":                     []byte("%PDF-1.4"),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/eleicoes/eleicoes2022/fotos/foto_cand2022_SP_div.zip": {
			Body:        archive,
			ContentType: "application/zip",
		},
	})

	client := NewClient(newTestColetaClient(t), WithPhotosBaseURL(srv.URL))

	var emitted []string
	err := client.StreamPhotos(context.Background(), 2022, "SP", nil, func(p CandidatePhoto) error {
		emitted = append(emitted, p.SQCandidato)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamPhotos: %v", err)
	}
	if len(emitted) != 2 || emitted[0] != "250001610001" || emitted[1] != "250001610002" {
		t.Fatalf("emitted = %v, want [250001610001 250001610002]", emitted)
	}
}

func TestFetchPhotosInvalidJPEG(t *testing.T) {
	archive := buildTestPhotoZIP(t, map[string][]byte{
		"FSP250001610003_div.jpg": []byte("not-a-jpeg"),
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/eleicoes/eleicoes2022/fotos/foto_cand2022_SP_div.zip": {
			Body:        archive,
			ContentType: "application/zip",
		},
	})

	client := NewClient(newTestColetaClient(t), WithPhotosBaseURL(srv.URL))

	_, err := client.FetchPhotos(context.Background(), 2022, "SP", []string{"250001610003"})
	if !errors.Is(err, ErrInvalidPhoto) {
		t.Fatalf("err = %v, want ErrInvalidPhoto", err)
	}
}

func TestFetchPhotosUnavailable404(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{})
	client := NewClient(newTestColetaClient(t), WithPhotosBaseURL(srv.URL))

	_, err := client.FetchPhotos(context.Background(), 2022, "AC", []string{"100000000001"})
	if !errors.Is(err, ErrPackageUnavailable) {
		t.Fatalf("err = %v, want ErrPackageUnavailable", err)
	}
}

func TestFetchPhotosFallbackWithoutRange(t *testing.T) {
	photo1 := makeTestJPEG(0x44, 80)
	archive := buildTestPhotoZIP(t, map[string][]byte{
		"FRJ190000000001_div.jpg": photo1,
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archive)
	}))
	defer srv.Close()

	client := NewClient(newTestColetaClient(t), WithPhotosBaseURL(srv.URL))

	got, err := client.FetchPhotos(context.Background(), 2022, "RJ", []string{"190000000001"})
	if err != nil {
		t.Fatalf("FetchPhotos fallback: %v", err)
	}
	if p, ok := got["190000000001"]; !ok || !bytes.Equal(p.Data, photo1) {
		t.Fatalf("unexpected fallback photo result: %+v", got)
	}
}
