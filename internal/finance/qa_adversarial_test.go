package finance_test

// QA: adversarial and boundary inputs. Every module must clamp, never panic,
// never emit NaN/Inf, terminate within the 600-month cap, and report what it
// changed.

import (
	"math"
	"testing"
	"time"

	fin "github.com/nborkert/seaLevel/internal/finance"
)

var nastyFloats = []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1e308, 1e308, -0.0, -1, 0, 1e-300, 101, 1e6}
var nastyCents = []C{math.MinInt64, math.MinInt64 + 1, -1, 0, 1, math.MaxInt64, fin.MaxCents, fin.MaxCents + 1}

func noNaNSeries(t *testing.T, name string, s []C) {
	t.Helper()
	for m, v := range s {
		if v > fin.MaxCents || v < -fin.MaxCents {
			t.Fatalf("%s[%d] = %d outside ±MaxCents", name, m, v)
		}
	}
}

func TestQA_Adv_NaNInfEverywhere(t *testing.T) {
	for _, f := range nastyFloats {
		for _, c := range nastyCents {
			s := fin.DefaultSnapshotInput()
			s.Salary, s.TakeHome, s.Rent, s.Cash = c, c, c, c
			s.ContributionPct, s.MatchRatePct, s.MatchCapPct, s.HighInterestAPR = f, f, f, f
			s.Debts = []fin.Debt{{Balance: c, APR: f, MinPayment: c}, {Type: "bogus", Balance: 1_000_00, APR: f, MinPayment: c}}
			sr := fin.Snapshot(s)
			wantFinite(t, "RentShare", sr.RentShare)
			wantFinite(t, "EmergencyMonths", sr.EmergencyMonths)
			wantFinite(t, "WeightedAPR", sr.WeightedAPR)
			for _, l := range sr.Ladder {
				wantFinite(t, "ladder progress", l.Progress)
			}
			for _, p := range sr.Paycheck {
				wantFinite(t, "slice share", p.Share)
				if p.Amount < 0 {
					t.Fatalf("negative paycheck slice %+v", p)
				}
			}

			pr := fin.PlanPayoff(fin.PayoffInput{Debts: s.Debts, Extra: c, Strategy: "weird", LumpSum: c, LumpSumMonth: int(f)})
			noNaNSeries(t, "plan", pr.Plan.TotalBalance)

			m := fin.MatchCheck(fin.MatchInput{Salary: c, ContributionPct: f, MatchRatePct: f, MatchCapPct: f, Years: int(f), ReturnPct: f, SalaryGrowthPct: f})
			noNaNSeries(t, "match", m.MissedGrowth.Balance)
			wantFinite(t, "ContributeTo", m.ContributeTo)

			pv := fin.PayVsInvest(fin.PayVsInvestInput{Debt: fin.Debt{Balance: c, APR: f, MinPayment: c}, Extra: c, Months: int(f), ReturnPct: f})
			noNaNSeries(t, "pvi", pv.Prepay.NetWorth)
			wantFinite(t, "breakeven", pv.BreakEven.RatePct)

			w := fin.CostOfWaiting(fin.WaitInput{Monthly: c, CurrentAge: int(f), TargetAge: int(f), DelayYears: int(f), ReturnPct: f, StartBalance: c})
			noNaNSeries(t, "wait", w.Now.Balance)
			if w.CatchUpMonthly < 0 {
				t.Fatalf("negative catch-up %v", w.CatchUpMonthly)
			}

			e := fin.EmergencyFund(fin.EmergencyInput{Essentials: c, TargetMonths: int(f), Savings: c, MonthlySaving: c, APYPct: f})
			wantFinite(t, "coverage", e.CoverageMonths)

			l := fin.CompareLoanPlans(fin.LoanPlanInput{Balance: c, APR: f, AGI: c, Dependents: int(f), IncomeGrowthPct: f})
			noNaNSeries(t, "rap", l.RAP.Balance)

			_ = fin.FutureValue(c, c, f, int(f))
			_ = fin.Deflate(c, f, int(f))
			_ = fin.StandardPayment(c, f, int(f))
			_ = fin.MonthlyInterest(c, f)
			wantFinite(t, "MonthlyRate", fin.MonthlyRate(f))
			_ = fin.AnnuityFactor(fin.MonthlyRate(f), 600) // may legitimately overflow to +Inf for absurd rates (see report)
			_, _ = fin.ClampInflation(f)
			_, _ = fin.RAP2026.Payment(c, int(f))
		}
	}
}

func TestQA_Adv_ClampReportsAndIsIdempotent(t *testing.T) {
	s := fin.SnapshotInput{Salary: -5, TakeHome: fin.MaxTakeHome + 1, ContributionPct: math.NaN(), MatchCapPct: 99,
		Debts: make([]fin.Debt, 9)}
	adj := s.Clamp()
	if len(adj) < 4 {
		t.Errorf("expected ≥4 adjustments, got %v", adj)
	}
	if len(s.Debts) != fin.MaxDebts {
		t.Errorf("debts not truncated to 8: %d", len(s.Debts))
	}
	if again := s.Clamp(); len(again) != 0 {
		t.Errorf("second Clamp not idempotent: %v", again)
	}
	w := fin.WaitInput{CurrentAge: 65, TargetAge: 60, DelayYears: 40, ReturnPct: math.Inf(1)}
	if len(w.Clamp()) == 0 || len(w.Clamp()) != 0 {
		t.Errorf("WaitInput clamp not reporting/idempotent")
	}
	p := fin.PayVsInvestInput{Months: 0, ReturnPct: math.NaN(), Extra: -1}
	p.Clamp()
	if p.Months != 12 || p.ReturnPct != 7 || p.Extra != 0 {
		t.Errorf("PayVsInvest clamp: %+v", p)
	}
}

func TestQA_Adv_CallerInputNotMutated(t *testing.T) {
	ds := []fin.Debt{{Type: fin.DebtCard, Label: "  x\x00 ", Balance: 100_00, APR: 99, MinPayment: 500_00}}
	orig := ds[0]
	fin.PlanPayoff(fin.PayoffInput{Debts: ds, Extra: 10})
	s := fin.DefaultSnapshotInput()
	s.Debts = ds
	fin.Snapshot(s)
	fin.SimulateBaseline(ds)
	fin.SimulatePlan(ds, 0, fin.Avalanche, 0, 1)
	if ds[0] != orig {
		t.Errorf("caller debt mutated: %+v → %+v", orig, ds[0])
	}
}

func TestQA_Adv_EightMaxDebtsPerformanceAndCap(t *testing.T) {
	ds := make([]fin.Debt, 9)
	for i := range ds {
		ds[i] = fin.Debt{Type: fin.DebtCard, Balance: fin.MaxDebtBalance, APR: 40, MinPayment: 1_00}
	}
	start := time.Now()
	var r fin.PayoffResult
	best := time.Hour
	for i := 0; i < 5; i++ {
		start = time.Now()
		r = fin.PlanPayoff(fin.PayoffInput{Debts: ds, Extra: 0})
		best = min(best, time.Since(start))
	}
	if !qaRace && best > 20*time.Millisecond {
		t.Errorf("600-month 8-debt PlanPayoff took %v (> 20 ms, PRD §6.1)", best)
	}
	t.Logf("8 debts × 600 months, 3 schedules: %v", best)
	if len(r.Input.Debts) != 8 || len(r.Plan.Debts) != 8 {
		t.Errorf("not truncated to 8 debts")
	}
	if r.Plan.DebtFree || r.Baseline.DebtFree || r.Plan.Months != 600 || r.Baseline.Months != 600 {
		t.Errorf("payment < interest should run to the 600-month cap unpaid: %v %d", r.Plan.DebtFree, r.Plan.Months)
	}
	if r.Comparable || r.MonthsSooner != 0 {
		t.Errorf("Comparable must be false when neither pays off")
	}
	for i := range r.NeverPaysOff {
		if !r.NeverPaysOff[i] {
			t.Errorf("debt %d not flagged never-pays-off", i)
		}
	}
	noNaNSeries(t, "total", r.Plan.TotalBalance)
	// Balance grows monotonically when payment < interest.
	for m := 1; m < len(r.Baseline.TotalBalance); m++ {
		if r.Baseline.TotalBalance[m] < r.Baseline.TotalBalance[m-1] {
			t.Fatalf("balance fell at %d with payment < interest", m)
		}
	}
}

// $1M at 40% compounded monthly for 600 months grows by (1+0.4/12)^600 ≈ 3.6e8,
// i.e. ≈ $3.6e14 per debt; 8 such debts total ≈ $2.9e15 = 2.9e17 cents, which
// exceeds MaxCents (1e17 cents). The package doc claims MaxCents is "far above
// anything clamped PRD inputs can reach". Totals then saturate and stop
// matching the per-debt sums.
func TestQA_Adv_MaxCentsSaturationOnClampedInputs(t *testing.T) {
	ds := make([]fin.Debt, 8)
	for i := range ds {
		ds[i] = fin.Debt{Type: fin.DebtCard, Balance: fin.MaxDebtBalance, APR: 40, MinPayment: 0}
	}
	b := fin.SimulateBaseline(ds)
	var sum, sumInt C
	overflow := false
	for k := range ds {
		v := b.Balances[k][600]
		if sum > fin.MaxCents-v {
			overflow = true
		}
		sum += v
		sumInt += b.Debts[k].InterestPaid
	}
	if overflow || b.TotalBalance[600] != sum || b.TotalInterest != sumInt {
		t.Errorf("DEFECT-5 regression: 8 × $1M @ 40%%, $0 minimum: TotalBalance[600]=%d, Σ per-debt balances=%d (overflowed MaxCents=%v); TotalInterest=%d vs Σ per-debt=%d",
			b.TotalBalance[600], sum, overflow, b.TotalInterest, sumInt)
	}
}

func TestQA_Adv_ZeroAPR(t *testing.T) {
	r := fin.PlanPayoff(fin.PayoffInput{Debts: single(1_000_00, 0, 100_00), Extra: 0})
	wantEq(t, "0% payoff", r.Baseline.DebtFreeMonth, 10)
	wantEq(t, "0% interest", r.Baseline.TotalInterest, C(0))
	wantEq(t, "0% std payment", fin.StandardPayment(36_000_00, 0, 120), C(300_00))
	l := fin.CompareLoanPlans(fin.LoanPlanInput{Balance: 5_000_00, APR: 0, AGI: 60_000_00})
	wantEq(t, "0% std payoff month", l.Standard.PayoffMonth, 120) // 41.67 × 119 + 41.27
	wantEq(t, "0% std total", l.Standard.TotalPaid, C(5_000_00))
}

func TestQA_Adv_ZeroReturn(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	in.ReturnPct = 0
	r := fin.PayVsInvest(in)
	// at 0%, investments == contributions exactly
	wantEq(t, "A investments", r.Prepay.Investments[120], r.Prepay.Invested)
	wantEq(t, "B investments", r.Invest.Investments[120], r.Invest.Invested)
	// prepaying pays less interest, so at 0% it must lead
	wantEq(t, "Leader", r.Leader, fin.LeaderPrepay)
	w := fin.CostOfWaiting(fin.WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: 65, DelayYears: 5, ReturnPct: 0})
	wantEq(t, "0% FVNow", w.FVNow, C(144_000_00))
	wantEq(t, "0% cost = contribution gap", w.CostOfWaiting, C(18_000_00))
	wantEq(t, "0% catch-up = 144000/420", w.CatchUpMonthly, C(342_86))
}

func TestQA_Adv_DelayAtOrBeyondHorizon(t *testing.T) {
	w := fin.CostOfWaiting(fin.WaitInput{Monthly: 300_00, CurrentAge: 60, TargetAge: 65, DelayYears: 10, ReturnPct: 7})
	wantEq(t, "delay clamped to span", w.Input.DelayYears, 5)
	wantEq(t, "FVLater", w.FVLater, C(0))
	wantEq(t, "Cost == FVNow", w.CostOfWaiting, w.FVNow)
	wantEq(t, "catch-up impossible", w.CatchUpPossible, false)
	for _, p := range w.DelayCurve {
		if p.DelayYears*12 > w.Months {
			t.Errorf("delay curve includes %d years beyond 5-year horizon", p.DelayYears)
		}
	}
	// with start balance, delay == horizon: FVLater is the grown start balance
	w = fin.CostOfWaiting(fin.WaitInput{Monthly: 300_00, CurrentAge: 60, TargetAge: 65, DelayYears: 5, ReturnPct: 7, StartBalance: 10_000_00})
	wantNear(t, "FVLater = start grown", w.FVLater, dollars(refFV(10_000, 0, 7, 60)), 1)
}

func TestQA_Adv_TargetAgeNotAfterCurrent(t *testing.T) {
	for _, tgt := range []int{25, 20, 0, -5} {
		w := fin.CostOfWaiting(fin.WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: tgt, DelayYears: 5, ReturnPct: 7})
		if w.Input.TargetAge <= w.Input.CurrentAge || w.Months <= 0 {
			t.Errorf("target %d: clamped to %d (months %d)", tgt, w.Input.TargetAge, w.Months)
		}
		if len(w.Adjustments) == 0 {
			t.Errorf("target %d: no adjustment reported", tgt)
		}
	}
	w := fin.CostOfWaiting(fin.WaitInput{Monthly: 300_00, CurrentAge: 18, TargetAge: 80, ReturnPct: 7})
	if w.Months > 600 {
		t.Errorf("horizon %d > 600 months", w.Months)
	}
}

// Monthly = $0 with a start balance: there is nothing to catch up with
// contributions, so the catch-up amount must be $0.
func TestQA_Adv_CatchUpZeroMonthly(t *testing.T) {
	bad := 0
	var example fin.WaitInput
	var got C
	for start := C(1_00); start <= 1_000_000_00; start = start*3 + 7 {
		for _, r := range []float64{-5, -1, 0, 3, 7, 12} {
			in := fin.WaitInput{Monthly: 0, CurrentAge: 25, TargetAge: 65, DelayYears: 5, ReturnPct: r, StartBalance: start}
			w := fin.CostOfWaiting(in)
			wantEq(t, "cost with $0 monthly", w.CostOfWaiting, C(0))
			if w.CatchUpMonthly != 0 {
				bad++
				example, got = in, w.CatchUpMonthly
			}
		}
	}
	if bad > 0 {
		t.Errorf("DEFECT-2 regression: %d cases report a non-zero catch-up with $0/month and nothing to catch up, e.g. %+v → %v", bad, example, got)
	}
}

func TestQA_Adv_EmergencyEdges(t *testing.T) {
	e := fin.EmergencyFund(fin.EmergencyInput{Essentials: 0, TargetMonths: 3, Savings: 0, MonthlySaving: 0})
	wantEq(t, "zero essentials → target 0 reached", e.AlreadyReached, true)
	wantEq(t, "coverage 0", e.CoverageMonths, 0.0)
	e = fin.EmergencyFund(fin.EmergencyInput{Essentials: 40_000_00, TargetMonths: 12, Savings: 0, MonthlySaving: 1})
	wantEq(t, "1¢/month unreachable within 600", e.Goal.Reached, false)
	e = fin.EmergencyFund(fin.EmergencyInput{Essentials: 2_300_00, TargetMonths: 0, Savings: 0, MonthlySaving: 250_00})
	wantEq(t, "target months clamped to 1", e.Input.TargetMonths, 1)
	wantEq(t, "ceil(2300/250)", e.Goal.Months, 10)
	e = fin.EmergencyFund(fin.EmergencyInput{Essentials: 2_300_00, TargetMonths: 13, MonthlySaving: 250_00})
	wantEq(t, "target months clamped to 12", e.Input.TargetMonths, 12)
	// APY growth uses rm = (1+APY)^(1/12) − 1: $6,900 target, $0 saved, $575/mo at 5% APY.
	e = fin.EmergencyFund(fin.EmergencyInput{Essentials: 2_300_00, TargetMonths: 3, MonthlySaving: 575_00, APYPct: 5})
	if e.Goal.Months != 12 { // 575 × AF(rm,12) = 575 × 12.2669 = 7,053 ≥ 6,900; 11 months = 6,453
		t.Errorf("APY months = %d, want 12", e.Goal.Months)
	}
}

func TestQA_Adv_PayVsInvestEdges(t *testing.T) {
	// Payment below interest on path B: debt grows, never debt-free.
	in := fin.PayVsInvestInput{Debt: fin.Debt{Balance: 30_000_00, APR: 20, MinPayment: 100_00}, Extra: 200_00, Months: 600, ReturnPct: 7}
	r := fin.PayVsInvest(in)
	wantEq(t, "MinNeverPaysOff", r.MinNeverPaysOff, true)
	wantEq(t, "B debt-free", r.Invest.DebtFree, false)
	noNaNSeries(t, "B NW", r.Invest.NetWorth)

	// Horizon clamps.
	in = fin.DefaultPayVsInvestInput()
	in.Months = 5
	wantEq(t, "horizon ≥ 12", fin.PayVsInvest(in).Input.Months, 12)
	in.Months = 10_000
	r = fin.PayVsInvest(in)
	wantEq(t, "horizon ≤ 600", len(r.Prepay.NetWorth), 601)

	// No debt at all: the paths are identical for every return, so there is
	// no break-even return to show.
	in = fin.DefaultPayVsInvestInput()
	in.Debt = fin.Debt{Balance: 0, APR: 6.39, MinPayment: 0}
	r = fin.PayVsInvest(in)
	wantEq(t, "identical paths", r.Difference, C(0))
	if r.BreakEven.Found {
		t.Errorf("DEFECT-3 regression: zero-balance debt (paths identical at every return) reports break-even Found at %v%%; "+
			"UI would say \"Investing wins only if returns beat about %.1f%%\"", r.BreakEven.RatePct, r.BreakEven.RatePct)
	}
}

func TestQA_Adv_LumpSumMonthZeroDirect(t *testing.T) {
	// PayoffInput.Clamp maps LumpSumMonth 0 → 1; SimulatePlan called directly
	// with 0 silently drops the lump sum. Documented as an API inconsistency.
	ds := single(10_000_00, 6, 200_00)
	a := fin.SimulatePlan(ds, 0, fin.Avalanche, 5_000_00, 0)
	b := fin.PlanPayoff(fin.PayoffInput{Debts: ds, LumpSum: 5_000_00, LumpSumMonth: 0}).Plan
	if a.TotalInterest != b.TotalInterest {
		t.Logf("NOTE: SimulatePlan(lumpMonth=0) ignores the lump sum (interest %v) while PlanPayoff applies it in month 1 (interest %v)", a.TotalInterest, b.TotalInterest)
	}
	// A lump sum larger than every balance pays everything off in that month.
	c := fin.SimulatePlan(ds, 0, fin.Avalanche, fin.MaxLumpSum, 1)
	wantEq(t, "huge lump pays off month 1", c.DebtFreeMonth, 1)
	wantEq(t, "only owed amount is paid", c.TotalPaid, C(10_000_00+50_00))
}

func TestQA_Adv_SnapshotZeroTakeHome(t *testing.T) {
	s := fin.DefaultSnapshotInput()
	s.TakeHome = 0
	r := fin.Snapshot(s)
	wantEq(t, "Overspent", r.Overspent, true)
	if !r.RentOverReference {
		t.Errorf("DEFECT-4 regression: take-home $0 with rent %v gives RentShare=%v and RentOverReference=false (no 30%% warning)", s.Rent, r.RentShare)
	}
}

func TestQA_Adv_ParseDollars(t *testing.T) {
	ok := map[string]C{
		"338.97": 338_97, "$300": 300_00, "1,234.5": 1_234_50, " 12 ": 12_00, ".5": 50, "0.005": 1, "0.0049": 0,
		"-0.005": -1, "-$5": -5_00, "0.995": 1_00, "007": 7_00, "1000000000000000000": fin.MaxCents,
	}
	for s, want := range ok {
		got, err := fin.ParseDollars(s)
		if err != nil || got != want {
			t.Errorf("ParseDollars(%q) = %v, %v; want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", " ", "-", ".", "$", "1e5", "NaN", "Inf", "+5", "1.2.3", "１２", "12abc", "$-5", "--5",
		"0x10", "1_000", "123456789012345678901234567890123"} {
		if _, err := fin.ParseDollars(s); err == nil {
			t.Errorf("ParseDollars(%q) accepted", s)
		}
	}
}

func TestQA_Adv_MoneyFormatting(t *testing.T) {
	wantEq(t, "String", C(123456789).String(), "$1,234,567.89")
	wantEq(t, "neg", C(-50).String(), "-$0.50")
	wantEq(t, "Whole half-up", C(56_950).WholeDollars(), "$570")
	wantEq(t, "Whole neg half-up", C(-56_950).WholeDollars(), "-$570")
	wantEq(t, "Whole -0.40", C(-40).WholeDollars(), "$0")
	wantEq(t, "FromDollars half-up", fin.FromDollars(0.125), C(13))
	wantEq(t, "FromDollars NaN", fin.FromDollars(math.NaN()), C(0))
	wantEq(t, "FromDollars +Inf", fin.FromDollars(math.Inf(1)), fin.MaxCents)
	_ = C(math.MinInt64).String() // must not panic
}

func TestQA_Adv_InflationClamp(t *testing.T) {
	for in, want := range map[float64]float64{-1: 0, 11: 10, 3: 3} {
		got, adj := fin.ClampInflation(in)
		wantEq(t, "ClampInflation", got, want)
		if (in != want) != (len(adj) > 0) {
			t.Errorf("adjustment reporting for %v", in)
		}
	}
	if got, _ := fin.ClampInflation(math.NaN()); got != 3 {
		t.Errorf("NaN inflation → %v, want default 3", got)
	}
}
