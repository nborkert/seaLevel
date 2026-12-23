package chart

import (
	"encoding/xml"
	"html/template"
	"io"
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// sampleCharts returns one representative chart of every kind, with a
// hostile label, used by the cross-cutting safety tests and the gallery.
func sampleCharts() map[string]template.HTML { return sampleChartsR(false) }

// sampleChartsR renders the samples, optionally as Responsive pairs.
func sampleChartsR(resp bool) map[string]template.HTML {
	now, wait := investNowVsWait()
	contrib, growth := contribVsGrowth()
	return map[string]template.HTML{
		"line-gap": Line(LineChart{
			Responsive: resp, Title: "Invest now vs. wait 5 years", StartAge: 25,
			Series: []Series{{Name: "Invest now", Points: now, Fill: true}, {Name: "Wait 5 years", Points: wait, Dashed: true}},
			Gap:    &Gap{A: 0, B: 1, Label: "cost of waiting"},
			Markers: []Marker{
				{X: 60, Label: "Start investing (wait)"},
				{X: millionaireMonth(now), Label: "Millionaire at " + strconv.Itoa(25+int(millionaireMonth(now))/12), Dot: true, Y: 1e6},
			},
		}),
		"line-stacked": Line(LineChart{
			Responsive: resp, Title: "Contributions vs. growth", StartYear: 2027, Stacked: true,
			Series: []Series{{Name: "Contributions", Points: contrib}, {Name: "Growth", Points: growth},
				{Name: "Wait 5 years (total)", Points: waitTotal(), Overlay: true, Dashed: true, Color: 7}},
		}),
		"line-debt": Line(LineChart{
			Responsive: resp, Title: "Student loan balance", StartYear: 2027,
			Series: []Series{
				{Name: "Minimum payment", Points: payoff(32000, 0.065, 363)},
				{Name: "+$200/mo", Points: payoff(32000, 0.065, 563)},
			},
			Gap:     &Gap{A: 0, B: 1, Label: "less debt"},
			Markers: []Marker{{X: float64(len(payoff(32000, 0.065, 563)) - 1), Label: "Debt-free: Mar 2033"}},
		}),
		"bar-stacked": Bar(BarChart{
			Responsive: resp, Title: "Total cost by strategy", Horizontal: true, Stacked: true, Compare: true,
			Categories: []string{"Minimum payments", "Avalanche", "Snowball"},
			Series: []BarSeries{
				{Name: "Principal", Values: []float64{32000, 32000, 32000}},
				{Name: "Interest", Values: []float64{11650, 6120, 6480}, Color: 2},
			},
		}),
		"bar-grouped": Bar(BarChart{
			Responsive: resp, Title: "Interest paid", Categories: []string{"2027", "2028", "2029", "2030"},
			Series: []BarSeries{
				{Name: "Avalanche", Values: []float64{2100, 1600, 900, 120}},
				{Name: "Snowball", Values: []float64{2150, 1700, 1050, 300}},
			},
		}),
		"donut": Donut(DonutChart{
			Responsive: resp, Title: "50/30/20 budget", CenterValue: "$4,200", CenterLabel: "take-home / mo",
			Slices: []Slice{{Label: "Needs", Value: 2100}, {Label: "Wants", Value: 1260}, {Label: "Savings & debt", Value: 840}},
		}),
		"progress": Progress(ProgressChart{
			Responsive: resp, Title: "Emergency fund", Label: "Emergency fund", Current: 4200, Goal: 12000,
			Milestones: []Milestone{{2000, "1 mo"}, {6000, "3 mo"}, {12000, "6 mo"}},
			Note:       "On track: 20 months to go at $390/mo",
		}),
		"timeline": Timeline(TimelineChart{
			Responsive: resp, Title: "Your milestones", StartYear: 2027, StartMonth: 1, StartAge: 24,
			Events: []Event{
				{Month: 0, Label: "Start: $32k in loans"},
				{Month: 8, Label: "Emergency fund: 1 month", Color: 3},
				{Month: 75, Label: "Debt-free", Detail: "saved $5,530 interest", Color: 6},
				{Month: 400, Label: "Millionaire", Color: 7},
			},
		}),
		"waterfall": Waterfall(WaterfallChart{
			Responsive: resp, Title: "Where your paycheck goes",
			Steps: []Step{
				{Label: "Gross pay", Value: 5000}, {Label: "Taxes", Value: -1150}, {Label: "Take-home", Total: true},
				{Label: "Rent", Value: -1500}, {Label: "Student loans", Value: -363}, {Label: "Living", Value: -1200},
				{Label: "Saved", Total: true},
			},
		}),
		"bar-compare-delays": Bar(BarChart{
			Responsive: resp, Title: "What waiting costs", Horizontal: true, Compare: true,
			Summary:    "Waiting 5 years costs you $228k by 65.",
			Categories: []string{"Start now", "Wait 1 yr", "Wait 3 yrs", "Wait 5 yrs", "Wait 10 yrs"},
			Series:     []BarSeries{{Name: "Balance at 65", Values: []float64{741000, 689000, 596000, 513000, 351000}}},
		}),
		"bar-compare-strategy": Bar(BarChart{
			Responsive: resp, Title: "Interest by strategy", Horizontal: true, Compare: true,
			Categories: []string{"Avalanche (highest APR first)", "Snowball (smallest balance first)"},
			Series:     []BarSeries{{Name: "Interest", Values: []float64{3886, 4183}, Color: 2}},
		}),
		"bar-sensitivity": Bar(BarChart{
			Responsive: resp, Title: "Invest vs prepay by return", Horizontal: true,
			Categories: []string{"3% return (prepay ahead)", "5% return (prepay ahead)", "7% return (invest ahead)", "9% return (invest ahead)"},
			Series: []BarSeries{
				{Name: "Investing ahead by", Values: []float64{0, 0, 426, 2670}, Color: 3},
				{Name: "Prepaying ahead by", Values: []float64{-3082, -1478, 0, 0}, Color: 1},
			},
			Stacked:    true,
			CatMarkers: []CatMarker{{At: 1.6, Label: "Break-even ≈ 6.4% return"}},
		}),
		"bar-reflines": Bar(BarChart{
			Responsive: resp, Title: "Rent check", Categories: []string{"Your rent", "30% guideline"},
			Series:   []BarSeries{{Name: "Monthly", Values: []float64{1500, 1230}, Color: 4}},
			RefLines: []RefLine{{Value: 1230, Label: "30% of take-home"}},
		}),
		"line-zero-ends": Line(LineChart{
			Responsive: resp, Title: "Debt payoff", StartYear: 2026, Stacked: true,
			Series: []Series{
				{Name: "Student loan", Points: payoff(20000, 0.055, 520)},
				{Name: "Credit card", Points: payoff(4000, 0.24, 300)},
				{Name: "Car loan", Points: payoff(3000, 0.07, 200)},
				{Name: "Minimums only (total)", Points: payoff(27000, 0.08, 300), Overlay: true, Dashed: true, Color: 7},
			},
			Markers: []Marker{{X: 14, Label: "Credit card paid off"}, {X: 16, Label: "Car loan paid off"}, {X: 45, Label: "Debt-free Sep 2030"}},
		}),
		"line-total-label": Line(LineChart{
			Responsive: resp, Title: "401(k) growth", StartYear: 2027, Stacked: true, EndLabelTotal: true,
			Series: []Series{{Name: "You put in", Points: contrib, Color: 4}, {Name: "Growth", Points: growth, Color: 3}},
		}),
	}
}

func investNowVsWait() (now, wait []Point) {
	r := 0.07 / 12
	a, b := 0.0, 0.0
	for m := 0; m <= 480; m++ {
		now = append(now, Point{float64(m), a})
		wait = append(wait, Point{float64(m), b})
		a = a*(1+r) + 500
		if m >= 60 {
			b = b*(1+r) + 500
		}
	}
	return
}

func millionaireMonth(p []Point) float64 {
	for _, q := range p {
		if q.Y >= 1e6 {
			return q.X
		}
	}
	return 0
}

func contribVsGrowth() (contrib, growth []Point) {
	r := 0.07 / 12
	bal, in := 0.0, 0.0
	for m := 0; m <= 360; m++ {
		contrib = append(contrib, Point{float64(m), in})
		growth = append(growth, Point{float64(m), bal - in})
		bal = bal*(1+r) + 400
		in += 400
	}
	return
}

func payoff(bal, apr, pay float64) []Point {
	var p []Point
	r := apr / 12
	for m := 0; m <= 600; m++ {
		p = append(p, Point{float64(m), bal})
		if bal <= 0 {
			break
		}
		bal = math.Max(0, bal*(1+r)-pay)
	}
	return p
}

// wellFormed decodes the whole document with encoding/xml.
func wellFormed(t *testing.T, name string, h template.HTML) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(string(h)))
	d.Strict = true
	depth, roots := 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s: malformed XML: %v\n%s", name, err, h)
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if v.Name.Local != "svg" {
					t.Errorf("%s: root is %q", name, v.Name.Local)
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if roots != 1 || depth != 0 {
		t.Errorf("%s: roots=%d depth=%d", name, roots, depth)
	}
}

var forbidden = []string{"NaN", "Inf", "<script", "javascript:", " style=", " onload", " onclick", " onerror", "href=", "<foreignObject", "<image", "@import", "url(http"}

func checkSafe(t *testing.T, name string, h template.HTML) {
	t.Helper()
	wellFormed(t, name, h)
	s := string(h)
	low := strings.ToLower(s)
	for _, bad := range forbidden {
		if strings.Contains(low, strings.ToLower(bad)) {
			t.Errorf("%s: output contains %q", name, bad)
		}
	}
	for _, want := range []string{`role="img"`, `<title id="`, `<desc id="`, `width="100%"`, `viewBox="0 0 `} {
		if !strings.Contains(s, want) {
			t.Errorf("%s: missing %s", name, want)
		}
	}
}

func TestAllChartsSafeAndWellFormed(t *testing.T) {
	for name, h := range sampleCharts() {
		checkSafe(t, name, h)
	}
}

func TestDeterministic(t *testing.T) {
	a, b := sampleCharts(), sampleCharts()
	for k := range a {
		if a[k] != b[k] {
			t.Errorf("%s: output not deterministic", k)
		}
	}
}

const evil = `<script>alert("x")</script> & ' " ]]> <!-- ` + "\x00\x07"

var badNums = []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e300, -1e300}

// hostileCharts builds every chart type with hostile labels and numbers.
func hostileCharts() map[string]template.HTML {
	pts := []Point{{0, 1}, {math.NaN(), math.Inf(1)}, {12, math.Inf(-1)}, {math.Inf(1), 5}, {24, 1e300}}
	return map[string]template.HTML{
		"line": Line(LineChart{Title: evil, Desc: evil, XLabel: evil, ID: evil,
			Series:  []Series{{Name: evil, Points: pts, Fill: true}, {Name: evil, Points: pts[:2]}},
			Gap:     &Gap{A: 0, B: 1, Label: evil},
			Markers: []Marker{{X: 12, Label: evil, Dot: true, Y: math.NaN()}, {X: math.NaN(), Label: evil}}}),
		"line-stacked": Line(LineChart{Title: evil, Stacked: true, X: XLinear,
			Series: []Series{{Name: evil, Points: pts}, {Name: evil, Points: pts}}}),
		"bar": Bar(BarChart{Title: evil, Categories: []string{evil, evil}, Compare: true,
			Series: []BarSeries{{Name: evil, Values: badNums}, {Name: evil, Values: []float64{-5, math.NaN()}}}}),
		"bar-markers": Bar(BarChart{Title: evil, Summary: evil, Categories: []string{evil, evil}, Horizontal: true, Compare: true,
			Series:     []BarSeries{{Name: evil, Values: []float64{1, math.NaN()}}},
			RefLines:   []RefLine{{Value: math.Inf(1), Label: evil}},
			CatMarkers: []CatMarker{{At: math.NaN(), Label: evil}, {At: 1e300, Label: evil}}}),
		"bar-markers-v": Bar(BarChart{Title: evil, Summary: evil, Categories: []string{evil, evil},
			Series:     []BarSeries{{Name: evil, Values: []float64{1, 2}}},
			RefLines:   []RefLine{{Value: math.NaN(), Label: evil}},
			CatMarkers: []CatMarker{{At: -1e300, Label: evil}}}),
		"line-summary": Line(LineChart{Title: evil, Summary: evil, Stacked: true, EndLabelTotal: true,
			Series: []Series{{Name: evil, Points: pts}, {Name: evil, Points: pts, Overlay: true}}}),
		"bar-h": Bar(BarChart{Title: evil, Categories: []string{evil, evil}, Horizontal: true, Stacked: true, Compare: true,
			Series: []BarSeries{{Name: evil, Values: badNums}, {Name: evil, Values: []float64{-5, math.NaN()}}}}),
		"donut": Donut(DonutChart{Title: evil, CenterLabel: evil, CenterValue: evil,
			Slices: []Slice{{Label: evil, Value: math.NaN()}, {Label: evil, Value: math.Inf(1)}, {Label: evil, Value: 3}}}),
		"progress": Progress(ProgressChart{Title: evil, Label: evil, Note: evil, Current: math.NaN(), Goal: math.Inf(1),
			Milestones: []Milestone{{math.NaN(), evil}, {5, evil}}}),
		"timeline": Timeline(TimelineChart{Title: evil, StartYear: 2027, StartMonth: 99,
			Events: []Event{{Month: math.NaN(), Label: evil, Detail: evil}, {Month: math.Inf(1), Label: evil}}}),
		"waterfall": Waterfall(WaterfallChart{Title: evil,
			Steps: []Step{{Label: evil, Value: math.Inf(1)}, {Label: evil, Value: math.NaN()}, {Label: evil, Total: true}}}),
	}
}

func TestEscapingAndNumericSafety(t *testing.T) {
	for name, h := range hostileCharts() {
		checkSafe(t, name, h)
		s := string(h)
		if !strings.Contains(s, "&lt;script&gt;") {
			t.Errorf("%s: escaped label not found", name)
		}
		if strings.Contains(s, "\x00") || strings.Contains(s, "\x07") {
			t.Errorf("%s: control characters leaked", name)
		}
	}
}

func TestEmptyAndEdgeCases(t *testing.T) {
	cases := map[string]template.HTML{
		"line-nil":           Line(LineChart{}),
		"line-empty-series":  Line(LineChart{Series: []Series{{Name: "a"}}}),
		"line-single-point":  Line(LineChart{Series: []Series{{Name: "a", Points: []Point{{5, 100}}}}}),
		"line-all-zero":      Line(LineChart{Series: []Series{{Name: "a", Points: []Point{{0, 0}, {12, 0}}}}}),
		"line-negative":      Line(LineChart{Series: []Series{{Name: "net worth", Points: []Point{{0, -30000}, {60, -5000}, {120, 40000}}}}}),
		"line-huge":          Line(LineChart{Series: []Series{{Name: "a", Points: []Point{{0, 0}, {600, 9e14}}}}}),
		"line-short-months":  Line(LineChart{Series: []Series{{Name: "a", Points: []Point{{0, 0}, {8, 900}}}}}),
		"line-bad-gap":       Line(LineChart{Series: []Series{{Name: "a", Points: []Point{{0, 1}}}}, Gap: &Gap{A: 0, B: 7}}),
		"line-many-series":   Line(LineChart{Series: make([]Series, 12)}),
		"line-unsorted":      Line(LineChart{X: XLinear, Series: []Series{{Name: "a", Points: []Point{{3, 1}, {1, 2}, {2, 3}}}}}),
		"line-3000-points":   Line(LineChart{Series: []Series{{Name: "a", Points: make([]Point, 3000)}}}),
		"bar-nil":            Bar(BarChart{}),
		"bar-no-series":      Bar(BarChart{Categories: []string{"a"}}),
		"bar-zero":           Bar(BarChart{Categories: []string{"a", "b"}, Series: []BarSeries{{Name: "x"}}}),
		"bar-negative":       Bar(BarChart{Categories: []string{"a", "b"}, Series: []BarSeries{{Name: "x", Values: []float64{-100, 50}}}}),
		"bar-neg-h-stack":    Bar(BarChart{Horizontal: true, Stacked: true, Categories: []string{"a"}, Series: []BarSeries{{Values: []float64{-100}}, {Values: []float64{60}}}}),
		"bar-huge":           Bar(BarChart{Categories: []string{"a"}, Series: []BarSeries{{Values: []float64{9e14}}}}),
		"bar-many-cats":      Bar(BarChart{Categories: make([]string, 100), Series: []BarSeries{{Values: []float64{1, 2, 3}}}}),
		"donut-nil":          Donut(DonutChart{}),
		"donut-zero":         Donut(DonutChart{Slices: []Slice{{Label: "a"}, {Label: "b"}}}),
		"donut-one":          Donut(DonutChart{Slices: []Slice{{Label: "all", Value: 10}}}),
		"donut-negative":     Donut(DonutChart{Slices: []Slice{{Label: "a", Value: -10}, {Label: "b", Value: 10}}}),
		"donut-tiny":         Donut(DonutChart{Slices: []Slice{{Label: "a", Value: 1e-9}, {Label: "b", Value: 10}}}),
		"donut-12":           Donut(DonutChart{Slices: make([]Slice, 12)}),
		"progress-nil":       Progress(ProgressChart{}),
		"progress-done":      Progress(ProgressChart{Current: 15000, Goal: 12000}),
		"progress-no-goal":   Progress(ProgressChart{Current: 500}),
		"progress-negative":  Progress(ProgressChart{Current: -500, Goal: 1000}),
		"timeline-nil":       Timeline(TimelineChart{}),
		"timeline-same":      Timeline(TimelineChart{Events: []Event{{Month: 5, Label: "a"}, {Month: 5, Label: "b"}}}),
		"timeline-negative":  Timeline(TimelineChart{Events: []Event{{Month: -5, Label: "a"}}}),
		"waterfall-nil":      Waterfall(WaterfallChart{}),
		"waterfall-zero":     Waterfall(WaterfallChart{Steps: []Step{{Label: "a"}}}),
		"waterfall-negative": Waterfall(WaterfallChart{Steps: []Step{{Label: "a", Value: -100}, {Label: "b", Value: 30}, {Label: "c", Total: true}}}),
	}
	for name, h := range cases {
		checkSafe(t, name, h)
	}
}

func TestManySeriesCappedAtEight(t *testing.T) {
	ss := make([]Series, 12)
	for i := range ss {
		ss[i] = Series{Name: "s", Points: []Point{{0, float64(i)}, {12, float64(i + 1)}}}
	}
	s := string(Line(LineChart{Series: ss, HideEndLabels: true}))
	if strings.Contains(s, "fc-l9") || strings.Count(s, `fill="none" class="fc-l`) != 8 {
		t.Errorf("expected exactly 8 series lines")
	}
}

func TestNiceTicks(t *testing.T) {
	tests := []struct {
		lo, hi float64
		n      int
		want   []float64
	}{
		{0, 100000, 5, []float64{0, 25000, 50000, 75000, 100000}},
		{0, 98000, 5, []float64{0, 25000, 50000, 75000, 100000}},
		{0, 1, 5, []float64{0, 0.25, 0.5, 0.75, 1}},
		{0, 0, 5, []float64{0, 0.25, 0.5, 0.75, 1}},
		{-30000, 40000, 5, []float64{-40000, -20000, 0, 20000, 40000}},
		{0, 1.2e6, 5, []float64{0, 500000, 1e6, 1.5e6}},
		{5, 5, 5, []float64{0, 2, 4, 6}},
		{-5, -5, 5, []float64{-6, -4, -2, 0}},
		{math.NaN(), math.Inf(1), 5, []float64{0, 0.25, 0.5, 0.75, 1}}, // non-finite → 0
		{0, 1e300, 5, []float64{0, 2.5e14, 5e14, 7.5e14, 1e15}},        // clamped
		{100, 0, 3, []float64{0, 50, 100}},
	}
	for _, tt := range tests {
		got := niceTicks(tt.lo, tt.hi, tt.n)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("niceTicks(%v,%v,%d) = %v, want %v", tt.lo, tt.hi, tt.n, got, tt.want)
		}
	}
}

func TestTickFormatter(t *testing.T) {
	tests := []struct {
		ticks []float64
		fm    Format
		want  []string
	}{
		{[]float64{0, 25000, 50000, 75000, 100000}, Currency, []string{"$0", "$25k", "$50k", "$75k", "$100k"}},
		{[]float64{0, 500000, 1e6, 1.5e6}, Currency, []string{"$0", "$0.5M", "$1M", "$1.5M"}},
		{[]float64{0, 2500, 5000, 7500}, Currency, []string{"$0", "$2,500", "$5,000", "$7,500"}},
		{[]float64{-20000, 0, 20000}, Currency, []string{"−$20k", "$0", "$20k"}},
		{[]float64{0, 12500, 25000}, Currency, []string{"$0", "$12.5k", "$25k"}},
		{[]float64{0, 0.25, 0.5}, Currency, []string{"$0", "$0.25", "$0.50"}},
		{[]float64{0, 25, 50}, Percent, []string{"0%", "25%", "50%"}},
		{[]float64{0, 2e9, 4e9}, Number, []string{"0", "2B", "4B"}},
	}
	for _, tt := range tests {
		fm := tickFormatter(tt.ticks, tt.fm)
		var got []string
		for _, v := range tt.ticks {
			got = append(got, fm(v))
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("tickFormatter(%v) = %v, want %v", tt.ticks, got, tt.want)
		}
	}
}

func TestFormatting(t *testing.T) {
	tests := []struct {
		v       float64
		fm      Format
		full, c string
	}{
		{0, Currency, "$0", "$0"},
		{1234.4, Currency, "$1,234", "$1,234"},
		{45.5, Currency, "$45.50", "$46"},
		{-1150, Currency, "−$1,150", "−$1,150"},
		{142345, Currency, "$142,345", "$142k"},
		{12500, Currency, "$12,500", "$12.5k"},
		{1234567, Currency, "$1,234,567", "$1.2M"},
		{999960, Currency, "$999,960", "$1M"},
		{-0.001, Currency, "$0", "$0"},
		{math.NaN(), Currency, "$0", "$0"},
		{math.Inf(1), Currency, "$0", "$0"},
		{1e300, Currency, "$1,000,000,000,000,000", "$1000T"},
		{12.34, Percent, "12.3%", "12.3%"},
		{1e6, Number, "1,000,000", "1M"},
	}
	for _, tt := range tests {
		if got := formatFull(tt.v, tt.fm); got != tt.full {
			t.Errorf("formatFull(%v) = %q, want %q", tt.v, got, tt.full)
		}
		if got := formatCompact(tt.v, tt.fm); got != tt.c {
			t.Errorf("formatCompact(%v) = %q, want %q", tt.v, got, tt.c)
		}
	}
}

func TestMonthAxisTicks(t *testing.T) {
	tests := []struct {
		c      LineChart
		lo, hi float64
		want   []string
	}{
		{LineChart{}, 0, 480, []string{"Now", "10y", "20y", "30y", "40y"}},
		{LineChart{StartAge: 25}, 0, 480, []string{"30", "40", "50", "60"}},
		{LineChart{StartYear: 2027}, 0, 120, []string{"2028", "2030", "2032", "2034", "2036"}},
		{LineChart{}, 0, 8, []string{"Now", "2mo", "4mo", "6mo", "8mo"}},
	}
	for _, tt := range tests {
		var got []string
		for _, x := range tt.c.xTicks(tt.lo, tt.hi, 6) {
			got = append(got, x.label)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("xTicks(%+v) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestLineFeatures(t *testing.T) {
	charts := sampleCharts()
	gap := string(charts["line-gap"])
	for _, want := range []string{"cost of waiting", "Millionaire at 61", "-hatch", `stroke-dasharray="6 4"`, "<title>Age 30 ·"} {
		if !strings.Contains(gap, want) {
			t.Errorf("line-gap missing %q", want)
		}
	}
	if !strings.Contains(string(charts["line-stacked"]), `fill-opacity="0.38"`) {
		t.Error("stacked areas missing")
	}
	// Gap label shows the dollar difference at the end.
	now, wait := investNowVsWait()
	diff := now[len(now)-1].Y - wait[len(wait)-1].Y
	if !strings.Contains(gap, ">+$412k<") || !strings.Contains(gap, ">$1.3M<") || !strings.Contains(gap, ">$901k<") {
		t.Errorf("gap amount %s (and end labels) not labeled in one consistent unit", formatCompact(diff, Currency))
	}
}

func TestTables(t *testing.T) {
	now, wait := investNowVsWait()
	lt := LineChart{Title: "x", StartAge: 25, Series: []Series{{Name: "Now", Points: now}, {Name: "Wait", Points: wait}}}.Table()
	if len(lt.Header) != 3 || len(lt.Rows) != 41 || lt.Rows[0][0] != "Age 25" || lt.Rows[40][0] != "Age 65" {
		t.Errorf("line table: header=%v rows=%d first=%v", lt.Header, len(lt.Rows), lt.Rows[0])
	}
	st := LineChart{Stacked: true, Series: []Series{{Name: "a", Points: []Point{{0, 1}, {12, 2}}}, {Name: "b", Points: []Point{{0, 3}, {12, 4}}}}}.Table()
	if got := st.Rows[len(st.Rows)-1]; !reflect.DeepEqual(got, []string{"Year 1", "$2", "$4", "$6"}) {
		t.Errorf("stacked table last row = %v", got)
	}
	bt := BarChart{Categories: []string{"A", "B"}, Series: []BarSeries{{Name: "P", Values: []float64{1, 2}}, {Name: "I", Values: []float64{3}}}}.Table()
	if !reflect.DeepEqual(bt.Rows, [][]string{{"A", "$1", "$3", "$4"}, {"B", "$2", "$0", "$2"}}) {
		t.Errorf("bar table = %v", bt.Rows)
	}
	dt := DonutChart{Slices: []Slice{{Label: "a", Value: 1}, {Label: "b", Value: 3}}}.Table()
	if !reflect.DeepEqual(dt.Rows, [][]string{{"a", "$1", "25%"}, {"b", "$3", "75%"}, {"Total", "$4", "100%"}}) {
		t.Errorf("donut table = %v", dt.Rows)
	}
	wt := WaterfallChart{Steps: []Step{{Label: "Pay", Value: 100}, {Label: "Tax", Value: -20}, {Label: "Net", Total: true}}}.Table()
	if !reflect.DeepEqual(wt.Rows, [][]string{{"Pay", "$100", "$100"}, {"Tax", "−$20", "$80"}, {"Net", "—", "$80"}}) {
		t.Errorf("waterfall table = %v", wt.Rows)
	}
	tt := TimelineChart{StartYear: 2027, StartMonth: 11, Events: []Event{{Month: 14, Label: "b"}, {Month: 2, Label: "a"}}}.Table()
	if tt.Rows[0][0] != "Jan 2028" || tt.Rows[1][0] != "Jan 2029" {
		t.Errorf("timeline table = %v", tt.Rows)
	}
	pt := ProgressChart{Current: 5, Goal: 10, Milestones: []Milestone{{5, "half"}}}.Table()
	if !reflect.DeepEqual(pt.Rows, [][]string{{"Current", "$5", ""}, {"half", "$5", "Yes"}, {"Goal", "$10", "No"}}) {
		t.Errorf("progress table = %v", pt.Rows)
	}
}

func TestDonutFoldsOther(t *testing.T) {
	var sl []Slice
	for i := 0; i < 10; i++ {
		sl = append(sl, Slice{Label: string(rune('a' + i)), Value: float64(10 - i)})
	}
	tb := DonutChart{Slices: sl}.Table()
	if len(tb.Rows) != 9 || tb.Rows[7][0] != "Other" || tb.Rows[7][1] != "$6" {
		t.Errorf("fold: %v", tb.Rows)
	}
}

func TestLabelTruncation(t *testing.T) {
	long := strings.Repeat("a", 500)
	s := string(Bar(BarChart{Title: long, Categories: []string{long}, Series: []BarSeries{{Name: long, Values: []float64{1}}}}))
	if strings.Contains(s, strings.Repeat("a", maxLabelRunes+1)) {
		t.Error("label not truncated")
	}
}

func TestCustomIDSanitized(t *testing.T) {
	s := string(Donut(DonutChart{ID: `a" onload="x`, Slices: []Slice{{Label: "a", Value: 1}}}))
	if !strings.Contains(s, `id="fc-aonloadx-t"`) {
		t.Errorf("id not sanitized: %.300s", s)
	}
}

func TestCSSHasAllSlots(t *testing.T) {
	for i := 1; i <= 8; i++ {
		n := string(rune('0' + i))
		for _, want := range []string{"--fc-" + n + ":", ".fc-f" + n + "{", ".fc-l" + n + "{"} {
			if !strings.Contains(CSS, want) {
				t.Errorf("CSS missing %s", want)
			}
		}
	}
	if strings.Contains(CSS, "url(") || strings.Contains(CSS, "@import") {
		t.Error("CSS must not reference external resources")
	}
}

// TestWriteGallery writes an HTML page with every chart for visual review.
// Run with CHART_GALLERY=1 (optionally CHART_GALLERY_OUT=path).
func TestWriteGallery(t *testing.T) {
	if os.Getenv("CHART_GALLERY") != "1" {
		t.Skip("set CHART_GALLERY=1 to write the gallery")
	}
	out := os.Getenv("CHART_GALLERY_OUT")
	if out == "" {
		out = "/private/tmp/claude-501/s/057853628592/scratchpad/chart-gallery.html"
	}
	charts := sampleChartsR(true)
	for k, v := range hostileCharts() {
		charts["hostile-"+k] = v
	}
	names := make([]string, 0, len(charts))
	for k := range charts {
		names = append(names, k)
	}
	sortStrings(names)
	for _, theme := range []string{"light", "dark"} {
		var b strings.Builder
		b.WriteString(`<!doctype html><html data-theme="` + theme + `"><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>chart gallery</title><style>` + CSS +
			`body{font-family:system-ui;margin:0;padding:16px;background:#f7f5f0;color:#191919}
[data-theme=dark] body{background:#100f17;color:#f2f0fa}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,560px),1fr));gap:16px}
figure{margin:0;padding:18px;border-radius:12px;background:#fff;--fc-surface:#fff}
[data-theme=dark] figure{background:#1b1a25;--fc-surface:#1b1a25}
figcaption{font-size:13px;opacity:.7;margin-bottom:6px}</style><div class=grid>`)
		for _, n := range names {
			b.WriteString("<figure><figcaption>" + template.HTMLEscapeString(n) + "</figcaption>" + string(charts[n]) + "</figure>")
		}
		b.WriteString("</div></html>")
		path := out
		if theme == "dark" {
			path = strings.TrimSuffix(out, ".html") + "-dark.html"
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestStackedOverlay(t *testing.T) {
	c := LineChart{Stacked: true, Series: []Series{
		{Name: "Card", Points: []Point{{0, 1000}, {12, 500}, {24, 0}}},
		{Name: "Baseline total", Points: []Point{{24, 2500}, {0, 3000}, {12, 2800}}, Overlay: true, Dashed: true},
		{Name: "Loan", Points: []Point{{0, 2000}, {12, 1500}, {24, 1000}}},
	}}
	ss := prepSeries(c.Series, true)
	// Loan stacks on Card, skipping the overlay; the overlay is unstacked and sorted.
	if got := ss[2].pts[0].Y; got != 3000 {
		t.Errorf("loan top = %v, want 3000", got)
	}
	if ss[1].pts[0] != (Point{0, 3000}) || ss[1].base[0] != 0 {
		t.Errorf("overlay = %v base %v", ss[1].pts, ss[1].base)
	}
	h := Line(c)
	checkSafe(t, "overlay", h)
	s := string(h)
	if strings.Count(s, `fill-opacity="0.38"`) != 2 {
		t.Error("expected 2 stacked areas (overlay must not be filled)")
	}
	if !strings.Contains(s, `stroke-dasharray="4 3"`) {
		t.Error("overlay should have a dashed line legend key")
	}
	tb := c.Table()
	if !reflect.DeepEqual(tb.Header, []string{"When", "Card", "Baseline total", "Loan", "Total"}) {
		t.Errorf("header = %v", tb.Header)
	}
	if last := tb.Rows[len(tb.Rows)-1]; !reflect.DeepEqual(last, []string{"Year 2", "$0", "$2,500", "$1,000", "$1,000"}) {
		t.Errorf("last row = %v", last)
	}
	// Overlay on a non-stacked chart is a no-op.
	if prepSeries(c.Series, false)[1].overlay {
		t.Error("overlay flag must be ignored when not stacked")
	}
}

func waitTotal() []Point {
	r := 0.07 / 12
	bal := 0.0
	var p []Point
	for m := 0; m <= 360; m++ {
		p = append(p, Point{float64(m), bal})
		if m >= 60 {
			bal = bal*(1+r) + 400
		}
	}
	return p
}

func relLum(h string) float64 {
	v, _ := strconv.ParseUint(h[1:], 16, 32)
	ch := []float64{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
	for i, c := range ch {
		if c <= 0.03928 {
			ch[i] = c / 12.92
		} else {
			ch[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*ch[0] + 0.7152*ch[1] + 0.0722*ch[2]
}

func contrast(a, b string) float64 {
	la, lb := relLum(a), relLum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// WEB-09: every series color is >= 3:1 against the card it is drawn on.
func TestPaletteContrast(t *testing.T) {
	for i := range 8 {
		if c := contrast(PaletteLight[i], "#ffffff"); c < 3 {
			t.Errorf("light slot %d %s: %.2f:1 vs #ffffff", i+1, PaletteLight[i], c)
		}
		if c := contrast(PaletteDark[i], "#1b1a25"); c < 3 {
			t.Errorf("dark slot %d %s: %.2f:1 vs #1b1a25", i+1, PaletteDark[i], c)
		}
		if c := contrast(PaletteDark[i], "#191919"); c < 3 {
			t.Errorf("dark slot %d %s: %.2f:1 vs #191919", i+1, PaletteDark[i], c)
		}
		if !strings.Contains(CSS, "--fc-"+strconv.Itoa(i+1)+":"+PaletteLight[i]) {
			t.Errorf("CSS light slot %d does not match PaletteLight", i+1)
		}
	}
}

// WEB-15: Summary leads the <desc>.
func TestSummaryLeadsDesc(t *testing.T) {
	sum := "Waiting 5 years costs you $228k"
	charts := map[string]template.HTML{
		"line":      Line(LineChart{Summary: sum, Series: []Series{{Name: "a", Points: []Point{{0, 1}, {12, 2}}}}}),
		"bar":       Bar(BarChart{Summary: sum, Categories: []string{"a"}, Series: []BarSeries{{Values: []float64{1}}}}),
		"donut":     Donut(DonutChart{Summary: sum, Slices: []Slice{{Label: "a", Value: 1}}}),
		"progress":  Progress(ProgressChart{Summary: sum, Current: 1, Goal: 2}),
		"timeline":  Timeline(TimelineChart{Summary: sum, Events: []Event{{Label: "a"}}}),
		"waterfall": Waterfall(WaterfallChart{Summary: sum, Steps: []Step{{Label: "a", Value: 1}}}),
		"empty":     Line(LineChart{Summary: sum}),
	}
	for name, h := range charts {
		if !strings.Contains(string(h), `-d">`+template.HTMLEscapeString(sum)+".") {
			t.Errorf("%s: desc does not start with the summary: %.400s", name, h)
		}
	}
	// Without Summary the generated description is unchanged.
	if got := joinDesc("", "", func() string { return "data" }); got != "data" {
		t.Errorf("joinDesc = %q", got)
	}
	if got := joinDesc("Insight!", "data", nil); got != "Insight! data" {
		t.Errorf("joinDesc = %q", got)
	}
}

// WEB-11: Responsive emits a narrow and a wide variant in a wrapper.
func TestResponsive(t *testing.T) {
	for name, h := range sampleChartsR(true) {
		s := string(h)
		if !strings.HasPrefix(s, `<div class="fc-rs"><div class="fc-narrow"><svg `) || strings.Count(s, "<svg ") != 2 {
			t.Fatalf("%s: not a responsive pair: %.120s", name, s)
		}
		if !strings.Contains(s, `viewBox="0 0 340 `) || !strings.Contains(s, `viewBox="0 0 640 `) {
			t.Errorf("%s: missing 340/640 variants", name)
		}
		// Each variant is a complete, safe SVG with its own ids.
		i := strings.Index(s, `</svg>`) + len(`</svg>`)
		narrow := s[len(`<div class="fc-rs"><div class="fc-narrow">`):i]
		j := strings.Index(s, `<div class="fc-wide">`) + len(`<div class="fc-wide">`)
		wide := s[j : len(s)-len(`</div></div>`)]
		checkSafe(t, name+"-narrow", template.HTML(narrow))
		checkSafe(t, name+"-wide", template.HTML(wide))
		idN := regexp.MustCompile(`id="([^"]+)-t"`).FindStringSubmatch(narrow)[1]
		idW := regexp.MustCompile(`id="([^"]+)-t"`).FindStringSubmatch(wide)[1]
		if idN == idW {
			t.Errorf("%s: variants share id %s", name, idN)
		}
	}
	if !strings.Contains(CSS, "@container (min-width:520px)") {
		t.Error("CSS lacks the responsive container query")
	}
}

// WEB-08: equal end labels merge; labels stay inside the plot.
func TestLayoutEndLabels(t *testing.T) {
	in := []endLabel{{y: 200, ly: 200, s: "$0"}, {y: 200, ly: 200, s: "$0"}, {y: 199, ly: 199, s: "$0"}, {y: 198, ly: 198, s: "$5k"}}
	out := layoutEndLabels(in, 10, 200)
	if len(out) != 2 {
		t.Fatalf("want 2 labels after merging, got %v", out)
	}
	for i, e := range out {
		if e.ly < 10 || e.ly > 200 {
			t.Errorf("label %d at %v outside [10,200]", i, e.ly)
		}
		if i > 0 && e.ly-out[i-1].ly < endLabelDY-1e-9 {
			t.Errorf("labels %d,%d overlap: %v", i-1, i, out)
		}
	}
	// Many labels near the bottom are pushed up, not off the chart.
	var many []endLabel
	for i := range 5 {
		many = append(many, endLabel{y: 195, ly: 195, s: strconv.Itoa(i)})
	}
	for _, e := range layoutEndLabels(many, 10, 200) {
		if e.ly > 200 || e.ly < 10 {
			t.Errorf("label %q at %v off chart", e.s, e.ly)
		}
	}
}

var (
	reLine = regexp.MustCompile(`<line x1="([-\d.]+)" y1="([-\d.]+)" x2="([-\d.]+)" y2="([-\d.]+)"`)
	reText = regexp.MustCompile(`<text x="([-\d.]+)" y="([-\d.]+)"[^>]*>([^<]*)</text>`)
)

func atof(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

// WEB-08: in horizontal bars no vertical rule crosses a category label, and
// value labels are clear of the dashed comparison line.
func TestHorizontalBarRulesAvoidLabels(t *testing.T) {
	cats := []string{"Start now", "Wait 1 yr", "Wait 3 yrs", "Wait 5 yrs", "Wait 10 yrs"}
	for _, w := range []int{340, 640} {
		s := string(Bar(BarChart{Width: w, Horizontal: true, Compare: true, Categories: cats,
			Series:     []BarSeries{{Name: "Balance", Values: []float64{741000, 689000, 596000, 513000, 351000}}},
			RefLines:   []RefLine{{Value: 600000, Label: "Goal"}},
			CatMarkers: []CatMarker{{At: 2.5, Label: "Break-even"}}}))
		checkSafe(t, "hbar", template.HTML(s))
		var catY []float64
		for _, m := range reText.FindAllStringSubmatch(s, -1) {
			for _, c := range cats {
				if m[3] == c {
					catY = append(catY, atof(m[2]))
				}
			}
		}
		if len(catY) != len(cats) {
			t.Fatalf("found %d category labels", len(catY))
		}
		for _, m := range reLine.FindAllStringSubmatch(s, -1) {
			x1, y1, x2, y2 := atof(m[1]), atof(m[2]), atof(m[3]), atof(m[4])
			if x1 != x2 {
				continue
			}
			for _, cy := range catY { // label glyphs span roughly [cy-12, cy+3]
				if math.Min(y1, y2) < cy+3 && math.Max(y1, y2) > cy-12 && x1 < 140 {
					t.Errorf("w=%d: vertical rule x=%v y=%v..%v crosses category label at y=%v", w, x1, y1, y2, cy)
				}
			}
		}
		for _, want := range []string{"Break-even", "Goal", "baseline", "−$52k"} {
			if !strings.Contains(s, ">"+want+"<") {
				t.Errorf("w=%d: missing %q", w, want)
			}
		}
	}
}

// WEB-11: narrow horizontal axes drop ticks instead of overlapping labels.
func TestNarrowTickLabelsDoNotOverlap(t *testing.T) {
	s := string(Bar(BarChart{Width: 340, Horizontal: true, Stacked: true,
		Categories: []string{"3%", "5%", "7%", "9%"},
		Series:     []BarSeries{{Values: []float64{0, 0, 426, 2670}}, {Values: []float64{-3082, -1478, 0, 0}}}}))
	all := reText.FindAllStringSubmatch(s, -1)
	maxY := 0.0
	for _, m := range all {
		maxY = math.Max(maxY, atof(m[2]))
	}
	prevEnd := -1e9
	ticks := 0
	for _, m := range all {
		if atof(m[2]) != maxY {
			continue // only the tick row at the bottom
		}
		ticks++
		x, w := atof(m[1]), textW(m[3], fsSmall)
		x0 := x - w/2
		if strings.Contains(m[0], `text-anchor="end"`) {
			x0 = x - w
		} else if !strings.Contains(m[0], "text-anchor") {
			x0 = x
		}
		if x0 < prevEnd {
			t.Errorf("tick %q overlaps the previous one", m[3])
		}
		prevEnd = x0 + w
	}
	if ticks < 2 {
		t.Errorf("found %d ticks", ticks)
	}
}

// WEB-16: EndLabelTotal labels the stack total.
func TestEndLabelTotal(t *testing.T) {
	c := LineChart{Stacked: true, Series: []Series{
		{Name: "In", Points: []Point{{0, 0}, {12, 48000}}},
		{Name: "Growth", Points: []Point{{0, 0}, {12, 199000}}},
	}}
	if s := string(Line(c)); !strings.Contains(s, ">$199k<") || strings.Contains(s, ">$247k<") {
		t.Error("default should label the band's own value")
	}
	c.EndLabelTotal = true
	if s := string(Line(c)); !strings.Contains(s, ">$247k<") || !strings.Contains(s, ">$48k<") {
		t.Error("EndLabelTotal should label the total and keep the lower band")
	}
}

// Early-ending series are labeled beside their dot (or not at all at $0).
func TestEarlyEndingSeriesLabels(t *testing.T) {
	s := string(Line(LineChart{Series: []Series{
		{Name: "paid", Points: []Point{{0, 100}, {6, 0}}},
		{Name: "partial", Points: []Point{{0, 500}, {8, 391}}},
		{Name: "long", Points: []Point{{0, 900}, {24, 50}}},
	}}))
	if strings.Count(s, ">$0<") != 1 { // only the y-axis tick
		t.Errorf("paid-off series should not get a $0 end label")
	}
	if !strings.Contains(s, ">$391<") || !strings.Contains(s, ">$50<") {
		t.Error("missing end labels")
	}
}

// WEB-19.3: one abbreviation scheme per chart.
func TestCompactScheme(t *testing.T) {
	tests := []struct {
		vals []float64
		in   []float64
		want []string
	}{
		{[]float64{0, 20000}, []float64{20000, 4000, 363, 0, -1500}, []string{"$20k", "$4k", "$363", "$0", "−$1.5k"}},
		{[]float64{0, 5000}, []float64{5000, 363, -1150}, []string{"$5,000", "$363", "−$1,150"}},
		{[]float64{0, 1.3e6}, []float64{1.3e6, 901000, 412000, 3886, 4}, []string{"$1.3M", "$901k", "$412k", "$3.9k", "$4"}},
		{[]float64{math.NaN(), math.Inf(1)}, []float64{math.NaN()}, []string{"$0"}},
	}
	for _, tt := range tests {
		cf := compactScheme(tt.vals, Currency)
		for i, v := range tt.in {
			if got := cf(v); got != tt.want[i] {
				t.Errorf("scheme(%v)(%v) = %q, want %q", tt.vals, v, got, tt.want[i])
			}
		}
	}
	// A bar chart with $20k and $4,000 bars labels both in k.
	s := string(Bar(BarChart{Horizontal: true, Categories: []string{"a", "b"}, Series: []BarSeries{{Values: []float64{20000, 4000}}}}))
	if !strings.Contains(s, ">$20k<") || !strings.Contains(s, ">$4k<") {
		t.Errorf("mixed bar labels")
	}
}

// WEB-11: Responsive output never repeats an element id, with or without an explicit ID.
func TestResponsiveUniqueIDs(t *testing.T) {
	reID := regexp.MustCompile(`\bid="([^"]+)"`)
	pts := []Point{{0, 1}, {12, 2}}
	for _, id := range []string{"", "chart1"} {
		out := []template.HTML{
			Line(LineChart{ID: id, Responsive: true, Series: []Series{{Name: "a", Points: pts}, {Name: "b", Points: pts}}, Gap: &Gap{A: 0, B: 1}}),
			Line(LineChart{ID: id, Responsive: true}),
			Bar(BarChart{ID: id, Responsive: true, Categories: []string{"a"}, Series: []BarSeries{{Values: []float64{1}}}}),
			Donut(DonutChart{ID: id, Responsive: true, Slices: []Slice{{Label: "a", Value: 1}}}),
			Progress(ProgressChart{ID: id, Responsive: true, Current: 1, Goal: 2}),
			Timeline(TimelineChart{ID: id, Responsive: true, Events: []Event{{Label: "a"}}}),
			Waterfall(WaterfallChart{ID: id, Responsive: true, Steps: []Step{{Label: "a", Value: 1}}}),
		}
		seen := map[string]bool{} // auto ids: unique across all charts too
		for _, h := range out {
			if id != "" { // the same explicit ID is reused here, so check per chart
				seen = map[string]bool{}
			}
			for _, m := range reID.FindAllStringSubmatch(string(h), -1) {
				if seen[m[1]] {
					t.Errorf("ID %q: duplicate id %q", id, m[1])
				}
				seen[m[1]] = true
			}
		}
	}
}

// WEB-19.2: a StartYear axis labels the starting year when it fits.
func TestStartYearTick(t *testing.T) {
	var pts []Point
	for m := 0; m <= 47; m++ {
		pts = append(pts, Point{float64(m), float64(1000 - m*20)})
	}
	s := string(Line(LineChart{StartYear: 2026, Series: []Series{{Name: "a", Points: pts}}}))
	if !strings.Contains(s, ">2026<") {
		t.Errorf("start year tick missing")
	}
	// 2025 start with a 10-year step: 2025 is added before 2030 when it fits.
	pts = nil
	for m := 0; m <= 480; m += 12 {
		pts = append(pts, Point{float64(m), 1})
	}
	s = string(Line(LineChart{Width: 640, StartYear: 2025, Series: []Series{{Name: "a", Points: pts}}}))
	if !strings.Contains(s, ">2025<") || !strings.Contains(s, ">2030<") {
		t.Errorf("start year 2025 / 2030 ticks missing")
	}
}
