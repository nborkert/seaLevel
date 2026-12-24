package web

import (
	"io/fs"
	"strings"
	"testing"
)

// The tide needs the words "Sea Level" to click and the scene to rise in, so
// its script is on every calculator and nowhere else.
func TestTideOnCalculatorsOnly(t *testing.T) {
	h, _ := newTestServer(t)
	for _, m := range modules {
		body := get(t, h, m.Path).Body.String()
		for _, part := range []string{`<script src="/static/tide.js?v=`, `<a class="brand"`, `id="scene"`, `id="motion"`} {
			if n := strings.Count(body, part); n != 1 {
				t.Errorf("%s: %d of %s, want 1", m.Path, n, part)
			}
		}
	}
	for _, p := range []string{"/about", "/nope"} {
		if strings.Contains(get(t, h, p).Body.String(), "tide.js") {
			t.Errorf("%s loads tide.js", p)
		}
	}
}

// The tide is only a picture: it never uses the network or storage, and never
// touches the form or the address. A text check: it catches slips.
func TestTideScriptSource(t *testing.T) {
	src, err := fs.ReadFile(staticFS, "static/tide.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"fetch", "XMLHttpRequest", "sendBeacon", "WebSocket", "import(", "http://", "https://", "eval", "innerHTML",
		"localStorage", "sessionStorage", "indexedDB", "cookie", "location", "history", "FormData", ".value", "stopPropagation", "stopImmediatePropagation",
	} {
		if strings.Contains(string(src), bad) {
			t.Errorf("tide.js contains %q", bad)
		}
	}
}
