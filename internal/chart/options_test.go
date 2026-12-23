package chart

import (
	"strings"
	"testing"
)

func TestBarMissing(t *testing.T) {
	c := BarChart{ID: "m", Title: "Timing", Horizontal: true, Categories: []string{"Now (you)", "In 1 year"},
		Series: []BarSeries{
			{Name: "Save per month", Values: []float64{999, 884.62}, Missing: []bool{true}},
			{Name: "Free cash after leave", Values: []float64{242.94, 242.94}},
		}}
	s := string(Bar(c))
	checkSVG(t, "bar missing", Bar(c))
	for _, bad := range []string{"Now (you) · Save per month", "$999"} {
		if strings.Contains(s, bad) {
			t.Errorf("missing bar still drawn: %q", bad)
		}
	}
	for _, want := range []string{"Now (you) · Free cash after leave: $243", "In 1 year · Save per month: $885"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	tb := c.Table()
	if tb.Rows[0][1] != "—" || tb.Rows[1][1] == "—" {
		t.Errorf("table rows = %v", tb.Rows)
	}
	// Missing beyond Values, or false, changes nothing.
	plain := c
	plain.Series = []BarSeries{{Name: "a", Values: []float64{1, 2}}, {Name: "b", Values: []float64{3, 4}}}
	withFalse := plain
	withFalse.Series = []BarSeries{{Name: "a", Values: []float64{1, 2}, Missing: []bool{false, false, true}}, plain.Series[1]}
	if Bar(plain) != Bar(withFalse) {
		t.Error("Missing=false altered the output")
	}
}

func TestBarWrapLabels(t *testing.T) {
	long := "After leave (Apr 2029): take-home + $135 tax help"
	c := BarChart{ID: "w", Title: "Month", Horizontal: true, Stacked: true, Width: 340,
		Categories: []string{"Today", long},
		Series:     []BarSeries{{Name: "Rent", Values: []float64{1400, 1400}}}}
	off := string(Bar(c))
	if strings.Contains(off, "$135 tax help<") {
		t.Fatal("test premise: label should be cut without WrapLabels at 340")
	}
	c.WrapLabels = true
	on := string(Bar(c))
	checkSVG(t, "bar wrap", Bar(c))
	for _, want := range []string{">After leave (Apr 2029):<", ">take-home + $135 tax help<"} {
		if !strings.Contains(on, want) {
			t.Errorf("wrapped label missing %q", want)
		}
	}
	// Labels that fit are not wrapped, so the output is unchanged.
	short := BarChart{ID: "s", Horizontal: true, Categories: []string{"a", "b"}, Series: []BarSeries{{Values: []float64{1, 2}}}}
	wrapped := short
	wrapped.WrapLabels = true
	if Bar(short) != Bar(wrapped) {
		t.Error("WrapLabels changed a chart whose labels fit")
	}
}

func TestWrapText(t *testing.T) {
	tests := []struct {
		s    string
		w    float64
		want []string
	}{
		{"short", 300, []string{"short"}},
		{"After leave (Apr 2029): take-home + $135 tax help", 300, []string{"After leave (Apr 2029):", "take-home + $135 tax help"}},
		{"one two three four five six seven eight", 150, []string{"one two three", "four five six s…"}}, // 16 characters fit
		{"Supercalifragilisticexpialidocious", 100, []string{"Supercalif…"}},                            // no space: cut, not wrapped,
	}
	// The first line shares its row with the right-lane text; the second
	// gets the full width (QA-M8-07).
	if got := wrapText("After leave (Apr 2029): take-home + $135 tax help", 15.4, 210, 340); strings.Join(got, "|") != "After leave (Apr 2029):|take-home + $135 tax help" {
		t.Errorf("narrow first line: got %q", got)
	}
	for _, tc := range tests {
		got := wrapText(tc.s, 15.4, tc.w, tc.w)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("wrapText(%q, %v) = %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}

func TestWaterfallLabelLane(t *testing.T) {
	steps := []Step{{Label: "One-time costs", Value: 2275}, {Label: "Pay lost during leave", Value: 10800},
		{Label: "Your budget shortfall", Value: 3551.76}, {Label: "Tax help", Value: -406}, {Label: "Baby-ready fund", Total: true}}
	c := WaterfallChart{ID: "wf", Title: "Fund", Width: 340, Steps: steps}
	off := string(Waterfall(c))
	if strings.Contains(off, ">Pay lost during leave<") {
		t.Fatal("test premise: label should be cut in the side column at 340")
	}
	c.LabelLane = true
	on := string(Waterfall(c))
	checkSVG(t, "waterfall lanes", Waterfall(c))
	for _, st := range steps {
		if !strings.Contains(on, ">"+st.Label+"<") {
			t.Errorf("lane label %q not shown in full", st.Label)
		}
	}
	// Wide variant: labels fit beside the bars, so LabelLane changes nothing.
	c.Width = 640
	wide := c
	wide.LabelLane = false
	if Waterfall(c) != Waterfall(wide) {
		t.Error("LabelLane changed a layout whose labels fit")
	}
}
