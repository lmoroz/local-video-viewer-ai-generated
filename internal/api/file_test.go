package api

import (
	"bytes"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
)

func (f *fixture) scan(t *testing.T) {
	t.Helper()
	if rec := f.do(t, "GET", "/api/playlists"+q("dir", f.root)); rec.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", rec.Code, rec.Body)
	}
}

func (f *fixture) fileURL(p string) string { return "/api/file" + q("path", p) }

func TestFileAccessControl(t *testing.T) {
	f := newFixture(t)
	thumb := filepath.Join(f.root, "P", "a.jpg")

	if rec := f.do(t, "GET", "/api/file"); rec.Code != http.StatusBadRequest || rec.Body.String() != "Missing path\n" {
		t.Fatalf("missing path: %d %q", rec.Code, rec.Body)
	}
	if rec := f.do(t, "GET", f.fileURL(thumb)); rec.Code != http.StatusNotFound {
		t.Fatalf("before any scan: status %d, want 404", rec.Code)
	}

	f.scan(t)
	for name, p := range map[string]string{
		"relative":            filepath.Join("P", "a.jpg"),
		"traversal":           filepath.Join(f.root, "..", "secret.txt"),
		"sibling with prefix": filepath.Join(f.root+"2", "secret.txt"),
		"directory":           filepath.Join(f.root, "P"),
		"missing":             filepath.Join(f.root, "P", "nope.jpg"),
	} {
		t.Run(name, func(t *testing.T) {
			rec := f.do(t, "GET", f.fileURL(p))
			if rec.Code != http.StatusNotFound || rec.Body.String() != fileNotFound+"\n" {
				t.Fatalf("status %d body %q, want 404", rec.Code, rec.Body)
			}
		})
	}

	rec := f.do(t, "GET", f.fileURL(thumb))
	if rec.Code != http.StatusOK || rec.Body.String() != "thumb-a" {
		t.Fatalf("thumbnail: %d %q", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("content-type = %q", ct)
	}
	for _, h := range []string{"Last-Modified", "ETag"} {
		if v := rec.Header().Get(h); v != "" {
			t.Errorf("%s = %q, want none (304s break the Windows asset server)", h, v)
		}
	}
}

func TestFileRanges(t *testing.T) {
	f := newFixture(t)
	f.scan(t)
	target := f.fileURL(filepath.Join(f.root, "P", "big.mkv"))
	size := len(f.big)

	tests := []struct {
		name       string
		header     []string
		start, end int // inclusive, -1 for "no body check"
		status     int
	}{
		{"open-ended range is capped", []string{"Range", "bytes=0-"}, 0, testChunk - 1, http.StatusPartialContent},
		{"no range on a large file gives the first chunk", nil, 0, testChunk - 1, http.StatusPartialContent},
		{"small explicit range", []string{"Range", "bytes=100-199"}, 100, 199, http.StatusPartialContent},
		{"oversized explicit range is capped", []string{"Range", "bytes=1000-4999"}, 1000, 1000 + testChunk - 1, http.StatusPartialContent},
		{"range past the end is clamped", []string{"Range", "bytes=4990-9999"}, 4990, size - 1, http.StatusPartialContent},
		{"short suffix range", []string{"Range", "bytes=-10"}, size - 10, size - 1, http.StatusPartialContent},
		{"long suffix range is capped", []string{"Range", "bytes=-3000"}, size - 3000, size - 3000 + testChunk - 1, http.StatusPartialContent},
		{"multi-range keeps the first", []string{"Range", "bytes=0-9,20-29"}, 0, 9, http.StatusPartialContent},
		{"conditional headers cannot produce 304", []string{"Range", "bytes=0-9", "If-None-Match", "*", "If-Modified-Since", "Mon, 01 Jan 2124 00:00:00 GMT"}, 0, 9, http.StatusPartialContent},
		{"unsatisfiable range", []string{"Range", "bytes=6000-"}, -1, -1, http.StatusRequestedRangeNotSatisfiable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := f.do(t, "GET", target, tt.header...)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d (Content-Range %q)", rec.Code, tt.status, rec.Header().Get("Content-Range"))
			}
			if tt.start < 0 {
				return
			}
			if want := fmt.Sprintf("bytes %d-%d/%d", tt.start, tt.end, size); rec.Header().Get("Content-Range") != want {
				t.Errorf("Content-Range = %q, want %q", rec.Header().Get("Content-Range"), want)
			}
			if !bytes.Equal(rec.Body.Bytes(), f.big[tt.start:tt.end+1]) {
				t.Errorf("body: got %d bytes, want bytes %d-%d", rec.Body.Len(), tt.start, tt.end)
			}
			if rec.Header().Get("Content-Type") != "video/x-matroska" {
				t.Errorf("content-type = %q", rec.Header().Get("Content-Type"))
			}
		})
	}
}

func TestCapRange(t *testing.T) {
	const size, limit = 5000, 1024
	tests := map[string]string{
		"":               "bytes=0-1023",
		"bytes=0-":       "bytes=0-1023",
		"bytes=10-20":    "bytes=10-20",
		"bytes=10-":      "bytes=10-1033",
		"bytes=4999-":    "bytes=4999-4999",
		"bytes=-100":     "bytes=4900-4999",
		"bytes=-9000":    "bytes=0-1023",
		"bytes=0-1, 5-6": "bytes=0-1",
		"bytes=5000-":    "bytes=5000-",
		"bytes=20-10":    "bytes=20-10", // invalid: left for ServeContent to reject
		"bytes=abc":      "bytes=abc",
		"items=0-10":     "items=0-10",
		"bytes=-0":       "bytes=-0",
	}
	for in, want := range tests {
		if got := capRange(in, size, limit); got != want {
			t.Errorf("capRange(%q) = %q, want %q", in, got, want)
		}
	}
}
