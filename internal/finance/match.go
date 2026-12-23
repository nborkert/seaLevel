package finance

import "math"

// MatchAmounts are the annual employer-match figures for one salary/formula.
type MatchAmounts struct {
	Employee  Cents // salary × contribution %
	Captured  Cents // salary × min(contribution, cap) × rate
	Available Cents // salary × cap × rate
	Missed    Cents // Available − Captured
}

// ComputeMatch applies the PRD §5.1/§5.3 match formulas (all percents).
// Inputs are clamped to their PRD ranges.
func ComputeMatch(salary Cents, contributionPct, matchRatePct, capPct float64) MatchAmounts {
	salary = clampRange(salary, 0, MaxSalary)
	contributionPct = clampF(contributionPct, 0, MaxContribPct)
	matchRatePct = clampF(matchRatePct, 0, MaxMatchRatePct)
	capPct = clampF(capPct, 0, MaxMatchCapPct)
	return computeMatch(salary, contributionPct, matchRatePct, capPct)
}

// computeMatch is ComputeMatch without input clamping (the salary-growth
// projection may exceed the salary input maximum).
func computeMatch(salary Cents, contributionPct, matchRatePct, capPct float64) MatchAmounts {
	m := MatchAmounts{
		Employee:  pctOf(salary, contributionPct),
		Captured:  roundCents(float64(salary) * math.Min(contributionPct, capPct) / 100 * matchRatePct / 100),
		Available: roundCents(float64(salary) * capPct / 100 * matchRatePct / 100),
	}
	m.Missed = maxCents(0, m.Available-m.Captured)
	return m
}

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return math.Max(lo, math.Min(hi, v))
}

// M3 input limits (PRD §5.3).
const (
	MinYears           = 1
	MaxYears           = 50
	MinReturnPct       = -5.0
	MaxReturnPct       = 15.0
	MaxSalaryGrowthPct = 10.0
)

// MatchInput is the M3 Employer Match Check input.
type MatchInput struct {
	Salary          Cents
	ContributionPct float64
	MatchRatePct    float64
	MatchCapPct     float64
	Years           int     // years to grow, 1–50, default 40
	ReturnPct       float64 // expected annual return, −5–15, default 7
	SalaryGrowthPct float64 // 0–10, default 0; salary steps up every 12 months
}

// DefaultMatchInput returns the PRD §5.3 defaults.
func DefaultMatchInput() MatchInput {
	return MatchInput{Salary: 60_000_00, ContributionPct: 2, MatchRatePct: 100, MatchCapPct: 4, Years: 40, ReturnPct: DefaultReturnPct}
}

// Clamp normalizes in place and returns what was changed.
func (in *MatchInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("sal", &in.Salary, 0, MaxSalary)
	a.pct("k401", &in.ContributionPct, 0, MaxContribPct, 0)
	a.pct("mr", &in.MatchRatePct, 0, MaxMatchRatePct, 0)
	a.pct("mc", &in.MatchCapPct, 0, MaxMatchCapPct, 0)
	a.integer("years", &in.Years, MinYears, MaxYears, " years")
	a.pct("ret", &in.ReturnPct, MinReturnPct, MaxReturnPct, DefaultReturnPct)
	a.pct("sg", &in.SalaryGrowthPct, 0, MaxSalaryGrowthPct, 0)
	return a.list
}

// Growth is a contributions-vs-growth series pair. Index = month; [0] = start.
// Growth at month m is Balance[m] − Contributions[m].
type Growth struct {
	Contributions []Cents // cumulative amount put in (including any start balance)
	Balance       []Cents // account value
}

// Final returns the last balance and cumulative contributions.
func (g Growth) Final() (balance, contributions Cents) {
	if len(g.Balance) == 0 {
		return 0, 0
	}
	return g.Balance[len(g.Balance)-1], g.Contributions[len(g.Contributions)-1]
}

// CurvePoint is one point of the match curve (contribution % → annual match).
type CurvePoint struct {
	ContributionPct float64
	MatchAnnual     Cents
}

// MatchResult is the M3 output.
type MatchResult struct {
	Input       MatchInput
	Adjustments []Adjustment

	Now   MatchAmounts // at the current contribution (year 1)
	AtCap MatchAmounts // if the contribution were raised to the cap
	// MissedMonthly = (available − captured) / 12, year 1.
	MissedMonthly Cents
	FullMatch     bool    // missed == 0: "You're getting the full match"
	ContributeTo  float64 // "Contribute X% to get the full match" (the cap)
	// TakeHomeChangeMonthly estimates the monthly take-home reduction from
	// raising the contribution to the cap: (cap − c) × salary / 12 × (1 − 22%).
	// 0 when already at or above the cap.
	TakeHomeChangeMonthly Cents
	Over401kLimit         bool // current deferral > the 2026 limit

	// MissedGrowth is the cumulative missed match (Contributions) and its
	// future value (Balance) month by month over Years.
	MissedGrowth       Growth
	FutureValueMissed  Cents // MissedGrowth final balance (AC3.2)
	TotalMissed        Cents // Σ missed contributions
	Curve              []CurvePoint
	CurveMarker        CurvePoint // the user's position on the curve
	MarkerOnFlat       bool       // contribution ≥ cap (AC3.3)
	Limit401k          Cents
	AssumedMarginalTax float64
}

// MatchCheck computes M3 Employer Match Check.
func MatchCheck(in MatchInput) MatchResult {
	adj := in.Clamp()
	r := MatchResult{Input: in, Adjustments: adj, Limit401k: Limit401k2026, AssumedMarginalTax: AssumedMarginalTaxPct}
	r.Now = ComputeMatch(in.Salary, in.ContributionPct, in.MatchRatePct, in.MatchCapPct)
	r.AtCap = ComputeMatch(in.Salary, math.Max(in.ContributionPct, in.MatchCapPct), in.MatchRatePct, in.MatchCapPct)
	r.MissedMonthly = roundCents(float64(r.Now.Missed) / 12)
	r.FullMatch = r.Now.Missed == 0
	r.ContributeTo = in.MatchCapPct
	r.Over401kLimit = r.Now.Employee > Limit401k2026
	if gap := in.MatchCapPct - in.ContributionPct; gap > 0 {
		r.TakeHomeChangeMonthly = roundCents(gap / 100 * float64(in.Salary) / 12 * (1 - AssumedMarginalTaxPct/100))
	}

	months := in.Years * 12
	rm := MonthlyRate(in.ReturnPct)
	g := Growth{Contributions: make([]Cents, months+1), Balance: make([]Cents, months+1)}
	var value float64
	var contrib Cents
	salary := in.Salary
	missed := r.MissedMonthly
	for m := 1; m <= months; m++ {
		if m > 1 && (m-1)%12 == 0 && in.SalaryGrowthPct > 0 {
			salary = clampRange(roundCents(float64(salary)*(1+in.SalaryGrowthPct/100)), 0, MaxCents)
			missed = roundCents(float64(computeMatch(salary, in.ContributionPct, in.MatchRatePct, in.MatchCapPct).Missed) / 12)
		}
		value = value*(1+rm) + float64(missed)
		contrib += missed
		g.Balance[m] = roundCents(value)
		g.Contributions[m] = contrib
	}
	r.MissedGrowth = g
	r.FutureValueMissed, r.TotalMissed = g.Final()

	for c := 0.0; c <= 10.0001; c += 0.5 {
		r.Curve = append(r.Curve, CurvePoint{c, ComputeMatch(in.Salary, c, in.MatchRatePct, in.MatchCapPct).Captured})
	}
	r.CurveMarker = CurvePoint{in.ContributionPct, r.Now.Captured}
	r.MarkerOnFlat = in.ContributionPct >= in.MatchCapPct
	return r
}
