package web

import (
	"html"

	"github.com/nborkert/seaLevel/internal/finance"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// M8 Planning for a baby, as rendered (PRD §5.8 AC8.1–AC8.19). Today is
// fixedNow (Dec 2026): month 24 is Dec 2028, 27 is Mar 2029, 28 Apr 2029.

func babyBody(t *testing.T, h http.Handler, target string) (string, string) {
	t.Helper()
	rec := get(t, h, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", target, rec.Code)
	}
	body := rec.Body.String()
	return body, babyText(body)
}

var (
	babyReDrop  = regexp.MustCompile(`(?s)<(script|style|title|desc)[^>]*>.*?</(script|style|title|desc)>`)
	babyReTag   = regexp.MustCompile(`<[^>]+>`)
	babyReSpace = regexp.MustCompile(`\s+`)
)

// babyText strips tags and collapses whitespace, roughly what a reader sees.
func babyText(s string) string {
	s = babyReDrop.ReplaceAllString(s, " ")
	return strings.TrimSpace(babyReSpace.ReplaceAllString(html.UnescapeString(babyReTag.ReplaceAllString(s, " ")), " "))
}

const babyDisclaimerStart = "Planning estimate only. This is not medical, tax, legal or financial advice."

func TestBabyPageDefaults(t *testing.T) {
	h, _ := newTestServer(t)
	body, text := babyBody(t, h, "/baby")
	for _, want := range []string{
		// Registration, privacy and disclaimer (AC8.19, §6.4).
		"Planning for a baby", "Planning for a baby", "Baby budget",
		babyDisclaimerStart, "last verified 2026-12-20",
		"Anyone with the link can see them. This link shows that you're planning for a baby.",
		// AC8.5 headline and tiles.
		"Save $423.56 a month for 24 months to build a $10,165 baby-ready fund.",
		"Baby-ready fund $10,165", "Save per month $423.56 until Dec 2028",
		"Free cash after leave $392.94 a month, vs. $1,104.02 today", "Pay lost during leave $10,800",
		// AC8.6–AC8.9 insights.
		"Free cash drops from $1,104 to $393 a month.",
		"Without a fund you'd be $10,165 short by Mar 2029",
		"Unpaid leave is the biggest piece: $10,800.",
		"Waiting from 1 to 3 years cuts the monthly saving from $884.62 to $282.38",
		"Paying off your car loan first adds $150/month of room.",
		// AC8.13 notice (dcf = 0).
		"it could save about $2,224 a year, compared with a $1,050 credit.",
		// Always-on and condition notices.
		"FMLA job protection usually requires 12 months and 1,250 hours",
		"In 2023 only 27% of workers had paid family leave",
		"On the RAP plan, each dependent lowers your payment by $50/month.",
		"Trump Account", "This fund is on top of your emergency fund.",
		// Assumptions panel.
		"How we calculate this", "credits arrive at tax time", "Form W-4",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Data tables carry every line item (AC8.6–AC8.9).
	for _, want := range []string{
		"$4,035.42", "$345.98", "$625.00", "$371.50", "$392.94", // chart 1 after-leave row
		"$10,165.44", "$0.03", "$3,536.49", "−$10,165.41", "$91.67", "$43.75", "$3,000.00", "$144.23", "−$2,882.06", "−$2,126.29", // chart 2
		"$10,615.41", "$884.62", "$242.94", "$9,805.41", "$163.43", "$512.94", "$282.38", // chart 4
	} {
		if !strings.Contains(text, want) {
			t.Errorf("table value %q missing", want)
		}
	}
	for _, id := range []string{"fig-baby-month", "fig-baby-timeline", "fig-baby-fund", "fig-baby-timing"} {
		if !strings.Contains(body, `id="`+id+`"`) {
			t.Errorf("figure %s missing", id)
		}
	}
	// Page title stays generic: no amounts (§6.4).
	title := regexp.MustCompile(`<title>([^<]*)</title>`).FindStringSubmatch(body)
	if title == nil || title[1] != "Planning for a baby · Sea Level" {
		t.Errorf("title = %v", title)
	}
	// AC8.18: RAP link keeps the query and adds dep=1.
	if !strings.Contains(body, `href="/student-loans?dep=1"`) {
		t.Errorf("RAP link with dep=1 missing")
	}
	// Charts are accessible SVG with title and desc.
	if n := strings.Count(body, `role="img"`); n < 8 {
		t.Errorf("want ≥ 8 chart SVGs (4 charts × 2 variants), got %d", n)
	}
	if strings.Contains(body, "fc-overlay") {
		t.Error("no shortfall overlay expected with the defaults")
	}
	// The form: primary fields and the collapsed More group.
	for _, want := range []string{`name="bby"`, `name="chc"`, `name="bco"`, `name="bhp"`, `name="bot"`, `name="lvw"`, `name="lvp"`, `name="shr"`,
		`id="f-more"`, `name="bfs"`, `name="dcf"`, `name="fs" value="s" checked`, `name="agi"`, "Use household AGI if you file jointly."} {
		if !strings.Contains(body, want) {
			t.Errorf("form missing %q", want)
		}
	}
	if strings.Contains(body, `<details class="form-sec form-sec-snap" id="f-more" open`) {
		t.Error("More assumptions should be collapsed by default")
	}
}

func TestBabyPageScenarios(t *testing.T) {
	h, _ := newTestServer(t)
	cases := []struct {
		name, url string
		want, not []string
	}{
		{"AC8.10 solo", "/baby?shr=100", []string{
			"After leave, your budget would run $468.15 short every month.", "covers year one only", "$17,506", "$729.43",
			"turns into a $468 shortfall", "$270.83", "Shortfall $468", "The hatched part"}, nil},
		{"AC8.10 match notice when match is full", "/baby?shr=100&k=4", []string{"you'd give up up to $2,400 a year in employer match"}, nil},
		{"no match notice when match is missed", "/baby?shr=100&k=2", nil, []string{"in employer match"}},
		{"AC8.11 paid leave", "/baby?lvp=100", []string{"$94.80", "Pay lost during leave $0"}, []string{"only 27% of workers"}},
		{"AC8.12 no leave", "/baby?lvw=0", []string{"$625.00", "Baby-ready fund $2,275"}, nil},
		{"AC8.13 FSA", "/baby?dcf=1", []string{"Using your employer's Dependent Care FSA", "about $2,224 a year, compared with a $1,050 credit", "$441.85", `name="dcf" value="1" checked`}, nil},
		{"AC8.14 now", "/baby?bby=0", []string{"You'd need $10,615 set aside now", "Needed now $10,615", "−$2,275.00"}, []string{"Save per month $0.00 until"}},
		{"AC8.15 saved", "/baby?bfs=12000", []string{"You've already set aside enough for year one.", "$0.00", "$12,000 already set aside"}, nil},
		{"AC8.16 no childcare", "/baby?chc=0", nil, []string{"Dependent Care FSA (up to"}},
		{"AC8.17 year of leave", "/baby?lvw=52", []string{"After leave (Jan 2030)", "Pay lost during leave $46,800"}, nil},
		{"AC8.18 no student loan", "/baby?d1=cc,4000,22.83,120", nil, []string{"each dependent lowers"}},
		{"AC8.18 dep + 1", "/baby?dep=3", []string{"dep=4"}, []string{"dep=3&amp;dep"}},
		{"AC8.18 clamp bby", "/baby?bby=200", []string{"We adjusted a few inputs", "capped at 120, so we used 120", "In 10 years (you)"}, nil},
		{"AC8.18 bad fs", "/baby?fs=x", []string{"Unknown tax filing status, so we used single or head of household."}, nil},
		{"joint", "/baby?fs=j&agi=210000", []string{`name="fs" value="j" checked`}, []string{"Unknown tax filing status"}},
		{"overspent (AC1.3)", "/baby?th=2500", []string{"Your essentials and minimums already exceed take-home pay by $295.98 a month. So there's no room yet to save the", "Start with the Snapshot.", "Open your snapshot"}, nil},
		{"low income", "/baby?agi=30000", []string{"limited to its refundable part (up to $1,700)"}, nil},
		{"high income", "/baby?agi=250000", nil, []string{"refundable part"}},
		{"saving above free cash", "/baby?bby=6", []string{"That's more than your free cash today ($1,104.02)."}, nil},
		{"off-set user timing", "/baby?bby=18", []string{"In 1 yr 6 mos (you)", "In 1 year", "In 5 years"}, nil},
		{"zero input", "/baby?th=0&rent=0&ess=0&dx=1&chc=0&bco=0&bhp=0&bot=0&lvw=0", []string{"Your budget covers year one without a baby fund.", "No fund needed"}, []string{"NaN", "Inf"}},
		{"share 0", "/baby?shr=0", []string{"Pay lost during leave $10,800"}, nil},
		{"huge values", "/baby?th=100000&chc=10000&bco=5000&bhp=3000&bot=100000&bfs=1000000&agi=1000000&lvw=52&bby=120", []string{"You've already set aside enough"}, []string{"NaN", "Inf"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, text := babyBody(t, h, tc.url)
			for _, w := range tc.want {
				if !strings.Contains(text, w) && !strings.Contains(body, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(text, w) || strings.Contains(body, w) {
					t.Errorf("unexpected %q", w)
				}
			}

			if !strings.Contains(text, babyDisclaimerStart) {
				t.Error("M8 disclaimer missing")
			}
			if !strings.Contains(text, "This link shows that you're planning for a baby.") {
				t.Error("M8 share warning missing")
			}
		})
	}
}

// Hostile values are clamped or reset with a message, echoed only escaped.
func TestBabyHostileValues(t *testing.T) {
	h, _ := newTestServer(t)
	body, text := babyBody(t, h, "/baby?bby=-5&chc=abc&lvp=1e9&shr=NaN&bot=%3Cscript%3E&fs=%3Cb%3E")
	for _, w := range []string{"We adjusted a few inputs", "can't be below 0", "Unknown tax filing status", babyDisclaimerStart} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q", w)
		}
	}
	for _, bad := range []string{"<script>", "<b>"} {
		if strings.Contains(body, bad) {
			t.Errorf("raw %q in HTML", bad)
		}
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Error("expected the unreadable value to be echoed escaped")
	}
}

// AC8.19: the disclaimer is part of the results fragment that app.js swaps
// in, so it is present on every render path.
func TestBabyFragments(t *testing.T) {
	h, _ := newTestServer(t)
	for _, frag := range []string{"1", "all"} {
		rec := get(t, h, "/baby?shr=100", "X-Fragment", frag)
		body := rec.Body.String()
		if rec.Code != 200 || strings.Contains(body, "<html") {
			t.Fatalf("fragment %s: code %d", frag, rec.Code)
		}
		for _, want := range []string{babyDisclaimerStart, "$468.15 short every month"} {
			if !strings.Contains(body, want) {
				t.Errorf("fragment %s missing %q", frag, want)
			}
		}
	}
}

// AC8.18: copying the URL reproduces every input; M8 state survives links
// and JS-free submits on other pages.
func TestBabyStateRoundTrip(t *testing.T) {
	q := "bby=36&chc=900&bco=400&bhp=200&bot=5000&lvw=16&lvp=60&shr=100&bfs=2500&dcf=1&fs=j&agi=90000&dep=1"
	in, adj := ParseQuery(q)
	if adj {
		t.Fatalf("unexpected adjustments: %v", in.Adjustments)
	}
	if in.BabyMonths != 36 || in.Childcare != 900 || in.BabyOther != 400 || in.BabyInsurance != 200 || in.BabyOneTime != 5000 ||
		in.LeaveWeeks != 16 || in.LeavePay != 60 || in.CostShare != 100 || in.BabySaved != 2500 || !in.DCFSA || !in.Joint || in.AGI != 90000 {
		t.Fatalf("parsed %+v", in)
	}
	back, _ := ParseQuery(in.Query())
	if back.Query() != in.Query() {
		t.Errorf("query not stable:\n%s\n%s", in.Query(), back.Query())
	}
	want, _ := url.ParseQuery(q)
	got, _ := url.ParseQuery(in.Query())
	for k := range want {
		if got.Get(k) != want.Get(k) {
			t.Errorf("%s = %q, want %q", k, got.Get(k), want.Get(k))
		}
	}

	h, _ := newTestServer(t)
	a, _ := babyBody(t, h, "/baby?"+q)
	b, _ := babyBody(t, h, "/baby?"+in.Query())
	if a != b {
		t.Error("the same scenario rendered differently from its canonical link")
	}
	// Another module carries the M8 values as hidden inputs and in links.
	other, _ := babyBody(t, h, "/debts?"+q)
	for _, want := range []string{`name="bby" value="36"`, `name="dcf" value="1"`, `name="fs" value="j"`, `name="shr" value="100"`, "/baby?"} {
		if !strings.Contains(other, want) {
			t.Errorf("/debts missing %q", want)
		}
	}
}

// Existing modules are unaffected: no M8 disclaimer or baby share text, and
// the nav now lists eight calculators.
func TestBabyDoesNotLeakIntoOtherModules(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range []string{"/", "/debts", "/match", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans"} {
		body, text := babyBody(t, h, p)
		if strings.Contains(text, babyDisclaimerStart) || strings.Contains(text, "planning for a baby") {
			t.Errorf("%s shows M8 text", p)
		}
		if !strings.Contains(body, `href="/baby"`) || strings.Count(body, "data-keep-query") < 9 {
			t.Errorf("%s: nav does not list eight calculators", p)
		}
	}
	// M7 keeps its own AGI help (the household sentence is M8 only).
	body, _ := babyBody(t, h, "/student-loans")
	if strings.Contains(body, "Use household AGI") {
		t.Error("M8 AGI help leaked into M7")
	}
	// The Loan plans page now links on to the baby page.
	if !strings.Contains(body, "Next: Baby budget") {
		t.Error("M7 next link should point to Baby budget")
	}
}

// §6.4: the query string (which reveals family plans) is never logged.
func TestBabyLogsPathOnly(t *testing.T) {
	h, logs := newTestServer(t)
	get(t, h, "/baby?bby=6&shr=100&chc=1500")
	l := logs.String()
	if !strings.Contains(l, `"path":"/baby"`) {
		t.Errorf("path not logged: %s", l)
	}
	for _, bad := range []string{"bby", "shr=", "chc", "1500"} {
		if strings.Contains(l, bad) {
			t.Errorf("log contains %q: %s", bad, l)
		}
	}
}

func TestBabyAboutPageConstants(t *testing.T) {
	h, _ := newTestServer(t)
	_, text := babyBody(t, h, "/about")
	for _, want := range []string{"Child Tax Credit (2026)", "$2,200 per child", "$1,700 refundable", "Child and dependent care credit (2026)",
		"$3,000", "Dependent Care FSA limit (2026)", "$7,500", "7.65% FICA", "Default childcare", "$1,250", "Default added health insurance", "$243",
		"Default one-time costs", "$4,550", "2026-12-20"} {
		if !strings.Contains(text, want) {
			t.Errorf("About page missing %q", want)
		}
	}
}

func TestWithParam(t *testing.T) {
	tests := []struct{ q, k, v, want string }{
		{"", "dep", "1", "dep=1"},
		{"a=1&dep=2&b=3", "dep", "3", "a=1&b=3&dep=3"},
		{"deposit=5&dep", "dep", "1", "deposit=5&dep=1"},
		{"x=1", "dep", "10", "x=1&dep=10"},
	}
	for _, tc := range tests {
		if got := withParam(tc.q, tc.k, tc.v); got != tc.want {
			t.Errorf("withParam(%q) = %q, want %q", tc.q, got, tc.want)
		}
	}
}

func TestTimingLabel(t *testing.T) {
	tests := []struct {
		n    int
		you  bool
		want string
	}{
		{0, true, "Now (you)"}, {12, false, "In 1 year"}, {24, true, "In 2 years (you)"}, {60, false, "In 5 years"},
		{18, true, "In 1 yr 6 mos (you)"}, {5, false, "In 5 months"}, {120, false, "In 10 years"},
	}
	for _, tc := range tests {
		if got := timingLabel(tc.n, tc.you); got != tc.want {
			t.Errorf("timingLabel(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

// babyFix removes the spaces babyText leaves where tags met punctuation.
func babyFix(s string) string {
	return strings.NewReplacer(" .", ".", " ,", ",", " :", ":").Replace(s)
}

// The fix pass: PM rulings P-2..P-5 (AC8.9, AC8.17, AC8.20–AC8.23) and the
// QA findings QA-M8-01..06, as rendered.
func TestBabyRulingsAndFixes(t *testing.T) {
	h, _ := newTestServer(t)
	const multiDebt = "&d1t=au&d1b=3000&d1r=7&d1m=150&d2t=cc&d2b=2000&d2r=0&d2m=100&d3t=sl&d3b=20000&d3r=6.39&d3m=225.98"
	const noBabyCosts = "&chc=0&bco=0&bhp=0&lvw=0"
	tests := []struct {
		name      string
		url       string
		want, not []string
	}{
		{"AC8.9 one debt", "/baby", []string{
			"Waiting from 1 to 3 years cuts the monthly saving from $884.62 to $282.38. Paying off your car loan first adds $150/month of room."}, nil},
		{"AC8.9 many debts", "/baby?" + multiDebt[1:], []string{
			"Waiting from 1 to 3 years cuts the monthly saving from $879.62 to $272.38. Debts paid off by then add $250/month of room."},
			[]string{"Paying off your"}},
		// Covered drops only the first sentence; the debt sentence still applies.
		{"AC8.9 covered", "/baby?bfs=20000", []string{"Time to save matters less here: your plan is already covered. Paying off your car loan first adds $150/month of room."},
			[]string{"Waiting from 1 to 3 years"}},
		{"AC8.17 long leave: no debt sentence", "/baby?lvw=52", []string{
			"$392.94", "Waiting from 1 to 3 years cuts the monthly saving from $3,188.26 to $1,023.89."},
			[]string{"Paying off your car loan", "Debts paid off by then"}},
		{"AC8.20 overspent, saving period", "/baby?th=2500", []string{
			"Your essentials and minimums already exceed take-home pay by $295.98 a month. So there's no room yet to save the $814.67 a month this plan needs. Start with the Snapshot."},
			[]string{"That's more than your free cash today"}},
		{"AC8.20 overspent, arriving now", "/baby?th=2500&bby=0", []string{
			"Your essentials and minimums already exceed take-home pay by $295.98 a month. Start with the Snapshot."},
			[]string{"no room yet to save", "That's more than your free cash today"}},
		{"AC8.20 notice above FCF", "/baby?lvw=52", []string{"That's more than your free cash today ($1,104.02). A later date, lower costs or paid leave would close the gap."}, nil},
		{"AC8.20 notice hidden at N=0", "/baby?chc=3000&bby=0", nil, []string{"That's more than your free cash today"}},
		{"AC8.21 shortfall step", "/baby?th=2500&bby=0", []string{"One-time costs", "Pay lost during leave", "Your budget shortfall $3,552", "Baby-ready fund $21,352"},
			[]string{"Your usual free cash"}},
		{"AC8.22 target 0", "/baby?lvp=100&bot=0", []string{"Your budget covers year one without a baby fund.", "No fund needed: your budget covers year one."},
			[]string{"You've already set aside enough"}},
		{"AC8.22 already saved", "/baby?bfs=12000", []string{"You've already set aside enough for year one."},
			[]string{"Your budget covers year one without a baby fund."}},
		{"AC8.23 now row", "/baby?bby=0", []string{"Now (you): $10,615 needed now", "— ($10,615 needed now)",
			"Waiting from 1 to 3 years cuts the monthly saving from $884.62 to $282.38."}, []string{"none ($"}},
		{"QA-M8-01 agi on baby", "/baby?agi=abc", []string{`We couldn't read "abc" for approximate AGI, so we used your salary, $60,000.`}, []string{"so we used $0"}},
		{"QA-M8-01 agi on loans", "/student-loans?agi=abc&sal=48000", []string{"so we used your salary, $48,000."}, []string{"so we used $0"}},
		{"QA-M8-03 tax help only", "/baby?dx=1" + noBabyCosts, []string{"Free cash goes from $1,600 to $1,692 a month, thanks to $92 of tax help."},
			[]string{"debts paid off"}},
		{"QA-M8-03 debts only", "/baby?bby=36&agi=300000" + noBabyCosts, []string{"Free cash goes from $1,104 to $1,254 a month, as debts paid off by then free up $150."},
			[]string{"tax help adds"}},
		{"QA-M8-03 both", "/baby?bby=36" + noBabyCosts, []string{"as debts paid off by then free up $150 and tax help adds $92."}, nil},
		{"QA-M8-05 one more", "/baby?dep=3", []string{"See your loan estimate with one more dependent"}, nil},
		{"QA-M8-05 at max", "/baby?dep=10", []string{"See your loan estimate with your 10 dependents"}, []string{"one more dependent"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, text := babyBody(t, h, tc.url)
			text = babyFix(text)
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(text, n) {
					t.Errorf("should not show %q", n)
				}
			}
		})
	}
}

// AC8.20: with chc=3000 the notice follows save > FCF₁ exactly.
func TestBabySaveNoticeThreshold(t *testing.T) {
	h, _ := newTestServer(t)
	q, _ := url.ParseQuery("chc=3000")
	in, _ := ParseInputs(q)
	r := finance.PlanBaby(babyInput(in))
	_, text := babyBody(t, h, "/baby?chc=3000")
	shown := strings.Contains(text, "That's more than your free cash today")
	if want := r.Plan.SavePerMonth > 1_104_02; shown != want || r.FreeCashToday != 1_104_02 {
		t.Errorf("save %d vs FCF %d: notice shown=%v, want %v", r.Plan.SavePerMonth, r.FreeCashToday, shown, want)
	}
}

// AC8.21: k* = 0 draws only the one-time step and the total.
func TestBabyWaterfallKStarZero(t *testing.T) {
	h, _ := newTestServer(t)
	body, _ := babyBody(t, h, "/baby?chc=0&bco=0&bhp=0&lvw=0")
	fund := regexp.MustCompile(`(?s)<section class="card figure" id="fig-baby-fund".*?</section>`).FindString(body)
	if fund == "" {
		t.Fatal("no chart 3")
	}
	for _, w := range []string{">One-time costs<", ">Baby-ready fund<", "only needs to cover the one-time costs"} {
		if !strings.Contains(fund, w) {
			t.Errorf("chart 3 missing %q", w)
		}
	}
	for _, n := range []string{"Pay lost during leave", "Your usual free cash", "Your budget shortfall", ">Tax help<"} {
		if strings.Contains(fund, n) {
			t.Errorf("chart 3 at k*=0 shows %q", n)
		}
	}
}

// QA-M8-05: the RAP links point where they say.
func TestBabyRAPLinkTargets(t *testing.T) {
	h, _ := newTestServer(t)
	for _, tc := range []struct{ url, dep string }{{"/baby?dep=3", "4"}, {"/baby?dep=10", "10"}, {"/baby", "1"}} {
		body, _ := babyBody(t, h, tc.url)
		m := regexp.MustCompile(`href="(/student-loans\?[^"]*)"[^>]*>See your loan estimate`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: no RAP link", tc.url)
		}
		u, _ := url.Parse(html.UnescapeString(m[1]))
		if got := u.Query().Get("dep"); got != tc.dep {
			t.Errorf("%s: link dep=%q, want %q", tc.url, got, tc.dep)
		}
	}
}

// QA-M8-02 / AC8.23 in the chart itself; QA-M8-06 and the tooltip fixes.
func TestBabyChartMarkup(t *testing.T) {
	h, _ := newTestServer(t)
	body, _ := babyBody(t, h, "/baby?bby=0")
	timing := regexp.MustCompile(`(?s)<svg[^>]*aria-labelledby="fc-baby-timing-t[^>]*>.*?</svg>`).FindString(body)
	if timing == "" || strings.Contains(timing, "Now (you): $10,615 needed now · Save per month") {
		t.Error("the Now row still draws a save bar")
	}
	if !strings.Contains(timing, "Now (you): $10,615 needed now · Free cash after leave") {
		t.Error("the Now row lost its free-cash bar")
	}

	body, _ = babyBody(t, h, "/baby")
	svgs := regexp.MustCompile(`(?s)<svg[^>]*aria-labelledby="fc-baby-(month|fund)-(w-)?t[^>]*>.*?</svg>`).FindAllString(body, -1)
	if len(svgs) != 4 {
		t.Fatalf("got %d month/fund svgs, want 4 (narrow+wide each)", len(svgs))
	}
	for _, svg := range svgs {
		if strings.Contains(svg, "baby-month") && !strings.Contains(svg, ">take-home + $135 tax help<") && !strings.Contains(svg, "take-home + $135 tax help<") {
			t.Errorf("chart 1 variant cuts the tax-help label")
		}
		if strings.Contains(svg, "baby-fund") {
			for _, l := range []string{"One-time costs", "Pay lost during leave", "Baby costs", "Your usual free cash", "Tax help", "Baby-ready fund"} {
				if !strings.Contains(svg, ">"+l+"<") {
					t.Errorf("waterfall variant cuts %q", l)
				}
			}
		}
		if strings.Contains(svg, "…") {
			t.Errorf("a label is truncated: %s", regexp.MustCompile(`>[^<]*…[^<]*<`).FindString(svg))
		}
	}
	// Tooltips: the full after-leave label, and no duplicated overlay amount.
	if !strings.Contains(body, "<title>After leave (Apr 2029): take-home + $135 tax help · Rent + utilities: $1,400</title>") {
		t.Error("chart 1 tooltip cuts the after-leave label")
	}
	body, _ = babyBody(t, h, "/baby?th=2500")
	if !strings.Contains(body, "<title>Today · Shortfall $296</title>") || strings.Contains(body, "Shortfall $296: $296") {
		t.Error("overlay tooltip still repeats the amount")
	}
}

// SEC-M3: the baby keys ride in every page's links, so every page with them
// warns and offers a link without them.
func TestBabyShareNoteEverywhere(t *testing.T) {
	h, _ := newTestServer(t)
	const scen = "th=4100&rent=1300&bby=36&chc=900&bfs=500&dcf=1&fs=j&agi=95000&dep=2"
	for _, p := range []string{"/", "/debts", "/match", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans", "/baby"} {
		body, text := babyBody(t, h, p+"?"+scen)
		if !strings.Contains(text, "This link shows that you're planning for a baby.") || !strings.Contains(text, "Remove baby details from this link") {
			t.Errorf("%s: share note or removal link missing", p)
			continue
		}
		m := regexp.MustCompile(`<p class="share-clean"><a href="([^"]*)" data-strip="([^"]*)">`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: removal link not visible", p)
		}
		u, _ := url.Parse(html.UnescapeString(m[1]))
		if u.Path != p {
			t.Errorf("%s: removal link goes to %q", p, u.Path)
		}
		got := u.Query()
		for _, k := range babyKeys {
			if got.Has(k) {
				t.Errorf("%s: removal link keeps %s", p, k)
			}
		}
		for k, v := range map[string]string{"th": "4100", "rent": "1300", "agi": "95000", "dep": "2"} {
			if got.Get(k) != v {
				t.Errorf("%s: removal link has %s=%q, want %q", p, k, got.Get(k), v)
			}
		}
		if m[2] != strings.Join(babyKeys, " ") {
			t.Errorf("%s: data-strip = %q", p, m[2])
		}
	}
	// Without baby inputs: no note on other pages; on /baby the note shows
	// (the page itself is about a baby) but the removal link is hidden.
	_, text := babyBody(t, h, "/debts?th=4100")
	if strings.Contains(text, "planning for a baby") || strings.Contains(text, "Remove baby details") {
		t.Error("/debts without baby inputs shows the baby note")
	}
	body, text := babyBody(t, h, "/baby?th=4100")
	if !strings.Contains(text, "This link shows that you're planning for a baby.") || !strings.Contains(body, `<p class="share-clean" hidden>`) {
		t.Error("/baby without baby inputs: want the note and a hidden removal link")
	}
}

func TestHasBabyPlan(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want bool
	}{
		{"", false}, {"th=4100&dep=3&agi=90000", false}, {"bby=36", true}, {"lvp=0", true},
		{"dcf=0", true}, {"fs=s", true}, {"bfs=1", true}, {"bby=abc", false},
	} {
		q, _ := url.ParseQuery(tc.q)
		in, _ := ParseInputs(q)
		if got := in.HasBabyPlan(); got != tc.want {
			t.Errorf("%q: HasBabyPlan = %v, want %v", tc.q, got, tc.want)
		}
		for _, k := range babyKeys {
			if strings.Contains("&"+in.QueryWithoutBaby(), "&"+k+"=") {
				t.Errorf("%q: QueryWithoutBaby keeps %s", tc.q, k)
			}
		}
	}
	q, _ := url.ParseQuery("th=4100&bby=36&fs=j&d1t=cc&d1b=500&d1r=20&d1m=25")
	in, _ := ParseInputs(q)
	if got, want := in.QueryWithoutBaby(), "th=4100&d1t=cc&d1b=500&d1r=20&d1m=25"; got != want {
		t.Errorf("QueryWithoutBaby = %q, want %q", got, want)
	}
}
