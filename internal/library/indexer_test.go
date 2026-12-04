package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// tree creates files under root; keys are slash-separated relative paths.
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newTestIndexer(t *testing.T, concurrency int) *Indexer {
	t.Helper()
	c, _ := newTestCache(t)
	return NewIndexer(c, concurrency)
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// --- ScanAllVideos (ported from indexerService.test.ts) ---

func TestScanAllVideosMissingDir(t *testing.T) {
	ix := newTestIndexer(t, 0)
	_, err := ix.ScanAllVideos(context.Background(), filepath.Join(t.TempDir(), "bad"))
	if !errors.Is(err, ErrDirNotFound) {
		t.Fatalf("err = %v, want ErrDirNotFound", err)
	}
}

func TestScanAllVideosMergesMetadata(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"movie.mp4":       "",
		"movie.info.json": `{"id":"123","title":"Cached Title","uploader":"Tester"}`,
		"subfolder/.keep": "",
	})
	videos, err := newTestIndexer(t, 0).ScanAllVideos(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 1 {
		t.Fatalf("got %d videos, want 1", len(videos))
	}
	v := videos[0]
	if v.Filename != "movie.mp4" || v.Title != "Cached Title" || v.Uploader != "Tester" || v.ID != "123" {
		t.Errorf("video = %+v", v)
	}
	if v.Path != filepath.Join(root, "movie.mp4") {
		t.Errorf("path = %q", v.Path)
	}
}

func TestScanAllVideosIDFromFileName(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"video [ABC-123].mp4": ""})
	videos, err := newTestIndexer(t, 0).ScanAllVideos(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if videos[0].ID != "ABC-123" || videos[0].Title != "video [ABC-123].mp4" {
		t.Errorf("video = %+v", videos[0])
	}
}

// --- ScanPlaylists (ported from indexerService.test.ts) ---

func TestScanPlaylistsCountsVideosAndFindsCover(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"Knitting Course/000 - meta.info.json": `{}`,
		"Knitting Course/000 - meta.jpg":       "",
		"Knitting Course/001.mp4":              "",
		"Knitting Course/002.mp4":              "",
	})
	playlists, err := newTestIndexer(t, 0).ScanPlaylists(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(playlists) != 1 {
		t.Fatalf("got %d playlists, want 1", len(playlists))
	}
	p := playlists[0]
	if p.Name != "Knitting Course" || p.VideoCount != 2 {
		t.Errorf("playlist = %+v", p)
	}
	if want := filepath.Join(root, "Knitting Course", "000 - meta.jpg"); deref(p.Cover) != want {
		t.Errorf("cover = %s, want %s", deref(p.Cover), want)
	}
}

func TestScanPlaylistsReadsPlaylistInfo(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"Course [ID1]/000 - [ID1].info.json": `{"title":"Full Course Title","uploader":"Prof"}`,
		"Course [ID1]/video.mp4":             "",
	})
	playlists, err := newTestIndexer(t, 0).ScanPlaylists(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	p := playlists[0]
	if p.Title != "Full Course Title" || deref(p.ID) != "ID1" || p.Uploader != "Prof" {
		t.Errorf("playlist = %+v (id %s)", p, deref(p.ID))
	}
}

// --- new cases ---

func TestScanPlaylistsDefaultsAndDurations(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"Plain/000 - x.txt":    "",
		"Plain/a.mkv":          "",
		"Plain/a.info.json":    `{"duration":10.5}`,
		"Plain/b.WEBM":         "",
		"Plain/b.info.json":    `{"duration":4.5}`,
		"Plain/c.mp4":          "", // no info file
		"Plain/notes.txt":      "",
		"Not a playlist/x.mp4": "",
		"loose.mp4":            "",
	})
	playlists, err := newTestIndexer(t, 0).ScanPlaylists(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(playlists) != 1 {
		t.Fatalf("got %d playlists, want 1 (folders without a \"000 - \" file are not playlists)", len(playlists))
	}
	p := playlists[0]
	if p.Title != "Plain" || p.Uploader != "Unknown" || p.ID != nil || p.Cover != nil {
		t.Errorf("defaults: %+v", p)
	}
	if p.VideoCount != 3 || p.TotalDuration != 15 {
		t.Errorf("videoCount=%d totalDuration=%v, want 3/15", p.VideoCount, p.TotalDuration)
	}
	if p.UpdatedAt == 0 {
		t.Error("updatedAt not set")
	}
}

func TestPlaylistIDPrefersInfoIDEverywhere(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"P/000 - P [bracket].info.json": `{"id":"fromInfo","title":"P"}`,
		"P/v.mp4":                       "",
	})
	ix := newTestIndexer(t, 0)
	ctx := context.Background()

	playlists, err := ix.ScanPlaylists(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if deref(playlists[0].ID) != "fromInfo" {
		t.Fatalf("listing id = %s, want fromInfo", deref(playlists[0].ID))
	}
	// The Node backend listed "fromInfo" but looked folders up by "[bracket]", so the link 404'd.
	if _, err := ix.ScanPlaylistVideos(ctx, root, "fromInfo"); err != nil {
		t.Fatalf("lookup by the listed id: %v", err)
	}
	if _, err := ix.ScanPlaylistVideos(ctx, root, "bracket"); !errors.Is(err, ErrPlaylistNotFound) {
		t.Fatalf("lookup by the bracket id: err = %v, want ErrPlaylistNotFound", err)
	}
	all, err := ix.ScanAllVideos(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if deref(all[0].PlaylistID) != "fromInfo" {
		t.Fatalf("all-videos playlistId = %s, want fromInfo", deref(all[0].PlaylistID))
	}
}

func TestScanPlaylistVideos(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"P/000 - P [pl1].info.json": `{"title":"Playlist Title"}`,
		"P/b.mp4":                   "",
		"P/B.INFO.JSON":             `{"id":"vb","title":"short","fulltitle":"Full B","duration":3,"chapters":[{"start_time":0,"end_time":3,"title":"c"}]}`,
		"P/b.description":           "Line 1\nLine 2",
		"P/b.jpg":                   "",
		"P/b.webp":                  "",
		"P/A.mp4":                   "",
		"P/_c.mkv":                  "",
		"P/_c.info.json":            `{"title":"C"}`,
	})
	got, err := newTestIndexer(t, 0).ScanPlaylistVideos(context.Background(), root, "pl1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Playlist Title" {
		t.Errorf("title = %q", got.Title)
	}
	var names []string
	for _, v := range got.Videos {
		names = append(names, v.Filename)
	}
	// Byte order, as the Node backend returned it: "A" (0x41) < "_" (0x5F) < "b" (0x62).
	if want := []string{"A.mp4", "_c.mkv", "b.mp4"}; !slices.Equal(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
	a, c, b := got.Videos[0], got.Videos[1], got.Videos[2]
	if a.Title != "A.mp4" || a.ID != "" || a.Thumbnail != nil || a.Description != "" {
		t.Errorf("A = %+v", a)
	}
	if b.ID != "vb" || b.Title != "Full B" || b.Duration != 3 || len(b.Chapters) != 1 || b.Description != "Line 1\nLine 2" {
		t.Errorf("b = %+v", b)
	}
	if want := filepath.Join(root, "P", "b.webp"); deref(b.Thumbnail) != want {
		t.Errorf("b thumbnail = %s, want %s (.webp is preferred)", deref(b.Thumbnail), want)
	}
	if c.Title != "C" || b.Path != filepath.Join(root, "P", "b.mp4") {
		t.Errorf("c = %+v, b.Path = %s", c, b.Path)
	}
	if b.PlaylistID != nil || b.CTime != 0 {
		t.Errorf("playlist page videos carry no playlistId/ctime: %+v", b)
	}
}

func TestScanPlaylistVideosErrors(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"P/000 - P [pl1].info.json": `{}`})
	ix := newTestIndexer(t, 0)
	ctx := context.Background()
	if _, err := ix.ScanPlaylistVideos(ctx, root, "nope"); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("unknown id: err = %v", err)
	}
	if _, err := ix.ScanPlaylistVideos(ctx, root, ""); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("empty id: err = %v", err)
	}
	if _, err := ix.ScanPlaylistVideos(ctx, filepath.Join(root, "missing"), "pl1"); !errors.Is(err, ErrDirNotFound) {
		t.Errorf("missing dir: err = %v", err)
	}
	if _, err := ix.ScanPlaylists(ctx, filepath.Join(root, "P", "000 - P [pl1].info.json")); !errors.Is(err, ErrDirNotFound) {
		t.Errorf("file instead of dir: err = %v", err)
	}
}

func TestScanAllVideosRecursesAndNamesPlaylists(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		// yt-dlp writes the playlist .description too; it sorts before .info.json. The Node
		// backend parsed the first "000 - " file as JSON and fell back to the folder name.
		"Folder/000 - Pl [PLX].description": "about",
		"Folder/000 - Pl [PLX].info.json":   `{"id":"PLX","title":"Playlist Title"}`,
		"Folder/v1.mp4":                     "",
		"Folder/v1.info.json":               `{"upload_date":"20240101"}`,
		"Folder/deep/er/v2.mkv":             "",
		"Folder/deep/er/v2.info.json":       `{"upload_date":"20250101","title":"Newest"}`,
		"Folder/deep/notes.txt":             "",
	})
	videos, err := newTestIndexer(t, 0).ScanAllVideos(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 2 {
		t.Fatalf("got %d videos, want 2", len(videos))
	}
	if videos[0].Title != "Newest" || videos[1].Filename != "v1.mp4" {
		t.Fatalf("order = %s, %s", videos[0].Title, videos[1].Filename)
	}
	v1 := videos[1]
	if deref(v1.PlaylistID) != "PLX" || v1.PlaylistName != "Playlist Title" {
		t.Errorf("v1 playlist = %s / %q", deref(v1.PlaylistID), v1.PlaylistName)
	}
	if videos[0].PlaylistID != nil || videos[0].PlaylistName != "er" {
		t.Errorf("v2 outside a playlist: id=%s name=%q", deref(videos[0].PlaylistID), videos[0].PlaylistName)
	}
	if v1.CTime == 0 {
		t.Error("ctime not set")
	}
}

func TestCompareNewestFirst(t *testing.T) {
	vs := []Video{
		{Path: "undated-old", CTime: 1},
		{Path: "2023", UploadDate: "20230101"},
		{Path: "undated-new", CTime: 5},
		{Path: "2025-b", UploadDate: "20250101"},
		{Path: "2025-a", UploadDate: "20250101"},
	}
	slices.SortFunc(vs, compareNewestFirst)
	var got []string
	for _, v := range vs {
		got = append(got, v.Path)
	}
	if want := []string{"2025-a", "2025-b", "2023", "undated-new", "undated-old"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestClearPlaylistCache(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"A/000 - A [a].info.json":    `{}`,
		"A/v.mp4":                    "",
		"A/v.info.json":              `{"duration":1}`,
		"AB/000 - AB [ab].info.json": `{}`,
		"AB/v.mp4":                   "",
		"AB/v.info.json":             `{"duration":1}`,
	})
	ix := newTestIndexer(t, 0)
	ctx := context.Background()
	if _, err := ix.ScanPlaylists(ctx, root); err != nil {
		t.Fatal(err)
	}
	if ix.cache.Len() != 4 {
		t.Fatalf("cache len = %d, want 4", ix.cache.Len())
	}
	n, err := ix.ClearPlaylistCache(ctx, root, "a")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || ix.cache.Len() != 2 {
		t.Fatalf("cleared %d, left %d; want 2/2 (AB must survive)", n, ix.cache.Len())
	}
	if _, err := ix.ClearPlaylistCache(ctx, root, "zzz"); !errors.Is(err, ErrPlaylistNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
}

// The Node backend shared one p-limit(50) between the playlist tasks and the
// video tasks they wait for, so 50+ playlists deadlocked. Here the limit is far
// below the number of playlists.
func TestManyPlaylistsWithTinyConcurrencyDoNotDeadlock(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{}
	for i := range 60 {
		dir := fmt.Sprintf("P%02d", i)
		files[dir+"/000 - x ["+dir+"].info.json"] = `{}`
		files[dir+"/v.mp4"] = ""
		files[dir+"/v.info.json"] = `{"duration":1}`
	}
	tree(t, root, files)
	ix := newTestIndexer(t, 2)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	playlists, err := ix.ScanPlaylists(ctx, root)
	if err != nil {
		t.Fatalf("ScanPlaylists: %v", err)
	}
	if len(playlists) != 60 {
		t.Fatalf("got %d playlists, want 60", len(playlists))
	}
	videos, err := ix.ScanAllVideos(ctx, root)
	if err != nil {
		t.Fatalf("ScanAllVideos: %v", err)
	}
	if len(videos) != 60 {
		t.Fatalf("got %d videos, want 60", len(videos))
	}
}

func TestCancelledContext(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"P/000 - P [p].info.json": `{}`, "P/v.mp4": ""})
	ix := newTestIndexer(t, 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ix.ScanPlaylists(ctx, root); !errors.Is(err, context.Canceled) {
		t.Errorf("ScanPlaylists err = %v", err)
	}
	if _, err := ix.ScanAllVideos(ctx, root); !errors.Is(err, context.Canceled) {
		t.Errorf("ScanAllVideos err = %v", err)
	}
}
