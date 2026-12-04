// Command LocalVideoViewer is the Wails v3 desktop shell for the local video library.
package main

import (
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lmoroz/local-video-viewer-ai-generated/internal/api"
	"github.com/lmoroz/local-video-viewer-ai-generated/internal/library"
)

// The frontend is built by `wails3 build` / `wails3 dev` (see Taskfile.yml) before compilation.
//
//go:embed all:frontend/dist
var assets embed.FS

// appName is also the folder name under the user config dir; the Electron
// build used the same %APPDATA%\LocalVideoViewer folder.
const appName = "LocalVideoViewer"

func main() {
	cacheFile, err := cachePath()
	if err != nil {
		log.Fatal(err)
	}
	cache, err := library.NewMetadataCache(cacheFile)
	if err != nil {
		log.Fatal(err)
	}
	server := api.New(library.NewIndexer(cache, 0), slog.Default())
	if err := server.StartMedia(); err != nil {
		// Media then goes through the asset server in capped ranges: it works,
		// but seeking right after load is slow on large files.
		slog.Warn("loopback media server unavailable", "err", err)
	}

	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			if err := server.Close(); err != nil {
				slog.Error("media server: close failed", "err", err)
			}
			if err := cache.Close(); err != nil {
				slog.Error("metadata cache: final save failed", "err", err)
			}
		})
	}

	app := application.New(application.Options{
		Name:        appName,
		Description: "Local Video Viewer",
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: server.Middleware,
		},
		// Runs on App.Quit (signals, a future tray "Quit"). Closing the last
		// window does not go through Quit in Wails v3.1.0 on Windows, so
		// shutdown also runs after Run returns.
		OnShutdown: shutdown,
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Local Video Viewer",
		Width:            1280,
		Height:           800,
		BackgroundColour: application.NewRGB(15, 15, 15),
		URL:              "/",
	})

	err = app.Run()
	shutdown()
	if err != nil {
		log.Fatal(err)
	}
}

func cachePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate the app data folder: %w", err)
	}
	return filepath.Join(dir, appName, "cache", library.CacheFileName), nil
}
