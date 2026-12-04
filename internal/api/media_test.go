package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func startMedia(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.srv.StartMedia(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.srv.Close() })
}

// noRedirect is an HTTP client that reports redirects instead of following them.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func TestMediaRedirect(t *testing.T) {
	f := newFixture(t)
	startMedia(t, f)
	f.scan(t)
	big := filepath.Join(f.root, "P", "big.mkv")

	rec := f.do(t, "GET", f.fileURL(big))
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "http://127.0.0.1:") || !strings.Contains(loc, "/file?path=") {
		t.Fatalf("Location = %q", loc)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store (port and token change per run)", cc)
	}
	// Access problems are answered on the asset server, without a redirect.
	if rec := f.do(t, "GET", f.fileURL(filepath.Join(f.root, "P", "nope.mkv"))); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: status %d, want 404", rec.Code)
	}
	if rec := f.do(t, "GET", f.fileURL(filepath.Join(f.root, "..", "secret.txt"))); rec.Code != http.StatusNotFound {
		t.Errorf("outside file: status %d, want 404", rec.Code)
	}

	// Follow the redirect over real TCP: full ranges, no chunk cap.
	req, _ := http.NewRequest("GET", loc, nil)
	req.Header.Set("Range", "bytes=0-")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || len(body) != len(f.big) {
		t.Fatalf("media: status %d, %d bytes; want 206 with all %d bytes", resp.StatusCode, len(body), len(f.big))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "video/x-matroska" {
		t.Errorf("content-type = %q", ct)
	}
}

func TestMediaServerRejects(t *testing.T) {
	f := newFixture(t)
	startMedia(t, f)
	f.scan(t)
	m := f.srv.media
	good := m.fileURL(filepath.Join(f.root, "P", "a.jpg"))
	u, _ := url.Parse(good)

	get := func(target, host, method string) int {
		t.Helper()
		req := httptest.NewRequest(method, target, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		f.srv.serveMedia(rec, req)
		return rec.Code
	}
	if code := get(u.RequestURI(), m.host, "GET"); code != http.StatusOK {
		t.Fatalf("valid request: status %d, want 200", code)
	}
	if code := get(u.RequestURI(), m.host, "HEAD"); code != http.StatusOK {
		t.Errorf("HEAD: status %d, want 200", code)
	}
	for name, tc := range map[string]struct {
		target, host, method string
		want                 int
	}{
		"wrong token":            {strings.Replace(u.RequestURI(), m.path, "/0000/file", 1), m.host, "GET", http.StatusNotFound},
		"foreign Host (rebind)":  {u.RequestURI(), "evil.example:" + strings.Split(m.host, ":")[1], "GET", http.StatusNotFound},
		"localhost alias":        {u.RequestURI(), "localhost:" + strings.Split(m.host, ":")[1], "GET", http.StatusNotFound},
		"POST":                   {u.RequestURI(), m.host, "POST", http.StatusMethodNotAllowed},
		"outside the library":    {m.path + "?path=" + url.QueryEscape(filepath.Join(f.root, "..", "secret.txt")), m.host, "GET", http.StatusNotFound},
		"relative path":          {m.path + "?path=" + url.QueryEscape("P/a.jpg"), m.host, "GET", http.StatusNotFound},
		"missing path parameter": {m.path, m.host, "GET", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			if code := get(tc.target, tc.host, tc.method); code != tc.want {
				t.Errorf("status %d, want %d", code, tc.want)
			}
		})
	}
}

func TestMediaServerLifecycle(t *testing.T) {
	f := newFixture(t)
	if err := f.srv.Close(); err != nil {
		t.Fatalf("Close before start: %v", err)
	}
	if err := f.srv.StartMedia(); err != nil {
		t.Fatal(err)
	}
	if err := f.srv.StartMedia(); err == nil {
		t.Error("second StartMedia succeeded, want an error")
	}
	f.scan(t)
	target := f.srv.media.fileURL(filepath.Join(f.root, "P", "a.jpg"))
	resp, err := noRedirect.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if err := f.srv.Close(); err != nil {
		t.Fatal(err)
	}
	if resp, err := noRedirect.Get(target); err == nil {
		resp.Body.Close()
		t.Fatal("media server still answers after Close")
	}
}
