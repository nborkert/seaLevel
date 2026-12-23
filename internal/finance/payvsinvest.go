package finance

import "math"

// M4 input limits and constants (PRD §5.4).
const (
	MaxPayVsInvestExtra Cents = 10_000_00
	MinHorizonMonths          = 12
	// BreakEvenMinPct / BreakEvenMaxPct bound the break-even search.
	BreakEvenMinPct = -5.0
	BreakEvenMaxPct = 20.0
	// BreakEvenPrecisionPct is the bisection stopping width (0.01%).
	BreakEvenPrecisionPct = 0.01
	// SmallDifferenceFraction: a horizon gap below this share of the larger
	// net worth is labeled "a small difference".
	SmallDifferenceFraction = 0.02
)

// SensitivityReturnsPct are the returns shown in the M4 sensitivity strip.
var SensitivityReturnsPct = []float64{3, 5, 7, 9}

// PayVsInvestInput is the M4 input.
type PayVsInvestInput struct {
	Debt      Debt    // target debt
	Extra     Cents   // extra per month, $0–$10,000
	Months    int     // horizon, 12–600, default 120
	ReturnPct float64 // expected return, −5–15, default 7
}

// DefaultPayVsInvestInput returns the M4 defaults: $30,000 at 6.39% with a
// $338.97 minimum, $200 extra, 120 months, 7%.
func DefaultPayVsInvestInput() PayVsInvestInput {
	return PayVsInvestInput{
		Debt:      Debt{Type: DebtStudent, Label: "Student loan", Balance: 30_000_00, APR: 6.39, MinPayment: 338_97},
		Extra:     200_00,
		Months:    120,
		ReturnPct: DefaultReturnPct,
	}
}

// Clamp normalizes in place and returns what was changed.
func (in *PayVsInvestInput) Clamp() []Adjustment {
	var a adjuster
	in.Debt.clamp("debt", &a)
	a.cents("extra", &in.Extra, 0, MaxPayVsInvestExtra)
	a.integer("months", &in.Months, MinHorizonMonths, MaxMonths, " months")
	a.pct("ret", &in.ReturnPct, MinReturnPct, MaxReturnPct, DefaultReturnPct)
	return a.list
}

// Path is one M4 scenario. Series are indexed by month; [0] = today.
type Path struct {
	DebtFree      bool
	DebtFreeMonth int     // valid when DebtFree
	Debt          []Cents // remaining debt balance
	Investments   []Cents // investment value
	NetWorth      []Cents // investments − debt
	Final         Cents   // NetWorth at the horizon
	InterestPaid  Cents
	Invested      Cents // Σ contributions to investments
}

// Leader names which path is ahead at the horizon.
type Leader string

// Leaders.
const (
	LeaderPrepay Leader = "prepay"
	LeaderInvest Leader = "invest"
	LeaderTie    Leader = "tie"
)

// BreakEven is the return at which both paths end equal.
type BreakEven struct {
	// Found is true when a break-even lies within [−5%, 20%]; RatePct is
	// then the return (percent, within 0.01%).
	Found   bool
	RatePct float64
	// NotApplicable: the two paths are identical at every return (no extra,
	// or no debt balance), so there is no break-even to show.
	NotApplicable bool
	// AboveMax: prepaying wins even at 20% ("> 20%").
	AboveMax bool
	// BelowMin: investing wins even at −5% ("< −5%").
	BelowMin bool
}

// SensitivityPoint is one bar of the return-sensitivity strip.
type SensitivityPoint struct {
	ReturnPct  float64
	Prepay     Cents // path A horizon net worth
	Invest     Cents // path B horizon net worth
	Difference Cents // B − A
}

// PayVsInvestResult is the M4 output.
type PayVsInvestResult struct {
	Input       PayVsInvestInput
	Adjustments []Adjustment
	Outflow     Cents // M = minimum + extra, the same for both paths
	Prepay      Path  // path A
	Invest      Path  // path B
	Difference  Cents // Invest.Final − Prepay.Final
	Leader      Leader
	// SmallDifference is true when |Difference| is under 2% of the larger
	// horizon net worth.
	SmallDifference bool
	// NoExtra: extra is $0, the paths are identical ("Enter an extra amount
	// to compare").
	NoExtra bool
	// NoDebt: the target debt's balance is $0, so both paths invest the
	// full outflow every month ("No debt to compare").
	NoDebt bool
	// LeadChanges are months at which the sign of (B − A) net worth flips.
	LeadChanges []int
	BreakEven   BreakEven
	Sensitivity []SensitivityPoint
	// MinNeverPaysOff: the minimum is at or below the first month's interest.
	MinNeverPaysOff bool
}

// PayVsInvest computes M4 Pay Extra on Loans vs. Invest the Difference.
func PayVsInvest(in PayVsInvestInput) PayVsInvestResult {
	adj := in.Clamp()
	r := PayVsInvestResult{Input: in, Adjustments: adj, NoExtra: in.Extra == 0, NoDebt: in.Debt.Balance == 0}
	r.Outflow = in.Debt.MinPayment + in.Extra
	r.MinNeverPaysOff = in.Debt.NeverPaysOff()
	rm := MonthlyRate(in.ReturnPct)
	r.Prepay = simulatePath(in.Debt, r.Outflow, r.Outflow, in.Months, rm)
	r.Invest = simulatePath(in.Debt, in.Debt.MinPayment, r.Outflow, in.Months, rm)
	r.Difference = r.Invest.Final - r.Prepay.Final
	switch {
	case r.Difference > 0:
		r.Leader = LeaderInvest
	case r.Difference < 0:
		r.Leader = LeaderPrepay
	default:
		r.Leader = LeaderTie
	}
	big := math.Max(math.Abs(float64(r.Invest.Final)), math.Abs(float64(r.Prepay.Final)))
	r.SmallDifference = math.Abs(float64(r.Difference)) < SmallDifferenceFraction*big

	prev := 0
	for m := 1; m <= in.Months; m++ {
		d := r.Invest.NetWorth[m] - r.Prepay.NetWorth[m]
		s := 0
		if d > 0 {
			s = 1
		} else if d < 0 {
			s = -1
		}
		if s != 0 {
			if prev != 0 && s != prev {
				r.LeadChanges = append(r.LeadChanges, m)
			}
			prev = s
		}
	}

	for _, ret := range SensitivityReturnsPct {
		a, b := horizonNetWorths(in, ret)
		r.Sensitivity = append(r.Sensitivity, SensitivityPoint{ReturnPct: ret, Prepay: a, Invest: b, Difference: b - a})
	}
	if r.NoExtra || r.NoDebt {
		r.BreakEven = BreakEven{NotApplicable: true}
	} else {
		r.BreakEven = breakEven(in)
	}
	return r
}

// horizonNetWorths returns (A, B) horizon net worth at return ret (percent).
func horizonNetWorths(in PayVsInvestInput, ret float64) (Cents, Cents) {
	rm := MonthlyRate(ret)
	m := in.Debt.MinPayment + in.Extra
	return simulatePath(in.Debt, m, m, in.Months, rm).Final,
		simulatePath(in.Debt, in.Debt.MinPayment, m, in.Months, rm).Final
}

// breakEven bisects f(r) = B(r) − A(r) over [−5%, 20%] to 0.01%.
func breakEven(in PayVsInvestInput) BreakEven {
	f := func(ret float64) float64 {
		a, b := horizonNetWorths(in, ret)
		return float64(b - a)
	}
	lo, hi := BreakEvenMinPct, BreakEvenMaxPct
	flo, fhi := f(lo), f(hi)
	switch {
	case flo == 0 && fhi == 0:
		return BreakEven{NotApplicable: true}
	case flo >= 0 && fhi >= 0:
		if flo == 0 {
			return BreakEven{Found: true, RatePct: lo}
		}
		return BreakEven{BelowMin: true}
	case flo <= 0 && fhi <= 0:
		if fhi == 0 {
			return BreakEven{Found: true, RatePct: hi}
		}
		return BreakEven{AboveMax: true}
	}
	// flo < 0 < fhi (or reversed, handled generically). ≤ 12 iterations.
	for i := 0; i < 64 && hi-lo > BreakEvenPrecisionPct/2; i++ {
		mid := (lo + hi) / 2
		fm := f(mid)
		if (fm < 0) == (flo < 0) {
			lo, flo = mid, fm
		} else {
			hi = mid
		}
	}
	return BreakEven{Found: true, RatePct: (lo + hi) / 2}
}

// simulatePath pays debtPay toward the debt each month (capped at the
// balance) and invests the rest of outflow. After payoff all of outflow is
// invested. Debt interest follows the PRD debt convention; investments grow
// then receive end-of-month contributions.
func simulatePath(d Debt, debtPay, outflow Cents, months int, rm float64) Path {
	months = clampInt(months, 0, MaxMonths)
	p := Path{
		Debt:        make([]Cents, months+1),
		Investments: make([]Cents, months+1),
		NetWorth:    make([]Cents, months+1),
	}
	bal := d.Balance
	p.Debt[0], p.NetWorth[0] = bal, -bal
	if bal == 0 {
		p.DebtFree = true
	}
	var inv float64
	for m := 1; m <= months; m++ {
		contrib := outflow
		if bal > 0 {
			in := minCents(MonthlyInterest(bal, d.APR), MaxCents-bal)
			bal += in
			p.InterestPaid = addSat(p.InterestPaid, in)
			pay := minCents(debtPay, bal)
			bal -= pay
			contrib = outflow - pay
			if bal == 0 {
				p.DebtFree, p.DebtFreeMonth = true, m
			}
		}
		inv = inv*(1+rm) + float64(contrib)
		p.Invested += contrib
		p.Debt[m] = bal
		p.Investments[m] = roundCents(inv)
		p.NetWorth[m] = p.Investments[m] - bal
	}
	p.Final = p.NetWorth[months]
	return p
}
