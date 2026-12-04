package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmoroz/local-video-viewer-ai-generated/internal/library"
)

const testChunk = 1024

type fixture struct {
	srv  *Server
	root string // the library
	big  []byte // content of P/big.mkv
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "lib")
	big := make([]byte, 5000)
	for i := range big {
		big[i] = byte(i % 251)
	}
	files := map[string][]byte{
		"P/000 - Course [pl1].info.json": []byte(`{"id":"pl1","title":"Course","uploader":"Prof"}`),
		"P/000 - Course [pl1].jpg":       []byte("cover"),
		"P/a.mp4":                        []byte("video-a"),
		"P/a.info.json":                  []byte(`{"id":"va","title":"Closures explained","upload_date":"20240101","duration":10}`),
		"P/a.jpg":                        []byte("thumb-a"),
		"P/big.mkv":                      big,
		"P/big.info.json":                []byte(`{"id":"vb","title":"Promises"}`),
	}
	write := func(rel string, b []byte) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for rel, b := range files {
		write(rel, b)
	}
	// Outside the library: a sibling folder sharing the name prefix, and a file next to it.
	if err := os.MkdirAll(filepath.Join(base, "lib2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "lib2", "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache, err := library.NewMetadataCache(filepath.Join(base, "cache.json"), library.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	srv := New(library.NewIndexer(cache, 0), logger)
	srv.chunk = testChunk
	return &fixture{srv: srv, root: root, big: big}
}

func (f *fixture) do(t *testing.T, method, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

func q(kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return "?" + v.Encode()
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, msg string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := decode[map[string]string](t, rec)["error"]; got != msg {
		t.Fatalf("error = %q, want %q", got, msg)
	}
}

func TestValidation(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct{ method, target, msg string }{
		{"GET", "/api/playlists", "Directory path is required"},
		{"GET", "/api/playlist/pl1", "Directory path is required"},
		{"DELETE", "/api/playlist/pl1/cache", "Directory path is required"},
		{"GET", "/api/videos" + q("dir", ""), "Directory path is required"},
		{"GET", "/api/search" + q("query", "x"), "Directory path is required"},
		{"GET", "/api/search" + q("dir", f.root), "Query string is required"},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			wantError(t, f.do(t, tc.method, tc.target), http.StatusBadRequest, tc.msg)
		})
	}
}

func TestNotFound(t *testing.T) {
	f := newFixture(t)
	missing := filepath.Join(f.root, "missing")
	for _, tc := range []struct{ method, target, msg string }{
		{"GET", "/api/playlists" + q("dir", missing), "Directory not found"},
		{"GET", "/api/videos" + q("dir", missing), "Directory not found"},
		{"GET", "/api/search" + q("dir", missing, "query", "x"), "Directory not found"},
		{"GET", "/api/playlist/pl1" + q("dir", missing), "Directory not found"},
		{"GET", "/api/playlist/nope" + q("dir", f.root), "Playlist not found"},
		{"DELETE", "/api/playlist/nope/cache" + q("dir", f.root), "Playlist not found"},
		{"GET", "/api/unknown", "API endpoint not found"},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			wantError(t, f.do(t, tc.method, tc.target), http.StatusNotFound, tc.msg)
		})
	}
	// An unsupported method falls through to the /api/ catch-all, as in Express.
	wantError(t, f.do(t, "POST", "/api/playlists"+q("dir", f.root)), http.StatusNotFound, "API endpoint not found")
}

func TestPlaylists(t *testing.T) {
	f := newFixture(t)
	rec := f.do(t, "GET", "/api/playlists"+q("dir", f.root))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status %d, content-type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	got := decode[[]map[string]any](t, rec)
	if len(got) != 1 {
		t.Fatalf("got %d playlists", len(got))
	}
	p := got[0]
	for _, key := range []string{"id", "name", "title", "cover", "videoCount", "totalDuration", "uploader", "updatedAt"} {
		if _, ok := p[key]; !ok {
			t.Errorf("missing key %q in %v", key, p)
		}
	}
	if p["id"] != "pl1" || p["title"] != "Course" || p["videoCount"] != float64(2) || p["totalDuration"] != float64(10) {
		t.Errorf("playlist = %v", p)
	}
}

func TestPlaylistDetailsAndClearCache(t *testing.T) {
	f := newFixture(t)
	rec := f.do(t, "GET", "/api/playlist/pl1"+q("dir", f.root, "_t", "123"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	d := decode[library.PlaylistVideos](t, rec)
	if d.Title != "Course" || len(d.Videos) != 2 || d.Videos[0].Filename != "a.mp4" {
		t.Fatalf("details = %+v", d)
	}

	rec = f.do(t, "DELETE", "/api/playlist/pl1/cache"+q("dir", f.root))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	res := decode[map[string]any](t, rec)
	if res["success"] != true || res["clearedCount"].(float64) < 1 {
		t.Fatalf("clear = %v", res)
	}
}

func TestVideosAndSearch(t *testing.T) {
	f := newFixture(t)
	videos := decode[[]library.Video](t, f.do(t, "GET", "/api/videos"+q("dir", f.root)))
	if len(videos) != 2 || videos[0].Title != "Closures explained" { // dated first
		t.Fatalf("videos = %+v", videos)
	}

	hits := decode[[]library.Video](t, f.do(t, "GET", "/api/search"+q("dir", f.root, "query", "closure")))
	if len(hits) != 1 || hits[0].ID != "va" {
		t.Fatalf("hits = %+v", hits)
	}
	rec := f.do(t, "GET", "/api/search"+q("dir", f.root, "query", "nothing-matches"))
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("empty search body = %s, want []", body)
	}
	empty := t.TempDir()
	rec = f.do(t, "GET", "/api/videos"+q("dir", empty))
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("empty library body = %s, want []", body)
	}
}

func TestMiddleware(t *testing.T) {
	f := newFixture(t)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "asset") })
	h := f.srv.Middleware(next)
	for target, want := range map[string]string{"/": "asset", "/index.html": "asset", "/apix": "asset"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		if rec.Body.String() != want {
			t.Errorf("%s -> %q, want %q", target, rec.Body.String(), want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/playlists", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("/api/playlists via middleware: status %d, want 400", rec.Code)
	}
}
