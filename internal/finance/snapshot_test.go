package finance

import (
	"math"
	"reflect"
	"testing"
)

func TestSnapshotPRD(t *testing.T) {
	tests := []struct {
		name  string
		mod   func(*SnapshotInput)
		check func(t *testing.T, r SnapshotResult)
	}{
		{"AC1.1 defaults", nil, func(t *testing.T, r SnapshotResult) {
			eq(t, "Essentials", r.Essentials, Cents(2_300_00))
			eq(t, "DebtMinimums", r.DebtMinimums, Cents(495_98))
			eq(t, "FreeCashFlow", r.FreeCashFlow, Cents(1_104_02))
			eq(t, "RentShare %", math.Round(r.RentShare*1000)/10, 35.9)
			eq(t, "RentOverReference", r.RentOverReference, true)
			eq(t, "EmergencyMonths", math.Round(r.EmergencyMonths*100)/100, 0.43)
			eq(t, "Overspent", r.Overspent, false)
		}},
		{"AC1.2 match and ladder", nil, func(t *testing.T, r SnapshotResult) {
			eq(t, "MatchCaptured", r.MatchCaptured, Cents(1_200_00))
			eq(t, "MatchMissed", r.MatchMissed, Cents(1_200_00))
			eq(t, "MatchMissedMonthly", r.MatchMissedMonthly, Cents(100_00))
			eq(t, "step1", r.Ladder[0].Status, StepDone)
			eq(t, "step2", r.Ladder[1].Status, StepTodo)
			eq(t, "step2 title", r.Ladder[1].Title, "Starter emergency fund ($2,300)")
			eq(t, "step3", r.Ladder[2].Status, StepTodo)
			eq(t, "NextStep", r.NextStep, 2)
		}},
		{"AC1.3 take-home $2,500", func(in *SnapshotInput) { in.TakeHome = 2_500_00 }, func(t *testing.T, r SnapshotResult) {
			eq(t, "FreeCashFlow", r.FreeCashFlow, Cents(-295_98))
			eq(t, "Overspent", r.Overspent, true)
			eq(t, "step1", r.Ladder[0].Status, StepTodo)
			eq(t, "NextStep", r.NextStep, 1)
			var free Cents = -1
			for _, s := range r.Paycheck {
				if s.Kind == "free" {
					free = s.Amount
				}
			}
			eq(t, "free slice clamped to 0", free, Cents(0))
		}},
		{"AC1.5 $50 card minimum", func(in *SnapshotInput) { in.Debts[1].MinPayment = 50_00 }, func(t *testing.T, r SnapshotResult) {
			eq(t, "first-month interest", r.Debts[1].FirstMonthInterest, Cents(76_10))
			eq(t, "NeverPaysOff", r.Debts[1].NeverPaysOff, true)
			eq(t, "others ok", r.Debts[0].NeverPaysOff || r.Debts[2].NeverPaysOff, false)
			eq(t, "DebtFree at minimums", r.DebtFree, false)
		}},
		{"outputs: total debt, weighted APR, debt-free month, chart order", nil, func(t *testing.T, r SnapshotResult) {
			eq(t, "TotalDebt", r.TotalDebt, Cents(27_000_00))
			want := (20000*6.39 + 4000*22.83 + 3000*7.0) / 27000
			if math.Abs(r.WeightedAPR-want) > 1e-9 {
				t.Errorf("WeightedAPR = %v, want %v", r.WeightedAPR, want)
			}
			eq(t, "DebtFreeMonth", r.DebtFreeMonth, 120)
			eq(t, "DebtsByAPR[0]", r.DebtsByAPR[0].Index, 1)
			eq(t, "DebtsByAPR[2]", r.DebtsByAPR[2].Index, 0)
			eq(t, "card high interest", r.Debts[1].HighInterest, true)
			eq(t, "loan not high", r.Debts[0].HighInterest, false)
			eq(t, "step4 (card ≥ 8%)", r.Ladder[3].Status, StepTodo)
			eq(t, "step6", r.Ladder[5].Status, StepOngoing)
		}},
		{"paycheck slices sum to take-home", nil, func(t *testing.T, r SnapshotResult) {
			var sum Cents
			var share float64
			for _, s := range r.Paycheck {
				sum += s.Amount
				share += s.Share
			}
			eq(t, "sum", sum, Cents(3_900_00))
			if math.Abs(share-1) > 1e-9 {
				t.Errorf("shares sum to %v", share)
			}
			eq(t, "slices", len(r.Paycheck), 6)
		}},
		{"AC3.5 deferral above 2026 limit", func(in *SnapshotInput) { in.Salary = 500_000_00; in.ContributionPct = 10 }, func(t *testing.T, r SnapshotResult) {
			eq(t, "Over401kLimit", r.Over401kLimit, true)
		}},
		{"all steps done except 6", func(in *SnapshotInput) {
			in.Cash = 100_000_00
			in.ContributionPct = 4
			in.Debts = []Debt{{Type: DebtStudent, Balance: 10_000_00, APR: 5, MinPayment: 200_00}}
		}, func(t *testing.T, r SnapshotResult) {
			for _, s := range r.Ladder[:5] {
				eq(t, s.Title, s.Status, StepDone)
			}
			eq(t, "NextStep", r.NextStep, 6)
		}},
		{"zero everything", func(in *SnapshotInput) { *in = SnapshotInput{} }, func(t *testing.T, r SnapshotResult) {
			eq(t, "RentShare", r.RentShare, 0.0)
			eq(t, "EmergencyMonths", r.EmergencyMonths, 0.0)
			eq(t, "WeightedAPR", r.WeightedAPR, 0.0)
			eq(t, "DebtFree", r.DebtFree, true)
			eq(t, "DebtFreeMonth", r.DebtFreeMonth, 0)
			eq(t, "target months default", r.Input.EmergencyTargetMonths, 3)
			eq(t, "step2 (cash 0 < $1,000)", r.Ladder[1].Status, StepTodo)
			eq(t, "step3 (no match offered)", r.Ladder[2].Status, StepDone)
		}},
		{"outflow above take-home shares", func(in *SnapshotInput) { in.TakeHome = 0 }, func(t *testing.T, r SnapshotResult) {
			var share float64
			for _, s := range r.Paycheck {
				finite(t, "share", s.Share)
				share += s.Share
			}
			if math.Abs(share-1) > 1e-9 {
				t.Errorf("shares sum to %v", share)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := DefaultSnapshotInput()
			if tt.mod != nil {
				tt.mod(&in)
			}
			tt.check(t, Snapshot(in))
		})
	}
}

func TestSnapshotDeterministic(t *testing.T) {
	// AC1.4 (engine part): the same inputs always give identical outputs.
	a, b := Snapshot(DefaultSnapshotInput()), Snapshot(DefaultSnapshotInput())
	if !reflect.DeepEqual(a, b) {
		t.Error("Snapshot is not deterministic")
	}
}

func TestSnapshotInputClamp(t *testing.T) {
	tests := []struct {
		name   string
		mod    func(*SnapshotInput)
		fields []string
	}{
		{"defaults clean", func(*SnapshotInput) {}, nil},
		{"salary too high", func(in *SnapshotInput) { in.Salary = MaxSalary + 1 }, []string{"sal"}},
		{"negative take-home", func(in *SnapshotInput) { in.TakeHome = -1 }, []string{"th"}},
		{"rent/essentials too high", func(in *SnapshotInput) { in.Rent, in.OtherEssentials = MaxMonthlyExpense+1, MaxMonthlyExpense+1 }, []string{"rent", "ess"}},
		{"balances", func(in *SnapshotInput) { in.Cash, in.Invested = -1, MaxBalance+1 }, []string{"cash", "inv"}},
		{"percents", func(in *SnapshotInput) { in.ContributionPct, in.MatchRatePct, in.MatchCapPct = 101, math.NaN(), 26 }, []string{"k401", "mr", "mc"}},
		{"target months", func(in *SnapshotInput) { in.EmergencyTargetMonths = 13 }, []string{"efm"}},
		{"threshold", func(in *SnapshotInput) { in.HighInterestAPR = math.Inf(1) }, []string{"hi"}},
		{"debt rows", func(in *SnapshotInput) { in.Debts[2].MinPayment = in.Debts[2].Balance + 1 }, []string{"debts[2].min"}},
	}
	for _, tt := range tests {
		in := DefaultSnapshotInput()
		tt.mod(&in)
		adj := in.Clamp()
		if len(adj) != len(tt.fields) {
			t.Errorf("%s: %v, want %v", tt.name, adj, tt.fields)
		}
		for _, f := range tt.fields {
			if !hasAdj(adj, f) {
				t.Errorf("%s: missing %q in %v", tt.name, f, adj)
			}
		}
	}
	in := DefaultSnapshotInput()
	in.HighInterestAPR = math.NaN()
	in.Clamp()
	eq(t, "NaN threshold → default", in.HighInterestAPR, HighInterestAPRPct)
}

func TestSnapshotRentShareUndefined(t *testing.T) {
	// DEFECT-4: $0 take-home with rent owed is over the reference, share undefined.
	tests := []struct {
		name            string
		takeHome, rent  Cents
		undefined, over bool
	}{
		{"zero take-home, rent", 0, 1_400_00, true, true},
		{"zero take-home, no rent", 0, 0, true, false},
		{"defaults", 3_900_00, 1_400_00, false, true},
		{"cheap rent", 3_900_00, 1_000_00, false, false},
	}
	for _, tt := range tests {
		in := DefaultSnapshotInput()
		in.TakeHome, in.Rent = tt.takeHome, tt.rent
		r := Snapshot(in)
		eq(t, tt.name+" undefined", r.RentShareUndefined, tt.undefined)
		eq(t, tt.name+" over", r.RentOverReference, tt.over)
	}
}
