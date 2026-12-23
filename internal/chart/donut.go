package chart

import (
	"html/template"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Slice is one part of a [DonutChart].
type Slice struct {
	Label string
	Value float64 // negative values are treated as 0
	Color int     // 1-based palette slot; 0 = by position
}

// DonutChart describes a part-to-whole breakdown such as a 50/30/20 budget
// or "where your paycheck goes". More than 8 slices fold into "Other".
type DonutChart struct {
	ID    string
	Title string
	Desc  string
	// Summary is the insight sentence; it leads the <desc>.
	Summary string
	Width   int // viewBox width (default 340)
	// Responsive emits a phone and a desktop variant (see LineChart).
	Responsive bool
	Slices     []Slice
	Format     Format
	// CenterValue is the big text in the hole (default: the total, compact).
	CenterValue string
	// CenterLabel is the small text under it, e.g. "take-home / mo".
	CenterLabel string
}

type dslice struct {
	label string
	value float64
	slot  int
}

func (c DonutChart) slices() ([]dslice, float64) {
	var out []dslice
	for i, s := range c.Slices {
		v := clean(s.Value)
		if v < 0 {
			v = 0
		}
		out = append(out, dslice{label: s.Label, value: v, slot: slot(s.Color, i)})
	}
	if len(out) > 8 {
		idx := make([]int, len(out))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return out[idx[a]].value > out[idx[b]].value })
		keep := map[int]bool{}
		for _, i := range idx[:7] {
			keep[i] = true
		}
		var kept []dslice
		other := 0.0
		used := map[int]bool{}
		for i, s := range out {
			if keep[i] {
				kept = append(kept, s)
				used[s.slot] = true
			} else {
				other += s.value
			}
		}
		os := 8
		for k := 1; k <= 8; k++ {
			if !used[k] {
				os = k
				break
			}
		}
		out = append(kept, dslice{label: "Other", value: clean(other), slot: os})
	}
	total := 0.0
	for _, s := range out {
		total = clean(total + s.value)
	}
	return out, total
}

func pct(v, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return v / total * 100
}

func pctLabel(v, total float64) string {
	p := pct(v, total)
	if p > 0 && p < 1 {
		return "<1%"
	}
	return strconv.Itoa(int(math.Round(p))) + "%"
}

// Donut renders a donut chart with a center label and a legend.
func Donut(c DonutChart) template.HTML {
	if c.Responsive {
		n, w := c, c
		n.Responsive, w.Responsive = false, false
		n.Width, w.Width = narrowW, wideW
		if c.ID != "" { // distinct element ids for the two variants
			w.ID = c.ID + "-w"
		}
		return responsive(Donut(n), Donut(w))
	}
	W, _ := dims(c.Width, 0, defaultW, 0)
	sl, total := c.slices()
	rowH := 34.0
	H := math.Max(200, 16+float64(len(sl))*rowH)
	if total <= 0 {
		return emptyState("donut", W, 200, c.ID, c.Title, joinDesc(c.Summary, c.Desc, nil))
	}
	R := math.Min(88, math.Min(H/2-8, W*0.21))
	r := R - math.Min(28, R*0.34)
	cx, cy := 8+R, H/2
	pt := func(rad, a float64) string {
		return f(cx+rad*math.Sin(a)) + " " + f(cy-rad*math.Cos(a))
	}
	var b strings.Builder
	nonzero := 0
	for _, s := range sl {
		if s.value > 0 {
			nonzero++
		}
	}
	gap := 0.0
	if nonzero > 1 {
		gap = 2 / ((R + r) / 2)
	}
	a := 0.0
	for _, s := range sl {
		if s.value <= 0 {
			continue
		}
		span := s.value / total * 2 * math.Pi
		tip := truncate(s.label, 40) + ": " + formatFull(s.value, c.Format) + " (" + pctLabel(s.value, total) + ")"
		if nonzero == 1 {
			b.WriteString(`<circle cx="` + f(cx) + `" cy="` + f(cy) + `" r="` + f((R+r)/2) + `" fill="none" stroke-width="` +
				f(R-r) + `" ` + strokeAttr(s.slot) + `>` + tooltip(tip) + `</circle>`)
			break
		}
		a0, a1 := a+gap/2, a+span-gap/2
		a += span
		if a1-a0 < 0.004 {
			a1 = a0 + 0.004
		}
		large := "0"
		if a1-a0 > math.Pi {
			large = "1"
		}
		d := "M" + pt(R, a0) + "A" + f(R) + " " + f(R) + " 0 " + large + " 1 " + pt(R, a1) +
			"L" + pt(r, a1) + "A" + f(r) + " " + f(r) + " 0 " + large + " 0 " + pt(r, a0) + "Z"
		b.WriteString(`<path d="` + d + `" ` + fillAttr(s.slot) + `>` + tooltip(tip) + `</path>`)
	}
	cv := c.CenterValue
	if cv == "" {
		cv = formatCompact(total, c.Format)
	}
	cv = fitText(cv, 22, 2*r-12)
	cvY := cy + 7
	if c.CenterLabel != "" {
		cvY = cy + 2
	}
	text(&b, cx, cvY, "middle", `font-size="22" font-weight="700"`, cv)
	if c.CenterLabel != "" {
		text(&b, cx, cy+19, "middle", `font-size="`+f(fsSmall)+`" `+attrMuted, fitText(c.CenterLabel, fsSmall, 2*r-10))
	}

	// Legend.
	lx := cx + R + 24
	lw := W - lx - 4
	y0 := cy - float64(len(sl))*rowH/2
	for i, s := range sl {
		y := y0 + float64(i)*rowH
		b.WriteString(`<rect x="` + f(lx) + `" y="` + f(y+4) + `" width="10" height="10" rx="2" ` + fillAttr(s.slot) + `/>`)
		text(&b, lx+16, y+13, "", `font-weight="600"`, fitText(s.label, fsBase, lw-16))
		text(&b, lx+16, y+28, "", `font-size="`+f(fsSmall)+`" `+attrMuted,
			pctLabel(s.value, total)+" · "+formatFull(s.value, c.Format))
	}
	desc := c.Desc
	if desc == "" {
		var parts []string
		for _, s := range sl {
			parts = append(parts, truncate(s.label, 40)+" "+pctLabel(s.value, total)+" ("+formatFull(s.value, c.Format)+")")
		}
		desc = "Donut chart, total " + formatFull(total, c.Format) + ". " + strings.Join(parts, "; ") + "."
	}
	desc = joinDesc(c.Summary, desc, nil)
	return svgDoc("donut", W, H, c.ID, c.Title, desc, "", b.String())
}

// Table returns one row per slice with value and share.
func (c DonutChart) Table() Table {
	sl, total := c.slices()
	t := Table{Caption: c.Title, Header: []string{"", "Amount", "Share"}}
	for _, s := range sl {
		t.Rows = append(t.Rows, []string{truncate(s.label, maxLabelRunes), formatFull(s.value, c.Format), pctLabel(s.value, total)})
	}
	share := "100%"
	if total <= 0 {
		share = "0%"
	}
	t.Rows = append(t.Rows, []string{"Total", formatFull(total, c.Format), share})
	return t
}
