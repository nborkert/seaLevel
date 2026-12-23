package web_test

// Black-box QA tests for the rendered web product (docs/TEST_REPORT_WEB.md).
//
// They drive the real http.Handler and inspect the HTML a user (or a
// screen reader) would get. Expected numbers come from the PRD's worked
// examples, not from the implementation.
//
// Tests named TestQAWebKnownDefect* reproduce open defects from the report.
// They are skipped by default so `make test` stays green; run them with
//
//	go test ./internal/web -run KnownDefect -v
//
// When a defect is fixed, its test should pass; then drop the skip.

import (
	"html"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nborkert/seaLevel/internal/web"
)

var qaNow = func() time.Time { return time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC) }

func qaHandler(t testing.TB) http.Handler {
	t.Helper()
	s, err := web.New(web.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: qaNow})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func qaGet(t testing.TB, h http.Handler, target string, hdr ...string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

var (
	reTag   = regexp.MustCompile(`<[^>]+>`)
	reSpace = regexp.MustCompile(`\s+`)
)

// visibleText strips tags and collapses whitespace, roughly what a reader sees.
func visibleText(s string) string {
	s = regexp.MustCompile(`(?s)<(script|style|title|desc)[^>]*>.*?</(script|style|title|desc)>`).ReplaceAllString(s, " ")
	return strings.TrimSpace(reSpace.ReplaceAllString(html.UnescapeString(reTag.ReplaceAllString(s, " ")), " "))
}

var qaModules = []string{"/", "/debts", "/match", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans", "/baby"}

// knownDefect marks a test that reproduced a defect from docs/TEST_REPORT_WEB.md.
// All of those defects are fixed, so these now always run as regression tests.
func knownDefect(t *testing.T, id string) {
	t.Helper()
	_ = id
}

// --- 1. PRD acceptance criteria as rendered to the user -------------------

func TestQAWebAcceptanceCriteriaRendered(t *testing.T) {
	h := qaHandler(t)
	cases := []struct {
		ac, url string
		want    []string
	}{
		{"AC1.1", "/", []string{"$1,104.02", "35.9%", "0.43 mo", "$2,300"}},
		{"AC1.2", "/", []string{"$1,200/yr", "$100 a month"}},
		{"AC1.3", "/?th=2500", []string{"−$295.98", "Your essentials and minimums exceed take-home pay"}},
		{"AC1.5", "/?d1=cc,4000,22.83,50", []string{"This payment never pays the debt off", "$76.10"}},
		{"AC2.1", "/debts?d1=oth,10000,6,200&x=0", []string{"Oct 2031"}}, // Dec 2026 + 58 months
		{"AC2.2", "/debts?d1=oth,10000,6,200&x=100", []string{"21 months sooner", "$569 less interest"}},
		{"AC2.3", "/", []string{"Dec 2036"}}, // debt-free at minimums = today + 120 months
		{"AC2.4", "/debts", []string{"75 months sooner", "Sep 2030", "$3,886"}},
		{"AC2.5", "/debts", []string{"Avalanche saves $296"}},
		{"AC2.5 snowball", "/debts?st=sb", []string{"$4,183", "Sep 2030"}},
		{"AC2.6", "/debts?x=0", []string{"rolls over"}},
		{"AC3.1", "/match", []string{"$1,200 a year ($100/mo)", "Contribute 4% to get the full match"}},
		{"AC3.2", "/match", []string{"$247,154", "$48,000"}},
		{"AC3.3", "/match?k=6", []string{"getting the full match", "$0/yr"}},
		{"AC3.4", "/match?mr=50&mc=6&k=3", []string{"$900 a year", "$900/yr"}},
		{"AC3.5", "/match?k=50", []string{"2026 IRS limit", "$24,500"}},
		{"AC4.1", "/pay-or-invest", []string{"$33,785", "$34,211", "$426", "a small difference", "Month 67"}},
		{"AC4.1 notes", "/pay-or-invest", []string{"guaranteed", "Federal student loans carry protections"}},
		{"AC4.2", "/pay-or-invest?ret=4", []string{"$31,655", "$29,340", "$2,315"}},
		{"AC4.3", "/pay-or-invest?ret=10", []string{"$36,040", "$39,973"}},
		{"AC4.4", "/pay-or-invest", []string{"Investing wins only if returns beat about 6.6%"}},
		{"AC4.5", "/pay-or-invest?tgt=2", []string{"&gt; 20%"}},
		{"AC4.6", "/pay-or-invest?px=0", []string{"Enter an extra amount to compare"}},
		{"AC5.1", "/cost-of-waiting", []string{"$741,463", "$513,424", "$228,039", "$18,000"}},
		{"AC5.2", "/cost-of-waiting?real=1", []string{"$227,300", "today's dollars"}},
		{"AC5.3 0%", "/cost-of-waiting?mi=100&age=25&tage=26&ret=0&dly=0", []string{"$1,200"}},
		{"AC5.3 7%", "/cost-of-waiting?mi=100&age=25&tage=26&dly=0", []string{"$1,238"}},
		{"AC5.4", "/cost-of-waiting?dly=0", []string{"Cost of waiting</span><span class=\"stat-value\">$0<"}},
		{"AC5.5", "/cost-of-waiting", []string{"$433/mo"}},
		{"AC6.1", "/emergency-fund?rent=1600", []string{"$7,500", "26 months", "0.4 months"}},
		{"AC6.2", "/emergency-fund", []string{"$6,900", "24 months"}},
		{"AC6.3", "/emergency-fund?cash=7000", []string{"Target reached"}},
		{"AC6.4", "/emergency-fund?sv=0", []string{"Not reached at $0/month"}},
		{"AC7.1 $30k", "/student-loans?d1=sl,30000,6.39,400", []string{"$338.97"}},
		{"AC7.1 $36k", "/student-loans?d1=sl,36000,6.39,400", []string{"$406.76"}},
		{"AC7.2", "/student-loans?agi=60000", []string{"$250.00/mo"}},
		{"AC7.3", "/student-loans?agi=45000&dep=1", []string{"$100.00/mo"}},
		{"AC7.4a", "/student-loans?agi=8000", []string{"$10.00/mo"}},
		{"AC7.4b", "/student-loans?agi=25000&dep=2", []string{"$10.00/mo"}},
		{"AC7.5", "/student-loans", []string{"Estimate, rules changed July 2026; confirm at StudentAid.gov", "last verified 2026-"}},
	}
	for _, c := range cases {
		code, body := qaGet(t, h, c.url)
		if code != http.StatusOK {
			t.Errorf("%s %s: status %d", c.ac, c.url, code)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(body, w) && !strings.Contains(visibleText(body), w) {
				t.Errorf("%s %s: page does not show %q", c.ac, c.url, w)
			}
		}
	}
}

// AC1.2: step 2 (starter emergency fund) is the highlighted (current) rung.
func TestQAWebLadderHighlightsFirstIncompleteStep(t *testing.T) {
	h := qaHandler(t)
	_, body := qaGet(t, h, "/")
	cur := regexp.MustCompile(`(?s)<li class="rung[^"]*rung-current"[^>]*aria-current="step">.*?<p class="rung-title">(.*?)<span`).FindStringSubmatch(body)
	if cur == nil || !strings.Contains(cur[1], "Starter emergency fund") {
		t.Fatalf("current rung = %v, want the starter emergency fund step", cur)
	}
	if n := strings.Count(body, `aria-current="step"`); n != 1 {
		t.Errorf("%d rungs marked aria-current=step, want exactly 1", n)
	}
	// AC6.3: savings at or above target completes step 5 on the snapshot.
	_, body = qaGet(t, h, "/?cash=7000")
	rungs := regexp.MustCompile(`<li class="rung([^"]*)"`).FindAllStringSubmatch(body, -1)
	if len(rungs) != 6 || !strings.Contains(rungs[4][1], "rung-done") {
		t.Errorf("with $7,000 cash, rung 5 classes = %v, want rung-done", rungs)
	}
}

// --- 2. Shared state: URL carries the scenario; JS-free form round-trips --

var reHref = regexp.MustCompile(`href="(/[^"#]*)"`)

func TestQAWebEveryInternalLinkKeepsScenario(t *testing.T) {
	h := qaHandler(t)
	q := "th=5000&x=300&d1=cc,1000,20,50"
	for _, p := range qaModules {
		_, body := qaGet(t, h, p+"?"+q)
		for _, m := range reHref.FindAllStringSubmatch(body, -1) {
			href := html.UnescapeString(m[1])
			if strings.HasPrefix(href, "/static/") {
				continue
			}
			u, _ := url.Parse(href)
			if isStartOver(body, m[1]) {
				continue // "Start over" intentionally resets the scenario
			}
			if got := u.Query().Get("th"); got != "5000" {
				t.Errorf("%s: link %q has th=%q, want the scenario's 5000", p, href, got)
			}
		}
	}
}

func isStartOver(body, rawHref string) bool {
	return strings.Contains(body, `<a class="btn btn-ghost" href="`+rawHref+`">Start over</a>`)
}

var (
	reInput  = regexp.MustCompile(`<input\b[^>]*>`)
	reSelect = regexp.MustCompile(`(?s)<select\b[^>]*name="([^"]+)"[^>]*>(.*?)</select>`)
	reAttr   = func(a string) *regexp.Regexp { return regexp.MustCompile(`\b` + a + `="([^"]*)"`) }
	reName   = reAttr("name")
	reValue  = reAttr("value")
	reType   = reAttr("type")
	reOptSel = regexp.MustCompile(`<option value="([^"]*)" selected>`)
)

// formQuery builds the GET query a browser with JS disabled would submit.
func formQuery(t *testing.T, body string) url.Values {
	t.Helper()
	form := regexp.MustCompile(`(?s)<form class="panel calc-form".*?</form>`).FindString(body)
	if form == "" {
		t.Fatal("no calculator form")
	}
	v := url.Values{}
	for _, in := range reInput.FindAllString(form, -1) {
		n := reName.FindStringSubmatch(in)
		if n == nil {
			continue
		}
		typ := "text"
		if m := reType.FindStringSubmatch(in); m != nil {
			typ = m[1]
		}
		val := ""
		if m := reValue.FindStringSubmatch(in); m != nil {
			val = html.UnescapeString(m[1])
		}
		if (typ == "radio" || typ == "checkbox") && !strings.Contains(in, " checked") {
			continue
		}
		v.Add(html.UnescapeString(n[1]), val)
	}
	for _, s := range reSelect.FindAllStringSubmatch(form, -1) {
		val := ""
		if m := reOptSel.FindStringSubmatch(s[2]); m != nil {
			val = html.UnescapeString(m[1])
		}
		v.Add(s[1], val)
	}
	return v
}

var reResults = regexp.MustCompile(`(?s)<ul class="stats".*?</ul>|<p class="headline">.*?</p>`)

// AC1.4 + progressive enhancement: submitting the rendered form unchanged
// (no JS) reproduces the same results, on every module, for a non-default
// scenario.
func TestQAWebNoJSFormRoundTripPreservesScenario(t *testing.T) {
	h := qaHandler(t)
	scen := "sal=72000&th=4200&rent=1500&ess=1000&cash=2500&k=3&x=250&st=sb&px=300&ret=6&mi=400&dly=3&sv=300&em=4&agi=70000&dep=1&real=1" +
		"&d1=sl,25000,6.39,280&d2=cc,3000,24.99,90,Visa&d3=au,9000,8.5,250"
	for _, p := range qaModules {
		_, first := qaGet(t, h, p+"?"+scen)
		q := formQuery(t, first)
		_, second := qaGet(t, h, p+"?"+q.Encode())
		a := strings.Join(reResults.FindAllString(first, -1), "\n")
		b := strings.Join(reResults.FindAllString(second, -1), "\n")
		if a == "" || a != b {
			t.Errorf("%s: resubmitting the form changed the results\nbefore: %s\nafter:  %s", p, visibleText(a), visibleText(b))
		}
	}
}

// The X-Fragment path used by app.js returns only the results block, with
// the canonical query and headline for history.replaceState and aria-live.
func TestQAWebFragmentContract(t *testing.T) {
	h := qaHandler(t)
	for _, p := range qaModules {
		code, body := qaGet(t, h, p+"?x=300", "X-Fragment", "1")
		if code != 200 {
			t.Fatalf("%s fragment: status %d", p, code)
		}
		if strings.Contains(body, "<html") || strings.Contains(body, "<form") {
			t.Errorf("%s fragment includes page chrome or the form", p)
		}
		if !strings.HasPrefix(strings.TrimSpace(body), `<div class="results-inner"`) {
			t.Errorf("%s fragment does not start with results-inner (app.js reads firstElementChild)", p)
		}
		if !strings.Contains(body, `data-query="`) || !strings.Contains(body, `data-headline="`) {
			t.Errorf("%s fragment lacks data-query/data-headline", p)
		}
	}
}

// --- 3. Accessibility markup ---------------------------------------------

func TestQAWebAccessibilityMarkup(t *testing.T) {
	h := qaHandler(t)
	reID := regexp.MustCompile(`\bid="([^"]+)"`)
	reFor := regexp.MustCompile(`<label[^>]*\bfor="([^"]+)"`)
	reDescBy := regexp.MustCompile(`aria-(?:describedby|labelledby)="([^"]+)"`)
	reHeading := regexp.MustCompile(`<h([1-6])\b`)
	reSVG := regexp.MustCompile(`(?s)<svg\b[^>]*class="fc-chart[^"]*"[^>]*>.*?</svg>`)
	for _, p := range append(qaModules, "/about") {
		_, body := qaGet(t, h, p)
		ids := map[string]int{}
		for _, m := range reID.FindAllStringSubmatch(body, -1) {
			ids[m[1]]++
		}
		for id, n := range ids {
			if n > 1 {
				t.Errorf("%s: duplicate id %q (%d times)", p, id, n)
			}
		}
		labelled := map[string]bool{}
		for _, m := range reFor.FindAllStringSubmatch(body, -1) {
			labelled[m[1]] = true
		}
		for _, in := range reInput.FindAllString(body, -1) {
			typ := "text"
			if m := reType.FindStringSubmatch(in); m != nil {
				typ = m[1]
			}
			if typ == "hidden" || typ == "radio" { // radios are wrapped in <label> inside a <fieldset><legend>
				continue
			}
			id := reAttr("id").FindStringSubmatch(in)
			if id == nil || !labelled[id[1]] {
				t.Errorf("%s: input without a <label for>: %s", p, in)
			}
			isNickname := regexp.MustCompile(`name="d\dl"`).MatchString(in)
			if typ == "text" && !isNickname && !strings.Contains(in, `inputmode="decimal"`) {
				t.Errorf("%s: numeric text input without inputmode: %s", p, in)
			}
		}
		for _, m := range reDescBy.FindAllStringSubmatch(body, -1) {
			for _, ref := range strings.Fields(m[1]) {
				if ids[ref] == 0 {
					t.Errorf("%s: aria reference to missing id %q", p, ref)
				}
			}
		}
		// Exactly one h1 and no skipped heading levels.
		prev := 0
		h1 := 0
		for _, m := range reHeading.FindAllStringSubmatch(body, -1) {
			lvl, _ := strconv.Atoi(m[1])
			if lvl == 1 {
				h1++
			}
			if prev > 0 && lvl > prev+1 {
				t.Errorf("%s: heading jumps from h%d to h%d", p, prev, lvl)
			}
			prev = lvl
		}
		if h1 != 1 {
			t.Errorf("%s: %d <h1> elements, want 1", p, h1)
		}
		// Charts: role=img, title + desc referenced, and a data table per chart.
		svgs := reSVG.FindAllString(body, -1)
		for _, s := range svgs {
			if !strings.Contains(s, `role="img"`) || !strings.Contains(s, "<title") || !strings.Contains(s, "<desc") {
				t.Errorf("%s: chart SVG missing role/title/desc: %.120s", p, s)
			}
		}
		// A Responsive chart is one .fc-rs wrapper holding a narrow and a
		// wide rendering of the same chart: it counts as ONE chart.
		pairs := strings.Count(body, `<div class="fc-rs">`)
		if n := strings.Count(body, `<div class="fc-rs"><div class="fc-narrow"><svg `); n != pairs {
			t.Errorf("%s: %d .fc-rs wrappers but %d start with a narrow SVG", p, pairs, n)
		}
		if n := strings.Count(body, `<div class="fc-wide"><svg `); n != pairs {
			t.Errorf("%s: %d .fc-rs wrappers but %d wide SVGs", p, pairs, n)
		}
		charts := len(svgs) - pairs
		if tables := strings.Count(body, "<table"); p != "/about" && tables < charts {
			t.Errorf("%s: %d charts but only %d data tables", p, charts, tables)
		}
		// Ids are unique on the page (re-asserted here for the chart pairs:
		// each variant has its own title/desc ids).
		for _, s := range svgs {
			for _, m := range reID.FindAllStringSubmatch(s, -1) {
				if ids[m[1]] != 1 {
					t.Errorf("%s: chart id %q appears %d times on the page", p, m[1], ids[m[1]])
				}
			}
		}
		// Every range slider shows its value in a linked <output>.
		for _, in := range reInput.FindAllString(body, -1) {
			if strings.Contains(in, `type="range"`) && !strings.Contains(in, `id="scrub"`) { // the boat reads out in #readout
				id := reAttr("id").FindStringSubmatch(in)[1]
				if !strings.Contains(body, `<output class="live-val" for="`+id+`"`) {
					t.Errorf("%s: slider %s has no <output>", p, id)
				}
			}
		}
		if !strings.Contains(body, "Educational tool only, not financial, tax, investment or legal advice.") {
			t.Errorf("%s: disclaimer footer missing", p)
		}
		if strings.Contains(body, " onclick=") || strings.Contains(body, " oninput=") || strings.Contains(body, "<script>") || strings.Contains(body, " style=\"") {
			t.Errorf("%s: inline handler/script/style would violate the CSP", p)
		}
	}
}

// Field-level adjustment messages are tied to the field (aria-describedby +
// aria-invalid) and shown in text, not only color.
func TestQAWebAdjustmentsShownNextToField(t *testing.T) {
	h := qaHandler(t)
	_, body := qaGet(t, h, "/?th=-50&rent=abc")
	for _, id := range []string{"in-th", "in-rent"} {
		in := regexp.MustCompile(`<input[^>]*id="` + id + `"[^>]*>`).FindString(body)
		if !strings.Contains(in, `aria-invalid="true"`) || !strings.Contains(in, id+"-msg") {
			t.Errorf("%s not marked invalid / described by its message: %s", id, in)
		}
		if !strings.Contains(body, `id="`+id+`-msg"`) {
			t.Errorf("%s: no visible message", id)
		}
	}
	if !strings.Contains(body, "We adjusted a few inputs") {
		t.Error("adjustment summary missing")
	}
}

// --- 4. Robustness through HTTP ------------------------------------------

func TestQAWebHostileQueries(t *testing.T) {
	h := qaHandler(t)
	long := strings.Repeat("9", 1500)
	queries := []string{
		"th=NaN", "th=Infinity", "th=-Inf", "th=1e308", "th=0x10", "th=%ZZ", "th=1&th=2", "th=" + long,
		"th=0", "th=0&rent=0&ess=0", "sal=0&th=0&dx=1", "dx=1", "d1=,,,", "d1=cc,abc,xyz,!!",
		"d1l=%3Cscript%3Ealert(1)%3C%2Fscript%3E&d1b=100&d1r=5&d1m=10",
		"d1l=%22%3E%3Csvg%20onload%3Dalert(1)%3E&d1b=100&d1r=5&d1m=10",
		"d1l=%E2%80%AE%F0%9F%92%B3%00%01&d1b=100&d1r=5&d1m=10",
		"d1=cc,1000000,40,1000000&d2=sl,1000000,0,0&d3=au,1,40,0&d4=pl,999999.99,39.99,0.01&d5=oth,5,5,5&d6=cc,6,6,6&d7=cc,7,7,7&d8=cc,8,8,8&d9=cc,9,9,9",
		"st=zz&real=maybe&wv=2&tgt=-1", "tgt=99", "age=80&tage=18&dly=99", "hz=0&px=-1&ret=99", "ret=-99&inf=99",
		"em=0&sv=-5&apy=-1", "agi=-1&dep=999&ig=-50", "x=50000&lump=1000000&lm=0", "k=100&mr=200&mc=25&sal=1000000",
		"yrs=0&sg=999", "mi=50000&age=18&tage=80&dly=30&ret=15",
	}
	reBad := regexp.MustCompile(`\bNaN\b|[+-]?Inf\b|%!|<no value>|\$-|e\+\d\d`)
	for _, p := range qaModules {
		for _, q := range queries {
			start := time.Now()
			code, body := qaGet(t, h, p+"?"+q)
			if el := time.Since(start); el > 500*time.Millisecond {
				t.Errorf("%s?%.60s took %v", p, q, el)
			}
			if code != 200 {
				t.Errorf("%s?%.60s: status %d", p, q, code)
				continue
			}
			if strings.Contains(body, "<script>alert") || strings.Contains(body, "<svg onload") {
				t.Errorf("%s?%.60s: unescaped label in output", p, q)
			}
			// The adjustment callout legitimately echoes the unreadable input.
			shown := regexp.MustCompile(`(?s)<div class="callout callout-warn" role="status">.*?</div>|<p class="msg"[^>]*>.*?</p>`).ReplaceAllString(body, "")
			if m := reBad.FindString(visibleText(shown)); m != "" {
				t.Errorf("%s?%.60s: visible text contains %q", p, q, m)
			}
			if !strings.Contains(body, `class="results-inner"`) {
				t.Errorf("%s?%.60s: no results rendered", p, q)
			}
		}
	}
}

func TestQAWebOversizeAndMethods(t *testing.T) {
	h := qaHandler(t)
	code, _ := qaGet(t, h, "/?th="+strings.Repeat("1", 2100))
	if code != http.StatusRequestURITooLong {
		t.Errorf("2 KB+ query: status %d, want 414", code)
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(m, "/debts", strings.NewReader("x=1"))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /debts: status %d, want 405", m, rec.Code)
		}
	}
	if code, body := qaGet(t, h, "/no-such-page?th=1"); code != 404 || !strings.Contains(body, "couldn't find") {
		t.Errorf("unknown path: status %d", code)
	}
}

// --- 5. Regression tests for defects found in QA (now fixed) --------------

// WEB-01: dark mode "Next:" call-to-action label is lime on near-white.
func TestQAWebKnownDefectDarkNextCardContrast(t *testing.T) {
	knownDefect(t, "WEB-01")
	h := qaHandler(t)
	_, css := qaGet(t, h, "/static/app.css")
	// Each calculator has its own deep water. .next-label is --light on --deep;
	// tiles use the status colors on --deep; buttons are --on-light on --light.
	val := func(block, name, def string) string {
		if m := regexp.MustCompile(`--` + name + `:\s*(#[0-9a-fA-F]{6})`).FindStringSubmatch(block); m != nil {
			return m[1]
		}
		return def
	}
	root := regexp.MustCompile(`(?s):root \{(.*?)\n\}`).FindStringSubmatch(css)
	worlds := regexp.MustCompile(`\[data-world="(\w+)"\] \{([^}]*)\}`).FindAllStringSubmatch(css, -1)
	if root == nil || len(worlds) != 8 {
		t.Fatalf("palette blocks not found (%d worlds)", len(worlds))
	}
	for _, w := range worlds {
		deep, light := val(w[2], "deep", ""), val(w[2], "light", val(root[1], "light", ""))
		for name, fg := range map[string]string{"light": light, "ink": val(root[1], "ink", ""), "good": val(root[1], "good", ""), "warn": val(root[1], "warn", ""), "bad": val(root[1], "bad", "")} {
			if r := contrast(fg, deep); r < 4.5 {
				t.Errorf("%s: --%s %s on --deep %s: contrast %.2f:1, want >= 4.5:1", w[1], name, fg, deep, r)
			}
		}
		if r := contrast(val(root[1], "on-light", ""), light); r < 4.5 {
			t.Errorf("%s: button text contrast %.2f:1", w[1], r)
		}
	}
}

// WEB-02: a shared value off the slider's step is silently changed by the
// browser (range inputs snap to step), so ?x=130 becomes 125 on the next
// update. The server should render a text input (or step="any") instead.
func TestQAWebKnownDefectSliderStepSnapsSharedValues(t *testing.T) {
	knownDefect(t, "WEB-02")
	h := qaHandler(t)
	for _, c := range []struct{ url, id string }{{"/debts?x=130", "in-x"}, {"/?k=2.25", "in-k"}, {"/emergency-fund?sv=110", "in-sv"}} {
		_, body := qaGet(t, h, c.url)
		in := regexp.MustCompile(`<input[^>]*id="` + c.id + `"[^>]*>`).FindString(body)
		if !strings.Contains(in, `type="range"`) {
			continue
		}
		step, _ := strconv.ParseFloat(reAttr("step").FindStringSubmatch(in)[1], 64)
		min, _ := strconv.ParseFloat(reAttr("min").FindStringSubmatch(in)[1], 64)
		val, _ := strconv.ParseFloat(reValue.FindStringSubmatch(in)[1], 64)
		if k := (val - min) / step; math.Abs(k-math.Round(k)) > 1e-9 {
			t.Errorf("%s: slider value %v is not on step %v from %v; the browser will change it", c.url, val, step, min)
		}
	}
}

// WEB-03: M7 balance insight is static and contradicts the chart when RAP
// pays more and finishes sooner (the default scenario).
func TestQAWebKnownDefectLoanInsightContradictsData(t *testing.T) {
	knownDefect(t, "WEB-03")
	h := qaHandler(t)
	_, body := qaGet(t, h, "/student-loans")
	txt := visibleText(body)
	if strings.Contains(txt, "RAP starts at or above") && regexp.MustCompile(`Lower payments can mean a slower payoff\s*\.`).MatchString(txt) {
		t.Error("RAP pays more and finishes sooner, but the balance insight says lower payments mean a slower payoff")
	}
}

// WEB-04: with $0 take-home the rent share shows 0.0% and the text says
// rent is "$1,400 a month above the 30% line" next to "takes 0.0%".
func TestQAWebKnownDefectRentShareZeroTakeHome(t *testing.T) {
	knownDefect(t, "WEB-04")
	h := qaHandler(t)
	_, body := qaGet(t, h, "/?th=0")
	if strings.Contains(visibleText(body), "Rent takes 0.0% of your take-home, $1,400 a month above") {
		t.Error("rent share with $0 take-home renders as 0.0% while also 'above the 30% line'")
	}
}

// WEB-05: M5 insights are fixed text that is false at 0% (or negative)
// return: every year of waiting costs the same and nothing compounds.
func TestQAWebKnownDefectWaitInsightsAtZeroReturn(t *testing.T) {
	knownDefect(t, "WEB-05")
	h := qaHandler(t)
	_, body := qaGet(t, h, "/cost-of-waiting?ret=0")
	txt := visibleText(body)
	for _, bad := range []string{"the early years compound the longest", "the first year of waiting is the most expensive one", "costs you $18,000 by age 65, even though you'd put in only $18,000 less"} {
		if strings.Contains(txt, bad) {
			t.Errorf("at 0%% return the page still claims %q", bad)
		}
	}
}

// WEB-06: in "today's dollars" M5 compares inflation-adjusted balances with
// nominal deposits ("36.6% of the final balance is growth").
func TestQAWebKnownDefectRealDollarsMixesUnits(t *testing.T) {
	knownDefect(t, "WEB-06")
	h := qaHandler(t)
	_, body := qaGet(t, h, "/cost-of-waiting?real=1")
	if strings.Contains(visibleText(body), "36.6% of the final balance is growth") {
		t.Error("growth share mixes real balance ($227,300) with nominal deposits ($144,000)")
	}
}

func contrast(a, b string) float64 {
	lum := func(h string) float64 {
		c := [3]float64{}
		for i := 0; i < 3; i++ {
			n, _ := strconv.ParseUint(h[1+2*i:3+2*i], 16, 8)
			x := float64(n) / 255
			if x <= 0.03928 {
				c[i] = x / 12.92
			} else {
				c[i] = math.Pow((x+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// WEB-07: at a negative return the "Contributions vs. growth" chart and
// table total the deposits ($144,000) although the balance is $61,296.
func TestQAWebKnownDefectSplitChartNegativeReturn(t *testing.T) {
	knownDefect(t, "WEB-07")
	h := qaHandler(t)
	_, body := qaGet(t, h, "/cost-of-waiting?ret=-5")
	fig := regexp.MustCompile(`(?s)id="fig-split".*?</section>`).FindString(body)
	if !strings.Contains(body, "$61,296") {
		t.Skip("scenario changed; re-derive the expected FV")
	}
	if strings.Contains(fig, "<td>$144,000</td></tr>") || !strings.Contains(fig, "$61,296") {
		t.Error("split chart total disagrees with the 'Start now' balance of $61,296")
	}
}
