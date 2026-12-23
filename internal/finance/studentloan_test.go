package finance

import (
	"math"
	"testing"
)

func TestStandardPayment(t *testing.T) {
	tests := []struct {
		name   string
		p      Cents
		apr    float64
		months int
		want   Cents
	}{
		{"AC7.1 $30,000", 30_000_00, 6.39, 120, 338_97},
		{"AC7.1 $36,000", 36_000_00, 6.39, 120, 406_76},
		{"M1 default loan ≈ $225.98", 20_000_00, 6.39, 120, 225_98},
		{"zero rate", 12_000_00, 0, 120, 100_00},
		{"zero balance", 0, 6.39, 120, 0},
		{"months clamped to 1", 1_000_00, 0, 0, 1_000_00},
		{"NaN APR treated as 0", 12_000_00, math.NaN(), 120, 100_00},
	}
	for _, tt := range tests {
		eq(t, tt.name, StandardPayment(tt.p, tt.apr, tt.months), tt.want)
	}
}

func TestRAPPayment(t *testing.T) {
	tests := []struct {
		name    string
		agi     Cents
		deps    int
		want    Cents
		wantPct int
	}{
		{"AC7.2 $60,000", 60_000_00, 0, 250_00, 5},
		{"AC7.3 $45,000, 1 dependent", 45_000_00, 1, 100_00, 4},
		{"AC7.4 $8,000", 8_000_00, 0, 10_00, 0},
		{"AC7.4 $25,000, 2 dependents", 25_000_00, 2, 10_00, 2},
		{"tier floor $10,000", 10_000_00, 0, 10_00, 0},
		{"$10,000.01 → 1%", 10_000_01, 0, 10_00, 1}, // 1% of 10,000.01 /12 = 8.33 → $10 floor
		{"$20,000 → 1%", 20_000_00, 0, 16_67, 1},
		{"$20,000.01 → 2%", 20_000_01, 0, 33_33, 2},
		{"$100,000 → 9%", 100_000_00, 0, 750_00, 9},
		{"$100,001 → 10%", 100_001_00, 0, 833_34, 10},
		{"$1M → 10%", 1_000_000_00, 0, 8_333_33, 10},
		{"zero AGI", 0, 0, 10_00, 0},
		{"negative AGI and deps", -5, -2, 10_00, 0},
		{"10 dependents", 60_000_00, 10, 10_00, 5},
		{"deps clamped to 10", 60_000_00, 99, 10_00, 5},
	}
	for _, tt := range tests {
		got, pct := RAP2026.Payment(tt.agi, tt.deps)
		eq(t, tt.name+" payment", got, tt.want)
		eq(t, tt.name+" pct", pct, tt.wantPct)
	}
	eq(t, "zero tier width safe", RAPRules{}.RAPTierPct(50_000_00), 0)
}

func TestCompareLoanPlans(t *testing.T) {
	tests := []struct {
		name  string
		in    LoanPlanInput
		check func(t *testing.T, r LoanPlanResult)
	}{
		{"defaults", DefaultLoanPlanInput(), func(t *testing.T, r LoanPlanResult) {
			eq(t, "standard", r.Standard.FirstPayment, Cents(338_97))
			eq(t, "standard paid off", r.Standard.PayoffMonth, 120)
			eq(t, "RAP first", r.RAP.FirstPayment, Cents(250_00))
			eq(t, "RAP tier", r.RAP.TierPct, 5)
			// Year 2 AGI $61,800 crosses into the 6% tier: 61,800 × 6% / 12.
			eq(t, "RAP month 13 grows with income", r.RAP.Payment[13], Cents(309_00))
			eq(t, "RAP month 12", r.RAP.Payment[12], Cents(250_00))
			eq(t, "RAP paid off", r.RAP.PaidOff, true)
			if r.RAP.TotalPaid <= r.Standard.TotalPaid {
				t.Errorf("RAP total %v should exceed standard %v", r.RAP.TotalPaid, r.Standard.TotalPaid)
			}
			eq(t, "standard conservation", r.Standard.TotalPaid, 30_000_00+r.Standard.TotalInterest)
			eq(t, "rules source", r.Rules.SourceURL != "" && r.Rules.LastVerified != "", true)
		}},
		{"low income, no waiver: balance grows (PRD §9.1)", LoanPlanInput{Balance: 30_000_00, APR: 6.39, AGI: 8_000_00}, func(t *testing.T, r LoanPlanResult) {
			eq(t, "first", r.RAP.FirstPayment, Cents(10_00))
			eq(t, "not paid", r.RAP.PaidOff, false)
			eq(t, "term", len(r.RAP.Payment), 361)
			if r.RAP.Remaining <= 30_000_00 {
				t.Errorf("remaining %v should exceed starting balance", r.RAP.Remaining)
			}
			eq(t, "no waiver", r.RAP.InterestWaived, Cents(0))
		}},
		{"low income, waiver on: balance never grows", LoanPlanInput{Balance: 30_000_00, APR: 6.39, AGI: 8_000_00, WaiveUnpaidInterest: true}, func(t *testing.T, r LoanPlanResult) {
			for m, b := range r.RAP.Balance {
				if b > 30_000_00 {
					t.Fatalf("month %d balance %v grew", m, b)
				}
			}
			if r.RAP.InterestWaived <= 0 {
				t.Error("expected waived interest")
			}
		}},
		{"zero balance", LoanPlanInput{AGI: 60_000_00}, func(t *testing.T, r LoanPlanResult) {
			eq(t, "std paid", r.Standard.PaidOff, true)
			eq(t, "rap paid", r.RAP.PaidOff, true)
			eq(t, "std payment", r.Standard.FirstPayment, Cents(0))
			eq(t, "len", len(r.RAP.Balance), 1)
		}},
		{"zero APR", LoanPlanInput{Balance: 12_000_00, AGI: 60_000_00}, func(t *testing.T, r LoanPlanResult) {
			eq(t, "std", r.Standard.FirstPayment, Cents(100_00))
			eq(t, "std interest", r.Standard.TotalInterest, Cents(0))
			eq(t, "rap payoff", r.RAP.PayoffMonth, 48)
		}},
		{"garbage bounded", LoanPlanInput{Balance: MaxCents, APR: math.Inf(1), AGI: -1, Dependents: -1, IncomeGrowthPct: math.NaN()}, func(t *testing.T, r LoanPlanResult) {
			eq(t, "balance", r.Input.Balance, MaxDebtBalance)
			eq(t, "growth", r.Input.IncomeGrowthPct, DefaultIncomeGrowthPct)
			if len(r.Adjustments) < 4 {
				t.Errorf("adjustments %v", r.Adjustments)
			}
			nonNeg(t, "RAP balance", r.RAP.Balance)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { tt.check(t, CompareLoanPlans(tt.in)) })
	}
}

func TestLoanPlanInputClamp(t *testing.T) {
	in := DefaultLoanPlanInput()
	eq(t, "defaults clean", len(in.Clamp()), 0)
	in = LoanPlanInput{Balance: -1, APR: 41, AGI: MaxAGI + 1, Dependents: 11, IncomeGrowthPct: 11}
	adj := in.Clamp()
	for _, f := range []string{"bal", "apr", "agi", "dep", "ig"} {
		if !hasAdj(adj, f) {
			t.Errorf("missing %q in %v", f, adj)
		}
	}
}

func TestStandardPlanTrueUp(t *testing.T) {
	// DEFECT-1: $36,000 @ 6.39% at the level $406.76 leaves $0.15 after 120
	// payments; the final payment absorbs it so the plan ends at $0.
	r := CompareLoanPlans(LoanPlanInput{Balance: 36_000_00, APR: 6.39, AGI: 60_000_00, IncomeGrowthPct: 3})
	eq(t, "first payment", r.Standard.FirstPayment, Cents(406_76))
	eq(t, "PaidOff", r.Standard.PaidOff, true)
	eq(t, "PayoffMonth", r.Standard.PayoffMonth, 120)
	eq(t, "Remaining", r.Standard.Remaining, Cents(0))
	eq(t, "final payment", r.Standard.Payment[120], Cents(406_91))
	eq(t, "conservation", r.Standard.TotalPaid, 36_000_00+r.Standard.TotalInterest)
}
