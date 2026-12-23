package finance

import (
	"math"
	"testing"
)

func TestComputeMatch(t *testing.T) {
	tests := []struct {
		name                                      string
		salary                                    Cents
		c, rate, cap                              float64
		employee, captured, available, wantMissed Cents
	}{
		{"AC3.1 2% of 100% to 4%", 60_000_00, 2, 100, 4, 1_200_00, 1_200_00, 2_400_00, 1_200_00},
		{"AC3.3 6% above cap", 60_000_00, 6, 100, 4, 3_600_00, 2_400_00, 2_400_00, 0},
		{"AC3.4 50% to 6%, contribute 3%", 60_000_00, 3, 50, 6, 1_800_00, 900_00, 1_800_00, 900_00},
		{"zero salary", 0, 5, 100, 4, 0, 0, 0, 0},
		{"no match offered", 60_000_00, 5, 0, 4, 3_000_00, 0, 0, 0},
		{"200% match", 50_000_00, 3, 200, 3, 1_500_00, 3_000_00, 3_000_00, 0},
		{"clamped inputs", MaxSalary * 2, 150, 300, 30, MaxSalary, MaxSalary * 25 / 100 * 2, MaxSalary * 25 / 100 * 2, 0},
		{"NaN inputs", 60_000_00, math.NaN(), math.NaN(), math.NaN(), 0, 0, 0, 0},
	}
	for _, tt := range tests {
		m := ComputeMatch(tt.salary, tt.c, tt.rate, tt.cap)
		eq(t, tt.name+" Employee", m.Employee, tt.employee)
		eq(t, tt.name+" Captured", m.Captured, tt.captured)
		eq(t, tt.name+" Available", m.Available, tt.available)
		eq(t, tt.name+" Missed", m.Missed, tt.wantMissed)
	}
}

func TestMatchCheckPRD(t *testing.T) {
	tests := []struct {
		name  string
		mod   func(*MatchInput)
		check func(t *testing.T, r MatchResult)
	}{
		{"AC3.1", nil, func(t *testing.T, r MatchResult) {
			eq(t, "match", r.Now.Captured, Cents(1_200_00))
			eq(t, "missed/yr", r.Now.Missed, Cents(1_200_00))
			eq(t, "missed/mo", r.MissedMonthly, Cents(100_00))
			eq(t, "ContributeTo", r.ContributeTo, 4.0)
			eq(t, "FullMatch", r.FullMatch, false)
			eq(t, "AtCap match", r.AtCap.Captured, Cents(2_400_00))
			// (4% − 2%) × 60,000 / 12 × (1 − 0.22) = $78.00
			eq(t, "TakeHomeChangeMonthly", r.TakeHomeChangeMonthly, Cents(78_00))
		}},
		{"AC3.2 FV of missed match 40y @7%", nil, func(t *testing.T, r MatchResult) {
			near(t, "FutureValueMissed", r.FutureValueMissed, 247_154_00, 25_00)
			eq(t, "TotalMissed", r.TotalMissed, Cents(48_000_00))
			eq(t, "series len", len(r.MissedGrowth.Balance), 481)
			eq(t, "contrib month 12", r.MissedGrowth.Contributions[12], Cents(1_200_00))
			nonNeg(t, "Balance", r.MissedGrowth.Balance)
		}},
		{"AC3.3 contribution 6%", func(in *MatchInput) { in.ContributionPct = 6 }, func(t *testing.T, r MatchResult) {
			eq(t, "missed", r.Now.Missed, Cents(0))
			eq(t, "FullMatch", r.FullMatch, true)
			eq(t, "MarkerOnFlat", r.MarkerOnFlat, true)
			eq(t, "TakeHomeChange", r.TakeHomeChangeMonthly, Cents(0))
			eq(t, "FV", r.FutureValueMissed, Cents(0))
		}},
		{"AC3.4", func(in *MatchInput) { in.MatchRatePct, in.MatchCapPct, in.ContributionPct = 50, 6, 3 }, func(t *testing.T, r MatchResult) {
			eq(t, "match", r.Now.Captured, Cents(900_00))
			eq(t, "missed", r.Now.Missed, Cents(900_00))
		}},
		{"AC3.5 deferral over limit", func(in *MatchInput) { in.Salary = 300_000_00; in.ContributionPct = 9 }, func(t *testing.T, r MatchResult) {
			eq(t, "Over401kLimit", r.Over401kLimit, true)
			eq(t, "Limit", r.Limit401k, Cents(24_500_00))
		}},
		{"at exactly the limit is fine", func(in *MatchInput) { in.Salary = 245_000_00; in.ContributionPct = 10 }, func(t *testing.T, r MatchResult) {
			eq(t, "Over401kLimit", r.Over401kLimit, false)
		}},
		{"match curve rises then flattens", nil, func(t *testing.T, r MatchResult) {
			eq(t, "points", len(r.Curve), 21)
			eq(t, "at 0%", r.Curve[0].MatchAnnual, Cents(0))
			eq(t, "at 4%", r.Curve[8].MatchAnnual, Cents(2_400_00))
			eq(t, "at 10%", r.Curve[20].MatchAnnual, Cents(2_400_00))
			eq(t, "marker", r.CurveMarker, CurvePoint{2, 1_200_00})
			eq(t, "MarkerOnFlat", r.MarkerOnFlat, false)
		}},
		{"salary growth raises missed match yearly", func(in *MatchInput) { in.SalaryGrowthPct = 3; in.Years = 2 }, func(t *testing.T, r MatchResult) {
			// year 1 $100/mo, year 2 $103/mo
			eq(t, "TotalMissed", r.TotalMissed, Cents(12*100_00+12*103_00))
		}},
		{"zero return", func(in *MatchInput) { in.ReturnPct = 0 }, func(t *testing.T, r MatchResult) {
			eq(t, "FV == contributions", r.FutureValueMissed, r.TotalMissed)
		}},
		{"one year minimum", func(in *MatchInput) { in.Years = 0 }, func(t *testing.T, r MatchResult) {
			eq(t, "Years", r.Input.Years, 1)
			eq(t, "adjusted", hasAdj(r.Adjustments, "years"), true)
		}},
		{"huge inputs stay finite", func(in *MatchInput) {
			*in = MatchInput{Salary: MaxCents, ContributionPct: math.Inf(1), MatchRatePct: 1e9, MatchCapPct: 1e9, Years: 1e6, ReturnPct: 1e9, SalaryGrowthPct: 1e9}
		}, func(t *testing.T, r MatchResult) {
			eq(t, "months", len(r.MissedGrowth.Balance), MaxYears*12+1)
			nonNeg(t, "Balance", r.MissedGrowth.Balance)
			if r.FutureValueMissed <= 0 || r.FutureValueMissed > MaxCents {
				t.Errorf("FV out of range: %v", r.FutureValueMissed)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := DefaultMatchInput()
			if tt.mod != nil {
				tt.mod(&in)
			}
			tt.check(t, MatchCheck(in))
		})
	}
}

func TestMatchInputClamp(t *testing.T) {
	in := MatchInput{Salary: -1, ContributionPct: -1, MatchRatePct: 201, MatchCapPct: 26, Years: 51, ReturnPct: math.NaN(), SalaryGrowthPct: 11}
	adj := in.Clamp()
	for _, f := range []string{"sal", "k401", "mr", "mc", "years", "ret", "sg"} {
		if !hasAdj(adj, f) {
			t.Errorf("missing %q in %v", f, adj)
		}
	}
	eq(t, "ret default", in.ReturnPct, DefaultReturnPct)
	d := DefaultMatchInput()
	eq(t, "defaults clean", len(d.Clamp()), 0)
}

func TestGrowthFinalEmpty(t *testing.T) {
	b, c := Growth{}.Final()
	eq(t, "balance", b, Cents(0))
	eq(t, "contrib", c, Cents(0))
}
