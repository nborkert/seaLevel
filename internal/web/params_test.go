package web

import (
	"math"
	"net/url"
	"strings"
	"testing"
)

func TestParseNumber(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"60000", 60000, true},
		{"$60,000", 60000, true},
		{" 6.39 % ", 6.39, true},
		{"-5", -5, true},
		{"\u22125", -5, true},
		{"+5", 5, true},
		{"-0", 0, true},
		{"0.", 0, true},
		{"", 0, false},
		{"-", 0, false},
		{"abc", 0, false},
		{"NaN", 0, false},
		{"Inf", 0, false},
		{"1e400", 0, false},
		{"1e5", 0, false},
		{"0x10", 0, false},
		{"1.2.3", 0, false},
		{"5-", 0, false},
		{"1_000", 0, false},
		{strings.Repeat("9", 40), 0, false},
		{"999999999999999999999", 1e21, true},
	}
	for _, tt := range tests {
		got, ok := parseNumber(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("parseNumber(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
		if math.Signbit(got) && got == 0 {
			t.Errorf("parseNumber(%q) returned negative zero", tt.in)
		}
	}
}

func TestParseInputsDefaults(t *testing.T) {
	in, adjusted := ParseInputs(url.Values{})
	if adjusted {
		t.Fatalf("defaults produced adjustments: %v", in.Adjustments)
	}
	checks := map[string][2]float64{
		"salary":   {in.Salary, 60000},
		"takehome": {in.TakeHome, 3900},
		"rent":     {in.Rent, 1400},
		"ess":      {in.Essentials, 900},
		"cash":     {in.Cash, 1000},
		"contrib":  {in.Contrib, 2},
		"rate":     {in.MatchRate, 100},
		"cap":      {in.MatchCap, 4},
		"ret":      {in.Return, 7},
		"inf":      {in.Inflation, 3},
		"extra":    {in.Extra, 200},
		"extra4":   {in.Extra4, 200},
		"horizon":  {in.HorizonMonth, 120},
		"mi":       {in.MonthlyInvest, 300},
		"age":      {in.Age, 25},
		"tage":     {in.TargetAge, 65},
		"delay":    {in.Delay, 5},
		"em":       {in.EFMonths, 3},
		"sv":       {in.MonthlySave, 250},
		"agi":      {in.AGI, 60000},
		"ig":       {in.IncomeGrowth, 3},
		"years":    {in.Years, 40},
		"minimums": {in.DebtMinimums(), 495.98},
		"fcf":      {in.FreeCashFlow(), 1104.02},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %v, want %v", name, c[0], c[1])
		}
	}
	if len(in.Debts) != 3 || in.Snowball || in.Real || in.Target != 0 {
		t.Errorf("unexpected defaults: debts=%d snowball=%v real=%v target=%d", len(in.Debts), in.Snowball, in.Real, in.Target)
	}
	if q := in.Query(); q != "" {
		t.Errorf("default query = %q, want empty", q)
	}
}

func TestParseInputsClampsAndTells(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		check   func(*Inputs) bool
		wantMsg string // substring of an adjustment message
	}{
		{"salary too high", "sal=5000000", func(i *Inputs) bool { return i.Salary == 1_000_000 }, "capped at $1,000,000"},
		{"negative rent", "rent=-5", func(i *Inputs) bool { return i.Rent == 0 }, "can't be below $0"},
		{"unreadable", "th=lots", func(i *Inputs) bool { return i.TakeHome == 3900 }, "couldn't read"},
		{"nan", "ret=NaN", func(i *Inputs) bool { return i.Return == 7 }, "couldn't read"},
		{"return floor", "ret=-50", func(i *Inputs) bool { return i.Return == -5 }, "can't be below −5%"},
		{"years whole", "yrs=10.6", func(i *Inputs) bool { return i.Years == 11 }, "whole numbers"},
		{"stop age before age", "age=40&tage=30", func(i *Inputs) bool { return i.TargetAge == 41 }, "must be after your current age"},
		{"delay longer than span", "age=60&tage=65&dly=20", func(i *Inputs) bool { return i.Delay == 5 }, "can't wait longer"},
		{"bad strategy", "st=random", func(i *Inputs) bool { return !i.Snowball }, "Avalanche"},
		{"bad target", "tgt=99", func(i *Inputs) bool { return i.Target == 0 }, "example $30,000"},
		{"missing target", "tgt=5", func(i *Inputs) bool { return i.Target == 0 }, "no longer exists"},
		{"debt apr cap", "d1b=1000&d1r=99&d1m=50", func(i *Inputs) bool { return i.Debts[0].APR == 40 }, "capped at 40%"},
		{"debt min > balance", "d1b=100&d1r=5&d1m=500", func(i *Inputs) bool { return i.Debts[0].Min == 100 }, "can't exceed its balance"},
		{"too many debts", "d1b=1&d1m=1&d9b=5", func(i *Inputs) bool { return len(i.Debts) == 1 }, "up to 8 debts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, _ := url.ParseQuery(tt.query)
			in, adjusted := ParseInputs(q)
			if !tt.check(in) {
				t.Errorf("value check failed for %q: %+v", tt.query, in)
			}
			if !adjusted {
				t.Fatalf("no adjustment for %q", tt.query)
			}
			found := false
			for _, a := range in.Adjustments {
				if strings.Contains(a.Message, tt.wantMsg) {
					found = true
				}
			}
			if !found {
				t.Errorf("adjustments %v missing %q", in.Adjustments, tt.wantMsg)
			}
		})
	}
}

func TestParseDebts(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []Debt
	}{
		{"defaults when absent", "", defaultDebts()},
		{"compact form", "d1=sl,30000,6.39,338.97", []Debt{{Type: "sl", Balance: 30000, APR: 6.39, Min: 338.97}}},
		{"compact with label", "d1=cc,4000,22.83,120,My Visa, gold", []Debt{{Type: "cc", Label: "My Visa, gold", Balance: 4000, APR: 22.83, Min: 120}}},
		{"form fields", "d1t=auto&d1l=Civic&d1b=3000&d1r=7&d1m=150", []Debt{{Type: "auto", Label: "Civic", Balance: 3000, APR: 7, Min: 150}}},
		{"zero balance removed", "d1t=cc&d1b=0&d1r=20&d1m=10", nil},
		{"all removed via marker", "dx=1", nil},
		{"blank row skipped", "d1t=cc&d1b=500&d1r=10&d1m=50&d2t=cc&d2b=&d2r=&d2m=", []Debt{{Type: "cc", Balance: 500, APR: 10, Min: 50}}},
		{"unknown type", "d1t=<script>&d1b=10&d1m=10", []Debt{{Type: "oth", Balance: 10, Min: 10}}},
		{"label cleaned", "d1l=%20a%00b%E2%80%AEc%20%20d&d1b=10&d1m=10", []Debt{{Type: "oth", Label: "abc d", Balance: 10, Min: 10}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatal(err)
			}
			in, _ := ParseInputs(q)
			if len(in.Debts) != len(tt.want) {
				t.Fatalf("got %d debts %+v, want %d", len(in.Debts), in.Debts, len(tt.want))
			}
			for i, d := range in.Debts {
				w := tt.want[i]
				if d.Type != w.Type || d.Label != w.Label || d.Balance != w.Balance || d.APR != w.APR || d.Min != w.Min {
					t.Errorf("debt %d = %+v, want %+v", i, d, w)
				}
			}
		})
	}
}

func TestLabelLength(t *testing.T) {
	q := url.Values{"d1l": {strings.Repeat("é", 200)}, "d1b": {"10"}, "d1m": {"10"}}
	in, _ := ParseInputs(q)
	if n := len([]rune(in.Debts[0].Label)); n != maxLabelRunes {
		t.Errorf("label length = %d, want %d", n, maxLabelRunes)
	}
}

func TestNeverPaysOff(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		// AC1.5: $4,000 at 22.83% with $50 minimum; first-month interest $76.10.
		{"d1=cc,4000,22.83,50", true},
		{"d1=cc,4000,22.83,76.10", true},
		{"d1=cc,4000,22.83,76.11", false},
		{"d1=cc,4000,22.83,120", false},
		{"d1=oth,500,0,0", true},
		{"d1=oth,500,0,10", false},
	}
	for _, tt := range tests {
		q, _ := url.ParseQuery(tt.query)
		in, _ := ParseInputs(q)
		if got := in.Debts[0].NeverPaysOff; got != tt.want {
			t.Errorf("%s: NeverPaysOff = %v, want %v (interest %v)", tt.query, got, tt.want, in.Debts[0].FirstMonthInterest())
		}
	}
}

func TestFreeCashFlowNegativeZeroesExtras(t *testing.T) {
	// AC1.3: take-home $2,500 → free cash flow −$295.98 and extras default to $0.
	in, _ := ParseInputs(url.Values{"th": {"2500"}})
	if got := in.FreeCashFlow(); got != -295.98 {
		t.Errorf("FreeCashFlow = %v, want -295.98", got)
	}
	if in.Extra != 0 || in.Extra4 != 0 {
		t.Errorf("extras = %v, %v; want 0, 0", in.Extra, in.Extra4)
	}
	// An explicit extra is respected.
	in, _ = ParseInputs(url.Values{"th": {"2500"}, "x": {"100"}})
	if in.Extra != 100 {
		t.Errorf("explicit extra = %v, want 100", in.Extra)
	}
}

func TestQueryRoundTrip(t *testing.T) {
	// AC1.4: the URL fully reproduces the scenario.
	raw := "sal=72000&th=4100&rent=1500&ess=850&cash=2500&inv=3000&k=6&mr=50&mc=6&ret=6.5&inf=2.5&real=1" +
		"&x=350&st=sb&lump=1000&lm=4&yrs=30&sg=2&tgt=2&px=150&hz=240&mi=400&age=27&tage=67&dly=3" +
		"&em=6&sv=300&apy=4.25&agi=70000&dep=1&ig=2" +
		"&d1t=sl&d1l=Fed+loans&d1b=30000&d1r=6.39&d1m=338.97&d2t=cc&d2b=4000&d2r=22.83&d2m=120"
	q, _ := url.ParseQuery(raw)
	a, adjusted := ParseInputs(q)
	if adjusted {
		t.Fatalf("unexpected adjustments: %v", a.Adjustments)
	}
	q2, _ := url.ParseQuery(a.Query())
	b, _ := ParseInputs(q2)
	if a.Query() != b.Query() {
		t.Errorf("round trip changed query:\n%s\n%s", a.Query(), b.Query())
	}
	a.set, b.set = nil, nil
	if a.Salary != b.Salary || a.AGI != b.AGI || !b.Snowball || !b.Real || b.Target != 2 || len(b.Debts) != 2 || b.Debts[0].Label != "Fed loans" || b.APY != 4.25 {
		t.Errorf("round trip mismatch: %+v", b)
	}
	// All debts removed survives the round trip.
	q3, _ := url.ParseQuery("dx=1&d1b=0")
	c, _ := ParseInputs(q3)
	q4, _ := url.ParseQuery(c.Query())
	if d, _ := ParseInputs(q4); len(d.Debts) != 0 {
		t.Errorf("empty debts did not round-trip: %q", c.Query())
	}
}

func TestQueryLengthBounded(t *testing.T) {
	// Worst case: every field and 8 debts with 40-rune labels stays under 2 KB.
	v := url.Values{}
	for _, f := range numFields {
		v.Set(f.Key, formatParam(f.Max-0.01))
	}
	for n := 1; n <= MaxDebts; n++ {
		p := "d" + string(rune('0'+n))
		v.Set(p+"t", "auto")
		v.Set(p+"l", strings.Repeat("W", 40))
		v.Set(p+"b", "999999.99")
		v.Set(p+"r", "39.99")
		v.Set(p+"m", "999999.99")
	}
	in, _ := ParseInputs(v)
	if n := len(in.Query()); n > MaxQueryBytes {
		t.Errorf("canonical query is %d bytes, over the %d limit", n, MaxQueryBytes)
	}
}

func TestFormat(t *testing.T) {
	tests := []struct{ got, want string }{
		{fmtMoney(1234.5), "$1,235"},
		{fmtMoney(-56), "−$56"},
		{fmtMoney(math.NaN()), "$0"},
		{fmtMoney(1e12), "$1,000,000,000,000"},
		{fmtMoneyCents(1104.02), "$1,104.02"},
		{fmtMoneyCents(-295.98), "−$295.98"},
		{fmtMoneyCents(0.999), "$1.00"},
		{fmtPct(6.39), "6.39%"},
		{fmtPct(4), "4%"},
		{fmtPct(-0.001), "0%"},
		{fmtPct1(35.897), "35.9%"},
		{fmtDuration(0), "0 months"},
		{fmtDuration(1), "1 month"},
		{fmtDuration(12), "1 year"},
		{fmtDuration(45), "3 yrs 9 mos"},
		{fmtDuration(13), "1 yr 1 mo"},
		{fmtDuration(-3), "0 months"},
		{inputValue(225.98, unitMoney), "225.98"},
		{inputValue(40.4, unitInt), "40"},
	}
	for i, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("case %d: got %q, want %q", i, tt.got, tt.want)
		}
	}
}

// WEB-17: the IRS limit is a note on the field, not an adjustment (the
// value is kept as entered).
func TestIRSLimitIsANoteNotAnAdjustment(t *testing.T) {
	q, _ := url.ParseQuery("sal=200000&k=20")
	in, adjusted := ParseInputs(q)
	if adjusted || in.Contrib != 20 {
		t.Errorf("adjusted=%v contrib=%v; want no adjustment and 20", adjusted, in.Contrib)
	}
	if !strings.Contains(in.NoteFor("k"), "2026 IRS limit") {
		t.Errorf("missing IRS note: %q", in.NoteFor("k"))
	}
}

// SEC-I1: truncation never leaves a trailing space, so Query() is a fixed point.
func TestLabelTruncationTrimsSpace(t *testing.T) {
	label := strings.Repeat("a", 39) + " b"
	in, _ := ParseInputs(url.Values{"d1l": {label}, "d1b": {"10"}, "d1m": {"10"}})
	if got := in.Debts[0].Label; got != strings.Repeat("a", 39) {
		t.Errorf("label = %q", got)
	}
	q, _ := url.ParseQuery(in.Query())
	in2, _ := ParseInputs(q)
	if in.Query() != in2.Query() {
		t.Errorf("query not a fixed point: %q vs %q", in.Query(), in2.Query())
	}
}

func TestMalformedQueryAndHighDebtKeysAreReported(t *testing.T) {
	in, adjusted := ParseQuery("th=%ZZ&sal=70000")
	if !adjusted || in.Salary != 70000 || in.MessageFor("link") == "" {
		t.Errorf("malformed query: adjusted=%v sal=%v msg=%q", adjusted, in.Salary, in.MessageFor("link"))
	}
	in, _ = ParseQuery("d1=cc,100,10,20&d13b=5")
	if in.MessageFor("debts") == "" {
		t.Errorf("d13 ignored silently")
	}
}
