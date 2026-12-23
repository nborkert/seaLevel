package finance

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Engine-wide constants (PRD §2.1, §5.0, §9). Each is a single config point.
const (
	// MaxMonths caps every simulation horizon (50 years).
	MaxMonths = 600
	// MaxDebts is the maximum number of debt rows.
	MaxDebts = 8
	// MaxLabelRunes bounds user-entered debt labels.
	MaxLabelRunes = 40

	// Limit401k2026 is the 2026 IRS employee elective-deferral limit
	// (IRS IR-2025-111).
	Limit401k2026 Cents = 24_500_00
	// LimitIRA2026 is the 2026 IRA contribution limit (IRS IR-2025-111).
	LimitIRA2026 Cents = 7_500_00

	// AssumedMarginalTaxPct is the estimate used to show the take-home change
	// of a higher 401(k) contribution (PRD §5.3). Labeled as an estimate.
	AssumedMarginalTaxPct = 22.0
	// HighInterestAPRPct is the "commonly cited" high-interest threshold for
	// next-dollar ladder step 4 (PRD §9.4).
	HighInterestAPRPct = 8.0
	// RentShareReferencePct is the 30% rent-burden reference line (PRD §5.1).
	RentShareReferencePct = 30.0
	// StarterEmergencyFund is the $1,000 floor of ladder step 2.
	StarterEmergencyFund Cents = 1_000_00

	// DefaultReturnPct and DefaultInflationPct are the PRD §9.3 defaults.
	DefaultReturnPct    = 7.0
	DefaultInflationPct = 3.0
	// MinInflationPct / MaxInflationPct bound the inflation input.
	MinInflationPct = 0.0
	MaxInflationPct = 10.0
)

// Adjustment records one server-side change to user input, so the UI can
// tell the user ("out-of-range values are clamped and the user is told").
type Adjustment struct {
	Field   string // input field name, e.g. "extra" or "debts[1].apr"
	Message string // plain-language explanation
}

func (a Adjustment) String() string { return a.Field + ": " + a.Message }

// adjuster accumulates Adjustments during a Clamp.
type adjuster struct{ list []Adjustment }

func (a *adjuster) add(field, format string, args ...any) {
	a.list = append(a.list, Adjustment{Field: field, Message: fmt.Sprintf(format, args...)})
}

// cents clamps *v into [lo, hi].
func (a *adjuster) cents(field string, v *Cents, lo, hi Cents) {
	switch {
	case *v < lo:
		a.add(field, "raised to the minimum of %s", lo.WholeDollars())
		*v = lo
	case *v > hi:
		a.add(field, "lowered to the maximum of %s", hi.WholeDollars())
		*v = hi
	}
}

// pct clamps a float percent into [lo, hi]; NaN/Inf become def.
func (a *adjuster) pct(field string, v *float64, lo, hi, def float64) {
	switch {
	case math.IsNaN(*v) || math.IsInf(*v, 0):
		a.add(field, "was not a number; reset to %s%%", fmtNum(def))
		*v = def
	case *v < lo:
		a.add(field, "raised to the minimum of %s%%", fmtNum(lo))
		*v = lo
	case *v > hi:
		a.add(field, "lowered to the maximum of %s%%", fmtNum(hi))
		*v = hi
	}
}

// num clamps a float (non-percent) into [lo, hi]; NaN/Inf become def.
func (a *adjuster) num(field string, v *float64, lo, hi, def float64) {
	switch {
	case math.IsNaN(*v) || math.IsInf(*v, 0):
		a.add(field, "was not a number; reset to %s", fmtNum(def))
		*v = def
	case *v < lo:
		a.add(field, "raised to the minimum of %s", fmtNum(lo))
		*v = lo
	case *v > hi:
		a.add(field, "lowered to the maximum of %s", fmtNum(hi))
		*v = hi
	}
}

// integer clamps an int into [lo, hi].
func (a *adjuster) integer(field string, v *int, lo, hi int, unit string) {
	switch {
	case *v < lo:
		a.add(field, "raised to the minimum of %d%s", lo, unit)
		*v = lo
	case *v > hi:
		a.add(field, "lowered to the maximum of %d%s", hi, unit)
		*v = hi
	}
}

func fmtNum(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.3f", f), "0"), ".")
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// cleanLabel trims, removes control characters and truncates to
// MaxLabelRunes. Output escaping is still the renderer's job.
func cleanLabel(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) {
			continue
		}
		if n == MaxLabelRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// ClampInflation clamps an inflation percentage to [0, 10] (PRD §5.0) for the
// "today's dollars" toggle, which the caller applies with [RealSeries].
func ClampInflation(pct float64) (float64, []Adjustment) {
	var a adjuster
	a.pct("inflation", &pct, MinInflationPct, MaxInflationPct, DefaultInflationPct)
	return pct, a.list
}
