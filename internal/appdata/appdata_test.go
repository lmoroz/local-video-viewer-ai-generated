package appdata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveInstalled(t *testing.T) {
	exeDir, cfg := t.TempDir(), t.TempDir()
	got := Resolve(exeDir, cfg)
	if got.Portable || got.Fallback != nil || got.WebviewDir != "" {
		t.Fatalf("got %+v, want the installed layout", got)
	}
	if want := filepath.Join(cfg, AppName, "cache"); got.CacheDir != want {
		t.Errorf("CacheDir = %q, want %q", got.CacheDir, want)
	}
	if _, err := os.Stat(filepath.Join(exeDir, PortableDir)); !os.IsNotExist(err) {
		t.Error("data folder created without the marker")
	}
}

func TestResolvePortable(t *testing.T) {
	exeDir, cfg := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(exeDir, MarkerFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := Resolve(exeDir, cfg)
	if !got.Portable || got.Fallback != nil {
		t.Fatalf("got %+v, want portable", got)
	}
	root := filepath.Join(exeDir, PortableDir)
	if got.CacheDir != filepath.Join(root, "cache") || got.WebviewDir != filepath.Join(root, "webview") {
		t.Errorf("paths = %+v, want under %s", got, root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("data folder not created: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("write probe left files behind: %v", entries)
	}
}

func TestResolvePortableUnwritableFallsBack(t *testing.T) {
	exeDir, cfg := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(exeDir, MarkerFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// A file where the data folder should be makes the folder impossible to
	// create, on every OS and without touching permissions.
	if err := os.WriteFile(filepath.Join(exeDir, PortableDir), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Resolve(exeDir, cfg)
	if got.Portable || got.Fallback == nil {
		t.Fatalf("got %+v, want a fallback to the user profile", got)
	}
	if want := filepath.Join(cfg, AppName, "cache"); got.CacheDir != want || got.WebviewDir != "" {
		t.Errorf("fallback paths = %+v, want the installed layout", got)
	}
}
