package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Content types the Windows registry may not know; http.ServeContent falls
// back to sniffing otherwise.
var contentTypes = map[string]string{
	".mp4":  "video/mp4",
	".mkv":  "video/x-matroska",
	".webm": "video/webm",
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".vtt":  "text/vtt; charset=utf-8",
}

// Request headers that could make http.ServeContent answer 304 or skip the
// range. The Windows asset server turns a 304 into a 500 (WebView2 hangs on
// 304), so file responses never take part in HTTP caching.
var conditionalHeaders = []string{"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "If-Range"}

const fileNotFound = "File not found or access denied"

// file serves GET /api/file?path=... on the asset server. With the loopback
// media server running it only checks access and redirects there; otherwise
// it serves the file itself in capped ranges.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	f, info, ok := s.openRequested(w, r)
	if !ok {
		return
	}
	defer f.Close()
	if s.media != nil {
		// The port and token change on every run: never let the redirect be cached.
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, s.media.fileURL(r.URL.Query().Get("path")), http.StatusFound)
		return
	}
	s.serveCapped(w, r, f, info)
}

// openRequested validates the path query parameter and opens the file. It
// answers the request itself (400/404) and returns ok=false when it fails.
func (s *Server) openRequested(w http.ResponseWriter, r *http.Request) (*os.File, os.FileInfo, bool) {
	raw := r.URL.Query().Get("path")
	if raw == "" {
		http.Error(w, "Missing path", http.StatusBadRequest)
		return nil, nil, false
	}
	// Only absolute paths inside a scanned library: the Node backend served
	// any file on disk, relative paths included.
	if !filepath.IsAbs(raw) {
		http.Error(w, fileNotFound, http.StatusNotFound)
		return nil, nil, false
	}
	path := resolve(raw)
	if !s.allowed(path) {
		s.log.Warn("api: file outside the scanned libraries", "path", raw)
		http.Error(w, fileNotFound, http.StatusNotFound)
		return nil, nil, false
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, fileNotFound, http.StatusNotFound)
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		f.Close()
		http.Error(w, fileNotFound, http.StatusNotFound)
		return nil, nil, false
	}
	setContentType(w, path)
	return f, info, true
}

func setContentType(w http.ResponseWriter, path string) {
	if ct, ok := contentTypes[strings.ToLower(filepath.Ext(path))]; ok {
		w.Header().Set("Content-Type", ct)
	}
}

// serveCapped serves a file through the Windows asset server, which buffers
// whole responses: every response body is capped to s.chunk bytes and HTTP
// caching is disabled. Seeking right after load can make Chromium read the
// file linearly in chunks (seconds for a large MKV), hence the media server.
func (s *Server) serveCapped(w http.ResponseWriter, r *http.Request, f *os.File, info os.FileInfo) {
	for _, h := range conditionalHeaders {
		r.Header.Del(h)
	}
	if rng := r.Header.Get("Range"); rng != "" || info.Size() > s.chunk {
		r.Header.Set("Range", capRange(rng, info.Size(), s.chunk))
	}
	// A zero modtime keeps Last-Modified out of the response.
	http.ServeContent(w, r, info.Name(), time.Time{}, f)
}

// capRange rewrites a Range header so the response body is at most limit
// bytes: open-ended and oversized ranges are shortened, a suffix range
// ("bytes=-N") becomes an explicit one, and a multi-range request keeps only
// its first range. No header (a large file requested whole) becomes the first
// chunk. A header it cannot parse is returned unchanged for ServeContent to
// reject.
func capRange(header string, size, limit int64) string {
	var start, end int64 = 0, -1
	if header != "" {
		spec, ok := strings.CutPrefix(header, "bytes=")
		if !ok {
			return header
		}
		spec, _, _ = strings.Cut(spec, ",")
		first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
		if !ok {
			return header
		}
		switch {
		case first == "": // suffix range: the last N bytes
			n, err := strconv.ParseInt(last, 10, 64)
			if err != nil || n <= 0 {
				return header
			}
			start = max(size-n, 0)
		default:
			var err error
			if start, err = strconv.ParseInt(first, 10, 64); err != nil || start < 0 {
				return header
			}
			if last != "" {
				if end, err = strconv.ParseInt(last, 10, 64); err != nil || end < start {
					return header
				}
			}
		}
	}
	if start >= size {
		return fmt.Sprintf("bytes=%d-", start) // unsatisfiable: ServeContent answers 416
	}
	if end < 0 || end >= size {
		end = size - 1
	}
	if end-start+1 > limit {
		end = start + limit - 1
	}
	return fmt.Sprintf("bytes=%d-%d", start, end)
}
