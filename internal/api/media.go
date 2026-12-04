package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

// mediaServer streams library files over a loopback TCP socket.
//
// The Wails asset server on Windows buffers each response in memory, so media
// must go through it in small ranges, and a seek right after load (the player
// restores the saved position) makes Chromium read a large MKV linearly:
// 3-13 s per seek on a 1.4 GB file in 2 MB chunks, against ~100 ms over real
// HTTP (measured in #6). /api/file stays on the asset server for the access
// check and redirects here.
//
// Exposure is limited to this run of this app: it listens on 127.0.0.1 only,
// on a random port, under a random 128-bit path token, checks the Host header
// (DNS rebinding), and serves only files inside the scanned libraries.
type mediaServer struct {
	host   string // 127.0.0.1:<port>
	path   string // /<token>/file
	srv    *http.Server
	closed chan struct{}
}

func (m *mediaServer) fileURL(path string) string {
	return "http://" + m.host + m.path + "?path=" + url.QueryEscape(path)
}

// StartMedia starts the loopback media server; from then on /api/file
// redirects there. Without it /api/file serves files itself in capped ranges.
func (s *Server) StartMedia() error {
	if s.media != nil {
		return errors.New("media server already started")
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("media server token: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("media server: %w", err)
	}
	m := &mediaServer{
		host:   ln.Addr().String(),
		path:   "/" + hex.EncodeToString(token) + "/file",
		closed: make(chan struct{}),
	}
	m.srv = &http.Server{Handler: http.HandlerFunc(s.serveMedia), ReadHeaderTimeout: 10 * time.Second}
	s.media = m
	go func() {
		defer close(m.closed)
		if err := m.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Error("media server stopped", "err", err)
		}
	}()
	s.log.Info("media server listening", "addr", m.host)
	return nil
}

// Close stops the media server, if it runs.
func (s *Server) Close() error {
	if s.media == nil {
		return nil
	}
	err := s.media.srv.Close()
	<-s.media.closed
	return err
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	m := s.media
	if r.Host != m.host || r.URL.Path != m.path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	f, info, ok := s.openRequested(w, r)
	if !ok {
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
