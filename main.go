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
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/lmoroz/local-video-viewer/internal/api"
	"github.com/lmoroz/local-video-viewer/internal/appdata"
	"github.com/lmoroz/local-video-viewer/internal/desktop"
	"github.com/lmoroz/local-video-viewer/internal/library"
)

// The frontend is built by `wails3 build` / `wails3 dev` (see Taskfile.yml) before compilation.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	paths, err := dataPaths()
	if err != nil {
		log.Fatal(err)
	}
	if paths.Fallback != nil {
		slog.Warn("portable mode unavailable, using the user profile", "err", paths.Fallback)
	}
	cache, err := library.NewMetadataCache(filepath.Join(paths.CacheDir, library.CacheFileName))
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
		Name:        appdata.AppName,
		Description: "Local Video Viewer",
		Services:    []application.Service{application.NewService(&desktop.WindowService{})},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: server.Middleware,
		},
		Windows: application.WindowsOptions{
			// localStorage (settings, progress) lives in the WebView2 profile:
			// next to the exe in portable mode, the Wails default otherwise.
			WebviewUserDataPath: paths.WebviewDir,
		},
		// Runs on App.Quit (signals, a future tray "Quit"). Closing the last
		// window does not go through Quit in Wails v3.1.0 on Windows, so
		// shutdown also runs after Run returns.
		OnShutdown: shutdown,
	})

	if paths.Fallback != nil {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			app.Dialog.Warning().
				SetTitle("Portable mode unavailable").
				SetMessage(fmt.Sprintf("%s was found next to the program, but that folder is not writable, "+
					"so settings and cache are kept in %s.\n\nMove the program to a writable folder "+
					"(not Program Files) to use portable mode.", appdata.MarkerFile, filepath.Dir(paths.CacheDir))).
				Show()
		})
	}

	app.Window.NewWithOptions(desktop.WindowOptions("/"))

	err = app.Run()
	shutdown()
	if err != nil {
		log.Fatal(err)
	}
}

// dataPaths resolves the data folders for this executable: next to it when
// portable.txt is there, in the user profile otherwise.
func dataPaths() (appdata.Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return appdata.Paths{}, fmt.Errorf("locate the executable: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return appdata.Paths{}, fmt.Errorf("locate the app data folder: %w", err)
	}
	return appdata.Resolve(filepath.Dir(exe), cfg), nil
}
