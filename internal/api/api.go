// Package api serves the library over HTTP for the frontend: the REST shape of
// the former Express backend, mounted into the Wails asset server.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"github.com/lmoroz/local-video-viewer-ai-generated/internal/library"
	"github.com/lmoroz/local-video-viewer-ai-generated/internal/search"
)

// DefaultChunkSize caps the body of one file response. The Wails asset server
// on Windows buffers a whole response in memory before handing it to WebView2,
// so media must be served in bounded ranges (see the spike in issue #1).
const DefaultChunkSize = 2 << 20

// Server handles /api/* requests.
type Server struct {
	ix    *library.Indexer
	log   *slog.Logger
	chunk int64
	mux   *http.ServeMux
	media *mediaServer // nil until StartMedia

	mu    sync.RWMutex
	roots []string // library folders scanned in this session; /api/file serves only inside them
}

// New returns a Server reading the library through ix.
func New(ix *library.Indexer, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	s := &Server{ix: ix, log: log, chunk: DefaultChunkSize, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/playlists", s.playlists)
	s.mux.HandleFunc("GET /api/playlist/{id}", s.playlist)
	s.mux.HandleFunc("DELETE /api/playlist/{id}/cache", s.clearPlaylistCache)
	s.mux.HandleFunc("GET /api/videos", s.videos)
	s.mux.HandleFunc("GET /api/search", s.search)
	s.mux.HandleFunc("GET /api/file", s.file)
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "API endpoint not found")
	})
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Middleware routes /api/* to the Server and everything else to next. It fits
// application.AssetOptions.Middleware.
func (s *Server) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) playlists(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireParam(w, r, "dir", "Directory path is required")
	if !ok {
		return
	}
	playlists, err := s.ix.ScanPlaylists(r.Context(), dir)
	if err != nil {
		s.fail(w, r, err, "scan playlists")
		return
	}
	s.allowRoot(dir)
	writeJSON(w, http.StatusOK, playlists)
}

func (s *Server) playlist(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireParam(w, r, "dir", "Directory path is required")
	if !ok {
		return
	}
	videos, err := s.ix.ScanPlaylistVideos(r.Context(), dir, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err, "scan playlist")
		return
	}
	s.allowRoot(dir)
	writeJSON(w, http.StatusOK, videos)
}

func (s *Server) clearPlaylistCache(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireParam(w, r, "dir", "Directory path is required")
	if !ok {
		return
	}
	id := r.PathValue("id")
	n, err := s.ix.ClearPlaylistCache(r.Context(), dir, id)
	if err != nil {
		s.fail(w, r, err, "clear playlist cache")
		return
	}
	s.log.Info("playlist cache cleared", "playlist", id, "cleared", n)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "clearedCount": n})
}

func (s *Server) videos(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireParam(w, r, "dir", "Directory path is required")
	if !ok {
		return
	}
	videos, err := s.ix.ScanAllVideos(r.Context(), dir)
	if err != nil {
		s.fail(w, r, err, "scan all videos")
		return
	}
	s.allowRoot(dir)
	writeJSON(w, http.StatusOK, nonNil(videos))
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireParam(w, r, "dir", "Directory path is required")
	if !ok {
		return
	}
	query, ok := requireParam(w, r, "query", "Query string is required")
	if !ok {
		return
	}
	videos, err := s.ix.ScanAllVideos(r.Context(), dir)
	if err != nil {
		s.fail(w, r, err, "search")
		return
	}
	s.allowRoot(dir)
	writeJSON(w, http.StatusOK, search.Videos(videos, query))
}

// allowRoot remembers a scanned library folder, so its files can be served.
func (s *Server) allowRoot(dir string) {
	root := resolve(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.roots {
		if r == root {
			return
		}
	}
	s.roots = append(s.roots, root)
}

// allowed reports whether path lies inside a library folder scanned in this session.
func (s *Server) allowed(path string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, root := range s.roots {
		if library.IsWithin(path, root) {
			return true
		}
	}
	return false
}

// resolve returns an absolute, cleaned path with symlinks resolved where possible.
func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

func requireParam(w http.ResponseWriter, r *http.Request, name, msg string) (string, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		writeError(w, http.StatusBadRequest, msg)
		return "", false
	}
	return v, true
}

// fail maps library errors to the status codes of the former Express backend.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error, op string) {
	switch {
	case errors.Is(err, library.ErrDirNotFound):
		writeError(w, http.StatusNotFound, "Directory not found")
	case errors.Is(err, library.ErrPlaylistNotFound):
		writeError(w, http.StatusNotFound, "Playlist not found")
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil:
		// The page went away; nobody reads the answer.
	default:
		s.log.Error("api: "+op+" failed", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
