// Package appdata decides where the app keeps its data: in the user profile
// (installed app), or next to the executable (portable mode).
package appdata

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// AppName names the data folder under the user config dir (%APPDATA% on
	// Windows); the Electron build used the same folder.
	AppName = "LocalVideoViewer"
	// MarkerFile next to the executable switches on portable mode.
	MarkerFile = "portable.txt"
	// PortableDir is the data folder created next to the executable in portable mode.
	PortableDir = "data"
)

// Paths are the folders the app writes to.
type Paths struct {
	// Portable is true when the data lives next to the executable.
	Portable bool
	// CacheDir holds the metadata cache file.
	CacheDir string
	// WebviewDir is the WebView2 user data folder (localStorage lives there);
	// empty means the Wails default in the user profile.
	WebviewDir string
	// Fallback explains why portable mode was requested (the marker exists)
	// but the user profile is used instead; nil otherwise.
	Fallback error
}

// Resolve picks the data folders for an executable located in exeDir.
// userConfigDir is os.UserConfigDir() (%APPDATA% on Windows).
func Resolve(exeDir, userConfigDir string) Paths {
	installed := Paths{CacheDir: filepath.Join(userConfigDir, AppName, "cache")}
	if _, err := os.Stat(filepath.Join(exeDir, MarkerFile)); err != nil {
		return installed
	}
	root := filepath.Join(exeDir, PortableDir)
	if err := checkWritable(root); err != nil {
		installed.Fallback = fmt.Errorf("portable data folder %s is not writable: %w", root, err)
		return installed
	}
	return Paths{
		Portable:   true,
		CacheDir:   filepath.Join(root, "cache"),
		WebviewDir: filepath.Join(root, "webview"),
	}
}

// checkWritable creates dir if needed and proves a file can be written there.
// Checking up front matters: WebView2 would otherwise fail to start in an
// unwritable folder (for example under Program Files) and the cache would
// silently never be saved.
func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(name)
}
