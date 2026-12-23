package finance

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestMonthlyInterest(t *testing.T) {
	tests := []struct {
		name string
		bal  Cents
		apr  float64
		want Cents
	}{
		{"AC1.5 card first month", 4_000_00, 22.83, 76_10},
		{"$10k at 6%", 10_000_00, 6, 50_00},
		{"half cent rounds up", 1_00, 6, 1},   // 0.5¢ → 1¢
		{"just under half", 99, 6, 0},         // 0.495¢ → 0
		{"zero rate", 10_000_00, 0, 0},        // zero APR
		{"zero balance", 0, 22.83, 0},         // zero balance
		{"negative balance", -5_00, 22.83, 0}, // defensive
		{"NaN APR", 1_000_00, math.NaN(), 0},  // defensive
		{"APR above 40 caps", 1_200_00, 99, 40_00},
		{"huge balance no overflow", 3_000_000_000_000_000, 40, 100_000_000_000_000},
		{"saturates at MaxCents", MaxCents, 40, MaxCents / 30},
	}
	for _, tt := range tests {
		eq(t, tt.name, MonthlyInterest(tt.bal, tt.apr), tt.want)
	}
}

func TestDebtNeverPaysOff(t *testing.T) {
	tests := []struct {
		name string
		d    Debt
		want bool
	}{
		{"AC1.5 $50 min on $4k card", Debt{Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}, true},
		{"min equal to interest", Debt{Balance: 4_000_00, APR: 22.83, MinPayment: 76_10}, true},
		{"one cent above interest", Debt{Balance: 4_000_00, APR: 22.83, MinPayment: 76_11}, false},
		{"default card", DefaultDebts()[1], false},
		{"zero balance", Debt{APR: 22.83}, false},
		{"zero rate zero min", Debt{Balance: 100_00}, true},
		{"zero rate positive min", Debt{Balance: 100_00, MinPayment: 1}, false},
	}
	for _, tt := range tests {
		eq(t, tt.name, tt.d.NeverPaysOff(), tt.want)
	}
	eq(t, "FirstMonthInterest", DefaultDebts()[1].FirstMonthInterest(), Cents(76_10))
}

func TestDebtClamp(t *testing.T) {
	tests := []struct {
		name   string
		in     Debt
		want   Debt
		fields []string
	}{
		{"valid unchanged", DefaultDebts()[0], DefaultDebts()[0], nil},
		{"min above balance", Debt{Type: DebtCard, Balance: 100_00, APR: 20, MinPayment: 500_00},
			Debt{Type: DebtCard, Balance: 100_00, APR: 20, MinPayment: 100_00}, []string{"d.min"}},
		{"negatives", Debt{Type: DebtAuto, Balance: -1, APR: -3, MinPayment: -5},
			Debt{Type: DebtAuto, Balance: 0, APR: 0, MinPayment: 0}, []string{"d.balance", "d.apr", "d.min"}},
		{"too big", Debt{Type: DebtOther, Balance: MaxDebtBalance + 1, APR: 41, MinPayment: 1},
			Debt{Type: DebtOther, Balance: MaxDebtBalance, APR: 40, MinPayment: 1}, []string{"d.balance", "d.apr"}},
		{"NaN APR", Debt{Type: DebtOther, Balance: 1, APR: math.NaN()},
			Debt{Type: DebtOther, Balance: 1}, []string{"d.apr"}},
		{"unknown type", Debt{Type: "mortgage"}, Debt{Type: DebtOther}, []string{"d.type"}},
		{"empty type silent", Debt{}, Debt{Type: DebtOther}, nil},
		{"label cleaned", Debt{Type: DebtCard, Label: " Visa\x00\n "}, Debt{Type: DebtCard, Label: "Visa"}, nil},
		{"label truncated", Debt{Type: DebtCard, Label: strings.Repeat("é", 50)},
			Debt{Type: DebtCard, Label: strings.Repeat("é", MaxLabelRunes)}, []string{"d.label"}},
		{"invalid utf8 label", Debt{Type: DebtCard, Label: "ok\xff"}, Debt{Type: DebtCard, Label: "ok"}, nil},
	}
	for _, tt := range tests {
		d := tt.in
		adj := d.Clamp("d")
		if d != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, d, tt.want)
		}
		if len(adj) != len(tt.fields) {
			t.Errorf("%s: adjustments %v, want fields %v", tt.name, adj, tt.fields)
		}
		for _, f := range tt.fields {
			if !hasAdj(adj, f) {
				t.Errorf("%s: missing adjustment %q in %v", tt.name, f, adj)
			}
		}
	}
}

func TestStrategyOther(t *testing.T) {
	eq(t, "avalanche.Other", Avalanche.Other(), Snowball)
	eq(t, "snowball.Other", Snowball.Other(), Avalanche)
	eq(t, "empty.Other", Strategy("").Other(), Snowball)
}

func TestSimulateBaselinePRD(t *testing.T) {
	single := []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}
	tests := []struct {
		name          string
		debts         []Debt
		wantMonth     int
		wantInterest  Cents
		tol           Cents
		wantPerDebt   []int
		exactInterest Cents // independently recomputed value (0 = skip)
	}{
		{"AC2.1 $10k @6% $200", single, 58, 1_536_16, 1_00, []int{58}, 1_536_16},
		// AC2.3: PRD states $9,718.72 (±$1); the PRD convention yields
		// $9,719.69 (independently recomputed), a $0.97 difference.
		{"AC2.3 default debts", DefaultDebts(), 120, 9_718_72, 1_00, []int{120, 54, 22}, 9_719_69},
	}
	for _, tt := range tests {
		s := SimulateBaseline(tt.debts)
		eq(t, tt.name+" DebtFree", s.DebtFree, true)
		eq(t, tt.name+" DebtFreeMonth", s.DebtFreeMonth, tt.wantMonth)
		near(t, tt.name+" TotalInterest", s.TotalInterest, tt.wantInterest, tt.tol)
		if tt.exactInterest != 0 {
			eq(t, tt.name+" exact interest", s.TotalInterest, tt.exactInterest)
		}
		for i, m := range tt.wantPerDebt {
			eq(t, tt.name+" payoff month", s.Debts[i].PayoffMonth, m)
		}
	}
}

func TestSimulatePlanPRD(t *testing.T) {
	single := []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}
	tests := []struct {
		name         string
		debts        []Debt
		extra        Cents
		strategy     Strategy
		wantMonth    int
		wantInterest Cents
		tol          Cents
		wantPerDebt  []int // student, card, auto for default debts
	}{
		{"AC2.2 $100 extra", single, 100_00, Avalanche, 37, 966_79, 1_00, []int{37}},
		{"AC2.4 avalanche +$200", DefaultDebts(), 200_00, Avalanche, 45, 3_886_37, 2_00, []int{45, 15, 17}},
		{"AC2.5 snowball +$200", DefaultDebts(), 200_00, Snowball, 45, 4_182_49, 2_00, []int{45, 18, 9}},
	}
	for _, tt := range tests {
		s := SimulatePlan(tt.debts, tt.extra, tt.strategy, 0, 1)
		eq(t, tt.name+" DebtFreeMonth", s.DebtFreeMonth, tt.wantMonth)
		near(t, tt.name+" TotalInterest", s.TotalInterest, tt.wantInterest, tt.tol)
		for i, m := range tt.wantPerDebt {
			eq(t, tt.name+" payoff month", s.Debts[i].PayoffMonth, m)
		}
	}
}

func TestPlanPayoffPRD(t *testing.T) {
	// AC2.2: "21 months sooner, $569 less interest"
	r := PlanPayoff(PayoffInput{Debts: []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}, Extra: 100_00})
	eq(t, "AC2.2 MonthsSooner", r.MonthsSooner, 21)
	eq(t, "AC2.2 InterestSaved", r.InterestSaved.WholeDollars(), "$569")

	// AC2.4 / AC2.5: 75 months sooner; avalanche saves $296.12 (±$2).
	r = PlanPayoff(DefaultPayoffInput())
	eq(t, "AC2.4 Comparable", r.Comparable, true)
	eq(t, "AC2.4 MonthsSooner", r.MonthsSooner, 75)
	near(t, "AC2.5 avalanche saving", r.StrategyDifference, 296_12, 2_00)
	eq(t, "AC2.5 snowball first payoff", r.Alternate.FirstPayoffMonth, 9)
	eq(t, "AC2.4 avalanche first payoff", r.Plan.FirstPayoffMonth, 15)
	eq(t, "AC2.4 payoff order", len(r.Plan.PayoffOrder), 3)
	eq(t, "AC2.4 first paid is card", r.Plan.PayoffOrder[0], 1)

	in := DefaultPayoffInput()
	in.Strategy = Snowball
	r = PlanPayoff(in)
	near(t, "snowball StrategyDifference", r.StrategyDifference, -296_12, 2_00)

	// AC2.6: extra = 0 still beats the baseline thanks to rollover.
	in = DefaultPayoffInput()
	in.Extra = 0
	r = PlanPayoff(in)
	if !(r.MonthsSooner > 0 && r.InterestSaved > 0) {
		t.Errorf("AC2.6: rollover plan should beat baseline, got %d months, %v", r.MonthsSooner, r.InterestSaved)
	}
	if len(r.Baseline.TotalBalance) == 0 || len(r.Plan.TotalBalance) == 0 {
		t.Error("AC2.6: both series must be present")
	}
}

func TestSimulateEdgeCases(t *testing.T) {
	t.Run("no debts", func(t *testing.T) {
		s := SimulatePlan(nil, 200_00, Avalanche, 0, 1)
		eq(t, "DebtFree", s.DebtFree, true)
		eq(t, "Months", s.Months, 0)
		eq(t, "len", len(s.TotalBalance), 1)
	})
	t.Run("zero balance debt", func(t *testing.T) {
		s := SimulateBaseline([]Debt{{Balance: 0, APR: 20, MinPayment: 0}, {Balance: 100_00, MinPayment: 50_00}})
		eq(t, "debt0 paid", s.Debts[0].PaidOff, true)
		eq(t, "debt0 month", s.Debts[0].PayoffMonth, 0)
		eq(t, "first payoff", s.FirstPayoffMonth, 2)
		eq(t, "order", s.PayoffOrder[0], 0)
	})
	t.Run("zero rate", func(t *testing.T) {
		s := SimulateBaseline([]Debt{{Balance: 1_000_00, MinPayment: 300_00}})
		eq(t, "month", s.DebtFreeMonth, 4)
		eq(t, "interest", s.TotalInterest, Cents(0))
		eq(t, "paid", s.TotalPaid, Cents(1_000_00))
		eq(t, "final payment", s.Payments[4], Cents(100_00))
	})
	t.Run("payment below interest never pays off", func(t *testing.T) {
		s := SimulateBaseline([]Debt{{Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}})
		eq(t, "DebtFree", s.DebtFree, false)
		eq(t, "Months", s.Months, MaxMonths)
		eq(t, "DebtFreeMonth", s.DebtFreeMonth, 0)
		eq(t, "len", len(s.Balances[0]), MaxMonths+1)
		if s.Debts[0].Remaining <= 4_000_00 {
			t.Errorf("balance should grow, got %v", s.Debts[0].Remaining)
		}
	})
	t.Run("zero minimum zero extra", func(t *testing.T) {
		r := PlanPayoff(PayoffInput{Debts: []Debt{{Balance: 1_000_00, APR: 5}}})
		eq(t, "plan DebtFree", r.Plan.DebtFree, false)
		eq(t, "Comparable", r.Comparable, false)
		eq(t, "NeverPaysOff", r.NeverPaysOff[0], true)
	})
	t.Run("rollover rescues a stuck debt", func(t *testing.T) {
		debts := []Debt{{Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}, {Balance: 1_000_00, APR: 5, MinPayment: 200_00}}
		r := PlanPayoff(PayoffInput{Debts: debts})
		eq(t, "baseline", r.Baseline.DebtFree, false)
		eq(t, "plan", r.Plan.DebtFree, true)
	})
	t.Run("huge values bounded", func(t *testing.T) {
		var debts []Debt
		for i := 0; i < MaxDebts; i++ {
			debts = append(debts, Debt{Balance: MaxDebtBalance, APR: MaxDebtAPRPct, MinPayment: 0})
		}
		s := SimulatePlan(debts, 0, Snowball, 0, 1)
		eq(t, "Months", s.Months, MaxMonths)
		if s.TotalBalance[MaxMonths] <= 0 || s.TotalBalance[MaxMonths] > MaxCents {
			t.Errorf("total balance out of range: %v", s.TotalBalance[MaxMonths])
		}
	})
	t.Run("lump sum", func(t *testing.T) {
		d := []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}
		s := SimulatePlan(d, 0, Avalanche, 5_000_00, 1)
		if s.DebtFreeMonth >= 58 {
			t.Errorf("lump sum should shorten payoff, got %d", s.DebtFreeMonth)
		}
		eq(t, "month-1 payment", s.Payments[1], Cents(5_200_00))
		s = SimulatePlan(d, 0, Avalanche, 1_000_000_00, 3)
		eq(t, "lump pays it all in month 3", s.DebtFreeMonth, 3)
		s = SimulatePlan(d, 0, Avalanche, 5_000_00, 999) // lump beyond payoff is unused
		eq(t, "late lump", s.DebtFreeMonth, 58)
	})
	t.Run("negative and huge extra clamped", func(t *testing.T) {
		d := []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}
		eq(t, "negative", SimulatePlan(d, -500_00, Avalanche, -1, 1).DebtFreeMonth, 58)
		eq(t, "huge", SimulatePlan(d, MaxCents, Avalanche, 0, 1).DebtFreeMonth, 1)
	})
	t.Run("ties broken by input order", func(t *testing.T) {
		d := []Debt{{Balance: 500_00, APR: 10, MinPayment: 10_00}, {Balance: 500_00, APR: 10, MinPayment: 10_00}}
		for _, st := range []Strategy{Avalanche, Snowball} {
			s := SimulatePlan(d, 300_00, st, 0, 1)
			eq(t, string(st)+" first", s.PayoffOrder[0], 0)
		}
	})
	t.Run("avalanche tie broken by lower balance", func(t *testing.T) {
		d := []Debt{{Balance: 900_00, APR: 10, MinPayment: 10_00}, {Balance: 300_00, APR: 10, MinPayment: 10_00}}
		s := SimulatePlan(d, 300_00, Avalanche, 0, 1)
		eq(t, "first", s.PayoffOrder[0], 1)
	})
	t.Run("sortStrategy tie-breaks", func(t *testing.T) {
		d := []Debt{{APR: 5}, {APR: 9}, {APR: 9}, {APR: 5}}
		bal := []Cents{500, 500, 400, 500}
		for _, tc := range []struct {
			s    Strategy
			want []int
		}{
			{Snowball, []int{2, 1, 0, 3}},  // balance asc, then APR desc, then input order
			{Avalanche, []int{2, 1, 0, 3}}, // APR desc, then balance asc, then input order
		} {
			order := []int{0, 1, 2, 3}
			sortStrategy(order, d, bal, tc.s)
			for i := range order {
				eq(t, string(tc.s), order[i], tc.want[i])
			}
		}
	})
	t.Run("unknown strategy is avalanche", func(t *testing.T) {
		a := SimulatePlan(DefaultDebts(), 200_00, "bogus", 0, 1)
		eq(t, "interest", a.TotalInterest, SimulatePlan(DefaultDebts(), 200_00, Avalanche, 0, 1).TotalInterest)
	})
}

func TestPayoffInputClamp(t *testing.T) {
	nine := make([]Debt, 9)
	for i := range nine {
		nine[i] = Debt{Type: DebtCard, Balance: 1_00, MinPayment: 1_00}
	}
	tests := []struct {
		name   string
		in     PayoffInput
		fields []string
		check  func(t *testing.T, in PayoffInput)
	}{
		{"defaults", DefaultPayoffInput(), nil, nil},
		{"too many debts", PayoffInput{Debts: nine, Strategy: Avalanche, LumpSumMonth: 1}, []string{"debts"},
			func(t *testing.T, in PayoffInput) { eq(t, "len", len(in.Debts), MaxDebts) }},
		{"extra too big", PayoffInput{Extra: MaxExtraPayment + 1, Strategy: Snowball, LumpSumMonth: 1}, []string{"extra"},
			func(t *testing.T, in PayoffInput) { eq(t, "extra", in.Extra, MaxExtraPayment) }},
		{"bad strategy", PayoffInput{Strategy: "x", LumpSumMonth: 1}, []string{"strategy"},
			func(t *testing.T, in PayoffInput) { eq(t, "strategy", in.Strategy, Avalanche) }},
		{"lump month out of range", PayoffInput{LumpSum: -1, LumpSumMonth: 700}, []string{"lump", "lumpMonth"},
			func(t *testing.T, in PayoffInput) { eq(t, "month", in.LumpSumMonth, MaxMonths) }},
		{"zero lump month defaults", PayoffInput{}, nil,
			func(t *testing.T, in PayoffInput) { eq(t, "month", in.LumpSumMonth, 1) }},
		{"debt fields prefixed", PayoffInput{Debts: []Debt{{Type: DebtCard, APR: 50}}, LumpSumMonth: 1}, []string{"debts[0].apr"}, nil},
	}
	for _, tt := range tests {
		in := tt.in
		adj := in.Clamp()
		if len(adj) != len(tt.fields) {
			t.Errorf("%s: adjustments %v, want %v", tt.name, adj, tt.fields)
		}
		for _, f := range tt.fields {
			if !hasAdj(adj, f) {
				t.Errorf("%s: missing %q in %v", tt.name, f, adj)
			}
		}
		if tt.check != nil {
			tt.check(t, in)
		}
	}
	// Clamping must not mutate the caller's debt slice.
	orig := []Debt{{Type: DebtCard, Balance: 1_00, MinPayment: 5_00}}
	PlanPayoff(PayoffInput{Debts: orig})
	eq(t, "caller slice untouched", orig[0].MinPayment, Cents(5_00))
}

// checkSchedule verifies conservation and shape invariants of a Schedule.
func checkSchedule(t *testing.T, debts []Debt, s Schedule) {
	t.Helper()
	if s.Months < 0 || s.Months > MaxMonths {
		t.Fatalf("Months = %d", s.Months)
	}
	if len(s.TotalBalance) != s.Months+1 || len(s.Payments) != s.Months+1 {
		t.Fatalf("series lengths %d/%d for %d months", len(s.TotalBalance), len(s.Payments), s.Months)
	}
	var interest, paid Cents
	for i, o := range s.Debts {
		if len(s.Balances[i]) != s.Months+1 {
			t.Fatalf("Balances[%d] len %d", i, len(s.Balances[i]))
		}
		nonNeg(t, "Balances", s.Balances[i])
		if o.PaidOff != (o.Remaining == 0) {
			t.Fatalf("debt %d PaidOff=%v Remaining=%v", i, o.PaidOff, o.Remaining)
		}
		// balance + interest − paid = remaining
		if debts[i].Balance+o.InterestPaid-o.TotalPaid != o.Remaining {
			t.Fatalf("debt %d conservation: %v + %v − %v ≠ %v", i, debts[i].Balance, o.InterestPaid, o.TotalPaid, o.Remaining)
		}
		interest += o.InterestPaid
		paid += o.TotalPaid
	}
	if interest != s.TotalInterest || paid != s.TotalPaid {
		t.Fatalf("totals mismatch: %v/%v vs %v/%v", interest, paid, s.TotalInterest, s.TotalPaid)
	}
	if s.DebtFree && s.Months > 0 && s.DebtFreeMonth != s.Months {
		t.Fatalf("DebtFreeMonth %d ≠ Months %d", s.DebtFreeMonth, s.Months)
	}
}

func TestScheduleInvariants(t *testing.T) {
	cases := [][]Debt{
		DefaultDebts(),
		{{Balance: 4_000_00, APR: 22.83, MinPayment: 50_00}},
		{{Balance: 1, APR: 40, MinPayment: 1}, {Balance: 999_999_99, APR: 0.001, MinPayment: 25_00}},
	}
	for _, d := range cases {
		for _, extra := range []Cents{0, 25_00, 5_000_00} {
			for _, st := range []Strategy{Avalanche, Snowball} {
				checkSchedule(t, d, SimulatePlan(d, extra, st, 0, 1))
			}
		}
		checkSchedule(t, d, SimulateBaseline(d))
	}
}

func FuzzSimulatePlan(f *testing.F) {
	f.Add(int64(20_000_00), 6.39, int64(225_98), int64(4_000_00), 22.83, int64(120_00), int64(200_00), true, int64(0), 1)
	f.Add(int64(4_000_00), 22.83, int64(50_00), int64(0), 0.0, int64(0), int64(0), false, int64(0), 1)
	f.Add(int64(-1), math.NaN(), int64(-1), int64(math.MaxInt64), math.Inf(1), int64(math.MinInt64), int64(math.MaxInt64), false, int64(-5), -7)
	f.Fuzz(func(t *testing.T, b1 int64, a1 float64, m1 int64, b2 int64, a2 float64, m2 int64, extra int64, snow bool, lump int64, lumpMonth int) {
		raw := []Debt{
			{Type: DebtStudent, Balance: Cents(b1), APR: a1, MinPayment: Cents(m1)},
			{Type: DebtCard, Balance: Cents(b2), APR: a2, MinPayment: Cents(m2)},
		}
		st := Avalanche
		if snow {
			st = Snowball
		}
		in := PayoffInput{Debts: raw, Extra: Cents(extra), Strategy: st, LumpSum: Cents(lump), LumpSumMonth: lumpMonth}
		r := PlanPayoff(in) // must not panic
		clamped := r.Input.Debts
		checkSchedule(t, clamped, r.Baseline)
		checkSchedule(t, clamped, r.Plan)
		checkSchedule(t, clamped, r.Alternate)
		// The rollover plan never takes longer than the baseline.
		if r.Baseline.DebtFree && !r.Plan.DebtFree {
			t.Fatalf("plan worse than baseline: %+v", r.Input)
		}
		if r.Comparable && r.MonthsSooner < 0 {
			t.Fatalf("negative MonthsSooner %d for %+v", r.MonthsSooner, r.Input)
		}
	})
}

func TestSimulationPerformance(t *testing.T) {
	// PRD §6.1: a full 600-month, 8-debt simulation must finish in < 20 ms.
	var debts []Debt
	for i := 0; i < MaxDebts; i++ {
		debts = append(debts, Debt{Balance: MaxDebtBalance, APR: 40, MinPayment: Cents(i)})
	}
	start := time.Now()
	r := PlanPayoff(PayoffInput{Debts: debts, Strategy: Snowball})
	el := time.Since(start)
	eq(t, "months", r.Plan.Months, MaxMonths)
	if el > 20*time.Millisecond*3 { // includes baseline + both strategies; generous for CI
		t.Errorf("PlanPayoff took %v", el)
	}
}

func BenchmarkSimulatePlan600x8(b *testing.B) {
	var debts []Debt
	for i := 0; i < MaxDebts; i++ {
		debts = append(debts, Debt{Balance: MaxDebtBalance, APR: 40, MinPayment: Cents(i)})
	}
	for b.Loop() {
		SimulatePlan(debts, 0, Snowball, 0, 1)
	}
}

func TestLumpMonthZeroConsistent(t *testing.T) {
	// OBS-1: SimulatePlan treats lumpMonth < 1 as month 1, like PayoffInput.Clamp.
	d := []Debt{{Balance: 10_000_00, APR: 6, MinPayment: 200_00}}
	direct := SimulatePlan(d, 0, Avalanche, 5_000_00, 0)
	viaPlan := PlanPayoff(PayoffInput{Debts: d, LumpSum: 5_000_00, LumpSumMonth: 0}).Plan
	eq(t, "interest", direct.TotalInterest, viaPlan.TotalInterest)
	eq(t, "month-1 payment", direct.Payments[1], Cents(5_200_00))
}

func TestWorstCaseTotalsDoNotSaturate(t *testing.T) {
	// DEFECT-5: 8 × $1M at 40%, $0 minimums for 600 months stays below MaxCents
	// and totals equal the per-debt sums.
	ds := make([]Debt, MaxDebts)
	for i := range ds {
		ds[i] = Debt{Type: DebtCard, Balance: MaxDebtBalance, APR: MaxDebtAPRPct}
	}
	s := SimulateBaseline(ds)
	checkSchedule(t, ds, s)
	var sum Cents
	for i := range ds {
		sum += s.Balances[i][MaxMonths]
	}
	eq(t, "total = Σ per-debt", s.TotalBalance[MaxMonths], sum)
	if sum >= MaxCents/3 {
		t.Errorf("worst case %v leaves < 3× headroom under MaxCents", sum)
	}
}
