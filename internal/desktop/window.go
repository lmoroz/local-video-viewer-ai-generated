// Package desktop holds the desktop-shell pieces: window options and the
// service the frontend calls to open routes in new windows.
package desktop

import (
	"errors"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WindowOptions returns the options of every app window: frameless (the
// frontend draws its own title bar) with a Windows acrylic backdrop, as in the
// Electron build. url is the page to load, e.g. "/" or "/#/playlist/x".
func WindowOptions(url string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:          "Local Video Viewer",
		Width:          1280,
		Height:         800,
		Frameless:      true,
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			BackdropType: application.Acrylic,
		},
		URL: url,
	}
}

// ErrInvalidRoute is returned for a route that is not an in-app path.
var ErrInvalidRoute = errors.New("route must be an in-app path starting with /")

// WindowService is bound to the frontend. Every exported method becomes a
// frontend binding, so it has no others.
type WindowService struct{}

// OpenWindow opens route (a vue-router hash path such as
// "/playlist/abc?dir=...") in a new window.
func (WindowService) OpenWindow(route string) error {
	url, err := routeURL(route)
	if err != nil {
		return err
	}
	application.Get().Window.NewWithOptions(WindowOptions(url))
	return nil
}

// routeURL turns a hash route into the page URL. Only in-app paths are
// accepted, so the frontend cannot make the app load another origin.
func routeURL(route string) (string, error) {
	if !strings.HasPrefix(route, "/") || strings.HasPrefix(route, "//") || strings.ContainsAny(route, "\\\r\n") {
		return "", ErrInvalidRoute
	}
	return "/#" + route, nil
}
