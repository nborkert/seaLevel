// Package finance is the pure calculation engine for the First Paycheck
// Planner (docs/PRD.md). It does no I/O and uses only the standard library.
//
// # Modules
//
//   - M1 [Snapshot]: cash flow, rent share, emergency months, match missed,
//     debt rows, paycheck slices and the next-dollar ladder.
//   - M2 [PlanPayoff] (also [SimulateBaseline], [SimulatePlan]): minimums-only
//     baseline vs. avalanche/snowball rollover plan with extra and lump sum.
//   - M3 [MatchCheck] (also [ComputeMatch]): employer match, missed match and
//     its future value, match curve.
//   - M4 [PayVsInvest]: prepay vs. invest net-worth paths, break-even return,
//     return-sensitivity strip.
//   - M5 [CostOfWaiting]: start-now vs. start-later growth, catch-up amount,
//     delay small multiple.
//   - M6 [EmergencyFund]: time to target, coverage, saving-rate comparison.
//   - M7 [CompareLoanPlans] (also [StandardPayment], [RAPRules.Payment]):
//     10-year standard vs. RAP base payment.
//   - M8 [PlanBaby] (also [BabyRules.ChildTaxCredit], [BabyRules.CareCreditRate]):
//     year one with a baby: leave, baby costs, 2026 tax help, the baby-ready
//     fund, the monthly saving and the 1/2/3/5-year timing comparison. It
//     reuses [SimulateBaseline] for each month's debt payments.
//
// Every module takes a typed input struct and returns a result that holds
// the clamped input actually used, the list of [Adjustment]s made to it,
// headline numbers and chart-ready series.
//
// # Safety
//
// Every input struct has a Clamp method that enforces the PRD min/max (NaN
// and ±Inf rates are reset to their default) and returns human-readable
// adjustments. Module functions call Clamp themselves on a copy, so they are
// safe for any input: they never panic, never return NaN/Inf, and every loop
// is bounded by [MaxMonths] (600). A debt whose payment does not cover its
// interest simply runs to the cap and is reported as not paid off
// (DebtFree/PaidOff false); it never loops forever. Debt interest uses
// 128-bit intermediates and money saturates at ±[MaxCents] (1e18 cents).
// The worst case reachable with clamped inputs (8 debts × $1M at 40% with $0
// payments for 600 months, ≈2.8e17 cents in total) stays below MaxCents, so
// totals always equal the sums of their per-debt values; and even 8
// saturated values sum inside int64, so nothing can overflow.
//
// # Conventions (PRD §5.0)
//
// Money is [Cents] (int64 whole cents) everywhere in inputs and results,
// following the PRD recommendation (this overrides the older float64 note in
// docs/ARCHITECTURE.md). Rounding is half-up (half away from zero). Rates
// are float64 percents: 6.39 means 6.39%.
//
// Time steps are months. Month 1 is the first month after today. Every
// series is indexed by month with [0] = today (the starting balance), so
// series from different scenarios align by index; a debt series ends at
// the month the last debt is paid (or at the 600-month cap).
//
// Debt interest: each month, in order,
//
//  1. interest = round_half_up(balance × APR/12) to the cent, computed
//     exactly in integers with APR quantized to 0.001%;
//  2. balance += interest;
//  3. payment = min(payment, balance);
//  4. balance −= payment.
//
// This approximates the daily-simple-interest method federal servicers use;
// the UI must disclose it (PRD §9.6).
//
// Investment growth: monthly rate rm = (1 + r)^(1/12) − 1 (7% → 0.565415%);
// each month value = value × (1 + rm), then the end-of-month contribution is
// added. Investment values are accumulated in float64 and rounded to cents
// when emitted (no per-month rounding, as the PRD growth formula specifies
// none). No taxes, fees or volatility.
//
// Inflation: results are nominal. For the "today's dollars" toggle, apply
// [Deflate] or [RealSeries]: real = nominal / (1 + i)^(m/12), with i
// clamped by [ClampInflation] to 0–10%.
//
// Debt-free date: the UI adds the payoff month index to today's month.
//
// # Module notes
//
// M2 plan: budget B = Σ minimums + extra stays constant until every debt is
// paid. Each month interest accrues on every open debt, each open debt gets
// min(minimum, balance), and the remainder (including freed minimums, and the
// lump sum in its month) goes to open debts in strategy order. Avalanche
// orders by APR desc, then current balance asc, then input order; snowball by
// current balance asc, then APR desc, then input order (re-sorted monthly).
//
// M4: both paths spend M = minimum + extra each month; whatever does not go
// to the debt is invested (including the leftover in the payoff month). The
// break-even return is found by bisection on [−5%, 20%] to 0.01%.
//
// M6: a $0 monthly saving below the target is "not reached" even when APY
// interest alone would eventually get there (PRD §5.6 rule).
//
// M4: when the paths are identical at every return (extra $0 or a $0 debt
// balance) BreakEven.NotApplicable is set instead of a rate.
//
// M7: the standard plan pays the level [StandardPayment] (half-up) for
// months 1–119 and trues up the final payment to clear the balance, so it
// always ends at $0 in month 120. Per PRD §9.1 the RAP principal match is not modeled and the
// unpaid-interest waiver is off by default (LoanPlanInput.WaiveUnpaidInterest
// turns it on). RAP tiers live in the versioned [RAP2026] table.
package finance
