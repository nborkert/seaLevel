package finance

import (
	"errors"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// Cents is an amount of money in whole US cents. All money in this package's
// inputs and results is Cents; use [Cents.Dollars] for chart coordinates.
type Cents int64

// MaxCents bounds any money value handled by the engine ($10 quadrillion,
// 1e18 cents). The worst case clamped PRD inputs can reach is 8 debts ×
// $1M at 40% APR with $0 payments for 600 months: about $3.5e14 per debt
// and $2.8e15 (2.8e17 cents) in total, so totals never saturate (≈3.6×
// headroom). Even 8 values at MaxCents sum to 8e18 < MaxInt64, so sums of
// saturated per-debt values cannot overflow int64.
const MaxCents Cents = 1_000_000_000_000_000_000

// Dollars returns c as float64 dollars (for chart coordinates, not math).
func (c Cents) Dollars() float64 { return float64(c) / 100 }

// String formats c as "$1,234.56" (or "-$1,234.56").
func (c Cents) String() string { return formatCents(c, true) }

// WholeDollars formats c rounded half-up to whole dollars, e.g. "$1,235".
func (c Cents) WholeDollars() string { return formatCents(c, false) }

func formatCents(c Cents, withCents bool) string {
	neg := c < 0
	u := uint64(c)
	if neg {
		u = uint64(-c) // MinInt64 wraps to itself; still prints a number
	}
	dollars, cents := u/100, u%100
	if !withCents && cents >= 50 {
		dollars++
	}
	s := strconv.FormatUint(dollars, 10)
	var b strings.Builder
	if neg && (dollars != 0 || (withCents && cents != 0)) {
		b.WriteByte('-')
	}
	b.WriteByte('$')
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if withCents {
		b.WriteByte('.')
		b.WriteByte(byte('0' + cents/10))
		b.WriteByte(byte('0' + cents%10))
	}
	return b.String()
}

// FromDollars converts float64 dollars to Cents, rounding half-up (half away
// from zero). NaN maps to 0 and values beyond ±MaxCents saturate.
func FromDollars(d float64) Cents { return roundCents(d * 100) }

// roundCents rounds a float64 amount of cents to the nearest cent, half away
// from zero, saturating at ±MaxCents and mapping NaN to 0.
func roundCents(c float64) Cents {
	switch {
	case math.IsNaN(c):
		return 0
	case c >= float64(MaxCents):
		return MaxCents
	case c <= -float64(MaxCents):
		return -MaxCents
	}
	return Cents(math.Round(c))
}

// ErrInvalidAmount is returned by [ParseDollars] for unparseable input.
var ErrInvalidAmount = errors.New("finance: not a valid dollar amount")

// ParseDollars parses a user-entered dollar amount such as "1,234.5",
// "$300" or "338.97" into Cents, rounding half-up to the cent. It rejects
// NaN/Inf, exponents and anything that is not a plain decimal number. The
// result saturates at ±MaxCents. Input longer than 32 bytes is rejected.
func ParseDollars(s string) (Cents, error) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 32 {
		return 0, ErrInvalidAmount
	}
	neg := false
	if s[0] == '-' {
		neg, s = true, s[1:]
	}
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	intPart, frac, _ := strings.Cut(s, ".")
	if intPart == "" && frac == "" {
		return 0, ErrInvalidAmount
	}
	for _, r := range intPart + frac {
		if r < '0' || r > '9' {
			return 0, ErrInvalidAmount
		}
	}
	intPart = strings.TrimLeft(intPart, "0")
	if len(intPart) > 16 { // ≥ $10 quadrillion
		return sign(neg) * MaxCents, nil
	}
	var v int64
	for _, r := range intPart {
		v = v*10 + int64(r-'0')
	}
	v *= 100
	// cents from the first two fractional digits, half-up on the third.
	f := frac + "000"
	v += int64(f[0]-'0')*10 + int64(f[1]-'0')
	if f[2] >= '5' {
		v++
	}
	c := Cents(v)
	if c > MaxCents {
		c = MaxCents
	}
	return sign(neg) * c, nil
}

func sign(neg bool) Cents {
	if neg {
		return -1
	}
	return 1
}

// MonthlyRate converts an expected nominal annual return in percent (7 means
// 7%) to the equivalent compound monthly rate (1+r)^(1/12) − 1 (PRD §5.0).
// Returns are bounded to [−99%, 1000%] so every growth factor over
// MaxMonths stays finite (module inputs are clamped far tighter).
func MonthlyRate(annualPct float64) float64 {
	if math.IsNaN(annualPct) || math.IsInf(annualPct, 0) {
		return 0
	}
	r := min(max(annualPct/100, -0.99), 10)
	return math.Pow(1+r, 1.0/12) - 1
}

// AnnuityFactor is ((1+rm)^n − 1)/rm, the future value of n end-of-month
// payments of 1 at monthly rate rm (n when rm is 0).
func AnnuityFactor(rm float64, n int) float64 {
	if n <= 0 {
		return 0
	}
	if math.Abs(rm) < 1e-15 {
		return float64(n)
	}
	return (math.Pow(1+rm, float64(n)) - 1) / rm
}

// FutureValue grows start for months at annualPct while adding monthly at the
// end of each month (PRD §5.0 investment convention). months is clamped to
// [0, MaxMonths].
func FutureValue(start, monthly Cents, annualPct float64, months int) Cents {
	months = clampInt(months, 0, MaxMonths)
	rm := MonthlyRate(annualPct)
	g := math.Pow(1+rm, float64(months))
	return roundCents(float64(start)*g + float64(monthly)*AnnuityFactor(rm, months))
}

// Deflate converts a nominal amount at month m to today's dollars:
// real = nominal / (1+i)^(m/12) (PRD §5.0). inflationPct is percent.
func Deflate(nominal Cents, inflationPct float64, month int) Cents {
	if math.IsNaN(inflationPct) || math.IsInf(inflationPct, 0) || inflationPct <= -100 {
		return nominal
	}
	return roundCents(float64(nominal) / math.Pow(1+inflationPct/100, float64(month)/12))
}

// RealSeries deflates a monthly series (index = month, [0] = today) into
// today's dollars. It returns a new slice.
func RealSeries(series []Cents, inflationPct float64) []Cents {
	out := make([]Cents, len(series))
	for m, v := range series {
		out[m] = Deflate(v, inflationPct, m)
	}
	return out
}

// mulDivRound returns round_half_up(a*b/d) for non-negative a, b and
// positive d, using 128-bit intermediates so it cannot overflow. The result
// saturates at MaxCents.
func mulDivRound(a, b, d uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	lo, carry := bits.Add64(lo, d/2, 0)
	hi += carry
	if hi >= d {
		return uint64(MaxCents)
	}
	q, _ := bits.Div64(hi, lo, d)
	if q > uint64(MaxCents) {
		return uint64(MaxCents)
	}
	return q
}

// addSat adds two Cents values, saturating at ±MaxCents.
func addSat(a, b Cents) Cents {
	s := a + b
	if s > MaxCents {
		return MaxCents
	}
	if s < -MaxCents {
		return -MaxCents
	}
	return s
}

func minCents(a, b Cents) Cents {
	if a < b {
		return a
	}
	return b
}

func maxCents(a, b Cents) Cents {
	if a > b {
		return a
	}
	return b
}

// pctOf returns round_half_up(amount × pct/100) for a float percent.
func pctOf(amount Cents, pct float64) Cents {
	return roundCents(float64(amount) * pct / 100)
}

// ratio returns a/b, or 0 when b is 0.
func ratio(a, b Cents) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}
