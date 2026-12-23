package web

import (
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var scriptSrc = regexp.MustCompile(`<script src="/static/([^"?]+\.js)(\?v=[0-9a-z]+)?" defer></script>`)

// The sound button and script are on every calculator and nowhere else.
func TestSoundOnCalculatorsOnly(t *testing.T) {
	h, _ := newTestServer(t)
	const button = `<button type="button" class="motion" id="sound" hidden>Play sound</button>`
	calculators := pages[:len(pages)-1]
	if len(calculators) != len(modules) {
		t.Fatalf("%d calculator pages, want %d", len(calculators), len(modules))
	}
	for _, p := range calculators {
		body := get(t, h, p).Body.String()
		if n := strings.Count(body, button); n != 1 {
			t.Errorf("%s: %d sound buttons, want 1", p, n)
		}
		if n := strings.Count(body, `<script src="/static/sound.js?v=`); n != 1 {
			t.Errorf("%s: %d sound scripts, want 1", p, n)
		}
	}
	for _, p := range []string{"/about", "/nope"} {
		body := get(t, h, p).Body.String()
		if strings.Contains(body, `id="sound"`) || strings.Contains(body, "sound.js") {
			t.Errorf("%s: has sound, want none", p)
		}
	}
}

// Without a preset in sound.js, a calculator's sound button stays hidden.
func TestEveryCalculatorHasASound(t *testing.T) {
	src, err := fs.ReadFile(staticFS, "static/sound.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range modules {
		if !regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(m.ID) + `: \{`).Match(src) {
			t.Errorf("sound.js has no preset for %q", m.ID)
		}
	}
}

// A script outside the version hash would be cached as immutable under a
// version that doesn't change with it.
func TestEveryPageScriptIsVersioned(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range append([]string{"/nope"}, pages...) {
		body := get(t, h, p).Body.String()
		found := scriptSrc.FindAllStringSubmatch(body, -1)
		if n := strings.Count(body, "<script"); n == 0 || n != len(found) {
			t.Errorf("%s: %d script tags, %d recognized", p, n, len(found))
		}
		for _, m := range found {
			if m[2] == "" {
				t.Errorf("%s: %s has no ?v=", p, m[1])
			}
			if !slices.Contains(scripts, m[1]) {
				t.Errorf("%s: %s is not in the version hash", p, m[1])
			}
		}
	}
}

// Changing any page script changes the version the server really uses.
func TestVersionFollowsEveryScript(t *testing.T) {
	s, err := New(Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range scriptSrc.FindAllStringSubmatch(get(t, s.Handler(), "/").Body.String(), -1) {
		static := fstest.MapFS{}
		for _, name := range scripts {
			js, err := fs.ReadFile(s.static, name)
			if err != nil {
				t.Fatal(err)
			}
			static[name] = &fstest.MapFile{Data: js}
		}
		if v, err := assetVersion(static, s.css); err != nil || v != s.version {
			t.Fatalf("version of the real files = %q (%v), server uses %q", v, err, s.version)
		}
		if static[m[1]] == nil {
			t.Errorf("%s is not in the version hash", m[1])
			continue
		}
		static[m[1]].Data = append(static[m[1]].Data, ' ')
		if v, err := assetVersion(static, s.css); err != nil || v == s.version {
			t.Errorf("changing %s left the version at %q (%v)", m[1], v, err)
		}
	}
}

func TestSoundScriptServed(t *testing.T) {
	s, err := New(Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rec := get(t, h, "/static/sound.js?v="+s.version, "Accept-Encoding", "gzip")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	checkSecurityHeaders(t, "sound.js", rec.Header())
	for k, want := range map[string]string{
		"Content-Type":     "text/javascript; charset=utf-8",
		"Content-Encoding": "gzip",
		"Cache-Control":    "public, max-age=31536000, immutable",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if cc := get(t, h, "/static/sound.js?v=old").Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("stale version: cache-control %q", cc)
	}
}

// nav.js swaps these parts of one calculator for another's; without any of them
// it falls back to loading the page.
func TestPagesHaveThePartsNavSwaps(t *testing.T) {
	h, _ := newTestServer(t)
	for _, m := range modules {
		body := get(t, h, m.Path).Body.String()
		for _, part := range []string{`data-world="` + m.ID + `">`, `<div class="hero">`, `<form class="panel calc-form"`, `<div id="results"`, `<div class="floor">`, `/static/nav.js?v=`} {
			if !strings.Contains(body, part) {
				t.Errorf("%s: no %s", m.Path, part)
			}
		}
	}
	if strings.Contains(get(t, h, "/about").Body.String(), "nav.js") {
		t.Error("/about loads nav.js")
	}
}

// Generated sound needs no change to the content security policy.
func TestSoundKeepsCSP(t *testing.T) {
	const want = "default-src 'self'; img-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; " +
		"object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
	h, _ := newTestServer(t)
	if got := get(t, h, "/").Header().Get("Content-Security-Policy"); got != want {
		t.Errorf("CSP = %q, want %q", got, want)
	}
}

// The sound code never uses the network, the user's numbers or lasting storage.
// A text check: it catches slips, not someone determined to get around it.
func TestSoundScriptSource(t *testing.T) {
	src, err := fs.ReadFile(staticFS, "static/sound.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"fetch", "XMLHttpRequest", "sendBeacon", "WebSocket", "EventSource", "import(", "http://", "https://", "eval", "innerHTML",
		"localStorage", "indexedDB", "cookie", "location", "seaLevel", "dataset.scene", "data-scene", "querySelector", "getAttribute", "FormData",
	} {
		if strings.Contains(string(src), bad) {
			t.Errorf("sound.js contains %q", bad)
		}
	}
	for _, name := range scripts { // nor does any other script reach into the sound
		if name == "sound.js" {
			continue
		}
		js, err := fs.ReadFile(staticFS, "static/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(js), "seaSound") {
			t.Errorf("%s uses seaSound", name)
		}
	}
}
