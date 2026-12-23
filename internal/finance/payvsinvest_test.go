package finance

import (
	"math"
	"testing"
)

func TestPayVsInvestPRD(t *testing.T) {
	tests := []struct {
		name              string
		ret               float64
		wantA, wantB      Cents
		wantDiff          Cents
		leader            Leader
		small             bool
		wantPrepayPayoffM int
	}{
		{"AC4.1 7%", 7, 33_785_00, 34_211_00, 426_00, LeaderInvest, true, 67},
		{"AC4.2 4%", 4, 31_655_00, 29_340_00, -2_315_00, LeaderPrepay, false, 67},
		{"AC4.3 10%", 10, 36_040_00, 39_973_00, 3_933_00, LeaderInvest, false, 67},
	}
	for _, tt := range tests {
		in := DefaultPayVsInvestInput()
		in.ReturnPct = tt.ret
		r := PayVsInvest(in)
		near(t, tt.name+" A", r.Prepay.Final, tt.wantA, 10_00)
		near(t, tt.name+" B", r.Invest.Final, tt.wantB, 10_00)
		near(t, tt.name+" diff", r.Difference, tt.wantDiff, 20_00)
		eq(t, tt.name+" leader", r.Leader, tt.leader)
		eq(t, tt.name+" small", r.SmallDifference, tt.small)
		eq(t, tt.name+" A debt-free month", r.Prepay.DebtFreeMonth, tt.wantPrepayPayoffM)
		eq(t, tt.name+" B debt-free month", r.Invest.DebtFreeMonth, 120)
		eq(t, tt.name+" outflow", r.Outflow, Cents(538_97))
		eq(t, tt.name+" series len", len(r.Prepay.NetWorth), 121)
		eq(t, tt.name+" A debt at payoff", r.Prepay.Debt[67], Cents(0))
	}
}

func TestPayVsInvestBreakEven(t *testing.T) {
	// AC4.4: break-even between 6.39% and 7.0%, slightly above the APR.
	r := PayVsInvest(DefaultPayVsInvestInput())
	if !r.BreakEven.Found || r.BreakEven.RatePct <= 6.39 || r.BreakEven.RatePct >= 7.0 {
		t.Errorf("AC4.4 break-even = %+v", r.BreakEven)
	}
	// Equal at the break-even (within a few dollars, given 0.01% precision).
	a, b := horizonNetWorths(r.Input, r.BreakEven.RatePct)
	near(t, "AC4.4 equal at break-even", a, b, 5_00)

	// AC4.5: a 22.83% card — prepaying wins at every strip return, break-even "> 20%".
	in := DefaultPayVsInvestInput()
	in.Debt = Debt{Type: DebtCard, Balance: 4_000_00, APR: 22.83, MinPayment: 120_00}
	r = PayVsInvest(in)
	eq(t, "AC4.5 AboveMax", r.BreakEven.AboveMax, true)
	eq(t, "AC4.5 Found", r.BreakEven.Found, false)
	eq(t, "AC4.5 leader", r.Leader, LeaderPrepay)
	eq(t, "AC4.5 strip points", len(r.Sensitivity), 4)
	for _, p := range r.Sensitivity {
		if p.Difference >= 0 {
			t.Errorf("AC4.5: at %v%% invest leads by %v", p.ReturnPct, p.Difference)
		}
	}

	// Zero-APR debt: investing wins at any positive return; break-even near 0%.
	in = DefaultPayVsInvestInput()
	in.Debt.APR = 0
	r = PayVsInvest(in)
	if !r.BreakEven.Found || math.Abs(r.BreakEven.RatePct) > 0.05 {
		t.Errorf("zero-APR break-even = %+v", r.BreakEven)
	}
}

func TestPayVsInvestSensitivity(t *testing.T) {
	r := PayVsInvest(DefaultPayVsInvestInput())
	want := []float64{3, 5, 7, 9}
	for i, p := range r.Sensitivity {
		eq(t, "return", p.ReturnPct, want[i])
		eq(t, "diff", p.Difference, p.Invest-p.Prepay)
		if i > 0 && p.Difference <= r.Sensitivity[i-1].Difference {
			t.Errorf("difference should rise with return: %v", r.Sensitivity)
		}
	}
	near(t, "7% point matches headline", r.Sensitivity[2].Difference, r.Difference, 0)
}

func TestPayVsInvestEdgeCases(t *testing.T) {
	t.Run("AC4.6 extra 0: identical lines", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.Extra = 0
		r := PayVsInvest(in)
		eq(t, "NoExtra", r.NoExtra, true)
		eq(t, "Difference", r.Difference, Cents(0))
		eq(t, "Leader", r.Leader, LeaderTie)
		eq(t, "BreakEven", r.BreakEven, BreakEven{NotApplicable: true})
		for m := range r.Prepay.NetWorth {
			if r.Prepay.NetWorth[m] != r.Invest.NetWorth[m] {
				t.Fatalf("month %d differs", m)
			}
		}
	})
	t.Run("zero balance: both invest everything", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.Debt.Balance, in.Debt.MinPayment = 0, 0
		r := PayVsInvest(in)
		eq(t, "DebtFree", r.Prepay.DebtFree && r.Invest.DebtFree, true)
		eq(t, "Difference", r.Difference, Cents(0))
		eq(t, "A final", r.Prepay.Final, FutureValue(0, 200_00, 7, 120))
	})
	t.Run("minimum below interest", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.Debt.MinPayment = 100_00 // first-month interest is $159.75
		r := PayVsInvest(in)
		eq(t, "MinNeverPaysOff", r.MinNeverPaysOff, true)
		eq(t, "B never debt-free", r.Invest.DebtFree, false)
		if r.Invest.Debt[120] <= 30_000_00 {
			t.Errorf("B debt should grow: %v", r.Invest.Debt[120])
		}
	})
	t.Run("lead changes detected", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.Months = 600
		in.ReturnPct = 6.6
		r := PayVsInvest(in)
		for _, m := range r.LeadChanges {
			if m < 1 || m > 600 {
				t.Errorf("lead change month %d out of range", m)
			}
		}
	})
	t.Run("payment at horizon month 12", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.Months = 1
		r := PayVsInvest(in)
		eq(t, "clamped to 12", r.Input.Months, 12)
		eq(t, "len", len(r.Prepay.NetWorth), 13)
	})
	t.Run("negative return", func(t *testing.T) {
		in := DefaultPayVsInvestInput()
		in.ReturnPct = -5
		r := PayVsInvest(in)
		eq(t, "prepay ahead", r.Leader, LeaderPrepay)
	})
	t.Run("extreme inputs bounded", func(t *testing.T) {
		in := PayVsInvestInput{
			Debt:  Debt{Balance: MaxCents, APR: math.Inf(1), MinPayment: MaxCents},
			Extra: MaxCents, Months: math.MaxInt, ReturnPct: math.NaN(),
		}
		r := PayVsInvest(in)
		eq(t, "months", r.Input.Months, MaxMonths)
		eq(t, "len", len(r.Invest.NetWorth), MaxMonths+1)
		if len(r.Adjustments) < 4 {
			t.Errorf("expected adjustments, got %v", r.Adjustments)
		}
	})
}

func TestPayVsInvestInputClamp(t *testing.T) {
	in := DefaultPayVsInvestInput()
	eq(t, "defaults clean", len(in.Clamp()), 0)
	in = PayVsInvestInput{Debt: Debt{Type: DebtStudent, APR: 50}, Extra: -1, Months: 601, ReturnPct: 16}
	adj := in.Clamp()
	for _, f := range []string{"debt.apr", "extra", "months", "ret"} {
		if !hasAdj(adj, f) {
			t.Errorf("missing %q in %v", f, adj)
		}
	}
}

func TestPayVsInvestNoDebt(t *testing.T) {
	// DEFECT-3: no debt → identical paths → no break-even.
	in := DefaultPayVsInvestInput()
	in.Debt = Debt{Balance: 0, APR: 6.39}
	r := PayVsInvest(in)
	eq(t, "NoDebt", r.NoDebt, true)
	eq(t, "BreakEven", r.BreakEven, BreakEven{NotApplicable: true})
	eq(t, "default has debt", PayVsInvest(DefaultPayVsInvestInput()).NoDebt, false)
}
