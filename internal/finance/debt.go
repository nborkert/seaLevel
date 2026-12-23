package finance

import (
	"fmt"
	"math"
	"sort"
)

// DebtType classifies a debt row (PRD §5.1).
type DebtType string

// Debt types.
const (
	DebtStudent  DebtType = "student"
	DebtCard     DebtType = "card"
	DebtAuto     DebtType = "auto"
	DebtPersonal DebtType = "personal"
	DebtOther    DebtType = "other"
)

// Debt input limits (PRD §5.1).
const (
	MaxDebtBalance Cents = 1_000_000_00
	MaxDebtAPRPct        = 40.0
)

// Debt is one debt row. APR is in percent (6.39 means 6.39%). Interest is
// computed with APR quantized to 0.001%.
type Debt struct {
	Type       DebtType
	Label      string
	Balance    Cents
	APR        float64
	MinPayment Cents
}

// DefaultDebts returns the PRD §5.1 default debts (student, card, auto).
func DefaultDebts() []Debt {
	return []Debt{
		{Type: DebtStudent, Label: "Student loan", Balance: 20_000_00, APR: 6.39, MinPayment: 225_98},
		{Type: DebtCard, Label: "Credit card", Balance: 4_000_00, APR: 22.83, MinPayment: 120_00},
		{Type: DebtAuto, Label: "Car loan", Balance: 3_000_00, APR: 7.00, MinPayment: 150_00},
	}
}

// Clamp normalizes d in place: type, label, balance 0–$1,000,000, APR 0–40%,
// minimum 0–balance. Field names are prefixed with prefix (e.g. "debts[0]").
func (d *Debt) Clamp(prefix string) []Adjustment {
	var a adjuster
	d.clamp(prefix, &a)
	return a.list
}

func (d *Debt) clamp(prefix string, a *adjuster) {
	switch d.Type {
	case DebtStudent, DebtCard, DebtAuto, DebtPersonal, DebtOther:
	default:
		if d.Type != "" {
			a.add(prefix+".type", "unknown debt type; treated as other")
		}
		d.Type = DebtOther
	}
	if l := cleanLabel(d.Label); l != d.Label {
		if len([]rune(d.Label)) > MaxLabelRunes {
			a.add(prefix+".label", "shortened to %d characters", MaxLabelRunes)
		}
		d.Label = l
	}
	a.cents(prefix+".balance", &d.Balance, 0, MaxDebtBalance)
	a.pct(prefix+".apr", &d.APR, 0, MaxDebtAPRPct, 0)
	if d.MinPayment < 0 {
		a.add(prefix+".min", "raised to the minimum of $0")
		d.MinPayment = 0
	}
	if d.MinPayment > d.Balance {
		a.add(prefix+".min", "lowered to the balance, %s", d.Balance.String())
		d.MinPayment = d.Balance
	}
}

// aprMilli returns APR in thousandths of a percent, clamped to [0, 40%].
func aprMilli(aprPct float64) uint64 {
	if math.IsNaN(aprPct) || aprPct <= 0 {
		return 0
	}
	if aprPct > MaxDebtAPRPct {
		aprPct = MaxDebtAPRPct
	}
	return uint64(math.Round(aprPct * 1000))
}

// MonthlyInterest returns round_half_up(balance × APR/12) to the cent,
// computed exactly in integers (PRD §5.0 step 1). Non-positive balances
// accrue no interest.
func MonthlyInterest(balance Cents, aprPct float64) Cents {
	if balance <= 0 {
		return 0
	}
	// balance × (milli/1000)/100/12 = balance × milli / 1,200,000
	return Cents(mulDivRound(uint64(balance), aprMilli(aprPct), 1_200_000))
}

// NeverPaysOff reports whether a positive-balance debt's minimum payment is
// at or below its first-month interest (PRD §5.1 validation, AC1.5). Such a
// debt never pays off at its minimum.
func (d Debt) NeverPaysOff() bool {
	return d.Balance > 0 && d.MinPayment <= MonthlyInterest(d.Balance, d.APR)
}

// FirstMonthInterest is the interest charged in month 1.
func (d Debt) FirstMonthInterest() Cents { return MonthlyInterest(d.Balance, d.APR) }

// Strategy orders debts for extra payments (PRD §5.2).
type Strategy string

// Payoff strategies.
const (
	Avalanche Strategy = "avalanche" // highest APR first (default)
	Snowball  Strategy = "snowball"  // lowest balance first
)

// Other returns the opposite strategy.
func (s Strategy) Other() Strategy {
	if s == Snowball {
		return Avalanche
	}
	return Snowball
}

// DebtOutcome is one debt's result within a [Schedule].
type DebtOutcome struct {
	PaidOff      bool  // false: still owed when the 600-month cap was hit
	PayoffMonth  int   // month of the final payment (0 if it started at $0); valid when PaidOff
	InterestPaid Cents // interest charged over the schedule
	TotalPaid    Cents // payments made over the schedule
	Remaining    Cents // balance at the end of the schedule (0 when PaidOff)
}

// Schedule is a month-by-month debt simulation. Series are indexed by month:
// [0] is today's balance, [m] the balance after month m's payment.
type Schedule struct {
	Months        int  // months simulated (len(TotalBalance)-1)
	DebtFree      bool // every debt paid within MaxMonths
	DebtFreeMonth int  // last payoff month; valid when DebtFree
	TotalInterest Cents
	TotalPaid     Cents
	Debts         []DebtOutcome // same order as the input debts
	// Balances[i][m] is debt i's balance at the end of month m.
	Balances [][]Cents
	// TotalBalance[m] is the sum over debts at the end of month m.
	TotalBalance []Cents
	// Payments[m] is the total paid in month m ([0] = 0).
	Payments []Cents
	// PayoffOrder lists debt indices in the order they were paid off
	// (debts never paid off are omitted; debts starting at $0 come first).
	PayoffOrder []int
	// FirstPayoffMonth is the month of the first payoff of a debt that
	// started with a positive balance (0 if none was paid off).
	FirstPayoffMonth int
}

// SimulateBaseline pays each debt at its own minimum, amortized independently,
// with no rollover (PRD §5.2 baseline). Input is clamped first; use
// [PayoffInput.Clamp] to see adjustments.
func SimulateBaseline(debts []Debt) Schedule {
	debts = clampDebts(debts, nil)
	return simulate(debts, func(month int, bal []Cents, paid []Cents) {
		for i := range bal {
			p := minCents(debts[i].MinPayment, bal[i])
			bal[i] -= p
			paid[i] += p
		}
	})
}

// SimulatePlan runs the rollover plan (PRD §5.2): budget B = Σ minimums +
// extra stays constant; each month interest accrues, every open debt gets
// min(minimum, balance), and the rest of B (plus lumpSum in month lumpMonth)
// goes to open debts in strategy order. Input is clamped first; like
// [PayoffInput.Clamp], a lumpMonth below 1 means month 1 and above
// MaxMonths means MaxMonths.
func SimulatePlan(debts []Debt, extra Cents, s Strategy, lumpSum Cents, lumpMonth int) Schedule {
	debts = clampDebts(debts, nil)
	extra = clampRange(extra, 0, MaxExtraPayment)
	lumpSum = clampRange(lumpSum, 0, MaxLumpSum)
	lumpMonth = clampInt(lumpMonth, 1, MaxMonths)
	if s != Snowball {
		s = Avalanche
	}
	var budget Cents
	for _, d := range debts {
		budget += d.MinPayment
	}
	budget += extra
	order := make([]int, len(debts))
	return simulate(debts, func(month int, bal []Cents, paid []Cents) {
		left := budget
		if month == lumpMonth {
			left += lumpSum
		}
		for i := range bal {
			p := minCents(debts[i].MinPayment, bal[i])
			bal[i] -= p
			paid[i] += p
			left -= p
		}
		for i := range order {
			order[i] = i
		}
		sortStrategy(order, debts, bal, s)
		for _, i := range order {
			if left <= 0 {
				break
			}
			p := minCents(left, bal[i])
			bal[i] -= p
			paid[i] += p
			left -= p
		}
	})
}

// sortStrategy orders debt indices: avalanche by APR desc then balance asc;
// snowball by balance asc then APR desc; ties by input order.
func sortStrategy(order []int, debts []Debt, bal []Cents, s Strategy) {
	sort.SliceStable(order, func(x, y int) bool {
		i, j := order[x], order[y]
		ai, aj := aprMilli(debts[i].APR), aprMilli(debts[j].APR)
		if s == Snowball {
			if bal[i] != bal[j] {
				return bal[i] < bal[j]
			}
			if ai != aj {
				return ai > aj
			}
			return i < j
		}
		if ai != aj {
			return ai > aj
		}
		if bal[i] != bal[j] {
			return bal[i] < bal[j]
		}
		return i < j
	})
}

// simulate runs the common loop: each month apply interest to every open
// debt, then call pay (which must only reduce balances and record payments).
func simulate(debts []Debt, pay func(month int, bal, paid []Cents)) Schedule {
	n := len(debts)
	s := Schedule{
		Debts:        make([]DebtOutcome, n),
		Balances:     make([][]Cents, n),
		TotalBalance: []Cents{0},
		Payments:     []Cents{0},
	}
	bal := make([]Cents, n)
	paidMonth := make([]Cents, n)
	for i, d := range debts {
		bal[i] = d.Balance
		s.Balances[i] = []Cents{d.Balance}
		s.TotalBalance[0] += d.Balance
		if d.Balance == 0 {
			s.Debts[i].PaidOff = true
			s.PayoffOrder = append(s.PayoffOrder, i)
		}
	}
	open := func() bool {
		for _, b := range bal {
			if b > 0 {
				return true
			}
		}
		return false
	}
	for m := 1; m <= MaxMonths && open(); m++ {
		for i := range bal {
			paidMonth[i] = 0
			if bal[i] > 0 {
				in := minCents(MonthlyInterest(bal[i], debts[i].APR), MaxCents-bal[i])
				bal[i] += in
				s.Debts[i].InterestPaid = addSat(s.Debts[i].InterestPaid, in)
				s.TotalInterest = addSat(s.TotalInterest, in)
			}
		}
		pay(m, bal, paidMonth)
		var total, paid Cents
		for i := range bal {
			o := &s.Debts[i]
			o.TotalPaid += paidMonth[i]
			paid += paidMonth[i]
			if bal[i] == 0 && !o.PaidOff {
				o.PaidOff, o.PayoffMonth = true, m
				s.PayoffOrder = append(s.PayoffOrder, i)
				if s.FirstPayoffMonth == 0 {
					s.FirstPayoffMonth = m
				}
			}
			s.Balances[i] = append(s.Balances[i], bal[i])
			total = addSat(total, bal[i])
		}
		s.TotalPaid += paid
		s.TotalBalance = append(s.TotalBalance, total)
		s.Payments = append(s.Payments, paid)
		s.Months = m
	}
	s.DebtFree = !open()
	for i := range bal {
		s.Debts[i].Remaining = bal[i]
		if s.Debts[i].PayoffMonth > s.DebtFreeMonth {
			s.DebtFreeMonth = s.Debts[i].PayoffMonth
		}
	}
	if !s.DebtFree {
		s.DebtFreeMonth = 0
	}
	return s
}

func clampRange(v, lo, hi Cents) Cents { return maxCents(lo, minCents(v, hi)) }

// clampDebts copies and clamps debts (at most MaxDebts), recording
// adjustments into a when non-nil.
func clampDebts(in []Debt, a *adjuster) []Debt {
	if a == nil {
		a = &adjuster{}
	}
	if len(in) > MaxDebts {
		a.add("debts", "only the first %d debts are used", MaxDebts)
		in = in[:MaxDebts]
	}
	out := make([]Debt, len(in))
	copy(out, in)
	for i := range out {
		out[i].clamp(fmt.Sprintf("debts[%d]", i), a)
	}
	return out
}

// M2 input limits (PRD §5.2).
const (
	MaxExtraPayment Cents = 50_000_00
	MaxLumpSum      Cents = 10_000_000_00
)

// PayoffInput is the M2 Debt Payoff Planner input.
type PayoffInput struct {
	Debts        []Debt
	Extra        Cents    // extra monthly payment, $0–$50,000
	Strategy     Strategy // default Avalanche
	LumpSum      Cents    // optional one-time payment, default 0
	LumpSumMonth int      // month of the lump sum, 1–600, default 1
}

// DefaultPayoffInput returns the PRD defaults: M1 default debts, $200 extra,
// avalanche, no lump sum.
func DefaultPayoffInput() PayoffInput {
	return PayoffInput{Debts: DefaultDebts(), Extra: 200_00, Strategy: Avalanche, LumpSumMonth: 1}
}

// Clamp normalizes in place and returns what was changed.
func (in *PayoffInput) Clamp() []Adjustment {
	var a adjuster
	in.Debts = clampDebts(in.Debts, &a)
	a.cents("extra", &in.Extra, 0, MaxExtraPayment)
	switch in.Strategy {
	case Avalanche, Snowball:
	default:
		if in.Strategy != "" {
			a.add("strategy", "unknown strategy; using avalanche")
		}
		in.Strategy = Avalanche
	}
	a.cents("lump", &in.LumpSum, 0, MaxLumpSum)
	if in.LumpSumMonth == 0 {
		in.LumpSumMonth = 1
	}
	a.integer("lumpMonth", &in.LumpSumMonth, 1, MaxMonths, "")
	return a.list
}

// PayoffResult is the M2 output.
type PayoffResult struct {
	Input       PayoffInput // the clamped input actually used
	Adjustments []Adjustment
	Baseline    Schedule // minimums only, no rollover
	Plan        Schedule // chosen strategy with rollover and extra
	Alternate   Schedule // same plan with the other strategy
	// NeverPaysOff[i] is true when debt i's minimum is at or below its
	// first-month interest.
	NeverPaysOff []bool
	// MonthsSooner = Baseline.DebtFreeMonth − Plan.DebtFreeMonth; valid
	// when Comparable.
	MonthsSooner int
	// Comparable is true when both baseline and plan pay off within the cap.
	Comparable bool
	// InterestSaved = Baseline.TotalInterest − Plan.TotalInterest (may be
	// understated when the baseline never pays off).
	InterestSaved Cents
	// StrategyDifference = Alternate.TotalInterest − Plan.TotalInterest:
	// positive means the chosen strategy is cheaper.
	StrategyDifference Cents
}

// PlanPayoff runs the M2 Debt Payoff Planner.
func PlanPayoff(in PayoffInput) PayoffResult {
	adj := in.Clamp()
	r := PayoffResult{Input: in, Adjustments: adj}
	r.Baseline = SimulateBaseline(in.Debts)
	r.Plan = SimulatePlan(in.Debts, in.Extra, in.Strategy, in.LumpSum, in.LumpSumMonth)
	r.Alternate = SimulatePlan(in.Debts, in.Extra, in.Strategy.Other(), in.LumpSum, in.LumpSumMonth)
	r.NeverPaysOff = make([]bool, len(in.Debts))
	for i, d := range in.Debts {
		r.NeverPaysOff[i] = d.NeverPaysOff()
	}
	r.Comparable = r.Baseline.DebtFree && r.Plan.DebtFree
	if r.Comparable {
		r.MonthsSooner = r.Baseline.DebtFreeMonth - r.Plan.DebtFreeMonth
	}
	r.InterestSaved = r.Baseline.TotalInterest - r.Plan.TotalInterest
	r.StrategyDifference = r.Alternate.TotalInterest - r.Plan.TotalInterest
	return r
}
