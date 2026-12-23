package chart

import (
	"html/template"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Milestone is a labeled checkpoint on a [ProgressChart], e.g. "3 mo".
type Milestone struct {
	Value float64
	Label string
}

// ProgressChart is a goal meter, e.g. emergency-fund progress toward six
// months of expenses with ticks at one and three months.
type ProgressChart struct {
	ID    string
	Title string
	Desc  string
	// Summary is the insight sentence; it leads the <desc>.
	Summary string
	Width   int // viewBox width (default 340)
	// Responsive emits a phone and a desktop variant (see LineChart).
	Responsive bool
	Label      string // shown above the bar, e.g. "Emergency fund"
	Current    float64
	Goal       float64
	Format     Format
	Milestones []Milestone
	Note       string // optional line under the bar, e.g. "7 months to go at $400/mo"
}

func (c ProgressChart) values() (cur, goal, scale float64, ms []Milestone) {
	cur, goal = math.Max(0, clean(c.Current)), math.Max(0, clean(c.Goal))
	scale = math.Max(cur, goal)
	for i, m := range c.Milestones {
		if i >= 12 {
			break
		}
		v := math.Max(0, clean(m.Value))
		ms = append(ms, Milestone{v, m.Label})
		scale = math.Max(scale, v)
	}
	sort.SliceStable(ms, func(a, b int) bool { return ms[a].Value < ms[b].Value })
	return
}

// Progress renders a goal meter with optional milestone ticks.
func Progress(c ProgressChart) template.HTML {
	if c.Responsive {
		n, w := c, c
		n.Responsive, w.Responsive = false, false
		n.Width, w.Width = narrowW, wideW
		if c.ID != "" { // distinct element ids for the two variants
			w.ID = c.ID + "-w"
		}
		return responsive(Progress(n), Progress(w))
	}
	W, _ := dims(c.Width, 0, defaultW, 0)
	cur, goal, scale, ms := c.values()
	if scale <= 0 {
		return emptyState("progress", W, 120, c.ID, c.Title, joinDesc(c.Summary, c.Desc, nil))
	}
	pctDone := 0.0
	if goal > 0 {
		pctDone = math.Min(100, cur/goal*100)
	}
	done := goal > 0 && cur >= goal
	var b strings.Builder
	pad := 8.0
	bw := W - 2*pad
	bx := func(v float64) float64 { return pad + v/scale*bw }
	pl := strconv.Itoa(int(math.Floor(pctDone))) + "%"
	if goal <= 0 {
		pl = formatCompact(cur, c.Format)
	}
	text(&b, W-pad, 22, "end", `font-size="20" font-weight="700"`, pl)
	text(&b, pad, 20, "", `font-size="14" font-weight="600"`, fitText(c.Label, 14, bw-textW(pl, 20)-12))
	barY, barH := 32.0, 14.0
	b.WriteString(`<rect x="` + f(pad) + `" y="` + f(barY) + `" width="` + f(bw) + `" height="` + f(barH) + `" rx="7" fill="currentColor" fill-opacity="0.12" class="fc-track"/>`)
	if w := bx(cur) - pad; w > 0 {
		cls := fillAttr(1)
		if done {
			cls = `class="fc-good" fill="` + PaletteLight[5] + `"`
		}
		b.WriteString(`<rect x="` + f(pad) + `" y="` + f(barY) + `" width="` + f(math.Max(w, barH)) + `" height="` + f(barH) + `" rx="7" ` + cls + `>` +
			tooltip(formatFull(cur, c.Format)+" saved") + `</rect>`)
	}
	// Goal marker if milestones extend past it.
	if goal > 0 && goal < scale {
		x := bx(goal)
		b.WriteString(`<line x1="` + f(x) + `" y1="` + f(barY-4) + `" x2="` + f(x) + `" y2="` + f(barY+barH+4) + `" stroke="currentColor" stroke-width="2"/>`)
	}
	y := barY + barH + 16
	rowEnd := [2]float64{-1e9, -1e9}
	rows := 0
	for _, m := range ms {
		x := bx(m.Value)
		b.WriteString(`<line x1="` + f(x) + `" y1="` + f(barY) + `" x2="` + f(x) + `" y2="` + f(barY+barH) + `" class="fc-ring" stroke="#ffffff" stroke-width="2"/>`)
		label := truncate(m.Label, 24)
		if cur >= m.Value && m.Value > 0 {
			label = "✓ " + label
		}
		tw := textW(label, fsSmall)
		anchor, x0 := "middle", x-tw/2
		if x0 < pad {
			anchor, x0 = "start", pad
		} else if x+tw/2 > W-pad {
			anchor, x0 = "end", W-pad-tw
		}
		row := 0
		if x0 < rowEnd[0]+6 {
			row = 1
		}
		rowEnd[row] = x0 + tw
		if row+1 > rows {
			rows = row + 1
		}
		tx := x
		if anchor == "start" {
			tx = pad
		} else if anchor == "end" {
			tx = W - pad
		}
		text(&b, tx, y+float64(row)*14, anchor, `font-size="`+f(fsSmall)+`" `+attrMuted, label)
	}
	y += float64(rows)*14 + 4
	if rows == 0 {
		y -= 4
	}
	var sum string
	switch {
	case goal <= 0:
		sum = formatFull(cur, c.Format)
	case done:
		sum = formatFull(cur, c.Format) + " · goal of " + formatFull(goal, c.Format) + " reached"
	default:
		sum = formatFull(cur, c.Format) + " of " + formatFull(goal, c.Format) + " · " + formatFull(goal-cur, c.Format) + " to go"
	}
	text(&b, pad, y+4, "", `font-weight="600"`, sum)
	y += 8
	if c.Note != "" {
		text(&b, pad, y+14, "", `font-size="`+f(fsSmall)+`" `+attrMuted, fitText(c.Note, fsSmall, bw))
		y += 14
	}
	H := y + 8
	desc := c.Desc
	if desc == "" {
		desc = "Progress: " + truncate(c.Label, 60) + ". " + sum
		if goal > 0 {
			desc += " (" + pl + ")"
		}
		for _, m := range ms {
			state := "not yet reached"
			if cur >= m.Value {
				state = "reached"
			}
			desc += "; " + truncate(m.Label, 40) + " at " + formatFull(m.Value, c.Format) + " " + state
		}
		desc += "."
	}
	desc = joinDesc(c.Summary, desc, nil)
	return svgDoc("progress", W, H, c.ID, c.Title, desc, "", b.String())
}

// Table returns current, goal and milestone rows.
func (c ProgressChart) Table() Table {
	cur, goal, _, ms := c.values()
	t := Table{Caption: c.Title, Header: []string{"", "Amount", "Reached"}}
	yn := func(ok bool) string {
		if ok {
			return "Yes"
		}
		return "No"
	}
	t.Rows = append(t.Rows, []string{"Current", formatFull(cur, c.Format), ""})
	for _, m := range ms {
		t.Rows = append(t.Rows, []string{truncate(m.Label, maxLabelRunes), formatFull(m.Value, c.Format), yn(cur >= m.Value)})
	}
	if goal > 0 {
		t.Rows = append(t.Rows, []string{"Goal", formatFull(goal, c.Format), yn(cur >= goal)})
	}
	return t
}

// Event is one milestone on a [TimelineChart].
type Event struct {
	Month  float64 // months from now (0 = now)
	Label  string  // e.g. "Debt-free"
	Detail string  // e.g. "$0 student loans · saved $4,100 interest"
	Color  int     // 1-based palette slot for the dot; 0 = slot 1
}

// TimelineChart is a vertical milestone timeline. Rows are spaced roughly
// in proportion to time (within readable bounds) and the time between
// events is printed on the rail, so it reads well on a narrow phone.
type TimelineChart struct {
	ID    string
	Title string
	Desc  string
	// Summary is the insight sentence; it leads the <desc>.
	Summary string
	Width   int // viewBox width (default 340)
	// Responsive emits a phone and a desktop variant (see LineChart).
	Responsive bool
	StartYear  int // with StartMonth, dates print as "Mar 2031"
	StartMonth int // 1–12
	StartAge   int // optional: appends "age 27" to each date
	Events     []Event
}

var monthNames = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func (c TimelineChart) events() []Event {
	var ev []Event
	for i, e := range c.Events {
		if i >= 40 {
			break
		}
		m := clean(e.Month)
		if m < 0 {
			m = 0
		}
		if m > 12000 {
			m = 12000
		}
		ev = append(ev, Event{Month: math.Round(m), Label: e.Label, Detail: e.Detail, Color: e.Color})
	}
	sort.SliceStable(ev, func(a, b int) bool { return ev[a].Month < ev[b].Month })
	return ev
}

func (c TimelineChart) when(m float64) string {
	mi := int(m)
	var s string
	if c.StartYear > 1800 && c.StartYear < 3000 {
		sm := c.StartMonth
		if sm < 1 || sm > 12 {
			sm = 1
		}
		k := sm - 1 + mi
		s = monthNames[k%12] + " " + strconv.Itoa(c.StartYear+k/12)
	} else if mi == 0 {
		s = "Now"
	} else {
		s = "in " + duration(mi)
	}
	if c.StartAge > 0 && c.StartAge < 150 {
		s += " · age " + strconv.Itoa(c.StartAge+mi/12)
	}
	return s
}

// duration prints months as "8 mo", "2 yr", "2y 3m".
func duration(m int) string {
	switch {
	case m < 12:
		return strconv.Itoa(m) + " mo"
	case m%12 == 0:
		return strconv.Itoa(m/12) + " yr"
	default:
		return strconv.Itoa(m/12) + "y " + strconv.Itoa(m%12) + "m"
	}
}

// Timeline renders a vertical milestone timeline.
func Timeline(c TimelineChart) template.HTML {
	if c.Responsive {
		n, w := c, c
		n.Responsive, w.Responsive = false, false
		n.Width, w.Width = narrowW, wideW
		if c.ID != "" { // distinct element ids for the two variants
			w.ID = c.ID + "-w"
		}
		return responsive(Timeline(n), Timeline(w))
	}
	W, _ := dims(c.Width, 0, defaultW, 0)
	ev := c.events()
	if len(ev) == 0 {
		return emptyState("timeline", W, 120, c.ID, c.Title, joinDesc(c.Summary, c.Desc, nil))
	}
	dateW := 0.0
	for _, e := range ev {
		dateW = math.Max(dateW, textW(c.when(e.Month), fsSmall))
	}
	railX := math.Min(W*0.4, dateW+20)
	labelX := railX + 14
	var ys []float64
	y := 20.0
	for i, e := range ev {
		if i > 0 {
			gap := e.Month - ev[i-1].Month
			y += math.Min(96, 48+math.Sqrt(gap)*4)
		}
		ys = append(ys, y)
	}
	H := y + 34
	var b strings.Builder
	b.WriteString(`<line x1="` + f(railX) + `" y1="` + f(ys[0]) + `" x2="` + f(railX) + `" y2="` + f(ys[len(ys)-1]) + `" stroke="currentColor" stroke-opacity="0.3" stroke-width="2" class="fc-axis"/>`)
	for i, e := range ev {
		yy := ys[i]
		if i > 0 {
			gap := int(e.Month - ev[i-1].Month)
			if gap > 0 {
				mid := (ys[i-1] + yy) / 2
				text(&b, railX+8, mid+4, "", `font-size="`+f(fsSmall)+`" `+attrMuted, "+"+duration(gap))
			}
		}
		s := slot(e.Color, 0)
		b.WriteString(`<circle cx="` + f(railX) + `" cy="` + f(yy) + `" r="6" class="fc-f` + strconv.Itoa(s) +
			` fc-ring" fill="` + PaletteLight[s-1] + `" stroke="#ffffff" stroke-width="2">` + tooltip(c.when(e.Month)+": "+e.Label) + `</circle>`)
		text(&b, railX-12, yy+4, "end", `font-size="`+f(fsSmall)+`" `+attrMuted, c.when(e.Month))
		text(&b, labelX, yy+4, "", `font-weight="600"`, fitText(e.Label, fsBase, W-labelX-4))
		if e.Detail != "" {
			text(&b, labelX, yy+19, "", `font-size="`+f(fsSmall)+`" `+attrMuted, fitText(e.Detail, fsSmall, W-labelX-4))
		}
	}
	desc := c.Desc
	if desc == "" {
		var parts []string
		for _, e := range ev {
			p := c.when(e.Month) + ": " + truncate(e.Label, 60)
			if e.Detail != "" {
				p += " (" + truncate(e.Detail, 80) + ")"
			}
			parts = append(parts, p)
		}
		desc = "Timeline. " + strings.Join(parts, "; ") + "."
	}
	desc = joinDesc(c.Summary, desc, nil)
	return svgDoc("timeline", W, H, c.ID, c.Title, desc, "", b.String())
}

// Table returns one row per event, in time order.
func (c TimelineChart) Table() Table {
	t := Table{Caption: c.Title, Header: []string{"When", "Milestone", "Details"}}
	for _, e := range c.events() {
		t.Rows = append(t.Rows, []string{c.when(e.Month), truncate(e.Label, maxLabelRunes), truncate(e.Detail, maxLabelRunes)})
	}
	return t
}
