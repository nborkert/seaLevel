package finance_test

// QA: one test per PRD §5 acceptance criterion that the calculation engine
// owns. Expected values are the PRD's numbers, each independently re-derived
// (closed form or the reference model in qa_ref_test.go). UI-only parts of a
// criterion (wording, markers, URL round-trip) are out of engine scope and are
// noted in docs/TEST_REPORT_MATH.md.

import (
	"math"
	"testing"

	fin "github.com/nborkert/seaLevel/internal/finance"
)

// ---------- M1 Snapshot ----------

func TestQA_AC1_1_SnapshotDefaults(t *testing.T) {
	r := fin.Snapshot(fin.DefaultSnapshotInput())
	wantEq(t, "Essentials", r.Essentials, C(2_300_00))
	wantEq(t, "DebtMinimums", r.DebtMinimums, C(495_98))
	wantEq(t, "FreeCashFlow", r.FreeCashFlow, C(1_104_02))
	// 1400/3900 = 0.358974… → 35.9%
	if got := math.Round(r.RentShare*1000) / 10; got != 35.9 {
		t.Errorf("RentShare = %.4f, want 35.9%%", r.RentShare*100)
	}
	wantEq(t, "RentOverReference (30% marker)", r.RentOverReference, true)
	// 1000/2300 = 0.4348 → 0.43
	if got := math.Round(r.EmergencyMonths*100) / 100; got != 0.43 {
		t.Errorf("EmergencyMonths = %v, want 0.43", r.EmergencyMonths)
	}
	wantEq(t, "Overspent", r.Overspent, false)
	if len(r.Adjustments) != 0 {
		t.Errorf("defaults produced adjustments: %v", r.Adjustments)
	}
}

func TestQA_AC1_2_SnapshotMatchAndLadder(t *testing.T) {
	r := fin.Snapshot(fin.DefaultSnapshotInput())
	wantEq(t, "MatchCaptured", r.MatchCaptured, C(1_200_00))
	wantEq(t, "MatchAvailable", r.MatchAvailable, C(2_400_00))
	wantEq(t, "MatchMissed", r.MatchMissed, C(1_200_00))
	wantEq(t, "MatchMissedMonthly", r.MatchMissedMonthly, C(100_00))
	if len(r.Ladder) != 6 {
		t.Fatalf("ladder has %d steps, want 6", len(r.Ladder))
	}
	wantEq(t, "step1", r.Ladder[0].Status, fin.StepDone)
	wantEq(t, "step2 (1000 < max(1000,2300))", r.Ladder[1].Status, fin.StepTodo)
	wantEq(t, "step3", r.Ladder[2].Status, fin.StepTodo)
	wantEq(t, "NextStep", r.NextStep, 2)
}

func TestQA_AC1_3_SnapshotOverspent(t *testing.T) {
	in := fin.DefaultSnapshotInput()
	in.TakeHome = 2_500_00
	r := fin.Snapshot(in)
	wantEq(t, "FreeCashFlow", r.FreeCashFlow, C(-295_98))
	wantEq(t, "Overspent", r.Overspent, true)
	wantEq(t, "ladder step1", r.Ladder[0].Status, fin.StepTodo)
	wantEq(t, "NextStep", r.NextStep, 1)
}

// AC1.4 (URL round-trip) is a web-layer criterion; at engine level the
// requirement reduces to determinism: same input → identical output.
func TestQA_AC1_4_Deterministic(t *testing.T) {
	a := fin.Snapshot(fin.DefaultSnapshotInput())
	b := fin.Snapshot(fin.DefaultSnapshotInput())
	if a.FreeCashFlow != b.FreeCashFlow || a.DebtFreeMonth != b.DebtFreeMonth || a.WeightedAPR != b.WeightedAPR || a.NextStep != b.NextStep {
		t.Error("Snapshot not deterministic")
	}
}

func TestQA_AC1_5_NeverPaysOff(t *testing.T) {
	d := fin.Debt{Type: fin.DebtCard, Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}
	// 4000 × 0.2283 / 12 = 76.10
	wantEq(t, "FirstMonthInterest", d.FirstMonthInterest(), C(76_10))
	wantEq(t, "NeverPaysOff", d.NeverPaysOff(), true)
	// boundary: minimum exactly equal to interest also never pays off
	d.MinPayment = 76_10
	wantEq(t, "NeverPaysOff at = interest", d.NeverPaysOff(), true)
	d.MinPayment = 76_11
	wantEq(t, "NeverPaysOff at interest+1¢", d.NeverPaysOff(), false)

	in := fin.DefaultSnapshotInput()
	in.Debts[1].MinPayment = 50_00
	r := fin.Snapshot(in)
	wantEq(t, "row flagged", r.Debts[1].NeverPaysOff, true)
	wantEq(t, "other rows not flagged", r.Debts[0].NeverPaysOff || r.Debts[2].NeverPaysOff, false)
}

// ---------- M2 Debt payoff ----------

func single(bal C, apr float64, min C) []fin.Debt {
	return []fin.Debt{{Type: fin.DebtOther, Balance: bal, APR: apr, MinPayment: min}}
}

func TestQA_AC2_1_SingleDebtMinimum(t *testing.T) {
	r := fin.PlanPayoff(fin.PayoffInput{Debts: single(10_000_00, 6, 200_00), Extra: 0})
	wantEq(t, "baseline payoff", r.Baseline.DebtFreeMonth, 58)
	wantNear(t, "baseline interest", r.Baseline.TotalInterest, 1_536_16, 100)
	wantEq(t, "plan payoff (extra 0)", r.Plan.DebtFreeMonth, 58)
}

func TestQA_AC2_2_SingleDebtExtra(t *testing.T) {
	r := fin.PlanPayoff(fin.PayoffInput{Debts: single(10_000_00, 6, 200_00), Extra: 100_00})
	wantEq(t, "plan payoff", r.Plan.DebtFreeMonth, 37)
	wantNear(t, "plan interest", r.Plan.TotalInterest, 966_79, 100)
	wantEq(t, "MonthsSooner", r.MonthsSooner, 21)
	// "$569 less interest": 1536.16 − 966.79 = 569.37
	wantEq(t, "InterestSaved (whole $)", r.InterestSaved.WholeDollars(), "$569")
}

func TestQA_AC2_3_DefaultBaseline(t *testing.T) {
	b := fin.SimulateBaseline(fin.DefaultDebts())
	wantEq(t, "student payoff", b.Debts[0].PayoffMonth, 120)
	wantEq(t, "card payoff", b.Debts[1].PayoffMonth, 54)
	wantEq(t, "auto payoff", b.Debts[2].PayoffMonth, 22)
	wantNear(t, "total interest (corrected PRD 9,719.69)", b.TotalInterest, 9_719_69, 100)
	wantEq(t, "DebtFreeMonth", b.DebtFreeMonth, 120)
	// Reference model agrees to the cent.
	ref := refBaseline(toRef(fin.DefaultDebts()))
	wantEq(t, "baseline interest vs ref", b.TotalInterest, ref.interest)
}

func TestQA_AC2_4_DefaultAvalanche(t *testing.T) {
	r := fin.PlanPayoff(fin.DefaultPayoffInput())
	p := r.Plan
	wantEq(t, "card payoff", p.Debts[1].PayoffMonth, 15)
	wantEq(t, "auto payoff", p.Debts[2].PayoffMonth, 17)
	wantEq(t, "student payoff", p.Debts[0].PayoffMonth, 45)
	wantNear(t, "total interest", p.TotalInterest, 3_886_44, 200)
	wantEq(t, "MonthsSooner", r.MonthsSooner, 75)
	wantEq(t, "Comparable", r.Comparable, true)
}

func TestQA_AC2_5_DefaultSnowball(t *testing.T) {
	in := fin.DefaultPayoffInput()
	in.Strategy = fin.Snowball
	r := fin.PlanPayoff(in)
	p := r.Plan
	wantEq(t, "auto payoff", p.Debts[2].PayoffMonth, 9)
	wantEq(t, "card payoff", p.Debts[1].PayoffMonth, 18)
	wantEq(t, "student payoff", p.Debts[0].PayoffMonth, 45)
	wantNear(t, "total interest", p.TotalInterest, 4_182_55, 200)
	// Strategy comparison: avalanche saves $296.11 → Alternate − Plan = −296.11
	wantNear(t, "StrategyDifference (snowball chosen)", r.StrategyDifference, -296_11, 200)
	av := fin.PlanPayoff(fin.DefaultPayoffInput())
	wantNear(t, "StrategyDifference (avalanche chosen)", av.StrategyDifference, 296_11, 200)
	// first-win month for the strategy comparison chart
	wantEq(t, "snowball FirstPayoffMonth", p.FirstPayoffMonth, 9)
	wantEq(t, "avalanche FirstPayoffMonth", av.Plan.FirstPayoffMonth, 15)
}

func TestQA_AC2_6_RolloverBeatsBaseline(t *testing.T) {
	in := fin.DefaultPayoffInput()
	in.Extra = 0
	r := fin.PlanPayoff(in)
	// Reference: rollover-only plan pays off in month 68, interest 6,694.27.
	ref := refPlan(toRef(in.Debts), 0, "avalanche", 0, 1)
	wantEq(t, "plan debt-free vs ref", r.Plan.DebtFreeMonth, ref.dfMonth)
	wantEq(t, "plan interest vs ref", r.Plan.TotalInterest, ref.interest)
	if !(r.Plan.DebtFreeMonth < r.Baseline.DebtFreeMonth) {
		t.Errorf("plan %d not sooner than baseline %d", r.Plan.DebtFreeMonth, r.Baseline.DebtFreeMonth)
	}
	if !(r.Plan.TotalInterest < r.Baseline.TotalInterest) {
		t.Errorf("plan interest %v not below baseline %v", r.Plan.TotalInterest, r.Baseline.TotalInterest)
	}
	if len(r.Plan.TotalBalance) == 0 || len(r.Baseline.TotalBalance) == 0 {
		t.Error("both series must be present for the chart")
	}
}

// ---------- M3 Match ----------

func TestQA_AC3_1_MatchMissed(t *testing.T) {
	r := fin.MatchCheck(fin.DefaultMatchInput())
	wantEq(t, "Captured", r.Now.Captured, C(1_200_00))
	wantEq(t, "Missed/yr", r.Now.Missed, C(1_200_00))
	wantEq(t, "Missed/mo", r.MissedMonthly, C(100_00))
	wantEq(t, "ContributeTo", r.ContributeTo, 4.0)
	wantEq(t, "FullMatch", r.FullMatch, false)
}

func TestQA_AC3_2_MatchFutureValue(t *testing.T) {
	r := fin.MatchCheck(fin.DefaultMatchInput())
	// closed form: 100 × ((1+rm)^480 − 1)/rm, rm = 1.07^(1/12) − 1 → 247,154.20
	want := dollars(refFV(0, 100, 7, 480))
	wantNear(t, "FV closed form", want, 247_154_00, 25_00)
	wantNear(t, "FutureValueMissed", r.FutureValueMissed, want, 1_00)
	wantEq(t, "TotalMissed", r.TotalMissed, C(48_000_00))
	if n := len(r.MissedGrowth.Balance); n != 481 {
		t.Errorf("MissedGrowth length %d, want 481", n)
	}
}

func TestQA_AC3_3_FullMatch(t *testing.T) {
	in := fin.DefaultMatchInput()
	in.ContributionPct = 6
	r := fin.MatchCheck(in)
	wantEq(t, "Missed", r.Now.Missed, C(0))
	wantEq(t, "FullMatch", r.FullMatch, true)
	wantEq(t, "MarkerOnFlat", r.MarkerOnFlat, true)
	wantEq(t, "FutureValueMissed", r.FutureValueMissed, C(0))
	wantEq(t, "TakeHomeChangeMonthly", r.TakeHomeChangeMonthly, C(0))
	// marker on the flat: curve value at 6% equals value at 10%
	last := r.Curve[len(r.Curve)-1]
	wantEq(t, "marker match == flat level", r.CurveMarker.MatchAnnual, last.MatchAnnual)
}

func TestQA_AC3_4_HalfMatch(t *testing.T) {
	in := fin.DefaultMatchInput()
	in.MatchRatePct, in.MatchCapPct, in.ContributionPct = 50, 6, 3
	r := fin.MatchCheck(in)
	wantEq(t, "Captured", r.Now.Captured, C(900_00))
	wantEq(t, "Missed", r.Now.Missed, C(900_00))
}

func TestQA_AC3_5_Over401kLimit(t *testing.T) {
	in := fin.DefaultMatchInput()
	in.Salary = 100_000_00
	in.ContributionPct = 24.5 // exactly $24,500: not over
	wantEq(t, "at limit", fin.MatchCheck(in).Over401kLimit, false)
	in.ContributionPct = 24.51 // $24,510
	wantEq(t, "over limit", fin.MatchCheck(in).Over401kLimit, true)
	s := fin.DefaultSnapshotInput()
	s.Salary, s.ContributionPct = 100_000_00, 30
	wantEq(t, "snapshot over limit", fin.Snapshot(s).Over401kLimit, true)
	wantEq(t, "limit constant", fin.Limit401k2026, C(24_500_00))
}

// ---------- M4 Pay vs invest ----------

func TestQA_AC4_1_PayVsInvestDefaults(t *testing.T) {
	r := fin.PayVsInvest(fin.DefaultPayVsInvestInput())
	wantEq(t, "Outflow", r.Outflow, C(538_97))
	wantEq(t, "A debt-free month", r.Prepay.DebtFreeMonth, 67)
	wantNear(t, "A horizon NW", r.Prepay.Final, 33_785_00, 10_00)
	wantNear(t, "B horizon NW", r.Invest.Final, 34_211_00, 10_00)
	wantNear(t, "Difference", r.Difference, 426_00, 10_00)
	wantEq(t, "Leader", r.Leader, fin.LeaderInvest)
	wantEq(t, "SmallDifference", r.SmallDifference, true)
	// B pays the standard payment, so it is debt-free at exactly month 120.
	wantEq(t, "B debt-free month", r.Invest.DebtFreeMonth, 120)
}

func TestQA_AC4_2_Return4(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	in.ReturnPct = 4
	r := fin.PayVsInvest(in)
	wantNear(t, "A", r.Prepay.Final, 31_655_00, 10_00)
	wantNear(t, "B", r.Invest.Final, 29_340_00, 10_00)
	wantNear(t, "prepay ahead by", -r.Difference, 2_315_00, 10_00)
	wantEq(t, "Leader", r.Leader, fin.LeaderPrepay)
}

func TestQA_AC4_3_Return10(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	in.ReturnPct = 10
	r := fin.PayVsInvest(in)
	wantNear(t, "A", r.Prepay.Final, 36_040_00, 10_00)
	wantNear(t, "B", r.Invest.Final, 39_973_00, 10_00)
}

func TestQA_AC4_4_BreakEven(t *testing.T) {
	r := fin.PayVsInvest(fin.DefaultPayVsInvestInput())
	be := r.BreakEven
	if !be.Found || be.RatePct <= 6.39 || be.RatePct >= 7.0 {
		t.Fatalf("break-even = %+v, want Found in (6.39, 7.0)", be)
	}
	// Independent bisection (Python reference): 6.5806%.
	if math.Abs(be.RatePct-6.5806) > 0.01 {
		t.Errorf("break-even %.4f, want 6.5806 ± 0.01", be.RatePct)
	}
	// Sign change brackets the root.
	in := fin.DefaultPayVsInvestInput()
	in.ReturnPct = be.RatePct - 0.01
	lo := fin.PayVsInvest(in).Difference
	in.ReturnPct = be.RatePct + 0.01
	hi := fin.PayVsInvest(in).Difference
	if !(lo <= 0 && hi >= 0) {
		t.Errorf("no sign change around break-even: f(-)=%v f(+)=%v", lo, hi)
	}
}

func TestQA_AC4_5_CardDebtPrepayWins(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	in.Debt = fin.Debt{Type: fin.DebtCard, Balance: 4_000_00, APR: 22.83, MinPayment: 120_00}
	r := fin.PayVsInvest(in)
	for _, s := range r.Sensitivity {
		if s.Difference >= 0 {
			t.Errorf("at %v%% investing ahead/tied (B−A=%v); prepay must win", s.ReturnPct, s.Difference)
		}
	}
	if !r.BreakEven.AboveMax {
		t.Errorf("break-even = %+v, want AboveMax (> 20%%)", r.BreakEven)
	}
	wantEq(t, "Leader", r.Leader, fin.LeaderPrepay)
}

func TestQA_AC4_6_NoExtra(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	in.Extra = 0
	r := fin.PayVsInvest(in)
	wantEq(t, "NoExtra", r.NoExtra, true)
	wantEq(t, "Difference", r.Difference, C(0))
	wantEq(t, "Leader", r.Leader, fin.LeaderTie)
	for m := range r.Prepay.NetWorth {
		if r.Prepay.NetWorth[m] != r.Invest.NetWorth[m] {
			t.Fatalf("lines differ at month %d", m)
		}
	}
}

// ---------- M5 Cost of waiting ----------

func TestQA_AC5_1_CostOfWaiting(t *testing.T) {
	r := fin.CostOfWaiting(fin.DefaultWaitInput())
	wantNear(t, "FVNow", r.FVNow, 741_463_00, 75_00)
	wantNear(t, "FVLater", r.FVLater, 513_424_00, 75_00)
	wantNear(t, "Cost", r.CostOfWaiting, 228_039_00, 75_00)
	wantEq(t, "ContribNow", r.ContribNow, C(144_000_00))
	wantEq(t, "ContribLater", r.ContribLater, C(126_000_00))
	// tighter: closed form to $1
	wantNear(t, "FVNow closed form", r.FVNow, dollars(refFV(0, 300, 7, 480)), 1_00)
	wantNear(t, "FVLater closed form", r.FVLater, dollars(refFV(0, 300, 7, 420)), 1_00)
}

func TestQA_AC5_2_TodaysDollars(t *testing.T) {
	r := fin.CostOfWaiting(fin.DefaultWaitInput())
	real := fin.RealSeries(r.Now.Balance, 3)
	wantNear(t, "real FVNow", real[len(real)-1], 227_300_00, 25_00)
	wantNear(t, "Deflate", fin.Deflate(r.FVNow, 3, 480), 227_300_00, 25_00)
}

func TestQA_AC5_3_SmallFV(t *testing.T) {
	wantEq(t, "0%", fin.FutureValue(0, 100_00, 0, 12), C(1_200_00))
	wantEq(t, "7%", fin.FutureValue(0, 100_00, 7, 12), C(1_238_03))
	r := fin.CostOfWaiting(fin.WaitInput{Monthly: 100_00, CurrentAge: 25, TargetAge: 26, DelayYears: 0, ReturnPct: 0})
	// ReturnPct 0 is a legitimate value (not "unset").
	wantEq(t, "M5 0%", r.FVNow, C(1_200_00))
	r = fin.CostOfWaiting(fin.WaitInput{Monthly: 100_00, CurrentAge: 25, TargetAge: 26, DelayYears: 0, ReturnPct: 7})
	wantEq(t, "M5 7%", r.FVNow, C(1_238_03))
}

func TestQA_AC5_4_NoDelay(t *testing.T) {
	in := fin.DefaultWaitInput()
	in.DelayYears = 0
	r := fin.CostOfWaiting(in)
	wantEq(t, "Cost", r.CostOfWaiting, C(0))
	for m := range r.Now.Balance {
		if r.Now.Balance[m] != r.Later.Balance[m] {
			t.Fatalf("curves differ at %d", m)
		}
	}
}

func TestQA_AC5_5_CatchUp(t *testing.T) {
	r := fin.CostOfWaiting(fin.DefaultWaitInput())
	if !r.CatchUpPossible || r.CatchUpMonthly <= 300_00 {
		t.Fatalf("catch-up %v possible=%v, want > $300", r.CatchUpMonthly, r.CatchUpPossible)
	}
	// closed form: FVNow / AF(rm, 420) = 433.2457…
	wantNear(t, "catch-up closed form", r.CatchUpMonthly, 433_25, 1)
	in := fin.DefaultWaitInput()
	in.Monthly = r.CatchUpMonthly
	later := fin.CostOfWaiting(in).FVLater
	wantNear(t, "FV(later @ catch-up) vs FV(now)", later, r.FVNow, 100_00)
	if later < r.FVNow {
		t.Errorf("catch-up falls short: %v < %v", later, r.FVNow)
	}
}

// ---------- M6 Emergency fund ----------

func TestQA_AC6_1_Emergency(t *testing.T) {
	r := fin.EmergencyFund(fin.EmergencyInput{Essentials: 2_500_00, TargetMonths: 3, Savings: 1_000_00, MonthlySaving: 250_00})
	wantEq(t, "Target", r.Target, C(7_500_00))
	wantEq(t, "Reached", r.Goal.Reached, true)
	wantEq(t, "Months", r.Goal.Months, 26) // ceil(6500/250)
	if math.Round(r.CoverageMonths*10)/10 != 0.4 {
		t.Errorf("Coverage %v, want 0.4", r.CoverageMonths)
	}
}

func TestQA_AC6_2_EmergencyDefaults(t *testing.T) {
	r := fin.EmergencyFund(fin.DefaultEmergencyInput())
	wantEq(t, "Target", r.Target, C(6_900_00))
	wantEq(t, "Months", r.Goal.Months, 24) // ceil(5900/250)=ceil(23.6)
	wantEq(t, "Balance at goal ≥ target", r.Balance[24] >= r.Target, true)
	wantEq(t, "Balance before goal < target", r.Balance[23] < r.Target, true)
}

func TestQA_AC6_3_AlreadyReached(t *testing.T) {
	in := fin.DefaultEmergencyInput()
	in.Savings = 6_900_00 // exactly the target
	r := fin.EmergencyFund(in)
	wantEq(t, "AlreadyReached", r.AlreadyReached, true)
	wantEq(t, "Goal.Reached", r.Goal.Reached, true)
	wantEq(t, "Goal.Months", r.Goal.Months, 0)
	// M1 ladder step 5 complete with the same numbers.
	s := fin.DefaultSnapshotInput()
	s.Cash = 6_900_00
	snap := fin.Snapshot(s)
	wantEq(t, "ladder step 5", snap.Ladder[4].Status, fin.StepDone)
}

func TestQA_AC6_4_NotReachedAtZero(t *testing.T) {
	in := fin.DefaultEmergencyInput()
	in.MonthlySaving = 0
	r := fin.EmergencyFund(in)
	wantEq(t, "Reached", r.Goal.Reached, false)
	wantEq(t, "Months", r.Goal.Months, 0)
	in.APYPct = 10 // PRD rule: still "not reached" at $0/month
	wantEq(t, "Reached w/ APY", fin.EmergencyFund(in).Goal.Reached, false)
}

// ---------- M7 Student loan ----------

func TestQA_AC7_1_StandardPayment(t *testing.T) {
	wantEq(t, "$30k", fin.StandardPayment(30_000_00, 6.39, 120), C(338_97))
	wantEq(t, "$36k", fin.StandardPayment(36_000_00, 6.39, 120), C(406_76))
	r := fin.CompareLoanPlans(fin.DefaultLoanPlanInput())
	wantEq(t, "M7 standard first payment", r.Standard.FirstPayment, C(338_97))
}

func TestQA_AC7_2_RAP60k(t *testing.T) {
	p, pct := fin.RAP2026.Payment(60_000_00, 0)
	wantEq(t, "payment", p, C(250_00))
	wantEq(t, "pct", pct, 5)
	r := fin.CompareLoanPlans(fin.DefaultLoanPlanInput())
	wantEq(t, "M7 RAP first payment", r.RAP.FirstPayment, C(250_00))
}

func TestQA_AC7_3_RAPDependent(t *testing.T) {
	p, pct := fin.RAP2026.Payment(45_000_00, 1)
	wantEq(t, "payment", p, C(100_00))
	wantEq(t, "pct", pct, 4)
}

func TestQA_AC7_4_RAPFloor(t *testing.T) {
	p, _ := fin.RAP2026.Payment(8_000_00, 0)
	wantEq(t, "AGI 8k", p, C(10_00))
	p, _ = fin.RAP2026.Payment(25_000_00, 2)
	wantEq(t, "AGI 25k 2 deps", p, C(10_00))
}

func TestQA_AC7_5_RulesMetadata(t *testing.T) {
	r := fin.CompareLoanPlans(fin.DefaultLoanPlanInput())
	if r.Rules.LastVerified == "" || r.Rules.SourceURL == "" || r.Rules.Version == "" {
		t.Errorf("rules metadata missing: %+v", r.Rules)
	}
	wantEq(t, "term", r.Rules.TermMonths, 360)
}
