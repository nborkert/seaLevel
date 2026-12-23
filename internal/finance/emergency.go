package finance

// M6 input limits (PRD §5.6).
const (
	MinEmergencyMonths       = 1
	MaxEmergencyMonths       = 12
	MaxMonthlySaving   Cents = 50_000_00
	MaxSavingsAPYPct         = 10.0
	// emergencyMinSeriesMonths is the shortest progress series returned.
	emergencyMinSeriesMonths = 12
	// emergencyNotReachedMonths is the series length when the goal is not
	// reached ("not reached" has no goal marker).
	emergencyNotReachedMonths = 60
)

// EmergencyGuideMonths are the dotted guide lines (1, 3, 6 months).
var EmergencyGuideMonths = []int{1, 3, 6}

// EmergencyComparisonSavings are the M6 saving-rate comparison amounts.
var EmergencyComparisonSavings = []Cents{100_00, 250_00, 500_00}

// EmergencyInput is the M6 Emergency Fund Builder input.
type EmergencyInput struct {
	Essentials    Cents   // monthly essentials, $0–$40,000 (from M1)
	TargetMonths  int     // 1–12, default 3
	Savings       Cents   // current savings, $0–$10,000,000
	MonthlySaving Cents   // $0–$50,000, default $250
	APYPct        float64 // savings APY, 0–10, default 0
}

// DefaultEmergencyInput returns the M1-derived defaults ($2,300 essentials).
func DefaultEmergencyInput() EmergencyInput {
	return EmergencyInput{Essentials: 2_300_00, TargetMonths: 3, Savings: 1_000_00, MonthlySaving: 250_00}
}

// Clamp normalizes in place and returns what was changed.
func (in *EmergencyInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("ess", &in.Essentials, 0, 2*MaxMonthlyExpense)
	a.integer("efm", &in.TargetMonths, MinEmergencyMonths, MaxEmergencyMonths, " months")
	a.cents("cash", &in.Savings, 0, MaxBalance)
	a.cents("save", &in.MonthlySaving, 0, MaxMonthlySaving)
	a.pct("apy", &in.APYPct, 0, MaxSavingsAPYPct, 0)
	return a.list
}

// EmergencyGuide is one dotted guide line (N months of essentials).
type EmergencyGuide struct {
	Months int
	Amount Cents
}

// EmergencyGoal is time-to-goal for one saving rate.
type EmergencyGoal struct {
	MonthlySaving Cents
	Reached       bool // false: "Not reached at $0/month" (or beyond 600 months)
	Months        int  // months to reach the target; valid when Reached
}

// EmergencyResult is the M6 output. Balance is monthly, [0] = today.
type EmergencyResult struct {
	Input          EmergencyInput
	Adjustments    []Adjustment
	Target         Cents   // essentials × target months
	CoverageMonths float64 // savings / essentials (0 when essentials is 0)
	AlreadyReached bool    // savings ≥ target: "Target reached"
	Goal           EmergencyGoal
	Balance        []Cents
	Guides         []EmergencyGuide
	Comparison     []EmergencyGoal // at $100, $250, $500/month
}

// EmergencyFund computes M6.
func EmergencyFund(in EmergencyInput) EmergencyResult {
	adj := in.Clamp()
	r := EmergencyResult{Input: in, Adjustments: adj}
	r.Target = in.Essentials * Cents(in.TargetMonths)
	r.CoverageMonths = ratio(in.Savings, in.Essentials)
	r.AlreadyReached = in.Savings >= r.Target
	rm := MonthlyRate(in.APYPct)

	r.Goal = timeToGoal(in.Savings, in.MonthlySaving, r.Target, rm)
	n := emergencyNotReachedMonths
	if r.Goal.Reached {
		n = max(r.Goal.Months, emergencyMinSeriesMonths)
	}
	r.Balance = make([]Cents, n+1)
	v := float64(in.Savings)
	r.Balance[0] = in.Savings
	for m := 1; m <= n; m++ {
		v = v*(1+rm) + float64(in.MonthlySaving)
		r.Balance[m] = roundCents(v)
	}
	for _, g := range EmergencyGuideMonths {
		r.Guides = append(r.Guides, EmergencyGuide{Months: g, Amount: in.Essentials * Cents(g)})
	}
	for _, s := range EmergencyComparisonSavings {
		r.Comparison = append(r.Comparison, timeToGoal(in.Savings, s, r.Target, rm))
	}
	return r
}

// timeToGoal simulates month by month (growth, then end-of-month deposit)
// until the balance reaches target, up to MaxMonths. Per PRD §5.6, a $0
// monthly saving with savings below target is "not reached" (even if APY
// interest alone would eventually get there).
func timeToGoal(savings, monthly, target Cents, rm float64) EmergencyGoal {
	g := EmergencyGoal{MonthlySaving: monthly}
	if savings >= target {
		g.Reached = true
		return g
	}
	if monthly <= 0 {
		return g
	}
	v := float64(savings)
	for m := 1; m <= MaxMonths; m++ {
		v = v*(1+rm) + float64(monthly)
		if roundCents(v) >= target {
			g.Reached, g.Months = true, m
			return g
		}
	}
	return g
}
