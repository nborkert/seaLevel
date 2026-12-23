package finance

import (
	"math"
	"testing"
)

func TestEmergencyFundPRD(t *testing.T) {
	tests := []struct {
		name        string
		in          EmergencyInput
		target      Cents
		reached     bool
		months      int
		coverage    float64
		already     bool
		wantSeriesN int
	}{
		{"AC6.1", EmergencyInput{Essentials: 2_500_00, TargetMonths: 3, Savings: 1_000_00, MonthlySaving: 250_00}, 7_500_00, true, 26, 0.4, false, 26},
		{"AC6.2 M1 defaults", DefaultEmergencyInput(), 6_900_00, true, 24, 1000.0 / 2300, false, 24},
		{"AC6.3 already at target", EmergencyInput{Essentials: 2_300_00, TargetMonths: 3, Savings: 6_900_00, MonthlySaving: 250_00}, 6_900_00, true, 0, 3, true, 12},
		{"AC6.4 $0/month not reached", EmergencyInput{Essentials: 2_300_00, TargetMonths: 3, Savings: 1_000_00}, 6_900_00, false, 0, 1000.0 / 2300, false, 60},
		{"$0/month with APY is still not reached (PRD rule)", EmergencyInput{Essentials: 2_300_00, TargetMonths: 3, Savings: 6_000_00, APYPct: 10}, 6_900_00, false, 0, 6000.0 / 2300, false, 60},
		{"APY shortens the wait", EmergencyInput{Essentials: 2_500_00, TargetMonths: 3, Savings: 1_000_00, MonthlySaving: 250_00, APYPct: 10}, 7_500_00, true, 24, 0.4, false, 24},
		{"zero essentials", EmergencyInput{TargetMonths: 3, Savings: 0}, 0, true, 0, 0, true, 12},
		{"12-month target, tiny saving beyond cap", EmergencyInput{Essentials: 40_000_00, TargetMonths: 12, MonthlySaving: 1}, 480_000_00, false, 0, 0, false, 60},
	}
	for _, tt := range tests {
		r := EmergencyFund(tt.in)
		eq(t, tt.name+" Target", r.Target, tt.target)
		eq(t, tt.name+" Reached", r.Goal.Reached, tt.reached)
		eq(t, tt.name+" Months", r.Goal.Months, tt.months)
		eq(t, tt.name+" AlreadyReached", r.AlreadyReached, tt.already)
		if math.Abs(r.CoverageMonths-tt.coverage) > 1e-9 {
			t.Errorf("%s CoverageMonths = %v, want %v", tt.name, r.CoverageMonths, tt.coverage)
		}
		eq(t, tt.name+" series len", len(r.Balance), tt.wantSeriesN+1)
		if tt.reached && tt.months > 0 {
			if r.Balance[tt.months] < r.Target || r.Balance[tt.months-1] >= r.Target {
				t.Errorf("%s: goal month %d not the first at target", tt.name, tt.months)
			}
		}
	}
}

func TestEmergencyFundCharts(t *testing.T) {
	r := EmergencyFund(DefaultEmergencyInput())
	eq(t, "guides", len(r.Guides), 3)
	eq(t, "guide 1", r.Guides[0], EmergencyGuide{1, 2_300_00})
	eq(t, "guide 6", r.Guides[2], EmergencyGuide{6, 13_800_00})
	want := []int{59, 24, 12} // ceil(5900/100), ceil(5900/250), ceil(5900/500)
	for i, g := range r.Comparison {
		eq(t, "comparison months", g.Months, want[i])
		eq(t, "comparison saving", g.MonthlySaving, EmergencyComparisonSavings[i])
	}
	eq(t, "AC6.1 coverage 0.4 shown", math.Round(EmergencyFund(EmergencyInput{Essentials: 2_500_00, TargetMonths: 3, Savings: 1_000_00}).CoverageMonths*10)/10, 0.4)
}

func TestEmergencyInputClamp(t *testing.T) {
	in := DefaultEmergencyInput()
	eq(t, "defaults clean", len(in.Clamp()), 0)
	in = EmergencyInput{Essentials: -1, TargetMonths: 0, Savings: MaxBalance + 1, MonthlySaving: MaxMonthlySaving + 1, APYPct: math.NaN()}
	adj := in.Clamp()
	for _, f := range []string{"ess", "efm", "cash", "save", "apy"} {
		if !hasAdj(adj, f) {
			t.Errorf("missing %q in %v", f, adj)
		}
	}
	eq(t, "months", in.TargetMonths, 1)
	eq(t, "apy", in.APYPct, 0.0)
}
