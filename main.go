// Command LocalVideoViewer is the Wails v3 desktop shell for the local video library.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The frontend is built by `wails3 build` / `wails3 dev` (see Taskfile.yml) before compilation.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "LocalVideoViewer",
		Description: "Local Video Viewer",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Local Video Viewer",
		Width:            1280,
		Height:           800,
		BackgroundColour: application.NewRGB(15, 15, 15),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
