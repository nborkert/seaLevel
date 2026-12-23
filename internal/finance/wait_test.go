package finance

import (
	"math"
	"testing"
)

func TestCostOfWaitingPRD(t *testing.T) {
	r := CostOfWaiting(DefaultWaitInput())
	// AC5.1
	near(t, "AC5.1 FVNow", r.FVNow, 741_463_00, 75_00)
	near(t, "AC5.1 FVLater", r.FVLater, 513_424_00, 75_00)
	near(t, "AC5.1 Cost", r.CostOfWaiting, 228_039_00, 75_00)
	eq(t, "AC5.1 ContribNow", r.ContribNow, Cents(144_000_00))
	eq(t, "AC5.1 ContribLater", r.ContribLater, Cents(126_000_00))
	eq(t, "AC5.1 contribution gap", r.ContribNow-r.ContribLater, Cents(18_000_00))
	eq(t, "growth = FV − contrib", r.GrowthNow, r.FVNow-r.ContribNow)
	eq(t, "Months", r.Months, 480)
	eq(t, "series len", len(r.Now.Balance), 481)
	eq(t, "later flat during delay", r.Later.Balance[60], Cents(0))

	// AC5.2: today's dollars at 3%.
	near(t, "AC5.2 real FVNow", Deflate(r.FVNow, 3, r.Months), 227_300_00, 25_00)
	real := RealSeries(r.Now.Balance, 3)
	near(t, "AC5.2 real series end", real[480], 227_300_00, 25_00)

	// AC5.5: catch-up > $300 and it reproduces FV(now) (±$100).
	if r.CatchUpMonthly <= 300_00 || !r.CatchUpPossible {
		t.Errorf("AC5.5 catch-up = %v (possible=%v)", r.CatchUpMonthly, r.CatchUpPossible)
	}
	in := DefaultWaitInput()
	in.Monthly = r.CatchUpMonthly
	near(t, "AC5.5 catch-up FV", CostOfWaiting(in).FVLater, r.FVNow, 100_00)

	// Delay small multiple. Total cost rises with every year of delay, but
	// with a fixed target age the marginal cost of each extra year FALLS
	// (the first year is the most expensive) — contrary to the PRD §5.5
	// chart-3 insight wording; reported as a PRD discrepancy.
	eq(t, "delay points", len(r.DelayCurve), 5)
	eq(t, "delay 0 cost", r.DelayCurve[0].Cost, Cents(0))
	eq(t, "delay 5 matches", r.DelayCurve[3].FinalBalance, r.FVLater)
	perYear := func(i int) float64 {
		a, b := r.DelayCurve[i-1], r.DelayCurve[i]
		return float64(b.Cost-a.Cost) / float64(b.DelayYears-a.DelayYears)
	}
	for i := 1; i < len(r.DelayCurve); i++ {
		if r.DelayCurve[i].Cost <= r.DelayCurve[i-1].Cost {
			t.Errorf("total cost should rise with delay: %v", r.DelayCurve)
		}
		if i >= 2 && perYear(i) >= perYear(i-1) {
			t.Errorf("marginal cost per delay year should fall: %v", r.DelayCurve)
		}
	}
}

func TestCostOfWaitingCases(t *testing.T) {
	tests := []struct {
		name  string
		in    WaitInput
		check func(t *testing.T, r WaitResult)
	}{
		{"AC5.3 $100/mo 12 months 0%", WaitInput{Monthly: 100_00, CurrentAge: 30, TargetAge: 31, ReturnPct: 0}, func(t *testing.T, r WaitResult) {
			eq(t, "FV", r.FVNow, Cents(1_200_00))
		}},
		{"AC5.3 $100/mo 12 months 7%", WaitInput{Monthly: 100_00, CurrentAge: 30, TargetAge: 31, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "FV", r.FVNow, Cents(1_238_03))
		}},
		{"AC5.4 delay 0: curves coincide", WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: 65, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "cost", r.CostOfWaiting, Cents(0))
			for m := range r.Now.Balance {
				if r.Now.Balance[m] != r.Later.Balance[m] {
					t.Fatalf("month %d differs", m)
				}
			}
			eq(t, "catch-up = monthly", r.CatchUpMonthly, Cents(300_00))
		}},
		{"start balance grows during delay", WaitInput{Monthly: 0, CurrentAge: 25, TargetAge: 35, DelayYears: 5, ReturnPct: 7, StartBalance: 1_000_00}, func(t *testing.T, r WaitResult) {
			near(t, "FVLater", r.FVLater, FutureValue(1_000_00, 0, 7, 120), 1)
			eq(t, "cost", r.CostOfWaiting, Cents(0))
			eq(t, "catch-up", r.CatchUpMonthly, Cents(0))
		}},
		{"delay equals horizon: no catch-up", WaitInput{Monthly: 300_00, CurrentAge: 60, TargetAge: 65, DelayYears: 5, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "FVLater", r.FVLater, Cents(0))
			eq(t, "possible", r.CatchUpPossible, false)
			eq(t, "delay points ≤ 5y", len(r.DelayCurve), 4)
		}},
		{"target before current age", WaitInput{Monthly: 300_00, CurrentAge: 40, TargetAge: 30, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "target", r.Input.TargetAge, 41)
			eq(t, "adjusted", hasAdj(r.Adjustments, "target"), true)
		}},
		{"horizon capped at 50 years", WaitInput{Monthly: 300_00, CurrentAge: 18, TargetAge: 80, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "target", r.Input.TargetAge, 68)
			eq(t, "months", r.Months, MaxMonths)
		}},
		{"delay beyond horizon", WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: 35, DelayYears: 20, ReturnPct: 7}, func(t *testing.T, r WaitResult) {
			eq(t, "delay", r.Input.DelayYears, 10)
		}},
		{"negative return", WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: 65, DelayYears: 5, ReturnPct: -5}, func(t *testing.T, r WaitResult) {
			if r.FVNow <= 0 || r.FVNow >= r.ContribNow {
				t.Errorf("FVNow = %v", r.FVNow)
			}
			if r.CatchUpMonthly <= 300_00 {
				t.Errorf("catch-up = %v", r.CatchUpMonthly)
			}
		}},
		{"garbage input bounded", WaitInput{Monthly: -1, CurrentAge: -100, TargetAge: math.MaxInt, DelayYears: -3, ReturnPct: math.Inf(-1), StartBalance: MaxCents}, func(t *testing.T, r WaitResult) {
			eq(t, "age", r.Input.CurrentAge, MinCurrentAge)
			eq(t, "delay", r.Input.DelayYears, 0)
			eq(t, "ret", r.Input.ReturnPct, DefaultReturnPct)
			if r.Months <= 0 || r.Months > MaxMonths {
				t.Errorf("months %d", r.Months)
			}
			nonNeg(t, "Now", r.Now.Balance)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { tt.check(t, CostOfWaiting(tt.in)) })
	}
}

func TestWaitInputClamp(t *testing.T) {
	in := DefaultWaitInput()
	eq(t, "defaults clean", len(in.Clamp()), 0)
	in = WaitInput{Monthly: MaxMonthlyInvestment + 1, CurrentAge: 71, TargetAge: 90, DelayYears: 31, ReturnPct: 20, StartBalance: -1}
	adj := in.Clamp()
	for _, f := range []string{"amt", "age", "target", "delay", "ret", "start"} {
		if !hasAdj(adj, f) {
			t.Errorf("missing %q in %v", f, adj)
		}
	}
	eq(t, "target", in.TargetAge, 80)
	eq(t, "delay", in.DelayYears, 10)
}

func TestCatchUpNothingToCatchUp(t *testing.T) {
	// DEFECT-2: $0/month with a start balance → cost $0 → catch-up $0.
	r := CostOfWaiting(WaitInput{Monthly: 0, CurrentAge: 25, TargetAge: 65, DelayYears: 5, ReturnPct: -5, StartBalance: 550_041_40})
	eq(t, "cost", r.CostOfWaiting, Cents(0))
	eq(t, "catch-up", r.CatchUpMonthly, Cents(0))
	eq(t, "possible", r.CatchUpPossible, true)
}
