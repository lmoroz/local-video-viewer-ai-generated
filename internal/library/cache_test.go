package library

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newTestCache returns a cache persisted under a temp dir, with a long save
// delay (tests flush explicitly) and a counter of file reads.
func newTestCache(t *testing.T, opts ...Option) (*MetadataCache, *atomic.Int32) {
	t.Helper()
	return newTestCacheAt(t, filepath.Join(t.TempDir(), "cache", CacheFileName), opts...)
}

func newTestCacheAt(t *testing.T, file string, opts ...Option) (*MetadataCache, *atomic.Int32) {
	t.Helper()
	opts = append([]Option{WithSaveDelay(time.Hour), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))}, opts...)
	c, err := NewMetadataCache(file, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	reads := &atomic.Int32{}
	c.readFile = func(p string) ([]byte, error) {
		reads.Add(1)
		return os.ReadFile(p)
	}
	return c, reads
}

func writeInfo(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

var t0 = time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

func TestGetMissingFileReturnsEmpty(t *testing.T) {
	c, reads := newTestCache(t)
	if got := c.Get(filepath.Join(t.TempDir(), "missing.info.json")); !isEmpty(got) {
		t.Fatalf("got %+v, want empty", got)
	}
	if reads.Load() != 0 || c.Len() != 0 {
		t.Fatalf("reads=%d len=%d, want 0/0", reads.Load(), c.Len())
	}
}

func TestGetParsesAndCaches(t *testing.T) {
	c, reads := newTestCache(t)
	p := filepath.Join(t.TempDir(), "video.info.json")
	writeInfo(t, p, `{"id":"vid1","title":"Test Video","duration":120}`, t0)

	for i := range 2 {
		got := c.Get(p)
		if got.ID != "vid1" || got.Title != "Test Video" || got.Duration != 120 {
			t.Fatalf("call %d: got %+v", i, got)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("file read %d times, want 1", reads.Load())
	}
}

func TestGetReloadsWhenModTimeChanges(t *testing.T) {
	c, reads := newTestCache(t)
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"title":"v1"}`, t0)
	c.Get(p)
	writeInfo(t, p, `{"title":"v2"}`, t0.Add(time.Second))

	if got := c.Get(p).Title; got != "v2" {
		t.Fatalf("title = %q, want v2", got)
	}
	if reads.Load() != 2 {
		t.Fatalf("file read %d times, want 2", reads.Load())
	}
}

func TestGetReloadsWhenSizeChangesWithSameModTime(t *testing.T) {
	c, _ := newTestCache(t)
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"title":"v1"}`, t0)
	c.Get(p)
	writeInfo(t, p, `{"title":"version2"}`, t0)

	if got := c.Get(p).Title; got != "version2" {
		t.Fatalf("title = %q, want version2", got)
	}
}

func TestGetDropsEntryWhenFileDisappears(t *testing.T) {
	c, _ := newTestCache(t)
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"title":"v1"}`, t0)
	c.Get(p)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if got := c.Get(p); !isEmpty(got) || c.Len() != 0 {
		t.Fatalf("got %+v len=%d, want empty/0", got, c.Len())
	}
}

func TestPersistsAcrossInstances(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cache", CacheFileName)
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"id":"x","title":"Persisted","dangerousField":1}`, t0)

	first, _ := newTestCacheAt(t, file)
	first.Get(p)
	if err := first.Flush(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "dangerousField") {
		t.Fatal("unknown field was persisted")
	}

	second, reads := newTestCacheAt(t, file)
	if got := second.Get(p).Title; got != "Persisted" {
		t.Fatalf("title = %q, want Persisted", got)
	}
	if reads.Load() != 0 {
		t.Fatalf("file read %d times after reload, want 0", reads.Load())
	}
}

func TestDiscardsUnreadableCacheFile(t *testing.T) {
	for name, content := range map[string]string{
		"corrupt JSON":          `{"version":1,"entries":[`,
		"electron LRU dump":     `[["C:\\a.info.json",{"value":{"mtime":1,"data":{}}}]]`,
		"future format version": `{"version":99,"entries":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), CacheFileName)
			if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			c, _ := newTestCacheAt(t, file)
			if c.Len() != 0 {
				t.Fatalf("len = %d, want 0", c.Len())
			}
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Fatalf("cache file not removed: %v", err)
			}
		})
	}
}

func TestEvictsLeastRecentlyUsedAndKeepsOrderOnReload(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, CacheFileName)
	path := func(i int) string { return filepath.Join(dir, fmt.Sprintf("v%d.info.json", i)) }
	for i := range 3 {
		writeInfo(t, path(i), fmt.Sprintf(`{"id":"v%d"}`, i), t0)
	}

	c, _ := newTestCacheAt(t, file, WithMaxEntries(2))
	c.Get(path(0))
	c.Get(path(1))
	c.Get(path(0)) // v0 becomes the most recently used
	c.Get(path(2)) // evicts v1
	if c.Len() != 2 {
		t.Fatalf("len = %d, want 2", c.Len())
	}
	if err := c.Flush(); err != nil {
		t.Fatal(err)
	}

	reloaded, reads := newTestCacheAt(t, file, WithMaxEntries(2))
	reloaded.Get(path(0))
	reloaded.Get(path(2))
	if reads.Load() != 0 {
		t.Fatalf("v0/v2 re-read %d times, want 0", reads.Load())
	}
	reloaded.Get(path(1))
	if reads.Load() != 1 {
		t.Fatalf("v1 read %d times, want 1 (it was evicted)", reads.Load())
	}
}

func TestRemove(t *testing.T) {
	c, _ := newTestCache(t)
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"id":"x"}`, t0)
	c.Get(p)
	c.Remove(p)
	c.Remove(p) // removing twice is harmless
	if c.Len() != 0 {
		t.Fatalf("len = %d, want 0", c.Len())
	}
}

func TestClearPrefix(t *testing.T) {
	root := t.TempDir()
	files := []string{
		filepath.Join(root, "a", "1.info.json"),
		filepath.Join(root, "a", "nested", "2.info.json"),
		filepath.Join(root, "ab", "3.info.json"), // shares the "a" string prefix, not the directory
		filepath.Join(root, "b", "4.info.json"),
	}
	c, _ := newTestCache(t)
	for _, f := range files {
		writeInfo(t, f, `{"id":"x"}`, t0)
		c.Get(f)
	}

	if n := c.ClearPrefix(filepath.Join(root, "a") + string(filepath.Separator)); n != 2 {
		t.Fatalf("cleared %d, want 2", n)
	}
	if c.Len() != 2 {
		t.Fatalf("len = %d, want 2 (ab/ and b/ must survive)", c.Len())
	}
	if n := c.ClearPrefix(filepath.Join(root, "missing")); n != 0 {
		t.Fatalf("cleared %d for a missing dir, want 0", n)
	}
}

func TestIsWithin(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		path, dir string
		want      bool
	}{
		{"x" + sep + "a" + sep + "f", "x" + sep + "a", true},
		{"x" + sep + "a", "x" + sep + "a", true},
		{"x" + sep + "ab" + sep + "f", "x" + sep + "a", false},
		{"x", "x" + sep + "a", false},
		{sep + "f", sep, true},
	}
	for _, tt := range tests {
		if got := IsWithin(tt.path, tt.dir); got != tt.want {
			t.Errorf("IsWithin(%q, %q) = %v, want %v", tt.path, tt.dir, got, tt.want)
		}
	}
}

func TestDebouncedSave(t *testing.T) {
	file := filepath.Join(t.TempDir(), CacheFileName)
	c, _ := newTestCacheAt(t, file, WithSaveDelay(20*time.Millisecond))
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"id":"x"}`, t0)
	c.Get(p)

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(file); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("cache file was not written by the debounced save")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCloseFlushesAndStopsScheduling(t *testing.T) {
	file := filepath.Join(t.TempDir(), CacheFileName)
	c, _ := newTestCacheAt(t, file, WithSaveDelay(10*time.Millisecond))
	p := filepath.Join(t.TempDir(), "vid.info.json")
	writeInfo(t, p, `{"id":"x"}`, t0)
	c.Get(p)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("Close did not write the cache: %v", err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	c.Remove(p) // a change after Close must not schedule a write
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a write was scheduled after Close")
	}
}

func TestConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	c, _ := newTestCache(t, WithSaveDelay(time.Millisecond))
	for i := range 20 {
		writeInfo(t, filepath.Join(dir, fmt.Sprintf("v%d.info.json", i)), fmt.Sprintf(`{"id":"v%d"}`, i), t0)
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for i := range 200 {
				p := filepath.Join(dir, fmt.Sprintf("v%d.info.json", (g+i)%20))
				if got := c.Get(p).ID; got != fmt.Sprintf("v%d", (g+i)%20) {
					t.Errorf("Get(%s).ID = %q", p, got)
					return
				}
				if i%50 == 0 {
					c.ClearPrefix(dir)
				}
			}
		})
	}
	wg.Wait()
	if err := c.Flush(); err != nil {
		t.Fatal(err)
	}
}

func isEmpty(m Metadata) bool {
	return m.ID == "" && m.Title == "" && m.Chapters == nil && m.Duration == 0
}
