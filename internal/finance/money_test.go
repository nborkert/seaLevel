package finance

import (
	"math"
	"testing"
)

func TestCentsFormat(t *testing.T) {
	tests := []struct {
		c           Cents
		full, whole string
	}{
		{0, "$0.00", "$0"},
		{5, "$0.05", "$0"},
		{50, "$0.50", "$1"},
		{110402, "$1,104.02", "$1,104"},
		{-29598, "-$295.98", "-$296"},
		{24715420, "$247,154.20", "$247,154"},
		{100000000000, "$1,000,000,000.00", "$1,000,000,000"},
		{-1, "-$0.01", "$0"},
	}
	for _, tt := range tests {
		eq(t, "String", tt.c.String(), tt.full)
		eq(t, "WholeDollars", tt.c.WholeDollars(), tt.whole)
	}
	eq(t, "Dollars", Cents(33897).Dollars(), 338.97)
	_ = Cents(math.MinInt64).String() // must not panic
}

func TestFromDollars(t *testing.T) {
	tests := []struct {
		in   float64
		want Cents
	}{
		{338.97, 33897},
		{0.005, 1},   // half-up
		{-0.005, -1}, // half away from zero
		{1.004, 100},
		{math.NaN(), 0},
		{math.Inf(1), MaxCents},
		{math.Inf(-1), -MaxCents},
		{1e300, MaxCents},
	}
	for _, tt := range tests {
		eq(t, "FromDollars", FromDollars(tt.in), tt.want)
	}
}

func TestParseDollars(t *testing.T) {
	tests := []struct {
		in      string
		want    Cents
		wantErr bool
	}{
		{"338.97", 33897, false},
		{"$1,234.5", 123450, false},
		{" 300 ", 30000, false},
		{"0.005", 1, false},
		{"0.004", 0, false},
		{".5", 50, false},
		{"5.", 500, false},
		{"-20", -2000, false},
		{"99999999999999999", MaxCents, false},
		{"", 0, true},
		{".", 0, true},
		{"-", 0, true},
		{"abc", 0, true},
		{"1e5", 0, true},
		{"NaN", 0, true},
		{"Inf", 0, true},
		{"1.2.3", 0, true},
		{"123456789012345678901234567890123", 0, true}, // > 32 bytes
	}
	for _, tt := range tests {
		got, err := ParseDollars(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseDollars(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		eq(t, "ParseDollars("+tt.in+")", got, tt.want)
	}
}

func TestMonthlyRate(t *testing.T) {
	tests := []struct {
		pct, want, tol float64
	}{
		{7, 0.00565415, 5e-9}, // PRD §5.0: 0.565415%
		{0, 0, 0},
		{12, 0.00948879, 5e-9},
		{-5, math.Pow(0.95, 1.0/12) - 1, 1e-15},
		{-150, math.Pow(0.01, 1.0/12) - 1, 1e-15}, // floored at −99%
		{math.NaN(), 0, 0},
		{math.Inf(1), 0, 0},
	}
	for _, tt := range tests {
		got := MonthlyRate(tt.pct)
		finite(t, "MonthlyRate", got)
		if math.Abs(got-tt.want) > tt.tol {
			t.Errorf("MonthlyRate(%v) = %v, want %v", tt.pct, got, tt.want)
		}
	}
}

func TestAnnuityFactor(t *testing.T) {
	tests := []struct {
		rm   float64
		n    int
		want float64
	}{
		{0, 12, 12},
		{0.01, 0, 0},
		{0.01, -5, 0},
		{0.01, 2, 2.01},
	}
	for _, tt := range tests {
		if got := AnnuityFactor(tt.rm, tt.n); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("AnnuityFactor(%v,%d) = %v, want %v", tt.rm, tt.n, got, tt.want)
		}
	}
}

func TestFutureValue(t *testing.T) {
	tests := []struct {
		name           string
		start, monthly Cents
		ret            float64
		months         int
		want, tol      Cents
	}{
		{"AC5.3 0%", 0, 100_00, 0, 12, 1_200_00, 0},
		{"AC5.3 7%", 0, 100_00, 7, 12, 1_238_03, 0},
		{"AC3.2 $100/mo 40y", 0, 100_00, 7, 480, 247_154_00, 25_00},
		{"AC5.1 now", 0, 300_00, 7, 480, 741_463_00, 75_00},
		{"start only 1y", 1_000_00, 0, 7, 12, 1_070_00, 0},
		{"zero months", 5_00, 100_00, 7, 0, 5_00, 0},
		{"negative months clamp", 5_00, 100_00, 7, -3, 5_00, 0},
		{"horizon capped at 600", 0, 1_00, 0, 10_000, 600_00, 0},
		{"huge", MaxBalance, MaxMonthlyInvestment, 15, 600, 0, -1},
	}
	for _, tt := range tests {
		got := FutureValue(tt.start, tt.monthly, tt.ret, tt.months)
		if tt.tol < 0 {
			if got <= 0 || got > MaxCents {
				t.Errorf("%s: FutureValue = %v out of range", tt.name, got)
			}
			continue
		}
		near(t, tt.name, got, tt.want, tt.tol)
	}
}

func TestDeflate(t *testing.T) {
	tests := []struct {
		name    string
		nominal Cents
		infl    float64
		month   int
		want    Cents
		tol     Cents
	}{
		{"AC5.2", 741_462_60, 3, 480, 227_300_00, 25_00},
		{"zero inflation", 1_000_00, 0, 480, 1_000_00, 0},
		{"month 0", 1_000_00, 3, 0, 1_000_00, 0},
		{"one year", 103_00, 3, 12, 100_00, 0},
		{"NaN inflation", 1_000_00, math.NaN(), 12, 1_000_00, 0},
		{"<= -100% inflation", 1_000_00, -100, 12, 1_000_00, 0},
	}
	for _, tt := range tests {
		near(t, tt.name, Deflate(tt.nominal, tt.infl, tt.month), tt.want, tt.tol)
	}
	rs := RealSeries([]Cents{100_00, 100_00}, 12)
	eq(t, "RealSeries[0]", rs[0], Cents(100_00))
	near(t, "RealSeries[1]", rs[1], 99_06, 1)
	eq(t, "RealSeries(nil)", len(RealSeries(nil, 3)), 0)
}

func TestClampInflation(t *testing.T) {
	tests := []struct {
		in, want float64
		adj      bool
	}{
		{3, 3, false}, {-1, 0, true}, {11, 10, true}, {math.NaN(), 3, true},
	}
	for _, tt := range tests {
		got, adj := ClampInflation(tt.in)
		eq(t, "ClampInflation", got, tt.want)
		eq(t, "adjusted", len(adj) > 0, tt.adj)
	}
}

func TestMulDivRound(t *testing.T) {
	tests := []struct {
		a, b, d, want uint64
	}{
		{5, 1, 2, 3}, // 2.5 → 3 (half-up)
		{3, 1, 2, 2},
		{1, 1, 3, 0},
		{math.MaxUint64, math.MaxUint64, 1, uint64(MaxCents)}, // saturates
		{uint64(MaxCents), 40_000, 1_200_000, uint64(MaxCents) / 30},
	}
	for _, tt := range tests {
		eq(t, "mulDivRound", mulDivRound(tt.a, tt.b, tt.d), tt.want)
	}
}

func TestAdjustmentString(t *testing.T) {
	eq(t, "String", Adjustment{"extra", "lowered"}.String(), "extra: lowered")
}
