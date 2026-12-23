package web_test

// Black-box QA for M8 "Planning for a baby" (PRD §5.8, §6.2–§6.4) through
// the real http.Handler. Expected numbers come from the PRD and from QA's
// independent reference model (see docs/TEST_REPORT_WEB.md §M8), never from
// the engine's own output.
//
// Tests named TestQAWebBabyKnownDefect* reproduce M8 defects QA found
// (QA-M8-01..06). They are fixed and now run by default as regression tests.

import (
	"html"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

// babyDefect skips a test that reproduces an open defect unless QA_DEFECTS
// is set, so the suite stays green:
//
//	QA_DEFECTS=1 go test ./internal/web -run KnownDefect -v
func babyDefect(t *testing.T, id string) {
	t.Helper()
	if os.Getenv("QA_DEFECTS") == "" {
		t.Skip("open defect " + id + " (docs/TEST_REPORT_WEB.md); set QA_DEFECTS=1 to run")
	}
}

const babyHeadlineDefault = "Save $423.56 a month for 24 months to build a $10,165 baby-ready fund."

const babyDisclaimerText = "Planning estimate only. This is not medical, tax, legal or financial advice. Costs vary widely by location, " +
	"insurance plan and family. Leave, FSA and tax-credit eligibility depend on your employer, your state and IRS rules " +
	"(2026 figures, last verified 2026-12-20). Check with HR, your state's paid-leave program and IRS.gov before deciding."

func babyText(t *testing.T, target string) (string, string) {
	t.Helper()
	code, body := qaGet(t, qaHandler(t), target)
	if code != 200 {
		t.Fatalf("%s: status %d", target, code)
	}
	return body, babyNorm(visibleText(body))
}

// babyNorm drops the space visibleText leaves before punctuation that
// follows an inline element ("<strong>…</strong>.").
func babyNorm(s string) string {
	return strings.NewReplacer(" .", ".", " ,", ",").Replace(s)
}

// Zero input must give the PRD headline (task brief, AC8.5).
func TestQAWebBabyZeroInputHeadline(t *testing.T) {
	body, txt := babyText(t, "/baby")
	if !strings.Contains(txt, babyHeadlineDefault) {
		t.Errorf("headline missing: want %q", babyHeadlineDefault)
	}
	if m := regexp.MustCompile(`<p class="headline">(.*?)</p>`).FindStringSubmatch(body); m == nil ||
		visibleText(m[1]) != babyHeadlineDefault {
		t.Errorf("headline element = %v, want exactly %q", m, babyHeadlineDefault)
	}
}

// AC8.1–AC8.18 as the user sees them.
func TestQAWebBabyAcceptanceCriteria(t *testing.T) {
	cases := []struct {
		ac, url string
		want    []string
		not     []string
	}{
		{"AC8.1", "/baby", []string{"$91.67", "$43.75", "$135.42 tax help"}, nil},
		{"AC8.4", "/baby", []string{"$1,104.02 today", "$3,900.00 $0.00 $371.50 $91.67 $43.75 −$2,882.06",
			"$3,000.00 $144.23 $371.50 $91.67 $43.75 −$2,126.29", "$392.94", "Pay lost during leave $10,800"}, nil},
		{"AC8.5", "/baby", []string{"Baby-ready fund $10,165", "Save per month $423.56 until Dec 2028"}, nil},
		{"AC8.6", "/baby", []string{"Free cash drops from $1,104 to $393 a month.",
			"Today $1,400.00 $900.00 $495.98 $0.00 $0.00 $1,104.02",
			"$1,400.00 $900.00 $345.98 $625.00 $371.50 $392.94 $4,035.42 ($3,900.00 + $135.42 tax help)",
			"take-home + $135 tax help"}, nil},
		{"AC8.7", "/baby", []string{"$10,165.44", "Mar 2029 (month 3) $0.03 −$10,165.41", "Dec 2029 (month 12) $3,536.49",
			"Without a fund you'd be $10,165 short by Mar 2029"}, nil},
		{"AC8.8", "/baby", []string{"Unpaid leave is the biggest piece: $10,800.", "One-time costs $2,275", "Pay lost during leave $10,800",
			"Baby costs $1,259", "Your usual free cash −$3,762", "Tax help −$406", "Baby-ready fund — $10,165"}, nil},
		{"AC8.9", "/baby", []string{"In 1 year, Dec 2027 $10,615.41 $884.62 $242.94", "In 2 years (you), Dec 2028 $10,165.41 $423.56 $392.94",
			"In 3 years, Dec 2029 $10,165.41 $282.38 $392.94", "In 5 years, Dec 2031 $9,805.41 $163.43 $512.94",
			"cuts the monthly saving from $884.62 to $282.38", "$150/month of room", "Free cash today $1,104"}, nil},
		{"AC8.10", "/baby?shr=100", []string{"After leave, your budget would run $468.15 short every month.", "covers year one only",
			"$729.43", "$17,506", "$270.83 tax help", "turns into a $468 shortfall"}, []string{"Save $729.43 a month"}},
		{"AC8.11", "/baby?lvp=100", []string{"Save $94.80 a month for 24 months to build a $2,275 baby-ready fund.", "Pay lost during leave $0"},
			[]string{"only 27% of workers had paid family leave"}},
		{"AC8.12", "/baby?lvw=0", []string{"$2,275 baby-ready fund", "$0.00 $625.00 $371.50"}, nil},
		{"AC8.13", "/baby?dcf=1", []string{"$441.85", "$92.66", "about $2,224 a year, compared with a $1,050 credit"}, nil},
		{"AC8.13 off", "/baby", []string{"If your employer offers a Dependent Care FSA (up to $7,500 in 2026), it could save about $2,224 a year, compared with a $1,050 credit. You can't use both on the same dollars."}, nil},
		{"AC8.14", "/baby?bby=0", []string{"You'd need $10,615 set aside now", "Today −$2,275.00 −$2,275.00"}, []string{"a month for 0 months"}},
		{"AC8.15", "/baby?bfs=12000", []string{"You've already set aside enough for year one.", "$0.00"}, nil},
		{"AC8.16", "/baby?chc=0", []string{"$91.67 $0.00"}, []string{"Dependent Care FSA (up to", "Using your employer's Dependent Care FSA"}},
		{"AC8.17", "/baby?lvw=52", []string{"Free cash after leave $392.94", "Pay lost during leave $46,800", "Jan 2030"}, nil},
		{"AC8.18 clamp", "/baby?bby=200&fs=x", []string{"so we used 120", "Unknown tax filing status, so we used single or head of household.",
			"for 120 months"}, nil},
		{"AC8.18 no sl", "/baby?d1=cc,4000,22.83,120&d2=auto,3000,7,150", nil, []string{"On the RAP plan"}},
		// Notices (§5.8)
		{"FMLA always", "/baby?lvp=100&chc=0", []string{"FMLA job protection usually requires 12 months and 1,250 hours"}, nil},
		{"low income", "/baby?agi=34999", []string{"At lower incomes the Child Tax Credit may be limited to its refundable part (up to $1,700)"}, nil},
		{"low income off at 35k", "/baby?agi=35000", nil, []string{"At lower incomes"}},
		{"AGI 0: rate 50", "/baby?agi=0", []string{"$62.50", "At lower incomes"}, nil}, // 50% × 3,000 × .5 / 12
		{"match notice", "/baby?shr=100&k=4", []string{"you'd give up up to $2,400 a year in employer match"}, nil},
		{"match notice hidden when match missed", "/baby?shr=100", nil, []string{"give up up to"}},
		{"save > FCF1", "/baby?lvw=52", []string{"That's more than your free cash today ($1,104.02)."}, nil},
		{"trump + EF", "/baby", []string{"Trump Account", "This fund is on top of your emergency fund."}, nil},
		// AC8.20 (PM ruling P-3): the overspent headline names the gap and the saving.
		{"overspent", "/baby?th=2500", []string{"Your essentials and minimums already exceed take-home pay by $295.98 a month.", "Start with the Snapshot."}, nil},
		// CTC phase-out through the page: 2,150 × .5 / 12 = 89.58; joint keeps 91.67.
		{"CTC 200,001 s", "/baby?agi=200001", []string{"$89.58"}, nil},
		{"CTC 200,000 s", "/baby?agi=200000", []string{"$91.67"}, nil},
		{"CTC 210k j", "/baby?agi=210000&fs=j", []string{"$91.67"}, nil},
		// shr=0: only lost pay and the user's essentials; no tax help.
		{"shr=0", "/baby?shr=0", []string{"$7,038 baby-ready fund", "$293.25", "$1,254.02"}, nil},
	}
	h := qaHandler(t)
	for _, c := range cases {
		code, body := qaGet(t, h, c.url)
		if code != 200 {
			t.Errorf("%s %s: status %d", c.ac, c.url, code)
			continue
		}
		txt := babyNorm(visibleText(body))
		for _, w := range c.want {
			if !strings.Contains(txt, w) {
				t.Errorf("%s %s: missing %q", c.ac, c.url, w)
			}
		}
		for _, n := range c.not {
			if strings.Contains(txt, n) {
				t.Errorf("%s %s: should not show %q", c.ac, c.url, n)
			}
		}
	}
}

// Independent reference model vs. the "(you)" row of the timing table.
func TestQAWebBabyReferenceModel(t *testing.T) {
	re := regexp.MustCompile(`\(you\), \w{3} \d{4} (\S+) (\S+) (\S+)`)
	h := qaHandler(t)
	for _, c := range babyOracleHTTP {
		_, body := qaGet(t, h, "/baby?"+c.q)
		m := re.FindStringSubmatch(visibleText(body))
		if m == nil {
			t.Errorf("%s: no (you) row", c.q)
			continue
		}
		if got := m[1:]; got[0] != c.want[0] || got[1] != c.want[1] || got[2] != c.want[2] {
			t.Errorf("%s:\n got  target/save/fca %v\n want %v", c.q, got, c.want)
		}
	}
}

var babyOracleHTTP = []struct {
	q    string
	want []string
}{
	{"th=2975&rent=1154&ess=1229&bby=7&chc=914&bco=615&bhp=318&bot=9118&lvw=26&lvp=100&shr=100&bfs=0&dcf=0&fs=s&agi=12000&d1=cc,2106,18.41,57.31&d2=cc,11725,20.08,376.20", []string{"$20,196.16", "$2,885.17", "−$1,380.18"}},
	{"th=3722&rent=1313&ess=715&bby=61&chc=1460&bco=824&bhp=192&bot=8414&lvw=40&lvp=0&shr=50&bfs=1469&dcf=1&fs=j&agi=45000&d1=cc,905,29.11,229.95&d2=cc,6456,18.88,337.57", []string{"$25,422.16", "$392.68", "$640.33"}},
	{"th=2742&rent=1316&ess=1399&bby=120&chc=476&bco=435&bhp=259&bot=9833&lvw=31&lvp=100&shr=100&bfs=4237&dcf=1&fs=s&agi=230000&d1=cc,2613,2,291.36", []string{"$17,750.25", "$112.62", "−$943.54"}},
	{"th=7492&rent=710&ess=1474&bby=99&chc=1925&bco=145&bhp=246&bot=3750&lvw=7&lvp=100&shr=85&bfs=11706&dcf=1&fs=j&agi=230000&d1=cc,7085,17.73,227.68&d2=cc,5323,11.01,72.84&d3=cc,1042,6.13,259.32", []string{"$3,187.50", "$0.00", "$3,579.91"}},
	{"th=6283&rent=2398&ess=1202&bby=61&chc=818&bco=266&bhp=354&bot=7955&lvw=29&lvp=100&shr=85&bfs=0&dcf=1&fs=j&agi=180000&dx=1", []string{"$6,761.75", "$110.85", "$1,774.05"}},
	{"th=5591&rent=1911&ess=1255&bby=59&chc=1855&bco=187&bhp=495&bot=6975&lvw=46&lvp=100&shr=0&bfs=10625&dcf=1&fs=j&agi=12000&d1=cc,7238,5.99,286.13", []string{"$0.00", "$0.00", "$2,425.00"}},
	{"th=2114&rent=688&ess=200&bby=120&chc=2378&bco=559&bhp=477&bot=1360&lvw=39&lvp=20&shr=30&bfs=0&dcf=1&fs=j&agi=45000&dx=1", []string{"$6,396.69", "$53.31", "$312.39"}},
	{"th=4567&rent=1861&ess=1394&bby=120&chc=552&bco=558&bhp=114&bot=7749&lvw=37&lvp=20&shr=100&bfs=14352&dcf=0&fs=j&agi=420000&d1=cc,2717,24,230.34", []string{"$32,089.89", "$147.82", "$238.00"}},
	{"th=6159&rent=1343&ess=999&bby=13&chc=2130&bco=826&bhp=100&bot=6160&lvw=0&lvp=0&shr=85&bfs=0&dcf=0&fs=j&agi=420000&d1=cc,922,1.04,281.80&d2=cc,8299,13.42,267.81", []string{"$5,236.00", "$402.77", "$1,079.09"}},
	{"th=5687&rent=1167&ess=448&bby=120&chc=1911&bco=585&bhp=316&bot=2797&lvw=9&lvp=20&shr=85&bfs=10212&dcf=1&fs=s&agi=420000&dx=1", []string{"$4,549.31", "$0.00", "$1,839.32"}},
}

// AC8.19 and §6.4: disclaimer, share warning and a generic title on every
// render, including the no-JS full page and the fragment.
func TestQAWebBabyDisclaimerShareWarningTitle(t *testing.T) {
	h := qaHandler(t)
	for _, q := range []string{"", "?shr=100", "?bby=0", "?th=0", "?bfs=999999", "?lvw=52&bby=120", "?dx=1&chc=0&bco=0&bhp=0&bot=0&lvw=0", "?bby=abc&fs=zz"} {
		_, body := qaGet(t, h, "/baby"+q)
		txt := visibleText(body)
		if !strings.Contains(txt, babyDisclaimerText) {
			t.Errorf("/baby%s: M8 disclaimer missing", q)
		}
		if !strings.Contains(txt, "Your numbers are in this link. Anyone with the link can see them.") ||
			!strings.Contains(txt, "This link shows that you're planning for a baby.") {
			t.Errorf("/baby%s: share warning incomplete", q)
		}
		if !strings.Contains(txt, "Educational tool only, not financial, tax, investment or legal advice.") {
			t.Errorf("/baby%s: §6.5 footer missing", q)
		}
		m := regexp.MustCompile(`<title>([^<]*)</title>`).FindStringSubmatch(body)
		if m == nil || !strings.HasPrefix(m[1], "Planning for a baby") || strings.ContainsAny(m[1], "$0123456789") {
			t.Errorf("/baby%s: page title %v is not generic", q, m)
		}
		_, frag := qaGet(t, h, "/baby"+q, "X-Fragment", "1")
		if !strings.Contains(visibleText(frag), babyDisclaimerText) {
			t.Errorf("/baby%s fragment: disclaimer missing", q)
		}
	}
	// SEC-M3: the baby keys ride in every page's links, so any page whose
	// link carries them shows the warning; a page without them doesn't.
	if _, body := qaGet(t, h, "/debts?bby=12"); !strings.Contains(body, "planning for a baby.") {
		t.Error("/debts?bby=12 does not show the baby share warning")
	}
	if _, body := qaGet(t, h, "/debts"); strings.Contains(body, "planning for a baby.") {
		t.Error("/debts shows the baby share warning without baby inputs")
	}
}

// §5.0/§6.2: every M8 chart is an SVG with role=img, <title> and a <desc>
// that leads with the insight, plus a data table; both narrow and wide
// variants exist (§6.3).
func TestQAWebBabyChartAccessibility(t *testing.T) {
	body, _ := babyText(t, "/baby")
	for _, id := range []string{"baby-month", "baby-timeline", "baby-fund", "baby-timing"} {
		for _, v := range []string{"fc-" + id, "fc-" + id + "-w"} {
			re := regexp.MustCompile(`(?s)<svg[^>]*role="img"[^>]*aria-labelledby="` + v + `-t ` + v + `-d"[^>]*>.*?</svg>`)
			svg := re.FindString(body)
			if svg == "" {
				t.Errorf("%s: no role=img SVG labelled by title+desc", v)
				continue
			}
			if !strings.Contains(svg, `<title id="`+v+`-t">`) || !strings.Contains(svg, `<desc id="`+v+`-d">`) {
				t.Errorf("%s: title/desc ids missing", v)
			}
		}
		sec := regexp.MustCompile(`(?s)<section class="card figure" id="fig-` + id + `".*?</section>`).FindString(body)
		if !strings.Contains(sec, "<table") || !strings.Contains(sec, "<details") {
			t.Errorf("fig-%s: no collapsed data table", id)
		}
	}
	// desc summarizes the insight.
	if !strings.Contains(body, `<desc id="fc-baby-month-d">Free cash drops from $1,104 to $393 a month.`) {
		t.Error("chart 1 desc does not lead with the insight")
	}
	// Chart 1 shortfall: hatched pattern only when free cash after leave < 0.
	if strings.Contains(body, "<pattern") {
		t.Error("defaults draw a shortfall pattern")
	}
	solo, _ := babyText(t, "/baby?shr=100")
	if !regexp.MustCompile(`(?s)id="fig-baby-month".*?<pattern`).MatchString(solo) {
		t.Error("shr=100: no hatched shortfall pattern in chart 1")
	}
	// Target 0: waterfall replaced by text.
	_, txt := babyText(t, "/baby?chc=0&bco=0&bhp=0&bot=0&lvw=0")
	if !strings.Contains(txt, "No fund needed") {
		t.Error("target 0: missing 'No fund needed' text")
	}
}

// AC8.18: RAP link has dep = current + 1 and keeps the M8 query.
func TestQAWebBabyRAPLink(t *testing.T) {
	q := "bby=36&chc=900&bco=400&bhp=200&bot=6000&lvw=16&lvp=60&shr=70&bfs=500&dcf=1&fs=j&agi=150000"
	for _, c := range []struct{ extra, dep string }{{"", "1"}, {"&dep=2", "3"}} {
		body, _ := babyText(t, "/baby?"+q+c.extra)
		m := regexp.MustCompile(`href="(/student-loans\?[^"]*)"[^>]*>See your loan estimate with one more dependent`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("dep%s: RAP link missing", c.extra)
		}
		u, _ := url.Parse(html.UnescapeString(m[1]))
		v := u.Query()
		if v.Get("dep") != c.dep || len(v["dep"]) != 1 {
			t.Errorf("RAP link dep = %v, want %s", v["dep"], c.dep)
		}
		for _, kv := range strings.Split(q, "&") {
			k, val, _ := strings.Cut(kv, "=")
			if v.Get(k) != val {
				t.Errorf("RAP link lost %s=%s (got %q)", k, val, v.Get(k))
			}
		}
	}
}

// AC8.18 / AC1.4: the no-JS form resubmits to identical results, and every
// internal link from every module carries the M8 inputs.
func TestQAWebBabyStateRoundTrip(t *testing.T) {
	h := qaHandler(t)
	scen := "bby=30&chc=1100&bco=450&bhp=210&bot=5200&lvw=14&lvp=40&shr=65&bfs=800&dcf=1&fs=j&agi=95000" +
		"&th=4100&rent=1300&ess=950&d1=sl,18000,5.5,210&d2=au,6000,8,220"
	_, first := qaGet(t, h, "/baby?"+scen)
	q := formQuery(t, first)
	for _, k := range []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr", "bfs", "dcf", "fs", "agi"} {
		if len(q[k]) == 0 {
			t.Errorf("no-JS form does not submit %s", k)
		}
	}
	_, second := qaGet(t, h, "/baby?"+q.Encode())
	a := strings.Join(reResults.FindAllString(first, -1), "\n")
	b := strings.Join(reResults.FindAllString(second, -1), "\n")
	if a == "" || a != b {
		t.Errorf("resubmitting the /baby form changed the results\nbefore: %s\nafter:  %s", visibleText(a), visibleText(b))
	}
	// Unchecking the FSA box in a no-JS form must turn it off.
	q.Del("dcf")
	_, third := qaGet(t, h, "/baby?"+q.Encode())
	if strings.Contains(visibleText(third), "Using your employer's Dependent Care FSA") {
		t.Error("unchecked dcf still treated as on")
	}
	want, _ := url.ParseQuery(scen)
	for _, p := range qaModules {
		_, body := qaGet(t, h, p+"?"+scen)
		for _, m := range reHref.FindAllStringSubmatch(body, -1) {
			href := html.UnescapeString(m[1])
			// The SEC-M3 "Remove baby details" link drops them on purpose.
			if strings.HasPrefix(href, "/static/") || isStartOver(body, m[1]) || strings.Contains(body, `<a href="`+m[1]+`" data-strip=`) {
				continue
			}
			u, _ := url.Parse(href)
			for _, k := range []string{"bby", "shr", "dcf", "fs", "bfs"} {
				if u.Query().Get(k) != want.Get(k) {
					t.Errorf("%s: link %q has %s=%q, want %q", p, href, k, u.Query().Get(k), want.Get(k))
					break
				}
			}
		}
	}
}

// Hostile and duplicated parameters: always 200, clamped with a message,
// never NaN/Inf, never a negative arrival or leave.
func TestQAWebBabyHostileParams(t *testing.T) {
	h := qaHandler(t)
	cases := []struct{ q, want string }{
		{"bby=-5", "can't be below 0"}, {"bby=abc", `We couldn't read "abc"`}, {"bby=1e9", "We couldn't read"},
		{"bby=NaN", "We couldn't read"}, {"bby=12.5", "so we used 13"}, {"chc=-1", "can't be below $0"},
		{"chc=99999999", "capped at $10,000"}, {"lvp=150", "capped at 100%"}, {"lvp=-10", "can't be below 0%"},
		{"shr=100.4", "capped at 100%"}, {"lvw=53", "capped at 52"}, {"bfs=1e308", "We couldn't read"},
		{"bhp=3001", "capped at $3,000"}, {"bco=5001", "capped at $5,000"}, {"bot=100001", "capped at $100,000"},
		{"bfs=1000001", "capped at $1,000,000"}, {"fs=J", "Unknown tax filing status"}, {"fs=%3Cscript%3E", "Unknown tax filing status"},
		{"bby=120&lvw=52&shr=100&chc=10000&bco=5000&bhp=3000&bot=100000", "covers year one only"},
		{"bby=0&lvw=52&shr=100", "Needed now"}, {"th=0", "already exceed take-home pay"},
	}
	for _, c := range cases {
		for _, hdr := range [][]string{nil, {"X-Fragment", "1"}, {"X-Fragment", "all"}} {
			code, body := qaGet(t, h, "/baby?"+c.q, hdr...)
			if code != 200 {
				t.Errorf("%s %v: status %d", c.q, hdr, code)
				continue
			}
			txt := babyNorm(visibleText(body))
			if regexp.MustCompile(`\$NaN|NaN%|\$\+?Inf|−?\$Inf`).MatchString(txt) || strings.Contains(body, "<script>") {
				t.Errorf("%s %v: NaN/Inf/script in output", c.q, hdr)
			}
			if hdr == nil && !strings.Contains(txt, c.want) {
				t.Errorf("%s: missing %q", c.q, c.want)
			}
		}
	}
	// Duplicates: the first value wins, consistently with other params.
	_, txt := babyText(t, "/baby?bby=36&bby=12")
	if !strings.Contains(txt, "$282.38 a month for 36 months") {
		t.Error("bby=36&bby=12: first value did not win")
	}
	_, txt = babyText(t, "/baby?fs=s&fs=j&agi=210000")
	if !strings.Contains(txt, "$89.58") && !strings.Contains(txt, "$70.83") {
		// single at 210k: CTC 1,700 × .5/12 = 70.83
		t.Error("fs=s&fs=j: first value did not win")
	}
	// Junk dcf values are off (parsed like wv).
	for _, v := range []string{"yes", "2", "0"} {
		_, txt := babyText(t, "/baby?dcf="+v)
		if strings.Contains(txt, "Using your employer's") {
			t.Errorf("dcf=%s treated as on", v)
		}
	}
}

// M8 inputs must not change other modules' results.
func TestQAWebBabyOtherModulesUnaffected(t *testing.T) {
	h := qaHandler(t)
	m8 := "bby=0&chc=9000&bco=4000&bhp=2000&bot=90000&lvw=52&lvp=0&shr=100&bfs=50000&dcf=1&fs=j"
	for _, p := range qaModules[:7] {
		_, a := qaGet(t, h, p)
		_, b := qaGet(t, h, p+"?"+m8)
		ra := strings.Join(reResults.FindAllString(a, -1), "\n")
		rb := strings.Join(reResults.FindAllString(b, -1), "\n")
		if ra != rb {
			t.Errorf("%s: M8 params changed results\n%s\n%s", p, visibleText(ra), visibleText(rb))
		}
	}
	_, body := qaGet(t, h, "/about")
	for _, w := range []string{"Child Tax Credit (2026)", "$2,200 per child", "$1,700 refundable", "Dependent Care FSA limit (2026)", "$7,500",
		"7.65% FICA", "22% income tax", "$3,000 for one child", "2026-12-20"} {
		if !strings.Contains(visibleText(body), w) {
			t.Errorf("/about missing %q", w)
		}
	}
}

// --- Fixed defects (regression tests) --------------------------------------

// QA-M8-01: an unreadable AGI says "we used $0" but the page uses the
// salary ($60,000). Also affects /student-loans (pre-existing).
func TestQAWebBabyKnownDefectAGIFallbackMessage(t *testing.T) {
	_, txt := babyText(t, "/baby?agi=abc")
	if strings.Contains(txt, `for approximate AGI, so we used $0.`) {
		t.Error(`message says AGI $0, but results use the salary (headline is the $60,000 default)`)
	}
	if !strings.Contains(txt, `We couldn't read "abc" for approximate AGI, so we used your salary, $60,000.`) ||
		!strings.Contains(txt, babyHeadlineDefault) {
		t.Error("unreadable AGI: message should name the salary actually used, and results should be the $60,000 defaults")
	}
	_, txt = babyText(t, "/student-loans?agi=abc&sal=48000")
	if !strings.Contains(txt, "so we used your salary, $48,000.") {
		t.Error("M7: unreadable AGI message should name the salary")
	}
}

// QA-M8-02: with bby=0 chart 4 draws a $0 "Save per month" bar for the user's
// row, which reads as "nothing to save" although $10,615 is needed now.
func TestQAWebBabyKnownDefectNowRowZeroSaveBar(t *testing.T) {
	body, _ := babyText(t, "/baby?bby=0")
	if strings.Contains(body, "Now (you): Save per month $0,") {
		t.Error("chart 4 shows Save per month $0 for 'Now (you)' while $10,615 is needed now")
	}
	// AC8.23: labelled row, no save bar (no tooltip/desc entry), free-cash bar drawn, table cell.
	for _, v := range []string{"fc-baby-timing", "fc-baby-timing-w"} {
		svg := regexp.MustCompile(`(?s)<svg[^>]*aria-labelledby="` + v + `-t[^>]*>.*?</svg>`).FindString(body)
		if !strings.Contains(svg, ">Now (you): $10,615 needed now<") {
			t.Errorf("%s: row label lacks the needed-now amount", v)
		}
		if strings.Contains(svg, "Now (you): $10,615 needed now · Save per month") {
			t.Errorf("%s: a Save per month bar is drawn for the Now row", v)
		}
		if !strings.Contains(svg, "<title>Now (you): $10,615 needed now · Free cash after leave: $243</title>") {
			t.Errorf("%s: Now row's free-cash bar missing", v)
		}
	}
	_, txt := babyText(t, "/baby?bby=0")
	if !strings.Contains(txt, "Now (you): $10,615 needed now, Dec 2026 $10,615.41 — ($10,615 needed now) $242.94") {
		t.Error("AC8.23 table row wrong")
	}
	if !strings.Contains(txt, "Waiting from 1 to 3 years cuts the monthly saving from $884.62 to $282.38.") {
		t.Error("AC8.23: insight should still compare 12 and 36 months")
	}
}

// QA-M8-03: chart 1 insight credits paid-off debts when there are none.
func TestQAWebBabyKnownDefectInsightCreditsDebts(t *testing.T) {
	_, txt := babyText(t, "/baby?dx=1&chc=0&bco=0&bhp=0&lvw=0")
	if strings.Contains(txt, "as debts paid off before then make room") {
		t.Error("no debts, yet the insight says paid-off debts made room (the rise is the $91.67 tax help)")
	}
	if !strings.Contains(txt, "Free cash goes from $1,600 to $1,692 a month, thanks to $92 of tax help.") {
		t.Error("insight should attribute the rise to tax help")
	}
}

// QA-M8-04, resolved as a PRD fix (ruling P-3, AC8.20): when FCF₁ < 0 the
// "Saving vs. free cash" notice stays hidden and headline case 1 carries the
// message instead, naming the gap and the saving the plan needs.
func TestQAWebBabyKnownDefectSaveNoticeHiddenWhenOverspent(t *testing.T) {
	_, txt := babyText(t, "/baby?th=2500")
	txt = babyNorm(txt)
	if strings.Contains(txt, "That's more than your free cash today") {
		t.Error("FCF₁ −$295.98 < 0: the save notice must be hidden (AC8.20)")
	}
	for _, w := range []string{"by $295.98 a month", "So there's no room yet to save the $814.67 a month this plan needs."} {
		if !strings.Contains(txt, w) {
			t.Errorf("overspent headline missing %q (AC8.20)", w)
		}
	}
}

// QA-M8-05: at dep=10 (the M7 max) the RAP link promises "one more
// dependent" but keeps dep=10.
func TestQAWebBabyKnownDefectRAPLinkAtMaxDependents(t *testing.T) {
	body, _ := babyText(t, "/baby?dep=10")
	if regexp.MustCompile(`dep=10"[^>]*>See your loan estimate with one more dependent`).MatchString(body) {
		t.Error("link text says one more dependent but dep stays 10")
	}
	if !regexp.MustCompile(`href="/student-loans\?dep=10"[^>]*>See your loan estimate with your 10 dependents<`).MatchString(body) {
		t.Error("dep=10: link should keep dep=10 and say so")
	}
	body, _ = babyText(t, "/baby?dep=9")
	if !regexp.MustCompile(`href="/student-loans\?dep=10"[^>]*>See your loan estimate with one more dependent<`).MatchString(body) {
		t.Error("dep=9: link should go to dep=10 with 'one more dependent'")
	}
}

// QA-M8-06: on the narrow (phone) chart 1 the after-leave row label is cut
// to "…take-home + $…", losing the PRD's "take-home + $Z tax help".
func TestQAWebBabyKnownDefectNarrowRowLabelTruncated(t *testing.T) {
	body, _ := babyText(t, "/baby")
	svg := regexp.MustCompile(`(?s)<svg[^>]*aria-labelledby="fc-baby-month-t[^>]*>.*?</svg>`).FindString(body)
	if !babySVGText(svg, "take-home + $135 tax help") {
		t.Error("narrow chart 1 row label truncated; tax help amount not visible on phones")
	}
}

// QA-M8-07 (new, Low): QA-M8-06 is fixed for the defaults, but when both rows
// carry a shortfall overlay (FCF₁ < 0) the narrow after-leave label is still
// cut to "take-home + $135 tax h…".
func TestQAWebBabyKnownDefectNarrowRowLabelTruncatedWithShortfall(t *testing.T) {
	// QA-M8-07, fixed: the right-lane label sits beside the first line.
	body, _ := babyText(t, "/baby?th=2500&bby=0")
	svg := regexp.MustCompile(`(?s)<svg[^>]*aria-labelledby="fc-baby-month-t[^>]*>.*?</svg>`).FindString(body)
	if !babySVGText(svg, "take-home + $135 tax help") {
		t.Error("narrow chart 1 row label truncated with a shortfall overlay")
	}
}

// --- Re-verification pass (PM rulings P-1..P-5, SEC-M3) --------------------

func TestQAWebBabyRulings(t *testing.T) {
	cases := []struct {
		ac, url string
		want    []string
		not     []string
	}{
		{"AC8.9 exact", "/baby", []string{"When should the baby arrive? Waiting from 1 to 3 years cuts the monthly saving from $884.62 to $282.38. Paying off your car loan first adds $150/month of room."}, nil},
		{"AC8.17 no debt sentence", "/baby?lvw=52", []string{"Free cash after leave $392.94", "cuts the monthly saving from $3,188.26 to $1,023.89."}, []string{"/month of room"}},
		{"AC8.20", "/baby?th=2500", []string{"Your essentials and minimums already exceed take-home pay by $295.98 a month. So there's no room yet to save the $814.67 a month this plan needs. Start with the Snapshot."},
			[]string{"That's more than your free cash today"}},
		{"AC8.20 bby=0", "/baby?bby=0", nil, []string{"That's more than your free cash today"}},
		{"AC8.20 bby=0 overspent", "/baby?th=2500&bby=0", []string{"exceed take-home pay by $295.98 a month. Start with the Snapshot."}, []string{"no room yet to save"}},
		// chc=3000: save 612.75 ≤ 1,104.02 → absent; lvw=52 save 1,535.83 > 1,104.02 → present.
		{"AC8.20 chc=3000", "/baby?chc=3000", []string{"$612.75"}, []string{"That's more than your free cash today"}},
		{"save notice present", "/baby?lvw=52", []string{"That's more than your free cash today ($1,104.02)."}, nil},
		{"AC8.21", "/baby?th=2500&bby=0", []string{"Your budget shortfall $3,552", "One-time costs $2,275", "Pay lost during leave $6,923", "Baby costs $10,227",
			"Tax help −$1,625", "Baby-ready fund — $21,352", "Needed now $21,352"}, []string{"Your usual free cash"}},
		{"AC8.21 defaults label", "/baby", []string{"Your usual free cash −$3,762"}, []string{"Your budget shortfall"}},
		{"AC8.22 covered", "/baby?lvp=100&bot=0", []string{"Your budget covers year one without a baby fund.", "No fund needed: your budget covers year one.",
			"Time to save matters less here: your plan is already covered."}, []string{"You've already set aside enough"}},
		{"AC8.22 saved", "/baby?bfs=12000", []string{"You've already set aside enough for year one."}, []string{"Your budget covers year one without"}},
		{"multi-debt sentence", "/baby?d1=cc,2000,20,100&d2=au,2500,7,100&lvw=0", []string{"cuts the monthly saving from $189.59 to $63.20. Debts paid off by then add $200/month of room."}, nil},
	}
	h := qaHandler(t)
	for _, c := range cases {
		_, body := qaGet(t, h, c.url)
		txt := strings.NewReplacer(" .", ".", " ,", ",", " :", ":").Replace(visibleText(body))
		for _, w := range c.want {
			if !strings.Contains(txt, w) {
				t.Errorf("%s %s: missing %q", c.ac, c.url, w)
			}
		}
		for _, n := range c.not {
			if strings.Contains(txt, n) {
				t.Errorf("%s %s: should not show %q", c.ac, c.url, n)
			}
		}
	}
}

// SEC-M3: every module whose link carries baby inputs shows the baby share
// note and a "Remove baby details" link that drops exactly the 11 baby keys
// and keeps everything else; without baby inputs neither appears.
func TestQAWebBabyShareNoteAndRemovalLink(t *testing.T) {
	h := qaHandler(t)
	baby := []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr", "bfs", "dcf", "fs"}
	scen := "bby=30&chc=1100&bco=450&bhp=210&bot=5200&lvw=14&lvp=40&shr=65&bfs=800&dcf=1&fs=j&agi=95000&dep=2&th=4100&x=300&k=5&d1=sl,18000,5.5,210"
	reStrip := regexp.MustCompile(`<a href="([^"]*)" data-strip="([^"]*)">Remove baby details from this link</a>`)
	for _, p := range qaModules {
		_, body := qaGet(t, h, p+"?"+scen)
		if !strings.Contains(body, "This link shows that you&#39;re planning for a baby.") && !strings.Contains(body, "This link shows that you're planning for a baby.") {
			t.Errorf("%s: baby share note missing", p)
		}
		m := reStrip.FindStringSubmatch(body)
		if m == nil {
			t.Errorf("%s: no removal link", p)
			continue
		}
		if m[2] != strings.Join(baby, " ") {
			t.Errorf("%s: data-strip = %q", p, m[2])
		}
		u, _ := url.Parse(html.UnescapeString(m[1]))
		if u.Path != p {
			t.Errorf("%s: removal link goes to %s", p, u.Path)
		}
		v := u.Query()
		for _, k := range baby {
			if v.Has(k) {
				t.Errorf("%s: removal link keeps %s", p, k)
			}
		}
		for k, want := range map[string]string{"agi": "95000", "dep": "2", "th": "4100", "x": "300", "k": "5", "d1b": "18000"} {
			if v.Get(k) != want {
				t.Errorf("%s: removal link lost %s (got %q)", p, k, v.Get(k))
			}
		}
		// Following it leaves no baby note on non-baby pages.
		if p != "/baby" {
			_, after := qaGet(t, h, m[1])
			if strings.Contains(html.UnescapeString(after), "planning for a baby.") || reStrip.MatchString(after) {
				t.Errorf("%s: after removing baby details the note/link remains", p)
			}
		}
	}
	// Any single baby key triggers it, including fs and dcf=0; agi alone does not.
	for _, q := range []string{"fs=s", "dcf=0", "shr=50", "bfs=0", "lvp=0"} {
		_, body := qaGet(t, h, "/debts?"+q)
		if !reStrip.MatchString(body) {
			t.Errorf("/debts?%s: no removal link", q)
		}
	}
	for _, q := range []string{"", "agi=5000", "dep=3", "x=100"} {
		_, body := qaGet(t, h, "/debts?"+q)
		if reStrip.MatchString(body) || strings.Contains(html.UnescapeString(body), "planning for a baby.") {
			t.Errorf("/debts?%s: baby note/link without baby inputs", q)
		}
	}
}

// babySVGText reports whether a visible <text> or <tspan> in svg reads
// exactly want (titles and desc don't count: they aren't drawn).
func babySVGText(svg, want string) bool {
	for _, m := range regexp.MustCompile(`<(?:text|tspan)\b[^>]*>([^<]*)<`).FindAllStringSubmatch(svg, -1) {
		if html.UnescapeString(m[1]) == want {
			return true
		}
	}
	return false
}
