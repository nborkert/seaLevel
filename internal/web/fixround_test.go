package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestCompress(t *testing.T) {
	h, _ := newTestServer(t)
	tests := []struct {
		name, target, accept string
		wantGzip             bool
	}{
		{"page gzipped", "/", "gzip, deflate, br", true},
		{"css gzipped", "/static/app.css", "gzip", true},
		{"no accept", "/", "", false},
		{"q=0 refused", "/", "gzip;q=0", false},
		{"tiny body not gzipped", "/health", "gzip", false},
		{"404 not gzipped", "/nope", "gzip", false},
		{"fragment gzipped", "/debts?x=300", "gzip", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(t, h, tt.target, "Accept-Encoding", tt.accept, "X-Fragment", map[bool]string{true: "1"}[strings.Contains(tt.name, "fragment")])
			gz := rec.Header().Get("Content-Encoding") == "gzip"
			if gz != tt.wantGzip {
				t.Fatalf("gzip = %v, want %v (status %d)", gz, tt.wantGzip, rec.Code)
			}
			if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Accept-Encoding") {
				t.Errorf("Vary lacks Accept-Encoding: %v", rec.Header().Values("Vary"))
			}
			if !gz {
				return
			}
			zr, err := gzip.NewReader(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(zr)
			if err != nil {
				t.Fatal(err)
			}
			plain := get(t, h, tt.target, "X-Fragment", map[bool]string{true: "1"}[strings.Contains(tt.name, "fragment")])
			if string(body) != plain.Body.String() {
				t.Errorf("gzip body differs from plain body (%d vs %d bytes)", len(body), plain.Body.Len())
			}
		})
	}
}

func TestCompressHeadAndSecurityHeaders(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodHead, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Body.Len() != 0 || rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("HEAD: body %d bytes, encoding %q", rec.Body.Len(), rec.Header().Get("Content-Encoding"))
	}
	rec = get(t, h, "/", "Accept-Encoding", "gzip")
	checkSecurityHeaders(t, "/ gzip", rec.Header())
}

func TestHealthAndTooLong(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range []string{"/health", "/healthz"} {
		if rec := get(t, h, p); rec.Code != 200 || rec.Body.String() != "ok\n" {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	rec := get(t, h, "/?x="+strings.Repeat("1", 3000))
	if rec.Code != http.StatusRequestURITooLong || !strings.Contains(rec.Body.String(), "<h1>This link is too long</h1>") {
		t.Errorf("414 page: %d %.80q", rec.Code, rec.Body.String())
	}
}

// WEB-10: the "all" fragment carries the form and results, so field
// errors refresh with live updates.
func TestLiveFragmentIncludesFormAndErrors(t *testing.T) {
	h, _ := newTestServer(t)
	body := get(t, h, "/?th=-5", "X-Fragment", "all").Body.String()
	for _, want := range []string{`<form class="panel calc-form"`, `id="results"`, `class="results-inner"`, `aria-invalid="true"`, `id="in-th-msg"`} {
		if !strings.Contains(body, want) {
			t.Errorf("live fragment missing %q", want)
		}
	}
	if strings.Contains(body, "<html") || strings.Contains(body, "<header") {
		t.Error("live fragment includes page chrome")
	}
}

// WEB-02 / WEB-13: sliders are an unnamed enhancement; the named text
// input keeps any shared value exactly.
func TestSliderPairing(t *testing.T) {
	h, _ := newTestServer(t)
	body := get(t, h, "/debts?x=437.5").Body.String()
	if !strings.Contains(body, `id="in-x" name="x" value="437.5"`) {
		t.Errorf("text input lost the shared value")
	}
	rng := regexp.MustCompile(`<input type="range"[^>]*>`).FindAllString(body, -1)
	if len(rng) == 0 {
		t.Fatal("no sliders")
	}
	for _, r := range rng {
		if strings.Contains(r, " name=") || !strings.Contains(r, "aria-valuetext=") || !strings.Contains(r, " hidden") {
			t.Errorf("bad slider markup: %s", r)
		}
	}
	if !strings.Contains(body, `aria-valuetext="$437.50 a month"`) && !strings.Contains(body, `aria-valuetext="$438 a month"`) {
		t.Errorf("x slider valuetext wrong: %s", rng[0])
	}
}

// Insight text follows the numbers (WEB-03/04/05/06/07/14/17/18).
func TestInsightsFollowTheNumbers(t *testing.T) {
	h, _ := newTestServer(t)
	tests := []struct {
		target  string
		want    []string
		notWant []string
	}{
		{"/?th=0", []string{"n/a"}, []string{"above the 30% line", "0.0%"}},
		{"/cost-of-waiting?ret=0", []string{"nothing compounds"}, []string{"early years compound", "first year of waiting is the most expensive"}},
		{"/cost-of-waiting?ret=-3", []string{"less than the"}, []string{"early years compound", "of the final balance is growth"}},
		{"/cost-of-waiting?dly=0", []string{"No waiting, no cost"}, nil},
		{"/student-loans", nil, []string{"a slower payoff"}},
		{"/match?k=50&sal=200000", []string{"2026 IRS limit"}, []string{"We adjusted"}},
		{"/pay-or-invest?px=0", []string{"Enter an extra amount"}, []string{"0 months sooner", "about —"}},
		{"/pay-or-invest?dx=1", []string{"No debt to compare"}, []string{"0 months sooner"}},
		{"/pay-or-invest", []string{"Break-even ≈", "return: investing ahead"}, []string{"ahead by −", "Investing ahead by $0"}},
	}
	for _, tt := range tests {
		body := get(t, h, tt.target).Body.String()
		for _, w := range tt.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: missing %q", tt.target, w)
			}
		}
		for _, w := range tt.notWant {
			if strings.Contains(body, w) {
				t.Errorf("%s: should not contain %q", tt.target, w)
			}
		}
	}
	if n := strings.Count(get(t, h, "/match?k=50&sal=200000").Body.String(), "2026 IRS limit"); n != 1 {
		t.Errorf("IRS limit warning shown %d times, want 1", n)
	}
}

// WEB-15: each chart's <desc> leads with the figure's insight sentence.
func TestDescLeadsWithInsight(t *testing.T) {
	h, _ := newTestServer(t)
	body := get(t, h, "/cost-of-waiting").Body.String()
	m := regexp.MustCompile(`<desc[^>]*>([^<]*)`).FindAllStringSubmatch(body, -1)
	if len(m) == 0 {
		t.Fatal("no desc")
	}
	for _, d := range m {
		if !strings.Contains(d[1], ".") || len(d[1]) < 20 {
			t.Errorf("desc not a sentence: %q", d[1])
		}
	}
}
