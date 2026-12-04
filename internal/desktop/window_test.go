package desktop

import (
	"errors"
	"testing"
)

func TestRouteURL(t *testing.T) {
	ok := map[string]string{
		"/":                          "/#/",
		"/playlist/PL1?dir=E%3A%2Fx": "/#/playlist/PL1?dir=E%3A%2Fx",
		"/video/PL1/v1?dir=E:/lib":   "/#/video/PL1/v1?dir=E:/lib",
	}
	for in, want := range ok {
		got, err := routeURL(in)
		if err != nil || got != want {
			t.Errorf("routeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "playlist/x", "https://evil.example", "//evil.example/x", "/x\\y", "/x\ny"} {
		if _, err := routeURL(bad); !errors.Is(err, ErrInvalidRoute) {
			t.Errorf("routeURL(%q) err = %v, want ErrInvalidRoute", bad, err)
		}
	}
}

func TestWindowOptions(t *testing.T) {
	o := WindowOptions("/#/x")
	if !o.Frameless || o.URL != "/#/x" || o.Width != 1280 || o.Height != 800 {
		t.Errorf("options = %+v", o)
	}
}
