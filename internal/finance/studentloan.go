package finance

import "math"

// RAPRules is the versioned Repayment Assistance Plan base-payment table
// (PRD §5.7). All bracket values live here.
type RAPRules struct {
	Version      string
	SourceURL    string
	LastVerified string // ISO date
	// FloorAGI: AGI at or below this pays MinPayment.
	FloorAGI Cents
	// TierWidth: each further TierWidth of AGI adds 1 percentage point,
	// up to MaxPct (applied to the whole AGI).
	TierWidth  Cents
	MaxPct     int
	MinPayment Cents // monthly floor ($10)
	// DependentDeduction is subtracted per dependent per month ($50).
	DependentDeduction Cents
	TermMonths         int // 360
}

// RAP2026 is the RAP table effective 2026-07-01.
var RAP2026 = RAPRules{
	Version:            "2026-07",
	SourceURL:          "https://www.everycrsreport.com/files/2025-07-31_IF13075_d08bd35bed70265ba5facbc55c4135b864a1f534.html",
	LastVerified:       "2026-12-19",
	FloorAGI:           10_000_00,
	TierWidth:          10_000_00,
	MaxPct:             10,
	MinPayment:         10_00,
	DependentDeduction: 50_00,
	TermMonths:         360,
}

// M7 input limits and constants.
const (
	StandardTermMonths           = 120
	MaxDependents                = 10
	MaxIncomeGrowthPct           = 10.0
	DefaultIncomeGrowthPct       = 3.0
	MaxAGI                 Cents = 1_000_000_00
)

// StandardPayment is the level payment P·r / (1 − (1+r)^−n), r = APR/12,
// rounded half-up to the cent (P/n when APR is 0). n is clamped to 1–600.
// Because the payment and each month's interest are rounded, n level
// payments can leave a residual of up to about $1 (or overpay slightly);
// [CompareLoanPlans] trues up the final payment so the plan ends at $0.
func StandardPayment(principal Cents, aprPct float64, months int) Cents {
	if principal <= 0 {
		return 0
	}
	months = clampInt(months, 1, MaxMonths)
	aprPct = clampF(aprPct, 0, MaxDebtAPRPct)
	r := aprPct / 100 / 12
	if r == 0 {
		return roundCents(float64(principal) / float64(months))
	}
	return roundCents(float64(principal) * r / (1 - math.Pow(1+r, -float64(months))))
}

// RAPTierPct returns the RAP percentage for an AGI (0 means the $10 floor
// tier): $10,000.01–$20,000 → 1%, …, $90,000.01–$100,000 → 9%, above → 10%.
func (rules RAPRules) RAPTierPct(agi Cents) int {
	if agi <= rules.FloorAGI || rules.TierWidth <= 0 {
		return 0
	}
	over := agi - rules.FloorAGI
	pct := int((over + rules.TierWidth - 1) / rules.TierWidth) // ceil
	return min(pct, rules.MaxPct)
}

// Payment returns the RAP monthly base payment:
// max($10, AGI × tier% / 12 − $50 × dependents), and the tier percent.
func (rules RAPRules) Payment(agi Cents, dependents int) (Cents, int) {
	agi = clampRange(agi, 0, MaxCents/100)
	dependents = clampInt(dependents, 0, MaxDependents)
	pct := rules.RAPTierPct(agi)
	if pct == 0 {
		return rules.MinPayment, 0
	}
	p := roundCents(float64(agi)*float64(pct)/100/12) - rules.DependentDeduction*Cents(dependents)
	return maxCents(rules.MinPayment, p), pct
}

// LoanPlanInput is the M7 input.
type LoanPlanInput struct {
	Balance         Cents   // federal loan balance, $0–$1,000,000
	APR             float64 // 0–40
	AGI             Cents   // approximate AGI, $0–$1,000,000 (default: salary)
	Dependents      int     // 0–10
	IncomeGrowthPct float64 // 0–10, default 3
	// WaiveUnpaidInterest models the RAP interest waiver (unpaid interest
	// does not grow the balance). Off by default per PRD §9.1, which omits
	// the waiver and principal match pending the final ED rule.
	WaiveUnpaidInterest bool
}

// DefaultLoanPlanInput returns $30,000 at 6.39%, AGI $60,000, 0 dependents,
// 3% income growth.
func DefaultLoanPlanInput() LoanPlanInput {
	return LoanPlanInput{Balance: 30_000_00, APR: 6.39, AGI: 60_000_00, IncomeGrowthPct: DefaultIncomeGrowthPct}
}

// Clamp normalizes in place and returns what was changed.
func (in *LoanPlanInput) Clamp() []Adjustment {
	var a adjuster
	a.cents("bal", &in.Balance, 0, MaxDebtBalance)
	a.pct("apr", &in.APR, 0, MaxDebtAPRPct, 0)
	a.cents("agi", &in.AGI, 0, MaxAGI)
	a.integer("dep", &in.Dependents, 0, MaxDependents, "")
	a.pct("ig", &in.IncomeGrowthPct, 0, MaxIncomeGrowthPct, DefaultIncomeGrowthPct)
	return a.list
}

// RepaymentPlan is one plan's month-by-month schedule. Series are indexed
// by month; [0] = today (Payment[0] = 0).
type RepaymentPlan struct {
	FirstPayment   Cents // month-1 payment
	TierPct        int   // RAP only: month-1 tier percent
	Payment        []Cents
	Balance        []Cents
	PaidOff        bool
	PayoffMonth    int // valid when PaidOff
	TotalPaid      Cents
	TotalInterest  Cents // interest charged (excludes waived interest)
	InterestWaived Cents // RAP with waiver only
	Remaining      Cents // balance left at the end of the term
}

// LoanPlanResult is the M7 output.
type LoanPlanResult struct {
	Input       LoanPlanInput
	Adjustments []Adjustment
	Rules       RAPRules
	Standard    RepaymentPlan // 10-year standard
	RAP         RepaymentPlan // RAP base payment, up to 360 months
}

// CompareLoanPlans computes M7 Standard vs. RAP.
func CompareLoanPlans(in LoanPlanInput) LoanPlanResult {
	adj := in.Clamp()
	rules := RAP2026
	r := LoanPlanResult{Input: in, Adjustments: adj, Rules: rules}
	std := StandardPayment(in.Balance, in.APR, StandardTermMonths)
	// The final month pays whatever is left (a true-up, as servicers do), so
	// the standard plan always ends at $0 by month 120.
	r.Standard = amortize(in.Balance, in.APR, StandardTermMonths, false, func(m int) Cents {
		if m == StandardTermMonths {
			return MaxCents
		}
		return std
	})
	r.Standard.FirstPayment = std

	agi := in.AGI
	pay, _ := rules.Payment(agi, in.Dependents)
	r.RAP = amortize(in.Balance, in.APR, rules.TermMonths, in.WaiveUnpaidInterest, func(m int) Cents {
		if m > 1 && (m-1)%12 == 0 {
			agi = clampRange(roundCents(float64(agi)*(1+in.IncomeGrowthPct/100)), 0, MaxCents/100)
			pay, _ = rules.Payment(agi, in.Dependents)
		}
		return pay
	})
	r.RAP.FirstPayment, r.RAP.TierPct = rules.Payment(in.AGI, in.Dependents)
	return r
}

// amortize runs the PRD debt convention for up to term months. payment(m) is
// called once per month in order. With waive, interest beyond the payment
// is not added to the balance.
func amortize(balance Cents, aprPct float64, term int, waive bool, payment func(m int) Cents) RepaymentPlan {
	term = clampInt(term, 0, MaxMonths)
	p := RepaymentPlan{Payment: []Cents{0}, Balance: []Cents{balance}, PaidOff: balance == 0}
	bal := balance
	for m := 1; m <= term && bal > 0; m++ {
		want := payment(m)
		in := MonthlyInterest(bal, aprPct)
		if waive && want < in {
			p.InterestWaived += in - want
			in = want
		}
		in = minCents(in, MaxCents-bal)
		bal += in
		p.TotalInterest = addSat(p.TotalInterest, in)
		pay := minCents(want, bal)
		bal -= pay
		p.TotalPaid += pay
		p.Payment = append(p.Payment, pay)
		p.Balance = append(p.Balance, bal)
		if bal == 0 {
			p.PaidOff, p.PayoffMonth = true, m
		}
	}
	p.Remaining = bal
	return p
}
