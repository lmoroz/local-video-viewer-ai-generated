package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
)

const (
	// DefaultMaxEntries bounds the number of cached *.info.json files.
	DefaultMaxEntries = 15000
	// DefaultSaveDelay is how long changes are batched before the cache is written to disk.
	DefaultSaveDelay = 5 * time.Second
	// CacheFileName is the on-disk cache file. The Electron app used
	// metadata-store.json in the same folder with an incompatible format.
	CacheFileName = "metadata-cache.v1.json"

	cacheFormatVersion = 1
)

type cacheEntry struct {
	ModTime int64    `json:"mtime"`
	Size    int64    `json:"size"`
	Data    Metadata `json:"data"`
}

type persistedEntry struct {
	Path string `json:"path"`
	cacheEntry
}

type persistedCache struct {
	Version int              `json:"version"`
	Entries []persistedEntry `json:"entries"`
}

// MetadataCache caches parsed *.info.json files by path.
//
// An entry is valid while the file keeps the same modification time and size.
// The cache is bounded (least recently used entries are evicted), persisted to
// disk with a debounced write, and safe for concurrent use.
type MetadataCache struct {
	file      string
	entries   *lru.Cache[string, cacheEntry]
	saveDelay time.Duration
	log       *slog.Logger

	// Replaceable in tests.
	stat     func(string) (fs.FileInfo, error)
	readFile func(string) ([]byte, error)

	mu       sync.Mutex // guards dirty, timer, timerGen, closed
	dirty    bool
	timer    *time.Timer
	timerGen uint64 // identifies the current timer, so a stale callback does not clear a newer one
	closed   bool
	// scheduled counts timer-driven saves that are pending or running, so Close
	// can wait for one that already fired. Add happens under mu while !closed.
	scheduled sync.WaitGroup

	writeMu sync.Mutex // serialises writes of the cache file
}

// Option configures a MetadataCache.
type Option func(*options)

type options struct {
	maxEntries int
	saveDelay  time.Duration
	log        *slog.Logger
}

// WithMaxEntries overrides DefaultMaxEntries.
func WithMaxEntries(n int) Option { return func(o *options) { o.maxEntries = n } }

// WithSaveDelay overrides DefaultSaveDelay.
func WithSaveDelay(d time.Duration) Option { return func(o *options) { o.saveDelay = d } }

// WithLogger sets the logger (slog.Default() otherwise).
func WithLogger(l *slog.Logger) Option { return func(o *options) { o.log = l } }

// NewMetadataCache creates a cache persisted to file and loads its previous
// contents. A missing file starts an empty cache; an unreadable or incompatible
// one is deleted and the cache starts empty.
func NewMetadataCache(file string, opts ...Option) (*MetadataCache, error) {
	o := options{maxEntries: DefaultMaxEntries, saveDelay: DefaultSaveDelay, log: slog.Default()}
	for _, opt := range opts {
		opt(&o)
	}
	entries, err := lru.New[string, cacheEntry](o.maxEntries)
	if err != nil {
		return nil, fmt.Errorf("metadata cache: %w", err)
	}
	c := &MetadataCache{
		file:      file,
		entries:   entries,
		saveDelay: o.saveDelay,
		log:       o.log,
		stat:      os.Stat,
		readFile:  os.ReadFile,
	}
	c.load()
	return c, nil
}

func (c *MetadataCache) load() {
	raw, err := os.ReadFile(c.file)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var p persistedCache
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	if err == nil && p.Version != cacheFormatVersion {
		err = fmt.Errorf("unsupported cache format version %d", p.Version)
	}
	if err != nil {
		c.log.Warn("metadata cache: discarding unreadable cache file", "file", c.file, "err", err)
		if rmErr := os.Remove(c.file); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			c.log.Warn("metadata cache: cannot remove cache file", "file", c.file, "err", rmErr)
		}
		return
	}
	// Entries are stored oldest first, so re-adding them restores the LRU order.
	for _, e := range p.Entries {
		c.entries.Add(e.Path, e.cacheEntry)
	}
	c.log.Info("metadata cache: loaded", "entries", c.entries.Len())
}

// Get returns the metadata of the *.info.json file at path, reading and parsing
// it only when the cached entry is missing or stale. A missing or unreadable
// file yields an empty Metadata.
func (c *MetadataCache) Get(path string) Metadata {
	key := filepath.Clean(path)
	info, err := c.stat(key)
	if err != nil {
		c.Remove(key)
		return Metadata{}
	}
	modTime, size := info.ModTime().UnixNano(), info.Size()
	if e, ok := c.entries.Get(key); ok && e.ModTime == modTime && e.Size == size {
		return e.Data
	}
	raw, err := c.readFile(key)
	if err != nil {
		return Metadata{}
	}
	data := ParseMetadata(raw)
	c.entries.Add(key, cacheEntry{ModTime: modTime, Size: size, Data: data})
	c.markDirty()
	return data
}

// Remove drops the entry for path, if any.
func (c *MetadataCache) Remove(path string) {
	if c.entries.Remove(filepath.Clean(path)) {
		c.markDirty()
	}
}

// ClearPrefix drops every entry for a file inside dir (at any depth) and
// returns how many were dropped.
func (c *MetadataCache) ClearPrefix(dir string) int {
	prefix := filepath.Clean(dir)
	n := 0
	for _, key := range c.entries.Keys() {
		if IsWithin(key, prefix) && c.entries.Remove(key) {
			n++
		}
	}
	if n > 0 {
		c.markDirty()
		c.log.Info("metadata cache: cleared entries", "dir", prefix, "count", n)
	}
	return n
}

// Len returns the number of cached entries.
func (c *MetadataCache) Len() int { return c.entries.Len() }

// Flush writes pending changes to disk immediately.
func (c *MetadataCache) Flush() error {
	c.mu.Lock()
	if c.timer != nil {
		if c.timer.Stop() { // stopped before firing: the save will never run
			c.scheduled.Done()
		}
		c.timer = nil
	}
	dirty := c.dirty
	c.dirty = false
	c.mu.Unlock()
	if !dirty {
		return nil
	}
	if err := c.write(); err != nil {
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
		return err
	}
	return nil
}

// Close flushes pending changes, waits for a scheduled save that is already
// running and stops scheduling further writes. The cache stays usable in memory.
func (c *MetadataCache) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	err := c.Flush()
	c.scheduled.Wait()
	return err
}

func (c *MetadataCache) markDirty() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirty = true
	if c.timer == nil && !c.closed {
		c.scheduled.Add(1)
		c.timerGen++
		gen := c.timerGen
		c.timer = time.AfterFunc(c.saveDelay, func() { c.saveScheduled(gen) })
	}
}

func (c *MetadataCache) saveScheduled(gen uint64) {
	defer c.scheduled.Done()
	c.mu.Lock()
	if c.timerGen == gen {
		c.timer = nil
	}
	c.mu.Unlock()
	if err := c.Flush(); err != nil {
		c.log.Error("metadata cache: save failed", "file", c.file, "err", err)
	}
}

func (c *MetadataCache) write() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	keys := c.entries.Keys() // oldest first
	p := persistedCache{Version: cacheFormatVersion, Entries: make([]persistedEntry, 0, len(keys))}
	for _, k := range keys {
		if e, ok := c.entries.Peek(k); ok {
			p.Entries = append(p.Entries, persistedEntry{Path: k, cacheEntry: e})
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("metadata cache: encode: %w", err)
	}
	dir := filepath.Dir(c.file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("metadata cache: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".metadata-cache-*.tmp")
	if err != nil {
		return fmt.Errorf("metadata cache: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("metadata cache: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("metadata cache: write: %w", err)
	}
	if err := os.Rename(tmp.Name(), c.file); err != nil {
		return fmt.Errorf("metadata cache: replace: %w", err)
	}
	return nil
}

// IsWithin reports whether path is dir itself or lies inside it. Both must be
// cleaned (filepath.Clean); a raw string prefix is not enough. Paths are
// compared case-insensitively on Windows.
func IsWithin(path, dir string) bool {
	if dir == "" || len(path) < len(dir) || !samePath(path[:len(dir)], dir) {
		return false
	}
	return len(path) == len(dir) || os.IsPathSeparator(path[len(dir)]) || os.IsPathSeparator(dir[len(dir)-1])
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
