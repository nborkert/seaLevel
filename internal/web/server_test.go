package web

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var fixedNow = func() time.Time { return time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC) }

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func newTestServer(t testing.TB) (http.Handler, *syncBuf) {
	t.Helper()
	buf := &syncBuf{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	s, err := New(Options{Logger: log, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler(), buf
}

func get(t testing.TB, h http.Handler, target string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var pages = []string{"/", "/debts", "/match", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans", "/baby", "/about"}

func checkSecurityHeaders(t *testing.T, target string, h http.Header) {
	t.Helper()
	want := map[string]string{
		"Content-Security-Policy":   "default-src 'self'; img-src 'self'; style-src 'self'; script-src 'self'",
		"X-Content-Type-Options":    "nosniff",
		"Referrer-Policy":           "no-referrer",
		"Strict-Transport-Security": "max-age=",
		"Permissions-Policy":        "camera=()",
		"X-Frame-Options":           "DENY",
	}
	for k, v := range want {
		if !strings.Contains(h.Get(k), v) {
			t.Errorf("%s: header %s = %q, want it to contain %q", target, k, h.Get(k), v)
		}
	}
	csp := h.Get("Content-Security-Policy")
	for _, d := range []string{"frame-ancestors 'none'", "base-uri 'none'", "form-action 'self'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("%s: CSP missing %q", target, d)
		}
	}
}

// inlineCode finds anything a strict CSP would block or that indicates
// injected markup.
var inlineCode = regexp.MustCompile(`(?i)<script(?:\s+[^>]*)?>[^<]+</script>|\sstyle\s*=|\son[a-z]+\s*=|javascript:`)

func TestPagesRenderWithDefaults(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range pages {
		rec := get(t, h, p)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", p, rec.Code)
		}
		body := rec.Body.String()
		checkSecurityHeaders(t, p, rec.Header())
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("%s: content-type %q", p, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: cache-control %q", p, cc)
		}
		for _, must := range []string{"Educational tool only, not financial, tax, investment or legal advice", "<main", `lang="en"`} {
			if !strings.Contains(body, must) {
				t.Errorf("%s: missing %q", p, must)
			}
		}
		if m := inlineCode.FindString(body); m != "" {
			t.Errorf("%s: inline code or style found: %q", p, m)
		}
		if strings.Contains(body, "NaN") || strings.Contains(body, "Inf") && !strings.Contains(body, "Inflation") {
			t.Errorf("%s: NaN/Inf leaked into output", p)
		}
		if p == "/about" {
			continue
		}
		for _, must := range []string{"How we calculate this", "Show the numbers", "<svg", "<title", "<desc", `role="img"`, "Anyone with the link can see them", `class="insight"`} {
			if !strings.Contains(body, must) {
				t.Errorf("%s: missing %q", p, must)
			}
		}
	}
}

func TestEveryFigureHasInsightChartAndTable(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range pages[:len(pages)-1] {
		body := get(t, h, p).Body.String()
		figs := strings.Count(body, `<section class="card figure"`)
		if figs < 2 {
			t.Errorf("%s: only %d figures", p, figs)
		}
		if n := strings.Count(body, `class="insight"`); n != figs {
			t.Errorf("%s: %d insights for %d figures", p, n, figs)
		}
		if n := strings.Count(body, `<details class="data">`); n < figs {
			t.Errorf("%s: %d data tables for %d figures", p, n, figs)
		}
	}
}

func TestAcceptanceNumbersShown(t *testing.T) {
	h, _ := newTestServer(t)
	tests := []struct {
		target string
		want   []string
	}{
		{"/", []string{"$1,104.02", "35.9%", "0.43 mo", "$1,200/yr", "Starter emergency fund ($2,300)", `aria-current="step"`, "30% guideline", "Dec 2036"}},
		{"/?th=2500", []string{"−$295.98", "Your essentials and minimums exceed take-home pay"}},
		{"/?d1=cc,4000,22.83,50", []string{"This payment never pays the debt off"}},
		{"/debts", []string{"75 months sooner", "$3,886", "Avalanche saves", "$296 in interest"}},
		{"/debts?d1=sl,10000,6,200&x=100", []string{"21 months sooner", "$569 less interest"}},
		{"/debts?st=sb", []string{"Snowball"}},
		{"/match", []string{"Contribute 4% to get the full match", "$247,154", "$100/mo"}},
		{"/match?k=6", []string{"You&#39;re getting the full match"}},
		{"/match?sal=200000&k=20", []string{"2026 IRS limit"}},
		{"/pay-or-invest", []string{"$426", "a small difference", "$33,785", "$34,211", "Month 67", "6.6%"}},
		{"/pay-or-invest?ret=4", []string{"$2,315", "$31,655", "$29,340"}},
		{"/pay-or-invest?px=0", []string{"Enter an extra amount to compare"}},
		{"/pay-or-invest?tgt=2", []string{"&gt; 20%"}},
		{"/cost-of-waiting", []string{"$741,463", "$513,424", "$228,039", "$18,000 less"}},
		{"/cost-of-waiting?real=1", []string{"$227,300", "today&#39;s dollars"}},
		{"/cost-of-waiting?dly=0", []string{"No waiting, no cost"}},
		{"/emergency-fund", []string{"$6,900", "24 months", "Dec 2028"}},
		{"/emergency-fund?rent=1600&ess=900", []string{"$7,500", "26 months", "0.4 months"}},
		{"/emergency-fund?cash=10000", []string{"Target reached"}},
		{"/emergency-fund?sv=0", []string{"Not reached at $0/month"}},
		{"/student-loans?d1=sl,30000,6.39,338.97", []string{"$338.97/mo", "$250.00/mo", "Estimate, rules changed July 2026; confirm at StudentAid.gov", "last verified 2026-12-19"}},
		{"/student-loans?d1=sl,30000,6.39,338.97&agi=45000&dep=1", []string{"$100.00/mo"}},
		{"/student-loans?d1=sl,30000,6.39,338.97&agi=8000", []string{"$10.00/mo"}},
		{"/student-loans?dx=1", []string{"$30,000 example"}},
		{"/student-loans?d1=sl,30000,6.39,338.97&agi=20000&wv=1", []string{"Including the unpaid-interest waiver", `name="wv" value="1" checked`}},
		{"/debts", []string{"Minimums only (total)", "Dashed line: total debt if you paid only minimums"}},
		{"/cost-of-waiting", []string{"the first year of waiting is the most expensive one"}},
	}
	for _, tt := range tests {
		body := get(t, h, tt.target).Body.String()
		for _, w := range tt.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: missing %q", tt.target, w)
			}
		}
	}
}

func TestHostileQueries(t *testing.T) {
	h, _ := newTestServer(t)
	hostile := []string{
		"?sal=NaN&th=Inf&rent=-1e308&ess=1e999&cash=0x1p10&k=%00&ret=--5",
		"?d1l=%3Cscript%3Ealert(1)%3C%2Fscript%3E&d1b=100&d1m=10&d1t=%22%3E%3Cimg%20src=x%20onerror=alert(1)%3E",
		"?d1=cc,%3Csvg%20onload=alert(1)%3E,1,1,%3Cb%3Ex&d2=,,,,",
		"?tgt=-1&st=%27%3B&real=%3Cx%3E&hz=99999999999999999999&age=200&tage=-4&dly=1000",
		"?sal=%FF%FE&d1l=%E2%80%AE%FF&d1b=5&d1m=5",
		"?" + strings.Repeat("a=1&", 300),
		"?sal=1&sal=2&sal=3&d9=cc,1,1,1&d99b=4",
		"?%zz=1&sal=%",
		"?d1=sl,1000000,40,1&d2=sl,1000000,40,1&d3=sl,1000000,40,1&d4=sl,1000000,40,1&d5=sl,1000000,40,1&d6=sl,1000000,40,1&d7=sl,1000000,40,1&d8=sl,1000000,40,1&x=50000&hz=600&tgt=8",
	}
	for _, p := range pages {
		for _, q := range hostile {
			rec := get(t, h, p+q)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s%s: status %d", p, q, rec.Code)
			}
			body := rec.Body.String()
			for _, bad := range []string{"<script>alert", "<img src=x", "<svg onload", "onerror=", "<b>x"} {
				if strings.Contains(body, bad) {
					t.Errorf("%s%s: unescaped %q in output", p, q, bad)
				}
			}
			if m := inlineCode.FindString(body); m != "" {
				t.Errorf("%s%s: inline code found: %q", p, q, m)
			}
			checkSecurityHeaders(t, p, rec.Header())
		}
	}
}

func TestAdjustmentsShown(t *testing.T) {
	h, _ := newTestServer(t)
	body := get(t, h, "/?sal=5000000&rent=abc").Body.String()
	for _, w := range []string{"We adjusted a few inputs", "capped at $1,000,000", "couldn&#39;t read", `aria-invalid="true"`, `id="in-sal-msg"`, `aria-describedby="in-sal-help in-sal-msg"`} {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q", w)
		}
	}
	// The fragment carries the adjustments too.
	frag := get(t, h, "/debts?x=999999", "X-Fragment", "1").Body.String()
	if !strings.Contains(frag, "capped at $50,000") {
		t.Errorf("fragment missing adjustment")
	}
}

func TestFragment(t *testing.T) {
	h, _ := newTestServer(t)
	rec := get(t, h, "/debts?x=300", "X-Fragment", "1")
	body := rec.Body.String()
	if rec.Code != 200 || strings.Contains(body, "<html") || strings.Contains(body, "<form") {
		t.Fatalf("fragment should be results only; code %d", rec.Code)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), `<div class="results-inner"`) {
		t.Errorf("fragment root unexpected: %.80s", body)
	}
	if !strings.Contains(body, `data-query="x=300"`) {
		t.Errorf("fragment missing canonical query")
	}
	if v := strings.Join(rec.Header().Values("Vary"), ","); !strings.Contains(v, "X-Fragment") {
		t.Errorf("Vary = %q", v)
	}
}

func TestLinksPreserveQuery(t *testing.T) {
	h, _ := newTestServer(t)
	body := get(t, h, "/match?sal=72000&k=6").Body.String()
	for _, p := range []string{"/debts", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans", "/about"} {
		if !strings.Contains(body, `href="`+p+`?sal=72000&amp;k=6"`) {
			t.Errorf("link to %s does not preserve the query", p)
		}
	}
	// Hidden inputs carry other modules' values through a JS-free submit.
	body = get(t, h, "/match?x=500&st=sb").Body.String()
	if !strings.Contains(body, `<input type="hidden" name="x" value="500">`) || !strings.Contains(body, `name="st" value="sb"`) {
		t.Errorf("hidden inputs missing for other modules' state")
	}
}

func TestMethodsLimitsAndStatic(t *testing.T) {
	h, _ := newTestServer(t)
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(m, "/debts", strings.NewReader("a=1"))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /debts: status %d", m, rec.Code)
		}
		checkSecurityHeaders(t, m, rec.Header())
	}
	req := httptest.NewRequest(http.MethodHead, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.Len() != 0 {
		t.Errorf("HEAD /: code %d, body %d bytes", rec.Code, rec.Body.Len())
	}

	long := get(t, h, "/?sal="+strings.Repeat("1", MaxQueryBytes))
	if long.Code != http.StatusRequestURITooLong {
		t.Errorf("long query: status %d", long.Code)
	}
	checkSecurityHeaders(t, "414", long.Header())

	cases := []struct {
		path   string
		code   int
		ctype  string
		substr string
	}{
		{"/healthz", 200, "text/plain", "ok"},
		{"/static/app.css", 200, "text/css", ".fc-chart"},
		{"/static/app.js", 200, "javascript", "X-Fragment"},
		{"/static/favicon.svg", 200, "image/svg+xml", "<svg"},
		{"/static/", 404, "text/html", ""},
		{"/static/../go.mod", 404, "", ""},
		{"/nope", 404, "text/html", "find that page"},
	}
	for _, c := range cases {
		rec := get(t, h, c.path)
		if rec.Code != c.code && !(c.path == "/static/../go.mod" && rec.Code/100 == 3) {
			t.Errorf("%s: status %d, want %d", c.path, rec.Code, c.code)
		}
		if c.ctype != "" && !strings.Contains(rec.Header().Get("Content-Type"), c.ctype) {
			t.Errorf("%s: content-type %q", c.path, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Body.String(), c.substr) {
			t.Errorf("%s: body missing %q", c.path, c.substr)
		}
		checkSecurityHeaders(t, c.path, rec.Header())
	}
	js := get(t, h, "/static/app.js").Body.String()
	if n := strings.Count(js, "\n"); n > 140 {
		t.Errorf("app.js is %d lines, budget is 140", n)
	}
}

func TestLogsNeverContainQueryStrings(t *testing.T) {
	h, buf := newTestServer(t)
	get(t, h, "/debts?sal=987654&d1l=SecretLabel&x=4321")
	get(t, h, "/nope?token=zzsecret")
	get(t, h, "/?sal="+strings.Repeat("7", MaxQueryBytes))
	logs := buf.String()
	if !strings.Contains(logs, `"path":"/debts"`) || !strings.Contains(logs, `"status":200`) {
		t.Fatalf("expected request log lines, got %s", logs)
	}
	for _, leak := range []string{"987654", "SecretLabel", "4321", "zzsecret", "777777", "?", "query"} {
		if strings.Contains(logs, leak) {
			t.Errorf("log contains %q: %s", leak, logs)
		}
	}
}

func TestPanicRecovery(t *testing.T) {
	buf := &syncBuf{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	h := recoverPanics(log, securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom with secret=" + r.URL.RawQuery)
	})))
	rec := get(t, h, "/x?secret=hunter2")
	if rec.Code != 500 {
		t.Fatalf("status %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if strings.Contains(string(body), "boom") || strings.Contains(buf.String(), "hunter2") {
		t.Errorf("panic details leaked: body=%q log=%q", body, buf.String())
	}
}

func TestWorstCaseRenderTime(t *testing.T) {
	h, _ := newTestServer(t)
	q := "?x=1&hz=600&tage=80&age=30&yrs=50&tgt=1"
	for n := 1; n <= MaxDebts; n++ {
		q += "&d" + string(rune('0'+n)) + "=cc,1000000,40,33334"
	}
	for _, p := range pages[:len(pages)-1] {
		start := time.Now()
		rec := get(t, h, p+q)
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("%s worst case took %v", p, d)
		}
		if rec.Code != 200 {
			t.Errorf("%s worst case status %d", p, rec.Code)
		}
		if rec.Body.Len() > 600_000 {
			t.Errorf("%s worst case page is %d bytes uncompressed", p, rec.Body.Len())
		}
	}
}

func BenchmarkPages(b *testing.B) {
	h, _ := newTestServer(b)
	for _, p := range pages[:len(pages)-1] {
		b.Run(strings.TrimPrefix(p, "/"), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				get(b, h, p)
			}
		})
	}
}
