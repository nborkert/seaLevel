package finance

import "sort"

// M8 Planning for a Baby (PRD §5.8). Everything is integer cents with
// half-up rounding. Fractions that the PRD writes as decimals are kept
// exact: the leave length L = weeks × 12/52 = 3·weeks/13 months, so each
// month's leave fraction is a whole number of thirteenths; percentages
// (leave pay, cost share) are kept in hundredths of a percent.

// FilingStatus selects the tax-credit thresholds (PRD §5.8 `fs`).
type FilingStatus string

// Filing statuses. Single also covers head of household.
const (
	FilingSingle FilingStatus = "s"
	FilingJoint  FilingStatus = "j"
)

// BabyRules is the versioned table of 2026 federal constants M8 uses
// (PRD §5.8 "Config constants"). Each value is listed, with its source, on
// the "About our numbers" page.
type BabyRules struct {
	Version      string
	LastVerified string // ISO date

	// Child Tax Credit.
	CTC                Cents // per child
	ACTCMax            Cents // refundable part; used in a notice only
	CTCPhaseoutPer1000 Cents // reduction per $1,000 (or fraction) over the threshold
	CTCThresholdSingle Cents
	CTCThresholdJoint  Cents

	// Child and Dependent Care Credit: expense limit for one child and the
	// rate schedule (whole percentage points).
	CDCCExpenseLimit1 Cents
	CDCCTopRate       int   // at AGI ≤ CDCCTopRateAGI
	CDCCTopRateAGI    Cents // 15,000
	CDCCFirstStep     Cents // 1 point per 2,000 above CDCCTopRateAGI …
	CDCCMidRate       int   // … down to 35
	CDCCUpperSingle   Cents // 35 holds until 75,000 (s) …
	CDCCUpperJoint    Cents // … or 150,000 (j)
	CDCCStepSingle    Cents // then 1 point per 2,000 (s) …
	CDCCStepJoint     Cents // … or 4,000 (j)
	CDCCFloorRate     int   // down to 20

	// Dependent Care FSA limit and the tax rates used to value it.
	DCFSALimit Cents
	// MarginalTaxBP and FICABP are basis points (22% = 2200, 7.65% = 765).
	MarginalTaxBP int64
	FICABP        int64

	// Source URLs (PRD §2.3).
	CTCSourceURL, CDCCSourceURL, DCFSASourceURL string
}

// Baby2026 holds the 2026 rules (last verified 2026-12-20).
var Baby2026 = BabyRules{
	Version:            "2026",
	LastVerified:       "2026-12-20",
	CTC:                2_200_00,
	ACTCMax:            1_700_00,
	CTCPhaseoutPer1000: 50_00,
	CTCThresholdSingle: 200_000_00,
	CTCThresholdJoint:  400_000_00,
	CDCCExpenseLimit1:  3_000_00,
	CDCCTopRate:        50,
	CDCCTopRateAGI:     15_000_00,
	CDCCFirstStep:      2_000_00,
	CDCCMidRate:        35,
	CDCCUpperSingle:    75_000_00,
	CDCCUpperJoint:     150_000_00,
	CDCCStepSingle:     2_000_00,
	CDCCStepJoint:      4_000_00,
	CDCCFloorRate:      20,
	DCFSALimit:         7_500_00,
	MarginalTaxBP:      int64(AssumedMarginalTaxPct * 100),
	FICABP:             765,
	CTCSourceURL:       "https://www.kiplinger.com/taxes/child-tax-credit-faqs",
	CDCCSourceURL:      "https://www.irs.gov/pub/irs-prior/i2441--2026.pdf",
	DCFSASourceURL:     "https://natlawreview.com/article/dependent-care-fsa-limit-increased-7500-2026",
}

// FICARatePct is the employee FICA rate used to value FSA savings (7.65%).
const FICARatePct = 7.65

// M8 input limits and defaults (PRD §5.8 inputs table).
const (
	MaxBabyArrivalMonths       = 120
	MaxBabyChildcare     Cents = 10_000_00
	MaxBabyOtherCosts    Cents = 5_000_00
	MaxBabyInsurance     Cents = 3_000_00
	MaxBabyOneTime       Cents = 100_000_00
	MaxBabyLeaveWeeks          = 52
	MaxBabySaved         Cents = 1_000_000_00

	DefaultBabyArrivalMonths       = 24
	DefaultBabyChildcare     Cents = 1_250_00
	DefaultBabyOtherCosts    Cents = 500_00
	DefaultBabyInsurance     Cents = 243_00
	DefaultBabyOneTime       Cents = 4_550_00
	DefaultBabyLeaveWeeks          = 12
	DefaultBabySharePct            = 50.0

	// BabyYearMonths is the length of "year one".
	BabyYearMonths = 12
	// leaveDen is the denominator of every leave fraction: L = 3·weeks/13.
	leaveDen = 13
)

// BabyTimings are the arrival dates compared in chart 4 (F11), in months.
var BabyTimings = []int{12, 24, 36, 60}

// BabyInput is the M8 input. Money is monthly unless noted.
type BabyInput struct {
	// From M1.
	TakeHome        Cents
	Rent            Cents
	OtherEssentials Cents
	Debts           []Debt
	// From M7: approximate AGI ($0–$1,000,000).
	AGI    Cents
	Filing FilingStatus

	ArrivalMonths int   // `bby`, 0–120
	Childcare     Cents // `chc`, $0–$10,000
	OtherCosts    Cents // `bco`, $0–$5,000
	Insurance     Cents // `bhp`, $0–$3,000
	OneTime       Cents // `bot`, $0–$100,000, paid at the end of month N
	LeaveWeeks    int   // `lvw`, 0–52
	LeavePayPct   float64
	SharePct      float64 // `shr`, 0–100: share of baby costs and tax help
	Saved         Cents   // `bfs`, $0–$1,000,000
	// DependentCareFSA is `dcf`: the employer offers a Dependent Care FSA
	// and the user uses it.
	DependentCareFSA bool
}

// DefaultBabyInput returns the M1 and M8 defaults (PRD §5.8 AC preamble).
func DefaultBabyInput() BabyInput {
	s := DefaultSnapshotInput()
	return BabyInput{
		TakeHome: s.TakeHome, Rent: s.Rent, OtherEssentials: s.OtherEssentials, Debts: DefaultDebts(),
		AGI: s.Salary, Filing: FilingSingle,
		ArrivalMonths: DefaultBabyArrivalMonths, Childcare: DefaultBabyChildcare, OtherCosts: DefaultBabyOtherCosts,
		Insurance: DefaultBabyInsurance, OneTime: DefaultBabyOneTime, LeaveWeeks: DefaultBabyLeaveWeeks,
		SharePct: DefaultBabySharePct,
	}
}

// Clamp normalizes in place and returns what was changed.
func (in *BabyInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("th", &in.TakeHome, 0, MaxTakeHome)
	a.cents("rent", &in.Rent, 0, MaxMonthlyExpense)
	a.cents("ess", &in.OtherEssentials, 0, MaxMonthlyExpense)
	in.Debts = clampDebts(in.Debts, &a)
	a.cents("agi", &in.AGI, 0, MaxAGI)
	switch in.Filing {
	case FilingSingle, FilingJoint:
	default:
		if in.Filing != "" {
			a.add("fs", "unknown filing status; using single or head of household")
		}
		in.Filing = FilingSingle
	}
	a.integer("bby", &in.ArrivalMonths, 0, MaxBabyArrivalMonths, " months")
	a.cents("chc", &in.Childcare, 0, MaxBabyChildcare)
	a.cents("bco", &in.OtherCosts, 0, MaxBabyOtherCosts)
	a.cents("bhp", &in.Insurance, 0, MaxBabyInsurance)
	a.cents("bot", &in.OneTime, 0, MaxBabyOneTime)
	a.integer("lvw", &in.LeaveWeeks, 0, MaxBabyLeaveWeeks, " weeks")
	a.pct("lvp", &in.LeavePayPct, 0, 100, 0)
	a.pct("shr", &in.SharePct, 0, 100, DefaultBabySharePct)
	a.cents("bfs", &in.Saved, 0, MaxBabySaved)
	return a.list
}

// hundredths converts a 0–100 percent to hundredths of a percent (0–10,000).
func hundredths(pct float64) uint64 {
	return uint64(clampInt(int(pct*100+0.5), 0, 10_000))
}

// LeaveMonthsThirteenths returns the leave length L = weeks × 12/52 in
// thirteenths of a month (12 weeks → 36/13 = 2.7692 months).
func LeaveMonthsThirteenths(weeks int) int { return 3 * clampInt(weeks, 0, MaxBabyLeaveWeeks) }

// LeaveFraction13 is F1 in thirteenths: f_k = clamp(L − (k − 1), 0, 1),
// returned as a value in 0…13.
func LeaveFraction13(weeks, k int) int {
	return clampInt(LeaveMonthsThirteenths(weeks)-leaveDen*(k-1), 0, leaveDen)
}

// ChildTaxCredit is F5's CTC: max(0, 2,200 − 50 × ceil(max(0, agi − T)/1,000)).
func (r BabyRules) ChildTaxCredit(agi Cents, fs FilingStatus) Cents {
	t := r.CTCThresholdSingle
	if fs == FilingJoint {
		t = r.CTCThresholdJoint
	}
	agi = clampRange(agi, 0, MaxAGI)
	if agi <= t {
		return r.CTC
	}
	steps := (agi - t + 1_000_00 - 1) / 1_000_00 // ceil per $1,000 or fraction
	return maxCents(0, r.CTC-r.CTCPhaseoutPer1000*steps)
}

// CareCreditRate is F5's child-care credit rate in whole percentage points.
func (r BabyRules) CareCreditRate(agi Cents, fs FilingStatus) int {
	agi = clampRange(agi, 0, MaxAGI)
	ceilDiv := func(a, b Cents) int { return int((a + b - 1) / b) }
	rate := r.CDCCTopRate
	if agi > r.CDCCTopRateAGI {
		rate = max(r.CDCCMidRate, r.CDCCTopRate-ceilDiv(agi-r.CDCCTopRateAGI, r.CDCCFirstStep))
	}
	u, step := r.CDCCUpperSingle, r.CDCCStepSingle
	if fs == FilingJoint {
		u, step = r.CDCCUpperJoint, r.CDCCStepJoint
	}
	if agi > u {
		rate = max(r.CDCCFloorRate, r.CDCCMidRate-ceilDiv(agi-u, step))
	}
	return rate
}

// BabyTax is the F5 tax help. Annual amounts are the household's; the
// monthly amounts are the user's share spread over year one.
type BabyTax struct {
	CTC        Cents // annual Child Tax Credit
	CTCMonthly Cents // ctc_m = round(CTC × s / 12)
	RatePct    int   // child-care credit rate
	FSA        Cents // FSA dollars used (0 without the FSA)
	FSASave    Cents // round(FSA × (22% + 7.65%))
	CDCC       Cents // round(rate × max(0, min(12·chc, 3,000) − FSA))
	// CareMonthly = round((FSASave + CDCC) × s / 12).
	CareMonthly Cents
	// Monthly = CTCMonthly + CareMonthly.
	Monthly Cents
	// FSAAlt and CDCCAlt are always computed for the comparison notice.
	FSAAlt  Cents
	CDCCAlt Cents
}

func (r BabyRules) tax(in BabyInput, share uint64) BabyTax {
	var t BabyTax
	t.CTC = r.ChildTaxCredit(in.AGI, in.Filing)
	t.CTCMonthly = Cents(mulDivRound(uint64(t.CTC), share, 12*10_000))
	t.RatePct = r.CareCreditRate(in.AGI, in.Filing)
	yearCare := in.Childcare * 12
	fsaMax := minCents(r.DCFSALimit, yearCare)
	bp := uint64(r.MarginalTaxBP + r.FICABP)
	if in.DependentCareFSA {
		t.FSA = fsaMax
		t.FSASave = Cents(mulDivRound(uint64(t.FSA), bp, 10_000))
	}
	credBase := maxCents(0, minCents(yearCare, r.CDCCExpenseLimit1)-t.FSA)
	t.CDCC = Cents(mulDivRound(uint64(credBase), uint64(t.RatePct), 100))
	t.CareMonthly = Cents(mulDivRound(uint64(t.FSASave+t.CDCC), share, 12*10_000))
	t.Monthly = t.CTCMonthly + t.CareMonthly
	t.FSAAlt = Cents(mulDivRound(uint64(fsaMax), bp, 10_000))
	t.CDCCAlt = Cents(mulDivRound(uint64(minCents(yearCare, r.CDCCExpenseLimit1)), uint64(t.RatePct), 100))
	return t
}

// BabyMonth is one month after arrival (k = 1…12, plus month 13 when a
// 52-week leave pushes the first full month back past year one).
type BabyMonth struct {
	K, Month   int   // k after arrival; month m = N + k from today
	Leave13    int   // leave fraction f_k in thirteenths (13 = whole month)
	DebtPay    Cents // M2 baseline payments due in month m
	FreeCash   Cents // FCF_m = th − rent − ess − debtPay_m (may be negative)
	LostPay    Cents // F2
	Childcare  Cents // your share, none while on leave
	OtherCosts Cents // your share of `bco`
	Insurance  Cents // your share of `bhp`
	BabyCosts  Cents // F4: Childcare + OtherCosts + Insurance
	TaxHelp    Cents // ctc_m + care_m
	Net        Cents // F6
	Cumulative Cents // C_k (start = −one-time share); year one only
}

// LeaveFraction returns f_k as a float (display only).
func (m BabyMonth) LeaveFraction() float64 { return float64(m.Leave13) / leaveDen }

// BabyPlan is the full F3–F9 run for one arrival month N.
type BabyPlan struct {
	ArrivalMonths int
	// LeaveMonths is L; LeaveMonthsCeil is ceil(L).
	LeaveMonths     float64
	LeaveMonthsCeil int
	OneTimeShare    Cents       // round(bot × s), paid at the end of month N
	Months          []BabyMonth // k = 1…12 (and 13 when A = N + 13)
	// Target is the baby-ready fund (F7): max(0, −min C_k).
	Target Cents
	// LowK is the earliest k* (0…12) reaching min C_k; LowMonth = N + k*.
	LowK, LowMonth int
	// Need = max(0, Target − Saved). SavePerMonth = ceil(Need / N) for
	// N ≥ 1; for N = 0 it is 0 and Need is "needed now".
	Need         Cents
	SavePerMonth Cents
	Covered      bool // Target = 0 or Saved ≥ Target
	// AfterLeaveMonth is A = N + ceil(L) + 1; AfterLeave is month A.
	AfterLeaveMonth    int
	AfterLeave         BabyMonth
	FreeCashAfterLeave Cents // net at month A
	OngoingShortfall   bool  // FreeCashAfterLeave < 0
	LostPayTotal       Cents // Σ lost_k over year one

	// Waterfall sums over k = 1…k* (chart 3). OneTimeShare + LostToLow +
	// BabyToLow − FreeCashToLow − TaxHelpToLow = Target.
	LostToLow, BabyToLow, FreeCashToLow, TaxHelpToLow Cents
}

// BabyTimeline is chart 2: cash on hand by month 0…N+12 for (a) saving
// SavePerMonth and (b) no baby fund. Both start at Saved; the one-time
// cost is subtracted at month N, so index N holds the value after it and
// BeforeOneTime the value just before it.
type BabyTimeline struct {
	WithFund, NoFund                           []Cents
	WithFundBeforeOneTime, NoFundBeforeOneTime Cents
	LowNoFund                                  Cents // minimum of (b)
	LowNoFundMonth                             int   // earliest month reaching it
}

// BabyTimingNote compares the 12- and 36-month timings for chart 4's
// insight (PRD §5.8 ruling P-2). With A₁₂ and A₃₆ the two runs'
// after-leave months, Freed = debtPay(A₁₂) − debtPay(A₃₆) and FreedDebts
// are the debts whose M2 baseline payoff month p has A₁₂ ≤ p < A₃₆. The
// insight names them only when Freed ≥ $1 and FreedDebts is not empty.
type BabyTimingNote struct {
	From, To     int   // indices into BabyResult.Timing (−1 if absent)
	FreedDebts   []int // debt indices, input order
	FreedMonthly Cents // D, in cents
	// Covered: no saving is needed in either run (Target − Saved ≤ 0).
	Covered bool
}

// ShowFreed reports whether the debt sentence applies (D ≥ $1 and P ≠ ∅).
func (n BabyTimingNote) ShowFreed() bool { return n.FreedMonthly >= 1_00 && len(n.FreedDebts) > 0 }

// BabyResult is the M8 output.
type BabyResult struct {
	Input       BabyInput
	Adjustments []Adjustment
	Rules       BabyRules
	Tax         BabyTax
	// DebtPayToday / FreeCashToday are month 1 (FCF₁).
	DebtPayToday  Cents
	FreeCashToday Cents
	Overspent     bool // FCF₁ < 0
	Plan          BabyPlan
	Timeline      BabyTimeline
	// Timing holds F11 runs sorted by arrival month; UserTiming indexes
	// the user's own N.
	Timing     []BabyPlan
	UserTiming int
	TimingNote BabyTimingNote
	// Baseline is the M2 minimums-only schedule used for debtPay.
	Baseline Schedule
}

// PlanBaby computes M8. It never panics and every loop is bounded (at most
// 5 runs of at most 13 months after a saving period of at most 120).
func PlanBaby(in BabyInput) BabyResult {
	adj := in.Clamp()
	rules := Baby2026
	r := BabyResult{Input: in, Adjustments: adj, Rules: rules}
	share := hundredths(in.SharePct)
	r.Tax = rules.tax(in, share)
	r.Baseline = SimulateBaseline(in.Debts)
	r.DebtPayToday = debtPayAt(r.Baseline, 1)
	r.FreeCashToday = in.TakeHome - in.Rent - in.OtherEssentials - r.DebtPayToday
	r.Overspent = r.FreeCashToday < 0

	r.Plan = babyPlan(in, r.Tax, r.Baseline, in.ArrivalMonths, share)
	r.Timeline = babyTimeline(in, r.Plan)

	ns := append([]int(nil), BabyTimings...)
	user := true
	for _, n := range ns {
		if n == in.ArrivalMonths {
			user = false
		}
	}
	if user {
		ns = append(ns, in.ArrivalMonths)
	}
	sort.Ints(ns)
	for i, n := range ns {
		if n == in.ArrivalMonths {
			r.UserTiming = i
			r.Timing = append(r.Timing, r.Plan)
			continue
		}
		r.Timing = append(r.Timing, babyPlan(in, r.Tax, r.Baseline, n, share))
	}
	r.TimingNote = timingNote(r, 12, 36)
	return r
}

// debtPayAt is the M2 baseline total payment due in month m (0 after the
// last debt is paid).
func debtPayAt(s Schedule, m int) Cents {
	if m < 1 || m >= len(s.Payments) {
		return 0
	}
	return s.Payments[m]
}

func babyPlan(in BabyInput, tax BabyTax, base Schedule, n int, share uint64) BabyPlan {
	p := BabyPlan{ArrivalMonths: n}
	l13 := LeaveMonthsThirteenths(in.LeaveWeeks)
	p.LeaveMonths = float64(l13) / leaveDen
	p.LeaveMonthsCeil = (l13 + leaveDen - 1) / leaveDen
	p.AfterLeaveMonth = n + p.LeaveMonthsCeil + 1
	p.OneTimeShare = Cents(mulDivRound(uint64(in.OneTime), share, 10_000))

	keep := hundredths(100 - in.LeavePayPct) // share of pay lost while on leave
	other := Cents(mulDivRound(uint64(in.OtherCosts), share, 10_000))
	ins := Cents(mulDivRound(uint64(in.Insurance), share, 10_000))
	last := max(BabyYearMonths, p.AfterLeaveMonth-n)

	c := -p.OneTimeShare
	low := c
	for k := 1; k <= last; k++ {
		m := n + k
		f := LeaveFraction13(in.LeaveWeeks, k)
		bm := BabyMonth{K: k, Month: m, Leave13: f, DebtPay: debtPayAt(base, m)}
		bm.FreeCash = in.TakeHome - in.Rent - in.OtherEssentials - bm.DebtPay
		bm.LostPay = Cents(mulDivRound(uint64(in.TakeHome), keep*uint64(f), 10_000*leaveDen))
		bm.Childcare = Cents(mulDivRound(uint64(in.Childcare), uint64(leaveDen-f)*share, leaveDen*10_000))
		bm.OtherCosts, bm.Insurance = other, ins
		bm.BabyCosts = bm.Childcare + other + ins
		bm.TaxHelp = tax.Monthly
		bm.Net = bm.FreeCash - bm.LostPay - bm.BabyCosts + bm.TaxHelp
		if k <= BabyYearMonths {
			c += bm.Net
			bm.Cumulative = c
			p.LostPayTotal += bm.LostPay
			if c < low {
				low, p.LowK = c, k
			}
		}
		p.Months = append(p.Months, bm)
	}
	p.Target = maxCents(0, -low)
	p.LowMonth = n + p.LowK
	for _, bm := range p.Months[:p.LowK] {
		p.LostToLow += bm.LostPay
		p.BabyToLow += bm.BabyCosts
		p.FreeCashToLow += bm.FreeCash
		p.TaxHelpToLow += bm.TaxHelp
	}
	p.Need = maxCents(0, p.Target-in.Saved)
	p.Covered = p.Need == 0
	if n >= 1 {
		p.SavePerMonth = (p.Need + Cents(n) - 1) / Cents(n)
	}
	p.AfterLeave = p.Months[p.AfterLeaveMonth-n-1]
	p.FreeCashAfterLeave = p.AfterLeave.Net
	p.OngoingShortfall = p.FreeCashAfterLeave < 0
	return p
}

func babyTimeline(in BabyInput, p BabyPlan) BabyTimeline {
	n := p.ArrivalMonths
	t := BabyTimeline{
		WithFund: make([]Cents, n+BabyYearMonths+1),
		NoFund:   make([]Cents, n+BabyYearMonths+1),
	}
	a, b := in.Saved, in.Saved
	t.WithFund[0], t.NoFund[0] = a, b
	for m := 1; m <= n; m++ {
		a += p.SavePerMonth
		t.WithFund[m], t.NoFund[m] = a, b
	}
	t.WithFundBeforeOneTime, t.NoFundBeforeOneTime = a, b
	a -= p.OneTimeShare
	b -= p.OneTimeShare
	t.WithFund[n], t.NoFund[n] = a, b
	t.LowNoFund, t.LowNoFundMonth = b, n
	for k := 1; k <= BabyYearMonths; k++ {
		net := p.Months[k-1].Net
		a += net
		b += net
		t.WithFund[n+k], t.NoFund[n+k] = a, b
		if b < t.LowNoFund {
			t.LowNoFund, t.LowNoFundMonth = b, n+k
		}
	}
	// Before the arrival, (b) sits at Saved, which is never below the
	// post-arrival values when Saved ≥ 0 and the one-time cost is ≥ 0.
	return t
}

// timingNote applies ruling P-2 to the runs at arrival months from and to.
func timingNote(r BabyResult, from, to int) BabyTimingNote {
	note := BabyTimingNote{From: -1, To: -1}
	for i, p := range r.Timing {
		switch p.ArrivalMonths {
		case from:
			note.From = i
		case to:
			note.To = i
		}
	}
	if note.From < 0 || note.To < 0 {
		return note
	}
	a, b := r.Timing[note.From], r.Timing[note.To]
	note.Covered = a.Need == 0 && b.Need == 0
	note.FreedMonthly = debtPayAt(r.Baseline, a.AfterLeaveMonth) - debtPayAt(r.Baseline, b.AfterLeaveMonth)
	for i, o := range r.Baseline.Debts {
		if o.PaidOff && o.PayoffMonth >= a.AfterLeaveMonth && o.PayoffMonth < b.AfterLeaveMonth {
			note.FreedDebts = append(note.FreedDebts, i)
		}
	}
	return note
}
