package web

import (
	"encoding/json"
	"html"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nborkert/seaLevel/internal/finance"
)

var reScene = regexp.MustCompile(`data-scene="([^"]*)"`)

func pageScene(t *testing.T, target string) (*Scene, *Inputs) {
	t.Helper()
	h, _ := newTestServer(t)
	m := reScene.FindStringSubmatch(get(t, h, target).Body.String())
	if m == nil {
		t.Fatalf("%s: no scene in the page", target)
	}
	var sc Scene
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &sc); err != nil {
		t.Fatalf("%s: %v", target, err)
	}
	_, q, _ := strings.Cut(target, "?")
	in, _ := ParseQuery(q)
	return &sc, in
}

func series(t *testing.T, sc *Scene, name string) []float64 {
	t.Helper()
	for _, s := range sc.Series {
		if s.Name == name {
			return s.V
		}
	}
	t.Fatalf("no series %q", name)
	return nil
}

// same checks a drawn series against the engine's month-by-month series.
func same(t *testing.T, sc *Scene, name string, want []finance.Cents) {
	t.Helper()
	got := series(t, sc, name)
	for i, m := range sc.At {
		if w := want[min(m, len(want)-1)].Dollars(); math.Abs(got[i]-w) > 0.001 {
			t.Fatalf("%s, month %d: scene %.2f, engine %.2f", name, m, got[i], w)
		}
	}
}

func TestScenesMatchTheEngine(t *testing.T) {
	const q = "?th=5200&rent=1500&x=325.5&px=410&hz=300&k=3&mc=6&yrs=33&mi=275&dly=7&sv=180&em=5&apy=3.5&agi=72000&dep=1&bby=17&chc=900&inv=2500"

	sc, in := pageScene(t, "/"+q)
	snap := finance.Snapshot(snapshotInput(in))
	last := sc.Steps[len(sc.Steps)-1]
	if !last.Sea || last.Left != snap.FreeCashFlow.Dollars() {
		t.Errorf("the falls end at %.2f, engine free cash is %v", last.Left, snap.FreeCashFlow)
	}
	left := snap.Input.TakeHome.Dollars()
	for _, s := range sc.Steps {
		left -= s.Amount
		if math.Abs(left-s.Left) > 0.001 {
			t.Errorf("ledge %q: left %.2f, want %.2f", s.Label, s.Left, left)
		}
	}

	sc, in = pageScene(t, "/debts"+q)
	pay := finance.PlanPayoff(payoffInput(in))
	for i, d := range pay.Input.Debts {
		same(t, sc, d.Label, pay.Plan.Balances[i])
		if !slices.Contains(sc.At, pay.Plan.Debts[i].PayoffMonth) {
			t.Errorf("%s payoff month not sampled", d.Label)
		}
	}
	same(t, sc, "You owe", pay.Plan.TotalBalance)
	same(t, sc, "Minimums only", pay.Baseline.TotalBalance)
	if sc.Focus != pay.Plan.DebtFreeMonth {
		t.Errorf("the boat stops at month %d, debt-free is %d", sc.Focus, pay.Plan.DebtFreeMonth)
	}

	sc, in = pageScene(t, "/match"+q)
	match := finance.MatchCheck(matchInput(in))
	same(t, sc, "Match you leave behind", match.MissedGrowth.Balance)
	none := matchInput(in)
	none.ContributionPct = 0
	got, miss := series(t, sc, "Match you get, invested"), series(t, sc, "Match you leave behind")
	full := finance.MatchCheck(none).FutureValueMissed.Dollars()
	if n := len(got) - 1; math.Abs(got[n]+miss[n]-full) > 0.011 {
		t.Errorf("island + mirage = %.2f, full match grows to %.2f", got[n]+miss[n], full)
	}

	sc, in = pageScene(t, "/pay-or-invest"+q)
	pi := finance.DefaultPayVsInvestInput()
	pi.Extra, pi.Months, pi.ReturnPct = cents(in.Extra4), int(in.HorizonMonth), in.Return
	pvi := finance.PayVsInvest(pi)
	same(t, sc, "Prepay the debt", pvi.Prepay.NetWorth)
	same(t, sc, "Invest the extra", pvi.Invest.NetWorth)

	sc, in = pageScene(t, "/cost-of-waiting"+q)
	wait := finance.CostOfWaiting(waitInput(in))
	same(t, sc, "Start now", wait.Now.Balance)
	same(t, sc, "Wait 7 years", wait.Later.Balance)
	same(t, sc, "You put in (start now)", wait.Now.Contributions)

	sc, in = pageScene(t, "/emergency-fund"+q)
	ef := finance.EmergencyFund(emergencyInput(in))
	same(t, sc, "Your savings", ef.Balance)
	if v := series(t, sc, "Target"); v[0] != ef.Target.Dollars() {
		t.Errorf("target line %.2f, want %v", v[0], ef.Target)
	}

	sc, in = pageScene(t, "/baby"+q)
	baby := finance.PlanBaby(babyInput(in))
	same(t, sc, "With no baby fund", baby.Timeline.NoFund)
	same(t, sc, sc.Series[0].Name, baby.Timeline.WithFund)

	sc, _ = pageScene(t, "/student-loans"+q)
	li := finance.LoanPlanInput{Balance: 20_000_00, APR: 6.39, AGI: 72_000_00, Dependents: 1, IncomeGrowthPct: 3}
	loans := finance.CompareLoanPlans(li)
	same(t, sc, "Standard 10-year", loans.Standard.Balance)
	same(t, sc, "RAP", loans.RAP.Balance)
}

// Extreme and hostile inputs still give a finite, well-formed scene.
func TestScenesSurviveEdgeInputs(t *testing.T) {
	label := url.QueryEscape(`"><img src=x onerror=alert(1)>`)
	for _, q := range []string{
		"", "?dx=1", "?th=0&rent=0&ess=0", "?rent=20000&ess=20000", "?mc=0", "?ret=-5&dly=30&age=70", "?age=18&tage=80&ret=15&mi=50000",
		"?d1b=1000000&d1r=40&d1m=0", "?hz=12&px=0", "?bby=0", "?bby=120&lvw=52", "?sv=0&cash=0", "?cash=10000000", "?real=1&inf=10&yrs=50",
		"?d1l=" + label + "&d1b=5000&d1r=9&d1m=100",
	} {
		for _, m := range modules {
			sc, _ := pageScene(t, m.Path+q)
			if len(sc.At) == 0 || len(sc.At) > 260 {
				t.Errorf("%s%s: %d samples", m.Path, q, len(sc.At))
			}
			if !slices.IsSorted(sc.At) {
				t.Errorf("%s%s: months out of order", m.Path, q)
			}
			for _, s := range sc.Series {
				if len(s.V) != len(sc.At) {
					t.Errorf("%s%s: %s has %d values for %d months", m.Path, q, s.Name, len(s.V), len(sc.At))
				}
			}
		}
	}
}
