package finance

import (
	"math"
	"testing"
)

// prdTol is the PRD §5.0 money tolerance: ±$1 per $10,000, at least $1.
func prdTol(want Cents) Cents {
	w := want
	if w < 0 {
		w = -w
	}
	return maxCents(100, w/10_000)
}

// near fails unless |got − want| ≤ tol.
func near(t *testing.T, name string, got, want, tol Cents) {
	t.Helper()
	d := got - want
	if d < 0 {
		d = -d
	}
	if d > tol {
		t.Errorf("%s = %v, want %v (±%v)", name, got, want, tol)
	}
}

func eq[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func finite(t *testing.T, name string, f float64) {
	t.Helper()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		t.Errorf("%s is not finite: %v", name, f)
	}
}

func hasAdj(adj []Adjustment, field string) bool {
	for _, a := range adj {
		if a.Field == field {
			return true
		}
	}
	return false
}

func nonNeg(t *testing.T, name string, s []Cents) {
	t.Helper()
	for m, v := range s {
		if v < 0 {
			t.Fatalf("%s[%d] = %v < 0", name, m, v)
		}
	}
}
