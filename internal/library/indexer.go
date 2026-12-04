package library

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"
)

// DefaultConcurrency bounds parallel filesystem and cache operations.
const DefaultConcurrency = 50

var (
	// ErrDirNotFound is returned when the library directory does not exist.
	ErrDirNotFound = errors.New("directory not found")
	// ErrPlaylistNotFound is returned when no playlist folder has the requested ID.
	ErrPlaylistNotFound = errors.New("playlist not found")
)

const (
	playlistMarker = "000 - " // yt-dlp prefix of the playlist's own files
	infoSuffix     = ".info.json"
	descSuffix     = ".description"
)

var (
	videoExts = []string{".mp4", ".mkv", ".webm"}
	imageExts = []string{".webp", ".jpg", ".jpeg", ".png"} // preference order
	bracketID = regexp.MustCompile(`\[([a-zA-Z0-9_-]+)]`)
)

// Playlist is a folder of the library recognised as a yt-dlp playlist.
type Playlist struct {
	ID            *string `json:"id"`
	Name          string  `json:"name"`
	Title         string  `json:"title"`
	Cover         *string `json:"cover"`
	VideoCount    int     `json:"videoCount"`
	TotalDuration float64 `json:"totalDuration"`
	Uploader      string  `json:"uploader"`
	UpdatedAt     int64   `json:"updatedAt"` // folder modification time, ms since epoch
}

// Video is a video file of the library with its metadata.
type Video struct {
	ID           string    `json:"id,omitempty"`
	Filename     string    `json:"filename"`
	Title        string    `json:"title"`
	Uploader     string    `json:"uploader,omitempty"`
	UploaderURL  string    `json:"uploader_url,omitempty"`
	ChannelURL   string    `json:"channel_url,omitempty"`
	UploadDate   string    `json:"upload_date,omitempty"`
	Timestamp    float64   `json:"timestamp,omitempty"`
	Duration     float64   `json:"duration,omitempty"`
	Description  string    `json:"description,omitempty"`
	Thumbnail    *string   `json:"thumbnail"`
	Path         string    `json:"path"`
	Chapters     []Chapter `json:"chapters,omitempty"`
	PlaylistID   *string   `json:"playlistId,omitempty"`
	PlaylistName string    `json:"playlistName,omitempty"`
	CTime        int64     `json:"ctime,omitempty"` // file creation time, ms since epoch
}

// PlaylistVideos is the content of one playlist.
type PlaylistVideos struct {
	Title  string  `json:"title"`
	Videos []Video `json:"videos"`
}

// Indexer scans a library directory laid out by yt-dlp: one folder per
// playlist, each holding the videos with their *.info.json, *.description and
// thumbnail, plus "000 - <playlist> [<id>].*" files describing the playlist.
type Indexer struct {
	cache *MetadataCache
	sem   chan struct{}
}

// NewIndexer returns an indexer reading metadata through cache. concurrency
// bounds parallel filesystem operations; <= 0 means DefaultConcurrency.
func NewIndexer(cache *MetadataCache, concurrency int) *Indexer {
	if concurrency <= 0 {
		concurrency = DefaultConcurrency
	}
	return &Indexer{cache: cache, sem: make(chan struct{}, concurrency)}
}

// leaf runs one filesystem/cache operation under the concurrency limit. The
// slot is never held while waiting for other tasks, so nesting cannot deadlock.
func (ix *Indexer) leaf(ctx context.Context, fn func()) error {
	// select picks randomly among ready cases, so with a free slot a cancelled
	// context would only be noticed half of the time without this check.
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case ix.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-ix.sem }()
	fn()
	return nil
}

// ScanPlaylists lists the playlist folders directly inside dir, in directory order.
func (ix *Indexer) ScanPlaylists(ctx context.Context, dir string) ([]Playlist, error) {
	entries, err := ix.readRoot(ctx, dir)
	if err != nil {
		return nil, err
	}
	found := make([]*Playlist, len(entries))
	g, gctx := errgroup.WithContext(ctx)
	for i, e := range entries {
		g.Go(func() error {
			p, err := ix.scanPlaylist(gctx, filepath.Join(dir, e.Name()))
			found[i] = p
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	playlists := make([]Playlist, 0, len(found))
	for _, p := range found {
		if p != nil {
			playlists = append(playlists, *p)
		}
	}
	return playlists, nil
}

// scanPlaylist returns nil when path is not a playlist folder.
func (ix *Indexer) scanPlaylist(ctx context.Context, path string) (*Playlist, error) {
	var (
		info    fs.FileInfo
		l       listing
		statErr error
		readErr error
	)
	if err := ix.leaf(ctx, func() {
		if info, statErr = os.Stat(path); statErr == nil && info.IsDir() { // follows links, like the Node backend
			l, readErr = readListing(path)
		}
	}); err != nil {
		return nil, err
	}
	if statErr != nil || !info.IsDir() || readErr != nil {
		return nil, nil
	}
	pi, ok, err := ix.playlistInfo(ctx, path, l)
	if err != nil || !ok {
		return nil, err
	}
	videos := l.videos()
	durations := make([]float64, len(videos))
	g, gctx := errgroup.WithContext(ctx)
	for i, name := range videos {
		infoName, ok := l.find(baseName(name) + infoSuffix)
		if !ok {
			continue
		}
		g.Go(func() error {
			return ix.leaf(gctx, func() { durations[i] = ix.cache.Get(filepath.Join(path, infoName)).Duration })
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var total float64
	for _, d := range durations {
		total += d
	}
	uploader := pi.meta.Uploader
	if uploader == "" {
		uploader = "Unknown"
	}
	return &Playlist{
		ID:            pi.id,
		Name:          filepath.Base(path),
		Title:         cmp.Or(pi.meta.Title, filepath.Base(path)),
		Cover:         pi.cover,
		VideoCount:    len(videos),
		TotalDuration: total,
		Uploader:      uploader,
		UpdatedAt:     info.ModTime().UnixMilli(),
	}, nil
}

// ScanPlaylistVideos returns the videos of the playlist with the given ID, in
// directory order.
func (ix *Indexer) ScanPlaylistVideos(ctx context.Context, dir, playlistID string) (*PlaylistVideos, error) {
	path, err := ix.FindPlaylistPath(ctx, dir, playlistID)
	if err != nil {
		return nil, err
	}
	var (
		l       listing
		readErr error
	)
	if err := ix.leaf(ctx, func() { l, readErr = readListing(path) }); err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, fmt.Errorf("read playlist %s: %w", path, readErr)
	}
	pi, _, err := ix.playlistInfo(ctx, path, l)
	if err != nil {
		return nil, err
	}
	names := l.videos()
	videos := make([]Video, len(names))
	g, gctx := errgroup.WithContext(ctx)
	for i, name := range names {
		g.Go(func() error {
			return ix.leaf(gctx, func() { videos[i] = ix.video(path, l, name, true) })
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return &PlaylistVideos{Title: cmp.Or(pi.meta.Title, filepath.Base(path)), Videos: videos}, nil
}

// ScanAllVideos walks dir recursively and returns every video, newest first:
// by upload date, then (for videos without one) by file creation time.
func (ix *Indexer) ScanAllVideos(ctx context.Context, dir string) ([]Video, error) {
	if _, err := ix.readRoot(ctx, dir); err != nil {
		return nil, err
	}
	var (
		mu     sync.Mutex
		videos []Video
	)
	g, gctx := errgroup.WithContext(ctx)
	var walk func(path string)
	walk = func(path string) {
		g.Go(func() error {
			var (
				l       listing
				readErr error
			)
			if err := ix.leaf(gctx, func() { l, readErr = readListing(path) }); err != nil {
				return err
			}
			if readErr != nil {
				return nil // unreadable folders are skipped, like in the Node backend
			}
			for _, sub := range l.dirs {
				walk(filepath.Join(path, sub))
			}
			names := l.videos()
			if len(names) == 0 {
				return nil
			}
			pi, _, err := ix.playlistInfo(gctx, path, l)
			if err != nil {
				return err
			}
			playlistName := cmp.Or(pi.meta.FullTitle, pi.meta.Title, filepath.Base(path))
			for _, name := range names {
				g.Go(func() error {
					return ix.leaf(gctx, func() {
						v := ix.video(path, l, name, false)
						v.PlaylistID = pi.id
						v.PlaylistName = playlistName
						mu.Lock()
						videos = append(videos, v)
						mu.Unlock()
					})
				})
			}
			return nil
		})
	}
	walk(dir)
	if err := g.Wait(); err != nil {
		return nil, err
	}
	slices.SortFunc(videos, compareNewestFirst)
	return videos, nil
}

func compareNewestFirst(a, b Video) int {
	switch {
	case a.UploadDate != "" && b.UploadDate != "":
		if c := strings.Compare(b.UploadDate, a.UploadDate); c != 0 {
			return c
		}
	case a.UploadDate != "":
		return -1
	case b.UploadDate != "":
		return 1
	default:
		if c := cmp.Compare(b.CTime, a.CTime); c != 0 {
			return c
		}
	}
	return strings.Compare(a.Path, b.Path) // deterministic tie-break
}

// FindPlaylistPath returns the folder directly inside dir whose playlist ID is
// playlistID, using the same ID rules as ScanPlaylists.
func (ix *Indexer) FindPlaylistPath(ctx context.Context, dir, playlistID string) (string, error) {
	entries, err := ix.readRoot(ctx, dir)
	if err != nil {
		return "", err
	}
	if playlistID == "" {
		return "", ErrPlaylistNotFound
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		var (
			l  listing
			ok bool
		)
		if err := ix.leaf(ctx, func() {
			info, err := os.Stat(path)
			if err == nil && info.IsDir() {
				var readErr error
				l, readErr = readListing(path)
				ok = readErr == nil
			}
		}); err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		pi, isPlaylist, err := ix.playlistInfo(ctx, path, l)
		if err != nil {
			return "", err
		}
		if isPlaylist && pi.id != nil && *pi.id == playlistID {
			return path, nil
		}
	}
	return "", ErrPlaylistNotFound
}

// ClearPlaylistCache drops the cached metadata of every file of the playlist
// and returns how many entries were dropped.
func (ix *Indexer) ClearPlaylistCache(ctx context.Context, dir, playlistID string) (int, error) {
	path, err := ix.FindPlaylistPath(ctx, dir, playlistID)
	if err != nil {
		return 0, err
	}
	return ix.cache.ClearPrefix(path), nil
}

func (ix *Indexer) readRoot(ctx context.Context, dir string) ([]os.DirEntry, error) {
	var (
		entries []os.DirEntry
		err     error
	)
	if lerr := ix.leaf(ctx, func() {
		var info fs.FileInfo
		if info, err = os.Stat(dir); err != nil {
			return
		}
		if !info.IsDir() {
			err = fs.ErrNotExist
			return
		}
		entries, err = os.ReadDir(dir)
	}); lerr != nil {
		return nil, lerr
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrDirNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	return entries, nil
}

type playlistInfo struct {
	id    *string
	meta  Metadata // from "000 - *.info.json"; empty if there is none
	cover *string  // image next to that info file
}

// playlistInfo reports whether the folder is a playlist (has a "000 - " file)
// and reads its ID, metadata and cover. The ID is the "id" of the playlist
// info file, or else the first [ID] in the name of the first "000 - " file.
func (ix *Indexer) playlistInfo(ctx context.Context, path string, l listing) (playlistInfo, bool, error) {
	var pi playlistInfo
	zero, infoName := "", ""
	for _, name := range l.files {
		if !strings.HasPrefix(name, playlistMarker) {
			continue
		}
		if zero == "" {
			zero = name
		}
		if infoName == "" && hasSuffixFold(name, infoSuffix) {
			infoName = name
		}
	}
	if zero == "" {
		return pi, false, nil
	}
	if infoName != "" {
		if err := ix.leaf(ctx, func() { pi.meta = ix.cache.Get(filepath.Join(path, infoName)) }); err != nil {
			return pi, false, err
		}
		if img, ok := l.image(infoName[:len(infoName)-len(infoSuffix)]); ok {
			cover := filepath.Join(path, img)
			pi.cover = &cover
		}
	}
	if pi.meta.ID != "" {
		id := pi.meta.ID
		pi.id = &id
	} else if id, ok := idFromName(zero); ok {
		pi.id = &id
	}
	return pi, true, nil
}

// video builds a Video for the file name in folder path. withDescription also
// reads the *.description file (the playlist page needs it, the global list does not).
func (ix *Indexer) video(path string, l listing, name string, withDescription bool) Video {
	base := baseName(name)
	var meta Metadata
	if infoName, ok := l.find(base + infoSuffix); ok {
		meta = ix.cache.Get(filepath.Join(path, infoName))
	}
	v := Video{
		ID:          meta.ID,
		Filename:    name,
		Title:       cmp.Or(meta.FullTitle, meta.Title, name),
		Uploader:    meta.Uploader,
		UploaderURL: meta.UploaderURL,
		ChannelURL:  meta.ChannelURL,
		UploadDate:  meta.UploadDate,
		Timestamp:   meta.Timestamp,
		Duration:    meta.Duration,
		Path:        filepath.Join(path, name),
		Chapters:    meta.Chapters,
	}
	if img, ok := l.image(base); ok {
		thumb := filepath.Join(path, img)
		v.Thumbnail = &thumb
	}
	if withDescription {
		if descName, ok := l.find(base + descSuffix); ok {
			if raw, err := os.ReadFile(filepath.Join(path, descName)); err == nil {
				v.Description = string(raw)
			}
		}
	} else {
		if v.ID == "" {
			v.ID, _ = idFromName(name)
		}
		if info, err := os.Stat(v.Path); err == nil {
			v.CTime = creationTimeMillis(info)
		}
	}
	return v
}

// listing is a folder's content split into files and subfolders, both in
// name order (os.ReadDir sorts by bytes, which is also the order the Node
// backend got from fs.readdir on Windows, unlike the raw NTFS order).
type listing struct {
	files   []string
	dirs    []string
	byLower map[string]string // lower-cased file name -> actual name
}

func readListing(path string) (listing, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return listing{}, err
	}
	l := listing{byLower: make(map[string]string, len(entries))}
	for _, e := range entries {
		if e.IsDir() {
			l.dirs = append(l.dirs, e.Name())
			continue
		}
		l.files = append(l.files, e.Name())
		if _, dup := l.byLower[strings.ToLower(e.Name())]; !dup {
			l.byLower[strings.ToLower(e.Name())] = e.Name()
		}
	}
	return l, nil
}

// find looks a file up case-insensitively (Windows file names are) and returns
// its actual name.
func (l listing) find(name string) (string, bool) {
	actual, ok := l.byLower[strings.ToLower(name)]
	return actual, ok
}

// image returns the first existing base+ext for ext in imageExts order.
func (l listing) image(base string) (string, bool) {
	for _, ext := range imageExts {
		if name, ok := l.find(base + ext); ok {
			return name, true
		}
	}
	return "", false
}

func (l listing) videos() []string {
	var out []string
	for _, name := range l.files {
		if slices.Contains(videoExts, strings.ToLower(filepath.Ext(name))) {
			out = append(out, name)
		}
	}
	return out
}

func idFromName(name string) (string, bool) {
	m := bracketID.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func baseName(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }

func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}
