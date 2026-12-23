package chart

import (
	"html/template"
	"math"
	"strings"
)

// Step is one row of a [WaterfallChart].
type Step struct {
	Label string
	// Value is the change this step applies (negative for money going out).
	// Ignored when Total is true.
	Value float64
	// Total draws a bar from zero to the running total (e.g. "Take-home").
	Total bool
}

// WaterfallChart shows how a starting amount is consumed step by step,
// e.g. gross pay → taxes → loans → rent → savings. Rows are horizontal so
// labels stay readable on narrow screens.
type WaterfallChart struct {
	ID    string
	Title string
	Desc  string
	// Summary is the insight sentence; it leads the <desc>.
	Summary string
	Width   int // viewBox width (default 340)
	// Responsive emits a phone and a desktop variant (see LineChart).
	Responsive bool
	Steps      []Step
	Format     Format
	// LabelLane draws each step's label on its own line above the bar,
	// full width, whenever a label wouldn't fit the side column (typically
	// on the narrow variant). Wide layouts that fit are unchanged.
	LabelLane bool
}

type wstep struct {
	label  string
	v0, v1 float64
	delta  float64
	total  bool
}

func (c WaterfallChart) steps() []wstep {
	var out []wstep
	run := 0.0
	for i, s := range c.Steps {
		if i >= 40 {
			break
		}
		if s.Total {
			out = append(out, wstep{label: s.Label, v0: 0, v1: run, delta: run, total: true})
			continue
		}
		v := clean(s.Value)
		next := clean(run + v)
		out = append(out, wstep{label: s.Label, v0: run, v1: next, delta: next - run})
		run = next
	}
	return out
}

// Waterfall renders a horizontal waterfall chart.
func Waterfall(c WaterfallChart) template.HTML {
	if c.Responsive {
		n, w := c, c
		n.Responsive, w.Responsive = false, false
		n.Width, w.Width = narrowW, wideW
		if c.ID != "" { // distinct element ids for the two variants
			w.ID = c.ID + "-w"
		}
		return responsive(Waterfall(n), Waterfall(w))
	}
	W, _ := dims(c.Width, 0, defaultW, 0)
	st := c.steps()
	if len(st) == 0 {
		return emptyState("waterfall", W, 120, c.ID, c.Title, joinDesc(c.Summary, c.Desc, nil))
	}
	lo, hi := 0.0, 0.0
	labelColW, valW := 0.0, 0.0
	vals := make([]string, len(st))
	ext := make([]float64, 0, 2*len(st))
	for _, s := range st {
		ext = append(ext, s.v0, s.v1)
	}
	cf := compactScheme(ext, c.Format) // one label style per chart
	for i, s := range st {
		lo, hi = math.Min(lo, math.Min(s.v0, s.v1)), math.Max(hi, math.Max(s.v0, s.v1))
		labelColW = math.Max(labelColW, textW(truncate(s.label, 22), fsBase))
		switch {
		case s.total || i == 0:
			vals[i] = cf(s.delta)
		case s.delta >= 0:
			vals[i] = "+" + cf(s.delta)
		default:
			vals[i] = cf(s.delta)
		}
		valW = math.Max(valW, textW(vals[i], fsSmall))
	}
	if lo == hi {
		hi = 1
	}
	labelColW = math.Min(labelColW+10, W*0.38)
	lanes := false
	if c.LabelLane {
		for _, s := range st {
			if fitText(s.label, fsBase, labelColW-8) != s.label {
				lanes = true
			}
		}
	}
	laneH := 0.0
	if lanes {
		labelColW, laneH = 0, 17
	}
	left := labelColW
	right := valW + 10
	if lo < 0 {
		left += valW + 8
	}
	pw := W - left - right
	vx := func(v float64) float64 { return left + (clean(v)-lo)/(hi-lo)*pw }
	rowH, thick := 28.0, 18.0
	top := 6.0
	var b strings.Builder
	// zero line
	H := top + float64(len(st))*(rowH+laneH) + 6
	b.WriteString(`<line class="fc-axis" x1="` + f(vx(0)) + `" y1="` + f(top) + `" x2="` + f(vx(0)) + `" y2="` + f(H-6) + `" stroke="currentColor" stroke-opacity="0.35"/>`)
	for i, s := range st {
		y := top + float64(i)*(rowH+laneH) + laneH + (rowH-thick)/2
		if lanes {
			text(&b, 0, y-5, "", attrHalo, fitText(s.label, fsBase, W))
		} else {
			text(&b, 0, y+thick/2+4, "", "", fitText(s.label, fsBase, labelColW-8))
		}
		a, z := vx(s.v0), vx(s.v1)
		x0, w := math.Min(a, z), math.Abs(z-a)
		cls := `class="fc-pos" fill="` + PaletteLight[0] + `"`
		switch {
		case s.total:
			cls = `class="fc-total" fill="currentColor" fill-opacity="0.55"`
		case s.delta < 0:
			cls = `class="fc-neg" fill="` + PaletteLight[1] + `"`
		}
		if w >= 0.5 {
			b.WriteString(`<rect x="` + f(x0) + `" y="` + f(y) + `" width="` + f(w) + `" height="` + f(thick) + `" rx="3" ` + cls + `>` +
				tooltip(truncate(s.label, 40)+": "+formatFull(s.delta, c.Format)+" (running total "+formatFull(s.v1, c.Format)+")") + `</rect>`)
		} else {
			b.WriteString(`<line x1="` + f(x0) + `" y1="` + f(y) + `" x2="` + f(x0) + `" y2="` + f(y+thick) + `" stroke="currentColor" stroke-opacity="0.5"/>`)
		}
		// connector to next row
		if i < len(st)-1 {
			nx := vx(s.v1)
			b.WriteString(`<line x1="` + f(nx) + `" y1="` + f(y+thick) + `" x2="` + f(nx) + `" y2="` + f(y+rowH+laneH) +
				`" stroke="currentColor" stroke-opacity="0.45" stroke-dasharray="2 2" class="fc-axis"/>`)
		}
		end := math.Max(a, z)
		anchor, tx := "start", end+5
		if math.Max(s.v0, s.v1) <= 0 && math.Min(s.v0, s.v1) < 0 {
			anchor, tx = "end", math.Min(a, z)-5
		}
		text(&b, tx, y+thick/2+4, anchor, `font-size="`+f(fsSmall)+`" font-weight="600"`, vals[i])
	}
	desc := c.Desc
	if desc == "" {
		var parts []string
		for _, s := range st {
			parts = append(parts, truncate(s.label, 40)+" "+formatFull(s.delta, c.Format))
		}
		desc = "Waterfall chart. " + strings.Join(parts, "; ") + "; ending at " + formatFull(st[len(st)-1].v1, c.Format) + "."
	}
	desc = joinDesc(c.Summary, desc, nil)
	return svgDoc("waterfall", W, H, c.ID, c.Title, desc, "", b.String())
}

// Table returns one row per step with its change and the running total.
func (c WaterfallChart) Table() Table {
	t := Table{Caption: c.Title, Header: []string{"", "Change", "Running total"}}
	for _, s := range c.steps() {
		ch := formatFull(s.delta, c.Format)
		if s.total {
			ch = "—"
		}
		t.Rows = append(t.Rows, []string{truncate(s.label, maxLabelRunes), ch, formatFull(s.v1, c.Format)})
	}
	return t
}
