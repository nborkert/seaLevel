package finance

// M5 input limits (PRD §5.5).
const (
	MaxMonthlyInvestment Cents = 50_000_00
	MinCurrentAge              = 18
	MaxCurrentAge              = 70
	MaxTargetAge               = 80
	MaxDelayYears              = 30
)

// DelayCurveYears are the delays shown in the M5 small multiple.
var DelayCurveYears = []int{0, 1, 3, 5, 10}

// WaitInput is the M5 Cost of Waiting input.
type WaitInput struct {
	Monthly      Cents   // monthly investment, $0–$50,000
	CurrentAge   int     // 18–70
	TargetAge    int     // > current, ≤ 80, and at most 50 years away
	DelayYears   int     // 0–30, at most the years to target
	ReturnPct    float64 // −5–15, default 7
	StartBalance Cents   // $0–$10,000,000 (from M1 invested balance)
}

// DefaultWaitInput returns the PRD §5.5 defaults.
func DefaultWaitInput() WaitInput {
	return WaitInput{Monthly: 300_00, CurrentAge: 25, TargetAge: 65, DelayYears: 5, ReturnPct: DefaultReturnPct}
}

// Clamp normalizes in place and returns what was changed.
func (in *WaitInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("amt", &in.Monthly, 0, MaxMonthlyInvestment)
	a.integer("age", &in.CurrentAge, MinCurrentAge, MaxCurrentAge, "")
	if in.TargetAge <= in.CurrentAge {
		a.add("target", "must be after the current age; set to %d", in.CurrentAge+1)
		in.TargetAge = in.CurrentAge + 1
	}
	a.integer("target", &in.TargetAge, in.CurrentAge+1, MaxTargetAge, "")
	if maxT := in.CurrentAge + MaxMonths/12; in.TargetAge > maxT {
		a.add("target", "limited to 50 years from now (age %d)", maxT)
		in.TargetAge = maxT
	}
	a.integer("delay", &in.DelayYears, 0, MaxDelayYears, " years")
	if span := in.TargetAge - in.CurrentAge; in.DelayYears > span {
		a.add("delay", "limited to the %d years until the target age", span)
		in.DelayYears = span
	}
	a.pct("ret", &in.ReturnPct, MinReturnPct, MaxReturnPct, DefaultReturnPct)
	a.cents("start", &in.StartBalance, 0, MaxBalance)
	return a.list
}

// DelayPoint is one bar of the delay small multiple.
type DelayPoint struct {
	DelayYears   int
	FinalBalance Cents
	Cost         Cents // FV(now) − FV(with this delay)
}

// WaitResult is the M5 output. Series are monthly, [0] = today, so month m
// corresponds to age CurrentAge + m/12.
type WaitResult struct {
	Input       WaitInput
	Adjustments []Adjustment
	Months      int // (target − current) × 12

	Now   Growth // start now
	Later Growth // start after the delay

	FVNow, FVLater           Cents
	ContribNow, ContribLater Cents // includes the start balance
	GrowthNow, GrowthLater   Cents // FV − contributions
	CostOfWaiting            Cents // FVNow − FVLater

	// CatchUpMonthly is the monthly amount that, started after the delay,
	// reaches FVNow. CatchUpPossible is false when no months remain after
	// the delay (and FVNow exceeds what the start balance alone reaches).
	CatchUpMonthly  Cents
	CatchUpPossible bool

	DelayCurve []DelayPoint // delays 0, 1, 3, 5, 10 that fit the horizon
}

// CostOfWaiting computes M5.
func CostOfWaiting(in WaitInput) WaitResult {
	adj := in.Clamp()
	r := WaitResult{Input: in, Adjustments: adj}
	r.Months = (in.TargetAge - in.CurrentAge) * 12
	delay := in.DelayYears * 12
	rm := MonthlyRate(in.ReturnPct)

	r.Now = growDelayed(in.StartBalance, in.Monthly, 0, r.Months, rm)
	r.Later = growDelayed(in.StartBalance, in.Monthly, delay, r.Months, rm)
	r.FVNow, r.ContribNow = r.Now.Final()
	r.FVLater, r.ContribLater = r.Later.Final()
	r.GrowthNow, r.GrowthLater = r.FVNow-r.ContribNow, r.FVLater-r.ContribLater
	r.CostOfWaiting = r.FVNow - r.FVLater

	n := r.Months - delay
	// Grow the start balance with the same month-by-month loop as FVNow so
	// float noise cannot create a phantom 1¢ catch-up.
	startGrown, _ := growDelayed(in.StartBalance, 0, 0, r.Months, rm).Final()
	need := float64(r.FVNow - startGrown)
	switch {
	case r.CostOfWaiting <= 0:
		// Nothing to catch up: keep investing the same amount.
		r.CatchUpPossible = true
		r.CatchUpMonthly = in.Monthly
	case need <= 0:
		r.CatchUpPossible = true
	case n > 0:
		r.CatchUpPossible = true
		r.CatchUpMonthly = roundCents(need / AnnuityFactor(rm, n))
		// Round up to the cent so the catch-up never falls short.
		if float64(r.CatchUpMonthly)*AnnuityFactor(rm, n) < need {
			r.CatchUpMonthly++
		}
	}

	for _, y := range DelayCurveYears {
		if y*12 > r.Months {
			continue
		}
		fv, _ := growDelayed(in.StartBalance, in.Monthly, y*12, r.Months, rm).Final()
		r.DelayCurve = append(r.DelayCurve, DelayPoint{DelayYears: y, FinalBalance: fv, Cost: r.FVNow - fv})
	}
	return r
}

// growDelayed grows start for months, contributing monthly at the end of
// each month after the first delay months.
func growDelayed(start, monthly Cents, delay, months int, rm float64) Growth {
	months = clampInt(months, 0, MaxMonths)
	g := Growth{Contributions: make([]Cents, months+1), Balance: make([]Cents, months+1)}
	v := float64(start)
	contrib := start
	g.Contributions[0], g.Balance[0] = start, start
	for m := 1; m <= months; m++ {
		v *= 1 + rm
		if m > delay {
			v += float64(monthly)
			contrib += monthly
		}
		g.Balance[m] = roundCents(v)
		g.Contributions[m] = contrib
	}
	return g
}
