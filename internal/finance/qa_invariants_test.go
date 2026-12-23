package finance_test

// QA: financial invariants, cross-module consistency, differential tests
// against the reference model, and metamorphic properties.

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	fin "github.com/nborkert/seaLevel/internal/finance"
)

// randDebts returns 1..maxN random debts with APRs at 2 decimals and minimums
// that usually (not always) exceed first-month interest.
func randDebts(rng *rand.Rand, maxN int) []fin.Debt {
	n := 1 + rng.IntN(maxN)
	ds := make([]fin.Debt, n)
	for i := range ds {
		bal := C(rng.Int64N(50_000_00) + 1)
		apr := float64(rng.IntN(3000)) / 100 // 0.00–29.99
		var min C
		switch rng.IntN(10) {
		case 0:
			min = 0
		case 1:
			min = refInterest(bal, apr) // never pays off
		default:
			min = refInterest(bal, apr) + C(rng.Int64N(int64(bal)/20+100)) + 1
		}
		min = clampMin(min, bal)
		ds[i] = fin.Debt{Type: fin.DebtOther, Balance: bal, APR: apr, MinPayment: min}
	}
	return ds
}

func clampMin(m, bal C) C {
	if m > bal {
		return bal
	}
	return m
}

// ---------- differential: engine vs reference model ----------

func TestQA_Diff_BaselineVsReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for it := 0; it < 400; it++ {
		ds := randDebts(rng, 8)
		got := fin.SimulateBaseline(ds)
		ref := refBaseline(toRef(ds))
		if got.TotalInterest != ref.interest || got.DebtFree != ref.debtFree || got.DebtFreeMonth != ref.dfMonth || got.TotalPaid != ref.paid {
			t.Fatalf("case %d %+v:\n got  int=%v free=%v month=%d paid=%v\n want int=%v free=%v month=%d paid=%v",
				it, ds, got.TotalInterest, got.DebtFree, got.DebtFreeMonth, got.TotalPaid, ref.interest, ref.debtFree, ref.dfMonth, ref.paid)
		}
		for k := range ds {
			if got.Debts[k].Remaining != ref.remain[k] || (ref.paidOff[k] && got.Debts[k].PayoffMonth != ref.payoff[k]) {
				t.Fatalf("case %d debt %d: got %+v want payoff=%d remain=%v", it, k, got.Debts[k], ref.payoff[k], ref.remain[k])
			}
		}
	}
}

func TestQA_Diff_PlanVsReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for it := 0; it < 400; it++ {
		ds := randDebts(rng, 8)
		extra := C(rng.Int64N(2_000_00))
		lump, lm := C(0), 1
		if rng.IntN(3) == 0 {
			lump, lm = C(rng.Int64N(20_000_00)), 1+rng.IntN(60)
		}
		for _, s := range []fin.Strategy{fin.Avalanche, fin.Snowball} {
			got := fin.SimulatePlan(ds, extra, s, lump, lm)
			ref := refPlan(toRef(ds), extra, string(s), lump, lm)
			if got.TotalInterest != ref.interest || got.DebtFree != ref.debtFree || got.DebtFreeMonth != ref.dfMonth || got.TotalPaid != ref.paid {
				t.Fatalf("case %d %s extra=%v lump=%v@%d %+v:\n got  int=%v free=%v month=%d paid=%v\n want int=%v free=%v month=%d paid=%v",
					it, s, extra, lump, lm, ds, got.TotalInterest, got.DebtFree, got.DebtFreeMonth, got.TotalPaid,
					ref.interest, ref.debtFree, ref.dfMonth, ref.paid)
			}
			for k := range ds {
				if got.Debts[k].Remaining != ref.remain[k] || (ref.paidOff[k] && got.Debts[k].PayoffMonth != ref.payoff[k]) {
					t.Fatalf("case %d %s debt %d: got %+v want payoff=%d remain=%v", it, s, k, got.Debts[k], ref.payoff[k], ref.remain[k])
				}
			}
		}
	}
}

func TestQA_Diff_MonthlyInterestVsExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	for it := 0; it < 20000; it++ {
		bal := C(rng.Int64N(1_000_000_00))
		apr := float64(rng.IntN(4001)) / 100
		if got, want := fin.MonthlyInterest(bal, apr), refInterest(bal, apr); got != want {
			t.Fatalf("MonthlyInterest(%v, %v) = %v, want %v", bal, apr, got, want)
		}
	}
}

func TestQA_Diff_FutureValueClosedForm(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	for it := 0; it < 2000; it++ {
		start := C(rng.Int64N(100_000_00))
		pmt := C(rng.Int64N(5_000_00))
		r := float64(rng.IntN(2001))/100 - 5
		n := rng.IntN(601)
		want := dollars(refFV(start.Dollars(), pmt.Dollars(), r, n))
		wantNear(t, "FutureValue", fin.FutureValue(start, pmt, r, n), want, prdTolerance(want))
	}
}

// ---------- M2 invariants ----------

// Conservation: for every debt, start + interest = paid + remaining.
func checkConservation(t *testing.T, name string, ds []fin.Debt, s fin.Schedule) {
	t.Helper()
	var sumPaid, sumInt C
	for k, o := range s.Debts {
		if ds[k].Balance+o.InterestPaid != o.TotalPaid+o.Remaining {
			t.Fatalf("%s debt %d: %v + %v != %v + %v", name, k, ds[k].Balance, o.InterestPaid, o.TotalPaid, o.Remaining)
		}
		if o.PaidOff != (o.Remaining == 0) {
			t.Fatalf("%s debt %d: PaidOff=%v Remaining=%v", name, k, o.PaidOff, o.Remaining)
		}
		sumPaid += o.TotalPaid
		sumInt += o.InterestPaid
	}
	if sumPaid != s.TotalPaid || sumInt != s.TotalInterest {
		t.Fatalf("%s totals: paid %v vs Σ %v, interest %v vs Σ %v", name, s.TotalPaid, sumPaid, s.TotalInterest, sumInt)
	}
	if len(s.TotalBalance) != s.Months+1 || len(s.Payments) != s.Months+1 {
		t.Fatalf("%s series length %d/%d, Months %d", name, len(s.TotalBalance), len(s.Payments), s.Months)
	}
	var sumPay C
	for m, v := range s.TotalBalance {
		var tot C
		for k := range s.Balances {
			if s.Balances[k][m] < 0 {
				t.Fatalf("%s negative balance debt %d month %d", name, k, m)
			}
			tot += s.Balances[k][m]
		}
		if tot != v {
			t.Fatalf("%s TotalBalance[%d]=%v != Σ %v", name, m, v, tot)
		}
		sumPay += s.Payments[m]
	}
	if sumPay != s.TotalPaid {
		t.Fatalf("%s Σ Payments %v != TotalPaid %v", name, sumPay, s.TotalPaid)
	}
	if s.DebtFree && s.TotalBalance[len(s.TotalBalance)-1] != 0 {
		t.Fatalf("%s DebtFree but final balance %v", name, s.TotalBalance[len(s.TotalBalance)-1])
	}
}

func TestQA_Inv_ConservationAndSeries(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 8)
		extra := C(rng.Int64N(1_000_00))
		checkConservation(t, "baseline", ds, fin.SimulateBaseline(ds))
		checkConservation(t, "avalanche", ds, fin.SimulatePlan(ds, extra, fin.Avalanche, 0, 1))
		checkConservation(t, "snowball", ds, fin.SimulatePlan(ds, extra, fin.Snowball, 5_000_00, 3))
	}
}

// Plan pays each debt at least its minimum, so every debt's balance is
// pointwise ≤ its baseline balance: plan interest ≤ baseline interest and
// plan finishes no later — for both strategies and any extra ≥ 0.
func TestQA_Inv_PlanDominatesBaseline(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 8)
		base := fin.SimulateBaseline(ds)
		for _, s := range []fin.Strategy{fin.Avalanche, fin.Snowball} {
			p := fin.SimulatePlan(ds, C(rng.Int64N(500_00)), s, 0, 1)
			if p.TotalInterest > base.TotalInterest {
				t.Fatalf("%s interest %v > baseline %v for %+v", s, p.TotalInterest, base.TotalInterest, ds)
			}
			if base.DebtFree && (!p.DebtFree || p.DebtFreeMonth > base.DebtFreeMonth) {
				t.Fatalf("%s finishes later than baseline for %+v", s, ds)
			}
		}
	}
}

// Single debt: more extra never increases interest or payoff time (strict
// theorem: balance path is pointwise lower).
func TestQA_Inv_MoreExtraSingleDebt(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 14))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 1)
		prev := fin.SimulatePlan(ds, 0, fin.Avalanche, 0, 1)
		for _, e := range []C{25_00, 100_00, 200_00, 1_000_00, 10_000_00} {
			p := fin.SimulatePlan(ds, e, fin.Avalanche, 0, 1)
			if p.TotalInterest > prev.TotalInterest || (prev.DebtFree && p.DebtFreeMonth > prev.DebtFreeMonth) {
				t.Fatalf("extra %v worse than smaller extra for %+v", e, ds)
			}
			prev = p
		}
	}
}

// Multi-debt avalanche: more extra never increases interest or payoff time.
func TestQA_Inv_MoreExtraMultiDebtAvalanche(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 16))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 8)
		prev := fin.SimulatePlan(ds, 0, fin.Avalanche, 0, 1)
		for e := C(25_00); e <= 2_000_00; e += 175_00 {
			p := fin.SimulatePlan(ds, e, fin.Avalanche, 0, 1)
			if p.TotalInterest > prev.TotalInterest {
				t.Fatalf("avalanche extra %v: interest %v > %v for %+v", e, p.TotalInterest, prev.TotalInterest, ds)
			}
			if prev.DebtFree && (!p.DebtFree || p.DebtFreeMonth > prev.DebtFreeMonth) {
				t.Fatalf("avalanche extra %v finishes later for %+v", e, ds)
			}
			prev = p
		}
	}
}

// Avalanche ≤ snowball interest. This is not a theorem under rollover plus
// cent rounding, so the test counts violations and fails only if any
// violation exceeds $1 (which would indicate a strategy-ordering defect).
func TestQA_Inv_AvalancheNotWorseThanSnowball(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 18))
	worst := C(0)
	viol := 0
	for it := 0; it < 1000; it++ {
		ds := randDebts(rng, 8)
		extra := C(rng.Int64N(1_000_00))
		a := fin.SimulatePlan(ds, extra, fin.Avalanche, 0, 1)
		s := fin.SimulatePlan(ds, extra, fin.Snowball, 0, 1)
		if !a.DebtFree || !s.DebtFree {
			continue
		}
		if d := a.TotalInterest - s.TotalInterest; d > 0 {
			viol++
			worst = max(worst, d)
		}
	}
	if worst > 1_00 {
		t.Errorf("avalanche costlier than snowball in %d cases, worst by %v", viol, worst)
	}
	t.Logf("avalanche > snowball (≤ $1 rounding) in %d of 1000 cases; worst %v", viol, worst)
}

// Permuting debts with distinct APRs/balances must not change avalanche
// totals (ordering must depend on APR, not on input position).
func TestQA_Meta_PermutationInvariance(t *testing.T) {
	rng := rand.New(rand.NewPCG(19, 20))
	for it := 0; it < 200; it++ {
		ds := randDebts(rng, 6)
		perm := rng.Perm(len(ds))
		ps := make([]fin.Debt, len(ds))
		for i, j := range perm {
			ps[i] = ds[j]
		}
		for _, s := range []fin.Strategy{fin.Avalanche, fin.Snowball} {
			a := fin.SimulatePlan(ds, 150_00, s, 0, 1)
			b := fin.SimulatePlan(ps, 150_00, s, 0, 1)
			distinct := true
			for i := range ds {
				for j := i + 1; j < len(ds); j++ {
					if ds[i].APR == ds[j].APR || ds[i].Balance == ds[j].Balance {
						distinct = false
					}
				}
			}
			if distinct && (a.TotalInterest != b.TotalInterest || a.DebtFreeMonth != b.DebtFreeMonth) {
				t.Fatalf("%s not permutation invariant: %v/%d vs %v/%d", s, a.TotalInterest, a.DebtFreeMonth, b.TotalInterest, b.DebtFreeMonth)
			}
		}
	}
}

// Splitting nothing: a single debt's plan with extra e equals baseline of the
// same debt with minimum + e.
func TestQA_Meta_ExtraEqualsHigherMinimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 22))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 1)
		e := C(rng.Int64N(500_00))
		p := fin.SimulatePlan(ds, e, fin.Avalanche, 0, 1)
		ds2 := []fin.Debt{ds[0]}
		ds2[0].MinPayment += e // may exceed balance: the engine clamps to balance
		if ds2[0].MinPayment > ds2[0].Balance {
			continue
		}
		b := fin.SimulateBaseline(ds2)
		if p.TotalInterest != b.TotalInterest || p.DebtFreeMonth != b.DebtFreeMonth {
			t.Fatalf("plan(extra=%v) %v/%d != baseline(min+extra) %v/%d", e, p.TotalInterest, p.DebtFreeMonth, b.TotalInterest, b.DebtFreeMonth)
		}
	}
}

// Lump sum never increases interest.
func TestQA_Inv_LumpSumHelps(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 24))
	for it := 0; it < 200; it++ {
		ds := randDebts(rng, 5)
		a := fin.SimulatePlan(ds, 100_00, fin.Avalanche, 0, 1)
		b := fin.SimulatePlan(ds, 100_00, fin.Avalanche, C(rng.Int64N(10_000_00)), 1+rng.IntN(24))
		if b.TotalInterest > a.TotalInterest {
			t.Fatalf("lump sum raised interest %v > %v", b.TotalInterest, a.TotalInterest)
		}
	}
}

// ---------- M7 invariants ----------

// The 10-year standard payment must retire the loan in StandardTermMonths
// (the PRD calls it "the 10-year standard payment").
func TestQA_Inv_StandardPaysOffIn120(t *testing.T) {
	type cs struct {
		bal C
		apr float64
	}
	cases := []cs{{30_000_00, 6.39}, {36_000_00, 6.39}, {5_000_00, 0}}
	for bal := C(1_000_00); bal <= 100_000_00; bal += 1_000_00 {
		for _, apr := range []float64{3, 4.5, 5.5, 6.39, 6.53, 7, 8.05, 10, 22.83} {
			cases = append(cases, cs{bal, apr})
		}
	}
	var fails []string
	for _, c := range cases {
		pay := fin.StandardPayment(c.bal, c.apr, 120)
		wantNear(t, "StandardPayment closed form", pay, dollars(refStandardPayment(c.bal.Dollars(), c.apr, 120)), 1)
		r := fin.CompareLoanPlans(fin.LoanPlanInput{Balance: c.bal, APR: c.apr, AGI: 60_000_00, IncomeGrowthPct: 3})
		if r.Standard.PayoffMonth != 0 && r.Standard.PayoffMonth < 119 {
			t.Errorf("standard plan paid off too early: month %d", r.Standard.PayoffMonth)
		}
		// The reference model with 120 level payments leaves residual refRem
		// (the rounded level payment). After the DEFECT-1 fix the engine
		// trues up the final payment, so it must pay exactly the reference's
		// payments plus that residual, and end at $0.
		_, _, refPaid, refRem := refAmortize(c.bal, c.apr, pay, 120)
		wantEq(t, "total paid vs ref + final true-up", r.Standard.TotalPaid, refPaid+refRem)
		if !r.Standard.PaidOff || r.Standard.Remaining != 0 {
			fails = append(fails, fmt.Sprintf("$%.0f@%v%%: pay %v, left %v", c.bal.Dollars(), c.apr, pay, r.Standard.Remaining))
		}
	}
	if len(fails) > 0 {
		t.Errorf("DEFECT-1 regression: %d of %d standard 10-year plans are not paid off after 120 months (PaidOff=false, small residual), e.g. %v",
			len(fails), len(cases), fails[:min(4, len(fails))])
	}
}

// Conservation for M7 plans and the RAP waiver relationship.
func TestQA_Inv_LoanPlanConservation(t *testing.T) {
	rng := rand.New(rand.NewPCG(25, 26))
	for it := 0; it < 300; it++ {
		in := fin.LoanPlanInput{
			Balance:         C(rng.Int64N(150_000_00)),
			APR:             float64(rng.IntN(1200)) / 100,
			AGI:             C(rng.Int64N(150_000_00)),
			Dependents:      rng.IntN(4),
			IncomeGrowthPct: float64(rng.IntN(60)) / 10,
		}
		for _, waive := range []bool{false, true} {
			in.WaiveUnpaidInterest = waive
			r := fin.CompareLoanPlans(in)
			for name, p := range map[string]fin.RepaymentPlan{"std": r.Standard, "rap": r.RAP} {
				if in.Balance+p.TotalInterest != p.TotalPaid+p.Remaining {
					t.Fatalf("%s %+v: %v + %v != %v + %v", name, in, in.Balance, p.TotalInterest, p.TotalPaid, p.Remaining)
				}
				if len(p.Payment) != len(p.Balance) {
					t.Fatalf("%s series lengths differ", name)
				}
			}
			if waive {
				// With the waiver the balance never grows.
				for m := 1; m < len(r.RAP.Balance); m++ {
					if r.RAP.Balance[m] > r.RAP.Balance[m-1] {
						t.Fatalf("waiver on but balance grew at %d: %+v", m, in)
					}
				}
			}
			// First RAP payment vs reference formula.
			wantEq(t, "RAP first payment", r.RAP.FirstPayment, refRAP(in.AGI, in.Dependents))
		}
		in.WaiveUnpaidInterest = false
		a := fin.CompareLoanPlans(in)
		in.WaiveUnpaidInterest = true
		b := fin.CompareLoanPlans(in)
		if b.RAP.Remaining > a.RAP.Remaining || b.RAP.TotalInterest > a.RAP.TotalInterest {
			t.Fatalf("waiver made RAP worse: %+v", in)
		}
	}
}

func TestQA_Inv_RAPPaymentMonotone(t *testing.T) {
	prev := C(0)
	for agi := C(0); agi <= 200_000_00; agi += 250_00 {
		p, _ := fin.RAP2026.Payment(agi, 0)
		wantEq(t, "RAP vs ref", p, refRAP(agi, 0))
		if p < prev {
			t.Fatalf("RAP payment fell from %v to %v at AGI %v", prev, p, agi)
		}
		prev = p
		p1, _ := fin.RAP2026.Payment(agi, 1)
		if p1 > p {
			t.Fatalf("dependent raised payment at AGI %v", agi)
		}
	}
	// tier boundaries per PRD table
	for _, c := range []struct {
		agi C
		pct int
	}{{10_000_00, 0}, {10_000_01, 1}, {20_000_00, 1}, {20_000_01, 2}, {90_000_01, 9}, {100_000_00, 9}, {100_000_01, 10}, {1_000_000_00, 10}} {
		wantEq(t, "tier "+c.agi.String(), fin.RAP2026.RAPTierPct(c.agi), c.pct)
	}
}

// ---------- M3 / M5 / M4 / M6 invariants ----------

func TestQA_Inv_FVMonotoneInReturn(t *testing.T) {
	prev := C(-1)
	for r := -5.0; r <= 15.0; r += 0.25 {
		in := fin.DefaultWaitInput()
		in.ReturnPct = r
		w := fin.CostOfWaiting(in)
		if w.FVNow < prev {
			t.Fatalf("FVNow fell at %v%%", r)
		}
		prev = w.FVNow
		if w.FVLater > w.FVNow {
			t.Fatalf("FVLater > FVNow at %v%%", r)
		}
		m := fin.DefaultMatchInput()
		m.ReturnPct = r
		mm := fin.MatchCheck(m)
		wantNear(t, "M3 FV closed form", mm.FutureValueMissed, dollars(refFV(0, 100, r, 480)), 1_00)
	}
}

func TestQA_Inv_DelayCurveMonotone(t *testing.T) {
	r := fin.CostOfWaiting(fin.DefaultWaitInput())
	if len(r.DelayCurve) != 5 {
		t.Fatalf("delay curve has %d points", len(r.DelayCurve))
	}
	wantEq(t, "delay 0 cost", r.DelayCurve[0].Cost, C(0))
	for i := 1; i < len(r.DelayCurve); i++ {
		if r.DelayCurve[i].FinalBalance > r.DelayCurve[i-1].FinalBalance {
			t.Errorf("final balance rises with delay at %d", r.DelayCurve[i].DelayYears)
		}
	}
	for _, p := range r.DelayCurve {
		if p.DelayYears == 5 && p.FinalBalance != r.FVLater {
			t.Errorf("delay-5 bar %v != FVLater %v", p.FinalBalance, r.FVLater)
		}
	}
	// "First year of waiting is the most expensive": cost(1) > cost(2)−cost(1)
	in := fin.DefaultWaitInput()
	in.DelayYears = 2
	c2 := fin.CostOfWaiting(in).CostOfWaiting
	c1 := r.DelayCurve[1].Cost
	if !(c1 > c2-c1) {
		t.Errorf("first year of waiting (%v) not costlier than second (%v)", c1, c2-c1)
	}
}

// Catch-up must be minimal: one cent less falls short of FV(now).
func TestQA_Inv_CatchUpMinimal(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 28))
	for it := 0; it < 200; it++ {
		in := fin.WaitInput{
			Monthly: C(rng.Int64N(2_000_00) + 1), CurrentAge: 20 + rng.IntN(30), DelayYears: 1 + rng.IntN(10),
			ReturnPct: float64(rng.IntN(1500)) / 100, StartBalance: C(rng.Int64N(50_000_00)),
		}
		in.TargetAge = in.CurrentAge + in.DelayYears + 1 + rng.IntN(20)
		r := fin.CostOfWaiting(in)
		if !r.CatchUpPossible {
			t.Fatalf("catch-up impossible with months left: %+v", in)
		}
		// independent closed form
		n := r.Months - in.DelayYears*12
		rm := refMonthlyRate(in.ReturnPct)
		need := r.FVNow.Dollars() - in.StartBalance.Dollars()*math.Pow(1+rm, float64(r.Months))
		af := (math.Pow(1+rm, float64(n)) - 1) / rm
		if rm == 0 {
			af = float64(n)
		}
		wantNear(t, "catch-up closed form", r.CatchUpMonthly, dollars(need/af), 2)
		up := in
		up.Monthly = r.CatchUpMonthly
		if fin.CostOfWaiting(up).FVLater < r.FVNow-1 {
			t.Fatalf("catch-up %v falls short for %+v", r.CatchUpMonthly, in)
		}
	}
}

// Deflated series ≤ nominal for positive inflation and non-negative values;
// equal at 0% and at month 0.
func TestQA_Inv_RealSeries(t *testing.T) {
	r := fin.CostOfWaiting(fin.DefaultWaitInput())
	for _, i := range []float64{0, 0.5, 3, 10} {
		real := fin.RealSeries(r.Now.Balance, i)
		for m := range real {
			if real[m] > r.Now.Balance[m] {
				t.Fatalf("real > nominal at %d, %v%%", m, i)
			}
			if i == 0 && real[m] != r.Now.Balance[m] {
				t.Fatalf("0%% inflation changed value at %d", m)
			}
		}
		wantEq(t, "month 0 unchanged", real[0], r.Now.Balance[0])
	}
	// higher inflation never raises real value
	a := fin.RealSeries(r.Now.Balance, 2)
	b := fin.RealSeries(r.Now.Balance, 4)
	for m := range a {
		if b[m] > a[m] {
			t.Fatalf("4%% real > 2%% real at %d", m)
		}
	}
}

// M4: both paths spend exactly M per month (debt payments + investments).
func TestQA_Inv_PayVsInvestOutflowConservation(t *testing.T) {
	rng := rand.New(rand.NewPCG(29, 30))
	for it := 0; it < 300; it++ {
		ds := randDebts(rng, 1)
		in := fin.PayVsInvestInput{Debt: ds[0], Extra: C(rng.Int64N(1_000_00)), Months: 12 + rng.IntN(589), ReturnPct: float64(rng.IntN(2000))/100 - 5}
		r := fin.PayVsInvest(in)
		for name, p := range map[string]fin.Path{"A": r.Prepay, "B": r.Invest} {
			debtPaid := in.Debt.Balance + p.InterestPaid - p.Debt[len(p.Debt)-1]
			if debtPaid+p.Invested != r.Outflow*C(in.Months) {
				t.Fatalf("%s: debt %v + invested %v != M×n %v for %+v", name, debtPaid, p.Invested, r.Outflow*C(in.Months), in)
			}
			for m := range p.NetWorth {
				if p.NetWorth[m] != p.Investments[m]-p.Debt[m] {
					t.Fatalf("%s NW identity broken at %d", name, m)
				}
			}
		}
		// At 0% return, the path that pays less interest has higher net worth.
		in.ReturnPct = 0
		z := fin.PayVsInvest(in)
		if z.Prepay.InterestPaid < z.Invest.InterestPaid && z.Difference > 1 {
			t.Fatalf("0%% return: prepay paid less interest but B ahead by %v", z.Difference)
		}
		// Prepay is never debt-free later than invest.
		if r.Invest.DebtFree && (!r.Prepay.DebtFree || r.Prepay.DebtFreeMonth > r.Invest.DebtFreeMonth) {
			t.Fatalf("prepay debt-free later than invest for %+v", in)
		}
	}
}

// M4: B−A is non-decreasing in the return (investing benefits more).
func TestQA_Inv_PayVsInvestDifferenceMonotoneInReturn(t *testing.T) {
	in := fin.DefaultPayVsInvestInput()
	prev := C(math.MinInt64)
	for r := -5.0; r <= 15.0; r += 0.5 {
		in.ReturnPct = r
		d := fin.PayVsInvest(in).Difference
		if d < prev {
			t.Fatalf("B−A fell at %v%%: %v < %v", r, d, prev)
		}
		prev = d
	}
	// Sensitivity strip matches direct runs.
	base := fin.PayVsInvest(fin.DefaultPayVsInvestInput())
	for _, s := range base.Sensitivity {
		in.ReturnPct = s.ReturnPct
		d := fin.PayVsInvest(in)
		if d.Prepay.Final != s.Prepay || d.Invest.Final != s.Invest {
			t.Errorf("sensitivity %v%% mismatch", s.ReturnPct)
		}
	}
}

// M6: closed form at 0% APY; more saving / higher APY never slower.
func TestQA_Inv_EmergencyClosedFormAndMonotone(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 32))
	for it := 0; it < 500; it++ {
		in := fin.EmergencyInput{
			Essentials: C(rng.Int64N(10_000_00) + 1), TargetMonths: 1 + rng.IntN(12),
			Savings: C(rng.Int64N(20_000_00)), MonthlySaving: C(rng.Int64N(2_000_00) + 1),
		}
		r := fin.EmergencyFund(in)
		gap := r.Target - in.Savings
		if gap <= 0 {
			wantEq(t, "already", r.AlreadyReached, true)
			continue
		}
		want := int((gap + in.MonthlySaving - 1) / in.MonthlySaving)
		if want <= 600 {
			wantEq(t, "months closed form", r.Goal.Months, want)
		} else {
			wantEq(t, "unreachable within 600", r.Goal.Reached, false)
		}
		in2 := in
		in2.APYPct = float64(rng.IntN(1000)) / 100
		r2 := fin.EmergencyFund(in2)
		if r.Goal.Reached && (!r2.Goal.Reached || r2.Goal.Months > r.Goal.Months) {
			t.Fatalf("APY made goal slower: %+v", in2)
		}
		for i := 1; i < len(r.Comparison); i++ {
			a, b := r.Comparison[i-1], r.Comparison[i]
			if a.Reached && (!b.Reached || b.Months > a.Months) {
				t.Fatalf("more saving slower in comparison: %+v", r.Comparison)
			}
		}
	}
}

// M3: missed match non-increasing in contribution; zero at or above cap.
func TestQA_Inv_MatchMonotone(t *testing.T) {
	prev := C(math.MaxInt64)
	for c := 0.0; c <= 12; c += 0.25 {
		m := fin.ComputeMatch(60_000_00, c, 100, 4)
		if m.Missed > prev {
			t.Fatalf("missed rose at %v%%", c)
		}
		prev = m.Missed
		if c >= 4 && m.Missed != 0 {
			t.Fatalf("missed %v at %v%% ≥ cap", m.Missed, c)
		}
		if m.Captured+m.Missed != m.Available {
			t.Fatalf("captured + missed != available at %v%%", c)
		}
	}
	// salary growth only increases the FV of missed match
	in := fin.DefaultMatchInput()
	a := fin.MatchCheck(in).FutureValueMissed
	in.SalaryGrowthPct = 3
	b := fin.MatchCheck(in)
	if b.FutureValueMissed <= a {
		t.Errorf("salary growth did not raise missed FV: %v ≤ %v", b.FutureValueMissed, a)
	}
	// month 13 contribution reflects the raised salary: 61,800 × 2% / 12 = 103
	wantEq(t, "month-13 missed", b.MissedGrowth.Contributions[13]-b.MissedGrowth.Contributions[12], C(103_00))
	wantEq(t, "month-12 missed", b.MissedGrowth.Contributions[12]-b.MissedGrowth.Contributions[11], C(100_00))
}

// ---------- cross-module consistency ----------

func TestQA_Cross_SnapshotMatchEqualsM3(t *testing.T) {
	rng := rand.New(rand.NewPCG(33, 34))
	for it := 0; it < 300; it++ {
		s := fin.DefaultSnapshotInput()
		s.Salary = C(rng.Int64N(300_000_00))
		s.ContributionPct = float64(rng.IntN(2000)) / 100
		s.MatchRatePct = float64(rng.IntN(200))
		s.MatchCapPct = float64(rng.IntN(1000)) / 100
		snap := fin.Snapshot(s)
		m := fin.MatchCheck(fin.MatchInput{Salary: s.Salary, ContributionPct: s.ContributionPct, MatchRatePct: s.MatchRatePct, MatchCapPct: s.MatchCapPct, Years: 40, ReturnPct: 7})
		if snap.MatchMissed != m.Now.Missed || snap.MatchCaptured != m.Now.Captured || snap.MatchMissedMonthly != m.MissedMonthly || snap.Over401kLimit != m.Over401kLimit {
			t.Fatalf("M1/M3 disagree for %+v: %v/%v vs %v/%v", s, snap.MatchMissed, snap.MatchMissedMonthly, m.Now.Missed, m.MissedMonthly)
		}
		// PRD formula, computed independently.
		avail := dollars(s.Salary.Dollars() * s.MatchCapPct / 100 * s.MatchRatePct / 100)
		capt := dollars(s.Salary.Dollars() * math.Min(s.ContributionPct, s.MatchCapPct) / 100 * s.MatchRatePct / 100)
		wantNear(t, "missed formula", snap.MatchMissed, avail-capt, 1)
	}
}

func TestQA_Cross_SnapshotDebtFreeEqualsM2Baseline(t *testing.T) {
	rng := rand.New(rand.NewPCG(35, 36))
	for it := 0; it < 200; it++ {
		s := fin.DefaultSnapshotInput()
		s.Debts = randDebts(rng, 8)
		snap := fin.Snapshot(s)
		p := fin.PlanPayoff(fin.PayoffInput{Debts: s.Debts, Extra: 0})
		if snap.DebtFree != p.Baseline.DebtFree || snap.DebtFreeMonth != p.Baseline.DebtFreeMonth {
			t.Fatalf("M1 %v/%d vs M2 baseline %v/%d", snap.DebtFree, snap.DebtFreeMonth, p.Baseline.DebtFree, p.Baseline.DebtFreeMonth)
		}
		var tot C
		var w float64
		for _, d := range s.Debts {
			tot += d.Balance
			w += d.Balance.Dollars() * d.APR
		}
		wantEq(t, "TotalDebt", snap.TotalDebt, tot)
		if math.Abs(snap.WeightedAPR-w/tot.Dollars()) > 1e-9 {
			t.Fatalf("WeightedAPR %v want %v", snap.WeightedAPR, w/tot.Dollars())
		}
	}
	wantEq(t, "default debt-free month", fin.Snapshot(fin.DefaultSnapshotInput()).DebtFreeMonth, 120)
}

func TestQA_Cross_DefaultsAgree(t *testing.T) {
	// M4 default minimum is the M7 10-year standard payment on $30k @ 6.39%.
	pv := fin.DefaultPayVsInvestInput()
	wantEq(t, "M4 min == M7 standard", pv.Debt.MinPayment, fin.StandardPayment(pv.Debt.Balance, pv.Debt.APR, 120))
	// M6 default essentials == M1 essentials; M6 coverage == M1 emergency months.
	snap := fin.Snapshot(fin.DefaultSnapshotInput())
	em := fin.EmergencyFund(fin.DefaultEmergencyInput())
	wantEq(t, "essentials", em.Input.Essentials, snap.Essentials)
	wantEq(t, "savings", em.Input.Savings, snap.Input.Cash)
	wantEq(t, "coverage", em.CoverageMonths, snap.EmergencyMonths)
	// M1 step 5 status == M6 AlreadyReached for the same numbers.
	wantEq(t, "step5 vs M6", snap.Ladder[4].Status == fin.StepDone, em.AlreadyReached)
	// M4 path B on the target debt equals M2 baseline of that one debt.
	b := fin.SimulateBaseline([]fin.Debt{pv.Debt})
	r := fin.PayVsInvest(pv)
	wantEq(t, "M4 B debt-free == M2 baseline", r.Invest.DebtFreeMonth, b.DebtFreeMonth)
	wantEq(t, "M4 B interest == M2 baseline", r.Invest.InterestPaid, b.TotalInterest)
	// M4 path A debt-free == M2 plan with the same extra.
	p := fin.SimulatePlan([]fin.Debt{pv.Debt}, pv.Extra, fin.Avalanche, 0, 1)
	wantEq(t, "M4 A debt-free == M2 plan", r.Prepay.DebtFreeMonth, p.DebtFreeMonth)
	wantEq(t, "M4 A interest == M2 plan", r.Prepay.InterestPaid, p.TotalInterest)
	// M5 FutureValue helper agrees with CostOfWaiting.
	w := fin.CostOfWaiting(fin.DefaultWaitInput())
	wantNear(t, "FutureValue vs M5", fin.FutureValue(0, 300_00, 7, 480), w.FVNow, 1)
}

// Ladder step 2 uses max($1,000, 1 month essentials); step 4 the APR cutoff.
func TestQA_Ladder(t *testing.T) {
	s := fin.DefaultSnapshotInput()
	s.Cash = 2_300_00
	r := fin.Snapshot(s)
	wantEq(t, "step2 at exactly 1 month", r.Ladder[1].Status, fin.StepDone)
	s.Rent, s.OtherEssentials, s.Cash = 300_00, 200_00, 999_99
	wantEq(t, "step2 $1,000 floor", fin.Snapshot(s).Ladder[1].Status, fin.StepTodo)
	s.Cash = 1_000_00
	wantEq(t, "step2 at $1,000", fin.Snapshot(s).Ladder[1].Status, fin.StepDone)

	s = fin.DefaultSnapshotInput()
	s.Debts = []fin.Debt{{Type: fin.DebtAuto, Balance: 1_000_00, APR: 8.0, MinPayment: 100_00}}
	wantEq(t, "APR exactly 8% is high-interest", fin.Snapshot(s).Ladder[3].Status, fin.StepTodo)
	s.Debts[0].APR = 7.99
	wantEq(t, "7.99% is not", fin.Snapshot(s).Ladder[3].Status, fin.StepDone)
	s.HighInterestAPR = 5
	wantEq(t, "configurable threshold", fin.Snapshot(s).Ladder[3].Status, fin.StepTodo)

	// all done except step 6 → NextStep 6
	s = fin.DefaultSnapshotInput()
	s.Debts = nil
	s.ContributionPct = 4
	s.Cash = 100_000_00
	r = fin.Snapshot(s)
	wantEq(t, "NextStep when all done", r.NextStep, 6)
	wantEq(t, "step6 ongoing", r.Ladder[5].Status, fin.StepOngoing)
}

func TestQA_PaycheckSlicesSumToWhole(t *testing.T) {
	for _, th := range []C{3_900_00, 2_500_00, 0, 100_000_00} {
		s := fin.DefaultSnapshotInput()
		s.TakeHome = th
		r := fin.Snapshot(s)
		var share float64
		for _, p := range r.Paycheck {
			if p.Amount < 0 || p.Share < 0 {
				t.Fatalf("negative slice %+v", p)
			}
			share += p.Share
		}
		if math.Abs(share-1) > 1e-9 {
			t.Errorf("take-home %v: shares sum to %v", th, share)
		}
	}
}
