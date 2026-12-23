package finance_test

// QA reference model. This file is an independent re-implementation of the
// PRD §5.0/§5.2 conventions written from the PRD text alone (not from the
// production code). It is used for differential testing: the engine and this
// model must agree to the cent on every random input.
//
// Interest is computed exactly with math/big from the shortest decimal form
// of the APR (so 6.39 is exactly 639/100), then rounded half-up to the cent.

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"testing"

	fin "github.com/nborkert/seaLevel/internal/finance"
)

type C = fin.Cents

// refInterest = round_half_up(balance × APR/12 / 100) in cents, exact.
func refInterest(bal C, aprPct float64) C {
	if bal <= 0 || aprPct <= 0 {
		return 0
	}
	apr, ok := new(big.Rat).SetString(strconv.FormatFloat(aprPct, 'f', -1, 64))
	if !ok {
		panic("bad apr")
	}
	x := new(big.Rat).Mul(new(big.Rat).SetInt64(int64(bal)), apr)
	x.Quo(x, big.NewRat(1200, 1))
	// half-up for x ≥ 0: floor(x + 1/2)
	x.Add(x, big.NewRat(1, 2))
	q := new(big.Int).Quo(x.Num(), x.Denom())
	return C(q.Int64())
}

type refDebt struct {
	bal C
	apr float64
	min C
}

type refSched struct {
	payoff   []int // 0 = not paid off (or started at 0)
	paidOff  []bool
	interest C
	paid     C
	months   int
	debtFree bool
	dfMonth  int
	remain   []C
}

// refAmortize: single debt at a fixed payment for up to cap months.
func refAmortize(bal C, apr float64, pay C, cap int) (months int, interest, paid, remaining C) {
	for months < cap && bal > 0 {
		months++
		i := refInterest(bal, apr)
		bal += i
		interest += i
		p := min(pay, bal)
		bal -= p
		paid += p
	}
	return months, interest, paid, bal
}

func refBaseline(ds []refDebt) refSched {
	s := refSched{payoff: make([]int, len(ds)), paidOff: make([]bool, len(ds)), remain: make([]C, len(ds))}
	s.debtFree = true
	for k, d := range ds {
		m, i, p, r := refAmortize(d.bal, d.apr, d.min, 600)
		s.interest += i
		s.paid += p
		s.remain[k] = r
		if r == 0 {
			s.paidOff[k] = true
			s.payoff[k] = m
			s.dfMonth = max(s.dfMonth, m)
		} else {
			s.debtFree = false
		}
		s.months = max(s.months, m)
	}
	if !s.debtFree {
		s.dfMonth = 0
	}
	return s
}

// refPlan: PRD §5.2 rollover plan. strategy "avalanche" or "snowball".
func refPlan(ds []refDebt, extra C, strategy string, lump C, lumpMonth int) refSched {
	n := len(ds)
	s := refSched{payoff: make([]int, n), paidOff: make([]bool, n), remain: make([]C, n)}
	bal := make([]C, n)
	var budget C
	for k, d := range ds {
		bal[k] = d.bal
		budget += d.min
		if d.bal == 0 {
			s.paidOff[k] = true
		}
	}
	budget += extra
	open := func() bool {
		for _, b := range bal {
			if b > 0 {
				return true
			}
		}
		return false
	}
	for m := 1; m <= 600 && open(); m++ {
		s.months = m
		for k := range bal {
			if bal[k] > 0 {
				i := refInterest(bal[k], ds[k].apr)
				bal[k] += i
				s.interest += i
			}
		}
		left := budget
		if m == lumpMonth {
			left += lump
		}
		for k := range bal {
			if bal[k] > 0 {
				p := min(ds[k].min, bal[k], left)
				bal[k] -= p
				left -= p
				s.paid += p
			}
		}
		for left > 0 && open() {
			var idx []int
			for k := range bal {
				if bal[k] > 0 {
					idx = append(idx, k)
				}
			}
			sort.SliceStable(idx, func(a, b int) bool {
				i, j := idx[a], idx[b]
				if strategy == "snowball" {
					if bal[i] != bal[j] {
						return bal[i] < bal[j]
					}
					return ds[i].apr > ds[j].apr
				}
				if ds[i].apr != ds[j].apr {
					return ds[i].apr > ds[j].apr
				}
				return bal[i] < bal[j]
			})
			k := idx[0]
			p := min(left, bal[k])
			bal[k] -= p
			left -= p
			s.paid += p
		}
		for k := range bal {
			if bal[k] == 0 && !s.paidOff[k] {
				s.paidOff[k] = true
				s.payoff[k] = m
				s.dfMonth = m
			}
		}
	}
	copy(s.remain, bal)
	s.debtFree = !open()
	if !s.debtFree {
		s.dfMonth = 0
	}
	return s
}

// refMonthlyRate: PRD §5.0 rm = (1+r)^(1/12) − 1.
func refMonthlyRate(pct float64) float64 { return math.Pow(1+pct/100, 1.0/12) - 1 }

// refFV: closed-form future value (in dollars) of start plus n end-of-month
// contributions of pmt, both in dollars.
func refFV(start, pmt, pct float64, n int) float64 {
	rm := refMonthlyRate(pct)
	g := math.Pow(1+rm, float64(n))
	if rm == 0 {
		return start + pmt*float64(n)
	}
	return start*g + pmt*(g-1)/rm
}

// refStandardPayment: closed form P·r/(1−(1+r)^−n) in dollars (unrounded).
func refStandardPayment(p, apr float64, n int) float64 {
	r := apr / 1200
	if r == 0 {
		return p / float64(n)
	}
	return p * r / (1 - math.Pow(1+r, -float64(n)))
}

// refRAP: PRD §5.7 base payment in cents.
func refRAP(agi C, deps int) C {
	if agi <= 10_000_00 {
		return 10_00
	}
	// $10,000.01–$20,000 → 1%, …; tier = ceil((agi−10k)/10k), max 10.
	pct := int64((agi - 10_000_00 + 10_000_00 - 1) / 10_000_00)
	if pct > 10 {
		pct = 10
	}
	// agi × pct / 1200, half-up
	p := (int64(agi)*pct*2 + 1200) / 2400
	p -= int64(deps) * 50_00
	return C(max(p, 10_00))
}

// --- small assertion helpers -------------------------------------------------

func absC(c C) C {
	if c < 0 {
		return -c
	}
	return c
}

// prdTolerance is PRD §5.0: ±$1 per $10,000 (at least $1).
func prdTolerance(want C) C { return max(C(100), absC(want)/10_000) }

func wantNear(t *testing.T, name string, got, want, tol C) {
	t.Helper()
	if absC(got-want) > tol {
		t.Errorf("%s = %v, want %v (±%v)", name, got, want, tol)
	}
}

func wantEq[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func wantFinite(t *testing.T, name string, f float64) {
	t.Helper()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		t.Errorf("%s not finite: %v", name, f)
	}
}

func dollars(d float64) C { return C(math.Round(d * 100)) }

func toRef(ds []fin.Debt) []refDebt {
	out := make([]refDebt, len(ds))
	for i, d := range ds {
		out[i] = refDebt{d.Balance, d.APR, d.MinPayment}
	}
	return out
}

// TestQARefModelSelfCheck pins the reference model to PRD numbers so the
// model itself is validated before it is used as an oracle.
func TestQARefModelSelfCheck(t *testing.T) {
	m, i, _, _ := refAmortize(10_000_00, 6, 200_00, 600)
	wantEq(t, "ref AC2.1 months", m, 58)
	wantEq(t, "ref AC2.1 interest", i, C(1536_16))
	wantEq(t, "ref AC1.5 interest", refInterest(4_000_00, 22.83), C(76_10))
	wantNear(t, "ref AC3.2 FV", dollars(refFV(0, 100, 7, 480)), 247_154_00, 25_00)
	wantEq(t, "ref AC7.2", refRAP(60_000_00, 0), C(250_00))
	wantEq(t, "ref AC7.3", refRAP(45_000_00, 1), C(100_00))
}
