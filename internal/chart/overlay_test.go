package chart

import (
	"math"
	"regexp"
	"strings"
	"testing"
)

func overlayChart(ovs ...Overlay) BarChart {
	return BarChart{
		ID: "ov", Title: "Your month", Horizontal: true, Stacked: true,
		Categories: []string{"Today", "After leave"},
		Series: []BarSeries{
			{Name: "Rent", Values: []float64{1400, 1400}},
			{Name: "Baby", Values: []float64{0, 3000}},
			{Name: "Free cash", Values: []float64{1000, 0}},
		},
		Overlays: ovs,
	}
}

func TestBarOverlays(t *testing.T) {
	tests := []struct {
		name      string
		c         BarChart
		wantRects int
		wantText  []string
		notText   []string
	}{
		{"none", overlayChart(), 0, nil, []string{"fc-overlay", "<pattern"}},
		{"shortfall", overlayChart(Overlay{Category: 1, From: 3900, To: 4400, Label: "Shortfall −$500"}), 1,
			[]string{`class="fc-overlay"`, "Shortfall −$500", "After leave · Shortfall −$500</title>", `fill="url(#fc-ov-ov0)"`, "<pattern"}, nil},
		{"reversed range", overlayChart(Overlay{Category: 0, From: 4400, To: 3900, Label: "x"}), 1, []string{"Today · x</title>"}, nil},
		{"bad category and empty range ignored", overlayChart(
			Overlay{Category: 5, From: 0, To: 1}, Overlay{Category: -1, From: 0, To: 1}, Overlay{Category: 0, From: 2, To: 2}), 0, nil, []string{"fc-overlay"}},
		{"NaN and Inf clean to an empty range", overlayChart(Overlay{Category: 1, From: math.NaN(), To: math.Inf(1), Label: "n"}), 0, nil, []string{"NaN", "Inf"}},
		{"escaped label", overlayChart(Overlay{Category: 1, From: 1, To: 2, Label: `<script>"&`}), 1, []string{"&lt;script&gt;"}, []string{"<script"}},
		{"vertical ignores overlays", func() BarChart {
			c := overlayChart(Overlay{Category: 1, From: 1, To: 2, Label: "x"})
			c.Horizontal = false
			return c
		}(), 0, nil, []string{"fc-overlay"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := Bar(tc.c)
			checkSVG(t, "bar overlay", out)
			s := string(out)
			if got := strings.Count(s, `class="fc-overlay"`); got != tc.wantRects {
				t.Errorf("overlay rects = %d, want %d", got, tc.wantRects)
			}
			for _, w := range tc.wantText {
				if !strings.Contains(s, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range tc.notText {
				if strings.Contains(s, w) {
					t.Errorf("unexpected %q", w)
				}
			}
		})
	}
}

// The overlay extends the value axis, so a band past the bars stays inside
// the plot.
func TestBarOverlayExtendsDomain(t *testing.T) {
	c := overlayChart(Overlay{Category: 1, From: 4400, To: 9000, Label: "Shortfall"})
	s := string(Bar(c))
	re := regexp.MustCompile(`<rect x="([0-9.]+)" y="[0-9.]+" width="([0-9.]+)"`)
	m := re.FindStringSubmatch(s)
	if m == nil {
		t.Fatal("no overlay rect")
	}
	if !strings.Contains(s, ">$9k<") && !strings.Contains(s, ">$10k<") {
		t.Errorf("axis does not reach the overlay end: %s", s)
	}
}

func TestBarOverlayResponsiveUniqueIDs(t *testing.T) {
	c := overlayChart(Overlay{Category: 1, From: 4400, To: 5000, Label: "Shortfall"})
	c.Responsive = true
	s := string(Bar(c))
	reID := regexp.MustCompile(`\bid="([^"]+)"`)
	seen := map[string]bool{}
	for _, m := range reID.FindAllStringSubmatch(s, -1) {
		if seen[m[1]] {
			t.Errorf("duplicate id %q", m[1])
		}
		seen[m[1]] = true
	}
	if strings.Count(s, `class="fc-overlay"`) != 2 {
		t.Error("want one overlay per variant")
	}
}
