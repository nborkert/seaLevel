package chart

// Security fuzz tests (docs/SECURITY_REVIEW.md): every user-controllable
// string a chart accepts is fed arbitrary bytes, and the SVG output must
// stay well-formed, contain only an allowlisted set of elements and
// attributes, and never let a raw '<' from the input through.

import (
	"encoding/xml"
	"errors"
	"html/template"
	"io"
	"math"
	"strings"
	"testing"
)

var secAllowedElems = map[string]bool{
	"svg": true, "title": true, "desc": true, "defs": true, "g": true, "path": true,
	"rect": true, "line": true, "circle": true, "text": true, "tspan": true,
	"polyline": true, "polygon": true, "pattern": true, "clipPath": true,
	"linearGradient": true, "stop": true, "mask": true, "ellipse": true,
}

// checkSVG parses out strictly and enforces the element/attribute allowlist.
func checkSVG(t *testing.T, kind string, out template.HTML) {
	t.Helper()
	s := string(out)
	if !strings.HasPrefix(s, "<svg ") || !strings.HasSuffix(s, "</svg>") {
		t.Fatalf("%s: output is not a single <svg> element: %.80q", kind, s)
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"<script", "<foreignobject", "<iframe", "<style", "<!--", "<![cdata[", "<?"} {
		if strings.Contains(low, bad) {
			t.Fatalf("%s: output contains %q", kind, bad)
		}
	}
	d := xml.NewDecoder(strings.NewReader(s))
	d.Strict = true
	depth, roots := 0, 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("%s: output is not well-formed XML: %v\n%.300s", kind, err, s)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			if !secAllowedElems[e.Name.Local] {
				t.Fatalf("%s: unexpected element <%s>", kind, e.Name.Local)
			}
			for _, a := range e.Attr {
				n := strings.ToLower(a.Name.Local)
				if strings.HasPrefix(n, "on") || n == "href" || n == "style" || a.Name.Space == "xlink" {
					t.Fatalf("%s: forbidden attribute %q=%q", kind, a.Name.Local, a.Value)
				}
			}
		case xml.EndElement:
			depth--
		case xml.ProcInst, xml.Directive, xml.Comment:
			t.Fatalf("%s: unexpected %T", kind, e)
		}
	}
	if roots != 1 || depth != 0 {
		t.Fatalf("%s: roots=%d depth=%d", kind, roots, depth)
	}

}

func FuzzSecChartLabels(f *testing.F) {
	for _, s := range []string{
		"", "Student loan", `</title><script>alert(1)</script>`, `"><svg onload=alert(1)>`,
		`' onmouseover='x`, "]]><![CDATA[", "<!--", "&amp;&lt;", "\x00\x01\x1b", "\xff\xfe",
		"\u202e\u2028\u2029", strings.Repeat("A", 5000), "</desc></svg><img src=x onerror=alert(1)>",
		"<foreignObject><body onload=x>", "javascript:alert(1)", "{{.}}", "\uFFFD\xed\xa0\x80",
	} {
		f.Add(s, s, 1.0)
	}
	f.Fuzz(func(t *testing.T, a, b string, v float64) {
		if math.IsNaN(v) {
			v = 0
		}
		checkSVG(t, "line", Line(LineChart{
			ID: a, Title: a, Desc: b, XLabel: a, StartYear: 2026,
			Series: []Series{
				{Name: a, Points: []Point{{0, v}, {12, 2 * v}, {60, 3}}, Fill: true},
				{Name: b, Points: []Point{{0, 1}, {12, v}, {60, 4}}, Dashed: true},
			},
			Gap:     &Gap{A: 0, B: 1, Label: b},
			Markers: []Marker{{X: 12, Label: a, Dot: true, Y: v}},
		}))
		checkSVG(t, "line-stacked", Line(LineChart{
			Title: b, X: XLinear, Stacked: true,
			Series: []Series{{Name: a, Points: []Point{{0, 1}, {1, v}}}, {Name: b, Points: []Point{{0, 2}, {1, 3}}, Overlay: true}},
		}))
		checkSVG(t, "bar", Bar(BarChart{
			ID: b, Title: a, Desc: b, Categories: []string{a, b}, Compare: true,
			Series: []BarSeries{{Name: a, Values: []float64{v, 2}}, {Name: b, Values: []float64{1, v}}},
		}))
		checkSVG(t, "bar-h", Bar(BarChart{
			Title: a, Horizontal: true, Stacked: true, Categories: []string{b, a},
			Series: []BarSeries{{Name: b, Values: []float64{v, 2}}},
		}))
		// M8 overlays: hatched <pattern> bands whose ids derive from ID and
		// whose labels and tooltips carry arbitrary text and values.
		// (Responsive variants are two <svg>s; their ids are covered by
		// TestBarOverlayResponsiveUniqueIDs.)
		{
			checkSVG(t, "bar-overlay", Bar(BarChart{
				ID: a, Title: b, Horizontal: true, Stacked: true, Categories: []string{a, b},
				Series: []BarSeries{{Name: a, Values: []float64{v, 2}}, {Name: b, Values: []float64{1, v}}},
				Overlays: []Overlay{
					{Category: 0, From: v, To: 2 * v, Label: a}, {Category: 1, From: -v, To: v, Label: b, Color: int(v)},
					{Category: -1, From: 0, To: 1, Label: a}, {Category: 9, From: 0, To: 1, Label: b},
					{Category: 0, From: math.Inf(1), To: math.NaN(), Label: a},
				},
			}))
			// WrapLabels, Missing and narrow widths: wrapped row labels and
			// omitted bars carry the same fuzzed text.
			for _, w := range []int{0, 340} {
				checkSVG(t, "bar-wrap", Bar(BarChart{
					ID: b, Title: a, Horizontal: true, WrapLabels: true, Width: w, Categories: []string{a + " " + b, b + ": " + a, a},
					Series:   []BarSeries{{Name: a, Values: []float64{v, 2, 3}, Missing: []bool{true, false, v > 0}}, {Name: b, Values: []float64{1, v, -v}}},
					RefLines: []RefLine{{Value: v, Label: b}},
				}))
				checkSVG(t, "waterfall-lane", Waterfall(WaterfallChart{
					ID: a, Title: b, LabelLane: true, Width: w,
					Steps: []Step{{Label: a + " " + b, Value: v}, {Label: b, Value: -2}, {Label: a, Total: true}},
				}))
			}
		}
		checkSVG(t, "donut", Donut(DonutChart{
			Title: a, Desc: b, CenterValue: a, CenterLabel: b,
			Slices: []Slice{{Label: a, Value: v}, {Label: b, Value: 3}},
		}))
		checkSVG(t, "progress", Progress(ProgressChart{
			Title: a, Desc: b, Label: a, Note: b, Current: v, Goal: 10,
			Milestones: []Milestone{{Value: 5, Label: a}, {Value: 10, Label: b}},
		}))
		checkSVG(t, "timeline", Timeline(TimelineChart{
			Title: a, Desc: b, StartYear: 2026, StartMonth: 1, StartAge: 25,
			Events: []Event{{Month: v, Label: a, Detail: b}, {Month: 12, Label: b, Detail: a}},
		}))
		checkSVG(t, "waterfall", Waterfall(WaterfallChart{
			Title: a, Desc: b,
			Steps: []Step{{Label: a, Value: 100}, {Label: b, Value: -v}, {Label: a, Total: true}},
		}))
		checkSVG(t, "empty", Line(LineChart{Title: a, Desc: b}))
	})
}
