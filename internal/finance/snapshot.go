package finance

import "sort"

// M1 input limits (PRD §5.1).
const (
	MaxSalary         Cents = 1_000_000_00
	MaxTakeHome       Cents = 100_000_00
	MaxMonthlyExpense Cents = 20_000_00
	MaxBalance        Cents = 10_000_000_00
	MaxContribPct           = 100.0
	MaxMatchRatePct         = 200.0
	MaxMatchCapPct          = 25.0
)

// SnapshotInput is the shared M1 Financial Snapshot input.
type SnapshotInput struct {
	Salary          Cents   // gross annual salary, $0–$1,000,000
	TakeHome        Cents   // monthly take-home pay, $0–$100,000
	Rent            Cents   // rent + utilities per month, $0–$20,000
	OtherEssentials Cents   // other essentials per month, $0–$20,000
	Cash            Cents   // cash savings, $0–$10,000,000
	Invested        Cents   // invested balance, $0–$10,000,000
	ContributionPct float64 // 401(k) contribution, % of gross, 0–100
	MatchRatePct    float64 // employer match rate, %, 0–200
	MatchCapPct     float64 // match cap, % of gross, 0–25
	Debts           []Debt  // 0–8 rows
	// EmergencyTargetMonths is the M6 target used for ladder step 5
	// (1–12, default 3).
	EmergencyTargetMonths int
	// HighInterestAPR is the ladder step-4 threshold in percent
	// (0–40; 0 means the default HighInterestAPRPct).
	HighInterestAPR float64
}

// DefaultSnapshotInput returns the PRD §5.1 defaults (persona Maya).
func DefaultSnapshotInput() SnapshotInput {
	return SnapshotInput{
		Salary:                60_000_00,
		TakeHome:              3_900_00,
		Rent:                  1_400_00,
		OtherEssentials:       900_00,
		Cash:                  1_000_00,
		Invested:              0,
		ContributionPct:       2,
		MatchRatePct:          100,
		MatchCapPct:           4,
		Debts:                 DefaultDebts(),
		EmergencyTargetMonths: 3,
		HighInterestAPR:       HighInterestAPRPct,
	}
}

// Clamp normalizes in place and returns what was changed.
func (in *SnapshotInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("sal", &in.Salary, 0, MaxSalary)
	a.cents("th", &in.TakeHome, 0, MaxTakeHome)
	a.cents("rent", &in.Rent, 0, MaxMonthlyExpense)
	a.cents("ess", &in.OtherEssentials, 0, MaxMonthlyExpense)
	a.cents("cash", &in.Cash, 0, MaxBalance)
	a.cents("inv", &in.Invested, 0, MaxBalance)
	a.pct("k401", &in.ContributionPct, 0, MaxContribPct, 0)
	a.pct("mr", &in.MatchRatePct, 0, MaxMatchRatePct, 0)
	a.pct("mc", &in.MatchCapPct, 0, MaxMatchCapPct, 0)
	in.Debts = clampDebts(in.Debts, &a)
	if in.EmergencyTargetMonths == 0 {
		in.EmergencyTargetMonths = 3
	}
	a.integer("efm", &in.EmergencyTargetMonths, MinEmergencyMonths, MaxEmergencyMonths, " months")
	if in.HighInterestAPR == 0 {
		in.HighInterestAPR = HighInterestAPRPct // zero value means "default"
	}
	a.pct("hi", &in.HighInterestAPR, 0, MaxDebtAPRPct, HighInterestAPRPct)
	return a.list
}

// StepStatus is the state of a next-dollar ladder step.
type StepStatus string

// Ladder step states.
const (
	StepDone    StepStatus = "done"
	StepTodo    StepStatus = "todo"
	StepOngoing StepStatus = "ongoing" // step 6 is never "done"
)

// LadderStep is one step of the educational next-dollar ladder.
type LadderStep struct {
	Number int    // 1–6
	Title  string // plain-language step name
	Status StepStatus
	Module string // module that helps: "snapshot", "payoff", "match", "emergency", "payvsinvest"
	// Progress is a 0–1 completion fraction where meaningful (else 0 or 1).
	Progress float64
}

// PaycheckSlice is one segment of the "Where your paycheck goes" bar.
type PaycheckSlice struct {
	Label  string
	Kind   string // "rent", "essentials", "debt", "free", "shortfall"
	Amount Cents  // monthly amount (never negative)
	Share  float64
}

// DebtRow is a debt annotated for the M1 debt-snapshot chart.
type DebtRow struct {
	Index              int // position in the input
	Debt               Debt
	FirstMonthInterest Cents
	NeverPaysOff       bool // show "This payment never pays the debt off"
	HighInterest       bool // APR ≥ the high-interest threshold
}

// SnapshotResult is the M1 output.
type SnapshotResult struct {
	Input       SnapshotInput // clamped input actually used
	Adjustments []Adjustment

	Essentials   Cents // rent + other essentials
	DebtMinimums Cents // Σ minimum payments
	FreeCashFlow Cents // take-home − essentials − minimums (may be negative)
	Overspent    bool  // free cash flow < 0: show the non-judgmental warning
	// RentShare is rent / take-home as a fraction (0.359 = 35.9%).
	// RentOverReference is true above 30%. When take-home is $0 the share
	// is undefined: RentShare is 0, RentShareUndefined is true, and
	// RentOverReference is true if any rent is owed.
	RentShare          float64
	RentOverReference  bool
	RentShareUndefined bool
	// EmergencyMonths is cash / essentials (0 when essentials is 0).
	EmergencyMonths float64

	EmployeeContribution Cents // annual 401(k) deferral
	Over401kLimit        bool  // deferral > Limit401k2026
	MatchCaptured        Cents // per year
	MatchAvailable       Cents // per year
	MatchMissed          Cents // per year
	MatchMissedMonthly   Cents

	TotalDebt   Cents
	WeightedAPR float64 // balance-weighted APR in percent (0 if no debt)
	// DebtFree/DebtFreeMonth come from the M2 baseline (minimums only).
	DebtFree      bool
	DebtFreeMonth int

	Debts      []DebtRow // input order
	DebtsByAPR []DebtRow // sorted by APR desc (chart order)
	Paycheck   []PaycheckSlice
	Ladder     []LadderStep
	NextStep   int // first step that is not done (1–6)
}

// Snapshot computes the M1 Financial Snapshot.
func Snapshot(in SnapshotInput) SnapshotResult {
	adj := in.Clamp()
	r := SnapshotResult{Input: in, Adjustments: adj}

	r.Essentials = in.Rent + in.OtherEssentials
	for _, d := range in.Debts {
		r.DebtMinimums += d.MinPayment
		r.TotalDebt += d.Balance
	}
	r.FreeCashFlow = in.TakeHome - r.Essentials - r.DebtMinimums
	r.Overspent = r.FreeCashFlow < 0
	r.RentShare = ratio(in.Rent, in.TakeHome)
	r.RentOverReference = r.RentShare*100 > RentShareReferencePct
	if in.TakeHome == 0 {
		r.RentShareUndefined = true
		r.RentOverReference = in.Rent > 0
	}
	r.EmergencyMonths = ratio(in.Cash, r.Essentials)

	m := ComputeMatch(in.Salary, in.ContributionPct, in.MatchRatePct, in.MatchCapPct)
	r.EmployeeContribution = m.Employee
	r.Over401kLimit = m.Employee > Limit401k2026
	r.MatchCaptured, r.MatchAvailable, r.MatchMissed = m.Captured, m.Available, m.Missed
	r.MatchMissedMonthly = roundCents(float64(m.Missed) / 12)

	var wsum float64
	hasHigh := false
	for i, d := range in.Debts {
		wsum += float64(d.Balance) * d.APR
		row := DebtRow{
			Index:              i,
			Debt:               d,
			FirstMonthInterest: d.FirstMonthInterest(),
			NeverPaysOff:       d.NeverPaysOff(),
			HighInterest:       d.APR >= in.HighInterestAPR,
		}
		if row.HighInterest && d.Balance > 0 {
			hasHigh = true
		}
		r.Debts = append(r.Debts, row)
	}
	if r.TotalDebt > 0 {
		r.WeightedAPR = wsum / float64(r.TotalDebt)
	}
	r.DebtsByAPR = append([]DebtRow(nil), r.Debts...)
	sort.SliceStable(r.DebtsByAPR, func(i, j int) bool { return r.DebtsByAPR[i].Debt.APR > r.DebtsByAPR[j].Debt.APR })

	base := SimulateBaseline(in.Debts)
	r.DebtFree, r.DebtFreeMonth = base.DebtFree, base.DebtFreeMonth

	r.Paycheck = paycheckSlices(in, r)

	starter := maxCents(StarterEmergencyFund, r.Essentials)
	target := r.Essentials * Cents(in.EmergencyTargetMonths)
	missedProgress := 1.0
	if m.Available > 0 {
		missedProgress = float64(m.Captured) / float64(m.Available)
	}
	r.Ladder = []LadderStep{
		{1, "Pay every minimum", status(!r.Overspent), "snapshot", boolF(!r.Overspent)},
		{2, "Starter emergency fund (" + starter.WholeDollars() + ")", status(in.Cash >= starter), "emergency", progress(in.Cash, starter)},
		{3, "Capture the full employer match", status(m.Missed == 0), "match", missedProgress},
		{4, "Pay down debt at " + fmtNum(in.HighInterestAPR) + "% APR or more", status(!hasHigh), "payoff", boolF(!hasHigh)},
		{5, "Grow the emergency fund to " + itoa(in.EmergencyTargetMonths) + " months", status(in.Cash >= target), "emergency", progress(in.Cash, target)},
		{6, "Invest more and/or prepay lower-rate debt", StepOngoing, "payvsinvest", 0},
	}
	r.NextStep = 6
	for _, s := range r.Ladder {
		if s.Status != StepDone {
			r.NextStep = s.Number
			break
		}
	}
	return r
}

func paycheckSlices(in SnapshotInput, r SnapshotResult) []PaycheckSlice {
	// Shares are of take-home; when outflows exceed take-home, shares are of
	// total outflow and a "shortfall" slice is not added (FreeCashFlow < 0
	// is reported separately).
	whole := in.TakeHome
	if out := r.Essentials + r.DebtMinimums; out > whole {
		whole = out
	}
	add := func(s []PaycheckSlice, label, kind string, amt Cents) []PaycheckSlice {
		return append(s, PaycheckSlice{Label: label, Kind: kind, Amount: amt, Share: ratio(amt, whole)})
	}
	var s []PaycheckSlice
	s = add(s, "Rent + utilities", "rent", in.Rent)
	s = add(s, "Other essentials", "essentials", in.OtherEssentials)
	for _, d := range in.Debts {
		label := d.Label
		if label == "" {
			label = string(d.Type)
		}
		s = add(s, label+" minimum", "debt", d.MinPayment)
	}
	s = add(s, "Free cash", "free", maxCents(0, r.FreeCashFlow))
	return s
}

func status(done bool) StepStatus {
	if done {
		return StepDone
	}
	return StepTodo
}

func boolF(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func progress(have, want Cents) float64 {
	if want <= 0 || have >= want {
		return 1
	}
	if have <= 0 {
		return 0
	}
	return float64(have) / float64(want)
}

func itoa(i int) string { return fmtNum(float64(i)) }
